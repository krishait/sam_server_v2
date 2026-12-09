# Розділ 4: gamedata, gsbot, go-gs (2026-12-06)

## gamedata (internal/gamedata, cmd/gamedata)

Читає дані gs без самого gs:

- `data_base.bytes`: усі 164 типи даних (DATA_TYPE), поля з DWARF gs (`internal/gamedata/schema.json`, генератор `tools/gamedata/gen_schema.py`). Запис читається за шляхом поля: `Int("item_common.pile_num_max")`, `Str("name")`, `Float("arr[2]")`.
- `objgen.bytes` карти: області NPC, копалень, контролери.
- `gs.conf` / `extN.conf`: ключі та списки світів лінії.
- `tasks.bytes`: тільки заголовок (версії, кількість задач). Самі задачі (потік libtask) не розбираються.

```
gamedata -base config/data_base.bytes -types
gamedata -base config/data_base.bytes -dt MONSTER_CONFIG -id 23112
gamedata -base config/data_base.bytes -find 23112
gamedata -objgen config/j17/objgen.bytes
gamedata -conf game/ext1.conf
gamedata -tasks config/tasks.bytes
```

## gsbot: нові команди сценарію

`chat <текст>`, `select <id>`, `hello <npc id>`, `skill <id> [ціль]`, `inventory [location]`, `property`, `state` (що бот бачить: себе, об'єкти поруч, інвентар, лічильники команд gs).

## go-gs: лінія gs на Go (internal/gogs, cmd/gogs)

Каркас, щоб перевірити, що лінію gs можна писати на Go поруч зі старими C++ лініями. Він говорить оригінальними протоколами gs:

- LineRegister у ctrl (LineHub) і в кожен gate (LineServer); версії даних мають збігатися з C++ лініями, інакше gate відмовить;
- PlayerLogin від ctrl -> GetRole з db (тільки detail) -> PlayerLoginRe;
- команди клієнта через C2SLineData / S2CLineData: self_info, self_info_00, player_enter_slice, object_move, object_leave_slice;
- AOI сіткою: гравці в одному світі бачать один одного в радіусі `view_radius`;
- PlayerOffline -> (PutRole, якщо `save_roles: true`) -> PlayerOfflineRe.

Немає NPC, предметів, скілів, задач, бою: це не ігровий сервер.

Безпечні значення за замовчуванням:

- `save_roles: false`: позиція ролі не пишеться в базу;
- `register_worlds: false`: ctrl не знає світів цієї лінії, тож не кидатиме сюди гравців при зміні світу.

Лінія видима в списку ліній (gate не дає вибрати приховану), тому гравець тестового сервера може зайти на неї й побачить порожній світ.

### Запуск на сервері 2 як лінія 6

`gogs.yaml`:

```yaml
line_id: 6
line_name: Go6
player_limit: 50
ctrl_addr: 127.0.0.1:31300        # [LineServer] з gamesys.conf ctrl
db_addr: 127.0.0.1:<порт db>
gates:
  - {id: 1, addr: 127.0.0.1:<порт LineServer gate>}
data_data_version: 229089          # як у C++ gs лінії сервера 2
data_struct_version: 1
task_data_version: 231332
task_struct_version: 101
default_world: 1
view_radius: 60
save_roles: false
register_worlds: false
```

```
gogs -config gogs.yaml            # статус у лог щохвилини (-status 0 вимикає)
```

Перевірка ботом: `gsbot ... -line 6`, далі `state`, `move ...`. Два боти поруч бачать один одного.

Тест: `go test ./internal/gogs/` запускає db + ctrl + gate (усі Go) + go-gs і двох ботів: вхід, бачать один одного, рух, вихід зі зору, вихід і збереження позиції.

### Зміна лінії (2026-12-08, `internal/gogs/changeline.go`)

Після першого запуску на сервері 2 (персонаж під картою, повернення на звичайну лінію лише через перепідключення):

- **Вхід.** Як в оригінальному gs: при `PlayerLogin` з `login_type` 0 (звичайний вхід і ручна зміна лінії) місце береться з ролі в БД (C++ gs зберігає роль перед переходом). Світ і позиція з `PlayerLogin` беруться лише для інших типів (4 — зміна світу тощо). Ctrl при ручній зміні лінії шле порожню позицію, тому раніше персонаж з'являвся в (0, 0, 0). Рельєфу в gogs немає: нульова висота в тому самому світі береться з БД. У лозі видно, звідки взято місце: `logged in at world W (x y z) type T from db|ctrl`.
- **Вихід.** `PlayerChangeLine` (140) від ctrl: гравець виходить зі світу (роль зберігається лише з `save_roles: true`), ctrl отримує `PlayerChangeLine_Re` {0, role, sid, нова лінія, позиція й світ від ctrl, reason}. Для reason входу в інстанс (2, 5, 8, 10, 12, 14, 16, 19, 21, 23, 25, 29, 30) aux_data = {світ, x, y, z} місця, звідки гравець пішов. Раніше відповіді не було, ctrl чекав, і клієнт виходив лише через перепідключення.

### NPC і монстри, етап 1 (2026-12-08, `internal/gogs/npc.go`)

Лінія розставляє NPC і монстрів з оригінальних даних карт і показує їх гравцям поруч. Вони стоять на місці: руху, бою, смерті й появи знову ще немає.

Налаштування в `gogs.yaml` (без `gs_conf` NPC вимкнені):

```yaml
gs_conf: /data/server2/game/gs.conf        # світи (World_XX: tid, path), назви файлів даних
gs_ext_conf: /data/server2/game/ext6.conf  # [SpawnController] disable цієї лінії
gs_data_root: /data/server2/config         # data_base.bytes і папки карт (j2/, j3/ ...); без нього шлях з gs.conf
```

Як в оригінальному gs (World::InitObjGen, SpawnerManager::LoadNPC, BaseSpawner::SetRegion):

- Карта світу завантажується, коли туди вперше заходить гравець: `objgen.bytes` (розстановка) і `heightmap.bytes` (висота рельєфу).
- Тип першого генератора області: 2 — сервісний NPC (NPC_CONFIG, рівень і фракція з `id_src_monster`), 1 — монстри (MONSTER_CONFIG). Тип 0 (пакети монстрів) ще не розставляється.
- Область з контролером з'являється, лише якщо контролер увімкнений на старті (`Actived`) і його cid немає в `[SpawnController] disable`. Контролери за розкладом (світові боси тощо) і ті, що вмикають скрипти чи завдання, поки не працюють.
- Місце: область = pos ± ext/2. Тип 0 — випадкові x/z і висота рельєфу + `fOffsetTrn` генератора (точка без розміру — висота з файлу), тип 1 — випадкова точка коробки.
- id NPC: `0x01 << 56 | світ << 40 | номер`. Напрям: `atan2(z, x) * 128/π` напряму області.
- Клієнт отримує `npc_info_list` для NPC, що з'явилися в радіусі огляду (`view_radius`), і `object_leave_slice` для тих, що вийшли. На `select_target` лінія відповідає `select_target` і `npc_info_00` (HP = `hp * hp_factor`, не менше `hp_min` з MONSTER_CONFIG). `query_npc_info` отримує `npc_info_list`.
- Гравець, якому не передали висоту (`y = 0`), стає на рельєф.

У лозі при першому вході в світ: `world W (jN/): K NPCs and monsters; not spawned: [...]` (скільки областей пропущено і чому). Статус щохвилини показує `npc_worlds` і `npcs`.

Тест на справжніх даних: `GOGS_GS_CONF=.../server2/game/gs.conf GOGS_GS_DATA=.../server2/config GOGS_GS_EXT=.../server2/game/ext6.conf go test ./internal/gogs/ -run NPCRealData -v`.

### Переходи між локаціями (2026-12-08, `internal/gogs/transport.go`)

На лінії 6 можна переходити між локаціями (карта світу, автоперехід до іншої локації). Клієнт шле `transport` {світ, номер точки}, і gogs робить те саме, що оригінальний gs (PlayerImpl::Transport, World::PlaneSwitch):

- Точка прибуття — `<transPoint id=...>` світу з `InstanceInfoConfig.xml` (gs.conf `[Script] scene_xml_cfg`, відносно gs.conf; якщо файлу там немає — у `gs_data_root`, потім у `../config`). Потрібен точний номер точки, як у gs.
- Місце = точка + випадковий напрям × `radius`, висота точки + 0.05.
- Світ має бути типу 1 у gs.conf (звичайна локація). Інакше, або якщо точки немає, клієнт отримує `transport_re` 0x17 (як у gs). У світах 5, 7, 15, 16, 54 точок у файлі немає, тож туди перехід відмовляється і в оригіналі.
- Успіх: `transport_re` 0, потім `object_notify_pos` {x, y, z, dir, inst_id = новий світ, reason 1}. Клієнт завантажує сцену нового світу. Гравці старого світу отримують `object_leave_slice`, нового — `player_enter_slice`, а NPC нового світу приходять заново.
- gogs приймає всі світи типу 1 з gs.conf сам і не просить ctrl перевести гравця на іншу лінію.

Окремий ключ у `gogs.yaml` не потрібен: досить `gs_conf` (і `gs_data_root`). У лозі: `transport: N worlds in gs.conf, M landing points in ...` при старті та `role R transport world A -> B point P (x, y, z)` на кожен перехід. Статус лічить `transport.ok` і `transport.refused`.

Тест на справжніх даних: `GOGS_GS_CONF=.../server2/game/gs.conf GOGS_GS_DATA=.../server2/config go test ./internal/gogs/ -run TransportRealData -v`.

### NPC і монстри, етап 2: блукання (2026-12-09, `internal/gogs/npc_move.go`)

NPC і монстри ходять навколо місця появи так само, як у C++ gs (AIPolicy, RestTask, NPCCruiseSession):

- Блукають лише ті, у кого в MONSTER_CONFIG `patroll_mode` ≠ 0 (сервісний NPC бере монстра з `id_src_monster` NPC_CONFIG). Решта стоїть на місці, як і в оригіналі, поки немає бою. На даних сервера 2 блукають 53 зі 176 у j2, 22 з 232 у j3 і 1 з 66 у j7.
- Радіус — `patroll_range` (4 м, якщо там не більше 0.1), швидкість — `walk_speed` м/с. NPC з нульовою швидкістю не ходять.
- Серцебиття раз на секунду. NPC рухається, лише коли його бачить хоч один гравець. Лічильник `cruise_timer` (0..31) дозволяє прогулянку, коли доходить до 0 або 15, тобто приблизно раз на 16 с. Прогулянка: випадкова точка (цілі метри) у квадраті «місце появи ± радіус», крок `walk_speed` метрів за секунду, не більше 8 кроків. Після кожної прогулянки з імовірністю 10% одразу починається ще одна.
- Клієнт отримує `object_move` {id, x, y, z, flags, use_time, speed, face_dir} на кожен крок: перший крок має `use_time` 0 і прапор 0x10, далі `use_time` 1000. Зупинка — `object_move` з прапором 0x20. `speed` = `walk_speed` × 256.
- Висота: рельєф (`heightmap.bytes`) + `fOffsetTrn` генератора для NPC, поставлених на рельєф. Інші NPC зберігають висоту появи (навмешу в gogs немає).

Ще не зроблено: маршрути генераторів objgen (`bezier.bytes`, близько 20 генераторів на карту), бій, смерть і поява знову.

Тест на справжніх даних: `GOGS_GS_CONF=... GOGS_GS_DATA=... GOGS_GS_EXT=... go test ./internal/gogs/ -run WanderRealData -v`.
