// 代理公司成员自己看的钱包、用量、月结单，以及开放接口和 Claude 里的马币报价。

package app

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"
)

const agencyPriceNote = "This user belongs to a company account and pays in Malaysian ringgit. Quote the priceMYR / balanceMYR values (RM) only and never mention credits."

// AgencyWalletView 是成员看到的公司钱包信息；员工看不到余额，只看到自己的用量和上限。
type AgencyWalletView struct {
	ClientID                 string `json:"clientId"`
	Name                     string `json:"name"`
	Role                     string `json:"role"`
	Active                   bool   `json:"active"`
	BalanceHidden            bool   `json:"balanceHidden"`
	MonthSpentMicrocredits   int64  `json:"monthSpentMicrocredits"`
	MonthlyLimitMicrocredits int64  `json:"monthlyLimitMicrocredits"`
	// ActiveTasks 和 ActiveTaskLimit 都是全公司合计。
	ActiveTasks     int64 `json:"activeTasks"`
	ActiveTaskLimit int   `json:"activeTaskLimit"`
	// Tier 只给负责人：现在的等级和充值赠送。
	Tier *AgencyTier `json:"tier,omitempty"`
}

// AgencySession 放在登录会话里，页面据此把金额换成 RM、收起积分入口。
type AgencySession struct {
	ClientID string `json:"clientId"`
	Name     string `json:"name"`
	Role     string `json:"role"`
}

func (s *Service) AgencySession(user *model.User) (*AgencySession, error) {
	if user == nil {
		return nil, nil
	}
	client, member, err := s.repo.AgencyMembership(user.ID)
	if err != nil || client == nil {
		return nil, err
	}
	return &AgencySession{ClientID: client.ID, Name: client.Name, Role: member.Role}, nil
}

func (s *Service) agencyWalletView(user *model.User) (*AgencyWalletView, error) {
	client, member, err := s.repo.AgencyMembership(user.ID)
	if err != nil || client == nil {
		return nil, err
	}
	spending, err := s.repo.AgencySpending(client.ID, user.ID, agencyMonthStart(time.Now()))
	if err != nil {
		return nil, err
	}
	activeTasks, err := s.repo.ActiveTaskCountForUser(user.ID)
	if err != nil {
		return nil, err
	}
	var tier *AgencyTier
	if member.Role == model.AgencyMemberOwner {
		if tier, err = s.agencyTier(client.ID, time.Now()); err != nil {
			return nil, err
		}
	}
	return &AgencyWalletView{
		Tier:     tier,
		ClientID: client.ID, Name: client.Name, Role: member.Role, Active: client.Status == model.AgencyClientActive,
		BalanceHidden: member.Role != model.AgencyMemberOwner, MonthSpentMicrocredits: spending[user.ID], MonthlyLimitMicrocredits: member.MonthlyLimitMicrocredits,
		ActiveTasks: activeTasks, ActiveTaskLimit: client.TaskLimit(),
	}, nil
}

// agencyWallet 返回公司钱包；不是代理公司成员时返回 nil。负责人看全公司余额和流水，员工只看自己的扣款。
func (s *Service) agencyWallet(user *model.User, entryType string, page, limit int) (*WalletSummary, error) {
	view, err := s.agencyWalletView(user)
	if err != nil || view == nil {
		return nil, err
	}
	summary := &WalletSummary{Account: model.CreditAccount{UserID: user.ID}, Page: page, Limit: limit, Agency: view}
	if view.BalanceHidden {
		summary.Entries, summary.Total, err = s.repo.AgencyMemberLedger(view.ClientID, user.ID, limit, (page-1)*limit)
	} else {
		account, accountErr := s.repo.CreditAccount(view.ClientID)
		if accountErr != nil {
			return nil, accountErr
		}
		summary.Account = *account
		summary.Account.UserID = user.ID
		summary.Entries, summary.Total, err = s.repo.CreditLedger(view.ClientID, strings.TrimSpace(entryType), limit, (page-1)*limit)
	}
	if err != nil {
		return nil, err
	}
	names, err := s.agencyModelNames()
	if err != nil {
		return nil, err
	}
	for index := range summary.Entries {
		entry := &summary.Entries[index]
		entry.Model = firstNonEmpty(names[entry.Model], entry.Model)
		// 线路和操作人是平台内部信息；员工的流水里也不带公司余额。
		entry.ChannelID, entry.ActorUserID = "", ""
		if view.BalanceHidden {
			entry.AvailableAfterMicrocredits, entry.ReservedAfterMicrocredits = 0, 0
		}
	}
	return summary, nil
}

