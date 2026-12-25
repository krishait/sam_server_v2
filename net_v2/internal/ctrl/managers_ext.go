package ctrl

import (
	"time"

	"samnet/internal/uproto"
)

// managers_ext.go groups the game managers added on 2026-12-06 (net_v2
// section 1: tower, sacrifice help, spread, house, blood) so that server.go
// only needs one field, one constructor call and a few delegations.

type extManagers struct {
	tower     *TowerManager
	sacrifice *SacrificeHelpManager
	spread    *SpreadManager
	house     *HouseManager
	blood     *BloodManager

	// net_v2 section 2 (forbid_manager.go, wholeserver_mail.go, background_ext.go)
	forbid *forbidState
	wsMail *wholeServerMail
	bg     *bgState

	// 2026-12-07: data_base.bytes templates (gamedata_templ.go)
	templ     gameTemplates
	bloodQ    *bloodQueue      // blood_platform.go
	home      *homeState       // home_instance.go
	campRw    *campRewardState // camp_reward.go
	recentOff *recentOffline   // iweb_mail_ext.go

	small     smallProtoState   // small_protos.go (2026-12-08)
	leagueAct leagueActState    // league_activity.go (2026-12-08)
	hestiaSDK hestiaSDKState    // hestia_sdk.go (2026-12-08)
	status    serverStatusState // server_status.go (2026-12-08)
	iwebExt   iwebExtState      // iweb_ext2.go (2026-12-08)
}

func newExtManagers(s *Server) *extManagers {
	return &extManagers{
		tower:     newTowerManager(s),
		sacrifice: newSacrificeHelpManager(),
		spread:    newSpreadManager(s),
		house:     newHouseManager(s),
		blood:     newBloodManager(s),
		forbid:    newForbidState(),
		wsMail:    &wholeServerMail{},
		bg:        newBgState(),
		bloodQ:    newBloodQueue(),
		home:      newHomeState(),
		campRw:    newCampRewardState(),
		recentOff: newRecentOffline(),
	}
}

// handleExtGateFrame handles client protocols of the extra managers that the
// main onGateFrame switch does not know. Returns false for unknown types.
func (s *Server) handleExtGateFrame(p *PeerConn, typeID uint32, payload []byte) bool {
	switch typeID {
	case uproto.TypeHelpSacrifice:
		go s.handleHelpSacrifice(p, payload)
	case typeGetPlayerBriefInfo: // brief_info.go
		go s.handleGetPlayerBriefInfo(p, payload)
	default:
		if s.smallGateFrame(p, typeID, payload) { // small_protos.go
			return true
		}
		return s.homeHandleFrame(p, typeID, payload) // home_manager.go
	}
	return true
}

// handleExtLineFrame handles GS protocols of the extra managers.
func (s *Server) handleExtLineFrame(p *PeerConn, typeID uint32, payload []byte) bool {
	switch typeID {
	case uproto.TypeSendFlowers:
		s.handleSendFlowers(p, payload)
	case uproto.TypeGHelpSacrificeRe:
		go s.handleGHelpSacrificeRe(payload)
	case uproto.TypeBindSpreadCode:
		s.ext.spread.HandleBindSpreadCode(p, payload)
	case uproto.TypeAcceptChargeAward:
		go s.handleAcceptChargeAward(p, payload)
	case uproto.TypeGHouseInfoGet:
		s.ext.house.EnsureSynced()
		s.ext.house.HandleGHouseInfoGet(p, payload)
	case uproto.TypeDebugCommand:
		s.handleGSDebugCommand(p, payload) // gs_debug_cmd.go
	default:
		if s.smallLineFrame(p, typeID, payload) { // small_protos.go
			return true
		}
		return s.homeHandleFrame(p, typeID, payload) // home_manager.go
	}
	return true
}

