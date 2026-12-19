// Transformation from skills (UESKILL::Morph: 55 libskill buffs). libskill
// calls ObjectInterface::Transform(id): gs ActiveImpl::SkillChangeShape.
//
// gs (0x51eba8): id 0 -> BuffMan::RemoveBuff(0x2c), ActiveImpl + 0x10e = 0.
// Else cfg = GetDataConfig<BODY_TRANSFORM_CONFIG, 7>(id) (none: nothing),
// RemoveBuff(3), RemoveBuff(0x10), RemoveBuff(0x2c), LeaveBindState when
// bound (no couple binding on this line), then BuffMan::AddBuff(new
// MutantBuff(imp, 0x2c, cfg->id, cfg->transform_type, cfg->forbid_prof_skill,
// cfg, cfg->is_unsummon_pet)) and + 0x10e = 1.
//
// MutantBuff (mask 0x1400000: replaces the old one, not saved, no timeout)
// keeps the skills of the shape: PlayerTemplate::GetSkillSet(
// addon_skill_macro) skills 0..2 at addon_normal_skill_level, the rune skills
// [4][6][5] (the first of each five at addon_rune_skill_level[i], the others
// at 1) and the two passive_skills {id, level}.
//   OnAttach: ObjectInterface::ChangeShape(id, type, forbid), InsertSkill(
//     skill, level, mask 4) for each, property_policy::UpdatePlayer and
//     self_get_property.
//   OnDetach: ChangeShape(0, 0, false), RemoveSkill for each, UpdatePlayer,
//     self_get_property.
// ChangeShape (ActiveImpl::ChangeShape + Dispatcher::change_shape): Object
// shape = id, object state bit 2 while id != 0, object_change_shape (38)
// {i64 id, u32 id} to everyone around. Here skillhost tells gogs 0x98 {i64
// id, i32 shape, i32 type}; gogs keeps the shape for object infos (state 2, idChanged)
// and sends 38.
//
// The gs MutantBuff works on gs ActiveImpl fields, so it is rebuilt here with
// the gs Buff layout and a vtable of the gs slot order (buffs.cpp calls buffs
// by slot); the slots MutantBuff takes from Buff do what gs Buff does.
#include "actor.h"
#include "buffs.h"
#include "gsimage.h"
#include "items.h"

#include <cstddef>
#include <utility>
#include <vector>

extern "C" char _ZTI4Buff[];  // gen_stubs.py: typeinfo of the gs Buff
extern char g_classBuffT[] __asm__("_ZN4Buff11m_classBuffE");

namespace {

// BODY_TRANSFORM_CONFIG (116 bytes, gamedata schema)
struct TransformCfg {
  uint32_t id, templ_name_id;
  int transform_type;
  uint32_t transform_name_id, whole_trans_model, shape_id, weapon_id, wing_id;
  int effect_lvl, forbid_prof_skill, is_unsummon_pet;
  uint32_t is_hide_fight_power_wing, addon_skill_macro, addon_normal_skill_level;
  uint32_t addon_rune_skill_level[4];
  struct { uint32_t id; int level; } passive_skills[2];
  uint32_t rest[7];
};
static_assert(sizeof(TransformCfg) == 116, "BODY_TRANSFORM_CONFIG");
static_assert(offsetof(TransformCfg, addon_skill_macro) == 0x30, "addon_skill_macro");
static_assert(offsetof(TransformCfg, passive_skills) == 0x48, "passive_skills");

// gs PlayerTemplate::skill_set: skills[3], rune[4][6][5]
struct SkillSet {
  int skills[3];
  int rune[4][6][5];
};

enum { MUTANT_BUFF = 0x2c, MUTANT_MASK = 0x1400000 };

struct MutantBuff {
  // gs Buff (buffs.cpp BuffRaw)
  void** vt;
  int timeout = 0, endReason = 0, seq = 0;
  bool attached = false, dispel = false, deleted = false;
  int mask = MUTANT_MASK;
  int id = MUTANT_BUFF;
  int64_t sender = 0;
  ObjectInterface oi;
  // MutantBuff + 0x3c / 0x40 / 0x44 / 0x78
  int shape, type;
  bool forbid, unsummonPet;
  std::vector<std::pair<int, int>> skills;  // skill_pair {id, level}: the set, then the passive skills

