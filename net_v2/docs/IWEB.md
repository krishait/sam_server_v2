> [English version](IWEB.en.md)

# IWEB у net_v2

IWEB — це адмінський порт оригінального ctrl (XML по TCP), через який сайт
(sam_v3 `src/Game/Iweb.php`) шле пошту з предметами, шукає персонажів, ставить
бани й оголошення. У net_v2 він тепер є в самому samnet.

## Як вмикається

Порт береться з того самого `gamesys.conf` ctrl, що й раніше:

```
[IWEBManager]
port    = 31800        ; 21800 на server1
address = 0.0.0.0

[Iweb_Config]
hint_text_file = ./hint_text.xml   ; необов'язково
```

Умови: samnet запущений з ctrl **і** з db в одному процесі (`-enable-db`, як
зараз на server 2). Якщо db окремо, IWEB не стартує і пише це в лог.

Предмети для пошти читаються з `base_data` (`data_base.bytes`) з `[GeneralServer]`
ctrl: з нього береться, в яку сумку йде предмет і скільки його в стаку (так само,
як `IWEBManager::LoadTemplate` в оригіналі). Невідомий предмет — відповідь
`return="false" desc="invalid item"`, лист не створюється.

У лозі: `samnet[iweb] listening on 0.0.0.0:31800 (items=4713)` і по рядку на
кожну команду.

## Команди

| Команда | Що робить |
|---|---|
| MailToPlayer | лист з предметом, золотом, діамантами, досвідом, репутацією; дві відповіді (прийнято, потім результат); `mbox full` при 200 листах. Деталі нижче |
| GetChar | дані персонажа (accountid, isdel `是/否`, рівень, валюта...) |
| GetAccCharList | персонажі акаунта рядками `角色ID:.. 角色名称:.. 角色等级:..` |
| GetAccID | акаунт за id або ім'ям персонажа |
| AllLineRoleNum, LineInfo | онлайн усього / по лінії (`forbid` — чи закрита лінія) |
| ForbidLine, AllowLine | закрити / відкрити лінію `line`: усім GS іде `GMSetUrgencyGameData {99, 1/2, line}` |
| AddForbidTalk/Login, DelForbidTalk/Login | мут / бан персонажа (ті самі, що в адмін-панелі) |
| GetRoleForbidChat/Login | чи є мут / бан, скільки хвилин лишилось |
| AddForbidAccount, DelForbidAccount | бан входу для акаунта (ctrl не пускає жодного його персонажа) |
| AddForbidAccountTrade, DelForbidAccountTrade | позначка бану торгівлі акаунта |
| QueryForbidRoles, QueryForbidAccounts | списки банів (формат як в оригіналі, по 50 на сторінку) |
| Bull, LoopBull, StopLoopBull | оголошення в чат (системний канал) |
| QueryRoleInfo | валюта персонажа і скільки в нього предметів з `item_info="tid,num;..."` (відповідь `item_info="tid,кількість;"`). Як в оригіналі: для персонажа в грі — `player online!` |
| GetServerInfo, ConfirmServerInfo | cluster/game id; перевірка `cluster_id` + `game_id` (інакше `server info error`) |
| DeductRoleAward | списати з персонажа поза грою `cash`, `bind_cash`, `money`, предмети `item_info="tid,num;..."` (нижче) |
| QueryChargeAndVipLevel | `charge_amount` (cash_add акаунта `account_id`) і `vip_level` за VIP_CONFIG |
| AddTimeMail, DelTimeMail, QueryTimeMail | лист за таймером (нижче) |
| ForbidNpc, ForbidTask | усім GS `GMSetUrgencyGameData {1 або 2, 1, id}` (`npcid` / `taskid`); зняти заборону командою не можна (в оригіналі теж) — лише перезапуском GS |
| FuncSwitch, GetFuncSwitch | біт `func` маски функцій ctrl: `switch` 1 вмикає, 0 вимикає; gate і GS одразу отримують нову маску. `func_forbid_mask` — маска числом |
| NewActivityAlgorithm, SetFightValueActThreshold | усім GS `GMSetActivityAlgorithm {algorithm > 0}` / `GMSetFightValueActThreshold {fight_value}` |
| SwitchWorldCtrl | GS лінії `line_id`: `GMSwitchWorldCtrl {world_tid, ctrl_id, active}` |
| ForbidC2SProto, EnableC2SProto | gate перестає / знову пропускає протокол клієнта з id `proto` |
| ForbidC2SCmd, EnableC2SCmd | gate перестає / знову пропускає команду gs з id `cmd` (перші 2 байти LineData). Обидва списки живуть до перезапуску samnet, як в оригінальному gate |
| QueryMailWholeServer, StopMailWholeServer | `state="1"`, коли йде розсилка всьому серверу; зупинити її |
| SetForbidInfo | `forbid_trade_cash_sell` у DB (той самий перемикач, що на /ops) |
| ShutDownServer | відлік до вимкнення (нижче) |
| ModifyAuctionLimit, SetPlayerLimit | значення запам'ятовуються (`IWEBExtView` у ctrl), але в net_v2 немає того, на що вони впливають: лімітів цін аукціону для ролей, черги входу |
| ForbidAccountTradeSwitch | `auto_forbid` / `auto_permit` (число > 0 = так, без атрибута = ні) вмикають автобан торгівлі з одного IP до перезапуску, як в оригіналі (див. `CTRL_CC_GAPS.md`, розділ «Автобан торгівлі з одного IP») |
| SetMailAttachLimit | в оригіналі порожня команда **без відповіді**; тут так само |

