> [Українська версія](RUN.md)

# gogs_server: full v2 server release bundle

Ready-to-deploy bundle containing all Go server binaries (`samnet`, `gogs`, `billing`, `logd`, `hestia`), tools, C++ `skillhost`, game data, and the `servman.sh` control script.

## Directory Layout

```text
gogs_server/
  servman.sh                 # management & setup script (interactive menu + CLI)
  bin/                       # shared linux/amd64 binaries and libraries
    samnet                   # unified network daemon: db + query + ctrl + gate + admin + IWEB
    gogs                     # Go gs game line
    skillhost                # C++ skill runner for gogs
    growthhost               # progression systems, fight value and vitality for gogs (gogs starts it)
    libskill.so, libtask.so  # original shared libraries
    gs.gz                    # compressed C++ gs (unpacked to bin/gs by setup)
    wdb2sqlite, dbproxy, gsbot
  config/                    # shared game data (data_base.bytes, tasks.bytes, maps, tab/)
  SDK/                       # shared v2 SDK services
    billing/                 # billing, billingctl, Charge.xml, funcswitch.xml, billing.yaml.example
    logd/                    # logd, logd.yaml.example
    hestia/                  # hestia, hestia.env.example
  cross/                     # central cross-server (cluster_id = 100, centralcs = 1)
    net/                     # samnet.yaml, ctrl/, db/, gate/, query/
    game/                    # gogs.yaml, gs.conf, net.conf, ext1..3.conf
  server1/                   # main game cluster (cluster_id = 1)
    net/                     # samnet.yaml, ctrl/, db/, gate/, query/
    game/                    # gogs.yaml, gs.conf, net.conf, ext1..7/10.conf
```

## Default Ports

| Service | Address / Ports | Role |
|---|---|---|
| `SDK/logd` | `127.0.0.1:11000`, web `127.0.0.1:11003` | Game log collector and search UI |
| `SDK/hestia` | `127.0.0.1:34567`, web `127.0.0.1:34568` | Player events and award mail |
| `SDK/billing` | gnet `127.0.0.1:10001`, notify `0.0.0.0:10002`, web `127.0.0.1:10003` | Top-up notifications and gold delivery |
| `cross/net` (`samnet`) | db `11400`, query `11600`, ctrl `11100`/`11300`, central `59900`, iweb `11800`, admin `127.0.0.1:11403`, gate `0.0.0.0:19000..19005` | Central cluster |
| `cross/game` (`gogs` / `skillhost`) | `skillhost` `127.0.0.1:19900`, line `1` (`Cross1`) | Central game line |
| `server1/net` (`samnet`) | db `21400`, query `21600`, ctrl `21100`/`21300`, iweb `21800`, admin `127.0.0.1:21403`, gate `0.0.0.0:29000..29005` | Game cluster 1 |
| `server1/game` (`gogs` / `skillhost`) | `skillhost` `127.0.0.1:29900`, line `6` (`Go6`) | Cluster 1 game line |

## First-Time Setup on Linux

```sh
cd /path/to/gogs_server
chmod +x servman.sh
./servman.sh setup
```

`setup` automatically:
1. Sets executable permissions on `servman.sh` and all binaries in `bin/` and `SDK/`.
2. Unpacks `bin/gs.gz` → `bin/gs` if not already extracted.
3. Creates relative symlinks into `config/` and `bin/gs` for `cross/` and `server1/` (matching the legacy `/data` layout).
4. Copies `*.example` → `SDK/billing/billing.yaml`, `SDK/logd/logd.yaml`, `SDK/hestia/hestia.env` on first run. Change default passwords and add your website IP to `billing.yaml` (`allow_ips`).

If migrating legacy WDB data:

```sh
./bin/wdb2sqlite -src /path/to/dbdata -dst server1/net/data/db.sqlite -verify
```

## Controlling Services (`servman.sh`)

```sh
./servman.sh                # interactive menu
./servman.sh start          # start order: SDK -> cross -> server1
./servman.sh stop           # reverse stop order
./servman.sh restart        # restart everything
./servman.sh status         # PIDs, listening ports, and Web UI URLs
./servman.sh start-sdk      # or stop-sdk
./servman.sh start-cross    # or stop-cross
./servman.sh start-server1  # or stop-server1
./servman.sh start-gs server1 [line]   # optional legacy C++ gs lines
./servman.sh stop-gs server1
./servman.sh reload-billing # reload Charge.xml via SIGHUP
./servman.sh logs server1-samnet
```

## Rebuilding Release Binaries

From `server_v2/` on Windows:

```powershell
.\build_release.ps1
```

This cross-compiles `net_v2`, `gogs`, and `sdk_v2` (`linux/amd64`) and updates `gogs_server/bin/` and `gogs_server/SDK/`. Rebuild `skillhost` on Linux inside `gogs/skillhost/`: `LIBDIR=. OUT=../../gogs_server/bin/skillhost sh build.sh`.
