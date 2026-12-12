--[[
	创建人：zxy
	用途：艾格拉策略
]]--




--创建技能列表

local skillList ={
	[1] = 9 ,
	[2] = 10 ,
	[3] = 11 ,
	[4] = 14,
}
local skillNum = table.getn(skillList) --技能总数

function Main (aiObj) --战斗外
--aiObj:Say("我是艾格拉a",1,0)
end
function Battle(aiObj) --战斗主函数
		local target = aiObj:GetSelfID()
		local skill =189
		local skill_level =1
		aiObj:CastSkill(target, skill, skill_level)
		aiObj:CreateTimer(2, 1, 1, true, 0)	--- 自杀倒计时
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then --释放技能
		local x = math.random(1,4)
		---aiObj:Say("随机到技能"..skillList[x], 2)
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			aiObj:CastSkill(target, skillList[x], 1)
		end
	end
		if timerid == 2 then --释放技能

			aiObj:RemoveTimer(1)
		   aiObj:ClearAITask()
		     if aiObj:GetSelfID() ~= ffffffffffffffff then
						local target = aiObj:GetSelfID()
                        local skill =189
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
		     end
	end



end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用

		aiObj:SetSceneData(2,1)
end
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
