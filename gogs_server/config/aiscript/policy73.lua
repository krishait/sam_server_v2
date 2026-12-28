--[[
	创建人：田明东
	用途：婚礼主持
]]--


local off1 = 0
function Main(aiObj)---主函数，在非战斗状态会被持续执行
	local tid = aiObj:GetSelfTID()
	if tid == 12237 then --------=墨迹鸟出生
		aiObj:CreateTimer(1,5, 1, false, 0)
	elseif tid == 12706 then-------------------主控怪出生
		aiObj:SetSceneData(1,0)
		aiObj:CreateTimer(4,2, 0, false, 0)
		--aiObj:Say("主控怪出生！",1,true)
	end
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
local tid = aiObj:GetSelfTID()
	if tid == 12237 then --------=墨迹鸟出生
		aiObj:CreateTimer(2,30, 1, true, 0)------------------30S后大法师出现
		--aiObj:Say("墨迹鸟进战斗场景参数1="..aiObj:GetSceneData(1).."！",1,true)
		--aiObj:Say("创建定时器5号，30秒后大法师出生！",1,true)
	end
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)---当计时器到时后如何操作。
	if timerid == 1 then--------------------------出生后5s转阵营，并30s后大法师出生
		aiObj:ChangeFaction(9)----------------------出生5秒后变成敌对阵营，开始战斗
	end

	if timerid == 2 then
		aiObj:ActiveSpawner(785,true) -----------------------大法师出生
		--aiObj:Say("大法师出来了",1,true)
		aiObj:CreateTimer(3,15, 1, true, 0)------------------15S后转阵营跑路
	end

	if timerid == 3 then
		--aiObj:ChangeFaction(10)---------------------------转阵营
		aiObj:AddMoveTask(31,0,151) ----------------------跑路
		aiObj:SetSceneData(1,1)
		aiObj:CreateTimer(5,10, 1, true, 0)------------------10S后消失
	end

	if timerid == 4 then ----------------------------主控怪检测场景参数
		--aiObj:Say("主控怪走到定时器4，场景参数1="..aiObj:GetSceneData(1).."！",1,true)
		if aiObj:GetSceneData(1) >= 2 and off1 == 0 then -------------------------主控怪检测到墨迹鸟消失，自杀出本
			aiObj:Sleep(10)	--等待一定时间
			--aiObj:Say("主控怪准备对自己释放自杀技能",1,true)
			aiObj:CastSkill(12706, 1523, 1)
			--aiObj:Say("自杀",1,true)
			off2 = 1
		end
	end

	if timerid == 5 then
		aiObj:SetSceneData(1,2)
		aiObj:SelfDisappear() -------------------------------10秒后消失
	end

end
function OnDeath(aiObj,idAttacker)
	-- gogs: killed before its time was up: the fight is won all the same
	if aiObj:GetSelfTID() == 12237 then
		aiObj:SetSceneData(1,2)
	end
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
---aiObj:Say("战斗结束，你们这些残渣！",0)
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

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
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
