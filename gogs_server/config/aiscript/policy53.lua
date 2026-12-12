--[[
	创建人：江厚博
	用途：冒险者挑战副本秩序之源
]]--

local Boss_Faction = 0				--BOSS阵营0,14,1,9
local Step = 0							--判断阶段

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我在战斗外！",0)
	aiObj:SetSceneData(1001,0)			--
	aiObj:SetSceneData(1002,0)			--
	aiObj:ActiveSpawner(698,true)		--激活区域A
	aiObj:ActiveSpawner(699,false)		--关闭区域B
	aiObj:ActiveSpawner(700,false)		--关闭冰壶
	local Random_Num_1 = math.random(1,3)
	local Random_Num_2 = math.random(1,3)
	--aiObj:Say('迷宫发生了变动', 2, false)	--	测试喊话
	if Random_Num_1 == 1 then
		aiObj:ActiveSpawner(686,true)
		aiObj:ActiveSpawner(687,false)
		aiObj:ActiveSpawner(688,false)
		aiObj:ActiveSpawner(692,false)
		aiObj:ActiveSpawner(693,true)
		aiObj:ActiveSpawner(694,true)
	elseif Random_Num_1 == 2 then
		aiObj:ActiveSpawner(686,false)
		aiObj:ActiveSpawner(687,true)
		aiObj:ActiveSpawner(688,false)
		aiObj:ActiveSpawner(692,true)
		aiObj:ActiveSpawner(693,false)
		aiObj:ActiveSpawner(694,true)
	elseif Random_Num_1 == 3 then
		aiObj:ActiveSpawner(686,false)
		aiObj:ActiveSpawner(687,false)
		aiObj:ActiveSpawner(688,true)
		aiObj:ActiveSpawner(692,true)
		aiObj:ActiveSpawner(693,true)
		aiObj:ActiveSpawner(694,false)
	end
	if Random_Num_2 == 1 then
		aiObj:ActiveSpawner(689,false)
		aiObj:ActiveSpawner(690,true)
		aiObj:ActiveSpawner(691,true)
		aiObj:ActiveSpawner(695,true)
		aiObj:ActiveSpawner(696,false)
		aiObj:ActiveSpawner(697,false)
	elseif Random_Num_2 == 2 then
		aiObj:ActiveSpawner(689,true)
		aiObj:ActiveSpawner(690,false)
		aiObj:ActiveSpawner(691,true)
		aiObj:ActiveSpawner(695,false)
		aiObj:ActiveSpawner(696,true)
		aiObj:ActiveSpawner(697,false)
	elseif Random_Num_3 == 3 then
		aiObj:ActiveSpawner(689,true)
		aiObj:ActiveSpawner(690,true)
		aiObj:ActiveSpawner(691,false)
		aiObj:ActiveSpawner(695,false)
		aiObj:ActiveSpawner(696,false)
		aiObj:ActiveSpawner(697,true)
	end
	aiObj:CreateTimer(1,1, 0, false, 0)  ---检测激活BOSS
	aiObj:CreateTimer(7,10, 1, false, 0)  ---到时释放技能
	aiObj:CreateTimer(9,2, 1, false, 0)  ---开场喊话
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)

end

