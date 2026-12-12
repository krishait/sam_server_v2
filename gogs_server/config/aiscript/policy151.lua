--[[
	创建人：田明东
	用途：测试普通吸附_限时
]]--
--BOSS能力列表
local skills_list = {
	[1] ={id=29,skilltime =5.5,name ="龙卷"},-- "头槌"}
    [2] ={id=29,skilltime =5.5,name ="龙卷"},--"龙卷"}
	[3] ={id=29,skilltime =5.5,name ="龙卷"},-- "沙痰"}
	[4] ={id=29,skilltime =5.5,name ="龙卷"},-- "扫尾"}g
	[5] ={id=29,skilltime =5.5,name ="龙卷"},-- "龙车光环"}
	[6] ={id=29,skilltime =5.5,name ="龙卷"},--"倒地"}
	[7] = {id=29,skilltime =5.5,name ="龙卷"},--钻地"}
                    }
local stageHp1 = 0.8 --- BOSS 血量控制
local stageHp2 = 0.4 --- BOSS 血量控制2
local state = 0
local QTE	= 0
	--[[
		0=使用普攻自动AI，只有在此状态下才，才会激活触发状态。
		1=头槌  触发状态，近战小招
		2=龙卷  触发状态，近战大招
		3=沙痰  触发状态，远程中招
		4=扫尾  触发状态，远程中招
		5=龙车  触发状态，通用大招
		6=Break 强制状态，QTE触发时进入强制状态，倒地，在固定时间后恢复
		7=钻地冲锋  强制状态，当BOSS开始进行阶段提升时，使用钻地冲锋。
	]]

local skill_target = 0--技能的使用目标
local stage =0--BOSS阶段
local skillFlag = 0 --技能释放中标记
function Main(aiObj)--主函数，在非战斗状态会被持续执行
    aiObj:CameraLockLook(1,1,10)
end
function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
	---aiObj:Say("变异沙暴龙！开始！",0)
	aiObj:CameraLockLook(1,1,10)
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
	state =6
	aiObj:ClearAITask()
	aiObj:RemoveTimer(2)
	if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 倒地
		local target = aiObj:GetSelfID()
		aiObj:CastSkill(target, skills_list[state].id, 1)	--使用技能
		---aiObj:Say("倒地！",0)
		aiObj:CreateTimer(2,skills_list[6].skilltime,1, true, 0)
		skillFlag =1
	end
end
function OnSkillEnd(aiObj, skillid)				---当自身技能结束调用，现在无效
	---aiObj:Say("接口生效！",0)
	if skillid ~= 93 then
		---aiObj:Say("技能："..skillid.."释放结束",0)
		skillFlag = 0
		state =0
	end
end

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
