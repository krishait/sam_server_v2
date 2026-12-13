> [English version](README.en.md)

# gogs: лінія gs на Go

- `cmd/gogs` — програма лінії, `internal/gogs` — сервер лінії.
- `skillhost/` — C++ процес, що виконує скіли оригінального `libskill.so` (збірка на Linux: `skillhost/build.sh`).
- `docs/GOGS.md` — опис і історія змін.

Окремий Go-модуль `samnet/gogs`; спільні пакети (gnet, uproto, gsproto, gamedata, gsbot) бере з `../net_v2` через `replace`.

```
go build ./...
go test ./...
powershell -File build.ps1   # linux/amd64 -> ..\net_v2\dist\gogs і ..\gogs_server\bin\gogs
```

Готова релізна папка з бінарниками і даними — `../gogs_server` (див. `gogs_server/RUN.md`). `build.ps1` кладе свіжий `gogs` у `bin/`.
