--[[
	创建人：gexinxin
	用途：圣诞节日副本
	金色宝箱id 10096
   银色宝箱id 10097
   铜色宝箱id 10098
   主控怪 id10095
]]--

local skilllevel = 1
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
	aiObj:SetSceneData(6,0)--场景参数6，用于判断礼物盒是否采完
	aiObj:SetSceneData(7,0)--场景参数7，用于判断宝箱死亡
local tid = aiObj:GetSelfTID()
	if tid == 10095 then
		 aiObj:CreateTimer(1, 1, 0, false , 0)--创建定时器1，用于每一秒检测一次场景参数，判断刷金色宝箱
	     aiObj:CreateTimer(2, 180, 1, false , 0)--创建定时器2，用于三分钟后控制银铜宝箱。
         aiObj:CreateTimer(3, 1, 0, false, 0)--创建定时器3，判断宝箱死亡，主控怪自杀
	 end
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消

end

---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
		 if timerid == 1 then
		     if aiObj:GetSceneData(6) >= 25 then
			     aiObj:ActiveSpawner(708,false)--关闭所有礼物盒矿
			     aiObj:ActiveSpawner(709,true)--采集25个礼物盒，激活金色宝箱控制器
			  end
         end
		 if timerid == 2 then
		     if aiObj:GetSceneData(6) >= 0 and aiObj:GetSceneData(6) < 15 then
			    aiObj:ActiveSpawner(708,false)--关闭所有礼物盒矿
			    aiObj:ActiveSpawner(711,true)--采集礼物盒小于16，开启铜色宝箱
			 end
			 if aiObj:GetSceneData(6) >= 15 and aiObj:GetSceneData(6) <= 24 then
				aiObj:ActiveSpawner(708,false)--关闭所有动物矿
				aiObj:ActiveSpawner(710,true)--采集动物大于15小于24，开启银色宝箱
			 end
		 end
		--[[ if timerid == 3 then
		     if aiObj:GetSceneData(7) >= 1 then
				 aiObj:CreateTimer(4, 1, 1, false, 0)
			  end
         end
		 if timerid == 4 then
		     if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 自杀
                        local target = aiObj:GetSelfID()
                        local skill = 189
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
			  end
         end]]--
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
