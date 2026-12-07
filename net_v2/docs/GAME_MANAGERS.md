# Ігрові менеджери ctrl (розділ 1, 2026-12-06)

Порт з оригінального C++ ctrl (`server_old/.../net/ctrl/ctrl`, дизасемблер). Нові
менеджери живуть в окремих файлах; у спільних файлах лише виклики-гачки з коментарем
`// managers_ext.go`.

## Що зроблено

| Що | Файл | Протоколи |
|---|---|---|
| Вежа (рекорди поверхів) | `ctrl/tower_manager.go` | CommonCommand 21/22 від GS → 23 на GS; DBGetTowerInfo при підключенні DB; DBPutTowerData; перейменування/зміна класу оновлює рекорди |
| Квіти | `ctrl/social_ext.go` | SendFlowers(153) → DBSendFlowers → VDataEndSync, SendFlowers_Re, топ 13, SyncSendFlowerInfo, оголошення 99/999 (WorldChat канал 7), ReceiveFlowers. Бан торгівлі (102) → 370 |
| Допомога з жертвоприношенням | `ctrl/social_ext.go` | гільдійний чат src 10/11, HelpSacrifice(989) → GHelpSacrifice(991), GHelpSacrifice_Re(992) → CommonCommand 4 / DBSacrificeHelp, лист 7871; CommonCommand 23 від GS |
| Гільдійний чат | `social_ext.go` + гачок у `handleLeagueChat` | емоція = каста відправника; PublicChat канал 4 тепер іде лише гільдії (раніше йшов усім) |
| Запрошення (spread) | `ctrl/spread_manager.go`, `handler/spread_ext.go` | DBSpreadGet при вході, GetSpreadInfo(2006), SyncRoleData → DBSpreadChg, BindSpreadCode(2004) → DB → BindSpreadCode_Re(2005), DBSpreadTimeout(_Re), DBSpreadVipNotify, DBNotifySpreadAward |
| Будинки | `ctrl/house_blood_ext.go` | DBHouseInfoGet при підключенні DB, SyncHouseInfo(1501) на лінію 1 (домашня лінія, як в оригіналі), GHouseInfoGet(1529) → GHouseInfoGet_Re(1530) |
| «Кров» | `ctrl/house_blood_ext.go` | захисники DBGetInfoForBlood(топ 8001) при підключенні DB |
| query | `query/itemmeta.go` | рівень/якість/клас предметів з `data_base.bytes` (`query_data_file` або `[template] data_file`) для фільтрів аукціону |
| Адмінка | `admin/world_views.go`, `admin/ui/world.html`, `ctrl/admin_world_views.go` | сторінка `/world` (посилання «Світ ↗» у меню): арена, лабіринт хаосу, табори, вежа, будинки, лічильники |

Виправлення в DB (`handler`): ключ таблиці `tower` = складність<<16 + поверх (як у
gamedb; раніше рекорди різних складностей перезаписували один одного). Spread у DB тепер
в оригінальному форматі: запис ролі R = {Leader = хто запросив R, Followers = кого запросив R}.

## Дописано 2026-12-07 (через `internal/gamedata`)

`ctrl` читає `data_base.bytes` за `BaseDataPath` з конфігу один раз (`ctrl/gamedata_templ.go`).

| Що | Файл | Як в оригіналі |
|---|---|---|
| Spread: ліміти | `ctrl/gamedata_templ.go` | при підключенні DB надсилає `DBTemplRegister`: 21 нагорода `SPREAD_AWARD`, пороги VIP (`VIP_CONFIG.need_charge`), з `SPECIAL_ID_CONFIG` макс. кількість і рівень послідовників, дні, нагорода за рівень. На server2: 20 послідовників, рівень ≤ 34, 60 днів, 2079 ×5 на 50 рівні |
| «Кров» | `ctrl/blood_platform.go` | локальна черга (BloodManager, платформа 4, не через центральний сервер): шаблон `DYNAMIC_INSTANCE_CONFIG` з type 10 (server2: tid 9681, команда 3, рівень 60), перевірки 390/115/124/117/116/121, GS judge, FIFO-пакування в команду рівно на N, запрошення, відмова/тайм-аут 30 с повертає інших у чергу, `InstanceCreateRequest {from 1, платформа 4, тип світу 8}` зі списком захисників |
| Будинки: конфіг | `ctrl/home_instance.go` | `HOME_CONFIG` за `house_id` (будинки > 19 беруть запис −1): у `GHouseInfoGet_Re` `Tid` = id запису, `HouseType` = `landmark_type`; немає конфігу → 485. Без `data_base.bytes` лишається стара поведінка |
| Будинки: вхід/вихід | `ctrl/home_instance.go` | CommonCommand 7 (`EnterHome`: доступ власник / подружжя / друзі / гільдія / команда / всі за бітами `access`, відмова → CC 7 назад; інстанс tid 9608 `from 3`, тип світу 7 на лінії, що його відкриває; вхід `PlayerChangeLine` reason 25), 8 (попереднє закриття), 9 (закриття → CC 6 з прапором 1/0), `InstanceDestroy` прибирає інстанс |

## Чого ще немає (потрібні RPC будинків у Go db)

- Будинки: аукціон, декор (у вході немає відмови 493 «декорується»), покоївки, повідомлення
  гостей, подарунки, шахти, топ затишку. У Go DB немає жодного з ~20 home RPC
  (DBHomeAuction 1505 … DBFurnitureUpgrade 1566), тому `HomeTemplate` у `DBTemplRegister` поки порожній.
- «Кров»: `TeamManager::CreatePlatformTeam` (оригінал робить зібраних гравців однією командою)
  і обмеження часу відкриття шаблону не перенесені.
- DBReputationUpdate / DBOwnerLeagueIDGet: оригінальний ctrl їх теж не викликає
  (є лише заглушки й обробники відповіді), тому підключати нема чого.
