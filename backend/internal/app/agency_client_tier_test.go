package app

import (
	"testing"

	"yingce/backend/internal/model"
)

func TestAgencyTierFollowsRecentSpending(t *testing.T) {
	rm := model.AgencyMicrocreditsPerRinggit
	for _, tc := range []struct {
		spent       int64
		name        string
		bonus       int64
		nextName    string
		nextSpendRM int64
	}{
		{0, "Starter", 0, "Silver", 2000},
		{1999*rm + rm - 1, "Starter", 0, "Silver", 2000},
		{2000 * rm, "Silver", 3, "Gold", 5000},
		{5400 * rm, "Gold", 5, "Platinum", 10000},
		{10000 * rm, "Platinum", 8, "", 0},
		{90000 * rm, "Platinum", 8, "", 0},
	} {
		tier := agencyTierFor(tc.spent)
		if tier.Name != tc.name || tier.BonusPercent != tc.bonus || tier.NextName != tc.nextName || tier.NextSpendMicrocredits != tc.nextSpendRM*rm || tier.SpentMicrocredits != tc.spent {
			t.Fatalf("spent %d: %+v", tc.spent, tier)
		}
	}
}
