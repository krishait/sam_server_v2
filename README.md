# SAM Server v2

Rewritten Go services for Sword and Magic (SAM): the network stack (`net_v2/`) replacing the legacy C++ `db`, `query`, `ctrl` and `gate`, and the SDK services (`sdk_v2/`) replacing `billing`, `logd` and `hestia`.

## Structure

- `net_v2/` — Unified `samnet` service (`cmd/dbproxy`, `internal/ctrl`, `internal/gate`, `internal/handler`, `internal/query`, `internal/store`, `internal/uproto`, `internal/gnet`).
- `sdk_v2/` — `billing` (+ `billingctl`), `logd`, `hestia` (`cmd/*`, shared `internal/gnet`); see `sdk_v2/README.md`.

## Build & Test

```powershell
cd net_v2   # or sdk_v2
go test -count=1 ./...
.\build.ps1
```
