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

## Чого немає (потрібні шаблони data_base / gamedata або RPC у Go db)

- Будинки: вхід/вихід з домашнього інстансу (CommonCommand 7/8/9), аукціон будинків,
  декор, покоївки, гості, подарунки, шахти. `Tid`/`HouseType` у GHouseInfoGet_Re: Tid = 0,
  HouseType = HomeType (в оригіналі з конфігу дому).
- «Кров»: черга і бій (BloodInstance) — потрібен шаблон інстансу з data_base.
- Spread: ліміти (макс. рівень послідовника, кількість, термін) беруться з DBTemplRegister,
  а Go ctrl його не надсилає → у DB типово 10 послідовників, без терміну і без ліміту рівня.
- DBReputationUpdate / DBOwnerLeagueIDGet: оригінальний ctrl їх теж не викликає
  (є лише заглушки й обробники відповіді), тому підключати нема чого.
