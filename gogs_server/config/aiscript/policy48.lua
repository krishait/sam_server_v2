--[[
	创建人：王天文
	用途：80级副本圣光遗迹BOSS策略
]]--


local skill_level = 1 ---------------------技能等级
local off1 = 1 --------------------------阶段开关，为0时是第一次进战斗
local off2 = 0 --------------------------检测70以上开关
local off3 = 0---------------------------检测30-50开关
local off4 = 0---------------------------检测50-70开关
local off5 = 0 --------------------------检测30-0开关
local off6 = 0 --------------------------炸弹人自爆执行一次开关

function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()--取得自己的ID
		if tid == 9732 then -------主控怪
			aiObj:SetSceneData(1,0)  --阶段监控场景参数
			aiObj:SetSceneData(2,0)  --杀怪开BOSS计数
			aiObj:SetSceneData(3,0)  --boss阶段检测（标记70%,30%为转脸阶段）
			aiObj:CreateTimer(1, 2, 0, false, 0) ---循环检测场景参数，开BOSS
		elseif tid == 9638 then --------------------------------------------BOSS
			aiObj:CreateTimer(2, 1, 0, false, 0) ------------------------循环检测阶段设计
			aiObj:CreateTimer(13, 5, 1, false, 0)------------------------5S后转换阵营
		elseif tid == 9632 then -------------------------------------炸弹人右大哥,释放右蛋
			aiObj:CreateTimer(10, 40, 0, false, 0)
		elseif tid == 9857 then -------------------------------------炸弹人左大哥，释放左蛋
			aiObj:CreateTimer(11, 40, 0, false, 0)
		elseif tid == 9930 then -------------------------------------引信
			--aiObj:CreateTimer(14, 1, 0, false, 0) -----------------------引信点燃炸弹
		elseif tid == 9631 then -------------------------------------炸弹人右蛋出生，遵循贝塞尔曲线行动
			aiObj:ChangePath(7815, 1, 0)
		elseif tid == 9858 then -------------------------------------炸弹人左蛋出生，遵循贝塞尔曲线行动
			aiObj:ChangePath(7813, 1, 0)
		elseif tid == 9931 then----------------------重伤天使出生扫描炸弹人
		aiObj:ScanEnemy(99, true, false)	----对指定范围内进行扫描，寻找敌对阵营的对象
		end
end
function Battle(aiObj)   ---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
local tid = aiObj:GetSelfTID()--取得自己的ID
		if tid == 9638 then -----------------------------------------BOSS进战斗开始判断在哪一阶段
				off2 = 0
				off3 = 0
				off4 = 0
				off5 = 0
			if aiObj:GetSceneData(3)==1 and off1 == 0 then ------------------------第一次出生，直接进入4号定时器
				aiObj:CreateTimer(4, 5, 1, true, 0)
			elseif aiObj:GetSceneData(3)==1 and off1 == 1 then ------------------------100-70,50-30有面具，激活3号定时器，开始有脸循环，有脸循环从换脸开始执行
				aiObj:CreateTimer(3, 2, 1, true, 0)
			elseif aiObj:GetSceneData(3)==2 then--------------------其他时刻，开启没脸循环，没脸循环从脸碎开始执行
				aiObj:CreateTimer(6, 2, 1, true, 0)
			end
		elseif tid == 9851 or tid == 9931 then---------------------------------------------重伤天使进入技能循环
			aiObj:CreateTimer(9, 7, 0, true, 0)
		elseif tid == 9631 then -------------------------------------炸弹人右蛋出生，遵循贝塞尔曲线行动
			aiObj:CreateTimer(12, 2, 1, true, 0) ------------------------循环检测准备释放自爆
		elseif tid == 9858 then -------------------------------------炸弹人左蛋出生，遵循贝塞尔曲线行动
			aiObj:CreateTimer(12, 2, 1, true, 0) ------------------------循环检测准备释放自爆
		end


