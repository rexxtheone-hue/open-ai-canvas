// 代理公司等级：最近 90 天用得越多，充值送得越多。只在充值时多送余额，不改每秒单价。

package app

import (
	"time"

	"yingce/backend/internal/model"
)

const agencyTierWindow = 90 * 24 * time.Hour

type agencyTierRule struct {
	Name         string
	SpendRinggit int64
	BonusPercent int64
}

var agencyTierRules = []agencyTierRule{
	{Name: "Starter"},
	{Name: "Silver", SpendRinggit: 2_000, BonusPercent: 3},
	{Name: "Gold", SpendRinggit: 5_000, BonusPercent: 5},
	{Name: "Platinum", SpendRinggit: 10_000, BonusPercent: 8},
}

// AgencyTier 是一家公司现在的等级，以及离下一级还差多少。
type AgencyTier struct {
	Name                  string `json:"name"`
	BonusPercent          int64  `json:"bonusPercent"`
	SpentMicrocredits     int64  `json:"spentMicrocredits"`
	NextName              string `json:"nextName,omitempty"`
	NextBonusPercent      int64  `json:"nextBonusPercent,omitempty"`
	NextSpendMicrocredits int64  `json:"nextSpendMicrocredits,omitempty"`
}

func agencyTierFor(spent int64) AgencyTier {
	tier := AgencyTier{SpentMicrocredits: spent}
	for index, rule := range agencyTierRules {
		if spent < rule.SpendRinggit*model.AgencyMicrocreditsPerRinggit {
			break
		}
		tier.Name, tier.BonusPercent = rule.Name, rule.BonusPercent
		tier.NextName, tier.NextBonusPercent, tier.NextSpendMicrocredits = "", 0, 0
		if index+1 < len(agencyTierRules) {
			next := agencyTierRules[index+1]
			tier.NextName, tier.NextBonusPercent, tier.NextSpendMicrocredits = next.Name, next.BonusPercent, next.SpendRinggit*model.AgencyMicrocreditsPerRinggit
		}
	}
	return tier
}

func (s *Service) agencyTier(clientID string, now time.Time) (*AgencyTier, error) {
	spent, err := s.repo.AgencySettledSpending(clientID, now.Add(-agencyTierWindow))
	if err != nil {
		return nil, err
	}
	tier := agencyTierFor(spent)
	return &tier, nil
}
