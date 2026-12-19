package app

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/gorm"
)

type agencyFixture struct {
	svc                     *Service
	db                      *gorm.DB
	admin, owner, staff, us *model.User
	source, target          model.ChannelModel
	client                  *AgencyClientSummary
}

const rm = model.AgencyMicrocreditsPerRinggit

func rmPtr(value float64) *int64 {
	amount := int64(value*1_000_000+0.5) * (rm / 1_000_000)
	return &amount
}

// newAgencyFixture：一个视频模型（768p 默认先走备用线路再走自己，1440p 没有路由）、一个图片模型、
// 一家 RM10 余额的公司（负责人 + 员工）和一个普通用户；每个人自己都有 1000 积分。
func newAgencyFixture(t *testing.T) agencyFixture {
	t.Helper()
	svc, db := newStudioTestService(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	profile, err := json.Marshal(DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceMiniMaxVideo), "MiniMax-H3"))
	must(err)
	must(db.Create(&model.ModelChannel{ID: "main", Scope: model.ChannelScopeSystem, Enabled: true, Name: "Cloudwise", APIFormat: "legacy"}).Error)
	must(db.Create(&model.ModelChannel{ID: "backup", Scope: model.ChannelScopeSystem, Enabled: true, Name: "TokenHub", APIFormat: "legacy"}).Error)
	f := agencyFixture{svc: svc, db: db}
	f.target = model.ChannelModel{ID: "target", ChannelID: "backup", ModelKey: "target-model", ProviderModelKey: "target-provider", Capability: "video", Protocol: model.ChannelInterfaceMiniMaxVideo, Enabled: true, RouteOnly: true, CapabilityConfigJSON: string(profile)}
	f.source = model.ChannelModel{ID: "source", ChannelID: "main", ModelKey: "source-model", ChannelLabel: "Hero Video", ProviderModelKey: "source-provider", Capability: "video", Protocol: model.ChannelInterfaceMiniMaxVideo, Enabled: true, CapabilityConfigJSON: string(profile),
		RouteRules: []model.ChannelModelRouteRule{{Resolutions: []string{"768p"}, Targets: []string{"target", channelRouteSelf}}}}
	must(db.Create(&f.target).Error)
	must(db.Create(&f.source).Error)
	must(db.Create(&model.ChannelModel{ID: "image", ChannelID: "main", ModelKey: "img", ChannelLabel: "Image", Capability: "image", Protocol: model.ChannelInterfaceOpenAIImage, Enabled: true, PriceConfigured: true}).Error)
	tier := func(id, modelID, selector, mode string, unit, cost int64) {
		row := model.ChannelModelPriceTier{ID: id, ChannelModelID: modelID, SelectorKey: selector, SelectorJSON: selector, Resolution: "*", BillingMode: mode, UnitPriceMicrocredits: unit, Enabled: true, PriceConfigured: true}
		row.CostPricing.Configured, row.CostPricing.UnitPriceMicrocredits = cost > 0, cost
		row.Surcharge.VideoSecondPriceMicrocredits = unit / 2
		must(db.Create(&row).Error)
	}
	tier("s768", "source", `{"vquality":"768p"}`, "per_second", 50_000_000, 30_000_000)
	tier("s1440", "source", `{"vquality":"1440p"}`, "per_second", 90_000_000, 60_000_000)
	tier("t768", "target", `{"vquality":"768p"}`, "per_second", 1, 20_000_000)
	must(db.Create(&model.ChannelModelPriceTier{ID: "img", ChannelModelID: "image", SelectorKey: "{}", SelectorJSON: "{}", Resolution: "*", BillingMode: "fixed_request", UnitPriceMicrocredits: 5_000_000, Enabled: true, PriceConfigured: true}).Error)
	user := func(id string, role model.UserRole) *model.User {
		item := &model.User{ID: id, TenantID: model.PlatformTenantID, Username: id, Email: id + "@example.com", Role: role, Status: model.UserStatusActive}
		must(db.Create(item).Error)
		must(db.Create(&model.CreditAccount{UserID: id, AvailableMicrocredits: 1_000_000_000}).Error)
		return item
	}
	f.admin, f.owner, f.staff, f.us = user("root", model.UserRoleAdmin), user("owner", model.UserRoleUser), user("staff", model.UserRoleUser), user("plain", model.UserRoleUser)
	f.client, err = svc.AdminCreateAgencyClient(f.admin, AgencyClientRequest{Name: "ACME", OwnerAccount: "owner@example.com"})
	must(err)
	_, err = svc.AdminAddAgencyMember(f.admin, f.client.ID, AgencyMemberRequest{Account: "staff"})
	must(err)
	for range 2 { // 同一个幂等键重复提交只入账一次
		_, err = svc.AdminAgencyTopup(f.admin, f.client.ID, AgencyTopupRequest{AmountSen: 1000, IdempotencyKey: "first"})
		must(err)
	}
	return f
}

