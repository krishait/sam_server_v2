> [Українська версія](GOGS.md)

> The go-gs code now lives in the `gogs/` folder (a separate Go module `samnet/gogs`, importing shared packages from `../net_v2`): `internal/gogs`, `cmd/gogs`, `skillhost`. Paths `internal/gogs`, `cmd/gogs`, and `skillhost` below are relative to `gogs/`. `gamedata` and `gsbot` remain in `net_v2`.

# Section 4: gamedata, gsbot, go-gs (2026-12-06)

## gamedata (internal/gamedata, cmd/gamedata)

Reads `gs` game data without running `gs`:

- `data_base.bytes`: all 164 data types (`DATA_TYPE`), fields extracted from `gs` DWARF debug info (`internal/gamedata/schema.json`, generator `tools/gamedata/gen_schema.py`). Entries are read by field path: `Int("item_common.pile_num_max")`, `Str("name")`, `Float("arr[2]")`.
- Map `objgen.bytes`: NPC, mine, and controller areas.
- `gs.conf` / `extN.conf`: config keys and line world lists.
- `tasks.bytes`: header only (versions, task count). The tasks themselves (`libtask` stream) are not parsed.

```
gamedata -base config/data_base.bytes -types
gamedata -base config/data_base.bytes -dt MONSTER_CONFIG -id 23112
gamedata -base config/data_base.bytes -find 23112
gamedata -objgen config/j17/objgen.bytes
gamedata -conf game/ext1.conf
gamedata -tasks config/tasks.bytes
```

## gsbot: new scenario commands

`chat <text>`, `select <id>`, `hello <npc id>`, `skill <id> [target]`, `inventory [location]`, `property`, `state` (what the bot sees: itself, nearby objects, inventory, `gs` command counters).

## go-gs: gs line in Go (internal/gogs, cmd/gogs)

A skeleton to verify that a `gs` line can be implemented in Go alongside the legacy C++ lines. It speaks the original `gs` protocols:

- `LineRegister` to `ctrl` (`LineHub`) and to each `gate` (`LineServer`); data versions must match the C++ lines, otherwise `gate` rejects it;
- `PlayerLogin` from `ctrl` -> `GetRole` from `db` (detail only) -> `PlayerLoginRe`;
- client commands via `C2SLineData` / `S2CLineData`: `self_info`, `self_info_00`, `player_enter_slice`, `object_move`, `object_leave_slice`;
- grid-based AOI: players in the same world see each other within `view_radius`;
- `PlayerOffline` -> (`PutRole`, if `save_roles: true`) -> `PlayerOfflineRe`.

There are no NPCs, items, skills, quests, or combat yet: this is not a full game server.

Safe default settings:

- `save_roles: false`: role position is not written to the database;
- `register_worlds: false`: `ctrl` does not know this line's worlds, so it will not route players here during world switches.

The line is visible in the line list (`gate` does not allow selecting a hidden line), so a test server player can log onto it and see an empty world.

### Running on server 2 as line 6

`gogs.yaml`:

```yaml
line_id: 6
line_name: Go6
player_limit: 50
ctrl_addr: 127.0.0.1:31300        # [LineServer] from ctrl's gamesys.conf
db_addr: 127.0.0.1:<db port>
gates:
  - {id: 1, addr: 127.0.0.1:<gate LineServer port>}
data_data_version: 229089          # matching server 2 C++ gs lines
data_struct_version: 1
task_data_version: 231332
task_struct_version: 101
default_world: 1
view_radius: 60
save_roles: false
register_worlds: false
```

```
gogs -config gogs.yaml            # logs status every minute (-status 0 disables)
```

Bot verification: `gsbot ... -line 6`, then `state`, `move ...`. Two bots nearby see each other.

Test: `go test ./internal/gogs/` launches `db` + `ctrl` + `gate` (all Go) + `go-gs` and two bots: login, seeing each other, movement, leaving view range, logout, and saving position.

### Line switching (2026-12-08, `internal/gogs/changeline.go`)

After the first run on server 2 (character spawned under the map, returning to a normal line only worked via reconnect):

- **Login.** Matches the original `gs`: on `PlayerLogin` with `login_type` 0 (normal login and manual line change), coordinates are taken from the role in the DB (C++ `gs` saves the role before switching). World and coordinates from `PlayerLogin` are used only for other types (`4` — world switch, etc.). On manual line switch `ctrl` sends empty coordinates, which previously caused the character to spawn at `(0, 0, 0)`. `gogs` has no terrain heightmap check here: a zero Y height in the same world is taken from the DB. The log shows where coordinates came from: `logged in at world W (x y z) type T from db|ctrl`.
- **Logout / Exit.** `PlayerChangeLine` (140) from `ctrl`: the player leaves the world (role is saved only when `save_roles: true`), `ctrl` receives `PlayerChangeLine_Re` `{0, role, sid, new_line, pos_and_world_from_ctrl, reason}`. For instance-entry reasons (`2, 5, 8, 10, 12, 14, 16, 19, 21, 23, 25, 29, 30`), `aux_data = {world, x, y, z}` of the spot the player left from. Previously there was no response, so `ctrl` waited and the client only exited via reconnect.

### NPCs and monsters, stage 1 (2026-12-08, `internal/gogs/npc.go`)

The line spawns NPCs and monsters from the original map data and shows them to nearby players. They stand still: movement, combat, death, and respawning are not implemented yet at this stage.

