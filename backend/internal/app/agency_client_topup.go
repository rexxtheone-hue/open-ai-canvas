// 代理公司负责人用 Stripe 给公司账户充值：付多少马币，公司余额就加多少。

package app

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/payment"
)

const (
	agencyTopupMinSen int64 = 100_00
	agencyTopupMaxSen int64 = 20_000_00
)

type AgencyTopupOrderRequest struct {
	AmountSen      int64  `json:"amountSen"`
	ProviderID     string `json:"providerId"`
	IdempotencyKey string `json:"idempotencyKey"`
}

func (s *Service) CreateAgencyTopupOrder(ctx context.Context, actor *model.User, request AgencyTopupOrderRequest) (*PaymentOrderView, error) {
	if actor == nil {
		return nil, Unauthorized("请先登录")
	}
	if err := s.RequireFeature(FeatureCredits); err != nil {
		return nil, err
	}
	if !agencyOnlinePaymentEnabled(userTenantID(actor)) {
		return nil, Forbidden("暂未开放在线充值，请联系客服充值")
	}
	client, member, err := s.repo.AgencyMembership(actor.ID)
	if err != nil {
		return nil, err
	}
	if client == nil || member == nil || member.Role != model.AgencyMemberOwner {
		return nil, Forbidden("只有公司负责人可以充值")
	}
	if client.Status != model.AgencyClientActive {
		return nil, Forbidden("公司账户已停用，请联系我们")
	}
	if request.AmountSen < agencyTopupMinSen || request.AmountSen > agencyTopupMaxSen {
		return nil, BadAuthRequest(fmt.Sprintf("每次充值 RM%d 到 RM%d", agencyTopupMinSen/100, agencyTopupMaxSen/100))
	}
	idempotencyKey, providerID := strings.TrimSpace(request.IdempotencyKey), strings.TrimSpace(request.ProviderID)
	if idempotencyKey == "" || len(idempotencyKey) > 120 {
		return nil, BadAuthRequest("支付幂等标识无效，请刷新页面重试")
	}
	provider, ok := s.paymentRegistry.Get(providerID)
	if !ok {
		return nil, BadAuthRequest("未知支付渠道")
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
	if paymentProviderCurrency(values) != "MYR" {
		return nil, BadAuthRequest("公司账户只能用马币充值")
	}
	activeCount, err := s.repo.ActivePaymentOrderCount(actor.ID)
	if err != nil {
		return nil, err
	}
	if activeCount >= maxActivePaymentOrdersPerUser {
		return nil, NewAppError(http.StatusConflict, "未支付订单过多，请先完成或关闭已有订单")
	}
	now := time.Now()
	tier, err := s.agencyTier(client.ID, now)
	if err != nil {
		return nil, err
	}
	name := "Company balance top-up " + formatRinggit(request.AmountSen*(model.AgencyMicrocreditsPerRinggit/100))
	order := &model.PaymentOrder{
		ID: newID(), TenantID: userTenantID(actor), UserID: actor.ID, WalletID: client.ID, IdempotencyKey: idempotencyKey, MerchantOrderNo: newID(),
		ProductName: name, ProviderID: provider.Descriptor().ID,
		PluginID: provider.Descriptor().PluginID, PluginVersion: provider.Descriptor().PluginVersion, ProviderConfigID: config.ID, ProviderConfigVersion: config.Version,
		AmountFen: request.AmountSen, Currency: "MYR", CreditsMicrocredits: request.AmountSen * (model.AgencyMicrocreditsPerRinggit / 100),
		BonusMicrocredits: request.AmountSen * (model.AgencyMicrocreditsPerRinggit / 100) / 100 * tier.BonusPercent,
		Status:            model.PaymentOrderCreated, CheckoutMode: provider.Descriptor().CheckoutMode,
		ExpiresAt: now.Add(time.Duration(config.CloseAfterMinutes) * time.Minute),
	}
	order, created, err := s.repo.CreateWalletPaymentOrder(order)
	if err != nil {
		return nil, err
	}
	if !created {
		if order.WalletID != client.ID || order.AmountFen != request.AmountSen || order.ProviderID != providerID {
			return nil, NewAppError(http.StatusConflict, "支付幂等标识已用于另一笔订单")
		}
		result := paymentOrderView(*order)
		return &result, nil
	}
	baseURL := strings.TrimRight(values["publicBaseUrl"], "/")
	checkout, err := provider.CreateOrder(ctx, values, payment.CreateRequest{
		MerchantOrderNo: order.MerchantOrderNo, Description: s.tenantBrandFor(s.tenantByID(actor.TenantID)).Name + " " + name,
		Detail: agencyTopupDetail(client.Name, order.BonusMicrocredits, tier), AmountFen: order.AmountFen,
		Currency: order.Currency, ExpiresAt: order.ExpiresAt, CustomerEmail: paymentCustomerEmail(actor),
		NotifyURL: baseURL + "/api/payments/notify/" + url.PathEscape(order.ProviderID) + "/" + url.PathEscape(config.ID),
		ReturnURL: baseURL + "/api/payments/return/" + url.PathEscape(order.ProviderID) + "?orderId=" + url.QueryEscape(order.ID),
	})
	if err != nil {
		_ = s.repo.SetPaymentOrderCreateFailure(order.ID, safePaymentError(err))
		return nil, WrapAppError(http.StatusBadGateway, "支付渠道下单失败，请稍后重试", err)
	}
	if err := s.repo.SetPaymentOrderCheckout(order.ID, checkout.Mode, checkout.Value, checkout.ExpiresAt); err != nil {
		_ = s.repo.SetPaymentOrderCreateFailure(order.ID, safePaymentError(err))
		return nil, err
	}
	if order, err = s.repo.PaymentOrder(order.ID); err != nil {
		return nil, err
	}
	result := paymentOrderView(*order)
	return &result, nil
}

func agencyTopupDetail(company string, bonus int64, tier *AgencyTier) string {
	if bonus <= 0 {
		return company + ". The full amount is added to the company balance."
	}
	return fmt.Sprintf("%s. The full amount plus a %d%% %s bonus (%s) is added to the company balance.", company, tier.BonusPercent, tier.Name, formatRinggit(bonus))
}
