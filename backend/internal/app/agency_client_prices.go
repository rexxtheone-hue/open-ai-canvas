// 代理公司的价目表：每个视频规格列出官方价、普通用户价和各线路成本，管理员只填每秒收客户多少马币。

package app

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

const maxAgencyUnitPrice = 100 * model.AgencyMicrocreditsPerRinggit

type AgencyPriceChannel struct {
	ChannelModelID string `json:"channelModelId"`
	Supplier       string `json:"supplier"`
	// MinSeconds、MaxSeconds 是这条线路接的时长；都为 0 表示不限。
	MinSeconds int `json:"minSeconds"`
	MaxSeconds int `json:"maxSeconds"`
	// Default 表示没有单独设置时就会走这条线路。
	Default          bool   `json:"default"`
	CostMicrocredits *int64 `json:"costMicrocredits"`
}

type AgencyPriceRow struct {
	ChannelModelID string            `json:"channelModelId"`
	SelectorKey    string            `json:"selectorKey"`
	Selector       map[string]string `json:"selector"`
	BillingMode    string            `json:"billingMode"`
	Capability     string            `json:"capability"`
	// Optional 的规格不填公司价也能用，按积分面值收；生成视频的规格必须填。
	Optional             bool   `json:"optional"`
	RetailMicrocredits   int64  `json:"retailMicrocredits"`
	OfficialMicrocredits *int64 `json:"officialMicrocredits"`
	// ReferenceRatio 是平台上「每秒参考视频价 ÷ 每秒输出价」；0 表示参考视频不另收费。
	ReferenceRatio float64              `json:"referenceRatio"`
	Options        []AgencyPriceChannel `json:"options"`
	// 下面三个是这家公司自己的设置。
	UnitPriceMicrocredits       *int64    `json:"unitPriceMicrocredits"`
	ReferenceSecondMicrocredits *int64    `json:"referenceSecondMicrocredits"`
	Channels                    *[]string `json:"channels"`
}

type AgencyPriceModel struct {
	ChannelModelID string           `json:"channelModelId"`
	Name           string           `json:"name"`
	Rows           []AgencyPriceRow `json:"rows"`
}

// agencySupplierName 把内部渠道名换成平时叫的供应商名。
func agencySupplierName(name string) string {
	if strings.Contains(strings.ToLower(name), "tokenhub") {
		return "Tencent"
	}
	return strings.TrimSpace(name)
}

type agencyPriceSources struct {
	references map[string]model.AgencyPriceReference
	suppliers  map[string]string
	models     map[string]*model.ChannelModel
}

func (s *Service) loadAgencyPriceSources() (*agencyPriceSources, error) {
	stored, err := s.repo.AgencyPriceReferences()
	if err != nil {
		return nil, err
	}
	channels, err := s.repo.SystemChannels(true)
	if err != nil {
		return nil, err
	}
	sources := &agencyPriceSources{references: make(map[string]model.AgencyPriceReference, len(stored)), suppliers: make(map[string]string, len(channels)), models: map[string]*model.ChannelModel{}}
	for _, item := range stored {
		sources.references[item.ChannelModelID+"|"+item.SelectorKey] = item
	}
	for _, channel := range channels {
		if channel.Enabled {
			sources.suppliers[channel.ID] = agencySupplierName(channel.Name)
		}
	}
	return sources, nil
}

// agencyRowOptions 列出一个规格能走的线路：默认线路在前，模型自己排最后；已停用的模型和渠道不列。
func (s *Service) agencyRowOptions(item *model.ChannelModel, selector map[string]string, selectorKey string, sources *agencyPriceSources) ([]AgencyPriceChannel, error) {
	defaults := agencyTierChannels(item, selector)
	ids := slices.Clone(defaults)
	selfRetired := slices.ContainsFunc(item.RouteRules, func(rule model.ChannelModelRouteRule) bool { return rule.SelfRetired })
	if !slices.Contains(ids, item.ID) && !selfRetired {
		ids = append(ids, item.ID)
	}
	options := make([]AgencyPriceChannel, 0, len(ids))
	for _, id := range ids {
		target := sources.models[id]
		if target == nil {
			loaded, err := s.repo.ChannelModel(id)
			if errors.Is(err, gorm.ErrRecordNotFound) {
				continue
			}
			if err != nil {
				return nil, err
			}
			target = loaded
			sources.models[id] = loaded
		}
		supplier := sources.suppliers[target.ChannelID]
		if !target.Enabled || supplier == "" {
			continue
		}
		option := AgencyPriceChannel{ChannelModelID: id, Supplier: supplier, Default: slices.Contains(defaults, id)}
		option.MinSeconds, option.MaxSeconds = agencyTargetSeconds(item, selector, id)
		if reference, ok := sources.references[id+"|"+selectorKey]; ok && reference.CostMicrocredits != nil {
			option.CostMicrocredits = reference.CostMicrocredits
		} else {
			option.CostMicrocredits = agencyRecordedCost(target, selector)
		}
		options = append(options, option)
	}
	return options, nil
}

