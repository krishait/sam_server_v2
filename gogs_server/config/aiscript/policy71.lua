--[[
    创建人：朱可为
	用途：3v3死亡竞速
]]--
local off1 = 0---十秒倒计时后，激活第一波蓝色方小恶魔和第一波红色方小恶魔
local off2 = 0---激活第二波蓝色方小恶魔并激活蓝色方追击怪
local off3 = 0---激活第三波蓝色方大恶魔
local off4 = 0---关闭蓝方空气墙1
local off5 = 0---激活第四波蓝色方大恶魔
local off6 = 0---激活第五波蓝色方深渊领主
local off7 = 0---关闭蓝方空气墙2
local off8 = 0---激活第六波蓝色方深渊领主
local off9 = 0---关闭蓝方空气墙3
local off10 = 0---激活第二波红色方小恶魔并激活红色方追击怪
local off11 = 0---激活第三波红色方大恶魔
local off12 = 0---关闭红方空气墙1
local off13 = 0---激活第四波红色方大恶魔
local off14= 0---激活第五波红色方深渊领主
local off15 = 0---关闭红方空气墙2
local off16 = 0---激活第六波红色方深渊领主
local off17 = 0---关闭红方空气墙3

function Main (aiObj) --战斗外
		local tid = aiObj:GetSelfTID()
		if tid == 12093 then ---主控怪
			aiObj:SetSceneData(1,0)  --- 判断红方小怪击杀分数
			aiObj:SetSceneData(2,0)  --- 判断蓝方小怪击杀分数
			aiObj:Say("主客观",1,true)
			aiObj:CreateTimer(1, 10, 1, false, 0)
			aiObj:CreateTimer(2, 2, 0, false, 0)
		elseif tid == 12088 or tid == 12089 then ---两个追击怪
			--aiObj:Say("fire birth！",0)
			aiObj:CreateTimer(3, 10, 0, false, 0)
			--aiObj:Say("3timer birth",0)
		end
end

function Battle(aiObj)
--[[local tid = aiObj:GetSelfTID()
if tid == 12088 or tid == 12089 then ---两个追击怪
			aiObj:CreateTimer(3, 10, 0, true, 0)
			aiObj:CreateTimer(4, 10, 0, true, 0)
end]]
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
	if timerid == 1 then--倒计时结束第一波怪物刷新
		if aiObj:GetSceneData(1)==0 and aiObj:GetSceneData(2)==0  then
			aiObj:ActiveSpawner(760,true)--激活红蓝双方第一波怪物
			aiObj:Say("定时器1激活",1,true)
		end
		aiObj:RemoveTimer(1)	--删除定时器1
	end
	if timerid == 2 then
		if aiObj:GetSceneData(2) >= 5 and aiObj:GetSceneData(2) < 10 and off2 == 0  then
			aiObj:ActiveSpawner(766,true)--激活蓝色方第二波怪物并激活红方追击怪
			aiObj:Say("1",1,true)
			off2=1
		end
		if aiObj:GetSceneData(1) >= 5 and aiObj:GetSceneData(1) < 10 and off10==0 then
			aiObj:ActiveSpawner(761,true)--激活红色方第二波怪物并激活蓝方追击怪
			aiObj:Say("2",1,true)
			off10=1
		end
		if aiObj:GetSceneData(2) >= 10 and aiObj:GetSceneData(2) < 15 and off4==0 then
			aiObj:ActiveSpawner(767,true)--激活蓝色方第三波怪物
			aiObj:Say("3",1,true)
			aiObj:ActiveSpawner(757,false)--关闭蓝方空气墙1
			off4=1
		end
		if aiObj:GetSceneData(1) >= 10 and aiObj:GetSceneData(1) < 15 and off12==0 then
			aiObj:ActiveSpawner(762,true)--激活红色方第三波怪物
			aiObj:Say("4",1,true)
			aiObj:ActiveSpawner(754,false)--关闭红方空气墙1
			off12=1
		end
		if aiObj:GetSceneData(2) >= 15 and aiObj:GetSceneData(2) < 20 and off5 == 0  then
			aiObj:ActiveSpawner(768,true)--激活蓝色方第四波怪物
			off5=1
		end
		if aiObj:GetSceneData(1) >= 15 and aiObj:GetSceneData(1) < 20 and off13 == 0  then
			aiObj:ActiveSpawner(763,true)--激活红色方第四波怪物
			off13=1
		end
		if aiObj:GetSceneData(2) >= 20 and aiObj:GetSceneData(2) < 25 and off6 == 0 and off7 == 0 then
			aiObj:ActiveSpawner(769,true)--激活蓝色方第五波怪物
			aiObj:ActiveSpawner(758,false)--关闭蓝方空气墙2
			off6=1
			off7=1
		end
		if aiObj:GetSceneData(1) >= 20 and aiObj:GetSceneData(1) < 25 and off14 == 0 and off15 == 0 then
			aiObj:ActiveSpawner(764,true)--激活红色方第五波怪物
			aiObj:ActiveSpawner(755,false)--关闭红方空气墙2
			off14=1
			off15=1
		end
		if aiObj:GetSceneData(2) >= 25 and aiObj:GetSceneData(2) < 30 and off8==0 then
			aiObj:ActiveSpawner(770,true)--激活蓝色方第六波怪物
			off8=1
		end
		if aiObj:GetSceneData(1) >= 25 and aiObj:GetSceneData(1) < 30 and off16==0 then
			aiObj:ActiveSpawner(765,true)--激活红色方第六波怪物
			off16=1
		end
		if aiObj:GetSceneData(2) >= 30 and aiObj:GetSceneData(2) < 35 and off9 == 0 then
			aiObj:ActiveSpawner(759,false)--关闭蓝方空气墙3
			off17=1
		end
		if aiObj:GetSceneData(1) >= 30 and aiObj:GetSceneData(1) < 35 and off17 == 0 then
			aiObj:ActiveSpawner(756,false)--关闭红方空气墙3
			off9=1
		end
	end
	if timerid == 3  then --定时3到时释放火球
		aiObj:Say("come to 3timer",0)
		local tid = aiObj:GetSelfTID()
		if tid == 12088 then
		aiObj:Say("88 skill",0)
			local target = 12088
			local skill = 1544
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:Say("88skill over",0)
		end
		if tid == 12089 then
		aiObj:Say("89 skill ",0)
			local target = 12089
			local skill = 1544
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:Say("89skill over",0)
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
