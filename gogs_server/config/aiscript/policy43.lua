--[[
	创建人：江厚博
	用途：红叶山谷/阵营战
]]--
--[[
tiemid 1-19已用
]]--

local Battle_Prepare_Off = false  		--阵营战是否开始传送
local Battle_Deadline = false			--是否开始倒计时30秒
--local Battle_TimeOver = false			--计时战斗40分钟
local Battle_Off = false			--是否正式开始阵营战
local Battle_TimeOver = false
--local Red_Win = false			--红方是否胜利
--local Blue_Win = false			--蓝方是否胜利
--local XiGe_Hp90 = false		--西格血量低于90%
--local HaKan_Hp90 = false		--哈坎血量低于90%
--local XiGe_Hp50 = false		--西格血量低于50%
--local HaKan_Hp50 = false		--哈坎血量低于50%
--local XiGe_Hp10 = false		--西格血量低于10%
--local HaKan_Hp10 = false		--哈坎血量低于10%
local Red_Boss = false			--红方BOSS
local Blue_Boss = false			--蓝方BOSS
local Red_Emergency = true						--红方可激活紧急事件
local Blue_Emergency = true						--蓝方可激活紧急事件
local God_Emergency = false						--天神事件开启
local Collect_Emergency = false					--采集事件开启
local Star_Emergency = false						--间谍事件开启
local God_Emergency_Off1 = false						--天神事件关闭1
local Collect_Emergency_Off1 = false					--采集事件关闭1
local Star_Emergency_Off1 = false						--间谍事件关闭1
local God_Emergency_Off2 = false						--天神事件关闭2
local Collect_Emergency_Off2 = false					--采集事件关闭2
local Star_Emergency_Off2 = false						--间谍事件关闭2
local God_Emergency_Off3 = false						--天神事件关闭3
local Collect_Emergency_Off3 = false					--采集事件关闭3
local Star_Emergency_Off3 = false						--间谍事件关闭3
local God_Emergency_Redtalk = false
local God_Emergency_Bluetalk = false
local Data_1009_Red	= false
local Data_1009_Blue	= false
local Data_1010_Red	= false
local Data_1010_Blue	= false
local Data_1011_Red	= false
local Data_1011_Blue	= false
local Data_1012_Red	= false
local Data_1012_Blue	= false
local Data_1013_Red	= false
local Data_1013_Blue	= false
local Data_1014_Red	= false
local Data_1014_Blue	= false
local Data_1015_Red	= false
local Data_1015_Blue	= false
local RedTower_Data = 0
local BlueTower_Data = 0
local off1 = 0
local off2 = 0
local off3 = 0
local monster_level = 0
local Skill_Level = 0									--BUFF技能等级
local Skill_Level_off = false							--判断技能等级开关
--local Player_Level = 10

function Main (aiObj) --战斗外

     local tid = aiObj:GetSelfTID()
	 if tid == 8994 then 				---主控怪
		aiObj:SetGlobalData(2,0)				--判断红方天神指引任务是否失败
		aiObj:SetGlobalData(3,0)				--判断蓝方天神指引任务是否失败
		aiObj:SetSceneData(1005,0)			--判断血魔BOSS死亡
		aiObj:SetSceneData(1006,0)			--判断树精BOSS死亡
		aiObj:SetSceneData(1007,0)			--召唤血魔采矿数
		aiObj:SetSceneData(1008,0)			--召唤树精采矿数
		aiObj:SetSceneData(1009,0)			--中部据点
		aiObj:SetSceneData(1010,0)			--北部据点
		aiObj:SetSceneData(1011,0)			--南部据点
		aiObj:SetSceneData(1012,0)			--西部车间
		aiObj:SetSceneData(1013,0)			--东部车间
		aiObj:SetSceneData(1014,0)			--北部车间
		aiObj:SetSceneData(1015,0)			--南部车间
		aiObj:SetSceneData(1016,0)			--红方哨塔被摧毁
		aiObj:SetSceneData(1017,0)			--蓝方哨塔被摧毁
		aiObj:SetSceneData(1100,1)			--判断阵营战结束
		--aiObj:SetSceneData(1200,0)			--测试用！！！！！！！！！！！！！！！
		aiObj:SetSceneData(1201,0)			--天神事件红方矿
		aiObj:SetSceneData(1202,0)			--天神事件蓝方矿
		aiObj:SetSceneData(1203,0)			--陨石事件陨石矿
		aiObj:SetSceneData(1300,1)			--用于判断技能等级
		---aiObj:SetGlobalData(2,0)				--紧急事件红方全局变量
		---aiObj:SetGlobalData(3,0)				--紧急事件蓝方全局变量
		---aiObj:ActiveSpawner(641,true)		--50级野怪激活
			aiObj:ActiveSpawner(604,false)			--关闭准备区域
			aiObj:ActiveSpawner(603,false)			--关闭阵营战区域
			aiObj:ActiveSpawner(599,false)			--关闭所有怪和矿
			aiObj:ActiveSpawner(646,false)			--关闭红方BOSS
			aiObj:ActiveSpawner(647,false)			--关闭蓝方BOSS
			aiObj:ActiveSpawner(648,false)			--关闭红方矿
			aiObj:ActiveSpawner(649,false)			--关闭蓝方矿
			aiObj:ActiveSpawner(606,false)			--据点、车间关闭
			aiObj:ActiveSpawner(607,false)			--
			aiObj:ActiveSpawner(608,false)			--
			aiObj:ActiveSpawner(609,false)			--
			aiObj:ActiveSpawner(610,false)			--
			aiObj:ActiveSpawner(611,false)			--
			aiObj:ActiveSpawner(612,false)			--
			aiObj:ActiveSpawner(613,false)			--
			aiObj:ActiveSpawner(614,false)			--
			aiObj:ActiveSpawner(615,false)			--
			aiObj:ActiveSpawner(616,false)			--
			aiObj:ActiveSpawner(617,false)			--
			aiObj:ActiveSpawner(618,false)			--
			aiObj:ActiveSpawner(619,false)			--
			aiObj:ActiveSpawner(620,false)			--
			aiObj:ActiveSpawner(621,false)			--
			aiObj:ActiveSpawner(622,false)			--
			aiObj:ActiveSpawner(623,false)			--
			aiObj:ActiveSpawner(624,false)			--
			aiObj:ActiveSpawner(625,false)			--
			aiObj:ActiveSpawner(626,false)			--据点、车间关闭
			aiObj:ActiveSpawner(627,false)			--关闭所有守卫NPC
			aiObj:ActiveSpawner(628,false)			--
			aiObj:ActiveSpawner(629,false)			--
			aiObj:ActiveSpawner(630,false)			--
			aiObj:ActiveSpawner(631,false)			--
			aiObj:ActiveSpawner(632,false)			--
			aiObj:ActiveSpawner(633,false)			--
			aiObj:ActiveSpawner(634,false)			--
			aiObj:ActiveSpawner(635,false)			--
			aiObj:ActiveSpawner(636,false)			--
			aiObj:ActiveSpawner(637,false)			--
			aiObj:ActiveSpawner(638,false)			--
			aiObj:ActiveSpawner(639,false)			--
			aiObj:ActiveSpawner(640,false)			--关闭所有守卫NPC
			aiObj:ActiveSpawner(675,true)			--开启PVE箭塔
			aiObj:ActiveSpawner(676,false)			--关闭清BUFF区域
		aiObj:CreateTimer(1, 10, 0, false, 0)
     end
	 --[[if tid == 8879 then
		if Battle_Off == true then
			aiObj:CreateTimer(7, 5, 1, false, 0)			--5秒后红方箭塔给自己上BUFF
		end
	 end
	 if tid == 9084 then
		if Battle_Off == true then
			aiObj:CreateTimer(7, 5, 1, false, 0)
		end
	 end
	 if tid == 8982 then
		if Battle_Off == true then
			aiObj:CreateTimer(8, 5, 1, false, 0)			--5秒后蓝方箭塔给自己上BUFF
		end
	 end
	 if tid == 9085 then
		if Battle_Off == true then
			aiObj:CreateTimer(8, 5, 1, false, 0)
		end
	 end]]--

	--[[if tid == 8877 then			--西格
		--XiGe_HP_Max = aiObj:GetSelfHP()
		aiObj:CreateTimer(15, 1, 0, true, 0)
		aiObj:CreateTimer(17, 5, 0, true, 0)
	end
	 if tid == 8619 then			--哈坎
		--HaKan_HP_Max = aiObj:GetSelfHP()
		aiObj:CreateTimer(16, 1, 0, true, 0)
		aiObj:CreateTimer(18, 1, 0, true, 0)
	end
	 if tid == 8876 then			--血石魔
		aiObj:Say(aiObj:GetString(43, 7), 2, true)
		aiObj:ChangePath(6748, 1, 1)
		 --aiObj:CreateTimer(17, 1, 0, true, 0)
	end
	if tid == 8875 then			--黄金树精
		aiObj:Say(aiObj:GetString(43, 8), 2, true)
		aiObj:ChangePath(7121, 1, 1)
		 --aiObj:CreateTimer(18, 1, 0, true, 0)
	end]]--
