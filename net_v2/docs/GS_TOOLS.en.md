> [Українська версія](GS_TOOLS.md)

# Tools for gs: command spec, journal, bot

Foundation for working with C++ `gs` running as-is behind Go `gate`. Nothing in `gs` itself changes: everything operates at the `gate` layer (`LineData` between client and `gs`).

## 1. gs command specification — `internal/gsproto/gs_spec.json`

Every player↔`gs` command inside `LineData` starts with a `u16` command ID (little-endian) followed by packed fields without alignment, also little-endian.

| Direction | Commands in gs | Documented | Source |
|---|---|---|---|
| player → gs (C2S) | 343 IDs | 257 | 235 from `gs` debug info (`C2S::CMD::*`, exact sizes), 22 from client code |
| gs → player (S2C) | 667 IDs | 371 | from `UnMarshal` of client classes `UEGSS2C*` |

Undocumented entries are IDs unused by the client (no class or struct). For those, the journal displays raw bytes (hex).

Comparing C2S "what gs reads" against "what client sends" revealed 5 discrepancies (possibly real client bugs):

- `move_item` (15): `gs` reads `src`/`dest` as `u16`, client sends `u8` (7 bytes instead of 9).
- `destroy_item` (23): `gs` reads `type` as `i32`, client sends `tid` as `u16`.
- `equipsoul_decompose` (211): client uses `index` `i16` + `tid` `u32`, `gs` uses `u16` + `i32` (same total size).
- `service_serve` (7) and `task_notify` (55): client has polymorphic subclasses, `gs` reads a generic buffer — expected.

Go package `internal/gsproto`:

```go
m := gsproto.Decode(gsproto.C2S, data)       // id, name, fields in order, rest/err
b, _ := gsproto.Default().Encode(gsproto.C2S, "cast_skill", map[string]any{"skill_id": 9, "target_id": id})
```

Arrays, strings (UTF-16), nested structs, and `if`/`switch` branches (such as `task_var_data` by `reason`, `npc_info` by `state` bits) are supported. Only `unmarshal_String` (3 commands: `league_rename`, `player_rename`, `receive_flowers`) is unsupported — the journal displays trailing bytes in hex.

### How to update the spec (after client or gs changes)

```sh
pip install pyelftools
cd net_v2/tools/gs_spec
python3 gsdwarf.py  /path/to/gs  work/gs_dwarf.json
python3 cs_wire.py  work  C:/sam/Sword_And_Magic_Legacy/Assets/Scripts/Assembly-CSharp
python3 gen_gs_spec.py work C:/sam/Sword_And_Magic_Legacy/Assets/Scripts/Assembly-CSharp ../../internal/gsproto/gs_spec.json
cd ../.. && go test ./internal/gsproto/
```

`gen_gs_spec.py` prints the list of `gs`↔client mismatches. `TestCountRefsResolve` verifies that every array references a previously read count field.

## 2. Gate command journal + "gs Commands" page

`gate` writes commands to a separate SQLite file (`data/gslog.sqlite`) asynchronously: `gate` never blocks on disk I/O; if the queue overflows, records are dropped and counted (`dropped` in stats). Decoding happens on view, so updating `gs_spec.json` immediately applies to historical records as well.

Enable in `samnet` YAML:

```yaml
gslog:
  enabled: true
  path: data/gslog.sqlite
  keep_days: 7          # older records purged hourly
  skip_c2s: [1]         # omit player_move by default (very frequent); [] = record all
  s2c: false            # all gs→player commands are very verbose; enable briefly only
  s2c_cmds: []          # specific S2C IDs to always record
  multicast: false
  watch_roles: []       # record everything in both directions for these RoleIDs
```

or with CLI flag `samnet ... -gslog data/gslog.sqlite`.

What is recorded: every player→`gs` command (timestamp, `gate`, `line`, `RoleID`, `sid`, bytes), including commands blocked by `gate` (`forbid`) marked as blocked. `gs`→player commands follow the settings above.

In the `samnet` admin panel under **"gs Commands"**:

- search by `RoleID`, direction, commands (comma-separated IDs or names: `9, cast_skill`), text in decoded fields, time range; "Older" loads the next page;
- "Top per hour" — most frequent commands and how many characters sent them (with `RoleID` — per character to spot spam/bots);
- "Record all for RoleID" — toggle full bidirectional capture for a suspicious character without restart (persists until `samnet` restarts);
- "Bot script" — export the character's commands in a format ready for `gsbot` replay;
- "Decode raw bytes" — paste hex and inspect fields.

API: `/api/gslog`, `/api/gslog/top`, `/api/gslog/watch` (`POST`), `/api/gslog/export`, `/api/gslog/raw`, `/api/gsspec`, `/api/gsdecode` (protected by the same admin password).

## 3. Bot — `cmd/gsbot`

Headless client: logs in through `gate` like a real client (`Challenge` → `CommonResponse` → `KeyExchange` → `RoleList` → `SelectRole` → `EnterWorld`) and sends `gs` commands by spec name. Verified by tests against Go `gate` with mocked `ctrl` and `gs` (`internal/gsbot/bot_test.go`). Not yet run against live C++ `gs`.

```sh
gsbot -gate 127.0.0.1:29000 -uid test1 -token TOKEN [-role 0] [-line 0] -script bot.txt -show none
```

`-token` is the token sent by the client; when `ctrlext` is in `enforce` mode, a valid site-signed token is required (or use a test server with `ctrlext` in `log` mode).

Script example:

```
# comment
wait 2s
move 120.5 15 340.25
send cast_skill {"skill_id": 9, "target_id": 0}
raw 0400
logout
```

Replay a recorded session: `gsbot ... -replay replay_123.txt` (file exported from admin panel, lines `<ms since start> <hex>`). Received `gs` commands print to stdout as JSON (`-show all|none|name,name`).

Use cases: smoke-testing core actions (login, move, skill, logout) after updating `gs`/data, multi-bot load testing, and reproducing bugs from recorded sessions.
