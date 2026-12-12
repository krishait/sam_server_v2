--[[
	创建人：江厚博
	用途：60级史诗任务-护送瑞文 8373
]]--
local off1 = true  --低血量预警1
local off2 = true  --低血量预警2

function Main (aiObj) --战斗外


    ---aiObj:Say("$dialog1603",1,0) --开场对话
     local tid = aiObj:GetSelfTID()
	 if tid == 8374 then ---瑞文
		aiObj:SetSceneData(1,0)  --- 判断刷怪
		aiObj:Say("$dialog2500",0,0)
         aiObj:CreateTimer(1, 5, 1, false, 0)
     end
	if tid == 8385 then ---艾莎
		 aiObj:Say(aiObj:GetString(42, 11), 0, true)  --说一句话，出生喊话，你这个卑鄙的人
		 aiObj:CreateTimer(16, 6, 1, false, 0)
     end
end
function Battle(aiObj)
	 local tid = aiObj:GetSelfTID()
	 if tid == 8374 then ---瑞文
         aiObj:CreateTimer(17, 2, 0, false, 0)	--检测瑞文血量
     end
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1  then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
            aiObj:Say(aiObj:GetString(42, 1), 0, true)--说一句话，跟着我，我被追杀
			aiObj:AddMoveTask(-112.7652,-1.873747,41.25615)			--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
			aiObj:CreateTimer(2, 10, 1, false, 0)	--创建一个定时器
		end
		if timerid == 2 then
			aiObj:Say(aiObj:GetString(42, 2), 0, true)--说一句话，奇怪为何没人
			aiObj:AddMoveTask(-109.1581,-1.079398,10.99768)			--移动到指第一波怪
			aiObj:CreateTimer(3, 10, 1, false, 0)	--创建一个定时器
		end
		if timerid == 3 then
			aiObj:Say(aiObj:GetString(42, 3), 0, true)--说一句话，我感受到邪恶的气息
			aiObj:CreateTimer(4, 2, 1, false, 0)	--创建一个定时器
		end
		if timerid == 4 then
			aiObj:ActiveSpawner(563,true)--激活或者取消控制器，激活第一波怪
			aiObj:CreateTimer(5, 2, 0, false, 0) -- 创建定时器 检测场景参数1
		end
		if timerid == 5 then
			local data = aiObj:GetSceneData(1)
			if data >= 4 then 	--杀完第一波怪
			aiObj:CreateTimer(6, 10, 1, false, 0) -- 创建定时器
			aiObj:Say(aiObj:GetString(42, 4), 0, true)--说一句话，看来我们被盯上了
			aiObj:AddMoveTask(-98.71188,-0.328414,-33.65234)			--移动到第二波怪
			aiObj:RemoveTimer(5)
			end
		end
		if timerid == 6 then
			aiObj:Say(aiObj:GetString(42, 5), 0, true)--说一句话，小心！
			aiObj:CreateTimer(7, 2, 1, false, 0)	--创建一个定时器
		end
		if timerid == 7 then
			aiObj:ActiveSpawner(564,true)--激活或者取消控制器，激活第二波怪
			aiObj:CreateTimer(8, 2, 0, false, 0) -- 创建定时器 检测场景参数1
		end
		if timerid == 8 then
			local data = aiObj:GetSceneData(1)
			if data >= 10 then    --杀完第二波怪
			aiObj:CreateTimer(9, 10, 1, false, 0) -- 创建定时器
			aiObj:CreateTimer(10, 12, 1, false, 0) -- 创建定时器
			aiObj:Say(aiObj:GetString(42, 6), 0, true)--说一句话，继续前进
			aiObj:AddMoveTask(-54.65619,-0.3709474,-58.3691)			--移动到第三波怪
			aiObj:RemoveTimer(8)
			end
		end
		if timerid == 9 then
			aiObj:ActiveSpawner(565,true)--激活或者取消控制器，激活第三波怪
			aiObj:CreateTimer(11, 2, 0, false, 0) -- 创建定时器，检测参数1
		end
		if timerid == 10 then
			aiObj:Say(aiObj:GetString(42, 7), 0, true)--说一句话，怎么会有德鲁伊？
		end
		if timerid == 11 then
			local data = aiObj:GetSceneData(1)
			if data >= 16 then    --杀完第三波怪
			aiObj:Say(aiObj:GetString(42, 8), 0, true)--说一句话，我有种不好的预感
			aiObj:CreateTimer(12, 10, 1, false, 0) -- 创建定时器
			aiObj:AddMoveTask(-27.95489,-0.4496021,-57.37844)			--移动到第四波怪
			aiObj:RemoveTimer(11)
			end
		end
		if timerid == 12 then
			aiObj:ActiveSpawner(566,true)--激活或者取消控制器，激活第四波怪
			aiObj:CreateTimer(13, 5, 1, false, 0) -- 创建定时器
		end
		if timerid == 13 then
			aiObj:Say(aiObj:GetString(42, 9), 0, true)--说一句话，着一定是误会
			aiObj:CreateTimer(14, 2, 0, false, 0) -- 创建定时器，检测参数1
		end
		if timerid == 14 then
			local data = aiObj:GetSceneData(1)
			if data >= 17 then    --杀完第四波怪
			--aiObj:CreateTimer(15, 4, 1, false, 0) -- 创建定时器
			aiObj:Say(aiObj:GetString(42, 10), 0, true)--说一句话，感谢
			aiObj:RemoveTimer(14)
			end
		end
		--if timerid == 15 then

		--end

		if timerid == 16 then
			aiObj:Say(aiObj:GetString(42, 12), 0, true)--说一句话，话不多说
			aiObj:CreateTimer(18, 3, 1, false, 0) -- 创建定时器
		end

		if timerid == 17 then

			local hp,max_hp = aiObj:GetSelfHP()
			if hp/max_hp < 0.5 and off1 == true then
				aiObj:Say("$dialog2501",0,0)
				off1 = false
			end
			if hp/max_hp < 0.2 and off2 == true then
				aiObj:Say("$dialog2502",0,0)
				off2 = false
			end
		end
		if timerid == 18 then
			 aiObj:ChangeFaction(9)
		end
end
function OnDeath(aiObj,idAttacker)
	 local tid = aiObj:GetSelfTID()
	 if tid == 8374 then ---瑞文
		aiObj:Say("$dialog2503",0,0)
     end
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