end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then -------------------------------------------主控怪检测BOSS阶段，开控制器
		if aiObj:GetSceneData(2)==0 then ------------判断场景参数2，第一波小怪死亡出第二波
			aiObj:ActiveSpawner(685,true)  ---------------------------一阶段开怪
		elseif aiObj:GetSceneData(2)==3 then --------------------------第一波死亡出第二波
			aiObj:ActiveSpawner(702,true)
		elseif aiObj:GetSceneData(2)==6 then --------------------------第二波死亡出第三波
			aiObj:ActiveSpawner(703,true)
		elseif aiObj:GetSceneData(2)==12 then -------------------------第三波死亡出BOSS一阶段
			aiObj:ActiveSpawner(683,true) ---------------------------------BOSS出生
			aiObj:ActiveSpawner(684,true) ------------------------------------引信
		end
	end

	if timerid == 2 then --------------------------------------------------------血量检测器
		local boss_hp, boss_maxhp = aiObj:GetSelfHP() -------------------------- 获取BOSS当前血量和最大血量
		local boss_hprate = boss_hp / boss_maxhp -----------------------------boss血量检测比
		if boss_hprate >= 0.8 then ---------------------------------------------100%到70%,有面具，场景参数为1
			aiObj:SetSceneData(3,1)
			if off2 == 0 then
				aiObj:RemoveTimer(3)
				aiObj:RemoveTimer(4)
				aiObj:RemoveTimer(5)
				aiObj:RemoveTimer(6)
				aiObj:RemoveTimer(7)
				aiObj:RemoveTimer(8)
				aiObj:CreateTimer(3, 2, 1, true, 0)
				off2 = 1
				off3 = 0
				off4 = 0
				off5 = 0
			end
		elseif boss_hprate > 0.4 and boss_hprate < 0.8 then -----------------30%-50%,有面具，场景参数为1
			aiObj:SetSceneData(3,2)
			if off3 == 0 then
				aiObj:RemoveTimer(3)
				aiObj:RemoveTimer(4)
				aiObj:RemoveTimer(5)
				aiObj:RemoveTimer(6)
				aiObj:RemoveTimer(7)
				aiObj:RemoveTimer(8)
				aiObj:CreateTimer(6, 2, 1, true, 0)
				off2 = 1
				off3 = 1
				off4 = 0
				off5 = 0
			end
		elseif  boss_hprate > 0.3 and boss_hprate <= 0.4 then-------------------------------------------------------------------其他情况，有面具，场景参数为1
			aiObj:SetSceneData(3,1)
			aiObj:ActiveSpawner(704,true) ---------------------------------------激活英灵神碑
			if off4 == 0 then
				aiObj:RemoveTimer(3)
				aiObj:RemoveTimer(4)
				aiObj:RemoveTimer(5)
				aiObj:RemoveTimer(6)
				aiObj:RemoveTimer(7)
				aiObj:RemoveTimer(8)
				aiObj:CreateTimer(3, 2, 1, true, 0)
				off2 = 1
				off3 = 1
				off4 = 1
				off5 = 0
			end
		elseif  boss_hprate <= 0.3 then-------------------------------------------------------------------其他情况，没有面具，场景参数为2
			aiObj:SetSceneData(3,2)
			if off5 == 0 then
				aiObj:RemoveTimer(3)
				aiObj:RemoveTimer(4)
				aiObj:RemoveTimer(5)
				aiObj:RemoveTimer(6)
				aiObj:RemoveTimer(7)
				aiObj:RemoveTimer(8)
				aiObj:CreateTimer(6, 2, 1, true, 0)
				off2 = 1
				off3 = 1
				off4 = 1
				off5 = 1
			end
		end
	end

	if timerid == 13  then
		aiObj:CastSkill(9638, 1444, 1) --------------------------------------------------直接切上一阶段BUFF
		aiObj:Say(aiObj:GetString(48, 1),1) --------监测到入侵者！！！准备进入防卫模式！！！
		aiObj:ChangeFaction(9) --------------------------------------------------------进入技能循环转换阵营
	end
