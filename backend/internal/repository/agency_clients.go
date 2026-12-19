// 代理公司（马币钱包）：公司、成员、价目表、参考价与账单统计。

package repository

import (
	"errors"
	"time"

	"yingce/backend/internal/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// AgencyMembership 返回用户所属的代理公司；不属于任何公司时返回 nil, nil, nil。
func (r *Repository) AgencyMembership(userID string) (*model.AgencyClient, *model.AgencyClientMember, error) {
	if userID == "" {
		return nil, nil, nil
	}
	var members []model.AgencyClientMember
	if err := r.db.Where("user_id = ?", userID).Limit(1).Find(&members).Error; err != nil || len(members) == 0 {
		return nil, nil, err
	}
	var client model.AgencyClient
	if err := r.db.First(&client, "id = ?", members[0].ClientID).Error; err != nil {
		return nil, nil, err
	}
	return &client, &members[0], nil
}

func (r *Repository) AgencyClients() ([]model.AgencyClient, error) {
	var items []model.AgencyClient
	return items, r.db.Order("created_at, id").Find(&items).Error
}

func (r *Repository) AgencyClient(id string) (*model.AgencyClient, error) {
	var items []model.AgencyClient
	if err := r.db.Where("id = ?", id).Limit(1).Find(&items).Error; err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

// CreateAgencyClient 建公司和空钱包；copyFrom 非空时复制那家公司的价目表与线路开关。
func (r *Repository) CreateAgencyClient(client *model.AgencyClient, copyFrom string) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(client).Error; err != nil {
			return err
		}
		if err := tx.Create(&model.CreditAccount{UserID: client.ID}).Error; err != nil {
			return err
		}
		if copyFrom == "" {
			return nil
		}
		var prices []model.AgencyClientPrice
		if err := tx.Where("client_id = ?", copyFrom).Find(&prices).Error; err != nil || len(prices) == 0 {
			return err
		}
		for index := range prices {
			prices[index].ClientID, prices[index].UpdatedAt = client.ID, client.CreatedAt
		}
		return tx.Create(&prices).Error
	})
}

func (r *Repository) UpdateAgencyClient(client *model.AgencyClient) error {
	return r.db.Model(&model.AgencyClient{}).Where("id = ?", client.ID).Updates(map[string]any{
		"name": client.Name, "note": client.Note, "status": client.Status, "active_task_limit": client.ActiveTaskLimit, "updated_at": time.Now(),
	}).Error
}

type AgencyMemberRow struct {
	model.AgencyClientMember
	Username    string `json:"username"`
	DisplayName string `json:"displayName"`
	Email       string `json:"email"`
	// MonthMicrocredits 是本月已用（含进行中的预扣，不含已退款）。
	MonthMicrocredits int64 `json:"monthMicrocredits" gorm:"-"`
}

func (r *Repository) AgencyMembers(clientID string) ([]AgencyMemberRow, error) {
	var items []AgencyMemberRow
	err := r.db.Table("agency_client_members").
		Select("agency_client_members.*, users.username, users.display_name, users.email").
		Joins("JOIN users ON users.id = agency_client_members.user_id").
		Where("agency_client_members.client_id = ?", clientID).
		Order("agency_client_members.role, agency_client_members.created_at").Scan(&items).Error
	return items, err
}

func (r *Repository) AddAgencyMember(member *model.AgencyClientMember) (bool, error) {
	created := r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(member)
	return created.RowsAffected == 1, created.Error
}

func (r *Repository) AgencyInvites(clientID string) ([]model.AgencyClientInvite, error) {
	items := []model.AgencyClientInvite{}
	return items, r.db.Where("client_id = ?", clientID).Order("created_at, id").Find(&items).Error
}

// AddAgencyInvite 同一家公司重复邀请同一个邮箱时不重复写入。
func (r *Repository) AddAgencyInvite(invite *model.AgencyClientInvite) error {
	return r.db.Clauses(clause.OnConflict{DoNothing: true}).Create(invite).Error
}

