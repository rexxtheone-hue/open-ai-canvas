package app

import (
	"context"
	"crypto/hmac"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/auth"
	"yingce/backend/internal/model"
	"yingce/backend/internal/payment"
	"yingce/backend/internal/repository"
)

// 游客下单（先付款、后开账号）：访客不用注册就能付款。支付页收的邮箱就是注册邮箱，
// 付款通知到达后按这个邮箱找到或新开账号，再把积分入进去。
//
// 只接 Stripe：付款人邮箱取自 Stripe 付款通知里的 customer_details.email，其他渠道的通知没有邮箱。
// 只卖课程商品（编号以 course- 开头）：会员和只给会员的充值包要先知道账号是谁。
const (
	guestPaymentProviderID = "stripe-checkout"
	guestClaimWindow       = 24 * time.Hour
	// 登录注册时要勾选的两句话，游客在支付页上看到，付款即同意。
	guestCheckoutTerms = "By paying, you agree to the Terms of Service and confirm you are at least 18 years old."
)

var (
	guestTokenPattern    = regexp.MustCompile(`^[a-f0-9]{64}$`)
	guestReferralPattern = regexp.MustCompile(`^[A-Z0-9]{4,32}$`)
	// errGuestPayerEmailPending：渠道查单说已付款，但带邮箱的付款通知还没到，暂时不知道入到哪个账号。
	errGuestPayerEmailPending = errors.New("游客订单已付款，等付款通知带来付款人邮箱后入账")
	guestPaymentBindMu        sync.Mutex
)

type CreateGuestPaymentOrderRequest struct {
	IdempotencyKey string `json:"idempotencyKey"`
	ProductID      string `json:"productId"`
	// GuestToken 由浏览器生成并自己保存（64 位十六进制），付款回来后凭它查订单、登录新账号。
	GuestToken   string `json:"guestToken"`
	ReferralCode string `json:"referralCode"`
}

type GuestPaymentOrderView struct {
	ID          string                   `json:"id"`
	Status      model.PaymentOrderStatus `json:"status"`
	CheckoutURL string                   `json:"checkoutUrl,omitempty"`
}

type GuestPaymentClaim struct {
	Status model.PaymentOrderStatus `json:"status"`
	// Processing 为 true 表示钱已经付了，还在等付款通知来开账号、入账。
	Processing bool `json:"processing"`
	// Email 是付款时填的邮箱，也就是账号邮箱；入账后才有。
	Email string `json:"email,omitempty"`
	// SignedIn 为 true 时这次请求已经登录了新开的账号。邮箱原本就有账号时不会自动登录。
	SignedIn bool `json:"signedIn"`
	// NeedsPassword 为 true 表示账号是这笔订单新开的，还没有密码，页面要让对方设一个。
	NeedsPassword bool               `json:"needsPassword"`
	Session       *AuthSessionResult `json:"-"`
}

func guestCheckoutProduct(product *model.TopupProduct) bool {
	return product != nil && strings.HasPrefix(product.ID, "course-") && product.PlanID == "" && !product.MembersOnly
}

func guestPaymentOrderView(order *model.PaymentOrder) *GuestPaymentOrderView {
	view := &GuestPaymentOrderView{ID: order.ID, Status: order.Status}
	if order.Status == model.PaymentOrderPending && order.CheckoutMode == "redirect" && order.ExpiresAt.After(time.Now()) {
		view.CheckoutURL = order.CheckoutValue
	}
	return view
}

