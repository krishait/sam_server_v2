--[[
创建人：赵熙昀
用途：新手本卡西迪奥，世界boss卡西迪奥
]]--

local targetId = 0
local skillindex=1


function Main (aiObj) --战斗外
	aiObj:CameraLockLook(1,2576,0)
end

function Battle(aiObj) --战斗主函数
	if aiObj:TargetFirst() ~= ffffffffffffffff then
		local target = aiObj:TargetFirst()
		local skill =170
		local skill_level =1
		aiObj:CastSkill(target, skill, skill_level)
	end
	aiObj:CreateTimer(1, 4, 0, true, 0)	--- 创建1号定时器(用于 BOSS 释放技能）
	aiObj:CreateTimer(2, 9, 1, true, 0)	--- 创建1号定时器(用于说话）


end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
	---当计时器到时后如何操作。
	if timerid == 1 then
		if skillindex==1 then
			skillindex = skillindex+1
			aiObj:Say(aiObj:GetString(83, 1),1) --"世间的黑暗，皆将化为幻影"
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =266
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
		elseif skillindex == 2 then
			aiObj:Say(aiObj:GetString(83, 2),1)--"从我的面前消失！"
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =265
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			skillindex = skillindex+1
		elseif skillindex == 3 then
			aiObj:Say(aiObj:GetString(83, 3),1)--"哼！"
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =174
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
				aiObj:Say("$dialog763",1,0)
			end
			skillindex = skillindex+1
		else
			aiObj:Say(aiObj:GetString(83, 4),1) --"你怎敢违抗我的意志！"
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =170
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
			skillindex = 1
		end
	end
	if timerid == 2 then
	aiObj:Say("$dialog789",1,0)
	end
end




function OnDeath(aiObj,idAttacker)
	---aiObj:Say("我。。。输。。。了！",0)
	aiObj:Say("$dialog121",1,0)
	aiObj:ActiveSpawner(141,true)
end				--当AI对象死亡时会被调用
function OnReborn(aiObj)
end					--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
function OnStartCombat(aiObj)
end					--当战斗开始时调用，此调用早于Battle开始执行
function OnEndCombat(aiObj)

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
	aiObj:ClearAITask()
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