func (f agencyFixture) setPrice(t *testing.T, selector string, unit *int64, channels *[]string) {
	t.Helper()
	if err := f.svc.AdminSaveAgencyPrices(f.admin, f.client.ID, []model.AgencyClientPrice{{ChannelModelID: "source", SelectorKey: selector, UnitPriceMicrocredits: unit, Channels: channels}}); err != nil {
		t.Fatal(err)
	}
}

func (f agencyFixture) order(t *testing.T, userID, resolution string, seconds int) (*model.BillingOrder, map[string]any, error) {
	t.Helper()
	return f.orderModel(t, userID, "source-model", resolution, seconds)
}

func (f agencyFixture) orderModel(t *testing.T, userID, modelKey, resolution string, seconds int) (*model.BillingOrder, map[string]any, error) {
	t.Helper()
	input, err := f.svc.resolveSystemChannelModelSelection(map[string]any{"mode": "video", "config": map[string]any{"channelId": "main", "model": modelKey, "vquality": resolution, "videoSeconds": seconds}}, "canvas_video", "text_to_video")
	if err != nil {
		t.Fatal(err)
	}
	order, err := f.svc.taskBillingOrder(userID, &model.Task{ID: newID(), Type: "canvas_video", Operation: "text_to_video"}, input)
	return order, input, err
}

func (f agencyFixture) account(t *testing.T, id string) model.CreditAccount {
	t.Helper()
	account, err := f.svc.repo.CreditAccount(id)
	if err != nil {
		t.Fatal(err)
	}
	return *account
}

func TestAgencyPaysCompanyWalletAtOwnPrice(t *testing.T) {
	f := newAgencyFixture(t)
	if got := f.account(t, f.client.ID).AvailableMicrocredits; got != 10*rm {
		t.Fatalf("company balance = %d, want RM10 once", got)
	}
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.378), nil)

	order, input, err := f.order(t, "staff", "768p", 6)
	if err != nil {
		t.Fatal(err)
	}
	if order.WalletID != f.client.ID || order.AmountMicrocredits != *rmPtr(2.268) {
		t.Fatalf("agency order wallet=%q amount=%d", order.WalletID, order.AmountMicrocredits)
	}
	if targets, _ := channelRouteState(input["config"].(map[string]any)); strings.Join(targets, ",") != "target,source" {
		t.Fatalf("default route must stay: %v", targets)
	}
	if err := f.svc.repo.ReserveBillingOrder(order); err != nil {
		t.Fatal(err)
	}
	if wallet := f.account(t, f.client.ID); wallet.AvailableMicrocredits != 10*rm-order.AmountMicrocredits || wallet.ReservedMicrocredits != order.AmountMicrocredits {
		t.Fatalf("reserve must hit the company wallet: %#v", wallet)
	}
	if err := f.svc.SettleBilling(order.ID, "done"); err != nil {
		t.Fatal(err)
	}
	second, _, err := f.order(t, "owner", "768p", 6)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.repo.ReserveBillingOrder(second); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.RefundBilling(second.ID, "failed"); err != nil {
		t.Fatal(err)
	}
	if wallet := f.account(t, f.client.ID); wallet.AvailableMicrocredits != 10*rm-*rmPtr(2.268) || wallet.ReservedMicrocredits != 0 {
		t.Fatalf("settled once and refunded once: %#v", wallet)
	}
	for _, id := range []string{"staff", "owner"} {
		if account := f.account(t, id); account.AvailableMicrocredits != 1_000_000_000 || account.ReservedMicrocredits != 0 {
			t.Fatalf("%s personal credits were touched: %#v", id, account)
		}
	}

	// 余额不够时拒绝，提示找负责人。
	big, _, err := f.order(t, "staff", "768p", 10)
	if err != nil {
		t.Fatal(err)
	}
	for range 3 {
		big.ID, big.IdempotencyKey = newID(), newID()
		err = f.svc.repo.ReserveBillingOrder(big)
	}
	if err == nil || !strings.Contains(insufficientCreditsError(big).Error(), "公司余额不足") {
		t.Fatalf("overspending the company wallet must fail, err=%v", err)
	}

	// 普通用户完全不变。
	plain, _, err := f.order(t, "plain", "768p", 6)
	if err != nil || plain.WalletID != "" || plain.AmountMicrocredits != 300_000_000 {
		t.Fatalf("ordinary order changed: %#v err=%v", plain, err)
	}
}

