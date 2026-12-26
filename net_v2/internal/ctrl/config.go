package ctrl

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// Config holds parsed configuration for the unified Go ctrl service.
type Config struct {
	ClusterID    int32
	GameID       int32
	ClusterName  string
	MaxPlayerNum int32
	VIPPlayerMax int32
	ReloginMax   int32
	MaxNameLen   int
	DebugMode    bool
	FuncMask     int64

	CtrlListen               string
	LineListen               string
	DBAddr                   string
	QueryAddr                string
	BillingAddr              string
	HestiaAddr               string
	CentralCtrlListen        string
	CentralCtrlAddr          string
	IWEBListen               string
	IWEBHintFile             string // [Iweb_Config] hint_text_file (optional)
	BaseDataPath             string // data_base.bytes, resolved; IWEB reads item bags/stacks from it
	CentralCS                bool
	ReturnCS                 bool
	TCPNoDelay               bool
	GateVersion              int32
	DataDataVersion          int32
	DataStructVersion        int32
	TaskDataVersion          int32
	TaskStructVersion        int32
	TeamPlatformNeedCrossSec int
	GSDebugCommands          bool    // [CtrlServer] gs_debug_commands: run gs DebugCommand (gs_debug_cmd.go)
	FuncSwitchGroup          string  // [CtrlServer] func_switch_group: billing funcswitch.xml group (hestia_sdk.go)
	DefaultLoginLines        []int32 // [CtrlServer] default_login_lines: preferred line IDs when SelectRole requests line 0

	AllowChannels map[int32]bool
	DenyChannels  map[int32]bool
	BadWords      []string

	// Random role names (name_male / name_female / name_neuter in [GeneralServer]),
	// see random_names.go. Empty: the built-in generator is used.
	MaleNames   []string
	FemaleNames []string

	// FakeMaxPlayerNum is [CtrlServer] fake_max_player_num: the online count
	// that gives server load 200 (server_status.go). 0 = load always 0.
	FakeMaxPlayerNum int32

	// [TeamPlatform] battle_member_count (players per battlefield side),
	// chaos_war_member_count, each_birth_member_count (the transformation
	// battle) and arena_member_count (per side, not in the original: there
	// always 3), used by a central ctrl to match
	// (central_platform_register.go).
	BattleMemberCount    int
	ChaosWarMemberCount  int
	EachBirthMemberCount int
	ArenaMemberCount     int
	// BloodMemberCount is blood_member_count (not in the original: there the
	// template says 3), used by the own ctrl of a server (blood_platform.go).
	BloodMemberCount int
	// ArenaAlwaysOpen: the arena and the battles take registrations outside of
	// their hours. Only for automatic tests, there is no key for it (gs sells the
	// ticket of the arena in the hours only).
	ArenaAlwaysOpen bool

	// [AntiCheat] automatic same-IP account trade ban (forbid_trade_auto.go),
	// read as the original PostOffice::LoadTemplate: forbid_trade_switch
	// atoi != 0 (missing = off); same_ip_account_max used only when != 0
	// (0 here = the original default 50); the no-auto hours are atoi
	// (missing = 0, an end hour <= 0 means no window).
	ForbidTradeSwitch          bool
	SameIPAccountMax           uint32
	NoAutoForbidTradeStartHour int
	NoAutoForbidTradeEndHour   int

	// [PostOffice] optional player mail word filter file (one word per line).
	MailBadWordsFile string

	// [Auction] optional daily per-role listing/bid limit switch (GetLimitSwitch).
	AuctionLimitSwitch    bool
	AuctionDailyOpenLimit int
	AuctionDailyBidLimit  int
}

// DefaultConfig returns sensible defaults matching server2.
func DefaultConfig() Config {
	return Config{
		ClusterID:                2,
		GameID:                   520038,
		MaxPlayerNum:             3000,
		VIPPlayerMax:             600,
		ReloginMax:               400,
		MaxNameLen:               48,
		DebugMode:                true,
		FuncMask:                 0x74cfe,
		CtrlListen:               "0.0.0.0:31100",
		LineListen:               "127.0.0.1:31300",
		DBAddr:                   "127.0.0.1:31400",
		QueryAddr:                "127.0.0.1:31600",
		BillingAddr:              "127.0.0.1:10001",
		HestiaAddr:               "127.0.0.1:34567",
		CentralCtrlListen:        "0.0.0.0:59900",
		GateVersion:              17859,
		TeamPlatformNeedCrossSec: 10,
		AllowChannels:            make(map[int32]bool),
		DenyChannels:             make(map[int32]bool),
	}
}

