> [Українська версія](GAME_MANAGERS.md)

# ctrl game managers (section 1, 2026-12-06)

Ported from the original C++ `ctrl` (`server_old/.../net/ctrl/ctrl`, disassembly). New managers live in separate files; shared files only contain hook calls commented with `// managers_ext.go`.

## Implemented

| Feature | File | Protocols |
|---|---|---|
| Tower (floor records) | `ctrl/tower_manager.go` | `CommonCommand` 21/22 from GS → 23 to GS; `DBGetTowerInfo` on DB connect; `DBPutTowerData`; rename/class change updates records |
| Flowers | `ctrl/social_ext.go` | `SendFlowers` (153) → `DBSendFlowers` → `VDataEndSync`, `SendFlowers_Re`, top 13, `SyncSendFlowerInfo`, announcement at 99/999 (`WorldChat` channel 7), `ReceiveFlowers`. Trade ban (102) → `370` |
| Sacrifice help | `ctrl/social_ext.go` | guild chat src 10/11, `HelpSacrifice` (989) → `GHelpSacrifice` (991), `GHelpSacrifice_Re` (992) → `CommonCommand` 4 / `DBSacrificeHelp`, mail 7871; `CommonCommand` 23 from GS |
| Guild chat | `social_ext.go` + hook in `handleLeagueChat` | emotion = sender caste; `PublicChat` channel 4 now goes only to the guild (previously sent to everyone) |
| Invitations (spread) | `ctrl/spread_manager.go`, `handler/spread_ext.go` | `DBSpreadGet` on login, `GetSpreadInfo` (2006), `SyncRoleData` → `DBSpreadChg`, `BindSpreadCode` (2004) → DB → `BindSpreadCode_Re` (2005), `DBSpreadTimeout(_Re)`, `DBSpreadVipNotify`, `DBNotifySpreadAward` |
| Homes | `ctrl/house_blood_ext.go` | `DBHouseInfoGet` on DB connect, `SyncHouseInfo` (1501) to line 1 (home line, matching original), `GHouseInfoGet` (1529) → `GHouseInfoGet_Re` (1530) |
| Blood | `ctrl/house_blood_ext.go` | defenders `DBGetInfoForBlood` (top 8001): 45 random ranks of the first 100, on DB connect and daily at 05:00; robots of `PVPLADDER_CONFIG` stand in for missing ones |
| query | `query/itemmeta.go` | item level/quality/class from `data_base.bytes` (`query_data_file` or `[template] data_file`) for auction filters |
| Admin panel | `admin/world_views.go`, `admin/ui/world.html`, `ctrl/admin_world_views.go` | `/world` page ("World ↗" link in menu): arena, chaos maze, camps, tower, homes, counters |

DB fixes (`handler`): `tower` table key = `difficulty<<16 + floor` (matching `gamedb`; previously records for different difficulties overwrote one another). Spread in DB now uses the original format: role `R` record = `{Leader = who invited R, Followers = whom R invited}`.

## Added 2026-12-07 (via `internal/gamedata`)

`ctrl` reads `data_base.bytes` from `BaseDataPath` in config once (`ctrl/gamedata_templ.go`).

| Feature | File | Matching original behavior |
|---|---|---|
| Spread: limits | `ctrl/gamedata_templ.go` | on DB connect sends `DBTemplRegister`: 21 `SPREAD_AWARD` rewards, VIP thresholds (`VIP_CONFIG.need_charge`), max follower count/level, lifetime days, and level reward from `SPECIAL_ID_CONFIG`. On server2: `20` followers, level ≤ `34`, `60` days, `2079 ×5` at level `50` |
| Blood | `ctrl/blood_platform.go` | local queue (`BloodManager`, platform 4, not routed through central server): `DYNAMIC_INSTANCE_CONFIG` template with `type 10` (server2: `tid 9681`, team size `3`, min level `60`), checks `390/115/124/117/116/121`, GS judge, FIFO grouping into a team of exact size `N`, invitations, decline or `30` s timeout returns others to queue, `InstanceCreateRequest {from 1, platform 4, world type 8}` with defender list; assembled players form one platform team (`ctrl/team_platform.go`, `CreatePlatformTeam`): once instance is ready, each leaves their party (reason `3`), joins the platform team, and receives `PlayerChangeLine` reason `5`; after instance closes, team turns into a normal party |
| Homes: config | `ctrl/home_instance.go` | `HOME_CONFIG` by `house_id` (houses `> 19` use entry `-1`): in `GHouseInfoGet_Re`, `Tid` = config entry ID, `HouseType` = `landmark_type`; missing config → `485`. Without `data_base.bytes`, keeps legacy behavior |
| Homes: entry/exit | `ctrl/home_instance.go` | `CommonCommand` 7 (`EnterHome`: access for owner / spouse / friends / guild / team / everyone via `access` bits, denial → `CC 7` back; instance `tid 9608` `from 3`, world type `7` on the opening line; entry `PlayerChangeLine` reason `25`), 8 (pre-close), 9 (close → `CC 6` with flag `1/0`), `InstanceDestroy` cleans up instance |

