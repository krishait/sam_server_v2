AIOBJ = { };

-- AIOBJ 里元素说明
-- _policy 			ai_policy 指针
-- _non_combat_set		非战斗状态下的操作集
-- _combat_set			战斗状态下的操作集
-- _call_state			当前处于什么调用状态 0 非战斗 hearbeat 1 战斗heartbeat 2 回调函数
-- _timerlist			timerlist
-- _main_thread			main函数协程
-- _combat_thread		

require "config/aiscript/publicfunction"
-------------------------------------------------------------------------------------------------------------------
--下面是提供的接口
-------------------------------------------------------------------------------------------------------------------

function AIOBJ:Say(str, typ, bub)
	return _AIOBJ_Say(AIOBJ._policy, str, typ or 0, bub == nil and true or bub);
end

function AIOBJ:Wisper(who, str)
	return _AIOBJ_Wisper(AIOBJ._policy, who, str);
end

function AIOBJ:GetSelfMovePos(x, y, z)
	return _AIOBJ_GetSelfMovePos(AIOBJ._policy, x, y, z);
end

function AIOBJ:GetSelfPos()
	return _AIOBJ_GetSelfPos(AIOBJ._policy);
end

function AIOBJ:GetSelfID()
	return _AIOBJ_GetSelfID(AIOBJ._policy);
end

function AIOBJ:GetSelfHP()
	return _AIOBJ_GetSelfHP(AIOBJ._policy);
end

function AIOBJ:GetSelfBP()
	return _AIOBJ_GetSelfBP(AIOBJ._policy);
end

function AIOBJ:ActiveSpawner(ctrlid, active)
	return _AIOBJ_ActiveSpawner(AIOBJ._policy, ctrlid, active);
end

function AIOBJ:SelfDisappear()
	return _AIOBJ_SelfDisappear(AIOBJ._policy);
end

function AIOBJ:ChangeStrongFactor(strong_factor, scale_time)
	return _AIOBJ_ChangeStrongFactor(AIOBJ._policy, strong_factor, scale_time);
end

function AIOBJ:NPCTransform(tid)
	return _AIOBJ_NPCTransform(AIOBJ._policy, tid);
end 

function AIOBJ:SimpleTransform(tid)
	return _AIOBJ_SimpleTransform(AIOBJ._policy, tid);
end 

function AIOBJ:ChangePath(newpath, newpath_type, move_mode)
	return _AIOBJ_ChangePath(AIOBJ._policy, newpath, newpath_type, move_mode);
end

function AIOBJ:CreateMine(summon_id)
	return _AIOBJ_CreateMine(AIOBJ._policy, summon_id);
end

function AIOBJ:CreateMob(summon_id, mapid, x, y, z, range)
	return _AIOBJ_CreateMob(AIOBJ._policy, summon_id, mapid, x, y, z, range);
end

function AIOBJ:DropItem(drop_table_id)
	return _AIOBJ_DropItem(AIOBJ._policy, drop_table_id);
end

function AIOBJ:IsTargetPlayer(target)
	return _AIOBJ_IsTargetPlayer(AIOBJ._policy, target);
end

function AIOBJ:GetSelfTID()
	return _AIOBJ_GetSelfTID(AIOBJ._policy);
end

function AIOBJ:IsSelfInCombat()
	return _AIOBJ_IsSelfInCombat(AIOBJ._policy);
end

function AIOBJ:ChangeFaction(factionid)
        return _AIOBJ_ChangeFaction(AIOBJ._policy, factionid);
end

function AIOBJ:GetSelfProfession()
        return _AIOBJ_GetSelfProfession(AIOBJ._policy);
end

function AIOBJ:GetPortraitSkillLevel(skill_id)
        return _AIOBJ_GetPortraitSkillLevel(AIOBJ._policy, skill_id);
end

function AIOBJ:GetSelfState()
        return _AIOBJ_GetSelfState(AIOBJ._policy);
end

function AIOBJ:GetAllTargetid()
        return _AIOBJ_GetAllTargetid(AIOBJ._policy);
end

