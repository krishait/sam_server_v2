# Pay activities (cards and packs) after a top-up

2026-12-08. Ported from the original gamedb `AddCash::Handle` -> `OnPayActivity` + `PayActivityNotify`.

Charge.xml items with `itemType="0"` and an `activityID` (billing AddCash goods_type 0, activity_tid > 0):

| item | activity | act_templ.txt | effect |
|---|---|---|---|
| com.longtugame.jymf.y1 | 14 MonthlyCard | award_cond 12, param1 0 | 30 days |
| com.longtugame.jymf.z1 | 32 WeekCard | award_cond 12, param1 1 | 7 days |

What gamedb (Go DB, `internal/handler/pay_activity.go`) does inside the AddCash transaction:

- the template comes from `act_templ.txt` (the original gamedb file). Lookup order: `act_templ` in the db config
  (yaml `act_templ:` or `[DBServer] act_templ =`), `data_dir/`, the database dir, the working dir, `db/`, `config/tab/`.
  The file is re-read when it changes. Without the file only 14 and 32 are known (built in), with a log warning;
- checks like `IsActivityExpire` (invisible_server_list, visible_server, visible_role from RoleDetail.return_data,
  open_time_type 0/1/3/5; type 2 counts from DB open time, which net_v2 does not keep);
- award_cond must be 5, 8, 11, 12 or 14. The same tid+idx already in RoleDetail.role_activity_record: cond 12 queues
  the new card after the newest one, any other cond refuses ("activity exist");
- cond 12: record_time = max(last + 30 d / 7 d, today 05:00 (GetDailyBegin));
- cond 11: param1 1 = template mail threshold_list[idx] (DBCallSendTemplateMail to ctrl), param1 2 = notify only;
- else a RoleActivityRecord{tid, idx, record_time} goes into the role detail.

After the transaction, gamedb sends to ctrl: CashNotify, ChargeAwardNotify (SendChargeAwardNotify), PayActivityNotify
{roleid, tid, idx, record_time}, then AddCash_Re. Ctrl passes PayActivityNotify to the role's line; gs starts the card
task and refuses another purchase while the card is active. An offline role gets the record from its detail at login.

Pay activities no longer go into Account.charge_award (the original keeps only charge conds 1/2/3/31 there).

Ctrl `ChargeAwardNotify` (mail_chat.go): an online role gets it with its uclient_sid (gamedb sends 0 after AddCash);
when nobody is online it is dropped, like the original (it used to be broadcast to all gates).

Top-up activities (award_cond 1, 2, 31) are counted since 2026-12-23 as in the original: `internal/handler/charge_award.go`
(OnChargeActivity, RefreshChargeAward, DBAcceptChargeAward). AwardMask holds the steps that wait to be taken, a step
that was not reached or was taken before is refused with 0x1ae, items go into the bag of the role. This concerns the
C++ lines too. Not ported: the mail for the first top-up of an exact sum (cond 1, param1 1).
