> [Українська версія](HESTIA_TEST.md)

# Hestia v2: recording game events

The new `hestia` accepts `ctrl` connections on `127.0.0.1:34567`, decodes every message, and appends one JSON line per event to `events/events-YYYY-MM-DD.jsonl`. Files live beside the binary and are retained for `14` days. The service sends nothing back to the game by default, so it cannot disrupt gameplay.

## Running

1. Replace the binary in `/data/SDK/hestia_v2/` with the new one and run `chmod +x hestia`.
2. If old `hestia` is still running on port `34567`, stop it: `servman` → option `5`, or `killall /data/SDK/hestia/hestia`.
3. `servman` → `16` → `14`: start.
4. `ctrl` reconnects to `hestia` automatically within a few seconds. No need to restart game servers.

Verify:
- `servman` → `16` → `16`: connected servers and per-type message counts;
- `servman` → `16` → `17`: last 20 events.

## 24-hour soak actions

To observe all event types during a 24-hour run, perform in-game:
- create a character, rename it, delete a character;
- log in, gain a level;
- buy a top-up pack via the website.

Then share `events-<date>.jsonl` from `/data/SDK/hestia_v2/events/` or copy it to `C:\sam\server\data\SDK\hestia_v2\events\`.

The file contains account and role IDs, never passwords or tokens.

## Testing reward mail (`HestiaAwardNotify`)

`hestia` can ask `ctrl` to send a template mail with attachments to a role. Disabled by default.

1. Start `hestia` with the flag enabled:
   ```
   cd /data/SDK/hestia_v2
   kill $(pgrep -f "hestia -listen")
   setsid nohup ./hestia -listen 127.0.0.1:34567 -log ./hestia.log -allow-award >/dev/null 2>&1 &
   ```
2. Send mail (on the server, from `127.0.0.1` only):
   ```
   curl -H 'X-Requested-With: cli' -d '{"cluster":1,"roleid":ROLE_ID,"mail_tid":7998,"item_tid":4223,"item_num":1,"money":1000,"bind_cash":10,"exp":0,"cash":0}' http://127.0.0.1:34568/award
   ```
   - `mail_tid` — mail template from `data_base`. `ctrl` itself uses templates `7998`, `8023`, and `10449`. If the template does not exist, `ctrl` skips sending the mail.
   - Attachments: `item_tid` and `item_num` (item), `money` (gold), `bind_cash` (bound topazes), `exp` (EXP), `cash` (topazes).
3. Check in-game mailbox. Then restart `hestia` without `-allow-award` (`servman` `16` → `15`, `16` → `14`).

## Web test page (since 01.12)

On the same status port (`127.0.0.1:34568`), a web UI is available: connected `ctrl`s, message counters, last `1000` events with filter, and a test mail form.

1. Start with a password (works without a password too, and port is bound to `127.0.0.1` only):
   ```
   cd /root/SDK/hestia_v2   # or your hestia_v2 directory
   HESTIA_PASSWORD='your_password' setsid nohup ./hestia -listen 127.0.0.1:34567 -log ./hestia.log -allow-award >/dev/null 2>&1 &
   ```
   Username is `admin` (override with `-user`). Without `-allow-award` the mail form is disabled while everything else works.
2. Open an SSH tunnel from PC: `ssh -L 34568:127.0.0.1:34568 root@VPS_IP`
3. Open in browser: http://127.0.0.1:34568/page
4. Clicking an event in the table populates the role ID and cluster into the form. "Send" dispatches `HestiaAwardNotify` to that cluster's `ctrl`.

Restart `hestia` without `-allow-award` once testing is done.
