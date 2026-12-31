> [Українська версія](ROADMAP.uk.md)

# SAM Server v2 — Server Systems Progress & Open Tasks

Status overview of the full Go rewrite (`net_v2/`, `sdk_v2/`, `gogs/`, `gogs_server/`) replacing legacy C++ services for *Sword and Magic*.

*Last updated: 2026-12-31*

---

## 1. Server Systems Progress

### Stack Overview

| Component | Module | Progress | % | Status | Notes |
|---|---|---|---|---|---|
| **Network Stack (`db`, `query`, `ctrl`, `gate`)** | `net_v2/` | `██████████` | ~99% | Production | Full SQLite DB, auction `query`, multi-gate, `ctrl` + `centralcs` cross-server, couple/home/blood/arena/chaos/platform-home/top-schedule managers, cross-server return/identity/`flag=3` safety, `LoadExchange` + `DataTimestamp` sync, marriage title preservation, `PlatformDeQueueNotify` direction flag, player mail & auction fixes, web admin, IWEB, `gsbot` & `e2etest` |
| **SDK Services (`billing`, `logd`, `hestia`)** | `sdk_v2/` | `██████████` | ~98% | Production | Drop-in Go replacements with web status UI, `funcswitch.xml`, and site event push |
| **Go Game Line (`gogs` + `skillhost` + `growthhost`)** | `gogs/` | `██████████` | ~99% | Production (Cross) / Testing (Main) | Full gameplay systems implemented including rage/QTE/servant combat effects, `boss_tune.yaml`, `id_strategy`, Chaos Maze, offline combat, chats/carts/Forest Survival, queued `BeHurt` ("Mage's Eye"), `object_be_hurt` self-delivery, Holy Mountain boss spawn, and team dungeon helper bots (`policy44`/`policy46`) |
| **Release, Control & Testing** | `gogs_server/` | `██████████` | ~98% | Done | Multi-line (`server1` lines 1–5 + `cross`, all on `gogs`, legacy C++ `gs` retired from line 1) + `SDK` layout, `servman.sh` (`check` / `test`), live `e2etest`, `build_release.ps1` |

---

### `net_v2` Subsystem Breakdown

| Subsystem | Progress | % | Status | Reference |
|---|---|---|---|---|
| **DB (`handler/` + SQLite + `wdb2sqlite`)** | `██████████` | ~99% | Done | Full role/bag/task/league/home/spread/tower RPCs, player-to-player item mail & auction transaction fixes, legacy WDB import |
| **Query (`query/`)** | `██████████` | ~95% | Done | Auction filtering by level/quality/class via `data_base.bytes` |
| **Gate (`gate/`)** | `██████████` | ~98% | Done | Multi-line routing, version checks, `gslog` command journal |
| **Ctrl Core & Routing (`ctrl/`)** | `██████████` | ~98% | Done | World/line switch, `default_login_lines`, instance reconnect, teams, friends/enemies, mail & auction fixes, chat, rankings, marriage, top schedules |
| **Ctrl Cross-Server (`centralcs`)** | `██████████` | ~98% | Production / Testing | 3v3 Arena, Battleground, Chaos War, Camp War, `LoadExchange` + `DataTimestamp` sync on return (`flag=2`), `flag=3 DirectToCentralCS` role preservation & empty payload guard, marriage title preservation on central login, `flag=2` return identity & `routeNone` fixes, `PlatformDeQueueNotify` direction flag (`1=home->cross`, `2=cross->home`) |
| **Ctrl Game Managers (`ctrl/`)** | `██████████` | ~98% | Done | Tower, Flowers, Spread, Blood, Arena, Chaos, Couple, Homes & Platform-Home (auction/decor/gifts/mines/top), Camp Rewards, Top Schedules |
| **Web Admin, IWEB & Live Testing Tools** | `██████████` | ~99% | Done | `admin/`, `iweb/`, `gsbot/`, `cmd/e2etest/` (SVG telemetry `/api/telemetry`, per-line/cluster controls, bulk kick, `/ops` triggers, announcements, bans, top-ups, WDB import, live smoke & e2e tests) |

---

### `gogs` + `skillhost` + `growthhost` Subsystem Breakdown