func TestAgencyOnlySeesPricedSpecsAndOpenRoutes(t *testing.T) {
	f := newAgencyFixture(t)
	if _, _, err := f.order(t, "staff", "768p", 6); err == nil {
		t.Fatal("unpriced video specs must be closed")
	}
	videoResolutions := func(userID string) (map[string]int64, any) {
		catalog, err := f.svc.ModelCatalogForViewer(model.PlatformTenantID, nil, false, userID)
		if err != nil {
			t.Fatal(err)
		}
		prices, resolutions := map[string]int64{}, any(nil)
		for _, channel := range catalog.Channels {
			for _, item := range channel.Models {
				if item.ID != "source" {
					continue
				}
				resolutions = item.CapabilityConfig["video"].(map[string]any)["resolutions"]
				for _, tier := range item.PriceTiers {
					prices[tier.Selector["vquality"]] = tier.UnitPriceMicrocredits
				}
			}
		}
		return prices, resolutions
	}
	if prices, _ := videoResolutions("staff"); len(prices) != 0 {
		t.Fatalf("unpriced model must be hidden: %v", prices)
	}

	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), nil)
	prices, resolutions := videoResolutions("staff")
	if len(prices) != 1 || prices["768p"] != *rmPtr(0.4) {
		t.Fatalf("agency catalog prices = %v", prices)
	}
	if list, _ := resolutions.([]any); len(list) != 1 {
		t.Fatalf("only open resolutions may be offered: %v", resolutions)
	}
	if prices, _ := videoResolutions("plain"); len(prices) != 2 || prices["768p"] != 50_000_000 {
		t.Fatalf("ordinary catalog changed: %v", prices)
	}

	// 只开模型自己：备用线路不再走。只开备用：自己不兜底。全部关掉：这个规格看不到也用不了。
	for _, item := range []struct {
		channels []string
		want     string
	}{{[]string{"source"}, "source"}, {[]string{"target"}, "target"}, {[]string{"source", "target"}, "target,source"}} {
		channels := item.channels
		f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), &channels)
		_, input, err := f.order(t, "staff", "768p", 6)
		if err != nil {
			t.Fatal(err)
		}
		if targets, index := channelRouteState(input["config"].(map[string]any)); strings.Join(targets, ",") != item.want || index != 0 {
			t.Fatalf("channels %v: route = %v", item.channels, targets)
		}
	}
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), &[]string{})
	if _, _, err := f.order(t, "staff", "768p", 6); err == nil {
		t.Fatal("a spec with every route closed must be rejected")
	}
	if prices, _ := videoResolutions("staff"); len(prices) != 0 {
		t.Fatalf("a spec with every route closed must be hidden: %v", prices)
	}
	if _, input, err := f.order(t, "plain", "768p", 6); err != nil {
		t.Fatal(err)
	} else if targets, _ := channelRouteState(input["config"].(map[string]any)); strings.Join(targets, ",") != "target,source" {
		t.Fatalf("agency switches must not affect others: %v", targets)
	}
	if err := f.svc.AdminSaveAgencyPrices(f.admin, f.client.ID, []model.AgencyClientPrice{{ChannelModelID: "source", SelectorKey: `{"vquality":"768p"}`, UnitPriceMicrocredits: rmPtr(0.4), Channels: &[]string{"image"}}}); err == nil {
		t.Fatal("unrelated routes must be rejected")
	}
}

func TestAgencyRetryFollowsCurrentSwitches(t *testing.T) {
	f := newAgencyFixture(t)
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), nil)
	_, input, err := f.order(t, "staff", "768p", 6)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(input)
	task := model.Task{ID: "retry", UserID: "staff", Type: "canvas_video", Operation: "text_to_video", Status: model.TaskStatusFailed, Error: "upstream 500", InputJSON: string(raw)}
	if err := f.db.Create(&task).Error; err != nil {
		t.Fatal(err)
	}
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.5), &[]string{"source"})
	if _, err := f.svc.RetryTask("staff", "retry"); err != nil {
		t.Fatal(err)
	}
	stored, err := f.svc.repo.Task("retry")
	if err != nil {
		t.Fatal(err)
	}
	var after map[string]any
	_ = json.Unmarshal([]byte(stored.InputJSON), &after)
	if targets, _ := channelRouteState(after["config"].(map[string]any)); strings.Join(targets, ",") != "source" {
		t.Fatalf("retry must use the current switches: %v", targets)
	}
	order, err := f.svc.repo.BillingOrder(stored.BillingOrderID)
	if err != nil || order.WalletID != f.client.ID || order.AmountMicrocredits != 3*rm {
		t.Fatalf("retry order = %#v err=%v", order, err)
	}
}

