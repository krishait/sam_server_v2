> [English version](GAME_MANAGERS.en.md)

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
| «Кров» | `ctrl/blood_platform.go` | локальна черга (BloodManager, платформа 4, не через центральний сервер): шаблон `DYNAMIC_INSTANCE_CONFIG` з type 10 (server2: tid 9681, команда 3, рівень 60), перевірки 390/115/124/117/116/121, GS judge, FIFO-пакування в команду рівно на N, запрошення, відмова/тайм-аут 30 с повертає інших у чергу, `InstanceCreateRequest {from 1, платформа 4, тип світу 8}` зі списком захисників; зібрані гравці — одна платформна команда (`ctrl/team_platform.go`, `CreatePlatformTeam`): коли інстанс готовий, кожен виходить зі своєї команди (причина 3), входить у платформну й отримує `PlayerChangeLine` причина 5; після закриття інстансу команда стає звичайною |
| Будинки: конфіг | `ctrl/home_instance.go` | `HOME_CONFIG` за `house_id` (будинки > 19 беруть запис −1): у `GHouseInfoGet_Re` `Tid` = id запису, `HouseType` = `landmark_type`; немає конфігу → 485. Без `data_base.bytes` лишається стара поведінка |
| Будинки: вхід/вихід | `ctrl/home_instance.go` | CommonCommand 7 (`EnterHome`: доступ власник / подружжя / друзі / гільдія / команда / всі за бітами `access`, відмова → CC 7 назад; інстанс tid 9608 `from 3`, тип світу 7 на лінії, що його відкриває; вхід `PlayerChangeLine` reason 25), 8 (попереднє закриття), 9 (закриття → CC 6 з прапором 1/0), `InstanceDestroy` прибирає інстанс |

## Центральний сервер: інстанси 3v3 / поля бою / війни хаосу / табору (2026-12-13)

`ctrl/central_platform_register.go`, `ctrl/central_instances.go`, `ctrl/central_camp_instance.go`. Go `ctrl` у режимі `centralcs` тепер підтримує повний цикл центральної черги та інстансів (як `ArenaManager` / `BattleManager` / `ChaosWarManager` / `CampInstanceManager` оригіналу):

- реєстрація й шаблони (`DYNAMIC_INSTANCE_CONFIG` типів `7`/`8` і `tid 13807`, `BaseDataTm::JudgeTimeDate` режимів `0..4`): перевірка часу відкриття (`390`), меж пулу (`116`), повторної реєстрації (`118`), днів тижня (`125`) та ліміту черги (`119`); без `data_base.bytes` або конфігу `ARENA_CONFIG` зберігається фолбек-режим тестів;
- набір групи та інстанс: після прийняття всіма гравцями центр перед `ChangeCS(flag=1)` створює інстанс на локальній gs через RPC `InstanceCreate` (`From=1`, `WorldType` `4` арена 3v3 / `5` поле бою / `6` війна хаосу) і розставляє учасників у платформенні команди; при `InstanceDestroy` / `InstanceStatusSync(0)` або падінні лінії повертає гравців додому через `ChangeCS(flag=2)`;
- логін на центр (`PlayerLogin` при `Flag 1/3`): виставляє `LoginType` (`6` арена з автодоєднанням команди за `CentralTeamID`, `12` поле бою, `23` війна хаосу, `28` табір), `WorldTid = instID`, `LineID = instLine`, або `Result = 28`, якщо призначений інстанс уже закрився;
- міжсерверний табір (`CampInstanceManager` у `ctrl/central_camp_instance.go`): конфіг `CAMP_BATTLE_CONFIG`, `IsOpenTime` (`538`), повторний вхід (`541`), поділ на шари за `level > 69`, баланс БМ/кількості (`IsLimit`), `InstanceCreate` (`From=4, PlatformType=10, WorldType=9, TID=10604` із `DataWrapper` `Param`), виправлений подвійний `ChangeCS` у `HandlePlayerEnterCamp`, повернення додому по `NotifyCampStatus(2)` і зняття навантаження (`DecLoadBalanceInfo`) при виході/логауті/падінні лінії.

```
[TeamPlatform]
battle_member_count = 10
chaos_war_member_count = 10
```

Без ключів — 10 і 10. Бойовий сервер на проді й далі C++.

## Садиба, частина 1 (2026-12-07): економіка будинків

