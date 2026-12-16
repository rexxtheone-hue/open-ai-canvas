package model

import "time"

// 代理公司（付马币的客户，例如广告公司）：留在平台网站使用，全公司共用一个马币钱包，按自己的价目表付费。
// 与 Tenant（有自己网址的白标代理商）无关。
//
// 钱包复用 CreditAccount 与 CreditLedgerEntry，UserID 填公司 ID；单位仍是微积分，1 积分 = RM0.01，
// 所以 RM1 = 100 积分 = 100_000_000 微积分。没有单独定价的非视频模型因此按积分面值换成马币。

const AgencyMicrocreditsPerRinggit int64 = 100_000_000

const (
	AgencyClientActive   = "active"
	AgencyClientDisabled = "disabled"

	AgencyMemberOwner = "owner"
	AgencyMemberStaff = "staff"
)

type AgencyClient struct {
	ID     string `json:"id" gorm:"primaryKey;size:36"`
	Name   string `json:"name" gorm:"size:120;not null"`
	Note   string `json:"note" gorm:"size:500;not null;default:''"`
	Status string `json:"status" gorm:"size:16;not null;default:'active'"`
	// ActiveTaskLimit 是整家公司（所有成员合计）同时进行的任务上限，读取一律走 TaskLimit。
	ActiveTaskLimit int       `json:"activeTaskLimit" gorm:"not null;default:0"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

// AgencyMinTaskLimit 是每家公司并发的起点，也是默认值。
const AgencyMinTaskLimit = 10

func (c AgencyClient) TaskLimit() int { return max(c.ActiveTaskLimit, AgencyMinTaskLimit) }

// AgencyClientMember 以用户为主键：一个账号最多属于一家代理公司。
type AgencyClientMember struct {
	UserID   string `json:"userId" gorm:"primaryKey;size:36"`
	ClientID string `json:"clientId" gorm:"size:36;not null;index"`
	Role     string `json:"role" gorm:"size:16;not null;default:'staff'"`
	// MonthlyLimitMicrocredits 为 0 表示不限。
	MonthlyLimitMicrocredits int64     `json:"monthlyLimitMicrocredits" gorm:"not null;default:0"`
	CreatedAt                time.Time `json:"createdAt"`
	UpdatedAt                time.Time `json:"updatedAt"`
}

// AgencyClientInvite 是负责人发出、对方还没答应的邀请：只认邮箱，对方可以还没注册。答应或拒绝后就删掉。
type AgencyClientInvite struct {
	ID        string    `json:"id" gorm:"primaryKey;size:36"`
	ClientID  string    `json:"-" gorm:"size:36;not null;uniqueIndex:idx_agency_client_invites_email,priority:1"`
	Email     string    `json:"email" gorm:"size:160;not null;index;uniqueIndex:idx_agency_client_invites_email,priority:2"`
	InvitedBy string    `json:"-" gorm:"size:36;not null;default:''"`
	CreatedAt time.Time `json:"createdAt"`
}

// AgencyClientPrice 是一家公司对某个模型规格的售价与线路开关。
type AgencyClientPrice struct {
	ClientID       string `json:"clientId" gorm:"primaryKey;size:36"`
	ChannelModelID string `json:"channelModelId" gorm:"primaryKey;size:36"`
	SelectorKey    string `json:"selectorKey" gorm:"primaryKey;size:500"`
	// UnitPriceMicrocredits 是每秒或每次的售价；空 = 没填。
	UnitPriceMicrocredits *int64 `json:"unitPriceMicrocredits"`
	// ReferenceSecondMicrocredits 是每秒参考视频的售价；空 = 按平台的比例跟着每秒价走。
	ReferenceSecondMicrocredits *int64 `json:"referenceSecondMicrocredits"`
	// Channels 是开放的线路（渠道模型 ID）；空指针 = 跟随默认线路，空数组 = 全部关掉。
	Channels  *[]string `json:"channels" gorm:"serializer:json;type:text"`
	UpdatedAt time.Time `json:"updatedAt"`
}

// AgencyPriceReference 是定价时看的官方价与实际成本，全站共用，只给平台管理员看，不参与扣费。
type AgencyPriceReference struct {
	ChannelModelID       string    `json:"channelModelId" gorm:"primaryKey;size:36"`
	SelectorKey          string    `json:"selectorKey" gorm:"primaryKey;size:500"`
	OfficialMicrocredits *int64    `json:"officialMicrocredits"`
	CostMicrocredits     *int64    `json:"costMicrocredits"`
	UpdatedAt            time.Time `json:"updatedAt"`
}

// WalletUserID 是这张订单要扣的积分账户：代理公司的成员扣公司钱包，其他人扣自己。
func (order BillingOrder) WalletUserID() string {
	if order.WalletID != "" {
		return order.WalletID
	}
	return order.UserID
}
