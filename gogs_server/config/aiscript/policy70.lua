--[[
	创建人：田明东
	用途：婚礼主持
]]--


local X = 2

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
		 aiObj:CreateTimer(1,X, 1, false, 0)
		 aiObj:CreateTimer(2,X+30, 1, false, 0)
		 aiObj:CreateTimer(3,X+60, 1, false, 0)
		 aiObj:CreateTimer(4,X+90, 1, false, 0)
		 aiObj:CreateTimer(5,X+120, 1, false, 0)
		 aiObj:CreateTimer(6,X+150, 1, false, 0)
		 aiObj:CreateTimer(7,X+180, 1, false, 0)
		 aiObj:CreateTimer(8,X+210, 1, false, 0)
		 aiObj:CreateTimer(9,X+240, 1, false, 0)
		 aiObj:CreateTimer(10,X+270, 1, false, 0)
		 aiObj:CreateTimer(11,X+300, 1, false, 0)
		 aiObj:CreateTimer(12,X+330, 1, false, 0)
		 aiObj:CreateTimer(13,X+360, 1, false, 0)
		 aiObj:CreateTimer(14,X+390, 1, false, 0)
		 aiObj:CreateTimer(15,X+420, 1, false, 0)
		 aiObj:CreateTimer(16,X+450, 1, false, 0)
		 aiObj:CreateTimer(17,X+480, 1, false, 0)
		 aiObj:CreateTimer(18,X+510, 1, false, 0)
		 aiObj:CreateTimer(19,X+540, 1, false, 0)
		 aiObj:CreateTimer(20,X+570, 1, false, 0)
		 aiObj:CreateTimer(21,X+600, 1, false, 0)
		 aiObj:CreateTimer(22,X+630, 1, false, 0)
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	 if timerid == 1 then
		 aiObj:Say(aiObj:GetString(70, 1),0,1)
     end
	 if timerid == 2 then
		 aiObj:Say(aiObj:GetString(70, 2),0,1)
     end
	 if timerid == 3 then
		 aiObj:Say(aiObj:GetString(70, 3),0,1)
     end
	 if timerid == 4 then
		 aiObj:Say(aiObj:GetString(70, 4),0,1)
     end
	 if timerid == 5 then
		 aiObj:Say(aiObj:GetString(70, 5),0,1)
     end
	 if timerid == 6 then
		 aiObj:Say(aiObj:GetString(70, 6),0,1)
     end
	 if timerid == 7 then
		 aiObj:Say(aiObj:GetString(70, 7),0,1)
     end
	 if timerid == 8 then
		 aiObj:Say(aiObj:GetString(70, 8),0,1)
     end
	 if timerid == 9 then
		 aiObj:Say(aiObj:GetString(70, 9),0,1)
     end
	 if timerid == 10 then
		 aiObj:Say(aiObj:GetString(70, 10),0,1)
     end
	 if timerid == 11 then
		 aiObj:Say(aiObj:GetString(70, 11),0,1)
     end
	 if timerid == 12 then
		 aiObj:Say(aiObj:GetString(70, 12),0,1)
     end
	 if timerid == 13 then
		 aiObj:Say(aiObj:GetString(70, 13),0,1)
     end
	 if timerid == 14 then
		 aiObj:Say(aiObj:GetString(70, 14),0,1)
     end
	 if timerid == 15 then
		 aiObj:Say(aiObj:GetString(70, 15),0,1)
     end
	 if timerid == 16 then
		 aiObj:Say(aiObj:GetString(70, 16),0,1)
     end
	 if timerid == 17 then
		 aiObj:Say(aiObj:GetString(70, 17),0,1)
     end
	 if timerid == 18 then
		 aiObj:Say(aiObj:GetString(70, 18),0,1)
     end
	 if timerid == 19 then
		 aiObj:Say(aiObj:GetString(70, 19),0,1)
     end
	 if timerid == 20 then
		 aiObj:Say(aiObj:GetString(70, 20),0,1)
     end
	 if timerid == 21 then
		 aiObj:Say(aiObj:GetString(70, 21),0,1)
     end
	 if timerid == 22 then
		 aiObj:Say(aiObj:GetString(70, 22),0,1)
     end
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
