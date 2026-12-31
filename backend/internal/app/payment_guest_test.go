package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"gorm.io/gorm"
	"yingce/backend/internal/auth"
	"yingce/backend/internal/model"
	"yingce/backend/internal/payment"
	"yingce/backend/internal/repository"
)

const guestTestToken = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"

func stripeCompletedEvent(email string) []byte {
	return []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_1","customer_details":{"email":"` + email + `"}}}}`)
}

func newGuestOrder(t *testing.T, db *gorm.DB, id, referral string) *model.PaymentOrder {
	t.Helper()
	if err := db.Where("id = ?", "course-599").FirstOrCreate(&model.TopupProduct{ID: "course-599", Name: "实战课", AmountFen: 59_900, CreditsMicrocredits: 29_900_000_000,
		Enabled: true, Currency: "MYR", Hidden: true, AffiliateFixedFen: 10_000, SaleStrategy: model.TopupSaleStrategyPeriodic, PeriodDays: 3650, PeriodPurchaseLimit: 1}).Error; err != nil {
		t.Fatal(err)
	}
	order := &model.PaymentOrder{ID: id, TenantID: model.PlatformTenantID, IdempotencyKey: "key-" + id, MerchantOrderNo: "m-" + id, ProductID: "course-599", ProductName: "实战课",
		ProviderID: guestPaymentProviderID, AmountFen: 59_900, Currency: "MYR", CreditsMicrocredits: 29_900_000_000, Status: model.PaymentOrderPending,
		GuestTokenHash: auth.HashToken(guestTestToken), GuestReferralCode: referral, ExpiresAt: time.Now().Add(time.Hour)}
	if err := db.Create(order).Error; err != nil {
		t.Fatal(err)
	}
	return order
}

func paidResult(order *model.PaymentOrder) payment.Result {
	return payment.Result{MerchantOrderNo: order.MerchantOrderNo, ProviderTradeNo: "pi_" + order.ID, ProviderStatus: "paid", AmountFen: order.AmountFen, Currency: order.Currency, Paid: true, PaidAt: time.Now()}
}

func TestNotificationPayerEmail(t *testing.T) {
	for body, want := range map[string]string{
		string(stripeCompletedEvent("  Buyer@Example.com ")):                           "buyer@example.com",
		`{"data":{"object":{"customer_email":"fallback@example.com"}}}`:                "fallback@example.com",
		`{"data":{"object":{"customer_details":{"email":"not an email"}}}}`:            "",
		`{"data":{"object":{"customer_details":{"email":"Name <evil@example.com>"}}}}`: "",
		`{"data":{"object":{}}}`: "",
		`not json`:               "",
	} {
		if got := notificationPayerEmail([]byte(body)); got != want {
			t.Errorf("notificationPayerEmail(%s) = %q, want %q", body, got, want)
		}
	}
}

