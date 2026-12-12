--[[
	创建人：朱可为
	用途：88级副本艾格拉策略
]]--
local boss_phase = 0 ---BOSS阶段
local boss_hp_checktime = 2 --- BOSS 血量检查时间间隔
local state_hprate = 0.5 --- BOSS 血量控制
local targetId = 0
local boss_state = 0
local off1=0 ---守护光柱1
local off2=0 ---守护光柱2
local off3=0 ---守护光柱3
local off4=0 ---守护光柱4
local off5=0 ---艾格拉出生开关
local off6=0 ---p2判断开关


function Main(aiObj)
		local tid = aiObj:GetSelfTID()
		if tid == 12269 then ---透明怪对自己放技能
			aiObj:CastSkill(12269, 1550, 1)
			---aiObj:Say("buffbbbbbbbb",0, 1, true)
		end
		if tid == 10113 then ---主控怪
			aiObj:CreateTimer(1, 1, 0)	--- 创建1号定时器(用于封印柱开启）
			aiObj:SetSceneData(1,0) --- 判断开启了几个封印柱
			aiObj:SetSceneData(2,0) --- 判断开启了几个封印柱
			aiObj:SetSceneData(3,0) --- 判断开启了几个封印柱
			aiObj:SetSceneData(4,0) --- 判断开启了几个封印柱
			aiObj:SetSceneData(5,0) --- 判断开启了几个封印柱
		end
		---主函数，在非战斗状态会被持续执行
end

function Battle(aiObj)---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
		local tid = aiObj:GetSelfTID()
		 off1=0 ---守护光柱1
		 off2=0 ---守护光柱2
		 off3=0 ---守护光柱3
		 off4=0 ---守护光柱4
		 off5=0 ---艾格拉出生开关
		 off6=0 ---p2判断开关
		boss_phase = 1
		if tid == 12227 then ---boss
			aiObj:ActiveSpawner(771,true) ---关闭守护光柱1
			aiObj:ActiveSpawner(772,true) ---关闭守护光柱2
			aiObj:ActiveSpawner(773,true) ---关闭守护光柱3
			aiObj:ActiveSpawner(774,true) ---关闭守护光柱4
			aiObj:ActiveSpawner(776,false) ---开启损坏光柱1
			aiObj:ActiveSpawner(777,false) ---开启损坏光柱2
			aiObj:ActiveSpawner(778,false) ---开启损坏光柱3
			aiObj:ActiveSpawner(779,false) ---开启损坏光柱4
			aiObj:ActiveSpawner(780,true) ---开启阻挡透明怪1
			aiObj:ActiveSpawner(781,true) ---开启阻挡透明怪2
			aiObj:ActiveSpawner(782,true) ---开启阻挡透明怪3
			aiObj:ActiveSpawner(783,true) ---开启阻挡透明怪4
			---aiObj:Say("BOSS is redy to fight",0, 1, true)
			aiObj:CreateTimer(2,5, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段炎爆）
			---aiObj:Say("CreateTimer2",0, 1, true)
			aiObj:CreateTimer(11, boss_hp_checktime, 0, true, 0)	--- 创建1号定时器(用于 BOSS 血量检查定时器）
			---aiObj:Say("CreateTimer11",0, 1, true)
		end
    end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then
		---aiObj:Say("come to timer1",0, 1, true)
		if aiObj:GetSceneData(1)==5 and off5==0  then
			aiObj:ActiveSpawner(775,true) ---艾格拉出生
			off5=1
			aiObj:Say("$dialog3367",1,0)
			aiObj:Say("$dialog3371",1,0)
		elseif aiObj:GetSceneData(2)==1 and off1 == 0  then
			aiObj:ActiveSpawner(776,false) ---关闭损坏光柱1
			aiObj:ActiveSpawner(771,true) ---开启守护光柱1
			off1=1
		elseif aiObj:GetSceneData(3)==1 and off2 == 0 then
			aiObj:ActiveSpawner(777,false) ---关闭损坏光柱2
			aiObj:ActiveSpawner(772,true) ---开启守护光柱2
			off2=1
		elseif aiObj:GetSceneData(4)==1 and off3 == 0 then
			aiObj:ActiveSpawner(778,false) ---关闭损坏光柱3
			aiObj:ActiveSpawner(773,true) ---开启守护光柱3
			off3=1
		elseif aiObj:GetSceneData(5)==1 and off4 == 0 then
			aiObj:ActiveSpawner(779,false) ---关闭损坏光柱4
			aiObj:ActiveSpawner(774,true) ---开启守护光柱4
			off4=1
		elseif aiObj:GetSceneData(1)==4 then
			aiObj:SetSceneData(1,5)
		end

	end
	if timerid == 2 then
	---aiObj:Say("come to timer2",0, 1, true)
		if targetId ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1545
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
		end
			aiObj:RemoveTimer(2)   ---删除2号定时器
			aiObj:CreateTimer(3,13, 1, true, 0)	--- 创建3号定时器（用于释放P1阶段的重伤）
	end
	if timerid == 3 then
		---aiObj:Say("come to timer3",0, 1, true)
		aiObj:Say("$dialog3360",1,0)
		aiObj:Say("$dialog3368",1,0)
		if targetId ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1546
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
		end
			aiObj:RemoveTimer(3)   ---删除3号定时器
			aiObj:CreateTimer(4,15, 1, true, 0)	--- 创建4号定时器（用于释放P1阶段的释放子物体）
	end
	if timerid == 4 then
		---aiObj:Say("come to timer4",0, 1, true)
		aiObj:Say("$dialog3359",1,0)
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1548
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:RemoveTimer(4)   ---删除4号定时器
		aiObj:CreateTimer(2,13, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段炎爆）
	end
	if timerid == 5 then
		---aiObj:Say("come to timer5",0, 1, true)
		aiObj:Say("$dialog3357",1,0)
		if targetId ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1545
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
		end
			aiObj:ActiveSpawner(771,false) ---关闭守护光柱1
			aiObj:ActiveSpawner(772,false) ---关闭守护光柱2
			aiObj:ActiveSpawner(773,false) ---关闭守护光柱3
			aiObj:ActiveSpawner(774,false) ---关闭守护光柱4
			aiObj:ActiveSpawner(776,true) ---开启损坏光柱1
			aiObj:ActiveSpawner(777,true) ---开启损坏光柱2
			aiObj:ActiveSpawner(778,true) ---开启损坏光柱3
			aiObj:ActiveSpawner(779,true) ---开启损坏光柱4
			aiObj:ActiveSpawner(780,false) ---关闭阻挡透明怪1
			aiObj:ActiveSpawner(781,false) ---关闭阻挡透明怪2
			aiObj:ActiveSpawner(782,false) ---关闭阻挡透明怪3
			aiObj:ActiveSpawner(783,false) ---关闭阻挡透明怪4
			---aiObj:Say("guanguanguanguanguan",0, 1, true)
			aiObj:CreateTimer(6,11, 1, true, 0)	--- 创建6号定时器（用于释放p2阶段的聚拢）
			aiObj:RemoveTimer(5)   ---删除5号定时器
	end
	if timerid == 6 then
		---aiObj:Say("come to timer6",0, 1, true)
		aiObj:Say("$dialog3358",1,0)
		if targetId ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1547
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:Say("$dialog3369",1,0)
			local rand = math.random(771 , 774)
			local rand2 = math.random(771 , 774)
			repeat
				rand2 = math.random(771 , 774)
			until( rand2 ~= rand )
			aiObj:ActiveSpawner(rand,true) ---开启守护光柱1
			aiObj:ActiveSpawner(rand2,true) ---开启守护光柱2
			aiObj:ActiveSpawner(rand+9,true) ---开启阻挡透明怪1
			aiObj:ActiveSpawner(rand2+9,true) ---开启阻挡透明怪2
			aiObj:ActiveSpawner(rand+5,false) ---关闭损坏光柱1
			aiObj:ActiveSpawner(rand2+5,false) ---关闭损坏光柱2
		end
			aiObj:CreateTimer(7,13, 1, true, 0)	--- 创建7号定时器（用于释放P2阶段的释放子物体）
			aiObj:RemoveTimer(6)   ---删除6号定时器
	end
	if timerid == 7 then
		---aiObj:Say("come to timer8",0, 1, true)
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1548
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(8,13, 1, true, 0)	--- 创建8号定时器（用于释放P2阶段的聚拢2）
		aiObj:RemoveTimer(7)   ---删除7号定时器
	end
	if timerid == 8 then
		if targetId ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1547
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(9,8, 1, true, 0)	--- 创建9号定时器（用于释放P2阶段的重伤）
		aiObj:RemoveTimer(8)   ---删除8号定时器
	end
	if timerid == 9 then
		aiObj:Say("$dialog3360",1,0)
		---aiObj:Say("come to timer9",0, 1, true)
			if targetId ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1546
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(10,8, 1, true, 0)	--- 创建10号定时器（用于释放P3阶段的炎爆2）
			aiObj:RemoveTimer(9)   ---删除9号定时器
	end
	if timerid == 10 then
		---aiObj:Say("come to timer10",0, 1, true)
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill =1545
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			---aiObj:Say("guanguanguanguanguan",0, 1, true)
		end
			aiObj:ActiveSpawner(771,false) ---关闭守护光柱1
			aiObj:ActiveSpawner(772,false) ---关闭守护光柱2
			aiObj:ActiveSpawner(773,false) ---关闭守护光柱3
			aiObj:ActiveSpawner(774,false) ---关闭守护光柱4
			aiObj:ActiveSpawner(780,false) ---关闭阻挡透明怪1
			aiObj:ActiveSpawner(781,false) ---关闭阻挡透明怪2
			aiObj:ActiveSpawner(782,false) ---关闭阻挡透明怪3
			aiObj:ActiveSpawner(783,false) ---关闭阻挡透明怪4
			aiObj:ActiveSpawner(776,true) ---开启损坏光柱1
			aiObj:ActiveSpawner(777,true) ---开启损坏光柱2
			aiObj:ActiveSpawner(778,true) ---开启损坏光柱3
			aiObj:ActiveSpawner(779,true) ---开启损坏光柱4
		aiObj:CreateTimer(6,11, 1, true, 0)	--- 创建6号定时器（用于释放P2阶段的聚拢1）
		aiObj:RemoveTimer(10)   ---删除10号定时器
	end
	if timerid == 11 then
		local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
		---aiObj:Say("boss_hp ="..boss_hprate..",off6 ="..off6.."!",0, 1, true)
        if boss_hprate <= state_hprate  and off6==0 then ---BOSS血量低于50%后转为P2阶段
            boss_phase = 2
			aiObj:Say("$dialog3370",1,0)
            aiObj:RemoveTimer(2)	--- 停止使用P1的炎爆
			aiObj:RemoveTimer(3)	--- 停止使用P1的重伤
			aiObj:RemoveTimer(4)	--- 停止使用P1的释放子物体
            aiObj:CreateTimer(5,5, 1, true, 0)	--- 创建5号定时器（用于P2阶段炎爆）
			off6=1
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
