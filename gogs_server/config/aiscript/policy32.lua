--[[
	创建人：田明东
	用途：混乱之战
]]--



local targetId = 0
local off1 = 0
local off2 = 0
local off3 = 0
local off4 = 0
local off5 = 0
local off6 = 0
local off7 = 0
local off8 = 0
local off9 = 0
local off10 = 0
local off11 = 0
local off12 = 0
local off13 = 0

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
		 aiObj:CreateTimer(1,1, 1, false, 0)	--- 创建1号定时器（用于随机流程）
		 aiObj:SetSceneData(1,0)
		 aiObj:CreateTimer(54,30, 1, false, 0)	--- 创建2号定时器（用于激活BOSS们）
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
		 if timerid == 1 then
			 ---aiObj:Say("定时器1到了",0)
			 ---aiObj:Say(aiObj:GetString(158, 1),1,1) ---"能量球每12秒会改变一次位置，需要靠近能量球才能进行充能！"
			 local rand = math.random(1,100)
			 if rand <= 7 and off1 == 0 then
                 aiObj:SetSceneData(1,1)
				 ---aiObj:Say("场景参数1为1，1区为安全区！",2)
				 ---aiObj:ActiveSpawner(495,true) ---激活安全区1
				 off1 = 1
			     aiObj:CreateTimer(2,180, 1, false, 0)	--- 创建2号定时器（用于激活预告区域、设置场景参数1为1）
				 aiObj:CreateTimer(3,360, 1, false, 0)	--- 创建3号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的1区普通矿）
				 aiObj:CreateTimer(4,420, 1, false, 0)	--- 创建4号定时器（用于激活1区预告区域、激活P3的1区特殊矿）
				 aiObj:CreateTimer(55,598, 1, false, 0)	--- 创建55号定时器（用于关闭安全区1）
				 aiObj:CreateTimer(5,600, 1, false, 0)	--- 创建5号定时器（用于激活1区伤害区域）
			 end
			 if rand > 7 and rand <= 15 and off2 == 0 then
                 aiObj:SetSceneData(1,2)
				 ---aiObj:Say("场景参数1为2，2区为安全区！",2)
				 ---aiObj:ActiveSpawner(496,true) ---激活安全区2
				 off2 = 1
			     aiObj:CreateTimer(6,180, 1, false, 0)	--- 创建6号定时器（用于激活预告区域、设置场景参数1为2）
				 aiObj:CreateTimer(7,360, 1, false, 0)	--- 创建7号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的2区普通矿）
				 aiObj:CreateTimer(8,420, 1, false, 0)	--- 创建8号定时器（用于激活2区预告区域、激活P3的2区特殊矿）
				 aiObj:CreateTimer(56,598, 1, false, 0)	--- 创建56号定时器（用于关闭安全区2）
				 aiObj:CreateTimer(9,600, 1, false, 0)	--- 创建9号定时器（用于激活2区伤害区域）
			 end
			 if rand > 15 and rand <= 22 and off3 == 0 then
                 aiObj:SetSceneData(1,3)
				 ---aiObj:Say("场景参数1为3，3区为安全区！",2)
				 ---aiObj:ActiveSpawner(497,true) ---激活安全区3
				 off3 = 1
			     aiObj:CreateTimer(10,180, 1, false, 0)	--- 创建10号定时器（用于激活预告区域、设置场景参数1为3）
				 aiObj:CreateTimer(11,360, 1, false, 0)	--- 创建11号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的3区普通矿）
				 aiObj:CreateTimer(12,420, 1, false, 0)	--- 创建12号定时器（用于激活3区预告区域、激活P3的3区特殊矿）
				 aiObj:CreateTimer(57,598, 1, false, 0)	--- 创建57号定时器（用于关闭安全区3）
				 aiObj:CreateTimer(13,600, 1, false, 0)	--- 创建13号定时器（用于激活3区伤害区域）
			 end
			 if rand > 22 and rand <= 30 and off4 == 0 then
                 aiObj:SetSceneData(1,4)
				 ---aiObj:Say("场景参数1为4，4区为安全区！",2)
				 ---aiObj:ActiveSpawner(498,true) ---激活安全区4
				 off4 = 1
			     aiObj:CreateTimer(14,180, 1, false, 0)	--- 创建14号定时器（用于激活预告区域、设置场景参数1为4）
				 aiObj:CreateTimer(15,360, 1, false, 0)	--- 创建15号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的4区普通矿）
				 aiObj:CreateTimer(16,420, 1, false, 0)	--- 创建16号定时器（用于激活4区预告区域、激活P3的4区特殊矿）
				 aiObj:CreateTimer(58,598, 1, false, 0)	--- 创建58号定时器（用于关闭安全区4）
				 aiObj:CreateTimer(17,600, 1, false, 0)	--- 创建17号定时器（用于激活4区伤害区域）
			 end
			 if rand > 30 and rand <= 37 and off5 == 0 then
                 aiObj:SetSceneData(1,5)
				 ---aiObj:Say("场景参数1为5，5区为安全区！",2)
				 ---aiObj:ActiveSpawner(499,true) ---激活安全区5
				 off5 = 1
			     aiObj:CreateTimer(18,180, 1, false, 0)	--- 创建18号定时器（用于激活预告区域、设置场景参数1为5）
				 aiObj:CreateTimer(19,360, 1, false, 0)	--- 创建19号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的5区普通矿）
				 aiObj:CreateTimer(20,420, 1, false, 0)	--- 创建20号定时器（用于激活5区预告区域、激活P3的5区特殊矿）
				 aiObj:CreateTimer(59,598, 1, false, 0)	--- 创建59号定时器（用于关闭安全区5）
				 aiObj:CreateTimer(21,600, 1, false, 0)	--- 创建21号定时器（用于激活5区伤害区域）
			 end
			 if rand > 37 and rand <= 45 and off6 == 0 then
                 aiObj:SetSceneData(1,6)
				 ---aiObj:Say("场景参数1为6，6区为安全区！",2)
				 ---aiObj:ActiveSpawner(500,true) ---激活安全区6
				 off6 = 1
			     aiObj:CreateTimer(22,180, 1, false, 0)	--- 创建22号定时器（用于激活预告区域、设置场景参数1为6）
				 aiObj:CreateTimer(23,360, 1, false, 0)	--- 创建23号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的6区普通矿）
				 aiObj:CreateTimer(24,420, 1, false, 0)	--- 创建24号定时器（用于激活6区预告区域、激活P3的6区特殊矿）
				 aiObj:CreateTimer(60,598, 1, false, 0)	--- 创建60号定时器（用于关闭安全区6）
				 aiObj:CreateTimer(25,600, 1, false, 0)	--- 创建25号定时器（用于激活6区伤害区域）
			 end
			 if rand > 45 and rand <= 52 and off7 == 0 then
                 aiObj:SetSceneData(1,7)
				 ---aiObj:Say("场景参数1为7，7区为安全区！",2)
				 ---aiObj:ActiveSpawner(501,true) ---激活安全区7
				 off7 = 1
			     aiObj:CreateTimer(26,180, 1, false, 0)	--- 创建26号定时器（用于激活预告区域、设置场景参数1为7）
				 aiObj:CreateTimer(27,360, 1, false, 0)	--- 创建27号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的7区普通矿）
				 aiObj:CreateTimer(28,420, 1, false, 0)	--- 创建28号定时器（用于激活7区预告区域、激活P3的7区特殊矿）
				 aiObj:CreateTimer(61,598, 1, false, 0)	--- 创建61号定时器（用于关闭安全区7）
				 aiObj:CreateTimer(29,600, 1, false, 0)	--- 创建29号定时器（用于激活7区伤害区域）
			 end
			 if rand > 52 and rand <= 60 and off8 == 0 then
                 aiObj:SetSceneData(1,8)
				 ---aiObj:Say("场景参数1为8，8区为安全区！",2)
				 ---aiObj:ActiveSpawner(502,true) ---激活安全区8
				 off8 = 1
			     aiObj:CreateTimer(30,180, 1, false, 0)	--- 创建30号定时器（用于激活预告区域、设置场景参数1为8）
				 aiObj:CreateTimer(31,360, 1, false, 0)	--- 创建31号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的8区普通矿）
				 aiObj:CreateTimer(32,420, 1, false, 0)	--- 创建32号定时器（用于激活8区预告区域、激活P3的8区特殊矿）
				 aiObj:CreateTimer(62,598, 1, false, 0)	--- 创建62号定时器（用于关闭安全区8）
				 aiObj:CreateTimer(33,600, 1, false, 0)	--- 创建33号定时器（用于激活8区伤害区域）
			 end
			 if rand > 60 and rand <= 68 and off9 == 0 then
                 aiObj:SetSceneData(1,9)
				 ---aiObj:Say("场景参数1为9，9区为安全区！",2)
				 ---aiObj:ActiveSpawner(503,true) ---激活安全区9
				 off9 = 1
			     aiObj:CreateTimer(34,180, 1, false, 0)	--- 创建34号定时器（用于激活预告区域、设置场景参数1为9）
				 aiObj:CreateTimer(35,360, 1, false, 0)	--- 创建35号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的9区普通矿）
				 aiObj:CreateTimer(36,420, 1, false, 0)	--- 创建36号定时器（用于激活9区预告区域、激活P3的9区特殊矿）
				 aiObj:CreateTimer(63,598, 1, false, 0)	--- 创建63号定时器（用于关闭安全区9）
				 aiObj:CreateTimer(37,600, 1, false, 0)	--- 创建37号定时器（用于激活9区伤害区域）
			 end
			 if rand > 68 and rand <= 76 and off10 == 0 then
                 aiObj:SetSceneData(1,10)
				 ---aiObj:Say("场景参数1为10，10区为安全区！",2)
				 ---aiObj:ActiveSpawner(504,true) ---激活安全区10
				 off10 = 1
			     aiObj:CreateTimer(38,180, 1, false, 0)	--- 创建38号定时器（用于激活预告区域、设置场景参数1为10）
				 aiObj:CreateTimer(39,360, 1, false, 0)	--- 创建39号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的10区普通矿）
				 aiObj:CreateTimer(40,420, 1, false, 0)	--- 创建40号定时器（用于激活10区预告区域、激活P3的10区特殊矿）
				 aiObj:CreateTimer(64,598, 1, false, 0)	--- 创建64号定时器（用于关闭安全区10）
				 aiObj:CreateTimer(41,600, 1, false, 0)	--- 创建41号定时器（用于激活10区伤害区域）
			 end
			 if rand > 76 and rand <= 84 and off11 == 0 then
                 aiObj:SetSceneData(1,11)
				 ---aiObj:Say("场景参数1为11，11区为安全区！",2)
				 ---aiObj:ActiveSpawner(505,true) ---激活安全区11
				 off11 = 1
			     aiObj:CreateTimer(42,180, 1, false, 0)	--- 创建42号定时器（用于激活预告区域、设置场景参数1为11）
				 aiObj:CreateTimer(43,360, 1, false, 0)	--- 创建43号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的11区普通矿）
				 aiObj:CreateTimer(44,420, 1, false, 0)	--- 创建44号定时器（用于激活11区预告区域、激活P3的11区特殊矿）
				 aiObj:CreateTimer(65,598, 1, false, 0)	--- 创建65号定时器（用于关闭安全区11）
				 aiObj:CreateTimer(45,600, 1, false, 0)	--- 创建45号定时器（用于激活11区伤害区域）
			 end
			 if rand > 84 and rand <= 92 and off12 == 0 then
                 aiObj:SetSceneData(1,12)
				 ---aiObj:Say("场景参数1为12，12区为安全区！",2)
				 ---aiObj:ActiveSpawner(506,true) ---激活安全区12
				 off12 = 1
			     aiObj:CreateTimer(46,180, 1, false, 0)	--- 创建46号定时器（用于激活预告区域、设置场景参数1为12）
				 aiObj:CreateTimer(47,360, 1, false, 0)	--- 创建47号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的12区普通矿）
				 aiObj:CreateTimer(48,420, 1, false, 0)	--- 创建48号定时器（用于激活12区预告区域、激活P3的12区特殊矿）
				 aiObj:CreateTimer(66,598, 1, false, 0)	--- 创建66号定时器（用于关闭安全区12）
				 aiObj:CreateTimer(49,600, 1, false, 0)	--- 创建49号定时器（用于激活12区伤害区域）
			 end
			 if rand > 92 and rand <= 100 and off13 == 0 then
                 aiObj:SetSceneData(1,13)
				 ---aiObj:Say("场景参数1为13，13区为安全区！",2)
				 ---aiObj:ActiveSpawner(507,true) ---激活安全区13
				 off13 = 1
			     aiObj:CreateTimer(50,180, 1, false, 0)	--- 创建50号定时器（用于激活预告区域、设置场景参数1为13）
				 aiObj:CreateTimer(51,360, 1, false, 0)	--- 创建51号定时器（用于关闭预告区域、激活安全区、激活伤害区域、关闭P1矿、激活P2的13区普通矿）
				 aiObj:CreateTimer(52,420, 1, false, 0)	--- 创建52号定时器（用于激活13区预告区域、激活P3的13区特殊矿）
				 aiObj:CreateTimer(67,598, 1, false, 0)	--- 创建67号定时器（用于关闭安全区13）
				 aiObj:CreateTimer(53,600, 1, false, 0)	--- 创建53号定时器（用于激活13区伤害区域）
			 end
         end
