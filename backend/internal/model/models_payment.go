package model

import "time"

type PaymentOrderStatus string
type PaymentNotificationStatus string
type PaymentReconciliationStatus string
type PaymentReconciliationResult string
type TopupSaleStrategy string

const (
	TopupSaleStrategyUnlimited TopupSaleStrategy = "unlimited"
	TopupSaleStrategyPeriodic  TopupSaleStrategy = "periodic"
	TopupSaleStrategyInventory TopupSaleStrategy = "inventory"
	TopupSaleStrategyTimed     TopupSaleStrategy = "timed"
)

const (
	PaymentOrderCreated      PaymentOrderStatus = "created"
	PaymentOrderPending      PaymentOrderStatus = "pending"
	PaymentOrderClosing      PaymentOrderStatus = "closing"
	PaymentOrderClosed       PaymentOrderStatus = "closed"
	PaymentOrderCredited     PaymentOrderStatus = "credited"
	PaymentOrderCreateFailed PaymentOrderStatus = "create_failed"

	PaymentNotificationPending   PaymentNotificationStatus = "pending"
	PaymentNotificationProcessed PaymentNotificationStatus = "processed"
	PaymentNotificationFailed    PaymentNotificationStatus = "failed"

	PaymentReconciliationRunning   PaymentReconciliationStatus = "running"
	PaymentReconciliationCompleted PaymentReconciliationStatus = "completed"
	PaymentReconciliationFailed    PaymentReconciliationStatus = "failed"

	PaymentReconciliationMatched               PaymentReconciliationResult = "matched"
	PaymentReconciliationRecovered             PaymentReconciliationResult = "recovered"
	PaymentReconciliationLocalOrderNotFound    PaymentReconciliationResult = "local_order_not_found"
	PaymentReconciliationProviderRecordMissing PaymentReconciliationResult = "provider_record_missing"
	PaymentReconciliationAmountMismatch        PaymentReconciliationResult = "amount_mismatch"
	PaymentReconciliationTradeNoMismatch       PaymentReconciliationResult = "trade_no_mismatch"
	PaymentReconciliationCreditFailed          PaymentReconciliationResult = "credit_failed"
)

// TopupProduct is the server-owned price and credit snapshot source. Clients
// select a product ID and can never submit their own payable amount or credits.
type TopupProduct struct {
	ID          string `json:"id" gorm:"primaryKey;size:36"`
	TenantID    string `json:"-" gorm:"size:36;not null;default:'omnimuse';index"`
	Name        string `json:"name" gorm:"size:120"`
	Description string `json:"description,omitempty" gorm:"size:500"`
	AmountFen   int64  `json:"amountFen" gorm:"index"`
	// Currency 是售价币种（金额单位为该币种的最小单位，如分、仙）。旧商品默认人民币。
	Currency            string `json:"currency" gorm:"size:8;default:CNY"`
	CreditsMicrocredits int64  `json:"creditsMicrocredits"`
	// PlanID 非空时购买后同时开通对应会员套餐。
	PlanID string `json:"planId,omitempty" gorm:"size:36;index"`
	// PlanMonths 大于 0 时按月发放会员积分（1 = 月付，12 = 年付），商品积分不再使用。
	PlanMonths int `json:"planMonths,omitempty"`
	// CreditValidMonths 大于 0 时，购买的积分在这么多个月后过期。
	CreditValidMonths int `json:"creditValidMonths,omitempty"`
	// MembersOnly 的商品只有会员有效期内才能购买。
	MembersOnly bool `json:"membersOnly,omitempty"`
	// Hidden 的商品不出现在充值列表，只能从专属页面购买（如课程）。
	Hidden bool `json:"hidden,omitempty" gorm:"not null;default:false"`
	// AffiliateFixedFen 大于 0 时，这款商品的推广佣金按这个固定金额算，不按比例。
	AffiliateFixedFen   int64             `json:"affiliateFixedFen,omitempty" gorm:"not null;default:0"`
	Enabled             bool              `json:"enabled" gorm:"index"`
	SortOrder           int               `json:"sortOrder" gorm:"index"`
	SaleStrategy        TopupSaleStrategy `json:"saleStrategy" gorm:"size:24;index"`
	PeriodDays          int               `json:"periodDays,omitempty"`
	PeriodPurchaseLimit int               `json:"periodPurchaseLimit,omitempty"`
	StockTotal          int64             `json:"stockTotal,omitempty"`
	StockRemaining      int64             `json:"stockRemaining,omitempty"`
	SaleStartAt         *time.Time        `json:"saleStartAt,omitempty"`
	SaleEndAt           *time.Time        `json:"saleEndAt,omitempty"`
	SaleStatus          string            `json:"saleStatus,omitempty" gorm:"-"`
	CanPurchase         bool              `json:"canPurchase" gorm:"-"`
	CreatedBy           string            `json:"createdBy" gorm:"index;size:36"`
	UpdatedBy           string            `json:"updatedBy" gorm:"index;size:36"`
	CreatedAt           time.Time         `json:"createdAt"`
	UpdatedAt           time.Time         `json:"updatedAt"`
}