Settings in `gogs.yaml` (without `gs_conf`, NPCs are disabled):

```yaml
gs_conf: /data/server2/game/gs.conf        # worlds (World_XX: tid, path), data filenames
gs_ext_conf: /data/server2/game/ext6.conf  # [SpawnController] disable for this line
gs_data_root: /data/server2/config         # data_base.bytes and map folders (j2/, j3/ ...); without it, path from gs.conf
```

Matches original `gs` (`World::InitObjGen`, `SpawnerManager::LoadNPC`, `BaseSpawner::SetRegion`):

- A world map is loaded when the first player enters it: `objgen.bytes` (spawns) and `heightmap.bytes` (terrain height).
- First area generator type: `2` — service NPC (`NPC_CONFIG`, level and faction from `id_src_monster`), `1` — monsters (`MONSTER_CONFIG`). Type `0` (monster packs) is not spawned yet.
- An area with a controller spawns only if the controller is active at startup (`Actived`) and its `cid` is not in `[SpawnController] disable`. Scripts, policies, quests, regions and mines switch controllers during the game (2026-12-22, `spawner.go`, `mobscript.go`). Scheduled controllers (world bosses, etc.) do not work yet.
- Position: area = `pos ± ext/2`. Type `0` — random `x`/`z` and terrain height + generator `fOffsetTrn` (zero-size point uses file height), type `1` — random point inside the box.
- NPC ID: `0x01 << 56 | world << 40 | index`. Facing: `atan2(z, x) * 128/π` of area direction.
- Client receives `npc_info_list` for NPCs entering `view_radius`, and `object_leave_slice` for those leaving. On `select_target`, the line replies with `select_target` and `npc_info_00` (`HP = hp * hp_factor`, at least `hp_min` from `MONSTER_CONFIG`). `query_npc_info` receives `npc_info_list`.
- A player with missing height (`y = 0`) is placed onto the terrain heightmap.

Logged on first world entry: `world W (jN/): K NPCs and monsters; not spawned: [...]` (how many areas were skipped and why). Per-minute status shows `npc_worlds` and `npcs`.

Real-data test: `GOGS_GS_CONF=.../server2/game/gs.conf GOGS_GS_DATA=.../server2/config GOGS_GS_EXT=.../server2/game/ext6.conf go test ./internal/gogs/ -run NPCRealData -v`.

### Location transitions (2026-12-08, `internal/gogs/transport.go`)

On line 6 you can travel between locations (world map, auto-transition to another map). Client sends `transport` `{world, point_id}`, and `gogs` does the same as original `gs` (`PlayerImpl::Transport`, `World::PlaneSwitch`):

- Arrival point — `<transPoint id=...>` of the world from `InstanceInfoConfig.xml` (`gs.conf` `[Script] scene_xml_cfg`, relative to `gs.conf`; if not found there, checked in `gs_data_root`, then `../config`). The exact point ID is required, just like in `gs`.
- Position = point + random direction × `radius`, height = point height + `0.05`.
- World must be type `1` in `gs.conf` (regular open-world location). Otherwise, or if the point does not exist, the client receives `transport_re` `0x17` (same as `gs`). Worlds `5, 7, 15, 16, 54` have no points in the file, so transitions there fail in the original server too.
- On success: `transport_re` `0`, then `object_notify_pos` `{x, y, z, dir, inst_id = new_world, reason = 1}`. Client loads the new world scene. Players in the old world receive `object_leave_slice`, players in the new world receive `player_enter_slice`, and NPCs of the new world are sent anew.
- `gogs` accepts all type `1` worlds from `gs.conf` directly and does not ask `ctrl` to move the player to another line.

No separate key in `gogs.yaml` is needed: `gs_conf` (and `gs_data_root`) is enough. Logs print: `transport: N worlds in gs.conf, M landing points in ...` on startup and `role R transport world A -> B point P (x, y, z)` on each transition. Status counts `transport.ok` and `transport.refused`.

Real-data test: `GOGS_GS_CONF=.../server2/game/gs.conf GOGS_GS_DATA=.../server2/config go test ./internal/gogs/ -run TransportRealData -v`.

### NPCs and monsters, stage 2: wandering (2026-12-09, `internal/gogs/npc_move.go`)

NPCs and monsters patrol around their spawn point just like in C++ `gs` (`AIPolicy`, `RestTask`, `NPCCruiseSession`):

- Only entities with `patroll_mode` ≠ `0` in `MONSTER_CONFIG` wander (service NPCs look up their monster via `NPC_CONFIG` `id_src_monster`). Others stand still, same as original when out of combat. On server 2 data, 53 of 176 wander in `j2`, 22 of 232 in `j3`, and 1 of 66 in `j7`.
- Radius — `patroll_range` (`4` m if `<= 0.1`), speed — `walk_speed` m/s. NPCs with zero speed do not move.
- 1-second heartbeat. An NPC moves only while at least one player sees it. `cruise_timer` (`0..31`) allows a walk when it reaches `0` or `15`, i.e. roughly once every 16 s. A walk picks a random integer-meter point inside the square `spawn ± radius`, step `walk_speed` m/s, max 8 steps. After each walk there is a 10% chance to immediately start another.
- Client receives `object_move` `{id, x, y, z, flags, use_time, speed, face_dir}` per step: the first step has `use_time` `0` and flags `0x10`, subsequent steps have `use_time` `1000`. Stopping sends `object_move` with flags `0x20`. `speed` = `walk_speed` × `256`.
- Height: terrain (`heightmap.bytes`) + generator `fOffsetTrn` for terrain-placed NPCs. Other NPCs keep their spawn height (`gogs` has no navmesh).

