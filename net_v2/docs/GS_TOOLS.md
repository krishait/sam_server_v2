> [English version](GS_TOOLS.en.md)

# Інструменти для gs: опис команд, журнал, бот

Основа для роботи з C++ gs, який лишається як є за Go gate. Нічого в самому gs
не змінюється: усе працює на рівні gate (LineData між гравцем і gs).

## 1. Опис команд gs — `internal/gsproto/gs_spec.json`

Кожна команда гравець↔gs усередині LineData — це `u16` id команди (little-endian)
і далі поля без вирівнювання, теж little-endian.

| Напрям | Команд у gs | Описано | Звідки |
|---|---|---|---|
| гравець → gs (C2S) | 343 id | 257 | 235 з debug-інфо gs (`C2S::CMD::*`, точні розміри), 22 з коду клієнта |
| gs → гравець (S2C) | 667 id | 371 | з `UnMarshal` класів клієнта `UEGSS2C*` |

Неописані — це id, які клієнт не використовує (ні класу, ні структури). Для них
журнал показує сирі байти (hex).

Звірка C2S «що читає gs» з «що шле клієнт» знайшла 5 розбіжностей (можуть бути
справжні баги клієнта):

- `move_item` (15): gs читає `src`/`dest` як u16, клієнт шле u8 (7 байт замість 9).
- `destroy_item` (23): gs читає `type` як i32, клієнт шле `tid` як u16.
- `equipsoul_decompose` (211): у клієнта `index` i16 + `tid` u32, у gs u16 + i32 (розмір той самий).
- `service_serve` (7) і `task_notify` (55): у клієнта поліморфні підкласи, у gs загальний буфер — це норма.

Go-пакет `internal/gsproto`:

```go
m := gsproto.Decode(gsproto.C2S, data)       // id, назва, поля по порядку, rest/err
b, _ := gsproto.Default().Encode(gsproto.C2S, "cast_skill", map[string]any{"skill_id": 9, "target_id": id})
```

Масиви, рядки (UTF-16), вкладені структури, `if`/`switch` (наприклад `task_var_data`
за `reason`, `npc_info` за бітами `state`) підтримуються. Не підтримується лише тип
`unmarshal_String` (3 команди: `league_rename`, `player_rename`, `receive_flowers`) —
там журнал покаже решту байтів у hex.

### Як оновити опис (після зміни клієнта або gs)

```sh
pip install pyelftools
cd net_v2/tools/gs_spec
python3 gsdwarf.py  /шлях/до/gs  work/gs_dwarf.json
python3 cs_wire.py  work  C:/sam/Sword_And_Magic_Legacy/Assets/Scripts/Assembly-CSharp
python3 gen_gs_spec.py work C:/sam/Sword_And_Magic_Legacy/Assets/Scripts/Assembly-CSharp ../../internal/gsproto/gs_spec.json
cd ../.. && go test ./internal/gsproto/
```

`gen_gs_spec.py` друкує список розбіжностей gs↔клієнт. Тест `TestCountRefsResolve`
перевіряє, що кожен масив має лічильник, прочитаний раніше.

## 2. Журнал команд у gate + сторінка «Команди gs»

Gate записує команди в окрему SQLite (`data/gslog.sqlite`) асинхронно: gate ніколи
не чекає на диск; якщо черга переповнена, записи відкидаються і рахуються
(`dropped` у статистиці). Розбір байтів відбувається при перегляді, тож оновлений
`gs_spec.json` одразу застосовується і до старих записів.

Увімкнути в YAML samnet:

```yaml
gslog:
  enabled: true
  path: data/gslog.sqlite
  keep_days: 7          # старіші записи видаляються щогодини
  skip_c2s: [1]         # за замовчуванням не пишемо player_move (дуже часта); [] = писати все
  s2c: false            # усі команди gs→гравець — дуже багато, вмикати лише ненадовго
  s2c_cmds: []          # окремі S2C id, які писати завжди
  multicast: false
  watch_roles: []       # для цих RoleID пишеться все в обидва боки
```

або прапором `samnet ... -gslog data/gslog.sqlite`.

Що пишеться: кожна команда гравець→gs (час, gate, лінія, RoleID, sid, байти),
також заблоковані gate (`forbid`) з позначкою «заблоковано». Команди gs→гравець —
за налаштуваннями вище.

В адмінці samnet вкладка **«Команди gs»**:

- пошук за RoleID, напрямком, командами (id або назви через кому: `9, cast_skill`),
  текстом у полях, часом; «Старіші» — наступна сторінка;
- «Топ за годину» — які команди найчастіші і скільки персонажів їх слали
  (з RoleID — для одного персонажа: так видно спам/ботів);
- «Записувати все для RoleID» — увімкнути повний запис обох напрямків для
  підозрілого персонажа без перезапуску (діє до перезапуску samnet);
- «Файл для бота» — команди персонажа у форматі для повтору ботом;
- «Розібрати байти вручну» — вставити hex і побачити поля.

API: `/api/gslog`, `/api/gslog/top`, `/api/gslog/watch` (POST), `/api/gslog/export`,
`/api/gslog/raw`, `/api/gsspec`, `/api/gsdecode` (під тим самим паролем адмінки).

## 3. Бот — `cmd/gsbot`

Безголовий клієнт: входить через gate як справжній клієнт (Challenge →
CommonResponse → KeyExchange → RoleList → SelectRole → EnterWorld) і шле команди
gs за назвами з опису. Перевірено тестом проти Go gate з імітацією ctrl і gs
(`internal/gsbot/bot_test.go`). На живому gs ще не запускався.

```sh
gsbot -gate 127.0.0.1:29000 -uid test1 -token ТОКЕН [-role 0] [-line 0] -script bot.txt -show none
```

`-token` — той самий токен, що шле клієнт; якщо ctrlext у режимі enforce, потрібен
справжній підписаний токен сайту (або тестовий сервер з ctrlext у режимі log).

Скрипт:

```
# коментар
wait 2s
move 120.5 15 340.25
send cast_skill {"skill_id": 9, "target_id": 0}
raw 0400
logout
```

Повтор записаної сесії: `gsbot ... -replay replay_123.txt` (файл з адмінки,
рядки `<мс від початку> <hex>`). Отримані команди gs друкуються в stdout як JSON
(`-show all|none|назва,назва`).

Використання: перевірка, що після оновлення gs/даних базові дії працюють
(вхід, рух, скіл, вихід), навантажувальні тести кількома ботами, відтворення бага
за записаною сесією.
