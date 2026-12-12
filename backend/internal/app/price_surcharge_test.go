package app

import (
	"testing"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/driver/sqlite"
	"gorm.io/gorm"
)

func TestVideoPriceSurchargeAndReferenceVideoTier(t *testing.T) {
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemSetting{}, &model.ChannelModel{}, &model.ChannelModelPriceTier{}); err != nil {
		t.Fatal(err)
	}
	item := model.ChannelModel{ID: "cm", ChannelID: "ch", ModelKey: "MiniMax-H3", Capability: "video", Enabled: true, PriceConfigured: true}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	tiers := []model.ChannelModelPriceTier{
		{ID: "base", ChannelModelID: "cm", SelectorKey: `{}`, SelectorJSON: `{}`, Resolution: "*", BillingMode: "per_second", UnitPriceMicrocredits: 10_000_000, Enabled: true, PriceConfigured: true,
			Surcharge:   model.PriceSurcharge{FreeImages: 5, ImagePriceMicrocredits: 4_000_000, VideoSecondPriceMicrocredits: 13_000_000},
			CostPricing: model.CreditCostPricing{Configured: true, UnitPriceMicrocredits: 8_000_000, ExtraImagePriceMicrocredits: 3_000_000, ExtraVideoSecondPriceMicrocredits: 11_000_000}},
		{ID: "omni-video", ChannelModelID: "cm", SelectorKey: `{"operation":"reference_to_video","videoInput":"true"}`, SelectorJSON: `{"operation":"reference_to_video","videoInput":"true"}`, Resolution: "*", BillingMode: "per_second", UnitPriceMicrocredits: 30_000_000, Enabled: true, PriceConfigured: true},
		{ID: "omni", ChannelModelID: "cm", SelectorKey: `{"operation":"reference_to_video","videoInput":"false"}`, SelectorJSON: `{"operation":"reference_to_video","videoInput":"false"}`, Resolution: "*", BillingMode: "per_second", UnitPriceMicrocredits: 20_000_000, Enabled: true, PriceConfigured: true},
	}
	if err := db.Create(&tiers).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Service{repo: repository.New(db)}
	order := func(operation string, images int, videos []any) *model.BillingOrder {
		t.Helper()
		input := map[string]any{"mode": "video", "referenceImages": make([]any, images), "referenceVideos": videos, "config": map[string]any{"channelId": "ch", "model": "MiniMax-H3", "videoSeconds": 5}}
		intent := ModelRequestIntentFromTaskInput(input, "canvas_video", operation)
		result, err := svc.newBillingOrderWithPriceTier("u1", "t1", "k", "ch", "MiniMax-H3", "video", "test", 5, estimateTaskBillingTokens(input, "video"), "", intent)
		if err != nil {
			t.Fatal(err)
		}
		return result
	}

	plain := order("", 7, nil)
	// 5 秒 × 10 + (7-5) 张 × 4 = 58 积分
	if plain.PriceTierID != "base" || plain.SurchargeImages != 2 || plain.AmountMicrocredits != 58_000_000 {
		t.Fatalf("plain = tier %s images %d amount %d", plain.PriceTierID, plain.SurchargeImages, plain.AmountMicrocredits)
	}
	withVideo := order("", 3, []any{map[string]any{"durationMs": 3500}, map[string]any{}})
	// 参考视频 3.5 秒 + 未知按 15 秒 = 19 秒；5 × 10 + 19 × 13 = 297 积分，3 张图未超出免费额度
	if withVideo.SurchargeImages != 0 || withVideo.SurchargeVideoSeconds != 19 || withVideo.AmountMicrocredits != 297_000_000 {
		t.Fatalf("withVideo = %+v", withVideo)
	}
	withVideo.Status = model.BillingStatusSettled
	cost, err := billingCreditCost(*withVideo)
	if err != nil || cost == nil || *cost != 5*8_000_000+19*11_000_000 {
		t.Fatalf("cost = %v, %v", cost, err)
	}
	if got := order("reference_to_video", 1, []any{map[string]any{"durationMs": 4000}}); got.PriceTierID != "omni-video" {
		t.Fatalf("omni with video tier = %s", got.PriceTierID)
	}
	if got := order("reference_to_video", 2, nil); got.PriceTierID != "omni" {
		t.Fatalf("omni without video tier = %s", got.PriceTierID)
	}
}

