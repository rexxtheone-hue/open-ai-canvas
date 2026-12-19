// 代理公司的后台管理：公司、成员、钱包充值和月结单，全部只给平台管理员。

package app

import (
	"errors"
	"strings"
	"time"

	"yingce/backend/internal/model"
	"yingce/backend/internal/repository"

	"gorm.io/gorm"
)

const maxAgencyTopupMicrocredits = 1_000_000 * model.AgencyMicrocreditsPerRinggit

type AgencyClientSummary struct {
	model.AgencyClient
	AvailableMicrocredits  int64                        `json:"availableMicrocredits"`
	ReservedMicrocredits   int64                        `json:"reservedMicrocredits"`
	MonthSpentMicrocredits int64                        `json:"monthSpentMicrocredits"`
	PricedSpecs            int                          `json:"pricedSpecs"`
	Tier                   *AgencyTier                  `json:"tier"`
	Members                []repository.AgencyMemberRow `json:"members"`
}

type AgencyClientRequest struct {
	Name            string `json:"name"`
	Note            string `json:"note"`
	Status          string `json:"status"`
	ActiveTaskLimit int    `json:"activeTaskLimit"`
	CopyFrom        string `json:"copyFrom"`
	OwnerAccount    string `json:"ownerAccount"`
}

func (s *Service) agencyClientSummary(client model.AgencyClient) (*AgencyClientSummary, error) {
	account, err := s.repo.CreditAccount(client.ID)
	if err != nil {
		return nil, err
	}
	members, err := s.agencyMembers(client.ID)
	if err != nil {
		return nil, err
	}
	prices, err := s.repo.AgencyClientPrices(client.ID)
	if err != nil {
		return nil, err
	}
	spending, err := s.repo.AgencySpending(client.ID, "", agencyMonthStart(time.Now()))
	if err != nil {
		return nil, err
	}
	tier, err := s.agencyTier(client.ID, time.Now())
	if err != nil {
		return nil, err
	}
	client.ActiveTaskLimit = client.TaskLimit()
	summary := &AgencyClientSummary{Tier: tier, AgencyClient: client, AvailableMicrocredits: account.AvailableMicrocredits, ReservedMicrocredits: account.ReservedMicrocredits, Members: members}
	for _, spent := range spending {
		summary.MonthSpentMicrocredits += spent
	}
	for _, price := range prices {
		if price.UnitPriceMicrocredits != nil {
			summary.PricedSpecs++
		}
	}
	return summary, nil
}

func (s *Service) agencyMembers(clientID string) ([]repository.AgencyMemberRow, error) {
	members, err := s.repo.AgencyMembers(clientID)
	if err != nil {
		return nil, err
	}
	spending, err := s.repo.AgencySpending(clientID, "", agencyMonthStart(time.Now()))
	if err != nil {
		return nil, err
	}
	for index := range members {
		members[index].MonthMicrocredits = spending[members[index].UserID]
	}
	if members == nil {
		members = []repository.AgencyMemberRow{}
	}
	return members, nil
}

func (s *Service) AdminAgencyClients(actor *model.User) ([]AgencyClientSummary, error) {
	if err := s.requirePlatformOperator(actor); err != nil {
		return nil, err
	}
	clients, err := s.repo.AgencyClients()
	if err != nil {
		return nil, err
	}
	result := make([]AgencyClientSummary, 0, len(clients))
	for _, client := range clients {
		summary, err := s.agencyClientSummary(client)
		if err != nil {
			return nil, err
		}
		result = append(result, *summary)
	}
	return result, nil
}

func (s *Service) adminAgencyClient(actor *model.User, id string) (*model.AgencyClient, error) {
	if err := s.requirePlatformOperator(actor); err != nil {
		return nil, err
	}
	client, err := s.repo.AgencyClient(strings.TrimSpace(id))
	if err != nil {
		return nil, err
	}
	if client == nil {
		return nil, NotFound("找不到这家代理公司")
	}
	return client, nil
}

func normalizeAgencyClient(client *model.AgencyClient, req AgencyClientRequest) error {
	client.Name, client.Note = strings.TrimSpace(req.Name), strings.TrimSpace(req.Note)
	if client.Name == "" || len([]rune(client.Name)) > 60 {
		return BadAuthRequest("请填写公司名称（不超过 60 字）")
	}
	if len([]rune(client.Note)) > 200 {
		return BadAuthRequest("备注不能超过 200 字")
	}
	// 没填就是起点 10 个。
	client.ActiveTaskLimit = req.ActiveTaskLimit
	if client.ActiveTaskLimit == 0 {
		client.ActiveTaskLimit = model.AgencyMinTaskLimit
	}
	if client.ActiveTaskLimit < model.AgencyMinTaskLimit || client.ActiveTaskLimit > 100 {
		return BadAuthRequest("公司同时生成数量必须为 10 到 100")
	}
	client.Status = firstNonEmpty(req.Status, client.Status, model.AgencyClientActive)
	if client.Status != model.AgencyClientActive && client.Status != model.AgencyClientDisabled {
		return BadAuthRequest("状态只能是 active 或 disabled")
	}
	return nil
}

