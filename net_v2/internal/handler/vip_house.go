package handler

import (
	"log"
	"math"
	"sync"
	"time"

	"samnet/internal/gnet"
	"samnet/internal/gnetsrv"
	"samnet/internal/store"
	"samnet/internal/uproto"
)

// vip_house.go (2026-12-08): the gamedb side of CtrlVipLevelChange (RPC 1546).
// After a top-up the original gamedb calls ctrl with the role's new VIP level
// (CalcVipLevel(cash_add + reputations[63])); ctrl raises the VIP level shown
// on the role's own house and syncs it to the home line. Callers in the
// original: AddCash::Handle (cash != 0), HestiaAwardCashAndVIP and the debug
// AddCash. A timed out call is sent again (TimePolicy 15 s, OnTimeout).
//
// The original DoResponse writes the level into the "house" table only for
// retcode 0x125 with a house index, which the original ctrl never answers
// (0x125 comes with -1/-1); net_v2 writes it whenever ctrl names the house,
// so the level survives a ctrl restart.

const (
	ctrlVipRetHouseBusy = 0x125 // ctrl: the house is locked by a DB update
	ctrlVipTimeout      = 15 * time.Second
	ctrlVipMaxSends     = 20 // the original resends forever
)

type ctrlVipCall struct {
	req   uproto.CtrlVipLevelChangeReq
	sends int
	timer *time.Timer
}

type ctrlVipCalls struct {
	mu      sync.Mutex
	nextXID uint32
	pending map[uint32]*ctrlVipCall
}

var vipCallsByHandler sync.Map // *Handler -> *ctrlVipCalls

func (h *Handler) vipCalls() *ctrlVipCalls {
	if v, ok := vipCallsByHandler.Load(h); ok {
		return v.(*ctrlVipCalls)
	}
	v, _ := vipCallsByHandler.LoadOrStore(h, &ctrlVipCalls{pending: map[uint32]*ctrlVipCall{}})
	return v.(*ctrlVipCalls)
}

// calcVipLevel is CalcVipLevel(int): the VIP thresholds from DBTemplRegister,
// zero entries skipped, counted while need <= value (signed compare).
func (h *Handler) calcVipLevel(value int64) uint8 {
	if value > math.MaxInt32 {
		value = math.MaxInt32
	}
	h.mu.RLock()
	req := h.homeVipCfg.CashAddRequired
	h.mu.RUnlock()
	lv := 0
	for _, need := range req {
		if need == 0 {
			continue
		}
		if int64(int32(need)) > value {
			break
		}
		lv++
	}
	if lv > 255 {
		lv = 255
	}
	return uint8(lv)
}

// vipValueOf is cash_add + reputations[63] of the role (negative ignored).
func vipValueOf(tx *store.Tx, roleID int64, cashAdd int32) int64 {
	v := int64(cashAdd)
	var rd uproto.RoleDetail
	if raw, ok, _ := tx.Get("detail", uproto.KeyI64(roleID)); ok && decodeMsg(raw, &rd) == nil {
		if rep := roleReputation(rd.ReputationData, vipRepuIndex); rep > 0 {
			v += int64(rep)
		}
	}
	return v
}

// vipAfterCashAdd is the CtrlVipLevelChange call of AddCash::Handle.
func (h *Handler) vipAfterCashAdd(roleID int64, cashAdd int32) {
	if roleID <= 0 {
		return
	}
	var value int64
	_ = h.Store.ReadTx(func(tx *store.Tx) error {
		value = vipValueOf(tx, roleID, cashAdd)
		return nil
	})
	h.sendCtrlVipLevelChange(roleID, h.calcVipLevel(value))
}

// sendCtrlVipLevelChange calls CtrlVipLevelChange on ctrl. Level 0 can never
// raise a house, so it is not sent.
func (h *Handler) sendCtrlVipLevelChange(roleID int64, vip uint8) {
	if roleID <= 0 || vip == 0 {
		return
	}
	h.callCtrlVip(&ctrlVipCall{req: uproto.CtrlVipLevelChangeReq{Roleid: roleID, VipLevel: vip}})
}

func (h *Handler) callCtrlVip(c *ctrlVipCall) {
	vc := h.vipCalls()
	vc.mu.Lock()
	vc.nextXID = (vc.nextXID + 1) &^ gnet.RPCRequestBit
	if vc.nextXID == 0 {
		vc.nextXID = 1
	}
	xid := vc.nextXID
	c.sends++
	vc.pending[xid] = c
	c.timer = time.AfterFunc(ctrlVipTimeout, func() { h.ctrlVipTimeout(xid) })
	vc.mu.Unlock()
	log.Printf("CtrlVipLevelChange: role=%d vip=%d send=%d", c.req.Roleid, c.req.VipLevel, c.sends)
	h.Send2Ctrl(uproto.TypeCtrlVipLevelChange, gnet.RPCPayload(xid|gnet.RPCRequestBit, encodeMsg(&c.req)))
}

// ctrlVipTimeout is OnTimeout: the same request is called again.
func (h *Handler) ctrlVipTimeout(xid uint32) {
	vc := h.vipCalls()
	vc.mu.Lock()
	c, ok := vc.pending[xid]
	delete(vc.pending, xid)
	vc.mu.Unlock()
	if !ok {
		return
	}
	if c.sends >= ctrlVipMaxSends {
		log.Printf("CtrlVipLevelChange: role=%d vip=%d no answer after %d sends, dropped", c.req.Roleid, c.req.VipLevel, c.sends)
		return
	}
	log.Printf("CtrlVipLevelChange: role=%d vip=%d timeout, resend", c.req.Roleid, c.req.VipLevel)
	h.callCtrlVip(c)
}

// HandleRPCResponse gets the answers of the RPCs gamedb calls on ctrl
// (gnetsrv.RPCResponseHandler).
func (h *Handler) HandleRPCResponse(_ gnetsrv.Session, ptype uint32, xid uint32, body []byte) {
	if ptype != uproto.TypeCtrlVipLevelChange {
		log.Printf("RPC response %d (%s) xid=%d not expected", ptype, uproto.NameByID(ptype), xid)
		return
	}
	vc := h.vipCalls()
	vc.mu.Lock()
	c, ok := vc.pending[xid]
	delete(vc.pending, xid)
	if ok && c.timer != nil {
		c.timer.Stop()
	}
	vc.mu.Unlock()
	if !ok {
		return
	}
	var res uproto.CtrlVipLevelChangeRes
	if err := decodeMsg(body, &res); err != nil {
		log.Printf("CtrlVipLevelChange: role=%d bad response: %v", c.req.Roleid, err)
		return
	}
	log.Printf("CtrlVipLevelChange::DoResponse: role=%d vip=%d ret=%d world=%d house=%d",
		c.req.Roleid, c.req.VipLevel, res.Retcode, res.WorldId, res.HouseId)
	if res.WorldId == -1 || res.HouseId == -1 || (res.Retcode != 0 && res.Retcode != ctrlVipRetHouseBusy) {
		return
	}
	err := h.Store.WriteTx(func(tx *store.Tx) error {
		hi, ok := getHouse(tx, res.WorldId, res.HouseId)
		if !ok || hi.OwnerId != c.req.Roleid || hi.VipLevel >= c.req.VipLevel {
			return nil
		}
		hi.VipLevel = c.req.VipLevel
		return putHouse(tx, res.WorldId, &hi)
	})
	if err != nil {
		log.Printf("CtrlVipLevelChange: house %d/%d vip not saved: %v", res.WorldId, res.HouseId, err)
	}
}