func TestAgencyReferenceSecondsAndOrdinaryModels(t *testing.T) {
	f := newAgencyFixture(t)
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), nil)
	order := &model.BillingOrder{ChannelModelID: "source", PriceTierID: "s768", PriceSelectorJSON: `{"vquality":"768p"}`, Capability: "video", BillingMode: "per_second", Quantity: 5}
	order.SurchargeVideoSeconds = 4
	if err := f.svc.priceAgencyOrder(order, f.client.ID); err != nil {
		t.Fatal(err)
	}
	// 平台参考秒价是输出秒价的一半：5 × 0.40 + 4 × 0.20 = RM2.80。
	if order.AmountMicrocredits != *rmPtr(2.8) || order.SurchargeMicrocredits != *rmPtr(0.8) {
		t.Fatalf("reference seconds: amount=%d surcharge=%d", order.AmountMicrocredits, order.SurchargeMicrocredits)
	}
	image, err := f.svc.ReserveProxyBillingWithBody("staff", "main", "img", "image", "test", "img-1", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	if image.WalletID != f.client.ID || image.AmountMicrocredits != 4_545_041 {
		t.Fatalf("5 credits without a company price must cost the regular user price from the company: %#v", image)
	}
	quote, err := f.svc.QuoteChannelModel(ChannelModelQuoteRequest{ChannelID: "main", ModelKey: "source-model", ViewerID: "staff", Intent: ModelRequestIntent{Capability: "video", Options: map[string]any{"vquality": "768p", "videoSeconds": 6}}})
	if err != nil || quote.AmountMicrocredits != *rmPtr(2.4) {
		t.Fatalf("quote = %#v err=%v", quote, err)
	}
	if _, err := f.svc.QuoteChannelModel(ChannelModelQuoteRequest{ChannelID: "main", ModelKey: "source-model", ViewerID: "staff", Intent: ModelRequestIntent{Capability: "video", Options: map[string]any{"vquality": "1440p", "videoSeconds": 6}}}); err == nil {
		t.Fatal("unpriced specs must not be quoted")
	}
}

func TestAgencyLimitsRolesAndStatement(t *testing.T) {
	f := newAgencyFixture(t)
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.5), nil)
	if _, err := f.svc.SetMyAgencyMemberLimit(f.staff, "staff", 0); err == nil {
		t.Fatal("staff must not change limits")
	}
	if _, err := f.svc.SetMyAgencyMemberLimit(f.owner, "staff", 5*rm); err != nil {
		t.Fatal(err)
	}
	order, _, err := f.order(t, "staff", "768p", 6)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.svc.repo.ReserveBillingOrder(order); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.SettleBilling(order.ID, "done"); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.order(t, "staff", "768p", 6); err == nil || !strings.Contains(err.Error(), "RM5.00") {
		t.Fatalf("monthly limit must block: %v", err)
	}
	if _, _, err := f.order(t, "owner", "768p", 6); err != nil {
		t.Fatalf("the limit is per member: %v", err)
	}

	staffWallet, err := f.svc.Wallet(f.staff, "", 1, 20)
	if err != nil {
		t.Fatal(err)
	}
	if !staffWallet.Agency.BalanceHidden || staffWallet.Account.AvailableMicrocredits != 0 || staffWallet.Account.UserID != "staff" || staffWallet.Agency.MonthSpentMicrocredits != 3*rm || staffWallet.Total != 1 {
		t.Fatalf("staff wallet = %#v agency=%#v", staffWallet, staffWallet.Agency)
	}
	for _, entry := range staffWallet.Entries {
		if entry.ChannelID != "" || entry.AvailableAfterMicrocredits != 0 {
			t.Fatalf("staff ledger leaks company data: %#v", entry)
		}
	}
	ownerWallet, err := f.svc.Wallet(f.owner, "", 1, 20)
	if err != nil || ownerWallet.Account.AvailableMicrocredits != 7*rm || ownerWallet.Agency.BalanceHidden {
		t.Fatalf("owner wallet = %#v err=%v", ownerWallet, err)
	}
	plainWallet, err := f.svc.Wallet(f.us, "", 1, 20)
	if err != nil || plainWallet.Agency != nil || plainWallet.Account.AvailableMicrocredits != 1_000_000_000 {
		t.Fatalf("ordinary wallet changed: %#v err=%v", plainWallet, err)
	}

	statement, err := f.svc.MyAgencyStatement(f.owner, "")
	if err != nil || len(statement.Lines) != 1 || statement.TotalMicrocredits != 3*rm || statement.TopupMicrocredits != 10*rm {
		t.Fatalf("owner statement = %#v err=%v", statement, err)
	}
	if line := statement.Lines[0]; line.ModelName != "Hero Video" || line.Username != "staff" || line.Jobs != 1 || line.Quantity != 6 || line.Selector["vquality"] != "768p" {
		t.Fatalf("statement line = %#v", line)
	}
	if csv, err := AgencyStatementCSV(statement); err != nil || !strings.Contains(string(csv), "Hero Video,768p,1,6,3.0000") {
		t.Fatalf("csv = %q err=%v", csv, err)
	}
	if own, err := f.svc.MyAgencyStatement(f.staff, ""); err != nil || own.TopupMicrocredits != 0 || len(own.Lines) != 1 {
		t.Fatalf("staff statement = %#v err=%v", own, err)
	}
	if empty, err := f.svc.AdminAgencyStatement(f.admin, f.client.ID, time.Now().AddDate(0, -2, 0).Format("2006-01")); err != nil || len(empty.Lines) != 0 {
		t.Fatalf("other months must be empty: %#v err=%v", empty, err)
	}

	for name, call := range map[string]func() error{
		"redeem":    func() error { _, err := f.svc.RedeemCredits(f.staff, strings.Repeat("a", 32), ""); return err },
		"checkin":   func() error { _, _, err := f.svc.CheckinCredits(f.owner); return err },
		"list":      func() error { _, err := f.svc.AdminAgencyClients(f.owner); return err },
		"statement": func() error { _, err := f.svc.MyAgencyStatement(f.us, ""); return err },
		"add admin": func() error {
			_, err := f.svc.AdminAddAgencyMember(f.admin, f.client.ID, AgencyMemberRequest{Account: "root"})
			return err
		},
		"add twice": func() error {
			_, err := f.svc.AdminAddAgencyMember(f.admin, f.client.ID, AgencyMemberRequest{Account: "staff"})
			return err
		},
		"no reason": func() error {
			_, err := f.svc.AdminAgencyTopup(f.admin, f.client.ID, AgencyTopupRequest{AmountSen: -100})
			return err
		},
		"over-debit": func() error {
			_, err := f.svc.AdminAgencyTopup(f.admin, f.client.ID, AgencyTopupRequest{AmountSen: -100_000, Note: "x"})
			return err
		},
	} {
		if call() == nil {
			t.Errorf("%s must be rejected", name)
		}
	}

	if _, err := f.svc.AdminUpdateAgencyClient(f.admin, f.client.ID, AgencyClientRequest{Name: "ACME", Status: model.AgencyClientDisabled}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.order(t, "owner", "768p", 6); err == nil {
		t.Fatal("a disabled company must not generate")
	}
}

