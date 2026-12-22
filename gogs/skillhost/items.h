#pragma once
// items: the gs item system (itemdataman, addons, ItemManager, item bodies)
// running from the gs image, so that equipment gives a player exactly the
// properties it gives in gs (EquipItem::OnActivate on a gs ActiveImpl).
#include <cstdint>
#include <string>
#include <vector>

// One item as GDB::itemdata keeps it (and as gogs stores it in RoleBag).
struct ItemRec {
  uint32_t tid = 0;  // 0: empty slot
  int32_t location = 0, index = 0, count = 0, mall = 0, max = 0;
  int64_t guid = 0;
  int32_t proc = 0, expire = 0, clientSize = 0;
  std::vector<unsigned char> data;
};

struct EquipCtx;

// Runs the gs global constructors and loads data_base.bytes, the addons, the
// item bodies, the activity tables and PlayerTemplate from gsDir (the folder
// of gs, with gs.conf and config/). false: equipment gives no properties.
bool items_init(const std::string& gsDir);
bool items_ready();

// Per player: a gs ActiveImpl (gender from the role) with the equipment
// inventory (location 3, 10 slots). prop is the player's 4832-byte active_prop:
// it is copied in before and out after every change, as gs works on its own.
// owner: our ActiveImpl, which the skill addons of the equipment act on.
EquipCtx* items_new(bool female, void* owner);
void items_free(EquipCtx* c);
// host.cpp: a skill addon of the equipment on the player (owner): op 0
// Upgrade, 1 Degrade (1 level), 2 InsertSkill (level 1, addon mask), 3
// RemoveSkill; skip: ObjectInterface skip flag (addon_param).
void host_equip_skill(void* owner, int op, int skill, bool skip);
// tasks.cpp: jmp from the entry of a gs function to fn
bool gs_hook(uintptr_t fn, void* target);
// Loads the equipment and activates what the player can wear (enter world).
void items_load(EquipCtx* c, unsigned char* prop, const std::vector<ItemRec>& equipment);
// PlayerImpl::RefreshEquipment (after a skill is learned: its addons reach it).
// The equipment changed (reinforced, new gems ...): the old one is deactivated first.
void items_reload(EquipCtx* c, unsigned char* prop, const std::vector<ItemRec>& equipment);
void items_refresh(EquipCtx* c, unsigned char* prop);

struct EquipResult {
  int ret = 0;            // 0 done, else the gs error message (0x29)
  bool bound = false;     // the new item was bound on equip
  ItemRec equipped;       // now in the equipment slot
  ItemRec unequipped;     // now in the equip backpack slot (tid 0: empty)
};
// PlayerImpl::CmdEquipItem after its slot checks: DoEquipItem (requirements,
// CheckCandDoEquipTransfer, TransferEnhanceAndGem, swap, RefreshEquipment) and
// bind on equip. bagItem is the equip backpack item at invIdx.
EquipResult items_equip(EquipCtx* c, unsigned char* prop, const ItemRec& bagItem, int invIdx, int eqIdx);

// PlayerImpl::CalcEquipmentInfo: equipment crc (player_info equipCRC) and data.
uint16_t items_equip_crc(EquipCtx* c, std::vector<unsigned char>* data);

// For reward.cpp: the loaded gs data (nullptr without the item system), and
// whether PlayerTemplate (level, exp and drop tables) loaded.
void* items_dataman();
bool items_pt_loaded();
// A gs ItemData (ItemManager::GenerateItem) as gs puts it into a bag:
// MakeItemEntry(Item&, ItemData const&) then ConvertToDBItem.
ItemRec items_from_data(const void* itemData, int index);