func (s *Service) AdminCreateAgencyClient(actor *model.User, req AgencyClientRequest) (*AgencyClientSummary, error) {
	if err := s.requirePlatformOperator(actor); err != nil {
		return nil, err
	}
	now := time.Now()
	client := model.AgencyClient{ID: newID(), CreatedAt: now, UpdatedAt: now}
	if err := normalizeAgencyClient(&client, req); err != nil {
		return nil, err
	}
	// 先确认负责人账号可用再建公司，免得留下一家没有人的公司。
	var owner *model.User
	if strings.TrimSpace(req.OwnerAccount) != "" {
		user, err := s.agencyCandidate(req.OwnerAccount)
		if err != nil {
			return nil, err
		}
		owner = user
	}
	copyFrom := strings.TrimSpace(req.CopyFrom)
	if copyFrom != "" {
		if _, err := s.adminAgencyClient(actor, copyFrom); err != nil {
			return nil, err
		}
	}
	if err := s.repo.CreateAgencyClient(&client, copyFrom); err != nil {
		return nil, err
	}
	if err := s.appendAdminAudit(actor, "agency_client.create", "agency_client", client.ID, "新建代理公司 "+client.Name, map[string]any{"copyFrom": copyFrom}); err != nil {
		return nil, err
	}
	if owner != nil {
		if err := s.addAgencyMember(actor, client, owner, model.AgencyMemberOwner, 0); err != nil {
			return nil, err
		}
	}
	return s.agencyClientSummary(client)
}

func (s *Service) AdminUpdateAgencyClient(actor *model.User, id string, req AgencyClientRequest) (*AgencyClientSummary, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	previous := client.Status
	if err := normalizeAgencyClient(client, req); err != nil {
		return nil, err
	}
	if err := s.repo.UpdateAgencyClient(client); err != nil {
		return nil, err
	}
	if err := s.appendAdminAudit(actor, "agency_client.update", "agency_client", client.ID, "修改代理公司 "+client.Name, map[string]any{"status": client.Status, "previousStatus": previous, "activeTaskLimit": client.ActiveTaskLimit}); err != nil {
		return nil, err
	}
	return s.agencyClientSummary(*client)
}

type AgencyTopupRequest struct {
	// AmountSen 是马币仙；负数表示扣减（改错账用）。
	AmountSen      int64  `json:"amountSen"`
	Note           string `json:"note"`
	IdempotencyKey string `json:"idempotencyKey"`
}

// AdminAgencyTopup 给公司钱包加余额；同一个 idempotencyKey 只入账一次。
func (s *Service) AdminAgencyTopup(actor *model.User, id string, req AgencyTopupRequest) (*AgencyClientSummary, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	const perSen = model.AgencyMicrocreditsPerRinggit / 100
	if req.AmountSen == 0 || req.AmountSen > maxAgencyTopupMicrocredits/perSen || req.AmountSen < -maxAgencyTopupMicrocredits/perSen {
		return nil, BadAuthRequest("请填写有效的马币金额")
	}
	amount := req.AmountSen * perSen
	note := truncateRunes(strings.TrimSpace(req.Note), 200)
	if amount < 0 {
		if note == "" {
			return nil, BadAuthRequest("扣减余额必须写原因")
		}
		if _, err := s.repo.AdjustCredits(client.ID, actor.ID, amount, note); err != nil {
			if errors.Is(err, repository.ErrInsufficientCredits) {
				return nil, BadAuthRequest("公司可用余额不够扣")
			}
			return nil, err
		}
	} else {
		key := strings.TrimSpace(req.IdempotencyKey)
		if key == "" || len(key) > 64 {
			return nil, BadAuthRequest("充值缺少幂等标识，请刷新页面重试")
		}
		_, granted, err := s.repo.GrantCreditsOnce(client.ID, model.CreditLedgerAdminGrant, amount, "agency-topup:"+client.ID+":"+key, firstNonEmpty(note, "转账充值"))
		if err != nil {
			return nil, err
		}
		if !granted {
			return s.agencyClientSummary(*client)
		}
	}
	if err := s.appendAdminAudit(actor, "agency_client.topup", "agency_client", client.ID, client.Name+" 余额 "+formatRinggit(amount), map[string]any{"amountSen": req.AmountSen, "note": note}); err != nil {
		return nil, err
	}
	return s.agencyClientSummary(*client)
}

type AgencyLedgerPage struct {
	Entries []model.CreditLedgerEntry `json:"entries"`
	Total   int64                     `json:"total"`
	Page    int                       `json:"page"`
	Limit   int                       `json:"pageSize"`
}