func TestAgencyPriceSheetListsRoutesAndCosts(t *testing.T) {
	f := newAgencyFixture(t)
	if _, err := f.svc.AdminSaveAgencyReference(f.admin, model.AgencyPriceReference{ChannelModelID: "source", SelectorKey: `{"vquality":"768p"}`, OfficialMicrocredits: rmPtr(0.6)}); err != nil {
		t.Fatal(err)
	}
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), nil)
	models, err := f.svc.AdminAgencyPrices(f.admin, f.client.ID)
	if err != nil || len(models) != 1 || models[0].Name != "Hero Video" || len(models[0].Rows) != 2 {
		t.Fatalf("models = %#v err=%v", models, err)
	}
	for _, row := range models[0].Rows {
		switch row.Selector["vquality"] {
		case "768p":
			if row.OfficialMicrocredits == nil || *row.UnitPriceMicrocredits != *rmPtr(0.4) || len(row.Options) != 2 || row.Options[0].Supplier != "Tencent" || *row.Options[0].CostMicrocredits != 20_000_000 || row.Options[1].Supplier != "Cloudwise" || !row.Options[1].Default {
				t.Fatalf("768p row = %#v", row)
			}
		case "1440p":
			if row.UnitPriceMicrocredits != nil || len(row.Options) != 1 || row.Options[0].ChannelModelID != "source" {
				t.Fatalf("1440p row = %#v", row)
			}
		}
	}
	copied, err := f.svc.AdminCreateAgencyClient(f.admin, AgencyClientRequest{Name: "Second", CopyFrom: f.client.ID})
	if err != nil || copied.PricedSpecs != 1 || copied.AvailableMicrocredits != 0 {
		t.Fatalf("copied client = %#v err=%v", copied, err)
	}
}