// agencyTargetSeconds 返回一条线路在这个规格下接的时长区间；多条规则时取并集。
func agencyTargetSeconds(item *model.ChannelModel, selector map[string]string, targetID string) (int, int) {
	resolution := normalizeRouteResolution(selector["vquality"])
	low, high, found := 0, 0, false
	for _, rule := range item.RouteRules {
		if rule.WithReferenceVideo != (selector["videoInput"] == "true") || !slices.ContainsFunc(rule.Resolutions, func(value string) bool { return normalizeRouteResolution(value) == resolution }) {
			continue
		}
		if !slices.ContainsFunc(rule.Targets, func(value string) bool {
			return value == targetID || value == channelRouteSelf && targetID == item.ID
		}) {
			continue
		}
		if !found {
			low, high, found = rule.MinSeconds, rule.MaxSeconds, true
			continue
		}
		low = min(low, rule.MinSeconds)
		if rule.MaxSeconds == 0 || high == 0 {
			high = 0
		} else {
			high = max(high, rule.MaxSeconds)
		}
	}
	return low, high
}

// agencyRecordedCost 取价格档里记录的每秒成本；为 0 时返回空，页面显示「没有成本」。
// 不看 CostPricing.Configured：不少线路填了成本但没有这个标记。
func agencyRecordedCost(target *model.ChannelModel, selector map[string]string) *int64 {
	best, cost := -1, int64(0)
	for _, tier := range target.PriceTiers {
		if !tier.Enabled {
			continue
		}
		if matched, score := matchSKUSelector(model.DecodeSKUSelector(tier.SelectorJSON), selector); matched && score > best {
			best, cost = score, 0
			if tier.BillingMode != "token" {
				cost = tier.CostPricing.UnitPriceMicrocredits
			}
		}
	}
	if cost <= 0 {
		return nil
	}
	return &cost
}

// agencyPriceModels 列出普通用户现在能用的视频、图片、音频模型，以及只给代理公司的模型。
// 生成视频的规格必须定价才开放；图片、音频和视频处理（高清、抠像、配音效）可以不填，不填按积分面值收。
func (s *Service) agencyPriceModels() ([]AgencyPriceModel, error) {
	catalog, err := s.systemChannelCatalog(nil, false, true)
	if err != nil {
		return nil, err
	}
	sources, err := s.loadAgencyPriceSources()
	if err != nil {
		return nil, err
	}
	result := []AgencyPriceModel{}
	for _, channel := range catalog {
		for _, public := range channel.Models {
			capability := normalizeCapability(public.Capability)
			if capability != "video" && capability != "image" && capability != "audio" {
				continue
			}
			item, err := s.repo.ChannelModel(public.ID)
			if err != nil {
				return nil, err
			}
			entry := AgencyPriceModel{ChannelModelID: item.ID, Name: agencyPriceModelName(item), Rows: []AgencyPriceRow{}}
			for _, tier := range public.PriceTiers {
				// 没写规格的兜底档在有具体清晰度档时只是重复，不列。
				if tier.BillingMode == "token" || len(tier.Selector) == 0 && len(public.PriceTiers) > 1 {
					continue
				}
				row, err := s.agencyPriceRow(item, tier, sources)
				if err != nil {
					return nil, err
				}
				row.Capability, row.Optional = capability, !agencyTierNeedsPrice(capability, tier.Selector)
				if item.AgencyOnly {
					// 普通用户买不到，不列他们的价。
					row.RetailMicrocredits = 0
				}
				entry.Rows = append(entry.Rows, *row)
			}
			slices.SortStableFunc(entry.Rows, func(a, b AgencyPriceRow) int {
				return cmp.Or(
					strings.Compare(a.Selector["operation"], b.Selector["operation"]),
					strings.Compare(a.Selector["videoInput"], b.Selector["videoInput"]),
					cmp.Compare(agencySpecSize(a.Selector), agencySpecSize(b.Selector)),
				)
			})
			if len(entry.Rows) > 0 {
				result = append(result, entry)
			}
		}
	}
	return result, nil
}

func agencySpecSize(selector map[string]string) int {
	size, _ := strconv.Atoi(strings.TrimSuffix(normalizeRouteResolution(selector["vquality"]), "p"))
	return size
}

