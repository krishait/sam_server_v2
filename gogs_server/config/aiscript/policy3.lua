--[[
	创建人：田明东
	用途：测试服务器人数判断
]]--
function Main(aiObj)--主函数，在非战斗状态会被持续执行
aiObj:CreateTimer(1,5, 0,false, 0)	--- 创建1号定时器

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
	    if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 使用复活技能
             local target = aiObj:GetSelfID()
             local skill = 1249
             local skill_level = 1
             aiObj:CastSkill(target, skill, skill_level)
		 end
     end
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
