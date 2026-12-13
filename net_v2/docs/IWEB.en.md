> [Українська версія](IWEB.md)

# IWEB in net_v2

IWEB is the legacy `ctrl` admin port (XML over TCP) used by the website (`sam_v3` `src/Game/Iweb.php`) to mail items, look up characters, and issue bans and broadcasts. In `net_v2`, it is built directly into `samnet`.

## How to enable

The port is read from the same `ctrl` `gamesys.conf` as before:

```
[IWEBManager]
port    = 31800        ; 21800 on server1
address = 0.0.0.0

[Iweb_Config]
hint_text_file = ./hint_text.xml   ; optional
```

Requirements: `samnet` must run with `ctrl` **and** `db` in the same process (`-enable-db`, as currently on server 2). If `db` runs separately, IWEB does not start and logs that reason.

Items for mail are loaded from `base_data` (`data_base.bytes`) configured in `[GeneralServer]` of `ctrl`: this determines destination inventory bag and max stack size (matching `IWEBManager::LoadTemplate` in original). Unknown item IDs return `return="false" desc="invalid item"` without creating mail.

Log output: `samnet[iweb] listening on 0.0.0.0:31800 (items=4713)` and one log line per command.

## Commands

| Command | What it does |
|---|---|
| `MailToPlayer` | mail with item, gold, diamonds, EXP, reputation; two replies (accepted, then result); `mbox full` at 200 mails. Details below |
| `GetChar` | character data (`accountid`, `isdel` `是`/`否`, level, currency, ...) |
| `GetAccCharList` | account characters as lines `角色ID:.. 角色名称:.. 角色等级:..` |
| `GetAccID` | account by character ID or name |
| `AllLineRoleNum`, `LineInfo` | total online / per-line stats (`forbid` — whether line is closed) |
| `ForbidLine`, `AllowLine` | close / open line `line`: sends `GMSetUrgencyGameData {99, 1/2, line}` to all GS |
| `AddForbidTalk/Login`, `DelForbidTalk/Login` | character mute / ban (same storage as admin panel) |
| `GetRoleForbidChat/Login` | check if muted / banned and minutes remaining |
| `AddForbidAccount`, `DelForbidAccount` | account login ban (`ctrl` rejects all characters on the account) |
| `AddForbidAccountTrade`, `DelForbidAccountTrade` | account trade-ban flag |
| `QueryForbidRoles`, `QueryForbidAccounts` | ban lists (same format as original, 50 per page) |
| `Bull`, `LoopBull`, `StopLoopBull` | chat announcements (system channel) |
| `QueryRoleInfo` | character currency and item counts for `item_info="tid,num;..."` (reply `item_info="tid,count;"`). Matches original: returns `player online!` if online |
| `GetServerInfo`, `ConfirmServerInfo` | cluster/game ID; verifies `cluster_id` + `game_id` (else `server info error`) |
| `DeductRoleAward` | deduct `cash`, `bind_cash`, `money`, and `item_info="tid,num;..."` from offline character (below) |
| `QueryChargeAndVipLevel` | `charge_amount` (`cash_add` of `account_id`) and `vip_level` from `VIP_CONFIG` |
| `AddTimeMail`, `DelTimeMail`, `QueryTimeMail` | scheduled/timed mail (below) |
| `ForbidNpc`, `ForbidTask` | sends `GMSetUrgencyGameData {1 or 2, 1, id}` (`npcid` / `taskid`) to all GS; cannot be lifted by command (same as original) — requires GS restart |
| `FuncSwitch`, `GetFuncSwitch` | `func` bit of `ctrl` feature mask: `switch` `1` enables, `0` disables; `gate` and GS immediately receive the updated mask. `func_forbid_mask` sets numeric mask |
| `NewActivityAlgorithm`, `SetFightValueActThreshold` | sends `GMSetActivityAlgorithm {algorithm > 0}` / `GMSetFightValueActThreshold {fight_value}` to all GS |
| `SwitchWorldCtrl` | to GS of line `line_id`: `GMSwitchWorldCtrl {world_tid, ctrl_id, active}` |
| `ForbidC2SProto`, `EnableC2SProto` | `gate` blocks / allows client protocol ID `proto` |
| `ForbidC2SCmd`, `EnableC2SCmd` | `gate` blocks / allows `gs` command ID `cmd` (first 2 bytes of `LineData`). Both lists reset when `samnet` restarts, matching original `gate` |
| `QueryMailWholeServer`, `StopMailWholeServer` | `state="1"` while a server-wide broadcast mail is running; stop it |
| `SetForbidInfo` | sets `forbid_trade_cash_sell` in DB (same toggle as `/ops`) |
| `ShutDownServer` | shutdown countdown (below) |
| `ModifyAuctionLimit`, `SetPlayerLimit` | values are stored (`IWEBExtView` in `ctrl`), though `net_v2` does not enforce what they govern (per-role auction price limits, login queue) |
| `ForbidAccountTradeSwitch` | `auto_forbid` / `auto_permit` (integer > 0 = yes, omitted = no) toggle same-IP trade auto-ban until restart, matching original (see [CTRL_CC_GAPS.en.md](CTRL_CC_GAPS.en.md), section "Same-IP auto trade ban") |
| `SetMailAttachLimit` | no-op command **without a response** in original; matched here |