## Central server: 3v3 arena, battlefield, chaos war, transformation battle, and camp instances (2026-12-13)

`ctrl/central_platform_register.go`, `ctrl/central_instances.go`, `ctrl/central_camp_instance.go`. Go `ctrl` in `centralcs` mode now supports the full central queue and instance lifecycle (matching original `ArenaManager` / `BattleManager` / `ChaosWarManager` / `CampInstanceManager`):

- registration & templates (`DYNAMIC_INSTANCE_CONFIG` types `7`/`8`/`13`, `BaseDataTm::JudgeTimeDate` modes `0..4`): checks opening hours (`390`), pool bounds (`116`), duplicate registration (`118`), weekdays (`125`), and queue capacity (`119`); falls back cleanly in tests when `data_base.bytes` or `ARENA_CONFIG` is absent;
- matching & instance creation: once all players accept, central creates the instance on a local `gs` via `InstanceCreate` RPC (`From=1`, `WorldType` `4` arena 3v3 / `5` battlefield / `6` chaos war / `10` transformation battle) before issuing `ChangeCS(flag=1)` and assigning platform teams; returns players home (`ChangeCS(flag=2)`) on `InstanceDestroy` / `InstanceStatusSync(0)` or line disconnect;
- central login routing (`PlayerLogin` for `Flag 1/3`): sets `LoginType` (`6` arena with auto team join via `CentralTeamID`, `12` battlefield, `23` chaos war, `29` transformation battle, `28` camp), `WorldTid = instID`, `LineID = instLine`, or `Result = 28` if the assigned instance already closed;
- cross-server camp (`CampInstanceManager` in `ctrl/central_camp_instance.go`): `CAMP_BATTLE_CONFIG`, `IsOpenTime` (`538`), duplicate enter (`541`), layer split at `level > 69`, fight-value ratio & player cap (`IsLimit`), `InstanceCreate` (`From=4, PlatformType=10, WorldType=9, TID=10604` with `DataWrapper` `Param`), fixed double-`ChangeCS` in `HandlePlayerEnterCamp`, return home on `NotifyCampStatus(2)`, and load-balance cleanup (`DecLoadBalanceInfo`) on logout / `InstanceLeave` / line disconnect.

```
[TeamPlatform]
battle_member_count = 10
arena_member_count = 3
chaos_war_member_count = 10
each_birth_member_count = 10
blood_member_count = 3
```

Defaults to `10`, `3`, `10`, `10` and `3` if omitted. `blood_member_count` is the blood arena (platform 4, template 9681, 2026-12-25) and works on the own server, not on cross; the original has no such key, at most `max_team_members` of the template. `each_birth_member_count` is the transformation battle (platform 5, template 13807, 2026-12-24), at most `max_team_members` of the template. `arena_member_count` is the number of players per arena side; the original has no such key (always 3), a smaller number is only for a test with few players. Production battle server remains C++.

**Arena 3v3 matching** (`ctrl/central_arena_match.go`, 2026-12-24, as `ArenaInstance`). A player's score depends on the level and the wins and losses of the week (97..384); every score has a queue of its own. Who waits gets into wider and wider queues and stays in the narrow ones:

| Waiting, s | 0 | 20 | 50 | 90 | 150 | 240 | 420 |
|---|---|---|---|---|---|---|---|
| Scores in a queue | 1 | 2 | 6 | 18 | 36 | 72 | all |

Both sides must have reached the wider queue. Before, only players with the same score could meet. A match has at most two ready-made teams, one per side, single players fill the rest; the sides are made so that the sums of the scores are as near as possible.

**Arena awards** (`ctrl/arena_award.go`, 2026-12-24, as `ArenaManager::OnSavePlayerData`, `SendAwardMail`; own server only). When a player is back from the arena and saved: with 5 wins or 3 losses of the day the mail goes out at once, else at `award_time` (23:00 in the data) for the wins so far. Mail 4594 with the number of wins as the title; items from `ARENA_CONFIG` for 0..5 wins, separate tables for the gold and the crystal ticket. The mails waiting for 23:00 are kept in memory, as in the original: a restart of ctrl before that loses them. There is no weekly mail to the best: the original takes it from the "best result" fields, which gs never fills, so nobody gets it there either.