func TestGuestOrderOpensAccountWithPayerEmailAndCredits(t *testing.T) {
	svc, db := newStudioTestService(t)
	now := time.Now().UTC()
	db.Create(&model.User{ID: "aff", Username: "aff", Role: model.UserRoleUser, Status: model.UserStatusActive, TenantID: model.PlatformTenantID})
	db.Create(&model.AffiliateAccount{UserID: "aff", TenantID: model.PlatformTenantID, Code: "CODE1234", CommissionRateBP: 1000, Status: model.AffiliateStatusActive, CreatedAt: now, UpdatedAt: now})
	order := newGuestOrder(t, db, "g1", "CODE1234")

	// 查单说已付款，但付款通知还没到：不知道入到哪个账号，不能入账。
	if _, err := svc.applyPaymentResult(guestPaymentProviderID, paidResult(order)); !errors.Is(err, errGuestPayerEmailPending) {
		t.Fatalf("a paid guest order without a payer email must wait, err = %v", err)
	}
	var ledger int64
	db.Model(&model.CreditLedgerEntry{}).Where("payment_order_id = ?", order.ID).Count(&ledger)
	if ledger != 0 {
		t.Fatal("no credits may be granted before the order has an account")
	}

	if err := svc.captureGuestPayerEmail(order, stripeCompletedEvent("New.Buyer@Example.com")); err != nil {
		t.Fatal(err)
	}
	completed, err := svc.applyPaymentResult(guestPaymentProviderID, paidResult(order))
	if err != nil {
		t.Fatal(err)
	}
	if completed.Status != model.PaymentOrderCredited || completed.UserID == "" || !completed.GuestAccountCreated {
		t.Fatalf("order must be credited to a newly opened account, got %+v", completed)
	}
	var user model.User
	if err := db.First(&user, "id = ?", completed.UserID).Error; err != nil {
		t.Fatal(err)
	}
	if user.Email != "new.buyer@example.com" || user.EmailVerifiedAt == nil || user.PasswordHash != "" || user.Status != model.UserStatusActive {
		t.Fatalf("the payer email must become the account email, got %+v", user)
	}
	var topup model.CreditLedgerEntry
	if err := db.First(&topup, "payment_order_id = ? AND type = ?", order.ID, model.CreditLedgerPaymentTopup).Error; err != nil || topup.UserID != user.ID || topup.AmountMicrocredits != 29_900_000_000 {
		t.Fatalf("29,900 credits must go to the new account, got %+v, err = %v", topup, err)
	}
	var referral model.AffiliateReferral
	if err := db.First(&referral, "user_id = ?", user.ID).Error; err != nil || referral.AffiliateUserID != "aff" {
		t.Fatalf("the referral code on the order must be attached to the new account, got %+v, err = %v", referral, err)
	}
	var commission model.AffiliateCommission
	if err := db.First(&commission, "payment_order_id = ?", order.ID).Error; err != nil || commission.AmountFen != 10_000 || commission.AffiliateUserID != "aff" {
		t.Fatalf("the affiliate must earn the fixed RM100, got %+v, err = %v", commission, err)
	}

	// 同一笔付款的通知和查单重复到达：不能重复开账号、重复入账。
	if _, err := svc.applyPaymentResult(guestPaymentProviderID, paidResult(order)); err != nil {
		t.Fatal(err)
	}
	var users, entries int64
	db.Model(&model.User{}).Where("email = ?", "new.buyer@example.com").Count(&users)
	db.Model(&model.CreditLedgerEntry{}).Where("payment_order_id = ? AND type = ?", order.ID, model.CreditLedgerPaymentTopup).Count(&entries)
	if users != 1 || entries != 1 {
		t.Fatalf("a repeated result must not open another account or credit twice: users = %d, entries = %d", users, entries)
	}
}

func TestGuestOrderCreditsExistingAccountWithoutSigningIn(t *testing.T) {
	svc, db := newStudioTestService(t)
	verified := time.Now()
	db.Create(&model.User{ID: "old", Username: "old", Email: "johndoe@gmail.com", EmailVerifiedAt: &verified, PasswordHash: "existing-hash", Role: model.UserRoleUser, Status: model.UserStatusActive, TenantID: model.PlatformTenantID})
	order := newGuestOrder(t, db, "g2", "")
	// Gmail 的点和 + 后缀指向同一个邮箱，必须认出是原有账号。
	if err := svc.captureGuestPayerEmail(order, stripeCompletedEvent("john.doe+course@gmail.com")); err != nil {
		t.Fatal(err)
	}
	completed, err := svc.applyPaymentResult(guestPaymentProviderID, paidResult(order))
	if err != nil {
		t.Fatal(err)
	}
	if completed.UserID != "old" || completed.GuestAccountCreated {
		t.Fatalf("an email that already has an account must be credited to it, got %+v", completed)
	}
	var users int64
	db.Model(&model.User{}).Count(&users)
	if users != 1 {
		t.Fatalf("no second account may be opened, users = %d", users)
	}
	claim, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, guestTestToken, LoginContext{})
	if err != nil {
		t.Fatal(err)
	}
	if claim.Status != model.PaymentOrderCredited || claim.SignedIn || claim.Session != nil || claim.NeedsPassword {
		t.Fatalf("paying with someone's email must never sign in to their existing account, got %+v", claim)
	}
	if err := svc.SetGuestPaymentPassword(context.Background(), order.ID, guestTestToken, "taking-over-1"); err == nil {
		t.Fatal("the payer must not be able to set a password on an existing account")
	}
	var old model.User
	if err := db.First(&old, "id = ?", "old").Error; err != nil || old.PasswordHash != "existing-hash" {
		t.Fatalf("the existing account's password must stay untouched, got %q, err = %v", old.PasswordHash, err)
	}
}

