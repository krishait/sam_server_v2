--[[
	创建人：田明东
	用途：主线副本_梦幻降临_咻咻移动策略 tid = 2355
	         透明雷电怪 tid = 2352
			 梦幻走路 tid = 5004
]]--



local targetId = 0
local rand = math.random(2,5)

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
     local tid = aiObj:GetSelfTID()
	 if tid == 2355 then ---咻咻
         aiObj:SetSceneData(2,0)
	     local off1,off2,off3 = 0,0,0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
         while 1 == 1 do   ---循环检测场景参数
			 if aiObj:GetSceneData(2) >= 10 and aiObj:GetSceneData(2) < 20 and off1 == 0 then
			     local x1 = 0.218832
			     local y1 = -5.7
			     local z1 = 64.32496
			     aiObj:AddMoveTask(x1,y1,z1)
			     off1 = 1
			     elseif aiObj:GetSceneData(2) >= 20 and aiObj:GetSceneData(2) < 30 and off2 == 0 then
						 local x2 = 29.03382
						 local y2 = -2
			             local z2 = 61.14095
			             aiObj:AddMoveTask(x2,y2,z2)
					     off2 = 1
					     elseif aiObj:GetSceneData(2) >= 30 and off3 == 0 then
							     local x3 = 57.92215
			                     local y3 = -1.4
			                     local z3 = 65.64374
			                     aiObj:AddMoveTask(x3,y3,z3)
							     off3 = 1
		     end
		     if off1 == 1 and  off2 == 1 and off3 == 1 then   ---全部开关都关闭后，关闭循环
		     ---aiObj:Say("循环停止！",0)
	             break
		     end
		 aiObj:Sleep(1)
         end
	 elseif tid == 2352 then ---雷电
			 aiObj:CreateTimer(1,rand,0, true, 0)	--- 用于释放雷电
             aiObj:CreateTimer(2,1,0, true, 0)	--- 用于索敌
     elseif tid == 5004 then ---梦幻
			 aiObj:CreateTimer(3,4, 1, true, 0)	--- 创建3号定时器（用于出生摄像机）
     end

end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
     local tid = aiObj:GetSelfTID()
	 if tid == 2352 then ---雷电
		 aiObj:CreateTimer(1,rand,0, true, 0)	--- 用于释放雷电
         if targetId == 0 then
             targetId = aiObj:TargetFirst()
                 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                 aiObj:SetPortraitInfo(targetId, 1.0)
                 else
                 targetId = 0
                 end
         end
	 end
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
		 if timerid == 1 then
             if aiObj:TargetFirst() ~= ffffffffffffffff then  --- 对自己使用雷电技能
			     local target = aiObj:TargetFirst()
                 local skill = 375
                 local skill_level =1
			     aiObj:CastSkill(target, skill, skill_level)
             end
	     end
	     if timerid == 2 then
			 aiObj:ScanEnemy(30, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
	     end
		 if timerid == 3 then
             local x4 = 101.8641
             local y4 = -1.4887
	         local z4 = 84.59965
	         aiObj:AddMoveTask(x4,y4,z4)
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
     local tid = aiObj:GetSelfTID()
	 if tid == 2352 then ---雷电
         aiObj:CreateTimer(1,rand,0, true, 0)	--- 用于释放雷电
     end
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