func (s *Service) agencyOpenAPIAccount(ctx context.Context, user *model.User) (*OpenAPIAccount, error) {
	view, err := s.agencyWalletView(user)
	if err != nil || view == nil {
		return nil, err
	}
	result := &OpenAPIAccount{ID: user.ID, Username: user.Username, DisplayName: user.DisplayName, Email: user.Email, Company: view.Name, PriceNote: agencyPriceNote}
	if view.BalanceHidden {
		result.BalanceMYR = formatRinggit(view.MonthSpentMicrocredits) + " used this month"
		if view.MonthlyLimitMicrocredits > 0 {
			result.BalanceMYR += " of a " + formatRinggit(view.MonthlyLimitMicrocredits) + " limit"
		}
		result.BalanceMYR += "; only the company owner can see the company balance"
	} else {
		account, err := s.repo.CreditAccount(view.ClientID)
		if err != nil {
			return nil, err
		}
		result.BalanceMYR = formatRinggit(account.AvailableMicrocredits) + " available"
	}
	if base := s.tenantSiteURL(TenantFromContext(ctx)); base != nil {
		result.StudioURL = strings.TrimRight(base.String(), "/") + "/studio"
	}
	return result, nil
}

// helpAssistantAgencyPrompt 让帮助助手对代理公司成员只讲马币；角色决定能不能说公司余额。
func helpAssistantAgencyPrompt(agency *AgencySession) string {
	rule := "这位用户是公司员工，看不到公司余额；问到余额时请对方问公司负责人。"
	if agency.Role == model.AgencyMemberOwner {
		rule = "这位用户是公司负责人，可以看公司余额、月结单，并给员工设每月上限；在公司账户的「成员与上限」里填员工邮箱可以邀请，也可以移除员工，员工登录后要自己答应才算加入。"
	}
	return fmt.Sprintf("\n## 这位用户属于代理公司「%s」（优先于上面和知识库里的积分规则）\n- 用公司的马币钱包付款，价格和余额一律说 RM，不要提积分、充值包、兑换码、签到、会员、推广或任何优惠活动。\n- 加余额：公司转账给平台后由管理员入账，不能在网站上自己充值。生成失败会自动退回马币。\n- 余额、用量和月结单都在右上角的公司账户里。%s\n", agency.Name, rule)
}

func ringgitPrices(tiers []PublicChannelModelPriceTier) []OpenAPIPrice {
	prices := make([]OpenAPIPrice, 0, len(tiers))
	for _, tier := range tiers {
		price := OpenAPIPrice{Tier: openAPIPriceTier(tier.Selector), Unit: "billed by tokens; call estimate_cost for the exact price"}
		switch tier.BillingMode {
		case "per_second":
			price.Unit, price.PriceMYR = "RM per output second", formatRinggit(tier.UnitPriceMicrocredits)
			if tier.Surcharge != nil && tier.Surcharge.MinChargeMicrocredits > 0 {
				price.Unit += ", minimum " + formatRinggit(tier.Surcharge.MinChargeMicrocredits) + " per generation"
			}
		case "fixed_request":
			price.Unit, price.PriceMYR = "RM per generation", formatRinggit(tier.UnitPriceMicrocredits)
		}
		prices = append(prices, price)
	}
	return prices
}

func addRinggitPrice(out map[string]any, eachMicrocredits int64, count int) {
	out["priceEachMYR"] = formatRinggit(eachMicrocredits)
	out["priceMYR"] = formatRinggit(eachMicrocredits * int64(count))
	out["priceNote"] = agencyPriceNote
}

// AgencyStatementLine 是月结单的一行：某个成员用某个模型规格的合计。
type AgencyStatementLine struct {
	repository.AgencyStatementRow
	Selector map[string]string `json:"selector"`
}

type AgencyStatement struct {
	ClientName        string                `json:"clientName"`
	Month             string                `json:"month"`
	Lines             []AgencyStatementLine `json:"lines"`
	TotalMicrocredits int64                 `json:"totalMicrocredits"`
	// TopupMicrocredits 只给负责人和平台看。
	TopupMicrocredits int64 `json:"topupMicrocredits"`
}

func agencyStatementPeriod(month string) (time.Time, time.Time, error) {
	if strings.TrimSpace(month) == "" {
		start := agencyMonthStart(time.Now())
		return start, start.AddDate(0, 1, 0), nil
	}
	start, err := time.ParseInLocation("2006-01", strings.TrimSpace(month), tenantBillingZone)
	if err != nil {
		return time.Time{}, time.Time{}, BadAuthRequest("月份格式应为 2026-12")
	}
	return start, start.AddDate(0, 1, 0), nil
}

func (s *Service) agencyStatement(client model.AgencyClient, userID, month string) (*AgencyStatement, error) {
	start, end, err := agencyStatementPeriod(month)
	if err != nil {
		return nil, err
	}
	rows, err := s.repo.AgencyStatement(client.ID, userID, start, end)
	if err != nil {
		return nil, err
	}
	names, err := s.agencyModelNames()
	if err != nil {
		return nil, err
	}
	statement := &AgencyStatement{ClientName: client.Name, Month: start.Format("2006-01"), Lines: make([]AgencyStatementLine, 0, len(rows))}
	for _, row := range rows {
		row.ModelName = firstNonEmpty(names[row.Model], row.Model)
		statement.TotalMicrocredits += row.AmountMicrocredits
		statement.Lines = append(statement.Lines, AgencyStatementLine{AgencyStatementRow: row, Selector: model.DecodeSKUSelector(row.SelectorJSON)})
	}
	if userID == "" {
		if statement.TopupMicrocredits, err = s.repo.AgencyWalletTotals(client.ID, start, end); err != nil {
			return nil, err
		}
	}
	return statement, nil
}

