Generators for `internal/gsproto/gs_spec.json`. See [GS_TOOLS.en.md](../../docs/GS_TOOLS.en.md) ([Українська](../../docs/GS_TOOLS.md)), section 1, for usage.

- `gsdwarf.py` — C2S/S2C command structs and enums from `gs` DWARF debug info.
- `cs_wire.py` — parses the client's decompiled `UEGSC2S*`/`UEGSS2C*` Marshal/UnMarshal code.
- `gen_gs_spec.py` — merges both (C2S layout from `gs`, S2C from client) and reports `gs`/client mismatches.