end

function Battle(aiObj)
	--[[local tid = aiObj:GetSelfTID()
	 if tid == 8877 then			--西格
		 aiObj:CreateTimer(11, 10, 0, true, 0)
	 end
	 if tid == 8619 then			--哈坎
		 aiObj:CreateTimer(12, 10, 0, true, 0)
	 end
	 if tid == 8876 then			--血石魔
		 aiObj:CreateTimer(13, 10, 0, true, 0)
	 end
	 if tid == 8875 then			--黄金树精
		 aiObj:CreateTimer(14, 10, 0, true, 0)
	end]]--
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1  then 				--主控怪10秒心跳检测阵营战是否开启
			local th = tonumber(os.date("%H")) -- 取得服务器时间小时
			local tm = tonumber(os.date("%M")) -- 取得服务器时间分钟
			if	aiObj:IsCampWarDay() == true then
				if th == 20 and tm>=0 and tm <45 and Battle_Prepare_Off == false and Battle_TimeOver == false then
				--if aiObj:GetSceneData(1200) == 1 and Battle_Prepare_Off == false then
				Battle_Prepare_Off = true
				Battle_TimeOver = true
				aiObj:Say("$dialog2589",1,0)
				if aiObj:ServerID() == 2 then
					aiObj:Say(aiObj:GetString(43, 4), 2, false)
				end
				aiObj:ActiveSpawner(604,true)					--激活准备区域
				aiObj:ActiveSpawner(602,true)					--激活碰撞墙
				aiObj:CreateTimer(13,60, 1, false, 0)			--4分30秒后开始倒计时
				aiObj:CreateTimer(17,2760, 1, false, 0)			--倒计时46分钟
				--aiObj:CreateTimer(3, 60, 1, false, 0)			--60秒后关闭准备区域
				end
			end
			if  (th == 12 or th == 15 or th == 18 or th == 21) and tm>=30 and tm <45 and God_Emergency == false then
				God_Emergency = true
				God_Emergency_Off1 = false
				God_Emergency_Off2 = false
				God_Emergency_Off3 = false
				if aiObj:ServerID() == 2 then
					aiObj:Say(aiObj:GetString(43, 1), 2, false)
				end
				aiObj:ActiveSpawner(650,true)
				aiObj:ActiveSpawner(658,true)						--红方区域
				aiObj:ActiveSpawner(679,true)						--蓝方区域
				aiObj:CreateTimer(7, 1, 0, false, 0)
				aiObj:CreateTimer(18, 1, 0, false, 0)				--全局变量判断任务是否失败
				aiObj:CreateTimer(19, 900, 1, false, 0)
				---aiObj:CreateTimer(8, 900, 1, false, 0)				--天神事件持续15分钟
			end

			if  (th == 11 or th == 14 or th == 17 or th == 20) and tm>=30 and tm <45 and Star_Emergency == false and Battle_Off == false then
				Star_Emergency = true
				Star_Emergency_Off1 = false
				Star_Emergency_Off2 = false
				Star_Emergency_Off3 = false
				if aiObj:ServerID() == 2 then
					aiObj:Say(aiObj:GetString(43, 2), 2, false)
				end
				aiObj:ActiveSpawner(655,true)
				---aiObj:CreateTimer(9, 900, 1, false, 0)					--间谍事件持续15分钟
			end
			if  (th == 10 or th == 13 or th == 16 or th == 19) and tm>=30 and tm <45 and Collect_Emergency == false then
				Collect_Emergency = true
				Collect_Emergency_Off1 = false
				Collect_Emergency_Off2 = false
				Collect_Emergency_Off3 = false
				if aiObj:ServerID() == 2 then
					aiObj:Say(aiObj:GetString(43, 3), 2, false)
				end
				local Random_Postion = math.random(0,1)
				if Random_Postion >= 0.5 then
					aiObj:ActiveSpawner(656,true)
				else
					aiObj:ActiveSpawner(680,true)
				end
				---aiObj:CreateTimer(10, 900, 1, false, 0)					--采集事件持续15分钟
			end
			if  (th == 12 or th == 15 or th == 18 or th == 21) and tm>= 00 and tm < 30 and God_Emergency_Off1 == false then
				God_Emergency_Off1 = true
				aiObj:Say("$dialog2635",0,0)
				aiObj:CreateTimer(8, 1, 1, false, 0)				--关闭天神事件
			end
			if  (th == 12 or th == 15 or th == 18 or th == 21) and tm>= 45 and tm < 60 and God_Emergency_Off2 == false then
				God_Emergency_Off2 = true
				aiObj:Say("$dialog2635",0,0)
				aiObj:CreateTimer(8, 1, 1, false, 0)				--关闭天神事件
			end
			if  th ~= 12 and th ~= 15 and th ~= 18 and th ~= 21 and God_Emergency_Off3 == false then
				God_Emergency_Off3 = true
				aiObj:Say("$dialog2635",0,0)
				aiObj:CreateTimer(8, 1, 1, false, 0)				--关闭天神事件
			end
			if  (th == 11 or th == 14 or th == 17 or th == 20) and tm>= 00 and tm < 30 and Star_Emergency_Off1 == false then
				Star_Emergency_Off1 = true
				aiObj:Say("$dialog2636",0,0)
				aiObj:CreateTimer(9, 1, 1, false, 0)				--关闭间谍事件
			end
			if  (th == 11 or th == 14 or th == 17 or th == 20) and tm>= 45 and tm < 60 and Star_Emergency_Off2 == false then
				Star_Emergency_Off2 = true
				aiObj:Say("$dialog2636",0,0)
				aiObj:CreateTimer(9, 1, 1, false, 0)				--关闭间谍事件
			end
			if  th ~= 11 and th ~= 14 and th ~= 17 and th ~= 20 and Star_Emergency_Off3 == false then
				Star_Emergency_Off3 = true
				aiObj:Say("$dialog2636",0,0)
				aiObj:CreateTimer(9, 1, 1, false, 0)				--关闭间谍事件
			end
			if  (th == 10 or th == 13 or th == 16 or th == 19) and tm>= 00 and tm < 30 and Collect_Emergency_Off1 == false then
				Collect_Emergency_Off1 = true
				aiObj:Say("$dialog2637",0,0)
				aiObj:CreateTimer(10, 1, 1, false, 0)				--关闭采集事件
			end
			if  (th == 10 or th == 13 or th == 16 or th == 19) and tm>= 45 and tm < 60 and Collect_Emergency_Off2 == false then
				Collect_Emergency_Off2 = true
				aiObj:Say("$dialog2637",0,0)
				aiObj:CreateTimer(10, 1, 1, false, 0)				--关闭采集事件
			end
			if  th ~= 10 and th ~= 13 and th ~= 16 and th ~= 19 and Collect_Emergency_Off3 == false then
				Collect_Emergency_Off3 = true
				aiObj:Say("$dialog2637",0,0)
				aiObj:CreateTimer(10, 1, 1, false, 0)				--关闭采集事件
			end
		    if monster_level == 0 then
		       --根据全服等级刷炼狱岛怪
			     local level = aiObj:GetLevelTop(100)
				 --aiObj:Say("全服平均等级"..level,1,true)--说一句话
			     if level < 60 then
				     aiObj:ActiveSpawner(641,true)   --刷50级怪
					 aiObj:ActiveSpawner(678,true)   --刷固定50级怪
					 monster_level = 60
			     elseif level >= 60 and level < 70 then
					 aiObj:ActiveSpawner(642,true)--刷60级怪
					 aiObj:ActiveSpawner(678,true)   --刷固定50级怪
					 monster_level = 70
			     else
				     aiObj:ActiveSpawner(643,true)--刷60级怪
					 aiObj:ActiveSpawner(678,true)   --刷固定50级怪
					 monster_level = 90
			     end
			end
			--凌晨6点刷新怪物等级
		     if th ==6 and tm ==1 then
			     local level = aiObj:GetLevelTop(100)
			     if level > monster_level then --如果服务器平均等级大于当前怪物等级
					 if level < 60 and off1 == 0 then
					     aiObj:ActiveSpawner(641,true)  --刷50级怪
						 aiObj:ActiveSpawner(678,true)  --刷固定50级怪
					     aiObj:ActiveSpawner(642,false)
					     aiObj:ActiveSpawner(643,false)
					     monster_level = 60
						 off1 = 1
					 end
				     if level >= 60 and level < 70 and off2 == 0 then
						 aiObj:ActiveSpawner(642,true)  --刷60级怪
						 aiObj:ActiveSpawner(678,true)  --刷固定50级怪
					     aiObj:ActiveSpawner(641,false)
					     aiObj:ActiveSpawner(643,false)
					     monster_level = 70
						 off2 = 1
					 end
				     if level >= 70 and off3 == 0 then
						 aiObj:ActiveSpawner(643,true)  --刷70级怪
						 aiObj:ActiveSpawner(678,true)  --刷固定50级怪
					     aiObj:ActiveSpawner(641,false)
					     aiObj:ActiveSpawner(642,false)
					     monster_level = 90
						 off3 = 1
				     end
			     end
				 ---aiObj:CreateTimer(11, 120, 1, false, 0)
		     end
			 if th > 6 and tm >1 and off1 == 1 then
			     off1 = 0
		     end
			 if th > 6 and tm >1 and off2 == 1 then
			     off2 = 0
		     end
			 if th > 6 and tm >1 and off3 == 1 then
			     off3 = 0
		     end
			 if th == 6 and tm == 1 and Skill_Level_off == false then				--判断技能BUFF等级逻辑
				local skilllevel = aiObj:GetLevelTop(100)
				if skilllevel < 60 then
					aiObj:SetSceneData(1300,1)
				elseif skilllevel >= 60 and skilllevel < 70 then
					aiObj:SetSceneData(1300,20)
				elseif skilllevel >= 70 and skilllevel < 80 then
					aiObj:SetSceneData(1300,33)
				elseif skilllevel >= 80 and skilllevel < 90 then
					aiObj:SetSceneData(1300,43)
				else
					aiObj:SetSceneData(1300,50)
				end
				Skill_Level_off = true
			 end
			 if th == 6 and tm == 2 then
				Skill_Level_off = false
			end
		 end
		 if timerid == 13 then
			if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 5), 2, false)
			end
			aiObj:CreateTimer(14,60, 1, false, 0)
		end
		if timerid == 14 then
			if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 6), 2, false)
			end
			aiObj:CreateTimer(15,60, 1, false, 0)
		end
		if timerid == 15 then
			if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 7), 2, false)
			end
			aiObj:CreateTimer(16,60, 1, false, 0)
		end
		if timerid == 16 then
			if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 8), 2, false)
			end
			aiObj:CreateTimer(2,30, 1, false, 0)
		end
		if timerid == 2 then
			Battle_Deadline = true						--开始倒计时
			aiObj:ActiveSpawner(603,true)			--程序判断阵营战开始的区域激活
			aiObj:ActiveSpawner(599,true)			--阵营战相关怪物和矿激活
			aiObj:ActiveSpawner(648,true)			--激活红方BOSS矿
			aiObj:ActiveSpawner(649,true)			--激活蓝方BOSS矿
			aiObj:ActiveSpawner(606,true)			--中立据点、车间激活
			aiObj:ActiveSpawner(609,true)
			aiObj:ActiveSpawner(612,true)
			aiObj:ActiveSpawner(615,true)
			aiObj:ActiveSpawner(618,true)
			aiObj:ActiveSpawner(621,true)
			aiObj:ActiveSpawner(624,true)			--中立据点、车间激活
			aiObj:ActiveSpawner(675,false)			--关闭PVE箭塔
			aiObj:ActiveSpawner(677,false)			--刷新首领血量
			aiObj:ActiveSpawner(677,true)
			aiObj:ActiveSpawner(641,false)			--50级野怪消失
			aiObj:ActiveSpawner(678,false)			--固定50级野怪消失
			aiObj:ActiveSpawner(642,false)			--60级野怪消失
			aiObj:ActiveSpawner(643,false)			--70级野怪消失
			--aiObj:SetSceneData(1100,0)				--阵营战开始
			aiObj:CreateTimer(4, 30, 1, false, 0)	--倒计时30秒
		end
		--[[if timerid == 3 then
			aiObj:ActiveSpawner(604,false)			--关闭准备区域
		end--]]
		if timerid == 4 then
			Battle_Off = true								--阵营战正式开始！
			Battle_Deadline = false						--倒计时结束
			aiObj:Say("$dialog2590",1,0)
			aiObj:ActiveSpawner(602,false)			--碰撞墙失效
			--aiObj:CreateTimer(5, 2400, 1, false, 0)	--倒计时40分钟至阵营战结束
			aiObj:CreateTimer(5, 1, 0, false, 0)		--检测据点车间占领情况
			aiObj:CreateTimer(6, 1, 0, false, 0)		--心跳检测阵营战是否结束
		end
		if timerid == 5 then													--判断据点占领和BOSS情况
			Data_1009 = aiObj:GetSceneData(1009)					--中部据点
			Data_1010 = aiObj:GetSceneData(1010)					--北部据点
			Data_1011 = aiObj:GetSceneData(1011)					--南部据点
			Data_1012 = aiObj:GetSceneData(1012)					--西部车间
			Data_1013 = aiObj:GetSceneData(1013)					--东部车间
			Data_1014 = aiObj:GetSceneData(1014)					--北部车间
			Data_1015 = aiObj:GetSceneData(1015)					--南部车间
			Data_Red_Boss = aiObj:GetSceneData(1007)			--红方BOSS场景参数
			Data_Blue_Boss = aiObj:GetSceneData(1008)			--蓝方BOSS场景参数
			Data_Red_Boss_Death = aiObj:GetSceneData(1005)
			Data_Blue_Boss_Death = aiObj:GetSceneData(1006)
			if RedTower_Data ~= aiObj:GetSceneData(1016) then			--判断红方哨塔摧毁
				aiObj:Say("$dialog2618",1,0)
				RedTower_Data = aiObj:GetSceneData(1016)
			end
			if BlueTower_Data ~= aiObj:GetSceneData(1017) then			--判断蓝方哨塔摧毁
				aiObj:Say("$dialog2619",1,0)
				BlueTower_Data = aiObj:GetSceneData(1017)
			end
			if Data_Red_Boss >= 500 and Red_Boss == false then
				aiObj:ActiveSpawner(646,true)			--激活红方BOSS
				aiObj:ActiveSpawner(648,false)			--关闭红方矿
				aiObj:SetSceneData(1007,0)
				Red_Boss = true
				--aiObj:SetSceneData(1007,0)
			end
			if Data_Blue_Boss >= 500 and Blue_Boss == false then
				aiObj:ActiveSpawner(647,true)			--激活蓝方BOSS
				aiObj:ActiveSpawner(649,false)			--关闭蓝方矿
				aiObj:SetSceneData(1008,0)
				Blue_Boss = true
				--aiObj:SetSceneData(1008,0)
			end
			if Data_1009 == 9 and Data_1009_Red == false then
				Data_1009_Red = true
				Data_1009_Blue = false
				aiObj:ActiveSpawner(606,false)
				aiObj:ActiveSpawner(607,true)
				aiObj:ActiveSpawner(608,false)
				aiObj:ActiveSpawner(627,true)
				aiObj:ActiveSpawner(628,false)
				aiObj:Say("$dialog2620",1,0)
			end
			if Data_1009 == 10 and Data_1009_Blue == false then
				Data_1009_Red = false
				Data_1009_Blue = true
				aiObj:ActiveSpawner(606,false)
				aiObj:ActiveSpawner(607,false)
				aiObj:ActiveSpawner(608,true)
				aiObj:ActiveSpawner(627,false)
				aiObj:ActiveSpawner(628,true)
				aiObj:Say("$dialog2621",1,0)
			end
			if Data_1010 == 9	and Data_1010_Red == false then
				Data_1010_Red = true
				Data_1010_Blue = false
				aiObj:ActiveSpawner(609,false)
				aiObj:ActiveSpawner(610,true)
				aiObj:ActiveSpawner(611,false)
				aiObj:ActiveSpawner(629,true)
				aiObj:ActiveSpawner(630,false)
				aiObj:Say("$dialog2624",1,0)
			end
			if Data_1010 == 10 and Data_1010_Blue == false then
				Data_1010_Red = false
				Data_1010_Blue = true
				aiObj:ActiveSpawner(609,false)
				aiObj:ActiveSpawner(610,false)
				aiObj:ActiveSpawner(611,true)
				aiObj:ActiveSpawner(629,false)
				aiObj:ActiveSpawner(630,true)
				aiObj:Say("$dialog2625",1,0)
			end
			if Data_1011 == 9 and Data_1011_Red == false then
				Data_1011_Red = true
				Data_1011_Blue = false
				aiObj:ActiveSpawner(612,false)
				aiObj:ActiveSpawner(613,true)
				aiObj:ActiveSpawner(614,false)
				aiObj:ActiveSpawner(631,true)
				aiObj:ActiveSpawner(632,false)
				aiObj:Say("$dialog2622",1,0)
			end
			if Data_1011 == 10 and Data_1011_Blue == false then
				Data_1011_Red = false
				Data_1011_Blue = true
				aiObj:ActiveSpawner(612,false)
				aiObj:ActiveSpawner(613,false)
				aiObj:ActiveSpawner(614,true)
				aiObj:ActiveSpawner(631,false)
				aiObj:ActiveSpawner(632,true)
				aiObj:Say("$dialog2623",1,0)
			end
			if Data_1012 == 9 and Data_1012_Red ==false then
				Data_1012_Red = true
				Data_1012_Blue = false
				aiObj:ActiveSpawner(615,false)
				aiObj:ActiveSpawner(616,true)
				aiObj:ActiveSpawner(617,false)
				aiObj:ActiveSpawner(633,true)
				aiObj:ActiveSpawner(634,false)
				aiObj:Say("$dialog2628",1,0)
			end
			if Data_1012 == 10 and Data_1012_Blue ==false then
				Data_1012_Red = false
				Data_1012_Blue = true
				aiObj:ActiveSpawner(615,false)
				aiObj:ActiveSpawner(616,false)
				aiObj:ActiveSpawner(617,true)
				aiObj:ActiveSpawner(633,false)
				aiObj:ActiveSpawner(634,true)
				aiObj:Say("$dialog2629",1,0)
			end
			if Data_1013 == 9 and Data_1013_Red == false then
				Data_1013_Red = true
				Data_1013_Blue = false
				aiObj:ActiveSpawner(618,false)
				aiObj:ActiveSpawner(619,true)
				aiObj:ActiveSpawner(620,false)
				aiObj:ActiveSpawner(635,true)
				aiObj:ActiveSpawner(636,false)
				aiObj:Say("$dialog2626",1,0)
			end
			if Data_1013 == 10 and Data_1013_Blue == false then
				Data_1013_Red = false
				Data_1013_Blue = true
				aiObj:ActiveSpawner(618,false)
				aiObj:ActiveSpawner(619,false)
				aiObj:ActiveSpawner(620,true)
				aiObj:ActiveSpawner(635,false)
				aiObj:ActiveSpawner(636,true)
				aiObj:Say("$dialog2627",1,0)
			end
			if Data_1014 == 9 and Data_1014_Red == false then
				Data_1014_Red = true
				Data_1014_Blue = false
				aiObj:ActiveSpawner(621,false)
				aiObj:ActiveSpawner(622,true)
				aiObj:ActiveSpawner(623,false)
				aiObj:ActiveSpawner(637,true)
				aiObj:ActiveSpawner(638,false)
				aiObj:Say("$dialog2632",1,0)
			end
			if Data_1014 == 10 and Data_1014_Blue == false then
				Data_1014_Red = false
				Data_1014_Blue = true
				aiObj:ActiveSpawner(621,false)
				aiObj:ActiveSpawner(622,false)
				aiObj:ActiveSpawner(623,true)
				aiObj:ActiveSpawner(637,false)
				aiObj:ActiveSpawner(638,true)
				aiObj:Say("$dialog2633",1,0)
			end
			if Data_1015 == 9 and Data_1015_Red == false then
				Data_1015_Red = true
				Data_1015_Blue = false
				aiObj:ActiveSpawner(624,false)
				aiObj:ActiveSpawner(625,true)
				aiObj:ActiveSpawner(626,false)
				aiObj:ActiveSpawner(639,true)
				aiObj:ActiveSpawner(640,false)
				aiObj:Say("$dialog2630",1,0)
			end
			if Data_1015 == 10 and Data_1015_Blue == false then
				Data_1015_Red = false
				Data_1015_Blue = true
				aiObj:ActiveSpawner(624,false)
				aiObj:ActiveSpawner(625,false)
				aiObj:ActiveSpawner(626,true)
				aiObj:ActiveSpawner(639,false)
				aiObj:ActiveSpawner(640,true)
				aiObj:Say("$dialog2631",1,0)
			end
			if Data_Red_Boss_Death == 1 and Red_Boss == true then
			Red_Boss = false
			Data_Red_Boss_Death = 0
			aiObj:SetSceneData(1005,0)
			aiObj:ActiveSpawner(646,false)
			aiObj:ActiveSpawner(648,true)			--激活红方矿
			aiObj:Say("$dialog2595",1,0)
			end
			if Data_Blue_Boss_Death == 1 and Blue_Boss == true then
			Blue_Boss = false
			Data_Blue_Boss_Death = 0
			aiObj:SetSceneData(1006,0)
			aiObj:ActiveSpawner(647,false)
			aiObj:ActiveSpawner(649,true)			--激活蓝方矿
			aiObj:Say("$dialog2596",1,0)
			end
		end
		if timerid == 6 then
			--[[if Battle_TimeOver == true then
				local Compare_Score = aiObj:GetSceneData(1003) - aiObj:GetSceneData(1004)
				if Compare_Score > 0 then
					Red_Win = true
				end
				if Compare_Score < 0 then
					Blue_Win = true
				end
				if Compare_Score == 0 then
					local Random_Num = math.random(0,1)
					if Random_Num == 0 then
						Red_Win = true
						aiObj:Say("$dialog2591",0,0)
					end
					if Random_Num == 1 then
						Blue_Win = true
						aiObj:Say("$dialog2592",0,0)
					end
				end
			end
			if aiObj:GetSceneData(1003) == 1000 or aiObj:GetSceneData(1002) == 1 then				--红方胜利
				Red_Win = true
				aiObj:Say("$dialog2591",0,0)
			end
			if aiObj:GetSceneData(1004) == 1000 or aiObj:GetSceneData(1001) == 1 then				--蓝方胜利
				Blue_Win = true
				aiObj:Say("$dialog2592",0,0)
			end]]--
			if aiObj:GetSceneData(1100) == 1 then					--阵营战结束！！！！！！！！！！！！！！！
			Battle_Off = false								--阵营战结束
			Battle_Prepare_Off = false
			Battle_Deadline = false
			--aiObj:SetSceneData(1200,0)				--测试用！！！
			aiObj:SetSceneData(1016,0)				--红方哨塔摧毁数
			aiObj:SetSceneData(1017,0)				--蓝方哨塔摧毁数
			RedTower_Data = 0
			BlueTower_Data = 0
			aiObj:ActiveSpawner(604,false)			--关闭准备区域
			aiObj:ActiveSpawner(603,false)			--关闭阵营战区域
			aiObj:ActiveSpawner(599,false)			--关闭所有怪和矿
			aiObj:ActiveSpawner(646,false)			--关闭红方BOSS
			aiObj:ActiveSpawner(647,false)			--关闭蓝方BOSS
			aiObj:ActiveSpawner(648,false)			--关闭红方矿
			aiObj:ActiveSpawner(649,false)			--关闭蓝方矿
			aiObj:ActiveSpawner(606,false)			--据点、车间关闭
			aiObj:ActiveSpawner(607,false)			--
			aiObj:ActiveSpawner(608,false)			--
			aiObj:ActiveSpawner(609,false)			--
			aiObj:ActiveSpawner(610,false)			--
			aiObj:ActiveSpawner(611,false)			--
			aiObj:ActiveSpawner(612,false)			--
			aiObj:ActiveSpawner(613,false)			--
			aiObj:ActiveSpawner(614,false)			--
			aiObj:ActiveSpawner(615,false)			--
			aiObj:ActiveSpawner(616,false)			--
			aiObj:ActiveSpawner(617,false)			--
			aiObj:ActiveSpawner(618,false)			--
			aiObj:ActiveSpawner(619,false)			--
			aiObj:ActiveSpawner(620,false)			--
			aiObj:ActiveSpawner(621,false)			--
			aiObj:ActiveSpawner(622,false)			--
			aiObj:ActiveSpawner(623,false)			--
			aiObj:ActiveSpawner(624,false)			--
			aiObj:ActiveSpawner(625,false)			--
			aiObj:ActiveSpawner(626,false)			--据点、车间关闭
			aiObj:ActiveSpawner(627,false)			--关闭所有守卫NPC
			aiObj:ActiveSpawner(628,false)			--
			aiObj:ActiveSpawner(629,false)			--
			aiObj:ActiveSpawner(630,false)			--
			aiObj:ActiveSpawner(631,false)			--
			aiObj:ActiveSpawner(632,false)			--
			aiObj:ActiveSpawner(633,false)			--
			aiObj:ActiveSpawner(634,false)			--
			aiObj:ActiveSpawner(635,false)			--
			aiObj:ActiveSpawner(636,false)			--
			aiObj:ActiveSpawner(637,false)			--
			aiObj:ActiveSpawner(638,false)			--
			aiObj:ActiveSpawner(639,false)			--
			aiObj:ActiveSpawner(640,false)			--关闭所有守卫NPC
			aiObj:ActiveSpawner(675,true)			--开启PVE箭塔
			aiObj:ActiveSpawner(676,true)			--开启清BUFF区域
			aiObj:CreateTimer(12, 60, 1, false, 0)	--1分钟后关闭清BUFF区域
			Data_1009_Red	= false
			Data_1009_Blue	= false
			Data_1010_Red	= false
			Data_1010_Blue	= false
			Data_1011_Red	= false
			Data_1011_Blue	= false
			Data_1012_Red	= false
			Data_1012_Blue	= false
			Data_1013_Red	= false
			Data_1013_Blue	= false
			Data_1014_Red	= false
			Data_1014_Blue	= false
			Data_1015_Red	= false
			Data_1015_Blue	= false
			if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 9), 2, false)
			end
			monster_level = 0
			aiObj:RemoveTimer(5)
			aiObj:RemoveTimer(6)
			end
		end
		if timerid == 17 then
			Battle_TimeOver = false
		end
		if timerid == 7 then
			if aiObj:GetSceneData(1201) == 4 then
				local Random_God = math.random(0,1)
				if Random_God >= 0.5 then
					if aiObj:GetSceneData(1300) == 1 then
						aiObj:ActiveSpawner(651,true)				--红方雨神50级
					elseif aiObj:GetSceneData(1300) == 20 then
						aiObj:ActiveSpawner(659,true)				--红方雨神60级
					elseif aiObj:GetSceneData(1300) == 33 then
						aiObj:ActiveSpawner(660,true)				--红方雨神70级
					elseif aiObj:GetSceneData(1300) == 43 then
						aiObj:ActiveSpawner(661,true)				--红方雨神80级
					elseif aiObj:GetSceneData(1300) == 50 then
						aiObj:ActiveSpawner(662,true)				--红方雨神90级
					end
				end
				if Random_God < 0.5 then
					if aiObj:GetSceneData(1300) == 1 then
						aiObj:ActiveSpawner(652,true)				--红方雪神50级
					elseif aiObj:GetSceneData(1300) == 20 then
						aiObj:ActiveSpawner(667,true)				--红方雪神60级
					elseif aiObj:GetSceneData(1300) == 33 then
						aiObj:ActiveSpawner(668,true)				--红方雪神70级
					elseif aiObj:GetSceneData(1300) == 43 then
						aiObj:ActiveSpawner(669,true)				--红方雪神80级
					elseif aiObj:GetSceneData(1300) == 50 then
						aiObj:ActiveSpawner(670,true)				--红方雪神90级
					end
				end
				aiObj:ActiveSpawner(650,false)
				aiObj:ActiveSpawner(658,false)
				---aiObj:SetGlobalData(2,1)
				aiObj:RemoveTimer(7)
				---local X = aiObj:GetSceneData(98)
				---aiObj:Say("全局变量98="..X..,2)
			end
			if aiObj:GetSceneData(1202) == 4 then
				local Random_God = math.random(0,1)
				if Random_God >= 0.5 then
					if aiObj:GetSceneData(1300) == 1 then
						aiObj:ActiveSpawner(653,true)				--蓝方雨神50级
					elseif aiObj:GetSceneData(1300) == 20 then
						aiObj:ActiveSpawner(663,true)				--蓝方雨神60级
					elseif aiObj:GetSceneData(1300) == 33 then
						aiObj:ActiveSpawner(664,true)				--蓝方雨神70级
					elseif aiObj:GetSceneData(1300) == 43 then
						aiObj:ActiveSpawner(665,true)				--蓝方雨神80级
					elseif aiObj:GetSceneData(1300) == 50 then
						aiObj:ActiveSpawner(666,true)				--蓝方雨神90级
					end
				end
				if Random_God < 0.5 then
					if aiObj:GetSceneData(1300) == 1 then
						aiObj:ActiveSpawner(654,true)				--蓝方雪神50级
					elseif aiObj:GetSceneData(1300) == 20 then
						aiObj:ActiveSpawner(671,true)				--蓝方雪神60级
					elseif aiObj:GetSceneData(1300) == 33 then
						aiObj:ActiveSpawner(672,true)				--蓝方雪神70级
					elseif aiObj:GetSceneData(1300) == 43 then
						aiObj:ActiveSpawner(673,true)				--蓝方雪神80级
					elseif aiObj:GetSceneData(1300) == 50 then
						aiObj:ActiveSpawner(674,true)				--蓝方雪神90级
					end
				end
				aiObj:ActiveSpawner(650,false)
				aiObj:ActiveSpawner(679,false)
				---aiObj:SetGlobalData(3,1)
				aiObj:RemoveTimer(7)
			end
		end
		if timerid == 18 then
			if aiObj:GetSceneData(1201) >= 4 and God_Emergency_Redtalk == false then
				aiObj:SetGlobalData(2,1)								--红方天神事件失败
				God_Emergency_Redtalk = true
				aiObj:ActiveSpawner(658,false)
				if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 10), 2, false)
				end
			end
			if aiObj:GetSceneData(1202) >= 4 and God_Emergency_Bluetalk == false then
				aiObj:SetGlobalData(3,1)								--蓝方天神事件失败
				God_Emergency_Bluetalk = true
				aiObj:ActiveSpawner(679,false)
				if aiObj:ServerID() == 2 then
				aiObj:Say(aiObj:GetString(43, 11), 2, false)
				end
			end
		end
		if timerid == 19 then
			aiObj:RemoveTimer(18)
		end
		if timerid == 8 then
			God_Emergency = false
			aiObj:RemoveTimer(7)
			aiObj:SetGlobalData(2,0)
			aiObj:SetGlobalData(3,0)
			aiObj:SetSceneData(1201,0)
			aiObj:SetSceneData(1202,0)
			aiObj:ActiveSpawner(650,false)
			aiObj:ActiveSpawner(651,false)
			aiObj:ActiveSpawner(652,false)
			aiObj:ActiveSpawner(653,false)
			aiObj:ActiveSpawner(654,false)
			aiObj:ActiveSpawner(658,false)
			aiObj:ActiveSpawner(659,false)
			aiObj:ActiveSpawner(660,false)
			aiObj:ActiveSpawner(661,false)
			aiObj:ActiveSpawner(662,false)
			aiObj:ActiveSpawner(663,false)
			aiObj:ActiveSpawner(664,false)
			aiObj:ActiveSpawner(665,false)
			aiObj:ActiveSpawner(666,false)
			aiObj:ActiveSpawner(667,false)
			aiObj:ActiveSpawner(668,false)
			aiObj:ActiveSpawner(669,false)
			aiObj:ActiveSpawner(670,false)
			aiObj:ActiveSpawner(671,false)
			aiObj:ActiveSpawner(672,false)
			aiObj:ActiveSpawner(673,false)
			aiObj:ActiveSpawner(674,false)
			aiObj:ActiveSpawner(679,false)
			God_Emergency_Redtalk = false
			God_Emergency_Bluetalk = false
			---aiObj:SetGlobalData(2,0)
			---aiObj:SetGlobalData(3,0)
		end
		if timerid == 9 then
			Star_Emergency = false
			aiObj:SetSceneData(1203,0)
			aiObj:ActiveSpawner(655,false)
		end
		if timerid == 10 then
			Collect_Emergency = false
			aiObj:ActiveSpawner(656,false)
			aiObj:ActiveSpawner(680,false)
		end
		---if timerid == 11 then
		     ---off1 = 0
		---end
		if timerid == 12 then
		     aiObj:ActiveSpawner(676,false)
		end
		--[[if timerid == 7 then									---箭塔释放技能逻辑
				if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己释放主动诅咒,但是对敌对阵营玩家生效
                        local target = aiObj:GetSelfID()
                        local skill = 1373
                        local averagelevel = math.floor((Player_Level - 50)/5)			--50级以上每5级1档
						if  averagelevel <= 0 then
							averagelevel = 0
						else averagelevel = averagelevel
						end
                        local skilllevel= {
                                                    {average= 0, level= 10},
                                                    {average= 1, level= 15},
                                                    {average= 2, level= 20},
                                                    {average= 3, level= 25},
                                                    {average= 4, level= 30},
                                                    {average= 5, level= 35},
                                                    {average= 6, level= 40},
                                                    {average= 7, level= 40},
                                                    {average= 8, level= 40},
                                                    {average= 9, level= 40},
                                                    {average= 10, level= 40}
												}
                        aiObj:CastSkill(target, skill, skilllevel[averagelevel].level)
				end
		end]]--
		--[[if timerid == 11 then
			--aiObj:CastSkill(aiObj:GetSelf(), 1342, 1)
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 1342
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
            end

		end
		if timerid == 12 then
			--aiObj:CastSkill(aiObj:GetSelf(), 1327, 1)
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 1327
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
            end

		end
		if timerid == 13 then
			--aiObj:CastSkill(aiObj:GetSelf(), 1344, 1)
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 1344
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
            end
		end
		if timerid == 14 then
			--aiObj:CastSkill(aiObj:GetSelf(), 1344, 1)
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 1344
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
            end
		end
		if timerid == 15 then
			aiObj:ScanEnemy(20, 1, 1)	---对指定范围内进行扫描，寻找敌对阵营的对象
		end
		if timerid == 16 then
			aiObj:ScanEnemy(20, 1, 1)	---对指定范围内进行扫描，寻找敌对阵营的对象
		end
		if timerid == 17 then
			local hp,max_hp = aiObj:GetSelfHP()
			if  hp/max_hp > 0.9 and Battle_Off == true then				--回血后关闭喊话
				XiGe_Hp90 = false
				XiGe_Hp50 = false
				XiGe_Hp10 = false
			end
			if  hp/max_hp < 0.9 and XiGe_Hp90 == false and Battle_Off == true then
				--aiObj:Say(aiObj:GetString(43, 1), 2, true)
				aiObj:Say("$dialog2593",1,0)				--90%西格报警
				XiGe_Hp90 = true
			end
			if  hp/max_hp < 0.5 and XiGe_Hp50 == false and Battle_Off == true then
				--aiObj:Say(aiObj:GetString(43, 2), 2, true)
				aiObj:Say("$dialog2610",1,0)				--50%西格报警
				XiGe_Hp50 = true
			end
			if  hp/max_hp < 0.1 and XiGe_Hp10 == false and Battle_Off == true then
				--aiObj:Say(aiObj:GetString(43, 3), 2, true)
				aiObj:Say("$dialog2608",1,0)				--10%西格报警
				XiGe_Hp10 = true
			end
		end
		if timerid == 18 then
			local hp,max_hp = aiObj:GetSelfHP()
			if  hp/max_hp > 0.9 and Battle_Off == true then				--回血后关闭喊话
				HaKan_Hp90 = false
				HaKan_Hp50 = false
				HaKan_Hp10 = false
			end
			if  hp/max_hp < 0.9 and HaKan_Hp90 == false and Battle_Off == true then
				--aiObj:Say(aiObj:GetString(43, 4), 2, true)
				aiObj:Say("$dialog2594",1,0)				--90%哈坎报警
				HaKan_Hp90 = true
			end
			if  hp/max_hp < 0.5 and HaKan_Hp50 == false and Battle_Off == true then
				--aiObj:Say(aiObj:GetString(43, 5), 2, true)
				aiObj:Say("$dialog2611",1,0)				--50%哈坎报警
				HaKan_Hp50 = true
			end
			if  hp/max_hp < 0.1 and HaKan_Hp10 == false and Battle_Off == true then
				--aiObj:Say(aiObj:GetString(43, 6), 2, true)
				aiObj:Say("$dialog2609",1,0)				--10%哈坎报警
				HaKan_Hp10 = true
			end
		end
		if timerid == 17 then
			aiObj:ScanEnemy(20, 1, 1)	---对指定范围内进行扫描，寻找敌对阵营的对象
		end
		if timerid == 18 then
			aiObj:ScanEnemy(20, 1, 1)	---对指定范围内进行扫描，寻找敌对阵营的对象
		end]]--
end

function OnDeath(aiObj,idAttacker)
	--[[local tid = aiObj:GetSelfTID()
	if tid == 8876 then
		Red_Boss = false
		aiObj:SetSceneData(1007,0)
		aiObj:ActiveSpawner(648,true)			--激活红方矿
		aiObj:Say("$dialog2595",1,0)
	end
	if tid == 8875 then
		Blue_Boss = false
		aiObj:SetSceneData(1008,0)
		aiObj:ActiveSpawner(649,true)			--激活蓝方矿
		aiObj:Say("$dialog2596",1,0)
	end]]--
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