func TestGuestClaimSignsInToTheNewAccountOnce(t *testing.T) {
	svc, db := newStudioTestService(t)
	order := newGuestOrder(t, db, "g3", "")

	if _, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, strings.Repeat("b", 64), LoginContext{}); err == nil {
		t.Fatal("a wrong token must not find the order")
	}
	pending, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, guestTestToken, LoginContext{})
	if err != nil || pending.Status != model.PaymentOrderPending || pending.SignedIn || pending.Email != "" || pending.Processing {
		t.Fatalf("an unpaid order must report pending and sign nobody in, got %+v, err = %v", pending, err)
	}

	if err := svc.captureGuestPayerEmail(order, stripeCompletedEvent("fresh@example.com")); err != nil {
		t.Fatal(err)
	}
	// 付款通知到了、还没入账：告诉浏览器钱已经付了，继续等。
	waiting, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, guestTestToken, LoginContext{})
	if err != nil || !waiting.Processing || waiting.SignedIn || waiting.Email != "" {
		t.Fatalf("a paid order that is not credited yet must report processing, got %+v, err = %v", waiting, err)
	}
	if _, err := svc.applyPaymentResult(guestPaymentProviderID, paidResult(order)); err != nil {
		t.Fatal(err)
	}
	first, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, guestTestToken, LoginContext{IP: "127.0.0.1"})
	if err != nil {
		t.Fatal(err)
	}
	if !first.SignedIn || first.Session == nil || first.Session.Session == "" || first.Email != "fresh@example.com" || !first.NeedsPassword {
		t.Fatalf("the paying browser must be signed in to the new account, got %+v", first)
	}
	signedIn, err := svc.authDomain().ForTenant(model.PlatformTenantID).CurrentUser(first.Session.Session)
	if err != nil || signedIn.Email != "fresh@example.com" {
		t.Fatalf("the session must belong to the new account, got %+v, err = %v", signedIn, err)
	}
	second, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, guestTestToken, LoginContext{})
	if err != nil || second.SignedIn || second.Session != nil || second.Status != model.PaymentOrderCredited || !second.NeedsPassword {
		t.Fatalf("the token must sign in only once, got %+v, err = %v", second, err)
	}

	// 新账号没有密码：付款的浏览器凭同一个凭证设第一个密码，只能设一次。
	if err := svc.SetGuestPaymentPassword(context.Background(), order.ID, strings.Repeat("b", 64), "first-password"); err == nil {
		t.Fatal("a wrong token must not set a password")
	}
	if err := svc.SetGuestPaymentPassword(context.Background(), order.ID, guestTestToken, "short"); err == nil {
		t.Fatal("a password under 8 characters must be rejected")
	}
	if err := svc.SetGuestPaymentPassword(context.Background(), order.ID, guestTestToken, "first-password"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.authDomain().ForTenant(model.PlatformTenantID).Login(auth.LoginRequest{Username: "fresh@example.com", Password: "first-password"}); err != nil {
		t.Fatalf("the new password must log in, err = %v", err)
	}
	if err := svc.SetGuestPaymentPassword(context.Background(), order.ID, guestTestToken, "second-password"); err == nil {
		t.Fatal("the token must not change a password that is already set")
	}
	after, err := svc.ClaimGuestPaymentOrder(context.Background(), order.ID, guestTestToken, LoginContext{})
	if err != nil || after.NeedsPassword {
		t.Fatalf("an account with a password no longer needs one, got %+v, err = %v", after, err)
	}
}