func TestImagePriceSurchargeChargesExtraReferenceImages(t *testing.T) {
	if err := validatePriceSurcharge("image", model.PriceSurcharge{FreeImages: 1, ImagePriceMicrocredits: 1_260_000}); err != nil {
		t.Fatal(err)
	}
	if err := validatePriceSurcharge("image", model.PriceSurcharge{VideoSecondPriceMicrocredits: 1}); err == nil {
		t.Fatal("image model accepted a reference video surcharge")
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemSetting{}, &model.ChannelModel{}, &model.ChannelModelPriceTier{}); err != nil {
		t.Fatal(err)
	}
	item := model.ChannelModel{ID: "cm", ChannelID: "ch", ModelKey: "seedream", Capability: "image", Enabled: true, PriceConfigured: true}
	tier := model.ChannelModelPriceTier{ID: "t", ChannelModelID: "cm", SelectorKey: `{}`, SelectorJSON: `{}`, Resolution: "*", BillingMode: "fixed_request", UnitPriceMicrocredits: 19_000_000, Enabled: true, PriceConfigured: true,
		Surcharge: model.PriceSurcharge{FreeImages: 1, ImagePriceMicrocredits: 1_260_000}}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&tier).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Service{repo: repository.New(db)}
	for _, tc := range []struct {
		images int
		want   int64
	}{{0, 19_000_000}, {1, 19_000_000}, {4, 19_000_000 + 3*1_260_000}} {
		input := map[string]any{"mode": "image", "prompt": "p", "referenceImages": make([]any, tc.images), "config": map[string]any{"channelId": "ch", "model": "seedream"}}
		intent := ModelRequestIntentFromTaskInput(input, "canvas_image", "image")
		order, err := svc.newBillingOrderWithPriceTier("u", "t", "k", "ch", "seedream", "image", "test", 1, estimateTaskBillingTokens(input, "image"), "", intent)
		if err != nil {
			t.Fatal(err)
		}
		if order.AmountMicrocredits != tc.want || order.SurchargeImages != int64(max(0, tc.images-1)) {
			t.Fatalf("%d images: amount %d surcharge images %d", tc.images, order.AmountMicrocredits, order.SurchargeImages)
		}
	}
}

func TestAudioMinimumChargeRaisesReservation(t *testing.T) {
	if err := validatePriceSurcharge("audio", model.PriceSurcharge{MinChargeMicrocredits: 25_000_000}); err != nil {
		t.Fatal(err)
	}
	for capability, surcharge := range map[string]model.PriceSurcharge{
		"video": {MinChargeMicrocredits: 1},
		"audio": {MinChargeMicrocredits: 1, ImagePriceMicrocredits: 1},
		"text":  {MinChargeMicrocredits: 1},
	} {
		if err := validatePriceSurcharge(capability, surcharge); err == nil {
			t.Fatalf("%s accepted %+v", capability, surcharge)
		}
	}
	db, err := gorm.Open(sqlite.Open(":memory:"), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.SystemSetting{}, &model.ChannelModel{}, &model.ChannelModelPriceTier{}); err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ChannelModel{ID: "cm", ChannelID: "ch", ModelKey: "voice", Capability: "audio", Enabled: true, PriceConfigured: true}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.ChannelModelPriceTier{ID: "t", ChannelModelID: "cm", SelectorKey: `{}`, SelectorJSON: `{}`, Resolution: "*", BillingMode: "per_second", UnitPriceMicrocredits: 2_700_000, Enabled: true, PriceConfigured: true, Surcharge: model.PriceSurcharge{MinChargeMicrocredits: 25_000_000}}).Error; err != nil {
		t.Fatal(err)
	}
	svc := &Service{repo: repository.New(db)}
	for seconds, want := range map[int64]int64{1: 25_000_000, 15: 40_500_000} {
		order, err := svc.newBillingOrderWithPriceTier("u", "t", "k", "ch", "voice", "audio", "test", seconds, tokenBillingEstimate{}, "")
		if err != nil {
			t.Fatal(err)
		}
		if order.AmountMicrocredits != want || order.ReservedAmountMicrocredits != want || order.MinChargeMicrocredits != 25_000_000 {
			t.Fatalf("%d s order = amount %d reserved %d min %d", seconds, order.AmountMicrocredits, order.ReservedAmountMicrocredits, order.MinChargeMicrocredits)
		}
		// 代理商零售 1.2 倍：最低收费同样放大，批发成本仍按平台最低收费。
		order.TenantPlatformMinChargeMicrocredits = order.MinChargeMicrocredits
		if err := applyTenantRetail(order, tenantRetailRule{MultiplierBPS: 12_000}); err != nil {
			t.Fatal(err)
		}
		if order.MinChargeMicrocredits != 30_000_000 || order.AmountMicrocredits != want*12/10 {
			t.Fatalf("retail = amount %d min %d", order.AmountMicrocredits, order.MinChargeMicrocredits)
		}
	}
}