function OnDeath(aiObj,idAttacker)
	aiObj:Say("$dialog2846",1,0)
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

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
   if timerid == 1 then							--判断激活区域A
		if aiObj:GetSceneData(1001) ~= 0 and Boss_Faction == 0 then
			if Step == 0 then
				aiObj:Say("$dialog2840",1,0)		--喊话
			end
			--aiObj:Say('激活A区域BOSS', 2, false)		--测试喊话
			aiObj:ChangeFaction(9)
			Boss_Faction = 1
			aiObj:CreateTimer(2,60, 1, false, 0)  ---到时往前走
			aiObj:ActiveSpawner(698,false)		--关闭区域A
			aiObj:SetSceneData(1001,0)
			aiObj:RemoveTimer(1)
		end
	end
	if timerid == 2 then							--往前走
		aiObj:ActiveSpawner(699,true)		--开启区域B
		Step = Step + 1
		if Step == 1 then
			aiObj:Say("$dialog2841",1,0)		--喊话
		end
		if Step == 3 then
			aiObj:Say("$dialog2843",1,0)		--喊话
			aiObj:Say("$dialog2845",1,0)		--喊话
			aiObj:ActiveSpawner(700,true)		--开启冰壶
		end
		--aiObj:Say('我在前面等你', 2, false)		--测试喊话
		aiObj:ChangeFaction(14)
		Boss_Faction = 0
		aiObj:CreateTimer(3,2, 1, false, 0)  ---到时走贝塞尔
		aiObj:CreateTimer(4,1, 0, false, 0)  ---判断激活区域B
	end
	if timerid == 3 then							--往回走
		aiObj:ChangePath(8049, 0, 1)
		--aiObj:Say('大主教正在走路径A', 2, false)		--测试喊话
	end
	if timerid == 4 then							--往前走
		if aiObj:GetSceneData(1002) ~= 0 and Boss_Faction == 0 then
			--aiObj:Say('激活B区域BOSS', 2, false)		--测试喊话
			aiObj:ChangeFaction(9)
			Boss_Faction = 1
			aiObj:CreateTimer(5,60, 1, false, 0)  ---到时往回走
			aiObj:ActiveSpawner(699,false)		--关闭区域B
			aiObj:SetSceneData(1002,0)
			aiObj:RemoveTimer(4)
		end
	end
	if timerid == 5 then
	aiObj:ActiveSpawner(698,true)		--激活区域A
	local Random_Num_1 = math.random(1,3)
	local Random_Num_2 = math.random(1,3)
	Step = Step + 1
	if Step == 2 then
		aiObj:Say("$dialog2842",1,0)		--喊话
		aiObj:Say("$dialog2844",1,0)		--喊话
	end
	--aiObj:Say('迷宫再次发生了变动', 2, false)	--	测试喊话
	if Random_Num_1 == 1 then
		aiObj:ActiveSpawner(686,true)
		aiObj:ActiveSpawner(687,false)
		aiObj:ActiveSpawner(688,false)
		aiObj:ActiveSpawner(692,false)
		aiObj:ActiveSpawner(693,true)
		aiObj:ActiveSpawner(694,true)
	elseif Random_Num_1 == 2 then
		aiObj:ActiveSpawner(686,false)
		aiObj:ActiveSpawner(687,true)
		aiObj:ActiveSpawner(688,false)
		aiObj:ActiveSpawner(692,true)
		aiObj:ActiveSpawner(693,false)
		aiObj:ActiveSpawner(694,true)
	elseif Random_Num_1 == 3 then
		aiObj:ActiveSpawner(686,false)
		aiObj:ActiveSpawner(687,false)
		aiObj:ActiveSpawner(688,true)
		aiObj:ActiveSpawner(692,true)
		aiObj:ActiveSpawner(693,true)
		aiObj:ActiveSpawner(694,false)
	end
	if Random_Num_2 == 1 then
		aiObj:ActiveSpawner(689,false)
		aiObj:ActiveSpawner(690,true)
		aiObj:ActiveSpawner(691,true)
		aiObj:ActiveSpawner(695,true)
		aiObj:ActiveSpawner(696,false)
		aiObj:ActiveSpawner(697,false)
	elseif Random_Num_2 == 2 then
		aiObj:ActiveSpawner(689,true)
		aiObj:ActiveSpawner(690,false)
		aiObj:ActiveSpawner(691,true)
		aiObj:ActiveSpawner(695,false)
		aiObj:ActiveSpawner(696,true)
		aiObj:ActiveSpawner(697,false)
	elseif Random_Num_3 == 3 then
		aiObj:ActiveSpawner(689,true)
		aiObj:ActiveSpawner(690,true)
		aiObj:ActiveSpawner(691,false)
		aiObj:ActiveSpawner(695,false)
		aiObj:ActiveSpawner(696,false)
		aiObj:ActiveSpawner(697,true)
	end
		--aiObj:Say('我在广场中央等你', 2, false)		--测试喊话
		Boss_Faction = 0
		aiObj:ChangeFaction(14)
		aiObj:CreateTimer(6,2, 1, false, 0)  ---到时走贝塞尔
		aiObj:CreateTimer(1,1, 0, false, 0)  ---重新检测区域A
	end
	if timerid == 6 then
		aiObj:ChangePath(8050, 0, 1)
		--aiObj:Say('大主教正在走路径B', 2, false)		--测试喊话
	end
	if timerid == 7 then
		if aiObj:TargetFirst() ~= ffffffffffffffff and Boss_Faction == 1 then
			aiObj:CastSkill(aiObj:TargetFirst() , 1434, 1)
		end
		aiObj:CreateTimer(8,10, 1, false, 0)  ---
	end
	if timerid == 8 then
		if aiObj:TargetFirst() ~= ffffffffffffffff and Boss_Faction == 1 then
			aiObj:CastSkill(aiObj:TargetFirst() , 835, 1)
		end
		aiObj:CreateTimer(7,10, 1, false, 0)  ---
	end
	if timerid == 9 then
		aiObj:Say("$dialog2837",1,0)			--喊话
		aiObj:CreateTimer(10,5, 1, false, 0)  ---
	end
	if timerid == 10 then
		aiObj:Say("$dialog2839",1,0)			--喊话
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