function AIOBJ:GetInvincibleBuffInfo(tarid)
        return _AIOBJ_GetInvincibleBuffInfo(AIOBJ._policy, tarid);
end

function AIOBJ:GetSkillCD(skillid, level)
        return _AIOBJ_GetSkillCD(AIOBJ._policy, skillid, level);
end

function AIOBJ:CheckCurSkillType(tarid, typeid)
        return _AIOBJ_CheckCurSkillType(AIOBJ._policy, tarid, typeid);
end

function AIOBJ:ChangeTarget(dst)
        return _AIOBJ_ChangeTarget(AIOBJ._policy, dst);
end

function AIOBJ:GetSkillDistance(skillid, target)
        return _AIOBJ_GetSkillDistance(AIOBJ._policy, skillid, target);
end

function AIOBJ:StartMoveWhileSkilling(mindis, maxdis, target, intellv, mvrate, mvrate_between)
	return _AIOBJ_StartMoveWhileSkilling(AIOBJ._policy, mindis, maxdis, target, intellv, mvrate, mvrate_between)
end

function AIOBJ:GetSystemTime()
	return _AIOBJ_GetSystemTime(AIOBJ._policy)
end

function AIOBJ:GetSelfWorldID()
	return _AIOBJ_GetSelfWorldID(AIOBJ._policy)
end
 
function AIOBJ:DoLog(log)
	return _AIOBJ_DoLog(AIOBJ._policy, log);
end

--仇恨函数
function AIOBJ:AggroFade()
	return _AIOBJ_AggroFade(AIOBJ._policy);
end

function AIOBJ:AggroTargetFade(target)
	return _AIOBJ_AggroTargetFade(AIOBJ._policy, target);
end

function AIOBJ:AggroTaunted(target)
	return _AIOBJ_AggroTaunted(AIOBJ._policy, target);
end

function AIOBJ:AggroSwap(index1, index2)
	return _AIOBJ_AggroSwap(AIOBJ._policy, index1, index2);
end

function AIOBJ:AggroRegroup()
	return _AIOBJ_AggroRegroup(AIOBJ._policy);
end

function AIOBJ:AggroCount()
	return _AIOBJ_AggroCount(AIOBJ._policy);
end

function AIOBJ:AggroValue(index)
	return _AIOBJ_AggroValue(AIOBJ._policy, index);
end

function AIOBJ:AggroAdd(id, value)
	return _AIOBJ_AggroAdd(AIOBJ._policy, id, value);
end

function AIOBJ:ScanEnemy(radius, find_npc, find_player)
	return _AIOBJ_ScanEnemy(AIOBJ._policy, radius, find_npc, find_player);
end

function AIOBJ:SeekHelp(target_tid, seek_radius)
	return _AIOBJ_SeekHelp(AIOBJ._policy, target_tid, seek_radius);
end

-- ai_task相关操作
function AIOBJ:Flee(target)
-- 要根据当前状况修改
	return _AIOBJ_Flee(AIOBJ._policy, target);
end

function AIOBJ:CastSkill(target, skill, skill_level)
-- 要根据当前状况修改
	return _AIOBJ_CastSkill(AIOBJ._policy, target, skill, skill_level);
end

function AIOBJ:SelfBuff(buff_id, param)
	return _AIOBJ_SelfBuff(AIOBJ._policy, buff_id, param);
end

function AIOBJ:Attack(target)
-- 要根据当前状况修改
	return _AIOBJ_Attack(AIOBJ._policy, target, 0);
end

function AIOBJ:InstantSkill(target, skill, skill_level)
	return _AIOBJ_InstantSkill(AIOBJ._policy, target, skill, skill_level);
end

function AIOBJ:KeepSilence(second)
	return _AIOBJ_KeepSilenceTask(AIOBJ._policy, second);
end

function AIOBJ:ClearAITask()
	return _AIOBJ_ClearAITask(AIOBJ._policy);
end

function AIOBJ:ServerID()
	return _AIOBJ_ServerID(AIOBJ._policy);
end

function AIOBJ:MapID()
	return _AIOBJ_MapID(AIOBJ._policy);
end

