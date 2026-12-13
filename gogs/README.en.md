> [Українська версія](README.md)

# gogs: gs line in Go

- `cmd/gogs` — the line executable; `internal/gogs` — the line server implementation.
- `skillhost/` — C++ process that executes skills using the original `libskill.so` (Linux build: `skillhost/build.sh`).
- [docs/GOGS.en.md](docs/GOGS.en.md) — design overview and changelog.

Separate Go module `samnet/gogs`; shared packages (`gnet`, `uproto`, `gsproto`, `gamedata`, `gsbot`) are imported from `../net_v2` via `replace`.

```
go build ./...
go test ./...
powershell -File build.ps1   # linux/amd64 -> ..\net_v2\dist\gogs and ..\gogs_server\bin\gogs
```

The ready-to-run release directory with binaries and game data is in `../gogs_server` (see [gogs_server/RUN.en.md](../gogs_server/RUN.en.md)). `build.ps1` places the fresh `gogs` binary in `bin/`.
