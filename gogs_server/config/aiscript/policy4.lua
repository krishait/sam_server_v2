--[[
	创建人：郭珅
	用途：雪原2世界boss刷新控制怪
	雪原2紧急时间控制怪
	雪原2工会战控制怪
]]--

local checktime = 10 --- 检查时间间隔
local off = 0 -- 世界boss检测开关
local off1 = 0 -- 采集成就_雪鼠花
local off2 = 0 -- 大世界坐骑熊精英刷新开关
local off3 = 0 -- 大世界坐骑熊BOSS喊话开关
--公会战和公会宴会检查
local off_fight = 0
local off_feast = 0
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
aiObj:SetGlobalData(1006,0)-- 将检测boss黑暗艾琳状态用全局参数归0
aiObj:SetSceneData(102,0) ---重置场景参数（用于采集成就-雪鼠花）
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
			if level >=50  then  -- 如果取得玩家等级大于等于50则开启控制器13
				aiObj:ActiveSpawner(13,true) -- 开启20-60级boss控制器 13 亡魂聚合体
				off =1
			end
		end
		if  th ==19 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日19:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=50  then  -- 如果取得玩家等级大于等于50则开启控制器14
			aiObj:ActiveSpawner(14,true) -- 开启20-60级boss控制器 14 亡魂聚合体
			off =1
			end
		end
		if  th ==22 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日22:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=50  then  -- 如果取得玩家等级大于等于50则开启控制器15
				aiObj:ActiveSpawner(15,true) -- 开启20-60级boss控制器 15 亡魂聚合体
				off =1
			end
		end
		if tm >= 25 and off == 1 then --当时间为整点25分后重新设置off=0 继续检测时间
			off = 0
		end
		if  tm >=58  and tm <=60  then --在58分后的四分钟检测全局参数1001并归0，用于保证boss的追踪任务可以正常接取
			if aiObj:GetGlobalData(1006) == 1 then
				aiObj:SetGlobalData(1006,0) -- 将检测boss状态用全局参数归0
			end
		end
		--公会战开启和关闭
		if tw ==6  then
			local level = aiObj:GetLevelTop(100)
			if th == 20 and tm >=5 and tm <45 and off_fight ==0 and level >= 65 then
				off_fight =1
			--	aiObj:Say("领土争夺战的序幕已经拉开，拿起你的刀剑，为了公会的荣耀而战吧！",1)
				local Sid = aiObj:ServerID() --获取线
				if Sid == 1 then
					aiObj:ActiveSpawner(260,true)--激活公会战区域
				end
			end

			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				off_fight2 =0
				local Sid = aiObj:ServerID() --获取线
				if Sid == 1 then
					aiObj:ActiveSpawner(260,false)--激活公会战区域
				end
			end
		end
			--公会宴会开启关闭
					if tw == 6 or tw == 0 then
		if th == 19 and tm> 29 and off_feast == 0 then
			aiObj:ActiveSpawner(327,true)--激活公会宴会
			off_feast = 1
		end