--------------------------------------------------------------------
		 if timerid == 2 then  ---1区为最后安全区
             aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,1)
         end
		 if timerid == 3 then  ---1区为最后安全区
		     aiObj:ActiveSpawner(495,true) ---激活安全区1
		     aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(468,true) ---激活P2的1区普通矿
             aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 4 then  ---1区为最后安全区
			 aiObj:ActiveSpawner(481,true) ---激活P3的1区特殊矿
             aiObj:ActiveSpawner(441,true) ---激活预告区1
         end
		 if timerid == 5 then  ---1区为最后安全区
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
         end
-------------------------------------------------------------------------
		 if timerid == 6 then  ---2区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,2)
         end
		 if timerid == 7 then  ---2区为最后安全区
		     aiObj:ActiveSpawner(496,true) ---激活安全区2
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(469,true) ---激活P2的2区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 8 then  ---2区为最后安全区
			 aiObj:ActiveSpawner(482,true) ---激活P3的2区特殊矿
             aiObj:ActiveSpawner(442,true) ---激活预告区2
         end
		 if timerid == 9 then  ---2区为最后安全区
             aiObj:ActiveSpawner(455,true) ---激活伤害区2
         end
-------------------------------------------------------------------------
		 if timerid == 10 then  ---3区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,3)
         end
		 if timerid == 11 then  ---3区为最后安全区
		     aiObj:ActiveSpawner(497,true) ---激活安全区3
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(470,true) ---激活P2的3区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 12 then  ---3区为最后安全区
			 aiObj:ActiveSpawner(483,true) ---激活P3的3区特殊矿
             aiObj:ActiveSpawner(443,true) ---激活预告区3
         end
		 if timerid == 13 then  ---3区为最后安全区
             aiObj:ActiveSpawner(456,true) ---激活伤害区3
         end
