> [Українська версія](ROADMAP.uk.md)

# SAM Server v2 — Server Systems Progress & Open Tasks

Status overview of the full Go rewrite (`net_v2/`, `sdk_v2/`, `gogs/`, `gogs_server/`) replacing legacy C++ services for *Sword and Magic*.

---

## 1. Server Systems Progress

### Stack Overview

| Component | Module | Progress | % | Status | Notes |
|---|---|---|---|---|---|
| **Network Stack (`db`, `query`, `ctrl`, `gate`)** | `net_v2/` | `██████████` | ~95% | Production-ready / Testing | Full SQLite DB, auction `query`, multi-gate, `ctrl` + `centralcs` cross-server, web admin & IWEB |
| **SDK Services (`billing`, `logd`, `hestia`)** | `sdk_v2/` | `██████████` | ~98% | Done / Testing | Drop-in Go replacements with web status UI, `funcswitch.xml`, and site event push |
| **Go Game Line (`gogs` + `skillhost`)** | `gogs/` | `█████░░░░░` | ~45% | Active Development | Multi-player world, models/gear, NPCs/monsters, `libskill.so` combat, AI, drops, mounts |
| **Release Packaging & Control** | `gogs_server/` | `█████████░` | ~90% | Done | Multi-line (`server1` + `cross` + `SDK`) layout, `servman.sh`, `build_release.ps1` |

---

### `net_v2` Subsystem Breakdown

| Subsystem | Progress | % | Status | Reference |
|---|---|---|---|---|
| **DB (`handler/` + SQLite + `wdb2sqlite`)** | `██████████` | ~98% | Done | Full role/bag/task/league/home/spread/tower RPCs + legacy WDB import |
| **Query (`query/`)** | `██████████` | ~95% | Done | Auction filtering by level/quality/class via `data_base.bytes` |
| **Gate (`gate/`)** | `██████████` | ~98% | Done | Multi-line routing, version checks, `gslog` command journal |
| **Ctrl Core & Routing (`ctrl/`)** | `██████████` | ~96% | Done | World/line switch, teams, friends/enemies, mail, auctions, chat, rankings, marriage |
| **Ctrl Cross-Server (`centralcs`)** | `█████████░` | ~92% | Testing | 3v3 Arena, Battleground, Chaos War, Camp War (party flow & auto-accept polish ongoing) |
| **Ctrl Game Managers (`ctrl/`)** | `█████████░` | ~94% | Done | Tower, Flowers, Spread, Blood, Homes (auction/decor/gifts/mines), Camp Rewards |
| **Web Admin Panel & IWEB (`admin/`, `iweb/`)** | `██████████` | ~95% | Done | Online control, announcements, bans, top-ups, WDB import, XML/TCP IWEB |

---

### `gogs` + `skillhost` Subsystem Breakdown

| Gameplay System | Progress | % | Status | Where |
|---|---|---|---|---|
| **Core, AOI, Line Switch & World Transport** | `█████████░` | ~90% | Done | `server.go`, `world.go`, `changeline.go`, `transport.go` |
| **Player Models, Gear Visuals & Query** | `█████████░` | ~90% | Done | `appear.go` (`skinId`, `equipCRC`, wings/guild/title/marriage, cmd 30 & 279) |
| **NPC & Monster Spawning + Heightmap** | `████████░░` | ~75% | Done | `npc.go` (type 1 & 2 spawners, terrain snap; missing monster packs & timed/boss controllers) |
| **NPC & Monster Wandering** | `████████░░` | ~80% | Done | `npc_move.go` (`patroll_mode` cruise; missing `bezier.bytes` paths) |
| **Combat & Skill Execution (`skillhost`)** | `████████░░` | ~75% | Working | `combat.go`, `skillhost/` (`libskill.so` casts, HP/MP regen, death/resurrect) |
| **Monster AI, Aggro & Lua Policies** | `███████░░░` | ~65% | Working | `npc_ai.go`, `npc_policy.go`, `npc_luatab.go` (melee, aggro, help, Lua triggers) |
| **Inventory & Equipment Swap + Stats** | `███████░░░` | ~65% | Working | `inventory.go`, `equip.go`, `skillhost/items.cpp` (bags, sort/split, GS equip stats) |
| **EXP, Level-Up & Monster Drops** | `████████░░` | ~75% | Working | `reward.go`, `skillhost/reward.cpp` (damage-split EXP, drop tables, auto-pickup) |
| **Mounts & Speed** | `███████░░░` | ~65% | Working | `mount.go`, `mount_speed.go` (mount/dismount, switch mount, stage speed) |
| **Buffs & Debuffs (`AddBuff`)** | `█░░░░░░░░░` | ~10% | Open | `skillhost` `AddBuff` stub only — needs full buff state & client sync |
| **Using Items, Buying & Selling (NPC Shops)** | `░░░░░░░░░░` | 0% | Open | Consumables, gift bags, NPC service dialogs, buy/sell/buyback |
| **Quests & `libtask`** | `░░░░░░░░░░` | 0% | Open | `tasks.bytes` execution, accept/complete/reward loops |
| **Party & PvP Mechanics on `gogs`** | `█░░░░░░░░░` | ~10% | Open | Party team flags (`infoState`), shared EXP/drops, PK/duels/team filter |
| **Dynamic Instances & Dungeons on `gogs`** | `░░░░░░░░░░` | 0% | Open | Instance lifecycle for party dungeons, Tower, Blood, Arena |
| **Character Progression Systems** | `░░░░░░░░░░` | 0% | Open | Enhance, gems, wings, servants, horcrux, titles, suites, home integration |
| **Full Role State Save on Logout** | `████░░░░░░` | ~40% | Partial | Position, bags, mounts, level/EXP save (`putRole`); HP/MP, skills, buffs not yet saved |

