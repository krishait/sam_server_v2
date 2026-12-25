package ctrl

import (
	"os"
	"reflect"
	"testing"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// The prices of the weddings and what the DB gets, from the real data_base.
func TestCoupleTemplate(t *testing.T) {
	path := os.Getenv("GAMEDATA_BASE")
	if path == "" {
		t.Skip("GAMEDATA_BASE not set")
	}
	el, err := gamedata.LoadElements(path)
	if err != nil {
		t.Fatal(err)
	}
	s := NewServer(DefaultConfig(), nil)
	s.setElements(el)
	if c, ok := s.couples.weddingCost(0); !ok || c != (WeddingCost{CostType: 2, CostNum: 2600, UpgradeType: 2, UpgradeNum: 2600, InviteCost: 100}) {
		t.Errorf("wedding 0: %+v %v", c, ok)
	}
	if c, ok := s.couples.weddingCost(1); !ok || c != (WeddingCost{CostType: 3, CostNum: 5200, UpgradeType: 3, UpgradeNum: 4200, InviteCost: 100}) {
		t.Errorf("wedding 1: %+v %v", c, ok)
	}
	if _, num, ok := s.couples.weddingCostFor(0, 1); !ok || num != 4200 {
		t.Errorf("from the small to the big wedding: %d %v", num, ok)
	}
	if _, _, ok := s.couples.weddingCostFor(-1, 2); ok {
		t.Error("a wedding that does not exist has a price")
	}
	m, err := s.buildTemplRegister()
	if err != nil {
		t.Fatal(err)
	}
	if want := (uproto.CoupleConfig{AwardRepuWedding: []int32{1, 601}, DivorceTimeout: 72, RemoveEngagementTimeout: 72}); !reflect.DeepEqual(m.CoupleConfig, want) {
		t.Errorf("for the DB: %+v", m.CoupleConfig)
	}
}