-------------------------------------------------------------------------
		 if timerid == 14 then  ---4区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,4)
         end
		 if timerid == 15 then  ---4区为最后安全区
		     aiObj:ActiveSpawner(498,true) ---激活安全区4
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(471,true) ---激活P2的4区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 16 then  ---4区为最后安全区
			 aiObj:ActiveSpawner(484,true) ---激活P3的4区特殊矿
             aiObj:ActiveSpawner(444,true) ---激活预告区4
         end
		 if timerid == 17 then  ---4区为最后安全区
             aiObj:ActiveSpawner(457,true) ---激活伤害区4
         end
-------------------------------------------------------------------------
		 if timerid == 18 then  ---5区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,5)
         end
		 if timerid == 19 then  ---5区为最后安全区
		     aiObj:ActiveSpawner(499,true) ---激活安全区5
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(472,true) ---激活P2的5区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 20 then  ---5区为最后安全区
			 aiObj:ActiveSpawner(485,true) ---激活P3的5区特殊矿
             aiObj:ActiveSpawner(445,true) ---激活预告区5
         end
		 if timerid == 21 then  ---5区为最后安全区
             aiObj:ActiveSpawner(458,true) ---激活伤害区5
         end
-------------------------------------------------------------------------
		 if timerid == 22 then  ---6区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,6)
         end
		 if timerid == 23 then  ---6区为最后安全区
	         aiObj:ActiveSpawner(500,true) ---激活安全区6
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(473,true) ---激活P2的6区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 24 then  ---6区为最后安全区
			 aiObj:ActiveSpawner(486,true) ---激活P3的6区特殊矿
             aiObj:ActiveSpawner(446,true) ---激活预告区6
         end
		 if timerid == 25 then  ---6区为最后安全区
             aiObj:ActiveSpawner(459,true) ---激活伤害区6
         end
