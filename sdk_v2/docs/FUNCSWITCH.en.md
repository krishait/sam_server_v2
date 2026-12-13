> [Українська версія](FUNCSWITCH.md)

# Function switch (`funcswitch.xml` → `SyncFunctionSwitch` 502)

Legacy `billing` read `funcswitch.xml` (`FunctionSwitch::LoadFromFile`) and sent `SyncFunctionSwitch` to every `ctrl`. Internally it carried a `map<string, vector<pair<int,int>>>`: group → list of `(tag, value)`.
`ctrl` selected the group from `gamesys.conf` `[CtrlServer] func_switch_group` and built a feature bitmask: bit `tag` is set when value is `1`. Both `gate` (`AnnounceServerAttribute`) and `gs` lines (`FunctionSwitchNotify`) receive this bitmask.

Previously `billing` v2 sent raw XML, which `ctrl` could not parse. Now it sends the same map (`internal/funcswitch`).

## File format

```xml
<FunctionCtrl>
  <FunctionGroup name="default">
    <function name="CashConfirm" tag="0"> 0 </function>
    ...
  </FunctionGroup>
  <FunctionGroup name="Androd"> ... </FunctionGroup>
</FunctionCtrl>
```

- Values must be `0` or `1` only.
- The `default` group must list all functions. Other groups inherit missing functions from `default`.
- A function's `tag` must match across all groups. Duplicates or missing `name`/`tag`/value are rejected with an error, matching the legacy service.
- Comments may be GBK-encoded (stripped before parsing).

## How to enable

1. Copy `funcswitch.xml` from legacy billing (`server_old\SDK\billing\funcswitch.xml`) next to `billing.yaml`.
2. In `billing.yaml`: `send_funcswitch: true` (path: `funcswitch_xml`). `billing -check` validates this file too.
3. In `ctrl`'s `gamesys.conf` (`samnet`), section `[CtrlServer]`: `func_switch_group = default` (or another group from the file). The default value is `FUNCTION_GROUP`, as in legacy `gamesys.conf`. Since no such group exists in the file, `ctrl` logs `cannot find function group` and keeps the mask from config — matching original behavior.

The `default` group in the legacy file produces mask `0x74cfe`. This matches `samnet`'s built-in default, so enabling it with `default` changes nothing until the file is edited.

After editing the file: send `SIGHUP`/`SIGUSR1` (same as for `Charge.xml`). If the list changed, `billing` pushes it to all connected `ctrl` instances, which propagate the updated bitmask. A broken file is ignored: the previous list stays active and `BillingServer::loadFunctionSwitch, failed` is logged.
