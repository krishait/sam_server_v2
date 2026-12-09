# skillhost

Процес, який виконує скіли оригінального C++ gs (`libskill.so`) для лінії gogs. Опис протоколу і як це працює — у `docs/GOGS.md`, розділ «Бій, смерть і поява знову».

Файли:

- `host.cpp` — сервер (TCP, один клієнт gogs), гравці й монстри, реалізація `ObjectInterface` для libskill, сесії кастів як у gs.
- `abi.h` — типи gs у тому вигляді, як їх бачить libskill (розміри й зсуви звірені з DWARF gs).
- `wrapper.h` — `base_wrapper` (archive gs) з методами в порядку vtable gs.
- `gsimage.cpp` — мапить файл `gs` у пам'ять, щоб викликати його формули характеристик.
- `items.cpp` — система предметів gs з того самого образу: одягнене спорядження і його характеристики (`docs/GOGS.md`, розділ «Одягнути спорядження і характеристики»).
- `gen_stubs.py` — заглушки для функцій gs, які ще не реалізовані (повертають 0, з `-v` пишуть назву в лог).
- `build.sh` — збірка: `LIBDIR=папка/з/libskill.so sh build.sh`.

Запуск: `./skillhost -listen 127.0.0.1:29900 -gs шлях/до/gs [-v] [-skdebug] [-noitems]`. Поруч із `gs` мають бути `gs.conf` і `config/` (для спорядження); `-noitems` — без системи предметів. `libskill.so` має лежати поруч із skillhost (rpath `$ORIGIN`) або в `LD_LIBRARY_PATH`.
