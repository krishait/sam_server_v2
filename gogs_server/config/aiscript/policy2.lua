--[[
	创建人：郭珅
	用途：沙漠2世界boss刷新控制怪
	沙漠2紧急事件控制怪
	沙漠2工会战控制怪
]]--

local checktime = 10 --- 检查时间间隔
local off = 0 -- 世界boss检测开关
local off1 = 0 --- 开关
local off2 = 0 --- 开关
local off3 = 0 ---双数点判断开关
local off4 = 0 ---单数点判断开关
local off5 = 0
local off6 = 0 ---激活紧急事件BOSS
local off7 = 0 ---激活紧急事件小BOSS
local off_fight = 0
local off_feast = 0

function Main(aiObj)
---主函数，在非战斗状态会被持续执行

aiObj:CreateTimer(1,checktime, 0, true, 0)	--- 创建5号定时器（用于定时检测）
aiObj:SetSceneData(101,0) ---重置场景参数
---aiObj:SetSceneData(103,0) ---重置场景参数
aiObj:SetGlobalData(1005,0)-- 将检测boss晶石沉睡者状态用全局参数归0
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
		 ---aiObj:Say("时间是"..tm,2)
		 local Global = aiObj:GetGlobalData(1)
		if off3 == 0 then
		     if th == 00 or th == 02 or th == 04 or th == 06 or th == 08 or th == 10 or th == 12 or th == 14 or th == 16 or th == 18 or th == 20 or th == 22 then
		         tm3 = 2
				 off3 = 1
				 off4 = 0
			 end
		end
		if off4 == 0 then
		     if th == 01 or th == 03 or th == 05 or th == 07 or th == 09 or th == 11 or th == 13 or th == 15 or th == 17 or th == 19 or th == 21 or th == 23 then
				 tm3 = 1
				 off4 = 1
				 off3 = 0
		     end
		end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 4 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
			 aiObj:SetSceneData(101,0) ---重置场景参数
			 ---aiObj:SetSceneData(103,2) ---用于开启高分任务
             aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于激活活动、超大号蛋蛋）
	         aiObj:CreateTimer(3,10, 1, true, 0)	--- 创建3号定时器（用于变异鼠和魔能学者）
	         aiObj:CreateTimer(4,720, 1, true, 0)	--- 创建4号定时器（用于倒计时3分钟）
			 aiObj:CreateTimer(5,840, 1, true, 0)	--- 创建5号定时器（用于倒计时1分钟）
			 aiObj:CreateTimer(6,870, 1, true, 0)	--- 创建6号定时器（用于倒计时30秒）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 104 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
			 aiObj:SetSceneData(101,0) ---重置场景参数
			 ---aiObj:SetSceneData(103,1) ---用于开启低分任务
             aiObj:CreateTimer(14,1, 1, true, 0)	--- 创建2号定时器（用于激活活动、超大号蛋蛋）
	         aiObj:CreateTimer(3,10, 1, true, 0)	--- 创建3号定时器（用于变异鼠和魔能学者）
	         aiObj:CreateTimer(4,720, 1, true, 0)	--- 创建4号定时器（用于倒计时3分钟）
			 aiObj:CreateTimer(5,840, 1, true, 0)	--- 创建5号定时器（用于倒计时1分钟）
			 aiObj:CreateTimer(6,870, 1, true, 0)	--- 创建6号定时器（用于倒计时30秒）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 8 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
             aiObj:CreateTimer(11,1, 1, true, 0)	--- 创建11号定时器（用于激活秘境活动）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm >= 15 and tm < 60 and off2 == 0 then
		     ---aiObj:Say("紧急事件关闭啦！！",2)
	         aiObj:CreateTimer(7,1, 1, true, 0)	--- 创建7号定时器（用于关闭活动）
			 ---aiObj:SetSceneData(103,0)
			 off2 = 1
         end
		 if tm3 == 1 and off5 == 0 then
		     ---aiObj:Say("紧急事件关闭啦！！",2)
	         aiObj:CreateTimer(7,1, 1, true, 0)	--- 创建7号定时器（用于关闭活动）
			 ---aiObj:SetSceneData(103,0)
			 off5 = 1
         end
		 ---小怪杀完，紧急事件小BOSS出现
		 if aiObj:GetSceneData(101) >= 1000 and Global == 4 and off7 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(8,1, 1, true, 0)	--- 创建8号定时器（用于用于激活梅利王）
			 off7 = 1
		 end
		 if aiObj:GetSceneData(101) >= 475 and Global == 104 and off7 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(8,1, 1, true, 0)	--- 创建8号定时器（用于用于激活梅利王）
			 off7 = 1
		 end
		 ---任务完成，紧急事件BOSS出现
		 if aiObj:GetSceneData(101) >= 1050 and Global == 4 and off6 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(9,1, 1, true, 0)	--- 创建9号定时器（用于用于让超大号蛋蛋改变阵营）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off6 = 1
		 end
		 if aiObj:GetSceneData(101) >= 525 and Global == 104 and off6 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(9,1, 1, true, 0)	--- 创建9号定时器（用于用于让超大号蛋蛋改变阵营）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off6 = 1
		 end
		if  th ==12 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=40  then  -- 如果取得玩家等级大于等于0且小于40则开启控制器10
				aiObj:ActiveSpawner(10,true) -- 开启2boss控制器 10 晶刺沉睡者
				off =1
			end
		end
		if  th ==19 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=40  then  -- 如果取得玩家等级大于等于0且小于40则开启控制器11
				aiObj:ActiveSpawner(11,true) -- 开启2boss控制器 11 晶刺沉睡者
				off =1
			end
		end
		if  th ==22 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=40  then  -- 如果取得玩家等级大于等于0且小于40则开启控制器12
				aiObj:ActiveSpawner(12,true) -- 开启2boss控制器 12 晶刺沉睡者
				off =1
			end
		end
		if  tm >= 25 and off == 1 then --当时间为整点20分后重新设置off=0 继续检测时间
			off = 0
		end
		if  tm >=58  and tm <=60   then --在58分后的四分钟检测全局参数1001并归0，用于保证boss的追踪任务可以正常接取
			if aiObj:GetGlobalData(1005) == 1 then
				aiObj:SetGlobalData(1005,0) -- 将检测boss状态用全局参数归0
			end
		end
		--公会战开启和关闭
		if tw ==6  then
			local level = aiObj:GetLevelTop(100)
			if th == 20 and tm >=5 and tm <45 and off_fight ==0 and level >=55 then
				off_fight =1
			--	aiObj:Say("领土争夺战的序幕已经拉开，拿起你的刀剑，为了公会的荣耀而战吧！",1)
				local Sid = aiObj:ServerID() --获取线
				if Sid == 5 then
					aiObj:ActiveSpawner(259,true)--激活公会战区域
				end
			end
			if off_fight2 == 0 and th == 20 and tm==40 then --公会战提醒
			--	aiObj:Say("领土争夺战还有5分钟结束，为了胜利冲啊！",1)
				off_fight2 =1
			end
			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				off_fight2 =0
				local Sid = aiObj:ServerID() --获取线
				if Sid == 5 then
					aiObj:ActiveSpawner(259,false)--激活公会战区域
				end
			end
		end
			--公会宴会开启关闭
					if tw == 6 or tw == 0 then
		if th == 19 and tm> 29 and off_feast == 0 then
			aiObj:ActiveSpawner(308,true)--激活公会宴会
			off_feast = 1
		end
	end
		if th >19 and off_feast >0  then
			aiObj:ActiveSpawner(308,false) --关闭公会宴会
			aiObj:ActiveSpawner(309,false) --关闭公会宴会
			aiObj:ActiveSpawner(310,false) --关闭公会宴会
			aiObj:ActiveSpawner(311,false) --关闭公会宴会
			aiObj:ActiveSpawner(312,false) --关闭公会宴会
			off_feast = 0
		end
	 end
	 if timerid == 2 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(2, 1),2) --"费恩：有了帝国的科技，我就能强化我的蛋蛋了！年轻人都给我打起精神！\n[F50000]紧急事件开始[FFFFFF][url=<4><><蚀日沙海(34,3,7.5)><3|0|34|3|7.5>][u][[00ffff]蚀日沙海(34,7.5)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(315,true) ---激活活动
		 aiObj:ActiveSpawner(435,true) ---激活高分活动
		 aiObj:ActiveSpawner(316,true) ---激活超大号蛋蛋
     end
	 if timerid == 3 then
		 ---aiObj:Say("定时器3到了，激活变异鼠和魔能学者！！",0)
		 aiObj:Say("$dialog1594",0,0)
         aiObj:ActiveSpawner(317,true) ---激活变异鼠和魔能学者
     end
	 if timerid == 4 then
		 aiObj:Say("$dialog920",0,0)
     end
	 if timerid == 5 then
		 aiObj:Say("$dialog921",0,0)
     end
	 if timerid == 6 then
		 aiObj:Say("$dialog922",0,0)
     end
	 if timerid == 7 then
		 ---aiObj:Say("定时器7到了，关闭活动！！",0)
		 aiObj:Say("$dialog923",0,0)
		 aiObj:SetSceneData(101,0) ---重置场景参数
		 aiObj:ActiveSpawner(315,false) ---关闭活动
         aiObj:ActiveSpawner(434,false) ---关闭活动
		 aiObj:ActiveSpawner(435,false) ---关闭活动
		 aiObj:ActiveSpawner(317,false) ---关闭变异鼠和魔能学者
		 aiObj:ActiveSpawner(318,false) ---关闭梅利王
		 aiObj:ActiveSpawner(407,false) ---关闭秘境
         aiObj:CreateTimer(10,1200, 1, true, 0)	--- 创建10号定时器（用于关闭超大号蛋蛋）
		 off1 = 0
     end
	 if timerid == 8 then
		 ---aiObj:Say("定时器8到了，激活梅利王！！",0)
		 aiObj:Say("$dialog1595",0,0)
         aiObj:ActiveSpawner(318,true) ---激活梅利王
		 aiObj:ActiveSpawner(317,false) ---关闭变异鼠和魔能学者
     end
	 if timerid == 9 then
		 ---aiObj:Say("定时器9到了，超大号蛋蛋改变阵营！！",0)
		 aiObj:Say("$dialog1596",0,0)
         aiObj:ActiveSpawner(315,false) ---关闭活动
		 aiObj:ActiveSpawner(434,false) ---关闭活动
		 aiObj:ActiveSpawner(435,false) ---关闭活动
		 aiObj:ActiveSpawner(317,false) ---关闭变异鼠和魔能学者
		 aiObj:ActiveSpawner(318,false) ---关闭梅利王
     end
	 if timerid == 10 then
	       ---aiObj:Say("定时器10到了，关闭BOSS！！",0)
		 aiObj:ActiveSpawner(316,false) ---关闭超大号蛋蛋
     end
	 if timerid == 11 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(2, 2),2) --"露娜：蚀日沙海出现了大量秘境传送门！冒险者们快组队进入秘境内部，消灭秘境之王！\n[F50000]紧急事件开始[FFFFFF][url=<4><><蚀日沙海(-70,0,18)><3|0|-70|0|18>][u][[00ffff]蚀日沙海(-70,18)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(407,true) ---激活秘境入口
		 aiObj:CreateTimer(12,300, 1, true, 0)	--- 创建8号定时器（用于用于激活2波入口）
     end
	 if timerid == 12 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     ---aiObj:Say("第2波入口开启啦！",2)
		 end
		 aiObj:ActiveSpawner(407,false) ---关闭秘境入口
         aiObj:ActiveSpawner(407,true) ---激活秘境入口
		 aiObj:CreateTimer(13,300, 1, true, 0)	--- 创建9号定时器（用于用于激活3波入口）
     end
	 if timerid == 13 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     ---aiObj:Say("第3波入口开启啦！",2)
		 end
		 aiObj:ActiveSpawner(407,false) ---关闭秘境入口
         aiObj:ActiveSpawner(407,true) ---激活秘境入口
     end
	 if timerid == 14 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(2, 1),2) --"费恩：有了帝国的科技，我就能强化我的蛋蛋了！年轻人都给我打起精神！\n[F50000]紧急事件开始[FFFFFF][url=<4><><蚀日沙海(34,3,7.5)><3|0|34|3|7.5>][u][[00ffff]蚀日沙海(34,7.5)[-]][-][/u][/url]"
		 end
		 aiObj:ActiveSpawner(315,true) ---激活活动
         aiObj:ActiveSpawner(434,true) ---激活低分活动
		 aiObj:ActiveSpawner(316,true) ---激活超大号蛋蛋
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