func (r *Repository) DeleteAgencyInvite(clientID, id string) error {
	return r.db.Where("client_id = ? AND id = ?", clientID, id).Delete(&model.AgencyClientInvite{}).Error
}

type AgencyInviteRow struct {
	ID         string `json:"id"`
	ClientID   string `json:"-"`
	ClientName string `json:"clientName"`
}

// AgencyInvitesForEmail 列出一个邮箱收到的邀请；已停用的公司不列。
func (r *Repository) AgencyInvitesForEmail(email string) ([]AgencyInviteRow, error) {
	items := []AgencyInviteRow{}
	err := r.db.Table("agency_client_invites").
		Select("agency_client_invites.id, agency_client_invites.client_id, agency_clients.name AS client_name").
		Joins("JOIN agency_clients ON agency_clients.id = agency_client_invites.client_id").
		Where("agency_client_invites.email = ? AND agency_clients.status = ?", email, model.AgencyClientActive).
		Order("agency_client_invites.created_at, agency_client_invites.id").Scan(&items).Error
	return items, err
}

// AcceptAgencyInvite 删掉邀请并加入公司；邀请已撤回或账号已有公司时返回 false，什么都不改。
func (r *Repository) AcceptAgencyInvite(inviteID, email string, member *model.AgencyClientMember) (bool, error) {
	accepted := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		deleted := tx.Where("id = ? AND client_id = ? AND email = ?", inviteID, member.ClientID, email).Delete(&model.AgencyClientInvite{})
		if deleted.Error != nil || deleted.RowsAffected == 0 {
			return deleted.Error
		}
		created := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(member)
		if created.Error != nil {
			return created.Error
		}
		if created.RowsAffected == 0 {
			return gorm.ErrDuplicatedKey
		}
		accepted = true
		return nil
	})
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return false, nil
	}
	return accepted, err
}

func (r *Repository) UpdateAgencyMember(clientID, userID, role string, monthlyLimit int64) (bool, error) {
	updated := r.db.Model(&model.AgencyClientMember{}).Where("client_id = ? AND user_id = ?", clientID, userID).
		Updates(map[string]any{"role": role, "monthly_limit_microcredits": monthlyLimit, "updated_at": time.Now()})
	return updated.RowsAffected == 1, updated.Error
}

func (r *Repository) RemoveAgencyMember(clientID, userID string) (bool, error) {
	deleted := r.db.Where("client_id = ? AND user_id = ?", clientID, userID).Delete(&model.AgencyClientMember{})
	return deleted.RowsAffected == 1, deleted.Error
}

// agencySpentExpression：已结算按实际金额，进行中按预扣金额。
const agencySpentExpression = "COALESCE(SUM(CASE WHEN billing_orders.status = 'settled' THEN billing_orders.actual_amount_microcredits ELSE billing_orders.amount_microcredits END), 0)"

// AgencySpending 统计公司从 since 起每个成员用了多少；userID 非空时只算这个人。
func (r *Repository) AgencySpending(clientID, userID string, since time.Time) (map[string]int64, error) {
	var rows []struct {
		UserID string
		Spent  int64
	}
	query := r.db.Model(&model.BillingOrder{}).Select("billing_orders.user_id AS user_id, "+agencySpentExpression+" AS spent").
		Where("billing_orders.wallet_id = ? AND billing_orders.created_at >= ? AND billing_orders.status <> ?", clientID, since, model.BillingStatusRefunded)
	if userID != "" {
		query = query.Where("billing_orders.user_id = ?", userID)
	}
	if err := query.Group("billing_orders.user_id").Scan(&rows).Error; err != nil {
		return nil, err
	}
	result := make(map[string]int64, len(rows))
	for _, row := range rows {
		result[row.UserID] = row.Spent
	}
	return result, nil
}

