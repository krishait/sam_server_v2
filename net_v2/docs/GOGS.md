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
