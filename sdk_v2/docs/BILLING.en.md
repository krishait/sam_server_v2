> [Українська версія](BILLING.md)

# SAM billing v2

New billing service replacing `SDK/billing`. Fully protocol-compatible with the legacy service: `ctrl`, `gamedb`, and the website work with it without changes.

- **Language:** Go.
- **Binary:** single static executable, no server libraries required (no `libssl.so.10` either).
- **Storage:** separate SQLite database `data/billing.db`.
- **Management:** dedicated admin page, `billingctl` CLI tool, and admin action audit log.

## What it does

| Port | Who connects | What happens |
|---|---|---|
| 10001 (GNET) | `ctrl` (`[BillingClient]` in `net/ctrl/gamesys.conf`) | Protocols `AnnounceBillClusterid`, `AddCash` / `AddCash_Re`, `UseGiftCard`, RPC `BillingCharge` |
| 10002 (HTTP) | website: `daemon_bill_sender.php`, "Retry" in `sam_v3` admin | `POST /longtu/chargenotify` with identical form fields and JSON reply `{"code":100,"msg":"SUCCESS"}` |
| 10003 (HTTP) | administrator only, via SSH tunnel | Admin web UI and API |

Differences from the old `billing`:

1. **Security.**
   - Orders on `10002` are accepted only from IPs listed in `notify.allow_ips`. HMAC signature verification can also be enabled.
   - Dangerous `/webtool/...` routes (unverified order creation) are removed.
   - `10001` listens on `127.0.0.1` only.
2. **Order states.** Every order has a clear state:

   | State | Meaning |
   |---|---|
   | pending | not sent to the game yet |
   | sent | game has not replied yet |
   | delivered | confirmed by the game |
   | attention | delivery paused, admin decision required |
   | canceled | canceled by admin, will not be sent again |

   Nothing is deleted from the database after delivery, unlike the legacy service.
3. **Retries without duplication.** If the game does not respond, the order is retried with the same `sn`. The game applies each `sn` only once, so items are never granted twice.
4. **The game reports `sn` values itself.** For a new account, the first send acts as a probe (`sn` `0`): the game replies with the expected sequence number, and `billing` continues from there. Thus the old `billing` database is not needed and does not need to be migrated.
5. **Game DB rollback.** If the game DB was restored from a backup and its `sn` fell behind, the order moves to `attention` instead of being silently lost. The "Sync sn and deliver" button re-issues it.
6. **Charge.xml.**
   - Reloaded via web UI button, `SIGHUP`, or `SIGUSR1` (option 6 in `servman.sh`).
   - A malformed file is rejected and the previous list stays active. The legacy service crashed in that case.
   - Price in minor units (kopecks/cents) rounds properly: `19.99` yields `1999` instead of `1998`. For current products, results match the legacy service.
7. **Logs.**
   - Written to `logs/billing.log` with rotation.
   - No `logd` spam: the service does not connect to `11000`.
   - Daily database backup to `data/backups/`, keeping the last `30`.
8. **Gift codes** are implemented but disabled (`giftcards.enabled: false`). Gift codes currently go through the website. Non-zero game response codes have not yet been verified against live traffic.

## Files

```
billing              service binary
billingctl           CLI utility
billing.yaml.example example config -> copy to billing.yaml
sam-billing.service  (optional) systemd unit
src/                 source code (build: ./build.sh, requires Go 1.24)
```

Place `Charge.xml` alongside the binary. This is the same file from `SDK/billing`; you can copy it directly.

## Testing on Test server (recommended first step)

Leave the legacy service untouched in this step. The new one runs in parallel on alternate ports, and only the test server's `ctrl` connects to it.

1. Create the directory and place files:
   ```
   mkdir -p /data/SDK/billing_v2 && cd /data/SDK/billing_v2
   # upload billing, billingctl, billing.yaml.example
   cp ../billing/Charge.xml ../billing/funcswitch.xml .
   cp billing.yaml.example billing.yaml && chmod 600 billing.yaml
   chmod +x billing billingctl
   ```
2. In `billing.yaml`:
   - set ports `127.0.0.1:20001`, `0.0.0.0:20002`, `127.0.0.1:20003`;
   - set admin password;
   - check `allow_ips`.
3. Validate config: `./billing -c billing.yaml -check`. Expected: `config OK, 17 goods`.
4. Start: `nohup ./billing -c billing.yaml >/dev/null 2>&1 &`
5. Test server (`server2`):
   1. Back up `net/ctrl/gamesys.conf`.
   2. In `[BillingClient]`, change `port = 10001` to `port = 20001`.
   3. Restart the test server's `ctrl`.
   4. `./billingctl -c billing.yaml status` should show `cluster 2 ... connected`.
6. Test a purchase: from a test account, buy a pack via the site directed to `20002`, or trigger manually:
   ```
   curl -d 'gameid=1&channelid=0&serverid=2&playerid=<ROLE_ID>&uid=<uid>&billno=test-1&goodsid=com.longtugame.jymf.d1&money=1&payext=' http://127.0.0.1:20002/longtu/chargenotify
   ```
   Or in the admin page: "Grant pack". Then check `./billingctl orders` and confirm topazes arrived in game.
7. During testing it is recommended to capture traffic: `tcpdump -i lo -w billing_test.pcap port 20001` to verify game reply codes (`rpc BillingCharge`, gift codes) not yet seen live.

Admin UI: `ssh -L 10003:127.0.0.1:20003 root@server`, then open http://127.0.0.1:10003/ in your browser.

## Cutover to production server (only after testing and approval)

1. Confirm the old service has no undelivered orders (e.g. no recent `sn exception` in `log.txt`).
2. `servman.sh`, option 5: stop SDK. Then start `hestia` and `logd` separately, or temporarily comment out `billing` lines.
3. In `billing.yaml`, restore ports `10001`, `10002`, and `10003`. On the test server, restore `gamesys.conf` from backup.
4. Start the new service (`systemd` or `servman`, below). Do not delete old `SDK/billing`: it is your rollback path (rollback = stop new, start old).

Changes in `servman.sh` (back up before editing):

```
# start_sdk_services: replace the two lines of old billing
    cd "$BASE_DIR/SDK/billing_v2" || return
    ./billing -c billing.yaml > /dev/null 2>&1 &
# stop_sdk_services
    killall "$BASE_DIR/SDK/billing_v2/billing" 2>/dev/null && echo "Billing stopped."
# reload_sdk_configs
    pkill -USR1 -f "$BASE_DIR/SDK/billing_v2/billing" && echo "Reload signal sent to Billing."
```

Or use `systemd`: `sam-billing.service`. The service restarts automatically on crash; remove `billing` lines from `servman.sh` if using `systemd`.

## Daily operations

```
./billingctl status                    servers and order counts
./billingctl orders attention          orders needing attention
./billingctl orders <uid or billno>    search
./billingctl show <id>                 details
./billingctl retry <id>                send now
./billingctl resync <id>               query game sn and deliver (after game DB rollback)
./billingctl cancel <id> <reason>
./billingctl delivered <id> <reason>   mark delivered without sending
./billingctl grant <uid> <role> <cluster> <goods> <reason>
./billingctl reload                    reload Charge.xml
./billingctl backup
./billingctl audit                     admin action log
```

Monitoring: `GET /health` (no auth) and `GET /metrics` (authenticated), both on the admin port.
