package ctrl

import (
	"os"
	"testing"

	"samnet/internal/gamedata"
)

// TestSpreadTemplatesRealData reads the spread / VIP templates from a real
// data_base.bytes (GAMEDATA_BASE=path), as SpreadManager::LoadTemplate does.
func TestSpreadTemplatesRealData(t *testing.T) {
	p := os.Getenv("GAMEDATA_BASE")
	if p == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(p)
	if err != nil {
		t.Fatal(err)
	}
	sc, vc := spreadTemplates(el)
	if sc.FollowerCountMax == 0 || sc.SpreadLivingDays == 0 || len(sc.Spreadchargeawards) != 21 {
		t.Fatalf("spread config: %+v", sc)
	}
	if len(vc.CashAddRequired) != 21 {
		t.Fatalf("vip config: %+v", vc)
	}
	for i := 1; i < len(vc.CashAddRequired); i++ {
		if vc.CashAddRequired[i] < vc.CashAddRequired[i-1] {
			t.Fatalf("vip need_charge not ascending: %v", vc.CashAddRequired)
		}
	}
	t.Logf("spread: followers<=%d level<=%d days=%d award %d x%d at level %d",
		sc.FollowerCountMax, sc.FollowerLevelMax, sc.SpreadLivingDays, sc.SpreadAwardTid, sc.SpreadAwardCount, sc.SpreadAwardLevel)
}

// TestHomeDBTemplateRealData builds the home part of DBTemplRegister.
func TestHomeDBTemplateRealData(t *testing.T) {
	p := os.Getenv("GAMEDATA_BASE")
	if p == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(p)
	if err != nil {
		t.Fatal(err)
	}
	ht := (&Server{}).homeDBTemplate(el)
	t.Logf("indoor=%d landmark=%d livable=%d store=%d suites=%d furniture=%d comfort=%d",
		len(ht.IndoorConfigVector), len(ht.LandmarkInfoMap), len(ht.LivableConfigMap), ht.HomeOwnerStoreLimit,
		len(ht.FurnitureSuiteMap), len(ht.FurnitureConfigMap), len(ht.ComfortConfigVector))
	if len(ht.IndoorConfigVector) != 4 || len(ht.LandmarkInfoMap) != 21 || len(ht.LivableConfigMap) != 10 || len(ht.FurnitureConfigMap) == 0 || len(ht.ComfortConfigVector) != 5 {
		t.Fatalf("home template incomplete")
	}
	t.Logf("indoor[0]=%+v livable[1]=%+v comfort=%+v", ht.IndoorConfigVector[0], ht.LivableConfigMap[1], ht.ComfortConfigVector)
}
