> [English version](RUN.en.md)

# gogs_server: готова папка лінії gogs (Go gs)

Усе, що потрібно для запуску лінії на Go поруч із samnet (ctrl/gate/db):

| Файл | Що це |
|---|---|
| `gogs` | лінія gs на Go (linux/amd64), збирається з `../gogs` (`gogs/build.ps1`) |
| `gogs.yaml` | налаштування лінії: id, порти ctrl/db/gate, версії даних, шляхи до даних |
| `skillhost` | C++ процес для скілів (linux/amd64, Ubuntu 24.04), збирається з `../gogs/skillhost` на Linux |
| `libskill.so`, `libtask.so` | бібліотеки оригінального C++ gs (skillhost завантажує `libskill.so`) |
| `gs.gz` | оригінальний бінарник C++ gs, стиснутий (122 МБ не влазить у GitHub). skillhost бере з нього формули характеристик |
| `gs.conf`, `ext*.conf`, `net.conf`, `global_script.lua`, `faketable.txt` | конфіги C++ gs |
| `config/` | дані гри: `data_base.bytes`, `tasks.bytes`, карти `c*`/`j*` (objgen, region, navmesh...), aipolicy, скрипти |

Шляхи в `gogs.yaml` відносні, тож запускати з цієї папки.

## Запуск на сервері

```
cd /шлях/до/gogs_server
gunzip -k gs.gz                       # один раз: з'явиться файл gs
chmod +x gogs skillhost
# перевірте порти й line_id у gogs.yaml (за замовчуванням лінія 6, порти server2)
LD_LIBRARY_PATH=. nohup ./skillhost -listen 127.0.0.1:29900 -gs ./gs > skillhost.log 2>&1 &
nohup ./gogs -config gogs.yaml > gogs.log 2>&1 &
```

C++ gs на тій самій лінії (`ext6.conf`) не має працювати одночасно: `pgrep -af ext6.conf` має бути порожнім.
Порядок запуску не важливий: gogs сам підключається до skillhost і перепідключається.
Без skillhost (прибрати `skill_host` з gogs.yaml) лінія працює без бою.

## Що має бути в логах

- gogs.log: `gogs[ctrl] connected`, `line 6 registered in ctrl`, `line 6 registered in gate 1..6`, `combat via skillhost ...`.
- skillhost.log: `gsimage: ./gs mapped`, `listening on 127.0.0.1:29900`, `gogs connected`.
- samnet.log: `LineRegister id=6 ...`. Якщо `version mismatch`, виправте версії в gogs.yaml на ті, що в C++ ліній.

## Зупинка

```
pkill -f "gogs -config"; pkill -f "skillhost -listen"
```

## Оновлення

`gogs/build.ps1` збирає `gogs` і кладе його в `net_v2/dist` і сюди. skillhost перезбирається на Linux:
`LIBDIR=. OUT=../gogs_server/skillhost sh build.sh` у папці `gogs/skillhost` (потрібен `libskill.so` у LIBDIR).
Дані (`config/`, конфіги) оновлюйте тут, коли змінюєте їх для C++ gs.
