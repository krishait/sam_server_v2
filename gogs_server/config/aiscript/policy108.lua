--[[
	创建人：huobainian
	用途：混乱觉醒-召唤亡灵
]]--


function Main(aiObj)
---主函数，在非战斗状态会被持续执行
aiObj:CreateTimer(1, 18, 1, true, 0)
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
aiObj:CreateTimer(1, 23, 1, true, 0)
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1 then --定时1到时释放技能
                    ---释放技能1
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                     aiObj:CastSkill(aiObj:GetSelfTID(),1845,1)---自杀
            end
			aiObj:RemoveTimer(1)	--删除定时器1
			aiObj:CreateTimer(2, 5, 1, true, 0) -- 创建消失定时器			
        end
	    if timerid == 2 then --到时自消失
		    aiObj:SelfDisappear()
		    aiObj:SetSceneData(111,0)			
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

