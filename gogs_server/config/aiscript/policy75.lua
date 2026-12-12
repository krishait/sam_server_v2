--[[
	创建人：王天文
	用途：90级副本
]]--

local skill_list = {
						[1] = {id = 1593 , level = 1 , cd = 12 },-----秘法旋涡
						[2] = {id = 1594 , level = 1 , cd = 8 },----俯冲炸弹
						[3] = {id = 1595 , level = 1 , cd = 18 }, ----秘法感染-----二阶段独有
						[4] = {id = 1596 , level = 1 , cd = 24 },----横冲直撞
						[5] = {id = 1597 , level = 1 , cd = 13 }, ----魔爆术
								}

local bossrate = 0 ---------------------------------------boss阶段
local off1 = 0
local off2 = 0
local off3 = 0
local off4 = 0
local off5 = 0
function Main(aiObj)---主函数，在非战斗状态会被持续执行
	local tid = aiObj:GetSelfTID()
	if tid == 12258 then
		aiObj:CreateTimer(11,2, 0,false, 0)-----------------转阵营定时器
		aiObj:SetSceneData(1,0) ---------------------------雏鸟计数器
		aiObj:SetSceneData(2,0)---------------------------友善npc计数器
		aiObj:SetSceneData(3,0)---------------------------敌对npc计数器
	elseif tid == 13679 then
		aiObj:CreateTimer(10,2, 0,false, 0)------------------小怪检测进战斗
	end
end
function Battle(aiObj)---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
	local tid = aiObj:GetSelfTID()
	if tid == 12259 then --------=墨迹鸟进战斗
		aiObj:CreateTimer(1,1, 0, true, 0)------------------血量检测器
		aiObj:CreateTimer(2,5, 1, true, 0)------------------开始技能循环
		off1 = 0 -----------------------------------------进战斗重置boss阶段开关
		off2 = 0-----------------------------------------进战斗重置boss阶段开关
		off3 = 0
		--aiObj:Say("墨迹鸟进战斗场景参数1="..aiObj:GetSceneData(1).."！",1,true)
	end
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)---当计时器到时后如何操作。
	if timerid == 1 then--------------------------进战斗血量检测器
		local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
		if boss_hprate <=0.5 and off1 == 0 then ------------------------血量下降，二阶段
			bossrate = 2
			off1 = 1
		elseif boss_hprate > 0.5 and off2 == 0 then
			bossrate = 1
			off2 = 1
		end
	end

	if timerid == 11 then--------------------------boss怪定式检测
		if aiObj:GetSceneData(1) >= 1 and aiObj:GetSceneData(1) < 6 then
			aiObj:ActiveSpawner(790,true) ---------------------------死了1个怪，祝拳npc出生
		elseif aiObj:GetSceneData(1) >= 6 and off4 == 0 then
			aiObj:ActiveSpawner(792,true) ---------------------------boss
			off4 = 1
		end
		if aiObj:GetSceneData(2) >= 3 and aiObj:GetSceneData(3) >= 3 then----------------------一个友方npc出生并死亡，一个敌对npc出生并死亡，重新开始随机一名npc
			aiObj:ActiveSpawner(793,false) -----------------------关掉所有npc控制器
			aiObj:ActiveSpawner(794,false)-----------------------关掉所有npc控制器
			aiObj:ActiveSpawner(795,false)-----------------------关掉所有npc控制器
			local rand = math.random(793,795) -------------------------随机一个npc
			aiObj:ActiveSpawner(rand,true)-----------------------打开一个npc
			aiObj:SetSceneData(2,0)---------------------------友善npc计数器归零
			aiObj:SetSceneData(3,0)---------------------------敌对npc计数器归零
			off5 = 0
		elseif aiObj:GetSceneData(2) >= 1 and off5 == 0 then--------------------------感染者出现了1
			aiObj:Say("$dialog3380",1,0)
			off5 = 1
		elseif aiObj:GetSceneData(2) >= 2 and off5 == 1 then--------------------------感染者出现了2
			aiObj:Say("$dialog3380",1,0)
			off5 = 2
		elseif aiObj:GetSceneData(2) >= 3 and off5 == 2 then--------------------------感染者出现了3
			aiObj:Say("$dialog3380",1,0)
			off5 = 3
		end
	end

	if timerid == 10 then--------------------------小控怪定式检测
		if aiObj:GetSceneData(1) >= 3  and off3 == 0 then
			aiObj:ChangeFaction(9) ---------------------------小怪进战斗
			off3 = 1
		end
	end

	if timerid == 2 then ----------------------一阶段，开始释放技能秘法旋涡
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = skill_list[1].id
			local skill_level =skill_list[1].level
			aiObj:CastSkill(target, skill, skill_level)
			--aiObj:Say("释放技能，秘法旋涡",1,true)
		end
		aiObj:RemoveTimer(2)
		aiObj:CreateTimer(3,skill_list[1].cd, 1, true, 0)------------------开始技能循环
	end

	if timerid == 3 then ----------------------一阶段，开始释放技能俯冲炸弹
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = skill_list[2].id
			local skill_level =skill_list[2].level
			aiObj:CastSkill(target, skill, skill_level)
			--aiObj:Say("释放技能，秘法旋涡",1,true)
		end
		aiObj:RemoveTimer(3)
		if bossrate == 1 then
			aiObj:CreateTimer(4,skill_list[2].cd, 1, true, 0)------------------开始技能循环
		elseif bossrate == 2 then
			aiObj:CreateTimer(6,skill_list[2].cd, 1, true, 0)------------------开始技能循环
		end

	end

	if timerid == 4 then ----------------------一阶段，开始释放技能横冲直撞
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = skill_list[4].id
			local skill_level =skill_list[4].level
			aiObj:CastSkill(target, skill, skill_level)
			--aiObj:Say("释放技能，秘法旋涡",1,true)
		end
		aiObj:RemoveTimer(4)
		aiObj:CreateTimer(5,skill_list[4].cd, 1, true, 0)------------------开始技能循环
	end

	if timerid == 5 then ----------------------一阶段，开始释放技能魔爆术
		aiObj:Say("$dialog3378",1,0)
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = skill_list[5].id
			local skill_level =skill_list[5].level
			aiObj:CastSkill(target, skill, skill_level)
			--aiObj:Say("释放技能，秘法旋涡",1,true)
		end
		aiObj:RemoveTimer(5)
		aiObj:CreateTimer(2,skill_list[1].cd, 1, true, 0)------------------开始技能循环
	end

	if timerid == 6 then ----------------------一阶段，开始释放技能秘法感染
		aiObj:Say("$dialog3379",1,0)
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = skill_list[3].id
			local skill_level =skill_list[3].level
			aiObj:CastSkill(target, skill, skill_level)
			--aiObj:Say("释放技能，秘法旋涡",1,true)
		end
		aiObj:RemoveTimer(6)
		aiObj:CreateTimer(4,skill_list[3].cd, 1, true, 0)------------------开始技能循环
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