// LoadConfig parses a legacy GNET ctrl/gamesys.conf INI file and reads
// data_base.bytes / tasks.bytes version headers relative to the config directory.
func LoadConfig(path string) (Config, error) {
	cfg := DefaultConfig()
	if path == "" {
		return cfg, nil
	}
	sections, err := parseINI(path)
	if err != nil {
		return cfg, err
	}
	baseDir := filepath.Dir(path)

	if cs, ok := sections["CtrlServer"]; ok {
		cfg.ClusterID = int32(parseIntDef(cs["cluster_id"], int(cfg.ClusterID)))
		cfg.GameID = int32(parseIntDef(cs["game_id"], int(cfg.GameID)))
		cfg.ClusterName = cs["cluster_name"]
		cfg.MaxPlayerNum = int32(parseIntDef(cs["max_player_num"], int(cfg.MaxPlayerNum)))
		cfg.VIPPlayerMax = int32(parseIntDef(cs["vip_player_max"], int(cfg.VIPPlayerMax)))
		cfg.ReloginMax = int32(parseIntDef(cs["relogin_player_max"], int(cfg.ReloginMax)))
		cfg.FakeMaxPlayerNum = int32(parseIntDef(cs["fake_max_player_num"], 0))
		cfg.MaxNameLen = parseIntDef(cs["max_name_len"], cfg.MaxNameLen)
		cfg.DebugMode = parseIntDef(cs["debugmode"], 1) != 0
		cfg.CentralCS = parseIntDef(cs["centralcs"], 0) != 0
		cfg.ReturnCS = parseIntDef(cs["is_return_server"], 0) != 0
		cfg.TCPNoDelay = parseIntDef(cs["tcp_nodelay"], 0) != 0
		cfg.GSDebugCommands = parseIntDef(cs["gs_debug_commands"], 0) != 0
		cfg.FuncSwitchGroup = strings.TrimSpace(cs["func_switch_group"])
		cfg.DefaultLoginLines = parseLineIDList(cs["default_login_lines"])

		addr := defStr(cs["address"], "0.0.0.0")
		port := defStr(cs["port"], "31100")
		cfg.CtrlListen = addr + ":" + port

		if allowFile := strings.TrimSpace(cs["channel_allow"]); allowFile != "" {
			loadChannelSet(resolveRel(baseDir, allowFile), cfg.AllowChannels)
		}
		if denyFile := strings.TrimSpace(cs["channel_deny"]); denyFile != "" {
			loadChannelSet(resolveRel(baseDir, denyFile), cfg.DenyChannels)
		}
		if tbl := strings.TrimSpace(cs["table_name"]); tbl != "" {
			cnt := parseIntDef(cs["table_count"], 6)
			cfg.BadWords = loadBadWords(baseDir, tbl, cnt)
		}
		if bd := strings.TrimSpace(cs["base_data"]); bd != "" {
			cfg.BaseDataPath = resolveRel(baseDir, bd)
			if sv, dv, err := readDataHeader(resolveRel(baseDir, bd)); err == nil {
				cfg.DataStructVersion = sv
				cfg.DataDataVersion = dv
			} else {
				log.Printf("ctrl config: warning reading base_data %q: %v", bd, err)
			}
		}
		cfg.MaleNames, cfg.FemaleNames = loadRandomNames(baseDir, cs["name_male"], cs["name_female"], cs["name_neuter"], cfg.MaxNameLen)
		if td := strings.TrimSpace(cs["task_data"]); td != "" {
			if sv, dv, err := readDataHeader(resolveRel(baseDir, td)); err == nil {
				cfg.TaskStructVersion = sv
				cfg.TaskDataVersion = dv
			} else {
				log.Printf("ctrl config: warning reading task_data %q: %v", td, err)
			}
		}
	}

	if tp, ok := sections["TeamPlatform"]; ok { // central_platform_register.go
		cfg.BattleMemberCount = parseIntDef(tp["battle_member_count"], 0)
		cfg.ChaosWarMemberCount = parseIntDef(tp["chaos_war_member_count"], 0)
		cfg.EachBirthMemberCount = parseIntDef(tp["each_birth_member_count"], 0)
		cfg.ArenaMemberCount = parseIntDef(tp["arena_member_count"], 0)
		cfg.BloodMemberCount = parseIntDef(tp["blood_member_count"], 0)
	}
	if ac, ok := sections["AntiCheat"]; ok { // forbid_trade_auto.go
		cfg.ForbidTradeSwitch = atoiC(ac["forbid_trade_switch"]) != 0
		cfg.SameIPAccountMax = uint32(atoiC(ac["same_ip_account_max"]))
		cfg.NoAutoForbidTradeStartHour = atoiC(ac["no_auto_forbid_trade_start_hour"])
		cfg.NoAutoForbidTradeEndHour = atoiC(ac["no_auto_forbid_trade_end_hour"])
	}
	if po, ok := sections["PostOffice"]; ok {
		if f := strings.TrimSpace(po["bad_words_file"]); f != "" {
			cfg.MailBadWordsFile = resolveRel(baseDir, f)
		}
	}
	if au, ok := sections["Auction"]; ok {
		cfg.AuctionLimitSwitch = atoiC(au["limit_switch"]) != 0
		cfg.AuctionDailyOpenLimit = atoiC(au["daily_open_limit"])
		cfg.AuctionDailyBidLimit = atoiC(au["daily_bid_limit"])
	}
	if ls, ok := sections["LineServer"]; ok {
		cfg.LineListen = defStr(ls["address"], "127.0.0.1") + ":" + defStr(ls["port"], "31300")
	}
	if db, ok := sections["DBClient"]; ok {
		cfg.DBAddr = defStr(db["address"], "127.0.0.1") + ":" + defStr(db["port"], "31400")
	}
	if q, ok := sections["QueryClient"]; ok {
		addr := q["address"]
		if addr == "" || addr == "0.0.0.0" {
			addr = "127.0.0.1"
		}
		cfg.QueryAddr = addr + ":" + defStr(q["port"], "31600")
	}
	if b, ok := sections["BillingClient"]; ok {
		cfg.BillingAddr = defStr(b["address"], "127.0.0.1") + ":" + defStr(b["port"], "10001")
	}
	if h, ok := sections["HestiaClient"]; ok {
		cfg.HestiaAddr = defStr(h["address"], "127.0.0.1") + ":" + defStr(h["port"], "34567")
	}
	if ccs, ok := sections["CentralCtrlServer"]; ok {
		if p := strings.TrimSpace(ccs["port"]); p != "" {
			cfg.CentralCtrlListen = defStr(ccs["address"], "0.0.0.0") + ":" + p
		}
	}
	if cc, ok := sections["CentralCtrlClient"]; ok {
		if a := strings.TrimSpace(cc["address"]); a != "" && strings.TrimSpace(cc["port"]) != "" {
			cfg.CentralCtrlAddr = a + ":" + strings.TrimSpace(cc["port"])
		}
	}
	if ic, ok := sections["Iweb_Config"]; ok {
		if hf := strings.TrimSpace(ic["hint_text_file"]); hf != "" {
			cfg.IWEBHintFile = resolveRel(baseDir, hf)
		}
	}
	if iw, ok := sections["IWEBManager"]; ok {
		if p := strings.TrimSpace(iw["port"]); p != "" {
			cfg.IWEBListen = defStr(iw["address"], "0.0.0.0") + ":" + p
		}
	}

	return cfg, nil
}