func (s *Service) AdminAgencyLedger(actor *model.User, id string, page, limit int) (*AgencyLedgerPage, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	page, limit = normalizeAdminPage(page, limit)
	entries, total, err := s.repo.CreditLedger(client.ID, "", limit, (page-1)*limit)
	if err != nil {
		return nil, err
	}
	return &AgencyLedgerPage{Entries: entries, Total: total, Page: page, Limit: limit}, nil
}

type AgencyMemberRequest struct {
	Account                  string `json:"account"`
	Role                     string `json:"role"`
	MonthlyLimitMicrocredits int64  `json:"monthlyLimitMicrocredits"`
}

// agencyCandidate 按邮箱或用户名找平台用户；代理公司只收平台网站的普通账号。
func (s *Service) agencyCandidate(account string) (*model.User, error) {
	account = strings.TrimSpace(account)
	user, err := s.repo.ForTenant(model.PlatformTenantID).UserByAccount(account)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, BadAuthRequest("找不到这个账号，请先让对方在网站注册：" + account)
	}
	if err != nil {
		return nil, err
	}
	if user.Role != model.UserRoleUser {
		return nil, BadAuthRequest("管理员和后台员工的账号不能加入代理公司")
	}
	client, _, err := s.repo.AgencyMembership(user.ID)
	if err != nil {
		return nil, err
	}
	if client != nil {
		return nil, BadAuthRequest("这个账号已经属于代理公司「" + client.Name + "」")
	}
	return user, nil
}

func normalizeAgencyMember(role string, limit int64) (string, error) {
	role = firstNonEmpty(strings.TrimSpace(role), model.AgencyMemberStaff)
	if role != model.AgencyMemberOwner && role != model.AgencyMemberStaff {
		return "", BadAuthRequest("角色只能是负责人或员工")
	}
	if limit < 0 || limit > maxAgencyTopupMicrocredits {
		return "", BadAuthRequest("每月上限无效")
	}
	return role, nil
}

func (s *Service) addAgencyMember(actor *model.User, client model.AgencyClient, user *model.User, role string, limit int64) error {
	now := time.Now()
	added, err := s.repo.AddAgencyMember(&model.AgencyClientMember{UserID: user.ID, ClientID: client.ID, Role: role, MonthlyLimitMicrocredits: limit, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		return err
	}
	if !added {
		return BadAuthRequest("这个账号已经属于一家代理公司")
	}
	return s.appendAdminAudit(actor, "agency_client.member.add", "user", user.ID, client.Name+" 加入成员 "+user.Username, map[string]any{"clientId": client.ID, "role": role, "monthlyLimitMicrocredits": limit})
}

func (s *Service) AdminAddAgencyMember(actor *model.User, id string, req AgencyMemberRequest) ([]repository.AgencyMemberRow, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	role, err := normalizeAgencyMember(req.Role, req.MonthlyLimitMicrocredits)
	if err != nil {
		return nil, err
	}
	user, err := s.agencyCandidate(req.Account)
	if err != nil {
		return nil, err
	}
	if err := s.addAgencyMember(actor, *client, user, role, req.MonthlyLimitMicrocredits); err != nil {
		return nil, err
	}
	return s.agencyMembers(client.ID)
}

func (s *Service) AdminUpdateAgencyMember(actor *model.User, id, userID string, req AgencyMemberRequest) ([]repository.AgencyMemberRow, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	role, err := normalizeAgencyMember(req.Role, req.MonthlyLimitMicrocredits)
	if err != nil {
		return nil, err
	}
	updated, err := s.repo.UpdateAgencyMember(client.ID, userID, role, req.MonthlyLimitMicrocredits)
	if err != nil {
		return nil, err
	}
	if !updated {
		return nil, NotFound("这个账号不在这家公司")
	}
	if err := s.appendAdminAudit(actor, "agency_client.member.update", "user", userID, client.Name+" 修改成员", map[string]any{"clientId": client.ID, "role": role, "monthlyLimitMicrocredits": req.MonthlyLimitMicrocredits}); err != nil {
		return nil, err
	}
	return s.agencyMembers(client.ID)
}

func (s *Service) AdminRemoveAgencyMember(actor *model.User, id, userID string) ([]repository.AgencyMemberRow, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	removed, err := s.repo.RemoveAgencyMember(client.ID, userID)
	if err != nil {
		return nil, err
	}
	if !removed {
		return nil, NotFound("这个账号不在这家公司")
	}
	if err := s.appendAdminAudit(actor, "agency_client.member.remove", "user", userID, client.Name+" 移除成员", map[string]any{"clientId": client.ID}); err != nil {
		return nil, err
	}
	return s.agencyMembers(client.ID)
}

func (s *Service) AdminAgencyStatement(actor *model.User, id, month string) (*AgencyStatement, error) {
	client, err := s.adminAgencyClient(actor, id)
	if err != nil {
		return nil, err
	}
	return s.agencyStatement(*client, "", month)
}
