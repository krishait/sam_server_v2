> [Українська версія](README.uk.md)

# net_v2: unified Go network stack (`samnet`) and tools

Go replacement for the legacy C++ `db`, `query`, `ctrl`, and `gate` services, bundled into a single `samnet` binary alongside diagnostic and migration utilities.

## Binaries (`cmd/`)

| Binary | Purpose |
|---|---|
| `samnet` | Unified GNET service: SQLite-backed `db`, auction `query`, `ctrl` (with optional IWEB & `centralcs`), multi-instance `gate`, HTTP admin UI (`127.0.0.1:31403` default), and async `gslog` command journal |
| `wdb2sqlite` | Migrates a legacy `UENET::DBIMPL` `dbdata` directory to a `samnet` SQLite database and optionally verifies row-by-row byte equality (`-src`, `-dst`, `-verify`) |
| `dbproxy` | Transparent TCP proxy between `ctrl`/`gs` and legacy `db` that tees GNET frames to JSONL and exposes `/stats` |
| `gsbot` | Headless client that connects through `gate` and executes scripted or replayed `gs` commands (`-gate`, `-uid`, `-token`, `-script`, `-replay`, `-show`) |
| `gamedata` | Inspects `data_base.bytes`, `objgen.bytes`, `gs.conf`/`extN.conf`, and `tasks.bytes` headers as JSON without running C++ `gs` |

## Build & Test

Windows (cross-compiles static `linux/amd64` binaries into `dist/`, skipping `gamedata`):

```powershell
cd net_v2
go test -count=1 ./...
.\build.ps1
```

Linux (`dist/`):

```sh
cd net_v2
go test -count=1 ./...
./build.sh
```

Note: `build.ps1` / `build.sh` build `wdb2sqlite`, `dbproxy`, `samnet`, and `gsbot`. Build `gamedata` separately when needed (`go build ./cmd/gamedata`).

## Running `samnet`

`samnet` accepts YAML config (`-c`), legacy INI configs (`-db-conf`, `-query-conf`, `-gate-conf`, `-ctrl-conf`, `-ctrlext-conf`), and CLI overrides:

| Flag | Default | Description |
|---|---|---|
| `-c` | `""` | Path to YAML config |
| `-enable-db` | `true` | Enable GNET `db` service (`-db-conf`, `-db-path`, `-db-listen`) |
| `-enable-query` | `true` | Enable GNET auction `query` service (`-query-conf`, `-query-listen`, `-query-name-file`, `-query-data-file`) |
| `-enable-ctrl` | `false` | Enable GNET `ctrl` service (`-ctrl-conf`, `-ctrlext-conf`) |
| `-enable-gate` | `false` | Enable GNET `gate` instances (`-gate-conf`, `-gate-ids`, default `1,2,3,4,5,6`) |
| `-admin` | `127.0.0.1:31403` | Override HTTP admin listen address |
| `-admin-pass` | `""` | Optional HTTP Basic auth admin password |
| `-data-dir` | `""` | Directory scanned for server DBs in the transfer/merge UI |
| `-log` | `""` | Override log file path |
| `-gslog` | `""` | Enable `gs` command journal at this SQLite path (`gslog:` section in YAML) |

Example combined `db` + `query` + `ctrl` + `gate` startup (matching live `server2`):

```sh
./samnet \
  -enable-db -db-conf db/gamesys.conf -db-path data/db.sqlite \
  -enable-query -query-conf query/gamesys.conf -query-name-file query/data_name_essence.bytes -query-data-file query/data_base.bytes \
  -enable-ctrl -ctrl-conf ctrl/gamesys.conf -ctrlext-conf ctrl/ctrlext.conf \
  -enable-gate -gate-conf gate/gamesys.conf -gate-ids 1,2,3,4,5,6 \
  -admin 127.0.0.1:31403 -log samnet.log
```

Default ports from `config.Default()`: `db` `127.0.0.1:31400`, `query` `127.0.0.1:31600`, `admin` `127.0.0.1:31403`. `IWEB` starts automatically when `ctrl` and `db` run in the same `samnet` process and `[IWEBManager]` is set in `ctrl/gamesys.conf`.

## Documentation (`docs/`)

| Guide | English | Українська |
|---|---|---|
| Admin web panel (Online, Announcements, Bans, Top-ups, Journal) | [ADMIN_PANEL.en.md](docs/ADMIN_PANEL.en.md) | [ADMIN_PANEL.md](docs/ADMIN_PANEL.md) |
| Character tools (Move, Backups, Player debug block, GM cmds, Item mail) | [ADMIN_ROLE_TOOLS.en.md](docs/ADMIN_ROLE_TOOLS.en.md) | [ADMIN_ROLE_TOOLS.md](docs/ADMIN_ROLE_TOOLS.md) |
| `ctrl` game managers (Tower, Flowers, Spread, Blood, Homes, Central Arena/Battle/Chaos, Camps) | [GAME_MANAGERS.en.md](docs/GAME_MANAGERS.en.md) | [GAME_MANAGERS.md](docs/GAME_MANAGERS.md) |
| `ctrl` CommonCommand 2/6/24, offline robot, server load, debug cmds, same-IP auto trade ban | [CTRL_CC_GAPS.en.md](docs/CTRL_CC_GAPS.en.md) | [CTRL_CC_GAPS.md](docs/CTRL_CC_GAPS.md) |
| `IWEB` XML/TCP commands, `MailToPlayer`, `DeductRoleAward`, timed mail, `ShutDownServer` | [IWEB.en.md](docs/IWEB.en.md) | [IWEB.md](docs/IWEB.md) |
| `gs` command spec (`gs_spec.json`), `gate` journal, headless `gsbot` | [GS_TOOLS.en.md](docs/GS_TOOLS.en.md) | [GS_TOOLS.md](docs/GS_TOOLS.md) |
| Home VIP level after top-up | [HOUSE_VIP.md](docs/HOUSE_VIP.md) | — |
| Pay activities (cards and packs) after top-up | [PAY_ACTIVITY.md](docs/PAY_ACTIVITY.md) | — |
