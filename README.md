# SAM Server v2

Rewritten Go services for Sword and Magic (SAM): the network stack (`net_v2/`) replacing legacy C++ `db`, `query`, `ctrl`, and `gate`, an experimental Go game line (`gogs/` + `skillhost` + runnable `gogs_server/`), and the SDK services (`sdk_v2/`) replacing `billing`, `logd`, and `hestia`.

> Want to help or follow development? See the full **[Server Systems Progress & Open Tasks (ROADMAP.md)](ROADMAP.md)** ([Українська версія](ROADMAP.uk.md)).

## Server Systems Progress

| System | Module | Progress | Status | Details |
|---|---|---|---|---|
| **Network Stack (`db`, `query`, `ctrl`, `gate`, Web/IWEB)** | `net_v2/` | `██████████` **~99%** | Production | SQLite DB, auction query, multi-gate, cross-server (`centralcs`), couple/home/blood/arena/chaos/platform-home/top-schedule managers, all `ctrl` debug commands, cross-server return/identity/`flag=3` safety, `LoadExchange` + `DataTimestamp` sync, marriage title preservation, `PlatformDeQueueNotify` direction flag, player mail & auction fixes, Web Admin (SVG telemetry, cluster/line controls), `gsbot` & `e2etest` |
| **SDK Services (`billing`, `logd`, `hestia`)** | `sdk_v2/` | `██████████` **~98%** | Production | Drop-in Go replacements, `funcswitch.xml`, site event push |
| **Go Game Server (`gogs` + `skillhost` + `growthhost`)** | `gogs/` | `██████████` **~99%** | Production (Cross) / Testing (Main) | Models/appearance/transforms/summons, NPCs/monsters/navmesh/`bezier.bytes` paths, AI Lua scripts/`id_strategy`/`boss_tune.yaml`/world bosses, `libskill.so` combat/buffs/blood runes/rage/invulnerability/guard bar & QTE/queued `BeHurt` ("Mage's Eye")/`object_be_hurt` self-delivery/PvP/duels, `libtask.so` quests/mines/carts/zones, progression (`growthhost` + servant combat passives/assist + animus), dungeons/Tower/Chaos Maze/offline combat/group dungeon helper bots (`policy44`/`policy46`)/Blood/3v3/Battlefields/Chaos/Transformation/Guild War/Camp War, couples/weddings/homes, chats/Forest Survival/scene buffs, Holy Mountain NPC-vs-NPC boss spawn, top-list titles/server level, mail & auction |
| **Release, Control & Testing** | `gogs_server/` | `██████████` **~98%** | Done | Multi-line (`server1` lines 1–5 + `cross`, all on `gogs`, legacy C++ `gs` retired from line 1) + `SDK` layout, `servman.sh` (`check` / `test`), live `e2etest` |

## Structure

- `net_v2/` — Unified `samnet` service (`cmd/samnet`, `cmd/dbproxy`, `cmd/wdb2sqlite`, `cmd/gsbot`, `cmd/e2etest`, `cmd/gamedata`, `internal/*`); see [net_v2/README.md](net_v2/README.md) ([Українська](net_v2/README.uk.md)).
- `gogs/` — Experimental Go `gs` game line (`cmd/gogs`, `internal/gogs`) and C++ `skillhost/`; see [gogs/README.en.md](gogs/README.en.md) ([Українська](gogs/README.md)).
- `gogs_server/` — Ready-to-run full v2 server release (`bin/`, `config/`, `SDK/`, `server1/`, `cross/`, `servman.sh`); see [gogs_server/RUN.en.md](gogs_server/RUN.en.md) ([Українська](gogs_server/RUN.md)).
- `sdk_v2/` — `billing` (+ `billingctl`), `logd`, `hestia` (`cmd/*`, shared `internal/gnet`); see [sdk_v2/README.md](sdk_v2/README.md).

## Documentation