function AIOBJ:RegisterNameID(name)
	return _AIOBJ_RegisterNameID(AIOBJ._policy, name);
end

function AIOBJ:UnregisterNameID()
	return _AIOBJ_RegisterNameID(AIOBJ._policy, 0);
end

function AIOBJ:GetNameID()
	return _AIOBJ_GetNameID(AIOBJ._policy);
end

function AIOBJ:SendScriptEvent(target, param1, param2)
	return _AIOBJ_SendMessage(AIOBJ._policy, target, param1, param2);
end

function AIOBJ:QueryByName(nameid)
	return _AIOBJ_QueryByName(AIOBJ._policy, nameid);
end     

function AIOBJ:QueryObject(id)
	return _AIOBJ_QueryObject(AIOBJ._policy, id);
end     

function AIOBJ:ChgMoveSpeed(high_speed)
	return _AIOBJ_ChgMoveSpeed(AIOBJ._policy, high_speed);
end     

-- 目标确定
function AIOBJ:TargetCombo(combo)
	return _AIOBJ_TargetCombo(AIOBJ._policy, combo);
end

function AIOBJ:TargetMostMP()
	return _AIOBJ_TargetMostMP(AIOBJ._policy);
end

function AIOBJ:TargetMostHP()
	return _AIOBJ_TargetMostHP(AIOBJ._policy);
end

function AIOBJ:TargetLeastHP()
	return _AIOBJ_TargetLeastHP(AIOBJ._policy);
end

function AIOBJ:TargetSecRand()
	return _AIOBJ_TargetSecRand(AIOBJ._policy);
end

function AIOBJ:TargetSecond()
	return _AIOBJ_TargetSecond(AIOBJ._policy);
end

function AIOBJ:TargetFirst()
	return _AIOBJ_TargetFirst(AIOBJ._policy);
end

function AIOBJ:TargetFar()
	return _AIOBJ_TargetFar(AIOBJ._policy);
end

function AIOBJ:TargetNear()
	return _AIOBJ_TargetNear(AIOBJ._policy);
end

-- 全局数据
function AIOBJ:GetGlobalData(index)
	return _AIOBJ_GetGlobalData(index);
end

function AIOBJ:ModifyGlobalData(index, value)
	return _AIOBJ_ModifyGlobalData(index, value);
end

function AIOBJ:SetGlobalData(index, value)
	return _AIOBJ_SetGlobalData(index, value);
end

-- 场景参数
function AIOBJ:GetSceneData(index)
	return _AIOBJ_GetSceneData(AIOBJ._policy, index);
end

function AIOBJ:ModifySceneData(index, value)
	return _AIOBJ_ModifySceneData(AIOBJ._policy, index, value);
end

function AIOBJ:SetSceneData(index, value)
	return _AIOBJ_SetSceneData(AIOBJ._policy, index, value);
end

function AIOBJ:GetString(space, str_id)
	return "$key" .. space .. "_" .. str_id;
end

function AIOBJ:GetHeight(x, z)
	return _AIOBJ_GetHeight(AIOBJ._policy, x, z);
end

function AIOBJ:RemoveAggroTar(tar)
	return _AIOBJ_RemoveAggroTar(AIOBJ._policy, tar);
end

function AIOBJ:GetFakeProfID()
	return _AIOBJ_GetFakeProfID(AIOBJ._policy);
end

function AIOBJ:AddMoveTask(x, y, z)
	return _AIOBJ_AddMoveTask(AIOBJ._policy, x, y, z)
end

function AIOBJ:SetForbidBeSelected(state)
	return _AIOBJ_SetForbidBeSelected(AIOBJ._policy, state)
end

function AIOBJ:LongJump(x, y, z)
	return _AIOBJ_LongJump(AIOBJ._policy, x, y, z)
end

function AIOBJ:GetPortraitSkillInfo()
	return _AIOBJ_GetPortraitSkillInfo(AIOBJ._policy)
end

function AIOBJ:ForceMove(forcemove_id)
        return _AIOBJ_AddForceMoveTask(AIOBJ._policy, forcemove_id);
end