DB (`handler/home_rpc.go`, `handler/home.go`) + ctrl (`ctrl/home_manager.go`, `ctrl/home_templ.go`).
Статус будинку: 0 вільний, 1 аукціон / куплено (чекає heartbeat), 2 власний, 3 світ ще закритий.
Валюта садиби — предмет 2523.

| Що | Як в оригіналі |
|---|---|
| Завантаження | `DBHouseInfoGet` створює всі будинки світів 55..60 (0..519) зі статусом 3, перераховує затишок; ctrl відкриває перший світ і далі новий, коли вільних пам'ятних будинків лишається мало (`home_world.txt` вбудований), `DBHomeNewWorldOpen`, CommonCommand 13 зі списком світів на всі лінії |
| Шаблон для DB | `DBTemplRegister.HomeTemplate` з `data_base.bytes` (INDOOR_CONFIG ×4, HOME_CONFIG, рівні затишку, меблі, комфорт) |
| Аукціон пам'ятних будинків 0..15 | `HomeAuction` 1503 → `DBHomeAuction` → `VDataEndSync` + `HomeAuction_Re`; перевірки 486/483/484/488/482/485/491/293; хто перебитий — лист 9992 з поверненням |
| Звичайний будинок / перший інтер'єр | `GNormalHouseBuy` 1517 → `DBNormalHouseBuy`; `GIndoorBuy` 1547 → `DBIndoorBuy` (випадковий відкритий світ, перший вільний будинок 20..519) |
| Heartbeat (кожні 3 с) | статус 1 після завершення → 2 через `DBHomeInfoChange` (старий будинок переможця звільняється, обслуговування й подарунки переносяться); щоденне скидання подарунків; щотижневе списання обслуговування (`DBHomeMaintainMoneyDeduct`, борг → інстанс садиби закривається); 28 днів без оплати → будинок забирається (лист 10074/10303) |
| Відкликання ставки | CommonCommand 10 від GS → `DBHomeAuctionRevoke`, лист 9993 (мінус комісія), відповідь CC 8 |
| Обслуговування | `HomeMaintainQuery` 1537, `GHomeMaintainMoneyChange` 1520 (ліміт з INDOOR_CONFIG) |
| Доступ, оголошення, гості | `HomeAccessQuery/Update` 1541/1539, `HomeAnnouncementQuery/Update` 1535/1533 (≤ 200 байт), `HomeGet/SetVisitorMessage` 1559/1561 (10 останніх) |
| Список будинків світу | `NormalHouseListGet` 1531 (друг / гільдія / подарунок) |
| Відлік до нового світу | `HomeWorldOpenCountDown` 1555 (наближено: Now/Limit — вільні пам'ятні будинки й поріг) |
| Стан для гравця | CommonCommand 10 (SyncHostHouseInfo) на лінію гравця при вході та змінах, CommonCommand 17 затишок, CommonCommand 14 новий власник пам'ятного будинку |
| GM | `HomeInfoChange` 1506 видає будинок онлайн-гравцю |

## Садиба, частина 2 (2026-12-07): меблі, покоївки, інтер'єр

DB `handler/home_decor.go`, ctrl `ctrl/home_decor.go`. Оплата: монети садиби (2523) і матеріали з сумки (нестача → 490), решта ціни — кристалами з акаунта.

| Що | Як |
|---|---|
| Купівля меблів | `HomeFurnitureBuy` 1508 → `DBHomeFurnitureBuy`: нові індекси (max+1), замінені спецмеблі йдуть у сховище (statu 0), перерахунок затишку; `VDataEndSync` + `_Re`, `SyncFurnitureInfo` 1557 на лінію відкритої садиби |
| Розстановка | `HomeFurniturePut` 1511 → `DBHomeFurniturePut` (перевірки ctrl нижче; у DB невідомий індекс → 51) |
| Покращення | `HomeFurnitureUpgrade` 1565 → `DBHomeFurnitureUpgrade`: два матеріали, старий предмет видаляється, новий отримує новий індекс |
| Покоївки | `GHomeMaidGet` 1525 → `DBHomeMaidGet`; CommonCommand 12 → `DBHomeMaidActive` (одна активна) → відповідь CC 11 {власник, tid, індекс, код} |
| Зміна інтер'єру | `GIndoorUpdate` 1550 → `DBIndoorUpdate`: ціна = нова − стара × agio_rate монетами (нестача → 494), стандартні меблі замінюються |
| Режим декору | CommonCommand 11 {власник, увімк/вимк} → CC 9 {власник, 0, код, прапор}; поки увімкнено, гості при вході отримують 493 |

### Перевірки конфігу меблів (2026-12-08, `ctrl/home_furniture.go`)

Як в оригінальному ctrl, до виклику DB:

- `FURNITURE_CONFIG`: тип меблів, маска `home_type` (до яких інтер'єрів підходить), `buy_type`, `livable_point_required`. Спецмеблі = тип 3..9, у садибі активна (statu 1) лише одна кожного типу.
- Купівля: немає будинку → 293; немає конфігу меблів або інтер'єру, або інтер'єр не входить у маску → 485; `buy_type` 3 і затишку менше за `livable_point_required` → 293. У DB передаються індекси активних спецмеблів того ж типу (`SpecialFurnitureIndex`), вони йдуть у сховище. Після успіху на лінію садиби йде повний список меблів.
- Розстановка: немає будинку → 483, немає інтер'єру → 485; меблі без конфігу / не з маски / спецмеблі зі statu 0, індекс якого немає або tid не збігається → 495 (обробка зупиняється). Якщо вмикаються інші спецмеблі того ж типу, старі спершу йдуть у DB зі statu 0. Коли не лишилося жодних меблів для DB, оригінал не відповідає взагалі — так само.
- Покращення: немає будинку → 293, конфіг / маска → 485; старий індекс видаляється з кешу, новий додається, на лінію — повний список.
- Кеш меблів власника (HomeInstanceInfo) завантажується при створенні інстансу садиби й видаляється, коли інстанс зникає. Відмінність від оригіналу: якщо кешу немає (ctrl перезапущено при відкритій садибі або після зміни інтер'єру), він підвантажується з DB на вимогу, а не вважається порожнім.

## Садиба, частина 3 (2026-12-07): подарунки, шахти, повернення дому, debug

DB `handler/home_gift.go`, ctrl `ctrl/home_gift.go` (CommonCommand від GS 13..19, хук у `homeCommonCommand`).
Карта подарунків будинку: 0..2 малі / середні / великі мішки, 3 вирощені шахти, 4 зібрані гостями, 5 час скидання.

- 16 оновити мішки `{власник, p1 вид, p2 кількість}` → `DBHomeGiftUpdate` operate 0; сума 0..2 більша за
  `HomeOwnerStoreLimit` → 498.
- 17 забрати всі → operate 1 → CommonCommand 22 `{власник, великі, середні, малі}` на лінію власника,
  повідомлення гостей, SyncHostHouseInfo.
- 18 шахти `{власник, p1 зміна}` → operate 2; ліміт за затишком (`LivableConfig.GiftbagRefreshLimit`), понад
  ліміт 498 → CommonCommand 21 `{власник, зміна}` на лінію відкритої садиби.
- 19 гість збирає `{власник, p2_64 гість, p1 кількість}` → operate 3; більше, ніж виросло → 498.
- 15 повернути дім (роль, у якої забрали будинок): випадковий відкритий світ, перший вільний звичайний
  будинок → `DBLandmarkActive` → статус 1 → heartbeat робить його власним. Відповідь CommonCommand 16
  `{роль, 0, ret}` (492 немає вільних, 486 вже має будинок).
- 13 запас → CommonCommand 12 з даними `int 6, int вільних звичайних будинків` (big-endian).
- 14 debug `{власник, p2 cmd}`: 0 — обслуговування на тиждень раніше, 1 — затишок = p1, 2 — аукціон
  будинку `{p2_64 світ, p1 будинок}` закінчується зараз. Відмова → CommonCommand 15 `{власник, ret}`.

Відмінність: оригінал у `DBLandmarkActive` пише в базу новий порожній HouseInfo; тут береться збережений
будинок і змінюються ті самі поля (статус, власник, ціна, кристали, час аукціону).

## Садиба, частина 4 (2026-12-07): топ затишку

`ctrl/home_top.go`, таблиця живого топу 17 (оригінал `HomeManager::UpdateHomeLivableTop`,
`IntimeTopMgr::OnDeleteHome`). Запис: власник, затишок (ціле), тип інтер'єру, tid HOME_CONFIG будинку,
світ, ім'я / клас / стать власника; порядок — затишок, потім тип інтер'єру. Оновлюється, коли будинок
стає власним, коли змінюється затишок (меблі, зміна інтер'єру) і для всіх власних будинків після
завантаження топів; власник, що втратив будинок, зникає з топу.

## Табір: тижнева нагорода й очищення (2026-12-07)

`ctrl/camp_reward.go` (оригінал `CentralCampManager::Update/WeeklyProcess/ClearCampInfo`,
`SyncClearDBToSrc`, `CampManager::Reward/SendReward/ClearCampInfo`, `Camp::PutRewardRoleInfo`,
`PostOffice::SendTemplateMail`, `IntimeTopMgr::ClearCampWarTop`).

- Коли: щопонеділка о 05:00 за часом сервера, лише в непарні тижні від 15.05.2017 (тобто раз на два тижні).
  Після запуску, якщо табори востаннє оновлювались до початку поточного тижня, та сама перевірка йде одразу.
- Центр (`centralcs`): `DBClearCentralCampInfo` → табори 1/2 з нуля → `SyncClearDBToSrc` усім кластерам.
- Кластер отримує `SyncClearDBToSrc` → нагорода. Ctrl без центру (нема ні `centralcs`, ні CentralCtrlClient)
  робить перевірку й нагороду сам.
- Рівень нагороди: N = `CAMP_BATTLE_CONFIG.camp_score_award_tool_num` (у data_base 30) ділиться за очками
  таборів: `l1 = int(N·s1/(s1+s2)+0.5)` (мінімум 1), `l2 = N − l1`; обидва 0 → N/2 кожному; один 0 → 1 і N−1.
- Хто отримує: усі члени гільдій табору + інші ролі табору. Лист — шаблон SYSTEM_MAIL_CONFIG
  `camp_score_award_mail_id[0]` (табір 1, 10720) / `[1]` (табір 2, 10721), відправник = id шаблону, тип 3;
  кількість предметів шаблону × рівень нагороди. 500 листів за секунду.
- Потім `DBClearCampInfo`, гільдіям camp_id 0 (і в базі), онлайн-учасникам `ClearCampRewardState` на лінію,
  табори з нуля, `AllCampScoreSync` лініям; через 217 с очищається топ 18 (бойовий топ табору).
- `sendTemplateMail` (той самий файл) — загальний шаблонний лист: предмети × множник, гроші, bind cash,
  досвід (або base_exp × TASK_FIX_CONFIG за рівнем ролі).

Відмінності: рівень вільної ролі береться з кешу ролей (оригінал зберігає його в таборі); після очищення
додатково розсилається `AllCampScoreSync`; разове очищення за датою відкриття сервера (`OpenServerClearCamp`)
і debug-команди не перенесені.

## Підбір командних підземель на своєму сервері (2026-12-24)

`ctrl/platform_home.go`, `ctrl/platform_camp.go`. Черга платформи 0 на звичайному (не центральному) ctrl, як в оригіналі:

- Повна команда збирається одразу на своєму сервері. Якщо є зв'язок із cross, через `cross_base_time` (5 с) учасників передано туди. Без cross вони чекають тут.
- Підземелля з `not_full_enter` починається неповною командою, коли мине час очікування (5 с), — на cross або, якщо його немає, тут. Тож навіть один гравець потрапить усередину.
- Після згоди всіх: команда платформи, RPC `InstanceCreate` (перевага — лінія першого учасника), `PlayerChangeLine` з причиною 5. Коли інстанс закрився, команда стає звичайною.
- Коди: 0x71 — уже в команді платформи, 0x74 — не лідер, 0x76 — уже в черзі, 0x18a — немає підземель для випадкового підбору. Лінія, що не відповіла за 10 с, — відмова -1.

Не зроблено: `min_fight_value` (0x5f).

Тести: `TestHomeTeamDungeon`, `TestHomeRandomRegister`, `TestHomeThenCross`; з лініями gogs — `TestPlatformDungeon`, `TestPlatformCross`.

## Чого ще немає

- «Кров»: обмеження часу відкриття шаблону не перенесені.
- `HomeOpenWorldListGet_Re` оригінал розсилає на гейти з uclient_sid 0 (нікому не доходить) — не надсилається.
