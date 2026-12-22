> [Українська версія](ROADMAP.uk.md)

# SAM Server v2 — Server Systems Progress & Open Tasks

Status overview of the full Go rewrite (`net_v2/`, `sdk_v2/`, `gogs/`, `gogs_server/`) replacing legacy C++ services for *Sword and Magic*.

*Last updated: 2026-12-22*

---

## 1. Server Systems Progress

### Stack Overview

| Component | Module | Progress | % | Status | Notes |
|---|---|---|---|---|---|
| **Network Stack (`db`, `query`, `ctrl`, `gate`)** | `net_v2/` | `██████████` | ~97% | Production-ready / Testing | Full SQLite DB, auction `query`, multi-gate, `ctrl` + `centralcs` cross-server, player mail & auction fixes, web admin, IWEB, `gsbot` & `e2etest` |
| **SDK Services (`billing`, `logd`, `hestia`)** | `sdk_v2/` | `██████████` | ~98% | Done / Testing | Drop-in Go replacements with web status UI, `funcswitch.xml`, and site event push |
| **Go Game Line (`gogs` + `skillhost`)** | `gogs/` | `████████░░` | ~75% | Active Development | Models/summons, NPCs/monsters/navmesh, `libskill.so` combat & buffs, `libtask.so` quests/mines/zones, teams (1–3), dungeons & Oracle Maze, crystals/VIP/shops, mail & auction |
| **Release, Control & Testing** | `gogs_server/` | `██████████` | ~95% | Done | Multi-line (`server1` + `cross` + `SDK`) layout, `servman.sh` (`check` / `test`), live `e2etest`, `build_release.ps1` |

---

### `net_v2` Subsystem Breakdown

| Subsystem | Progress | % | Status | Reference |
|---|---|---|---|---|
| **DB (`handler/` + SQLite + `wdb2sqlite`)** | `██████████` | ~99% | Done | Full role/bag/task/league/home/spread/tower RPCs, player-to-player item mail & auction transaction fixes, legacy WDB import |
| **Query (`query/`)** | `██████████` | ~95% | Done | Auction filtering by level/quality/class via `data_base.bytes` |
| **Gate (`gate/`)** | `██████████` | ~98% | Done | Multi-line routing, version checks, `gslog` command journal |
| **Ctrl Core & Routing (`ctrl/`)** | `██████████` | ~97% | Done | World/line switch, `default_login_lines`, instance reconnect, teams, friends/enemies, mail & auction fixes, chat, rankings, marriage |
| **Ctrl Cross-Server (`centralcs`)** | `█████████░` | ~92% | Testing | 3v3 Arena, Battleground, Chaos War, Camp War (party flow & auto-accept polish ongoing) |
| **Ctrl Game Managers (`ctrl/`)** | `██████████` | ~95% | Done | Tower, Flowers, Spread, Blood, Homes (auction/decor/gifts/mines/top), Camp Rewards |
| **Web Admin, IWEB & Live Testing Tools** | `██████████` | ~97% | Done | `admin/`, `iweb/`, `gsbot/`, `cmd/e2etest/` (online control, announcements, bans, top-ups, WDB import, live smoke & e2e tests) |

---

### `gogs` + `skillhost` Subsystem Breakdown

| Gameplay System | Progress | % | Status | Where |
|---|---|---|---|---|
| **Core, Entry, AOI, Line Switch & World Transport** | `██████████` | ~95% | Done | `server.go`, `entry.go`, `world.go`, `changeline.go`, `transport.go` |
| **Player Models, Gear, Transformations & Summons** | `██████████` | ~95% | Done | `appear.go`, `shape.go`, `summon.go` (`skinId`, `equipCRC`, mutant/transform, `CreateMinors`, `SubObject` lifecycle) |
| **NPC & Monster Spawning + Heightmap / NavMesh** | `████████░░` | ~80% | Working | `npc.go`, `world_terrain.cpp` (spawners 1 & 2, heightmap, detour navmesh & ground trace; missing monster packs & boss controllers) |
| **NPC & Monster Wandering** | `████████░░` | ~80% | Working | `npc_move.go` (`patroll_mode` cruise; missing `bezier.bytes` paths) |
| **Combat, Skill Execution, Learning & Sneak/Float** | `█████████░` | ~90% | Done | `combat.go`, `learn.go`, `sneak.go`, `skillhost/` (`libskill.so` casts, skill learning, invisibility/float, stop_charge, death/resurrect) |
| **Buffs & Debuffs (`BuffMan` / seals)** | `█████████░` | ~85% | Done | `buff.go`, `skillhost/buffs.cpp` (timed buffs/seals, saved on logout, quest & instance buffs) |
| **Monster AI, Aggro & Lua Policies** | `███████░░░` | ~65% | Working | `npc_ai.go`, `npc_policy.go`, `npc_luatab.go` (melee, aggro, help, Lua triggers) |
| **Inventory, Equipment Swap, Item Use & Stats** | `████████░░` | ~75% | Working | `inventory.go`, `equip.go`, `skillhost/items.cpp` (bags, slot unlock, `use_item` task dice, `NeedInit` generation; missing general consumables/NPC shops) |
| **EXP, Level-Up & Monster Drops** | `█████████░` | ~85% | Done | `reward.go`, `skillhost/reward.cpp` (solo & team EXP/drops, auto-pickup, rare uncollected drop mail 5107) |
| **Quests (`libtask.so`), NPC Dialogs, Mines & Zones** | `█████████░` | ~90% | Done | `task.go`, `npc_service.go`, `skillhost/tasks.cpp` (stages 1–4, team quests, quest buffs & mails, mines, world zones) |
| **Crystals, VIP, NPC Exchange & Shops** | `█████████░` | ~85% | Done | `cash.go`, `shop.go` (`player_exchange`, `fast_shopping`, random stores, midas, bag slots, instance reset, VIP level, `logd` economy logs) |
| **Mail & Auction on the Line** | `█████████░` | ~90% | Done | `mail.go`, `auction.go` (`mail_op` 58, `auction_op` 60, `VDataEndSync`, `syncHold`) |
| **Party (Teams) & PvP Mechanics** | `███████░░░` | ~70% | Working | `team.go`, `instance_team.go` (stages 1–3 done: flags, shared EXP/drops/kills, team quests/instances; PvP/PK/duels still open) |
| **Dynamic Instances, Dungeons & Oracle Maze** | `████████░░` | ~75% | Working | `instance.go`, `instance_grade.go`, `instance_time.go`, `maze.go` (dungeons, grades/rewards, open times, difficulty scaling, reconnect, Oracle Maze; Tower/Blood/Arena/Home still open) |
| **Mounts & Speed** | `███████░░░` | ~65% | Working | `mount.go`, `mount_speed.go` (mount/dismount, switch mount, stage speed) |
| **Role State Save on Logout** | `█████████░` | ~85% | Done | `server.go` (position, bags/slots, mounts, level/EXP, skills, buffs, stores/midas/limits, cash; HP/MP & cooldowns still open) |
| **Character Progression Systems** | `█░░░░░░░░░` | ~5% | Open | Enhance, gems, wings, servants, horcrux, titles, suites, home integration |

