package database

import (
	"slices"
	"testing"

	"yingce/backend/internal/model"
)

// 升级时给 Cloudwise 上在用的 Seedance 各加一个只给代理的 NSFW 版，线路只剩 Tencent 和 Cloudwise 自己。
func TestAgencyClientsMigrationAddsNSFWModels(t *testing.T) {
	db, err := Open(Config{Driver: "sqlite", DSN: ":memory:"})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.IDSequence{}, &model.ModelChannel{}, &model.ChannelModel{}, &model.ChannelModelPriceTier{}, &model.BillingOrder{}); err != nil {
		t.Fatal(err)
	}
	create := func(value any) {
		t.Helper()
		if err := db.Create(value).Error; err != nil {
			t.Fatal(err)
		}
	}
	for id, name := range map[string]string{"CHANNEL_000001": "Cloudwise", "CHANNEL_000002": "Tencent TokenHub", "CHANNEL_000003": "tack2ai"} {
		create(&model.ModelChannel{ID: id, Name: name, Scope: model.ChannelScopeSystem, Enabled: true})
	}
	resolutions := []string{"720p"}
	const provider = "dreamina-seedance-2-5-260628"
	create(&model.ChannelModel{ID: "MODEL_000001", ChannelID: "CHANNEL_000001", ModelKey: provider, ProviderModelKey: provider, ChannelLabel: "Seedance 2.5", DisplayName: "Seedance 2.5", Capability: "video", Enabled: true, RouteRules: []model.ChannelModelRouteRule{
		{Resolutions: resolutions, WithReferenceVideo: true, Targets: []string{"MODEL_000002"}},
		{Resolutions: resolutions, MaxSeconds: 19, Targets: []string{"MODEL_000003", "MODEL_000002"}},
		{Resolutions: []string{"1080p"}, Targets: []string{"MODEL_000003"}},
	}})
	create(&model.ChannelModel{ID: "MODEL_000002", ChannelID: "CHANNEL_000002", ModelKey: "wand", ProviderModelKey: "wand", Capability: "video", Enabled: true, RouteOnly: true})
	create(&model.ChannelModel{ID: "MODEL_000003", ChannelID: "CHANNEL_000003", ModelKey: "seedance-2.5 OR-s", ProviderModelKey: "seedance-2.5 OR-s", Capability: "video", Enabled: true, RouteOnly: true})
	create(&model.ChannelModel{ID: "MODEL_000004", ChannelID: "CHANNEL_000001", ModelKey: "wan3.0-video", ProviderModelKey: "wan3.0-video", Capability: "video", Enabled: true})
	selector := `{"videoInput":"false","vquality":"720p"}`
	create(&model.ChannelModelPriceTier{ID: "PTIER_000001", ChannelModelID: "MODEL_000001", SelectorKey: selector, SelectorJSON: selector, UnitPriceMicrocredits: 90, Enabled: true, PriceConfigured: true})

	for range 2 {
		if err := migrateAgencyClients(db); err != nil {
			t.Fatal(err)
		}
	}

	var clones []model.ChannelModel
	if err := db.Where("agency_only = ?", true).Find(&clones).Error; err != nil || len(clones) != 1 {
		t.Fatalf("clones = %#v err=%v", clones, err)
	}
	clone := clones[0]
	if clone.ID != "MODEL_000005" || clone.ModelKey != provider+"-nsfw" || clone.ProviderModelKey != provider || clone.ChannelLabel != "Seedance 2.5 - NSFW" || clone.ChannelID != "CHANNEL_000001" || !clone.Enabled {
		t.Fatalf("clone = %#v", clone)
	}
	if len(clone.RouteRules) != 2 || slices.ContainsFunc(clone.RouteRules, func(rule model.ChannelModelRouteRule) bool {
		return !slices.Equal(rule.Targets, []string{"MODEL_000002"})
	}) {
		t.Fatalf("route rules = %#v", clone.RouteRules)
	}
	var tiers []model.ChannelModelPriceTier
	if err := db.Where("channel_model_id = ?", clone.ID).Find(&tiers).Error; err != nil || len(tiers) != 1 || tiers[0].SelectorKey != selector || tiers[0].ID == "PTIER_000001" {
		t.Fatalf("tiers = %#v err=%v", tiers, err)
	}
	var source model.ChannelModel
	if err := db.First(&source, "id = ?", "MODEL_000001").Error; err != nil || source.AgencyOnly || len(source.RouteRules) != 3 {
		t.Fatalf("source must not change: %#v err=%v", source, err)
	}
	var reference model.AgencyPriceReference
	if err := db.First(&reference, "channel_model_id = ? AND selector_key = ?", clone.ID, selector).Error; err != nil || reference.OfficialMicrocredits == nil {
		t.Fatalf("reference = %#v err=%v", reference, err)
	}
}
