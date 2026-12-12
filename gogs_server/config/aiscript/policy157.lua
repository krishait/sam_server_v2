--[[
	创建人：田明东
	用途：自由之都紧急事件总控怪（其实就是费恩）
]]--

local checktime = 5 --- 时间检查时间间隔
local off1 = 0 --- 开关
local off2 = 0 --- 开关
local off3 = 0 --- 开关
local off4 = 0 --- 开关
local off5 = 0 --- 开关
local off6 = 0 --- 结婚开关1
local off7 = 0 --- 结婚开关2
local off8 = 0 --- 结婚开关3
local off9 = 0 --- 结婚开关4
local off10 = 0 --- 结婚开关5
local off11 = 0 --- 结婚开关6
local off12 = 0 --- 结婚开关7
local off13 = 0 --- 结婚开关8
local off14 = 0 --- 结婚开关9
local off15 = 0 --- 结婚开关10
local state = 0 ---刷新标志
local state1= 0 ---大小标志
---local msg = string.format(aiObj:GetString(157, 2),xinlang,xinniang)
			 ---aiObj:Say(msg,2)

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
aiObj:CreateTimer(1,checktime, 0, true, 0)	--- 创建9号定时器（用于定时检测）
aiObj:SetSceneData(101,0)
aiObj:SetSceneData(102,0)
aiObj:SetSceneData(11,0)
aiObj:SetSceneData(12,0)
aiObj:SetSceneData(13,0)
---aiObj:SetGlobalData(1,0)
---aiObj:CreateTimer(12,60, 1, true, 0)	--- 创建12号定时器（用于改变全局变量）
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then
		 local tm = tonumber(os.date("%M"))--获取分钟
		 local th = tonumber(os.date("%H"))--获取小时
		 ---aiObj:Say("时间是"..th,2)
		 ---local Global = aiObj:GetGlobalData(1)
		 local renshu = aiObj:GetOnlineNumber()
		 if th == 18 or th == 22 then
		     ---aiObj:Say("1",2)
		     if tm >= 30 and tm < 45 and off1 == 0 and renshu > 500	then
		         ---aiObj:Say("紧急事件开始啦！！",2)
				 aiObj:SetSceneData(101,0)
				 aiObj:SetSceneData(102,0)
                 aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于激活活动）
			     ---aiObj:CreateTimer(3,3, 1, true, 0)	--- 创建3号定时器（用于费恩说话）
				 aiObj:CreateTimer(4,3, 1, true, 0)	--- 创建4号定时器（用于第一次激活普通球）
				 aiObj:CreateTimer(6,50, 1, true, 0)	--- 创建6号定时器（用于关闭普通球）
				 aiObj:CreateTimer(7,60, 1, true, 0)	--- 创建7号定时器（用于激活双倍1-1）
			     aiObj:CreateTimer(8,72, 1, true, 0)	--- 创建8号定时器（用于激活双倍1-2）
			     aiObj:CreateTimer(9,84, 1, true, 0)	--- 创建9号定时器（用于激活双倍1-3）
			     aiObj:CreateTimer(10,96, 1, true, 0)	--- 创建10号定时器（用于激活双倍1-4）
			     aiObj:CreateTimer(11,108, 1, true, 0)	--- 创建11号定时器（用于激活双倍1-5）
			     aiObj:CreateTimer(12,120, 1, true, 0)	--- 创建12号定时器（用于双倍结束）
			     aiObj:CreateTimer(13,170, 1, true, 0)	--- 创建13号定时器（用于关闭普通球）
			     aiObj:CreateTimer(14,180, 1, true, 0)	--- 创建15号定时器（用于激活双倍2-1）
			     aiObj:CreateTimer(15,192, 1, true, 0)	--- 创建15号定时器（用于激活双倍2-2）
			     aiObj:CreateTimer(16,204, 1, true, 0)	--- 创建16号定时器（用于激活双倍2-3）
			     aiObj:CreateTimer(17,216, 1, true, 0)	--- 创建17号定时器（用于激活双倍2-4）
			     aiObj:CreateTimer(18,228, 1, true, 0)	--- 创建18号定时器（用于激活双倍2-5）
			     aiObj:CreateTimer(19,240, 1, true, 0)	--- 创建19号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(20,252, 1, true, 0)	--- 创建20号定时器（用于激活最终高分2）
			     aiObj:CreateTimer(21,264, 1, true, 0)	--- 创建21号定时器（用于激活最终高分3）
			     aiObj:CreateTimer(22,276, 1, true, 0)	--- 创建22号定时器（用于激活最终高分4）
			     aiObj:CreateTimer(23,288, 1, true, 0)	--- 创建23号定时器（用于激活最终高分5）
			     aiObj:CreateTimer(24,300, 1, true, 0)	--- 创建24号定时器（用于高分结束）
			     aiObj:CreateTimer(25,350, 1, true, 0)	--- 创建25号定时器（用于关闭普通球）
			     aiObj:CreateTimer(26,360, 1, true, 0)	--- 创建26号定时器（用于激活双倍1-1）
			     aiObj:CreateTimer(27,372, 1, true, 0)	--- 创建27号定时器（用于激活双倍1-2）
			     aiObj:CreateTimer(28,384, 1, true, 0)	--- 创建28号定时器（用于激活双倍1-3）
			     aiObj:CreateTimer(29,396, 1, true, 0)	--- 创建29号定时器（用于激活双倍1-4）
			     aiObj:CreateTimer(30,408, 1, true, 0)	--- 创建30号定时器（用于激活双倍1-5）
			     aiObj:CreateTimer(31,420, 1, true, 0)	--- 创建31号定时器（用于双倍结束）
			     aiObj:CreateTimer(32,470, 1, true, 0)	--- 创建32号定时器（用于关闭普通球）
			     aiObj:CreateTimer(33,480, 1, true, 0)	--- 创建33号定时器（用于激活双倍2-1）
			     aiObj:CreateTimer(34,492, 1, true, 0)	--- 创建34号定时器（用于激活双倍2-2）
			     aiObj:CreateTimer(35,504, 1, true, 0)	--- 创建35号定时器（用于激活双倍2-3）
			     aiObj:CreateTimer(36,516, 1, true, 0)	--- 创建36号定时器（用于激活双倍2-4）
			     aiObj:CreateTimer(37,528, 1, true, 0)	--- 创建37号定时器（用于激活双倍2-5）
			     aiObj:CreateTimer(38,540, 1, true, 0)	--- 创建38号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(39,552, 1, true, 0)	--- 创建39号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(40,564, 1, true, 0)	--- 创建40号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(41,576, 1, true, 0)	--- 创建41号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(42,588, 1, true, 0)	--- 创建42号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(43,600, 1, true, 0)	--- 创建43号定时器（用于双倍结束）（活动还有5分钟关闭）
			     aiObj:CreateTimer(44,650, 1, true, 0)	--- 创建44号定时器（用于关闭普通球）
			     aiObj:CreateTimer(45,660, 1, true, 0)	--- 创建45号定时器（用于激活双倍1-1）
			     aiObj:CreateTimer(46,672, 1, true, 0)	--- 创建46号定时器（用于激活双倍1-2）
			     aiObj:CreateTimer(47,684, 1, true, 0)	--- 创建47号定时器（用于激活双倍1-3）
			     aiObj:CreateTimer(48,696, 1, true, 0)	--- 创建48号定时器（用于激活双倍1-4）
			     aiObj:CreateTimer(49,708, 1, true, 0)	--- 创建49号定时器（用于激活双倍1-5）
			     aiObj:CreateTimer(50,720, 1, true, 0)	--- 创建50号定时器（用于双倍结束）（活动还有3分钟关闭）
			     aiObj:CreateTimer(51,770, 1, true, 0)	--- 创建51号定时器（用于关闭普通球）
			     aiObj:CreateTimer(52,780, 1, true, 0)	--- 创建52号定时器（用于激活双倍2-1）
			     aiObj:CreateTimer(53,792, 1, true, 0)	--- 创建53号定时器（用于激活双倍2-2）
			     aiObj:CreateTimer(54,804, 1, true, 0)	--- 创建54号定时器（用于激活双倍2-3）
			     aiObj:CreateTimer(55,816, 1, true, 0)	--- 创建55号定时器（用于激活双倍2-4）
			     aiObj:CreateTimer(56,828, 1, true, 0)	--- 创建56号定时器（用于激活双倍2-5）
				 aiObj:CreateTimer(57,840, 1, true, 0)	--- 创建57号定时器（用于激活最终高分1）（活动还有1分钟关闭）
			     aiObj:CreateTimer(58,852, 1, true, 0)	--- 创建58号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(59,864, 1, true, 0)	--- 创建59号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(60,876, 1, true, 0)	--- 创建60号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(61,888, 1, true, 0)	--- 创建61号定时器（用于激活最终高分1）
			     off1 = 1
			     off2 = 0
				 off3 = 0
				 off4 = 0
				 off5 = 0
             end
			 if tm >= 30 and tm < 45 and off1 == 0 and renshu <= 500	then
		         ---aiObj:Say("紧急事件开始啦！！",2)
				 aiObj:SetSceneData(101,0)
				 aiObj:SetSceneData(102,0)
                 aiObj:CreateTimer(63,1, 1, true, 0)	--- 创建63号定时器（用于激活活动）
			     ---aiObj:CreateTimer(3,3, 1, true, 0)	--- 创建3号定时器（用于费恩说话）
				 aiObj:CreateTimer(4,3, 1, true, 0)	--- 创建4号定时器（用于第一次激活普通球）
				 aiObj:CreateTimer(6,50, 1, true, 0)	--- 创建6号定时器（用于关闭普通球）
				 aiObj:CreateTimer(7,60, 1, true, 0)	--- 创建7号定时器（用于激活双倍1-1）
			     aiObj:CreateTimer(8,72, 1, true, 0)	--- 创建8号定时器（用于激活双倍1-2）
			     aiObj:CreateTimer(9,84, 1, true, 0)	--- 创建9号定时器（用于激活双倍1-3）
			     aiObj:CreateTimer(10,96, 1, true, 0)	--- 创建10号定时器（用于激活双倍1-4）
			     aiObj:CreateTimer(11,108, 1, true, 0)	--- 创建11号定时器（用于激活双倍1-5）
			     aiObj:CreateTimer(12,120, 1, true, 0)	--- 创建12号定时器（用于双倍结束）
			     aiObj:CreateTimer(13,170, 1, true, 0)	--- 创建13号定时器（用于关闭普通球）
			     aiObj:CreateTimer(14,180, 1, true, 0)	--- 创建15号定时器（用于激活双倍2-1）
			     aiObj:CreateTimer(15,192, 1, true, 0)	--- 创建15号定时器（用于激活双倍2-2）
			     aiObj:CreateTimer(16,204, 1, true, 0)	--- 创建16号定时器（用于激活双倍2-3）
			     aiObj:CreateTimer(17,216, 1, true, 0)	--- 创建17号定时器（用于激活双倍2-4）
			     aiObj:CreateTimer(18,228, 1, true, 0)	--- 创建18号定时器（用于激活双倍2-5）
			     aiObj:CreateTimer(19,240, 1, true, 0)	--- 创建19号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(20,252, 1, true, 0)	--- 创建20号定时器（用于激活最终高分2）
			     aiObj:CreateTimer(21,264, 1, true, 0)	--- 创建21号定时器（用于激活最终高分3）
			     aiObj:CreateTimer(22,276, 1, true, 0)	--- 创建22号定时器（用于激活最终高分4）
			     aiObj:CreateTimer(23,288, 1, true, 0)	--- 创建23号定时器（用于激活最终高分5）
			     aiObj:CreateTimer(24,300, 1, true, 0)	--- 创建24号定时器（用于高分结束）
			     aiObj:CreateTimer(25,350, 1, true, 0)	--- 创建25号定时器（用于关闭普通球）
			     aiObj:CreateTimer(26,360, 1, true, 0)	--- 创建26号定时器（用于激活双倍1-1）
			     aiObj:CreateTimer(27,372, 1, true, 0)	--- 创建27号定时器（用于激活双倍1-2）
			     aiObj:CreateTimer(28,384, 1, true, 0)	--- 创建28号定时器（用于激活双倍1-3）
			     aiObj:CreateTimer(29,396, 1, true, 0)	--- 创建29号定时器（用于激活双倍1-4）
			     aiObj:CreateTimer(30,408, 1, true, 0)	--- 创建30号定时器（用于激活双倍1-5）
			     aiObj:CreateTimer(31,420, 1, true, 0)	--- 创建31号定时器（用于双倍结束）
			     aiObj:CreateTimer(32,470, 1, true, 0)	--- 创建32号定时器（用于关闭普通球）
			     aiObj:CreateTimer(33,480, 1, true, 0)	--- 创建33号定时器（用于激活双倍2-1）
			     aiObj:CreateTimer(34,492, 1, true, 0)	--- 创建34号定时器（用于激活双倍2-2）
			     aiObj:CreateTimer(35,504, 1, true, 0)	--- 创建35号定时器（用于激活双倍2-3）
			     aiObj:CreateTimer(36,516, 1, true, 0)	--- 创建36号定时器（用于激活双倍2-4）
			     aiObj:CreateTimer(37,528, 1, true, 0)	--- 创建37号定时器（用于激活双倍2-5）
			     aiObj:CreateTimer(38,540, 1, true, 0)	--- 创建38号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(39,552, 1, true, 0)	--- 创建39号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(40,564, 1, true, 0)	--- 创建40号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(41,576, 1, true, 0)	--- 创建41号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(42,588, 1, true, 0)	--- 创建42号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(43,600, 1, true, 0)	--- 创建43号定时器（用于双倍结束）（活动还有5分钟关闭）
			     aiObj:CreateTimer(44,650, 1, true, 0)	--- 创建44号定时器（用于关闭普通球）
			     aiObj:CreateTimer(45,660, 1, true, 0)	--- 创建45号定时器（用于激活双倍1-1）
			     aiObj:CreateTimer(46,672, 1, true, 0)	--- 创建46号定时器（用于激活双倍1-2）
			     aiObj:CreateTimer(47,684, 1, true, 0)	--- 创建47号定时器（用于激活双倍1-3）
			     aiObj:CreateTimer(48,696, 1, true, 0)	--- 创建48号定时器（用于激活双倍1-4）
			     aiObj:CreateTimer(49,708, 1, true, 0)	--- 创建49号定时器（用于激活双倍1-5）
			     aiObj:CreateTimer(50,720, 1, true, 0)	--- 创建50号定时器（用于双倍结束）（活动还有3分钟关闭）
			     aiObj:CreateTimer(51,770, 1, true, 0)	--- 创建51号定时器（用于关闭普通球）
			     aiObj:CreateTimer(52,780, 1, true, 0)	--- 创建52号定时器（用于激活双倍2-1）
			     aiObj:CreateTimer(53,792, 1, true, 0)	--- 创建53号定时器（用于激活双倍2-2）
			     aiObj:CreateTimer(54,804, 1, true, 0)	--- 创建54号定时器（用于激活双倍2-3）
			     aiObj:CreateTimer(55,816, 1, true, 0)	--- 创建55号定时器（用于激活双倍2-4）
			     aiObj:CreateTimer(56,828, 1, true, 0)	--- 创建56号定时器（用于激活双倍2-5）
				 aiObj:CreateTimer(57,840, 1, true, 0)	--- 创建57号定时器（用于激活最终高分1）（活动还有1分钟关闭）
			     aiObj:CreateTimer(58,852, 1, true, 0)	--- 创建58号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(59,864, 1, true, 0)	--- 创建59号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(60,876, 1, true, 0)	--- 创建60号定时器（用于激活最终高分1）
			     aiObj:CreateTimer(61,888, 1, true, 0)	--- 创建61号定时器（用于激活最终高分1）
			     off1 = 1
			     off2 = 0
				 off3 = 0
				 off4 = 0
				 off5 = 0
             end
		     if tm >= 00 and tm < 30 and off2 == 0 then
		         ---aiObj:Say("紧急事件关闭啦！！",2)
	             aiObj:CreateTimer(62,1, 1, true, 0)	--- 创建62号定时器（用于关闭活动）
			     off2 = 1
				 off1 = 0
             end
			 if tm >= 45 and tm < 60 and off5 == 0 then
		         ---aiObj:Say("紧急事件关闭啦！！",2)
	             aiObj:CreateTimer(62,1, 1, true, 0)	--- 创建62号定时器（用于关闭活动）
			     off5 = 1
				 off1 = 0
             end

		 end
		 if th == 00 or th == 01 or th == 02 or th == 03 or th == 04 or th == 05 or th == 06 or th == 07 or th == 08 or th == 09 or th == 10 or th == 11 or th == 12 or th == 13 or th == 14 or th == 15 or th == 16 or th == 17 or th == 19 or th == 20 or th == 21 or th == 23 or th == 24 then
		     if off3 == 0 then
			     ---aiObj:Say("紧急事件关闭啦！！",2)
			     aiObj:CreateTimer(62,1, 1, true, 0)	--- 创建62号定时器（用于关闭活动）
				 off3 = 1
				 off1 = 0
			 end
		 end
		 ---任务完成，活动关闭
		 if aiObj:GetSceneData(102) >= 2000 and state1 ==1 and off4 == 0 then
			 aiObj:CreateTimer(62,1, 1, true, 0)	--- 创建62号定时器（用于关闭活动）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off4 = 1
			 state1 = 0
		 end
		 if aiObj:GetSceneData(102) >= 1000 and state1 ==2 and off4 == 0 then
			 aiObj:CreateTimer(62,1, 1, true, 0)	--- 创建62号定时器（用于关闭活动）
			 aiObj:SetGlobalData(1,100)---让指引任务失败
			 off4 = 1
			 state1 = 0
		 end

		 ---结婚
		 local ServerID = aiObj:ServerID()
		 if ServerID == 1 and aiObj:GetSceneData(11) == 1 and off6 == 0 then
		     local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 3).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 5),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 ---aiObj:Say(aiObj:GetString(158, 2),1,1) ---"赤红之炎被激活了，快点去它旁边充能！"
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(139,60, 2, true, 0)	--- 创建139号定时器（用于喊话）
			 aiObj:CreateTimer(64,60, 1, true, 0)	--- 创建64号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(65,120, 1, true, 0)	--- 创建65号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(66,180, 1, true, 0)	--- 创建66号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(67,240, 1, true, 0)	--- 创建67号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(68,260, 1, true, 0)	--- 创建68号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(69,900, 1, true, 0)	--- 创建69号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(70,960, 1, true, 0)	--- 创建70号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(129,1800, 1, true, 0)	--- 创建129号定时器（用于关闭并重置活动）
			 off6 = 1
		 end
		 if ServerID == 1 and aiObj:GetSceneData(11) == 2 and off7 == 0 then
		     local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 4).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 6),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(549,true) ---激活矿物高级第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(560,true) ---激活高级装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(140,60, 2, true, 0)	--- 创建140号定时器（用于喊话）
			 aiObj:CreateTimer(64,60, 1, true, 0)	--- 创建64号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(71,60, 1, true, 0)	--- 创建71号定时器（用于开启第2波豪华矿）
			 aiObj:CreateTimer(65,120, 1, true, 0)	--- 创建65号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(72,120, 1, true, 0)	--- 创建72号定时器（用于开启第3波豪华矿）
			 aiObj:CreateTimer(66,180, 1, true, 0)	--- 创建66号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(73,180, 1, true, 0)	--- 创建73号定时器（用于开启第4波豪华矿）
			 aiObj:CreateTimer(67,240, 1, true, 0)	--- 创建67号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(74,240, 1, true, 0)	--- 创建74号定时器（用于开启第5波豪华矿）
			 aiObj:CreateTimer(68,260, 1, true, 0)	--- 创建68号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(75,260, 1, true, 0)	--- 创建75号定时器（用于开启第6波豪华矿）
			 aiObj:CreateTimer(69,900, 1, true, 0)	--- 创建69号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(70,960, 1, true, 0)	--- 创建70号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(76,960, 1, true, 0)	--- 创建76号定时器（用于开启第8波豪华矿）
			 aiObj:CreateTimer(130,1800, 1, true, 0)	--- 创建130号定时器（用于关闭并重置活动）
			 off7 = 1
		 end
		 if ServerID == 2 and aiObj:GetSceneData(11) == 1 and off8 == 0 then
		     local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 5).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 7),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(141,60, 2, true, 0)	--- 创建141号定时器（用于喊话）
			 aiObj:CreateTimer(77,60, 1, true, 0)	--- 创建64号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(78,60, 1, true, 0)	--- 创建65号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(79,120, 1, true, 0)	--- 创建66号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(80,120, 1, true, 0)	--- 创建67号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(81,180, 1, true, 0)	--- 创建68号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(82,900, 1, true, 0)	--- 创建69号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(83,960, 1, true, 0)	--- 创建70号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(131,1800, 1, true, 0)	--- 创建131号定时器（用于关闭并重置活动）
			 ---aiObj:CreateTimer(71,300, 1, true, 0)	--- 创建71号定时器（用于开启第9波普通矿）
			 ---aiObj:CreateTimer(72,360, 1, true, 0)	--- 创建72号定时器（用于开启第10波普通矿）
			 off8 = 1
		 end
		 if ServerID == 2 and aiObj:GetSceneData(11) == 2 and off9 == 0 then
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 6).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 8),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(549,true) ---激活矿物高级第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(560,true) ---激活高级装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(142,60, 2, true, 0)	--- 创建142号定时器（用于喊话）
			 aiObj:CreateTimer(77,60, 1, true, 0)	--- 创建77号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(84,60, 1, true, 0)	--- 创建84号定时器（用于开启第2波豪华矿）
			 aiObj:CreateTimer(78,120, 1, true, 0)	--- 创建78号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(85,120, 1, true, 0)	--- 创建85号定时器（用于开启第3波豪华矿）
			 aiObj:CreateTimer(79,180, 1, true, 0)	--- 创建79号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(86,180, 1, true, 0)	--- 创建86号定时器（用于开启第4波豪华矿）
			 aiObj:CreateTimer(80,240, 1, true, 0)	--- 创建80号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(87,240, 1, true, 0)	--- 创建87号定时器（用于开启第5波豪华矿）
			 aiObj:CreateTimer(81,260, 1, true, 0)	--- 创建81号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(88,260, 1, true, 0)	--- 创建88号定时器（用于开启第6波豪华矿）
			 aiObj:CreateTimer(82,900, 1, true, 0)	--- 创建82号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(83,960, 1, true, 0)	--- 创建83号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(89,960, 1, true, 0)	--- 创建89号定时器（用于开启第8波豪华矿）
			 aiObj:CreateTimer(132,1800, 1, true, 0)	--- 创建132号定时器（用于关闭并重置活动）
			 off9 = 1
		 end
		 if ServerID == 3 and aiObj:GetSceneData(11) == 1 and off10 == 0 then
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 7).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 9),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(143,60, 2, true, 0)	--- 创建143号定时器（用于喊话）
			 aiObj:CreateTimer(90,60, 1, true, 0)	--- 创建64号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(91,120, 1, true, 0)	--- 创建65号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(92,180, 1, true, 0)	--- 创建66号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(63,240, 1, true, 0)	--- 创建67号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(94,260, 1, true, 0)	--- 创建68号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(95,900, 1, true, 0)	--- 创建69号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(96,960, 1, true, 0)	--- 创建70号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(133,1800, 1, true, 0)	--- 创建133号定时器（用于关闭并重置活动）
			 ---aiObj:CreateTimer(71,300, 1, true, 0)	--- 创建71号定时器（用于开启第9波普通矿）
			 ---aiObj:CreateTimer(72,360, 1, true, 0)	--- 创建72号定时器（用于开启第10波普通矿）
			 off10 = 1
		 end
		 if ServerID == 3 and aiObj:GetSceneData(11) == 2 and off11 == 0 then
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 8).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 10),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(549,true) ---激活矿物高级第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(560,true) ---激活高级装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(144,60, 2, true, 0)	--- 创建144号定时器（用于喊话）
			 aiObj:CreateTimer(90,60, 1, true, 0)	--- 创建90号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(97,60, 1, true, 0)	--- 创建97号定时器（用于开启第2波豪华矿）
			 aiObj:CreateTimer(91,120, 1, true, 0)	--- 创建91号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(98,120, 1, true, 0)	--- 创建98号定时器（用于开启第3波豪华矿）
			 aiObj:CreateTimer(92,180, 1, true, 0)	--- 创建92号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(99,180, 1, true, 0)	--- 创建99号定时器（用于开启第4波豪华矿）
			 aiObj:CreateTimer(93,240, 1, true, 0)	--- 创建93号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(100,240, 1, true, 0)	--- 创建100号定时器（用于开启第5波豪华矿）
			 aiObj:CreateTimer(94,260, 1, true, 0)	--- 创建94号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(101,260, 1, true, 0)	--- 创建101号定时器（用于开启第6波豪华矿）
			 aiObj:CreateTimer(95,900, 1, true, 0)	--- 创建95号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(96,960, 1, true, 0)	--- 创建96号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(102,960, 1, true, 0)	--- 创建102号定时器（用于开启第8波豪华矿）
			 aiObj:CreateTimer(134,1800, 1, true, 0)	--- 创建134号定时器（用于关闭并重置活动）
			 off11 = 1
		 end
		 if ServerID == 4 and aiObj:GetSceneData(11) == 1 and off12 == 0 then
             local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 9).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 11),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(145,60, 2, true, 0)	--- 创建145号定时器（用于喊话）
			 aiObj:CreateTimer(103,60, 1, true, 0)	--- 创建103号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(104,120, 1, true, 0)	--- 创建104号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(105,180, 1, true, 0)	--- 创建105号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(106,240, 1, true, 0)	--- 创建106号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(107,260, 1, true, 0)	--- 创建107号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(108,900, 1, true, 0)	--- 创建108号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(109,960, 1, true, 0)	--- 创建109号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(135,1800, 1, true, 0)	--- 创建135号定时器（用于关闭并重置活动）
			 ---aiObj:CreateTimer(71,300, 1, true, 0)	--- 创建71号定时器（用于开启第9波普通矿）
			 ---aiObj:CreateTimer(72,360, 1, true, 0)	--- 创建72号定时器（用于开启第10波普通矿）
			 off12 = 1
		 end
		 if ServerID == 4 and aiObj:GetSceneData(11) == 2 and off13 == 0 then
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 10).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 12),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(549,true) ---激活矿物高级第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(560,true) ---激活高级装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(146,60, 2, true, 0)	--- 创建146号定时器（用于喊话）
			 aiObj:CreateTimer(103,60, 1, true, 0)	--- 创建103号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(110,60, 1, true, 0)	--- 创建110号定时器（用于开启第2波豪华矿）
			 aiObj:CreateTimer(104,120, 1, true, 0)	--- 创建104号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(111,120, 1, true, 0)	--- 创建111号定时器（用于开启第3波豪华矿）
			 aiObj:CreateTimer(105,180, 1, true, 0)	--- 创建105号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(112,180, 1, true, 0)	--- 创建112号定时器（用于开启第4波豪华矿）
			 aiObj:CreateTimer(106,240, 1, true, 0)	--- 创建106号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(113,240, 1, true, 0)	--- 创建113号定时器（用于开启第5波豪华矿）
			 aiObj:CreateTimer(107,260, 1, true, 0)	--- 创建107号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(114,260, 1, true, 0)	--- 创建114号定时器（用于开启第6波豪华矿）
			 aiObj:CreateTimer(108,900, 1, true, 0)	--- 创建108号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(109,960, 1, true, 0)	--- 创建109号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(115,960, 1, true, 0)	--- 创建115号定时器（用于开启第8波豪华矿）
			 aiObj:CreateTimer(136,1800, 1, true, 0)	--- 创建136号定时器（用于关闭并重置活动）
			 off13 = 1
		 end
		 if ServerID == 5 and aiObj:GetSceneData(11) == 1 and off14 == 0 then
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 11).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 13),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(147,60, 2, true, 0)	--- 创建147号定时器（用于喊话）
			 aiObj:CreateTimer(116,60, 1, true, 0)	--- 创建116号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(117,120, 1, true, 0)	--- 创建117号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(118,180, 1, true, 0)	--- 创建118号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(119,240, 1, true, 0)	--- 创建119号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(120,260, 1, true, 0)	--- 创建120号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(121,900, 1, true, 0)	--- 创建121号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(122,960, 1, true, 0)	--- 创建122号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(137,1800, 1, true, 0)	--- 创建137号定时器（用于关闭并重置活动）
			 ---aiObj:CreateTimer(71,300, 1, true, 0)	--- 创建71号定时器（用于开启第9波普通矿）
			 ---aiObj:CreateTimer(72,360, 1, true, 0)	--- 创建72号定时器（用于开启第10波普通矿）
			 off14 = 1
		 end
		 if ServerID == 5 and aiObj:GetSceneData(11) == 2 and off15 == 0 then
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 12).. "$param"..Nm.."$param"..Nw,2,false)
			 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 14),2,false)
			 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 15),1,false)
			 aiObj:ActiveSpawner(539,true) ---激活矿物普通第1波
			 aiObj:ActiveSpawner(549,true) ---激活矿物高级第1波
			 aiObj:ActiveSpawner(559,true) ---激活普通装饰
			 aiObj:ActiveSpawner(560,true) ---激活高级装饰
			 aiObj:ActiveSpawner(561,true) ---激活司仪
			 aiObj:ActiveSpawner(571,true) ---激活音乐
			 aiObj:CreateTimer(148,60, 2, true, 0)	--- 创建148号定时器（用于喊话）
			 aiObj:CreateTimer(116,60, 1, true, 0)	--- 创建116号定时器（用于开启第2波普通矿）
			 aiObj:CreateTimer(123,60, 1, true, 0)	--- 创建123号定时器（用于开启第2波豪华矿）
			 aiObj:CreateTimer(117,120, 1, true, 0)	--- 创建117号定时器（用于开启第3波普通矿）
			 aiObj:CreateTimer(124,120, 1, true, 0)	--- 创建124号定时器（用于开启第3波豪华矿）
			 aiObj:CreateTimer(118,180, 1, true, 0)	--- 创建118号定时器（用于开启第4波普通矿）
			 aiObj:CreateTimer(125,180, 1, true, 0)	--- 创建125号定时器（用于开启第4波豪华矿）
			 aiObj:CreateTimer(119,240, 1, true, 0)	--- 创建119号定时器（用于开启第5波普通矿）
			 aiObj:CreateTimer(126,240, 1, true, 0)	--- 创建126号定时器（用于开启第5波豪华矿）
			 aiObj:CreateTimer(120,260, 1, true, 0)	--- 创建120号定时器（用于开启第6波普通矿）
			 aiObj:CreateTimer(127,260, 1, true, 0)	--- 创建127号定时器（用于开启第6波豪华矿）
			 aiObj:CreateTimer(121,900, 1, true, 0)	--- 创建121号定时器（用于开启第7波普通矿）
			 aiObj:CreateTimer(122,960, 1, true, 0)	--- 创建122号定时器（用于开启第8波普通矿）
			 aiObj:CreateTimer(128,960, 1, true, 0)	--- 创建128号定时器（用于开启第8波豪华矿）
			 aiObj:CreateTimer(138,1800, 1, true, 0)	--- 创建138号定时器（用于关闭并重置活动）
			 off15 = 1
		 end
	 end
     if timerid == 2 then
	     ---aiObj:Say("定时器2到了！！",2)
	     local say = aiObj:ServerID()
	     if say == 3 then
			 aiObj:Say(aiObj:GetString(157, 1),2) ---"费恩：又要给属性能量球充能啦，多来点人给我帮忙！\n[F50000]紧急事件开始[FFFFFF][url=<4><><自由之都(31,17.6,-34)><4|0|31|17.6|-34>][u][[00ffff]自由之都(31,-34)[-]][-][/u][/url]"
		 end
            aiObj:ActiveSpawner(284,true) ---激活活动
			aiObj:ActiveSpawner(427,true) ---激活高分活动
			state1 = 1
     end
	 if timerid == 3 then
		 ---aiObj:Say("定时器2到了，露娜说话！！",0)
		 ---aiObj:Say("冒险者们，注意能量球的位置，只有在能量球旁边，才能为它充能哦~~",0,1)
     end
	 if timerid == 4 then
		 ---aiObj:Say("定时器3到了，激活能量球！！",0)
		 local rand = math.random(1,100)  ---定义随机变量
		 if rand < 18  then
		     ---aiObj:Say("赤红之炎被激活了，快点去它旁边充能！",1,1)
			 aiObj:ActiveSpawner(285,true) ---激活赤红之炎
			 aiObj:SetSceneData(101,10)
			 elseif rand >= 18  and rand < 36 then
			         ---aiObj:Say("黄金之光被激活了，快点去它旁边充能！",1,1)
			         aiObj:ActiveSpawner(286,true) ---激活黄金之光
					 aiObj:SetSceneData(101,20)
					 elseif rand >= 36  and rand < 54 then
							 ---aiObj:Say("天蓝之冰被激活了，快点去它旁边充能！",1,1)
			                 aiObj:ActiveSpawner(287,true) ---激活天蓝之冰
							 aiObj:SetSceneData(101,30)
							 elseif rand >= 54  and rand < 72 then
							         ---aiObj:Say("碧绿之风被激活了，快点去它旁边充能！",1,1)
			                         aiObj:ActiveSpawner(288,true) ---激活碧绿之风
									 aiObj:SetSceneData(101,40)
									 elseif rand >= 72  and rand < 90 then
							                 ---aiObj:Say("绛紫之影被激活了，快点去它旁边充能！",1,1)
			                                 aiObj:ActiveSpawner(289,true) ---激活绛紫之影
											 aiObj:SetSceneData(101,50)
											 elseif rand >= 90  then
												     ---aiObj:Say("警报！能量有溢出！能量有溢出！继续充能会引起爆炸！",1,1)
			                                         aiObj:ActiveSpawner(290,true) ---激活双倍矿
											         aiObj:SetSceneData(101,60)
		 end
		 aiObj:CreateTimer(5,12, 0, true, 0)	--- 创建5号定时器（用于之后激活能量球）
     end
	 if timerid == 5 and state == 0 then
		 ---aiObj:Say("定时器4到了，先关闭能量球，再激活能量球！！",0)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(295,false)
		 aiObj:ActiveSpawner(300,false)
		 local rand = math.random(1,100)  ---定义随机变量
		 if rand < 18  then
		     ---aiObj:Say("赤红之炎被激活了，快点去它旁边充能！",1,1)
			 aiObj:ActiveSpawner(285,true) ---激活赤红之炎
			 aiObj:SetSceneData(101,10)
			 elseif rand >= 18  and rand < 36 then
			         ---aiObj:Say("黄金之光被激活了，快点去它旁边充能！",1,1)
			         aiObj:ActiveSpawner(286,true) ---激活黄金之光
					 aiObj:SetSceneData(101,20)
					 elseif rand >= 36  and rand < 54 then
							 ---aiObj:Say("天蓝之冰被激活了，快点去它旁边充能！",1,1)
			                 aiObj:ActiveSpawner(287,true) ---激活天蓝之冰
							 aiObj:SetSceneData(101,30)
							 elseif rand >= 54  and rand < 72 then
							         ---aiObj:Say("碧绿之风被激活了，快点去它旁边充能！",1,1)
			                         aiObj:ActiveSpawner(288,true) ---激活碧绿之风
									 aiObj:SetSceneData(101,40)
									 elseif rand >= 72  and rand < 90 then
							                 ---aiObj:Say("绛紫之影被激活了，快点去它旁边充能！",1,1)
			                                 aiObj:ActiveSpawner(289,true) ---激活绛紫之影
											 aiObj:SetSceneData(101,50)
											 elseif rand >= 90  then
												     ---aiObj:Say("警报！能量有溢出！能量有溢出！继续充能会引起爆炸！",1,1)
			                                         aiObj:ActiveSpawner(290,true) ---激活双倍矿
											         aiObj:SetSceneData(101,60)
		 end
     end
	 if timerid == 6 then
		 ---aiObj:Say("$dialog1169",0,0)
		 state = 1
     end
	 if timerid == 7 then
	     aiObj:SetSceneData(101,70)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(291,true) ---激活双倍1-1
     end
	 if timerid == 8 then
	     aiObj:ActiveSpawner(291,false)
		 aiObj:ActiveSpawner(292,true) ---激活双倍1-2
     end
	 if timerid == 9 then
	     aiObj:ActiveSpawner(292,false)
		 aiObj:ActiveSpawner(293,true) ---激活双倍1-3
     end
	 if timerid == 10 then
	     aiObj:ActiveSpawner(293,false)
		 aiObj:ActiveSpawner(294,true) ---激活双倍1-4
     end
	 if timerid == 11 then
	     aiObj:ActiveSpawner(294,false)
		 aiObj:ActiveSpawner(295,true) ---激活双倍1-5
     end
	 if timerid == 12 then
		 state = 0
     end
	 if timerid == 13 then
	     ---aiObj:Say("$dialog1169",0,0)
		 state = 1
     end
	 if timerid == 14 then
	     aiObj:SetSceneData(101,80)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(296,true) ---激活双倍2-1
     end
	 if timerid == 15 then
	     aiObj:ActiveSpawner(296,false)
		 aiObj:ActiveSpawner(297,true) ---激活双倍2-2
     end
	 if timerid == 16 then
	     aiObj:ActiveSpawner(297,false)
		 aiObj:ActiveSpawner(298,true) ---激活双倍2-3
     end
	 if timerid == 17 then
	     aiObj:ActiveSpawner(298,false)
		 aiObj:ActiveSpawner(299,true) ---激活双倍2-4
     end
	 if timerid == 18 then
	     aiObj:ActiveSpawner(299,false)
		 aiObj:ActiveSpawner(300,true) ---激活双倍2-5
     end
	 if timerid == 19 then
	     aiObj:ActiveSpawner(300,false)
		 aiObj:ActiveSpawner(301,true) ---激活高分1
     end
	 if timerid == 20 then
	     aiObj:ActiveSpawner(301,false)
		 aiObj:ActiveSpawner(302,true) ---激活高分2
     end
	 if timerid == 21 then
	     aiObj:ActiveSpawner(302,false)
		 aiObj:ActiveSpawner(303,true) ---激活高分3
     end
	 if timerid == 22 then
	     aiObj:ActiveSpawner(303,false)
		 aiObj:ActiveSpawner(304,true) ---激活高分4
     end
	 if timerid == 23 then
	     aiObj:ActiveSpawner(304,false)
		 aiObj:ActiveSpawner(305,true) ---激活高分5
     end
	 if timerid == 24 then
		 ---aiObj:Say("$dialog1166",0,0)
		 aiObj:ActiveSpawner(305,false)
		 state = 0
     end
	 if timerid == 25 then
		 ---aiObj:Say("$dialog1169",0,0)
		 state = 1
     end
	 if timerid == 26 then
	     aiObj:SetSceneData(101,70)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(291,true) ---激活双倍1-1
     end
	 if timerid == 27 then
	     aiObj:ActiveSpawner(291,false)
		 aiObj:ActiveSpawner(292,true) ---激活双倍1-2
     end
	 if timerid == 28 then
	     aiObj:ActiveSpawner(292,false)
		 aiObj:ActiveSpawner(293,true) ---激活双倍1-3
     end
	 if timerid == 29 then
	     aiObj:ActiveSpawner(293,false)
		 aiObj:ActiveSpawner(294,true) ---激活双倍1-4
     end
	 if timerid == 30 then
	     aiObj:ActiveSpawner(294,false)
		 aiObj:ActiveSpawner(295,true) ---激活双倍1-5
     end
	 if timerid == 31 then
		 state = 0
     end
	 if timerid == 32 then
	     ---aiObj:Say("$dialog1169",0,0)
		 state = 1
     end
	 if timerid == 33 then
	     aiObj:SetSceneData(101,80)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(296,true) ---激活双倍2-1
     end
	 if timerid == 34 then
	     aiObj:ActiveSpawner(296,false)
		 aiObj:ActiveSpawner(297,true) ---激活双倍2-2
     end
	 if timerid == 35 then
	     aiObj:ActiveSpawner(297,false)
		 aiObj:ActiveSpawner(298,true) ---激活双倍2-3
     end
	 if timerid == 36 then
	     aiObj:ActiveSpawner(298,false)
		 aiObj:ActiveSpawner(299,true) ---激活双倍2-4
     end
	 if timerid == 37 then
	     aiObj:ActiveSpawner(299,false)
		 aiObj:ActiveSpawner(300,true) ---激活双倍2-5
     end
	 if timerid == 38 then
	     aiObj:ActiveSpawner(300,false)
		 aiObj:ActiveSpawner(301,true) ---激活高分1
     end
	 if timerid == 39 then
	     aiObj:ActiveSpawner(301,false)
		 aiObj:ActiveSpawner(302,true) ---激活高分2
     end
	 if timerid == 40 then
	     aiObj:ActiveSpawner(302,false)
		 aiObj:ActiveSpawner(303,true) ---激活高分3
     end
	 if timerid == 41 then
	     aiObj:ActiveSpawner(303,false)
		 aiObj:ActiveSpawner(304,true) ---激活高分4
     end
	 if timerid == 42 then
	     aiObj:ActiveSpawner(304,false)
		 aiObj:ActiveSpawner(305,true) ---激活高分5
     end
	 if timerid == 43 then
		 aiObj:Say("$dialog1166",0,0)
		 state = 0
		 aiObj:ActiveSpawner(305,false)
     end
	 if timerid == 44 then
		 ---aiObj:Say("$dialog1169",0,0)
		 state = 1
     end
	 if timerid == 45 then
	     aiObj:SetSceneData(101,70)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(291,true) ---激活双倍1-1
     end
	 if timerid == 46 then
	     aiObj:ActiveSpawner(291,false)
		 aiObj:ActiveSpawner(292,true) ---激活双倍1-2
     end
	 if timerid == 47 then
	     aiObj:ActiveSpawner(292,false)
		 aiObj:ActiveSpawner(293,true) ---激活双倍1-3
     end
	 if timerid == 48 then
	     aiObj:ActiveSpawner(293,false)
		 aiObj:ActiveSpawner(294,true) ---激活双倍1-4
     end
	 if timerid == 49 then
	     aiObj:ActiveSpawner(294,false)
		 aiObj:ActiveSpawner(295,true) ---激活双倍1-5
     end
	 if timerid == 50 then
	     aiObj:Say("$dialog1167",0,0)
		 state = 0
     end
	 if timerid == 51 then
	     ---aiObj:Say("$dialog1169",0,0)
		 state = 1
     end
	 if timerid == 52 then
	     aiObj:SetSceneData(101,80)
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false) ---关闭双倍矿
		 aiObj:ActiveSpawner(296,true) ---激活双倍2-1
     end
	 if timerid == 53 then
	     aiObj:ActiveSpawner(296,false)
		 aiObj:ActiveSpawner(297,true) ---激活双倍2-2
     end
	 if timerid == 54 then
	     aiObj:ActiveSpawner(297,false)
		 aiObj:ActiveSpawner(298,true) ---激活双倍2-3
     end
	 if timerid == 55 then
	     aiObj:ActiveSpawner(298,false)
		 aiObj:ActiveSpawner(299,true) ---激活双倍2-4
     end
	 if timerid == 56 then
	     aiObj:ActiveSpawner(299,false)
		 aiObj:ActiveSpawner(300,true) ---激活双倍2-5
     end
	 if timerid == 57 then
	     aiObj:ActiveSpawner(300,false)
		 aiObj:ActiveSpawner(301,true) ---激活高分1
		 aiObj:Say("$dialog1168",0,0)
     end
	 if timerid == 58 then
	     aiObj:ActiveSpawner(301,false)
		 aiObj:ActiveSpawner(302,true) ---激活高分2
     end
	 if timerid == 59 then
	     aiObj:ActiveSpawner(302,false)
		 aiObj:ActiveSpawner(303,true) ---激活高分3
     end
	 if timerid == 60 then
	     aiObj:ActiveSpawner(303,false)
		 aiObj:ActiveSpawner(304,true) ---激活高分4
     end
	 if timerid == 61 then
	     aiObj:ActiveSpawner(304,false)
		 aiObj:ActiveSpawner(305,true) ---激活高分5
     end
	 if timerid == 62 then
	       ---aiObj:Say("定时器62到了，关闭活动！！",0)
		 aiObj:RemoveTimer(2)
		 aiObj:RemoveTimer(3)
		 aiObj:RemoveTimer(4)
		 aiObj:RemoveTimer(5)	--- 停止激活能量球
		 aiObj:RemoveTimer(6)
		 aiObj:RemoveTimer(7)
		 aiObj:RemoveTimer(8)
		 aiObj:RemoveTimer(9)
		 aiObj:RemoveTimer(10)
		 aiObj:RemoveTimer(11)
		 aiObj:RemoveTimer(12)
		 aiObj:RemoveTimer(13)
		 aiObj:RemoveTimer(14)
		 aiObj:RemoveTimer(15)
		 aiObj:RemoveTimer(16)
		 aiObj:RemoveTimer(17)
		 aiObj:RemoveTimer(18)
		 aiObj:RemoveTimer(19)
		 aiObj:RemoveTimer(20)
		 aiObj:RemoveTimer(21)
		 aiObj:RemoveTimer(22)
		 aiObj:RemoveTimer(23)
		 aiObj:RemoveTimer(24)
		 aiObj:RemoveTimer(25)
		 aiObj:RemoveTimer(26)
		 aiObj:RemoveTimer(27)
		 aiObj:RemoveTimer(28)
		 aiObj:RemoveTimer(29)
		 aiObj:RemoveTimer(30)
		 aiObj:RemoveTimer(31)
		 aiObj:RemoveTimer(32)
		 aiObj:RemoveTimer(33)
		 aiObj:RemoveTimer(34)
		 aiObj:RemoveTimer(35)
		 aiObj:RemoveTimer(36)
		 aiObj:RemoveTimer(37)
		 aiObj:RemoveTimer(38)
		 aiObj:RemoveTimer(39)
		 aiObj:RemoveTimer(40)
		 aiObj:RemoveTimer(41)
		 aiObj:RemoveTimer(42)
		 aiObj:RemoveTimer(43)
		 aiObj:RemoveTimer(44)
		 aiObj:RemoveTimer(45)
		 aiObj:RemoveTimer(46)
		 aiObj:RemoveTimer(47)
		 aiObj:RemoveTimer(48)
		 aiObj:RemoveTimer(49)
		 aiObj:RemoveTimer(50)
		 aiObj:RemoveTimer(51)
		 aiObj:RemoveTimer(52)
		 aiObj:RemoveTimer(53)
		 aiObj:RemoveTimer(54)
		 aiObj:RemoveTimer(55)
		 aiObj:RemoveTimer(56)
		 aiObj:RemoveTimer(57)
		 aiObj:RemoveTimer(58)
		 aiObj:RemoveTimer(59)
		 aiObj:RemoveTimer(60)
		 aiObj:RemoveTimer(61)
         aiObj:ActiveSpawner(284,false) ---关闭活动
		 aiObj:ActiveSpawner(408,false) ---关闭低分活动
		 aiObj:ActiveSpawner(427,false) ---关闭高分活动
		 aiObj:ActiveSpawner(285,false) ---关闭赤红之炎
		 aiObj:ActiveSpawner(286,false) ---关闭黄金之光
		 aiObj:ActiveSpawner(287,false) ---关闭天蓝之冰
		 aiObj:ActiveSpawner(288,false) ---关闭碧绿之风
		 aiObj:ActiveSpawner(289,false) ---关闭绛紫之影
		 aiObj:ActiveSpawner(290,false)
		 aiObj:ActiveSpawner(291,false)
		 aiObj:ActiveSpawner(292,false)
		 aiObj:ActiveSpawner(293,false)
		 aiObj:ActiveSpawner(294,false)
		 aiObj:ActiveSpawner(295,false)
		 aiObj:ActiveSpawner(296,false)
		 aiObj:ActiveSpawner(297,false)
		 aiObj:ActiveSpawner(298,false)
		 aiObj:ActiveSpawner(299,false)
		 aiObj:ActiveSpawner(300,false)
		 aiObj:ActiveSpawner(301,false)
		 aiObj:ActiveSpawner(302,false)
		 aiObj:ActiveSpawner(303,false)
		 aiObj:ActiveSpawner(304,false)
		 aiObj:ActiveSpawner(305,false)
		 aiObj:Say("$dialog923",0,0)
		 aiObj:SetSceneData(101,0)
		 aiObj:SetSceneData(102,0)
		 state = 0
     end
	 if timerid == 63 then
	     ---aiObj:Say("定时器63到了！！",2)
	     local say = aiObj:ServerID()
	     if say == 3 then
			 aiObj:Say(aiObj:GetString(157, 1),2) ---"费恩：又要给属性能量球充能啦，多来点人给我帮忙！\n[F50000]紧急事件开始[FFFFFF][url=<4><><自由之都(31,17.6,-34)><4|0|31|17.6|-34>][u][[00ffff]自由之都(31,-34)[-]][-][/u][/url]"
		 end
            aiObj:ActiveSpawner(284,true) ---激活活动
			aiObj:ActiveSpawner(408,true) ---激活活动
			state1 = 2
     end
	 if timerid == 64 then ---开启第2波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(540,true)
     end
	 if timerid == 65 then ---开启第3波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(541,true)
     end
	 if timerid == 66 then ---开启第4波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(542,true)
     end
	 if timerid == 67 then ---开启第5波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(543,true)
     end
	 if timerid == 68 then ---开启第6波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(544,true)
     end
	 if timerid == 69 then ---开启第7波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(545,true)
			aiObj:ActiveSpawner(571,false) ---关闭音乐
     end
	 if timerid == 70 then ---开启第8波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(546,true)
     end
	 if timerid == 71 then ---开启第2波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(550,true)
     end
	 if timerid == 72 then ---开启第3波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(551,true)
     end
	 if timerid == 73 then ---开启第4波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(552,true)
     end
	 if timerid == 74 then ---开启第5波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(553,true)
     end
	 if timerid == 75 then ---开启第6波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(554,true)
     end
	 if timerid == 76 then ---开启第8波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(556,true)
     end
	 if timerid == 77 then ---开启第2波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(540,true)
     end
	 if timerid == 78 then ---开启第3波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(541,true)
     end
	 if timerid == 79 then ---开启第4波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(542,true)
     end
	 if timerid == 80 then ---开启第5波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(543,true)
     end
	 if timerid == 81 then ---开启第6波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(544,true)
     end
	 if timerid == 82 then ---开启第7波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(545,true)
			aiObj:ActiveSpawner(571,false) ---关闭音乐
     end
	 if timerid == 83 then ---开启第8波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(546,true)
     end
	 if timerid == 84 then ---开启第2波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(550,true)
     end
	 if timerid == 85 then ---开启第3波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(551,true)
     end
	 if timerid == 86 then ---开启第4波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(552,true)
     end
	 if timerid == 87 then ---开启第5波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(553,true)
     end
	 if timerid == 88 then ---开启第6波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(554,true)
     end
	 if timerid == 89 then ---开启第8波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(556,true)
     end
	 if timerid == 90 then ---开启第2波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(540,true)
     end
	 if timerid == 91 then ---开启第3波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(541,true)
     end
	 if timerid == 92 then ---开启第4波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(542,true)
     end
	 if timerid == 93 then ---开启第5波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(543,true)
     end
	 if timerid == 94 then ---开启第6波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(544,true)
     end
	 if timerid == 95 then ---开启第7波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(545,true)
			aiObj:ActiveSpawner(571,false) ---关闭音乐
     end
	 if timerid == 96 then ---开启第8波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(546,true)
     end
	 if timerid == 97 then ---开启第2波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(550,true)
     end
	 if timerid == 98 then ---开启第3波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(551,true)
     end
	 if timerid == 99 then ---开启第4波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(552,true)
     end
	 if timerid == 100 then ---开启第5波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(553,true)
     end
	 if timerid == 101 then ---开启第6波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(554,true)
     end
	 if timerid == 102 then ---开启第8波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(556,true)
     end
	 if timerid == 103 then ---开启第2波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(540,true)
     end
	 if timerid == 104 then ---开启第3波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(541,true)
     end
	 if timerid == 105 then ---开启第4波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(542,true)
     end
	 if timerid == 106 then ---开启第5波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(543,true)
     end
	 if timerid == 107 then ---开启第6波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(544,true)
     end
	 if timerid == 108 then ---开启第7波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(545,true)
			aiObj:ActiveSpawner(571,false) ---关闭音乐
     end
	 if timerid == 109 then ---开启第8波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(546,true)
     end
	 if timerid == 110 then ---开启第2波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(550,true)
     end
	 if timerid == 111 then ---开启第3波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(551,true)
     end
	 if timerid == 112 then ---开启第4波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(552,true)
     end
	 if timerid == 113 then ---开启第5波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(553,true)
     end
	 if timerid == 114 then ---开启第6波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(554,true)
     end
	 if timerid == 115 then ---开启第8波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(556,true)
     end
	 if timerid == 116 then ---开启第2波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(540,true)
     end
	 if timerid == 117 then ---开启第3波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(541,true)
     end
	 if timerid == 118 then ---开启第4波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(542,true)
     end
	 if timerid == 119 then ---开启第5波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(543,true)
     end
	 if timerid == 120 then ---开启第6波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(544,true)
     end
	 if timerid == 121 then ---开启第7波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(545,true)
			aiObj:ActiveSpawner(571,false) ---关闭音乐
     end
	 if timerid == 122 then ---开启第8波普通矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(546,true)
     end
	 if timerid == 123 then ---开启第2波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(550,true)
     end
	 if timerid == 124 then ---开启第3波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(551,true)
     end
	 if timerid == 125 then ---开启第4波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(552,true)
     end
	 if timerid == 126 then ---开启第5波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(553,true)
     end
	 if timerid == 127 then ---开启第6波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(554,true)
     end
	 if timerid == 128 then ---开启第8波豪华矿
	     ---aiObj:Say("定时器63到了！！",2)
            aiObj:ActiveSpawner(556,true)
     end
	 if timerid == 129 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off6 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 130 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off7 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 131 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off8 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 132 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off9 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 133 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off10 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 134 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off11 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 135 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off12 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 136 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off13 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 137 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off14 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 138 then ---关闭和重置活动
	     ---aiObj:Say("定时器63到了！！",2)
		 local groom = aiObj:GetSceneData(12)
		 local bride = aiObj:GetSceneData(13)
		 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
		 aiObj:Say("$dialog2520,"..aiObj:GetString(157, 14).. "$param"..Nm.."$param"..Nw,1,false)
		 ---aiObj:Say("$dialog2520,"..aiObj:GetString(157, 16)..Nm..aiObj:GetString(157, 17)..Nw..aiObj:GetString(157, 18),1,false)
         aiObj:SetSceneData(11,0)
		 aiObj:SetSceneData(12,0)
		 aiObj:SetSceneData(13,0)
		 off15 = 0 --- 结婚开关1
		 aiObj:ActiveSpawner(539,false) ---关闭矿物普通第1波
		 aiObj:ActiveSpawner(549,false) ---关闭矿物高级第1波
		 aiObj:ActiveSpawner(559,false) ---关闭普通装饰
		 aiObj:ActiveSpawner(560,false) ---关闭高级装饰
		 aiObj:ActiveSpawner(561,false) ---关闭司仪
		 aiObj:ActiveSpawner(540,false)
	     aiObj:ActiveSpawner(541,false)
		 aiObj:ActiveSpawner(542,false)
         aiObj:ActiveSpawner(543,false)
         aiObj:ActiveSpawner(544,false)
         aiObj:ActiveSpawner(545,false)
         aiObj:ActiveSpawner(546,false)
         aiObj:ActiveSpawner(550,false)
         aiObj:ActiveSpawner(551,false)
         aiObj:ActiveSpawner(552,false)
         aiObj:ActiveSpawner(553,false)
         aiObj:ActiveSpawner(554,false)
		 aiObj:ActiveSpawner(556,false)
     end
	 if timerid == 139 then ---1线普通
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 3).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 5),2,false)
     end
	 if timerid == 140 then ---1线豪华
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 4).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 6),2,false)
     end
	 if timerid == 141 then ---2线普通
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 5).. "$param"..Nm.."$param"..Nw,2,false)
			 --aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 7),2,false)
     end
	 if timerid == 142 then ---2线豪华
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 6).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 8),2,false)
     end
	 if timerid == 143 then ---3线普通
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 7).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 9),2,false)
     end
	 if timerid == 144 then ---3线豪华
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 8).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 10),2,false)
     end
	 if timerid == 145 then ---4线普通
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 9).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 11),2,false)
     end
	 if timerid == 146 then ---4线豪华
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 10).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 12),2,false)
     end
	 if timerid == 147 then ---5线普通
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 11).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 13),2,false)
     end
	 if timerid == 148 then ---5线豪华
			 local groom = aiObj:GetSceneData(12)
			 local bride = aiObj:GetSceneData(13)
			 local Nm, Nw = aiObj:GetWeddingPlayerName(groom, bride)
			 aiObj:Say(aiObj:GetString(157, 12).. "$param"..Nm.."$param"..Nw,2,false)
			 ---aiObj:Say(aiObj:GetString(157, 3)..Nm..aiObj:GetString(157, 4)..Nw..aiObj:GetString(157, 14),2,false)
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
