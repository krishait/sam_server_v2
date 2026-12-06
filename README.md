# SAM Server v2

Rewritten Go network stack (`net_v2/`) replacing the legacy C++ `db`, `query`, `ctrl`, and `gate` services for Sword and Magic (SAM).

## Structure

- `net_v2/` — Unified `samnet` service (`cmd/dbproxy`, `internal/ctrl`, `internal/gate`, `internal/handler`, `internal/query`, `internal/store`, `internal/uproto`, `internal/gnet`).

## Build & Test

```powershell
cd net_v2
go test -count=1 ./...
.\build.ps1
```
