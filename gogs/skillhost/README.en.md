> [Українська версія](README.md)

# skillhost

Process that executes skills from the original C++ `gs` (`libskill.so`) for the `gogs` line. For protocol details and how it works, see [../docs/GOGS.en.md](../docs/GOGS.en.md), section "Combat, death, and respawning".

Files:

- `host.cpp` — server (TCP, single `gogs` client), players and monsters, `ObjectInterface` implementation for `libskill`, cast sessions matching `gs`.
- `abi.h` — `gs` types as seen by `libskill` (sizes and offsets verified against `gs` DWARF info).
- `wrapper.h` — `base_wrapper` (`gs` archive) with methods ordered to match the `gs` vtable.
- `gsimage.cpp` — maps the `gs` binary into memory to call its stat formulas.
- `items.cpp` — `gs` item system from the same image: equipped gear and its stats ([../docs/GOGS.en.md](../docs/GOGS.en.md), section "Equipping gear and stats").
- `reward.cpp` — experience, leveling up, and drops from `gs` tables ([../docs/GOGS.en.md](../docs/GOGS.en.md), section "Experience, money, and drops").
- `gen_stubs.py` — stubs for `gs` functions not yet implemented (return `0`; with `-v`, log their names).
- `build.sh` — build script: `LIBDIR=path/to/libskill.so sh build.sh`.

Run: `./skillhost -listen 127.0.0.1:29900 -gs path/to/gs [-v] [-single] [-skdebug] [-noitems]`. skillhost is two processes: the first one watches, the second one (`sk-worker` in `ps`) does the work and is started again within 1–2 s when it crashes (`guard.cpp`); `-single` turns that off (for gdb). Both `gs.conf` and `config/` must be located alongside `gs` (for gear, experience, and drops); `-noitems` disables the item system (kills will yield neither experience nor drops). `libskill.so` must be next to `skillhost` (rpath `$ORIGIN`) or in `LD_LIBRARY_PATH`.
