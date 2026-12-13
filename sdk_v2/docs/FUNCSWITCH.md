> [English version](FUNCSWITCH.en.md)

# Перемикач функцій (funcswitch.xml → SyncFunctionSwitch 502)

Старий billing читав `funcswitch.xml` (FunctionSwitch::LoadFromFile) і слав
кожному ctrl протокол SyncFunctionSwitch. Усередині була мапа
`map<string, vector<pair<int,int>>>`: група → список (tag, значення).
ctrl брав групу з `gamesys.conf` `[CtrlServer] func_switch_group` і робив
маску функцій: біт `tag` вмикається для значення 1. Маску отримують gate
(AnnounceServerAttribute) і лінії gs (FunctionSwitchNotify).

billing v2 до цього слав сирий XML, тож ctrl його не розумів. Тепер він шле
ту саму мапу (`internal/funcswitch`).

## Формат файлу

```xml
<FunctionCtrl>
  <FunctionGroup name="default">
    <function name="CashConfirm" tag="0"> 0 </function>
    ...
  </FunctionGroup>
  <FunctionGroup name="Androd"> ... </FunctionGroup>
</FunctionCtrl>
```

- Значення лише 0 або 1.
- Група `default` має містити всі функції. Іншим групам бракуючі функції
  дописуються з `default`.
- Тег функції однаковий в усіх групах. Дублікати, відсутні `name`/`tag`
  чи значення billing відкидає з помилкою, як старий.
- Коментарі можуть бути в GBK (вони вирізаються перед розбором).

## Як увімкнути

1. Скопіювати `funcswitch.xml` старого billing (`server_old\SDK\billing\funcswitch.xml`)
   поруч з `billing.yaml`.
2. У `billing.yaml`: `send_funcswitch: true` (шлях: `funcswitch_xml`).
   `billing -check` перевіряє і цей файл.
3. У `gamesys.conf` ctrl (samnet), секція `[CtrlServer]`: `func_switch_group = default`
   (або інша група з файлу). Значення за замовчуванням `FUNCTION_GROUP`, як у
   старому gamesys.conf. Такої групи у файлі немає, тому ctrl пише
   `cannot find function group` і лишає маску з конфіга. Так поводився й оригінал.

Група `default` зі старого файлу дає маску `0x74cfe`. Це те саме значення, що
стоїть у samnet за замовчуванням, тож увімкнення з `default` нічого не змінює,
доки файл не відредагують.

Після зміни файлу: `SIGHUP`/`SIGUSR1` (як для Charge.xml). Якщо список змінився,
billing шле його всім підключеним ctrl, і ті розсилають нову маску. Зламаний
файл не застосовується: лишається попередній список, у лозі
`BillingServer::loadFunctionSwitch, failed`.