func readDataHeader(path string) (structVer int32, dataVer int32, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	var buf [8]byte
	if _, err := f.Read(buf[:]); err != nil {
		return 0, 0, err
	}
	// First two u32 LE integers: struct_version, data_version (verified on data_base.bytes & tasks.bytes).
	return int32(binary.LittleEndian.Uint32(buf[0:4])), int32(binary.LittleEndian.Uint32(buf[4:8])), nil
}

func resolveRel(baseDir, p string) string {
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(baseDir, p)
}

func loadChannelSet(path string, dst map[int32]bool) {
	f, err := os.Open(path)
	if err != nil {
		return
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		if v, err := strconv.Atoi(line); err == nil {
			dst[int32(v)] = true
		}
	}
}

func loadBadWords(baseDir, prefix string, count int) []string {
	var out []string
	for i := 0; i < count; i++ {
		p := filepath.Join(baseDir, fmt.Sprintf("%s%d", prefix, i))
		b, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		for _, ln := range strings.Split(string(b), "\n") {
			w := strings.TrimSpace(ln)
			if w != "" {
				out = append(out, w)
			}
		}
	}
	return out
}

// ChannelAllowed reports whether channelID is permitted by channel_deny and channel_allow.
func (c Config) ChannelAllowed(ch int32) bool {
	if len(c.DenyChannels) > 0 && c.DenyChannels[ch] {
		return false
	}
	if len(c.AllowChannels) > 0 && !c.AllowChannels[ch] {
		return false
	}
	return true
}

func defStr(v, d string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return d
	}
	return v
}

// atoiC is C atoi: leading spaces, optional sign, digits up to the first
// other character; 0 when there are none.
func atoiC(v string) int {
	v = strings.TrimLeft(v, " \t")
	neg := false
	if v != "" && (v[0] == '-' || v[0] == '+') {
		neg = v[0] == '-'
		v = v[1:]
	}
	n := 0
	for i := 0; i < len(v) && v[i] >= '0' && v[i] <= '9'; i++ {
		n = n*10 + int(v[i]-'0')
		if n > 1<<31 {
			n = 1 << 31
		}
	}
	if neg {
		return -n
	}
	return n
}

func parseIntDef(v string, d int) int {
	v = strings.TrimSpace(v)
	if v == "" {
		return d
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return d
	}
	return n
}

func parseLineIDList(s string) []int32 {
	var out []int32
	seen := make(map[int32]bool)
	for _, part := range strings.FieldsFunc(s, func(r rune) bool {
		return r == ',' || r == ';' || r == ' ' || r == '\t'
	}) {
		n, err := strconv.Atoi(part)
		if err != nil || n <= 0 {
			continue
		}
		id := int32(n)
		if seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

func parseINI(path string) (map[string]map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	res := make(map[string]map[string]string)
	cur := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, ";") || strings.HasPrefix(line, "#") {
			continue
		}
		if idx := strings.IndexAny(line, ";#"); idx >= 0 {
			line = strings.TrimSpace(line[:idx])
		}
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			cur = strings.TrimSpace(line[1 : len(line)-1])
			if _, ok := res[cur]; !ok {
				res[cur] = make(map[string]string)
			}
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 || cur == "" {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		v := strings.TrimSpace(line[eq+1:])
		res[cur][k] = v
	}
	return res, sc.Err()
}