| Area | Topic | English | Українська |
|---|---|---|---|
| `project` | Server systems progress & open tasks | [ROADMAP.md](ROADMAP.md) | [ROADMAP.uk.md](ROADMAP.uk.md) |
| `net_v2` | Setup, build, CLI flags, overview | [net_v2/README.md](net_v2/README.md) | [net_v2/README.uk.md](net_v2/README.uk.md) |
| `net_v2` | Web admin panel (`samnet`) | [ADMIN_PANEL.en.md](net_v2/docs/ADMIN_PANEL.en.md) | [ADMIN_PANEL.md](net_v2/docs/ADMIN_PANEL.md) |
| `net_v2` | Character tools, backups, GM cmds | [ADMIN_ROLE_TOOLS.en.md](net_v2/docs/ADMIN_ROLE_TOOLS.en.md) | [ADMIN_ROLE_TOOLS.md](net_v2/docs/ADMIN_ROLE_TOOLS.md) |
| `net_v2` | `ctrl` game managers & Home/Camp systems | [GAME_MANAGERS.en.md](net_v2/docs/GAME_MANAGERS.en.md) | [GAME_MANAGERS.md](net_v2/docs/GAME_MANAGERS.md) |
| `net_v2` | `ctrl` CommonCommand, offline robot, auto trade ban | [CTRL_CC_GAPS.en.md](net_v2/docs/CTRL_CC_GAPS.en.md) | [CTRL_CC_GAPS.md](net_v2/docs/CTRL_CC_GAPS.md) |
| `net_v2` | `IWEB` XML/TCP admin interface | [IWEB.en.md](net_v2/docs/IWEB.en.md) | [IWEB.md](net_v2/docs/IWEB.md) |
| `net_v2` | `gs` spec, `gate` journal, `gsbot` | [GS_TOOLS.en.md](net_v2/docs/GS_TOOLS.en.md) | [GS_TOOLS.md](net_v2/docs/GS_TOOLS.md) |
| `net_v2` | `gs_spec.json` generators | [gs_spec/README.md](net_v2/tools/gs_spec/README.md) | — |
| `net_v2` | Home VIP level after top-up | [HOUSE_VIP.md](net_v2/docs/HOUSE_VIP.md) | — |
| `net_v2` | Pay activities after top-up | [PAY_ACTIVITY.md](net_v2/docs/PAY_ACTIVITY.md) | — |
| `gogs` | Go `gs` module overview & build | [gogs/README.en.md](gogs/README.en.md) | [gogs/README.md](gogs/README.md) |
| `gogs` | `gogs` & `skillhost` technical guide | [GOGS.en.md](gogs/docs/GOGS.en.md) | [GOGS.md](gogs/docs/GOGS.md) |
| `gogs` | `skillhost` C++ skill & item runner | [skillhost/README.en.md](gogs/skillhost/README.en.md) | [skillhost/README.md](gogs/skillhost/README.md) |
| `gogs_server` | Deploying & running `gogs` on a server | [RUN.en.md](gogs_server/RUN.en.md) | [RUN.md](gogs_server/RUN.md) |
| `sdk_v2` | SDK v2 overview & build | [sdk_v2/README.md](sdk_v2/README.md) | — |
| `sdk_v2` | `billing` v2 & `billingctl` setup/ops | [BILLING.en.md](sdk_v2/docs/BILLING.en.md) | [BILLING.md](sdk_v2/docs/BILLING.md) |
| `sdk_v2` | `funcswitch.xml` feature toggle sync | [FUNCSWITCH.en.md](sdk_v2/docs/FUNCSWITCH.en.md) | [FUNCSWITCH.md](sdk_v2/docs/FUNCSWITCH.md) |
| `sdk_v2` | `logd` v2 & `hestia` stub setup/cutover | [LOGD_HESTIA.en.md](sdk_v2/docs/LOGD_HESTIA.en.md) | [LOGD_HESTIA.md](sdk_v2/docs/LOGD_HESTIA.md) |
| `sdk_v2` | `hestia` v2 event recording & award mail test | [HESTIA_TEST.en.md](sdk_v2/docs/HESTIA_TEST.en.md) | [HESTIA_TEST.md](sdk_v2/docs/HESTIA_TEST.md) |
| `sdk_v2` | `hestia` live event forwarding to website | [HESTIA_SITE_PUSH.en.md](sdk_v2/docs/HESTIA_SITE_PUSH.en.md) | [HESTIA_SITE_PUSH.md](sdk_v2/docs/HESTIA_SITE_PUSH.md) |

## Build & Test

```powershell
cd net_v2   # or sdk_v2, or gogs
go test -count=1 ./...
.\build.ps1

# Or build all linux/amd64 release binaries into gogs_server/:
..\build_release.ps1
```

On a deployed Linux server (`gogs_server/`):

```bash
./servman.sh check   # processes, ports, recent logs + live smoke e2e test
./servman.sh test    # full live e2e suite (e2etest -mode full)
```
