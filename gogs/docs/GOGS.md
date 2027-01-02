> [English version](GOGS.en.md)

> Код go-gs тепер у папці `gogs/` (окремий Go-модуль `samnet/gogs`, спільні пакети бере з `../net_v2`): `internal/gogs`, `cmd/gogs`, `skillhost`. Шляхи `internal/gogs`, `cmd/gogs`, `skillhost` нижче — від папки `gogs/`. `gamedata`, `gsbot` лишилися в `net_v2`.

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
- Область з контролером з'являється, лише якщо контролер увімкнений на старті (`Actived`) і його cid немає в `[SpawnController] disable`. Контролери вмикають і вимикають під час гри скрипти, політики, квести, зони й копалини (розділ «Скрипти монстрів і хвилі»). Контролери за розкладом (світові боси тощо) поки не працюють.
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

Ще не зроблено: маршрути генераторів objgen (`bezier.bytes`, близько 20 генераторів на карту). Бій, смерть і поява знову — нижче.

Тест на справжніх даних: `GOGS_GS_CONF=... GOGS_GS_DATA=... GOGS_GS_EXT=... go test ./internal/gogs/ -run WanderRealData -v`.

### Бій, смерть і поява знову (2026-12-09, `internal/gogs/combat.go`, `npc_combat.go`, `skillhost`)

