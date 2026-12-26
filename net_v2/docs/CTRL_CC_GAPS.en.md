> [Українська версія](CTRL_CC_GAPS.md)

# ctrl: CommonCommand 2/6/24 and debug commands from gs (2026-12-08)

Ported from original `ctrl` (`UENET::CommonCommand::Handle`, `UENET::DebugCommand::Handle`).

## CommonCommand from gs

| Command | Original | What Go ctrl does |
|---|---|---|
| 2 | `g2c_remote_message` | forwards the command verbatim to player `p1_64`'s line (if online) |
| 6 | `g2c_offline_robot` | offline hosting (see below), file `internal/ctrl/offline_robot.go` |
| 24 | `g2c_enter_chaos_maze` | if maze closed: `ChaosMazeEnter_Re` with code `1263`; if open: player leaves queues/platforms, picks a line with the gate world, `PlayerChangeLine` with reason `30` |

Commands `1` and `3` have empty handlers in the original server.

## Offline robot (command 6)

- `gs` enables robot mode and sends `p2_64 = 0`. `ctrl` marks the role as a robot; it is removed from any party (mode `3`) or instance queues.
- If the robot's client disconnects (or the `gate` link drops), `ctrl` does **not** send `PlayerOffline`: the role stays in `gs` and keeps playing. Account and role stay online in `ctrl` with `GateSID 0`.
- When hosting time (reputation `55`) expires, `gs` sends `p2_64 = 1`. The account is then kicked with reason `33`, and `PlayerOffline` with reason `1` is sent to the line.
- A new login into the same account kicks the robot just like a normal duplicate login.
- If the `gs` line disconnects, its robots are kicked by `ctrl` (reason `2`).
- Kicking from the admin panel also works on a clientless robot.
- Robot indicator (2026-12-08): in friends, enemies, temp friends, friend-add responses, and `GetExtraInfo`, the robot appears online with line `-1` (matching original; the client displays this as hosting).
- Server status (2026-12-08, `internal/ctrl/server_status.go`, matching `RawBroadcastStatus`): on logins/logouts, at most once per `10` s, `ctrl` computes `load = online * 200 / fake_max_player_num` (capped at `200`) and sends it to all gates in `AnnounceServerAttribute` (low byte of `Attr`). Logs `ctrl status online=…, fakemax=…, robotnum=…, load=…` (only when values change). Without `fake_max_player_num`, load remains `0` as before. The admin panel's "In game" card shows the offline robot count.

```
[CtrlServer]
fake_max_player_num = 3000
```

## Debug commands gs → ctrl (protocol 999)

`gs` sends these when debug is enabled on `gs` and a player invokes debug command `11` (`{u16 11, i16 tid, text}`). Any player can send this, so Go `ctrl` executes them only when enabled by config key:

```
[CtrlServer]
gs_debug_commands = 1
```

Disabled (`0`) by default. Every command is logged with prefix `ctrl[debug]` even when disabled.

| tid | What it does |
|---|---|
| 230 `type-pool` | debug `PlatformRegister` (`0 <= type <= 5`) on behalf of the player |
| 231 `tid` | cancel `TeamPlatform` registration with reason `0x87` (optional `tid`) |
| 232 | player leaves all platforms (queues) |
| 500 | `ArenaManager::DebugFreshSnapshot` (`centralcs` only: copies `8002` → `8003` preserving `Oldrank`) |
| 501, 502 | no-op (gates drop protocol 999) |
| 600 [`0`\|`1`] | `PvpLadderMgr::EnableDailyAwardDebug` (`0` disables, otherwise enables) |
| 601 [`mask`] | `IntimeTopMgr::FreshIntimeTop(mask)` (empty/`0` = hourly `0x04`) |
| 1001 `a-b-c` | sends `DBDebugCommand` `1001` with three integers to DB (Go DB currently only logs it) |
| 1002 `camp` | force player's guild into camp 1 or 2 without level/permission checks |
| 1003 `n` | camp week debug offset (`EndWeek` and `campWeeklyProcess`) |
| 1004 | `CentralCampManager::OpenServerClearCamp` (`centralcs` only) |
| 1005 | triggers immediate weekly camp reward (game ctrl only: mail + camp reset) |
| 1006 `camp-role` | `Camp::AddFreeRole` (or `camp` for the sending role) |
| 1007 `line-inst` | `CampInstanceManager::OnCampInstanceClose` (`centralcs` only, or `inst` alone) |
| 60013 `n` | `RoleInfo::DebugSetReturnStatus` (updates `OnlineRole.ReturnStatus`) |

`gs_debug_commands` can also be toggled at runtime from the admin panel ("Online" tab or `/ops`) without restarting `samnet`. The "Block player debug commands" toggle in the admin panel ("Online" tab) strips command `11` at `gate`. Admin-injected commands are not blocked.

## Same-IP auto trade ban (2026-12-10)

Ported from original `ctrl` (`ForbidAccountTrade`, `SyncRoleData::Handle`, `SyncRoleData::ForbidTrade`), file `internal/ctrl/forbid_trade_auto.go`. Controlled by the same keys as original:

```
[AntiCheat]
same_ip_account_max        = 10
forbid_trade_switch        = 1
no_auto_forbid_trade_start_hour = 20
no_auto_forbid_trade_end_hour   = 23
```

| Key | Default | What it does |
|---|---|---|
| `forbid_trade_switch` | 0 (off) | `1` = auto-ban enabled, `0` = disabled |
| `same_ip_account_max` | 50 | threshold of accounts from the same IP considered "too many"; `0` = `50` |
| `no_auto_forbid_trade_start_hour`, `no_auto_forbid_trade_end_hour` | 0, 0 | from this hour through end hour (inclusive, server local time) no new auto-bans are issued; `end <= 0` = no quiet window; `start > end` = overnight window |

Legacy server `gamesys.conf` files use the values shown above (`forbid_trade_switch = 1`, `10` accounts, `20–23` window), meaning auto-ban is **enabled** on them.

How it works (matching original):

- `gs` sends `SyncRoleData`. If `activity < 0`, VIP is `0`, and the switch is enabled, the account is tracked by login IP. Once `same_ip_account_max` accounts share an IP (including those already trade-banned), all unbanned accounts in that IP group receive a trade ban (type `102`) for `100000000` s.
- Additionally, if `click_punish` is sent by `gs` and the IP has more than `4` accounts, that player receives the ban immediately.
- The ban is saved to DB (`DBAddForbidAccountTrade`); after DB acknowledges, `ctrl` enforces it (mail attachments, auction, flowers).
- Any ban created before `2016-05-18` is cleared on `SyncRoleData`. If `auto_forbid` is off and `auto_permit` is on, the trade ban is lifted on the player's next `SyncRoleData`.
- The account leaves the IP group on logout.
- IWEB `ForbidAccountTradeSwitch auto_forbid=… auto_permit=…` toggles both switches until `samnet` restarts. `auto_permit` always starts disabled (no config key). Current state is visible in `IWEBExtView` (`auto_trade`).
- Go `gs` (`gogs`) currently sends `activity = 0`, so auto-ban does not trigger with it; with the original `gs`, it triggers normally.
