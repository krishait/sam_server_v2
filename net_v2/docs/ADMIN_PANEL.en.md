> [Українська версія](ADMIN_PANEL.md)

# samnet web panel: live server

The panel listens on `admin_listen` (default `127.0.0.1:31403`) over an SSH tunnel.
The new tabs work when `samnet` runs together with `ctrl` (single process).

## Telemetry (Dashboard)
- Background ring-buffer sampler (`GET /api/telemetry`, every 10 s, up to 360 samples = 1 hour).
- Zero-CDN embedded SVG charts: online players & offline robots, RPC calls/sec & errors/sec, Go heap memory (`HeapAlloc`) & goroutines.
- Live `ctrl` subsystem counters strip (lines, gates, teams, matchmaking queues, auctions, red packets, couples, arena roles, camps).

## Online & Cluster Management
- Who is currently in game: line, level, VIP, account, IP, session uptime.
- Player counts per line and `ctrl` connection states: `db`, `billing`, `hestia`, `cross`.
- Cluster lines management table: load bar, hosted world count, line filter, quick line announcement, and "Kick Line" (`POST /api/live/kick-line` with `confirm: true`).
- Cluster quick actions: runtime `gs_debug_commands` toggle (`POST /api/ops/gs-debug`), restart notice shortcut, and "Kick All Players".
- "Kick" closes the player's session (client sees `kicked`).

## Operations (`/ops`)
- Cluster maintenance & debug triggers (`POST /api/ops/cluster-action`): refresh top snapshots (601), camp weekly reward (1005), clear central camps (1004), refresh arena snapshot (500), toggle PvP ladder daily award debug (600), camp week offset (1003).

## Announcements
- Broadcast a chat line to all lines or a single line, using "System" (`7`) or "Announcement" (`6`) channel.
- Can be scheduled for a specific time and repeated every `N` minutes for a specified number of times.
- Scheduled announcements are stored in the database (`admin_announce`) and survive restarts.

## Bans & Mute
- Types match original `ctrl`: `100` — login ban, `101` — chat mute.
- Applied in "Characters" → character inspector, per single character or across all characters on the account.
- Login ban: an online player receives a ban notice and is disconnected after `1.5` s; new logins are rejected.
- Mute takes effect immediately without relog (`gate` blocks chat until expiration).
- "Bans" tab — all active restrictions with an "Unban" action.
- Stored in `RoleBase.Forbid` (same as in-game) and in the `roleforbid` index.

## Top-ups
- Every `AddCash` attempt from `billing` is logged in `log_addcash` (retained for 1 year).
- Results: `0` — credited; `-19` — `sn` mismatch (new account check or duplicate); `-18` — overflow; `-1` — DB error.
- History is also visible in the character inspector.

## Journal
- Every change made from the panel (ban, mail, currency, rename, kick, announcement, transfer, backup, ...) is written to `admin_journal`: timestamp, actor (Basic auth username), IP, request body, success status.
