#pragma once
// reward: gs experience and level tables (PlayerTemplate) and the monster
// drop generation (itemdataman, ItemManager) called in the gs image, so a kill
// gives what it gives in gs. Needs the gs item system (items.h).
#include <cstdint>
#include <map>
#include <string>
#include <vector>
#include "items.h"

// PlayerTemplate and the item tables are loaded (items_init ran with data).
bool reward_ready();

int64_t rw_lvlup_exp(int level);        // PlayerTemplate::GetLvlupExp
int64_t rw_lvlup_skill_exp(int level);  // PlayerTemplate::GetLvlupSkillExp
int rw_max_open_level();                // PlayerTemplate::GetMaxOpenLevel
int rw_level_limit();                   // g_config.level_limit (0: none)
float rw_exp_punishment(int levelDiff); // PlayerTemplate::GetExpPunishment(player - monster)
float rw_task_exp_factor(int level);    // PlayerTemplate::GetTaskExpFactor
float rw_team_exp_adjust(int n);        // PlayerTemplate::GetTeamExpAdjust(members), 0..5

// gs.conf [World_*] (read once at start): team_share_distance (0 or none: 60)
// and type 1 = World::IsUniqueWorld (the open maps).
void rw_load_worlds(const std::string& gsConf);
float rw_team_share_distance(int worldTid);
bool rw_unique_world(int worldTid);
// Fights between players: pk 0 the PK value grows, 1 no fights, 2 no
// punishment; force: the mode everybody has there (force_attack), 0 = own.
struct WorldPK { int pk = 0; int force = 0; bool arena = false; };
WorldPK rw_world_pk(int worldTid);

struct DropItem {
  int quality = 0;  // ItemManager::GenerateItem quality (pick-up delay)
  int delay = 1;    // seconds before the owner picks it up (GetPickUpDelaySec, at least 1)
  ItemRec item;     // as it goes into a bag (location = PlayerImpl::GetLocation)
};
struct Drop {
  std::vector<int64_t> money;  // one money matter each
  int moneyDelay = 1;          // g_config.money_drop_show_time, at least 1
  std::vector<DropItem> items;
};

// gogs bosstune.go, not in gs: what a monster gives when it dies.
struct BossReward {
  struct Item { int tid = 0, count = 1; float chance = 100; bool bind = false; };
  int who = 0;          // 0 each player with minDamage percent of its full HP, 1 each member of the best team, 2 one of them for each item
  float minDamage = 1;
  bool ownDrop = true;  // the drop tables of the monster too
  float exp = 0;        // percent of the exp from the level of the player to the next one
  uint32_t money = 0;
  std::vector<Item> items;
};
// One of its items, by its chance, in as many piles as it takes.
void rw_boss_item(const BossReward::Item& it, Drop& out);
void rw_boss_money(uint32_t money, Drop& out);

// DropMananger::GenerateRewardForPlayer for one player (no team, no league,
// no fatigue or anti-wallow, not an instance): PlayerItemMatter (monster drop
// tables, then ItemMatterFromConfig) and PlayerMoneyMatter.
// bonus: the ratio on top for who hunts on the map of his own guild.
void rw_drop(int monsterTid, int ownerLevel, int ownerProf, int difficulty, bool teamInst, float bonus, Drop& out);

// The entries of drop tables (GenItemFromDroptable), as PlayerItemMatter does
// for the monster of an oracle maze instance; got: {item, count} of each.
void rw_table_drop(const std::vector<unsigned>& tables, int ownerProf, int difficulty, Drop& out,
                   std::vector<std::pair<int, int>>& got);

// DropMananger::GenerateRewardForTeam for the members in reach
// (Team::CollectDispatchList): the drop of each member that gets one.
struct TeamMember { int64_t id; int level, prof; float bonus = 0; };
void rw_team_drop(int monsterTid, int npcLevel, bool unique, int difficulty, bool teamInst,
                  const std::vector<TeamMember>& members,
                  std::map<int64_t, Drop>& out);

// MineMatterImpl::PlayerGatherMine: the items of a mine's drop tables.
void rw_mine_drop(const unsigned* tables, int n, const std::vector<std::pair<int, int>>& extra, Drop& out);

// ItemManager::GenerateItem for a quest reward: count clamped to the pile
// size, bind sets the bound flag, expire (unix time, 0: none) as given.
bool rw_gen_item(int tid, int count, bool bind, int expire, ItemRec& out);

// The items of a system mail (PlayerImpl::DeliverMail); false: no such mail.
bool rw_mail_items(unsigned mail, std::vector<ItemRec>& out);

// A stored item with proc 0x20000000 made for real (MakeItemEntry, NeedInit).
bool rw_init_item(const ItemRec& in, ItemRec& out);