// AgencySettledSpending 是公司从 since 起实际用掉的钱：只算已结算的订单，退回的和还在生成的不算。
func (r *Repository) AgencySettledSpending(clientID string, since time.Time) (int64, error) {
	var spent int64
	err := r.db.Model(&model.BillingOrder{}).Where("wallet_id = ? AND created_at >= ? AND status = ?", clientID, since, model.BillingStatusSettled).
		Select("COALESCE(SUM(actual_amount_microcredits), 0)").Scan(&spent).Error
	return spent, err
}

func (r *Repository) AgencyClientPrices(clientID string) ([]model.AgencyClientPrice, error) {
	var items []model.AgencyClientPrice
	return items, r.db.Where("client_id = ?", clientID).Find(&items).Error
}

func (r *Repository) AgencyClientPrice(clientID, channelModelID, selectorKey string) (*model.AgencyClientPrice, error) {
	var items []model.AgencyClientPrice
	err := r.db.Where("client_id = ? AND channel_model_id = ? AND selector_key = ?", clientID, channelModelID, selectorKey).Limit(1).Find(&items).Error
	if err != nil || len(items) == 0 {
		return nil, err
	}
	return &items[0], nil
}

func (r *Repository) SaveAgencyClientPrices(clientID string, items []model.AgencyClientPrice) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		for index := range items {
			item := items[index]
			item.ClientID, item.UpdatedAt = clientID, time.Now()
			if item.UnitPriceMicrocredits == nil && item.ReferenceSecondMicrocredits == nil && item.Channels == nil {
				if err := tx.Where("client_id = ? AND channel_model_id = ? AND selector_key = ?", clientID, item.ChannelModelID, item.SelectorKey).Delete(&model.AgencyClientPrice{}).Error; err != nil {
					return err
				}
				continue
			}
			if err := tx.Clauses(clause.OnConflict{UpdateAll: true}).Create(&item).Error; err != nil {
				return err
			}
		}
		return nil
	})
}

func (r *Repository) AgencyPriceReferences() ([]model.AgencyPriceReference, error) {
	var items []model.AgencyPriceReference
	return items, r.db.Find(&items).Error
}

// SaveAgencyPriceReference 写入官方价和成本；同一渠道里调用同一个上游模型的一起写。
func (r *Repository) SaveAgencyPriceReference(target *model.ChannelModel, item model.AgencyPriceReference) ([]string, error) {
	ids := []string{target.ID}
	if target.ProviderModelKey != "" {
		if err := r.db.Model(&model.ChannelModel{}).Where("channel_id = ? AND provider_model_key = ?", target.ChannelID, target.ProviderModelKey).Pluck("id", &ids).Error; err != nil {
			return nil, err
		}
	}
	items := make([]model.AgencyPriceReference, len(ids))
	for index, id := range ids {
		items[index] = item
		items[index].ChannelModelID, items[index].UpdatedAt = id, time.Now()
	}
	return ids, r.db.Clauses(clause.OnConflict{UpdateAll: true}).Create(&items).Error
}

type AgencyStatementRow struct {
	UserID             string `json:"userId"`
	Username           string `json:"username"`
	DisplayName        string `json:"displayName"`
	Model              string `json:"model"`
	ModelName          string `json:"modelName"`
	Capability         string `json:"capability"`
	SelectorJSON       string `json:"selectorKey" gorm:"column:selector_json"`
	BillingMode        string `json:"billingMode"`
	Jobs               int64  `json:"jobs"`
	Quantity           int64  `json:"quantity"`
	AmountMicrocredits int64  `json:"amountMicrocredits"`
}

