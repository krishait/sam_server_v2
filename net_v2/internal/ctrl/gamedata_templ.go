package ctrl

import (
	"fmt"
	"log"
	"sync"

	"samnet/internal/gamedata"
	"samnet/internal/uproto"
)

// gamedata_templ.go (2026-12-07): ctrl templates read from data_base.bytes
// with internal/gamedata, as the original ctrl does with elementdataman at
// start (SpreadManager / HomeManager / BloodManager ::LoadTemplate), and the
// DBTemplRegister sent to the DB when the DB link comes up.

type gameTemplates struct {
	once sync.Once
	el   *gamedata.Elements
	err  error
}

// elements loads data_base.bytes once (cfg.BaseDataPath).
func (s *Server) elements() (*gamedata.Elements, error) {
	t := &s.ext.templ
	t.once.Do(func() {
		if s.cfg.BaseDataPath == "" {
			t.err = fmt.Errorf("data_base.bytes path not set (template data_file)")
			return
		}
		t.el, t.err = gamedata.LoadElements(s.cfg.BaseDataPath)
		if t.err != nil {
			log.Printf("ctrl[templ] %s: %v", s.cfg.BaseDataPath, t.err)
		}
	})
	return t.el, t.err
}

// setElements is for tests.
func (s *Server) setElements(el *gamedata.Elements) {
	s.ext.templ.once.Do(func() {})
	s.ext.templ.el, s.ext.templ.err = el, nil
}

func recInt(r *gamedata.Record, path string) int32 {
	v, _ := r.Int(path)
	return int32(v)
}

// eachRecord walks a data type by name; missing types are skipped.
func eachRecord(el *gamedata.Elements, name string, fn func(r *gamedata.Record)) {
	dt := el.Schema.DataType(name)
	if dt <= 0 {
		return
	}
	_ = el.Each(dt, func(r *gamedata.Record) bool { fn(r); return true })
}

// itemLocationOf is IWEBManager::GetLocation: the inventory of an item tid.
func itemLocationOf(el *gamedata.Elements, tid int32) int32 {
	for _, typ := range el.TypesOf(uint32(tid)) {
		if loc, ok := itemLocation[typ]; ok {
			return loc
		}
	}
	return 0
}

// spreadTemplates is SpreadManager::LoadTemplate: SPREAD_AWARD (charge awards
// per VIP level), SPECIAL_ID_CONFIG (follower limits, living days, award
// item) and VIP_CONFIG (need_charge per VIP level).
func spreadTemplates(el *gamedata.Elements) (uproto.SpreadConfig, uproto.VIPConfig) {
	var sc uproto.SpreadConfig
	var vc uproto.VIPConfig
	eachRecord(el, "SPREAD_AWARD", func(r *gamedata.Record) {
		for i := 0; i < 21; i++ {
			p := fmt.Sprintf("vip_award[%d].", i)
			sc.Spreadchargeawards = append(sc.Spreadchargeawards, uproto.SpreadChargeAward{
				BindCash: recInt(r, p+"bind_cash"), ReverenceId: recInt(r, p+"reverence_id"), ReverenceNum: recInt(r, p+"reverence_num")})
		}
	})
	eachRecord(el, "SPECIAL_ID_CONFIG", func(r *gamedata.Record) {
		sc.FollowerCountMax = uint32(recInt(r, "spread_follower_count_max"))
		sc.FollowerLevelMax = recInt(r, "spread_follower_level_max")
		sc.SpreadLivingDays = uint32(recInt(r, "spread_living_days"))
		sc.SpreadAwardLevel = recInt(r, "spread_award_level")
		sc.SpreadAwardTid = recInt(r, "spread_award_tid")
		sc.SpreadAwardCount = recInt(r, "spread_award_count")
		sc.SpreadAwardLocation = itemLocationOf(el, sc.SpreadAwardTid)
	})
	eachRecord(el, "VIP_CONFIG", func(r *gamedata.Record) {
		vc.CashAddRequired = vc.CashAddRequired[:0]
		for i := 0; i < 21; i++ {
			vc.CashAddRequired = append(vc.CashAddRequired, uint32(recInt(r, fmt.Sprintf("level_conf[%d].need_charge", i))))
		}
	})
	return sc, vc
}

// buildTemplRegister fills DBTemplRegister from data_base (the original sends
// the spread/VIP part from SpreadManager::OnDBConnect, the couple part from
// CoupleMgr::OnDBConnect and the home part from HomeManager; Go db keeps the
// parts that are filled).
func (s *Server) buildTemplRegister() (*uproto.DBTemplRegister, error) {
	el, err := s.elements()
	if err != nil {
		return nil, err
	}
	m := &uproto.DBTemplRegister{}
	m.SpreadConfig, m.VipConfig = spreadTemplates(el)
	m.HomeTemplate = s.homeDBTemplate(el)
	return m, nil
}

// sendTemplRegister runs on DB connect.
func (s *Server) sendTemplRegister() {
	m, err := s.buildTemplRegister()
	if err != nil {
		log.Printf("ctrl[templ] DBTemplRegister not sent: %v", err)
		return
	}
	if err := s.db.SendProto(uproto.TypeDBTemplRegister, m); err != nil {
		log.Printf("ctrl[templ] DBTemplRegister: %v", err)
		return
	}
	log.Printf("ctrl[templ] DBTemplRegister: spread followers<=%d level<=%d days=%d awards=%d, home indoor=%d furniture=%d",
		m.SpreadConfig.FollowerCountMax, m.SpreadConfig.FollowerLevelMax, m.SpreadConfig.SpreadLivingDays,
		len(m.SpreadConfig.Spreadchargeawards), len(m.HomeTemplate.IndoorConfigVector), len(m.HomeTemplate.FurnitureConfigMap))
}

// homeDBTemplate is filled by the home port (home_templ.go).
func (s *Server) homeDBTemplate(el *gamedata.Elements) uproto.HomeTemplate {
	return uproto.HomeTemplate{}
}
