// learn: learning skills (learn.h). gs PlayerImpl::PlayerLearnSkill (0x48a7ae)
// and PlayerImpl::BatchLearnSkill (0x47b3a6), TaskInterface::DeliverSkill
// (0x8f5624). The checks and the level change are libskill's own
// (SkillInterface::Learn: SkillStub::CanLearn + DoLearnCost); here are the
// player functions it calls for the cost, and what gs does around the call.
#include "learn.h"

#include <algorithm>
#include <map>

#include "gsimage.h"
#include "items.h"
#include "tasks.h"
#include "wrapper.h"

namespace {
// The request being run: the money and the items gogs sent, what was taken.
struct Cost {
  ActiveImpl* a = nullptr;
  int64_t money = 0;
  std::map<uint32_t, uint32_t> have;
  int64_t spent = 0;
  std::vector<std::pair<uint32_t, uint32_t>> taken;
};
Cost* g_cost = nullptr;

Cost* costOf(ActiveImpl* a) { return g_cost && g_cost->a == a ? g_cost : nullptr; }

// gs PlayerTemplate functions (from the gs image, its PlayerTemplate loaded by items_init)
template <class F> F gsfn(const char* n) { return items_pt_loaded() ? (F)gsimage_sym(n) : nullptr; }

const int kLearnFailed = 0x38;  // error_message / learn_skill ret when Learn refuses
}  // namespace

// gs ObjectInterface::GetMoney: PlayerImpl::GetMoneyAmount
int64_t ObjectInterface::GetMoney() {
  Cost* c = costOf(_imp);
  return c ? c->money : 0;
}
// gs ObjectInterface::DecMoney: PlayerImpl::DecMoneyAmount (spend_money to the client)
void ObjectInterface::DecMoney(long amount, int reason, long arg) {
  Cost* c = costOf(_imp);
  if (!c || amount <= 0) return;
  amount = std::min<int64_t>(amount, c->money);
  c->money -= amount;
  c->spent += amount;
}
// gs ObjectInterface::CheckItemAtBackpack: PlayerImpl::GetLocation(tid) + CheckItem
bool ObjectInterface::CheckItemAtBackpack(int tid, int count) {
  Cost* c = costOf(_imp);
  if (!c || tid <= 0) return false;
  auto it = c->have.find((uint32_t)tid);
  return it != c->have.end() && (int64_t)it->second >= count;
}
// gs ObjectInterface::TakeOutItem: PlayerImpl::TakeOutItem(location, tid,
// count, change_reason 0x4b) (player_drop_item type 1 to the client)
int ObjectInterface::TakeOutItem(int tid, int count) {
  Cost* c = costOf(_imp);
  if (!c) return -1;
  if (tid <= 0 || count <= 0) return 0;
  uint32_t& n = c->have[(uint32_t)tid];
  uint32_t k = std::min<uint32_t>(n, (uint32_t)count);
  n -= k;
  if (k) c->taken.push_back({(uint32_t)tid, k});
  return 0;
}

void learn_mark_saved(ActiveImpl* a) {
  base_wrapper w;
  a->skill.Save(w);
  a->skillSaved.assign((unsigned char*)w.data(), (unsigned char*)w.data() + w.size());
}

void learn_send_save(ActiveImpl* a) {
  base_wrapper w;
  a->skill.Save(w);
  std::vector<unsigned char> b((unsigned char*)w.data(), (unsigned char*)w.data() + w.size());
  if (b == a->skillSaved) return;
  a->skillSaved = b;
  Out o;
  o.i64(a->id.id).u32((uint32_t)b.size()).raw(b.data(), b.size());
  sendFrame(0x96, o);
}

// PlayerImpl::RefreshEquipment after a new skill (the skill addons of the
// equipment reach it), then the property update gs runs.
static void afterLearn(ActiveImpl* a) {
  if (a->eq) items_refresh(a->eq, a->prop);
  updateProps(a);
  a->propsDirty = true;
}