// AgencyStatement 按成员、模型、规格汇总一段时间内已结算的订单；退款的不算。
func (r *Repository) AgencyStatement(clientID, userID string, start, end time.Time) ([]AgencyStatementRow, error) {
	var items []AgencyStatementRow
	query := r.db.Table("billing_orders").
		Select(`billing_orders.user_id, users.username, users.display_name, billing_orders.model, billing_orders.capability,
			billing_orders.price_selector_json AS selector_json, billing_orders.billing_mode, COUNT(*) AS jobs,
			COALESCE(SUM(billing_orders.quantity + billing_orders.surcharge_video_seconds), 0) AS quantity,
			COALESCE(SUM(billing_orders.actual_amount_microcredits), 0) AS amount_microcredits`).
		Joins("LEFT JOIN users ON users.id = billing_orders.user_id").
		Where("billing_orders.wallet_id = ? AND billing_orders.status = ? AND billing_orders.settled_at >= ? AND billing_orders.settled_at < ?", clientID, model.BillingStatusSettled, start, end).
		Where("billing_orders.actual_amount_microcredits > 0")
	if userID != "" {
		query = query.Where("billing_orders.user_id = ?", userID)
	}
	err := query.Group("billing_orders.user_id, users.username, users.display_name, billing_orders.model, billing_orders.capability, billing_orders.price_selector_json, billing_orders.billing_mode").
		Order("users.username, amount_microcredits DESC").Scan(&items).Error
	return items, err
}

// AgencyWalletTotals 汇总一段时间内钱包的加款与扣款（调整）。
func (r *Repository) AgencyWalletTotals(clientID string, start, end time.Time) (topup int64, err error) {
	err = r.db.Model(&model.CreditLedgerEntry{}).
		Where("user_id = ? AND type IN ? AND created_at >= ? AND created_at < ?", clientID, []model.CreditLedgerType{model.CreditLedgerAdminGrant, model.CreditLedgerAdminAdjust, model.CreditLedgerPaymentTopup}, start, end).
		Select("COALESCE(SUM(amount_microcredits), 0)").Scan(&topup).Error
	return topup, err
}

// AgencyMemberLedger 读取公司钱包流水里某个成员自己的部分。
func (r *Repository) AgencyMemberLedger(clientID, userID string, limit, offset int) ([]model.CreditLedgerEntry, int64, error) {
	var items []model.CreditLedgerEntry
	var total int64
	query := r.db.Model(&model.CreditLedgerEntry{}).
		Where("user_id = ? AND type <> ?", clientID, model.CreditLedgerReserve).
		Where("billing_order_id IN (?)", r.db.Model(&model.BillingOrder{}).Select("id").Where("wallet_id = ? AND user_id = ?", clientID, userID))
	if err := query.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	err := query.Order("created_at desc").Limit(limit).Offset(offset).Find(&items).Error
	return items, total, err
}

// countActiveTasks 数排队和运行中的任务：普通用户数自己的，代理公司成员数全公司的。
func countActiveTasks(tx *gorm.DB, userID string) (int64, error) {
	colleagues := tx.Session(&gorm.Session{NewDB: true}).Model(&model.AgencyClientMember{}).Select("user_id").
		Where("client_id = (SELECT client_id FROM agency_client_members WHERE user_id = ?)", userID)
	var count int64
	err := tx.Model(&model.Task{}).Where("(user_id = ? OR user_id IN (?)) AND status IN ?", userID, colleagues, []model.TaskStatus{model.TaskStatusQueued, model.TaskStatusRunning}).Count(&count).Error
	return count, err
}

// lockAgencyOfUser 让同一家公司的成员逐个通过并发检查，免得几个人同时提交时一起超过上限。
func lockAgencyOfUser(tx *gorm.DB, userID string) error {
	if tx.Dialector.Name() != "postgres" {
		return nil
	}
	var ids []string
	return tx.Model(&model.AgencyClient{}).Clauses(clause.Locking{Strength: "UPDATE"}).
		Where("id = (SELECT client_id FROM agency_client_members WHERE user_id = ?)", userID).Pluck("id", &ids).Error
}
