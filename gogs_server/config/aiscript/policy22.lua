--[[
	创建人：guoshen
	用途：雪原1藏宝图光门检测
]]--
local off1 = 0
local off2 = 0
local off3 = 0

--[[local r = math.random(1,3)
print(r)
if r <= 1 then
print('a')
elseif r > 1 and r <= 2 then
print('b')
elseif (r > 2 and r <= 3) then
print('c')
end]]--

function Main (aiObj) --战斗外
 aiObj:CreateTimer(1,5, 0, true, 0)  ---创建1号定时器检测场景参数2001 2002 2003
 aiObj:SetSceneData(2004,0)	--修改某场景数据
 aiObj:SetSceneData(2005,0)	--修改某场景数据
 aiObj:SetSceneData(2006,0)	--修改某场景数据
end

function Battle(aiObj) --战斗主函数
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
    if timerid == 1 then
		local Random_Line = math.random(1,5)
		if aiObj:GetGlobalData(5) == 2 and aiObj:ServerID() == Random_Line then
			aiObj:SetGlobalData(5,0)
			local Door_Type = math.random(1,3)						--随机判断刷出大小秘境
			if Door_Type <= 1 then
				aiObj:SetSceneData(2004,1)
				aiObj:Say(aiObj:GetString(22, 1), 2, false)
			elseif Door_Type > 1 and Door_Type <= 2 then
				aiObj:SetSceneData(2005,1)
				aiObj:Say(aiObj:GetString(22, 1), 2, false)
			elseif Door_Type > 2 and Door_Type <= 3 then
				aiObj:SetSceneData(2006,1)
				aiObj:Say(aiObj:GetString(22, 2), 2, false)
			end
		end
		if aiObj:GetSceneData(2004) == 1	and off1 == 0  then	--获取某场景数据 开启低级光门1控制器
			off1 = 1
			aiObj:ActiveSpawner(412,true)	--激活或者取消控制器
			aiObj:CreateTimer(2,300, 1, true, 0)  ---创建1号定时器检测场景参数2001 2002 2003
			aiObj:SetGlobalData(4,1)
		end
		if aiObj:GetSceneData(2005) == 1	and off2 == 0  then	--获取某场景数据 开启低级光门2控制器
			off2 = 1
			aiObj:ActiveSpawner(413,true)	--激活或者取消控制器
			aiObj:CreateTimer(3,300, 1, true, 0)  ---创建1号定时器检测场景参数2001 2002 2003
			aiObj:SetGlobalData(4,1)
		end
		if aiObj:GetSceneData(2006) == 1	and off3 == 0 then	--获取某场景数据 开启高级光门控制器
			off3 = 1
			aiObj:ActiveSpawner(414,true)	--激活或者取消控制器
			aiObj:CreateTimer(4,900, 1, true, 0)  ---创建1号定时器检测场景参数2001 2002 2003
			aiObj:SetGlobalData(4,1)
		end
	end
	if timerid == 2 then
		if  aiObj:GetSceneData(2004) == 1	and off1 == 1 then
			off1 = 0
			aiObj:SetSceneData(2004,0)	--修改某场景数据
			aiObj:ActiveSpawner(412,false )	--激活或者取消控制器,设置场景参数2001为0
		end
	end
	if timerid == 3 then
		if  aiObj:GetSceneData(2005) == 1	and off2 == 1 then
			off2 = 0
			aiObj:SetSceneData(2005,0)	--修改某场景数据
			aiObj:ActiveSpawner(413,false )	--激活或者取消控制器，设置场景参数2002为0
		end
	end
	if timerid == 4 then
		if  aiObj:GetSceneData(2006) == 1	and off3 == 1 then
			off3 = 0
			aiObj:SetSceneData(2006,0)	--修改某场景数据
			aiObj:ActiveSpawner(414,false )	--激活或者取消控制器，设置场景参数2003为0
		end
	end
end
function OnDeath(aiObj,idAttacker)
end				--当AI对象死亡时会被调用
function OnReborn(aiObj)
end					--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
function OnStartCombat(aiObj)
end					--当战斗开始时调用，此调用早于Battle开始执行
function OnEndCombat(aiObj)
	aiObj:SelfDisappear()
end					--战斗结束时调用
function OnPathEnd(aiObj,pathid)
end				--当走完一条路线时调用
function OnKillTarget(aiObj,idWho)
end				--当杀死一个对象时调用
function OnGreeting(aiObj,who,faction)
end				--当服务NPC呗玩家对话时调用
--function OnScriptEvent(aiObj, who, param1, pararm2) 		--当其他NPC给此对象发送策略时调用
									--玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为。
									--who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。
function OnScriptEvent(aiObj,who,param1,param2)  --当沙暴龙发送1，1时，查询沙暴龙坐标
end
function OnSkillAttacked(aiObj, who, master, skill_id)
end		--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id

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