function AIOBJ:LearnSkillToTemplateLevel(skillid)
	return _AIOBJ_LearnSkillToTemplateLevel(AIOBJ._policy, skillid);
end
--------------------------------------------------------------------------------------------------
--新添加的接口接着上面写
--------------------------------------------------------------------------------------------------
--------------------------------------------------------------------------------------------------
--LUA实现接口
--------------------------------------------------------------------------------------------------
function AIOBJ:CreateTimer(timerid, timer_period, timer_count, timer_in_combat, timer_arg)
	if(AIOBJ._timerlist[timerid]) then
		return false;
	end

	if(timer_count < 0 or timer_period <= 0) then 
		return false; 
	end;
	
	AIOBJ._timerlist[timerid] = { id= timerid, period = timer_period, count = timer_count, countdown = timer_period, arg = timer_arg, combat = timer_in_combat};
	return true;
end

function AIOBJ:AddTimerCount(index)
	if(AIOBJ._timerlist[index]) then
		AIOBJ._timerlist[index].count = AIOBJ._timerlist[index].count + 1
		return true;
	end

	return false;
end

function AIOBJ:RemoveTimer(timerid)
	AIOBJ._timerlist[timerid] = nil;
end

function AIOBJ:MoveTo(x,y,z)
	if(AIOBJ._call_state == 2) then 
		return; 
	end;

	repeat
		if(not _AIOBJ_AddMoveTask(AIOBJ._policy,x,y,z)) then
			AIOBJ:Sleep(5);
		end
		coroutine.yield(nil);   --nil mean nothing
	--检查坐标是否达到
	until _AIOBJ_CheckSelfDistance(AIOBJ._policy, x,y,z) < 3;
end

function AIOBJ:Sleep(t)
	local op = AIOBJ:GetCurSet();
	if(op) then
		op.sleep_counter = t;
		coroutine.yield(1);     --1 mean sleep
	end
end

function AIOBJ:GetCurSet()
	if(AIOBJ._call_state == 0) then 
		return AIOBJ._non_combat_set;
	else 
		if(AIOBJ._call_state == 1) then 
			return AIOBJ._combat_set;
		end
	end
	return nil;
end

function AIOBJ:GetLevelTop(num)
        return _AIOBJ_GetLevelTop(AIOBJ._policy, num);
end

function AIOBJ:DeliverTask(who, taskid)
        return _AIOBJ_DeliverTask(AIOBJ._policy, who, taskid);
end

function AIOBJ:GiveUpTask(who, taskid)
        return _AIOBJ_GiveUpTask(AIOBJ._policy, who, taskid);
end

function AIOBJ:ReCall(who, x, y, z)
	return _AIOBJ_ReCall(AIOBJ._policy, who, x, y, z)
end

function AIOBJ:IsPurgatoryWarDay()
	return _AIOBJ_IsPurgatoryWarDay(AIOBJ._policy)
end

function AIOBJ:GetOnlineNumber()
	return _AIOBJ_GetOnlineNumber(AIOBJ._policy)
end

function AIOBJ:GetWeddingPlayerName(groom, bride)
	return _AIOBJ_GetWeddingPlayerName(AIOBJ._policy, groom, bride)
end

function AIOBJ:IsCampWarDay()
        return _AIOBJ_IsCampWarDay(AIOBJ._policy)
end

function AIOBJ:GetTeamInstMemberCount()
	return _AIOBJ_GetTeamInstMemberCount(AIOBJ._policy)
end

function AIOBJ:GetHouseInfo(house_id)
	return _AIOBJ_HomeInfo(AIOBJ._policy, house_id);
end

-------------------------------------------------------------------------------------------------------------------
--下面是一些逻辑封装函数
-------------------------------------------------------------------------------------------------------------------
function Init(x)
	AIOBJ._main_thread = coroutine.create(AIMain)
	AIOBJ._policy = x;

	AIOBJ._non_combat_set = {};
	AIOBJ._combat_set = {};
	AIOBJ._timerlist = {};
end


function AIMain()
	Main(AIOBJ);
end

function AICombat()
	Battle(AIOBJ);
end

