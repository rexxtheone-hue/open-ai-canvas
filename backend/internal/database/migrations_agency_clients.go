package database

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const agencyClientsChecksum = "sha256:agency-clients-v93-20261216"

// migrateAgencyClients 建立代理公司（马币钱包）的表，给计费订单加上付款钱包，并为 Seedance 各加一个只给代理的 NSFW 版；
// 只新增、不改现有数据。
func migrateAgencyClients(tx *gorm.DB) error {
	if err := tx.AutoMigrate(&model.AgencyClient{}, &model.AgencyClientMember{}, &model.AgencyClientPrice{}, &model.AgencyPriceReference{}); err != nil {
		return fmt.Errorf("创建代理公司表：%w", err)
	}
	if !tx.Migrator().HasColumn(&model.BillingOrder{}, "WalletID") {
		if err := tx.Migrator().AddColumn(&model.BillingOrder{}, "WalletID"); err != nil {
			return fmt.Errorf("计费订单增加付款钱包：%w", err)
		}
	}
	if !tx.Migrator().HasIndex(&model.BillingOrder{}, "WalletID") {
		if err := tx.Migrator().CreateIndex(&model.BillingOrder{}, "WalletID"); err != nil {
			return fmt.Errorf("付款钱包索引：%w", err)
		}
	}
	if !tx.Migrator().HasColumn(&model.ChannelModel{}, "AgencyOnly") {
		if err := tx.Migrator().AddColumn(&model.ChannelModel{}, "AgencyOnly"); err != nil {
			return fmt.Errorf("渠道模型增加代理专用标记：%w", err)
		}
	}
	if err := cloneAgencyNSFWModels(tx); err != nil {
		return fmt.Errorf("新增代理专用的 NSFW 模型：%w", err)
	}
	return seedAgencyReferences(tx)
}

var agencyNSFWProviderModels = []string{
	"dreamina-seedance-2-5-260628", "dreamina-seedance-2-5-flash-261115",
	"dreamina-seedance-2-0-260128", "dreamina-seedance-2-0-fast-260128", "dreamina-seedance-2-0-mini-260615",
}

// cloneAgencyNSFWModels 把 Cloudwise 上在用的 Seedance 各复制成一个「- NSFW」模型，只给代理公司用。
// 只有 Cloudwise 和 Tencent 签了 NSFW 协议，所以线路里只保留 Tencent，其他供应商一律去掉。
func cloneAgencyNSFWModels(tx *gorm.DB) error {
	var channels []model.ModelChannel
	if err := tx.Find(&channels).Error; err != nil {
		return err
	}
	cloudwise, tencent := []string{}, []string{}
	for _, channel := range channels {
		name := strings.ToLower(channel.Name)
		if strings.Contains(name, "cloudwise") {
			cloudwise = append(cloudwise, channel.ID)
		} else if strings.Contains(name, "tokenhub") {
			tencent = append(tencent, channel.ID)
		}
	}
	if len(cloudwise) == 0 {
		return nil
	}
	allowed := []string{"self"}
	if len(tencent) > 0 {
		var ids []string
		if err := tx.Model(&model.ChannelModel{}).Where("channel_id IN ?", tencent).Pluck("id", &ids).Error; err != nil {
			return err
		}
		allowed = append(allowed, ids...)
	}
	var sources []model.ChannelModel
	if err := tx.Where("channel_id IN ? AND provider_model_key IN ? AND enabled = ? AND admin_only = ? AND route_only = ? AND agency_only = ?", cloudwise, agencyNSFWProviderModels, true, false, false, false).Order("id").Find(&sources).Error; err != nil {
		return err
	}
	for _, source := range sources {
		clone := source
		clone.ModelKey = source.ModelKey + "-nsfw"
		var existing int64
		if err := tx.Unscoped().Model(&model.ChannelModel{}).Where("channel_id = ? AND model_key = ?", clone.ChannelID, clone.ModelKey).Count(&existing).Error; err != nil {
			return err
		}
		if existing > 0 {
			continue
		}
		var err error
		if clone.ID, err = allocatePrefixedID(tx, "MODEL"); err != nil {
			return err
		}
		for _, label := range []*string{&clone.ChannelLabel, &clone.DisplayName} {
			if *label != "" {
				*label += " - NSFW"
			}
		}
		clone.AgencyOnly, clone.CreatedAt, clone.UpdatedAt = true, time.Now(), time.Now()
		clone.RouteRules = []model.ChannelModelRouteRule{}
		for _, rule := range source.RouteRules {
			targets := []string{}
			for _, target := range rule.Targets {
				if slices.Contains(allowed, target) {
					targets = append(targets, target)
				}
			}
			if rule.Targets = targets; len(targets) > 0 {
				clone.RouteRules = append(clone.RouteRules, rule)
			}
		}
		if err := tx.Create(&clone).Error; err != nil {
			return err
		}
		var tiers []model.ChannelModelPriceTier
		if err := tx.Where("channel_model_id = ?", source.ID).Order("id").Find(&tiers).Error; err != nil {
			return err
		}
		for _, tier := range tiers {
			if tier.ID, err = allocatePrefixedID(tx, "PTIER"); err != nil {
				return err
			}
			tier.ChannelModelID, tier.CreatedAt, tier.UpdatedAt = clone.ID, time.Now(), time.Now()
			if err := tx.Create(&tier).Error; err != nil {
				return err
			}
		}
	}
	return nil
}

func seedAgencyReferences(tx *gorm.DB) error {
	var models []model.ChannelModel
	if err := tx.Select("id", "provider_model_key").Find(&models).Error; err != nil {
		return err
	}
	ids := map[string][]string{}
	for _, item := range models {
		ids[item.ProviderModelKey] = append(ids[item.ProviderModelKey], item.ID)
	}
	now := time.Now()
	for _, seed := range agencyReferenceSeeds {
		for _, id := range ids[seed.providerModelKey] {
			row := model.AgencyPriceReference{ChannelModelID: id, SelectorKey: seed.selectorKey, UpdatedAt: now}
			if official := seed.official; official > 0 {
				row.OfficialMicrocredits = &official
			}
			if cost := seed.cost; cost > 0 {
				row.CostMicrocredits = &cost
			}
			if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error; err != nil {
				return fmt.Errorf("写入官方价：%w", err)
			}
		}
	}
	return nil
}