Not yet done: `objgen` generator paths (`bezier.bytes`, ~20 generators per map). Combat, death, and respawning are below.

Real-data test: `GOGS_GS_CONF=... GOGS_GS_DATA=... GOGS_GS_EXT=... go test ./internal/gogs/ -run WanderRealData -v`.

### Combat, death, and respawning (2026-12-09, `internal/gogs/combat.go`, `npc_combat.go`, `skillhost`)

Skills are executed by the original C++ `gs` library `libskill.so`. Instead of rewriting it, a separate C++ process **skillhost** (`skillhost`) loads the exact `libskill.so` and implements the `gs` functions it calls (`ObjectInterface`). Stat formulas (`property_policy`, `PlayerTemplate::_BuildPlayerProp`, `active_prop::GenHPandMP`) are called directly from the `gs` binary's machine code (mapped into memory), so they match `gs` identically. `gogs` remains pure Go and talks to `skillhost` over local TCP.

Running on the server (Linux, alongside `libskill.so` from `server2/game`):

```
cd /data/server2/game          # contains libskill.so and gs
./skillhost -listen 127.0.0.1:29900 -gs ./gs
```

Flags: `-v` logs every cast, hit, and unimplemented `gs` stub function; `-skdebug` enables `libskill`'s own debug messages. In `gogs.yaml`:

```
skill_host: 127.0.0.1:29900   # empty = combat disabled
```

Startup order does not matter: `gogs` reconnects automatically and re-sends profession data and online players after reconnecting. One `skillhost` serves one `gogs` line.

How it works:

