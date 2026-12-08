# VIP level of the house after a top-up (2026-12-08)

Original: gamedb calls RPC `CtrlVipLevelChange` (1546) on ctrl after a top-up
with `CalcVipLevel(cash_add + reputations[63])`:

- `AddCash::Handle` when `cash != 0` (role = `AddCash.roleid`);
- `HestiaAwardCashAndVIP`;
- debug AddCash (Go DB only logs `DBDebugCommand`, not ported).

`CalcVipLevel`: VIP thresholds from `DBTemplRegister.vip_config`, zero entries
skipped, counted while `need <= value` (signed int compare), stops at the first
larger one.

ctrl (`CtrlVipLevelChange::DoRequest`): the role's own house (statu 2) with a
lower level gets the new level and `SyncSingleHouseInfo` to the home line; the
answer is `{0, world, house}`. A house locked by a running DB update answers
`0x125` with `-1/-1`; anything else `{0, -1, -1}`. gamedb resends a call with
no answer after 15 s (net_v2: at most 20 sends).

The original gamedb writes the level into the `house` table only for `0x125`
with a house index, which ctrl never sends, so the level lived only in the
ctrl cache until the next house change. net_v2 writes it whenever ctrl names
the house (owner and lower level checked), so it survives a ctrl restart.

Code:

- `internal/handler/vip_house.go`: `calcVipLevel`, `sendCtrlVipLevelChange`,
  timeouts, `HandleRPCResponse`; hooks in `billing_gm.go` (AddCash) and
  `hestia_bind.go` (HestiaAwardCashAndVIP).
- `internal/gnetsrv/rpc_response.go`: optional `RPCResponseHandler`; before
  this, gnetsrv dropped every RPC response that reached the DB server.
- `internal/ctrl/home_vip.go`: `handleDBRPCExt` (hook in `server.go` onDBRPC),
  `homeVipLevelChange`.

Logs: DB `CtrlVipLevelChange: role=... vip=...`, ctrl
`ctrl[home] CtrlVipLevelChange role=... -> ret=... world=... house=...`.
