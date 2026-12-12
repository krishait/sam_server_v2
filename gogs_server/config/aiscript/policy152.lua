--[[
	创建人：赵熙昀
	用途：碧空旷野总控怪
]]--

local checktime = 5 --- 时间检查时间间隔
local off1 = 0 --- 开关
local off2 = 0 --- 开关
local off3 = 0 -- 大世界坐骑精英怪检测开关
local off4 = 0 --- 2016年五一节杀怪集字活动
local off5 = 0 --- 2016年五一节杀怪集字活动
local off6 = 0 --- 2016年五一节杀怪集字活动
local off7 = 0 --- 2016年五一节杀怪集字活动
local off8 = 0 --- 2016年五一节杀怪集字活动
local off_fight = 0 --公会战开关
local off_fight2 = 0 --公会战关闭喊话
local off_feast =0 --宴会开启
local off9 = 0---史诗任务
local x = 21---动物节日的日
local off10 = 0---2016年国服七月动物活动1
local off11 = 0---2016年国服七月动物活动2
local off12 = 0---2016年国服七月动物活动3
local off13 = 0---2016年国服七月动物活动4
local off14 = 0---2016年国服七月动物活动5
local off15 = 0---2016年国服七月动物活动1
local off16 = 0---2016年国服七月动物活动2
local off17 = 0---2016年国服七月动物活动3
local off18 = 0---2016年国服七月动物活动4
local off19 = 0---2016年国服七月动物活动5
local off20 = 0---2016年国服七月动物活动关闭
local off21 = 0---2016年国服七月动物活动开启
local off22 = 0 --- 2016年五一节杀怪集字活动
local off23 = 0 --- 2016年五一节杀怪集字活动

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我是雪原总控怪！！",2)
aiObj:CreateTimer(1,checktime, 0, true, 0)	--- 创建9号定时器（用于定时检测）
---aiObj:SetGlobalData(1,0)
---aiObj:CreateTimer(12,60, 1, true, 0)	--- 创建12号定时器（用于改变全局变量）
aiObj:SetSceneData(10,0) -- 史诗任务刷怪场景参数计数
aiObj:SetSceneData(11,0) -- 史诗任务刷怪场景参数计数
aiObj:CreateTimer(3,90,1, true, 0)--创建3号定时器
aiObj:CreateTimer(4,2,0, true, 0)--创建4号定时器（用于每2秒反复检查）
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	 if timerid == 1 then
		 ---aiObj:Say("定时器5到了，检测时间！！",0)
		 local ty = tonumber(os.date("%y"))---获取年份（00-99）
		 local tn = tonumber(os.date("%m")) ---获取月份（01-12）
		 local td = tonumber(os.date("%d"))---获取日子（01-31）
		 local tm = tonumber(os.date("%M"))---获取分钟
		 local th = tonumber(os.date("%H"))--获取小时
		 local tw = tonumber(os.date("%w"))--获取星期
		 ---aiObj:Say("时间是"..tm,2)
		 local Global = aiObj:GetGlobalData(1)
		 if tm >= 15 and tm < 60 and off2 == 0 then
		     ---aiObj:Say("紧急事件关闭啦！！",2)
	         aiObj:CreateTimer(10,1, 1, true, 0)	--- 创建10号定时器（用于关闭活动）
			 off2 = 1
         end
		if  tw ==6  then
			if th == 20 and tm >=5 and tm <45 and off_fight ==0 then
				off_fight =1
				aiObj:Say(aiObj:GetString(152, 1),1) ---"领土争夺战的序幕已经拉开，拿起你的刀剑，为了公会的荣耀而战吧！"
				local Sid = aiObj:ServerID() --获取线
				if Sid == 4 then
					aiObj:ActiveSpawner(262,true)--激活公会战区域
				end
			end
			if off_fight2 == 0 and th == 20 and tm==40 then --公会战提醒
				aiObj:Say(aiObj:GetString(152, 2),1) ---"领土争夺战还有5分钟结束，为了胜利冲啊！"
				off_fight2 =1
			end
			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				off_fight2 =0
				local Sid = aiObj:ServerID() --获取线
				if Sid == 4 then
					aiObj:ActiveSpawner(262,false)--激活公会战区域
				end
			end
		end
		--公会宴会开启关闭
		if tw == 6 or tw == 0 then
		if th == 19 and tm> 29 and off_feast == 0 then
			aiObj:ActiveSpawner(280,true)--激活公会宴会
			off_feast = 1
		end
		end
		if th >19 and off_feast >0  then
			aiObj:ActiveSpawner(280,false) --关闭公会宴会
			aiObj:ActiveSpawner(264,false) --关闭公会宴会
			aiObj:ActiveSpawner(265,false) --关闭公会宴会
			aiObj:ActiveSpawner(266,false) --关闭公会宴会
			aiObj:ActiveSpawner(267,false) --关闭公会宴会
			off_feast = 0
		end
		if th == 11 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 13 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 15 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 17 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 19 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 21 and tm >0 and tm <30 and off3 == 0 then
			local say = aiObj:ServerID()
				if say == 1 then
					aiObj:Say("$dialog1604",2,0) -- 世界喊话预告精英坐骑boss的刷新
				end
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 21 and tm >=3 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(341,true) -- 开启大世界坐骑精英BOSS开关
			off3 = 1
		end
		if th == 23 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 1 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if th == 3 and tm >0 and tm <30 and off3 == 0 then
			aiObj:ActiveSpawner(340,true) -- 开启大世界坐骑精英开关
			off3 = 1
		end
		if tm>= 30 and off3 ==1 then
			off3 = 0
		end
		if th == 11 or th == 13 or th == 15 or th == 17 or th == 19 or th == 21 or th == 23 or th== 1 or th == 3 then
			if tm == 0 then
				aiObj:ActiveSpawner(340,false) -- 整点事关闭大世界坐骑精英开关
				aiObj:ActiveSpawner(341,false) -- 整点事关闭大世界坐骑精英BOSS开关
			end
		end
		---2016年五一节刷怪集字活动
         if ty == 16 and tn == 9 and td == 29 and th >= 05 and off4 == 0 then
			aiObj:ActiveSpawner(508,true)--激活小树
			off4 = 1
		end
		if ty == 16 and tn == 9 and td >= 29 and off5 == 0 then
			aiObj:ActiveSpawner(508,true)--激活小树
			off5 = 1
		end
		if ty == 16 and tn == 10 and td <= 4 and off6 == 0 then
			aiObj:ActiveSpawner(508,true)--激活小树
			off6 = 1
		end
		if ty == 16 and tn == 10 and td == 4 and th < 05 and off7 == 0 then
			aiObj:ActiveSpawner(508,true)--激活小树
			off7 = 1
		end
		if ty == 16 and tn == 10 and td == 4 and th >= 05 and off8 == 0 then
			aiObj:ActiveSpawner(508,false)--关闭小树
			off8 = 1
		end
		if ty == 16 and tn == 10 and td >= 5 and off22 == 0 then
			aiObj:ActiveSpawner(508,false)--关闭小树
			off22 = 1
		end
		if ty > 16 or tn > 10 and off23 == 0 then
			aiObj:ActiveSpawner(508,false)--关闭小树
			off23 = 1
		end
		---动物节日开启矿物控制器
		if ty == 16 and tn == 7 and td >= x and th >= 05 and off10 == 0  then
			aiObj:ActiveSpawner(579,true)--激活第1只
			off10 = 1
		end
		if ty == 16 and tn == 8 and off15 == 0  then
			aiObj:ActiveSpawner(579,true)--激活第1只
			off15 = 1
		end
		if ty == 16 and tn == 7 and td >= x+1 and th >= 05 and off11 == 0 then
			aiObj:ActiveSpawner(580,true)--激活第2只
			off11 = 1
		end
		if ty == 16 and tn == 8 and off16 == 0  then
			aiObj:ActiveSpawner(580,true)--激活第2只
			off16 = 1
		end
		if ty == 16 and tn == 7 and td >= x+2 and th >= 05 and off12 == 0  then
			aiObj:ActiveSpawner(581,true)--激活第3只
			off12 = 1
		end
		if ty == 16 and tn == 8 and off17 == 0  then
			aiObj:ActiveSpawner(581,true)--激活第3只
			off17 = 1
		end
		if ty == 16 and tn == 7 and td >= x+3 and th >= 05 and off13 == 0 then
			aiObj:ActiveSpawner(582,true)--激活第4只
			off13 = 1
		end
		if ty == 16 and tn == 8 and off18 == 0  then
			aiObj:ActiveSpawner(582,true)--激活第4只
			off18 = 1
		end
		if ty == 16 and tn == 7 and td >= x+4 and th >= 05  and off14 == 0 then
			aiObj:ActiveSpawner(583,true)--激活第5只
			off14 = 1
		end
		if ty == 16 and tn == 8 and off19 == 0  then
			aiObj:ActiveSpawner(583,true)--激活第5只
			off19 = 1
		end
		  if ty == 16 and tn == 9 and td == 1 and th < 05 and off21 == 0 then
			aiObj:ActiveSpawner(579,true)--1
			aiObj:ActiveSpawner(580,true)--2
			aiObj:ActiveSpawner(581,true)--3
			aiObj:ActiveSpawner(582,true)--4
			aiObj:ActiveSpawner(583,true)--5
			off21 = 1
		end
		 if ty >= 16 and tn >= 9 and td >= 1 and  th >= 05 and off20 == 0 then
			aiObj:ActiveSpawner(579,false)--关闭1
			aiObj:ActiveSpawner(580,false)--关闭2
			aiObj:ActiveSpawner(581,false)--关闭3
			aiObj:ActiveSpawner(582,false)--关闭4
			aiObj:ActiveSpawner(583,false)--关闭5
			off20 = 1
		end
	 end
	 if timerid == 3 then
	       aiObj:SetSceneData(10,0)--清除场景参数
		   aiObj:SetSceneData(11,0)--清除场景参数
           off9 = 0
		aiObj:RemoveTimer(3)
	 end
	 if timerid == 4 then
	   local SceneDataA = aiObj:GetSceneData(10)
	   local SceneDataB = aiObj:GetSceneData(11)
	   if SceneDataA  >= 15 and off9==0 then
           aiObj:ActiveSpawner(533,true)--刷满15个怪，激活刷怪控制器
		   aiObj:CreateTimer(3,90,1, true, 0)--创建3号定时器
		   off9 = 1
		end
		if SceneDataB >= 1  then
		aiObj:ActiveSpawner(533,false)--精英怪刷新后，关闭刷怪控制器
		    aiObj:SetSceneData(10,0)--清除场景参数
		    aiObj:SetSceneData(11,0)--清除场景参数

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