-------------------------------------------------------------------------
		 if timerid == 26 then  ---7区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,7)
         end
		 if timerid == 27 then  ---7区为最后安全区
		     aiObj:ActiveSpawner(501,true) ---激活安全区7
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(474,true) ---激活P2的7区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 28 then  ---7区为最后安全区
			 aiObj:ActiveSpawner(487,true) ---激活P3的7区特殊矿
             aiObj:ActiveSpawner(447,true) ---激活预告区7
         end
		 if timerid == 29 then  ---7区为最后安全区
             aiObj:ActiveSpawner(460,true) ---激活伤害区7
         end
-------------------------------------------------------------------------
		 if timerid == 30 then  ---8区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,8)
         end
		 if timerid == 31 then  ---8区为最后安全区
		     aiObj:ActiveSpawner(502,true) ---激活安全区8
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(475,true) ---激活P2的8区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 32 then  ---8区为最后安全区
			 aiObj:ActiveSpawner(488,true) ---激活P3的8区特殊矿
             aiObj:ActiveSpawner(448,true) ---激活预告区8
         end
		 if timerid == 33 then  ---8区为最后安全区
             aiObj:ActiveSpawner(461,true) ---激活伤害区8
         end
-------------------------------------------------------------------------
		 if timerid == 34 then  ---9区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,9)
         end
		 if timerid == 35 then  ---9区为最后安全区
		     aiObj:ActiveSpawner(503,true) ---激活安全区9
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(476,true) ---激活P2的9区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 36 then  ---9区为最后安全区
			 aiObj:ActiveSpawner(489,true) ---激活P3的9区特殊矿
             aiObj:ActiveSpawner(449,true) ---激活预告区9
         end
		 if timerid == 37 then  ---9区为最后安全区
             aiObj:ActiveSpawner(462,true) ---激活伤害区9
         end
