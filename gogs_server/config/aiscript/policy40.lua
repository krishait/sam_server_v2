--[[
	创建人：江厚博
	用途：60级史诗任务-守卫战 8243
]]--
local off1 = false
local off2 = false
local off3 = false
local off4 = false

function Main (aiObj) --战斗外
	aiObj:SetSceneData(1,0)  --- 判断刷怪
	aiObj:SetSceneData(2,0)
	aiObj:SetSceneData(3,0)
    ---aiObj:Say("$dialog1603",1,0) --开场对话
     local tid = aiObj:GetSelfTID()
	 if tid == 8300 then ---科罗尔
         aiObj:CreateTimer(1, 5, 1, false, 0)
     end
	if tid == 8301 then ---主控怪
		 aiObj:CreateTimer(4, 28, 1, false, 0) -- 刷第一波怪
     end
	 if tid == 8362 then
		aiObj:Say(aiObj:GetString(40, 3), 0, true)--说一句话
		aiObj:CreateTimer(9, 2, 0, false, 0) -- 创建定时器 检测说话
		aiObj:CreateTimer(10, 5, 1, false, 0) -- 创建定时器 检测说话
	 end
end
function Battle(aiObj)

end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1  then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
            aiObj:Say(aiObj:GetString(40, 1), 0, true)--说一句话，前进
			aiObj:AddMoveTask(173.4477,-15.7664,53.2191)			--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
			aiObj:CreateTimer(2, 10, 1, false, 0)	--创建一个定时器
		end
		if timerid == 2 then
			aiObj:Say(aiObj:GetString(40, 2), 0, true)--说一句话，前进
			aiObj:AddMoveTask(166.6788,-16.0064,74.9171)			--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
			aiObj:CreateTimer(3, 13, 1, false, 0)	--创建一个定时器
		end
		if timerid == 3 then
			aiObj:ActiveSpawner(562,true)--激活或者取消控制器
				aiObj:SelfDisappear()
			--aiObj:CastSkill(target, 1253, 1)	--对某目标释放技能，效果同策略,有可能会延迟，也有几率放不出来
		end
		if timerid == 4 then
			aiObj:ActiveSpawner(534,true)--激活或者取消控制器
			aiObj:CreateTimer(5, 2, 0, true, 0) -- 创建定时器 检测场景参数1
		end
		if timerid == 5 then
			local data = aiObj:GetSceneData(1)
			if data == 3 then
			aiObj:ActiveSpawner(535,true)--激活或者取消控制器
			aiObj:CreateTimer(6, 2, 0, true, 0) -- 创建定时器 检测场景参数2
			aiObj:RemoveTimer(5)
			end
		end
		if timerid == 6 then
			local data = aiObj:GetSceneData(2)
			if data == 3 then
			aiObj:ActiveSpawner(536,true)--激活或者取消控制器
			aiObj:CreateTimer(7, 2, 0, true, 0) -- 创建定时器 检测场景参数1,2
			aiObj:RemoveTimer(6)
			end
		end
		if timerid == 7 then
			local data1 = aiObj:GetSceneData(1)
			local data2 = aiObj:GetSceneData(2)
				if data1 == 5 and data2 == 5 then
			aiObj:ActiveSpawner(537,true)--激活或者取消控制器
			aiObj:CreateTimer(8, 2, 0, true, 0) -- 创建定时器 检测场景参数1
			aiObj:RemoveTimer(7)
				end
		end
		if timerid == 8 then
			local data = aiObj:GetSceneData(1)
			if data == 9 then
			aiObj:ActiveSpawner(538,true)--激活或者取消控制器
			aiObj:CreateTimer(9, 2, 0, true, 0) -- 创建定时器 检测场景参数3
			aiObj:RemoveTimer(8)
			end
		end


		if timerid == 9 then
			local data3 = aiObj:GetSceneData(3)
			local data2 = aiObj:GetSceneData(2)
			local data1 = aiObj:GetSceneData(1)
			if data1 >= 3 and off1 == false then
			aiObj:Say(aiObj:GetString(40, 5), 0, true)--说一句话
			off1 = true
			end
			if data1 >= 5 and data2 >= 5 and off2 == false then
			aiObj:Say(aiObj:GetString(40, 6), 0, true)--说一句话
			off2 = true
			end
			if data1 >= 9 and off3 == false then
			aiObj:Say(aiObj:GetString(40, 7), 0, true)--说一句话
			off3 = true
			end
			if data3 >= 1 and off4 == false then
			aiObj:Say(aiObj:GetString(40, 8), 0, true)--说一句话
			off4 = true
			aiObj:RemoveTimer(9)
			end
		end
		if timerid == 10 then
			aiObj:Say(aiObj:GetString(40, 4), 0, true)--说一句话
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


