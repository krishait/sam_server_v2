> [Українська версія](ROADMAP.uk.md)

# SAM Server v2 — Server Systems Progress & Open Tasks

Status overview of the full Go rewrite (`net_v2/`, `sdk_v2/`, `gogs/`, `gogs_server/`) replacing legacy C++ services for *Sword and Magic*.

*Last updated: 2026-12-26*

---

## 1. Server Systems Progress

### Stack Overview

| Component | Module | Progress | % | Status | Notes |
|---|---|---|---|---|---|
| **Network Stack (`db`, `query`, `ctrl`, `gate`)** | `net_v2/` | `██████████` | ~98% | Production-ready / Testing | Full SQLite DB, auction `query`, multi-gate, `ctrl` + `centralcs` cross-server, couple/home/blood/arena/chaos/platform-home/top-schedule managers, cross-server reconnect fixes, player mail & auction fixes, web admin, IWEB, `gsbot` & `e2etest` |
| **SDK Services (`billing`, `logd`, `hestia`)** | `sdk_v2/` | `██████████` | ~98% | Done / Testing | Drop-in Go replacements with web status UI, `funcswitch.xml`, and site event push |
| **Go Game Line (`gogs` + `skillhost` + `growthhost`)** | `gogs/` | `█████████░` | ~94% | Feature-complete / Testing | Full gameplay systems implemented (combat, PvP, quests, progression, dungeons, cross-server modes, couples, homes, top titles); minor polish & live client testing remain |
| **Release, Control & Testing** | `gogs_server/` | `██████████` | ~96% | Done | Multi-line (`server1` + `cross` + `SDK`) layout, `servman.sh` (`check` / `test`), live `e2etest`, `build_release.ps1` |

---

### `net_v2` Subsystem Breakdown

| Subsystem | Progress | % | Status | Reference |
|---|---|---|---|---|
| **DB (`handler/` + SQLite + `wdb2sqlite`)** | `██████████` | ~99% | Done | Full role/bag/task/league/home/spread/tower RPCs, player-to-player item mail & auction transaction fixes, legacy WDB import |
| **Query (`query/`)** | `██████████` | ~95% | Done | Auction filtering by level/quality/class via `data_base.bytes` |
| **Gate (`gate/`)** | `██████████` | ~98% | Done | Multi-line routing, version checks, `gslog` command journal |
| **Ctrl Core & Routing (`ctrl/`)** | `██████████` | ~98% | Done | World/line switch, `default_login_lines`, instance reconnect, teams, friends/enemies, mail & auction fixes, chat, rankings, marriage, top schedules |
| **Ctrl Cross-Server (`centralcs`)** | `██████████` | ~96% | Testing | 3v3 Arena, Battleground, Chaos War, Camp War, cross-server reconnect fixes (party auto-accept check ongoing) |
| **Ctrl Game Managers (`ctrl/`)** | `██████████` | ~98% | Done | Tower, Flowers, Spread, Blood, Arena, Chaos, Couple, Homes & Platform-Home (auction/decor/gifts/mines/top), Camp Rewards, Top Schedules |
| **Web Admin, IWEB & Live Testing Tools** | `██████████` | ~97% | Done | `admin/`, `iweb/`, `gsbot/`, `cmd/e2etest/` (online control, announcements, bans, top-ups, WDB import, live smoke & e2e tests) |

---

### `gogs` + `skillhost` + `growthhost` Subsystem Breakdown

