--[[
	创建人：zhukewei
	用途: 迷宫刷怪脚本
]]--
local scene = 0
off1=0



function Main (aiObj) --战斗外

local tid = aiObj:GetSelfTID()
	if tid == 19232 then ---主控怪
		aiObj:CreateTimer(1,1,0, true, 0)
		--aiObj:Say("3定时器创建",1,0)
	end
	if tid == 19251 then ---自杀出本怪
		aiObj:CreateTimer(2,1,0, true, 0)
	end
	if tid == 21319 then ---宝箱关主控怪
		aiObj:CreateTimer(3,1,0, true, 0)
	end
	if tid == 21903 then ---沙漠策略执行怪
		aiObj:CreateTimer(10,2,1, true, 0)
	end
	if tid == 21908 then ---沙漠策略执行怪
		aiObj:CreateTimer(19,1,0, true, 0)
	end
	if tid == 21904 then ---雨林策略执行怪
		aiObj:CreateTimer(11,2,1, true, 0)
	end
	if tid == 21905 then ---从林策略执行怪
		aiObj:CreateTimer(12,2,1, true, 0)
	end
	if tid == 21906 then ---冰原策略执行怪
		aiObj:CreateTimer(13,2,1, true, 0)
	end
	if tid == 21907 then ---秘法策略执行怪
		aiObj:CreateTimer(14,2,1, true, 0)
	end
end
function Battle(aiObj)---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消

    end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
    if timerid == 1 then
		if off1 == 0 then
		local scene = aiObj:GetSceneData(501)+831
			aiObj:ActiveSpawner(scene,true) ---开启怪物控制器
			off1=1
		end
		--aiObj:Say("1号定时器结束",1,0)
	end
	if timerid == 2 then
		--aiObj:Say("2号定时器开始",1,0)
		local id=aiObj:GetSelfID()
		if aiObj:GetSceneData(1000)>=10 then
			local target = id
			local skill = 2000
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			--aiObj:Say("2号定时器释放技能",1,0)
		end
		--aiObj:Say("2号定时器结束",1,0)
	end
	if timerid == 3 then
		if aiObj:GetSceneData(1010)==1 then
			aiObj:ActiveSpawner(905,true) ---开启怪物控制器
		elseif aiObj:GetSceneData(1010)==2 then
			aiObj:ActiveSpawner(906,true) ---开启怪物控制器
		end
	end

	---------------------------地图策略--------------------------------
	if timerid == 10 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2189
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(20,2,1, true, 0)
	end
	if timerid == 11 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2190
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(21,2,1, true, 0)
	end
	if timerid == 12 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2191
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(22,2,1, true, 0)
	end
	if timerid == 13 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2192
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(23,2,1, true, 0)
	end
	if timerid == 14 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2193
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(24,2,1, true, 0)
	end
	if timerid == 19 then
		if aiObj:GetSceneData(1020)>= 1 then
			local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2188
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:SetSceneData(1020,0)
		end
	end
	--------------------------------------------------
	if timerid == 20 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2180
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(10,2,1, true, 0)
	end
	if timerid == 21 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2181
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(11,2,1, true, 0)
	end
	if timerid == 22 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2182
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(12,2,1, true, 0)
	end
	if timerid == 23 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2183
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(13,2,1, true, 0)
	end
	if timerid == 24 then
		local tid = aiObj:GetSelfTID()
			local target = tid
			local skill = 2184
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(14,2,1, true, 0)
	end
end----结束function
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
     local tid = aiObj:GetSelfTID()
	 aiObj:Say("到消息了这一步",0)
	 if tid == 18448 then ---柱子
	       ---接收到消息后，对布鲁克透明怪使用大跳
			 aiObj:Say("收到消息了！",0)
		     if who ~= ffffffffffffffff then
			     local target = who
			     local skill = 2003
			     local skill_level =1
				 aiObj:Say("释放技能2003",0)
                 aiObj:CastSkill(target, skill, skill_level)
			     ---aiObj:Say("布鲁克对透明怪放技能了！",0)
		     end
		     aiObj:CreateTimer(1,5, 1, true, 0)	--- 创建37号定时器（用于走路径）

	 end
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