| Gameplay System | Progress | % | Status | Where |
|---|---|---|---|---|
| **Core, Entry, AOI, Line Switch & Cross-Server** | `██████████` | ~98% | Done | `server.go`, `entry.go`, `world.go`, `changeline.go`, `transport.go`, `cross` (landing height via `validPos`, cross return & marriage title fixes, `j26` Isle of Mists map updates) |
| **Player Models, Gear, Transformations & Summons** | `██████████` | ~98% | Done | `appear.go`, `shape.go`, `summon.go` (`skinId`, `equipCRC`, mutant/transform, `CreateMinors`, `VictimCreateMinors`, `summon_prop_inherit_mask`, `SubObject` lifecycle) |
| **NPC, Exclusive, Heightmap, NavMesh & Bezier Paths** | `█████████░` | ~92% | Working | `npc.go`, `npc_path.go`, `npc_move.go`, `world_terrain.cpp` (spawners 0, 1 & 2, heightmap, detour navmesh, ground trace, `bezier.bytes` paths) |
| **Combat, Skills, Blood Runes, PvP & Duels** | `██████████` | ~98% | Done | `combat.go`, `learn.go`, `sneak.go`, `fury.go`, `skillhost/` (`libskill.so` casts, step-by-step position sync, rage/invulnerability/boss guard bar & QTE, servant combat passives & assist skills, queued `BeHurt` for "Mage's Eye", `object_be_hurt` via `S2C_SELF`, blood runes, PvP/PK/duels, skill learning, invisibility/float, `stop_charge`, `SkillMove`/`KnockBack` terrain trace, death/resurrect) |
| **Buffs, Zone Buffs & Seals** | `██████████` | ~97% | Done | `buff.go`, `skillhost/buffs.cpp` (timed buffs/seals, zone buffs, scene buff cleanup via `ClearSceneBuff`, Forest Survival fires/buffs, saved on logout, quest & instance buffs) |
| **Monster AI, Lua Policies, Waves & World Bosses** | `██████████` | ~98% | Done | `npc_ai.go`, `npc_policy.go`, `npc_luatab.go`, `mobscript.go`, `bosstune.go`, `spawner.go` (`id_strategy` stationary monsters, `boss_tune.yaml` tuning & custom rewards, `IsPurgatoryWarDay`/`IsCampWarDay`/`ChangeTarget`/`SetPortraitInfo` + AI ops `20/32/39/47/48`, NPC-vs-NPC combat with `attack_player == 0` for Holy Mountain boss `10076`, in-combat script `CastSkill`, `TargetNear`/`TargetFar` 40m fallback, `CreateMobs` without `maxCat` eviction, Lua triggers, scheduled world bosses & timed controllers) |
| **Inventory, Equipment Swap, Stats & `use_item`** | `██████████` | ~96% | Done | `inventory.go`, `equip.go`, `useitem.go`, `npc_trade.go`, `skillhost/items.cpp` (bags, slot unlock, expiry sweep, `use_item` `TASKDICE_ESSENCE`, `NeedInit` generation, `item_to_money`, NPC purchase & buyback) |
| **EXP, Stage Bonus, Level-Up & Monster Drops** | `██████████` | ~95% | Done | `reward.go`, `skillhost/reward.cpp` (solo & team EXP/drops, stage exp bonus, auto-pickup, rare uncollected drop mail 5107) |
| **Quests (`libtask.so`), Companions, Flights, Mines & Zones** | `██████████` | ~97% | Done | `task.go`, `npc_service.go`, `mine.go`, `cart.go`, `skillhost/tasks.cpp` (stages 1–4, team quests, companions, flights, quest buffs & mails, mines from packs, multi-spot spawner limits `SetGenLimit`, carts, Animus fix, world zones) |
| **Crystals, VIP, Shops, Chat, Mail, Auction & Social** | `██████████` | ~97% | Done | `cash.go`, `shop.go`, `chat.go`, `mail.go`, `auction.go` (exchange, fast/random stores, midas, VIP titles & gifts, all chat channels, `mail_op` 58, damage award mail params, lucky draw broadcast, expired mount/wing & charge mails, `auction_op` 60, red packets, social, `logd` logs) |
| **Progression (`growthhost`), Vitality, Animus & `gsext`** | `██████████` | ~95% | Done | `growthhost/` (enhance, gems, wings, servants, horcrux, vitality, animus, `gsext` integration) |
| **Party, Matchmaking, Dungeons, Tower, Maze & 1v1** | `██████████` | ~98% | Done | `team.go`, `platform.go`, `instance.go`, `instance_team.go`, `instance_grade.go`, `instance_time.go`, `maze.go`, `chaosmaze.go`, `robot.go` (group matchmaking, `ClearPlayerAllInstanceEnroll`, group dungeon helper bots `robot_replacement` + `policy44`/`policy46`, dungeons, Tower, Oracle Maze, Chaos Maze, offline fighting, 1v1 ladder) |
| **Competitive & Cross-Server Modes** | `██████████` | ~95% | Testing | Blood Arena, 3v3 Arena, Battlefields, Chaos War, Transformation Battle, Guild War/Banquet, Camp War |
| **Couples, Weddings, Hugs & Shared Mounts** | `██████████` | ~95% | Testing | `mount.go`, `mount_speed.go`, marriage/wedding ceremonies, hugs, shared mounts |
| **Player Homes** | `██████████` | ~95% | Testing | Home instances, decor, mines, gifts & platform-home integration |
| **Top-List Titles, Chat Skins & Server Level** | `██████████` | ~95% | Testing | `top_title.go` (`config/topscript` + `toplist` in Go), chat skins, server level & exp bonus |
| **Role & Quest Auto-Save** | `██████████` | ~97% | Done | `server.go` (`save_roles`, `save_tasks`, position, HP/MP, bags/slots, mounts, level/EXP, skills, buffs, stores/midas/limits, cash, active skill cooldowns & `cdGotoCouple`) |

---

## 2. Open Tasks for Contributors

### Good First Tasks

- [x] **Minor `CommonCommand` / debug command gaps (`net_v2/internal/ctrl/`):** Ported all `DebugCommand` tids (`230, 231, 232, 500, 501/502, 600, 601, 1001–1007, 60013`) and runtime `gs_debug_commands` toggle. See [CTRL_CC_GAPS.en.md](net_v2/docs/CTRL_CC_GAPS.en.md).

### Live Testing & Migration

- [x] **Retire legacy `server1-gs-1` in `gogs_server/`:** Channel 1 switched from legacy C++ `gs` to `gogs` (`gogs_line1.yaml`, commit `84dfeff`).
- [ ] **Migrate production main server (`server1`) to `gogs`:** Production cross-server already runs on `gogs`; move the main `server1` game channels after live testing confirms full stability.
- [ ] **Live client testing & monitoring:** Load and live-client verification of edge cases (player homes, weddings, 3v3 Arena, Camp/Guild War, helper bots across all team dungeons).

### `net_v2` & `sdk_v2` Polish

- [x] **Admin panel telemetry (`net_v2/internal/admin/`):** Added live SVG telemetry charts (`/api/telemetry`), `ctrl` subsystem stats, per-line cluster controls, bulk kick, and `/ops` maintenance triggers.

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