---

## 2. Open Tasks for Contributors

### Good First Tasks

- [ ] **Party flags in `gogs` player `infoState` (`gogs/internal/gogs/appear.go`):** Expose team state bits `0x10000` (member) / `0x20000` (leader) synced from `ctrl` team notifications so teammates see party icons overhead.
- [ ] **`mount_info` response for switch mount (`gogs/internal/gogs/mount.go`):** Send S2C `mount_info` when handling `player_mount` `oper == 2` plus world/combat/forbid_mount checks.
- [ ] **NPC basic greeting / talk (`gogs/internal/gogs/npc.go`):** Handle NPC hello/talk commands and read `TALK_PROC` dialogs from `data_base.bytes`.
- [ ] **Party dungeon auto-accept check (`net_v2/internal/ctrl/`):** Investigate why a party member with auto-accept enabled in client settings still had to manually confirm dungeon entry during cross-server party testing.
- [ ] **Minor `CommonCommand` / debug command gaps (`net_v2/internal/ctrl/`):** See [CTRL_CC_GAPS.en.md](net_v2/docs/CTRL_CC_GAPS.en.md) for unsupported `debug` tid opcodes and `home` / `camp` debug helpers.

### `gogs` Core Gameplay (Medium / Large)

- [ ] **Buff system (`skillhost` + `gogs/internal/gogs/`):** Implement `ObjectInterface::AddBuff` / `RemoveBuff`, timed ticks, stat modifiers, and client `object_buff` / state packets.
- [ ] **Item use, NPC shops & economy (`gogs/internal/gogs/`):** Consumables (`SKILLMATTER_ESSENCE`, potions, teleports), `GIFT_BAG_ESSENCE` / `NeedInit` item generation, NPC buy/sell/buyback, item expiry timers.
- [ ] **Party sharing & PvP rules (`gogs/internal/gogs/` + `skillhost/`):** Replace solo-only target filter in `skillhost` with GS faction/PK/duel/team rules, shared party EXP/drop ownership, and `self_get_ext_property` suite testing.
- [ ] **Role combat save (`gogs/internal/gogs/server.go`):** Save current HP/MP (`RoleDetail.Hp`, `Mp`), cooldowns, learned skills (`SkillData`), and active buffs back to `PutRole`.
- [ ] **Monster AI, scripts & world bosses (`gogs/internal/gogs/npc.go`, `npc_ai.go`):**
  - Type 0 monster packs (`MONSTER_NPC_PACK_CONFIG`), timed controllers, world bosses.
  - `bezier.bytes` patrol routes for waypoint NPCs (~20 spawners per map).
  - Negative `common_strategy` Lua scripts (`config/aiscript/`), monster summoning & dialogue actions in `npc_policy.go`, `aggro_half_decay`, evade invulnerability.
- [ ] **Quests & `libtask` (`gogs/`):** Parse/run `tasks.bytes` (or host `libtask` via `skillhost`) for NPC quest accept/progress/turn-in and kill/collect triggers.
- [ ] **Dynamic instances (`gogs/`):** Handle `InstanceCreate` / `InstanceClose` from `ctrl` so `gogs` can run dungeons, Tower, Blood, and cross-server battle maps.
- [ ] **Progression systems (`gogs/`):** Gear enhancement & gem socketing, wings upgrade/quench, servants, horcrux, mounts upgrade, and talent branches/runes (`SkillData` / `SKILL_RUNE_CONFIG`).

### `net_v2` & `sdk_v2` Polish

- [ ] **Offline robot & server load refinements (`net_v2/`):** Send real role `activity` from `gogs` in `SyncRoleData` so same-IP auto trade-ban triggers accurately.
- [ ] **DB write concurrency & error diagnostics (`net_v2/internal/handler/`):** Continue auditing edge cases reported from live tests (e.g. `iweb` attachment verification payloads and forced disconnect/re-login channel switching).
- [ ] **Admin panel enhancements (`net_v2/internal/admin/`):** Live server telemetry graphs, smoother multi-cluster management.

---

## 3. How to Build, Test & Contribute

```powershell
# Run Go tests in any module (net_v2, sdk_v2, gogs)
cd gogs
go test -count=1 ./...
```

- Protocol definitions live in [net_v2/internal/gsproto/gs_spec.json](net_v2/internal/gsproto/gs_spec.json).
- Game data schema lives in [net_v2/internal/gamedata/schema.json](net_v2/internal/gamedata/schema.json).
- Open a Pull Request or Issue on GitHub — PRs with unit tests matching `gs_spec.json` and client behavior are especially welcome!
