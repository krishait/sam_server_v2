> [Українська версія](RUN.md)

# gogs_server: ready-to-run gogs line directory (Go gs)

Everything needed to run a Go-based game line alongside `samnet` (`ctrl`/`gate`/`db`):

| File | Description |
|---|---|
| `gogs` | Go `gs` line binary (`linux/amd64`), built from `../gogs` (`gogs/build.ps1`) |
| `gogs.yaml` | line settings: `id`, `ctrl`/`db`/`gate` ports, data versions, data paths |
| `skillhost` | C++ process for skills (`linux/amd64`, Ubuntu 24.04), built from `../gogs/skillhost` on Linux |
| `libskill.so`, `libtask.so` | libraries from the original C++ `gs` (`skillhost` loads `libskill.so`) |
| `gs.gz` | original C++ `gs` binary, compressed (122 MB exceeds GitHub file limit). `skillhost` reads stat formulas from it |
| `gs.conf`, `ext*.conf`, `net.conf`, `global_script.lua`, `faketable.txt` | C++ `gs` configuration files |
| `config/` | game data: `data_base.bytes`, `tasks.bytes`, maps `c*`/`j*` (objgen, region, navmesh...), `aipolicy`, scripts |

Paths in `gogs.yaml` are relative, so launch from this directory.

## Running on the server

```
cd /path/to/gogs_server
gunzip -k gs.gz                       # once: creates the gs binary
chmod +x gogs skillhost
# verify ports and line_id in gogs.yaml (defaults to line 6, server2 ports)
LD_LIBRARY_PATH=. nohup ./skillhost -listen 127.0.0.1:29900 -gs ./gs > skillhost.log 2>&1 &
nohup ./gogs -config gogs.yaml > gogs.log 2>&1 &
```

The C++ `gs` for the same line (`ext6.conf`) must not run at the same time: `pgrep -af ext6.conf` should return nothing.
Startup order does not matter: `gogs` connects to `skillhost` on its own and reconnects automatically.
Without `skillhost` (remove `skill_host` from `gogs.yaml`), the line runs without combat.

## Expected log output

- `gogs.log`: `gogs[ctrl] connected`, `line 6 registered in ctrl`, `line 6 registered in gate 1..6`, `combat via skillhost ...`.
- `skillhost.log`: `gsimage: ./gs mapped`, `listening on 127.0.0.1:29900`, `gogs connected`.
- `samnet.log`: `LineRegister id=6 ...`. If `version mismatch` appears, update the versions in `gogs.yaml` to match the C++ lines.

## Stopping

```
pkill -f "gogs -config"; pkill -f "skillhost -listen"
```

## Updating

`gogs/build.ps1` builds `gogs` and outputs it to `net_v2/dist` and here. `skillhost` is rebuilt on Linux:
`LIBDIR=. OUT=../gogs_server/skillhost sh build.sh` in `gogs/skillhost` (requires `libskill.so` in `LIBDIR`).
Update data (`config/`, configs) here whenever you update them for C++ `gs`.