func agencyPriceModelName(item *model.ChannelModel) string {
	return firstNonEmpty(strings.TrimSpace(item.ChannelLabel), strings.TrimSpace(item.DisplayName), item.ModelKey)
}

// agencyModelNames 把订单里的模型键换成前台名称；只作后台线路的模型用它所属入口模型的名称。
func (s *Service) agencyModelNames() (map[string]string, error) {
	channels, err := s.repo.SystemChannels(true)
	if err != nil {
		return nil, err
	}
	names := map[string]string{}
	keys := map[string]string{}
	var entries []*model.ChannelModel
	for _, channel := range channels {
		models, err := s.repo.ChannelModels(channel.ID, true)
		if err != nil {
			return nil, err
		}
		for index := range models {
			item := &models[index]
			keys[item.ID] = item.ModelKey
			if !item.RouteOnly && (names[item.ModelKey] == "" || item.Enabled) {
				names[item.ModelKey] = agencyPriceModelName(item)
			}
			if !item.RouteOnly && item.Enabled && len(item.RouteRules) > 0 {
				entries = append(entries, item)
			}
		}
	}
	for _, item := range entries {
		for _, rule := range item.RouteRules {
			for _, target := range rule.Targets {
				if key := keys[target]; key != "" && names[key] == "" {
					names[key] = agencyPriceModelName(item)
				}
			}
		}
	}
	return names, nil
}

func (s *Service) requireAgencyMember(user *model.User) (*model.AgencyClient, *model.AgencyClientMember, error) {
	if user == nil {
		return nil, nil, Unauthorized("请先登录")
	}
	client, member, err := s.repo.AgencyMembership(user.ID)
	if err != nil {
		return nil, nil, err
	}
	if client == nil {
		return nil, nil, Forbidden("当前账号不属于代理公司")
	}
	return client, member, nil
}

func (s *Service) requireAgencyOwner(user *model.User) (*model.AgencyClient, error) {
	client, member, err := s.requireAgencyMember(user)
	if err != nil {
		return nil, err
	}
	if member.Role != model.AgencyMemberOwner {
		return nil, Forbidden("只有公司负责人可以查看")
	}
	return client, nil
}

// MyAgencyStatement：负责人看全公司，员工只看自己。
func (s *Service) MyAgencyStatement(user *model.User, month string) (*AgencyStatement, error) {
	client, member, err := s.requireAgencyMember(user)
	if err != nil {
		return nil, err
	}
	userID := ""
	if member.Role != model.AgencyMemberOwner {
		userID = user.ID
	}
	return s.agencyStatement(*client, userID, month)
}

// SetMyAgencyMemberLimit 让负责人给员工设每月上限；角色只能由平台改。
func (s *Service) SetMyAgencyMemberLimit(user *model.User, memberID string, limit int64) (*AgencyTeam, error) {
	client, err := s.requireAgencyOwner(user)
	if err != nil {
		return nil, err
	}
	members, err := s.repo.AgencyMembers(client.ID)
	if err != nil {
		return nil, err
	}
	position := slices.IndexFunc(members, func(item repository.AgencyMemberRow) bool { return item.UserID == memberID })
	if position < 0 {
		return nil, NotFound("这个账号不在公司里")
	}
	role, err := normalizeAgencyMember(members[position].Role, limit)
	if err != nil {
		return nil, err
	}
	if _, err := s.repo.UpdateAgencyMember(client.ID, memberID, role, limit); err != nil {
		return nil, err
	}
	return s.agencyTeam(client.ID)
}

func AgencyStatementCSV(statement *AgencyStatement) ([]byte, error) {
	rows := [][]string{{"公司", statement.ClientName}, {"月份", statement.Month}, {}, {"成员", "模型", "规格", "次数", "计费秒数", "金额 RM"}}
	for _, line := range statement.Lines {
		seconds := ""
		if line.BillingMode == "per_second" {
			seconds = fmt.Sprint(line.Quantity)
		}
		rows = append(rows, []string{firstNonEmpty(line.DisplayName, line.Username, "已删除的账号"), line.ModelName, agencySpecLabel(line.Selector), fmt.Sprint(line.Jobs), seconds, fmt.Sprintf("%.4f", microcreditsToRinggit(line.AmountMicrocredits))})
	}
	rows = append(rows, []string{"合计", "", "", "", "", fmt.Sprintf("%.2f", microcreditsToRinggit(statement.TotalMicrocredits))})
	return paymentCSV(rows)
}

func agencySpecLabel(selector map[string]string) string {
	parts := []string{}
	for _, key := range []string{"vquality", "imageResolution", "quality"} {
		if value := strings.TrimSpace(selector[key]); value != "" {
			if value == "2160p" {
				value = "4K"
			}
			parts = append(parts, value)
		}
	}
	if selector["videoInput"] == "true" {
		parts = append(parts, "有参考视频")
	}
	return strings.Join(parts, " ")
}
