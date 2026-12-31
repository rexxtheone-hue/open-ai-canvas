package app

import (
	"context"
	"testing"
	"time"

	"yingce/backend/internal/model"
)

func TestHiddenTopupProductStaysOutOfListButCanBeReadByID(t *testing.T) {
	svc, db := newStudioTestService(t)
	course := model.TopupProduct{ID: "course", Name: "实战课", AmountFen: 59_900, CreditsMicrocredits: 29_900_000_000, Enabled: true, Currency: "MYR",
		Hidden: true, AffiliateFixedFen: 10_000, SaleStrategy: model.TopupSaleStrategyPeriodic, PeriodDays: 3650, PeriodPurchaseLimit: 1}
	regular := model.TopupProduct{ID: "regular", Name: "充值", AmountFen: 29_900, CreditsMicrocredits: 30_500_000_000, Enabled: true, Currency: "MYR",
		SaleStrategy: model.TopupSaleStrategyUnlimited}
	for _, product := range []model.TopupProduct{course, regular} {
		if err := db.Create(&product).Error; err != nil {
			t.Fatal(err)
		}
	}
	buyer := &model.User{ID: "buyer", Username: "buyer", Role: model.UserRoleUser, Status: model.UserStatusActive}
	db.Create(buyer)

	for _, user := range []*model.User{nil, buyer} {
		products, err := svc.TopupProducts(context.Background(), user)
		if err != nil {
			t.Fatal(err)
		}
		if len(products) != 1 || products[0].ID != "regular" {
			t.Fatalf("hidden product must not be listed, got %+v", products)
		}
	}
	got, err := svc.TopupProductByID(context.Background(), nil, "course")
	if err != nil || got.ID != "course" || !got.CanPurchase {
		t.Fatalf("hidden product must be readable by id, got %+v, err = %v", got, err)
	}

	if err := db.Create(&model.PaymentOrder{ID: "o1", UserID: "buyer", IdempotencyKey: "o1", MerchantOrderNo: "m-o1", ProductID: "course", ProviderID: "stripe-checkout",
		AmountFen: 59_900, Currency: "MYR", CreditsMicrocredits: 29_900_000_000, Status: model.PaymentOrderCredited, CreatedAt: time.Now().Add(-time.Hour)}).Error; err != nil {
		t.Fatal(err)
	}
	got, err = svc.TopupProductByID(context.Background(), buyer, "course")
	if err != nil || got.CanPurchase || got.SaleStatus != "purchase_limit" {
		t.Fatalf("a buyer cannot buy the course twice, got %+v, err = %v", got, err)
	}
	db.Model(&model.TopupProduct{}).Where("id = ?", "course").Update("enabled", false)
	if _, err := svc.TopupProductByID(context.Background(), nil, "course"); err == nil {
		t.Fatal("a disabled product must not be readable")
	}
}

func TestTopupProductFixedAffiliateCommissionValidation(t *testing.T) {
	base := TopupProductRequest{Name: "实战课", AmountFen: 59_900, CreditsMicrocredits: 29_900_000_000, Currency: "MYR", Hidden: true}
	ok := base
	ok.AffiliateFixedFen = 10_000
	product, err := topupProductFromRequest("course", "admin", ok)
	if err != nil || !product.Hidden || product.AffiliateFixedFen != 10_000 {
		t.Fatalf("product = %+v, err = %v", product, err)
	}
	tooHigh := base
	tooHigh.AffiliateFixedFen = 60_000
	if _, err := topupProductFromRequest("course", "admin", tooHigh); err == nil {
		t.Fatal("fixed commission above the price must be rejected")
	}
	negative := base
	negative.AffiliateFixedFen = -1
	if _, err := topupProductFromRequest("course", "admin", negative); err == nil {
		t.Fatal("negative fixed commission must be rejected")
	}
}

