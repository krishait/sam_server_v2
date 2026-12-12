--[[
	创建人：zhukewei
	用途：变身大作战
]]--
function Main(aiObj)---主函数，在非战斗状态会被持续执行
		local tid = aiObj:GetSelfTID()
		if tid == 14108 then
			--aiObj:Say("main",0, 1, true)
			aiObj:CreateTimer(6, 55, 1, false, 0)
			aiObj:CreateTimer(5, 5, 1, false, 0)
			aiObj:CreateTimer(7, 23, 0, false, 0)
			aiObj:CastSkill(14108 , 1700, 1)
		end
		if tid == 14121 then
			--aiObj:Say("ziwuti master",0, 1, false)
			aiObj:CreateTimer(3, 23, 0, true, 0)
		end
		if tid == 14204 then
			--aiObj:Say("zhangai master",0, 1, false)
			aiObj:CreateTimer(4, 60, 0, true, 0)
		end
		if tid == 14283 then
			--aiObj:Say("fanglangwang",0, 1, false)
			aiObj:CreateTimer(2, 120, 0, true, 0)
		end
		if tid == 14528 then
			aiObj:CreateTimer(8, 1, 1, true, 0)
		end
end
function Battle(aiObj)
end
function OnDeath(aiObj,idAttacker)
---aiObj:Say("我死啦！",0)
---当AI对象死亡时会被调用
end

function OnReborn(aiObj)
---当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
end

function OnStartCombat(aiObj)
---当战斗开始时调用，此调用早于Battle开始执行
end

local function featureAI(aiObj)
---BOSS战特征策略
end

function OnEndCombat(aiObj)
---战斗结束时调用
end

function OnPathEnd(aiObj,pathid)
---当走完一条路线时调用
end

function OnKillTarget(aiObj,idWho)
---当杀死一个对象时调用
end

function OnGreeting(aiObj,who,faction)
---当服务NPC呗玩家对话时调用
end

function OnScriptEvent(aiObj, who, param1, pararm2)
--[[当其他NPC给此对象发送策略时调用
玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为。
who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。
]]--
end

function OnSkillAttacked(aiObj, who, master, skill_id)
--[[当其它对象用某技能id攻击aiObj时调用
who-攻击者，master－若被宠物攻击，其主人id
]]--
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
		if timerid == 1  then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2 ---释放技能1
			--aiObj:Say("come to timer 1",0, 1, false)
			aiObj:CastSkill(14108 , 1700, 1) ---集体变身
			aiObj:CreateTimer(6, 55, 1, false, 0)
		end
		if timerid == 2  then
			--aiObj:Say("timer 2",0, 1, false)
			aiObj:CastSkill(14283 , 1706, 1) ----召唤放浪王子物体
			aiObj:Say("$dialog3412",1,0)  ----放浪王变身刷新啦
		end
		if timerid == 3  then
			--aiObj:Say("come to timer 3",0, 1, false)
			aiObj:CastSkill(14121 , 1701, 1) ---召唤变身子物体
		end
		if timerid == 4  then
			--aiObj:Say("come to timer 4",0, 1, false)
			aiObj:CastSkill(14204 , 1707, 1) ---召唤障碍子物体
		end
		if timerid == 5 then
			--aiObj:Say("come to timer 5",0, 1, false)
			aiObj:CastSkill(14108 , 1700, 1)
			aiObj:Say("$dialog3418",1,0)
		end
		if timerid == 6 then
			aiObj:Say("$dialog3414",1,0)
			aiObj:CreateTimer(1, 5, 1, false, 0)
		end
		if timerid == 7  then
			aiObj:Say("$dialog3413",1,0) ---变身球刷新啦
		end
		if timerid == 8  then
			aiObj:CastSkill(14528 , 1772, 1) ---召唤障碍子物体
			aiObj:CreateTimer(9, 150, 1, true, 0)
		end
		if timerid == 9  then
			aiObj:CastSkill(14528 , 1772, 1) ---召唤障碍子物体
		end
end

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end
--*****************************************************************************************
---------副本专用事件函数，
function InstOnPlayerAccess(aiObj, who, action, num)
--[[当玩家进入或退出副本时调用
who是玩家id, action为玩家行为,1表示进入,2表示离开, num为还在副本中的玩家人数,该函数只作用于玩家,对宠物不起作用
]]--
	if tid == 14108 then
		aiObj:CreateTimer(5, 5, 1, false, 0)
	end
end

function InstOnDeath(aiObj, killer, master, victim, skill_id, skill_level)
--[[当副本内玩家或怪物死亡时调用
killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id,
skill_id, skill_level为杀人者最后一击使用的技能和等级(持续掉血技能死亡如何处理?)
]]--
end

function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level)
--[[当副本内怪物使用技能时调用,仅限首领级怪物
caster为释放者id,target为其目标id,skill_id为使用的技能id,skill_level为使用技能的等级
]]--
end
--*****************************************************************************************
function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end

