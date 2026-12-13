> [Українська версія](ADMIN_ROLE_TOOLS.md)

# Admin panel: character tools

Tab "Characters" → character inspector → "Move" section.

## Moving a character

- **Character online.** The admin panel sends debug command `2008` to `gs` (equivalent to typing `trans <world> <x> <z>` in-game) through the player's session in `gate`. `gs` resolves the world, snaps the character to ground (`World::GetValidPos`), and teleports them (`LongJump`).
  `gs` executes debug commands only when debug mode is enabled; otherwise it silently ignores them.
- **Character offline.** First an automatic DB backup is taken, then world, `x`, and `z` (`y = 0`) are written to `detail`. On login, `gs` snaps the character to ground itself (`World::PlayerGetValidPos` in `do_player_login`).
- While a character is logging in or switching lines, moving is rejected (`409`).
- The target world must be open on at least one line (sourced from line `WorldRegister` messages).
  The API accepts `force: true` to bypass this check.

API: `GET /api/roletools/worlds`, `GET /api/roletools/pos?role_id=`,
`POST /api/roletools/move {role_id, world_tid, x, z[, force]}`. Every move is recorded in the admin journal.

## Protecting against stale edits

"Currency" and "Rename" now reject requests when the character is online: `gs` holds the live character state in memory and would overwrite the database on save. An automatic backup is also created before these edits.

## Database backups

- `auto_<time>_<action>.sqlite`: created before any character edit from the admin panel, at most once every `10` minutes (edits within those 10 minutes are covered by the previous backup). Last `30` are kept.
- `daily_<time>.sqlite`: daily at `05:10` server time. Last `14` are kept.
- `db_<time>.sqlite`: created by the "Create backup now" button. Never auto-deleted.

Directory: `backup_dir` from `samnet` YAML (default `data/backups`). Backup listing and downloads are on the "Dashboard" tab.

## Player debug commands

While debug mode is enabled in `gs`, any player can send debug commands (`trans`, etc.). On the "Online" tab → "Block for players": this process's `gate` drops `gs` commands from players with IDs `10`, `11`, `331`, and `>= 1000` (all `gs` debug commands; normal commands end at `347`, plus `970` guild rename). Dropped commands appear as blocked in the "gs Commands" journal.

Admin commands (teleport/move) bypass this filter, so admin control continues working. The toggle is persisted in the DB (`meta` table) and restored when `samnet` starts. API: `GET/POST /api/roletools/gate-debug {block}`.

## GM commands and item mail (2026-12-08)

On the character page there is a "GM commands" card.

- **gs command** (`POST /api/roletools/gm`, `{role_id, cmd, args[]}`) works only for online characters. Through their `gate` session it goes to `gs` as a debug command, as if the player entered it themselves. Format: `u16 id` + `i32` per integer argument. `gs` executes it only with debug enabled and enforces exact payload size. The player debug-command block does not block this. Built-in presets (read from original `gs`):

  | id | Integers | Effect |
  |---|---|---|
  | 1987 | amount | gold (negative deducts) |
  | 10829 | amount | BindCash |
  | 1985 | amount | cash (`DebugAddCash`, for testing) |
  | 2003 | N | EXP for `N` levels above current (up to `150`) |
  | 2014 / 2015 | id | grant / remove title |
  | 10810 | id, seconds, bind | 1 item, with expiration (`0` = permanent) and bind (`0`/`1`) |
  | 10808 | from, to | 1 of each item ID in `[from, to)`, max `50` |
  | 1004, 1980, 2072, 1001 | — | clear PK, full HP/MP, VIP +1, return home |

  "Custom command" sends any ID from `241` to `65535` with up to `10` integers.
- **Item via mail** (`POST /api/roletools/item-mail`, `{role_id, item_id, count, title}`) works for offline characters too. System mail, item template read from `data_base` (same as IWEB `MailToPlayer`). Mailbox cap is `200` mails; an online player receives a notification.
- Both actions are logged in the admin journal.