func (s *Service) CreateGuestPaymentOrder(ctx context.Context, request CreateGuestPaymentOrderRequest) (*GuestPaymentOrderView, error) {
	tenant := TenantFromContext(ctx)
	if !agencyOnlinePaymentEnabled(tenant.ID) {
		return nil, Forbidden("暂未开放在线充值，请联系客服充值")
	}
	if err := s.RequireFeature(FeatureCredits); err != nil {
		return nil, err
	}
	if enabled, err := s.authFor(ctx).RegistrationEnabledForTenant(tenant.ID); err != nil {
		return nil, err
	} else if !enabled {
		return nil, Forbidden("暂未开放新用户注册，请先登录再购买")
	}
	idempotencyKey := strings.TrimSpace(request.IdempotencyKey)
	if idempotencyKey == "" || len(idempotencyKey) > 120 {
		return nil, BadAuthRequest("支付幂等标识无效")
	}
	token := strings.TrimSpace(request.GuestToken)
	if !guestTokenPattern.MatchString(token) {
		return nil, BadAuthRequest("支付凭证无效")
	}
	tokenHash := auth.HashToken(token)
	productID := strings.TrimSpace(request.ProductID)
	if existing, err := s.repo.PaymentOrderByIdempotency("", idempotencyKey); err == nil {
		if repository.TenantIDOrPlatform(existing.TenantID) != tenant.ID || existing.ProductID != productID || !hmac.Equal([]byte(existing.GuestTokenHash), []byte(tokenHash)) {
			return nil, NewAppError(http.StatusConflict, "支付幂等标识已被使用")
		}
		return guestPaymentOrderView(existing), nil
	} else if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	product, err := s.repo.TenantTopupProduct(tenant.ID, productID)
	if err != nil || !product.Enabled {
		return nil, BadAuthRequest("充值商品不存在或已停用")
	}
	if !guestCheckoutProduct(product) {
		return nil, BadAuthRequest("这个商品需要先登录再购买")
	}
	provider, ok := s.paymentRegistry.Get(guestPaymentProviderID)
	if !ok {
		return nil, Forbidden("支付渠道未启用或尚未配置")
	}
	view, config, err := s.paymentProviderView(provider.Descriptor())
	if err != nil {
		return nil, err
	}
	if !view.Enabled || !view.Configured || config == nil {
		return nil, Forbidden("支付渠道未启用或尚未配置")
	}
	values, err := s.decryptPaymentConfig(config)
	if err != nil {
		return nil, err
	}
	productCurrency := normalizedTopupCurrency(product.Currency)
	if providerCurrency := paymentProviderCurrency(values); providerCurrency != productCurrency {
		return nil, BadAuthRequest(fmt.Sprintf("该支付渠道只支持 %s 结算，不能购买 %s 商品", providerCurrency, productCurrency))
	}
	referral := strings.ToUpper(strings.TrimSpace(request.ReferralCode))
	if !guestReferralPattern.MatchString(referral) {
		referral = ""
	}
	now := time.Now()
	order := &model.PaymentOrder{
		ID: newID(), TenantID: tenant.ID, IdempotencyKey: idempotencyKey, MerchantOrderNo: newID(),
		GuestTokenHash: tokenHash, GuestReferralCode: referral,
		ProductID: product.ID, ProductName: product.Name, ProviderID: provider.Descriptor().ID,
		PluginID: provider.Descriptor().PluginID, PluginVersion: provider.Descriptor().PluginVersion, ProviderConfigID: config.ID, ProviderConfigVersion: config.Version,
		AmountFen: product.AmountFen, Currency: productCurrency, CreditsMicrocredits: product.CreditsMicrocredits, CreditValidMonths: product.CreditValidMonths,
		Status: model.PaymentOrderCreated, CheckoutMode: provider.Descriptor().CheckoutMode,
		ExpiresAt: now.Add(time.Duration(config.CloseAfterMinutes) * time.Minute),
	}
	order, created, err := s.repo.CreatePaymentOrderWithProductReservation(order)
	if errors.Is(err, repository.ErrTopupUnavailable) {
		return nil, NewAppError(http.StatusConflict, "充值商品当前不可购买")
	}
	if err != nil {
		return nil, err
	}
	if !created {
		return guestPaymentOrderView(order), nil
	}
	baseURL := strings.TrimRight(values["publicBaseUrl"], "/")
	checkoutName, checkoutDetail := checkoutLabels(s.tenantBrandFor(tenant).Name, product, "", 0, product.CreditsMicrocredits)
	checkout, err := provider.CreateOrder(ctx, values, payment.CreateRequest{
		MerchantOrderNo: order.MerchantOrderNo, Description: checkoutName, Detail: strings.TrimSpace(checkoutDetail + " " + guestCheckoutTerms),
		AmountFen: order.AmountFen, Currency: order.Currency, ExpiresAt: order.ExpiresAt,
		NotifyURL: baseURL + "/api/payments/notify/" + url.PathEscape(order.ProviderID) + "/" + url.PathEscape(config.ID),
		ReturnURL: baseURL + "/api/payments/return/" + url.PathEscape(order.ProviderID) + "?orderId=" + url.QueryEscape(order.ID) + "&guest=1",
	})
	if err != nil {
		_ = s.repo.SetPaymentOrderCreateFailure(order.ID, safePaymentError(err))
		return nil, WrapAppError(http.StatusBadGateway, "支付渠道下单失败，请稍后重试", err)
	}
	if err := s.repo.SetPaymentOrderCheckout(order.ID, checkout.Mode, checkout.Value, checkout.ExpiresAt); err != nil {
		_ = s.repo.SetPaymentOrderCreateFailure(order.ID, safePaymentError(err))
		return nil, err
	}
	order, err = s.repo.PaymentOrder(order.ID)
	if err != nil {
		return nil, err
	}
	return guestPaymentOrderView(order), nil
}