  MutantBuff(ActiveImpl* a, const TransformCfg* c);
};
static_assert(offsetof(MutantBuff, mask) == 0x18 && offsetof(MutantBuff, id) == 0x1c, "Buff layout");
static_assert(offsetof(MutantBuff, sender) == 0x20 && offsetof(MutantBuff, oi) == 0x28, "Buff layout");

using GetSkillSetFn = const SkillSet* (*)(int);
using GetCfgFn = const TransformCfg* (*)(int);

MutantBuff::MutantBuff(ActiveImpl* a, const TransformCfg* c)
    : oi(a), shape((int)c->id), type(c->transform_type), forbid(c->forbid_prof_skill != 0), unsummonPet(c->is_unsummon_pet != 0) {
  static auto getSet = (GetSkillSetFn)gsimage_sym("_ZN14PlayerTemplate11GetSkillSetEi");
  if (const SkillSet* s = getSet && items_pt_loaded() ? getSet((int)c->addon_skill_macro) : nullptr) {
    for (int i = 0; i < 3; i++) skills.emplace_back(s->skills[i], (int)c->addon_normal_skill_level);
    for (int i = 0; i < 4; i++)
      for (int j = 0; j < 6; j++)
        for (int k = 0; k < 5; k++)
          if (int sk = s->rune[i][j][k]) skills.emplace_back(sk, k == 0 ? (int)c->addon_rune_skill_level[i] : 1);
  }
  for (auto& p : c->passive_skills) skills.emplace_back((int)p.id, p.level);
}

// ActiveImpl::ChangeShape + Dispatcher::change_shape
void changeShape(ActiveImpl* a, int shape, int type, bool forbid) {
  a->shape = shape;
  a->shapeType = type;
  a->shapeForbid = forbid;
  if (a->quiet) return;
  Out o;
  o.i64(a->id.id).i32(shape).i32(type);
  sendFrame(0x98, o);
}

// property_policy::UpdatePlayer + self_get_property: at the next flush
void refresh(ActiveImpl* a) {
  a->pendingUpd |= 1;
  a->propsDirty = true;
}

void onAttach(MutantBuff* b) {
  ActiveImpl* a = b->oi._imp;
  changeShape(a, b->shape, b->type, b->forbid);
  for (auto& p : b->skills)
    if (p.first && p.second) a->skill.InsertSkill((uint16_t)p.first, (unsigned char)p.second, ObjectInterface(a), (SKILL_MASK)4);
  refresh(a);
  LOGV("skillhost: %lld transforms into %d (type %d, %zu skills)\n", (long long)a->id.id, b->shape, b->type, b->skills.size());
}
void onDetach(MutantBuff* b) {
  ActiveImpl* a = b->oi._imp;
  changeShape(a, 0, 0, false);
  for (auto& p : b->skills)
    if (p.first && p.second) a->skill.RemoveSkill((uint16_t)p.first, ObjectInterface(a));
  refresh(a);
  LOGV("skillhost: %lld leaves shape %d\n", (long long)a->id.id, b->shape);
}

// the gs Buff slots MutantBuff keeps (Buff::GetPileNum 1, the others nothing / 0)
long zero() { return 0; }
long one() { return 1; }
void dtor(MutantBuff* b) { b->~MutantBuff(); }
void destroy(MutantBuff* b) { delete b; }
void* runtimeClass(MutantBuff*) { return g_classBuffT; }  // Buff::GetRunTimeClass

void** vtable() {
  // offset to top, typeinfo, 34 slots (0x0 .. 0x108)
  static void* t[2 + 34];
  if (!t[1]) {
    t[1] = (void*)_ZTI4Buff;
    void** s = t + 2;
    for (int i = 0; i < 34; i++) s[i] = (void*)zero;
    s[0x00 / 8] = (void*)runtimeClass;
    s[0x08 / 8] = (void*)dtor;
    s[0x10 / 8] = (void*)destroy;
    s[0x48 / 8] = (void*)one;  // GetPileNum
    s[0xd0 / 8] = (void*)onAttach;
    s[0xe0 / 8] = (void*)onDetach;
  }
  return t + 2;
}

}  // namespace

void ObjectInterface::Transform(int id) {
  ActiveImpl* a = _imp;
  if (!actor_ours(a)) return;
  if (id == 0) {
    RemoveBuff(MUTANT_BUFF);
    a->mutant = false;
    return;
  }
  static auto getCfg = (GetCfgFn)gsimage_sym("_Z13GetDataConfigI21BODY_TRANSFORM_CONFIGL9DATA_TYPE7EEPKT_i");
  const TransformCfg* c = getCfg && items_pt_loaded() ? getCfg(id) : nullptr;
  if (!c) {
    LOGI("skillhost: %lld transform %d: no BODY_TRANSFORM_CONFIG\n", (long long)a->id.id, id);
    return;
  }
  RemoveBuff(3);
  RemoveBuff(0x10);
  RemoveBuff(MUTANT_BUFF);
  MutantBuff* b = new MutantBuff(a, c);
  b->vt = vtable();
  AddBuff((Buff*)b);
  a->mutant = true;
}
