--[[
	创建人：郭珅
	用途：雨林2世界boss刷新控制怪
	雨林2紧急时间控制怪
	雨林2工会战控制怪
]]--

local checktime = 10 --- 检查时间间隔
local off = 0 -- 世界boss检测开关
--公会战和公会宴会检查
local off_fight = 0
local off_feast = 0

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
aiObj:SetGlobalData(1007,0)-- 将检测boss天神费尔斯状态用全局参数归0

aiObj:CreateTimer(1,checktime, 0, true, 0)	--- 创建5号定时器（用于定时检测）
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。

	 if timerid == 1 then
		local th = tonumber(os.date("%H")) -- 取得服务器时间小时
		local tm = tonumber(os.date("%M")) -- 取得服务器时间分钟
		local tw = tonumber(os.date("%w"))--获取星期
		if  th ==12 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=60  then  -- 如果取得玩家等级大于等于60则开启控制器16
				aiObj:ActiveSpawner(16,true) -- 开启20-70级boss控制器 16 天神费尔斯
				off =1
			end
		end
		if  th ==19 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日19:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=60  then  -- 如果取得玩家等级大于等于0且小于30则开启控制器8
				aiObj:ActiveSpawner(17,true) -- 开启20-70级boss控制器 17 天神费尔斯
				off =1
			end
		end
		if  th ==22 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日22:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=60  then  -- 如果取得玩家等级大于等于0且小于30则开启控制器9
				aiObj:ActiveSpawner(18,true) -- 开启20-70级boss控制器 16 天神费尔斯
				off =1
			end
		end
		if  tm >= 25 and off == 1 then --当时间为整点20分后重新设置off=0 继续检测时间
			off = 0
		end
		if  tm >=58  and tm <=60  then --在58分后的四分钟检测全局参数1001并归0，用于保证boss的追踪任务可以正常接取
			if aiObj:GetGlobalData(1007) == 1 then
				aiObj:SetGlobalData(1007,0) -- 将检测boss状态用全局参数归0
			end
		end
		--公会战开启和关闭
		if tw ==6  then
			local level = aiObj:GetLevelTop(100)
			if th == 20 and tm >=5 and tm <45 and off_fight ==0 and level >= 75 then
				off_fight =1
			--	aiObj:Say("领土争夺战的序幕已经拉开，拿起你的刀剑，为了公会的荣耀而战吧！",1)
				local Sid = aiObj:ServerID() --获取线
				if Sid == 3 then
					aiObj:ActiveSpawner(261,true)--激活公会战区域
				end
			end

			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				off_fight2 =0
				local Sid = aiObj:ServerID() --获取线
				if Sid == 3 then
					aiObj:ActiveSpawner(261,false)--激活公会战区域
				end
			end
		end
		--公会宴会开启关闭
				if tw == 6 or tw == 0 then
		if th == 19 and tm> 29 and off_feast == 0 then
			aiObj:ActiveSpawner(524,true)--激活公会宴会
			off_feast = 1
		end
	end
		if th >19 and off_feast >0  then
			aiObj:ActiveSpawner(524,false) --关闭公会宴会
			aiObj:ActiveSpawner(525,false) --关闭公会宴会
			aiObj:ActiveSpawner(526,false) --关闭公会宴会
			aiObj:ActiveSpawner(527,false) --关闭公会宴会
			aiObj:ActiveSpawner(528,false) --关闭公会宴会
			off_feast = 0
		end
	 end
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
