--[[
	创建人：田明东
	用途：冰原紧急事件总控怪
]]--

local checktime = 5 --- 时间检查时间间隔
local off = 0 -- 世界boss检测开关
local off1 = 0 --- 开关
local off2 = 0 --- 开关
local off3 = 0 ---双数点判断开关
local off4 = 0 ---单数点判断开关
local off5 = 0
local off6 = 0 ---激活紧急事件BOSS
local off7 = 0 ---激活紧急事件小BOSS
local off8 = 0 --- 2016年五一节杀怪集字活动
local off9 = 0 --- 2016年五一节杀怪集字活动
local off10 = 0 --- 2016年五一节杀怪集字活动
local off11 = 0 --- 2016年五一节杀怪集字活动
local off12 = 0 --- 2016年五一节杀怪集字活动
local off13 = 0 --- 黑龙开关
local off_fight = 0 --公会战开关
local off_fight2 = 0 --公会战关闭喊话
local off_feast =0 --宴会开启
local tm3 = 0 --单数点该参数为1，双数点该参数为2
local off14 = 0 --- 2016年七月动物活动11
local off15 = 0 --- 2016年七月动物活动12
local off16 = 0 --- 2016年七月动物活动13
local off17 = 0 --- 2016年七月动物活动14
local off18 = 0 --- 2016年七月动物活动15
local x = 0---七月动物活动日期
local off19 = 0 --- 2016年七月动物活动11
local off20 = 0 --- 2016年七月动物活动12
local off21 = 0 --- 2016年七月动物活动13
local off22 = 0 --- 2016年七月动物活动14
local off23 = 0 --- 2016年七月动物活动15
local off24 = 0 --- 2016年七月动物活动关闭
local off25 = 0
local off26 = 0 --- 2016年五一节杀怪集字活动
local off27 = 0 --- 2016年五一节杀怪集字活动
local off28 = 0 --- 2017年元旦随机宝箱活动
local off29 = 0 --- 2017年春节活动
local off30 = 0 --- 2017年春节活动
local off31 = 0 --- 2017年春节活动
local off32 = 0 --- 2017年打年兽
local off33 = 0 ---2017年打年兽
local off34 = 0---2017年打年兽
local off35 = 0---2017年打年兽
local off36 = 0---2017年打年兽
local off37 = 0 ---2017拜年活动
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我是雪原总控怪！！",2)
aiObj:CreateTimer(9,checktime, 0, true, 0)	--- 创建9号定时器（用于定时检测）
aiObj:SetSceneData(101,0) ---重置场景参数
---aiObj:SetSceneData(103,0) ---重置场景参数
aiObj:SetGlobalData(1002,0)-- 将检测boss异鬼骑士状态用全局参数归0
aiObj:SetGlobalData(1010,0)-- 将检测魔兽boss奥妮状态用全局参数归0
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(154, 1),2) --"帝国卫兵：皎月冰原的阵地快要失陷了！求救！求救！\n[F50000]紧急事件开始[FFFFFF][url=<4><><皎月冰原(180,3,-91)><10|0|180|3|-91>][u][[00ffff]皎月冰原(180,-91)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(246,true) ---激活活动
		 aiObj:ActiveSpawner(431,true) ---激活高分活动
		 aiObj:ActiveSpawner(314,true) ---激活怒狼
     end
	 if timerid == 2 then
		 ---aiObj:Say("定时器2到了，激活蛮族斗士！！",0)
		 aiObj:Say("$dialog917",0,0)
         aiObj:ActiveSpawner(247,true) ---激活蛮族斗士
     end
	 if timerid == 3 then
		 ---aiObj:Say("定时器3到了，激活行尸！！",0)
		 aiObj:Say("$dialog918",0,0)
         aiObj:ActiveSpawner(248,true) ---激活行尸
		 aiObj:ActiveSpawner(314,false) ---关闭怒狼
		 aiObj:ActiveSpawner(247,false) ---关闭蛮族斗士
     end
	 if timerid == 4 then
		 ---aiObj:Say("定时器4到了，激活猛犸巨象！！",0)
		 aiObj:Say("$dialog919",0,0)
         aiObj:ActiveSpawner(246,false) ---关闭活动
		 aiObj:ActiveSpawner(430,false) ---关闭低分活动
		 aiObj:ActiveSpawner(431,false) ---关闭高分活动
		 aiObj:ActiveSpawner(314,false) ---关闭怒狼
		 aiObj:ActiveSpawner(247,false) ---关闭蛮族斗士
		 aiObj:ActiveSpawner(248,false) ---关闭行尸
         aiObj:ActiveSpawner(249,true) ---激活猛犸巨象
     end
	 if timerid == 5 then
		 aiObj:Say("$dialog920",0,0)
     end
	 if timerid == 6 then
		 aiObj:Say("$dialog921",0,0)
     end
	 if timerid == 7 then
		 aiObj:Say("$dialog922",0,0)
     end
	 if timerid == 8 then
	       ---aiObj:Say("定时器3到了，关闭活动！！",0)
		 aiObj:SetSceneData(101,0) ---重置场景参数
         aiObj:ActiveSpawner(246,false) ---关闭活动
		 aiObj:ActiveSpawner(430,false) ---关闭低分活动
		 aiObj:ActiveSpawner(431,false) ---关闭高分活动
		 aiObj:ActiveSpawner(314,false) ---关闭怒狼
		 aiObj:ActiveSpawner(247,false) ---关闭蛮族斗士
		 aiObj:ActiveSpawner(248,false) ---关闭行尸
		 aiObj:ActiveSpawner(405,false) ---关闭秘境
		 aiObj:CreateTimer(10,1200, 1, true, 0)	--- 创建10号定时器（用于关闭猛犸巨象）
		 ---aiObj:ActiveSpawner(249,false) ---关闭猛犸巨象
		 aiObj:Say("$dialog923",0,0)
		 off1 = 0
     end
	 if timerid == 9 then
		 ---aiObj:Say("定时器5到了，检测时间！！",0)
		 local ty = tonumber(os.date("%y"))---获取年份（00-99）
		 local tn = tonumber(os.date("%m")) ---获取月份（01-12）
		 local td = tonumber(os.date("%d"))---获取日子（01-31）
		 local tm = tonumber(os.date("%M"))
		 local th = tonumber(os.date("%H"))--获取小时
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
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 2 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
			 aiObj:SetSceneData(101,0) ---重置场景参数
			 ---aiObj:SetSceneData(103,2) ---用于开启高分任务
             aiObj:CreateTimer(1,1, 1, true, 0)	--- 创建1号定时器（用于激活高分活动）
	         aiObj:CreateTimer(2,120, 1, true, 0)	--- 创建2号定时器（用于激活蛮族斗士）
	         ---aiObj:CreateTimer(3,240, 1, true, 0)	--- 创建3号定时器（用于用于激活行尸）
			 ---aiObj:CreateTimer(4,600, 1, true, 0)	--- 创建4号定时器（用于用于激活猛犸巨象）
	         aiObj:CreateTimer(5,720, 1, true, 0)	--- 创建5号定时器（用于倒计时3分钟）
			 aiObj:CreateTimer(6,840, 1, true, 0)	--- 创建6号定时器（用于倒计时1分钟）
			 aiObj:CreateTimer(7,870, 1, true, 0)	--- 创建7号定时器（用于倒计时30秒）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 102 and off1 == 0 then
		     ---aiObj:Say("紧急事件开始啦！！",2)
			 aiObj:SetSceneData(101,0) ---重置场景参数
			 ---aiObj:SetSceneData(103,1) ---用于开启低分任务
             aiObj:CreateTimer(14,1, 1, true, 0)	--- 创建14号定时器（用于激活低分活动）
	         aiObj:CreateTimer(2,120, 1, true, 0)	--- 创建2号定时器（用于激活蛮族斗士）
	         ---aiObj:CreateTimer(3,240, 1, true, 0)	--- 创建3号定时器（用于用于激活行尸）
			 ---aiObj:CreateTimer(4,600, 1, true, 0)	--- 创建4号定时器（用于用于激活猛犸巨象）
	         aiObj:CreateTimer(5,720, 1, true, 0)	--- 创建5号定时器（用于倒计时3分钟）
			 aiObj:CreateTimer(6,840, 1, true, 0)	--- 创建6号定时器（用于倒计时1分钟）
			 aiObj:CreateTimer(7,870, 1, true, 0)	--- 创建7号定时器（用于倒计时30秒）
			 off1 = 1
			 off2 = 0
			 off5 = 0
			 off6 = 0
			 off7 = 0
         end
		 if tm3 == 2 and tm >= 00 and tm < 15 and Global == 6 and off1 == 0 then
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
	         aiObj:CreateTimer(8,1, 1, true, 0)	--- 创建8号定时器（用于关闭活动）
			 ---aiObj:SetSceneData(103,0)
			 off2 = 1
         end
		 if tm3 == 1 and off5 == 0 then
		     ---aiObj:Say("紧急事件关闭啦！！",2)
	         aiObj:CreateTimer(8,1, 1, true, 0)	--- 创建8号定时器（用于关闭活动）
			 ---aiObj:SetSceneData(103,0)
			 off5 = 1
         end
		 ---小怪杀完，紧急事件小BOSS出现
		 if aiObj:GetSceneData(101) >= 1000 and Global == 2 and off7 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(3,1, 1, true, 0)	--- 创建3号定时器（用于用于激活行尸）
			 off7 = 1
		 end
		 if aiObj:GetSceneData(101) >= 475 and Global == 102 and off7 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(3,1, 1, true, 0)	--- 创建3号定时器（用于用于激活行尸）
			 off7 = 1
		 end
		 ---任务完成，紧急事件BOSS出现
		 if aiObj:GetSceneData(101) >= 1050 and Global == 2 and off6 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(4,1, 1, true, 0)	--- 创建4号定时器（用于用于激活猛犸巨象）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off6 = 1
		 end
		 if aiObj:GetSceneData(101) >= 525 and Global == 102 and off6 == 0 then   ---与怪物交战后BOSS喊话
			 aiObj:CreateTimer(4,1, 1, true, 0)	--- 创建4号定时器（用于用于激活猛犸巨象）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off6 = 1
		 end
		if tw ==6  then
			local level = aiObj:GetLevelTop(100)
			if th == 20 and tm >=5 and tm <45 and off_fight ==0 and level< 65 then
				off_fight =1
				aiObj:Say(aiObj:GetString(154, 2),1) --"领土争夺战的序幕已经拉开，拿起你的刀剑，为了公会的荣耀而战吧！"
				local Sid = aiObj:ServerID() --获取线
				if Sid == 2 then
					aiObj:ActiveSpawner(257,true)--激活公会战区域
				end
			end
			if off_fight2 == 0 and th == 20 and tm==40 then --公会战提醒
				aiObj:Say(aiObj:GetString(154, 3),1) --"领土争夺战还有5分钟结束，为了胜利冲啊！"
				off_fight2 =1
			end
			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				off_fight2 =0
				local Sid = aiObj:ServerID() --获取线
				if Sid == 2 then
					aiObj:ActiveSpawner(257,false)--激活公会战区域
				end
			end
		end
		--公会宴会开启关闭
				if tw == 6 or tw == 0 then
		if th == 19 and tm> 29 and off_feast == 0 then
			aiObj:ActiveSpawner(282,true)--激活公会宴会
			off_feast = 1
		end
	end
		if th >19 and off_feast >0  then
			aiObj:ActiveSpawner(282,false) --关闭公会宴会
			aiObj:ActiveSpawner(272,false) --关闭公会宴会
			aiObj:ActiveSpawner(273,false) --关闭公会宴会
			aiObj:ActiveSpawner(274,false) --关闭公会宴会
			aiObj:ActiveSpawner(275,false) --关闭公会宴会
			off_feast = 0
		end
