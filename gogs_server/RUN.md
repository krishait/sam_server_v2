> [English version](RUN.en.md)

# gogs_server: повна релізна збірка нового сервера (v2)

Готовий до розгортання комплект усіх сервісів Go-стеку (`samnet`, `gogs`, `billing`, `logd`, `hestia`), допоміжних утиліт, C++ `skillhost`, даних гри та скрипта керування `servman.sh`.

## Структура папок

```text
gogs_server/
  servman.sh                 # скрипт керування й підготовки (інтерактивне меню + CLI)
  bin/                       # спільні linux/amd64 бінарники й бібліотеки
    samnet                   # єдиний мережевий сервіс: db + query + ctrl + gate + admin + IWEB
    gogs                     # лінія gs на Go
    skillhost                # C++ виконавець скілів для gogs
    growthhost               # системи прокачки, бойова сила й «Бодрість» для gogs (gogs запускає його сам)
    libskill.so, libtask.so  # оригінальні бібліотеки
    gs.gz                    # стиснутий C++ gs (розпаковується в bin/gs командою setup)
    wdb2sqlite, dbproxy, gsbot
  config/                    # спільні дані гри (data_base.bytes, tasks.bytes, карти, tab/)
  SDK/                       # спільні SDK-сервіси v2
    billing/                 # billing, billingctl, Charge.xml, funcswitch.xml, billing.yaml.example
    logd/                    # logd, logd.yaml.example
    hestia/                  # hestia, hestia.env.example
  cross/                     # центральний сервер (cluster_id = 100, centralcs = 1)
    net/                     # samnet.yaml, ctrl/, db/, gate/, query/
    game/                    # gogs.yaml, gs.conf, net.conf, ext1..3.conf
  server1/                   # основний ігровий кластер (cluster_id = 1)
    net/                     # samnet.yaml, ctrl/, db/, gate/, query/
    game/                    # gogs.yaml, gs.conf, net.conf, ext1..7/10.conf
```

## Карта портів (за замовчуванням)

| Сервіс | Адреса / порти | Призначення |
|---|---|---|
| `SDK/logd` | `127.0.0.1:11000`, web `127.0.0.1:11003` | Журнали гри й пошук логів |
| `SDK/hestia` | `127.0.0.1:34567`, web `127.0.0.1:34568` | Події гравців і пошта нагород |
| `SDK/billing` | gnet `127.0.0.1:10001`, notify `0.0.0.0:10002`, web `127.0.0.1:10003` | Донат і видача кристалів |
| `cross/net` (`samnet`) | db `11400`, query `11600`, ctrl `11100`/`11300`, central `59900`, iweb `11800`, admin `127.0.0.1:11403`, gate `0.0.0.0:19000..19005` | Центральний кластер |
| `cross/game` (`gogs` / `skillhost`) | `skillhost` `127.0.0.1:19900`, line `1` (`Cross1`) | Ігрова лінія центру |
| `server1/net` (`samnet`) | db `21400`, query `21600`, ctrl `21100`/`21300`, iweb `21800`, admin `127.0.0.1:21403`, gate `0.0.0.0:29000..29005` | Ігровий кластер 1 |
| `server1/game` (`gogs` / `skillhost`) | `skillhost` `127.0.0.1:29900`, line `6` (`Go6`) | Ігрова лінія кластера 1 |

## Перший запуск на Linux

```sh
cd /шлях/до/gogs_server
chmod +x servman.sh
./servman.sh setup
```

Команда `setup`:
1. Робить виконуваними `servman.sh` і всі бінарники в `bin/` та `SDK/`.
2. Розпаковує `bin/gs.gz` → `bin/gs` (якщо ще не розпаковано).
3. Створює симлінки до `config/` і `bin/gs` у `cross/` та `server1/` (як в оригінальному `/data`).
4. Копіює `*.example` → `SDK/billing/billing.yaml`, `SDK/logd/logd.yaml`, `SDK/hestia/hestia.env` (якщо їх іще немає). Обов'язково змініть паролі й додайте IP сайту в `billing.yaml` (`allow_ips`).

Якщо переносите стару базу WDB:

```sh
./bin/wdb2sqlite -src /шлях/до/dbdata -dst server1/net/data/db.sqlite -verify
```

## Керування сервером (`servman.sh`)

```sh
./servman.sh                # інтерактивне меню
./servman.sh start          # запуск у порядку: SDK -> cross -> server1
./servman.sh stop           # зупинка у зворотному порядку
./servman.sh restart        # перезапуск усіх сервісів
./servman.sh status         # статус процесів і портів + посилання на Web UI
./servman.sh start-sdk      # або stop-sdk
./servman.sh start-cross    # або stop-cross
./servman.sh start-server1  # або stop-server1
./servman.sh start-gs server1 [номер_лінії]   # за потреби: запуск C++ gs ліній
./servman.sh stop-gs server1
./servman.sh reload-billing # перечитати Charge.xml (SIGHUP)
./servman.sh logs server1-samnet
```

`skillhost` сам запускає себе наново після збою: у `ps` видно два процеси, `skillhost` (його pid у `run/`) і `sk-worker 127.0.0.1:порт`. Зупиняти треба перший. Причина збою пишеться в `game/logs/skillhost_*.log`.

## Оновлення бінарників із сирців

На Windows з кореня `server_v2/`:

```powershell
.\build_release.ps1
```

Скрипт перезбирає всі модулі (`net_v2`, `gogs`, `sdk_v2`) під `linux/amd64` і копіює бінарники в `gogs_server/bin/` та `gogs_server/SDK/`. `skillhost` збирається на Linux у `gogs/skillhost/`: `LIBDIR=. OUT=../../gogs_server/bin/skillhost sh build.sh` (поруч з'являється й `growthhost`).