| Gameplay System | Progress | % | Status | Where |
|---|---|---|---|---|
| **Core, Entry, AOI, Line Switch & Cross-Server** | `██████████` | ~97% | Done | `server.go`, `entry.go`, `world.go`, `changeline.go`, `transport.go`, `cross` |
| **Player Models, Gear, Transformations & Summons** | `██████████` | ~95% | Done | `appear.go`, `shape.go`, `summon.go` (`skinId`, `equipCRC`, mutant/transform, `CreateMinors`, `SubObject` lifecycle) |
| **NPC, Exclusive, Heightmap, NavMesh & Bezier Paths** | `█████████░` | ~92% | Working | `npc.go`, `npc_path.go`, `npc_move.go`, `world_terrain.cpp` (spawners 0, 1 & 2, heightmap, detour navmesh, ground trace, `bezier.bytes` paths) |
| **Combat, Skills, Blood Runes, PvP & Duels** | `██████████` | ~95% | Done | `combat.go`, `learn.go`, `sneak.go`, `skillhost/` (`libskill.so` casts, blood runes, PvP/PK/duels, skill learning, invisibility/float, stop_charge, death/resurrect) |
| **Buffs, Zone Buffs & Seals** | `██████████` | ~95% | Done | `buff.go`, `skillhost/buffs.cpp` (timed buffs/seals, zone buffs, saved on logout, quest & instance buffs) |
| **Monster AI, Lua Policies, Waves & World Bosses** | `█████████░` | ~92% | Working | `npc_ai.go`, `npc_policy.go`, `npc_luatab.go`, `mobscript.go`, `spawner.go` (melee, aggro, help, Lua triggers, negative `common_strategy` scripts, scheduled world bosses & timed controllers) |
| **Inventory, Equipment Swap, Stats & `use_item`** | `█████████░` | ~90% | Working | `inventory.go`, `equip.go`, `useitem.go`, `skillhost/items.cpp` (bags, slot unlock, expiry sweep, `use_item` `TASKDICE_ESSENCE`, `NeedInit` generation; missing NPC buy/sell/buyback) |
| **EXP, Stage Bonus, Level-Up & Monster Drops** | `██████████` | ~95% | Done | `reward.go`, `skillhost/reward.cpp` (solo & team EXP/drops, stage exp bonus, auto-pickup, rare uncollected drop mail 5107) |
| **Quests (`libtask.so`), Companions, Flights, Mines & Zones** | `██████████` | ~95% | Done | `task.go`, `npc_service.go`, `skillhost/tasks.cpp` (stages 1–4, team quests, companions, flights, quest buffs & mails, mines, world zones) |
| **Crystals, VIP, Shops, Mail, Auction, Red Packets & Social** | `█████████░` | ~92% | Done | `cash.go`, `shop.go`, `mail.go`, `auction.go` (exchange, fast/random stores, midas, VIP & VIP gifts, `mail_op` 58, `auction_op` 60, red packets, social, `logd` logs; missing VIP titles) |
| **Progression (`growthhost`), Vitality, Animus & `gsext`** | `██████████` | ~95% | Done | `growthhost/` (enhance, gems, wings, servants, horcrux, vitality, animus, `gsext` integration) |
| **Party, Matchmaking, Dungeons, Tower, Maze & 1v1** | `██████████` | ~95% | Done | `team.go`, `platform.go`, `instance.go`, `instance_team.go`, `instance_grade.go`, `instance_time.go`, `maze.go` (group matchmaking, dungeons, Tower, Oracle Maze, 1v1 ladder) |
| **Competitive & Cross-Server Modes** | `██████████` | ~95% | Testing | Blood Arena, 3v3 Arena, Battlefields, Chaos War, Transformation Battle, Guild War/Banquet, Camp War |
| **Couples, Weddings, Hugs & Shared Mounts** | `██████████` | ~95% | Testing | `mount.go`, `mount_speed.go`, marriage/wedding ceremonies, hugs, shared mounts |
| **Player Homes** | `██████████` | ~95% | Testing | Home instances, decor, mines, gifts & platform-home integration |
| **Top-List Titles, Chat Skins & Server Level** | `██████████` | ~95% | Testing | `top_title.go` (`config/topscript` + `toplist` in Go), chat skins, server level & exp bonus |
| **Role & Quest Auto-Save** | `██████████` | ~95% | Done | `server.go` (`save_roles`, `save_tasks`, position, HP/MP, bags/slots, mounts, level/EXP, skills, buffs, stores/midas/limits, cash, `cdGotoCouple`; active combat skill cooldowns still open) |

