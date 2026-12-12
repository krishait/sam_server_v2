--[[
	创建人：guoshen
	用途：星月池塘主控  tid 1138 初始软泥怪 tid == 4297 中央软泥怪 tid == 4294 食人花 tid == 1169
]]--
local skilllevel = 1
function Main (aiObj) --战斗外
	local tid = aiObj:GetSelfTID()
		if tid == 1138 then ---主控怪
			if aiObj:GetInstanceDifficulty()>2 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
				skilllevel=2
			else
				skilllevel=1
			end
			local InsureTimes =1
			aiObj:CreateTimer(1, 1, 0, true, 0)
			aiObj:SetSceneData(10,0)	--修改某场景数据，用于初始化软泥怪行进策略场景参数。
			aiObj:SetSceneData(11,0)	--修改某场景数据，用于初始化中央软泥怪变大策略。
		elseif tid == 4297 then --- 初始软泥怪
			aiObj:CreateTimer(3, 10, 1, true, 0) --- 软泥怪出生十秒后消失并修改场景参数
			if aiObj:GetSceneData(10) >= 1 then
				aiObj:AddMoveTask(28.6,12.6,153.33)		--场景参数等于1时，软泥怪移动到中央
			end
		elseif tid == 4294 then --- 中央软泥怪
			aiObj:CreateTimer(5, 5, 1, true, 0)--用于喊话。
			aiObj:CreateTimer(2, 2, 0, true, 0)--用于检测场景参数11
		elseif tid == 1169 then	-- 食人花
			aiObj:CreateTimer(6,15, 3, true, 0)	--- 释放喷吐
		elseif tid == 4296 then -- 初始食人花
			aiObj:CreateTimer(4,5, 0, true, 0) ------释放地狱技能
		end
end

function Battle(aiObj) --战斗主函数

end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then
		if aiObj:GetSceneData(10) == 4 then
			aiObj:CreateTimer(7, 10, 9, true, 0)
			aiObj:ActiveSpawner(397,false)	--激活或者取消控制器
			aiObj:ActiveSpawner(398,false)	--激活或者取消控制器
			aiObj:ActiveSpawner(399,false)	--激活或者取消控制器
			aiObj:ActiveSpawner(400,false)	--激活或者取消控制器
		end
		if aiObj:GetSceneData(11)>= 4   then
			aiObj:ActiveSpawner(208,true) -- 开启boss控制器
		end
	end
	if timerid == 2 then
		if aiObj:GetSceneData(11) ==1  then
			--aiObj:Say("$dialog528",1,0) --说一句话
			aiObj:ChangeStrongFactor(0.6, 2000)  -- 改变强壮系数。
			--aiObj:ActiveSpawner(397,false)	--激活或者取消控制器

		end
		if aiObj:GetSceneData(11) ==2  then
			aiObj:ChangeStrongFactor(0.7, 2000) -- 改变强壮系数。
			--aiObj:ActiveSpawner(398,false)	--激活或者取消控制器
		end
		if aiObj:GetSceneData(11) ==3  then
			aiObj:ChangeStrongFactor(0.8, 2000) -- 改变强壮系数。
			--aiObj:ActiveSpawner(399,false)	--激活或者取消控制器
		end
		if aiObj:GetSceneData(11) ==4 then
			aiObj:ChangeStrongFactor(1, 2000) -- 改变强壮系数。
			aiObj:ActiveSpawner(208,true) -- 开启boss控制器
			aiObj:SelfDisappear() -- 自消失
		end
	end
	if timerid == 3  then --and aiObj:GetSceneData(11)<=5
		aiObj:ModifySceneData(11,1)	--修改某场景数据
		aiObj:SelfDisappear() -- 自消失
	end

	if timerid == 4  then -----初始是食人花放技能
		if skilllevel == 2 then -----进行地狱判定
			 local target = aiObj:TargetFirst()
			 local skill = 1366
			 local skill_level =skilllevel
			 aiObj:CastSkill(target, skill, skill_level)
		end
	end


	if timerid ==5 then
		aiObj:Say("$dialog527",1,0)--说一句话
	end
	if timerid == 6 then
		 local target = aiObj:TargetFirst()
		 local skill = 298
		 local skill_level =skilllevel
		 aiObj:CastSkill(target, skill, skill_level)
    end
	if timerid ==7 and InsureTimes == 1 then
		aiObj:SetSceneData(11,4)	--修改某场景数据
		aiObj:SetSceneData(10,0)	--修改某场景数据
		InsureTimes = 0
	end
end






function OnDeath(aiObj,idAttacker)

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