// handleExtCommonCommand handles CommonCommand (GS -> ctrl) ids owned by the
// extra managers. Returns true when the command was consumed.
func (s *Server) handleExtCommonCommand(msg *uproto.CommonCommand) bool {
	switch msg.Cmd {
	case commonCmdReqTower, commonCmdUpdTower:
		return s.ext.tower.HandleCommonCommand(msg)
	case commonCmdHelpSacrificeRe:
		s.handleHelpSacrificeReCommand(msg)
		return true
	case commonCmdLeagueActivity: // g2c_league_activity (league_activity.go)
		s.handleLeagueActivityCC(msg)
		return true
	case commonCmdEnterCampInst: // camp_enter.go
		go s.sendPlayerEnterCamp(msg.P1_64, uint8(msg.P1))
		return true
	}
	if s.handleCommonCmdExt(msg) { // common_cmd_ext.go: remote message, offline robot, chaos maze enter
		return true
	}
	return s.homeHandleCommonCommand(msg) // home_manager.go: revoke auction
}

// onExtDBConnect loads the extra managers' data when the DB link comes up.
func (s *Server) onExtDBConnect() {
	go s.ext.tower.LoadFromDB()
	go s.ext.house.LoadFromDB()
	go s.ext.blood.LoadFromDB()
	go s.sendTemplRegister() // spread / VIP / home limits for the DB (gamedata_templ.go)
	s.onBgDBConnect()        // bans, deleted/renamed roles (background_ext.go)
	go s.campRewardStart()   // weekly camp reward / clear (camp_reward.go)
	s.leagueActStart()       // guild activity timers (league_activity.go)
}

// onExtRenameRole updates names kept by the extra managers (tower records).
func (s *Server) onExtRenameRole(roleID int64, newName []byte) {
	go s.ext.tower.OnRoleChanged(roleID, newName, -1)
	go s.homeOnRenameRole(roleID, newName) // home_manager.go
}

// onExtRoleDataSync reacts to SyncRoleData from GS (profession change in tower
// records; original TowerManager::OnRoleSwitchProf).
func (s *Server) onExtRoleDataSync(msg *uproto.SyncRoleData, gender uint8) {
	go s.ext.tower.OnRoleChanged(msg.Roleid, nil, int(msg.Prof))
	s.ext.spread.OnRoleDataSync(msg.Roleid, msg.Level, msg.Prof, gender)
	s.couples.OnRoleDataSync(msg.Roleid, msg.Level, msg.Prof) // couple_templ.go
	s.hestiaOnRoleData(msg) // hestia_sdk.go
}

// handleExtDBFrame handles DB -> ctrl protocols of the extra managers.
func (s *Server) handleExtDBFrame(typeID uint32, payload []byte) bool {
	switch typeID {
	case uproto.TypeBindSpreadCodeRe:
		s.ext.spread.HandleBindSpreadCodeRe(payload)
	case uproto.TypeDBSpreadTimeoutRe:
		s.ext.spread.HandleSpreadTimeoutRe(payload)
	case uproto.TypeDBSpreadVipNotify:
		s.ext.spread.HandleVipNotify(payload)
	case uproto.TypeDBNotifySpreadAward:
		s.ext.spread.HandleNotifyAward(payload)
	case uproto.TypeGMSendMailWholeServerRe:
		s.handleGMSendMailWholeServerRe(payload)
	default:
		return s.hestiaSDKDBFrame(typeID, payload) // hestia_sdk.go
	}
	return true
}

// onExtRoleOnline / onExtRoleOffline follow the role entering / leaving the game.
func (s *Server) onExtRoleOnline(roleID int64) {
	s.ext.spread.OnLogin(roleID)
	s.ext.house.EnsureSynced()
	s.homeOnRoleOnline(roleID) // home_manager.go
}
func (s *Server) onExtRoleOffline(roleID int64) {
	s.ext.spread.OnLogout(roleID)
	s.iwebNoteOffline(roleID) // iweb_mail_ext.go
}

// onExtTick runs every 30 s from the team cleanup loop.
func (s *Server) onExtTick(now time.Time) {
	s.ext.spread.Tick(now)
	s.ext.house.EnsureSynced()
	s.onBgTick(now)
	s.bloodTick(now)
	s.ext.blood.Tick(now)
	go s.arenaAwardTick(now)      // arena_award.go
	go s.dismissDueLeagues(now) // league_spread.go
}
