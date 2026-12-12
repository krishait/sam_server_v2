--[[
	创建人：田明东
	用途：主线任务-猴王的回忆
	8046 树精守卫
	8044 夜神
	8045 丽丽
]]--



local targetId = 0
local off1 = 0
local off2 = 0
local off3 = 0

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
aiObj:SetSceneData(1,0)
local tid = aiObj:GetSelfTID()
	if tid == 8046 then
		 aiObj:CreateTimer(1,1, 0, false, 0)	--- 创建1号定时器（用于检测场景参数）
	 end
	 if tid == 8044 then
		 aiObj:CreateTimer(2,1, 0, false, 0)	--- 创建2号定时器（用于检测场景参数）
	 end
	 if tid == 8045 then
		 aiObj:CreateTimer(3,1, 0, false, 0)	--- 创建3号定时器（用于检测场景参数）
	 end
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
		 if timerid == 1 then
		     if aiObj:GetSceneData(1) >= 1 and off1 == 0 then
			     aiObj:ChangeFaction(9)
			     off1 = 1
		     end
			 aiObj:ScanEnemy(20, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
		 if timerid == 2 then
		     if aiObj:GetSceneData(1) >= 1 and off2 == 0 then
			     if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己释放隐身
                        local target = aiObj:GetSelfID()
                        local skill = 1044
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
                 end
			     off2 = 1
		     end
         end
		 if timerid == 3 then
		     if aiObj:GetSceneData(1) >= 1 and off3 == 0 then
			     if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己释放隐身
                        local target = aiObj:GetSelfID()
                        local skill = 1043
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
                 end
			     off3 = 1
		     end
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