function Heartbeat()
	ProcessTimer();
	if(not ProcessSleep(AIOBJ._non_combat_set)) then 
		return 
	end

	AIOBJ._call_state = 0;
	if(not AIOBJ._main_thread) then 
		return 
	end

	local rst;
	rst,AIOBJ._non_combat_set.value = coroutine.resume(AIOBJ._main_thread);
end

function CombatHeartbeat()
	ProcessTimer();
	if(not AIOBJ._combat_thread) then
		AIOBJ._combat_thread = coroutine.create(AICombat);
	end

	if(not ProcessSleep(AIOBJ._combat_set)) then 
		return 
	end

	AIOBJ._call_state = 1;
	local rst;
	rst,AIOBJ._combat_set.value = coroutine.resume(AIOBJ._combat_thread);
end

function ProcessTimer()
	local k, v;
	for k,v in pairs(AIOBJ._timerlist) do
		if(v and (type(v) == "table")) then
			v.countdown = v.countdown -1;
			if(v.countdown <= 0) then
				OnEventTimer(v.id, v.period, v.count, v.arg);
				v.countdown = v.period;
				if(v.count > 0) then
					v.count = v.count -1;
					if(v.count <= 0) then 
						AIOBJ._timerlist[k] = nil; 
					end;
				end
			end
		end
	end
end

function ProcessSleep(op)
	if(op and op.value) then
		local rst = op.value;
		if(rst == 1) then
			if(op.sleep_counter and op.sleep_counter > 0) then
				op.sleep_counter = op.sleep_counter - 1;
				return false;
			end;

			if( (not op.sleep_counter) or op.sleep_counter <= 0) then
				op.sleep_counter = 0;
				op.value = nil;
			end
		end
	end
	return true;
end

function ClearCombatTimer()
	local k, v;
	for k,v in pairs(AIOBJ._timerlist) do
		if(v and (type(v) == "table") and v.combat) then
			AIOBJ._timerlist[k] = nil;
		end
	end
end

-----------------------------------------------------------------------------------------
--回调函数
-----------------------------------------------------------------------------------------

function OnEventDeath(attacker)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnDeath(AIOBJ,attacker);
	AIOBJ._call_state = tmp;

--清空当前主线程
	AIOBJ._main_thread = nil;
	AIOBJ._non_combat_set.value = nil;
	AIOBJ._non_combat_set.sleep_counter = 0;

end

function OnEventPathEnd(pathid)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnPathEnd(AIOBJ,pathid);
	AIOBJ._call_state = tmp;
end

function OnEventEndCombat()
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnEndCombat(AIOBJ);

	AIOBJ._combat_thread  = nil;
	AIOBJ._combat_set.value = nil;
	AIOBJ._combat_set.sleep_counter = 0;

	ClearCombatTimer();
	AIOBJ._call_state = tmp;
end

function OnEventStartCombat()
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnStartCombat(AIOBJ);
	AIOBJ._call_state = tmp;
end

function OnEventReborn()
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnReborn(AIOBJ);
	AIOBJ._call_state = tmp;

--重建主线程
	AIOBJ._main_thread = coroutine.create(AIMain);
	AIOBJ._non_combat_set.value = nil;
	AIOBJ._non_combat_set.sleep_counter = 0;
end

function OnEventKillTarget(who)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnKillTarget(AIOBJ,who);
	AIOBJ._call_state = tmp;
end

function OnEventMoveToEnd()
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnMoveToEnd(AIOBJ);
	AIOBJ._call_state = tmp;
end

function OnEventTriggerQte(target)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnTriggerQte(AIOBJ, target);
	AIOBJ._call_state = tmp;
end

function OnEventGreeting(who, faction)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnGreeting(AIOBJ, who,faction);
	AIOBJ._call_state = tmp;
end	

function OnEventSkillAttacked(who, master, skill_id)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnSkillAttacked(AIOBJ, who, master, skill_id);
	AIOBJ._call_state = tmp;
end

function OnEventScriptMsg(who, param1,param2)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnScriptEvent(AIOBJ, who, param1, param2);
	AIOBJ._call_state = tmp;
end

