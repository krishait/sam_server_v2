> [English version](HESTIA_SITE_PUSH.en.md)

# Hestia → сайт: живі дані з гри (01.12.2026)

Hestia пересилає на сайт дві події, які вже приходять від ctrl:

| Подія гри | Що робить сайт |
|---|---|
| Вхід персонажа в гру (SyncAccountInfo option 2) | `characters`: оновлює рівень, ім'я і `LastLoginTime`. Новий персонаж, якого ще немає в експорті, одразу з'являється на сайті. Повернення після перерви одразу йде в Comeback («З поверненням»). |
| Новий рівень (option 0) | `characters`: рівень (вниз ніколи не йде). |
| Поповнення (SyncAddCashInfo) | нова таблиця `game_account_vip`: усього поповнено топазів і VIP-рівень гравця на кожному сервері. |

Експорт (`listrole` щогодини) лишається головним: він перезаписує ці дані, видаляє видалених персонажів, дає бойову силу, гільдії тощо. Події з серверів, яких немає в `config 'servers'` сайту (наприклад cross 100), пропускаються.

«Гравців у грі сьогодні» на головній і «востаннє в грі» тепер оновлюються одразу після входу, а не раз на годину.

## Сайт (sam_v3)
Файли: `routes.php`, `src/Controller/ApiController.php` (новий метод `gameEvents`), `src/Domain/GameEvents.php` (новий), `sql_game_events.sql` (новий; `bin/update.sh` застосує його сам).
Новий маршрут: `POST /api/game/events`. Підпис той самий, що й в експорту: `X-Timestamp` і `X-Signature` = HMAC-SHA256 від "ts\nтіло" з `config 'api' secret`.

1. На ПК: `git add -A && git commit -m "hestia live events" && git push`
2. На сервері сайту: `bash /www/wwwroot/sam_v3/bin/update.sh`

## Hestia
1. Заміни бінарник `hestia` у папці hestia_v2 на ігровому сервері, а також `servman.sh`. Новий servman читає `hestia.env`.
2. Поклади поруч `hestia.env` (зразок у `hestia.env.example`), `chmod 600 hestia.env`:
   ```
   HESTIA_PUSH_URL=https://ВАШ_САЙТ/api/game/events
   HESTIA_PUSH_SECRET=той самий api secret, що в export-скриптах
   ```
3. servman 16 → 15 (стоп), 16 → 14 (старт).
4. Перевірка: на сторінці `http://127.0.0.1:34568/page` під «Підключені сервери» є рядок «Пересилання на сайт: надіслано N, у черзі 0». У `hestia.log` є рядок `forwarding logins, levels and top-up totals to ...`.

Якщо сайт недоступний, події чекають у черзі (до 50 000) і йдуть, коли сайт повернеться. Усе й так пишеться у файли `events/`.

Відкат: повернути файли з `site/orig/` і перезапустити hestia без `hestia.env`. Таблиця `game_account_vip` нічому не заважає.
