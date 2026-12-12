--[[
	创建人：guoshilei
	用途：30级寒冰陵墓-艾琳
]]--
local x=3--限定献祭的次数
local y=5--亡灵额外存活的时间，相关定时器也需同步延长
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我在战斗外！",0)
    local tid = aiObj:GetSelfTID()
    if tid == 1003 then ---艾琳
        if aiObj:GetInstanceDifficulty()>2 then ---读取副本难度，并设置技能等级，大于2位地狱或者炼狱
            skilllevel=2
            x =15
        else
            skilllevel=1
            x = 3
        end
    end
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
aiObj:CreateTimer(1, 2, 1, true, 0)                                    ---创建技能1定时器和定时器7,定时器1用于第一次释放技能1,定时器7用于周期释放技能1
aiObj:CreateTimer(7, 75+y, 0, true, 0)
aiObj:Say("$dialog785",1,0)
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
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1 or timerid ==7 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
                    ---释放技能1
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                local target = aiObj:TargetFar()
                local skill = 255
                local skill_level =skilllevel
                     aiObj:CastSkill(target,skill,skill_level)
                     aiObj:Say(aiObj:GetString(149, 1),1) --"感受这彻骨的寒冷!"
            end
            aiObj:CreateTimer(2, 8, 1, true, 0)    --创建技能2定时器
        end
        if timerid == 2 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 254
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                         aiObj:Say(aiObj:GetString(149, 2),1) --"寒冰爆裂!"
                end
                aiObj:RemoveTimer(2)	--删除定时器2
                aiObj:CreateTimer(3, 6, 1, true, 0)    --创建技能3定时器
        end
        if timerid == 3 and x>0 then
                aiObj:Say("$dialog787",1,0) --绿色屏幕中心提醒
                aiObj:ActiveSpawner(218,true) --开启召唤亡灵控制器
                aiObj:CreateTimer(8, 22+y, 1, true, 0)    --创建关闭亡灵的定时器
                aiObj:CreateTimer(9, 5+y, 1, true, 0)    --延迟5+y秒放技能3
                aiObj:CreateTimer(10, 2, 1, true, 0)    --延迟2秒插入1次技能2
                aiObj:RemoveTimer(3)	--删除定时器3
                aiObj:CreateTimer(4, 25+y, 1, true, 0)    --创建技能4定时器
                x=x-1
        end
        if timerid == 4 then
                        ---释放技能4
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                 local target = aiObj:TargetFirst()
                    local skill = 287
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                         aiObj:Say(aiObj:GetString(149, 3),1) --"尝尝这无边的黑暗!"
                end
                 aiObj:RemoveTimer(4)	--删除定时器4
                 aiObj:CreateTimer(5, 8, 1, true, 0)    --创建技能5定时器
        end
        if timerid == 5 then
                        ---释放技能5
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFar(), 288, 1)
                         aiObj:Say(aiObj:GetString(149, 4),1) --"暗影爆裂"
                end
                 aiObj:RemoveTimer(5)	--删除定时器5
                 aiObj:CreateTimer(6, 6, 1, true, 0)    --创建技能6定时器
        end
         if timerid == 6  and x>0 then
                 aiObj:Say("$dialog787",1,0) --绿色屏幕中心提醒
                 aiObj:ActiveSpawner(218,true) --开启召唤亡灵控制器
                 aiObj:CreateTimer(8, 22+y, 1, true, 0)    --创建关闭亡灵的定时器
                 aiObj:CreateTimer(9, 5+y, 1, true, 0)
                 aiObj:CreateTimer(10, 2, 1, true, 0)    --延迟2秒插入1次技能2
                 aiObj:RemoveTimer(6)	--删除定时器6
                 x=x-1
        end
        if timerid == 9 then---释放技能3
               --aiObj:AddMoveTask(-144, 5.9, 83.8)
               --aiObj:LongJump(-144, 5.9, 83.8) --跳到平台中心点
               if aiObj:TargetFirst() ~= ffffffffffffffff then
                 local target = aiObj:TargetFirst()
                    local skill = 256
                    local skill_level =skilllevel
                        aiObj:Say(aiObj:GetString(149, 5),1) --"侍奉你们的主人!"
                        aiObj:CastSkill(target,skill,skill_level) --持续吟唱15秒
                        aiObj:Say("$dialog786",1,0) --开场语音
               end
               aiObj:RemoveTimer(9)	--删除定时器6
        end
        if timerid == 8 then --关闭召唤亡灵控制器
               aiObj:ActiveSpawner(218,false)
        end
        if timerid == 10 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 254
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                         aiObj:Say(aiObj:GetString(149, 2),1)---寒冰爆裂
                end
                aiObj:RemoveTimer(10)	--删除定时器2
        end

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
