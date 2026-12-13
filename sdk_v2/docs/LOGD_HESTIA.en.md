> [Українська версія](LOGD_HESTIA.md)

# SAM logd v2 and hestia stub

## logd v2 (replacing `SDK/logd`)

Collects logs from `gs`, `ctrl`, `gate`, and `db` across all servers. Services connect to `127.0.0.1:11000` (`[LogClient]` section in their configs) and send `RemoteLog`/`StatInfo` records. No changes are needed on the game servers.

Entries are written in the same directory layout and format as legacy `logd`: `/export/logs/<YYYY-MM-DD>/`.

| File | Contents |
|---|---|
| `err.log` | errors and warnings |
| `info.log` | informational messages |
| `formatlog.log` | item and currency movement (notice) |
| `trace.log` | debug logs, written only when `threshold: debug` |
| `stat.log` | statistics |
| `chat.log` | player chat |

Line format: `2026.11.30 13:57:25 host service: info : text`.

Improvements over legacy `logd`:
- **Disk protection.**
  - No single file per day grows beyond `max_file_mb_per_day`: excess lines for that day are dropped and a notice is appended to the file.
  - When free disk space drops below `min_free_mb`, only `err`, `chat`, and `formatlog` are written.
  - Old days are deleted after `keep_days`; if total log size exceeds `max_total_mb`, oldest days are purged.
- **Compression.** Completed days are compressed into `.gz`, and search works across compressed files too.
- **Web page `127.0.0.1:11003`** (access via SSH tunnel):
  - which services are currently streaming logs;
  - daily log sizes;
  - keyword search (role ID, account, item, chat text);
  - "Noisiest log messages" tab: most frequent lines in the last `1–2` hours (similar to the flood that filled the disk on `27.10`).
- `/health` endpoint without auth for monitoring.

Installation:
```
mkdir -p /data/SDK/logd_v2 && cd /data/SDK/logd_v2
# place logd, logd.yaml.example
cp logd.yaml.example logd.yaml && chmod 600 logd.yaml   # set web.password
chmod +x logd && ./logd -c logd.yaml -check
```

## hestia stub (replacing `SDK/hestia`)

Legacy `hestia` handled old publisher features: invite codes, CBT rewards, and a 2017–2018 comeback campaign. Its database is empty.

`ctrl` connects to it via `[HestiaClient]` on `127.0.0.1:34567`, where legacy `hestia` was actually listening for HTTP instead of GNET — causing everything `ctrl` sent to be rejected with `headers exceed size limit`.

The stub accepts `ctrl` connections, reads messages, and silently discards them. Once per hour it logs counts of received message types to `hestia.log`. Requires no configuration.

```
mkdir -p /data/SDK/hestia_v2 && cp hestia /data/SDK/hestia_v2/ && chmod +x /data/SDK/hestia_v2/hestia
```

## Cutover (`servman.sh`, option 16 "SDK v2")

1. Option `5`: stop legacy SDK services (`billing`, `hestia`, `logd`).
2. Option `16` → `1`: start all new services (`logd`, `hestia`, `billing`). Each checks that its port is free before starting.
3. Option `16` → `3`: check status. Within a minute, clients should appear in `logd`: `gs`, `ctrl`, `gate`, `db` — visible on the `logd` web page and in `logd.log` (`client ... is ...`).

Rollback: option `16` → `2`, then option `4` (legacy services). Do not delete old `SDK/billing`, `SDK/hestia`, and `SDK/logd` folders.

Using `systemd` instead of `servman`: `sam-logd.service` and `sam-hestia.service`. Services automatically restart on crash.