Усі дії з банами записуються в журнал адмін-панелі (актор «iweb (сайт)»).

## MailToPlayer докладно (2026-12-07, як в оригінальному ctrl)

- `playerid` — один id або список через кому (до 1200). Перша відповідь «прийнято», далі по одній на кожну роль.
- `playerid="-1"` — лист усьому серверу (та сама розсилка, що на сторінці /ops); `-2` — усьому серверу з
  фільтром рівня: `itemid` = мінімальний рівень, `itemnum` = максимальний (предмета в листі не буде);
  `-3` — ролям, які зараз онлайн або вийшли менше години тому. Тут дві відповіді: старт і кінець.
- `mailtid` — шаблон SYSTEM_MAIL_CONFIG з data_base (предмети, золото, діаманти, досвід шаблону);
  заголовок і текст беруться із запиту, інші вкладення із запиту ігноруються. Невідомий шаблон —
  лист іде лише з заголовком і текстом (так само в оригіналі).
- `reputation_id` + `reputation` (коли `exp` = 0): репутація; DB віддає її GS як ReputationInfo
  (атрибут листа 0x40), а не як досвід.
- `attachvipexp` оригінал використовує лише в таймерних листах; тут теж ігнорується.

## DeductRoleAward (як `Handle_IWEBReqQueryDeductRoleItem` у gamedb)

- Лише для персонажа поза грою (`player online!`), бо gs перезаписав би зміну.
- Спершу перевіряється все: `cash` ≤ доступних діамантів і ≤ cash_add + cash_sell, золото, прив'язані
  діаманти, кожен предмет (сумка предмета — з data_base; невідомі предмети пропускаються). Якщо чогось
  бракує — нічого не списується, відповідь `return="false" desc="未找到相关记录"` (так оригінал відповідає
  на будь-яку помилку DB), у лозі причина (`cash not enough` тощо).
- Діаманти знімаються з cash_add, нестача — з cash_sell. Предмети знімаються зі стаків по черзі, порожні
  стаки зникають.
- Перед списанням робиться автобекап бази (`auto_*_iweb_deduct.sqlite`, як для змін з адмін-панелі).

## Таймерні листи (AddTimeMail)

- Ті самі атрибути, що в MailToPlayer, плюс `time` (unix-час відправки). Час у минулому — `time out`.
- Щосекунди листи, чий час настав, ідуть як звичайний MailToPlayer (зокрема `playerid="-1"` — усьому серверу).
- Оригінал тримав список лише в пам'яті; тут він ще й у таблиці meta бази (`iweb.time_mails`), тож
  перезапуск samnet листи не губить.
- `DelTimeMail index` — номер у списку (з 0). `QueryTimeMail` — `count` і `desc`: оригінал зліплював поля
  без роздільників, тому тут кожен лист записано як
  `номер|час|заголовок|mailtid|itemid|itemnum|bindcash|money|exp|cash|attachvipexp|кількість ролей;`.

## ShutDownServer (GMRestartServer оригіналу)

- `left_time` секунд відліку, кожні `interval` секунд гравцям іде повідомлення `ShutDownServerHint`
  з hint_text.xml (`$keySHUT_DOWN_BROADCAST$param%d`, клієнт сам підставляє текст).
- Вхід закривається, коли лишилось ≤ `forbid_login` або ≤ 10 секунд: AccountLogin отримує код 5.
- На нулі всім GS іде `GMShutDownServer` (gs зберігає гравців і вимикається).
- Оригінальний ctrl після цього сам завершувався. samnet **не завершується** (у ньому ще DB, gate,
  адмінка): вхід лишається закритим, поки samnet не перезапустять. Скасувати відлік не можна (в оригіналі теж).

## Чого ще немає

- Бан торгівлі акаунта зберігається і видно в списках, але gs його ще не отримує.
- SetPlayerLimit, ModifyAuctionLimit лише запам'ятовуються (див. таблицю).
- Закриття ліній ctrl пам'ятає лише до перезапуску, а GS — до свого перезапуску (як в оригіналі).
- Порт без пароля, як і в оригіналі: ззовні його має пускати тільки IP сайту (фаєрвол).