function OnEventTimer(timerid, period,remain_count, arg)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnScriptTimer(AIOBJ, timerid, remain_count,arg);
	AIOBJ._call_state = tmp;
end

function OnInstancePlayerOper(player_id, oper)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	InstOnPlayerAccess(AIOBJ, player_id, oper);
	AIOBJ._call_state = tmp;
end

function OnInstanceDeath(killer, master, victim)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	InstOnDeath(AIOBJ, killer, master ,victim);
	AIOBJ._call_state = tmp;
end

function OnInstanceSkill(caster, target, skill_id, skill_level)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	InstOnSkillGO(AIOBJ, caster, target, skill_id, skill_level);
	AIOBJ._call_state = tmp;
end

function OnCastSkillStart(skill_id)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnSkillStart(AIOBJ, skill_id);
	AIOBJ._call_state = tmp;
end


function OnCastSkillEnd(skill_id)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnSkillEnd(AIOBJ, skill_id);
	AIOBJ._call_state = tmp;
end

function OnForceMoveEnd(forcemove_id)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnForceMoveEnd(AIOBJ, skill_id);
	AIOBJ._call_state = tmp;
end

function OnWedding(groom_rid, bride_rid)
	local tmp = AIOBJ._call_state;
	AIOBJ._call_state = 2;
	OnWeddingStart(AIOBJ, groom_rid, bride_rid)
	AIOBJ._call_state = tmp;
end

---------------------------------------------------------------------------------------------------

---------------------------------------------------------------------------------------------------
--未写入help的接口
---------------------------------------------------------------------------------------------------

function AIOBJ:GetDropOwnerList()
        return _AIOBJ_GetDropOwnerList(AIOBJ._policy);
end


function AIOBJ:GetLeagueReputation(repuid)
        return _AIOBJ_GetLeagueReputation(AIOBJ._policy, repuid);
end

function AIOBJ:ModifyLeagueReputation(repuid, delta)
        return _AIOBJ_ModifyLeagueReputation(AIOBJ._policy, repuid, delta);
end

function AIOBJ:GetLeagueLevel()
        return _AIOBJ_GetLeagueLevel(AIOBJ._policy);
end


function AIOBJ:GetLeagueRank(tableid)
        return _AIOBJ_GetLeagueRank(AIOBJ._policy, tableid);
end

function AIOBJ:SetPortraitInfo(id, scale)
        return _AIOBJ_SetPortraitInfo(AIOBJ._policy, id, scale);
end

function AIOBJ:GetPortraitSkillList()
        return _AIOBJ_GetPortraitSkillList(AIOBJ._policy);
end

function AIOBJ:GetTableTop(tableid, rank)
        return _AIOBJ_GetTableTop(AIOBJ._policy, tableid, rank);
end

function AIOBJ:GetLeagueMaster()
        return _AIOBJ_GetLeagueMaster(AIOBJ._policy);
end

function AIOBJ:GetLeagueIncReputation(repukey, repuid)
        return _AIOBJ_GetLeagueIncReputation(AIOBJ._policy, repukey, repuid);
end

function AIOBJ:GetLeaderId()
        return _AIOBJ_GetLeaderId(AIOBJ._policy);
end

function AIOBJ:SendQTESkill(target, distance)
        return _AIOBJ_TriggerQTE(AIOBJ._policy, target, distance);
end

function AIOBJ:GetAttackerReputation(repuid)
        return _AIOBJ_GetAttackerReputation(AIOBJ._policy, repuid);
end

function AIOBJ:GetDefenderReputation(repuid)
        return _AIOBJ_GetDefenderReputation(AIOBJ._policy, repuid);
end

function AIOBJ:CameraLockLook(target, look_target, second)
        return _AIOBJ_CameraLockLook(AIOBJ._policy, target, look_target, second);
end

function AIOBJ:CameraLockPos(target, x, y, z, second)
        return _AIOBJ_CameraLockPos(AIOBJ._policy, target, x, y, z, second);
end

function AIOBJ:GetInstanceDifficulty()
	return _AIOBJ_GetInstanceDifficulty(AIOBJ._policy);
end
