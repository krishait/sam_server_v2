--[[
	创建人：田明东
	用途：主城艾丽卡跑路
]]--
local house_info = {
								[1] = {id = 0 , sold = 5 , cover = 0 , contrlid = 746 },-----家园信息表，索引0金玫庄园
								[2] = {id = 1 , sold = 5 , cover = 0 , contrlid = 747 },-----家园信息表，索引1紫郁庄园
								[3] = {id = 2 , sold = 5 , cover = 0 , contrlid = 748 }, ----家园信息表，索引2蓝岸香舍
								[4] = {id = 3 , sold = 5 , cover = 0 , contrlid = 749 },-----家园信息表，索引3离岸香舍
								[5] = {id = 4 , sold = 5 , cover = 0 , contrlid = 750 },-----家园信息表，索引4玫瑰香舍
								[6] = {id = 5 , sold = 5 , cover = 0 , contrlid = 751 }, ----家园信息表，索引5蔷薇香舍
								[7] = {id = 6 , sold = 5 , cover = 0 , contrlid = 752 }, ----家园信息表，索引6丽树香舍
								[8] = {id = 7 , sold = 5 , cover = 0 , contrlid = 753 }, ----家园信息表，索引7罗兰香舍
							}
local contrltable = { } --------------------------------创建可用控制器列表
local Gap_Time = 10 ------------------------查询周期
local off1 = 0 ---------------------------------活动开关
local off2 = 0 ---------------------------------定时器查询机开关