// notificationPayerEmail 从已经验过签的 Stripe 付款通知里取付款人在支付页填的邮箱。
func notificationPayerEmail(rawBody []byte) string {
	var event struct {
		Data struct {
			Object struct {
				CustomerDetails struct {
					Email string `json:"email"`
				} `json:"customer_details"`
				CustomerEmail string `json:"customer_email"`
			} `json:"object"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rawBody, &event); err != nil {
		return ""
	}
	for _, candidate := range []string{event.Data.Object.CustomerDetails.Email, event.Data.Object.CustomerEmail} {
		email := auth.NormalizeEmail(candidate)
		if email == "" || len(email) > 254 || strings.ContainsAny(email, " <>") {
			continue
		}
		if _, err := mail.ParseAddress(email); err == nil {
			return email
		}
	}
	return ""
}

// captureGuestPayerEmail 在付款通知验签通过后，把付款人邮箱记到还没绑定账号的游客订单上。
func (s *Service) captureGuestPayerEmail(order *model.PaymentOrder, rawBody []byte) error {
	if order.UserID != "" || order.GuestTokenHash == "" || order.PayerEmail != "" {
		return nil
	}
	email := notificationPayerEmail(rawBody)
	if email == "" {
		return nil
	}
	return s.repo.SetGuestPaymentPayerEmail(order.ID, email)
}

// bindGuestPaymentOrder 在入账前把游客订单绑定到付款邮箱对应的账号：有就用原来的，没有就新开。
// 推广码只绑给新开的账号，原有账号的推广归属不变。
func (s *Service) bindGuestPaymentOrder(order *model.PaymentOrder) (*model.PaymentOrder, error) {
	guestPaymentBindMu.Lock()
	defer guestPaymentBindMu.Unlock()
	current, err := s.repo.PaymentOrder(order.ID)
	if err != nil {
		return nil, err
	}
	if current.UserID != "" {
		return current, nil
	}
	if current.GuestTokenHash == "" {
		return nil, repository.ErrPaymentOrderStateConflict
	}
	if strings.TrimSpace(current.PayerEmail) == "" {
		return nil, errGuestPayerEmailPending
	}
	user, created, err := s.authDomain().ForTenant(repository.TenantIDOrPlatform(current.TenantID)).CheckoutUser(current.PayerEmail)
	if err != nil {
		return nil, err
	}
	if err := s.repo.BindGuestPaymentOrder(current.ID, user.ID, created); err != nil {
		return nil, err
	}
	if created {
		s.AttachReferral(user.ID, current.GuestReferralCode)
	}
	return s.repo.PaymentOrder(current.ID)
}

// ClaimGuestPaymentOrder 给付款回来的浏览器查订单状态。订单入账、账号又是这笔订单新开的，
// 就直接登录这个账号（只有一次，入账后 24 小时内）。邮箱原本就有账号的不登录：
// 支付页的邮箱没有验证过，不能凭它进别人的账号。
func (s *Service) ClaimGuestPaymentOrder(ctx context.Context, id, token string, login LoginContext) (*GuestPaymentClaim, error) {
	order, err := s.guestPaymentOrder(ctx, id, token)
	if err != nil {
		return nil, err
	}
	processing := false
	if order.Status != model.PaymentOrderCredited && order.Status != model.PaymentOrderClosed && (order.LastQueriedAt == nil || time.Since(*order.LastQueriedAt) >= 2*time.Second) {
		// 付款通知可能比浏览器跳回来得晚，主动查一次；查不到或还缺邮箱都只是「还没好」。
		if err := s.queryPaymentOrder(ctx, order); errors.Is(err, errGuestPayerEmailPending) {
			processing = true
		} else if err != nil {
			log.Printf("guest payment order query failed: order=%s error=%s", order.ID, safePaymentError(err))
		}
		if order, err = s.repo.PaymentOrder(order.ID); err != nil {
			return nil, err
		}
	}
	claim := &GuestPaymentClaim{Status: order.Status}
	claim.Processing = order.Status == model.PaymentOrderPending && (processing || order.PayerEmail != "")
	if order.Status != model.PaymentOrderCredited || order.UserID == "" {
		return claim, nil
	}
	claim.Email = order.PayerEmail
	user, err := s.guestPaymentNewAccount(order)
	if err != nil {
		return nil, err
	}
	if user == nil {
		return claim, nil
	}
	claim.NeedsPassword = user.PasswordHash == ""
	if order.GuestClaimedAt != nil {
		return claim, nil
	}
	claimed, err := s.repo.ClaimGuestPaymentOrder(order.ID, time.Now())
	if err != nil {
		return nil, err
	}
	if !claimed {
		return claim, nil
	}
	session, err := s.authDomain().ForTenant(UserTenantID(user)).CheckoutSession(user, login)
	if err != nil {
		return nil, err
	}
	claim.Session, claim.SignedIn = session, true
	return claim, nil
}

// guestPaymentOrder 凭浏览器保存的凭证找到游客订单；凭证不对和订单不存在是同一个回答。
func (s *Service) guestPaymentOrder(ctx context.Context, id, token string) (*model.PaymentOrder, error) {
	token = strings.TrimSpace(token)
	if !guestTokenPattern.MatchString(token) {
		return nil, NotFound("支付订单不存在")
	}
	order, err := s.repo.TenantPaymentOrder(TenantFromContext(ctx).ID, id)
	if err != nil || order.GuestTokenHash == "" || !hmac.Equal([]byte(order.GuestTokenHash), []byte(auth.HashToken(token))) {
		return nil, NotFound("支付订单不存在")
	}
	return order, nil
}

// guestPaymentNewAccount 返回这笔订单新开的账号；订单没入账、账号原本就有、已停用、
// 或入账超过 24 小时都返回 nil：这些情况下凭证不能再用来登录或设密码。
func (s *Service) guestPaymentNewAccount(order *model.PaymentOrder) (*model.User, error) {
	if order.Status != model.PaymentOrderCredited || order.UserID == "" || !order.GuestAccountCreated || order.CreditedAt == nil || time.Since(*order.CreditedAt) > guestClaimWindow {
		return nil, nil
	}
	user, err := s.repo.User(order.UserID)
	if err != nil {
		return nil, err
	}
	if user.Status != model.UserStatusActive {
		return nil, nil
	}
	return user, nil
}

// SetGuestPaymentPassword 让付款的浏览器给新开的账号设第一个密码（入账后 24 小时内，只能设一次）。
func (s *Service) SetGuestPaymentPassword(ctx context.Context, id, token, password string) error {
	order, err := s.guestPaymentOrder(ctx, id, token)
	if err != nil {
		return err
	}
	user, err := s.guestPaymentNewAccount(order)
	if err != nil {
		return err
	}
	if user == nil {
		return BadAuthRequest("这笔订单不能设密码，请直接登录")
	}
	return s.authDomain().ForTenant(UserTenantID(user)).SetCheckoutPassword(user, password)
}
