--[[
	创建人：王天文
	用途：80级副本圣光遗迹BOSS策略
]]--

local off1 = 0 -------------------------------------------二阶段标示
local off2 = 0 -------------------------------------------多人模式二阶段关闭大天使开关
local off3 = 0 -------------------------------------------致命转化准备标示
local off4 = 0 -------------------------------------------天使长喊话标记
local off5 = 0 ------------------------------------------第一次BOSS降生激活大天使进战斗
local skilllevel = 1

function Main (aiObj) --战斗外
	local tid = aiObj:GetSelfTID()--取得自己的ID
	if tid == 10088 then ----------------------------------主控怪
		aiObj:SetSceneData(1,0)  --阶段监控场景参数
		aiObj:SetSceneData(2,0)  --杀怪开BOSS计数
		aiObj:SetSceneData(3,0) --天使释放技能之后主控怪放
		aiObj:SetSceneData(4,0) --用于怪物之间通讯，在BOSS二阶段改变为1
		aiObj:SetSceneData(5,0) --卡西迪奥释放大招标示，释放为1，准备阶段为0
		aiObj:SetSceneData(8,0) -- 卡西迪奥出生告诉大天使
		aiObj:CreateTimer(1, 2, 0, false, 0) ---循环检测场景参数，开BOSS
	elseif tid == 10076 then ------------------------------------BOSS检测血量开启二阶段
		aiObj:Say(aiObj:GetString(56, 1),1) --------------------------------------------"很不错！冒险者，你收拾掉了我的羽翼。接下来，你们将充分的理解实力的差距！"
		aiObj:CreateTimer(2, 2, 0, false, 0)
	elseif tid == 10085 then -------------------------------出生扫描敌人
		aiObj:CreateTimer(10, 2, 0, false, 0)
	elseif tid == 10115 then ----------------------------大天使
		--aiObj:Say("天使长出生",1,0)
		aiObj:CreateTimer(15, 2, 0, false, 0) ----------------------------看心情释放护盾
		aiObj:ScanEnemy(15, 1, 0)
	end
