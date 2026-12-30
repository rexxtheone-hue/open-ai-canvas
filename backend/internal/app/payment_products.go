// 充值商品：前台可购买的积分档位与管理端增改。

package app

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"time"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
)

var topupProductIDPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{2,35}$`)

// TopupProducts 未登录访客也能看价格（充值页、官网），但只能看，下单仍要登录。只列出当前网站（租户）的商品。
func (s *Service) TopupProducts(ctx context.Context, actor *model.User) ([]model.TopupProduct, error) {
	if err := s.RequireFeature(FeatureCredits); err != nil {
		return nil, err
	}
	tenantID := requestTenantID(ctx)
	if actor != nil {
		tenantID = userTenantID(actor)
	}
	// 代理商还没接上自己的收款网关前，网站上不显示在线充值（钱不能进平台账户）。
	if !agencyOnlinePaymentEnabled(tenantID) {
		return []model.TopupProduct{}, nil
	}
	products, err := s.repo.TopupProducts(tenantID, false)
	if err != nil {
		return nil, err
	}
	products = visibleTopupProducts(products)
	now := time.Now()
	products = s.withPlanMonthlyCredits(decorateTopupProducts(products, now))
	if actor == nil {
		for index := range products {
			if products[index].MembersOnly && products[index].CanPurchase {
				products[index].CanPurchase, products[index].SaleStatus = false, "members_only"
			}
		}
		return products, nil
	}
	_, activePlan, err := s.activeStudioPlan(actor.ID, now)
	if err != nil {
		return nil, err
	}
	if activePlan == nil {
		for index := range products {
			if products[index].MembersOnly && products[index].CanPurchase {
				products[index].CanPurchase, products[index].SaleStatus = false, "members_only"
			}
		}
	}
	// 限购商品（如新手礼包）买满后标记出来，前台直接隐藏，免得点了才报错。
	for index := range products {
		product := &products[index]
		if !product.CanPurchase || product.SaleStrategy != model.TopupSaleStrategyPeriodic || product.PeriodDays <= 0 || product.PeriodPurchaseLimit <= 0 {
			continue
		}
		count, err := s.repo.TopupPeriodPurchaseCount(actor.ID, product.ID, now.Add(-time.Duration(product.PeriodDays)*24*time.Hour))
		if err != nil {
			return nil, err
		}
		if count >= int64(product.PeriodPurchaseLimit) {
			product.CanPurchase, product.SaleStatus = false, "purchase_limit"
		}
	}
	return products, nil
}

// visibleTopupProducts 去掉只能从专属页面购买的商品（如课程），充值列表不显示它们。
func visibleTopupProducts(products []model.TopupProduct) []model.TopupProduct {
	visible := make([]model.TopupProduct, 0, len(products))
	for _, product := range products {
		if !product.Hidden {
			visible = append(visible, product)
		}
	}
	return visible
}

// TopupProductByID 给专属页面（如课程页）读取一款商品，隐藏的商品也读得到；访客可看，下单仍要登录。
func (s *Service) TopupProductByID(ctx context.Context, actor *model.User, id string) (*model.TopupProduct, error) {
	if err := s.RequireFeature(FeatureCredits); err != nil {
		return nil, err
	}
	tenantID := requestTenantID(ctx)
	if actor != nil {
		tenantID = userTenantID(actor)
	}
	product, err := s.repo.TenantTopupProduct(tenantID, id)
	if err != nil || !product.Enabled || !agencyOnlinePaymentEnabled(tenantID) {
		return nil, BadAuthRequest("充值商品不存在或已停用")
	}
	now := time.Now()
	item := &decorateTopupProducts([]model.TopupProduct{*product}, now)[0]
	if actor != nil && item.CanPurchase && item.SaleStrategy == model.TopupSaleStrategyPeriodic && item.PeriodDays > 0 && item.PeriodPurchaseLimit > 0 {
		count, err := s.repo.TopupPeriodPurchaseCount(actor.ID, item.ID, now.Add(-time.Duration(item.PeriodDays)*24*time.Hour))
		if err != nil {
			return nil, err
		}
		if count >= int64(item.PeriodPurchaseLimit) {
			item.CanPurchase, item.SaleStatus = false, "purchase_limit"
		}
	}
	return item, nil
}

// withPlanMonthlyCredits 把按月发放的会员商品的展示积分换成套餐的每月积分。
func (s *Service) withPlanMonthlyCredits(products []model.TopupProduct) []model.TopupProduct {
	plans := map[string]*model.StudioPlan{}
	for index := range products {
		product := &products[index]
		if product.PlanMonths <= 0 || product.PlanID == "" {
			continue
		}
		plan, cached := plans[product.PlanID]
		if !cached {
			plan, _ = s.repo.StudioPlan(product.PlanID)
			plans[product.PlanID] = plan
		}
		if plan != nil {
			product.CreditsMicrocredits = plan.MonthlyCreditsMicrocredits
		}
	}
	return products
}

func (s *Service) AdminTopupProducts(actor *model.User) ([]model.TopupProduct, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	products, err := s.repo.TopupProducts(userTenantID(actor), true)
	if err != nil {
		return nil, err
	}
	return decorateTopupProducts(products, time.Now()), nil
}

func decorateTopupProducts(products []model.TopupProduct, now time.Time) []model.TopupProduct {
	for index := range products {
		product := &products[index]
		if product.SaleStrategy == "" {
			product.SaleStrategy = model.TopupSaleStrategyUnlimited
		}
		product.CanPurchase = product.Enabled
		product.SaleStatus = "on_sale"
		if !product.Enabled {
			product.CanPurchase = false
			product.SaleStatus = "disabled"
		} else if product.SaleStrategy == model.TopupSaleStrategyInventory && product.StockRemaining <= 0 {
			product.CanPurchase = false
			product.SaleStatus = "sold_out"
		} else if product.SaleStrategy == model.TopupSaleStrategyTimed {
			if product.SaleStartAt != nil && now.Before(*product.SaleStartAt) {
				product.CanPurchase = false
				product.SaleStatus = "upcoming"
			} else if product.SaleEndAt != nil && !now.Before(*product.SaleEndAt) {
				product.CanPurchase = false
				product.SaleStatus = "ended"
			}
		}
	}
	return products
}

func (s *Service) CreateTopupProduct(actor *model.User, request TopupProductRequest) (*model.TopupProduct, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	id := newID()
	if custom := strings.TrimSpace(request.ID); custom != "" {
		if !topupProductIDPattern.MatchString(custom) {
			return nil, BadAuthRequest("商品编号只能用小写字母、数字和连字符，3 到 36 位")
		}
		if _, err := s.repo.TopupProduct(custom); err == nil {
			return nil, BadAuthRequest("商品编号已被使用")
		}
		id = custom
	}
	product, err := topupProductFromRequest(id, actor.ID, request, 0, 0)
	if err != nil {
		return nil, err
	}
	if err := s.validateTopupPlan(product.PlanID); err != nil {
		return nil, err
	}
	product.TenantID = userTenantID(actor)
	if err := s.repo.CreateTopupProduct(product); err != nil {
		return nil, err
	}
	if err := s.appendAdminAudit(actor, "topup_product.create", "topup_product", product.ID, "创建积分充值商品", map[string]any{"amountFen": product.AmountFen, "creditsMicrocredits": product.CreditsMicrocredits, "saleStrategy": product.SaleStrategy}); err != nil {
		return nil, err
	}
	return product, nil
}

func (s *Service) UpdateTopupProduct(actor *model.User, id string, request TopupProductRequest) (*model.TopupProduct, error) {
	if err := s.RequireAdmin(actor); err != nil {
		return nil, err
	}
	id = strings.TrimSpace(id)
	var product *model.TopupProduct
	// 已售数量必须在锁住商品行之后计算，否则会覆盖并发下单扣减或关单退回的库存。
	err := s.repo.UpdateTopupProduct(id, func(existing *model.TopupProduct) (*model.TopupProduct, error) {
		if existing.TenantID != userTenantID(actor) {
			return nil, gorm.ErrRecordNotFound
		}
		consumed := existing.StockTotal - existing.StockRemaining
		if existing.SaleStrategy != model.TopupSaleStrategyInventory {
			consumed = 0
		}
		built, buildErr := topupProductFromRequest(id, actor.ID, request, existing.StockTotal, consumed)
		if buildErr != nil {
			return nil, buildErr
		}
		if planErr := s.validateTopupPlan(built.PlanID); planErr != nil {
			return nil, planErr
		}
		product = built
		return built, nil
	})
	if err != nil {
		return nil, err
	}
	if err := s.appendAdminAudit(actor, "topup_product.update", "topup_product", product.ID, "更新积分充值商品", map[string]any{"enabled": product.Enabled, "saleStrategy": product.SaleStrategy}); err != nil {
		return nil, err
	}
	return s.repo.TenantTopupProduct(userTenantID(actor), product.ID)
}

func topupProductFromRequest(id, actorID string, request TopupProductRequest, stockArgs ...int64) (*model.TopupProduct, error) {
	var consumed int64
	if len(stockArgs) > 1 {
		consumed = stockArgs[1]
	}
	name := strings.TrimSpace(request.Name)
	if name == "" || len([]rune(name)) > 120 {
		return nil, BadAuthRequest("充值商品名称不能为空且不能超过 120 个字符")
	}
	if request.AmountFen <= 0 || request.AmountFen > 100_000_000 {
		return nil, BadAuthRequest("充值金额必须为 1 分至 100 万元")
	}
	planID := strings.TrimSpace(request.PlanID)
	if request.PlanMonths < 0 || request.PlanMonths > 36 || (request.PlanMonths > 0 && planID == "") {
		return nil, BadAuthRequest("按月发放积分的商品必须绑定会员套餐，月数为 1 到 36")
	}
	if request.CreditValidMonths < 0 || request.CreditValidMonths > 120 {
		return nil, BadAuthRequest("积分有效期必须为 0 到 120 个月")
	}
	if request.PlanMonths > 0 {
		// 按月发放的会员商品，积分以套餐的每月积分为准。
		request.CreditsMicrocredits = 0
	} else if request.CreditsMicrocredits <= 0 || request.CreditsMicrocredits > maxTopupCreditsMicrocredits {
		return nil, BadAuthRequest("充值积分必须为 0.000001 至 10 亿积分")
	}
	if request.AffiliateFixedFen < 0 || request.AffiliateFixedFen > request.AmountFen {
		return nil, BadAuthRequest("固定推广佣金必须在 0 到售价之间")
	}
	currency := normalizedTopupCurrency(request.Currency)
	if !supportedTopupCurrency(currency) {
		return nil, BadAuthRequest("不支持的结算币种")
	}
	strategy := request.SaleStrategy
	if strategy == "" {
		strategy = model.TopupSaleStrategyUnlimited
	}
	if strategy != model.TopupSaleStrategyUnlimited && strategy != model.TopupSaleStrategyPeriodic && strategy != model.TopupSaleStrategyInventory && strategy != model.TopupSaleStrategyTimed {
		return nil, BadAuthRequest("上架策略无效")
	}
	if strategy == model.TopupSaleStrategyPeriodic && (request.PeriodDays <= 0 || request.PeriodDays > 3650 || request.PeriodPurchaseLimit <= 0 || request.PeriodPurchaseLimit > 100000) {
		return nil, BadAuthRequest("周期性商品需设置有效的周期天数和购买次数")
	}
	if strategy == model.TopupSaleStrategyInventory && request.StockTotal <= 0 {
		return nil, BadAuthRequest("库存性商品库存必须大于 0")
	}
	if strategy == model.TopupSaleStrategyTimed && (request.SaleStartAt == nil || request.SaleEndAt == nil || !request.SaleEndAt.After(*request.SaleStartAt)) {
		return nil, BadAuthRequest("限时商品必须设置有效的发售和结束时间")
	}
	stockRemaining := int64(0)
	if strategy == model.TopupSaleStrategyInventory {
		if consumed < 0 {
			consumed = 0
		}
		if request.StockTotal < consumed {
			return nil, BadAuthRequest(fmt.Sprintf("库存不能低于已售数量（至少 %d）", consumed))
		}
		stockRemaining = request.StockTotal - consumed
	}
	return &model.TopupProduct{
		ID: id, Name: name, Description: truncateRunes(strings.TrimSpace(request.Description), 500),
		AmountFen: request.AmountFen, Currency: currency, CreditsMicrocredits: request.CreditsMicrocredits,
		PlanID: planID, PlanMonths: request.PlanMonths, MembersOnly: request.MembersOnly, CreditValidMonths: request.CreditValidMonths,
		Hidden: request.Hidden, AffiliateFixedFen: request.AffiliateFixedFen,
		Enabled: request.Enabled, SortOrder: request.SortOrder, SaleStrategy: strategy,
		PeriodDays: request.PeriodDays, PeriodPurchaseLimit: request.PeriodPurchaseLimit,
		StockTotal: request.StockTotal, StockRemaining: stockRemaining,
		SaleStartAt: request.SaleStartAt, SaleEndAt: request.SaleEndAt,
		CreatedBy: actorID, UpdatedBy: actorID,
	}, nil
}
