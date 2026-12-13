> [English version](README.md)

# net_v2: єдиний мережевий стек на Go (`samnet`) та інструменти

Заміна на Go для старих C++ сервісів `db`, `query`, `ctrl` і `gate`, зібрана в один бінарник `samnet` разом із допоміжними утилітами для міграції та діагностики.

## Бінарники (`cmd/`)

| Бінарник | Призначення |
|---|---|
| `samnet` | Єдиний сервіс GNET: `db` на SQLite, аукціонний `query`, `ctrl` (з IWEB і опційним `centralcs`), мультіінстансний `gate`, веб-адмінка (`127.0.0.1:31403` типово) та асинхронний журнал команд `gslog` |
| `wdb2sqlite` | Мігрує теку `dbdata` оригінального `UENET::DBIMPL` у базу SQLite для `samnet` і за потреби перевіряє побайтову рівність кожного рядка (`-src`, `-dst`, `-verify`) |
| `dbproxy` | Прозорий TCP-проксі між `ctrl`/`gs` і старим `db`, що дублює фрейми GNET у JSONL та віддає `/stats` |
| `gsbot` | Безголовий клієнт: входить через `gate` і виконує сценарії чи повтор сесій команд `gs` (`-gate`, `-uid`, `-token`, `-script`, `-replay`, `-show`) |
| `gamedata` | Друкує `data_base.bytes`, `objgen.bytes`, `gs.conf`/`extN.conf` і заголовок `tasks.bytes` у JSON без запуску C++ `gs` |

## Збірка та тести

Windows (крос-компіляція статичних бінарників `linux/amd64` у `dist/`, окрім `gamedata`):

```powershell
cd net_v2
go test -count=1 ./...
.\build.ps1
```

Linux (`dist/`):

```sh
cd net_v2
go test -count=1 ./...
./build.sh
```

Примітка: `build.ps1` / `build.sh` збирають `wdb2sqlite`, `dbproxy`, `samnet` і `gsbot`. За потреби `gamedata` збирається окремо (`go build ./cmd/gamedata`).

## Запуск `samnet`

`samnet` приймає YAML-конфіг (`-c`), старі INI-конфіги (`-db-conf`, `-query-conf`, `-gate-conf`, `-ctrl-conf`, `-ctrlext-conf`) і прапори командного рядка:

| Прапор | Типово | Опис |
|---|---|---|
| `-c` | `""` | Шлях до YAML-конфігу |
| `-enable-db` | `true` | Увімкнути GNET `db` (`-db-conf`, `-db-path`, `-db-listen`) |
| `-enable-query` | `true` | Увімкнути GNET аукціонний `query` (`-query-conf`, `-query-listen`, `-query-name-file`, `-query-data-file`) |
| `-enable-ctrl` | `false` | Увімкнути GNET `ctrl` (`-ctrl-conf`, `-ctrlext-conf`) |
| `-enable-gate` | `false` | Увімкнути інстанси GNET `gate` (`-gate-conf`, `-gate-ids`, типово `1,2,3,4,5,6`) |
| `-admin` | `127.0.0.1:31403` | Перевизначити адресу прослуховування HTTP-адмінки |
| `-admin-pass` | `""` | Опційний пароль Basic auth для адмінки |
| `-data-dir` | `""` | Тека з базами серверів для UI перенесення/злиття |
| `-log` | `""` | Перевизначити шлях до лог-файлу |
| `-gslog` | `""` | Увімкнути журнал команд `gs` за цим шляхом SQLite (секція `gslog:` у YAML) |

Приклад спільного запуску `db` + `query` + `ctrl` + `gate` (як на живому `server2`):

```sh
./samnet \
  -enable-db -db-conf db/gamesys.conf -db-path data/db.sqlite \
  -enable-query -query-conf query/gamesys.conf -query-name-file query/data_name_essence.bytes -query-data-file query/data_base.bytes \
  -enable-ctrl -ctrl-conf ctrl/gamesys.conf -ctrlext-conf ctrl/ctrlext.conf \
  -enable-gate -gate-conf gate/gamesys.conf -gate-ids 1,2,3,4,5,6 \
  -admin 127.0.0.1:31403 -log samnet.log
```

Типові порти з `config.Default()`: `db` `127.0.0.1:31400`, `query` `127.0.0.1:31600`, `admin` `127.0.0.1:31403`. `IWEB` запускається автоматично, якщо `ctrl` і `db` працюють в одному процесі `samnet` і в `ctrl/gamesys.conf` задано `[IWEBManager]`.

## Документація (`docs/`)

| Гайд | Українська | English |
|---|---|---|
| Веб-панель (Онлайн, Оголошення, Бани, Поповнення, Журнал) | [ADMIN_PANEL.md](docs/ADMIN_PANEL.md) | [ADMIN_PANEL.en.md](docs/ADMIN_PANEL.en.md) |
| Інструменти персонажів (Переміщення, Бекапи, блок debug, GM-команди, предмет поштою) | [ADMIN_ROLE_TOOLS.md](docs/ADMIN_ROLE_TOOLS.md) | [ADMIN_ROLE_TOOLS.en.md](docs/ADMIN_ROLE_TOOLS.en.md) |
| Ігрові менеджери `ctrl` (Вежа, Квіти, Spread, Кров, Садиба, Центр Арена/ПБ/Хаос, Табори) | [GAME_MANAGERS.md](docs/GAME_MANAGERS.md) | [GAME_MANAGERS.en.md](docs/GAME_MANAGERS.en.md) |
| `ctrl` CommonCommand 2/6/24, офлайн-робот, навантаження, debug-команди, автобан торгівлі з одного IP | [CTRL_CC_GAPS.md](docs/CTRL_CC_GAPS.md) | [CTRL_CC_GAPS.en.md](docs/CTRL_CC_GAPS.en.md) |
| Команди `IWEB` (XML/TCP), `MailToPlayer`, `DeductRoleAward`, таймерні листи, `ShutDownServer` | [IWEB.md](docs/IWEB.md) | [IWEB.en.md](docs/IWEB.en.md) |
| Опис команд `gs` (`gs_spec.json`), журнал у `gate`, безголовий `gsbot` | [GS_TOOLS.md](docs/GS_TOOLS.md) | [GS_TOOLS.en.md](docs/GS_TOOLS.en.md) |
| Рівень VIP садиби після поповнення | — | [HOUSE_VIP.md](docs/HOUSE_VIP.md) |
| Платіжні активності (картки й паки) після поповнення | — | [PAY_ACTIVITY.md](docs/PAY_ACTIVITY.md) |
