--[[
	创建人：guoshen
	用途：活动-藏宝图副本-荒弃水塔主控怪 5022
			活动-藏宝图副本-沙漠副本宝箱刷新怪 6157
			活动-藏宝图副本-雪原副本宝箱刷新怪 6175
			活动-藏宝图副本-雨林副本宝箱刷新怪 6456
			活动-藏宝图副本-雨林秘藏1副本主控怪 6462
			活动-藏宝图哥布林秘境主控怪7138
			活动-藏宝图哥布林秘境主控怪7139
]]--


--local B = aiObj:GetInstanceData(2)		--获取场景数据2

function Main(aiObj)--主函数，在非战斗状态会被持续执行
	local tid = aiObj:GetSelfTID()
	if tid == 5022 then
		aiObj:SetSceneData(1,0) -- 设置场景参数1=0
		if math.random(1,100)<= 70 then
			aiObj:ActiveSpawner(240,true)--激活或者取消控制器
		else
			aiObj:ActiveSpawner(241,true)--激活或者取消控制器
		end
	elseif tid == 6157 then
		if math.random(1,100)<= 70 then
			aiObj:CreateMine(5011)			--创建矿物沙漠副本真宝箱
		else
			aiObj:CreateMine(6170)			--创建矿物沙漠副本假宝箱
		end
	elseif tid == 6175 then
		if math.random(1,100)<= 70 then
			aiObj:CreateMine(6172)			--创建矿物雪原副本真宝箱
		else
			aiObj:CreateMine(6174)			--创建矿物雪原副本假宝箱
		end
	elseif tid == 6456 then
		if math.random(1,100)<= 70 then
			aiObj:CreateMine(6195)			--创建矿物雨林副本真宝箱
		else
			aiObj:CreateMine(6196)			--创建矿物雨林副本假宝箱
		end
	elseif tid == 6462 then
		if math.random(1,100)<= 70 then
			aiObj:ActiveSpawner(344,true)--激活或者取消控制器
		else
			aiObj:ActiveSpawner(345,true)--激活或者取消控制器
		end
	elseif tid == 7138 then
		aiObj:SetSceneData(1,0) -- 设置场景参数1=0
		aiObj:CreateTimer(1,3, 0, true, 0)	--- 创建1号定时器（用于定时检测场景参数1）
	elseif tid == 7139 then
		aiObj:SetSceneData(1,0) -- 设置场景参数1=0
		aiObj:CreateTimer(2,3, 0, true, 0)	--- 创建1号定时器（用于定时检测场景参数1）
		aiObj:CreateTimer(3,1, 1, true, 0)	--- 创建3号定时器（用于几率召唤传奇哥布林）
	end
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
function OnScriptEvent(aiObj, who, param1, pararm2) --当其他NPC给此对象发送策略时调用
	--玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为.
	--who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。

end
function OnSkillAttacked(aiObj, who, master, skill_id)--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id

end
function OnScriptTimer(aiObj, timerid, remain_count, arg)--当计时器到时后如何操作。
	if timerid == 1 then
		if  aiObj:GetSceneData(1) == 6 then		--获取某场景数据
			aiObj:CreateMob(955, 152, 0, 5, 0, 8)
			aiObj:SetSceneData(1,0) --重置场景参数
		end
	end
	if timerid == 2 then
		if  aiObj:GetSceneData(1) == 7 then		--获取某场景数据
			aiObj:CreateMob(955, 153, 0, 5, 0, 8)
			aiObj:SetSceneData(1,0) --重置场景参数
		end
	end
	if timerid == 3 then
		if math.random(1,1000)<= 5 then
			aiObj:CreateMob(8095, 153, -0.5, 88.2, -1.45, 2)
			aiObj:Say("$dialog2455",2,0)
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
function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