function Main(aiObj)---主函数，在非战斗状态会被持续执行
	local tid = aiObj:GetSelfTID()
	if tid == 12074 then--
		--aiObj:Say("检测到家园主控怪此时场景参数10为"..aiObj:GetSceneData(10).."！",1,true)
		aiObj:CreateTimer(1,Gap_Time, 0, false, 0)
		aiObj:Say("创建1号定时器",1,true)
	end
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)---当计时器到时后如何操作。

	if timerid == 1 then ----------------------------------------------------活动状态
		--[[local ty = tonumber(os.date("%y"))---获取年份（00-99）
		local tn = tonumber(os.date("%m")) ---获取月份（01-12）
		local td = tonumber(os.date("%d"))---获取日子（01-31）]]
		local th = tonumber(os.date("%H")) -- 取得服务器时间小时
		local tm = tonumber(os.date("%M")) -- 取得服务器时间分钟
		 aiObj:Say("取到时间",1,true)
		if th >= 18 and th < 19 and tm >= 30 and off1 == 0 then --------------------------------------------时间到了，开启活动6.30-7.00
			aiObj:SetSceneData(10,0)
			for i = 0, 7, 1 do---------------------------------------------------------------------到时更新家园户主状况
			   aiObj:Say("for循环进入",1,true)
				local o = i+1
				aiObj:Say("o为"..o..",i为"..i.."!",1,true)
				local x,y,z = aiObj:GetHouseInfo(i)--查询家园信息
				house_info[o].sold = x
				house_info[o].cover = y
				aiObj:Say("取到家园列表，序列"..o.."是否卖出"..house_info[o].sold.."占地面积类型"..house_info[o].cover.."!",1,true)
			end
			off1 = 1  --------------------------------------活动开启后开关冷却中
			aiObj:CreateTimer(2,5, 0, false, 0) -----------------------开始执行活动策略
		elseif th == 19 and tm >= 00 and off1 == 1 then --------------------------------------7点，关闭万圣节活动
			for i = 746, 753, 1 do
				aiObj:ActiveSpawner( i , false )
			end
			aiObj:Say("$dialog3029",1,0) ---------------------------------离岸香舍
			off1 = 0
			off2 = 0
			contrltable = { }
		end
	end

	if timerid == 2  then -----------------------------------------------------家园万圣节
		--aiObj:Say("进入定时器2，此时场景参数10为"..aiObj:GetSceneData(10).."！",1,true)
		if off2 == 0 then
			for k = 1 , 8 , 1 do
			aiObj:Say("进入for循环，开始遍历家园表，获取有户主的房子此时k为"..k.."!",1,true)
				if house_info[k].sold >1 then ---------------------遍历家园表，获取已经有户主的房子
					aiObj:Say("将所有合理的控制器加入列表，输出控制器id",1,true)
					contrltable[#contrltable + 1] = {contrlvalue = house_info[k].contrlid , sayid = k } ------------------------------将符合条件的控制器id添加进控制器列表
					aiObj:Say("控制器id为"..house_info[k].contrlid.."输出k"..k.."!",1,true)
				end
			end
			off2 = 1
		end
		local scenceX = aiObj:GetSceneData(10)
		if scenceX == 0 or scenceX % 11 == 0 then ----------------------------------------------------------------运算是否为第一次或者往后的每一次
			--aiObj:Say("条件符合，场景参数1为"..aiObj:GetSceneData(10).."！",1,true)
			for i = 746, 753, 1 do
				aiObj:ActiveSpawner( i , false )
			end
			local contrlmax = #contrltable
			aiObj:Say("取表长为"..contrlmax.."！",1,true)
			if  contrlmax >= 3 and off2 <= contrlmax then ------------------------------------------------------------如果有3户以上，则随机抽取其中的户主房间进行活动，循环到所有户主的数目后在进行全随机
				local rand = math.random(1 , #contrltable)
				aiObj:Say("赋值rand，获取随机数"..rand.."！",1,true)
				aiObj:ActiveSpawner(contrltable[rand].contrlvalue , true)
				aiObj:Say("开启控制器"..contrltable[rand].contrlvalue.."！",1,true)
				off2 = off2 + 1
				if contrltable[rand].sayid == 1 then---------------------------------------------通告全图
					aiObj:Say("$dialog3021",1,0) ---------------------------------金玫庄园
				elseif sayid == 2 then
					aiObj:Say("$dialog3022",1,0) ---------------------------------紫郁庄园
				elseif sayid == 3 then
					aiObj:Say("$dialog3023",1,0) ---------------------------------蓝岸香舍
				elseif sayid == 4 then
					aiObj:Say("$dialog3024",1,0) ---------------------------------离岸香舍
				elseif sayid == 5 then
					aiObj:Say("$dialog3025",1,0) ---------------------------------玫瑰香舍
				elseif sayid == 6 then
					aiObj:Say("$dialog3026",1,0) ---------------------------------蔷薇香舍
				elseif sayid == 7 then
					aiObj:Say("$dialog3027",1,0) ---------------------------------丽树香舍
				elseif sayid == 8 then
					aiObj:Say("$dialog3028",1,0) ---------------------------------罗兰香舍
				end
				scenceX = scenceX + 1
				aiObj:SetSceneData( 10 , scenceX )
			else
				aiObj:Say("没人买你房子",1,true)-----------------------------------------------------------------------全随机
				local rand = math.random(746 , 753)
				aiObj:Say("赋值rand，获取随机数"..rand.."！",1,true)
				aiObj:ActiveSpawner(rand,true)
				if rand == 746 then-------------------------------------------------------------通告全图
					aiObj:Say("$dialog3021",1,0) ---------------------------------金玫庄园
				elseif rand == 747 then
					aiObj:Say("$dialog3022",1,0) ---------------------------------紫郁庄园
				elseif rand == 748 then
					aiObj:Say("$dialog3023",1,0) ---------------------------------蓝岸香舍
				elseif rand == 749 then
					aiObj:Say("$dialog3024",1,0) ---------------------------------离岸香舍
				elseif rand == 750 then
					aiObj:Say("$dialog3025",1,0) ---------------------------------玫瑰香舍
				elseif rand == 751 then
					aiObj:Say("$dialog3026",1,0) ---------------------------------蔷薇香舍
				elseif rand == 752 then
					aiObj:Say("$dialog3027",1,0) ---------------------------------丽树香舍
				elseif rand == 753 then
					aiObj:Say("$dialog3028",1,0) ---------------------------------罗兰香舍
				end
				scenceX = scenceX + 1
				aiObj:SetSceneData( 10 , scenceX )
			end
		end
	end

end

function OnDeath(aiObj,idAttacker)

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

function OnScriptEvent(aiObj, who, param1, param2)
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
