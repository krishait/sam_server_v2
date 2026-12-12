--[[
	创建人：田明东
	用途：蛋蛋
]]--



local targetId = 0

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
		 aiObj:CreateTimer(1,1, 1, false, 0)	--- 创建1号定时器（用于开始喊话）
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
		 if timerid == 1 then
			 ---aiObj:Say("定时器2到了，露娜说话！！",0)
			 aiObj:Say(aiObj:GetString(158, 1),1,1) ---"能量球每12秒会改变一次位置，需要靠近能量球才能进行充能！"
			 aiObj:CreateTimer(2,4, 1, false, 0)	--- 创建2号定时器（用于开始走路）
         end
		 if timerid == 2 then
		     if aiObj:GetSceneData(101) >= 10 and aiObj:GetSceneData(101) < 20 then
			     aiObj:Say(aiObj:GetString(158, 2),1,1) ---"赤红之炎被激活了，快点去它旁边充能！"
			     local x1 = 41.791
			     local y1 = 14.8754
			     local z1 = -29.7594
			     aiObj:AddMoveTask(x1,y1,z1)
			     elseif aiObj:GetSceneData(101) >= 20 and aiObj:GetSceneData(101) < 30 then
				         aiObj:Say(aiObj:GetString(158, 3),1,1) ---"黄金之光被激活了，快点去它旁边充能！"
						 local x2 = 41.3639
						 local y2 = 14.8754
			             local z2 = -34.5866
			             aiObj:AddMoveTask(x2,y2,z2)
						 elseif aiObj:GetSceneData(101) >= 30 and aiObj:GetSceneData(101) < 40 then
						         aiObj:Say(aiObj:GetString(158, 4),1,1) ---"天蓝之冰被激活了，快点去它旁边充能！"
								 local x3 = 42.354
						         local y3 = 14.8754
			                     local z3 = -40.4848
			                     aiObj:AddMoveTask(x3,y3,z3)
								 elseif aiObj:GetSceneData(101) >= 40 and aiObj:GetSceneData(101) < 50 then
								         aiObj:Say(aiObj:GetString(158, 5),1,1) ---"碧绿之风被激活了，快点去它旁边充能！"
								         local x4 = 45.2832
						                 local y4 = 14.8754
										 local z4 = -24.7029
			                             aiObj:AddMoveTask(x4,y4,z4)
										 elseif aiObj:GetSceneData(101) >= 50 and aiObj:GetSceneData(101) < 60 then
												 aiObj:Say(aiObj:GetString(158, 6),1,1) ---"绛紫之影被激活了，快点去它旁边充能！"
								                 local x5 = 46.6442
						                         local y5 = 14.8754
										         local z5 = -46.2051
			                                     aiObj:AddMoveTask(x5,y5,z5)
												 elseif aiObj:GetSceneData(101) >= 60 and aiObj:GetSceneData(101) < 70 then
												         aiObj:Say(aiObj:GetString(158, 7),1,1) ---"大量双倍能量球出现！！此时充能效率翻倍！"
														 elseif aiObj:GetSceneData(101) >= 70 and aiObj:GetSceneData(101) < 80 then
																 aiObj:Say(aiObj:GetString(158, 8),1,1) ---"警报！！黑色的能量球已超出负荷！请不要继续充能！"
																 elseif aiObj:GetSceneData(101) >= 80 and aiObj:GetSceneData(101) < 90 then
																		 aiObj:Say(aiObj:GetString(158, 8),1,1) ---"警报！！黑色的能量球已超出负荷！请不要继续充能！"
																		 elseif aiObj:GetSceneData(101) >= 90 then
																			     aiObj:Say(aiObj:GetString(158, 9),1,1) ---"5倍能量球出现！请小心黑色能量球！"
		     end
			 aiObj:CreateTimer(3,12, 0, false, 0)	--- 创建3号定时器（用于开始走路）
         end
		 if timerid == 3 then
		     if aiObj:GetSceneData(101) >= 10 and aiObj:GetSceneData(101) < 20 then
			     aiObj:Say(aiObj:GetString(158, 2),1,1) ---"赤红之炎被激活了，快点去它旁边充能！"
			     local x1 = 41.791
			     local y1 = 14.8754
			     local z1 = -29.7594
			     aiObj:AddMoveTask(x1,y1,z1)
			     elseif aiObj:GetSceneData(101) >= 20 and aiObj:GetSceneData(101) < 30 then
				         aiObj:Say(aiObj:GetString(158, 3),1,1) ---"黄金之光被激活了，快点去它旁边充能！"
						 local x2 = 41.3639
						 local y2 = 14.8754
			             local z2 = -34.5866
			             aiObj:AddMoveTask(x2,y2,z2)
						 elseif aiObj:GetSceneData(101) >= 30 and aiObj:GetSceneData(101) < 40 then
						         aiObj:Say(aiObj:GetString(158, 4),1,1) ---"天蓝之冰被激活了，快点去它旁边充能！"
								 local x3 = 42.354
						         local y3 = 14.8754
			                     local z3 = -40.4848
			                     aiObj:AddMoveTask(x3,y3,z3)
								 elseif aiObj:GetSceneData(101) >= 40 and aiObj:GetSceneData(101) < 50 then
								         aiObj:Say(aiObj:GetString(158, 5),1,1) ---"碧绿之风被激活了，快点去它旁边充能！"
								         local x4 = 45.2832
						                 local y4 = 14.8754
										 local z4 = -24.7029
			                             aiObj:AddMoveTask(x4,y4,z4)
										 elseif aiObj:GetSceneData(101) >= 50 and aiObj:GetSceneData(101) < 60 then
												 aiObj:Say(aiObj:GetString(158, 6),1,1) ---"绛紫之影被激活了，快点去它旁边充能！"
								                 local x5 = 46.6442
						                         local y5 = 14.8754
										         local z5 = -46.2051
			                                     aiObj:AddMoveTask(x5,y5,z5)
												 elseif aiObj:GetSceneData(101) >= 60 and aiObj:GetSceneData(101) < 70 then
												         aiObj:Say(aiObj:GetString(158, 7),1,1) ---"大量双倍能量球出现！！此时充能效率翻倍！"
														 elseif aiObj:GetSceneData(101) >= 70 and aiObj:GetSceneData(101) < 80 then
																 aiObj:Say(aiObj:GetString(158, 8),1,1) ---"警报！！黑色的能量球已超出负荷！请不要继续充能！"
																 elseif aiObj:GetSceneData(101) >= 80 and aiObj:GetSceneData(101) < 90 then
																		 aiObj:Say(aiObj:GetString(158, 8),1,1) ---"警报！！黑色的能量球已超出负荷！请不要继续充能！"
																		 elseif aiObj:GetSceneData(101) >= 90 then
																			     aiObj:Say(aiObj:GetString(158, 9),1,1) ---"5倍能量球出现！请小心黑色能量球！"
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
