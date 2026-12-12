--[[
	创建人：朱可为
	用途：炼狱挑战本-梦幻森林
			 梦幻策略  tid = 15482
			 梦幻森林主控怪 tid = 15486
			 梦幻森林树精阵营1 tid = 15483
			 梦幻森林树精阵营1 tid = 15488
			 梦幻森林树精阵营1 tid = 15489
]]--
local boss_phase = 0 ---BOSS阶段
local boss_hp_checktime = 2 --- BOSS 血量检查时间间隔
local targetId = 0
local boss_state = 0

local shu1=3  --- 用每波数量
local shu2=3
local shu3=4

local boshu1=0
local boshu2=0
local boshu3=0
---创建技能表
local skills_list = {[1] = {id = 95, level = 1, cooldown = 1,  word = "普攻"},
                     [2] = {id = 96, level = 1, cooldown = 1, word = "召雷"},
                     [3] = {id = 97, level = 1, cooldown = 1, word = "光速冲顶"},
					 [4] = {id = 98, level = 1, cooldown = 1, word = "连续冲顶"},
					 [5] = {id = 99, level = 1, cooldown = 1, word = "奔窜顶击"},
					 [6] = {id = 100, level = 1, cooldown = 1, word = "倒地"},
                    }
---创建位置表（逃跑用）
local pos_list = {[1] = {x = -8.24368, y = -3.897853, z = 72.5882},
                  [2] = {x = -4.999694, y = -3.897853, z = 81.87914},
				  [3] = {x = 5.460085, y = -3.8978535, z = 88.60243},
				  [4] = {x = 18.43603, y = -3.897853, z = 85.7776},
                  [5] = {x = 24.97731, y = -3.897853, z = 72.92647},
				  [6] = {x = 17.03737, y = -3.897853, z = 59.82878},
				  [7] = {x = 4.894542, y = -3.8978536, z = 56.03672},
                  [8] = {x = -4.820851, y = -3.897853, z = 61.95947},

                 }

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
     local tid = aiObj:GetSelfTID()
	 if tid == 15486 then ---幻光森林主控怪
	     aiObj:CreateTimer(14, 2, 0, true, 0)	--- 用于检查死亡数量的计时器
         aiObj:SetSceneData(1,0) --- 怪物死亡计数
		 aiObj:SetSceneData(2,0) --- 怪物波数
		 aiObj:ActiveSpawner(122,true)  ---开启第一波
	 elseif tid == 15483 then ---梦幻森林树精1
	     aiObj:CreateTimer(16, 2, 0, true, 0)	--- 用于树精转阵营1
	 elseif tid == 15488 then ---梦幻森林树精2
	     aiObj:CreateTimer(17, 2, 0, true, 0)	--- 用于树精转阵营2
	 elseif tid == 15489 then ---梦幻森林树精3
	     aiObj:CreateTimer(18, 2, 0, true, 0)	--- 用于树精转阵营3
	 end
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)
     local tid = aiObj:GetSelfTID()
	 if tid == 15482 then ---梦幻
		 if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		 else
			skilllevel=1
		 end
         aiObj:Say("$dialog753",1,0)
         aiObj:SetSceneData(4,0)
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
		     aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放普攻1）
         end
	 end
	 if tid == 17744 then ---梦幻
		 if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		 else
			skilllevel=1
		 end
         aiObj:Say("$dialog753",1,0)
         aiObj:SetSceneData(4,0)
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
		     aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放普攻1）
         end
	 end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
    if timerid == 1 then
    end
	if timerid == 2 then
		---aiObj:Say("定时器2到了！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看普攻！",0)
					local target = aiObj:TargetFirst()
					local skill = 95
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看奔窜顶击！",0)
							local target = aiObj:TargetFirst()
							local skill = 99
							local skill_level =skilllevel
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
			aiObj:CreateTimer(3,3, 3, true, 0)	--- 创建3号定时器（用于三连普攻1）
			aiObj:CreateTimer(4,12, 1, true, 0)	--- 创建4号定时器（用于光速冲顶）
	end
	if timerid == 3 then
		---aiObj:Say("定时器3到了！！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看普攻！",0)
					local target = aiObj:TargetFirst()
					local skill = 95
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看奔窜顶击！",0)
							local target = aiObj:TargetFirst()
							local skill = 99
							local skill_level =skilllevel
							aiObj:CastSkill(target, skill, skill_level)
				end
		    end
		end
	end
	if timerid == 4 then
			---aiObj:Say("定时器4到了，光速冲顶！",0)
			aiObj:ClearAITask()
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 97
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
                end
			aiObj:CreateTimer(5,1, 1, true, 0)	--- 创建5号定时器（用于普攻2预备）
	end
	if timerid == 5 then
		---aiObj:Say("定时器5到了，创建6、7号定时器！！",0)
		aiObj:CreateTimer(6,3, 2, true, 0)	--- 创建6号定时器（用于二连普攻2）
		aiObj:CreateTimer(7,7, 1, true, 0)	--- 创建7号定时器（用于光速冲顶2）
	end
	if timerid == 6 then
		---aiObj:Say("定时器6到了！！",0)
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，看普攻！",0)
					local target = aiObj:TargetFirst()
					local skill = 95
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看奔窜顶击！",0)
							local target = aiObj:TargetFirst()
							local skill = 99
							local skill_level =skilllevel
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
	end
	if timerid == 7 then
		---aiObj:Say("定时器7到了，光速冲顶！",0)
		if aiObj:TargetFar() ~= ffffffffffffffff then
					local target = aiObj:TargetFar()
					local skill = 97
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(8,1, 1, true, 0)	--- 创建8号定时器（用于普攻3预备）
	end
	if timerid == 8 then
		---aiObj:Say("定时器8到了，创建9、10号定时器！",0)
		aiObj:CreateTimer(9,3, 2, true, 0)	--- 创建9号定时器（用于二连普攻3）
		aiObj:CreateTimer(10,7, 1, true, 0)	--- 创建10号定时器（用于奔窜顶击）
	end
	if timerid == 9 then
		if targetId ~= ffffffffffffffff then
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(targetId)
			if A == true  then
				local X2,Y2,Z2 = aiObj:GetSelfPos()
				distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
				if distance <= 7 then
					---aiObj:Say("距离7米以内，进行普攻3！",0)
					local target = aiObj:TargetFirst()
					local skill = 95
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
					elseif distance > 7 then
							---aiObj:Say("距离超过7米，看奔窜顶击！",0)
							local target = aiObj:TargetFirst()
							local skill = 99
							local skill_level =skilllevel
							aiObj:CastSkill(target, skill, skill_level)
				end
			end
		end
	end
	if timerid == 10 then
		---aiObj:Say("定时器10到了，奔窜顶击！",0)
		if aiObj:TargetFar() ~= ffffffffffffffff then
					local target = aiObj:TargetFar()
					local skill = 99
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(11,2, 1, true, 0)	--- 创建11号定时器（用于召雷）
	end
	if timerid == 11 then
		---aiObj:Say("定时器11到了，召雷！",0)
		if aiObj:GetSelfID() ~= ffffffffffffffff then
					local target = aiObj:GetSelfID()
					local skill = 96
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:Say("$dialog754",1,0)
		aiObj:CreateTimer(12,4, 1, true, 0)	--- 创建12号定时器（用于连续冲顶）
	end
	if timerid == 12 then
		---aiObj:Say("定时器12到了，连续冲顶！",0)
		if aiObj:TargetFirst() ~= ffffffffffffffff then  --- 使用连续冲顶技能
					local target = aiObj:TargetFirst()
					local skill = 98
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(13,5, 1, true, 0)	--- 创建13号定时器（用于返回定时器2）
	end
	if timerid == 13 then
		---aiObj:Say("定时器13到了，返回定时器2！",0)
		aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建16号定时器（用于P2阶段的嗑药）
	end
	if timerid == 14 then   ---幻光森林主控怪
         if aiObj:GetSceneData(1)>=shu1 and boshu1==0 then
	        aiObj:ActiveSpawner(123,true)
			---aiObj:Say("开始第二波！",0)
			boshu1=1
			aiObj:ModifySceneData(2,1)
		 end
		 if aiObj:GetSceneData(1)>=shu1+shu2 and boshu1==1 and boshu2==0 then
						---aiObj:Say("开始第3波！",0)
			aiObj:ActiveSpawner(124,true)
			boshu2=1
			aiObj:ModifySceneData(2,1)
		 end
		 if aiObj:GetSceneData(1)>=shu1+shu2+shu3 and boshu2==1 and boshu3==0 then
						---aiObj:Say("开始第4波！",0)
		     aiObj:ActiveSpawner(125,true)
			 aiObj:CreateTimer(15, 4, 1, true, 0)
			 aiObj:RemoveTimer(14)
			 boshu3=1
			 aiObj:ModifySceneData(2,1)
		 end
     end
	 if timerid == 15 then   ---幻光森林主控怪
         aiObj:RemoveTimer(2)
         aiObj:ActiveSpawner(126,true)
		 aiObj:CreateTimer(19, 2, 1, true, 0)
         ---aiObj:Say("梦幻出场！",0)
     end
	 if timerid == 16 then     ---幻光森林树精1
            if aiObj:GetSceneData(2)>=0 then
			     aiObj:ChangeFaction(9)
				 aiObj:RemoveTimer(16)
			end
     end
	 if timerid == 17 then     ---幻光森林树精2
            if aiObj:GetSceneData(2)>=1 then
			     aiObj:ChangeFaction(9)
				 aiObj:RemoveTimer(17)
			end
     end
	 if timerid == 18 then     ---幻光森林树精3
            if aiObj:GetSceneData(2)>=2 then
			     aiObj:ChangeFaction(9)
				 aiObj:RemoveTimer(18)
			end
     end
	 if timerid == 19 then   ---幻光森林主控怪
	     local rand1 = math.random(1,100)
		 local rand2 = math.random(1,100)
		 local nandu = aiObj:GetInstanceDifficulty()
		 if nandu > 0 then
             aiObj:ActiveSpawner(438,true)
		 end
		 if nandu > 0 and rand1 < 50 then
		     aiObj:ActiveSpawner(439,true)
		 end
		 if nandu > 0 and rand2 < 25 then
		     aiObj:ActiveSpawner(440,true)
		 end
         ---aiObj:Say("梦幻出场！",0)
     end
end
function OnDeath(aiObj,idAttacker)
     local tid = aiObj:GetSelfTID()
	 if tid == 15482 then ---梦幻
         ---aiObj:ActiveSpawner(142,true) ---激活死亡摄像机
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