// PaymentProviderConfig is immutable and versioned. Payment orders pin one
// version so key rotation cannot make an older callback unverifiable.
type PaymentProviderConfig struct {
	ID                string    `json:"id" gorm:"primaryKey;size:36"`
	ProviderID        string    `json:"providerId" gorm:"size:80;index;uniqueIndex:idx_payment_provider_version,priority:1"`
	PluginID          string    `json:"pluginId" gorm:"size:120;index"`
	PluginVersion     string    `json:"pluginVersion" gorm:"size:40"`
	Version           int64     `json:"version" gorm:"uniqueIndex:idx_payment_provider_version,priority:2"`
	Enabled           bool      `json:"enabled" gorm:"index"`
	CloseAfterMinutes int       `json:"closeAfterMinutes"`
	ConfigCipher      string    `json:"-" gorm:"type:text"`
	ConfigDigest      string    `json:"configDigest" gorm:"size:64"`
	CreatedBy         string    `json:"createdBy" gorm:"index;size:36"`
	CreatedAt         time.Time `json:"createdAt" gorm:"index"`
}

type PaymentOrder struct {
	ID       string `json:"id" gorm:"primaryKey;size:36"`
	TenantID string `json:"-" gorm:"size:36;not null;default:'omnimuse';index"`
	UserID   string `json:"userId" gorm:"size:36;index;uniqueIndex:idx_payment_user_idempotency,priority:1"`
	// BonusMicrocredits 是下单时按公司等级定好的充值赠送，入账时一起加进钱包。
	BonusMicrocredits int64 `json:"bonusMicrocredits,omitempty" gorm:"not null;default:0"`
	// WalletID 不为空时钱入这个钱包（代理公司的公司账户），UserID 只是付款人。
	WalletID              string `json:"-" gorm:"size:36;not null;default:''"`
	// 游客订单（先付款、后开账号）：下单时 UserID 为空，付款成功后按付款人邮箱找到或新开账号再入账。
	// GuestTokenHash 是下单浏览器手上凭证的哈希，GuestReferralCode 是下单时带的推广码，PayerEmail 取自支付渠道的付款通知。
	// GuestAccountCreated 表示账号是这笔订单新开的，只有这种订单才能凭凭证直接登录，而且只能登录一次。
	GuestTokenHash        string     `json:"-" gorm:"size:64;not null;default:''"`
	GuestReferralCode     string     `json:"-" gorm:"size:32;not null;default:''"`
	PayerEmail            string     `json:"-" gorm:"size:254;not null;default:''"`
	GuestAccountCreated   bool       `json:"-" gorm:"not null;default:false"`
	GuestClaimedAt        *time.Time `json:"-"`
	IdempotencyKey        string `json:"idempotencyKey" gorm:"size:120;uniqueIndex:idx_payment_user_idempotency,priority:2"`
	MerchantOrderNo       string `json:"merchantOrderNo" gorm:"size:32;uniqueIndex"`
	ProductID             string `json:"productId" gorm:"size:36;index"`
	ProductName           string `json:"productName" gorm:"size:120"`
	StockReserved         bool   `json:"-" gorm:"not null;default:false"`
	ProviderID            string `json:"providerId" gorm:"size:80;index;uniqueIndex:idx_payment_provider_trade,priority:1"`
	PluginID              string `json:"pluginId" gorm:"size:120;index"`
	PluginVersion         string `json:"pluginVersion" gorm:"size:40"`
	ProviderConfigID      string `json:"providerConfigId" gorm:"size:36;index"`
	ProviderConfigVersion int64  `json:"providerConfigVersion"`
	AmountFen             int64  `json:"amountFen"`
	Currency              string `json:"currency" gorm:"size:8"`
	// 下单时固定的会员套餐快照，入账时在同一事务里开通。
	PlanID            string `json:"planId,omitempty" gorm:"size:36"`
	PlanDurationDays  int    `json:"planDurationDays,omitempty"`
	PlanMonths        int    `json:"planMonths,omitempty"`
	CreditValidMonths int    `json:"creditValidMonths,omitempty"`
	// 自动续费：首单和续费订单都记录订阅号；续费订单的 RenewalOf 指向首单。
	SubscriptionID      string             `json:"subscriptionId,omitempty" gorm:"size:120;index"`
	RenewalOf           string             `json:"renewalOf,omitempty" gorm:"size:36;index"`
	CreditsMicrocredits int64              `json:"creditsMicrocredits"`
	Status              PaymentOrderStatus `json:"status" gorm:"size:24;index;index:idx_payment_order_status_expiry,priority:1"`
	ProviderTradeNo     *string            `json:"providerTradeNo,omitempty" gorm:"size:96;uniqueIndex:idx_payment_provider_trade,priority:2"`
	ProviderStatus      string             `json:"providerStatus,omitempty" gorm:"size:40;index"`
	CheckoutMode        string             `json:"checkoutMode,omitempty" gorm:"size:24"`
	CheckoutValue       string             `json:"-" gorm:"type:text"`
	CheckoutExpiresAt   *time.Time         `json:"checkoutExpiresAt,omitempty"`
	ExpiresAt           time.Time          `json:"expiresAt" gorm:"index:idx_payment_order_status_expiry,priority:2"`
	ProviderPaidAt      *time.Time         `json:"providerPaidAt,omitempty" gorm:"index"`
	CreditedAt          *time.Time         `json:"creditedAt,omitempty" gorm:"index"`
	ClosedAt            *time.Time         `json:"closedAt,omitempty" gorm:"index"`
	LastQueriedAt       *time.Time         `json:"lastQueriedAt,omitempty"`
	LastError           string             `json:"lastError,omitempty" gorm:"size:1000"`
	CreatedAt           time.Time          `json:"createdAt" gorm:"index"`
	UpdatedAt           time.Time          `json:"updatedAt"`
}