end
		if th >19 and off_feast >0  then
			aiObj:ActiveSpawner(327,false) --关闭公会宴会
			aiObj:ActiveSpawner(328,false) --关闭公会宴会
			aiObj:ActiveSpawner(329,false) --关闭公会宴会
			aiObj:ActiveSpawner(330,false) --关闭公会宴会
			aiObj:ActiveSpawner(331,false) --关闭公会宴会
			off_feast = 0
		end
		 ---雪鼠死光，雪鼠花出现
		 if aiObj:GetSceneData(102) >= 6 and off1 == 0 then
			 aiObj:ActiveSpawner(342,true)--激活雪鼠花
			 aiObj:CreateTimer(2,30, 1, true, 0)	--- 创建2号定时器（用于关闭雪鼠花）
			 off1 = 1
		 end
		local Sid = aiObj:ServerID() --获取线
		if Sid == 1 or Sid == 2 or Sid ==3 then
	    if th == 11 and tm >0 and tm <30 and off2 == 0 then
		    local rand1 = math.random(1,100)   --随机生成坐标
		    if rand1 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点1！！",2)
		    elseif 25 <= rand1 and rand1 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点2！！",2)
		    elseif 50 <= rand1 and rand1 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点3！！",2)
		    elseif 75 <= rand1 and rand1 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 2, -112, 0)  --坐标点4召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点4！！",2)
		    end
			off2 = 1
		end
		if th == 13 and tm >0 and tm <30 and off2 == 0 then
		    local rand2 = math.random(1,100)   --随机生成坐标
		    if rand2 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand2 and rand2 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand2 and rand2 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand2 and rand2 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if th == 15 and tm >0 and tm <30 and off2 == 0 then
		    local rand3 = math.random(1,100)   --随机生成坐标
		    if rand3 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand3 and rand3 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand3 and rand3 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand3 and rand3 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if th == 17 and tm >0 and tm <30 and off2 == 0 then
		    local rand4 = math.random(1,100)   --随机生成坐标
		    if rand4 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand4 and rand4 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand4 and rand4 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand4 and rand4 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if th == 19 and tm >0 and tm <30 and off2 == 0 then
		    local rand5 = math.random(1,100)   --随机生成坐标
		    if rand5 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand5 and rand5 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand5 and rand5 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand5 and rand5 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if th == 21 and tm >0 and tm <3 and off3 == 0 then
			local say = aiObj:ServerID()
				if say == 1 then
					aiObj:Say("$dialog2530",2,0) -- 世界喊话预告熊坐骑boss的刷新
				end
			off3 = 1
		end
		if th == 21 and tm >=3 and tm <30 and off2 == 0 and Sid == 1 then  --1线刷新熊坐骑BOSS
		    local rand6 = math.random(1,100)   --随机生成坐标
		    if rand6 < 25 then
		     aiObj:CreateMob(8894, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点1！！",2)
		    elseif 25 <= rand6 and rand6 < 50 then
		     aiObj:CreateMob(8894, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点2！！",2)
		    elseif 50 <= rand6 and rand6 < 75 then
		     aiObj:CreateMob(8894, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点3！！",2)
		    elseif 75 <= rand6 and rand6 <= 100 then
		     aiObj:CreateMob(8894, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
			 --aiObj:Say("小熊刷新在召唤点4！！",2)
		    end
			off2 = 1
		end
		if th == 23 and tm >0 and tm <30 and off2 == 0 then
		    local rand7 = math.random(1,100)   --随机生成坐标
		    if rand7 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand7 and rand7 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand7 and rand7 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand7 and rand7 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if th == 1 and tm >0 and tm <30 and off2 == 0 then
		    local rand8 = math.random(1,100)   --随机生成坐标
		    if rand8 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand8 and rand8 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand8 and rand8 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand8 and rand8 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if th == 3 and tm >0 and tm <30 and off2 == 0 then
		    local rand9 = math.random(1,100)   --随机生成坐标
		    if rand9 < 25 then
		     aiObj:CreateMob(8886, 12, -8, 2, -8, 0)  --坐标点1召唤熊坐骑
		    elseif 25 <= rand9 and rand9 < 50 then
		     aiObj:CreateMob(8886, 12, 20, 1, -145, 0)  --坐标点2召唤熊坐骑
		    elseif 50 <= rand9 and rand9 < 75 then
		     aiObj:CreateMob(8886, 12, -118, 2, -150, 0)  --坐标点3召唤熊坐骑
		    elseif 75 <= rand9 and rand9 <= 100 then
		     aiObj:CreateMob(8886, 12, 227, 9, -112, 0)  --坐标点4召唤熊坐骑
		    end
			off2 = 1
		end
		if tm >= 30 and off2 == 1 then
			off2 = 0
		end
		if tm >= 3 and off3 == 1 then
			off3 = 0
		end
		end
	 end
	 if timerid == 2 then
	       ---aiObj:Say("定时器2到了，关闭雪鼠花！！",0)
		 aiObj:ActiveSpawner(342,false) ---关闭雪鼠花
		 off1 = 0
		 aiObj:SetSceneData(102,0)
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