Скіли — це оригінальний `libskill.so` C++ gs. Його не переписуємо: окремий процес **skillhost** (C++, `skillhost`) завантажує той самий `libskill.so` і реалізує функції gs, які він викликає (`ObjectInterface`). Формули характеристик (property_policy, `PlayerTemplate::_BuildPlayerProp`, `active_prop::GenHPandMP`) skillhost бере прямо з машинного коду файлу `gs` (мапить його в пам'ять), тому вони такі самі, як у gs. gogs лишається на чистому Go і говорить зі skillhost через локальний TCP.

Запуск на сервері (Linux, поруч із `libskill.so` з `server2/game`):

```
cd /data/server2/game          # тут libskill.so і gs
./skillhost -listen 127.0.0.1:29900 -gs ./gs
```

Ключі: `-v` пише в лог кожен каст, удар і функції gs, яких ще немає (заглушки); `-skdebug` вмикає власні повідомлення libskill. У `gogs.yaml`:

```
skill_host: 127.0.0.1:29900   # порожньо = бою немає
```

Порядок запуску не важливий: gogs перепідключається сам, після перепідключення знову надсилає дані професій і гравців. Один skillhost обслуговує одну лінію gogs.

Як працює:

- При з'єднанні gogs надсилає дані професій (`CHARACTER_PROF_CONFIG` → `PlayerTemplate::prof_data`, як `PlayerTemplate::_LoadDataFromDataMan`).
- Гравець реєструється, щойно клієнт увійшов у світ: професія, рівень, HP/MP і скіли з ролі (`SkillData`; якщо їх немає — вроджені скіли професії). skillhost надсилає клієнту `skill_data`, а gogs — `self_info_00` зі справжніми HP/MP.
- Місце гравця йде в skillhost після кожного його кроку (`combatMoved`, op 0x05; з 2026-12-27, раніше лише в мить касту): вміння, що триває під час ходьби (обертання воїна, 23), б'є навколо гравця, а сфери й зони на землі відчувають, хто на них став. 15 с після касту туди ж реєструються монстри, до яких гравець підходить. Тести: `TestWhirlwindWalks`, `TestPurgatoryBalls`.
- Монстри навколо гравця реєструються, коли він вибирає ціль або кастує (`NPCTemplate::BuildBaseProp` з MONSTER_CONFIG, max HP = `hp × hp_factor`, не менше `hp_min`). Перед кожним кастом skillhost отримує свіже місце гравця і монстрів, що походили.
- `cast_skill` і `cast_instant_skill` ідуть у libskill (`PrepareSkill`/`StartSkill`/`Run` з таймерами сесій gs). Клієнт отримує пакети, які робить libskill: `object_perform_skill`, `object_be_attacked`, `object_be_hurt`, `set_cooldown`, `can_not_cast_skill`. Цілі `cast_instant_skill` читаються за `target_count` (як у gs; раніше специфікація брала `param`, і такі скіли не працювали). Гравці б'ють монстрів (PvP і атак монстрів поки немає).
- HP/MP відновлюються раз на секунду кодом gs `active_prop::GenHPandMP` (у бою інакше, ніж поза боєм; бій триває 10 с після удару). Тому, хто вибрав ціль, приходить `npc_info_00` / `player_info_00` з поточним HP.
- Кого чіпає скіл, вирішує фільтр gs `dofilter` (`collect_condition.h`, ціль перевіряє удар через `TestEnchantRule`) за `affect_type` скіла: біт 1 — сам гравець, 4/8 — дружні/ворожі гравці, 0x10/0x20 — дружні/ворожі NPC. Масові скіли атаки не б'ють того, хто їх кастує. Свої/чужі поки прості: гравці проти монстрів, без PvP, команд і пітомців.
- Смерть монстра: `npc_dead` гравцям навколо; труп лежить час генератора (dead time) або MONSTER_CONFIG `dead_body_exist_time` (0 — зникає одразу), потім `object_disappear`. Поява знову через `refresh` генератора, інакше `time_refresh_default`, інакше 15 с: нове місце в його області, новий id, повне HP. Так робить `SpawnerManager::LoadNPCEntry` / `NPCImpl::OnDeath`.
- Смерть гравця: `player_be_killed` самому гравцю (клієнтський HOST_DIED, лише він ставить хосту стан смерті; без нього вікно воскресіння одразу закривається, а гравець бігає з 0 HP), `player_dead` навколо (як gs `PlayerDispatcher::on_death`) і `resurrect_info` (лічильник смертей, очікування з `RESURRECT_TIME_CONFIG resurrect[N].resurrect_wait_time`). `resurrect_op` з `free = 1` — після очікування воскресіння в точці воскресіння світу (як `WorldTemplate::resurrect_pos`: `transPoint id=0` світу з `InstanceInfoConfig.xml`, якщо її немає — на місці) з `resurrect_free_hp_recover` (30%) HP і MP. `free = 0` і `resurrect_by_item` — на місці за предмет або кристали (див. «Кристали»). Предмета чи грошей gogs поки не забирає (інвентаря ще немає). Поки гравець мертвий, `self_info` передає `infoState.state` з бітом 1 (інакше клієнт вважає його живим і закриває вікно воскресіння), а повторна реєстрація у skillhost (перепідключення) лишає його мертвим.

Ще не зроблено: атаки монстрів (AI), досвід і дроп, бафи (AddBuff поки заглушка), PvP, збереження HP/скілів у роль, швидкість бігу з `g_config` для скілів з ривком, гілки та руни професій з xml.

Статус лічить `combat.npc_registered`, `combat.npc_dead`, `combat.npc_respawn`, `combat.no_skillhost` і кожен пакет від skillhost (`s2c.<назва>`).

Збірка skillhost (на сервері або на будь-якому Linux з glibc ≥ 2.34): `LIBDIR=/data/server2/game sh skillhost/build.sh` (потрібні g++, python3, binutils). Тест разом із gogs на справжніх даних: `GOGS_SKILLHOST=шлях/до/skillhost GOGS_GS_BIN=.../game/gs GOGS_GS_CONF=.../game/gs.conf GOGS_GS_DATA=.../config LD_LIBRARY_PATH=папка/з/libskill go test ./internal/gogs/ -run CombatSkillhost -v` (Linux).

### Маунти: сісти і злізти (2026-12-09, `internal/gogs/mount.go`)

Як в оригінальному gs (`PlayerImpl::DoMount`, `MountBuff`, `PlayerMount`):

- Маунти ролі беруться з `RoleDetail.MountData` (формат `PlayerMount::Save`: версія 1, поточний маунт, маунт для перемикання, список {id, рівень, …}, маунти на час). Якщо роль прийшла з C++ лінії верхи, вона й тут верхи (`TryDoMount`).
- `player_mount` (C2S 110): `oper` 0 — злізти, 1 — сісти (`mount_tid` 0 = маунт для перемикання; лише маунт, який є в ролі; мертвий не сідає), 2 — лише вибрати маунт для перемикання.
- Відповідь `player_mounting` {гравець, маунт, рівень, тип 1, active 1} гравцю і всім навколо; злізти — маунт 0, рівень 0, тип 0.
- `self_info` і `player_info` у `infoState` мають стан 0x2000 і `ridingLvl`, `idRiding`, `ridingType`, тож інші гравці бачать вершника, коли він з'являється поруч.
- З `save_roles: true` поточний маунт записується назад у `MountData`, тож C++ лінія після повернення бачить те саме.

Ще не зроблено: перевірки світу (заборона маунтів), бою і `forbid_mount`, `mount_info` після вибору маунта для перемикання, швидкість маунта (рух рахує клієнт), маунти на двох.

### Монстри б'ють у відповідь (2026-12-09, `internal/gogs/npc_ai.go`)

Як в оригінальному gs (`AggroPolicy`, `MeleeTask`, `NPCSkillSession`), значення з `MONSTER_CONFIG`:

- Монстр, якого вдарив гравець, бере його в список агро (рейдж = шкода). Агресивний монстр (`aggressive_mode`) сам бере найближчого гравця в радіусі `sight_range`. Монстр з `attack_player` 0 або без `id_normal_attack` не б'є гравців.
- Ціль — гравець з найбільшим агро. Гравця прибирають зі списку, коли він далі за `aggro_range`, пішов з лінії чи світу, помер, або не бив монстра `aggro_time` секунд. Коли монстр відбіг від місця, де почався бій, далі ніж `attack_follow_range`, бій закінчується.
- Монстр біжить до цілі зі швидкістю `run_speed` (`object_move` гравцям навколо, позиція в skillhost) і в радіусі скіла б'є звичайною атакою (`id_normal_attack`, рівень 1) через skillhost: ті самі libskill, кулдаун і час касту, що в gs. Пасивний скіл монстра (`passive_skill`) skillhost вчить при реєстрації, як `NPCSpawner`.
- Коли бити нікого, монстр біжить назад туди, де почав бій, отримує повне HP і знову блукає.
- skillhost: у `ADD_NPC` після базових властивостей іде звичайна атака, пасивний скіл з рівнем і `diverse_pray_time[4]` (час фаз атаки, `ObjectInterface::GetDiversePrayTime`; без нього libskill відмовляє в атаці), подія 0x86 — радіус атаки (`NpcCastRange`), команда 0x0A — удар монстра по цілі. Старий skillhost з новим gogs працює, але монстри не б'ють; новий skillhost зі старим gogs теж працює.

### Тіла, агро від скілів, допомога, політики монстрів (2026-12-09, `npc_ai.go`, `npc_policy.go`, `npc_luatab.go`)

- Розмір тіла: тіло монстра = `size` з `MONSTER_CONFIG` × strong factor, у гравця 0 (як `Object` у gs). Радіус удару = радіус скіла + тіла (`ActiveImpl::NPCSkillRange`). skillhost отримує тіло в кінці `ADD_NPC` і віддає його libskill (`GetBodySize`, `QueryObject`).
- Агро тепер дає сама libskill: шкода і дебафи (`BeAttacked`, `BeCursed` → `ObjectInterface::AddAggro`, подія 0x87), лікування і бафи (`BeBlessed` → `AddAggroToEnemy`, 0x88: агро на того, хто лікує, отримують усі монстри, що б'ються з вилікуваним), провокація (`Taunt` → `BeTaunted`, 0x89: провокатор — ціль на задані секунди). Зі старим skillhost агро, як і раніше, рахується з втрати HP.
- Допомога сусідів: як `NPCImpl::OnEnterCombat` — якщо в монстра `ask_help_mode` (@244) не 0, на початку бою монстри в радіусі `ask_help_range` (@248), чия маска `monster_faction_can_help` (@256) перетинається з `monster_faction_ask_help` (@252) і які ще не б'ються, беруть його агро (до 5 записів). Те саме робить операція тригера 25. У даних світів 2/3/7 жоден монстр цього не має, тож поведінка там як в оригіналі — без допомоги.
- Політики: `common_strategy` (@300) > 0 — номер `PolicyGroup` з `config/script/policydata.lua`, тригери з `config/script/triggerdata.lua` (584 тригери, 252 політики). Події: народження, смерть, початок/кінець бою, таймери, HP менше/більше, відстань, випадковість, дані сцени/спільні дані, кількість у списку агро. Операції: скіл (монстр біжить у радіус скіла і кастує, ціль — перший/другий/випадковий/найбільше/найменше HP/сам), миттєвий скіл, увімкнути/вимкнути/виконати тригер, таймери, скинути агро, break, дані сцени і спільні дані, допомога. Решта операцій (виклик монстрів, фрази, перетворення, втеча, зникнення тощо) поки лише пишеться в лог один раз. skillhost: команда 0x0B (скіл політики), відповідь 0x8A (0 — каст, -1 зайнятий, -2 далеко + радіус).

Скриптові політики, виклик монстрів і фрази з тригерів: розділ «Скрипти монстрів і хвилі». Ще не зроблено: згасання агро (`aggro_half_decay`), невразливість під час повернення.

### Інвентар (2026-12-09, `internal/gogs/inventory.go`)

Як в оригінальному gs (`PlayerImpl` `_normal_backpack`/`_equip_backpack`/`_servant_backpack`/`_equipment`/`_temp_inventory`, `Inventory`, `item`, `PlayerController::CommandHandler`):

- Сумки беруться з `RoleBag` ролі: 0 — звичайна, 1 — для спорядження, 2 — для слуг (розмір з `NormalCapacity`/`EquipCapacity`/`ServantCapacity`, обмежений 48..320), 3 — одягнене (10 місць), 4 — тимчасова (у gs розмір 0, тож речі з неї не показуються). Речі з номером місця за межами сумки не завантажуються (як `InitFromDBData`), але й не губляться.
- Кожна річ: шаблон з `data_base` (`ITEM_COMMON_PROP` у кожному типі речі: ціна, `pile_num_max`, `proc_type`). Кількість обрізається до межі стопки, `proc_type` = шаблон з бітами прив'язки з бази (`TrimBindState`). Речі без шаблону або з `NeedInit` (0x20000000) лишаються як є, без змін.
- `get_all_data` (8) і `get_own_wealth` (262): сумки детально (`self_inventory_detail_data` 76) або коротко (75) за прапорами запиту, гроші (126, межа 2 000 000 000), алмази (125 = `CashTotal - CashUsed`), прив'язані алмази (124). У заголовку сумки є рівень ефекту спорядження: сума заточки (essence 1, байт 1) і рівнів каменів (essence 3) одягнених речей проти порогів з `SPECIAL_ID_CONFIG` (`effect_require_enhance_lvl`/`effect_require_gem_lvl`), не менше `MaxEffectLevel`.
- `get_inventory_data` (22), `get_item_info` (20), `get_item_info_list` (21) — як у gs.
- `swap_item` (16) в одній сумці міняє місця (відповідь 71 + розблокування місць 86). Між сумкою спорядження і одягненим — одягнути (`equip.go`, розділ нижче).
- `move_multi_item` (17): перенесення, розділення стопки, складання в стопку; перша помилка зупиняє решту (кількість 0 у відповіді 72); кулдаун 5 с, як у gs.
- `sort_backpack` (18): нове розкладання сумки, будь-яка помилка — відповідь з 0 і сумка без змін; кулдаун 5 с.
- `destroy_item` (23): лише в сумках, тип має збігатися, речі з `proc_type` 0x20 не знищуються; відповідь `player_drop_item` (85) з типом 3.
- `move_item` (15) gs завжди відхиляє (`ErrorCommand`), gogs так само.
- Збереження: з `save_roles: true` сумки 0..3, гроші й прив'язані алмази пишуться в `RoleBag` (`DataMask` 0x01) лише якщо щось змінилося. Тимчасова сумка і викуп пишуться як були. Перед повторним входом стара копія ролі спочатку зберігається, а потім роль читається з бази.

Ще не зроблено: використання речей, отримання речей і грошей (дроп, завдання), продаж і викуп, термін дії речей, `NeedInit`-речі.

### Одягнути спорядження і характеристики (2026-12-09, `internal/gogs/equip.go`, `skillhost/items.cpp`)

Як `PlayerImpl::CmdEquipItem` gs:

- `swap_item` (16) між різними сумками: лише сумка спорядження (1) і одягнене (3), у будь-якому порядку, інакше `ErrorCommand(3)`. Мертвий гравець — помилка 0x16. Порожнє місце в сумці або річ не для цього місця (`equip_mask` шаблону `EQUIPMENT_ESSENCE`) — 0x29. Тому «зняти» (порожнє місце в сумці) gs не дозволяє, gogs так само.
- Далі все робить код gs у skillhost: вимоги (рівень, професія, стать), `CheckCandDoEquipTransfer` (той самий тип і маска, заточка старої речі не вища за `PlayerTemplate::GetEnhanceLvlMax(рівень)`, камені старої вміщаються у вільні гнізда нової), `TransferEnhanceAndGem` (заточка й камені переходять на нову річ, яка тоді прив'язується), обмін, `RefreshEquipment` і прив'язка при одяганні. Речі з `NeedInit` gs генерує при цьому сам (`MakeItemEntry`), gogs зберігає вже згенеровану.
- Клієнту, як у gs: `swap_item` (71) `(1, 3, inv, eq, ефект)`, `self_item_info` (73) для (3, eq) і (1, inv), `equipment_info_changed` (89: crc спорядження, id, ефект, tid зброї) гравцю і всім навколо, ще раз 73 для (3, eq), якщо річ прив'язалась, нові характеристики `self_get_ext_property` (37) з `diffTip = 1`, розблокування обох місць.
- Характеристики: skillhost завантажує систему предметів gs з образу `gs` (глобальні конструктори, `itemdataman::load_data`, `InitAllAddon`, `ItemManager::InitFromDataMan`, таблиці активностей, `PlayerTemplate::Load`) з папки, де лежить `gs` (там мають бути `gs.conf` і `config/`, як у `/data/server2/game`). На кожного гравця — `ActiveImpl` і `Inventory(3, 10)` gs, тому одягнене дає рівно ті самі HP, захист, атаку й аддони, що в gs (`EquipItem::OnActivate`, `property_policy::UpdatePlayer`). Бій у skillhost одразу йде з новими характеристиками.
- `self_get_ext_property` (37) також при вході у світ (`diffTip = 0`, як `PlayerEnterWorld`) і на `self_get_property` (33, `diffTip = 1`).
- Якщо skillhost не запущений або без системи предметів (`-noitems`, або дані gs не знайшлись): gogs міняє речі сам після перевірки `equip_mask`, але характеристик це не змінює.
- Швидкість маунта: на маунті gogs додає до `mount_speed` у 37 швидкість ступеня маунта (`MOUNT_STAGE_CONFIG speed` для `MOUNT_CONFIG stages[рівень-1]`, як `MountBuff` → `EnhanceMountSpeed` у gs) і надсилає 37 знову при посадці й спішуванні (`mount_speed.go`). Базова швидкість маунта професії лише 0.1, без цього клієнт стоїть на місці.
- Базові характеристики професії (`_BuildPlayerProp`) skillhost бере з `PlayerTemplate` gs, заповненого `PlayerTemplate::Load`: там швидкості бігу, маунта й польоту (з 2026-12-10; до того швидкість бігу в 37 була 0, і клієнт біг на місці).
- Перевірки gs (`ASSERT`) у коді предметів skillhost лише пишуть у лог, а не зупиняють процес (у gs вони падають навмисно). Без таблиць активностей (`tab/act_templ.txt`) skillhost бере порожні.

Протокол skillhost (додатки, сумісні в обидва боки): хвіст `ADD_PLAYER` `u8 жінка, u16 n, n речей`; `0x0C` одягнути `{i64 роль, u16 inv, u16 eq, річ}` → `0x8B {роль, inv, eq, i32 ret (0, -1 = немає системи предметів, інакше помилка gs), u8 прив'язалась, u16 crc, річ одягнена, річ у сумці}`; `0x0D` характеристики `{роль}` → `0x8C {роль, u16 crc, 364 байти extend_prop _cur_prop}`. Річ: `i32 tid, location, index, count, mall, max, i64 guid, i32 proc, expire, client_size, u32 довжина, дані` (`GDB::itemdata`).

Пам'ять skillhost зростає приблизно на 45 МБ (дані gs), старт на ~2 с довший. Старий skillhost не знає команди 0x0C: з ним одягання закінчується через 5 с помилкою 0x29 (місця розблоковуються), тому gogs і skillhost оновлювати разом.

Виконано (2026-12-15, `appear.go`): вигляд інших гравців (`skinId`, `equipCRC`, `branch`, `power`, шлюб, крила/гільдія/титул в `infoState`, `get_others_equipment` 30 → `equipment_data` 88, `query_player_info` 279 → `player_info_list` 2). Ще не зроблено: бафи від наборів (suit) перевіряються кодом gs, але не тестувались окремо.

Тест: `TestEquipLocal` (дані gs) і `TestEquipSkillhost` (як `TestCombatSkillhost`; `GOGS_GS_BIN` — `gs`, поруч із яким `gs.conf` і `config/`): max HP 6100 → 8100 після одягання речі 10, повторна реєстрація зберігає характеристики, друга річ на те саме місце повертає першу в сумку.

### Досвід, гроші і дроп (2026-12-10, `internal/gogs/reward.go`, `skillhost/reward.cpp`)

Як у gs `NPCImpl::OnDeath` → `DispatchExp` і `DropReward` → `DropMananger::GenerateRewardForPlayer`:

- Досвід. skillhost веде список шкоди монстра (`AddHurtEntry`: шкода і рівень гравця на момент удару). Після смерті досвід монстра ділиться за шкодою: `exp * шкода / max(уся шкода, max HP) + 0.5`, або весь досвід, якщо `exp_mode` 2. Досвід монстра = `MONSTER_CONFIG exp * exp_factor` (`exp_mode` 2: `100 * exp_factor`), gogs передає його в `ADD_NPC`. Гравець далі ніж 60 м від трупа нічого не отримує (`MSG_EXP`). Далі `ReceiveExp`: штраф за різницю рівнів (`PlayerTemplate::GetExpPunishment`) або `GetTaskExpFactor` для `exp_mode` 2. Потім `IncExp`: на максимальному відкритому рівні надлишок іде в накопичений досвід (`exp2`, `RoleDetail.StoreExp`).
- Рівень. `LevelUp` з тими самими перевірками gs (`GetMaxOpenLevel`, `level_limit` з `g_config`, `GetLvlupExp`). Рівень +1, базові характеристики з `PlayerTemplate::_BuildPlayerProp`, HP і MP повні. Клієнту: `receive_exp` (31, причина 2 з x, z), `player_exp` (32), при новому рівні `level_up` (33) гравцю і всім навколо, нові характеристики (37 з `diffTip = 1`). Ctrl отримує `SyncRoleData` з новим рівнем. Рівень, досвід і накопичений досвід пишуться в `RoleDetail` при збереженні.
- Дроп. Власник дропу — гравець з найбільшою шкодою. Предмети: `generate_item_from_monster` (таблиці дропу монстра, `MONSTER_CONFIG` з 804, 12 таблиць) і `GenItemFromConfig`, гроші: `generate_money_from_monster`. Предмети генерує код gs (`ItemManager::GenerateItem`, аддони, якість). Штраф дропу gs і так перезаписує на 1.0, втома 1.0.
- Речі на землі. Кожна річ і кожна купка грошей стає matter біля трупа (`GetDropPosOffset`: 2/8/10/12 м за кількістю + розмір тіла, висота з рельєфу). Клієнт бачить `matter_enter_world` (13), а при підході `matter_info_list` (5) і `object_leave_slice` (8) при відході. C2S `pickup_matter` (22) у цьому gs нічого не робить: власник підбирає сам після затримки (`GetPickUpDelaySec` за якістю: `green/blue/rare_drop_show_time` з `g_config`, інакше 1 с; гроші `money_drop_show_time`). Підбір: гроші → `pickup_money` (78); річ → у сумку за типом (`GetLocation`: спорядження в сумку 1, слуги в 2, решта в 0), спершу в стопки, потім у вільне місце, прив'язка при підборі (`proc_type` 0x100), `pickup_item` (79); усім, хто бачив, `matter_pickup` (25). Якщо сумка повна, річ лежить далі і пробує ще раз через ту саму затримку. Через 30 с річ зникає (`object_disappear` 16).

Протокол skillhost (додатки, сумісні в обидва боки): хвіст `ADD_PLAYER` після речей `i64 exp, i64 exp2`; хвіст `ADD_NPC` після розміру тіла `i64 exp, u8 exp_mode`; подія `0x8D {i64 роль, i32 отримано, u8 тип (0 досвід, 1 накопичений), f32 x, z, i64 exp, i64 exp2, u8 рівень, u8 новий рівень}`, після нового рівня ще `0x85` і `0x8C`; подія `0x8E {i64 монстр, i64 власник, i32 світ, f32 x y z, f32 тіло, u16 n × {u32 гроші, u8 затримка}, u16 n × {u8 якість, u8 затримка, річ}}`.

Спрощення: немає команд (весь досвід за шкодою кожному окремо, без бонусів команди), коефіцієнтів досвіду (предмети, етап сервера, подвійний досвід), втоми й антизалежності, поступової появи речей; гроші на землі теж живуть 30 с (у gs без кінця). Без системи предметів у skillhost (`-noitems` або дані gs не знайшлись) вбивства не дають ні досвіду, ні дропу.

Тести: `TestRewardExpPackets`, `TestRewardMatters`, `TestMatterInfo` (пакети розбираються за схемою клієнта), `TestRewardSkillhost` (як `TestCombatSkillhost`): воїн 30 рівня вбиває монстрів 22..29 рівня світу 2 з таблицями дропу; досвід приходить (наприклад, +36 за монстра 22 рівня), гроші й предмет (у таблицях шанс близько 7 % за вбивство) самі підбираються в сумку. У монстрів 1..10 рівня стартової зони таблиць дропу немає взагалі, лише гроші.

### Квести, етап 1 (2026-12-17, `internal/gogs/task.go`, `skillhost/tasks.cpp`)

Логіку квестів робить оригінальна `libtask.so` gs, завантажена в skillhost так само, як `libskill.so`. gs дає їй гравця через `TaskInterface`; у skillhost цей клас наш:

- Методи, що читають або змінюють гравця (сумки, гроші, рівень, місце, титули, скіли), беруть стан зі знімка, який gogs шле з кожною подією, а зміни повертають gogs як дії (`0x90`).
- Методи, що працюють лише з даними квестів (`GS_OnTaskCheckState`, `SlowDelv`, `FastDelv`, `CheckFinish`, `OnHeartbeat`, рандом і т. ін.), виконуються з образу gs. Решта методів gs `TaskInterface` перехоплені (`jmp` на наш код або на "повернути 0" з одним рядком у лозі). `PlayerImpl::IsDeliverLegal` теж наш.
- Імпорти libtask, які є в gs (lua 5.1, `elementdataman`, регіони, `UENET::Octets::Rep::null`), переписані в її GOT на адреси образу gs. Шаблони квестів: `ATaskTemplMan::Init` з `tasks.bytes` (`gs.conf [Data] task_data`), скрипт `config/taskscript/TaskEvent.lua` у lua-стані gs.

Події (як у gs):

- Вхід: `player_task::InitTaskData` + `GS_AfterLoadData` з `RoleTask.TaskData`, потім `GS_OnPlayerEnterWorld`. Нова роль починає з порожніх даних.
- Серцебиття раз на секунду: `TaskInterface::OnHeartbeat` (автовидача повільних квестів раз на 30 с, швидких щосекунди, перевірка провалу й виконання).
- Вбивство монстра: `OnTaskKillMonster(tid, рівень)` для власника вбивства (найбільша шкода), якщо `GetFinishMethodMask & 1`. Новий рівень: `OnTaskPlayerLevelUp`. Підбір речі: `OnTaskGetItem`.
- `get_all_data` з `detail_task`: `task_data` (115) = `PlayerTaskData::SaveForClient`. `task_notify` (55) має бути рівно 7 байт (`task_notify_base::get_size` 5 + команда), інакше `error_message`; 5 байт ідуть в `OnClientNotify`. Зміни квестів клієнт отримує як `task_var_data` (116).

Нагороди: досвід (`receive_exp` причина 4, параметр = квест), гроші (`deliver_money` 118 з причиною 4, витрата `spend_money` 84), предмети (згенеровані кодом gs, у сумку за типом, `obtain_item` 77; повна сумка: лист, див. «Пошта»), забрати предмети (`player_drop_item` 85, тип 2, параметр = квест), телепорт. Ще не зроблені й лише логуються: титули, кеш і прив'язаний кеш, скіли; у знімку немає VIP і титулів, команди немає.

Збереження: дані квестів пишуться в базу (`PutRole` маска 0x02) лише з `save_tasks: true` у gogs.yaml, і лише якщо skillhost їх прочитав і вони змінились. З 2026-12-23 ключ увімкнено в усіх yaml репозиторію (`gogs_line2..5.yaml`, `cross/game/gogs.yaml`); з 2026-12-27 `save_tasks` увімкнено і без ключа; лише з `save_tasks: false` квести працюють до виходу і забуваються, а дані ролі в базі не чіпаються. `GetRole` тепер читає з маскою 0x0B (з квестами).

Протокол skillhost: `0x10 {i64 роль, u32 n, дані, знімок}` → `0x91 {i64 роль, u8 0 квестів немає / 1 завантажено / 2 дані не прочитались}`; `0x11 {i64 роль, знімок, u8 подія, u32 n, аргументи}`; `0x12 {i64 роль}` → `task_data` через `0x82`; `0x13 {i64 роль}` забути; `0x90 {i64 роль, u16 n, дії}`. Події й дії описані в `skillhost/tasks.h`. Хвіст `0x8D` тепер `u8 причина, i32 параметр` (gogs читає його, лише якщо він є). Ключ skillhost `-notasks` вимикає квести.

Дві пастки при збиранні skillhost з libtask: заглушки для імпортів zlib перехоплювали `uncompress` самого gs (`data_base.bytes` не розпаковувався, падіння в `addon_data_man`), тому build.sh не робить заглушок для того, що дає libz; наш `base_wrapper` (wrapper.h) був експортований і підміняв деструктори й vtable `base_wrapper` libtask (подвійне звільнення в `ATaskTempl::NotifyClient`), тепер він `visibility("hidden")`.

Тести: `TestTaskNotifySize`, `TestTaskActions`, `TestTaskSkillhost`: нова роль 1 рівня після входу отримує 272 активні квести (здебільшого приховані лічильники, наприклад 3286..3314) і кілька нагород, `task_data` близько 18 КБ. Чи збігається це з тим, що видає gs, треба звірити на справжній ролі. Етап 2: розмова з NPC (`service_hello`, `service_serve`: взяти і здати квест).

### Квести, етап 2: розмова з NPC (2026-12-17, `internal/gogs/npc_service.go`)

Як у gs (`PlayerImpl::SayHelloToNPC`, `ServiceNPC::MessageHandler`, `task_in/task_out_executor`):

- `service_hello` (5) `{i64 npc}`: сервісний NPC (не монстр, живий, той самий світ, тут до 20 м) відповідає `npc_greeting` (single data 1016) `{i64 npc}`. Гравець запам'ятовує цього NPC і місце.
- `service_serve` (7) `{i32 тип, u32 len, вміст}`: як `CanUseService`, тобто той NPC, до якого звертались, не далі 10 м від місця привітання, той самий світ. Тип 7 (`task_out`, 13 байт: u8 прапор, u32 квест, ...) → `OnTaskCheckAndDeliver(квест, npc)`. Тип 6 (`task_in`, 8 байт: u32 квест, ...) → `OnTaskCheckAward(квест, npc)`. Неправильна довжина або прапор не 0 дає `error_message` 0x182. Для `GetUnitTemplID` і `GetUnitPos` libtask бачить цього NPC у знімку.
- Список квестів самого NPC (дані `task_out/task_in provider`) тут не перевіряється. У цьому data_base послуги квестів є лише в 5 записах `NPC_CONFIG`, а умови квесту перевіряє libtask. Більшість квестів клієнт бере і здає через `task_notify` (етап 1: `ManualTrig`, `AutoDelv`, `CheckAwardDirect`, `GetAward`).
- Інші послуги (крамниці, телепорти тощо) і `service_get_content` (6) поки лише рахуються в статистиці.

Тест: `TestTaskSkillhost` вітає сервісного NPC світу 2 (з іншого світу відмова), потім просить і здає квест через нього; події доходять до libtask.

### Квести, етап 3: нагороди (2026-12-17)

Що реально є в `tasks.bytes` (3549 квестів, порахував skillhost по шаблонах libtask): нагороди найчастіше дають предмети, досвід, гроші, бафи (492), очки досягнень (538), репутацію (339), титули; цілі здебільшого вбивства (2560), час в інстансі (810), дійти до зони (737), чекати (669), видобуток (463).

Зроблено в skillhost (`tasks.cpp`) за gs:
- `DeliverAchievementPoint` / `GetAchievementPoint`: як `PlayerImpl::ModifyAchievementPoint` (межа 200000000), потім `OnTaskGetAchievementPoint`. gogs зберігає `RoleDetail.achievement_point` і шле `player_achievement_point` (137).
- Репутація типу 0 (`DeliverRegionReputation`, `SetRegionReputation`, `GetRegionReputation`): `PlayerReputation` з образу gs (`SetReputationList`, `SetReputation` з межами таблиці репутацій, яку заповнює `ItemManager::InitFromDataMan`). Як `PlayerImpl::ChangeRegionReputation`: 60/61 не ростуть поза гільдією, 49 не зменшується, приріст 54 іде й у 52, приріст 53 у 51. gogs зберігає `RoleDetail.reputation_data` (264 байти) і шле `player_change_reputation` (139). Не зроблено: побічні дії id 63 (VIP), 60/61 (`SendSyncRoleData`), 57; приростові типи (лише в лог, 0). Репутація гільдії (тип 1) — див. «Супутники й монстри, викликані завданнями».
- `GetFightValue` = `RoleDetail.fight_value`, `GetFaction` = `camp_index` (255 → -1).
- Квестові бафи (`DeliverBuff`, `HasBuff`, `GetBuffLev`, `GetBuffRemainTime`, `TakeAwayBuff`): з 2026-12-17 справжні бафи, див. «Бафи».

Знімок (op 0x10 / 0x11) після NPC тепер має `u32 achievement, u32 fight value, i32 faction, u16 n, reputation_data`; дії 10 (`i32 id, i32 нове значення, u8 notify, u16 n, reputation_data`) і 11 (`u32 очки`). Старий skillhost з новим gogs (і навпаки) не працює: ставити разом.

Збереження: очки досягнень і репутація пишуться в PutRole, щойно квест їх змінив (як гроші й предмети, також без `save_tasks`).

Ще не зроблено (наступні кроки): видобуток (463 цілі, з етапу 4 є), інстанси (810, є), виклик монстрів і юнітів квестами (є, див. «Супутники й монстри, викликані завданнями»), «інтеграл» повернення.

Тест: `TestTaskRewardsSkillhost`: гравець 20 рівня здає квест 224 (+10 очок досягнень) і квест 10 від NPC (репутація 51 = 1000), клієнт отримує 137 і 139, PutRole їх несе.

### Квести, етап 4: копалини (2026-12-17)

Копалини (точки збору) з `objgen` тепер з'являються у світах gogs (`mine.go`). Область копалини в objgen має 64-байтовий заголовок (кількість типів, позиція, напрям, розмір по X і Z, autoRevive, контролер, maxNum, id) і записи `{тип, tid, refresh, number, зсув висоти}`; у `gamedata.Mine` ці поля названі `TID, Num, Refresh, Unk, F`, тож tid = `Num`, кількість = `Unk`. Контролери фільтруються так само, як для NPC.

Копалини є в більшості звичайних світів: наприклад світ 2 (7), 6 (20), 9 і 54 (по 56 у 50 областях), 10 (11), 12 (8), 61 (23), 52 (1 з 25 областей, решту вмикають контролери). Квестові копалини в інстансах ще недоступні, бо інстансів у gogs нема. Копалини світів 10, 12 і 54 не мають таблиць дропу: те, що вони дають, видає квест через libtask.

Як у gs:
- Копалини з'являються ліниво, коли у світ заходить перший гравець, у випадковій точці області, на висоті землі плюс зсув. Клієнт бачить їх у `matter_info_list` (tid, позиція, напрям, масштаб 1, positionType 1, стан 0).
- C2S `gather` (32, 18 байт `{i64 mid, u32 task, u32 task2}`): перевірки зайнятості (50), рівня (14 / 54, `level_max` 0 = без межі), квестів копалини (51), відстані `gather_start_range` (2). Далі `player_gather_op_start` (91) усім поряд і таймер `time_min..time_max`.
- Після таймера: знову відстань `gather_end_range`, живий і в тому ж світі, інакше `player_gather_stop` (92). Успіх: `player_gather_end` (93), дроп чотирьох таблиць `MINE_CONFIG` через `itemdataman::GenItemFromDroptable` в skillhost (op 0x14, відповідь 0x8E, як дроп монстра), подія квестів `OnTaskMining`. Непостійна копалина зникає (`object_disappear`) і з'являється знову через `refresh` секунд (не менше 5).

**Набори копалин** (2026-12-27). Область може вказувати не на копалину, а на `MINE_PACK_CONFIG` (`MinePackageSpawner` у gs): кожна копалина вибирається з набору за шансами, після збору на її місце вибирається нова (`pickMine`, `spawnPackMine` у `mine.go`). Раніше gogs такі області мовчки пропускав, тому в Чистилищі (9, 52, 54) не було золотої й алмазної руди та поранених героїв (набори 5933, 5934, 5396 по 14 штук; завдання 458, 459, 457). Те саме в садибі 55 (набір 12127) і на полі війни хаосу 160 (7849–7851). Невідомий номер тепер пишеться в лог (`mine … unknown`). Тести: `TestPickMine`, `TestPurgatoryMines`, `TestPurgatoryQuests`.

Протокол skillhost: op 0x14 `{i64 копалина, i64 власник, i32 світ, f32 x y z, u8 4, 4 × u32 таблиці}`; подія квестів 11 (`TEV_MINING`, `u32 tid копалини`). skillhost і gogs ставити разом.

`colddown` (після збору постійної копалини) і `protect_time_on_born` дають помилку 10 (у цих світах обидва 0).

Решта (копалини гільдій, спільні, з умінням чи бафом) — у розділі «Світ: збереження, розклад, зони, польоти, копалини» в кінці. Не зроблено: динамічні копалини `dynobjgen`.

Тест: `TestMineSkillhost`: у світі 54 з'являються копалини, клієнт їх бачить, збір з чужим квестом відхилено, звичайний збір дає 91, 93, подію 11 у skillhost і зникнення копалини.

### Квести: зони світу (2026-12-17)

Артем у грі: при спробі взяти квест у NPC клієнт писав, що треба бути в певній зоні, хоча персонаж стояв поруч. Причина: у skillhost не було регіонів світів. Умова квесту «бути в регіоні» (`CheckRegion`, тип умови 16, 176 умов видачі) і ціль «дійти до регіону» (`HasPlayerReachRegion`) беруть регіони світу через `TaskInterface::GetWorld` → `World::GetRegionMan` (`*(World+0xe0) + 0xb8`), `World::GetWorldTID` (`World+0x70`) і `WorldTemplateManager::Get(world) + 0xb8`. Раніше `GetWorld` давав порожню заглушку, тож будь-яка така умова не виконувалась.

Тепер skillhost читає з gs.conf секції `[World_*]` (`tid`, `path`) і `[WorldConfig]` (`root_path`, `region_data`). Для світу, про який питає квест, він робить замінник gs World і WorldTemplate з справжнім `UERegionMan` (код gs з образу: конструктор, `SetWorldTID`, `InitData(<root><path>region.bytes)`). Підміняються `TaskInterface::GetWorld`, `WorldTemplateManager::Get` (і в libtask, і в образі gs). `World::IsRegionActive` як і раніше завжди true (контролерів регіонів у gogs нема). gogs не змінювався.

З `-v` skillhost пише результат видачі квесту від NPC: `take quest N at NPC M: given/refused`.

Тест: `TestTaskRegionSkillhost`: квест 519 (регіон 2652 світу 10) не видається за межами регіону і видається всередині. Зі старим skillhost він не видавався ніде.

### Обмінники NPC (2026-12-17)

У цій грі «магазин» у NPC це обмінник (`EXCHANGE_STORE_CONFIG`, 120 магазинів, 2854 обміни `ITEM_EXCHANGE_CONFIG`). Продавців за гроші (`vendor`) у data_base нема зовсім. `fast_shopping` (71) — див. «Покупки за кристали».

C2S `player_exchange` (123, `{i32 store, i32 exchange id}`) робить те саме, що gs `PlayerExchange::ExchangeItem` (`exchange.go`). Перевірки й коди помилок (`error_message`) у порядку gs:
- магазин є (1), обмін є в `store_items` (1), запис обміну є (1); у випадковому магазині (2 штуки) — лише те, що в ньому зараз (див. «Покупки за кристали»);
- місце в рюкзаку типу предмета (0x12);
- ліміт обміну: довгий кулдаун `(1<<32)+id`, не більше `is_limited` (9);
- рівень min/max (0xe), `prof_mask` (0x89), бойова сила (0xe), репутація (0x17a), предмети-ціна (0x15), гроші (4);
- денні ліміти предметів-ціни `DAILY_EXCHANGE_LIMIT_ITEM_CONFIG` (1672, 2163, 2518, 3536) (0x99), лічильник до 05:00, зберігається в `RandomStoreData`; для випадкових магазинів не діють.

Потім gogs списує гроші й предмети (`drop_item` тип 6), шле `exchange_limit_item_info` (284), якщо були лімітовані предмети, просить skillhost видати предмет (подія квестів 12 `TEV_EXCHANGE` `{u32 id, u32 tid, u32 кількість, u8 bind}`: `DeliverItem` + `OnTaskExchange`), ставить кулдаун і шле `set_long_cooldown` (253). Період ліміту з `reset_type`: 1 день, 2 тиждень, 0 назавжди, інше день. День починається о 05:00, тиждень у понеділок о 05:00.

Кулдауни зберігаються в `RoleDetail.LongCooldownData` у форматі gs `long_cd_manager` (`i32 0, u32 n, n × {i64 key, u8 type, u8 count, 2 байти, i32 time}`) і йдуть у PutRole, коли змінились. На `get_all_data` gogs шле `long_cooldown_data` (250).

Відхиляються з кодом gs, бо на лінії gogs цього ще нема: досвід сховища (0x93), поверх вежі (0x14d), спорядження як ціна (0x15; gs повертає матеріали заточки). `active_task_id` магазину (3 магазини) не перевіряється. Предмет видає skillhost, тож квести ролі мають бути завантажені.

Тести: `TestLongCoolDown` (ліміти, 05:00, формат збереження), `TestExchangeSkillhost` (магазин 8473, обмін 8456: два обміни дають 2163, списують 2167 і гроші, третій відхилено з кодом 9, кулдаун у PutRole, без предметів код 0x15).

### Використання предметів (2026-12-17)

У цьому gs з рюкзака можна використати тільки один вид предметів: `TASKDICE_ESSENCE` (324 предмети: скрині, свитки, набори, усі зникають після використання). Тіла інших предметів (спорядження, душі, медалі, матеріали) лишають `ItemBody::OnUse`, який відмовляє. Зілля як окремого виду в data_base нема.

C2S `use_item` (232, `{u8 where, u16 index, i32 tid}`) робить те саме, що gs (`useitem.go`):
- `PlayerImpl::PlayerUseItem`: рюкзак (0..2), індекс у межах, tid збігається, предмет можна використати; інакше нічого не шлеться;
- `TaskDiceItem::IsItemCanUse`: кулдаун 27 (помилка 0xa); кожен квест з `task_lists` має пройти `TaskInterface::CheckCanDeliverTask(task, true)` (помилка 0x11);
- `TaskDiceItem::OnUse`: випадковий квест за ймовірностями (`UEBASE::RandSelect`: перше `p >= r`, інакше `r -= p`), `OnTaskCheckAndDeliver(task, 0)` (помилка 0x11), кулдаун 27 на 1 с і `set_cooldown` (54);
- `PlayerImpl::UseItem`: мінус один предмет, `player_use_item` (1025, `{u8 0, u16 where, i32 index, u16 tid}`, як шле gs) і `player_drop_item` (85, тип 6).

Квестову частину робить skillhost: подія квестів 13 (`TEV_USE_ITEM` `{u8 where, u16 index, u32 tid, u32 вибраний квест, u8 n, n × u32 квести}`), відповідь дією 12 (`TACT_USE_ITEM` `{u8 where, u16 index, u32 tid, i32 результат}`). `CheckCanDeliverTask` береться з образу gs. Що дає скриня (предмети, гроші, досвід, репутацію), видає квест так само, як звичайні нагороди квестів. Листи з нагород квестів — див. «Пошта».

Виправлено в skillhost: досвід за квест до першого вбивства монстра після запуску skillhost ронив skillhost (таблиці рівнів gs підтягувались тільки при вбивстві, `incExp` викликав нульовий вказівник). Тепер `incExp` спершу викликає `reward_ready()`.

Тести: `TestRandSelect`, `TestUseItemSkillhost` (скриня 3795: квест 2645 видається й одразу нагороджує, предмет 2066, досвід, гроші; мінус одна скриня; друге використання за 1 с відхилено; чужий tid нічого не робить).

### Інстанси (підземелля) (2026-12-17, `internal/gogs/instance.go`)

gogs сам тримає інстанси на своїй лінії. Створити інстанс можна C2S `create_instance` (40, `{i32 tid, i64, i64}`) або квестом (`TaskInterface::CreateInstance` у skillhost, дія квестів 13 `TACT_CREATE_INSTANCE {i32 tid}`; інстанс відкривають, наприклад, квести 25 → 63, 36 → 811, 507 → 5020). Перевірки й коди як у gs `InstanceManager::RequestCreateInstance`:
- уже в інстансі (0x17d), нема `DYNAMIC_INSTANCE_CONFIG` (0x176);
- особистий інстанс: тип 0/2/3/12 або тип 1 з `min_team_members` 1, коли гравець без команди; решта йде командою (див. «Команди: етап 3»); тип 14 — «Лабіринт оракула», див. окремий розділ (0x176), вежа (тип 12) у команді теж (0x1ad);
- мертвий (0x177), рівень (0x178), пройдене раніше підземелля (0x18b: оцінка ≥ потрібної хоча б в одному з двох, зсуви 0x94/0x98 і 0x9c/0xa0), денний ліміт (0x179), предмет-умова в рюкзаку (0x17b);
- відповідь завжди `instance_create_result` (100) `{i32 код, u32 tid, i64 роль}`.

Поля запису беруться за сирими зсувами (назви перших полів у схемі зсунуті): 0x14 світ (карта), 0x40 вихід при смерті, 0x44 час, 0x48 монстр перемоги, 0x4c контролер, 0x50 маркер появи, 0x54 маркер воскресіння, 0x5c/0x60 квести, 0x64 відлік після кінця, 0x74 денний ліміт, 0x78 спільний ліміт, 0x84/0x88 рівні, 0xa4/0xa8/0xac предмет-умова (id, потрібно, забирається).

Копія карти: свій ключ світу (30000 + слот; гравці, NPC, копалини й дроп копії окремо від звичайного світу), id інстансу 0x60000000 + номер. Монстри з'являються одразу; маркери `role_in_war` 5, 6, 8, 9 не з'являються: 9 з `born_place_monster_id` — точка появи, 6 з `resurrent_place_id` — точки воскресіння (найближча). Контролер `create_control_id` увімкнено.

Вхід, як в оригіналі: gogs шле ctrl `InstanceEnter` (654) зі своєю лінією → ctrl `PlayerChangeLine` причина 10 на цю ж лінію (gogs відповідає старим місцем у aux, ctrl його пам'ятає) → `PlayerLogin` тип 10 зі світом = id інстансу. Роль при цьому не йде через БД: лінія тримає її поточний стан 2 хв (квести, рюкзак, HP). Клієнт, квести й ctrl бачать номер карти, а не ключ копії.

Перший вхід (`OnEnterFirstTime`): денний ліміт (0x179, `instance_limit_data`, також `shared_copy_tid`), предмет-умова (0x17b; забирається `cost`), видаються `task_on_first_enter` і `auto_task`. На `get_all_data`: `player_instance_times_data` (110) усі, потім змінені, і `instance_first_enter` (106) `{u32 id, u8 перший}`; при помилці `instance_enter_result` (103) і вихід. `world_status`: тип світу з gs.conf, tid, залишок часу, минуло, смерті.

Перебіг (раз на секунду, як `InstanceWorldImpl::RunTick`): час вийшов → результат 1; убито монстра перемоги → 2; смерть з виходом при смерті → 3; після результату `count_down_on_finish` + 5 с, гравцям `instance_leave_time_notify` (104) `{відлік, причина}`, потім закриття 20 с (на 10 с усіх виводить), потім копія зникає. Особистий інстанс закривається, щойно всі, хто входив, вийшли (тип 1 за своїм правилом, див. «Команди: етап 3»); якщо ніхто не зайшов за 60 с, теж.

Вихід: C2S `leave_instance` (41) або відлік → 104 `{0, причина}` і `InstanceLeave` (657) до ctrl → ctrl повертає на збережене місце (причина 11, вхід на цю ж лінію). Якщо ctrl не вивів за 10 с, gogs шле ще раз. У БД роль з інстансу пишеться зі старим місцем.

Денний ліміт: gogs не змінює `LastTimeDailyUpdate` (за ним C++ gs робить усе денне оновлення), тож скидання ліміту в новий день gogs пам'ятає сам до перезапуску.

`instances_via_gs: true` у gogs.yaml повертає старий шлях: запит `InstanceCreateRequest` до ctrl, інстанс на лінії C++ gs.

Поки нема: бадьорості (vitality).

Тести: `TestInstanceLocal` (інстанс 63: створення, `InstanceEnter`, зміна лінії й вхід типу 10 у точку маркера 66, пакети 110/106, перемога над 62 → відлік 104, вихід → `InstanceLeave`, повернення на старе місце, ліміт 1, копія закрита), `TestInstanceCtrl` (перевірки й шлях `instances_via_gs`), `TestInstanceTaskSkillhost` (квест 25 відкриває інстанс 63).

### Оцінка й нагорода інстансу (2026-12-17, `internal/gogs/instance_grade.go`)

Як gs `InstanceWorldImpl::CalculateGrade` при завершенні (`SetFinish`; усе, що не перемога, стає результатом 3):
- не перемога: `instance_grade` (108) `{u32 tid, 0, 0, 0, 0, 0}` усім усередині;
- перемога: творцю інстансу, якщо він усередині, `InstancePlayerImpl::DoInstanceGradeAward`.

Оцінка = 1 + кожна з двох умов шаблону (зсув 0xb0, `{тип, значення}`, значення 0 = нема умови), не більше 3: тип 0 — смертей усередині менше значення, тип 1 — секунд від створення не більше значення, тип 2 — своя шкода / шкода всіх ≥ значення / 100. Шкода — те, що гравці зняли з монстрів копії, поки інстанс відкритий (як `OnPlayerHurt` з `NPCImpl::OnHurt`).

Нагорода оцінки (зсув 0xc0 + 40 × (оцінка − 1)): досвід (`ReceiveInstExp`, причина 9), гроші (`deliver_money` причина 10), репутація, 3 предмети (прив'язані). Краща, ніж раніше, оцінка зберігається в `InstanceGradesData` (`i32 n, n × {i32 tid, i8 оцінка}`, також для `shared_copy_tid`) і шлеться `player_instance_grades_data` (109); усі оцінки йдуть і на `get_all_data`. Перші 3 зірки додають першу нагороду (зсув 0x138: 3 предмети, прив'язані кристали, гроші, досвід, репутація).

`instance_grade` (108) як шле gs: `{u32 tid, u8 оцінка, u8 перші 3 зірки, i64 досвід, i64 гроші, i32 секунд, [перші 3: i32 прив. кристали, i64 гроші, i64 досвід, i32 id репутації, i32 репутація, 3 × {i32 предмет, i32 кількість}]}` (досвід і гроші оцінки без першої нагороди).

Гроші платить gogs. Квестову частину, досвід, репутацію й предмети робить skillhost: подія квестів 14 `TEV_FINISH_INSTANCE {u32 tid, u32 оцінка, u8 випадкова команда (0), i64 досвід, u8 n, n × {i32 id, i32 репутація}, u8 m, m × {u32 предмет, u32 кількість}}` → `OnTaskFinishInstance(tid, оцінка, 0)`, `ChangeRegionReputation`, `DeliverItem(…, bind)`, досвід з причиною 9. Квести ролі мають бути завантажені. Прив'язані кристали: див. «Кристали».

Тести: `TestInstanceLocal` (без пройденого 805/4138 відмова 0x18b; перемога за 1 с без смертей → 3 зірки вперше, 108 з першою нагородою, 109 для 63 і 4141, гроші 68 + 10000, оцінка зберігається), `TestInstanceTaskSkillhost` (нагорода через skillhost: досвід 2750, подія квесту).

### Бафи (2026-12-17, `skillhost/buffs.cpp`, `internal/gogs/buff.go`)

Причина, чому раніше бафів не було зовсім: libskill створює баф через `Substance::CreateInstance(id + 0xfff)` → `ClassInfo::GetRunTimeClass`, а `ClassInfo` у skillhost був заглушкою, тож жоден баф не з'являвся, а всі `ObjectInterface::Enhance*` / `AddBuff` теж були заглушками.

Тепер у skillhost:
- реєстр `ClassInfo` (його наповнюють статичні об'єкти libskill), справжні typeinfo `Buff` / `Substance` (`gen_stubs.py`; `dynamic_cast<SkillBuff*>` у `AddSkillBuff` інакше падає), `Buff::GetTimeLeft`, `ResetTimeout`, `SetTimer` (таймер 0x7c gs: кроки по 50 мс, `BuffOnTimer` за номером);
- свій `BuffMan` за машинним кодом gs: `AddBuff` (правила заміни за маскою 0x1000000 / 0x2000000 свій відправник, 0x400000 / 0x800000 чужий), `OperationEnv` з відкладеним виконанням, `__RawAddBuff` (`OnAttach`, тайм-аут, `OnTaskGetBuff` для гравця), видалення з причиною (1 тайм-аут, 2 таймер), `Dispel`, `DispelType`, `ClearSpecBuff`, `Modify`, `Heartbeat` раз на секунду, події EF_* по 15 пулах (масковий біт i): TranslateSend/RecvAttack, BeAttacked, AdjustDamage, AttackEnemy / DamageEnemy / KillEnemy / EnemyDodge (через `SendAttackFeedBack`), BeforeDeath, CastSkill;
- `BuffNotifier`: іконки `object_buff_notify` (50) собі й тим, хто виділив ціль (при виділенні одразу весь список), `object_buff_takeeffect` (51), видимі стани `update_visual_state` (61);
- характеристики: усі `ObjectInterface::Enhance*` зі зсувами `active_prop` gs і бітами оновлення `property_policy`; оновлення властивостей і пакети клієнту (`0x85`, `0x8C`) раз після кожного запиту gogs / тіку (`buffs_flush`), бо об'єкт бафа тримає свій `ObjectInterface` назавжди;
- лікування (`Heal`: + бонус лікування, × (1 + коефіцієнт), `player_be_healed` 169 і `notify_healer` 170), швидкість-ліміти, згасання тривалості, імунітети;
- печаті `active_seal`: мовчання 0x20000000, корені 0x10000000, бездія 0x80000000; бездія / мовчання обривають каст. Гравець в оглушенні (мовчання / бездія) не кастує; NPC у бездії не б'є, у мовчанні не кастує політики (відповідь -1, спробує пізніше). skillhost шле gogs подію 0x92 `{i64 id, u64 печаті, u64 біт, u8 увімк}`;
- кінець касту як `SkillSession::EndSession`: `SkillInterface::OnSkillEnd(oi, true)`, також при смерті, воскресінні й печаті. Без цього сповільнення під час касту (`Skill::PostPerformSkill` → `EnhanceSpeed`) не поверталося б.

gogs (`buff.go`): зберігає печаті актора; гравцю `self_notify_seal` (58) / `self_dispel_seal` (59) з повним станом, іншим `object_seal_change` (60); печаті входять у `state` гравця (`addAppearState`) і NPC (`npc_info`). NPC з корінням або бездією не рухається (`aiStep`).

Квестові бафи (`tasks.cpp`): `DeliverBuff` = `SkillInterface::AddSkillBuff(гравець, id, false, 0)`; `HasBuff` / `GetBuffLev` / `GetBuffRemainTime` (-1, якщо нема) / `TakeAwayBuff` дивляться в `BuffMan` за id + 0xfff. Для тестів і GM є op 0x15 `{i64 role, u16 id}` (як `DeliverBuff`).

**Збереження бафів (2026-12-18).** `RoleDetail.BuffData` має формат gs `BuffMan::Save`: `i32 2` (версія), `u32` час збереження, `u32 n`, n × `{i32 id, u32 розмір, дані Buff::Save}`. Зберігаються лише активні бафи, що ще не скінчились, з маскою 0x100000 і без 0x200000. Хто і що робить:
- gogs дає дані в хвості ADD_PLAYER, після exp: `u32 n` і n байтів;
- skillhost робить `BuffMan::Load` після вмінь і спорядження: час офлайн не рахується (кінець бафа зсувається на `зараз − час збереження`), якщо в масці немає 0x40000; бафи, що вже скінчились, відкидаються; `OnAttach` викликається без `OnTaskGetBuff`;
- щоразу, коли набір змінюється, skillhost шле подію 0x93 `{i64 role, u32 n, n байтів}`;
- gogs тримає останній набір: `PutRole` пише його з часом збереження «зараз», повторна реєстрація актора бере його ж.

У skillhost `base_wrapper` тепер пише й читає `unsigned long` 4 байтами, як `raw_wrapper` у gs.

**Вміння зі спорядження (2026-12-18).** `enhance_skill_addon` (тип 56: `Upgrade` / `Degrade` на 1 рівень) і `enhance_skill_learn_addon` (тип 57: `InsertSkill` рівня 1 з маскою 2 / `RemoveSkill`) у gs викликають `SkillInterface` власного `ActiveImpl` предметної системи. Тепер:
- skillhost перехоплює їхні `Activate` / `Deactivate` в образі gs (`items.cpp`) і виконує їх на `SkillInterface` самого гравця, з `ObjectInterface` гравця;
- блок властивостей передається в обидва боки навколо виклику;
- пасивні бафи цих вмінь (наприклад, 4695 від вміння 1024 з предмета 2125) діють на гравця;
- клієнт дізнається про вміння з `player_extra_skill` (52, `{u16 id, i32 рівень}`), також під час входу. `skill_data` їх не містить, як і в gs;
- порядок входу тепер як у `PlayerImpl::Load`: спершу вміння, потім спорядження, потім бафи;
- коли гравець іде, деактивація спорядження вже не чіпає його вмінь.

**Дрібниці (2026-12-19):**
- бафи з маскою 0x4010000 зникають при виході з інстансу (`InstancePlayerImpl::PlayerLeaveMap` → `ClearSpecBuff`). Роль, записана зсередини інстансу (handoff при виході, вихід з гри там), іде без них (`buffDrop`; маска лежить у байтах 6..9 даних `Buff::Save`);
- `SubCoolDown` як `cd_manager::SubCoolDown`: кулдаун закінчується на ms раніше або одразу, потім `set_cooldown` із залишком. `Insert/Remove/GetSubCoolDown` зберігають значення окремо для кожного вміння;
- рух від вмінь. `SkillMove` (ривки, відскоки): нове місце, `ClearNextSession`, `skill_move_notify` (47), якщо тип не 0x7f. `KnockBack`: dist метрів у напрямку from − pos, `skill_move_notify` тип 0, сесія на ms; NPC на цей час у бездії. skillhost шле gogs 0x94 `{i64 id, f32 x, y, z}`, gogs переставляє гравця у світі (з оновленням огляду) або NPC (висота з рельєфу). На відміну від gs, шлях не перевіряється трасуванням крізь рельєф;
- видимі стани (`update_visual_state`) gs шле лише при зміні й при вході гравця у світ. Тому той, хто підійшов пізніше, їх не бачить, і в gogs так само.

Міньйони / виклики див. «Виклики від вмінь». Перетворення див. «Перетворення від вмінь». Невидимість і зависання в повітрі див. «Невидимість, зависання та інші дрібниці вмінь», вміння, що беруть предмети чи гроші, — «Вивчення вмінь».

Тести: `TestBuffSaveSkillhost` (квестовий баф 602 → баф 4697 на годину: 0x93, `PutRole`, повернення після 4000 с офлайн з тим самим залишком часу, баф, що скінчився, відкидається), `TestBuffDrop`, `TestSkillMoveSkillhost` (відскок лучника 448 переставляє гравця в gogs), `TestEquipSkillSkillhost` (предмет 2125 вчить вміння 1024: `player_extra_skill` при вдяганні, при заміні та під час входу), `TestBuffSkillhost` (воїн 60: вміння 16 дає собі баф 340 і він сам закінчується; 7, 8, 19 вішають бафи на монстра, іконки і печаті доходять до клієнтів, швидкість після кастів та сама, печать у стані гравця, квестовий баф через 0x15). `BUFF_SURVEY=1 … -run TestBuffSurveySkillhost` перебирає вміння 6 класів і пише, які бафи вони дають.

Тривалість (виправлено 2026-12-23): частку часу бафа за видом (`ActiveImpl +0x137c`, 32 числа) конструктор gs ставить 1.0. skillhost лишав 0, і кожне оглушення, безмовність чи уповільнення закінчувалось через 1 с.

### Вивчення вмінь (2026-12-19, `internal/gogs/learn.go`, `skillhost/learn.cpp`)

C2S `learn_skill` (50, `{u16 skill, u8 op, u8 flag}`, разом з командою 6 байтів) і `batch_learn_skill` (51, 2 байти). У gs це `PlayerImpl::PlayerLearnSkill(skill, op, flag, false)` і `PlayerImpl::BatchLearnSkill`; перевірки й зміну рівня робить сам libskill (`SkillInterface::Learn` → `SkillStub::CanLearn` / `DoLearnCost`). skillhost тепер дає йому ціну:
- `GetMoney`, `DecMoney` (у gs `DecMoneyAmount` → `spend_money`), `CheckItemAtBackpack`, `TakeOutItem` (у gs `player_drop_item` тип 1) працюють із грошима й предметами рюкзаків, які gogs шле разом із запитом: op 0x16 `{i64 role, u8 kind (0 одне, 1 пакетом), u16 skill, u8 op, u8 flag, i64 гроші, u16 n, n × {u32 tid, u32 кількість}}`;
- відповідь 0x95 `{i64 role, i64 витрачено, u16 n, n × {u32 tid, u32 забрано}, i32 error_message спершу (0 нема), u16 m, m × {i8 ret, u16 skill, u8 рівень}}`: gogs знімає гроші й предмети і шле пакети в порядку gs (`spend_money` / `player_drop_item`, `error_message`, `learn_skill` 41 `{i8 ret, u16 skill, u8 base_level, u8 0}`);
- `Learn(skill, oi, op != 1, flag)`: op 1 може створити нове вміння, op 0 лише піднімає наявне (інакше `error_message` 0x38 і `learn_skill` з ret 0x38);
- пакетне вивчення як у gs: 5 вмінь набору професії й гілки (`PlayerTemplate::GetProfSkillSet`) по колу, по рівню, доки всі не дійдуть до рівня гравця або одне не вийде (тоді `learn_skill` 0x38 для нього); далі `learn_skill` з рівнями всіх п'яти;
- після вивчення `RefreshEquipment` (вміння зі спорядження доходять до нового) і `OnTaskLearnSkill` для квестів;
- квестове `DeliverSkill` тепер теж працює: `AddSkill` рівня 1 і `learn_skill` (раніше gogs лише писав у лог).

Збереження: коли вміння змінились, skillhost шле 0x96 `{i64 role, u32 n, SkillInterface::Save}`. gogs тримає останні дані: `PutRole` пише їх у `RoleDetail.SkillData`, ADD_PLAYER (повторна реєстрація, handoff інстансу) і `branch_skill_data` беруть їх же. `Save` не пише вміння з маскою (спорядження, вроджені): `Load` сам додає вроджені.

Гілка: ADD_PLAYER має новий хвіст після `BuffData`: `u8 RoleDetail.Branch`. `ObjectInterface::GetBranch` тепер як у gs (`active_prop::Branch`: 1, якщо не 1 і не 2), `GetBranchMaskIdx` = (професія − 1) × 2 + гілка − 1, для NPC 12. Раніше було 0.

`PlayerTemplate` для libskill: якщо в skillhost завантажилась предметна система gs, libskill читає копію `PlayerTemplate` з образу gs (`PlayerTemplate::Load`: data_base і xml професій). Образи `prof_data` від gogs не мали наборів вмінь гілок, тому `SkillFactory::IsFirstStageSkill` нічого не знаходив і `Learn` завжди повертав -1.

Нове вміння (op 1), руни й криваві руни вивчає growthhost (див. «Криваві вміння»), вміння гільдії — теж. Ціна предметами не перевірена на справжньому вмінні (у тестовому наборі професії ціна лише грошима).

Тест: `TestLearnSkillhost` (воїн 30: вміння 4 з op 1 безкоштовно, рівень 2 за 25 монет, op 0 для невивченого 23 відмова, пакетне до першої відмови, без грошей відмова, `PutRole` і повторний вхід зі збереженим рівнем 3 і вродженими вміннями).

### Невидимість, зависання та інші дрібниці вмінь (2026-12-19, `internal/gogs/sneak.go`, `skillhost/host.cpp`)

Бафи libskill з фільтром `Invisible` (13 бафів, напр. 52) викликають `ObjectInterface::Sneak`, з фільтром `SetFloat` (8 бафів, напр. 357, 389, 619) — `ObjectInterface::SetFloat`. У gs обидва діють лише на гравців. skillhost шле gogs 0x97 `{i64 id, u8 вид (1 невидимість, 2 зависання), u8 увімк}`.

Невидимість (gs `PlayerImpl::OI_Sneak`, стан об'єкта 0x8, `PlayerDispatcher::sneak`):
- увімкнення: іншим гравцям поруч `object_disappear`, самому `object_sneak {id, 1}`; вимкнення: іншим `player_enter_slice`, собі `object_sneak {id, 0}`. gs не ховає від членів команди, на цій лінії команд немає;
- поки гравець невидимий, інші не отримують його, коли він входить в огляд, не бачать його рухів і пакетів (`World.watchers` порожній), `query_player_info` його пропускає, агресивні монстри його не знаходять (у gs прапор 8 в `object_info`). Сам він бачить усіх;
- у стані люті невидимість не вмикається (див. «Лють, невразливість, шкала захисту боса»).

Зависання (gs `PlayerImpl::SetFloat`): стан об'єкта 0x200000000 (у `state` гравця для інших) і `player_enter_spec_state {id, 1, 0}` / `player_leave_spec_state {id, 1}` собі й тим, хто поруч.

Ще з заглушок тепер як у gs:
- `RotateVector` (поворот вектора в площині x/z на sin/cos), раніше нічого не робив;
- `GetPropertyAttack(i)` = `active_prop::GetPropDmg(i)` (шкода стихії 0..4), раніше 0;
- `SendFightBubble`: `fight_bubble_notify` (202) `{i64 хто, u8 бульбашка}` цілі-гравцю, інакше самому гравцю.

Лишились заглушками: `VictimCreateMinors` (`CreateMinors` див. «Виклики від вмінь»), `SetDart`, `TryLeaveBindState`, гільдія (команду див. «Команди: етап 1»), табір, `SendClientSkillNotify` і `SendClientSkillAddon` (клієнт їх не знає).

Тести: `TestSneakSkillhost` (баф 52: зникнення для іншого, новий гравець поруч не бачить невидимого, рухи не йдуть, після кінця невидимості видно знову; баф 357: зависання іншим і в `state`), `TestNPCAIAggressive` (невидимого агресивний монстр не бере). `SNEAK_SURVEY=1 … -run TestSneakSurveySkillhost` пише, що шлють бафи з цими фільтрами.

### Перетворення від вмінь (2026-12-19, `internal/gogs/shape.go`, `skillhost/transform.cpp`)

55 бафів libskill мають `UESKILL::Morph`: `TakeEffect` викликає `ObjectInterface::Transform(id)`, `UndoEffect` — `Transform(0)`. У gs це `ActiveImpl::SkillChangeShape`:
- `id` 0: `BuffMan::RemoveBuff(0x2c)`;
- інакше `BODY_TRANSFORM_CONFIG` з цим id (нема — нічого), `RemoveBuff(3)` (маунт), `RemoveBuff(0x10)`, `RemoveBuff(0x2c)` і новий `MutantBuff` (id 0x2c, маска 0x1400000: заміняє старий, не зберігається, без часу).

`MutantBuff` у gs працює з полями gs `ActiveImpl`, тому skillhost має свій з розкладкою gs `Buff` і vtable у порядку слотів gs (BuffMan кличе бафи за слотами); решта слотів як у gs `Buff` (`GetPileNum` 1, інші 0).
- Вміння форми: `PlayerTemplate::GetSkillSet(addon_skill_macro)` — 3 вміння рівня `addon_normal_skill_level`, рунні `[4][6][5]` (перше з п'яти рівня `addon_rune_skill_level[i]`, інші 1) і два `passive_skills`.
- `OnAttach`: `ChangeShape(id, transform_type, forbid_prof_skill)`, `InsertSkill(вміння, рівень, маска 4)` для кожного (клієнт отримує `player_extra_skill`), перерахунок властивостей.
- `OnDetach`: `ChangeShape(0, 0, false)`, `RemoveSkill` для кожного (`player_extra_skill` рівня 0), перерахунок. libskill знімає лише вміння з маскою, власні вміння гравця лишаються. `SkillInterface::Save` маскових не пише.

`ChangeShape` (gs `ActiveImpl::ChangeShape` + `Dispatcher::change_shape`): форма об'єкта = id, біт 2 у стані об'єкта, `object_change_shape` (38) `{i64 id, u32 форма}` йому й усім, хто його бачить. skillhost шле gogs 0x98 `{i64 id, i32 форма, i32 transform_type}`; gogs шле 38, а в `player_info` / `player_enter_slice` / `self_info` і `npc_info_list` / `npc_enter_slice` ставить стан 2 з `idChanged` = форма.

Маунт: як у gs, гравець при перетворенні злазить з маунта (`player_mounting` 0 собі й іншим), а у формі з `transform_type` 1 сісти не може (`PlayerImpl::IsForbidMount`, відмова без повідомлення, як інші відмови маунта в gogs).

Не зроблено: зв'язка пари (`LeaveBindState`, на лінії її нема), `forbid_prof_skill` ніде не перевіряється (libskill його не питає), перетворення з колекції (`PlayerImpl::PlayerChangeShape` / `MutantSet`, окрема функція), `is_unsummon_pet` (слуг на лінії нема).

Тести: `TestShapeSkillhost` (баф 249 → форма 4827: 38 собі й іншому, вміння форми, стан 2 і `idChanged` у `player_info`, злазить з маунта і не сідає; баф 250 повертає звичайний вигляд, вміння форми рівня 0, маунт знову можна). `SHAPE_SURVEY=1 … -run TestShapeSurveySkillhost` перебирає 55 бафів (більшість дає форму; 61, 472-474 у тесті ні).

### Виклики від вмінь (2026-12-19, `internal/gogs/summon.go`, `skillhost/host.cpp`)

libskill `Skill::CreateMinors` викликає `ObjectInterface::CreateMinors(pack, nullptr, atPos, pos, …)` з id `SUMMON_MONSTER_NPC_PACK_CONFIG`. Вміння гравців, що так роблять: 702 / 705 (руни танцівниці, пакети 8488 / 8492: один помічник 8487 / 8490 на 15 с, іде за господарем і б'є те, що б'є він, сам невразливий) і 1026 / 1028 (вміння форми бойової машини, 8039 / 8035: 1 і 4 агресивні 8037 / 8036 на 10 / 20 с рівня господаря). Решта з 94 вмінь із пакетами — вміння монстрів і слуг.

skillhost шле gogs 0x99 `{i64 господар, u32 пакет, u8 у точці, vec точка}` (лише для гравців). gogs, як gs (`ObjectInterface::CreateMinors`, `SummonManager`, `MercenaryImpl`):
- `num` одиниць; шаблон кожної — `MONSTER_NPC_PACK_CONFIG` `monster_npc_pack_id` (`generate_monster_from_package`: нічого, якщо Rand > `active_rate`, інакше вибір за ймовірностями);
- місце: точка вміння, якщо `is_summon_to_specific_pos`, інакше місце господаря (`summon_range_type` 0) або коло радіуса `summon_range`; напрямок за `summon_direction_type`;
- рівень: `level_mode` 0 — шаблону, 1 / 2 — господаря;
- ліміт: `SUMMON_CATEGORY_CONFIG` `max_count[summon_category]` (усього 50); у повній категорії найстаріший зникає;
- `npc_info` має стан 0x10000000000 з `idSummonedMaster`, `idSummonedTeam`, `idSummonedLeague`, `tidSummonPack`;
- живе `exist_time` секунд, зникає (`object_disappear`, без трупа й відродження) і коли господар виходить з лінії чи переходить в інший світ. У gs `SummonManager::ClearAll` кличе лише `NPCImpl::Reborn`, тому смерть господаря їх не прибирає.

skillhost: NPC з господарем на боці гравців (`isEnemy` / `isFriend`), ADD_NPC має хвіст `{i64 господар, u8 прапори}` (біт 0 `link_kill_to_master`: шкода і вбивство йдуть господареві — досвід, дроп, квести; біт 1 — `can_be_attack` 0 у `MONSTER_CONFIG`, його не можна бити).

AI (`summonBeat` в кожному такті AI): ціль — перший живий зі списку агро (`follow_attack`: монстр, якого б'є господар, `SummonManager::NotifyStartAttack`; монстр, що б'є виклик), для агресивного шаблону ще найближчий монстр у `sight_range`; бій як у монстрів (переслідування, звичайна атака). Без цілі йде за господарем (рушає з 5 м, стає за 2,5 м; далі 30 м — переноситься), якщо пакет має `follow_on_summon`. Монстри відповідають викликам, яких можна бити. Атака 1036 бойової машини б'є десь через 8 с після початку (час libskill).

Не зроблено: `summon_prop_inherit_mask` (властивості господаря), `master_cast_skill_on_summon`, окремий інтерфейс викликів, видимість лише господареві, `VictimCreateMinors`.

Тест: `TestSummonSkillhost` (танцівниця 60 кастує 702 на монстра: виклик 8487 на 13–15 с, стан і пакет 8488 у `npc_info`, б'є монстра господаря, зникає після часу; пакет 8039: 8037 рівня 60 сам знаходить монстра, монстр б'є його у відповідь, вихід господаря прибирає виклик).

### Команди: етап 1, команда на лінії (2026-12-19, `internal/gogs/team.go`)

Саму команду (запрошення, заявки, вихід, лідер, список у клієнті) веде ctrl (`net_v2/internal/ctrl/team_manager.go`). gs на кожній лінії робить свою частину, і тепер gogs теж:
- ctrl шле всім лініям `TeamStatus` (615 `{team, leader, role, type, status, size, extra}`): 0 створення, 1 вступ, 2 вихід, 3 розпуск, 4 новий лідер (gs `team_status` → `TeamManager::PlayerJoinTeam` / `PlayerLeaveTeam` / `DisbandTeam` / `ChangeLeader`). `PlayerLogin.TeamID` дає команду ролі, що входить на лінію;
- стан об'єкта 0x10000 у команді, 0x20000 лідер (у `self_info`, `player_info`, `player_enter_slice`), а коли одне з двох змінюється, `player_in_team` (112 `{id, u8 у команді + лідер}`) самому гравцю й тим, хто поруч (gs `player_team::HandleTeamManOperationMsg`);
- раз на секунду (gs `player_team::OnHeartbeat` → `TeamManager::OnPlayerSyncData`) `GTeamMemberInfo` (621) до ctrl, але лише коли член команди щойно вступив або змінились його дані: бій (10 с після удару), HP, MP, max HP/MP, світ (шаблон карти), позиція. ctrl передає їх членам команди, тож оживають смужки й місця в панелі команди. Рівень втоми й PK тут 0;
- `team_get_teammate_pos` (C2S 47, до 4 id) → `teammate_pos` (113 `{team, id, pos, світ}`) для членів команди на цій лінії (світ інстансу — його id);
- libskill: `IsInTeam` і `TeamEnchant` (gs `PlayerImpl::SendMsgToTeam`). skillhost op 0x17 `{i64 role, i64 team}` дає команду гравця. Вміння з перформом `P_SelfBall` і типом дії 3 (сам і команда: 71, 262, 331, 710–712, 739, 769–771, 810, 856, 862) або 2 (лише команда) накладають ефект на членів команди в тому ж світі в радіусі (у gs `TranslateAttack`, потім `player_team::SendMessage` / `SendAllMessage`). Без команди тип 3 діє лише на себе, тип 2 нічого не робить. `dofilter` тепер знає біт 2 (союзник по команді), а `FillAttackMsg` пише `team_id`.

Спільний досвід і дроп див. «Команди: етап 2», командні квести й інстанси — «Команди: етап 3».

Тести: `TestTeamSkillhost` (два гравці в команді, третій поруч поза нею: біти стану, `player_in_team` при вступі, зміні лідера й розпуску, `GTeamMemberInfo` при вступі і після руху, але не без змін, `teammate_pos`, вміння 769 дає баф 4763 / 4764 (іконки 668 / 669) лідеру й союзнику, але не третьому). `TEAM_SURVEY=1 GOGS_SKILLHOST_V=1 … -run TestTeamSurveySkillhost -v` перебирає вміння й показує, які йдуть на команду.

### Команди: етап 2, досвід і дроп командою (2026-12-21, `skillhost/host.cpp` `onKilled`, `skillhost/reward.cpp`)

Як у gs (`NPCImpl::DispatchExp` → `TeamManager` → `DropMananger::ReceiveExp` / `DispatchExp` / `GenerateRewardForTeam`):
- у списку шкоди монстра кожен запис пам'ятає команду гравця на момент удару; шкода членів однієї команди йде одним записом. Найбільший запис (гравець або команда) отримує дроп. Загальна шкода — не менше max HP монстра;
- гравці без команди отримують досвід як раніше (частка шкоди, 60 м, штраф за рівень);
- «досяжні» члени команди (`Team::CollectDispatchList`): у тому ж світі, живі, не далі `team_share_distance` від монстра. Відстань береться з `gs.conf` `[World_*]`; якщо там 0 або нічого, то 60 м. Зараз у `gs.conf` 200 м мають світи 117, 119 і 141;
- досвід команди: рахується шкода лише тих, хто бив і досі поруч. Якщо її менше за загальну, то досвід = досвід монстра · частка + 0,5. Ділиться між досяжними членами, навіть тими, хто не бив. Режим 0: досвід · `GetTeamExpAdjust(n)` / n + 0,5 кожному, режим 1: досвід · `GetTeamExpAdjust(n)` + 0,5, режим 2: повний досвід. Далі в кожного гравця штраф за рівень, тут без округлення, як у gs (у режимі 2 замість нього `GetTaskExpFactor`);
- квести: кожен, хто отримав досвід команди, отримує `OnTaskTeamKillMonster(tid, рівень)` (skillhost подія 15 `TEV_TEAM_KILL`). `OnTaskKillMonster` (повідомлення 0x29) у gs іде гравцеві, який сам завдав найбільше шкоди, хоч у команді, хоч ні: у команді libtask рахує за ним лише квести без позначки команди, тож двічі вбивство не рахується;
- дроп команди. Штраф дропу = менший з `GetDropPunishment` для найвищого й найнижчого рівня досяжних членів. Тут він справді діє: для одного гравця gs ставить 1,0. На відкритих картах (`gs.conf` `type = 1`, gs `World::IsUniqueWorld`) один кидок таблиць монстра (професія 0, `GetBindAdjustRatio(100)`), і кожен предмет дістається випадковому члену, якому його дозволяє професія (`ItemBody::GetProfLimit`, `ItemMatterImpl::InitOwner`). В інших світах (інстанси) кожен член має свій кидок зі своєю професією. Кожен член також має свій дроп з конфігу (`ItemMatterFromConfig`, свій рівень) і свої гроші (`generate_money_from_monster` з розміром команди). Кожен дроп іде до gogs окремою подією 0x8E зі своїм власником.

Копія інстансу має свій ключ світу, тож відстань і тип світу skillhost шукає за шаблоном карти (`world_map_tid`, відповідність дає op 0x18).

Не зроблено: `team_member_pickup` / `GTeamPickup` (у gs `player_team::NotifyTeamPickup` ніхто не кличе), спільні предмети (`ReceiveTeamShareItem`, у дропі монстрів їх немає), правила розподілу (`GetLootRule` у gs тут не використовується), бонус власника карти в дропі, втома й анти-залежність.

Тест `TestTeamRewardSkillhost`: воїн команди вбиває монстрів світу 2. Другий член поруч отримує стільки ж досвіду, третій член за 300 м і гравець поза командою не отримують нічого, а дроп дістається лише досяжним членам. Останнє вбивство йде на карті 117 (ключ світу перемаплено через op 0x18): там 200 м, і член за 100 м теж отримує свою частку.

### Команди: етап 3, командні квести й інстанси (2026-12-21, `internal/gogs/instance_team.go`, `skillhost/tasks.cpp`)

Квести. libtask питає `TaskInterface::IsInTeam()` і `GetTeamId()`: тепер там команда гравця. Ціль «убити монстра» або «зібрати» має позначку команди (`_GS_CheckAcceptTeamEvent`). З нею гравцеві в команді зараховуються лише командні події, без неї або без команди лише власні. До цього гравцеві в команді вбивства не зараховувались зовсім. Події:
- вбивство: 15 `TEV_TEAM_KILL` усім досяжним членам (етап 2);
- збір руди (gs `MineMatter`): той, хто зібрав, отримує `OnTaskMining`, а всі досяжні члени його команди, і він теж, — нову подію 16 `TEV_TEAM_MINING {u32 tid}` → `OnTaskTeamMining`. Досяжні ті ж, що для досвіду: той самий світ, живі, `team_share_distance`.

Інстанс команди (тип 1, gs `InstanceTemplateManager::CheckTeam`). Створює лідер, перевірки:
- не в команді 0x17e, не лідер 0x17f, у команди вже є інстанс 0x183;
- членів, разом з офлайн, менше за `min_team_members` або більше за максимум (зсув 0x70, 0 → 5): 0x180; хтось на іншій лінії 0x181;
- по кожному: мертвий або ще не у світі 0x17d, інший світ або від 50 м до лідера 0x182, далі ті ж особисті перевірки (рівень, оцінка, ліміт, предмет);
- відповідь лідеру `instance_create_result` з роллю, через яку відмова, і те саме всій команді повідомленням `TeamChat` (120) від системної ролі 7: `{i32 код, i64 роль, i32, i32}`.

Далі gogs шле `InstanceEnter` на кожного члена, і ctrl переводить усіх. ctrl дізнається про інстанс з `GInstanceTeamInfo` (659, 1 створено, 2 закривається) і `TeamInstanceEnter` / `TeamInstanceLeave` (661 / 662), а назад шле `TeamInstanceInfo` (616). Той, хто вийшов, повертається через панель команди (`instance_enter_req`): 0x188 уже в інстансі, 0x185 нема інстансу, 0x176 особистий тип. Скидання лідером: `GTeamInstanceReset` (617) → `_Re` (618): −1 інша команда, −2 всередині є гравці, −3 не відкритий.

Усередині:
- зайти можуть лише ті, для кого інстанс створено, інакше `instance_enter_result` 0x17c і вихід (0x185, якщо інстанс уже закінчився);
- хто вийшов з команди, через 5 с отримує `instance_leave_time_notify` `{30, 1}` і за 30 с виходить; повернувся в команду — `{-1, 0}`;
- без гравців інстанс типу 1 закривається одразу, якщо всі початкові гравці вийшли самі, інакше через 10 с, але не в перші 60 с;
- сила монстрів (gs `InstanceManager::InitWorld`, `NPCSpawner::CreateMobBase`): множники з шаблона для 1–5 членів, шкода 0x16c, захист 0x180, HP 0x194, BP 0x1a8, усе по 5 float. Діють для типу 1 і для вежі (перший множник), **і для гравця без команди теж**. Наприклад, 4147: шкода ×1,66, HP ×3,2 для 1–2 гравців, ×3,8 для трьох, ×5 для п'ятьох. Раніше gogs їх не застосовував.

skillhost: op 0x18 має третє поле, u8 тип інстансу, за ним працює `IsInTeamInstance` (= тип 1).

ctrl (`net_v2/internal/ctrl/team_manager.go`): gs каже «інстанс закрито» значенням 2, а ctrl вважав будь-що, крім 0, новим інстансом. Через це в команди лишався закритий інстанс. Так само ctrl скидав його значенням 0, яке gs не помічає. Тепер закриття — 2 в обидва боки (0 від gs теж приймається), а пізнє закриття старого інстансу не стирає новий. **Щоб це працювало, треба перезібрати й ctrl.**

Повернення після перезаходу, час відкриття і бонус складності — у розділі нижче.

Тести: `TestTeamInstanceLocal` (відмови з повідомленням команді, створення на трьох, HP монстрів, входи, чужий гравець, вихід з команди й повернення, скидання), `TestTyp1Empty`, `TestTeamQuestSkillhost` (квест 318 на вбивства й 1912 на збір: сам, у команді, член за межами 60 м, після виходу з команди), `TestTeam…` у net_v2 `internal/ctrl`.

### Інстанси: години відкриття, рівень і складність монстрів, повернення (2026-12-22, `instance_time.go`, `npc_level.go`, `instance_resume.go`)

Години відкриття (gs `InstanceTemplateManager::CheckTime`). У `DYNAMIC_INSTANCE_CONFIG` до 4 проміжків `open_time` (зсув 0x1bc, по 52 байти). Тип 1 — дати, 2 — дні місяця, 3 — дні тижня (7 = неділя), 4 — години доби, можна через північ. Перевірка йде після особистих або командних, відмова 0x186; у команді її бачить лише лідер.

Рівень інстансу (gs `CalculateInstanceLevelOnCreate`), поле `level_mode`: 1 — середній рівень членів у межах рівнів інстансу, зважений за `LEVEL_ADAPT_WEIGHT_CONFIG`; 2 — рівень того, хто створив; інакше `level` з шаблона. Діє лише на монстрів з `is_level_selfadaptive` (362 у даних). Їхній рівень = рівень інстансу + `level_selfadaptive_range`, а поля, що в записі нульові, беруться від монстра цього рівня з `COMMON_MONSTER_CONFIG`.

Складність (`difficulty` 2 — перший запис `enhance` монстра, 3 — другий, 4 — третій): додає шкоду, захист, HP, BP, рівень і досвід. Потім діють множники за кількістю гравців. gogs робить копію запису `MONSTER_CONFIG` для кожного інстансу, тож її бачать і бій, і AI, і досвід.

Дроп і гроші: skillhost отримує складність четвертим полем op 0x18 (u8) і передає її функціям дропу gs, а ті беруть `instance_id_drop_table` і `enhance_money`. Для типу 1 передається й позначка командного інстансу.

Повернення після обриву (`is_relink`, зсув 0x168):
- порожній особистий інстанс чекає 90 с, якщо шаблон дозволяє повернення, інакше 1 с. Якщо гравець вийшов сам, закривається одразу. Тип 1 — як в етапі 3 команд;
- ctrl (`net_v2/internal/ctrl/instance_resume.go`) пам'ятає з `InstanceEnter`, у якому інстансі gogs роль, і забуває за `InstanceLeave`, `InstanceDestroy` або коли лінія відпала. Звичайний вхід (тип 0) він робить входом типу 0x12 (свій інстанс) або 1 (інстанс команди, якщо роль ще в ній), як `PlayerLogin::DoLogin`;
- gogs ставить гравця туди, де він був. Дорогу назад ctrl після нового входу не знає, тому gogs пише її в `InstanceLeave`;
- для ліній C++ gs нічого не змінилося: ctrl запам'ятовує лише інстанси з id від 0x60000000 (`instIDBase` gogs).

net_v2 ctrl шле `PlayerOffline` і при обриві, і при звичайному виході з гри, тож повернутися можна в обох випадках.

`NPCSpawner::RegenAddon` нічого не додає: при появі монстра знову gs перераховує ті самі характеристики, тож окремо портувати нічого.

Тести: `TestJudgeTime`, `TestPersonalEmpty`, `TestInstanceMobLevel`, `TestInstanceMonsters` (дані й відмова 0x186), `TestInstanceDropSkillhost` (монстр з таблицею лише для важкого режиму), `TestInstanceLocal` (обрив і повернення), у ctrl `TestInstanceResumeLogin`.

### Лабіринт оракула (2026-12-22, `internal/gogs/maze.go`, `skillhost/host.cpp`)

gs `PlayerApocalypseMaze`, дані `APOCALYPSE_*_CONFIG`. Поверх — карта 5 x 5. Гравець стартує з клітинки 0, ходить на сусідні й проходить клітинку боєм або вибором. Вихід (клітинка 4, 20 або 24) веде на наступний поверх, кожен п'ятий поверх — один великий бос.

Клітинки: 0 бій, 1 старт, 2 вихід, 3 закрита, 4 табір, 5 скриня (бій з босом поверху), 6 крамниця, 7 подія, 8 великий бос. У 4, 6, 7 стоїть `APOCALYPSE_MYSTIC_CONFIG` з варіантами: 0 бій, 1 баф, 2 пройти за HP, 3 баф за монети, 4 HP за монети, 5 пройти за % HP, 6 % HP за монети. Монети — репутація 46, найвищий поверх — репутація 47.

Команди: C2S 236 вибір у клітинці, 237 почати з поверху, 238 купити квиток, 239 використати квиток, 240 хід. Відповіді: S2C 377 увесь стан (і при вході в гру), 378 результат, 379 предмет лабіринту. Відмови — error_message 0x173..0x179.

- Квиток — предмет 4501; за добу можна купити 2, за 100 і 300 кристалів. Витрата йде в `CashUsed`/`CashSerial` ролі, які перевіряє БД.
- Кожен початок (237) забирає квиток, дає повне HP, нову карту й знімає бафи забігу. Поверх — до найвищого досягнутого, але не більш як на 20 нижче за нього.
- Після великого боса поверх росте залежно від решти HP: понад 80 % — на 6, найменше — на 1. Далі потрібен новий початок, тобто ще один квиток (так і в gs).
- Бій — особистий інстанс типу 14 на лінії gogs. Усі монстри в ньому мають характеристики монстра поверху (`APOCALYPSE_MONSTER_CONFIG` за рівнем гравця) і дають ще й його таблиці дропу (хвіст op 0x18: u8 n, n x u32).
- HP забігу переходить з бою в бій, усередині нічого не лікує. Бафи забігу накладаються при кожному вході (третє поле op 0x15, u8 1 — не зберігати в роль) і діють задану кількість боїв.
- Смерть або вихід кнопкою закінчує забіг (HP 0). Так і в gs, навіть якщо вийти вручну після перемоги: треба дочекатися відліку. Воскресити себе в лабіринті та вежі не можна.
- Стан зберігається в `RoleDetail.ApocalypseMazeData` у форматі gs (828 байтів), тож C++ лінія читає його так само.

Відмінності від gs:
- інстанс створюється лише для тієї клітинки, яку гравець вибрав (gs приймає будь-який);
- квиток не забирається, якщо поверх надто низько під найвищим;
- нова карта скидає вибрану клітинку;
- дроп монстра поверху отримує й гравець, що є в команді.

Не зроблено: стадія сервера завжди 0 (у даних усі стадії мають тих самих монстрів).

Тести: `TestMaze*`; `TestMazeSkillhost` проходить увесь шлях через skillhost і фальшивий ctrl.

### Кристали й прив'язані кристали (2026-12-22, `internal/gogs/cash.go`)

Спільне місце для всіх витрат і надходжень (gs `PlayerUseCash`, `PlayerUseBindCash`, `PlayerUseBothCash`, `PlayerAddBindCash`). Кожна зміна:
- йде клієнту: `player_cash` (125) або прив'язані (124) `{залишок, зміна, джерело 1 квест / 2 інстанс, його id}`;
- зберігається: `CashUsed` і `CashSerial` ролі, `Bag.BindCash`;
- при витраті йде квестам: подія 19 `TEV_CASH {u32 кристали, u32 прив'язані}` (`OnTaskConsumeCash`, `OnTaskConsumeBindCash`). У нинішньому tasks.bytes квестів з такою ціллю нема (типи цілей 15 і 16 не трапляються);
- пишеться в logd: `cost_cash`, `cost_bind_cash`, `gain_bind_cash`, `BI_consume_d`, `BI_consume`, `BI_blue_diamond_get` у форматі gs. Адреса logd — ключ `log_addr` у gogs.yaml, без ключа `127.0.0.1:11000`, `""` вимикає. Поки logd недоступний, записи губляться, гра не чекає.

Де це працює:
- обмінники з ціною в кристалах (201 обмін) і прив'язаних (84). Прив'язана ціна береться з прив'язаних, решта зі звичайних. Мало: 0x14c або 0x68;
- воскресіння на місці: предмет 1615, а якщо його мало, 10–50 кристалів (спершу прив'язані), залежно від кількості смертей. HP повертається частково (40–70 %), як у `RESURRECT_TIME_CONFIG`. Раніше на лінії gogs це було безкоштовно й з повним HP. Мало кристалів: 0x69;
- прив'язані кристали за квести й за перші 3 зірки інстансу;
- квитки лабіринту.

Поповнення під час гри: ctrl шле `CashNotify`, gogs додає різницю й одразу показує її клієнту.

Відмінності від gs: рядки `cost_cash` ідуть у logd з пріоритетом 5 (formatlog.log); C++ gs шле 9, а logd_v2 кладе такі в info.log. `gameid` у записах завжди 0.

Не зроблено: записи для платформи LINE (`LineCashLog`, `LineCoinUseNotify`), нагороди активностей за витрату (`PlayerActivityAward::OnCostCash`, активностей на лінії нема).

Тести: `TestCash` (витрати, поповнення, записи logd), `TestResurrectPay`, покупки в `TestExchangeSkillhost`, прив'язані кристали квесту 224 в `TestTaskRewardsSkillhost`.

### Покупки за кристали (2026-12-22, `internal/gogs/shop.go`)

Окремого магазину за кристали в цьому gs нема: `mall_shopping2` (299, `PlayerDoShopping`) є, але `ShopMan::Load` ніхто не викликає, тож список товарів порожній і кожна покупка закінчується помилкою 0x17c. У клієнта такої команди теж нема. За кристали купують так:

- `fast_shopping` (71, `{i32 предмет, u32 кількість}`): ціни з `ItemPriceConfig.xml` (`mall_xml_cfg` у gs.conf). 244 предмети за прив'язані, потім звичайні кристали, відповідь 154; 5 предметів лише за звичайні, без відповіді. Мало кристалів: 0x49. Предмет прив'язаний.
- `refresh_random_store` (88): випадкові магазини 8155 (15 обмінів) і 12814 (5). Склад вибирається за вагою серед обмінів для рівня й професії гравця, міняється кожні 8 годин від 05:00 (`random_store_refresh_interval`) або за 150 кристалів. Зі зміною скидаються ліміти старих обмінів. Клієнту йде 188.
- `set_inventory_size` (29, `{u8 рюкзак, u32 розмір}`): місце номер i коштує i−48 сувоїв 1898, від 97-го вдвічі більше; бракує сувоїв — по кристалу за кожен (0x6b). Відповідь 90. Розміри тепер зберігаються в `RoleBag`.
- `get_midas_info` (61), `player_midas` (62): гроші за кристали, `MIDAS_CONFIG`. Разів на день за рівнем VIP (9), мало кристалів 0x1e. Відповіді 230 і 231, подія квестів 20 (`OnTaskMidas`).
- `reset_instance_times` (54): сьогоднішні входи в інстанс знову 0, ціна `DUNGEON_TIMES_PRICE_CONFIG` за складністю, разів на день за рівнем VIP (0x4b), мало кристалів 0x1d. У групі ctrl отримує `GTeamNotifyResetInstanceTimes`.

Рівень VIP: `VIP_CONFIG need_charge` проти куплених кристалів акаунта (`CashAdd`) плюс репутація 63. Іде клієнту (`vip_info` 223) на `get_all_data` і після поповнення, квестам (знімок, подія 21 `OnTaskVipLevelUp`) і в записи logd.

Новий день (05:00) тепер настає і для тих, хто в грі: раз на секунду `shopBeat` скидає ліміти обмінників, midas і входи в інстанси.

Зберігання: `RoleDetail.RandomStoreData` (магазини й денні ліміти обмінників), `MidasData`, `InstanceLimitData`. Останнє gogs раніше писав big-endian, тож лінії C++ і gogs не бачили лічильників одна одної; тепер little-endian, як у gs.

Відмінності від gs: gs бере гроші за всю кількість `fast_shopping`, а дає не більше однієї стопки, і зайве шле поштою; gogs зменшує кількість до стопки ще до оплати, а при повному рюкзаку відмовляє (0x12).

Не зроблено: титули й подарунки VIP, купівля витривалості (48), скидання PK (128), миттєве завершення квестів (345).

Тести: `TestShopFormats`, `TestShopSkillhost`.

### Пошта (2026-12-22, `internal/gogs/mail.go`)

Клієнт працює з поштою однією командою `mail_op` (58, `{u32 id протоколу, u32 довжина ≤ 0x1000, протокол}`), її приймає лінія gs. Без неї скринька на лінії gogs навіть не відкривалась.

- Список 402, читання 404, видалення 408 і блокування відправника 429 gogs перевіряє (роль) і передає в ctrl.
- Лист гравцю 412: потрібно 100 монет (`SPECIAL_ID_CONFIG send_mail_cost_money`), інакше відмова.
- Забрати вкладення 406 або всі одразу 424 (→ `GGetAllMailAttach` 426): разом із запитом іде рюкзак, гроші й кристали ролі (`VitalRoleData`), БД кладе в них вкладення й відповідає `VDataEndSync` 82. Досвід і репутація листа приходять окремо, `GetExpFromMail` 423 (досвід з причиною 0x16).
- Будь-яка помилка: `error_message` 3, як у gs.

Різниця з gs: gs замикає гравця на весь час обміну з БД (`SyncLockPlayer`, 45 с). gogs не замикає: він порівнює відповідь із тим, що відправив, і додає різницю до рюкзака, яким він є зараз. Другий запит до відповіді відхиляється (3). Роль, що виходить або переходить на іншу лінію, чекає відповідь до 15 с, щоб вкладення потрапили у збереження.

Листи, які шле сама лінія (`SystemSendMail` 416):
- нагорода квесту листом (`TACT_MAIL`): вкладення з `SYSTEM_MAIL_CONFIG` (прив'язані предмети, гроші, прив'язані кристали, досвід);
- нагороди квестів, що не влізли в рюкзак: лист 5107;
- незібраний рідкісний дроп (якість вище 3), коли річ зникає з землі: лист 5107 власнику.

Предмети з листів сайту й подій приходять «несформованими» (`Proctype` 0x20000010): gogs просить skillhost згенерувати їх кодом gs (op 0x1A → кадр 0x9B) під час отримання і при вході ролі. Досвід листа дає op 0x1B. Подія квестів 22 (`TEV_MAIL`): квест просить лист.

Виправлено в ctrl (net_v2), стосується й ліній C++:
- `GetExpFromMail`: у поле репутації VIP (63) ішов рівень ролі, тож кожен лист із досвідом чи репутацією додавав VIP-досвід, рівний рівню гравця. Тепер 0;
- листам від ліній не ставились позначки вкладень (`Header.Attribute`), а кнопку «забрати» клієнт показує лише за ними;
- блокування відправника (429) з ліній губилось.

Лист від гравця до гравця (доповнено 2026-12-22, ctrl `HandlePlayerSendMail` + БД `handler/mail_player.go`, за оригінальними `PlayerSendMail::Handle` і `DBSendMail::DoRequest`; працює на всіх лініях, не лише gogs):
- предмет (`Location`, `AttachObjPos`, `AttachObjNum`) БД бере з рюкзака у `VitalRoleData` відправника, кладе в лист уже прив'язаним (`Proctype | 0x10`), а лінії повертає змінену комірку й гроші. Усе в одній транзакції з листом;
- плата `SPECIAL_ID_CONFIG send_mail_cost_money` (100 монет) за кожен лист, і з предметом, і без;
- відмови: рівень до 4 включно з предметом 0x1af, заборона торгівлі 0x172, у скриньці отримувача вже 100 листів від гравців 0x132, отримувач заблокував відправника 0x152, прив'язаний предмет або частина неподільного 0x153, старий рюкзак, бракує грошей чи предмета 55, нема такого імені 38;
- клієнт шле отримувача −1, якщо ім'я вписане вручну. Раніше БД шукала за іменем лише при 0, тож такі листи не доходили.

Не перенесено з оригіналу: до 20 символів тексту не другу (0x2b), фільтр слів (0x1d), відмова, якщо скриньку не відкривали 30 днів (0x130), видалення найстарішого системного листа, коли їх понад 99. Ще не зроблено: листи за списком шкоди босу (`DispatchDamageAward`), листи про прострочені маунти й крила.

Тести: `TestMailEndToEnd`, `TestApplyVData`, `TestMailOpRefused`, `TestMailSkillhost`; у net_v2 `TestSystemMailAttr`, `TestPlayerSendMailItem`, `TestPlayerMailWithItem`, `TestMailCostRealData`.

### Аукціон (2026-12-22, `internal/gogs/auction.go`)

Пошук, власний прилавок і зняття лота клієнт шле через gate одразу в ctrl. Те, що змінює рюкзак, іде через лінію командою `auction_op` (60, `{u32 id протоколу, u32 довжина ≤ 0x1000, протокол}`). Без неї на лінії gogs не можна було ні виставити, ні купити.

| Клієнт | До ctrl | Що перевіряє лінія |
|---|---|---|
| `AuctionOpen` 1000 | `GAuctionOpen` 1027 | предмет у комірці, ціна між `auction_price_min` і `auction_price_max`, гроші на збір |
| `AuctionBid` 1006 | `GAuctionBid` 1028 | лише роль; ціну знає ctrl |
| `AuctionReOpen` 1031 | `GAuctionReOpen` 1032 | ціна, гроші на збір |
| `GetAuctionMailAttach` 1034 | `GGetAuctionMailAttach` 1036 | лише роль |
| `UnlockAuctionBar` 1044 | `GUnlockAuctionBar` 1045 | лише роль |

- Лот стоїть 3 дні. Збір: `SPECIAL_ID_CONFIG auction_deposit_fee` за якістю предмета (5, 10, 20, 40, 80, 500), за кожну штуку, у монетах, не повертається.
- Покупець платить кристалами й отримує предмет листом, прив'язаним. Продавець отримує прив'язані кристали мінус податок.
- Будь-яка помилка на лінії: `error_message` 3. Відмови ctrl і БД приходять клієнту у відповідях `*_Re`.
- gs ціну при повторному виставленні не перевіряє; gogs перевіряє так само, як при першому.

Рюкзак міняє БД, як із поштою (`VDataEndSync` 82). gs на цей час замикає гравця, gogs ні. Тому предмет і збір виходять із рюкзака разом із запитом (`syncHold`) і повертаються, якщо запит відхилено, а поки БД знімає кристали, інші покупки за кристали відмовляють. Так само тепер ідуть предмет і плата за лист гравцю: раніше предмет можна було встигнути використати ще раз, поки БД відповідала. Якщо ctrl не відповів зовсім (45 с), відправлене не повертається, бо БД могла його вже взяти; у журналі буде рядок `no answer to …`.

Виправлено в ctrl і БД (net_v2) за оригінальними `GAuction*::Handle` і `DBAuction*::DoRequest`, стосується й ліній C++:
- ціна лота рахувалась у int32: якщо ціна × кількість не влазила, лот продавався за 0. Тепер такий лот не приймається (0x147), а куплений бути не може (0x14b);
- покупка без запису акаунта в БД проходила безкоштовно;
- прив'язані предмети (`Proctype & 0x210`) приймались; тепер 0x141;
- предмет, термін якого спливає раніше ніж за 3 дні: 0x142 (раніше лише вже прострочений);
- куплене не прив'язувалось, тож його можна було перепродати;
- податок завжди був 5 %. Тепер `VIP_CONFIG auction_tax` за рівнем VIP продавця (10 % без VIP, 5 % з VIP 9), як показує клієнт;
- місць можна було відкрити 34, у даних їх 30 (`auction_bars_max`);
- лоти й незабрані листи аукціону ділять ті самі місця (16 + відкриті): якщо їх забагато, 0x14c;
- застарілий рюкзак (`DbSaveCounter`): відмова 55.

Не перенесено: обмеження за сумою угоди й за денним виторгом (`GetLimitSwitch`, вмикаються в конфізі оригінального ctrl). NPC-послуга `auction_service_executor` теж не потрібна: клієнт нею не користується.

Тести: `TestAuctionEndToEnd`, `TestAuctionRefused`, `TestSyncHold`, `TestAuctionCostRealData`; у net_v2 `TestAuctionLotRules`, `TestAuctionSellerRoom`, `TestAuctionConfigRealData`.

### Скрипти монстрів і хвилі (2026-12-22, `mobscript.go`, `mobscript_api.go`, `spawner.go`, `region.go`, `minion.go`, `npc_path.go`, `npc_faction.go`, `commander.go`)

До цього в підземеллях стояли лише монстри, які є на карті від початку: хвилі, боси й фази не вмикались. В оригінальному gs це робить кілька частин разом, і тепер вони є в gogs:

| Хто запускає | Дані | Що робить |
|---|---|---|
| Скрипт монстра | `config/aiscript/policy<N>.lua` і `config/base_policy.lua`; монстр із `common_strategy` = -N | фази боса, вміння, таймери, фрази, виклик монстрів, контролери, дані сцени |
| Тригери політики | `config/script/*.lua`, `common_strategy` > 0 | додались виклик монстрів, фрази, втеча, зникнення, маршрут, контролер |
| Квест | `tasks.bytes`, операції 14, 16, 29 | контролер (`SetMonsterController`), дані сцени (`PutStageValue`, `ModifyStageValue`), копалини |
| Зона карти | `region.bytes` | вхід гравця вмикає контролер, квест тощо |
| Копалина | `MINE_CONFIG` | контролер, виклик монстрів, дані сцени (`modify_scene_param_when_success`) |
| Смерть монстра | `MONSTER_CONFIG` | дані сцени, монстри й копалини після смерті |

- Контролер (`objgen.bytes`) умикає й вимикає групу монстрів і копалин: `World::ActiveSpawn`. Дані сцени (`SetSceneData`) спільні для скриптів, політик, квестів і копалин одного світу; зміна йде в skillhost (0x1D) і назад у квести гравців (`OnTaskStageVar`).
- Скрипти виконує `github.com/yuin/gopher-lua` (Lua 5.1 на Go), кожен монстр має свій стан. Функції `aiObj:*` перенесені за `AIObject` у gs. `math.randomseed` нічого не робить. Помилка скрипта пише один рядок у лог і не зупиняє лінію. Функцій, яких скрипт не має, gs теж не знаходить; про них gogs не пише.
- Командир інстансу (`commander_monster_id`): його скрипт чує вхід, вихід і смерть гравців.
- Фракції (`ENEMY_FACTION_CONFIG`): боса, який спершу говорить, не можна вдарити, доки скрипт не викличе `ChangeFaction`. Так само монстрів із `can_be_attack` 0. Тому частину істот звичайного світу тепер теж не можна бити, як у gs. skillhost знає про це з `ADD_NPC` і команди 0x1C.
- Хто думає (`thinks` у `npc_ai.go`): як `Game::Insertor::push_back(NPC)` і `Grid::InspireNPC` у gs. Політика і скрипт монстра працюють щосекунди, лише поки поруч є гравець (4 клітинки по 14 м) і ще 20 с після цього, або якщо в шаблоні `is_fast` (@384) = 1, або якщо він б'ється. Решта отримує один такт на 30 с. Свідома відмінність: новий монстр перші 20 с думає одразу (у gs перший такт далекого монстра буває аж через 30 с, і скрипт, який у `Main` обнуляє дані сцени, може стерти вже зараховані вбивства).
- Бійці «як гравці» (`policy200.lua`, `67`, `76`: 830, боси 1006–1008 підземелля 1011): `GetFakeProfID` = `is_player_shadow` (@64), вміння професії вчить `LearnSkillToTemplateLevel` (до 20 рівня монстра gs їх не вчить, але вони все одно застосовуються). skillhost: команда `0x1E {i64 npc, i32 рівень (0: лише запитати), i32 n, n × i32 вміння}`, відповідь `0x9C {i32 вміння, i32 перезарядка мс, f32 відстань}` на кожне вміння. Перший бій чекає ці відповіді до 3 с. Перший такт скрипта завжди виконує `Main`, навіть якщо бій уже почався: `Battle` бере те, що підготував `Main`. `OnCastSkillEnd` приходить і після відмови у вмінні (`~SkillTask2`). Рух під час бою (`StartMoveWhileSkilling`, `mobdance.go`): боєць тримається за 1–3 м від цілі й час від часу змінює місце; під час самого вміння стоїть і ходить навпростець, без навігаційної сітки.
- Монстра, якого ніхто не бачить, gogs реєструє в skillhost, щойно його скрипт застосовує вміння (`regCasters`).
- `gs.conf [World_*] tid2`: секція описує світи `tid..tid2`, тека кожного `c<tid-100>`. Без цього 33 карти нескінченної ілюзії не завантажувались.
- Нескінченна ілюзія (тип 12): монстрів поверху дає `summon_monster` запису інстансу (`GetMonsterTID`), їх вмикає квест поверху.
- Лабіринт оракула (тип 14): квест поверху каже скрипту 129, який контролер увімкнути, а після вбивств ставить 1000; тоді монстр перемоги вбиває себе сам. Раніше поверх був порожній.

Перевірено без клієнта. Симуляція (вміння не виконуються, квести імітовано): до монстра перемоги доходять 776 із 800 поверхів ілюзії та щонайменше 270 із 346 інших інстансів. Зі справжніми skillhost і квестами: 63, 805, 992, 6924, поверх ілюзії 10847 і поверх лабіринту. Не дійшли або не перевірені до кінця: 152, 800, 4825, 5020, 5021, 5028, 5040, 5042, 6452..6454, 6792, 7250, 9103, 9712, 9720, 9745 та інші, де потрібен саме квест рівня гравця, вміння копалини або довший бій.

Вхід через підбір — у розділі «Пошук групи» в кінці.

Тести: `TestIdleMonsters`, `TestLineIdleCasts`, `TestFighterSkills`, `TestInstanceWaves`, `TestInstanceQuestWaves` (справжній skillhost, 80 с), `TestMazeSkillhost`; огляд усіх інстансів: `GOGS_INST_SURVEY=1` або список id для `TestInstanceSurvey`, `GOGS_INST_LIVE=id,...` для `TestInstanceQuestWaves`.

### Прокачка, бойова сила, «Бодрість» (2026-12-23, `growth.go`, `growth_role.go`, `skillhost/growthhost.cpp`)

Ці системи не переписані на Go. Їх виконує оригінальний код гравця з gs в окремому процесі `growthhost`: він відображає в пам'ять файл `gs`, вантажить `libskill.so` і `libtask.so` з його папки й читає ті самі `gs.conf` і `config`. Мережі, бази і світу в нього немає.

- gogs запускає `growthhost` сам: ключ `growth_host` у yaml, за замовчуванням файл поруч із `gogs`, `off` вимикає. Потрібен файл `gs` поруч із `gs.conf` (його вже кладе `servman.sh setup`). Без нього гра працює, але прокачка, бойова сила й «Бодрість» вимкнені, у лозі `progression systems ... are off`.
- Близько 180 МБ пам'яті на лінію, запуск 0,7 с, одна команда зазвичай кілька мс. Відповідь чекаємо 3 с; після падіння процес запускається знову, а команда отримує помилку 3 і роль не змінюється.
- На кожну команду gogs віддає всю роль (`GameRoleInfo`), growthhost заводить гравця, виконує команду клієнта і повертає роль до й після, `active_prop`, пакети, рядки логу й події квестів. Протокол описаний на початку `run` у `growthhost.cpp`.
- Що з ролі забираємо: частини `RoleDetail` систем прокачки цілком; те, чим gogs керує сам (`growOwn`: сумки, гроші, кристали, репутація, вміння, досвід, лічильники підземель), — лише різницю.
- Властивості для бою: `active_prop` ролі мінус той самий без систем прокачки (`growBase`). Різниця йде у skillhost: op `0x1F` {i64 роль, u8 1 — далі спорядження, u16 n, n × {u16 зсув, u32 значення}}, а також у хвості ADD_PLAYER.
- Раз на 3 хвилини для кожного гравця йде heartbeat: новий день, відновлення «Бодрості», строк дії крил, маунтів і виглядів, зменшення PK.
- Квести: події приходять як `TEV_NAMED` (23), значення для умов — `TACT_FACT` (18) → `TEV_FACT` (24).

Команди — `growCommands` у `growth_role.go`: спорядження (посилення, перековка, каміння, душі), маунти і їх екіпіровка, крила, горкрукси, решітка душ, супутники, військове звання, медалі, титули, руни, гілки вмінь, наповнення крові, пробудження, загальний розвиток, вигляди, PK режим, купівля «Бодрості», астрологія, нагороди за активність (72, 81, 82, 159, 160, 166), миттєве проходження підземель (46), компенсація досвіду (127), жертвоприношення (86).

- «Бодрість»: вхід у підземелля перевіряє й забирає її (`vitalEnough`, `vitalSpend`), якщо шаблон цього вимагає.
- Витрачені в gogs кристали йдуть в активності з нагородами за витрати (`growSpent`). `PayActivityNotify` від ctrl (місячна картка, набори) — `onPayActivity`.
- Компенсація досвіду рахується один раз при вході (`growFirst`) за `RoleDetail.UpdateTime`.

Нагороди за поповнення (`award_cond` 1, 2, 31) рахує база: `net_v2/internal/handler/charge_award.go`, під час `AddCash` і запиту `GetChargeAwardInfo`. На лінії (`charge_award.go`) код gs перевіряє місце і каже, що дає сходинка; далі `AcceptChargeAward` 227 іде в ctrl, база кладе предмети в сумку (`VDataEndSync`), відповідь 228 показує клієнту `accept_charge_award_result` (172). Без цієї ж версії `samnet` вони не працюють. Не зроблено: лист за перше поповнення точною сумою (умова 1, param1 1).

Виклики коду гравця (`growStep` kind 1, `runCall` у `growthhost.cpp`): 1 heartbeat, 2 «Бодрість», 4 PK за вбивство, 5 функція `TaskInterface`, 6 витрачені кристали, 7 `PayActivityNotify`, 8 і 9 поверхи й спроби ілюзії, 10 чи відкрито пакет Анімуса назавжди, 11 пакети для того, хто дивиться на гравця, 12 і 13 гільдія, 14 відповідь ctrl за типом протоколу, 15 вміння копії гравця для арени, 16–19 арена, 23 титул пари. Поле `to` пакета: 0 самому, 1 навколо, 2 обом, 9 `CommonCommand` для ctrl, 10 інший протокол для ctrl, 12 вміння копії.

Не перевірено на справжніх даних: рівень ефекту спорядження, нагорода табору, проходження тижневих квестів за предмет, успішна купівля спроб ілюзії (213).

Тести: `TestGrow*`. `TestGrowSkillhost` і `TestGrowSkillhostMore` після кожної системи порівнюють властивості у skillhost з розрахунком gs.

### Бої між гравцями (2026-12-23, `pvp.go`, `skillhost/pvp.cpp`)

- Режим вибирає клієнт (`player_set_force_attack`): біти 1 — усі, 2 — ті, хто має мітку або рівень PK, 8 — також своя ліга. Без режиму бити можна лише тих, хто має мітку.
- Перший удар по мирному гравцеві дає мітку нападника на 60 с. Вбивство додає PK (`PlayerPK::OnKillPlayer`), кожна секунда в грі знімає 6 очок; 3600 очок = 1 PK, рівні 1, 4, 10, 15, 20.
- Захист: 30 с після входу у світ, 30 хв після смерті від гравця в зонах з покаранням. Удар по захищеному — повідомлення `0x9c`.
- Зони з `region.bytes`: з покаранням, без покарання, мирні (S2C 143 і 144). Світи `limit` і `force_attack` з `gs.conf`, арени — без покарання.
- skillhost: op `0x20` {i64 роль, i8 режим, i32 PK, i64 ліга, i32 секунди мітки, u8 щойно зайшов}, подія `0x9D` {i64 роль, u8 1 стан / 2 вбивство, i64, i32}.

- Випадання предметів (`pkDrop`): убитий із PK губить десяту частину однієї купки неприв'язаних речей; на острові чистилища й у світі 17 випадає ще предмет 1672.
- Дуель (`duel.go`, `skillhost/duel.cpp`): `duel_request` 89, `duel_reply` 90, пакети 191..199. Уся дуель іде в skillhost.

Не зроблено: квести на вбивство гравців, правила війн ліг, таборів і групових арен.

Тести: `TestPkLevel`, `TestPvP`, `TestPkDrop`, `TestDuel`.

### Нескінченна ілюзія, Анімус, виправлення gsext (2026-12-23, `tower.go`, `animus.go`, `gsext.go`, `skillhost/gspatch.cpp`)

- Ілюзія: час кожного поверху й спроби складного режиму рахує `PlayerTower` у growthhost, рекорди поверхів тримає ctrl (`CommonCommand` 21, 22, 23). Досвід за пройдені поверхи щохвилини й за час відсутності (до 12 год) дає перемикач `tower_exp`: у самому gs його пораховано, але не видано.
- Активний Анімус (C2S 242, S2C 382) зберігається там само, де його тримає gsext: Redis `sam:animus:<роль>` і файл у спільній теці. Тому його бачать і лінії C++.
- Виправлення коду з gsext (медалі якості 7, 2000 гербів за раз та інші) накладають skillhost і growthhost на свою копію gs. Перемикачі ті самі: `gsext.conf` у спільній теці, потім `gsext.conf` поруч із `gs.conf`, потім `GSEXT_PATCHES`. За замовчуванням усе ввімкнено.

Тести: `TestGrowTower`, `TestTowerTimes`, `TestTowerExp`, `TestGrowAnimus`, `TestGsextSwitches`.

### Ім'я, квіти, карта, екіпіровка інших, професія (2026-12-23, `social.go`, `prof.go`)

- Нове ім'я (57) і квіти (126) оплачує база: лінія перевіряє ціну, тримає предмет і передає запит. До цього база нічого не брала, на всіх лініях. Перша зміна імені безкоштовна, як в оригіналі.
- Швидкий перехід по карті (101) і перегляд екіпіровки іншого гравця (49) — як у gs. Для цілі на тій самій карті клієнт шле світ -1 (`PlayerPayQuickGoto` → `LongJump`: поточний світ), тому до 2026-12-23 увечері такий перехід завжди відхилявся з 0xdd. Висота — `World::GetValidPos`: найвища підлога в цій точці (op `0x24` → кадр `0x9F`). 30 с після воскресіння — 0x112. На тій самій карті інші бачать зупинку в новому місці (`object_move` з прапорцем 0x20).
- Зміна професії (197): `PlayerImpl::SwitchProf` у growthhost перетворює екіпіровку, вигляди й вміння, забирає предмет; потім гравець виходить до вибору персонажа. Стать у список персонажів передає ctrl (`SyncRoleData`, `ExtraInfo[0]`), тож потрібен `samnet` цієї ж версії. Відмови: у команді, в інстансі, в бою.

Тести: `TestSocialEndToEnd`, `TestSocialLook`, `TestQuickGoto`, `TestGrowSwitchProf`, `TestSwitchProfEndToEnd`.

### Гільдії (2026-12-23, `league.go`)

- Члени, посади, список і чат ідуть повз лінію (клієнт, gate, ctrl). Лінія оплачує нову гільдію і її нову назву (`league_op` 63), обробляє `LeagueSync` (вступ, вихід, посада, рівень): вміння гільдії, втрата частини внеску при виході, бойова сила, вигляд для інших, квести. Предмет за посаду — 144.
- net_v2: гільдія й назва коштують стільки, скільки в оригіналі; розпущена гільдія зникає через 7 днів; лоти, виставлені під час читання аукціону з бази, більше не губляться.
- Пасивні вміння (і гільдії теж) діють одразу після входу: `SkillWrapper::EventReset`.

Столи бенкету й бос гільдії — у розділі «Світ», війна гільдій і сам бенкет — в останньому розділі.

Тести: `TestLeagueEndToEnd`, `TestLeagueSync`, `TestLeagueSkillhost`.

### Червоні конверти, подарункові коди, код друга, партнери (2026-12-23, `redpacket.go`)

- Червоні конверти (200, 201): лінія робить перевірки `PlayerImpl::SendRedPacket`, платить база кристалами або предметом. Нерозібраний залишок повертається листом. Раніше конверти в net_v2 були безкоштовні, на всіх лініях.
- Подарунковий код (80), код друга (84), партнери (221), чат гільдії про жертвоприношення (87) виконує growthhost, його протоколи до ctrl передає gogs.

Тести: `TestRedPacketEndToEnd`, `TestGrowCtrlProtos`.

### Рейтингова арена 1 на 1 (2026-12-23, `ladder.go`)

- Рейтинг тримає ctrl (net_v2 `PvpLadderManager`). Після `LineRegister` лінія повідомляє `InstanceServerRegister` {1447, карта 126, тип 5}, якщо має skillhost і growthhost. `create_instance` 1447 {суперник, місце} іде в ctrl; той перевіряє місце й просить лінію зробити арену (RPC `InstanceCreate`), потім переводить гравця (вхід типу 16). ctrl вибирає лінію самого гравця, якщо вона вміє арену, інакше першу зі списку.
- Суперник-гравець — монстр 4633..4637, 14515 (за професією) з `active_prop`, вміннями й кнопками гілки гравця: база дає `InfoForPVPLadder`, growthhost рахує (виклик 15), skillhost бере їх із хвоста `ADD_NPC` {u32 n, властивості, u32 n, вміння}. Робот — монстр із `PVPLADDER_CONFIG` (роль `0x1000000+n << 32 | tid`). Обома керує `policy200.lua`.
- Стани: підготовка 30 с або до `enter_pvpladder_combat` (114), бій 60 с, кінець 5 с (7 с із новим найкращим місцем), вихід. Обидва стоять під бафом 176 до початку. Хто помер, вийшов, розірвав зв'язок або не встиг — програв. Нагорода — `PlayerPVPLadder::AcceptChallengeAward` (виклик 16), результат у ctrl — `PVPLadderCommand` 10. HP повне на вході й на виході, воскресіння немає.
- skillhost: op `0x22` {i64 хто, u16 баф, u8 0 накласти / 1 зняти вміння-баф / 2 зняти баф за id}.
- Свідома відмінність: після програшу gs надсилає у `bind_cash` випадкове число зі стеку, тут 0.

Не зроблено: заборонені предмети й бафи з `contestforbid.txt` (файла немає в наших даних).

Тест: `TestLadderEndToEnd` (72 с).

### Сюжетні NPC для одного гравця (2026-12-23, `exclusive.go`, `region.go`)

- Артем у грі: на локаціях постійно стоять NPC, які мають з'являтися лише під час сюжетних завдань. Причина: 369 зон `objgen.bytes` на картах j* мають прапорець `Exclusive`, а gogs заповнював їх для всіх.
- Як у gs: така зона не належить контролеру й сама не заповнюється (`SpawnerManager::InsertSpawner`). Зона `region.bytes` з подією 9 має список таких зон; гравець, який зайшов і виконує умову (у даних завжди «має завдання N»), отримує власну копію NPC. Вона зникає, коли він вийшов, помер, змінив карту або завдання скінчилося.
- Власника (`exclusive owner` типу 2) має `NPC.owner`: інші гравці таких NPC не бачать, не можуть вдарити, а вони не вибирають інших гравців цілями. Їхні вміння по площі зачіпають усіх, як у gs (на цьому стоять парні завдання з обіймами). Прикликані ними монстри мають того самого власника. У skillhost це `ActiveImpl::onlyFor` (біт 2 хвоста `ADD_NPC`) і `strangers()`.
- Умови зон за завданнями тепер діють і для події 6 (контролери); раніше такі зони були завжди вимкнені. Стан завдань дає skillhost: op `0x23` {i64 роль, u16 n, n × i32 завдання} → кадр `0x9E` {i64 роль, u16 n, n × {i32, u8: 1 має, 2 виконав}}, раз на секунду, лише для зон, у яких стоїть гравець.

Тести: `TestExclusiveNPCs`, `TestExclusiveSkillhost` (справжні завдання, 92 зони), `TestExclusiveFight`.

### Світ: збереження, розклад, зони, польоти, копалини (2026-12-23)

**Збереження (`autosave.go`).** Завдання зберігаються (`save_tasks: true`). Роль пишеться в базу раз на 200..217 с, як `PlayerImpl::AutoSaveData`, одним `PutRole` на все: завдання і його нагорода не розходяться. Поки база працює з сумкою ролі (пошта, аукціон), збереження чекає. На відміну від gs, зупинена лінія (SIGTERM) спершу зберігає всіх гравців.

**Групи монстрів за розкладом (`spawner.go`, `mobscript_api.go`).**
- Є два шляхи. `Crontab` контролера (час відкриття й закриття, `dueAt`) у даних увімкнено лише на карті c31. Решту відкривають скрипти керівних монстрів, які думають і без гравців поруч (`is_fast`): `policy153.lua` (карта 2), 154 (10), 155 (8), 152 (6), 157 (4), 2 (3), 4 (12), 6 (11), 27 (9, 54), 150 (13).
- Година скриптів — `os.date` і `os.time` за годинником лінії.
- Доба карт лінії 2 у симуляції (субота): вершники (338, 340) у непарні години, термінові події (246, 251, 402, 406 і подібні) в парні на 15 хв, бенкети гільдій у суботу й неділю 19:30..20:00, о 22:10 один із босів 19..28 (лише лінія 2), дібраний за середнім рівнем гравців.
- Світові боси 1..18 (карти 2, 3, 8, 10, 11, 12; 12:10, 19:10, 22:10) відкриваються тими самими скриптами. В оригіналі вони лише на лінії 1, а для решти стоять у `[SpawnController] disable` файлів `extN.conf`. З 2026-12-24 вони є й на лінії 2 (рішення Артема): їхні номери прибрано з `server1/game/ext2.conf`.

**Бафи зон (`region.go`).** Подія 5 `region.bytes`: баф лежить, доки гравець стоїть хоч в одній зоні, що його дає (у gs він губився між двома зонами, що перетинаються), і не зберігається з роллю. Питання skillhost: той самий op `0x23`, номер з бітом 31 означає баф, відповідь — рівень + 1.

**Бій монстрів між собою (`npc_faction.go`).** Як у gs: монстр не шукає іншого монстра сам, бій починає скрипт (`ScanEnemy`) або вміння, що зачепило монстра ворожої фракції; той відповідає. Досвід і дроп — лише за шкоду гравців. Op `0x25` {i64 id, u32 фракція, u32 вороги, u8 монстри можуть бити}.

**Сюжетні польоти (`pathmove.go`).** Завдання (дія 19) веде гравця маршрутом `NAVIGATE_MOVE_CONFIG`. Летить сам клієнт і повідомляє точки (`pathmove_checkpoint`, `pathmove_segment_end`); лінія показує політ іншим, стежить за часом (5 с без наступної точки — політ скінчено, гравець стоїть у кінці маршруту), не дає телепортуватися. Завдання під час польоту видаються й здаються, як у gs (виправлено 2026-12-25, op `0x26` прибрано). Хто вийшов у повітрі, повернеться на початок маршруту. У даних 29 польотів. Не перевіряється, чи клієнт не швидший за маршрут.

**Копалини (`mine.go`).**
- Спільні (`is_multiple`): збирають кілька гравців водночас; кількість зборів `times_min..times_max`; стан — `mine_status_notify` (94).
- `need_buff` / `exclusive_buff`: op `0x28` {i64 роль, i64 копалина, u32 потрібний, u32 заборонений} → кадр `0xA0` {i64 роль, i64 копалина, u8 можна}. Без потрібного бафу збір мовчки не починається, як у gs.
- `cast_on_gather_success`: рунне вміння на гравця, op `0x27` {i64 роль, u16 вміння, u8 рівень}. Також завдання, інстанс, контролери, монстри й дані сцени після збору.
- Збір переривають удар (крім `uninterruptable`), власне вміння і відхід далі за `gather_end_range`.

**Копалини гільдій (`leaguemine.go`).** Столи бенкету й вівтарі боса гільдії. Лінія повідомляє ctrl про кожну (CommonCommand 4), ctrl вирішує, чи можна (відповідь CommonCommand 3), тому вони працюють лише з ctrl. Потрібні гільдія, посада 3..5 і, для карт з власником, володіння картою. Бос має рівень того, хто його викликав; ctrl отримує `GLeagueBossStatus` про появу й смерть.

Не зроблено: спільний дроп команди з копалини (`is_share_in_team`), копалини таборів (їхні карти тут не працюють); знаряддя й агро копалин у даних не вживаються.

Тести: `TestQuestsSaved`, `TestDueAt`, `TestTimedController`, `TestSpawnerSchedule`, `TestRegionBuffs`, `TestMobsFight`, `TestFlights`, `TestFlightQuest`, `TestGuildMines`, `TestMineShared`, `TestMineSkill`, `TestMineSkillhost`.

### Пошук групи, денний ліміт, перехід на cross-сервер (2026-12-24, `platform.go`)

**Денний ліміт.** Відвідування рахувалися й зберігалися правильно, але клієнт отримував лічильник (S2C 110) лише у відповідь на `get_all_data`, а його він шле один раз після входу в гру. Тепер лічильник, оцінки й перший вхід (`instEnter`) ідуть при кожному вході у світ, як у `PlayerImpl::PlayerEnterWorld`. Скидання ліміту (C2S 54) — за кристали, спершу прив'язані; ціна росте з кожним скиданням дня, кількість залежить від VIP (без VIP: 2 для звичайних, 0 для важчих).

**Пошук групи** (платформа типу 0, командні підземелля `DYNAMIC_INSTANCE_CONFIG` типу 1):
- Клієнт реєструється в ctrl, ctrl питає лінію кожного учасника: `GPlatformRegisterJudge` (703) → `_Re` (704). Лінія перевіряє рівень, оцінку, ліміт дня, предмет, бадьорість, «не в інстансі» (0x188), «зараз відкрите» (0x186). Раніше gogs на 703 не відповідав, і заявка зависала.
- Випадкове підземелля: `GPlatformRandRegisterJudge` → список усіх доступних складності 1 і 2.
- Коли бадьорості чи входів більше не вистачає, лінія знімає гравця з черги: `PlatformCancelByGS` (0x179 / 0x18a), `platformRecheck`.
- Після `LineRegister` лінія повідомляє ctrl усі командні підземелля (`InstanceServerRegister`). Зібрана команда отримує інстанс через RPC `InstanceCreate` (`From` 1, платформа 0). Вхід типу 5 на своєму сервері, типу 6 на cross.
- Черга в ctrl: див. `net_v2/docs/GAME_MANAGERS.md`, «Підбір командних підземель на своєму сервері». Потрібен `samnet` цієї ж версії.

**Перехід між серверами.** `PlayerChangeCS` (прапорець 1 туди, 2 назад): лінія прибирає гравця зі світу, зберігає роль і відповідає ctrl, той передає дані ролі. Відмови: 0xb4 — немає такого гравця, 0xb5 — у підземеллі або `save_roles: false`. **`save_roles: true` потрібен і в `cross/game/gogs.yaml`**, інакше здобуте на cross губиться.

Виправлено (2026-12-24, `Player.left`, `world.go`): фонове завдання, що ще працювало для гравця, який уже пішов з лінії, заводило йому стару сумку наново. Якщо він потім повертався на ту саму лінію, вона брала цю копію замість бази, і речі, здобуті за цей час на іншій лінії чи cross-сервері, губилися. Те саме стосувалося прокачки, лімітів, обміну, їздових тварин і завдань. Тест: `TestLeftPlayerKeepsNothing`.

Поля бою (платформа 2), арена 3 на 3 (платформа 1), війна хаосу (платформа 3), битва перевтілень (платформа 5) і «кров» (платформа 4) — у наступних розділах. На заявки платформ, яких лінія не знає, вона одразу відповідає відмовою 0x186.

Не зроблено: перевірка мінімальної бойової сили (`min_fight_value`, в оригіналі її робить ctrl, 0x5f).

Тести: `TestPlatformDungeon` (один сервер), `TestPlatformCross` (два сервери: туди й назад).

### Поля бою (2026-12-24, `battle.go`, `skillhost/side.cpp`)

Платформа типу 2: `DYNAMIC_INSTANCE_CONFIG` типу 7, що має `BATTLE_FIELD_CONFIG` (6779 — до 5 на 5, 9103 — до 4 на 4, 11157 і 12032 — 1 на 1). Перенесено `BattleManager`, `BattleWorldImpl`, `BattlePlayerImpl`.

**Як потрапити.** Заявку перевіряє лінія гравця (`GPlatformRegisterJudge`): рівень, черга за рівнем (0x19d, 0x19e), предмет або, коли його бракує, бадьорість (0x18a). Черга живе в ctrl cross-сервера, бій — на його лінії (RPC `InstanceCreate`, `From` 1, платформа 2, `RoleList` і `RoleList2`), вхід типу 12. Зайти може лише той, хто у списку; хто вийшов або втратив зв'язок, назад не повертається. Предмет чи бадьорість знімаються при вході.

**Скільки гравців потрібно.** Бій починається, коли в черзі `2 × battle_member_count` гравців (`[TeamPlatform]` у `cross/net/ctrl/gamesys.conf`, зараз 10). Щоб перевірити удвох, постав там 1 і перезапусти samnet cross-сервера.

**Хід бою** (раз на секунду):
- підготовка (час із шаблону, або доки зберуться обидві повні сторони): усі стоять під бафом 176;
- `battle_start`, відлік 5 с;
- бій: до кінця часу шаблону або доки сторона набере `win_score`;
- кінець: баф 176 знову, `battle_result`, нагороди, через `finish` секунд усіх відправляє додому; потім закриття 20 с. Порожнє поле закривається за 60 с.

**Сторони** — фракції 0x10 і 0x20 (`ENEMY_FACTION_CONFIG`): вороги одна одній і монстрам чужої сторони (вежі, кристали). Режим PK, мітка нападника, захист, PK-очки й випадання речей у бою не діють. Місце входу й воскресіння — маркер своєї сторони; воскресіння лише безкоштовне, за гроші — відмова 3.

**Рахунок**: убитий гравець, допомога (хто його поранив), монстри й копалини з конфігу. У таблиці та для місця додається ще й шкода монстрам конфігу × коефіцієнт. Перемагає сторона з більшим рахунком, за рівного — з більшою кількістю вбивств, далі сторона 0. Досвід = `base_exp` × `TASK_FIX_CONFIG` за рівнем × коефіцієнт черги × коефіцієнт перемоги або поразки; предмет — за місцем. Хто не має жодного очка, нагороди не отримує.

**Вирівнювання**: якщо рівні в бою різняться більш ніж на 5, рахується стандартний рівень (середній із 5 найвищих), і хто має нижчу атаку, захист, HP, влучність чи ухилення, отримує значення цього рівня (`STANDARD_LEVEL_PROP_CONFIG` 11898) до виходу.

skillhost: op `0x29` {i64 роль, u32 фракція (0 — без сторони), u32 вороги, i32 атака, захист, HP, влучність, ухилення стандартного рівня, u8 1 — повне HP}. Заодно SubObject гравця (снаряди, пастки) чіпляє ворожих гравців, а не лише монстрів — також у дуелях і PK.

Помилка в даних, як в оригіналі: `policy16.lua:121` раз на бій пише в лог `attempt to index ... 'level'` (рівень у даних сцени ніхто не ставить).

Особливий бій 13807 (тип 13) — не поле бою, а платформа типу 5, див. «Велика битва перевтілень».

Тести: `TestBattleScore`, `TestBattleStandardLevel`, `TestBattleConfig`, `TestBattleSides` (справжній skillhost), `TestBattleCross` (два сервери: заявка, бій 1 на 1, нагорода, повернення).

### Арена 3 на 3 (2026-12-24, `arena.go`)

Платформа типу 1: `DYNAMIC_INSTANCE_CONFIG` типу 6 (4301, карта 132, рівні 30–199). Перенесено `ArenaManager`, `ArenaWorldImpl`, `ArenaPlayerImpl`. Це той самий бій, що на полі бою (`battleField` з ознакою `arena`), з іншими правилами. skillhost не змінювався.

**Квиток і години.** Заявки й квитки — лише 12:00–14:00 і 20:00–22:00 за годинником сервера (`ARENA_CONFIG` 5470). Квиток на день: 1000 золота, 200 кристалів або предмет 1893 / 1894 (`pay_arena_ticket`, виконує growthhost); від нього залежить таблиця нагород. День закінчується на 5 перемогах або 3 поразках, другий захід купують (`reset_arena_record`).

**Як потрапити.** Заявка сама або командою до 3, перевірка лінії (703), підбір у ctrl cross-сервера, запитання «готові?» усім, інстанс через RPC `InstanceCreate` (`From` 1, платформа 1, дві команди), вхід типу 6. Кожна сторона — команда, її створює ctrl.

**Хід бою** (раз на секунду):
- підготовка 15 с або доки зайдуть шестеро, під бафом 176;
- `arena_start`, відлік 5 с;
- бій до 600 с: закінчується, щойно на одній стороні немає живих. Коли вийшов час — перемагає сторона, що завдала більше шкоди гравцям (порівну — сторона 0);
- `arena_result`, баф 176, через 13 с усіх відправляє додому. Порожня арена закривається за 10 с.

Воскресіння немає ні безкоштовного, ні за гроші; кнопка виходу не діє; хто вийшов із команди, через 5 с + 30 с їде додому. Очок, досвіду й предметів за сам бій немає. Хто втратив зв'язок, назад не повертається. При вході — повне HP.

**Лічильники** (`RoleDetail.ArenaData`): вхід рахується як бій дня й тижня, перемога — після бою. Лінія шле їх у ctrl (`SyncArenaData`) при вході в гру і після кожної зміни: без цього ctrl відмовляє в заявці (0x83 — немає квитка).

Підбір за рахунком і нагороди листом — у ctrl: `net_v2/docs/GAME_MANAGERS.md`. Тому `samnet` і `gogs` оновлюють разом, на своєму сервері та на cross. Щоб перевірити удвох: `arena_member_count = 1` у `[TeamPlatform]` файлу `cross/net/ctrl/gamesys.conf`, перезапустити samnet cross-сервера.

Як в оригіналі: `daily_limit` 20 шаблону gs не рахує; поля «найкращий результат» ніхто не заповнює, тому таблиця найкращих тижня порожня.

Тести: `TestArenaRules`, `TestArenaCross` (два сервери: квиток, заявка, запитання, бій 1 на 1, лічильники, повернення, друга заявка); у net_v2 — `TestArenaAward`, `TestArenaMatch`.

### Війна хаосу (2026-12-24, `chaos.go`)

Платформа типу 3: `DYNAMIC_INSTANCE_CONFIG` типу 8 із `CHAOS_WAR_CONFIG`, карта 160 (`c60`). Шаблон 7250 коштує предмет 2115, шаблон 10807 входу не коштує. Кожен сам за себе, доки не лишиться один. Перенесено `ChaosWarManager`, `ChaosWarWorldImpl`, `ChaosWarPlayerImpl`. Це той самий бій, що на полі бою (`battleField` з полем `chaos`), з іншими правилами.

**Скільки гравців потрібно.** `chaos_war_member_count` у `[TeamPlatform]` файлу `cross/net/ctrl/gamesys.conf`, зараз 10. Щоб перевірити удвох, постав 2 і перезапусти samnet cross-сервера.

**Хід бою**:
- підготовка 15 с або доки зайдуть усі (щонайменше 8), під бафом 176; `chaos_war_start`, відлік 5 с. Кожен стоїть на своєму маркері, маркери роздають випадково;
- бій до 900 с. Хто загинув, отримує місце: скільки ще було в бою разом із ним (`chaos_war_info` усім, `chaos_war_result` йому), нагороду за місце і через 8 с їде додому. Воскресіння немає, кнопка виходу не діє, назад не заходять;
- втрачений зв'язок — смерть без убивці, половина нагороди;
- лишився один — він перший, бій закінчено. Вийшов час — хто лишився, їде додому без нагороди.

| Місце | Предмет 2102 | Предмет 2101 |
|---|---|---|
| 1 | 16000 | 5000 |
| 2–3 | 10400 | 4000 |
| 4–9 | 8000 | 3200 |
| 10–18 | 5200 | 2100 |
| 19–20 | 2400 | 1600 |

Предмета 2102 — не більше 64000 на день (`RoleDetail.SacrificeData`). Рахує й видає оригінальний код у growthhost: виклик `20` (нагорода), `21` (скільки ще можна).

**Зони.** Усе робить скрипт карти: монстр 7265 з `policy32.lua` вибирає одну з 13 зон. 0:00 — копалини першої фази, 0:30 — боси, 3:00 — попередження в решті 12 зон, 6:00 — ці 12 зон убивають (баф 519, приблизно половина HP за секунду), копалини другої фази у вибраній, 7:00 — третьої, 10:00 — убиває й вона. Таймери скрипту рахують удари серця монстра, а монстр без гравців поруч має один удар на 30 с. Свідома відмінність: цей монстр на війні хаосу думає щосекунди завжди, інакше за малої кількості гравців зони запізнюються або не приходять зовсім.

**Елементи хаосу** дають копалини: за кожен на гравця діє вміння, до певної кількості. Хто загинув, лишає на землі копалини з усім, що мав.

**Усі проти всіх у skillhost**: гравець отримує фракцію з бітом `1<<31`, і той самий біт є в її ворогах (op `0x29`). `isFriend` тепер дивиться й на це, а гравець зі стороною вважається в режимі PK (`IsScenePVPEnable`).

Оновлювати разом `gogs`, `skillhost`, `growthhost` і `samnet`, на своєму сервері та на cross. У samnet виправлено втрату речей при обриві зв'язку на cross: `net_v2/docs/GAME_MANAGERS.md`.

Тести: `TestChaosRules`, `TestChaosConfig`, `TestChaosZones` (15 хвилин скрипту зон), `TestChaosZoneHurts` (справжній skillhost), `TestChaosCross` (два сервери, два бої: до смерті та з обривом зв'язку, нагороди, повернення).

### Велика битва перевтілень (2026-12-24, `birth.go`)

Платформа типу 5 (у клієнті `TRANSFORM_INSTANCE`): `DYNAMIC_INSTANCE_CONFIG` типу 13 з `EACH_BIRTH_CONFIG`, шаблон 13807, карта 239, рівень від 25, вхід безкоштовний. Кожен проти кожного, до 10 гравців. Заявка з вікна події, щодня 19:00–19:59 за часом сервера, не в команді. Перенесено `EachBirthManager`, `EachBirthWorldImpl`, `EachBirthPlayerImpl`. Це той самий бій, що на полі бою (`battleField` з полем `birth`), з іншими правилами.

**Скільки гравців потрібно.** `each_birth_member_count` у `[TeamPlatform]` файлу `cross/net/ctrl/gamesys.conf`, зараз 10 (більше за `max_team_members` шаблону не береться). Щоб перевірити удвох, постав 2 і перезапусти samnet cross-сервера.

**Хід бою**:
- підготовка 5 с, `each_birth_inst_start`, відлік 5 с, бій 300 с. Печатки немає ні до початку, ні після кінця. Маркери роздають випадково;
- убивство гравця — одне очко, `each_birth_inst_kill_info` усім. Хто загинув, воскресає безкоштовно через 7 с на своєму маркері або за гроші на місці;
- кнопка виходу діє. Втрачений зв'язок — смерть без убивці, назад не заходять;
- у кінці `each_birth_inst_result`: місця за очками, за рівних — за id ролі. Предмет 2166 (30 за 1 місце, 20 за 2–3, 15 за 4–6, 10 за 7–9, 5 за 10) отримує той, хто ще в бою. Через 10 с усі їдуть додому з повним HP і своїм виглядом;
- порожній бій закривається через 60 с.

**Карта** живе зі скрипту `policy79.lua`:

| Монстр | Вміння | Що робить |
|---|---|---|
| 14108 | 1700 на початку, через 5 с, далі щохвилини | перевтілює всіх: 14104, 14105 або 14106, кожен зі своїми вміннями |
| 14121 (4 шт.) | 1701 кожні 23 с | куля: перевтілює того, хто її торкнувся |
| 14283 | 1706 кожні 120 с | хвиля: перетворює на щось інше |
| 14204 (3 шт.) | 1707 кожні 60 с | чотири камені літають колами 1.5–6 м, ранять і відкидають |
| 14528 | 1772 на 1-й і 151-й секунді | убиває всіх у колі 19 м за межами арени |

`daily_limit` 3 із шаблону оригінал для цього бою не рахує, лишено так само: клієнт закриває заявку за станом завдання 2578, яке видає перший вхід. gs шле ще один пакет з номером результату й іншим вмістом тим, хто отримав нагороду; клієнт прочитав би його як таблицю зі сміття, тож його свідомо не шлемо.

**Виправлено в skillhost, діє для всієї гри**:
- **кого зачіпає літаючий об'єкт вміння** (`collide_trigger_type` із `SUBOBJ_CONFIG`): біти «ворог» (1) і «свій» (2) були переплутані. Ворогів мають бити 191 із 194 об'єктів зі зіткненням (снаряди, пастки, кола): 126 із них пролітали крізь ворогів, 62 влучали лише у вибрану ціль, і всі зачіпали своїх. Тепер як `SubObjectImpl::CheckCanTrigger`. Заодно `attack_stage` удару: 2 — політ по прямій, 1 — назад, інакше 0;
- вміння без цілі (`GetSkillSelectType` 4) монстр застосовує там, де стоїть, хоч би яку ціль назвав скрипт (`SkillTask2::Execute`); раніше такі вміння скриптів відхилялися з кодом -3;
- `isFriend`: монстр, якого не можна атакувати (`can_be_attack` 0), нікому не свій; монстр, чия фракція не ворожа гравцям, вважає їх своїми (`TargetIsFriendObject`).

Оновлювати разом `gogs`, `skillhost` і `samnet`, на своєму сервері та на cross; у `cross/net/ctrl/gamesys.conf` новий ключ.

Тести: `TestBirthRules`, `TestBirthConfig`, `TestBirthCross` (два сервери, справжній skillhost, два бої: перевтілення, камені, хвиля, коло смерті, обидва воскресіння, убивство, нагороди, повернення; обрив зв'язку й кнопка виходу).

### Війна гільдій, власник карти, бенкет (2026-12-24, `leaguewar.go`, `leaguefeast.go`)

**Коли й де.** Зону війни вмикає скрипт керівного монстра карти, у суботу 20:05–20:45 за часом сервера, кожну карту на своїй лінії (`ServerID`):

| Карта | Лінія | Середній рівень 100 найкращих | Зона / контролер |
|---|---|---|---|
| j2 | 1 | до 55 | 3291 / 256 |
| j12 | 1 | від 65 | 4337 / 260 |
| j10 | 2 | до 65 | 3370 / 257 |
| j8 | 3 | до 75 | 3372 / 258 |
| j11 | 3 | від 75 | 6216 / 261 |
| j6 | 4 | будь-який | 3373 / 262 |
| j3 | 5 | від 55 | 3678 / 259 |
| j9 чистилище | де є карта 9 | | 4970 / 401, щодругої неділі |

**Хто бере участь.** Гравець 30–200 рівня з гільдією. Коли він у зоні, клієнт пропонує завдання (677, 752, 753, 754, 905, 1172, 1381, 1780), воно дає баф вміння 360. З бафом він «боєць» (стан `0x800000`, `player_enter_spec_state` 2) і рахується в зоні. Поза 20:05–20:45, при зміні гільдії та в кінці війни баф знімається.

**Бій** (skillhost, `pvp.cpp`): бійці різних гільдій — вороги за будь-якого режиму PK, і поза зоною теж. У зоні за вбивство немає значення PK, мітки нападника, дропу, запису у вороги й захисту після смерті. Мирні зони діють.

**Очки**: +1 за вбивство того, хто несе прапор (стан `1<<60`, баф 590 з копалини 7805); решту дають копалини зони (5469 та інші, `ModifyLeagueWarScore`). Вбивство без прапора лише збільшує лічильник убивств.
- 165 — очки своєї гільдії (раз на 2 с, коли змінилися), 163 — перші п'ять гільдій (раз на 5 с), 177 — двадцять найкращих бійців гільдії (C2S 130, оновлюється раз на 20 с);
- завдання 705 дає досвід кожні 30 хв від входу в гру, якщо гравець у цей момент у зоні.

**Кінець**: перша гільдія стає власником карти (спільні дані ctrl, ключ 10000 + карта). Гравцям у зоні — 164 (переможець, досвід, свої очки, KP), у ctrl — `GLeagueFreeWarScore` 2015, він нараховує KP: 6000 / 5000 / 4000 / 2000 за місцями, якщо гільдія набрала 50 очок.

**Власник карти** має +10% досвіду за монстрів і за оцінку підземелля та +0.1 до шансу дропу: у підземеллях цієї карти (`DYNAMIC_INSTANCE_CONFIG.map_tid`) і на островах чистилища 9, 52, 53. Сама карта бонусу не дає, так і в оригіналі. Пари карт: 2–3, 10–12, 8–11, 9–52; власника старшої карти видно й на молодшій. Карта 6 — сама по собі; у gogs і ctrl рядок таблиці був помилковий (6, 6, 9), виправлено.

**Бенкет**: субота й неділя 19:30–20:00. Стіл гільдії (розділ «Світ») вмикає зону типу 4, у неї пускає лише цю гільдію. Кожні 15 с завдання 706 дає досвід. Пожертва (C2S 124) коштує 18 кристалів, спершу прив'язані: рівень бенкету +1 (до 100), кожен рівень понад перший додає 1% досвіду, а власнику карти ще ×1.5; жертводавцю — 95 репутації 60 і 61 та 1750 досвіду. Стан бенкету — 168.

**Зони для клієнта й завдань** (`region.go`). Клієнт вважає зону з контролером вимкненою, доки сервер не скаже інакше, а gogs цього не робив: ні війна, ні бенкет, ні події за розкладом із зонами не могли початися. Тепер при вході на карту йдуть `dyn_region_info` 95 і `scene_info` 243 (власник карти), при перемиканні — `dyn_region_chg_info` 96. Завдання «у зоні» теж бачать справжній стан зони (`World::IsRegionActive`), раніше всі зони були увімкнені; у копіях карт лишилося як було.

**skillhost**: op `0x2A` {i32 карта, u16 n, n × {i32 зона, u8 увімкнена}}; op `0x2B` {i64 роль, u8 зайшов у зону війни, f32 бонус власника, u32 завдання бенкету, f32 його множник}; кадр `0x97` з видами 3 (боєць) і 4 (прапор); кадр `0xA1` {i64 роль, u8 1 очки / 2 вбивство, i64 убитий, i32 очки / чи мав прапор}.

Не зроблено: бонус власника для швидкого проходження підземель (`PlayerWipeoutInstance`). C2S 83 повертає лише карти цієї лінії: клієнт бере список у ctrl (986).

Оновлювати разом `gogs` і `skillhost`; у `samnet` — лише рядок карти 6.

Тести: `TestLeagueTime`, `TestLeagueWarZone` (очки, списки, кінець), `TestLeagueFeast`, `TestLeagueWarSkillhost` (справжній skillhost: завдання, бій двох гільдій, прапор, бонус власника), `TestLeagueEndToEnd` (власник карти в ctrl).

### «Кров»: арена на виживання (2026-12-25, `blood.go`)

Платформа типу 4: `DYNAMIC_INSTANCE_CONFIG` типу 10 з `BLOOD_CONFIG`, шаблон 9681, карта 177, рівень від 60, без предмета й ліміту на день. Троє гравців проходять 8 хвиль, у кожній три захисники з рейтингової арени. **Відкрита у вівторок, четвер і суботу з 5:00 до півночі** за часом сервера (так у шаблоні), в інший час заявка дає відмову 0x186. Перенесено `BloodManager`, `BloodWorldImpl`, `BloodPlayerImpl`, `PlayerBlood`. Це той самий бій, що на полі бою (`battleField` з полем `blood`), з іншими правилами. На відміну від решти групових боїв, його збирає ctrl свого сервера, cross не потрібен.

**Скільки гравців потрібно.** Новий ключ `blood_member_count` у `[TeamPlatform]` файлу `server1/net/ctrl/gamesys.conf`, зараз 3 (більше за шаблон не береться; в оригіналі ключа немає). Щоб перевірити удвох, постав 2, самому — 1, і перезапусти samnet. Заявку подають поодинці або ватажок за всю команду.

**Хід бою**:
- підготовка до 15 с. Кого немає, називає `blood_player_not_login`, і арена закривається;
- перед хвилею 5 с: `blood_start`, з'являються захисники, усі під печаткою (баф 855);
- хвиля триває, доки не загинуть захисники (хвилю пройдено) або гравці (поразка). Воскреснути не можна; хто загинув, оживає в наступній хвилі;
- вибір 25 с або доки всі не готові: `blood_buff_choose` пропонує 5 бафів, купити можна один. Ціна в жетонах, яких бракує — по 20 кристалів за жетон, спершу прив'язані (причина `BUY_BLOOD_BUF`). Чотири бафи з п'яти лишаються до кінця бою, п'ятий діє одну хвилю;
- кінець: `blood_result`, через 10 с усі їдуть додому з повним HP. На всі хвилі й вибори разом — 60 хв.

**Після кожної хвилі** гравець отримує жетони за кількістю живих (1 — 2, 2 — 4, 3 — 6), +10% HP (хто загинув — 10% HP) і нагороду хвилі, раз на день кожну. Нагороду видає оригінальний код у growthhost (виклик `22`), пройдені хвилі зберігає `RoleDetail.BloodData`, клієнт бачить їх у `blood_pass_data` 301.

**Захисники.** ctrl щодня о 5:00 (і після запуску) бере 45 випадкових місць із перших 100 рейтингової арени, бій використовує перші 24. Захисник-гравець має вигляд і вміння того гравця (як у рейтинговій арені), робот — свого монстра. Але HP, атака й захист — від одного з трьох учасників (за порядком id ролей), помножені на відсотки хвилі: від 70% HP і 50% атаки в першій до 300% і 280% у восьмій. Для цього в `ADD_NPC` skillhost є необов'язковий хвіст {i32 HP, i32 атака макс, i32 атака мін, i32 захист}. Нападають вони, коли гравець підійде на 20 м, усіма керує скрипт `policy61.lua`.

**Втрачений зв'язок.** Після нового входу гравець повертається в бій (у шаблоні це дозволено). Хто перед тим загинув, стоїть під печаткою до кінця хвилі й живим не рахується.

**Свідомі відмінності**: ціна бафа береться з конфігу, а не з пакета клієнта; у `blood_result` — справді пройдені хвилі.

**Виправлено** заодно:
- **skillhost падав, коли на рейтинговій арені суперником був гравець професії 1** (перевірено на рівні 60; інші професії — якщо у вміннях є набір гілки): вміння вантажилися в монстра без професії, і `SkillInterface::LearnPack` зупиняв процес, а бій на всій лінії починався наново. Тепер як в оригіналі: вміння вантажаться як гравцеві;
- ctrl: відповідь на заявку «крові» отримував лише ватажок, відповіді іншим членам команди відкидав gate;
- ctrl: повернення після втрати зв'язку діє і для підземель, у які група потрапила через пошук.

Оновлювати разом `gogs`, `skillhost`, `growthhost` і `samnet` свого сервера.

Тести: `TestBloodConfig`, `TestBloodDefenders`, `TestBloodArena` (справжні skillhost і growthhost, три бої: перемога, поразка з утратою зв'язку, неявка), `TestBloodAlone` (один гравець, рейтингу ще немає), у net_v2 `TestBloodQueueLocal`, `TestBloodSmallTeam`, `TestBloodRefresh`, `TestGetInfoForBlood`.

### Супутники й монстри, викликані завданнями (2026-12-25, `questunit.go`)

Завдання може викликати монстрів із `SUMMON_MONSTER_NPC_PACK_CONFIG`, коли його взяли, здали чи провалили (`TaskInterface::SummonUnit`, операція 15). У `tasks.bytes` таких завдань 21:

| Завдання | Що з'являється |
|---|---|
| 272, 2177, 2178 | супутник, що йде за гравцем |
| 888–892, 1202, 1755 | бос для команди |
| 527, 528, 533, 534, 1140–1142, 2341 | монстри навколо гравця |
| 1649–1651 | бос гільдії |

Класичного супроводу («доведи NPC до місця», ціль 6) у даних немає в жодному завданні, тому його й не перенесено. Так само немає цілі «викликаний монстр живий» (21).

**Як це працює.** Місце — задана точка на заданій карті (якщо гравець на іншій, нічого не з'являється) або поруч із гравцем. Завдання з `ClearSummonedUnitsOnEnd` прибирає своїх, коли закінчується. `level_mode` 1 і 2 дає монстру рівень гравця, `exist_time` — час життя, `unsummon_on_logout` прибирає його, коли гравець пішов з карти.

**Супутник** (`follow_on_summon`) рушає за гравцем з 5 м, стає за 2,5 м, далі 30 м переноситься до нього. Коли гравець загинув, супутник лишається на місці. Без `link_pk_mode_to_master` монстри б'ють його, лише якщо їхня фракція йому ворожа.

**Хто може бити** (`exclusive_mode`, `NPCImpl::IsShareOwner`): 0 — усі, 1 — команда, у якій гравець був під час виклику, 2 — лише він, 3 — його гільдія. Решта бачить монстра з ім'ям господаря, але не може ні вдарити його, ні отримати від нього. Перевіряють і gogs (агро, цілі), і skillhost (удари й площинні вміння).

**Завдання «вбити гравця»** (19 завдань): убивця отримує `OnTaskKillPlayer` за кожну зону подій, у якій стоїть, убитий — `OnTaskPlayerKilled`. Для цього `region.go` тепер читає всі зони подій (раніше — лише ті, що щось роблять на сервері). Завдання 1266 чекає на зону 132, якої немає на жодній карті: його не можна виконати і в оригіналі.

**Нагороди завдань, виправлено**:
- **самоцвіти й спорядження їздових тварин не видавались** — ні за завдання, ні поштою, ні з монстрів (у лозі skillhost `item … not generated`). У gs ці предмети не мають `ItemBody`, а skillhost вважав такий предмет порожнім;
- очки й гроші гільдії за завдання (45 завдань) тепер ідуть у ctrl (`GLeagueModifyReputation`), він їх додає і зберігає.

**skillhost**: дії завдань 20 (виклик: `u32 пакет, u8 задане місце, i32 карта, 3 × f32, f32 радіус, i64 номер`), 21 (прибрати: `u16 n, n × i64`), 22 (репутація гільдії: `i32 id, i32 приріст`); у `ADD_NPC` біт 3 прапорів — господар і правило: `i64 роль, u8 правило, i64 команда, i64 гільдія`.

Завдання 2177 і 2178 пройти не можна й в оригіналі: їхня зона 8515 на карті 186 відкривається подією, яку в `policy63.lua` закоментовано (`ActiveSpawner(725..728)`).

Оновлювати разом `gogs` і `skillhost`; `growthhost` і `samnet` ті самі.

Тести: `TestQuestMonsters` (правила виклику й спільності), `TestQuestUnitsSkillhost` (справжні завдання 272, 2177, 689 → 1202: супутник, бос для команди, самоцвіти, очки гільдії), `TestQuestKillPlayer` (завдання 1714).

### Битва таборів (2026-12-25, `camp.go`)

Карта 186, `CAMP_BATTLE_CONFIG` 8970, шаблон 10604. Два табори, у кожного вежі, генерал і хвилі солдатів. **Відкрита щодня з 12:00 до 23:59** за часом сервера, вхід лише через cross: битва йде на лінії gogs центрального сервера.

**Як перевірити.** Ватажок гільдії (рівень від 50) у вікні таборів вибирає табір, вся гільдія стає його. Далі будь-хто з гільдії натискає вхід. Гравці до 69 рівня і від 70 потрапляють у різні битви. Зайти можна й самому.

**Шлях.** `enter_camp` → `CommonCommand` 20 → ctrl → cross. Там ctrl бере відкриту битву або просить у лінії нову (`InstanceCreate`, From 4, платформа 10), гравець приходить із типом входу 28. Виходити й заходити можна скільки завгодно. Після втрати зв'язку гравець повертається в битву.

**Раунд** веде скрипт `policy63.lua` (монстр 10596) через контролер 724, зона битви — 8381:
- 60 с підготовки, потім 40 хв бою. Щойно почнеться бій, стіни зникають, і кожні 50 с виходять солдати обох сторін;
- убитий гравець — 5 очок табору вбивці, зруйнована вежа — 150 очок суперникові;
- перемога: 3600 очок, загибель ворожого генерала або більше очок наприкінці;
- за 15 хв до кінця ctrl перестає пускати нових, після раунду відправляє всіх додому, за кілька секунд починається наступний;
- битва закривається о 00:59.

**Сторони.** До фракції гравця додається біт табору (`1<<24`, `1<<25`), тому вороги — усі з іншого табору, без PK-режиму, позначок і втрати речей. Загиблий оживає на місці свого табору, воскресіння за кристали немає. Вежа повертається на того, хто вдарив гравця її табору поруч із нею.

**Охорона** (`is_guard`, `GuardAgent`). Монстр із цією ознакою сам нападає на монстрів ворожої фракції в полі зору. Так б'ються солдати й вежі. Ознака діє на всіх картах: наприклад, у підземеллях 101, 242 і 252 монстри тепер б'ються між собою, як в оригіналі.

**Завдання.** 33 завдання дають табору очки чи ресурси (`DeliverBattleFieldTaskScore`, дія 23 → `GAddCampRes`). Завдання на вбивство в битві (2224, 2225, 2238, 2239) рахують і вбивцю, і тих, хто допоміг. Ресурси таборів (`AllCampScoreSync`) роблять вежі й солдатів сильнішими, як в оригіналі (skillhost, операція `0x2C`: `2 × {i32 дерево, руда, плоди}`).

**Нагороди.** Очки табору — репутація 51. За 2000, 4000, … 10000 очок на тиждень видає `get_camp_reward`, видає їх оригінальний код у growthhost. Щотижневе скидання приходить від ctrl (`ClearCampRewardState`).

**Пакети клієнта**: 271 — час підготовки й кінця, 273 — очки (раз на 2 с, з переможцем — вікно результату), 272 — вежі й опорні пункти для карти, 283 — табір гравця.

**Свідомі відмінності**: гравці одного табору не можуть бити один одного в жодному PK-режимі; переможця за часом називаємо завжди (gs — через раз).

**Виправлено** заодно: gogs падав, якщо скрипт прибирав із карти монстра, з яким саме бився інший монстр.

Випадкових подій битви й порталів немає, бо в оригінальному скрипті їх закоментовано.

Оновлювати разом `gogs` і `skillhost`, на своєму сервері й на cross; `growthhost` і `samnet` ті самі.

Тести: `TestCampWar` (раунд на справжній карті: сторони, очки, вежа, генерал, наступний раунд, закриття), `TestCampSoldiers` (хвилі й бої солдатів), `TestCampRewards` (табір гравця, очки за завдання, нагороди тижня), `TestCampCross` (два сервери: вхід, вихід, повернення додому після раунду).

### Пари: заручини, весілля, обійми, спільна їзда (2026-12-25, `couple.go`, `cruise.go`, `bind.go`)

Усі числа — `COUPLE_CONFIG` 8157. Стан пари тримають ctrl і база, на лінію він приходить у `MarryInfoNotify`.

**Шлях пари.**
1. Заручини: різні статі, обоє від 30 рівня, предмет 2174 у того, хто пропонує.
2. Вибір весілля: 2600 кристалів (прив'язані, потім звичайні) або 5200 (лише звичайні); доплата з першого до другого — 4200.
3. Запрошення: друзям, гільдії чи всім листом. Перше запрошення кожного з двох безкоштовне, далі 100 кристалів.
4. Весілля на карті 4: завдання 1842, обоє в весільному одязі 8170 (предмет 2180), стоять поруч (до 2,2 м), на карті не йде інше весілля.
5. Хода 4 хвилини: клієнт сам веде авто за маршрутом 6569, лінія щосекунди рухає обох тим самим шляхом. Хто вийшов і повернувся, сідає назад. Дані сцени 11–13 карти вмикають скриньки й феєрверки для гостей (`policy157.lua`, пів години).
6. Розлучення: за згодою обох одразу, самому — через 72 години. Те саме для заручин.

**Близькість** починається з 1 або 601 (залежно від весілля), додають її завдання (дія 24 → `DeliverIntimacy`). Рівні від 1, 601, 2001, 4001, 8001 дають вміння 1260 (op `0x2D` {i64 роль, u16 вміння, i32 рівень}) і скорочують очікування переходу до пари: 30, 20, 10, 5, 2 хв. Титул 84 дає й забирає `runCall` 23 у `growthhost`.

**Перехід до пари** (`goto_couple`) працює на звичайних картах, також на іншу лінію.

**Обійми** (`player_bind_*`, 64–66): чоловік несе жінку, інакше — той, хто запросив. **Спільна їзда** (`bind_ride_*`, 148–153): від 28 рівня, запрошує власник або проситься гість. У даних такі верхові тварини дві: 9208 (5 місць) і 9652 (2 місця). Кого везуть, той рухається разом із власником. Удар, смерть, політ, хода, вихід або велика відстань завершують обидва.

**Парні завдання** з обіймами: 1784/1785 і повторні 1786/1787 у танцювальній залі на карті 10 (зона 6303), від 28 рівня — на карті 4. Обоє в обіймах торкаються трьох кульок; удар лампи розриває обійми й провалює завдання. Нагорода — по 350 близькості.

**ctrl і база** (`net_v2`): ціни й строки тепер з `COUPLE_CONFIG`, а не порожні; те саме або дешевше весілля вдруге не продається; гості отримують листи; рівень і професія в даних пари оновлюються.

**Монстри** (знайдено на парних завданнях, діє на всіх картах):
- пастки й інші монстри без звичайного удару тепер вступають у бій, і їхні скрипти працюють. Раніше вони мовчали, зокрема в підземеллях;
- вміння, які скрипт викликає одне за одним, ідуть чергою (до трьох), а не витісняють одне одного;
- області з кількома місцями появи (`NPCArea.Attach`: 4055 на карті 4, 6306 на карті 10) вибирають місце випадково.

**Свідома відмінність**: після розлучення титул зникає. У gs `TakeAwayTitle` лишає його через помилку.

Оновлювати разом усі чотири: `gogs`, `skillhost`, `growthhost` і `samnet`.

Тести: `TestCoupleLive` (від заручин до розлучення з ctrl і базою), `TestHugQuest` (парне завдання до нагороди), `TestHug`, `TestSharedMount`, `TestWeddingParade`, `TestCoupleConfig`, `TestCooldownData`, `TestNPCPolicyQueue`, у `net_v2` — `TestCouple*`.

### Дім: купівля, меблі, гості (2026-12-25, `home.go`, `home_world.go`)

Будинки тримає ctrl (`net_v2`, `home_*.go`), меблі, покоївок і подарунки — база. Лінія передає туди команди гравця, показує відповіді й тримає сам дім як копію карти.

**Де.** Вулиці з будинками — карти 55–60, лише на лінії 1 (`home_worlds` в `ext1.conf`). Спочатку відкрита тільки 55, наступну відкриває ctrl, коли вільних будинків лишається мало. На закриту карту не пускає ні телепорт, ні перехід (помилка 0x106). Дім відкривається на лінії власника, якщо вона приймає доми (`home_count` в `ext*.conf`), інакше на лінії гостя, інакше на найменшій, що приймає.

**Купівля** з 30 рівня:
- звичайний дім — 300 монет дому (предмет 2523);
- 20 будинків кожної карти з власними табличками — через аукціон, ставка в монетах дому, потрібен відповідний стиль. Ставку можна зняти, перебиту повертає лист;
- інший стиль дому — доплата різниці в ціні. Відкрита копія лишається старою, новий стиль буде з наступним входом.

**У домі** (екземпляри 9608, 9747–9749 за стилем, вхід типом 25):
- меблі: купівля за монети, кристали чи матеріали (`FURNITURE_CONFIG`), розставлення, поліпшення. Поліпшення робить зі старої речі річ нового стилю (наприклад, 10262 → 10494);
- редагування: власник має бути сам. «Попросити гостей вийти» дає їм 10 с. Поки він редагує, ніхто не зайде;
- сидіння: до трьох місць на меблях. Відпочинок раз на день додає бадьорість, від 10 до 70 за рівнем комфорту (`HOME_LIVABLE_LEVEL_CONFIG`);
- покоївка: активна виконує тижневе завдання за власника (`wipeout_week_task`, 10–15 монет дому). Скільки разів на тиждень, залежить від комфорту: від 200 — раз, від 300 — двічі;
- подарунки: гості збирають у домі до 5 на день, власник потім забирає свою частину;
- утримання: щотижня списується з внесених власником монет. Якщо їх не вистачило, дім «заморожено» і всіх із нього виводить; через 28 днів без оплати будинок знову вільний.

**Закриття.** Коли вийшов останній, дім чекає 60 с, далі вирішує ctrl. Якщо гравець вийшов із гри в домі, повернеться на вулицю або карту, звідки прийшов. З дому, як і з підземелля, не можна йти в інші підземелля, черги й телепортуватися за кристали; завдання й звичайні переходи працюють.

**skillhost**: `0x14` (здобич з руди) отримав хвіст `u8 m, m × {i32 предмет, i32 кількість}` — пакунок до здобичі; дія завдань 25 {u32 завдання, u8 є} і подія 25 — завдання через покоївку. **growthhost**: `runCall` 24 — бадьорість від меблів, 25 — подарунки власника, 26 — лічильник зібраного за день; рівень комфорту (`CalcLivableLv`) рахується з даних.

**ctrl і база** (`net_v2`): стан дому тепер приходить із роллю при вході (комфорт, покоївка, заморожено); нове ім'я гравця потрапляє на табличку й у відкритий дім; оголошення про нову карту йде в чат один раз.

**Свідомі відмінності**: дім, який відкрили для гостя, що так і не прийшов, закривається за хвилину; копія старого стилю закривається, щойно з неї вийшов останній. У gs обидві лишалися.

Оновлювати разом усі чотири: `gogs`, `skillhost`, `growthhost` і `samnet`.

Тести: `TestHomeLive` (від купівлі до завдання через покоївку, з ctrl і базою), `TestHomeOutside`, `TestHomeSeats`, `TestHomeConfig`, у `net_v2` — `TestHome*`.

### Криваві вміння та наповнення кров'ю (2026-12-25, `blood_skill.go`)

У кожної професії п'ять пасивних кривавих вмінь, і в кожного дві руни (`CHARACTER_PROF_CONFIG.blood_skill`; у воїна 919 з рунами 937 і 980). Перше вивчення коштує предмет 2103, наступні рівні — 2102.

**Криваві руни.** З двох рун діє одна. Вивчена друга стає на місце першої, а перша зберігається разом зі своїм рівнем. `switch_blood_skill` (132) міняє їх місцями. Збережене — `RoleDetail.BloodSkills`, клієнтові йде пакет 262. Раніше gogs відмовляв у вивченні кривавих рун (0x38).

**Перше вивчення будь-якого вміння** (`learn_skill` з op 1) тепер виконує growthhost оригінальним `PlayerImpl::PlayerLearnSkill`. Тому й звичайна руна активного вміння вмикається одразу після вивчення (`PlayerActivateRune`, пакет `activate_rune_skill_re`). Наступні рівні (op 0) і вивчення пакетом лишилися у skillhost.

**Наповнення кров'ю** (`blood_perfusion_op` 191, від `BLOOD_PERFUSION_CONFIG`) додає до шкоди п'яти активних вмінь разом із їхніми рунами: звичайний удар, область, контроль, захист, ультимативне; до 7500 кожному. Сам бонус зберігався й рахувався в бойовій силі, але в бою не діяв: `ObjectInterface::GetSkillPlus` у skillhost був заглушкою. Тепер skillhost отримує п'ять чисел у кінці властивостей (`growTail`: після гільдії `5 × i32`).

Вміння, якому дістанеться наступне наповнення, змінюється раз на 8 годин. Клієнт після цього часу питає сервер, доки не отримає нове, тому з цією командою йде й серцебиття growthhost.

Оновлювати разом `gogs` і `skillhost`; `growthhost` і `samnet` ті самі.

Тест: `TestBloodSkill` (вивчення, заміна й перемикання рун, руна активного вміння, удар із наповненням і без нього, зміна вміння за часом).

### Титули за рейтинги, рівень сервера, бонуси досвіду (2026-12-26, `top_title.go`)

**Таблиці.** ctrl щогодини робить знімок рейтингів (щопонеділка о 5:00 ще й тижневих квітів) і каже про це лініям протоколом 868. Лінія бере таблиці через RPC 867 — після реєстрації та після кожного 868, а якщо ctrl ще не готовий, питає знову через 40 с. Лінії cross цього не роблять.

**Титули.** Хто що отримує, вирішують скрипти `config/title_def.lua` і `config/top_table.lua`. gogs виконує їх сам, без програми `config/toplist`; результат звірено з нею. Зміна скрипта діє з наступної години, перезапуск не потрібен. Далі працює код гравця gs у growthhost (`PlayerTitle::OnHeartbeat`): він порівнює нові титули зі збереженими, дає й забирає їх разом із пакетами 134/135, характеристиками та бойовою силою, знімає показаний титул, якщо місце втрачено. Кому щось змінилося, той отримує це одразу. Поки таблиць немає (або скрипт із помилкою), усі лишаються зі збереженими титулами.

| Рейтинг | Місце 1 / 2–3 / 4–10 |
|---|---|
| Рівень (2001) | 19 / 20 / 21 |
| Бойова сила (2002) | 1 / 2 / 3 |
| Спорядження (2003), вміння (2004), маунти (2005), крила (2006), супутники (2007) | 4–6, 7–9, 10–12, 13–15, 16–18 |
| Вбивства за годину (2012) | 37 / 38 / 39 |
| Квіти тижня (6013) | 70 / 71 / 72 |
| Досягнення (2014), репутація (2015), дім (2017) | 76–78, 81–83, 85–87 |

Ще є титули за рівень у своїй професії та за вежу; повний список — у `title_def.lua`.

**Вигляд чату за перше місце** (`PlayerChatSkin::OnTopList`): 12802 — бойова сила, 12803 — квіти тижня, 12804 — досягнення, 12805 — репутація, 12806 — дім. Місце втрачено — вигляд зникає.

**Рівень сервера** (`Game::UpdateServerProgress`, `SERVER_PROGRESS_CONFIG`). Середній рівень перших гравців сервера відкриває наступний рівень: 1 — 50 гравців із середнім 50, далі 60, 70, 75, 80, 85, 90, 95. Кого бракує, рахується нулем. Рівень не падає: ctrl зберігає його для всіх ліній (спільні дані, ключ 10200). Гравці з певним діапазоном рівнів отримують більше досвіду:

| Рівень сервера | 1 | 2 | 3 | 4 | 5 | 6 | 7 | 8 |
|---|---|---|---|---|---|---|---|---|
| Рівні гравців | 30–39 | 30–49 | 30–59 | 30–69 | 30–74 | 30–79 | 30–84 | 30–89 |
| Досвід | ×1,2 | ×1,5 | ×2 | ×2,5 | ×2,5 | ×3 | ×3 | ×3,5 |

Бонус діє на весь досвід, крім причин 0x16 і 0x1a. Клієнт дізнається рівень і множник у `self_info`, а про новий рівень — із `server_stage_chg` (274). Від рівня сервера залежить і таблиця монстрів лабіринту оракула (у даних вони однакові).

**Бафи на досвід** (`EnhanceExpIncRatio`, наприклад баф 924, +50 %) тепер теж діють; раніше це була заглушка.

**Скрипти монстрів**: `GetLevelTop` бере рейтинг сервера, а не гравців лінії. Від нього залежать світові боси. **Свідома відмінність**: якщо гравців у рейтингу менше, ніж просить скрипт, середнє рахується за тими, хто є. У gs відсутні рахуються нулем, і на малому сервері боси не з'явилися б.

**growthhost**: прапорець запиту 256 — блок `i64 час титулів, u8 рівень сервера, u8 нові таблиці, u16 n, n × i32 титули, u16 n, n × i32 збережені, u16 n, n × {i32 таблиця, i32 місце}` після прапорців. **skillhost**: хвіст характеристик (`growTail`) закінчується на `u8 від, u8 до, f32 бонус`; у 0x1B додатковий байт 1 означає, що бонус уже враховано.

Оновлювати разом усі чотири: `gogs`, `skillhost`, `growthhost` і `samnet`. Зі старим `samnet` титули теж працюють, але рейтинги оновлюються раз на добу.

Тести: `TestTopScripts` (той самий результат, що в `toplist`), `TestServerStage`, `TestTopTitles`, `TestStageExp`, `TestTopsLive` (з ctrl і базою).

## Повернення в місто, автономний бот, лікування друга, Лабіринт хаосу (2026-12-27)

Чотири команди клієнта, на які gogs досі не відповідав.

**Повернення в місто** (`gohome`, 4; `gohome.go`). Раз на 30 хвилин (cooldown 15, зберігається з роллю): на перше місце світу 4, зі світу 7 — на місце новачків, у підземеллі — на місце відродження. З арен, битв і дому відмова 0x4e. **Відмінність**: відмова не забирає cooldown.

**Лікування друга** (`cure_friend_player`; `cure.go`). Стан «при смерті» (`SetDying`, режим 0x100000000) дають вміння монстрів. Інший гравець стоїть поруч (до 2 м) одну секунду — і стан знято; сам баф сповільнення діє до свого кінця, як і в оригіналі. Помилка 0x3a — лікувати нікого.

**Автономний бот** (`offline_robot`, 91; `robot.go`), у грі «опіка». Персонаж б'ється сам, поки гравця немає.

- Хвилини опіки — репутація 55, їх дають щоденні завдання. Щохвилини −1; на нулі `CommonCommand 6 {роль, 1}`, і `ctrl` виводить роль з гри. Без хвилин — `offline_robot_re` 0x9d, у підземеллі — помилка 0x4f3.
- Щосекунди: найближчий монстр у полі зору; кнопки вмінь, які гравець увімкнув, від вміння супутника до звичайної атаки; повторне натискання за 5 с бере наступне вміння кнопки. Ціль далеко — іде до неї, не дістався — повертається.
- Далі 35 м від свого місця — повертається; якщо не дійшов за 30 с, його туди переносить. Після смерті (з дозволу гравця) безплатно відроджується і йде назад.
- Втома 2000 і VIP вище 5 (з дозволу) — очищення втоми.
- **Відмінності**: на гравців не нападає; дорогою назад не безсмертний; монстра, до якого не дістався, хвилину не чіпає.

**Лабіринт хаосу** (`chaosmaze_enter` 216, `chaosmaze_leave` 220; `chaosmaze.go`). П'ять поверхів — карти 21–25 (`CHAOSMAZE_CONFIG` 14109), від 70 рівня, без групи.

- Поверхи поділено між лініями: `chaos_maze` в `ext*.conf` (лінія 1 — 22 і 23, лінія 2 — 24, лінія 3 — 21 і 25). Поверх 21 — вхід. На 21 і 22 PvP немає, на 23–25 б'ються всі.
- Відкриває й закриває його монстр 14446 (`policy84.lua`, дані сцени 101): вівторок, четвер, неділя, 21:00–22:00 за часом сервера. О 20:50 оголошення. Після 22:00 є п'ять секунд, потім усіх повертає туди, звідки прийшли.
- Портали (копалина 13851, `is_chaosmaze_trans`) ведуть на випадковий поверх за вагами: з 21 на 22 — 80 %, далі вгору — 60 %. Після смерті гравець встає на поверх або два нижче. Поверх іншої лінії — через `ctrl`.
- Вийти іншим шляхом (телепорт, «в місто») не можна: помилка 0x4f2. В групі — 0x4f1, з підземелля — 0x4f0, закрито — 0x4ef.
- **Відмінності**: роль завжди зберігається з місцем поза лабіринтом, тож після обриву зв'язку гравець опиняється там, звідки зайшов. Рівень перевіряє і сервер.
- `scene_var_update` тепер іде і в звичайних світах зі `scenevar.conf`, як в оригіналі.

**skillhost**: 0x2F `{i64 роль, u32 маска}` — зняти стани бафа (лікування); 0x30 `{i64 роль, i64 ціль, u8 переслідує, n × u16 вміння}` → 0xA2 `{i64, i64, u8 яке з них / 0xff жодне / 0xfe зайнятий, f32 потрібна відстань}`; 0x31 `{i64 роль, 3 × f32 куди}` → 0xA3 `{i64, u8 n, n × 3 f32 повороти шляху}` (n = 0 — шляху немає).

Оновлювати разом `gogs`, `skillhost` і `growthhost`; `samnet` той самий.

Тести: `TestGoHome`, `TestCureSkillhost`, `TestRobotSkillhost`, `TestChaosMaze`.

## Виправлення після перевірки в грі (2026-12-27)

**Карта скарбів.** Квест 386 вибирає наступну точку серед тих, що відповідають рангу героя (`GetAdventureLevel`, репутація 62). skillhost повертав 0, вибирати не було з чого, і всі етапи йшли на першій точці. Тепер кожен етап має свою точку.

**Мертвий після колізею** (`instRaise`, instance.go). Клієнт несе свого героя через вихід із копії, і підводить його лише `player_revival`. Тепер мертвого гравця оживлює сервер до виходу.

**Стіни й ворота** (`walls.go`, `net_v2/internal/gamedata/dynobj.go`). `dynobjgen.bytes` карти: огорожа зони очікування в Лагері, бар'єри війни гільдій, двері підземель. Вони стоять, доки ввімкнений їхній контролер, а скрипти ставлять і прибирають їх через `ActiveSpawner`. Гравця зупиняє сам клієнт. **Відмінність**: на сервері зіткнення з ними немає, тож монстри й вміння-ривки проходять крізь них.

**Активний дух-помічник і поточна зброя душі** (appear.go). Клієнт знімає духа при кожному вході у світ, якщо в стані об'єкта його немає. Тепер стан є одразу, зокрема на крос-сервері.

**Візок** (`cart.go`). Те, що їде за гравцем у «Разведке Чистилища» (бафи 377, 380, 381), поранений воїн, візок із подарунками: стан 0x4000 і `player_enter_spec_state` / `player_leave_spec_state` виду 3. skillhost: 0xA4 `{i64 роль, u8 вид, i32 значення}` — 1 візок (менше 0 — немає), 2 злізти з маунта через бій.

**Маунт у бою.** Удар або отримана шкода знімає з маунта, і це бачать усі навколо, а не лише сам гравець.

**Чати** (`chat.go`, ctrl `mail_chat.go`, gate). Gate віддає лінії все, що пише гравець; лінія досі цього не читала. Лінія перевіряє й роздає:

| Канал | Хто отримує | Умови |
|---|---|---|
| 1 світ | усі | від 20 рівня, раз на 45 − рівень с, не менше 5 |
| 2 група, 4 гільдія, 6 | через `ctrl` | |
| 3 свої в битві, 9 війна хаосу | ті, хто на карті | |
| 8 поруч | гравці навколо | |
| 10 усі сервери | усі сервери кросу | кристали, `cross_chat_cost_cash` |
| приватне | один гравець | |

Показаний у чаті предмет лінія підставляє сама. Ім'я для світового чату дописує `ctrl` (`WorldChat`).

**Підбір** (`ClearPlayerAllInstanceEnroll`, ctrl `clearEnroll`). Коли гравець іде на крос-сервер або входить у копію, решта його реєстрацій знімається.

**Листи за босів** (mail.go). Параметр листа — `"шкода,місце"`; досі йшло лише місце.

**Сфера випадкової телепортації** (mine.go, npc.go). `BoxPosGen` додає висоту зі спавнера і тоді, коли зона є точкою; у gogs це робилося лише для зон із розміром. Сфера 5115 тепер на 1 м вище.

**Гадання.** Повідомлення про рідкісний виграш (`DoLuckyDrawBroadCast`, «роль» 3, канал 7) не виходило з growthhost: `GMSV::BroadChatMsg` був заглушений. Тепер воно йде до `ctrl` і всіх клієнтів. Так само йде повідомлення про посилення спорядження супутника. growthhost: прапорець запиту 1024 — `u8 довжина, ім'я в UTF-16` після власників карт.

**«Крепкие узы».** Мітку за лілію дає вміння 827 лілії, яка щойно з'явилася; воно діє на тих, хто стоїть поруч. Причину (skillhost не знав, де стоїть гравець) уже виправлено в `63cd19a`.

**«Спасіння звірів».** Лічильник — це квест дня 1871. Сервер рахує його і на лінії, і на кросі, але без `save_tasks` на кросі він губився. Тому ключ тепер увімкнено за замовчуванням.

**Війна гільдій.** Хто вийшов із зони до кінця війни, бачив у підсумку 0 своїх очок: їх прибирало раніше за кінець (`warOpen`).

Оновлювати разом усі чотири: `gogs`, `skillhost`, `growthhost` і `samnet`.

Тести: `TestTreasureMap`, `TestWalls`, `TestSpiritAppears`, `TestChat`, `TestMineHeight`, `TestLuckyDrawNews`, `TestHugFlowers`, `TestPlatformCross`, `TestDamageAward`; у net_v2 `TestFullStackClientGateCtrlDBGS`, `TestHomeThenCross`.

## Табличка садиби, «Виживание в лесу», бафи карти, «Наследие небожителей», висота після телепорту (27 грудня, день)

**Табличка садиби** (ctrl `homeAnnouncementUpdate`). Текст зберігався, але відповідь 1534 мала код навпаки: у ній 1 означає успіх, 0 — помилку (`DBHomeAnnouncementUpdate::DoResponse`). Клієнт писав «не вдалося» і повертав старий текст.

**Багаття у «Виживание в лесу»** (карта 61, mine.go, spawner.go). Зона спавнера в `objgen.bytes` може мати додані зони. Зона з від'ємною кількістю доданих сама нічого не створює, вона лише місце. gs тримає 6 багать у випадкових місцях із 19, і нове з'являється через секунду після зібраного, теж у випадковому місці. gogs вважав кожне місце окремим спавнером: 24 багаття одразу на всіх місцях, і кожне поверталося на те саме. Так само було на картах c72, j2, j8, j10 і j17. Тепер діє і межа зони `SetGenLimit` (`MaxNum`): скільки всього вона може створити.

**Бафи карти** (skillhost `buffs_enter_map`). Баф може належати карті (`GetSceneTID`): 893 «згоряння» лісу, 885–887, 898–900 та інші. gs знімає їх, коли гравець входить на іншу карту (`BuffMan::ClearSceneBuff`), а також ті, що закінчуються з виходом (маска 0x80000). У skillhost цього кроку не було, тож баф ішов за гравцем у звичайний світ і далі забирав HP. Збережений баф чужої карти знімається і при вході в гру.

**Хвилі «Наследие небожителей»** (копія 4825, карта 131, `policy139.lua`, minion.go). Скрипт не передає висоти для `CreateMob`, і gs її взагалі не бере: `World::GetValidPos` ставить монстра на землю. gogs брав 0, тобто 4 м під підлогою: клієнт не міг провести монстра до гравця, а удари не влучали. Наступна хвиля йде лише після смерті попередньої, тож усе лишалося на першій точці. Те саме було у `policy14.lua` (карта 151). Якщо задане місце вище за землю більш ніж на 5 м, gogs лишає висоту скрипта: такої підлоги він не знає.

**Застрягання після телепорту** (transport.go, task.go, gohome.go, server.go). Точка телепорту в `InstanceInfoConfig.xml` — пласке коло з однією висотою. gs висоти з файлу не бере: `SwitchPlayerFrom`, `LongJump` і вхід у гру ставлять гравця на підлогу (`World::PlayerGetValidPos`). gogs лишав висоту точки, і на схилі гравець опинявся в землі: на «Мерзлоті» (карта 12) до 0,45 м, на картах 6, 10, 17 менше. Тепер висоту дає `validPos` (skillhost, op 0x24), а при вході в гру — рельєф.

Оновлювати `gogs`, `skillhost` і `samnet`. Тести: `TestTransportOnGround`, `TestHeirloomWaves`, `TestForestFires`, `TestMineLimit`, `TestSceneBuff`; у net_v2 `TestBriefInfoAndVisitorMessage`.

## Лють, невразливість, шкала захисту боса і серія кнопок (QTE), вплив слуг (27 грудня, вечір)

Усе це є в оригінальному gs, а на лінії було заглушками. Бойова частина в `skillhost/fury.cpp`, дані й пакети клієнта в `internal/gogs/fury.go`.

**Лють** (`PlayerImpl::IncRage`, `SPECIAL_ID_CONFIG`: `init_max_rage` 200, `dec_rage` 40). Росте з 60 рівня: гравцеві, що вдарив, +10 × `skill_rage_rate`, тому, кого вдарили, +5 ×, не частіше ніж раз на 0,1 с у кожен бік. Повна шкала в бою вмикає стан люті, він забирає 40 за секунду і закінчується на нулі. У ньому libskill рахує більшу шкоду, лікування не діє, невидимість не вмикається. Поза боєм шкала спадає по 40 за секунду. Клієнт бачить `rage`, `max_rage`, `rage_state` у `self_info_00` і `player_info_00`.

**Невразливість** (`SetOverWhelmingMode`). 28 бафів libskill з ефектом Invincible нічого не робили. Тепер удар по такій цілі не забирає HP, той, хто б'є, бачить напис (`fight_bubble_notify` 8; 2 — промах). Скрипти босів отримують справжнє значення в `GetInvincibleBuffInfo`.

**Шкала захисту боса.** Є в монстрів з `boss_type` ≠ 0 і `bp` > 0 у `MONSTER_CONFIG`. Її зменшує шкода × (1 + `break_addon_ratio`), клієнт бачить `bp` / `maxBp` у `npc_info_00`. Коли шкалу спустошує удар гравця (раз за бій, не далі 99 м):

- бос оглушений на 15 с (баф вмінь 73), усі навколо отримують `boss_break_notify`;
- гравець, що завдав цього удару, отримує серію (`player_qte_notify`): він невразливий, діють лише вміння серії його професії (воїн 53, 54) по цьому босу. Рівень вміння — те, як влучно натиснуто кнопки (`param` у `cast_skill`); gogs не дає більше за найкращий рівень з даних;
- серія закінчується останнім умінням, через 15 с або зі смертю боса.

Серія з рухом по точках (`QTE_CONFIG`) не потрібна: ці таблиці в даних порожні.

**Слуги.** growthhost рахував лише властивості від слуг; те, що діє в самому бою, губилося:

- пасивні вміння слуг з тригерами й аурами (511–515, 525, 526, 535, 536, 539, 540, 558–566, 2209–2213) тепер працюють у skillhost (`servantRuns`). Решта пасивних змінює тільки властивості, їх, як і раніше, дає growthhost;
- прикликаний слуга з усіма чотирма речами спорядження дає вміння `assist_skill_id` (1908–1953): удари гравця з певним шансом кличуть помічника або вішають баф. Шанс і сила — параметри слуги (`Servant::Param` 1–6), growthhost передає їх разом зі списком умінь (пакет 14, op 0x2E);
- `Caster::GetServantSkillLevel` і `GetServantParam` повертають справжні числа. Помічник (`summon_param_servant_id`) запам'ятовує параметри свого слуги на момент виклику, як `CreateMinor`.

Оновлювати разом `gogs`, `skillhost` і `growthhost`. Тести: `TestRage`, `TestBossBreak`, `TestInvulnerable`, `TestServantAssist`, `TestServantGear`.

## Монстри, що не сходять з місця: вогняні стовпи «Пустыни костей» (27 грудня, вечір)

У квесті «Спасти Сайера» (493–496, карта 133) три «Зажигалки» (4903–4905) кожні кілька секунд пускають вогонь і в оригіналі стоять у своїх точках. У gogs вони бігли за гравцем: лінія не читала `id_strategy` з `MONSTER_CONFIG` (@60), і всі монстри поводилися як звичайні.

За `id_strategy` оригінальний gs (`AIPolicy::AddPrimaryTask`) вирішує, що монстр робить у бою сам:

| Значення | Монстрів | Поведінка |
|---|---|---|
| 0 | 3046 | біжить за ціллю і б'є |
| 4, 7, 9 | 197 | б'є того, хто підійшов, сам не бігає, навіть заради вміння політики |
| 6 | 458 | не робить нічого: не бігає, не повертається, не має звичайного удару; діють лише його тригери або скрипт (пастки, стовпи, вежі) |

Те саме для викликаних помічників. Потрібен лише новий `gogs`. Тести: `TestNPCAIStrategy`, `TestFirePillars` (справжній вогонь на карті 133).

## Сила окремих босів: `boss_tune.yaml` (27 грудня)

В оригінальному gs цього немає. Файл `boss_tune.yaml` лежить у папці даних (`gs_data_root`, поруч із `data_base.bytes`) і змінює монстрів на звичайних картах без правки `data_base.bytes` і без оновлення клієнта. Копії підземель він не чіпає. Читається при старті gogs, тож після зміни потрібен перезапуск. Помилкові рядки gogs пропускає, а якщо файл не читається взагалі, не застосовує нічого; про обидва випадки пише в журнал.

- `map`, `id` — карта (0 або без неї: усі) і номер монстра з `MONSTER_CONFIG`; `name` — лише підказка для читача.
- `hp`, `damage`, `defense`, `regen` — значення замість тих, що в `MONSTER_CONFIG`.
- `max_hit` — найбільша частка здоров'я боса (у відсотках), яку забирає один удар або тік бафа. HP у клієнті й libskill — int32, тому самим здоров'ям бій із сильним гравцем не подовжити. Удар понад межу забирає 85–100 % межі. Число на екрані, шкала захисту боса, вампіризм і рейтинг шкоди бачать уже обрізане значення.
- `player_min`, `player_max` — скільки відсотків повного здоров'я гравця забирає удар боса, найменше і найбільше. Тіки бафів мають лише верхню межу. Промахи лишаються промахами.

Скільки триває бій: `100 / (0,925 × max_hit)` влучань. За `max_hit: 0.02` це близько 5400, тобто приблизно 10 хвилин для п'ятьох гравців із 1,8 влучання за секунду.

Нагорода (`reward`, не обов'язкова):

- `who` — `all` (кожен, хто зняв щонайменше `min_damage` відсотків здоров'я боса, без ключа 1), `team` (кожен учасник групи з найбільшою шкодою, що поруч, або гравець без групи), `one` (кожен предмет випадковому з них).
- `own_drop: false` — звичайна здобич монстра (таблиці й гроші з `data_base.bytes`) не падає. Листи за місце у списку шкоди (`DAMAGE_AWARD_CONFIG`) це не змінює.
- `exp` — відсоток досвіду до наступного рівня гравця; `money` — гроші; `items` — до 32 предметів `{id, count, chance, bind}`. Велика кількість ділиться на стоси.
- Предмети падають біля боса й самі йдуть у сумку. Чого гравець не забрав за 30 секунд (повна сумка, інша карта, вийшов із гри), те приходить поштою, також і звичайні предмети. Гроші поштою не приходять.

Код: `internal/gogs/bosstune.go`, у skillhost `capHit`, `hitOnPlayer` (op 0x33) і `bossReward` (op 0x34, `host.cpp`). Оновлювати разом `gogs` і `skillhost`. Тести: `TestBossTuneFile`, `TestBossTuneFight`, `TestBossReward`.

## Анімус на персонажі (27 грудня)

- Кнопка «Надеть» (C2S 242) відповідала «Анимус ещё не активирован», а після входу gogs ще й стирав збережений вибір. `animusActive` чекав від growthhost рівно одну відповідь. Якщо завдання персонажа питають про крила, маунтів, супутників чи «Бодрість» (`growRole.facts`), до кожного запиту додаються і їхні відповіді. Тепер береться перша.
- Якщо growthhost не відповів, збережений Анімус лишається.
- Те саме запитання завдання більше не додається до `facts` удруге.
- Журнал: `role N animus L/P` (вдягнено або знято), `role N animus L/P refused` (відмова).

Тест: `TestGrowAnimus`.

## «Глаз мага»: інстанс, що не закінчувався (28 грудня)

Завдання 2423 створює інстанс 12236 (карта 234) і зараховується, коли його виграно. Бій веде `aiscript/policy73.lua`: птах (12237) тікає після 55 секунд бою, а невидимий контрольний монстр (12706) бачить це й убиває себе вмінням 1523. Його смерть і є перемогою. Клієнт у сюжетних інстансах кнопки виходу не показує, тому без перемоги гравець лишався всередині до кінця 600 секунд.

- **Уміння 1523 не вбивало.** Це два бафи `SubHP` по 90 % здоров'я, а `SubHP` завжди лишає 1 HP від того, що бачить. В оригіналі `ActiveImpl::BeHurt` лише ставить повідомлення 0x26 у чергу, тому обидва бафи бачать повне здоров'я і разом убивають. skillhost знімав здоров'я одразу. Тепер шкода від бафів (`ObjectInterface::BeHurt`) теж іде через чергу і діє після вміння чи тіка, що її завдали. Так само завершуються ще два сюжетні інстанси: 13706 «Начало кошмаров» (завдання 2396) і 13748 «Падший герой» (2419): їхні монстри виходу 13727 і 13749 убивають себе за політикою 241.
- **Птаха вбивали раніше.** Мертвий монстр скрипту вже не виконує, тож сильний гравець, який убив птаха до його втечі, зупиняв інстанс (так само в оригіналі). У `policy73.lua` смерть птаха тепер теж закінчує бій.
- **Чужа карта.** В `InstanceInfoConfig.xml` карти 234 і 268 (сцена J20) мали картинку й межі «Поля боя» (16). Тепер як у карти 20. Мапу малює клієнт, тому той самий файл треба змінити і в клієнті.

Оновлювати `skillhost`, `aiscript/policy73.lua` та `InstanceInfoConfig.xml`; сам `gogs` не змінився. Тести: `TestMageEyeScript`, `TestMageEyeQuest`, `TestNightmareQuests` (справжній skillhost, увесь шлях завдання). `GOGS_INST_QUICK=1` в огляді інстансів — кожен монстр гине з одного удару (після перших 5 секунд, коли скрипти вже почали); завершуються ті самі 262, що й за повільного бою.

## Скриптові API та операції ШІ (`c4d4e43`, 28 грудня)

Додано відсутні методи для скриптів монстрів і босів (`mobscript_api.go`, `mobdance.go`, `leaguemine.go`, `npc.go`, `server.go`) та операції тригерів `20, 32, 39, 47, 48` (`npc_policy.go`):

- `IsPurgatoryWarDay`, `IsCampWarDay` — дні воєн чистилища та табору.
- `ChangeTarget`, `SetPortraitInfo` — зміна цілі під час руху зі скілами та вигляд/ім'я портрета боса.
- Операції тригерів `20, 32, 39, 47, 48`.

Тест: `TestScriptWarDaysChangeTargetPortrait`.

## Надійність крос-сервера та `object_be_hurt` (`22a19ab`..`af12114`, 29–30 грудня)

- **Повернення з кросу (`flag=2`, `net_v2` `22a19ab`, `0d29638`):** синхронізація `LoadExchange` у `CentralHub` та збільшення `DataTimestamp` при поверненні; виправлено невідповідність ідентичності при поверненні `flag=2` і обробку входу з `routeNone`.
- **Захист ролі (`net_v2` `bfb9b4c`):** збереження крос-ролі при `flag=3 DirectToCentralCS` і відхилення порожніх payload кросу.
- **Весільний титул на кросі (`d4654bd`):** `couple.go`, `couple_manager.go`, `account_role.go` — титул за шлюб більше не знімається при кожному вході на центральний сервер.
- **Напрямок `PlatformDeQueueNotify` (`net_v2` `af12114`):** коректно виставляється `Flag` (`1=home->cross`, `2=cross->home`) у `central_platform_register.go`, `platform_camp.go`, `platform_home.go`.
- **Фантомні цифри шкоди біля веж у «Таборі» (`skillhost` `bb0ac1e`):** `object_be_hurt` переведено з `S2C_AROUND` на `S2C_SELF` у `skillhost/host.cpp`, як в оригінальному gs.

Тести: `net_v2/internal/ctrl/cross_test.go`, `couple_redpacket_test.go`, `net_v2/internal/handler/cross_test.go`, `gogs/internal/gogs/couple_test.go`.

## «Свята Гора»: поява боса `10076` (`0354778`, 30 грудня)

В інстансі `9714` (карта `182` / `c82`, `policy56.lua`) бос `10076` не з'являвся з двох причин:

- `attack_player == 0` блокував бій NPC проти NPC у `npc_ai.go` (`addAggro`, `npcAddTail`) та `camp.go` (`guard`), через що Білі Ангели (`10085`) і Архангел (`10115`) не атакували Чорних Ангелів (`10077`) через `ScanEnemy`.
- Скриптові `CastSkill` під час бою (включно з власним TID і чужим TID) минали `ai.task` або відкидалися, втрачаючи повтори при `-1` (зайнятий). Тепер вони йдуть через `o.ai.task` (`mobscript_api.go`, `mobscript.go`, `npc_ai.go`).

Тести: `TestNPCAttackPlayerOffAllowsEnemyNPC`, `TestScriptCastSkillInCombat`, `TestHolyMountainBossSpawn` (проти реального `skillhost` + `libskill.so`, бос `10076` спавниться через ~29 с).

## Боти-помічники в групових підземеллях (`dd63379`, 30 грудня)

У командних підземеллях (`typ == 1`, наприклад `6527` / `c70`) контрольні NPC `9097` і `9454` (`policy44.lua`) викликають тіньових ботів (`policy46.lua`), щоб доповнити групу до 5 учасників. Виправлено три розбіжності з C++ gs:

- **Прапор `robot_replacement` (`instance.go`, `npc.go`, `mobscript_api.go`):** додано читання `DYNAMIC_INSTANCE_CONFIG + 0x290` (`needRobot`), обмеження `members` до `1..5` для `typ == 1` і повернення `needRobot` у `GetTeamInstMemberCount` замість хардкоду `false`.
- **Fallback `TargetNear` / `TargetFar` (`mobscript_api.go`):** якщо всі вороги далі за 40 м (боти сканують на 129 м), тепер повертається `rageList()[0]`, а не `"0"`, як у `ai_trigger::target_aggro_near::Get` / `target_aggro_far::Get`.
- **Без ліміту категорії для `CreateMobs` (`minion.go`, `mobscript_api.go`):** у C++ gs `SummonManager::TestSummonUnit` (`max_count[3] = 3`) діє лише для `CreateMinors`, а `ObjectInterface::CreateMobs` його не викликає. Додано `noLimit` для `scriptMob` і `deathDeeds`, щоб `policy44.lua` спавнив усіх 4 ботів замість видалення 1-го при появі 4-го (для `summon.go` `0x99 CreateMinors` ліміт зберігся).

Тести: `TestTeamInstNeedRobotAndTargetNear`, `TestTeamDungeonRobotHelpers` (проти реального `skillhost` + `libskill.so`: 4 боти створюються, вивчають скіли, пробігають ~26 м, входять у бій і завдають шкоди ворогу).

## Падіння `skillhost` у масовому бою та автоматичний запуск наново (1 січня)

На лінії 1 кросу `skillhost` впав у бою десяти гравців 100 рівня (переповнення стеку в `libskill.so`), і лінія лишилася без бою: 2260 разів `combat.no_skillhost`.

**Причина.** Оригінальний gs не виконує вплив одного персонажа на іншого одразу. `ObjectInterface::Enchant`, `TeamEnchant`, `RegionEnchant` (повідомлення `0x24`), `BeHurt` (`0x26`) і `SendAttackFeedBack` (`0x28`) лише кладуть повідомлення в чергу `MsgQueueList`; те, що надіслано під час його обробки, чекає наступного такту (50 мс). Наш `skillhost` виконував `0x24` і `0x28` на місці. Бафи, які на удар відповідають своїм вмінням (їх у `libskill.so` 255), вкладали удар в удар.

Формули вмінь ні до чого: вони виконуються кодом оригіналу. Але бій це таки псувало: `Skill::InstantRun` спершу надсилає удар (`SendMessage`), а перезарядку ставить потім (`OnUsed`). Вкладений удар бачив вміння ще без перезарядки і запускав його знову. У тесті з двома гравцями один удар давав до 33 ударів поспіль, тепер не більше 4.

**Зроблено:**

- `host.cpp` `post_msg` / `msgs_run`: одна черга для `0x24`, `0x26`, `0x28`. Те, що спричинив запит чи такт, виконується одразу після нього; те, що спричинила обробка повідомлення, чекає наступного такту, як у gs. Вкладених викликів більше немає, скільки б бафів не запускали один одного.
- Запобіжник: не більше 20 000 повідомлень за такт, решта відкидається з рядком `more than 20000 messages in a tick` у лозі.
- `guard.cpp`: `skillhost` тепер складається з двох процесів. Перший (його pid знають скрипти) лише чекає, другий (`sk-worker 127.0.0.1:порт` у `ps`) працює. Якщо другий упав, перший запускає його знову через 1 с (якщо падає поспіль, то через 2, 4 … до 30 с). Скрипти запуску й служби міняти не треба: зупиняти, як і раніше, перший процес, другий іде разом із ним. Якщо `skillhost` не зміг стартувати взагалі (немає файлів, зайнятий порт), він завершується з кодом 1, як раніше. `-single` вимикає це для налагодження.
- У лог падіння пишуться час, сигнал і ланцюжок викликів, тому причину видно і без core-файлу: `signal 11 (Segmentation fault) … the calls:`, потім `the worker died of signal 11 … start 2 in 1 s`.
- `gogs`: після розриву пробує з'єднатися щонайбільше через 2 с (було до 16 с). Гравці на лінії продовжують бій з тими HP, що мали; мертві лишаються мертвими. Бафи, які не зберігаються в ролі, після падіння зникають.

Оновлювати `gogs` і `skillhost` на всіх лініях gogs, разом із кросом. Тести: `TestBuffChain`, `TestSkillhostCrash`.

## Помилка клієнта `GS cmd(75) process exception` під час входу (2 січня)

На `get_all_data` `gogs` надсилає сумки сам, у повній формі (76). Але той самий запит він передає й у `growthhost` (`growAllData`), щоб отримати дані систем прокачки, і звідти до клієнта проходила ще коротка форма тих самих чотирьох сумок, `self_inventory_data` (75). Клієнт її прочитати не може: gs пише розмір сумки двома байтами, а `UEGSS2CSelfInventoryData` читає один. Клієнт завжди просить повну форму, тому з оригінальним gs цього не видно. На вміст сумок помилка не впливала.

Пакет 75 додано до `growDataSkip` (`growth_role.go`). Оновлювати лише `gogs`. Тест: `TestGrowCompensate`.
