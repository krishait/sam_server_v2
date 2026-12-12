--[[
	创建人：朱可为
	用途：95副本噩梦峡谷策略
]]--
local off1=0
local off2=0
local off3=0
local state_hprate = 0.6 --- BOSS 血量控制
local boss_hp_checktime = 2 --- BOSS 血量检查时间间隔
function Main(aiObj)
		local tid = aiObj:GetSelfTID()
		if tid == 12264 then ---boss
			aiObj:SetSceneData(2,0)
			aiObj:ChangeFaction(10)		--改变阵营
			aiObj:CreateTimer(1,2, 0, false, 0)
		end
		---主函数，在非战斗状态会被持续执行
end

function Battle(aiObj)---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
		local tid = aiObj:GetSelfTID()
		if tid == 12264 then ---boss
			off2=0
			boss_phase = 1
			--aiObj:Say("BOSS is redy to fight",0, 1, true)
			aiObj:CreateTimer(2,5, 1, true, 0)
			aiObj:CastSkill(12264, 1726, 1)
			--aiObj:Say("CreateTimer2",0, 1, true)
			aiObj:CreateTimer(13, boss_hp_checktime, 0, true, 0)	--- 创建13号定时器(用于 BOSS 血量检查定时器）
		end
		--[[if tid == 12263 then ---自杀小怪
			--aiObj:Say("go die",0, 1, true)
			aiObj:CreateTimer(7, 3, false,1) ---创建2号定时器（用于释放技能）
			--aiObj:Say("CreateTimer5",0, 1, true)
		end--]]
    end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
		---当计时器到时后如何操作。
		if timerid == 1 then
			---aiObj:Say("come to timer1",0, 1, true)
			if aiObj:GetSceneData(2) >= 9 then		--获取某场景数据
				aiObj:ChangeFaction(9)		--改变阵营
				aiObj:SetSceneData(2,1)	--修改某场景数据
			end
		end
		if timerid == 2 then
			--aiObj:Say("别跑啊！来和我玩啊！",0, 1, true)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--对仇恨第一的冲撞
				local skill = 1602
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(3,10, 1, true, 0)
		end
		if timerid == 3 then
			--aiObj:Say("给我过来吧！小宝贝！",0, 1, true)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--对仇恨第一的拉回劈砍
				local skill = 1601
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(4,10, 1, true, 0)
		end
		if timerid == 4 then
			--aiObj:Say("变成肉饼把哈哈哈哈！",0, 1, true)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--对仇恨第一的泰山压顶
				local skill = 1603
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(6,10, 1, true, 0)
		end
		if timerid == 5 then
			--aiObj:Say("come to timer5",0, 1, true)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = 12266			--对自己放自杀技能
				local skill = 1724
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
		end
		if timerid == 6 then
			--aiObj:Say("come to timer5",0, 1, true)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1601
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(2,10, 1, true, 0)
		end
		if timerid == 7 then
		end
		if timerid == 8 then
			aiObj:Say("$dialog3403",1,0)
			aiObj:Say("$dialog3421",1,0)
			--aiObj:Say("出来吧！我的奴隶们！",0, 1, true)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--召唤小僵尸
				local skill = 1725
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
				aiObj:CreateTimer(14,2, 0, true, 0)
			end
			aiObj:CreateTimer(9,10, 1, true, 0)
			aiObj:RemoveTimer(12)
		end
		if timerid == 9 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--冲撞
				local skill = 1602
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(10,10, 1, true, 0)
			aiObj:RemoveTimer(8)
		end
		if timerid == 10 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--冲撞
				local skill = 1602
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(11,10, 1, true, 0)
			aiObj:RemoveTimer(9)
		end
		if timerid == 11 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--乱斩
				local skill = 1729
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(12,10, 1, true, 0)
			aiObj:RemoveTimer(10)
		end
		if timerid == 12 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()			--泰山压顶
				local skill = 1603
				local skill_level =2
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(8,10, 1, true, 0)
			aiObj:RemoveTimer(11)
		end
		if timerid == 13 then
			local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
			local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
			if boss_hprate <= state_hprate  and off2==0 then ---BOSS血量低于50%后转为P2阶段
				boss_phase = 2
				aiObj:RemoveTimer(1)
				aiObj:RemoveTimer(2)
				aiObj:RemoveTimer(3)
				aiObj:RemoveTimer(4)
				aiObj:RemoveTimer(6)
				aiObj:CreateTimer(8,5, 1, true, 0)	--- 创建5号定时器（开启第二阶段）
				off2=1
			end
		end
		if timerid == 14 then
		--aiObj:Say("come to timer14",0, 1, true)
			if aiObj:GetSceneData(2) >= 8 then
				aiObj:CastSkill(12264, 1726, 1)
				aiObj:Say("QINgCHU",0, 1, true)
				aiObj:SetSceneData(2,0)
			end
		end
	end
function OnDeath(aiObj,idAttacker)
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