func TestGuestCheckoutOnlySellsCourseProducts(t *testing.T) {
	svc, db := newStudioTestService(t)
	db.Create(&model.TopupProduct{ID: "pack", Name: "充值", AmountFen: 29_900, CreditsMicrocredits: 29_900_000_000, Enabled: true, Currency: "MYR"})
	request := CreateGuestPaymentOrderRequest{IdempotencyKey: "k1", ProductID: "pack", GuestToken: guestTestToken}
	// 站点关闭新用户注册时，游客付款也不能用来开账号。
	if _, err := svc.CreateGuestPaymentOrder(context.Background(), request); err == nil || !strings.Contains(err.Error(), "暂未开放新用户注册") {
		t.Fatalf("guest checkout must follow the registration switch, err = %v", err)
	}
	db.Create(&model.SystemSetting{Key: "registration", ValueJSON: `{"enabled":true}`})
	if _, err := svc.CreateGuestPaymentOrder(context.Background(), request); err == nil || !strings.Contains(err.Error(), "需要先登录") {
		t.Fatalf("a normal top-up must require an account, err = %v", err)
	}
	request.ProductID, request.GuestToken = "course-599", "short"
	if _, err := svc.CreateGuestPaymentOrder(context.Background(), request); err == nil || !strings.Contains(err.Error(), "凭证") {
		t.Fatalf("a malformed token must be rejected, err = %v", err)
	}
	for _, product := range []model.TopupProduct{{ID: "course-599"}, {ID: "course-plan", PlanID: "pro"}, {ID: "course-members", MembersOnly: true}, {ID: "pack"}} {
		if got, want := guestCheckoutProduct(&product), product.ID == "course-599"; got != want {
			t.Errorf("guestCheckoutProduct(%s) = %v, want %v", product.ID, got, want)
		}
	}
}

func TestGuestOrdersDoNotShareThePurchaseLimit(t *testing.T) {
	svc, db := newStudioTestService(t)
	newGuestOrder(t, db, "g4", "")
	second := &model.PaymentOrder{ID: "g5", TenantID: model.PlatformTenantID, IdempotencyKey: "key-g5", MerchantOrderNo: "m-g5", ProductID: "course-599", ProviderID: guestPaymentProviderID,
		AmountFen: 59_900, Currency: "MYR", CreditsMicrocredits: 29_900_000_000, Status: model.PaymentOrderCreated, GuestTokenHash: auth.HashToken(guestTestToken), ExpiresAt: time.Now().Add(time.Hour)}
	if _, created, err := svc.repo.CreatePaymentOrderWithProductReservation(second); err != nil || !created {
		t.Fatalf("one visitor's unpaid order must not block another visitor, created = %v, err = %v", created, err)
	}
	// 没绑定账号的订单绝不能入账。
	db.Model(&model.PaymentOrder{}).Where("id = ?", "g5").Update("status", model.PaymentOrderPending)
	evidence := repository.PaymentEvidence{ProviderTradeNo: "pi_g5", ProviderStatus: "paid", AmountFen: 59_900, Currency: "MYR", PaidAt: time.Now()}
	if _, granted, err := svc.repo.CompletePaymentOrder(guestPaymentProviderID, "m-g5", evidence); !errors.Is(err, repository.ErrPaymentOrderStateConflict) || granted {
		t.Fatalf("an order without an account must never be credited, granted = %v, err = %v", granted, err)
	}
}