// 图片、音频可以填公司价：填了按公司价收，不填按积分面值收。
func TestAgencyImagePriceIsOptional(t *testing.T) {
	f := newAgencyFixture(t)
	profile, err := json.Marshal(DefaultModelCapabilityConfigForModel(string(model.ChannelInterfaceOpenAIImage), "gpt-image-1"))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.db.Model(&model.ChannelModel{}).Where("id = ?", "image").Update("capability_config_json", string(profile)).Error; err != nil {
		t.Fatal(err)
	}
	f.setPrice(t, `{"vquality":"768p"}`, rmPtr(0.4), nil)
	models, err := f.svc.AdminAgencyPrices(f.admin, f.client.ID)
	if err != nil {
		t.Fatal(err)
	}
	var image *AgencyPriceRow
	for _, item := range models {
		for index := range item.Rows {
			if item.Rows[index].ChannelModelID == "image" {
				image = &item.Rows[index]
			} else if item.Rows[index].Optional {
				t.Fatalf("video generation must need a price: %#v", item.Rows[index])
			}
		}
	}
	if image == nil || !image.Optional || image.Capability != "image" || image.RetailMicrocredits != 5_000_000 {
		t.Fatalf("image row = %#v", image)
	}
	// 没填公司价：按普通用户最便宜的充值价收（标价 × 999 ÷ 1099），目录里显示的也是这个价。
	blank, err := f.svc.ReserveProxyBillingWithBody("staff", "main", "img", "image", "test", "img-blank", 1, nil)
	if err != nil || blank.WalletID != f.client.ID || blank.AmountMicrocredits != 4_545_041 || blank.UnitPriceMicrocredits != 4_545_041 {
		t.Fatalf("a blank image price: %#v err=%v", blank, err)
	}
	listed, err := f.svc.ModelCatalogForViewer(model.PlatformTenantID, nil, false, "staff")
	if err != nil {
		t.Fatal(err)
	}
	for _, channel := range listed.Channels {
		for _, item := range channel.Models {
			if item.ID == "image" && (len(item.PriceTiers) != 1 || item.PriceTiers[0].UnitPriceMicrocredits != 4_545_041) {
				t.Fatalf("blank image price in the catalog: %#v", item.PriceTiers)
			}
		}
	}
	if err := f.svc.AdminSaveAgencyPrices(f.admin, f.client.ID, []model.AgencyClientPrice{{ChannelModelID: "image", SelectorKey: "{}", UnitPriceMicrocredits: rmPtr(0.03)}}); err != nil {
		t.Fatal(err)
	}
	order, err := f.svc.ReserveProxyBillingWithBody("staff", "main", "img", "image", "test", "img-priced", 1, nil)
	if err != nil || order.WalletID != f.client.ID || order.AmountMicrocredits != *rmPtr(0.03) {
		t.Fatalf("an image at RM0.03: %#v err=%v", order, err)
	}
	catalog, err := f.svc.ModelCatalogForViewer(model.PlatformTenantID, nil, false, "staff")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, channel := range catalog.Channels {
		for _, item := range channel.Models {
			if item.ID == "image" {
				found = len(item.PriceTiers) == 1 && item.PriceTiers[0].UnitPriceMicrocredits == *rmPtr(0.03)
			}
		}
	}
	if !found {
		t.Fatalf("agency member must see the company image price: %#v", catalog.Channels)
	}
}

// 模型自己的线路停用后（Kling v4 整条换到 tack2ai），定价页只列还在用的线路。
func TestAgencyPriceSheetHidesRetiredSelfRoute(t *testing.T) {
	f := newAgencyFixture(t)
	f.source.RouteRules = []model.ChannelModelRouteRule{{Resolutions: []string{"768p"}, Targets: []string{"target"}, SelfRetired: true}}
	if err := f.db.Save(&f.source).Error; err != nil {
		t.Fatal(err)
	}
	models, err := f.svc.AdminAgencyPrices(f.admin, f.client.ID)
	if err != nil || len(models) != 1 {
		t.Fatalf("models = %#v err=%v", models, err)
	}
	for _, row := range models[0].Rows {
		if row.Selector["vquality"] == "768p" && (len(row.Options) != 1 || row.Options[0].ChannelModelID != "target") {
			t.Fatalf("768p options = %#v", row.Options)
		}
	}
	if err := f.svc.AdminSaveAgencyPrices(f.admin, f.client.ID, []model.AgencyClientPrice{{ChannelModelID: "source", SelectorKey: `{"vquality":"768p"}`, UnitPriceMicrocredits: rmPtr(0.4), Channels: &[]string{"source"}}}); err == nil {
		t.Fatal("停用的线路不应能再选")
	}
}