- On connect, `gogs` sends profession data (`CHARACTER_PROF_CONFIG` → `PlayerTemplate::prof_data`, like `PlayerTemplate::_LoadDataFromDataMan`).
- A player is registered as soon as the client enters the world: profession, level, HP/MP, and role skills (`SkillData`; if empty, innate profession skills). `skillhost` sends `skill_data` to the client, and `gogs` sends `self_info_00` with real HP/MP.
- Nearby monsters are registered when the player selects a target or casts (`NPCTemplate::BuildBaseProp` from `MONSTER_CONFIG`, max HP = `hp × hp_factor`, at least `hp_min`). Before every cast, `skillhost` receives fresh coordinates of the player and any monsters that moved.
- `cast_skill` and `cast_instant_skill` go to `libskill` (`PrepareSkill`/`StartSkill`/`Run` using `gs` session timers). The client receives packets produced by `libskill`: `object_perform_skill`, `object_be_attacked`, `object_be_hurt`, `set_cooldown`, `can_not_cast_skill`. `cast_instant_skill` targets are read using `target_count` (as in `gs`; previously the spec read `param` and such skills did not work). Players hit monsters (PvP and monster counter-attacks are added in later sections).
- HP/MP regenerate once per second using `gs` `active_prop::GenHPandMP` (different rates in combat vs. out of combat; combat lasts 10 s after a hit). Anyone targeting the entity receives `npc_info_00` / `player_info_00` with updated HP.
- Who a skill affects is decided by the `gs` filter `dofilter` (`collect_condition.h`, hit validation via `TestEnchantRule`) using skill `affect_type`: bit `1` — caster, `4/8` — friendly/hostile players, `0x10/0x20` — friendly/hostile NPCs. AoE attack skills do not hit the caster. Friend/foe logic at this stage: players vs. monsters, no PvP, parties, or pets.
- Monster death: `npc_dead` to nearby players; corpse stays for generator `dead time` or `MONSTER_CONFIG` `dead_body_exist_time` (`0` — disappears immediately), then `object_disappear`. Respawn after generator `refresh`, else `time_refresh_default`, else `15` s: new point in its area, new ID, full HP — matching `SpawnerManager::LoadNPCEntry` / `NPCImpl::OnDeath`.
- Player death: `player_be_killed` to the player (client `HOST_DIED` — only this sets the host's dead state; without it the respawn dialog closes immediately and the player runs around at 0 HP), `player_dead` to nearby players (like `gs` `PlayerDispatcher::on_death`), and `resurrect_info` (death counter, wait time from `RESURRECT_TIME_CONFIG` `resurrect[N].resurrect_wait_time`). `resurrect_op` with `free = 1` revives after the wait at the world's respawn point (like `WorldTemplate::resurrect_pos`: world's `transPoint id=0` from `InstanceInfoConfig.xml`, or in place if missing) with `resurrect_free_hp_recover` (30%) HP and MP. `free = 0` and `resurrect_by_item` revive in place with full HP. At this stage items/money are not deducted (inventory not yet added). While dead, `self_info` sets `infoState.state` bit `1` (otherwise the client treats the player as alive and closes the respawn dialog), and re-registering in `skillhost` (reconnect) keeps them dead.

Not yet done at this milestone: monster attacks (AI), experience and drops, buffs (`AddBuff` stubbed), PvP, saving HP/skills to the role, run speed from `g_config` for dash skills, XML profession branches and runes.

Status tracks `combat.npc_registered`, `combat.npc_dead`, `combat.npc_respawn`, `combat.no_skillhost`, and every packet from `skillhost` (`s2c.<name>`).

Building `skillhost` (on the server or any Linux with glibc ≥ 2.34): `LIBDIR=/data/server2/game sh skillhost/build.sh` (requires `g++`, `python3`, `binutils`). Combined test with `gogs` on real data: `GOGS_SKILLHOST=path/to/skillhost GOGS_GS_BIN=.../game/gs GOGS_GS_CONF=.../game/gs.conf GOGS_GS_DATA=.../config LD_LIBRARY_PATH=dir/with/libskill go test ./internal/gogs/ -run CombatSkillhost -v` (Linux).

### Mounts: mounting and dismounting (2026-12-09, `internal/gogs/mount.go`)

Matches original `gs` (`PlayerImpl::DoMount`, `MountBuff`, `PlayerMount`):

- Role mounts come from `RoleDetail.MountData` (`PlayerMount::Save` format: version 1, current mount, toggle mount, list of `{id, level, ...}`, timed mounts). If a role arrives mounted from a C++ line, it stays mounted here (`TryDoMount`).
- `player_mount` (C2S 110): `oper` `0` — dismount, `1` — mount (`mount_tid` `0` = toggle mount; only mounts owned by the role; dead players cannot mount), `2` — select toggle mount only.
- Response `player_mounting` `{player, mount, level, type 1, active 1}` to player and nearby players; dismount sends mount `0`, level `0`, type `0`.
- `self_info` and `player_info` set state `0x2000` in `infoState` along with `ridingLvl`, `idRiding`, and `ridingType`, so nearby players see the rider when entering range.
- With `save_roles: true`, the current mount is saved back into `MountData`, so returning to a C++ line preserves the same mount state.

Not yet done: world checks (no-mount zones), combat checks and `forbid_mount`, `mount_info` after selecting a toggle mount, two-seater mounts. (Mount speed was added later in `mount_speed.go` below.)

### Monsters fighting back (2026-12-09, `internal/gogs/npc_ai.go`)

Matches original `gs` (`AggroPolicy`, `MeleeTask`, `NPCSkillSession`), reading values from `MONSTER_CONFIG`:

- A monster struck by a player adds them to its aggro list (`rage = damage`). Aggressive monsters (`aggressive_mode`) pick the nearest player within `sight_range`. Monsters with `attack_player` `0` or no `id_normal_attack` do not attack players.
- Target is the player with highest aggro. A player is dropped from aggro when farther than `aggro_range`, after leaving the line/world, on death, or after not hitting the monster for `aggro_time` seconds. If the monster chases farther than `attack_follow_range` from where combat started, combat ends.
- The monster runs toward its target at `run_speed` (`object_move` to nearby players, position updated in `skillhost`) and within skill range casts its normal attack (`id_normal_attack`, level 1) via `skillhost`: exact same `libskill`, cooldowns, and cast times as `gs`. The monster's passive skill (`passive_skill`) is learned by `skillhost` on registration, like `NPCSpawner`.
- When no target remains, the monster runs back to where combat began, resets to full HP, and resumes wandering.
- `skillhost`: in `ADD_NPC`, basic properties are followed by normal attack, passive skill with level, and `diverse_pray_time[4]` (attack phase timings, `ObjectInterface::GetDiversePrayTime`; without it `libskill` refuses the attack); event `0x86` reports attack range (`NpcCastRange`); command `0x0A` triggers a monster attack on a target. Older `skillhost` works with newer `gogs` (monsters won't attack); newer `skillhost` also works with older `gogs`.

### Body sizes, skill aggro, assist, monster policies (2026-12-09, `npc_ai.go`, `npc_policy.go`, `npc_luatab.go`)

- Body size: monster body = `size` from `MONSTER_CONFIG` × strong factor; player body is `0` (as in `gs` `Object`). Attack range = skill range + both bodies (`ActiveImpl::NPCSkillRange`). `skillhost` receives body size at the end of `ADD_NPC` and exposes it to `libskill` (`GetBodySize`, `QueryObject`).
- Aggro now comes directly from `libskill`: damage and debuffs (`BeAttacked`, `BeCursed` → `ObjectInterface::AddAggro`, event `0x87`), heals and buffs (`BeBlessed` → `AddAggroToEnemy`, `0x88`: all monsters fighting the healed target gain aggro on the healer), taunt (`Taunt` → `BeTaunted`, `0x89`: taunter becomes top target for N seconds). With an older `skillhost`, aggro falls back to HP loss.
- Neighbor assist: like `NPCImpl::OnEnterCombat` — if monster `ask_help_mode` (`@244`) is non-zero, on combat start non-fighting monsters within `ask_help_range` (`@248`) whose `monster_faction_can_help` (`@256`) mask overlaps `monster_faction_ask_help` (`@252`) copy its aggro (up to 5 entries). Trigger operation 25 does the same. In world 2/3/7 data no monster sets this, so behavior matches original — no assist.
- Policies: `common_strategy` (`@300`) > 0 references `PolicyGroup` ID in `config/script/policydata.lua`, triggers in `config/script/triggerdata.lua` (584 triggers, 252 policies). Events: birth, death, combat start/end, timers, HP below/above, distance, random chance, scene/common data, aggro list count. Operations: skill (monster runs into skill range and casts; targets: 1st/2nd/random/highest HP/lowest HP/self), instant skill, enable/disable/run trigger, timers, clear aggro, break, scene & common data, assist. Other operations (summoning monsters, chat phrases, transform, flee, disappear, etc.) currently log once. `skillhost`: command `0x0B` (policy skill), response `0x8A` (`0` — cast, `-1` busy, `-2` out of range + range).

Script policies (`common_strategy` < 0, `config/aiscript`), monster summoning and trigger phrases work since 2026-12-22 (`mobscript.go`, `minion.go`). Not yet done: aggro decay (`aggro_half_decay`), invulnerability while returning.

### Inventory (2026-12-09, `internal/gogs/inventory.go`)

Matches original `gs` (`PlayerImpl` `_normal_backpack`/`_equip_backpack`/`_servant_backpack`/`_equipment`/`_temp_inventory`, `Inventory`, `item`, `PlayerController::CommandHandler`):

- Bags come from role `RoleBag`: `0` — normal, `1` — equipment, `2` — servant (sizes from `NormalCapacity`/`EquipCapacity`/`ServantCapacity`, clamped `48..320`), `3` — equipped (`10` slots), `4` — temporary (size `0` in `gs`, so items in it are hidden). Items with out-of-bounds slot indices are not loaded (as in `InitFromDBData`), yet are not lost on save.
- Each item uses its `data_base` template (`ITEM_COMMON_PROP` in every item type: price, `pile_num_max`, `proc_type`). Count is clamped to stack max, `proc_type` = template plus DB bind bits (`TrimBindState`). Items without a template or with `NeedInit` (`0x20000000`) are kept untouched.
- `get_all_data` (8) and `get_own_wealth` (262): detailed (`self_inventory_detail_data` 76) or brief (75) bags per request flags, money (126, cap `2,000,000,000`), diamonds (125 = `CashTotal - CashUsed`), bound diamonds (124). Bag header includes equipment effect level: sum of enhancement levels (essence 1, byte 1) and gem levels (essence 3) on equipped gear against `SPECIAL_ID_CONFIG` thresholds (`effect_require_enhance_lvl`/`effect_require_gem_lvl`), at least `MaxEffectLevel`.
- `get_inventory_data` (22), `get_item_info` (20), `get_item_info_list` (21) — match `gs`.
- `swap_item` (16) within the same bag swaps slots (reply 71 + slot unlock 86). Between equipment bag and equipped slots — equips gear (`equip.go`, section below).
- `move_multi_item` (17): move, split stack, merge stack; first error stops the rest (count 0 in reply 72); 5 s cooldown, same as `gs`.
- `sort_backpack` (18): re-sorts bag; any error returns count 0 leaving the bag unchanged; 5 s cooldown.
- `destroy_item` (23): only in backpacks, type must match, items with `proc_type` `0x20` cannot be destroyed; reply `player_drop_item` (85) with type 3.
- `move_item` (15) is always rejected by `gs` (`ErrorCommand`), and `gogs` matches this.
- Saving: with `save_roles: true`, bags `0..3`, money, and bound diamonds are written to `RoleBag` (`DataMask` `0x01`) only if changed. Temp bag and buyback are preserved as loaded. Before a re-login, the previous role copy is saved first before reading the role from DB.

Not yet done: using items, gaining items and money (from quests), selling and buyback, item expiration timers, `NeedInit` item generation outside equip.

### Equipping gear and stats (2026-12-09, `internal/gogs/equip.go`, `skillhost/items.cpp`)

Matches `gs` `PlayerImpl::CmdEquipItem`:

- `swap_item` (16) across different bags: only equipment bag (1) and equipped (3), in either order, otherwise `ErrorCommand(3)`. Dead player — error `0x16`. Empty bag slot or wrong slot mask (`equip_mask` in `EQUIPMENT_ESSENCE`) — `0x29`. Therefore unequipping into an empty bag slot is disallowed by `gs`, and `gogs` matches it.
- The rest is executed by `gs` code in `skillhost`: requirements (level, profession, gender), `CheckCandDoEquipTransfer` (same type and mask, old enhance <= `PlayerTemplate::GetEnhanceLvlMax(level)`, old gems fit free sockets of new item), `TransferEnhanceAndGem` (enhance and gems transfer to the new item, which then binds), swap, `RefreshEquipment`, and bind-on-equip. Items with `NeedInit` are generated by `gs` itself (`MakeItemEntry`), and `gogs` saves the generated item.
- To client, matching `gs`: `swap_item` (71) `(1, 3, inv, eq, effect)`, `self_item_info` (73) for `(3, eq)` and `(1, inv)`, `equipment_info_changed` (89: equipment crc, id, effect, weapon tid) to player and nearby players, another 73 for `(3, eq)` if bound, updated stats `self_get_ext_property` (37) with `diffTip = 1`, unlock both slots.
- Stats: `skillhost` initializes the `gs` item system from the `gs` binary (global constructors, `itemdataman::load_data`, `InitAllAddon`, `ItemManager::InitFromDataMan`, activity tables, `PlayerTemplate::Load`) from the directory containing `gs` (`gs.conf` and `config/` must be there, as in `/data/server2/game`). Each player gets an `ActiveImpl` and `Inventory(3, 10)` from `gs`, so equipped gear grants the exact same HP, defense, attack, and addons as `gs` (`EquipItem::OnActivate`, `property_policy::UpdatePlayer`). Combat in `skillhost` immediately uses the updated stats.
- `self_get_ext_property` (37) is also sent on world entry (`diffTip = 0`, like `PlayerEnterWorld`) and on `self_get_property` (33, `diffTip = 1`).
- If `skillhost` is not running or lacks the item system (`-noitems`, or `gs` data not found): `gogs` swaps items itself after checking `equip_mask`, without changing stats.
- Mount speed: when mounted, `gogs` adds the mount stage speed (`MOUNT_STAGE_CONFIG speed` for `MOUNT_CONFIG stages[level-1]`, like `MountBuff` → `EnhanceMountSpeed` in `gs`) to `mount_speed` in packet 37 and re-sends 37 on mount and dismount (`mount_speed.go`). Base profession mount speed is only `0.1`; without this the client stands in place.
- Base profession stats (`_BuildPlayerProp`) are read by `skillhost` from `gs` `PlayerTemplate` populated by `PlayerTemplate::Load`: this includes run, mount, and fly speeds (fixed 2026-12-10; before that, run speed in 37 was `0` and the client ran in place).
- `gs` `ASSERT` checks inside `skillhost` item code log warnings instead of crashing the process (unlike `gs`, which aborts intentionally). If activity tables (`tab/act_templ.txt`) are missing, `skillhost` uses empty ones.

`skillhost` protocol (backwards- and forwards-compatible extensions): `ADD_PLAYER` tail `u8 female, u16 n, n items`; `0x0C` equip `{i64 role, u16 inv, u16 eq, item}` → `0x8B {role, inv, eq, i32 ret (0, -1 = no item system, else gs error), u8 bound, u16 crc, equipped_item, bag_item}`; `0x0D` stats `{role}` → `0x8C {role, u16 crc, 364 bytes extend_prop _cur_prop}`. Item layout: `i32 tid, location, index, count, mall, max, i64 guid, i32 proc, expire, client_size, u32 len, data` (`GDB::itemdata`).

`skillhost` RAM increases by ~45 MB (`gs` data), startup takes ~2 s longer. Old `skillhost` does not know `0x0C`: equipping fails after 5 s with `0x29` (slots unlock), so update `gogs` and `skillhost` together.

Implemented (2026-12-15, `appear.go`): other players' visible models and equipment (`skinId`, `equipCRC`, `branch`, `power`, marriage, wing/guild/title in `infoState`, `get_others_equipment` 30 → `equipment_data` 88, `query_player_info` 279 → `player_info_list` 2). Not yet done: set (suit) bonuses (evaluated by `gs` code, not tested separately).

Tests: `TestEquipLocal` (`gs` data) and `TestEquipSkillhost` (like `TestCombatSkillhost`; `GOGS_GS_BIN` points to `gs` with `gs.conf` and `config/` alongside it): max HP `6100 → 8100` after equipping item `10`, re-registration preserves stats, equipping a second item in the same slot returns the first to the bag.

### Experience, money, and drops (2026-12-10, `internal/gogs/reward.go`, `skillhost/reward.cpp`)

Matches `gs` `NPCImpl::OnDeath` → `DispatchExp` and `DropReward` → `DropMananger::GenerateRewardForPlayer`:

- Experience. `skillhost` tracks a monster's damage table (`AddHurtEntry`: damage and player level at hit time). On death, monster EXP is split by damage: `exp * damage / max(total_damage, max_HP) + 0.5`, or full EXP if `exp_mode == 2`. Monster EXP = `MONSTER_CONFIG exp * exp_factor` (`exp_mode` 2: `100 * exp_factor`), passed by `gogs` in `ADD_NPC`. Players farther than `60` m from the corpse get nothing (`MSG_EXP`). Next, `ReceiveExp`: level-difference penalty (`PlayerTemplate::GetExpPunishment`) or `GetTaskExpFactor` for `exp_mode` 2. Then `IncExp`: at the max open level, overflow goes to stored EXP (`exp2`, `RoleDetail.StoreExp`).
- Leveling. `LevelUp` uses the exact `gs` checks (`GetMaxOpenLevel`, `level_limit` from `g_config`, `GetLvlupExp`). Level `+1`, base stats from `PlayerTemplate::_BuildPlayerProp`, full HP and MP. To client: `receive_exp` (31, reason 2 with `x, z`), `player_exp` (32), on level-up `level_up` (33) to player and nearby players, updated stats (37 with `diffTip = 1`). `ctrl` receives `SyncRoleData` with the new level. Level, EXP, and stored EXP are written to `RoleDetail` on save.
- Drops. Drop owner is the player with the highest damage. Items: `generate_item_from_monster` (monster drop tables, `MONSTER_CONFIG` from offset 804, 12 tables) and `GenItemFromConfig`; money: `generate_money_from_monster`. Items are generated by `gs` code (`ItemManager::GenerateItem`, addons, quality). Drop penalty is overwritten to `1.0` by `gs`, fatigue `1.0`.
- World matters (items/money on ground). Every item and money pile becomes a matter near the corpse (`GetDropPosOffset`: `2/8/10/12` m by count + body size, height from terrain). Client receives `matter_enter_world` (13), `matter_info_list` (5) when approaching, and `object_leave_slice` (8) when leaving. C2S `pickup_matter` (22) is a no-op in this `gs`: the owner auto-picks up after a delay (`GetPickUpDelaySec` by quality: `green/blue/rare_drop_show_time` from `g_config`, else `1` s; money uses `money_drop_show_time`). Pickup: money → `pickup_money` (78); item → destination bag by type (`GetLocation`: equipment to bag 1, servants to bag 2, others to bag 0), stacking first then free slot, bind-on-pickup (`proc_type` `0x100`), `pickup_item` (79); everyone in range gets `matter_pickup` (25). If the bag is full, the matter stays and retries after the same delay. After `30` s the matter disappears (`object_disappear` 16).

`skillhost` protocol (compatible extensions): `ADD_PLAYER` tail after items `i64 exp, i64 exp2`; `ADD_NPC` tail after body size `i64 exp, u8 exp_mode`; event `0x8D {i64 role, i32 gained, u8 type (0 exp, 1 stored), f32 x, z, i64 exp, i64 exp2, u8 level, u8 new_level}`, followed on level-up by `0x85` and `0x8C`; event `0x8E {i64 monster, i64 owner, i32 world, f32 x y z, f32 body, u16 n × {u32 money, u8 delay}, u16 n × {u8 quality, u8 delay, item}}`.

Simplifications: no parties (each player gets EXP by individual damage without party bonuses), no EXP multipliers (items, server stage, 2x EXP), no fatigue/anti-addiction, no mail fallback for lost rare items, no staggered drop spawning; money on the ground also expires after `30` s (infinite in `gs`). Without the item system in `skillhost` (`-noitems` or `gs` data missing), kills award neither EXP nor drops.

Tests: `TestRewardExpPackets`, `TestRewardMatters`, `TestMatterInfo` (packets decoded against client schema), `TestRewardSkillhost` (like `TestCombatSkillhost`): a level 30 warrior kills level 22..29 monsters in world 2 with drop tables; EXP arrives (e.g. `+36` for a level 22 monster), money and an item (~7% drop chance per kill in tables) are auto-picked into the bag. Level 1..10 starter-zone monsters have no drop tables at all, only money.

## Strength of single bosses: `boss_tune.yaml` (27 December)

Not in the original gs. `boss_tune.yaml` sits in the data folder (`gs_data_root`, next to `data_base.bytes`) and changes monsters on normal maps without editing `data_base.bytes` and without a client update. Copies of dungeons are not touched. It is read when gogs starts, so a change needs a restart. Wrong entries are left out; if the file cannot be read at all, nothing is applied. Both are written to the log.

- `map`, `id`: the map (0 or none: all) and the monster of `MONSTER_CONFIG`; `name` is only for the reader.
- `hp`, `damage`, `defense`, `regen`: values in place of those of `MONSTER_CONFIG`.
- `max_hit`: the largest part of the boss's HP (percent) one hit or buff tick takes. HP is an int32 in the client and libskill, so HP alone cannot make a fight with a strong player longer. A hit above the limit takes 85 to 100 % of it. The number on the screen, the guard bar, life steal and the damage ranking all see the limited value.
- `player_min`, `player_max`: how many percent of the full HP of a player a hit of the boss takes, least and most. Buff ticks only have the upper limit. A miss stays a miss.

Length of a fight: `100 / (0.925 x max_hit)` hits. With `max_hit: 0.02` about 5400, that is roughly 10 minutes for five players with 1.8 hits a second.

The reward (`reward`, optional):

- `who`: `all` (each player who took at least `min_damage` percent of the boss's HP, 1 if left out), `team` (each member in reach of the team with the most damage, or the single player), `one` (each item to a random one of them).
- `own_drop: false`: the monster's own drop (tables and money of `data_base.bytes`) does not fall. The mails for the place in the damage list (`DAMAGE_AWARD_CONFIG`) stay as they are.
- `exp`: percent of the exp from the player's level to the next one; `money`; `items`: up to 32 of `{id, count, chance, bind}`. A large count becomes several piles.
- The items fall around the boss and go into the bag by themselves. What the player did not get within 30 seconds (full bag, another map, logged out) comes by mail, common items too. Money does not come by mail.

Code: `internal/gogs/bosstune.go`, in skillhost `capHit`, `hitOnPlayer` (op 0x33) and `bossReward` (op 0x34, `host.cpp`). Update `gogs` and `skillhost` together. Tests: `TestBossTuneFile`, `TestBossTuneFight`, `TestBossReward`.

## Rage, Invulnerability, Boss Guard Bar (QTE), and Servant Combat Effects (27 December)

Implemented in `skillhost/fury.cpp` and `internal/gogs/fury.go`:

- **Rage (`IncRage`):** starts at level 60 (`init_max_rage` 200, `dec_rage` 40/s), boosts damage when full, disables healing/stealth, and reports `rage`/`max_rage`/`rage_state` in `self_info_00`/`player_info_00`.
- **Invulnerability (`SetOverWhelmingMode`):** handles `libskill` Invincible buffs (`fight_bubble_notify` 8) and returns real state to boss scripts via `GetInvincibleBuffInfo`.
- **Boss guard bar & QTE:** monsters with `boss_type != 0` and `bp > 0` trigger a 15s stun (`boss_break_notify`) and a profession QTE combo (`player_qte_notify`) when broken.
- **Servants:** combat passive triggers/auras run in `skillhost`, and fully geared summoned servants trigger `assist_skill_id` using real `Servant::Param` values from `growthhost` (op `0x2E`).

Tests: `TestRage`, `TestBossBreak`, `TestInvulnerable`, `TestServantAssist`, `TestServantGear`.

## Stationary Monsters (`id_strategy`, `3e2fc33`, 27 December)

Reads `MONSTER_CONFIG` `id_strategy` (`@60`): `0` chases normally, `4/7/9` attacks in range without moving, and `6` performs no default attack/movement (only triggers/scripts). Fixed fire pillars in quests 493–496. Tests: `TestNPCAIStrategy`, `TestFirePillars`.

## Animus Fix (`4ca2a35`, 27 December)

`animusActive` now reads the first matching reply from `growthhost` when quest checks attach extra facts, preserves saved animus when `growthhost` does not reply, and avoids duplicate entries in `growRole.facts`. Test: `TestGrowAnimus`.

## "Mage's Eye": Queued Buff Damage (`e0f43b9`, `8c0eee9`, 28 December)

In instance `12236` (`policy73.lua`), skill `1523` casts two 90% `SubHP` buffs that should kill control monster `12706` to end the instance. `skillhost` now queues `ObjectInterface::BeHurt` damage so both buffs read full HP (matching C++ `gs` `ActiveImpl::BeHurt`), also fixing instances `13706` and `13748`. Updated `policy73.lua` (bird death also finishes the fight) and `InstanceInfoConfig.xml` map bounds for worlds `234`/`268`. Tests: `TestMageEyeScript`, `TestMageEyeQuest`, `TestNightmareQuests`.

## Script API & AI Trigger Ops (`c4d4e43`, 28 December)

Added `IsPurgatoryWarDay`, `IsCampWarDay`, `ChangeTarget`, `SetPortraitInfo` (`mobscript_api.go`, `mobdance.go`, `leaguemine.go`, `npc.go`, `server.go`) and AI trigger ops `20, 32, 39, 47, 48` (`npc_policy.go`). Test: `TestScriptWarDaysChangeTargetPortrait`.

## Cross-Server Reliability & `object_be_hurt` (`22a19ab`..`af12114`, 29–30 December)

- **Cross return sync (`22a19ab`, `0d29638`):** syncs `CentralHub` `LoadExchange` and bumps `DataTimestamp` on return (`flag=2`); fixes `flag=2` return identity mismatch and `routeNone` login.
- **Role protection (`bfb9b4c`):** preserves cross role on `flag=3 DirectToCentralCS` and rejects empty cross payloads.
- **Marriage title preservation (`d4654bd`):** preserves marriage title on central server login (`couple.go`, `couple_manager.go`, `account_role.go`).
- **`PlatformDeQueueNotify` direction flag (`af12114`):** sets `Flag` (`1=home->cross`, `2=cross->home`) in `central_platform_register.go`, `platform_camp.go`, `platform_home.go`.
- **Camp tower phantom damage numbers (`bb0ac1e`):** `skillhost/host.cpp` now sends `object_be_hurt` via `S2C_SELF` instead of `S2C_AROUND`.

Tests: `net_v2/internal/ctrl/cross_test.go`, `couple_redpacket_test.go`, `net_v2/internal/handler/cross_test.go`, `gogs/internal/gogs/couple_test.go`.

## Holy Mountain Boss Spawn (`0354778`, 30 December)

In instance `9714` (map `182` / `c82`, `policy56.lua`), boss `10076` did not spawn because:

- `attack_player == 0` blocked NPC-vs-NPC combat in `npc_ai.go` (`addAggro`, `npcAddTail`) and `camp.go` (`guard`), preventing White Angels (`10085`) and Archangel (`10115`) from engaging Black Angels (`10077`) via `ScanEnemy`.
- In-combat script `CastSkill` calls (including self-TID and other-TID targets) bypassed `ai.task` or were dropped, losing busy (`-1`) retries (`mobscript_api.go`, `mobscript.go`, `npc_ai.go`).

Tests: `TestNPCAttackPlayerOffAllowsEnemyNPC`, `TestScriptCastSkillInCombat`, `TestHolyMountainBossSpawn` (verified against real `skillhost` + `libskill.so`, boss spawns in ~29s).

## Team Dungeon Helper Bots (`dd63379`, 30 December)

In team dungeons (`typ == 1`, e.g. `6527` / `c70`), spawner NPCs `9097` and `9454` (`policy44.lua`) summon shadow bots (`policy46.lua`) to fill teams to 5 members. Fixed three parity gaps against C++ `gs`:

- **`robot_replacement` (`instance.go`, `npc.go`, `mobscript_api.go`):** reads `DYNAMIC_INSTANCE_CONFIG + 0x290` (`needRobot`), clamps `members` to `1..5` for `typ == 1`, and returns `needRobot` in `GetTeamInstMemberCount` instead of hardcoded `false`.
- **`TargetNear` / `TargetFar` fallback (`mobscript_api.go`):** falls back to `rageList()[0]` instead of `"0"` when all aggro targets are beyond 40m (matching `ai_trigger::target_aggro_near::Get` / `target_aggro_far::Get`).
- **No `maxCat` limit for `CreateMobs` (`minion.go`, `mobscript_api.go`):** in C++ `gs`, `SummonManager::TestSummonUnit` (`max_count[3] = 3`) is called only by `CreateMinors`, not `ObjectInterface::CreateMobs`. Added `noLimit` for `scriptMob` and `deathDeeds` so `policy44.lua` spawns all 4 bots (`summon.go` `0x99 CreateMinors` keeps category limits).

Tests: `TestTeamInstNeedRobotAndTargetNear`, `TestTeamDungeonRobotHelpers` (verified against real `skillhost` + `libskill.so`: 4 bots spawned, learned skills, moved ~26m, entered combat, and damaged enemy).
