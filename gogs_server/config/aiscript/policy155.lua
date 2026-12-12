--[[
	创建人：田明东
	用途：魔法森林紧急事件总控怪
]]--

local checktime = 5 --- 时间检查时间间隔
local off = 0 --世界boss检测控制器
local off1 = 0 --- 开关
local off2 = 0 --- 开关
local off3 = 0 ---双数点判断开关
local off4 = 0 ---单数点判断开关
local off5 = 0
local off6 = 0 ---激活紧急事件BOSS
local off7 = 0 ---激活紧急事件小BOSS
local off8 = 0 ---采集成就
local off_fight = 0 --公会战开关
local off_fight2 = 0 --公会战关闭喊话
local off_feast= 0 --公会啊宴会开关
local off_feast =0 --宴会开启
local tm3 = 0 --单数点该参数为1，双数点该参数为2
local off9 = 0 ---2017元旦随机宝箱活动
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我是雪原总控怪！！",2)
aiObj:CreateTimer(11,checktime, 0, true, 0)	--- 创建9号定时器（用于定时检测）
---aiObj:SetGlobalData(1,0)
---aiObj:CreateTimer(12,60, 1, true, 0)	--- 创建12号定时器（用于改变全局变量）
aiObj:SetSceneData(101,0)
aiObj:SetSceneData(102,0)
---aiObj:SetSceneData(103,0)
aiObj:SetGlobalData(1003,0)-- 将检测boss雨林圣树状态用全局参数归0
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(155,1),2) ---"德鲁伊卫士：长老，那些怪物从四面八方涌入魔法森林了！！\n[F50000]紧急事件开始[FFFFFF][url=<4><><魔法森林(-20,28.6,-25)><8|0|-20|28.6|-25>][u][[00ffff]魔法森林(-20,-25)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(251,true) ---激活活动
		 aiObj:ActiveSpawner(433,true) ---激活高分活动
     end
	 if timerid == 2 then
		 ---aiObj:Say("定时器2到了，费尔斯说话！！",0)
		 aiObj:Say("$dialog924",0,0)
     end
	 if timerid == 3 then
		 ---aiObj:Say("定时器3到了，激活龙和蛙！！",0)
		 aiObj:Say("$dialog925",0,0)
         aiObj:ActiveSpawner(252,true) ---激活激活龙和蛙
     end
	 if timerid == 4 then
		 ---aiObj:Say("定时器4到了，激活花！！",0)
		 aiObj:Say("$dialog926",0,0)
         aiObj:ActiveSpawner(253,true) ---激活花
     end
	 if timerid == 5 then
		 ---aiObj:Say("定时器5到了，激活妖精！！",0)
		 aiObj:Say("$dialog927",0,0)
		 aiObj:ActiveSpawner(252,false) ---关闭龙和蛙
		 aiObj:ActiveSpawner(253,false) ---关闭花
         aiObj:ActiveSpawner(254,true) ---激活妖精
     end
	 if timerid == 6 then
		 ---aiObj:Say("定时器6到了，激活毒源！！",0)
		 aiObj:Say("$dialog928",0,0)
		 aiObj:ActiveSpawner(251,false) ---关闭活动
		 aiObj:ActiveSpawner(432,false) ---关闭低分活动
		 aiObj:ActiveSpawner(433,false) ---关闭高分活动
		 aiObj:ActiveSpawner(252,false) ---关闭龙和蛙
		 aiObj:ActiveSpawner(253,false) ---关闭花
		 aiObj:ActiveSpawner(254,false) ---关闭妖精
         aiObj:ActiveSpawner(255,true) ---激活毒源
     end
	 if timerid == 7 then
		 aiObj:Say("$dialog920",0,0)
     end
	 if timerid == 8 then
		 aiObj:Say("$dialog921",0,0)
     end
	 if timerid == 9 then
		 aiObj:Say("$dialog922",0,0)
     end
	 if timerid == 10 then
	       ---aiObj:Say("定时器10到了，关闭活动！！",0)
         aiObj:ActiveSpawner(251,false) ---关闭活动
		 aiObj:ActiveSpawner(432,false) ---关闭低分活动
		 aiObj:ActiveSpawner(433,false) ---关闭高分活动
		 aiObj:ActiveSpawner(252,false) ---关闭龙和蛙
		 aiObj:ActiveSpawner(253,false) ---关闭花
		 aiObj:ActiveSpawner(254,false) ---关闭妖精
		 ---aiObj:ActiveSpawner(255,false) ---关闭毒源
		 aiObj:ActiveSpawner(406,false) ---关闭秘境
		 aiObj:CreateTimer(12,1200, 1, true, 0)	--- 创建12号定时器（用于关闭毒源）
		 aiObj:Say("$dialog923",0,0)
		 off1 = 0
     end
	 if timerid == 11 then
		 ---aiObj:Say("定时器5到了，检测时间！！",0)
		 local ty = tonumber(os.date("%y"))---获取年份（00-99）
		 local tn = tonumber(os.date("%m")) ---获取月份（01-12）
		 local td = tonumber(os.date("%d"))---获取日子（01-31）
		 local tm = tonumber(os.date("%M"))---获取分钟
		 local th = tonumber(os.date("%H"))--获取小时
		 local tw = tonumber(os.date("%w"))--获取星期
		 ---aiObj:Say("时间是"..tm,2)
		 local Global = aiObj:GetGlobalData(1)
		 if off3 == 0 then
		     if th== 00 or th == 02 or th == 04 or th == 06 or th == 08 or th == 10 or th == 12 or th == 14 or th == 16 or th == 18 or th == 20 or th == 22 then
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
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 3 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
			 aiObj:SetSceneData(101,0) ---重置场景参数
			 ---aiObj:SetSceneData(103,2) ---用于开启高分任务
             aiObj:CreateTimer(1,1, 1, true, 0)	--- 创建1号定时器（用于激活高分活动）
			 aiObj:CreateTimer(2,5, 1, true, 0)	--- 创建2号定时器（用于费尔斯说话）
			 aiObj:CreateTimer(3,15, 1, true, 0)	--- 创建3号定时器（用于激活龙和蛙）
	         aiObj:CreateTimer(4,240, 1, true, 0)	--- 创建4号定时器（用于激活邪能花）
	         ---aiObj:CreateTimer(5,360, 1, true, 0)	--- 创建5号定时器（用于用于激活妖精）
			 ---aiObj:CreateTimer(6,600, 1, true, 0)	--- 创建6号定时器（用于用于激活毒源）
	         aiObj:CreateTimer(7,720, 1, true, 0)	--- 创建7号定时器（用于倒计时3分钟）
			 aiObj:CreateTimer(8,840, 1, true, 0)	--- 创建8号定时器（用于倒计时1分钟）
			 aiObj:CreateTimer(9,870, 1, true, 0)	--- 创建9号定时器（用于倒计时30秒）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 103 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
			 aiObj:SetSceneData(101,0) ---重置场景参数
			 ---aiObj:SetSceneData(103,1) ---用于开启低分任务
             aiObj:CreateTimer(17,1, 1, true, 0)	--- 创建1号定时器（用于激活低分活动）
			 aiObj:CreateTimer(2,5, 1, true, 0)	--- 创建2号定时器（用于费尔斯说话）
			 aiObj:CreateTimer(3,15, 1, true, 0)	--- 创建3号定时器（用于激活龙和蛙）
	         aiObj:CreateTimer(4,240, 1, true, 0)	--- 创建4号定时器（用于激活邪能花）
	         ---aiObj:CreateTimer(5,360, 1, true, 0)	--- 创建5号定时器（用于用于激活妖精）
			 ---aiObj:CreateTimer(6,600, 1, true, 0)	--- 创建6号定时器（用于用于激活毒源）
	         aiObj:CreateTimer(7,720, 1, true, 0)	--- 创建7号定时器（用于倒计时3分钟）
			 aiObj:CreateTimer(8,840, 1, true, 0)	--- 创建8号定时器（用于倒计时1分钟）
			 aiObj:CreateTimer(9,870, 1, true, 0)	--- 创建9号定时器（用于倒计时30秒）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 7 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
             aiObj:CreateTimer(14,1, 1, true, 0)	--- 创建14号定时器（用于激活秘境活动）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm >= 15 and tm < 60 and off2 == 0 then
		     ---aiObj:Say("紧急事件关闭啦！！",2)
	         aiObj:CreateTimer(10,1, 1, true, 0)	--- 创建10号定时器（用于关闭活动）
			 ---aiObj:SetSceneData(103,0)
			 off2 = 1
         end
		 if tm3 == 1 and off5 == 0 then
		     ---aiObj:Say("紧急事件关闭啦！！",2)
	         aiObj:CreateTimer(10,1, 1, true, 0)	--- 创建10号定时器（用于关闭活动）
			 ---aiObj:SetSceneData(103,0)
			 off5 = 1
         end
		 ---小怪杀完，紧急事件小BOSS出现
		 if aiObj:GetSceneData(101) >= 1000 and Global == 3 and off7 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(5,1, 1, true, 0)	--- 创建5号定时器（用于用于激活妖精）
			 off7 = 1
		 end
		 if aiObj:GetSceneData(101) >= 475 and Global == 103 and off7 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(5,1, 1, true, 0)	--- 创建5号定时器（用于用于激活妖精）
			 off7 = 1
		 end
		 ---任务完成，紧急事件BOSS出现
		 if aiObj:GetSceneData(101) >= 1050 and Global == 3 and off6 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(6,1, 1, true, 0)	--- 创建6号定时器（用于用于激活毒源）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off6 = 1
		 end
		 if aiObj:GetSceneData(101) >= 525 and Global == 103 and off6 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(6,1, 1, true, 0)	--- 创建6号定时器（用于用于激活毒源）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off6 = 1
		 end
		 ---绿龙被杀，大雨和采集花出现
		 if aiObj:GetSceneData(102) >= math.random(300,500) and off8 == 0 then
			 aiObj:ActiveSpawner(326,true)--激活大雨和采集花
			 aiObj:CreateTimer(13,60, 1, true, 0)	--- 创建13号定时器（用于关闭大雨和采集花）
			 off8 = 1
		 end

		if tw ==6  then
			local level = aiObj:GetLevelTop(100)
			if th == 20 and tm >=5 and tm <45 and off_fight ==0 and level<75 then
				off_fight =1
				aiObj:Say(aiObj:GetString(155,2),1) ---"领土争夺战的序幕已经拉开，拿起你的刀剑，为了公会的荣耀而战吧！"
				local Sid = aiObj:ServerID() --获取线
				if Sid == 3 then
					aiObj:ActiveSpawner(258,true)--激活公会战区域
				end
			end
			if off_fight2 == 0 and th == 20 and tm==40 then --公会战提醒
				aiObj:Say(aiObj:GetString(155,3),1) ---"领土争夺战还有5分钟结束，为了胜利冲啊！"
				off_fight2 =1
			end
			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				off_fight2 =0
				local Sid = aiObj:ServerID() --获取线
				if Sid == 3 then
					aiObj:ActiveSpawner(258,false)--激活公会战区域
				end
			end
		end
		--公会宴会开启关闭
				if tw == 6 or tw == 0 then
		if th == 19 and tm> 29 and off_feast == 0 then
			aiObj:ActiveSpawner(283,true)--激活公会宴会
			off_feast = 1
		end
	end
		if th >19 and off_feast >0  then
			aiObj:ActiveSpawner(283,false) --关闭公会宴会
			aiObj:ActiveSpawner(276,false) --关闭公会宴会
			aiObj:ActiveSpawner(277,false) --关闭公会宴会
			aiObj:ActiveSpawner(278,false) --关闭公会宴会
			aiObj:ActiveSpawner(279,false) --关闭公会宴会
			off_feast = 0
		end
		if  th ==12 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=30   then -- 如果玩家等级大于等于30则开启控制器 4
				aiObj:ActiveSpawner(4,true) -- 开启20-40级boss控制器 4 雨林圣树
				off =1
			end
		end
		if  th ==19 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日20:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=30   then -- 如果玩家等级大于等于30则开启控制器 5
				aiObj:ActiveSpawner(5,true) -- 开启20-40级boss控制器 5 雨林圣树
				off =1
			end
		end
		if  th ==22 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日22:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=30   then -- 如果玩家等级大于等于30则开启控制器 6
				aiObj:ActiveSpawner(6,true) -- 开启20-40级boss控制器 6 雨林圣树
				off =1
			end
		end
		if  tm >= 25 and off == 1 then --当时间为12 20 22点20分之后off =1 重新开始检测时间
			off = 0
		end
		if  tm >=58  and tm <=60   then --在58分后的四分钟检测全局参数1003并归0，用于保证boss的追踪任务可以正常接取
			if aiObj:GetGlobalData(1003) == 1 then
				aiObj:SetGlobalData(1003,0) -- 将检测boss状态用全局参数归0
			end
		end
		--------2017年元旦随机宝箱活动
		local ServerID = aiObj:ServerID()
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 12 and tm >= 30 and tm < 60 and off9 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(716,true)--激活森林元旦宝箱
			off9 = 1
		end
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 15 and tm >= 30 and tm < 60 and off9 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(716,true)--激活森林元旦宝箱
			off9 = 1
		end
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 18 and tm >= 30 and tm < 60 and off9 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(716,true)--激活森林元旦宝箱
			off9 = 1
		end
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 21 and tm >= 30 and tm < 60 and off9 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(716,true)--激活森林元旦宝箱
			off9 = 1
		end
		if tm < 30 and off9 == 1 then
			aiObj:ActiveSpawner(716,false)--关闭森林宝箱
			off9 = 0
		end
		if ty == 17 and tn >= 1 and td > 3 then
			aiObj:ActiveSpawner(716,false)---关闭森林元旦宝箱
		end
	 end
	 if timerid == 12 then
	       ---aiObj:Say("定时器12到了，关闭BOSS！！",0)
		 aiObj:ActiveSpawner(255,false) ---关闭毒源
     end
	 if timerid == 13 then
	       ---aiObj:Say("定时器13到了，关闭大雨和采集花！！",0)
		 aiObj:ActiveSpawner(326,false) ---关闭大雨和采集花
		 off8 = 0
		 aiObj:SetSceneData(102,0)
     end
	 if timerid == 14 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(155,4),2) ---"露娜：魔法森林出现了大量秘境传送门！冒险者们快组队进入秘境内部，消灭秘境之王！\n[F50000]紧急事件开始[FFFFFF][url=<4><><魔法森林(-24.5,25.6,-30)><8|0|-24.5|25.6|-30>][u][[00ffff]魔法森林(-24.5,-30)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(406,true) ---激活秘境入口
		 aiObj:CreateTimer(15,300, 1, true, 0)	--- 创建8号定时器（用于用于激活2波入口）
     end
	 if timerid == 15 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     ---aiObj:Say("第2波入口开启啦！",2)
		 end
		 aiObj:ActiveSpawner(406,false) ---关闭秘境入口
         aiObj:ActiveSpawner(406,true) ---激活秘境入口
		 aiObj:CreateTimer(16,300, 1, true, 0)	--- 创建9号定时器（用于用于激活3波入口）
     end
	 if timerid == 16 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     ---aiObj:Say("第3波入口开启啦！",2)
		 end
		 aiObj:ActiveSpawner(406,false) ---关闭秘境入口
         aiObj:ActiveSpawner(406,true) ---激活秘境入口
     end
	 if timerid == 17 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(155,1),2) ---"德鲁伊卫士：长老，那些怪物从四面八方涌入魔法森林了！！\n[F50000]紧急事件开始[FFFFFF][url=<4><><魔法森林(-20,28.6,-25)><8|0|-20|28.6|-25>][u][[00ffff]魔法森林(-20,-25)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(251,true) ---激活活动
		 aiObj:ActiveSpawner(432,true) ---激活低分活动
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
