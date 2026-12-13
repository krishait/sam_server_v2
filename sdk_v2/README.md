# sdk_v2: billing, logd, hestia

Go replacements for the legacy C++ SDK services. One module (`samsdk`), shared GNET code in `internal/gnet`.

| Service | Replaces | Ports (default) | Docs (EN) | Docs (UK) |
|---|---|---|---|---|
| `billing` + `billingctl` | SDK/billing | 10001 GNET (ctrl), 10002 site notify, 10003 admin page | [BILLING.en.md](docs/BILLING.en.md), [FUNCSWITCH.en.md](docs/FUNCSWITCH.en.md) | [BILLING.md](docs/BILLING.md), [FUNCSWITCH.md](docs/FUNCSWITCH.md) |
| `logd` | SDK/logd | 11000 GNET (gs/ctrl/gate/db), 11003 log search page | [LOGD_HESTIA.en.md](docs/LOGD_HESTIA.en.md) | [LOGD_HESTIA.md](docs/LOGD_HESTIA.md) |
| `hestia` | SDK/hestia | 34567 GNET (ctrl), 34568 status/test page | [LOGD_HESTIA.en.md](docs/LOGD_HESTIA.en.md), [HESTIA_TEST.en.md](docs/HESTIA_TEST.en.md), [HESTIA_SITE_PUSH.en.md](docs/HESTIA_SITE_PUSH.en.md) | [LOGD_HESTIA.md](docs/LOGD_HESTIA.md), [HESTIA_TEST.md](docs/HESTIA_TEST.md), [HESTIA_SITE_PUSH.md](docs/HESTIA_SITE_PUSH.md) |

Config examples and systemd units are in `deploy/`. On the live server they run from `SDK/billing_v2`, `SDK/logd_v2`, `SDK/hestia_v2` and are managed by `servman.sh` option 16 (SDK v2).

## Build & Test

```powershell
cd sdk_v2
go test -count=1 ./...
.\build.ps1
```
Linux: `./build.sh`. Binaries go to `dist/` (static, CGO off).