end
function Battle(aiObj)   ---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
local tid = aiObj:GetSelfTID()--取得自己的ID
		if tid == 10076 then -----------------------------------------BOSS进战斗
			aiObj:CreateTimer(3, 2, 1, true, 0)
			aiObj:SetSceneData(8,1) -- 卡西迪奥出生告诉大天使
		elseif tid == 10077 then ----------------------------------------黑天使进战斗
			aiObj:CastSkill(10077, 1466, 1)
			aiObj:CreateTimer(7,5, 1, true, 0)
		elseif tid == 10151 then ----------------------------------------无掉落黑天使进战斗
			aiObj:CastSkill(10151, 1466, 1)
			aiObj:CreateTimer(7,5, 1, true, 0)
		elseif tid == 10085 then -----------------------------------------白天使进战斗
			aiObj:CastSkill(10085, 1465, 1)
			aiObj:CreateTimer(9, 5, 1, true, 0)
		elseif tid == 10115 then -----------------------------------------天使长
			aiObj:CreateTimer(11, 2, 0, true, 0) ----------------------------看心情释放护盾
			aiObj:CastSkill(10115, 1465, 1)
		end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then -------------------------------------------主控怪检测BOSS阶段，开控制器
		local dungeontype = aiObj:GetTeamInstMemberCount() -------------------------------判断是否组队副本
		if aiObj:GetSceneData(1)>=3 and aiObj:GetSceneData(1) < 6 then---------------------------------第一波
			aiObj:ActiveSpawner(705,true)
			aiObj:ActiveSpawner(712,true) ----------------------天使长出生
		elseif aiObj:GetSceneData(1)>=6 and aiObj:GetSceneData(1) < 15 then -----------------------------第二波刷怪并出生大天使
			aiObj:ActiveSpawner(706,true)

		elseif aiObj:GetSceneData(1)>=15 and aiObj:GetSceneData(1)<=17 and off3 ==0 then -------------如果产生了转化，提示注意血量
			aiObj:Say("$dialog2916",1,0) ---------------------------------开护盾
			off3 = 1
		elseif aiObj:GetSceneData(1)>=18 and off3 ==1 then ------------------------------------好多人被转化过了，再次提示注意血量控制
		 aiObj:Say("$dialog2916",1,0) ---------------------------------开护盾
		 off3 = 2
		end
		--[[		local dungeontype = aiObj:GetTeamInstMemberCount() -------------------------------判断是否组队副本
				if dungeontype == 0 then
					aiObj:Say("单人本",1,true)
				else
					aiObj:Say("应该有"..dungeontype.."名玩家",1,true)
				end]]

		if aiObj:GetSceneData(2)>=6 and aiObj:GetSceneData(1)>=15 then
			aiObj:ActiveSpawner(707,true) ------------------------------所有天使死光，出现卡西迪奥
			--elseif aiObj:GetSceneData(2)>=7 then
			--	--	aiObj:Say("$dialog2917",1,0)
		end
		if aiObj:GetSceneData(4)==1 and dungeontype ~= 0 and off2 == 0 then ---------------------------------多人模式时二阶段关闭天使长并丢出矿物
			aiObj:ActiveSpawner(712,false)------------------------二阶段关闭大天使
			aiObj:Say("$dialog2917",1,0)
			--local x , y , z = aiObj:GetSelfPos()
			aiObj:ActiveSpawner(713,true)
			off2 = 1
		end

	end

	if timerid == 2 then --------------------------------------------------------血量检测器
		local boss_hp, boss_maxhp = aiObj:GetSelfHP() -------------------------- 获取BOSS当前血量和最大血量
		local boss_hprate = boss_hp / boss_maxhp -----------------------------boss血量检测比
		if boss_hprate <= 0.6 then ---------------------------------------------60%以下，开始二阶段，多一个技能
			off1=1 --开矿
			aiObj:SetSceneData(4,1)
		else
			aiObj:SetSceneData(4,0)
		end
	end

	if timerid == 3 then -------------------------------------------------------------BOSS释放技能----幻影攻击
		aiObj:Say(aiObj:GetString(56, 2),1)-----------------------------------------------"告诉我,你陨落前希望看到什么光景？"
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1451
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(4,5, 1, true, 0) -----------------------------------------下一个技能--天使降临
		end
		aiObj:RemoveTimer(3)
	end

	if timerid == 4  then -----------------------------------------------------------天使降临
		aiObj:Say(aiObj:GetString(56, 3),1) ----------------------------------------"我踏圣光而来！我既是正义！！！"
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1450
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(5,5, 1, true, 0) -----------------------------------------下一个技能--连锁爆破
		end
		aiObj:RemoveTimer(4)
	end

	if timerid == 5 then ------------------------------------------------------------------连锁爆破
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1452
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end

		if off1 == 0 then ---------------------------------------------------下一个技能--循环会幻影攻击或者震裂之击
			aiObj:CreateTimer(3,7, 1, true, 0) -----------------------------------------下一个技能--幻影攻击
		elseif off1 == 1 then
			aiObj:CreateTimer(6,7, 1, true, 0) -----------------------------------------下一个技能--者震裂之击
		end
		aiObj:RemoveTimer(5)
	end

	if timerid == 6 then -----------------------------------------------------------------震裂之击
		aiObj:SetSceneData(5,1) --------------------------------------------------大招标示，此时大天使开始释放护盾
		aiObj:Say("$dialog2915",1,0) ---------------------------------开护盾
		aiObj:Say(aiObj:GetString(56, 4),1)----------------------------------------"圣光啊！！！斩断我面前敌人的一切罪责吧！我将以他之血净化他魂！！！"
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1453
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(3,15, 1, true, 0) -----------------------------------------循环技能
		end
		aiObj:RemoveTimer(6)
	end

------------------------------【【                                            】】-----------------------------------------------------------------------------------------
------------------------------【【                 黑天使技能                 】】-----------------------------------------------------------------------------------------
------------------------------【【                                            】】-----------------------------------------------------------------------------------------

	if timerid == 7 then ----------------------------------------------------------------------圆型伤害OR邪能闪电扇形
		local dungeontype = aiObj:GetTeamInstMemberCount() -------------------------------判断是否组队副本
		local rand = math.random(1,50)
		if rand >= 25 then -------------------------------------------------------------范围圆
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1454
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand <=24 then -------------------------------------------------------扇形
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1455
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		end
		if aiObj:GetSceneData(4) == 1 and dungeontype ~= 0 then -----------------------------------------------------致命转换释放开关
			aiObj:CreateTimer(8,7, 1, true, 0) -----------------------------------------随机释放致命转化
		else
			aiObj:CreateTimer(13,7, 1, true, 0) -----------------------------------------循环技能
		end
		aiObj:RemoveTimer(7)
	end

	if timerid == 13 then ----------------------------------------------------------------------圆型伤害OR邪能闪电扇形
		local dungeontype = aiObj:GetTeamInstMemberCount() -------------------------------判断是否组队副本
		local rand = math.random(1,50)
		if rand >= 25 then -------------------------------------------------------------范围圆
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1454
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand <=24 then -------------------------------------------------------扇形
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1455
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		end
		if aiObj:GetSceneData(4) == 1 and dungeontype ~= 0 then -----------------------------------------------------致命转换释放开关
			aiObj:CreateTimer(8,7, 1, true, 0) -----------------------------------------随机释放致命转化
		else
			aiObj:CreateTimer(7,7, 1, true, 0) -----------------------------------------循环技能
		end
		aiObj:RemoveTimer(13)
	end

	if timerid == 8 then --------------------------------------------------------------------致命转化释放
		aiObj:Say(aiObj:GetString(56, 7),1)-------------------------------------------"快加入我们！你的灵魂将受到艾格拉的庇佑！"
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 1456
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:CreateTimer(7,20, 1, true, 0)
		aiObj:RemoveTimer(8)
	end