// 只给代理的模型（Seedance NSFW 版）：普通用户和管理员看不到也不能下单，代理填了价才看到；成本和原模型一起改。
func TestAgencyOnlyModel(t *testing.T) {
	f := newAgencyFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	nsfw := f.source
	nsfw.ID, nsfw.ModelKey, nsfw.ChannelLabel, nsfw.AgencyOnly, nsfw.PriceTiers = "nsfw", "source-model-nsfw", "Hero Video - NSFW", true, nil
	must(f.db.Create(&nsfw).Error)
	selector := `{"vquality":"768p"}`
	must(f.db.Create(&model.ChannelModelPriceTier{ID: "n768", ChannelModelID: "nsfw", SelectorKey: selector, SelectorJSON: selector, Resolution: "*", BillingMode: "per_second", UnitPriceMicrocredits: 50_000_000, Enabled: true, PriceConfigured: true}).Error)

	visible := func(user string, admin bool) bool {
		t.Helper()
		catalog, err := f.svc.ModelCatalogForViewer("", nil, admin, user)
		must(err)
		for _, channel := range catalog.Channels {
			for _, item := range channel.Models {
				if item.ID == "nsfw" {
					return true
				}
			}
		}
		return false
	}
	if visible(f.us.ID, false) || visible(f.admin.ID, true) || visible("staff", false) {
		t.Fatal("没填价之前谁都不该看到")
	}
	must(f.svc.AdminSaveAgencyPrices(f.admin, f.client.ID, []model.AgencyClientPrice{{ChannelModelID: "nsfw", SelectorKey: selector, UnitPriceMicrocredits: rmPtr(0.5)}}))
	if visible(f.us.ID, false) || visible(f.admin.ID, true) || !visible("staff", false) {
		t.Fatal("只有代理看得到")
	}
	for _, user := range []string{f.us.ID, f.admin.ID} {
		if _, _, err := f.orderModel(t, user, "source-model-nsfw", "768p", 5); err == nil {
			t.Fatalf("%s 不该能下单", user)
		}
		if err := f.svc.quoteAgencyOrder(user, &model.BillingOrder{ChannelModelID: "nsfw"}, nil); err == nil {
			t.Fatalf("%s 不该能报价", user)
		}
	}
	billed, _, err := f.orderModel(t, "staff", "source-model-nsfw", "768p", 5)
	must(err)
	if billed.WalletID != f.client.ID || billed.AmountMicrocredits != *rmPtr(2.5) {
		t.Fatalf("order = %#v", billed)
	}

	must(f.db.Create(&model.Task{ID: "nsfw-done", UserID: "staff", Type: "canvas_video", WorkbenchKind: model.StudioKindVideo, Status: model.TaskStatusSucceeded, Model: "main::source-model-nsfw", InputJSON: `{}`, ResultJSON: `{"videos":[{"storageKey":"resource:r"}]}`}).Error)
	if _, err := f.svc.PublishStudioWork("staff", "nsfw-done", StudioPublishInput{Title: "x"}); err == nil || !strings.Contains(err.Error(), "NSFW") {
		t.Fatalf("NSFW 作品不能发布到公开社区：%v", err)
	}

	changed, err := f.svc.AdminSaveAgencyReference(f.admin, model.AgencyPriceReference{ChannelModelID: "source", SelectorKey: selector, CostMicrocredits: rmPtr(0.21)})
	must(err)
	if len(changed) != 2 {
		t.Fatalf("同一个上游模型要一起改：%v", changed)
	}
	models, err := f.svc.AdminAgencyPrices(f.admin, f.client.ID)
	must(err)
	found := false
	for _, item := range models {
		if item.ChannelModelID != "nsfw" {
			continue
		}
		found = true
		row := item.Rows[0]
		self := row.Options[len(row.Options)-1]
		if item.Name != "Hero Video - NSFW" || row.RetailMicrocredits != 0 || self.ChannelModelID != "nsfw" || self.CostMicrocredits == nil || *self.CostMicrocredits != *rmPtr(0.21) {
			t.Fatalf("row = %#v", row)
		}
	}
	if !found {
		t.Fatal("价目表没有列出只给代理的模型")
	}
}

