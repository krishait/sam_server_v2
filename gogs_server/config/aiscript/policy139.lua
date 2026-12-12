--[[
	创建人：赵熙昀
	用途：诸神遗宝活动策略
]]--

local tishi ={
	[1] = "$dialog702",
	[2] = "$dialog703",
	[3] = "$dialog704",
	[4] = "$dialog705",
	[5] = "$dialog706",
	[6] = "$dialog708",
	[7] = "$dialog709",
	[8] = "$dialog710",
	[9] = "$dialog711",
	[10] = "$dialog712",
	[11] = "$dialog707",
}
local timers = 0
local targetId = 0
local monsterMax = 0
local mansterCount = 0
local poslist ={
	[1] = {x= -145,y=4.6,z=115.5},
	[2] = {x= -136.62,y=4.6,z=115.5},
	[3] = {x= -153.64,y=4.6,z=115.5},
	[4] = {x= -128.11,y=4.6,z=115.5},
	[5] = {x= -161.99,y=4.6,z=115.5},
}
local level = 0
local crlid ={
	[1] = 237,
	[2] = 238,
	[3] = 239,
}
local gametype = 1 --随机游戏类型
local playerID ={} --玩家ID

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
		aiObj:SetSceneData(1,0) -- 将场景参数1设置为0
		aiObj:SetSceneData(2,0) -- 将场景参数1设置为0
		aiObj:SetSceneData(10001,0) -- 将场景参数1设置为0
		aiObj:CreateTimer(5,8,1, false, 0)	--- 创建5号定时器（开场）
		--gametype = math.random(1,4)--随机游戏类型
end
function Battle(aiObj)

end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
--当计时器到时后如何操作。
	--副本刷怪操作
        if timerid == 1 then --心跳
        	--进入下一波
        	if aiObj:GetSceneData(1) == 0 and monsterMax == mansterCount then
        		level = level +1
        		monsterMax = 1*level
        		mansterCount =0
        		aiObj:Say(tishi[1],0)
        	end
        	--刷怪
	    	if level < 4 then
				if mansterCount < monsterMax then
					aiObj:ModifySceneData(1,1)
					mansterCount = mansterCount +1
					aiObj:CreateMob(4844, 131, poslist[mansterCount].x, poslist[mansterCount].Y, poslist[mansterCount].z,0)
				end
			elseif level < 10 then
				if mansterCount < monsterMax then
					aiObj:ModifySceneData(1,1)
					mansterCount = mansterCount +1
					local posid =math.random(1,3)
					aiObj:CreateMob(4844, 131, poslist[posid].x, poslist[posid].Y, poslist[posid].z,0)
				end
			else
				if mansterCount < monsterMax then
				aiObj:ModifySceneData(1,1)
				mansterCount = mansterCount +1
				local posid =math.random(1,5)
				aiObj:CreateMob(4844, 131, poslist[posid].x, poslist[posid].Y, poslist[posid].z,0)
				end
			end
        end

		if timerid == 5 then
			--根据随机游戏内容讲开场白。
			if gametype ==1 then	--开启称重量说明
				aiObj:Say("$dialog706",1,0)
			elseif gametype == 2 then--开启数个数说明
				aiObj:Say("$dialog706",1,0)
			elseif gametype == 3 then--开启青蛙过河说明
				aiObj:Say("$dialog706",1,0)
			elseif gametupe == 4 then--开启抢宝箱
				aiObj:Say("$dialog706",1,0)
			end

			aiObj:CreateTimer(6,15,0, false, 0)	--- 创建5号定时器（用于延迟刷怪）
		end
		if timerid ==6 then
			--根据游戏内容创建不同的心跳定时器
			if gametype ==1 then
				aiObj:CreateTimer(1,1,0, false, 0)	--- 创建1号游戏心跳（用于刷怪）
			elseif gametype == 2 then
				aiObj:CreateTimer(2,1,0, false, 0)	--- 创建1号游戏心跳（用于刷怪）
			elseif gametype == 3 then
				aiObj:CreateTimer(3,1,0, false, 0)	--- 创建1号游戏心跳（用于刷怪）
			elseif gametupe == 4 then
				aiObj:CreateTimer(4,1,0, false, 0)	--- 创建1号游戏心跳（用于刷怪）
			end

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
--自定方法**********************************************************************************
function GetplayerID ()
	if aiObj:IsSelfInCombat()==true then
		local playerTab={}
		local targetCount = aiObj:AggroCount()--获取仇恨列表中的对象个数
		local x=1
		for i = 1, targetCount  do
			if aiObj:IsTargetPlayer(aiObj:AggroValue(i)) ==true then--判断目标是否玩家
				playerTab[x]=aiObj:AggroValue(i)
				x = x+1
			end
		end
		return playerTab{}
	else
		return false
	end
end