---

## 2. Open Tasks for Contributors

### Good First Tasks

- [ ] **`mount_info` response for switch mount (`gogs/internal/gogs/mount.go`):** Send S2C `mount_info` when handling `player_mount` `oper == 2` plus world/combat/forbid_mount checks.
- [ ] **Party dungeon auto-accept check (`net_v2/internal/ctrl/`):** Investigate why a party member with auto-accept enabled in client settings still had to manually confirm dungeon entry during cross-server party testing.
- [ ] **Expand live `e2etest` scenarios (`net_v2/cmd/e2etest/`):** Add automated checks for combat/skills/XP, quests, instance enter/leave/reconnect, and full auction open→buy→mail→claim flow.
- [ ] **Minor `CommonCommand` / debug command gaps (`net_v2/internal/ctrl/`):** See [CTRL_CC_GAPS.en.md](net_v2/docs/CTRL_CC_GAPS.en.md) for unsupported `debug` tid opcodes and `home` / `camp` debug helpers.

### `gogs` Core Gameplay (Medium / Large)

- [ ] **General consumables, gifts & NPC buy/sell (`gogs/internal/gogs/`):** Non-quest consumables (`SKILLMATTER_ESSENCE`, potions, teleports), `GIFT_BAG_ESSENCE` unboxing, NPC buy/sell/buyback, item expiry timers.
- [ ] **Remaining shop/VIP actions (`gogs/internal/gogs/shop.go`):** VIP titles & gifts, stamina purchase (cmd 48), PK reset (cmd 128), instant quest complete (cmd 345).
- [ ] **PvP, PK & duels (`gogs/internal/gogs/` + `skillhost/`):** Replace solo/monster target filter in `skillhost` with full GS faction/PK/duel/team rules and test equipment suite bonuses (`self_get_ext_property`).
- [ ] **Remaining role save state (`gogs/internal/gogs/server.go`):** Persist current HP/MP (`RoleDetail.Hp`, `Mp`) and active skill cooldowns in `PutRole`.
- [ ] **Remaining mail & economy rules (`gogs/internal/gogs/mail.go`, `net_v2/`):** Boss damage-rank award mails (`DispatchDamageAward`), expired mount/wing mails, auction trade/daily limits (`GetLimitSwitch`), player mail word filter / 20-char non-friend limit / 30-day inactive reject.
- [ ] **Monster AI, scripts & world bosses (`gogs/internal/gogs/npc.go`, `npc_ai.go`):**
  - Type 0 monster packs (`MONSTER_NPC_PACK_CONFIG`), timed controllers, world bosses.
  - `bezier.bytes` patrol routes for waypoint NPCs (~20 spawners per map).
  - Negative `common_strategy` Lua scripts (`config/aiscript/`), monster summoning & dialogue actions in `npc_policy.go`, `aggro_half_decay`, evade invulnerability.
- [ ] **Remaining instance types on `gogs` (`gogs/`):** Tower, Blood, Home, and cross-server Arena/Battleground/Camp maps.
- [ ] **Progression systems (`gogs/`):** Gear enhancement & gem socketing, wings upgrade/quench, servants, horcrux, mounts upgrade, and talent branches/runes (`SKILL_RUNE_CONFIG`).

### `net_v2` & `sdk_v2` Polish

- [ ] **Offline robot & server load refinements (`net_v2/`):** Send real role `activity` from `gogs` in `SyncRoleData` so same-IP auto trade-ban triggers accurately.
- [ ] **Admin panel enhancements (`net_v2/internal/admin/`):** Live server telemetry graphs, smoother multi-cluster management.

---

## 3. How to Build, Test & Contribute

```powershell
# Run Go tests in any module (net_v2, sdk_v2, gogs)
cd gogs
go test -count=1 ./...
```

On a deployed Linux server (`gogs_server/`):

```bash
./servman.sh check   # processes, ports, recent logs + live smoke e2e test
./servman.sh test    # full live e2e suite (e2etest -mode full)
```

- Protocol definitions live in [net_v2/internal/gsproto/gs_spec.json](net_v2/internal/gsproto/gs_spec.json).
- Game data schema lives in [net_v2/internal/gamedata/schema.json](net_v2/internal/gamedata/schema.json).
- Open a Pull Request or Issue on GitHub — PRs with unit tests matching `gs_spec.json` and client behavior are especially welcome!
