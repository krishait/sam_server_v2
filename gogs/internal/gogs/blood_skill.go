package gogs

import "bytes"

// blood_skill.go: the blood skills (gs PlayerBloodSkill, PlayerBloodPerfusion).
//
// Every profession has passive blood skills with two runes each. Of the two the
// player has one at a time: learning the other for the first time puts the old
// one aside, switch_blood_skill (132) changes them, and the level goes with
// them (RoleDetail.BloodSkills: the ones put aside and the ones in use). The
// pairs come from the profession xml that PlayerTemplate reads.
//
// Learning a skill for the first time (learn_skill with op 1) runs in
// growthhost, as gs does it: PlayerImpl::PlayerLearnSkill also turns on the rune
// of an active skill (PlayerActivateRune) and changes the blood rune. More
// levels (op 0) stay in skillhost (learn.go).
//
// The perfusion (blood_perfusion_op 191) adds to the damage of the five active
// skills with their runes (normal attack, area, control, defence, burst; up to
// 7500 each): ObjectInterface::GetSkillPlus. skillhost gets the five numbers with
// the properties (growTail). Which skill gets the next one changes every 8 hours;
// the client asks until it has changed, so the heartbeat runs with the command.

// bloodPlus reads BloodPerfusionData (PlayerBloodPerfusion::Save): i32 version,
// 5 x i32 bonus, ...
func bloodPlus(data []byte) []byte {
	if len(data) < 24 {
		return make([]byte, 20)
	}
	return data[4:24]
}

func bloodPlusSame(a, b []byte) bool { return bytes.Equal(bloodPlus(a), bloodPlus(b)) }