------------------------------【【                                            】】-----------------------------------------------------------------------------------------
------------------------------【【               有面具循环                   】】-----------------------------------------------------------------------------------------
------------------------------【【                                            】】-----------------------------------------------------------------------------------------

	if timerid == 3 then -------------------------------------------------------------带上面具，开始防御姿态循环
		aiObj:Say(aiObj:GetString(48, 7),1) --------核心遭到打击！！！开启防御模式！！
		aiObj:Say("$dialog2853",1,0) ------------炸弹提示！！
				if aiObj:TargetFirst() ~= ffffffffffffffff then
					local target = aiObj:TargetFirst()
					local skill = 1446
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
					aiObj:CreateTimer(4, 8, 1, true, 0) -------------------------------------天罚准备
				end
		aiObj:RemoveTimer(3)
	end

	if timerid == 4  then -----------------------------------------------------------天罚光雨+召唤天使
		aiObj:Say(aiObj:GetString(48, 3),1) --------威胁排除机制出现错误！！正在召唤守护者排除威胁！！
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1412
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		off1 = 1
		aiObj:CreateTimer(5, 10, 1, true, 0) ---------------------------------------------------二阶段死亡射线准备
		aiObj:RemoveTimer(4)
	end

	if timerid == 5 then ------------------------------------------------------------------横扫或者纵扫
		aiObj:Say(aiObj:GetString(48, 4),1) --------灼热射线准备完毕！！
		local rand = math.random(1,6)
		if rand <=3 then---------------------------------------------------------------死亡射线，横扫
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =  1413
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand >3 then ------------------------------------------------------------死亡射线，纵扫
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1414
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		end
			aiObj:CreateTimer(4, 8, 1, true, 0) -------------------------------------------有面具的技能循环
			aiObj:RemoveTimer(5)
	end
------------------------------【【                                            】】-----------------------------------------------------------------------------------------
------------------------------【【               无面具循环                   】】-----------------------------------------------------------------------------------------
------------------------------【【                                            】】-----------------------------------------------------------------------------------------

	if timerid == 6 then -----------------------------------------------------------------进入三阶段开始，播放脸部碎裂
		aiObj:Say("$dialog2854",1,0) ------------炸弹无用了！！
		aiObj:Say(aiObj:GetString(48, 5),1) --------入侵威胁升级！！！开启战斗模式！！！
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1436
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(7,11, 1, true, 0)
			off1 = 4 ----------------------------------------------------打破循环，直接进入7,8循环组
		end
		aiObj:RemoveTimer(6)
	end

	if timerid == 7 then ----------------------------------------------------------------------二阶段十字死亡射线
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1437
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(8, 15, 1, true, 0)--------------------------------------------------准备释放核心过载
		end
		aiObj:RemoveTimer(7)
	end

	if timerid == 8 then --------------------------------------------------------------------核心过载释放
		aiObj:Say(aiObj:GetString(48, 6),1) --------核心过载！！！准备释放过剩能量！！！！
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1415
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(7, 7, 1, true, 0)
		end
		aiObj:RemoveTimer(8)
	end

----------------------------------------------小怪阶段----------------------------------------------------------------------------
	if timerid == 9 then ----------------------------------------------天使小怪释放技能重伤
		local rand = math.random(1,50) -----------------扫描小怪
		if rand<=15  then ----------------------------------------------30%释放重伤
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1438
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand>15 and rand<40 then -------------------------------50%释放圣光降临
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1439
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand>=40 then ----------------------------------------------20%释放震裂一击
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1440
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		end
	end

	if timerid == 10 then ------------------------------------------------炸弹人右大哥释放右蛋
		if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1417
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
	end

	if timerid == 11 then ------------------------------------------------炸弹人左大哥释放左蛋
		if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1442
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
	end

	if timerid == 12 then ------------------------------------------------自爆认证
		aiObj:Say(aiObj:GetString(48, 2),1) --------发现威胁！！73-S型开始清扫威胁！！
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1443
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(14, 1, 0, true, 0)
	end

if timerid == 14 then ------------------------------------------------自爆
	--aiObj:Say("走到定时器14准备检测血量",1,true)
	local boss_hp, boss_maxhp = aiObj:GetSelfHP() -------------------------- 获取炸弹人当前血量和最大血量
	local boss_hprate = boss_hp / boss_maxhp -----------------------------炸弹人血量检测比
	--aiObj:Say("当前血量为"..boss_hprate.."!",1,true)
		if boss_hprate <= 0.3 then ---------------------------------------------血量低于30%自爆
			if aiObj:TargetFirst() ~= ffffffffffffffff then
					local target = aiObj:TargetFirst()
					local skill = 1445
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
					--aiObj:Say("释放技能1445",1,true)
			end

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

