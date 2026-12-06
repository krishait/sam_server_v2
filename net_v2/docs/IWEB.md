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
| MailToPlayer | лист з предметом, золотом, діамантами, досвідом; дві відповіді (прийнято, потім результат); `mbox full` при 200 листах |
| GetChar | дані персонажа (accountid, isdel `是/否`, рівень, валюта...) |
| GetAccCharList | персонажі акаунта рядками `角色ID:.. 角色名称:.. 角色等级:..` |
| GetAccID | акаунт за id або ім'ям персонажа |
| AllLineRoleNum, LineInfo | онлайн усього / по лінії |
| AddForbidTalk/Login, DelForbidTalk/Login | мут / бан персонажа (ті самі, що в адмін-панелі) |
| GetRoleForbidChat/Login | чи є мут / бан, скільки хвилин лишилось |
| AddForbidAccount, DelForbidAccount | бан входу для акаунта (ctrl не пускає жодного його персонажа) |
| AddForbidAccountTrade, DelForbidAccountTrade | позначка бану торгівлі акаунта |
| QueryForbidRoles, QueryForbidAccounts | списки банів (формат як в оригіналі, по 50 на сторінку) |
| Bull, LoopBull, StopLoopBull | оголошення в чат (системний канал) |
| QueryRoleInfo, GetServerInfo | валюта персонажа, cluster/game id |

Усі дії з банами записуються в журнал адмін-панелі (актор «iweb (сайт)»).

## Чого ще немає

- Шаблонні листи (`mailtid`), репутація і VIP-досвід у листі: ігноруються (пише в лог).
- Бан торгівлі акаунта зберігається і видно в списках, але gs його ще не отримує.
- ForbidLine/AllowLine, SetPlayerLimit, ForbidNpc/Task, таймерні листи, лист на весь сервер.
- Порт без пароля, як і в оригіналі: ззовні його має пускати тільки IP сайту (фаєрвол).
