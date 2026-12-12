--[[
	创建人:gexinxin
	用途：圣山之巅主控怪
]]--

local checktime = 10 --- 检查时间间隔
local off = 0 -- 世界boss检测开关
local Flower_Off = false


function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我是沙漠总控怪！！",2)
aiObj:CreateTimer(1,checktime,0, true, 0)	--- 创建1号定时器（用于定时检测）
aiObj:CreateTimer(2,10,0, true, 0)	--- 创建1号定时器（用于定时检测）

aiObj:SetGlobalData(1008,0)-- 将检测boss圣山之核状态用全局参数归0
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	 if timerid == 1 then
		 ---aiObj:Say("定时器1到了，检测时间！！",0)
		 local ty = tonumber(os.date("%y"))---获取年份（00-99）
		 local tn = tonumber(os.date("%m")) ---获取月份（01-12）
		 local td = tonumber(os.date("%d"))---获取日子（01-31）
		 local tm = tonumber(os.date("%M"))--获取分钟
		 local th = tonumber(os.date("%H"))--获取小时
		 local tw = tonumber(os.date("%w"))--获取星期
		 ---aiObj:Say("时间是"..tm,2)
		---世界boss圣山之核刷新---
		if  th ==12 and tm >= 10 and tm < 25 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=70  then  -- 如果取得玩家等级大于70开启控制器686
			    ---aiObj:Say("玩家等级大于70",2)
				aiObj:ActiveSpawner(686,true) -- 开启80级boss控制器 圣山之核
				off =1
			end
		end
		if  th ==19 and tm >= 10 and tm < 25 and off == 0  then		--当时间为每日19:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=70  then  -- 如果取得玩家等级大于70则开启控制器8
			aiObj:ActiveSpawner(687,true) -- 开启20级boss控制器 圣山之核
			off =1
			end
		end
		if  th ==22 and tm >= 10 and tm < 25 and off == 0  then		--当时间为每日22:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=70  then  -- 如果取得玩家等级大于70则开启控制器9
				aiObj:ActiveSpawner(688,true) -- 开启20级boss控制器 圣山之核
				off =1
			end
		end
		if  tm >= 25 and off == 1 then --当时间为整点20分后重新设置off=0 继续检测时间
			off = 0
		end
		if  tm >=58  and tm <=60  then --在58分后的四分钟检测全局参数1008并归0，用于保证boss的追踪任务可以正常接取
			if aiObj:GetGlobalData(1008) == 1 then
				aiObj:SetGlobalData(1008,0) -- 将检测boss状态用全局参数归0
			end
		end
     end
	if timerid == 2 and Flower_Off == false then							--
		local th = tonumber(os.date("%H")) -- 取得服务器时间小时
		local tm = tonumber(os.date("%M")) -- 取得服务器时间分钟
		if (th == 12 or th == 19 or th == 22) and tm == 10 then
			aiObj:ActiveSpawner(701,true)	--激活守护花
			aiObj:CreateTimer(3,90,1, false, 0)  ---检测时间
			Flower_Off = true
		end
	end
	if timerid == 3 then
		aiObj:ActiveSpawner(701,false)	--关闭守护花
		Flower_Off = false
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