All ban actions are logged in the admin panel journal (actor `iweb (site)` / `iweb (сайт)`).

## MailToPlayer in detail (2026-12-07, matching original ctrl)

- `playerid` — single ID or comma-separated list (up to `1200`). First reply is "accepted", followed by one reply per role.
- `playerid="-1"` — mail to the entire server (same broadcast mechanism as `/ops`); `"-2"` — entire server filtered by level: `itemid` = min level, `itemnum` = max level (no item attached); `"-3"` — roles currently online or logged out less than an hour ago. Sends two replies: start and completion.
- `mailtid` — `SYSTEM_MAIL_CONFIG` template from `data_base` (template items, gold, diamonds, EXP); subject and body come from the request, other request attachments are ignored. Unknown template — sends title and body only (matching original).
- `reputation_id` + `reputation` (when `exp` = 0): reputation reward; DB sends it to GS as `ReputationInfo` (mail attribute `0x40`) instead of EXP.
- `attachvipexp` is only used by original `ctrl` for timed mails; ignored here too.

## DeductRoleAward (matching `Handle_IWEBReqQueryDeductRoleItem` in gamedb)

- Offline characters only (`player online!`), because `gs` would overwrite changes on save.
- Everything is validated first: `cash` ≤ available diamonds and ≤ `cash_add + cash_sell`, gold, bound diamonds, every item (bag resolved from `data_base`; unknown items skipped). If anything is insufficient, nothing is deducted and it replies `return="false" desc="未找到相关记录"` (original's generic DB error reply), logging the exact cause (`cash not enough`, etc.).
- Diamonds are deducted from `cash_add` first, remainder from `cash_sell`. Items are deducted across stacks in order; empty stacks are removed.
- An automatic DB backup is taken before deduction (`auto_*_iweb_deduct.sqlite`, same as admin panel edits).

## Timed mails (AddTimeMail)

- Same attributes as `MailToPlayer` plus `time` (Unix send timestamp). Timestamp in the past returns `time out`.
- Every second, due mails are dispatched like regular `MailToPlayer` (including `playerid="-1"` for whole-server mail).
- Original kept the queue in memory only; here it is also stored in DB `meta` (`iweb.time_mails`), so restarting `samnet` does not lose pending timed mails.
- `DelTimeMail index` — 0-based list index. `QueryTimeMail` returns `count` and `desc`: original concatenated fields without separators, so here each mail is formatted as
  `index|time|title|mailtid|itemid|itemnum|bindcash|money|exp|cash|attachvipexp|role_count;`.

## ShutDownServer (original's GMRestartServer)

- `left_time` seconds countdown; every `interval` seconds players receive `ShutDownServerHint` from `hint_text.xml` (`$keySHUT_DOWN_BROADCAST$param%d`, client substitutes localized text).
- Login closes when ≤ `forbid_login` or ≤ `10` seconds remain: `AccountLogin` returns code `5`.
- At zero, all GS receive `GMShutDownServer` (`gs` saves players and exits).
- Original `ctrl` terminated itself afterward. `samnet` **does not exit** (it also runs DB, `gate`, and admin UI): logins remain closed until `samnet` is restarted. Countdown cannot be canceled (same as original).

## Not implemented yet

- Account trade bans are stored and listed, though `gs` does not enforce them yet.
- `SetPlayerLimit` and `ModifyAuctionLimit` are only stored (see table).
- Line closures are remembered by `ctrl` only until restart, and by `gs` until its restart (matching original).
- No password on the TCP port, same as original: restrict access externally via firewall to the website's IP only.