--------------------------------------------6月魔兽野外BOSS奥妮活动------------------------------------------------------------------------------------
		if ty == 20 and tn == 3 and td >=17 and td <= 31 then
			if  th ==12 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
					if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
						aiObj:ActiveSpawner(568,true) -- 开启黑龙
					off13 = 1
					end
			end
		end
		if ty == 20 and tn == 3 and td >=17 and td <= 31 then
			if    th ==19 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
				if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
					aiObj:ActiveSpawner(569,true) -- 开启黑龙
					off13 = 1
				end
		    end
		end
		if ty == 20 and tn == 3 and td >=17 and td <= 31 then
			if  th ==22 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
				if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
					aiObj:ActiveSpawner(570,true) -- 开启黑龙
					off13 = 1
				end
			end
		end

		if ty == 20 and tn == 4 and td >=1 and td <= 30 then
			if  th ==12 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
					if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
						aiObj:ActiveSpawner(568,true) -- 开启黑龙
					off13 = 1
					end
			end
		end
		if ty == 20 and tn == 4 and td >=1 and td <= 30 then
			if    th ==19 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
				if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
					aiObj:ActiveSpawner(569,true) -- 开启黑龙
					off13 = 1
				end
		    end
		end
		if ty == 20 and tn == 4 and td >=1 and td <= 30 then
			if  th ==22 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
				if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
					aiObj:ActiveSpawner(570,true) -- 开启黑龙
					off13 = 1
				end
			end
		end

		if ty == 20 and tn == 5 and td >=1 and td <= 18 then
			if  th ==12 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
					if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
						aiObj:ActiveSpawner(568,true) -- 开启黑龙
					off13 = 1
					end
			end
		end
		if ty == 20 and tn == 5 and td >=1 and td <= 18 then
			if    th ==19 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
				if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
					aiObj:ActiveSpawner(569,true) -- 开启黑龙
					off13 = 1
				end
		    end
		end
		if ty == 20 and tn == 5 and td >=1 and td <= 18 then
			if  th ==22 and tm >= 20 and tm < 25	 and off13 == 0 then
					local level = aiObj:GetLevelTop(10)
				if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
					aiObj:ActiveSpawner(570,true) -- 开启黑龙
					off13 = 1
				end
			end
		end
	--------------------------------------------------------------------------------------------------------------------------------------------
		if  th ==12 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=20  then -- 如果玩家等级大于等于20则开启控制器1
			aiObj:ActiveSpawner(1,true) -- 开启boss控制器 1 异鬼骑士
			off =1
			end
		end
		if  th ==19 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=20  then -- 如果玩家等级大于等于20则开启控制器2
			aiObj:ActiveSpawner(2,true) -- 开启boss控制器 1 异鬼骑士
			off =1
			end
		end
		if  th ==22 and tm >= 10 and tm < 25	 and off == 0 then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(10)
			if level >=20  then -- 如果玩家等级大于等于20则开启控制器3
			aiObj:ActiveSpawner(3,true) -- 开启boss控制器 1 异鬼骑士
			off =1
			end
		end
		if  tm >= 25 and off == 1 then -- 时间为12 20 22 点20分后off=0 重新开启检测时间
		    off13 = 0
			off = 0
		end
		if  tm >=58  and tm <=60  then --在58分后的四分钟检测全局参数1002并归0，用于保证boss的追踪任务可以正常接取
			if aiObj:GetGlobalData(1002) == 1 then
				aiObj:SetGlobalData(1002,0) -- 将检测boss状态用全局参数归0
			end
			if aiObj:GetGlobalData(1010) == 1 then
			   aiObj:SetGlobalData(1010,0) -- 将检测boss状态用全局参数归0
			end
		end
		---2016年五一节刷怪集字活动
         if ty == 16 and tn == 9 and td == 29 and th >= 05 and off8 == 0 then
			aiObj:ActiveSpawner(510,true)--激活小树
			off8 = 1
		end
		if ty == 16 and tn == 9 and td >= 29 and off9 == 0 then
			aiObj:ActiveSpawner(510,true)--激活小树
			off9= 1
		end
		if ty == 16 and tn == 10 and td <= 4 and off10 == 0 then
			aiObj:ActiveSpawner(510,true)--激活小树
			off10 = 1
		end
		if ty == 16 and tn == 10 and td == 4 and th < 5 and off11 == 0 then
			aiObj:ActiveSpawner(510,true)--激活小树
			off11 = 1
		end
		if ty == 16 and tn == 10 and td == 4 and th >= 5 and off12 == 0 then
			aiObj:ActiveSpawner(510,false)--关闭小树
			off12 = 1
		end
		if ty == 16 and tn == 10 and td >= 5 and off26 == 0 then
			aiObj:ActiveSpawner(510,false)--关闭小树
			off26 = 1
		end
		if ty > 16 or tn > 10 and off27 == 0 then
			aiObj:ActiveSpawner(510,false)--关闭小树
			off27 = 1
		end
		---动物节日开启矿物控制器
		if ty == 16 and tn == 7 and td >= 31 and th >= 05 and off14 == 0  then
			aiObj:ActiveSpawner(589,true)--激活第11只
			off14 = 1
		end
		if ty == 16 and tn == 8 and td >= 1 and off19 == 0  then
			aiObj:ActiveSpawner(589,true)--激活第11只
			off19 = 1
		end
		if ty == 16 and tn == 8 and td == x+1 and th >= 05 and off15 == 0 then
			aiObj:ActiveSpawner(590,true)--激活第12只
			off15 = 1
		end
		if ty == 16 and tn == 8 and td >= x+1 and off20 == 0  then
			aiObj:ActiveSpawner(590,true)--激活第12只
			off20 = 1
		end
		if ty == 16 and tn == 8 and td == x+2 and th >= 05 and off16 == 0  then
			aiObj:ActiveSpawner(591,true)--激活第13只
			off16 = 1
		end
		if ty == 16 and tn == 8 and td >= x+2 and td < 32 and off21 == 0  then
			aiObj:ActiveSpawner(591,true)--激活第13只
			off21 = 1
		end
		if ty == 16 and tn == 8 and td == x+3 and th >= 05 and off17 == 0 then
			aiObj:ActiveSpawner(592,true)--激活第14只
			off17 = 1
		end
		if ty == 16 and tn == 8 and td >= x+3 and td < 32 and off22 == 0  then
			aiObj:ActiveSpawner(592,true)--激活第14只
			off22 = 1
		end
		if ty == 16 and tn == 8 and td == x+4 and th >= 05  and off18 == 0 then
			aiObj:ActiveSpawner(593,true)--激活第15只
			off18 = 1
		end
		if ty == 16 and tn == 8 and td >= x+4 and td < 32 and off23 == 0  then
			aiObj:ActiveSpawner(593,true)--激活第15只
			off23 = 1
		end
 	    if ty == 16 and tn == 9 and td == 1 and th < 05 and off25 == 0 then
			aiObj:ActiveSpawner(589,true)--1
			aiObj:ActiveSpawner(590,true)--2
			aiObj:ActiveSpawner(591,true)--3
			aiObj:ActiveSpawner(592,true)--4
			aiObj:ActiveSpawner(593,true)--5
			off25 = 1
		end
        if ty >= 16 and tn >= 9 and td >= 1 and  th >= 05 and off24 == 0 then
			aiObj:ActiveSpawner(589,false)--关闭1
			aiObj:ActiveSpawner(590,false)--关闭2
			aiObj:ActiveSpawner(591,false)--关闭3
			aiObj:ActiveSpawner(592,false)--关闭4
			aiObj:ActiveSpawner(593,false)--关闭5
			off24 = 1
		end
        --------2017年元旦随机宝箱活动
		  local ServerID = aiObj:ServerID()
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 12 and tm >= 30 and tm < 60 and off28 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(714,true)--激活皎月冰原元旦宝箱
			off28 = 1
		end
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 15 and tm >= 30 and tm < 60 and off28 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(714,true)--激活皎月冰原元旦宝箱
			off28 = 1
		end
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 18 and tm >= 30 and tm < 60 and off28 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(714,true)--激活皎月冰原元旦宝箱
			off28 = 1
		end
		if ty == 17 and tn == 1 and td >= 1 and td <= 3 and th == 21 and tm >= 30 and tm < 60 and off28 == 0 and ServerID==1 then
			aiObj:ActiveSpawner(714,true)--激活皎月冰原元旦宝箱
			off28 = 1
		end
		if tm < 30 and off28 == 1 then
			aiObj:ActiveSpawner(714,false)--关闭皎月冰原元旦宝箱
			off28 = 0
		end
		if ty == 17 and tn >= 1 and td > 3 then
			aiObj:ActiveSpawner(714,false)--激活皎月冰原元旦宝箱
		end
		----------2017春节拜年活动npc出现及消失
		if ty >= 17 and tn == 1 and td >= 19 and off29 == 0  then
			aiObj:ActiveSpawner(719,true)--激活春节大使
			off29 = 1
		end
		if ty >= 17 and tn == 2 and td < 11 and off30 == 0  then
			aiObj:ActiveSpawner(719,true)--激活春节大使
			off30 = 1
		end
		if ty >= 17 and tn == 2 and td == 11 and th < 05 and off31 == 0  then
			aiObj:ActiveSpawner(719,true)--激活春节大使
			off31 = 1
		end
		if ty >= 17 and tn == 2 and td == 11 and th >= 05 and off37 == 0  then
			aiObj:ActiveSpawner(719,false)--关闭春节大使
			off37 = 1
		end
		------------------2017年打年兽活动-------------------------
		if ty >= 17 and tn == 1 and td >= 19 and th>= 19 and th<= 24 and ServerID==1 and off32 == 0  then
			aiObj:ActiveSpawner(720,true)--激活boss
			off32 = 1
            off33 = 0
		end
		if ty >= 17 and tn == 1 and td >= 19 and th > 0 and th < 19 and off33 == 0  then
			aiObj:ActiveSpawner(720,false)---关闭boss
			off33 = 1
            off32 = 0
		end
		if ty >= 17 and tn == 2 and td < 11 and th>= 19 and th<= 24 and ServerID==1 and off34 == 0  then
			aiObj:ActiveSpawner(720,true)--激活boss
			off34 = 1
            off36 = 0
		end
		if ty >= 17 and tn == 2 and td < 11 and th> 0 and th< 19 and off36 == 0  then
			aiObj:ActiveSpawner(720,false)--关闭boss
			off36 = 1
            off34 = 0
		end
		if ty >= 17 and tn >= 2 and td >= 11 and th >= 0 and off35 == 0  then
			aiObj:ActiveSpawner(720,false)---关闭boss
			off35 = 1
		end
	 end
	 if timerid == 10 then
	       ---aiObj:Say("定时器10到了，关闭BOSS！！",0)
		 aiObj:ActiveSpawner(249,false) ---关闭猛犸巨象
     end
	 if timerid == 11 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(154, 4),2) --"露娜：皎月冰原出现了大量秘境传送门！冒险者们快组队进入秘境内部，消灭秘境之王！\n[F50000]紧急事件开始[FFFFFF][url=<4><><皎月冰原(-38,-2,-59)><10|0|-38|-2|-59>][u][[00ffff]皎月冰原(-38,-59)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(405,true) ---激活秘境入口
		 aiObj:CreateTimer(12,300, 1, true, 0)	--- 创建8号定时器（用于用于激活2波入口）
     end
	 if timerid == 12 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     ---aiObj:Say("第2波入口开启啦！",2)
		 end
		 aiObj:ActiveSpawner(405,false) ---关闭秘境入口
         aiObj:ActiveSpawner(405,true) ---激活秘境入口
		 aiObj:CreateTimer(13,300, 1, true, 0)	--- 创建9号定时器（用于用于激活3波入口）
     end
	 if timerid == 13 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     ---aiObj:Say("第3波入口开启啦！",2)
		 end
		 aiObj:ActiveSpawner(405,false) ---关闭秘境入口
         aiObj:ActiveSpawner(405,true) ---激活秘境入口
     end
	 if timerid == 14 then
	     local say = aiObj:ServerID()
	     if say == 3 then
		     aiObj:Say(aiObj:GetString(154, 1),2) --"帝国卫兵：皎月冰原的阵地快要失陷了！求救！求救！\n[F50000]紧急事件开始[FFFFFF][url=<4><><皎月冰原(180,3,-91)><10|0|180|3|-91>][u][[00ffff]皎月冰原(180,-91)[-]][-][/u][/url]"
		 end
         aiObj:ActiveSpawner(246,true) ---激活活动
		 aiObj:ActiveSpawner(430,true) ---激活低分活动
		 aiObj:ActiveSpawner(314,true) ---激活怒狼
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
