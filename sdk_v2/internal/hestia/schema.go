// Package hestia decodes what ctrl sends to [HestiaClient] (port 34567) and records it, to learn which events the
// game reports before building features on them. Field lists come from ctrl's debug info (ptype), in declaration
// order, which is the wire order in this code base.
package hestia

import (
	"encoding/hex"
	"fmt"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"samsdk/internal/gnet"
)

type field struct {
	name string
	kind string // i8 u8 i16 i32 u32 i64 oct vec:<struct>
}

type schema struct {
	name   string
	fields []field
}

var structs = map[string][]field{
	"RoleHestiaBriefInfo": {{"roleid", "i64"}, {"name", "oct"}, {"gender", "u8"}, {"prof", "u8"}, {"branch", "u8"}, {"level", "u8"},
		{"last_update_time", "i32"}, {"status", "i32"}, {"last_login_time", "i32"}, {"award_mail_data", "oct"},
		{"reserve01", "i8"}, {"reserve02", "i16"}, {"reserve1", "i32"}, {"reserve2", "i32"}, {"reserve3", "i32"}},
	"HestiaAccountInviteInfo": {{"accountid", "oct"}, {"time", "i32"}, {"roleid", "i64"}, {"status", "i32"}},
	"RoleBindDetail":          {{"roleid", "i64"}, {"act_id", "i32"}, {"accountid", "oct"}, {"name", "oct"}, {"prof", "u8"}, {"gender", "u8"}},
}

// Protocol ids from ctrl (constructor arguments of Protocol::Protocol).
var Schemas = map[uint32]schema{
	1701: {"AnnounceHestiaClusterid", []field{{"cluster_id", "i32"}}},
	1702: {"SyncAccountInfo", []field{{"accountid", "oct"}, {"provider_key", "oct"}, {"cluster_id", "i32"}, {"option", "i32"}, {"roleinfo", "struct:RoleHestiaBriefInfo"}}},
	1703: {"SyncAddCashInfo", []field{{"accountid", "oct"}, {"provider_key", "oct"}, {"cluster_id", "i32"}, {"add_cash", "i32"}, {"vip_level", "i32"}}},
	145: {"SyncRoleData", []field{{"roleid", "i64"}, {"prof", "u8"}, {"branch", "u8"}, {"level", "u8"}, {"vip_level", "u8"},
		{"contribution", "u32"}, {"contribution_total", "u32"}, {"world_tid", "i32"}, {"world_type", "i32"}, {"click_punish", "u8"},
		{"activity", "i32"}, {"extra_info", "oct"}}},
	1706: {"GetAccountInviteInfo", []field{{"roleid", "i64"}, {"accountid", "oct"}}},
	1707: {"GetAccountInviteInfo_Re", []field{{"roleid", "i64"}, {"invites", "vec:HestiaAccountInviteInfo"}, {"uclient_sid", "u32"}}},
	1708: {"AccountInviteAward", []field{{"roleid", "i64"}, {"accountid", "oct"}}},
	1713: {"HestiaAwardNotify", []field{{"roleid", "i64"}, {"mail_tid", "i32"}, {"attach_item_tid", "i32"}, {"attach_item_num", "i32"},
		{"attach_money", "i32"}, {"attach_bind_cash", "i32"}, {"attach_exp", "i32"}, {"attach_cash", "i32"}}},
	1716: {"HestiaAwardCashAndVIP", []field{{"accountid", "oct"}, {"roleid", "i64"}, {"cash", "i32"}}},
	3057: {"HestiaVerifyRole", []field{{"bind_aid", "oct"}, {"bind_rid", "i64"}, {"bound_rid", "i64"}, {"bind_act", "i32"}, {"bound_act", "i32"}}},
	3067: {"GetRoleBindInfo", []field{{"roleid", "i64"}}},
	3068: {"GetRoleBindInfo_Re", []field{{"roleid", "i64"}, {"bind_list", "vec:RoleBindDetail"}, {"bound_list", "vec:RoleBindDetail"}, {"uclient_sid", "u32"}}},
	3069: {"HestiaGetRoleBindInfo", []field{{"roleid", "i64"}, {"act_id", "i32"}}},
}

func Name(t uint32) string {
	if s, ok := Schemas[t]; ok {
		return s.name
	}
	return fmt.Sprintf("type%d", t)
}

// Decode returns the fields, the number of bytes left over (should be 0) and the first error.
func Decode(t uint32, p []byte) (map[string]any, int, error) {
	s, ok := Schemas[t]
	if !ok {
		return nil, len(p), fmt.Errorf("unknown protocol")
	}
	r := gnet.NewReader(p)
	out := readFields(r, s.fields)
	return out, r.Remaining(), r.Err()
}

func readFields(r *gnet.Reader, fs []field) map[string]any {
	m := map[string]any{}
	for _, f := range fs {
		if r.Err() != nil {
			break
		}
		switch {
		case f.kind == "i8":
			m[f.name] = int8(r.U8())
		case f.kind == "u8":
			m[f.name] = r.U8()
		case f.kind == "i16":
			m[f.name] = r.I16()
		case f.kind == "i32":
			m[f.name] = r.I32()
		case f.kind == "u32":
			m[f.name] = r.U32()
		case f.kind == "i64":
			m[f.name] = r.I64()
		case f.kind == "oct":
			m[f.name] = Text(r.Octets())
		case strings.HasPrefix(f.kind, "struct:"):
			m[f.name] = readFields(r, structs[strings.TrimPrefix(f.kind, "struct:")])
		case strings.HasPrefix(f.kind, "vec:"):
			n := r.CompactUint()
			if n > 10000 {
				m[f.name] = fmt.Sprintf("bad count %d", n)
				return m
			}
			list := []any{}
			for i := uint32(0); i < n && r.Err() == nil; i++ {
				list = append(list, readFields(r, structs[strings.TrimPrefix(f.kind, "vec:")]))
			}
			m[f.name] = list
		}
	}
	return m
}

// Text shows octets readably: UTF-8 if it is clean text, UTF-16LE (game role names) if that looks right, else hex.
func Text(b []byte) any {
	if len(b) == 0 {
		return ""
	}
	if utf8.Valid(b) && printable(string(b)) {
		return string(b)
	}
	if len(b)%2 == 0 {
		u := make([]uint16, len(b)/2)
		for i := range u {
			u[i] = uint16(b[2*i]) | uint16(b[2*i+1])<<8
		}
		s := string(utf16.Decode(u))
		if printable(s) {
			return map[string]string{"utf16": s, "hex": hex.EncodeToString(b)}
		}
	}
	return map[string]string{"hex": hex.EncodeToString(b)}
}

func printable(s string) bool {
	for _, r := range s {
		if r == utf8.RuneError || (r < 0x20 && r != '\t' && r != '\n') || r == 0x7f {
			return false
		}
	}
	return true
}