// PaymentNotification is a durable, verified inbox. NormalizedJSON contains
// only the provider-neutral evidence required by the asynchronous credit job.
type PaymentNotification struct {
	ID               string                    `json:"id" gorm:"primaryKey;size:36"`
	ProviderID       string                    `json:"providerId" gorm:"size:80;index;uniqueIndex:idx_payment_provider_event,priority:1"`
	ProviderEventID  string                    `json:"providerEventId" gorm:"size:160;uniqueIndex:idx_payment_provider_event,priority:2"`
	ProviderConfigID string                    `json:"providerConfigId" gorm:"size:36;index"`
	MerchantOrderNo  string                    `json:"merchantOrderNo,omitempty" gorm:"size:32;index"`
	PaymentOrderID   string                    `json:"paymentOrderId,omitempty" gorm:"size:36;index"`
	PayloadDigest    string                    `json:"payloadDigest" gorm:"size:64"`
	PayloadCipher    string                    `json:"-" gorm:"type:text"`
	NormalizedJSON   string                    `json:"-" gorm:"type:text"`
	Status           PaymentNotificationStatus `json:"status" gorm:"size:24;index"`
	Attempts         int                       `json:"attempts"`
	LastError        string                    `json:"lastError,omitempty" gorm:"size:1000"`
	NextAttemptAt    time.Time                 `json:"nextAttemptAt" gorm:"index"`
	ProcessedAt      *time.Time                `json:"processedAt,omitempty"`
	CreatedAt        time.Time                 `json:"createdAt" gorm:"index"`
	UpdatedAt        time.Time                 `json:"updatedAt"`
}

type PaymentReconciliationRun struct {
	ID             string                      `json:"id" gorm:"primaryKey;size:36"`
	ProviderID     string                      `json:"providerId" gorm:"size:80;index;uniqueIndex:idx_payment_reconciliation_date,priority:1"`
	ConfigID       string                      `json:"configId" gorm:"size:36;index"`
	BillDate       string                      `json:"billDate" gorm:"size:10;index;uniqueIndex:idx_payment_reconciliation_date,priority:2"`
	Status         PaymentReconciliationStatus `json:"status" gorm:"size:24;index"`
	TotalItems     int                         `json:"totalItems"`
	MatchItems     int                         `json:"matchItems"`
	RecoveredItems int                         `json:"recoveredItems"`
	ErrorItems     int                         `json:"errorItems"`
	Error          string                      `json:"error,omitempty" gorm:"size:1000"`
	StartedBy      string                      `json:"startedBy,omitempty" gorm:"size:36;index"`
	StartedAt      time.Time                   `json:"startedAt"`
	CompletedAt    *time.Time                  `json:"completedAt,omitempty"`
	CreatedAt      time.Time                   `json:"createdAt"`
	UpdatedAt      time.Time                   `json:"updatedAt"`
}

type PaymentReconciliationItem struct {
	ID              string                      `json:"id" gorm:"primaryKey;size:36"`
	RunID           string                      `json:"runId" gorm:"size:36;index"`
	ProviderID      string                      `json:"providerId" gorm:"size:80;index"`
	PaymentOrderID  string                      `json:"paymentOrderId,omitempty" gorm:"size:36;index"`
	MerchantOrderNo string                      `json:"merchantOrderNo" gorm:"size:32;index"`
	ProviderTradeNo string                      `json:"providerTradeNo,omitempty" gorm:"size:96;index"`
	AmountFen       int64                       `json:"amountFen"`
	Currency        string                      `json:"currency" gorm:"size:8"`
	Result          PaymentReconciliationResult `json:"result" gorm:"size:48;index"`
	Resolved        bool                        `json:"resolved" gorm:"index"`
	Detail          string                      `json:"detail,omitempty" gorm:"size:1000"`
	CreatedAt       time.Time                   `json:"createdAt"`
}
