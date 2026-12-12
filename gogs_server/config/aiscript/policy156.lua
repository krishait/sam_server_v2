--[[
	创建人：田明东
	用途：全局变量总控怪
]]--

local checktime = 5 --- 时间检查时间间隔
local fatelevel = 0 --- 紧急事件级别
local off1 = 0
local off2 = 0
local off3 = 0
local off4 = 0
local off5 = 0
local off6 = 0
local off7 = 0 ---双数点判断开关
local off8 = 0 ---单数点判断开关
local off9 = 0
local off10 = 0
local off11 = 0
local off12 = 0 ---2017年9月主城挂机活动
local off13 = 0 ---2017年9月主城挂机活动
local off14 = 0 ---2017年9月主城挂机活动
local off15 = 0 ---2017年9月主城挂机活动
local off16 = 0 ---战场喊话开关
local off17 = 0 ---2017年9月主城挂机活动
local off18 = 0 ---2017年9月主城挂机活动
local off19 = 0 ---2017年9月主城挂机活动
local tm3 = 0 --单数点该参数为1，双数点该参数为2
local flag ={
	[1] =0,--公会战喊话flag
	[2] =0,--公会战喊话flag
	[3] =0,--公会战喊话flag
	[4] =0,--公会战喊话flag
	[5] =0,--公会战喊话flag
	[6] =0,--公会宴会喊话flag
	[7] =0,--公会宴会喊话flag
}

---local rand = math.random(1,4)


function Main(aiObj)--主函数，在非战斗状态会被持续执行
aiObj:SetGlobalData(1,0)
aiObj:CreateTimer(1,checktime, 0, true, 0)	--- 创建1号定时器（用于定时检测）

end
function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消

end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用
end
function OnReborn(aiObj)--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作

end
function OnStartCombat(aiObj)--当战斗开始时调用，此调用早于Battle开始执行

end
function OnEndCombat(aiObj)--战斗结束时调用

end
function OnPathEnd(aiObj,pathid)--当走完一条路线时调用

end
function OnKillTarget(aiObj,idWho)--当杀死一个对象时调用

end
function OnGreeting(aiObj,who,faction)--当服务NPC呗玩家对话时调用

end
function OnScriptEvent(aiObj, who, param1, param2) --当其他NPC给此对象发送策略时调用
	--玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为.
	--who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。