-------------------------------------------------------------------------
		 if timerid == 38 then  ---10区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,10)
         end
		 if timerid == 39 then  ---10区为最后安全区
		     aiObj:ActiveSpawner(504,true) ---激活安全区10
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(477,true) ---激活P2的10区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 40 then  ---10区为最后安全区
			 aiObj:ActiveSpawner(490,true) ---激活P3的10区特殊矿
             aiObj:ActiveSpawner(450,true) ---激活预告区10
         end
		 if timerid == 41 then  ---10区为最后安全区
             aiObj:ActiveSpawner(463,true) ---激活伤害区10
         end
-------------------------------------------------------------------------
		 if timerid == 42 then  ---11区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,11)
         end
		 if timerid == 43 then  ---11区为最后安全区
		     aiObj:ActiveSpawner(505,true) ---激活安全区11
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(478,true) ---激活P2的11区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 44 then  ---11区为最后安全区
			 aiObj:ActiveSpawner(491,true) ---激活P3的11区特殊矿
             aiObj:ActiveSpawner(451,true) ---激活预告区11
         end
		 if timerid == 45 then  ---11区为最后安全区
             aiObj:ActiveSpawner(464,true) ---激活伤害区11
         end
-------------------------------------------------------------------------
		 if timerid == 46 then  ---12区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(453,true) ---激活预告区13
			 ---aiObj:SetSceneData(1,12)
         end
		 if timerid == 47 then  ---12区为最后安全区
		     aiObj:ActiveSpawner(506,true) ---激活安全区12
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(453,false) ---关闭预告区13
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(479,true) ---激活P2的12区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 48 then  ---12区为最后安全区
			 aiObj:ActiveSpawner(492,true) ---激活P3的12区特殊矿
             aiObj:ActiveSpawner(452,true) ---激活预告区12
         end
		 if timerid == 49 then  ---12区为最后安全区
             aiObj:ActiveSpawner(465,true) ---激活伤害区12
         end
