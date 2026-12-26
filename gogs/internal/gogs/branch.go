package gogs

import "encoding/binary"

// branch.go: branch_skill_data (123), the skill bar of the client.
//
// PlayerImpl::PlayerEnterWorld sends skill_data (40) and right after it
// PlayerDispatcher::get_branch_sketch(true): {u8 branch, u16 count, {u16
// skill, u8 base level}[count], u16 active rune skill[4]}. The client makes
// the skill buttons in this handler (UEGSCmdSkillRune.On_GSCmd_BRANCH_DATA)
// and shows every skill missing from the list as locked, so without the
// packet the whole bar is locked.
//
// The skills are those of RoleDetail.SkillData. SkillInterface::
// StoreBranchSkill also drops the ones outside the branch set (type 3 and
// stubs without the branch flag). Only libskill knows these flags; the client
// looks skills up by id, so the extra entries change nothing.
//
// skill_data comes from skillhost, so the packet follows it there. Without
// skillhost it goes out with the entry packets.

const s2cSkillData = 40

type skillLevel struct {
	id    uint16
	level uint8
}

// parseSkillList reads {u16 count, {u16 id, u8 level}[count]}; ok = false
// when the length does not match.
func parseSkillList(b []byte) (list []skillLevel, ok bool) {
	if len(b) < 2 {
		return nil, false
	}
	n := int(binary.LittleEndian.Uint16(b))
	if b = b[2:]; len(b) != n*3 {
		return nil, false
	}
	for ; len(b) > 0; b = b[3:] {
		if b[2] > 0 { // level 0 = not learned
			list = append(list, skillLevel{binary.LittleEndian.Uint16(b), b[2]})
		}
	}
	return list, true
}

// parseSavedSkills reads RoleDetail.SkillData (SkillInterface::Save): u8
// version 2, then the list.
func parseSavedSkills(data []byte) ([]skillLevel, bool) {
	if len(data) < 1 || data[0] != 2 {
		return nil, false
	}
	return parseSkillList(data[1:])
}

// parseActiveRunes reads the active rune skills out of BranchSketchData
// (PlayerBranchSketch::LoadDBData): u8 version 1, u16 n, n*{u16, u8} skills
// of the other branch, 4*{u16, u8} its runes, 4*{u16 skill, u8 rune} ours.
func parseActiveRunes(data []byte) (runes [4]uint16) {
	if len(data) < 27 || data[0] != 1 {
		return
	}
	off := 3 + 3*int(binary.LittleEndian.Uint16(data[1:])) + 4*3
	if len(data) < off+4*3 {
		return
	}
	for i := range runes {
		runes[i] = binary.LittleEndian.Uint16(data[off+3*i:])
	}
	return
}

// effectiveBranch is gs active_prop::Branch(): 0 (unset on a new role) acts as 1.
func effectiveBranch(b uint8) uint8 {
	if b == 1 || b == 2 {
		return b
	}
	return 1
}

// sendBranchSkills sends branch_skill_data. skillPkt is the skill_data packet
// of skillhost (nil = none); it is used for a role without saved skills,
// which then has the innate ones of its profession.
func (s *Server) sendBranchSkills(p *Player, skillPkt []byte) {
	if p.info == nil {
		return
	}
	d := s.detailOf(p)
	skills, ok := parseSavedSkills(s.skillData(p)) // learn.go
	if (!ok || len(skills) == 0) && len(skillPkt) > 2 {
		skills, _ = parseSkillList(skillPkt[2:])
	}
	list, runes := []any{}, []any{}
	for _, k := range skills {
		list = append(list, map[string]any{"skill_id": k.id, "base_level": k.level})
	}
	for _, id := range parseActiveRunes(d.BranchSketchData) {
		runes = append(runes, id)
	}
	s.sendCmd(p, "branch_skill_data", map[string]any{"branch": effectiveBranch(d.Branch), "skill_count": len(list),
		"skill_pairs": list, "active_rune_skill": runes})
}