end
function OnSkillAttacked(aiObj, who, master, skill_id)--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id
	--随机将目标设为第一目标
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)--当计时器到时后如何操作。
     if timerid == 1 then
		local ty = tonumber(os.date("%y"))---获取年份（00-99）
		local tn = tonumber(os.date("%m")) ---获取月份（01-12）
		local td = tonumber(os.date("%d"))---获取日子（01-31）
		local th = tonumber(os.date("%H")) -- 取得服务器时间小时
		local tm2 = tonumber(os.date("%M")) -- 取得服务器时间分钟
		local tw = tonumber(os.date("%w"))--获取星期
		local ly= aiObj:IsPurgatoryWarDay() --是否开启炼狱岛
		local Global = aiObj:GetGlobalData(1)
		 ---aiObj:Say("123",2)
		if off7 == 0 then
		     if th == 00 or th == 02 or th == 04 or th == 06 or th == 08 or th == 10 or th == 12 or th == 14 or th == 16 or th == 18 or th == 20 or th == 22 then
			     ---aiObj:Say("tm3=1",2)
		         tm3 = 2
				 off7 = 1
				 off8 = 0
			 end
		end
		if off8 == 0 then
		     if th == 01 or th == 03 or th == 05 or th == 07 or th == 09 or th == 11 or th == 13 or th == 15 or th == 17 or th == 19 or th == 21 or th == 23 then
				 tm3 = 1
				 off8 = 1
				 off7 = 0
		     end
		end
		if tm3 == 2 and tm2 >= 00 and tm2 < 15 and off1 == 0 then
		     local rand1 = math.random(1,100)
		     local level = aiObj:GetLevelTop(100)
			 ---aiObj:Say("等级是多少，等级是"..level,2)
             if level < 30 and off10 == 0 then
			     ---aiObj:Say("30以下，等级是"..level,2)
		         ---fatelevel = 1
				 fatelevel = 1
				 off1 = 1
				 off10 = 1
			 elseif level >= 30  and  level< 46 and rand1<= 40 and off10 == 0 then
				 ---aiObj:Say("30-39沙漠，等级是"..level,2)
				 fatelevel = 1
				 off1 = 1
				 off10 = 1
			 elseif level >= 30  and  level< 46 and rand1 > 40 and off10 == 0 then
				 ---aiObj:Say("30-39雪原，等级是"..level,2)
				 fatelevel = 2
				 off1 = 1
				 off10 = 1
			 elseif level >= 46  and  level< 56 and rand1 <= 20 and off10 == 0 then
				 ---aiObj:Say("40-49沙漠，等级是"..level,2)
				 fatelevel = 1
				 off1 = 1
				 off10 = 1
			 elseif level >= 46  and  level< 56 and rand1 > 20 and rand1 <= 70 and off10 == 0 then
				 ---aiObj:Say("40-49雪原，等级是"..level,2)
				 fatelevel = 2
				 off1 = 1
				 off10 = 1
			 elseif level >= 46  and  level< 56 and rand1 > 70 and off10 == 0 then
				 ---aiObj:Say("40-49雨林，等级是"..level,2)
				 fatelevel = 3
				 off1 = 1
				 off10 = 1
			 elseif level >= 56 and  level< 66 and rand1 <= 10 and off10 == 0 then
				 ---aiObj:Say("50-59沙漠，等级是"..level,2)
				 fatelevel = 1
				 off1 = 1
				 off10 = 1
			 elseif level >= 56 and level< 66 and rand1 > 10 and rand1 <= 40 and off10 == 0 then
				 ---aiObj:Say("50-59雪原，等级是"..level,2)
				 fatelevel = 2
				 off1 = 1
				 off10 = 1
			 elseif level >= 56  and level< 66 and rand1 > 40 and off10 == 0 then
				 ---aiObj:Say("50-59雨林，等级是"..level,2)
				 fatelevel = 3
				 off1 = 1
				 off10 = 1
			 elseif level >= 66 and rand1 <= 10 and off10 == 0 then
				 ---aiObj:Say("60-69雪原，等级是"..level,2)
				 fatelevel = 2
				 off1 = 1
				 off10 = 1
			 elseif level >= 66 and rand1 > 10 and rand1 <= 40 and off10 == 0 then
				 ---aiObj:Say("60-69雨林，等级是"..level,2)
				 fatelevel = 3
				 off1 = 1
				 off10 = 1
			 elseif level >= 66  and rand1 > 40 and off10 == 0 then
				 ---aiObj:Say("60-69沙漠2，等级是"..level,2)
				 fatelevel = 4
				 off1 = 1
				 off10 = 1
	         end
			 off3 = 0
			 off9 = 0
		 end
		if  tm3 == 2 and tm2 >= 00 and tm2 < 15 and off2 == 0 and Global == 0 then
		     local rand2 = math.random(1,100)
			 local renshu = aiObj:GetOnlineNumber()
		     if fatelevel == 1  and rand2 <= 50 and off11 == 0 and Global == 0 and renshu <= 500 then
                 aiObj:SetGlobalData(1,101)
				 ---aiObj:Say("全局变量1为1，小沙漠你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 1  and rand2 <= 50 and off11 == 0 and Global == 0 and renshu > 500 then
				 aiObj:SetGlobalData(1,1)
				 ---aiObj:Say("全局变量1为9，大沙漠你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 1 and rand2 > 50 and off11 == 0 and Global == 0 then
				 aiObj:SetGlobalData(1,5)
				 ---aiObj:Say("全局变量1为5，荒漠秘境你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 2 and rand2 <= 50 and off11 == 0 and Global == 0 and renshu <= 500 then
				 aiObj:SetGlobalData(1,102)
				 ---aiObj:Say("全局变量1为102，小雪原你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 2 and rand2 <= 50 and off11 == 0 and Global == 0 and renshu > 500 then
				 aiObj:SetGlobalData(1,2)
				 ---aiObj:Say("全局变量1为2，大雪原你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 2 and rand2 > 50 and off11 == 0 and Global == 0 then
				 aiObj:SetGlobalData(1,6)
				 ---aiObj:Say("全局变量1为6，雪原秘境你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 3 and rand2 <= 50 and off11 == 0 and Global == 0 and renshu <= 500 then
				 aiObj:SetGlobalData(1,103)
				 ---aiObj:Say("全局变量为103，小雨林你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 3 and rand2 <= 50 and off11 == 0 and Global == 0 and renshu > 500 then
				 aiObj:SetGlobalData(1,3)
				 ---aiObj:Say("全局变量为3，大雨林你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 3 and rand2 > 50 and off11 == 0 and Global == 0 then
				 aiObj:SetGlobalData(1,7)
				 ---aiObj:Say("全局变量1为7，雨林秘境你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 4 and rand2 <= 50 and off11 == 0 and Global == 0 and renshu <= 500 then
				 aiObj:SetGlobalData(1,104)
				 ---aiObj:Say("全局变量为104，小沙漠2你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 4 and rand2 <= 50 and off11 == 0 and Global == 0 and renshu > 500 then
				 aiObj:SetGlobalData(1,4)
				 ---aiObj:Say("全局变量为4，大沙漠2你来！",2)
				 off2 = 1
				 off11 = 1
			 elseif fatelevel == 4 and rand2 > 50 and off11 == 0 and Global == 0 then
				 aiObj:SetGlobalData(1,8)
				 ---aiObj:Say("全局变量1为8，沙海秘境你来！",2)
				 off2 = 1
				 off11 = 1
			 end
		 end
		if tm2 >= 15 and tm2 < 60 and off3 == 0 then
		     ---aiObj:Say("全局变量初始化！！",2)
			 aiObj:SetGlobalData(1,0)
			 ---aiObj:Say("全局变量1被我改成0了！",0)
			 off3 = 1
			 off1 = 0
			 off2 = 0
			 off10 = 0
			 off11 = 0
         end
		 if tm3 == 1 and off9 == 0 then
		     ---aiObj:Say("全局变量初始化！！",2)
			 aiObj:SetGlobalData(1,0)
			 ---aiObj:Say("全局变量1被我改成0了！",0)
			 off9 = 1
			 off1 = 0
			 off2 = 0
			 off10 = 0
			 off11 = 0
         end
		if th == 12 and tm2 >= 0 and tm2 < 10  and  off4 == 0 then
			aiObj:CreateTimer(2, 5 , 1, true, 0)	--创建一个定时器用于喊话预告boss刷新。
			off4 = 1
		end
		if  th == 19 and tm2 >= 0 and tm2 < 10  and  off4 == 0 then
			aiObj:CreateTimer(2, 5 , 1, true, 0)	--创建一个定时器用于喊话预告boss刷新。
			off4 = 1
		end
		if  th == 22 and tm2 >= 0 and tm2 < 10  and  off4 == 0 then
			aiObj:CreateTimer(2, 5 , 1, true, 0)	--创建一个定时器用于喊话预告boss刷新。
			off4 = 1
		end
		if  tm2 >= 10 and off4 == 1 then
			off4 = 0
		end
		if th == 12 and tm2 >= 1 and tm2 < 10  and  off5 == 0 then
			aiObj:CreateTimer(5, 5 , 1, true, 0)	--创建一个定时器用于喊话预告3v3竞技场开启。
			off5 = 1
		end
		if th == 19 and tm2 >= 1 and tm2 < 10  and  off16 == 0 then
			--aiObj:CreateTimer(7, 5 , 1, true, 0)	---------------------------创建一个定时器用于喊话预告战场开启。
			off16 = 1
		end
		if  th == 20 and tm2 >= 50 and tm2 < 55  and  off6 == 0 then
			aiObj:CreateTimer(6, 5 , 1, true, 0)	--创建一个定时器用于喊话预告天梯结算
			off6 = 1
		end
		if  th == 20 and tm2 >= 1 and tm2 < 10  and  off5 == 0 then
			aiObj:CreateTimer(5, 5 , 1, true, 0)	--创建一个定时器用于喊话预告3v3竞技场开启。
			off5 = 1
		end
		if  tm2 >= 10 and off5 == 1 then
			off5 = 0
			off16 = 0  -------------------------------重置战场喊话开关
		end
		if  tm2 >= 55 and off6 == 1 then
			off6 = 0
		end

		--公会全局变量设置
		if 	tw ==6  then
			if th == 20 and tm2 >=5 and tm2 <45 and aiObj:GetGlobalData(9999) ~= 1 then
				aiObj:SetGlobalData(9999,1)
			end
			if th == 20 and tm2> 45 and aiObj:GetGlobalData(9999) ~= 0 then --公会战关闭
				aiObj:SetGlobalData(9999,0)
			end
		end
		--公会活动喊话
		local Sid = aiObj:ServerID() --获取线
		if Sid == 2 then
			--公会战开启喊话
			if tw ==6  or ly == true then
				if th == 20 and tm2 >=5 and tm2 <45 and flag[1] ==0 then
					flag[1] = 1
					aiObj:Say(aiObj:GetString(156,1),2)
				end
				--公会战结束喊话
				if  th == 20 and tm2==30 and flag[2] == 0 then --公会战提醒
					flag[2] =1
					aiObj:Say(aiObj:GetString(156,2),2)
				end
				if  th == 20 and tm2==35 and flag[3] ==0 then --公会战提醒
					flag[3] =1
					aiObj:Say(aiObj:GetString(156,3),2)
				end
				if  th == 20 and tm2==40 and flag[4] ==0 then --公会战提醒
					flag[4] =1
					aiObj:Say(aiObj:GetString(156,4),2)
				end
				if  th == 20 and tm2 > 45 and flag[5] ==0 then --公会战提醒
					flag[5] =1
					aiObj:Say(aiObj:GetString(156,5),2)
				end
				--宴会开启喊话
				if th == 19 and tm2> 29 and flag[6] == 0 then
					flag[6] =1
					aiObj:Say(aiObj:GetString(156,6),2)
				end
				--宴会关闭喊话
				if th >19 and th<22 and flag[7] ==0  then
					flag[7] = 1
					aiObj:Say(aiObj:GetString(156,7),2)
				end
			end

		end
		--公会活动喊话重置
		if th==23 and tm2 == 1 then
			for i=1,7 do
				if flag[i]>0 then
					flag[i] =0
				end
			end
		end
	 ---2016年五一节主城挂机活动
	     local say = aiObj:ServerID()
	     if say == 3 then
             if ty == 17 and tn == 9 and td == 1 and th == 18 and tm2 == 30 and off12 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off12 = 1
		     end
		     if ty == 17 and tn == 9 and td == 2 and th == 18 and tm2 == 30 and off13 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off13 = 1
			 end
		     if ty == 17 and tn == 9 and td == 3 and th == 18 and tm2 == 30 and off14 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off14 = 1
			 end
		     if ty == 17 and tn == 9 and td == 4 and th == 18 and tm2 == 30 and off15 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off15 = 1
		     end
			 if ty == 17 and tn == 9 and td == 5 and th == 18 and tm2 == 30 and off17 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off17 = 1
		     end
		     if ty == 17 and tn == 9 and td == 6 and th == 18 and tm2 == 30 and off18 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off18 = 1
		     end
			 if ty == 17 and tn == 8 and td == 31 and th == 18 and tm2 == 30 and off19 == 0 then
			     aiObj:Say(aiObj:GetString(156, 10),2)
			     off19 = 1
		     end
	     end
     end
	 if timerid == 2 then -- 定时器2到时喊话并创建定时器5分钟后喊话再次预告。
		local say = aiObj:ServerID()
		if say == 1 then
			aiObj:Say(aiObj:GetString(156,8),2,0) -- 世界喊话 $dialog929
		end
		aiObj:CreateTimer(3, 300 , 1, true, 0)	--创建一个5分钟定时器用于喊话预告boss刷新。
	end
	if timerid == 3 then -- 定时器5到时喊话并创建定时器3分钟后喊话再次预告。
		local say = aiObj:ServerID()
		if say == 1 then
			aiObj:Say(aiObj:GetString(156,9),2,0) -- 世界喊话
		end
		aiObj:CreateTimer(4, 240 , 1, true, 0)	--创建一个3分钟定时器用于喊话预告boss刷新。
	end
	if timerid == 4 then -- 定时器8到时喊话并创建定时器1。
		local say = aiObj:ServerID()
		if say == 1 then
			aiObj:Say("$dialog931",2,0) -- 世界喊话
		end
	end
	if timerid == 5 then -- 定时器2到时喊话并创建定时器5分钟后喊话再次预告。
		local say = aiObj:ServerID()
		if say == 1 then
			aiObj:Say("$dialog1234",2,0) -- 世界喊话3v3竞技场开启
		end
	end
	if timerid == 6 then -- 定时器2到时喊话并创建定时器5分钟后喊话再次预告。
		local say = aiObj:ServerID()
		if say == 1 then
			aiObj:Say("$dialog1235",2,0) -- 世界喊话3v3竞技场开启
		end
	end
	--[[if timerid == 7 then -- 定时器2到时喊话并创建定时器5分钟后喊话再次预告。
		local say = aiObj:ServerID()
		if say == 1 then
			aiObj:Say("$dialog2989",2,0) -- 世界喊话3v3竞技场开启
		end
	end]]

end
function OnMoveToEnd()--当moveto结束后调用

end
function InstOnPlayerAccess(aiObj, who, action)--当玩家进入或退出副本时调用
	--who是玩家id, action为玩家行为,1表示进入,2表示离开,该函数只作用于玩家,对宠物不起作用

end
function InstOnDeath(aiObj, killer, master, victim) --当副本内玩家或怪物死亡时调用
	--killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id

end
function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level) --当副本内怪物使用技能时调用,仅限首领级怪物
	--caster为释放者id,target为其目标id,skill_id为使用的技能id,skill_level为使用技能的等级

end
function OnTriggerQte(aiObj, target)--QTE触发
	---aiObj:Say("QTE",0)
end
function OnSkillEnd(aiObj, skillid)				---当自身技能结束调用，现在无效
	---aiObj:Say("接口生效！",0)
end

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
function OnForceMoveEnd(aiObj, forcemove_id)				---强制移动结束

end
