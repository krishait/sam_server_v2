--[[
	创建人：王天文
	用途：75级副本Boss-真理女神
]]--
local skilllevel = 1

function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()--取得自己的ID
		if tid == 8147 then -------真理女神
				if aiObj:GetInstanceDifficulty()>2 then ---读取副本难度，并设置技能等级，大于2位地狱或者炼狱
					skilllevel=2
			    else
					skilllevel=1
			    end
		end
		if tid == 8382 then
			    aiObj:CreateTimer(9, 1, 1, false, 0)  -------矿物怪
		end
		if tid == 8388 then
			    aiObj:CreateTimer(10, 1, 1, false, 0)  -------矿物怪
		end
end
function Battle(aiObj)   ---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
local tid = aiObj:GetSelfTID()--取得自己的ID
		if tid == 8147 then
				aiObj:CreateTimer(1, 5, 1, true, 0)  -------战斗定时器1，用于释放技能1-真理裁决
				aiObj:Say(aiObj:GetString(36, 1),1) --------接受真理的裁决!
		end
		if tid == 8241 then
				aiObj:CreateTimer(5, 8, 0, true, 0)  -------重伤恶魔
		end
		if tid == 8246 then
				aiObj:CreateTimer(6, 8, 0, true, 0)  -------重伤天使
		end

end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then -----真理裁决

        aiObj:Say(aiObj:GetString(36, 2),1) --------接受真理的裁决!
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill =1048
                    local skill_level = skilllevel
                    aiObj:CastSkill(target, skill, skill_level)
            end
		aiObj:RemoveTimer(1)
		aiObj:CreateTimer(2, 9, 1, true, 0) -----技能2-正义审判or邪恶褒奖
    end

	if timerid == 2 then -----开启Buff矿
		local x , y , z = aiObj:GetSelfPos()
	    aiObj:Say(aiObj:GetString(36, 6),1) --------接受真理的裁决!
		aiObj:CreateMob(8383, 165, x+4, y, z+4, 0)
		aiObj:CreateMob(8390, 165, x-4, y, z-4, 0)
		aiObj:RemoveTimer(2)
		aiObj:CreateTimer(3,8, 1, true, 0) -----技能2-正义审判or邪恶褒奖
    end

	if timerid == 3 then 	---------------正义审判释放或者邪恶褒奖释放
          local rand = math.random(1,5)
		if rand <=3 then
		         aiObj:Say("$dialog2499",1,0) ------------黑转白BUFF提示
				 aiObj:CreateTimer(7, 8, 1, true, 0) ----------正义审判
		else
		         aiObj:Say("$dialog2498",1,0) ------------白转黑BUFF提示
				 aiObj:CreateTimer(8, 8, 1, true, 0) ----------邪恶褒奖
		end
			aiObj:RemoveTimer(3)

	end

	if timerid == 7 then -----最终仪式释放
	 aiObj:Say(aiObj:GetString(36, 3),1) --------接受真理的裁决!
				if aiObj:TargetFirst() ~= ffffffffffffffff then -------正义审判
					local target = aiObj:TargetFirst()
						local skill =1049
						local skill_level =skilllevel
						aiObj:CastSkill(target, skill, skill_level)
				end
			 aiObj:CreateTimer(4, 10, 1, true, 0) -----技能4-最终审判
			 aiObj:RemoveTimer(7)
    end
		if timerid == 8 then -----最终仪式释放
	         aiObj:Say(aiObj:GetString(36, 4),1) --------接受真理的裁决!
				if aiObj:TargetFirst() ~= ffffffffffffffff then --------邪恶褒奖
						local target = aiObj:TargetFirst()
						local skill =1050
						local skill_level =skilllevel
						aiObj:CastSkill(target, skill, skill_level)
				end
			 aiObj:CreateTimer(4, 10, 1, true, 0) -----技能4-最终审判
		     aiObj:RemoveTimer(8)
    end
	if timerid == 4 then -----最终仪式释放
		local x , y , z = aiObj:GetSelfPos()
	        aiObj:Say(aiObj:GetString(36, 5),1) --------接受真理的裁决!
			aiObj:CreateMob(8383, 165, x+4, y, z+4, 0)
			aiObj:CreateMob(8390, 165, x-4, y, z-4, 0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill =1051
                    local skill_level = skilllevel
                    aiObj:CastSkill(target, skill, skill_level)
            end
		aiObj:RemoveTimer(4)
		aiObj:CreateTimer(1,16 , 1, true, 0) -----技能循环
    end
---------------------------------------------------------------------------------------------------小怪战斗阶段-----------------------------------------------------------------------------------------------------------------------------------------------------------
----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
if timerid == 5 then -----重伤恶魔
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill =1251
                    local skill_level = skilllevel
                    aiObj:CastSkill(target, skill, skill_level)
            end


    end

	if timerid == 6 then -----重伤天使
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill =1252
                    local skill_level = skilllevel
                    aiObj:CastSkill(target, skill, skill_level)
            end


    end

if timerid == 9 then -----矿物怪
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:GetSelfID()--取得自己的ID
                    local skill =189
                    local skill_level = skilllevel
                    aiObj:CastSkill(target, skill, skill_level)
            end
 end
if timerid == 10 then -----矿物怪
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:GetSelfID()--取得自己的ID
                    local skill =189
                    local skill_level = skilllevel
                    aiObj:CastSkill(target, skill, skill_level)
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

