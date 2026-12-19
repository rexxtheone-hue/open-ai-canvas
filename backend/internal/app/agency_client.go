// 代理公司（马币钱包）的计费、线路开关、报价与模型目录。
//
// 计费订单先按平台价算好（与普通用户完全相同），属于代理公司的成员再换成公司价目表上的固定价：
//   - 从公司钱包扣款（BillingOrder.WalletID），成员自己的积分不动；
//   - 促销和倍率不叠加；
//   - 没有定价的视频规格不开放，其他模型按 1 积分 = RM0.01 收。

package app

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/gorm"
)

const (
	agencySpecUnavailableMessage  = "这个规格还没有开通，请换一个清晰度或模型，或联系客服开通"
	agencyDisabledMessage         = "公司账户已停用，请联系客服"
	agencyInsufficientMessage     = "公司余额不足，请联系公司负责人充值"
	agencyPersonalCreditsMessage  = "公司账户用马币结算，不能使用积分功能"
	insufficientCreditsMessage    = "积分不足，请先使用兑换码充值"
	agencyMonthlyLimitMessageText = "本月额度已用完（上限 %s），请联系公司负责人调整"
)

// agencyMonthStart 按吉隆坡时间分月：月额度和月结单都用它。
func agencyMonthStart(now time.Time) time.Time {
	local := now.In(tenantBillingZone)
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, tenantBillingZone)
}

// formatRinggit 把微积分写成 RM 金额，两位小数；不足一仙的单价保留到四位。
func formatRinggit(microcredits int64) string {
	value := microcreditsToRinggit(microcredits)
	text := fmt.Sprintf("%.4f", value)
	for strings.HasSuffix(text, "0") && len(text)-strings.Index(text, ".") > 3 {
		text = text[:len(text)-1]
	}
	return "RM" + text
}

func microcreditsToRinggit(microcredits int64) float64 {
	return float64(microcredits) / float64(model.AgencyMicrocreditsPerRinggit)
}

func insufficientCreditsError(order *model.BillingOrder) error {
	if order != nil && order.WalletID != "" {
		return BadAuthRequest(agencyInsufficientMessage)
	}
	return BadAuthRequest(insufficientCreditsMessage)
}

// rejectAgencyMember 挡住只属于个人积分的功能：兑换码、签到、购买积分和套餐。
func (s *Service) rejectAgencyMember(userID string) error {
	client, _, err := s.repo.AgencyMembership(userID)
	if err != nil {
		return err
	}
	if client != nil {
		return BadAuthRequest(agencyPersonalCreditsMessage)
	}
	return nil
}

// agencyTierNeedsPrice：生成视频的规格必须有公司自己的定价才开放；高清、抠像、配音效这类处理按积分面值收。
func agencyTierNeedsPrice(capability string, selector map[string]string) bool {
	return normalizeCapability(capability) == "video" && strings.TrimSpace(selector["operation"]) == ""
}

// agencyDefaultPrice 是没填公司价时的收费：和普通用户最便宜的充值价一样（RM999 配套 = 109,900 积分）。
func agencyDefaultPrice(microcredits int64) (int64, error) {
	return repository.MulDivCeil(microcredits, 999, 1099)
}

// agencyReferenceSecondPrice 是每秒参考视频的售价：没有单独填时，按平台「参考秒价 ÷ 输出秒价」的比例跟着走。
func agencyReferenceSecondPrice(price *model.AgencyClientPrice, unitPlatform, referencePlatform int64) (int64, error) {
	if price.ReferenceSecondMicrocredits != nil {
		return *price.ReferenceSecondMicrocredits, nil
	}
	if referencePlatform <= 0 || unitPlatform <= 0 {
		return 0, nil
	}
	return repository.MulDivCeil(*price.UnitPriceMicrocredits, referencePlatform, unitPlatform)
}

// applyAgencyClientBilling 把订单换成公司价并改由公司钱包付款；不是代理公司成员时原样返回。
func (s *Service) applyAgencyClientBilling(order *model.BillingOrder, userID string) error {
	client, member, err := s.repo.AgencyMembership(userID)
	if err != nil {
		return err
	}
	if client == nil {
		return s.rejectAgencyOnlyModel(order)
	}
	if client.Status != model.AgencyClientActive {
		return BadAuthRequest(agencyDisabledMessage)
	}
	if err := s.priceAgencyOrder(order, client.ID); err != nil {
		return err
	}
	if member.MonthlyLimitMicrocredits > 0 {
		spending, err := s.repo.AgencySpending(client.ID, userID, agencyMonthStart(time.Now()))
		if err != nil {
			return err
		}
		if spending[userID]+order.AmountMicrocredits > member.MonthlyLimitMicrocredits {
			return BadAuthRequest(fmt.Sprintf(agencyMonthlyLimitMessageText, formatRinggit(member.MonthlyLimitMicrocredits)))
		}
	}
	return nil
}