// 负责人按邮箱邀请员工，对方答应才加入；员工不能邀请，负责人不能互相移除，已有公司的人收不到邀请。
func TestAgencyOwnerInvitesStaff(t *testing.T) {
	f := newAgencyFixture(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.svc.InviteAgencyStaff(f.staff, "plain@example.com"); err == nil {
		t.Fatal("员工不能邀请")
	}
	for _, email := range []string{"", "plain", "@x", "owner@example.com"} {
		if _, err := f.svc.InviteAgencyStaff(f.owner, email); err == nil {
			t.Fatalf("%q 不该能邀请", email)
		}
	}
	for range 2 {
		_, err := f.svc.InviteAgencyStaff(f.owner, " Plain@Example.com ")
		must(err)
	}
	team, err := f.svc.MyAgencyTeam(f.owner)
	must(err)
	if len(team.Invites) != 1 || len(team.Members) != 2 {
		t.Fatalf("team = %#v", team)
	}
	invites, err := f.svc.MyAgencyInvites(f.us)
	must(err)
	if len(invites) != 1 || invites[0].ClientName != "ACME" {
		t.Fatalf("invites = %#v", invites)
	}
	if err := f.svc.AnswerAgencyInvite(f.us, invites[0].ID, true); err == nil {
		t.Fatal("没验证邮箱不能加入")
	}
	now := time.Now()
	f.us.EmailVerifiedAt = &now
	other := &model.User{ID: "other", TenantID: model.PlatformTenantID, Username: "other", Email: "other@example.com", Role: model.UserRoleUser, Status: model.UserStatusActive, EmailVerifiedAt: &now}
	must(f.db.Create(other).Error)
	if err := f.svc.AnswerAgencyInvite(other, invites[0].ID, true); err == nil {
		t.Fatal("别人的邀请不能用")
	}
	must(f.svc.AnswerAgencyInvite(f.us, invites[0].ID, true))
	if err := f.svc.AnswerAgencyInvite(f.us, invites[0].ID, true); err == nil {
		t.Fatal("同一个邀请不能用两次")
	}
	session, err := f.svc.AgencySession(f.us)
	must(err)
	if session == nil || session.Role != model.AgencyMemberStaff {
		t.Fatalf("session = %#v", session)
	}
	if _, err := f.svc.RemoveMyAgencyStaff(f.owner, f.owner.ID); err == nil {
		t.Fatal("负责人不能移除负责人")
	}
	if _, err := f.svc.RemoveMyAgencyStaff(f.staff, f.us.ID); err == nil {
		t.Fatal("员工不能移除别人")
	}
	team, err = f.svc.RemoveMyAgencyStaff(f.owner, f.us.ID)
	must(err)
	if len(team.Members) != 2 || len(team.Invites) != 0 {
		t.Fatalf("team = %#v", team)
	}
	team, err = f.svc.InviteAgencyStaff(f.owner, "other@example.com")
	must(err)
	must(f.svc.AnswerAgencyInvite(other, team.Invites[0].ID, false))
	if session, _ := f.svc.AgencySession(other); session != nil {
		t.Fatal("拒绝后不该加入")
	}
	team, err = f.svc.InviteAgencyStaff(f.owner, "new@example.com")
	must(err)
	team, err = f.svc.CancelAgencyInvite(f.owner, team.Invites[0].ID)
	must(err)
	if len(team.Invites) != 0 {
		t.Fatalf("invites = %#v", team.Invites)
	}
}

func TestAgencyTaskLimitIsSharedByCompany(t *testing.T) {
	f := newAgencyFixture(t)
	task := func(userID string) error {
		return f.svc.repo.CreateTaskWithActiveLimit(&model.Task{ID: newID(), UserID: userID, Type: "canvas_video", Status: model.TaskStatusQueued}, f.svc.activeTaskLimitForUser(userID, 5))
	}
	if limit := f.svc.activeTaskLimitForUser("staff", 50); limit != 10 {
		t.Fatalf("company limit = %d, want 10", limit)
	}
	// 一个人就能用满公司的 10 个，不再受每人 5 个限制。
	for index := range 10 {
		user := "staff"
		if index >= 7 {
			user = "owner"
		}
		if err := task(user); err != nil {
			t.Fatalf("task %d: %v", index, err)
		}
	}
	for _, user := range []string{"staff", "owner"} {
		if err := task(user); !errors.Is(err, repository.ErrActiveTaskLimit) {
			t.Fatalf("%s must share the company limit: %v", user, err)
		}
	}
	policy, err := f.svc.RuntimePolicy()
	if err != nil {
		t.Fatal(err)
	}
	if reached := f.svc.activeTaskLimitReached("staff", policy); !strings.Contains(reached.Message, "公司") || reached.Details["activeTaskLimit"] != 10 {
		t.Fatalf("limit error = %#v", reached)
	}
	// 普通用户还是按自己的账号算。
	if err := task("plain"); err != nil {
		t.Fatalf("other users must not be affected: %v", err)
	}
	if count, _ := f.svc.repo.ActiveTaskCountForUser("plain"); count != 1 {
		t.Fatalf("plain active = %d", count)
	}
	if _, err := f.svc.AdminUpdateAgencyClient(f.admin, f.client.ID, AgencyClientRequest{Name: "ACME", ActiveTaskLimit: 9}); err == nil {
		t.Fatal("company limit starts at 10")
	}
	if _, err := f.svc.AdminUpdateAgencyClient(f.admin, f.client.ID, AgencyClientRequest{Name: "ACME", ActiveTaskLimit: 12}); err != nil {
		t.Fatal(err)
	}
	if err := task("staff"); err != nil {
		t.Fatalf("raised limit must apply: %v", err)
	}
	view, err := f.svc.agencyWalletView(f.owner)
	if err != nil || view.ActiveTasks != 11 || view.ActiveTaskLimit != 12 {
		t.Fatalf("wallet view = %#v %v", view, err)
	}
	limits, err := f.svc.RuntimeLimitsForUser("staff")
	if err != nil || limits.ActiveTaskLimit != 12 {
		t.Fatalf("session limit = %#v %v", limits, err)
	}
}
