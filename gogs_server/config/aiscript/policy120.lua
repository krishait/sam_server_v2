--[[
	创建人：田明东
	用途：表演用布鲁克 tid = 2585
			 冒险者训练营_见习冒险者 tid = 1075
			 沙漠跑路咻咻 tid = 4963
			 大世界_利爪德鲁伊_搏斗 tid = 4589
			 大世界_花精灵_繁花之舞 tid = 4592
			 攻击艾丽卡的羊 tid = 887
]]--

local targetId = 0
local rand = math.random(3,5)
local boss_phase = 0 ---BOSS阶段
local boss_hp_checktime = 2 --- BOSS 血量检查时间间隔
local state_hprate = 0.99 --- BOSS 血量控制

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
     local tid = aiObj:GetSelfTID()
	 if tid == 2585 then ---布鲁克
	     aiObj:CreateTimer(1,1, 0, true, 0)	--- 创建1号定时器（用于索敌）
	     aiObj:CreateTimer(2,3, 0, true, 0)	--- 创建2号定时器（用于返回原地）
	 elseif tid == 1075 then ---冒险者
	         aiObj:CreateTimer(3,1, 0, true, 0)	--- 创建3号定时器（用于索敌）
	         aiObj:CreateTimer(4,3, 0, true, 0)	--- 创建4号定时器（用于返回原地）
	 elseif tid == 4963 then ---沙漠咻咻
	         aiObj:CreateTimer(5,7, 1, true, 0)	--- 创建5号定时器（用于出生摄像机）
	 elseif tid == 4589 then ---利爪德鲁伊
	         aiObj:CreateTimer(7,rand, 0, true, 0)	--- 创建7号定时器（用于释放吟唱技能）
     elseif tid == 4592 then ---花精灵
	         aiObj:CreateTimer(8,7, 0, true, 0)	--- 创建8号定时器（用于释放吟唱技能）
     elseif tid == 887 then ---大食草羊
	         aiObj:CreateTimer(11,1, 1, true, 0)	--- 创建11号定时器（用于给自己加BUFF）
	 end
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
     local tid = aiObj:GetSelfTID()
	 if tid == 4589 then ---利爪德鲁伊
         aiObj:RemoveTimer(7)	--- 停止使用吟唱技能
	 elseif tid == 4592 then ---花精灵
	         aiObj:RemoveTimer(8)	--- 停止使用吟唱技能
	 elseif tid == 887 then ---大食草羊
	         if targetId == 0 then
                 targetId = aiObj:TargetFirst()
                 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                     aiObj:SetPortraitInfo(targetId, 1.0)
                     else
                     targetId = 0
				 end
             end
			 if targetId ~= 0 then
             aiObj:CreateTimer(9, boss_hp_checktime, 0, true, 0)	--- 创建9号定时器(用于 BOSS 血量检查定时器）
             end
	 end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then  ---布鲁克
	   aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
     end
	 if timerid == 2 then   ---布鲁克
	    local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
        local TargetJuLi = math.abs((-91.8-x)*(-91.8-x)+(-64-z)*(-64-z) )   ---计算为指标中的点与BOSS的距离
				if TargetJuLi >= 8 then
                   aiObj:AddMoveTask(-91.8,1,-64)
				end
     end
	 if timerid == 3 then  ---见习冒险者
	   aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
     end
	 if timerid == 4 then  ---见习冒险者
	    local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
        local TargetJuLi = math.abs((80-x)*(80-x)+(-92-z)*(-92-z) )   ---计算为指标中的点与BOSS的距离
		if TargetJuLi >= 8 then
		   aiObj:AddMoveTask(80,-0.1169,-92)
		end
     end
	 if timerid == 5 then ---沙漠跑路咻咻
         aiObj:Say(aiObj:GetString(120, 1),1,ture) --"休要慌张，咻咻有办法~跟我来~~！"
         local x1 = -101.8615
         local y1 = 1.067707
         local z1 = -77.03391
         aiObj:AddMoveTask(x1,y1,z1)
		 aiObj:CreateTimer(6,8, 1, true, 0)	--- 创建6号定时器（用于走路1）
     end
     if timerid == 6 then
         aiObj:Say(aiObj:GetString(120, 2),1,ture) --"希望你们喜欢钻地洞~咻咻~~~"
	     local x2 = -139.0712
         local y2 = 1.183045
         local z2 = -63.95498
         aiObj:AddMoveTask(x2,y2,z2)
     end
	 if timerid == 7 then ---利爪德鲁伊
         if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己使用吟唱技能
			 local target = aiObj:GetSelfID()
             local skill = 483
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 8 then ---花精灵
         if aiObj:GetSelfID() ~= ffffffffffffffff then
			 local target = aiObj:GetSelfID()
             local skill = 485
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 9 then ---大食草羊
        local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
		if boss_hprate <= state_hprate and boss_phase == 0 then
            aiObj:CreateTimer(10,1, 1, true, 0)	--- 创建10号定时器（用于说话）
			aiObj:CreateTimer(12,15, 5, false, 0)
			boss_phase = 1
		end
	 end
	if timerid == 12 then --延迟15秒释放驱散
		if aiObj:GetSelfID() ~= ffffffffffffffff then ---（驱散BUFF）
			 local target = aiObj:GetSelfID()
             local skill = 808
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 10 then ---大食草羊
		aiObj:Say("$dialog403",1,0)
	end
	if timerid == 11 then ---大食草羊（加BUFF）
         if aiObj:GetSelfID() ~= ffffffffffffffff then
			 local target = aiObj:GetSelfID()
             local skill = 807
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
         end
     end
end
function OnDeath(aiObj,idAttacker)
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
     local tid = aiObj:GetSelfTID()
	 if tid == 4589 then ---利爪德鲁伊
         aiObj:CreateTimer(7,rand, 0, true, 0)	--- 创建7号定时器（用于释放吟唱技能）
	 elseif tid == 4592 then ---花精灵
	         aiObj:CreateTimer(8,7, 0, true, 0)	--- 创建8号定时器（用于释放吟唱技能）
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