func (s *Service) agencyPriceRow(item *model.ChannelModel, tier PublicChannelModelPriceTier, sources *agencyPriceSources) (*AgencyPriceRow, error) {
	_, key, err := model.CanonicalSKUSelector(tier.Selector)
	if err != nil {
		return nil, err
	}
	row := &AgencyPriceRow{ChannelModelID: item.ID, SelectorKey: key, Selector: maps.Clone(tier.Selector), BillingMode: tier.BillingMode, RetailMicrocredits: tier.UnitPriceMicrocredits}
	if reference, ok := sources.references[item.ID+"|"+key]; ok {
		row.OfficialMicrocredits = reference.OfficialMicrocredits
	}
	if tier.Surcharge != nil && tier.UnitPriceMicrocredits > 0 {
		row.ReferenceRatio = float64(tier.Surcharge.VideoSecondPriceMicrocredits) / float64(tier.UnitPriceMicrocredits)
	}
	row.Options, err = s.agencyRowOptions(item, tier.Selector, key, sources)
	return row, err
}

func (s *Service) AdminAgencyPrices(actor *model.User, id string) ([]AgencyPriceModel, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	models, err := s.agencyPriceModels()
	if err != nil {
		return nil, err
	}
	prices, err := s.repo.AgencyClientPrices(client.ID)
	if err != nil {
		return nil, err
	}
	index := agencyPriceIndex(prices)
	for modelIndex := range models {
		for rowIndex := range models[modelIndex].Rows {
			row := &models[modelIndex].Rows[rowIndex]
			if price := index[row.ChannelModelID+"|"+row.SelectorKey]; price != nil {
				row.UnitPriceMicrocredits, row.ReferenceSecondMicrocredits, row.Channels = price.UnitPriceMicrocredits, price.ReferenceSecondMicrocredits, price.Channels
			}
		}
	}
	return models, nil
}

func validAgencyPrice(values ...*int64) error {
	for _, value := range values {
		if value != nil && (*value <= 0 || *value > maxAgencyUnitPrice) {
			return BadAuthRequest("单价必须大于 0、不超过 RM100")
		}
	}
	return nil
}

func (s *Service) AdminSaveAgencyPrices(actor *model.User, id string, items []model.AgencyClientPrice) error {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return err
	}
	if len(items) == 0 || len(items) > 500 {
		return BadAuthRequest("没有要保存的价钱")
	}
	models, err := s.agencyPriceModels()
	if err != nil {
		return err
	}
	rows := map[string]*AgencyPriceRow{}
	for modelIndex := range models {
		for rowIndex := range models[modelIndex].Rows {
			row := &models[modelIndex].Rows[rowIndex]
			rows[row.ChannelModelID+"|"+row.SelectorKey] = row
		}
	}
	for _, item := range items {
		row := rows[item.ChannelModelID+"|"+item.SelectorKey]
		if row == nil {
			return BadAuthRequest("这个规格已经下架或改名，请刷新页面")
		}
		if err := validAgencyPrice(item.UnitPriceMicrocredits, item.ReferenceSecondMicrocredits); err != nil {
			return err
		}
		if item.Channels == nil {
			continue
		}
		for _, channel := range *item.Channels {
			if !slices.ContainsFunc(row.Options, func(option AgencyPriceChannel) bool { return option.ChannelModelID == channel }) {
				return BadAuthRequest("这条线路已经不能用，请刷新页面")
			}
		}
	}
	if err := s.repo.SaveAgencyClientPrices(client.ID, items); err != nil {
		return err
	}
	return s.appendAdminAudit(actor, "agency_client.prices", "agency_client", client.ID, fmt.Sprintf("%s 修改 %d 个规格的价钱或线路", client.Name, len(items)), map[string]any{"items": items})
}

// AdminSaveAgencyReference 修改定价时看的官方价或线路成本；只影响后台显示，不参与扣费。
// 同一渠道里调用同一个上游模型的（例如 Seedance 2.5 和它的 NSFW 版）官方价和成本相同，一起改；返回改到的模型。
func (s *Service) AdminSaveAgencyReference(actor *model.User, item model.AgencyPriceReference) ([]string, error) {
	if err := s.requirePlatformOperator(actor); err != nil {
		return nil, err
	}
	if err := validAgencyPrice(item.OfficialMicrocredits, item.CostMicrocredits); err != nil {
		return nil, err
	}
	target, err := s.repo.ChannelModel(item.ChannelModelID)
	if err != nil {
		return nil, BadAuthRequest("找不到这个模型，请刷新页面")
	}
	if strings.TrimSpace(item.SelectorKey) == "" || len(item.SelectorKey) > 500 {
		return nil, BadAuthRequest("规格无效")
	}
	ids, err := s.repo.SaveAgencyPriceReference(target, item)
	if err != nil {
		return nil, err
	}
	return ids, s.appendAdminAudit(actor, "agency_reference.update", "channel_model", item.ChannelModelID, "修改代理定价的官方价或成本", item)
}