**Lost connection on the cross server** (`ctrl/central_cross.go`, 2026-12-24). The data of the player goes home only after the cross line has saved it (`PlayerOfflineRe`, waits 20 s at most); `KickoutRemoteAccountRe` comes after that too. Before, ctrl took the data at once, and everything won since the last save was lost. This is for all that goes through the cross server: dungeons with group search, battlefields, the arena, the chaos war.

## Home system, part 1 (2026-12-07): house economy

DB (`handler/home_rpc.go`, `handler/home.go`) + `ctrl` (`ctrl/home_manager.go`, `ctrl/home_templ.go`).
House status: `0` free, `1` auction / bought (awaiting heartbeat), `2` owned, `3` world not open yet.
Home currency is item `2523`.

| Feature | Matching original behavior |
|---|---|
| Startup | `DBHouseInfoGet` creates all houses for worlds `55..60` (`0..519`) with status `3`, recalculates comfort; `ctrl` opens the first world and subsequent worlds when few free landmark houses remain (`home_world.txt` built in), `DBHomeNewWorldOpen`, `CommonCommand` 13 with world list to all lines |
| Template for DB | `DBTemplRegister.HomeTemplate` from `data_base.bytes` (`INDOOR_CONFIG ×4`, `HOME_CONFIG`, comfort levels, furniture, comfort rules) |
| Landmark auction `0..15` | `HomeAuction` 1503 → `DBHomeAuction` → `VDataEndSync` + `HomeAuction_Re`; checks `486/483/484/488/482/485/491/293`; outbid players get refund mail `9992` |
| Normal house / first interior | `GNormalHouseBuy` 1517 → `DBNormalHouseBuy`; `GIndoorBuy` 1547 → `DBIndoorBuy` (random open world, first free house `20..519`) |
| Heartbeat (every 3 s) | status `1` after auction end → `2` via `DBHomeInfoChange` (winner's old house is freed, maintenance and gifts transfer); daily gift reset; weekly maintenance deduction (`DBHomeMaintainMoneyDeduct`; arrears → home instance closes); `28` days unpaid → house reclaimed (mail `10074/10303`) |
| Bid revocation | `CommonCommand` 10 from GS → `DBHomeAuctionRevoke`, mail `9993` (minus fee), reply `CC 8` |
| Maintenance | `HomeMaintainQuery` 1537, `GHomeMaintainMoneyChange` 1520 (cap from `INDOOR_CONFIG`) |
| Access, announcement, guests | `HomeAccessQuery/Update` 1541/1539, `HomeAnnouncementQuery/Update` 1535/1533 (≤ 200 bytes), `HomeGet/SetVisitorMessage` 1559/1561 (last 10) |
| World house list | `NormalHouseListGet` 1531 (friend / guild / gift) |
| New world countdown | `HomeWorldOpenCountDown` 1555 (approx: `Now`/`Limit` = free landmark houses and threshold) |
| Player state sync | `CommonCommand` 10 (`SyncHostHouseInfo`) to player's line on login and updates, `CommonCommand` 17 comfort, `CommonCommand` 14 new landmark owner |
| GM | `HomeInfoChange` 1506 grants a house to an online player |

## Home system, part 2 (2026-12-07): furniture, maids, interiors

DB `handler/home_decor.go`, `ctrl` `ctrl/home_decor.go`. Payment: home coins (`2523`) and bag materials (shortage → `490`), remaining cost paid in account diamonds.

| Feature | How it works |
|---|---|
| Buying furniture | `HomeFurnitureBuy` 1508 → `DBHomeFurnitureBuy`: new indices (`max+1`), replaced special furniture goes to storage (`statu 0`), comfort recalculated; `VDataEndSync` + `_Re`, `SyncFurnitureInfo` 1557 to open home's line |
| Placing furniture | `HomeFurniturePut` 1511 → `DBHomeFurniturePut` (`ctrl` checks below; unknown index in DB → `51`) |
| Upgrading | `HomeFurnitureUpgrade` 1565 → `DBHomeFurnitureUpgrade`: two materials, old item deleted, new item receives a new index |
| Maids | `GHomeMaidGet` 1525 → `DBHomeMaidGet`; `CommonCommand` 12 → `DBHomeMaidActive` (one active) → reply `CC 11 {owner, tid, index, code}` |
| Changing interior | `GIndoorUpdate` 1550 → `DBIndoorUpdate`: price = `(new − old) × agio_rate` in coins (shortage → `494`), default furniture replaced |
| Decor mode | `CommonCommand` 11 `{owner, on/off}` → `CC 9 {owner, 0, code, flag}`; while enabled, entering guests receive error `493` |

### Furniture config validation (2026-12-08, `ctrl/home_furniture.go`)

Matches original `ctrl` prior to DB call:

- `FURNITURE_CONFIG`: furniture type, `home_type` mask (compatible interiors), `buy_type`, `livable_point_required`. Special furniture = types `3..9`; only one of each type can be active (`statu 1`) in a home.
- Buy: no home → `293`; missing furniture/interior config or interior not in mask → `485`; `buy_type 3` with comfort `< livable_point_required` → `293`. Active special furniture indices of the same type (`SpecialFurnitureIndex`) are passed to DB and moved to storage. On success, the full furniture list goes to the home's line.
- Put: no home → `483`, no interior → `485`; furniture missing config / outside mask / special furniture with `statu 0` whose index is missing or `tid` mismatches → `495` (processing stops). When enabling another special furniture item of the same type, the old one goes to DB with `statu 0` first. If no furniture updates remain for DB, original sends no reply at all — matched here.
- Upgrade: no home → `293`, config / mask → `485`; old index removed from cache, new index added, full list sent to the line.
- Owner's furniture cache (`HomeInstanceInfo`) is loaded when the home instance is created and deleted when the instance closes. Difference from original: if the cache is absent (`ctrl` restarted while a home was open or after changing interior), it is loaded from DB on demand instead of being treated as empty.

## Home system, part 3 (2026-12-07): gifts, mines, home return, debug

DB `handler/home_gift.go`, `ctrl` `ctrl/home_gift.go` (`CommonCommand` from GS `13..19`, hook in `homeCommonCommand`).
Home gift map: `0..2` small / medium / large bags, `3` grown mines, `4` harvested by guests, `5` reset time.

- `16` update bags `{owner, p1 kind, p2 count}` → `DBHomeGiftUpdate` operate `0`; sum `0..2` exceeding `HomeOwnerStoreLimit` → `498`.
- `17` collect all → operate `1` → `CommonCommand` 22 `{owner, large, medium, small}` to owner's line, guest notice, `SyncHostHouseInfo`.
- `18` mines `{owner, p1 delta}` → operate `2`; cap from comfort (`LivableConfig.GiftbagRefreshLimit`), exceeding cap `498` → `CommonCommand` 21 `{owner, delta}` to open home's line.
- `19` guest harvest `{owner, p2_64 guest, p1 count}` → operate `3`; exceeding grown count → `498`.
- `15` reclaim home (role whose house was taken away): random open world, first free normal house → `DBLandmarkActive` → status `1` → heartbeat makes it owned. Reply `CommonCommand` 16 `{role, 0, ret}` (`492` none free, `486` already owns a house).
- `13` house stock → `CommonCommand` 12 with payload `int 6, int free_normal_houses` (big-endian).
- `14` debug `{owner, p2 cmd}`: `0` — advance maintenance by 1 week, `1` — set comfort `= p1`, `2` — finish auction of house `{p2_64 world, p1 house}` now. Refusal → `CommonCommand` 15 `{owner, ret}`.

Difference: original's `DBLandmarkActive` writes a brand new empty `HouseInfo` to DB; here the saved house is reused and the exact same fields are updated (status, owner, price, diamonds, auction time).

## Home system, part 4 (2026-12-07): comfort leaderboard

`ctrl/home_top.go`, live leaderboard table `17` (original `HomeManager::UpdateHomeLivableTop`, `IntimeTopMgr::OnDeleteHome`). Entry: owner, comfort (integer), interior type, house `HOME_CONFIG` tid, world, owner name / class / gender; sort order — comfort, then interior type. Updated when a house becomes owned, when comfort changes (furniture, interior upgrade), and across all owned houses after leaderboards load; an owner who loses their house is removed from the leaderboard.

## Camp: weekly reward and reset (2026-12-07)

`ctrl/camp_reward.go` (original `CentralCampManager::Update/WeeklyProcess/ClearCampInfo`, `SyncClearDBToSrc`, `CampManager::Reward/SendReward/ClearCampInfo`, `Camp::PutRewardRoleInfo`, `PostOffice::SendTemplateMail`, `IntimeTopMgr::ClearCampWarTop`).

- Schedule: every Monday at `05:00` server time, only in odd weeks counting from `2017-05-15` (i.e., once every two weeks). At startup, if camps were last updated before the start of the current week, the same check runs immediately.
- Central (`centralcs`): `DBClearCentralCampInfo` → reset camps `1/2` to zero → `SyncClearDBToSrc` to all clusters.
- Cluster receives `SyncClearDBToSrc` → distributes rewards. Standalone `ctrl` (neither `centralcs` nor `CentralCtrlClient`) performs both the schedule check and reward distribution itself.
- Reward level: `N = CAMP_BATTLE_CONFIG.camp_score_award_tool_num` (`30` in `data_base`) split by camp scores: `l1 = int(N·s1/(s1+s2)+0.5)` (minimum `1`), `l2 = N − l1`; both `0` → `N/2` each; one `0` → `1` and `N−1`.
- Recipients: all members of camp guilds + unaffiliated camp roles. Mail — `SYSTEM_MAIL_CONFIG` template `camp_score_award_mail_id[0]` (camp 1, `10720`) / `[1]` (camp 2, `10721`), sender = template ID, type `3`; template item counts multiplied by reward level. Sent at `500` mails/s.
- Afterward: `DBClearCampInfo`, guilds reset to `camp_id 0` (including in DB), `ClearCampRewardState` sent to online participants' lines, camps zeroed, `AllCampScoreSync` sent to lines; after `217` s leaderboard `18` (camp war top) is cleared.
- `sendTemplateMail` (same file) — generic template mail helper: items × multiplier, gold, bind cash, EXP (or `base_exp × TASK_FIX_CONFIG` by role level).

Differences: unaffiliated role level is read from the role cache (original stores it in camp state); after clearing, `AllCampScoreSync` is also broadcast; one-off server-open-date reset (`OpenServerClearCamp`) and debug commands are not ported.

## Matching of team dungeons on the own server (2026-12-24)

`ctrl/platform_home.go`, `ctrl/platform_camp.go`. The queue of platform 0 on a usual (non-central) ctrl, as in the original:

- A full team is made at once on the own server. With a link to the cross server the members are handed over after `cross_base_time` (5 s); without one they wait here.
- A dungeon with `not_full_enter` starts with a team that is not full after the waiting time (5 s), on the cross server or, without one, here. So even one player gets in.
- When everybody agreed: platform team, RPC `InstanceCreate` (the line of the first member is preferred), `PlayerChangeLine` with reason 5. When the instance is closed the team becomes a usual one.
- Codes: 0x71 already in a platform team, 0x74 not the leader, 0x76 already queued, 0x18a no dungeon for a random search. A line that gives no answer for 10 s means a refusal (-1).

Not done: `min_fight_value` (0x5f).

Tests: `TestHomeTeamDungeon`, `TestHomeRandomRegister`, `TestHomeThenCross`; with gogs lines `TestPlatformDungeon`, `TestPlatformCross`.

## Snapshots of the top lists and the flowers of the week (2026-12-26)

`ctrl/top_schedule.go` (original `IntimeTopMgr::Update/FreshIntimeTop/UpdateSnapshotTable/WeeklyFlowersAward`):

- every hour the tables 2001… and the guilds 2101 (mask 4), at 5:00 also the daily group (mask 8, it has no tables), on Monday at 5:00 the flowers of the week 6013 (mask 0x10). Until now a snapshot was taken once a day, the weekly one never. Local time;
- the old place (`Oldrank`) comes from the snapshot before, 0 = was not in it;
- after the snapshot the list of murders (12) starts anew every hour, the flowers (13) every week. The clear time of table 13 tells the DB to count the flowers of a role from 0;
- lines hear about a snapshot with 868 and ask for the tables with 867. While the lists are not loaded from the DB the answer is 1 and the line asks again.

**Award for the flowers of the week**: the first 100 get the mail 6450 with the crystals for flowers that were paid with crystals and a bonus for the place: 2000, 1600, 1500 … 150 for 1–30, 100 for 31–50, 50 for 51–100 (bound crystals).

Difference: when ctrl was off on Monday at 5:00, the weekly part runs at the next start; the original would wait another week.

Tests: `TestTopMaskAt`, `TestTopSnapshots`, `TestWeeklyFlowers`.

## Not implemented yet

- Blood: the opening hours of the template are checked by the line that judges the registration (gogs and the C++ gs), ctrl does not look at them.
- `HomeOpenWorldListGet_Re` is broadcast by original to gates with `uclient_sid 0` (reaches nobody) — omitted.