------------------------------【【                                            】】-----------------------------------------------------------------------------------------
------------------------------【【                 白天使技能                 】】-----------------------------------------------------------------------------------------
------------------------------【【                                            】】-----------------------------------------------------------------------------------------
	if timerid == 9 then ----------------------------------------------天使小怪释放技能重伤
		local rand = math.random(1,50) -----------------扫描小怪
		if rand<=5  then ----------------------------------------------神恩枷锁
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1459
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand>5 and rand<30 then -------------------------------50%释放圣光审判
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1460
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif rand>=30 then ----------------------------------------------40%释放震裂一击
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1440
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		end
		aiObj:CreateTimer(9, 8, 1, true, 0)
	end

	if timerid == 10 then ----------------------------------------------扫怪专用
		aiObj:ScanEnemy(15, 1, 0)
		if aiObj:GetSceneData(1)>=15 and aiObj:GetSceneData(3) == 1 then
			local tid = aiObj:GetSelfTID()--取得自己的ID
			aiObj:Say(aiObj:GetString(56, 8),1)-------------------------------------------"不敢相信！我们赢了！"
			local target =  tid
			local skill = 1464
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end

	if timerid == 11 then ----------------------------------------------护盾
		local boss_hp, boss_maxhp = aiObj:GetSelfHP() -------------------------- 获取BOSS当前血量和最大血量
		local boss_hprate = boss_hp / boss_maxhp -----------------------------boss血量检测比
		local dungeontype = aiObj:GetTeamInstMemberCount() -------------------------------判断是否组队副本
		if aiObj:GetSceneData(1)>=15 and aiObj:GetSceneData(5) == 1 then -----------------第一次释放完毕之后等待二阶段才继续释放护盾
			aiObj:Say(aiObj:GetString(56, 9),1)--------------------------------------------"靠近我，冒险者！我会给你们神的庇护！！让你们逃过这一击！！"
			aiObj:CreateTimer(12, 5, 1, true, 0)
		end
		if boss_hprate <= 0.8 and off4 == 0 then ---------------------------------------------80%以下，开始二阶段，多一个技能
			aiObj:Say(aiObj:GetString(56, 5),1)--------------------------------------------"冒险者们！我的力量支撑不了多久！卡西迪奥太强大了！！"
			off4 = 1
		elseif boss_hprate <= 0.2 and off4 == 1 and dungeontype ~= 0 then
			aiObj:Say(aiObj:GetString(56, 6),1) --------------------------------------------"我将化为圣光随你们而战！当你需要我时，请在我的余晖下祈祷..."
			off4 = 2
		end

	end

	if timerid == 12 then ----------------------------------------------扫怪专用
		if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1457
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
		aiObj:SetSceneData(5,0)
	end

	if timerid == 14 and aiObj:GetSceneData(8) == 1 then ----------------------------------------------扫怪专用
		--aiObj:Say("14号定时器",1,0)
		aiObj:ChangeFaction(10)
		aiObj:ScanEnemy(15, 1, 0)
		--aiObj:Say("扫怪",1,0)
		aiObj:SetSceneData(8,2) -- 卡西迪奥出生告诉大天使
	end

	if timerid == 15 then ----------------------------------------------护盾
		if aiObj:GetSceneData(1)>=15 and aiObj:GetSceneData(3) == 0 then
			aiObj:Say(aiObj:GetString(56, 9),1)--------------------------------------------"靠近我，冒险者！我会给你们神的庇护！！让你们逃过这一击！！"
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1457
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
				aiObj:SetSceneData(3,1)
				--aiObj:Say("场景参数3=1",1,0)
				aiObj:CreateTimer(14, 2, 0, true, 0)
				--aiObj:Say("14号定时器创建",1,0)
				aiObj:ChangeFaction(14)
				--aiObj:Say("转阵营14",1,0)
				aiObj:RemoveTimer(15)
				--aiObj:Say("关闭15号定时器",1,0)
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

