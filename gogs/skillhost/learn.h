// learn: learning skills as gs PlayerImpl::PlayerLearnSkill / BatchLearnSkill
// do it. libskill (SkillInterface::Learn) checks and takes the cost; the
// money and the backpack items it asks about are what gogs sends with the
// request, what it takes goes back to gogs. See ../docs/GOGS.md, section
// "Вивчення вмінь".
#pragma once
#include "actor.h"

#include <cstdint>
#include <utility>
#include <vector>

// op 0x16 {i64 role, u8 kind (0 learn_skill, 1 batch_learn_skill), u16 skill,
// u8 op, u8 flag, i64 money, u16 n, n x {u32 tid, u32 count}}
struct LearnReq {
  int64_t role = 0;
  uint8_t kind = 0;
  uint16_t skill = 0;
  uint8_t op = 0, flag = 0;
  int64_t money = 0;
  std::vector<std::pair<uint32_t, uint32_t>> items;  // backpacks, tid -> count
};
// Runs the request; gogs gets 0x95 {i64 role, i64 money spent, u16 n, n x {u32
// tid, u32 count taken}, i32 error_message first (0: none), u16 m, m x {i8 ret,
// u16 skill, u8 level}} (the learn_skill packets in gs order), then 0x96 with
// the skills when they changed.
void learn_run(const LearnReq& r);
// TaskInterface::DeliverSkill: AddSkill level 1, learn_skill to the client.
void learn_deliver(int64_t role, unsigned skill);
// After ADD_PLAYER: what SkillInterface::Save gives now is what gogs has.
void learn_mark_saved(ActiveImpl* a);
// 0x96 {i64 role, u32 n, SkillInterface::Save} when the skills changed.
void learn_send_save(ActiveImpl* a);
