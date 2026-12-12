--[[
	创建人：赵熙昀
	用途：DPS统计怪
]]--
local tid = 0
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
    aiObj:Say("DPS统计",1,1)
	local tid = aiObj:GetSelfTID()
	aiObj:SelfBuff(1004,1)
	aiObj:Say("给自己上buff",1,1)
end

function Battle(aiObj)
     aiObj:Say("Start",1,1)
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then
        local hp,maxhp=aiObj:GetSelfHP()
        local d=maxhp-hp
        local usetime=(999-remain_count+1)*5
        local dps=math.ceil(d/usetime)
        aiObj:Say("战斗进行了，"..usetime.."秒，战斗dps为："..dps,1,1)
	--	aiObj:ReCall(aiObj:TargetFirst(),0,0,0)
	end
	if timerid == 2 then
		aiObj:SelfDisappear()
	end

end
function OnDeath(aiObj,idAttacker)
end

function OnReborn(aiObj)
---当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
end

function OnStartCombat(aiObj)
---当战斗开始时调用，此调用早于Battle开始执行
     aiObj:Say("Start",1,1)
     aiObj:CreateTimer(1,5,999, 1, 0)	--创建计数器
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

function OnScriptEvent(aiObj, who, param1, param2)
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

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
	if tid == 12 then
		aiObj:CreateTimer(2, 15, 1, 1,0)--创建15秒后自杀定时器
	end
end

--*****************************************************************************************
---------副本专用事件函数，
function InstOnPlayerAccess(aiObj, who, action, num)
--[[当玩家进入或退出副本时调用
who是玩家id, action为玩家行为,1表示进入,2表示离开, num为还在副本中的玩家人数,该函数只作用于玩家,对宠物不起作用
]]--
end

function InstOnDeath(aiObj, killer, master, victim, skill_id, skill_level)
--[[当副本内玩家或怪物死亡时调用
killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id,
skill_id, skill_level为杀人者最后一击使用的技能和等级(持续掉血技能死亡如何处理?)
]]--
end

function OnMoveToEnd(aiObj)						---当moveto结束后调用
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