func TestAffiliateFixedCommissionReplacesPercentage(t *testing.T) {
	svc, db := newPartnerTestService(t)
	if err := db.AutoMigrate(&model.TopupProduct{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	db.Create(&model.AffiliateAccount{UserID: "aff", Code: "CODE1234", CommissionRateBP: 1000, Status: model.AffiliateStatusActive, CreatedAt: now, UpdatedAt: now})
	db.Create(&model.AffiliateReferral{UserID: "buyer", AffiliateUserID: "aff", Code: "CODE1234", CreatedAt: now})
	db.Create(&model.TopupProduct{ID: "course", Name: "实战课", AmountFen: 59_900, Currency: "MYR", CreditsMicrocredits: 29_900_000_000, Enabled: true, Hidden: true, AffiliateFixedFen: 10_000})
	db.Create(&model.TopupProduct{ID: "pack", Name: "充值", AmountFen: 29_900, Currency: "MYR", CreditsMicrocredits: 29_900_000_000, Enabled: true})

	paidAt := time.Now()
	courseOrder := &model.PaymentOrder{ID: "o-course", UserID: "buyer", ProductID: "course", AmountFen: 59_900, Currency: "MYR", Status: model.PaymentOrderCredited, ProviderPaidAt: &paidAt}
	svc.recordAffiliateCommission(courseOrder)
	svc.recordAffiliateCommission(courseOrder)
	svc.recordAffiliateCommission(&model.PaymentOrder{ID: "o-pack", UserID: "buyer", ProductID: "pack", AmountFen: 29_900, Currency: "MYR", Status: model.PaymentOrderCredited, ProviderPaidAt: &paidAt})

	var commissions []model.AffiliateCommission
	db.Order("payment_order_id asc").Find(&commissions)
	if len(commissions) != 2 {
		t.Fatalf("want one commission per order, got %+v", commissions)
	}
	if commissions[0].PaymentOrderID != "o-course" || commissions[0].AmountFen != 10_000 || commissions[0].RateBP != 0 {
		t.Fatalf("course order must pay the fixed RM100 only, got %+v", commissions[0])
	}
	if commissions[1].PaymentOrderID != "o-pack" || commissions[1].AmountFen != 2_990 || commissions[1].RateBP != 1000 {
		t.Fatalf("a normal top-up must still pay 10%%, got %+v", commissions[1])
	}
}

func TestCreateTopupProductWithFixedID(t *testing.T) {
	svc, db := newStudioTestService(t)
	admin := &model.User{ID: "admin", Username: "admin", Role: model.UserRoleAdmin, Status: model.UserStatusActive}
	db.Create(admin)
	request := TopupProductRequest{ID: "course-599", Name: "实战课", AmountFen: 59_900, CreditsMicrocredits: 29_900_000_000, Currency: "MYR", Enabled: true, Hidden: true}

	product, err := svc.CreateTopupProduct(admin, request)
	if err != nil || product.ID != "course-599" {
		t.Fatalf("product = %+v, err = %v", product, err)
	}
	if _, err := svc.CreateTopupProduct(admin, request); err == nil {
		t.Fatal("the same id must not be used twice")
	}
	request.ID = "Course 599"
	if _, err := svc.CreateTopupProduct(admin, request); err == nil {
		t.Fatal("an id with spaces or capitals must be rejected")
	}
	request.ID = ""
	generated, err := svc.CreateTopupProduct(admin, request)
	if err != nil || generated.ID == "" || generated.ID == "course-599" {
		t.Fatalf("an empty id must be generated, got %+v, err = %v", generated, err)
	}
}

func TestAgencyAccountsStayOutOfAffiliate(t *testing.T) {
	svc, db := newPartnerTestService(t)
	if err := db.AutoMigrate(&model.TopupProduct{}); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	db.Create(&model.AgencyClient{ID: "client", Name: "Agency"})
	db.Create(&model.AgencyClientMember{UserID: "agency-user", ClientID: "client", Role: "owner"})
	db.Create(&model.AgencyClientMember{UserID: "agency-aff", ClientID: "client", Role: "staff"})

	if _, err := svc.SubmitPartnerApplication(&model.User{ID: "agency-user"}, PartnerApplicationRequest{Kind: model.PartnerKindAffiliate, Message: "我想在自己的社群里推广这个平台"}); err == nil {
		t.Fatal("an agency account must not apply to be an affiliate")
	}
	if err := svc.grantPartnerKind("agency-user", model.PartnerKindAffiliate, 0, now); err == nil {
		t.Fatal("an agency account must not be approved as an affiliate")
	}
	if _, err := svc.SubmitPartnerApplication(&model.User{ID: "normal"}, PartnerApplicationRequest{Kind: model.PartnerKindAffiliate, Message: "我想在自己的社群里推广这个平台"}); err != nil {
		t.Fatalf("a normal account can still apply: %v", err)
	}

	db.Create(&model.AffiliateAccount{UserID: "aff", Code: "CODE1234", CommissionRateBP: 1000, Status: model.AffiliateStatusActive, CreatedAt: now, UpdatedAt: now})
	db.Create(&model.AffiliateAccount{UserID: "agency-aff", Code: "CODE5678", CommissionRateBP: 1000, Status: model.AffiliateStatusActive, CreatedAt: now, UpdatedAt: now})
	db.Create(&model.AffiliateReferral{UserID: "buyer", AffiliateUserID: "aff", Code: "CODE1234", CreatedAt: now})
	db.Create(&model.AffiliateReferral{UserID: "buyer2", AffiliateUserID: "agency-aff", Code: "CODE5678", CreatedAt: now})
	db.Create(&model.AffiliateReferral{UserID: "agency-user", AffiliateUserID: "aff", Code: "CODE1234", CreatedAt: now})

	paidAt := time.Now()
	svc.recordAffiliateCommission(&model.PaymentOrder{ID: "o-wallet", UserID: "buyer", WalletID: "wallet", AmountFen: 100_000, Currency: "MYR", Status: model.PaymentOrderCredited, ProviderPaidAt: &paidAt})
	svc.recordAffiliateCommission(&model.PaymentOrder{ID: "o-agency-aff", UserID: "buyer2", AmountFen: 100_000, Currency: "MYR", Status: model.PaymentOrderCredited, ProviderPaidAt: &paidAt})
	svc.recordAffiliateCommission(&model.PaymentOrder{ID: "o-agency-buyer", UserID: "agency-user", AmountFen: 100_000, Currency: "MYR", Status: model.PaymentOrderCredited, ProviderPaidAt: &paidAt})
	svc.recordAffiliateCommission(&model.PaymentOrder{ID: "o-normal", UserID: "buyer", AmountFen: 100_000, Currency: "MYR", Status: model.PaymentOrderCredited, ProviderPaidAt: &paidAt})

	var commissions []model.AffiliateCommission
	db.Find(&commissions)
	if len(commissions) != 1 || commissions[0].PaymentOrderID != "o-normal" || commissions[0].AmountFen != 10_000 {
		t.Fatalf("only the normal top-up may pay a commission, got %+v", commissions)
	}
}

func TestCheckoutLabelsNameTheCourse(t *testing.T) {
	name, _ := checkoutLabels("OmniMuse", &model.TopupProduct{ID: "course-599"}, "", 0, 29_900_000_000)
	if name != "OmniMuse Course & 29,900 Credit" {
		t.Fatalf("course checkout name = %q", name)
	}
	name, detail := checkoutLabels("OmniMuse", &model.TopupProduct{ID: "pack"}, "", 0, 1_000_000_000)
	if name != "OmniMuse 1,000 credits" || detail != "One-time credit top-up. Credits never expire." {
		t.Fatalf("a normal top-up keeps its labels, got %q / %q", name, detail)
	}
}