---

## 2. Open Tasks for Contributors

### Good First Tasks

- [ ] **Party dungeon auto-accept check (`net_v2/internal/ctrl/`):** Investigate why a party member with auto-accept enabled in client settings still had to manually confirm dungeon entry during cross-server party testing.
- [ ] **Map owner wipeout bonus (`gogs/internal/gogs/leaguewar.go`):** Add map owner bonus to `PlayerWipeoutInstance`.
- [ ] **Minor `CommonCommand` / debug command gaps (`net_v2/internal/ctrl/`):** See [CTRL_CC_GAPS.en.md](net_v2/docs/CTRL_CC_GAPS.en.md) for unsupported `debug` tid opcodes and `home` / `camp` debug helpers.

### `gogs` Remaining Gameplay Polish

- [ ] **VIP titles (`gogs/internal/gogs/shop.go`):** Implement remaining VIP titles (`show_vip_title`).
- [ ] **NPC trade (`gogs/internal/gogs/inventory.go`, `useitem.go`):** NPC buy/sell/buyback (note: `use_item` in this `gs` only applies to `TASKDICE_ESSENCE`; item expiry sweep is implemented).
- [ ] **Active combat skill cooldown save (`gogs/internal/gogs/server.go`):** Persist active combat skill cooldowns in `PutRole` (`CooldownData` currently persists `cdGotoCouple`; HP/MP are saved).
- [ ] **Evade invulnerability (`gogs/internal/gogs/npc_ai.go`):** Make returning monsters invulnerable while running back home.
- [ ] **Remaining mail & charge-award rules (`gogs/internal/gogs/mail.go`, `charge_award.go`):** Expired mount/wing mails and first-charge exact-amount mail (`award_cond` 1, `param1` 1). (`DispatchDamageAward` boss damage-rank mails are implemented.)
- [ ] **Summon, transform & skill movement edge cases (`gogs/internal/gogs/summon.go`, `shape.go`, `skillhost/`):** `summon_prop_inherit_mask`, `VictimCreateMinors`, collection transformations (`MutantSet`), terrain trace check for `SkillMove`/`KnockBack`, and `contestforbid.txt` in 1v1 ladder (file missing in data).

### Live Testing & Migration

- [ ] **Live client testing of Dec 24–26 systems:** Thoroughly test 3v3 Arena, Battlefields, Chaos War, Transformation Battle, Guild War, Blood Arena, Camp War, Couples/Weddings/Hugs/Shared Mounts, Player Homes, Blood Runes, and Top-List Titles with real clients.
- [ ] **Switch `cross` line to `gogs`:** Verify parity and migrate `cross` from `cross-gs-1` to `cross/game/gogs.yaml` (currently kept `.disabled` with `save_roles`/`save_tasks` enabled).
- [ ] **Retire legacy `server1-gs-1` (optional):** Keep C++ `server1-gs-1` as fallback backup until live testing confirms full stability on `gogs` lines 2–5.

### `net_v2` & `sdk_v2` Polish

- [ ] **Activity signal for same-IP trade ban (`net_v2/` + `gogs/`):** Send real role `activity` from `gogs` in `SyncRoleData` so same-IP auto trade-ban triggers accurately.
- [ ] **Auction & player mail limits (`net_v2/`):** Auction trade/daily limits (`GetLimitSwitch`) and player mail word filter. (20-char non-friend limit, 99 sys-mail cap, and 30-day inactive reject are implemented.)
- [ ] **Expand live `e2etest` scenarios (`net_v2/cmd/e2etest/`):** Add automated checks for combat/skills/XP, quests, instance enter/leave/reconnect, and full auction open→buy→mail→claim flow.
- [ ] **Admin panel telemetry (`net_v2/internal/admin/`):** Live server telemetry graphs and smoother multi-cluster management.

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