-------------------------------------------------------------------------
		 if timerid == 50 then  ---13区为最后安全区
             aiObj:ActiveSpawner(441,true) ---激活预告区1
			 aiObj:ActiveSpawner(442,true) ---激活预告区2
			 aiObj:ActiveSpawner(443,true) ---激活预告区3
			 aiObj:ActiveSpawner(444,true) ---激活预告区4
			 aiObj:ActiveSpawner(445,true) ---激活预告区5
			 aiObj:ActiveSpawner(446,true) ---激活预告区6
			 aiObj:ActiveSpawner(447,true) ---激活预告区7
			 aiObj:ActiveSpawner(448,true) ---激活预告区8
			 aiObj:ActiveSpawner(449,true) ---激活预告区9
			 aiObj:ActiveSpawner(450,true) ---激活预告区10
			 aiObj:ActiveSpawner(451,true) ---激活预告区11
			 aiObj:ActiveSpawner(452,true) ---激活预告区12
			 ---aiObj:SetSceneData(1,13)
         end
		 if timerid == 51 then  ---13区为最后安全区
		     aiObj:ActiveSpawner(507,true) ---激活安全区13
		     aiObj:ActiveSpawner(441,false) ---关闭预告区1
			 aiObj:ActiveSpawner(442,false) ---关闭预告区2
			 aiObj:ActiveSpawner(443,false) ---关闭预告区3
			 aiObj:ActiveSpawner(444,false) ---关闭预告区4
			 aiObj:ActiveSpawner(445,false) ---关闭预告区5
			 aiObj:ActiveSpawner(446,false) ---关闭预告区6
			 aiObj:ActiveSpawner(447,false) ---关闭预告区7
			 aiObj:ActiveSpawner(448,false) ---关闭预告区8
			 aiObj:ActiveSpawner(449,false) ---关闭预告区9
			 aiObj:ActiveSpawner(450,false) ---关闭预告区10
			 aiObj:ActiveSpawner(451,false) ---关闭预告区11
			 aiObj:ActiveSpawner(452,false) ---关闭预告区12
			 aiObj:ActiveSpawner(467,false) ---关闭P1矿
			 aiObj:ActiveSpawner(480,true) ---激活P2的13区普通矿
             aiObj:ActiveSpawner(454,true) ---激活伤害区1
			 aiObj:ActiveSpawner(455,true) ---激活伤害区2
			 aiObj:ActiveSpawner(456,true) ---激活伤害区3
			 aiObj:ActiveSpawner(457,true) ---激活伤害区4
			 aiObj:ActiveSpawner(458,true) ---激活伤害区5
			 aiObj:ActiveSpawner(459,true) ---激活伤害区6
			 aiObj:ActiveSpawner(460,true) ---激活伤害区7
			 aiObj:ActiveSpawner(461,true) ---激活伤害区8
			 aiObj:ActiveSpawner(462,true) ---激活伤害区9
			 aiObj:ActiveSpawner(463,true) ---激活伤害区10
			 aiObj:ActiveSpawner(464,true) ---激活伤害区11
			 aiObj:ActiveSpawner(465,true) ---激活伤害区12
         end
		 if timerid == 52 then  ---13区为最后安全区
			 aiObj:ActiveSpawner(493,true) ---激活P3的13区特殊矿
             aiObj:ActiveSpawner(453,true) ---激活预告区13
         end
		 if timerid == 53 then  ---13区为最后安全区
             aiObj:ActiveSpawner(466,true) ---激活伤害区13
         end
		 if timerid == 54 then  ---用于激活BOSS们
             aiObj:ActiveSpawner(494,true) ---激活BOSS们
         end
		 if timerid == 55 then  ---关闭安全区1
             aiObj:ActiveSpawner(495,false) ---关闭安全区1
         end
		 if timerid == 56 then  ---关闭安全区2
             aiObj:ActiveSpawner(496,false) ---关闭安全区2
         end
		 if timerid == 57 then  ---关闭安全区3
             aiObj:ActiveSpawner(497,false) ---关闭安全区3
         end
		 if timerid == 58 then  ---关闭安全区4
             aiObj:ActiveSpawner(498,false) ---关闭安全区4
         end
		 if timerid == 59 then  ---关闭安全区5
             aiObj:ActiveSpawner(499,false) ---关闭安全区5
         end
		 if timerid == 60 then  ---关闭安全区6
             aiObj:ActiveSpawner(500,false) ---关闭安全区6
         end
		 if timerid == 61 then  ---关闭安全区7
             aiObj:ActiveSpawner(501,false) ---关闭安全区7
         end
		 if timerid == 62 then  ---关闭安全区8
             aiObj:ActiveSpawner(502,false) ---关闭安全区8
         end
		 if timerid == 63 then  ---关闭安全区9
             aiObj:ActiveSpawner(503,false) ---关闭安全区9
         end
		 if timerid == 64 then  ---关闭安全区10
             aiObj:ActiveSpawner(504,false) ---关闭安全区10
         end
		 if timerid == 65 then  ---关闭安全区11
             aiObj:ActiveSpawner(505,false) ---关闭安全区11
         end
		 if timerid == 66 then  ---关闭安全区12
             aiObj:ActiveSpawner(506,false) ---关闭安全区12
         end
		 if timerid == 67 then  ---关闭安全区13
             aiObj:ActiveSpawner(507,false) ---关闭安全区13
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