void learn_run(const LearnReq& r) {
  ActiveImpl* a = findID(r.role);
  if (!a || a->npc) return;
  Cost cost;
  cost.a = a;
  cost.money = r.money;
  for (auto& it : r.items) cost.have[it.first] += it.second;
  struct Res { int8_t ret; uint16_t skill; uint8_t level; };
  std::vector<Res> res;
  std::vector<std::pair<unsigned, unsigned>> learned;  // OnTaskLearnSkill
  int err = 0;
  g_cost = &cost;
  if (r.kind == 0) {
    // PlayerLearnSkill(id, op, flag, false): blood rune skills first
    auto isBlood = gsfn<bool (*)(unsigned short)>("_ZN14PlayerTemplate21IsExistBloodRuneSkillEt");
    auto otherBlood = gsfn<unsigned short (*)(unsigned char, unsigned short)>("_ZN14PlayerTemplate22GetOtherBloodRuneSkillEht");
    if (isBlood && isBlood(r.skill)) {
      // gs: no paired skill -> error_message 0x38; else PlayerBloodSkill
      // (the role's blood skills) decides, which this line does not have
      unsigned short other = otherBlood ? otherBlood(a->prof(), r.skill) : 0;
      if (other) LOGI("skillhost: %lld blood rune skill %u (pair %u): not on this line\n", (long long)r.role, r.skill, other);
      err = kLearnFailed;
    } else {
      int ret;
      {
        ObjectInterface oi(a);
        ret = a->skill.Learn(r.skill, oi, r.op != 1, r.flag);
      }
      LOGV("skillhost: %lld learn skill %u op %u flag %u -> %d\n", (long long)r.role, r.skill, r.op, r.flag, ret);
      if (ret > 0) {
        res.push_back({0, r.skill, (uint8_t)ret});
        if (r.op == 1) {
          auto isRune = gsfn<bool (*)(unsigned char, unsigned char, unsigned short, unsigned char&, unsigned char&)>(
              "_ZN14PlayerTemplate11IsRuneSkillEhhtRhS0_");
          unsigned char x = 0, y = 0;
          ObjectInterface oi(a);
          if (isRune && isRune(a->prof(), oi.GetBranch(), r.skill, x, y))
            LOGI("skillhost: %lld rune skill %u (rune %u %u) not activated: not on this line\n", (long long)r.role, r.skill, x, y);
        }
        afterLearn(a);
        learned.push_back({r.skill, (unsigned)ret});
      } else {
        err = kLearnFailed;
        res.push_back({kLearnFailed, r.skill, 0});
      }
    }
  } else {
    // BatchLearnSkill: the 5 skills of the profession and branch in turn, one
    // level each, until all are at the player level or one cannot be learned
    auto skillSet = gsfn<const int* (*)(unsigned char, unsigned char)>("_ZN14PlayerTemplate15GetProfSkillSetEhh");
    if (!skillSet) {
      LOGI("skillhost: %lld batch learn: no PlayerTemplate\n", (long long)r.role);
    } else {
      ObjectInterface boi(a);
      const unsigned char* set = (const unsigned char*)skillSet(a->prof(), (unsigned char)boi.GetBranch());
      uint16_t sk[5];
      sk[0] = (uint16_t)*(const int*)set;
      for (int i = 0; i < 4; i++) sk[i + 1] = (uint16_t)*(const int*)(set + i * 0x78 + 0xc);
      unsigned mask = 0;
      for (int i = 0, guard = 0; guard < 100000; i = (i + 1) % 5, guard++) {
        if (a->skill.GetSkillLevel(sk[i]) < a->level()) {
          int ret;
          {
            ObjectInterface oi(a);
            ret = a->skill.Learn(sk[i], oi, true, 0);
          }
          if (ret <= 0) {
            LOGV("skillhost: %lld batch learn skill %u level %d -> %d\n", (long long)r.role, sk[i], a->skill.GetSkillLevel(sk[i]), ret);
            res.push_back({kLearnFailed, sk[i], 0});
            break;
          }
          learned.push_back({sk[i], (unsigned)ret});
        } else {
          mask |= 1u << i;
        }
        if (mask == 0x1f) {
          res.push_back({kLearnFailed, sk[i], 0});
          break;
        }
      }
      for (int i = 0; i < 5; i++) res.push_back({0, sk[i], (uint8_t)a->skill.GetSkillLevel(sk[i])});
      LOGV("skillhost: %lld batch learn %u %u %u %u %u: %zu levels\n", (long long)r.role, sk[0], sk[1], sk[2], sk[3], sk[4], learned.size());
      afterLearn(a);
    }
  }
  g_cost = nullptr;
  Out o;
  o.i64(r.role).i64(cost.spent).u16((uint16_t)cost.taken.size());
  for (auto& t : cost.taken) o.u32(t.first).u32(t.second);
  o.i32(err).u16((uint16_t)res.size());
  for (auto& x : res) o.u8((uint8_t)x.ret).u16(x.skill).u8(x.level);
  sendFrame(0x95, o);
  learn_send_save(a);
  for (auto& l : learned) tasks_learn_skill(r.role, l.first, l.second);
}

void learn_deliver(int64_t role, unsigned skill) {
  ActiveImpl* a = findID(role);
  if (!a || a->npc || skill > 0xffff) return;
  int ret;
  {
    ObjectInterface oi(a);
    ret = a->skill.AddSkill((uint16_t)skill, oi, 1, (SKILL_MASK)0);
  }
  LOGV("skillhost: %lld quest skill %u -> %d\n", (long long)role, skill, ret);
  if (ret != 0) return;
  Out p;
  p.u16(41).u8(0).u16((uint16_t)skill).u8(1).u8(0);  // PlayerDispatcher::learn_skill(0, id, 1, 0)
  sendS2C(S2C_SELF, a->id, p);
  afterLearn(a);
  learn_send_save(a);
}