// rejectAgencyOnlyModel 挡住代理公司以外的账号对 AgencyOnly 模型报价和下单，管理员也一样。
func (s *Service) rejectAgencyOnlyModel(order *model.BillingOrder) error {
	if order.ChannelModelID == "" {
		return nil
	}
	item, err := s.repo.ChannelModel(order.ChannelModelID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if item.AgencyOnly {
		return InvalidModelSelection("指定的模型已停用")
	}
	return nil
}

func (s *Service) priceAgencyOrder(order *model.BillingOrder, clientID string) error {
	item, err := s.repo.ChannelModel(order.ChannelModelID)
	if err != nil {
		return err
	}
	var tier *model.ChannelModelPriceTier
	for index := range item.PriceTiers {
		if order.PriceTierID != "" && item.PriceTiers[index].ID == order.PriceTierID {
			tier = &item.PriceTiers[index]
			break
		}
	}
	order.WalletID = clientID
	needsPrice := agencyTierNeedsPrice(order.Capability, model.DecodeSKUSelector(order.PriceSelectorJSON))
	if tier == nil {
		if needsPrice {
			return BadAuthRequest(agencySpecUnavailableMessage)
		}
		return nil
	}
	price, err := s.repo.AgencyClientPrice(clientID, item.ID, tier.SelectorKey)
	if err != nil {
		return err
	}
	if price == nil || price.UnitPriceMicrocredits == nil || order.BillingMode == "token" {
		if needsPrice {
			return BadAuthRequest(agencySpecUnavailableMessage)
		}
		if order.BillingMode == "token" {
			return nil
		}
		for _, amount := range []*int64{&order.UnitPriceMicrocredits, &order.SurchargeMicrocredits, &order.MinChargeMicrocredits, &order.AmountMicrocredits} {
			if *amount, err = agencyDefaultPrice(*amount); err != nil {
				return err
			}
		}
		order.ReservedAmountMicrocredits = order.AmountMicrocredits
		return nil
	}
	unit := *price.UnitPriceMicrocredits
	amount, err := creditAmount(unit, max(order.Quantity, 1), 10_000)
	if err != nil {
		return err
	}
	referenceSecond, err := agencyReferenceSecondPrice(price, tier.UnitPriceMicrocredits, tier.Surcharge.VideoSecondPriceMicrocredits)
	if err != nil {
		return err
	}
	surcharge, err := surchargeAmount(tier.Surcharge.ImagePriceMicrocredits, order.SurchargeImages, referenceSecond, order.SurchargeVideoSeconds, 10_000)
	if err != nil {
		return err
	}
	order.UnitPriceMicrocredits, order.MultiplierBasisPoints = unit, 10_000
	order.SurchargeMicrocredits = surcharge
	order.AmountMicrocredits = max(amount+surcharge, order.MinChargeMicrocredits)
	order.ReservedAmountMicrocredits = order.AmountMicrocredits
	return nil
}

// agencyRouteTargets 用公司的线路开关过滤执行顺序：默认线路里开放的在前，模型自己开放但不在默认线路里时排最后兜底。
func agencyRouteTargets(defaults []string, selfID string, allowed *[]string) []string {
	if len(defaults) == 0 {
		defaults = []string{selfID}
	}
	if allowed == nil {
		return defaults
	}
	targets := make([]string, 0, len(defaults)+1)
	for _, id := range defaults {
		if slices.Contains(*allowed, id) {
			targets = append(targets, id)
		}
	}
	if slices.Contains(*allowed, selfID) && !slices.Contains(targets, selfID) {
		targets = append(targets, selfID)
	}
	return targets
}

// applyAgencyRoute 按公司的线路开关改写任务的执行顺序。每次都从模型当前的默认线路算起，重试时开关有变也会跟上。
func (s *Service) applyAgencyRoute(order *model.BillingOrder, input map[string]any) error {
	if order == nil || order.WalletID == "" || order.PriceTierID == "" || normalizeCapability(order.Capability) != "video" {
		return nil
	}
	config, _ := input["config"].(map[string]any)
	if config == nil {
		return nil
	}
	item, err := s.repo.ChannelModel(order.ChannelModelID)
	if err != nil {
		return err
	}
	price, err := s.repo.AgencyClientPrice(order.WalletID, item.ID, agencyTierSelectorKey(item, order.PriceTierID))
	if err != nil || price == nil || price.Channels == nil {
		return err
	}
	defaults := channelRouteTargets(item, metadataString(config, "vquality"), int(billingQuantity("video", config["videoSeconds"])), lenAnySlice(input["referenceVideos"]) > 0)
	targets := agencyRouteTargets(defaults, item.ID, price.Channels)
	if len(targets) == 0 {
		return BadAuthRequest("这个时长或规格暂时没有开放，请调整时长、清晰度或换一个模型")
	}
	values := make([]any, len(targets))
	for index, target := range targets {
		values[index] = target
	}
	config["routeTargets"], config["routeIndex"] = values, "0"
	return nil
}

func agencyTierSelectorKey(item *model.ChannelModel, tierID string) string {
	for index := range item.PriceTiers {
		if item.PriceTiers[index].ID == tierID {
			return item.PriceTiers[index].SelectorKey
		}
	}
	return ""
}

// syncAgencyRoute 把过滤后的执行顺序写回任务正文（重试时正文仍是加密后的旧内容）。
func syncAgencyRoute(order *model.BillingOrder, raw string, input map[string]any) (string, error) {
	if order == nil || order.WalletID == "" {
		return raw, nil
	}
	config, _ := input["config"].(map[string]any)
	if config == nil || config["routeTargets"] == nil {
		return raw, nil
	}
	return replaceTaskRoute(raw, config["routeTargets"])
}

// quoteAgencyOrder 给代理公司成员报公司价；规格或线路没开放时直接报错，和真正提交时一致。
func (s *Service) quoteAgencyOrder(userID string, order *model.BillingOrder, input map[string]any) error {
	client, _, err := s.repo.AgencyMembership(userID)
	if err != nil {
		return err
	}
	if client == nil {
		return s.rejectAgencyOnlyModel(order)
	}
	if client.Status != model.AgencyClientActive {
		return BadAuthRequest(agencyDisabledMessage)
	}
	if err := s.priceAgencyOrder(order, client.ID); err != nil {
		return err
	}
	return s.applyAgencyRoute(order, input)
}

// agencyTierChannels 列出某个规格会用到的执行线路（各时长合并、按先后），没有路由规则时就是模型自己。
func agencyTierChannels(item *model.ChannelModel, selector map[string]string) []string {
	resolution := normalizeRouteResolution(firstNonEmpty(selector["vquality"], selector["imageResolution"]))
	videoInputs := []bool{false, true}
	switch selector["videoInput"] {
	case "true":
		videoInputs = []bool{true}
	case "false":
		videoInputs = []bool{false}
	}
	var result []string
	add := func(id string) {
		if !slices.Contains(result, id) {
			result = append(result, id)
		}
	}
	for _, withVideo := range videoInputs {
		matched := false
		for _, wantVideo := range []bool{true, false} {
			if wantVideo && !withVideo || matched {
				continue
			}
			for _, rule := range item.RouteRules {
				if rule.WithReferenceVideo != wantVideo || !slices.ContainsFunc(rule.Resolutions, func(value string) bool { return normalizeRouteResolution(value) == resolution }) {
					continue
				}
				matched = true
				for _, target := range rule.Targets {
					if target == channelRouteSelf {
						target = item.ID
					}
					add(target)
				}
			}
		}
		if !matched {
			add(item.ID)
		}
	}
	return result
}

func agencyPriceIndex(prices []model.AgencyClientPrice) map[string]*model.AgencyClientPrice {
	result := make(map[string]*model.AgencyClientPrice, len(prices))
	for index := range prices {
		result[prices[index].ChannelModelID+"|"+prices[index].SelectorKey] = &prices[index]
	}
	return result
}

// ModelCatalogForViewer 在租户目录之上再按查看者套一层：代理公司成员只看到已开通的规格和公司价。
func (s *Service) ModelCatalogForViewer(tenantID string, intent *ModelRequestIntent, admin bool, userID string) (*ModelCatalogResponse, error) {
	client, _, err := s.repo.AgencyMembership(userID)
	if err != nil {
		return nil, err
	}
	response, err := s.modelCatalogForTenant(tenantID, intent, admin, client != nil)
	if err != nil || client == nil {
		return response, err
	}
	prices, err := s.repo.AgencyClientPrices(client.ID)
	if err != nil {
		return nil, err
	}
	index := agencyPriceIndex(prices)
	channels := response.Channels[:0]
	for _, channel := range response.Channels {
		models := channel.Models[:0]
		for _, item := range channel.Models {
			visible, err := s.agencyCatalogModel(&item, index)
			if err != nil {
				return nil, err
			}
			if visible {
				models = append(models, item)
			}
		}
		if len(models) > 0 {
			channel.Models = models
			channels = append(channels, channel)
		}
	}
	response.Channels = channels
	return response, nil
}

func (s *Service) agencyCatalogModel(item *PublicChannelModel, prices map[string]*model.AgencyClientPrice) (bool, error) {
	video := normalizeCapability(item.Capability) == "video"
	source, err := s.repo.ChannelModel(item.ID)
	if err != nil {
		return false, err
	}
	tiers := make([]PublicChannelModelPriceTier, 0, len(item.PriceTiers))
	for _, tier := range item.PriceTiers {
		_, key, err := model.CanonicalSKUSelector(tier.Selector)
		if err != nil {
			return false, err
		}
		price := prices[source.ID+"|"+key]
		if price == nil || price.UnitPriceMicrocredits == nil || tier.BillingMode == "token" {
			if agencyTierNeedsPrice(item.Capability, tier.Selector) {
				continue
			}
			if tier.BillingMode != "token" {
				// 没填公司价的图片、音频和视频处理：显示和实际收的一样。
				amounts := []*int64{&tier.UnitPriceMicrocredits}
				if tier.Surcharge != nil {
					surcharge := *tier.Surcharge
					tier.Surcharge = &surcharge
					amounts = append(amounts, &surcharge.ImagePriceMicrocredits, &surcharge.VideoSecondPriceMicrocredits, &surcharge.MinChargeMicrocredits)
				}
				for _, amount := range amounts {
					if *amount, err = agencyDefaultPrice(*amount); err != nil {
						return false, err
					}
				}
			}
			tiers = append(tiers, tier)
			continue
		}
		if video && price.Channels != nil && len(agencyRouteTargets(agencyTierChannels(source, tier.Selector), source.ID, price.Channels)) == 0 {
			continue
		}
		if tier.Surcharge != nil {
			surcharge := *tier.Surcharge
			if surcharge.VideoSecondPriceMicrocredits, err = agencyReferenceSecondPrice(price, tier.UnitPriceMicrocredits, surcharge.VideoSecondPriceMicrocredits); err != nil {
				return false, err
			}
			tier.Surcharge = &surcharge
		}
		tier.UnitPriceMicrocredits = *price.UnitPriceMicrocredits
		tiers = append(tiers, tier)
	}
	if len(tiers) == 0 {
		return false, nil
	}
	item.PriceTiers = tiers
	item.PricingMode, item.DisplayPrice, item.PriceLabel = computeChannelModelPriceDisplay(nil, tiers)
	limitAgencyVideoOptions(item)
	return true, nil
}

// limitAgencyVideoOptions 把没开通的清晰度和参考视频从能力配置里去掉，页面上就不会出现选了才报错的选项。
func limitAgencyVideoOptions(item *PublicChannelModel) {
	video, _ := item.CapabilityConfig["video"].(map[string]any)
	if video == nil {
		return
	}
	open := map[string]bool{}
	referenceVideo, anyVideoInput := false, false
	for _, tier := range item.PriceTiers {
		resolution := normalizeRouteResolution(tier.Selector["vquality"])
		if resolution == "" {
			return
		}
		open[resolution] = true
		switch tier.Selector["videoInput"] {
		case "":
			referenceVideo = true
		case "true":
			referenceVideo, anyVideoInput = true, true
		default:
			anyVideoInput = true
		}
	}
	current, _ := video["resolutions"].([]any)
	kept := make([]any, 0, len(current))
	for _, value := range current {
		if open[normalizeRouteResolution(fmt.Sprint(value))] {
			kept = append(kept, value)
		}
	}
	if len(kept) > 0 {
		video["resolutions"] = kept
		if !open[normalizeRouteResolution(fmt.Sprint(video["defaultResolution"]))] {
			video["defaultResolution"] = kept[0]
			if item.DefaultOptions["vquality"] != nil {
				item.DefaultOptions["vquality"] = kept[0]
			}
		}
	}
	if references, _ := video["references"].(map[string]any); references != nil && anyVideoInput && !referenceVideo {
		references["maxVideos"] = 0
	}
}

type viewerIDContextKey struct{}

// ViewerID 是发起请求的用户；没有登录时为空。
func ViewerID(ctx context.Context) string {
	id, _ := ctx.Value(viewerIDContextKey{}).(string)
	return id
}

// viewerPaysRinggit：查看者属于代理公司时，开放接口和 Claude 里的报价用马币写。
func (s *Service) viewerPaysRinggit(userID string) bool {
	client, _, err := s.repo.AgencyMembership(userID)
	return err == nil && client != nil
}
