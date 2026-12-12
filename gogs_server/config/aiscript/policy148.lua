--[[
	创建人：田明东
	用途：28级副本沙暴龙策略
]]--
local boss_phase = 0 ---BOSS阶段
local boss_hp_checktime = 2 --- BOSS 血量检查时间间隔
local state_hprate = 0.75 --- BOSS 血量控制
local state_hprate2 = 0.4 --- BOSS 血量控制2
local state_hprate3 = 0.07 --- BOSS 血量控制3
local targetId = 0
local targetPosx    ---定义龙车目标位置的三个坐标
local targetPosy
local targetPosz
local boss_state = 0

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)
     if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 665
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
     end
---进入P1阶段
    if targetId == 0 then
        targetId = aiObj:TargetFirst()
        if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
            aiObj:SetPortraitInfo(targetId, 1.0)
        else
            targetId = 0
        end
    end
	if targetId ~= 0 then
        boss_phase = 1
        aiObj:CreateTimer(1, boss_hp_checktime, 0, true, 0)	--- 创建1号定时器(用于 BOSS 血量检查定时器）
		aiObj:CreateTimer(2,5, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的头槌或沙痰）
    end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then
        local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
		if boss_hprate >= state_hprate and boss_phase == 2 then
		    boss_phase = 1
			aiObj:ClearAITask()
			aiObj:RemoveTimer(5)	--- 停止使用P2的龙卷或龙车
			aiObj:RemoveTimer(6)	--- 停止使用P2的龙卷或龙车
			aiObj:RemoveTimer(7)	--- 停止使用P2的扫尾
            aiObj:CreateTimer(2,5, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的头槌或沙痰）
		end
		if boss_hprate >= state_hprate and boss_phase == 3 then
		    boss_phase = 1
			aiObj:ClearAITask()
			aiObj:RemoveTimer(8)	--- 停止使用P3的龙卷或钻入钻出
			aiObj:RemoveTimer(9)	--- 停止使用P3的龙卷或钻入钻出
			aiObj:RemoveTimer(10)	--- 停止使用P3的扫尾
            aiObj:CreateTimer(2,5, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的头槌或沙痰）
		end
        if boss_hprate <= state_hprate and boss_phase == 1 then ---BOSS血量低于70%后转为P2阶段
            boss_phase = 2
			---aiObj:Say("我进入P2啦！",0)
            aiObj:RemoveTimer(2)	--- 停止使用P1的头槌或沙痰
			aiObj:RemoveTimer(3)	--- 停止使用P1的头槌或沙痰
			aiObj:RemoveTimer(4)	--- 停止使用P1的扫尾
            aiObj:CreateTimer(5,5, 1, true, 0)	--- 创建5号定时器（用于P2阶段龙卷或冲锋）
        end
		if boss_hprate <= state_hprate2 and boss_phase == 2 then ---BOSS血量低于40%后转为P3阶段
		    boss_phase = 3
			---aiObj:Say("我进入P3啦！",0)
			aiObj:RemoveTimer(5)	--- 停止使用P2的龙卷或龙车
			aiObj:RemoveTimer(6)	--- 停止使用P2的龙卷或龙车
			aiObj:RemoveTimer(7)	--- 停止使用P2的扫尾
			aiObj:CreateTimer(8,5, 1, true, 0)	--- 创建7号定时器（用于P3阶段龙卷或钻入钻出）
		end
     end
     if timerid == 2 then
		---aiObj:Say("定时器2到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 10 then
					---aiObj:Say("距离7米以内，看头槌！",0)
					local target = aiObj:TargetFirst()
					local skill = 34
					local skill_level =1
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看沙痰！",0)
							local target = aiObj:TargetFirst()
							local skill = 28
							local skill_level =1
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
			aiObj:CreateTimer(3,9, 0, true, 0)	--- 创建3号定时器（用于释放P1阶段的头槌或沙痰）
			aiObj:CreateTimer(4,20, 0, true, 0)	--- 创建4号定时器（用于释放P1阶段的扫尾）
	 end
	 if timerid == 3 then
		---aiObj:Say("定时器3到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看头槌！",0)
					local target = aiObj:TargetFirst()
					local skill = 34
					local skill_level =1
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看头槌！",0)
							local target = aiObj:TargetFirst()
							local skill = 28
							local skill_level =1
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
	 end
	 if timerid == 4 then
			---aiObj:Say("定时器4到了，扫尾！",0)
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 38
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
                end
	 end
	 if timerid == 5 then
		---aiObj:Say("定时器5到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看龙卷！",0)
					local target = aiObj:TargetFirst()
					local skill = 29
					local skill_level =1
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看龙车！",0)
                               local target = aiObj:TargetFirst()  --- 对自己加上龙车光环
							   local skill = 173
                               local skill_level =1
							   aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
			aiObj:CreateTimer(6,11, 0, true, 0)	--- 创建6号定时器（用于释放P2阶段的龙卷或龙车）
			aiObj:CreateTimer(7,23, 0, true, 0)	--- 创建7号定时器（用于释放P2阶段的扫尾）
	 end
	 if timerid == 6 then
		---aiObj:Say("定时器6到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看龙卷！",0)
					local target = aiObj:TargetFirst()
					local skill = 29
					local skill_level =1
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看龙车！",0)
                               local target = aiObj:TargetFirst()  --- 对自己加上龙车光环
							   local skill = 173
                               local skill_level =1
							   aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
	 end
	 if timerid == 7 then
			---aiObj:Say("定时器7到了，扫尾！",0)
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 38
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
                end
	 end
	 if timerid == 8 then
		---aiObj:Say("定时器8到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看头槌！",0)
					local target = aiObj:TargetFirst()
					local skill = 29
					local skill_level =1
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看头槌！",0)
							local target = aiObj:TargetFirst()
							local skill = 666
							local skill_level =1
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
		aiObj:CreateTimer(9,11, 0, true, 0)	--- 创建9号定时器（用于释放P3阶段的龙卷或龙车）
		aiObj:CreateTimer(10,23, 0, true, 0)	--- 创建10号定时器（用于释放P3阶段的扫尾）
	 end
	 if timerid == 9 then
		---aiObj:Say("定时器9到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看头槌！",0)
					local target = aiObj:TargetFirst()
					local skill = 29
					local skill_level =1
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看头槌！",0)
							local target = aiObj:TargetFirst()
							local skill = 666
							local skill_level =1
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
	 end
	 if timerid == 10 then
			---aiObj:Say("定时器10到了，扫尾！",0)
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 38
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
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
