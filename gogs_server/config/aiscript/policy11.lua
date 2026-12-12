--[[
	创建人：guoshilei
	用途：65级副本-大主教加仑
]]--
local skill = {
					{id= 832, level= 1, cd =6},
					{id= 833, level= 1, cd =8},
					{id= 834, level= 1, cd =8},
					{id= 835, level= 1, cd =10}
					}

function Main (aiObj) --战斗外
	aiObj:SetSceneData(1,0)  --- 转换阵营使用
    aiObj:SetSceneData(2,0)  --- 转换阵营使用
    aiObj:SetSceneData(3,0)  --- 转换阵营使用
    aiObj:SetSceneData(4,0)  --- 转换阵营使用
    aiObj:SetSceneData(5,0)  --- 转换阵营使用
    aiObj:ChangeFaction(10)		--改变阵营为中立不可攻击
    aiObj:CreateTimer(5, 2, 0, true, 0) -- 创建定时器5 检测场景参数1
    aiObj:Say("$dialog1603",1,0) --开场对话
end
function Battle(aiObj)
aiObj:CreateTimer(1, 6, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1  then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
                        ---释放技能1
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , skill[1].id, skill[1].level)
            end
             aiObj:RemoveTimer(1)	--删除定时器1
             aiObj:CreateTimer(2, skill[1].cd, 1, true, 0)    --创建技能2定时器
        end
        if timerid == 2 then
                    ---释放技能2
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , skill[2].id, skill[2].level)
            end
             aiObj:RemoveTimer(2)	--删除定时器2
             aiObj:CreateTimer(3, skill[2].cd, 1, true, 0)    --创建技能3定时器
        end
        if timerid == 3 then
                    ---释放技能3
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , skill[3].id, skill[3].level)
            end
             aiObj:RemoveTimer(3)	--删除定时器3
             aiObj:CreateTimer(4, skill[3].cd, 1, true, 0)    --创建技能4定时器
        end
        if timerid == 4 then
                    ---释放技能4
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , skill[4].id, skill[4].level)
            end
             aiObj:RemoveTimer(4)	--删除定时器4
             aiObj:CreateTimer(1, skill[4].cd, 1, true, 0)    --创建技能1定时器
        end
        if timerid == 5 then
            local x1 = aiObj:GetSceneData(1) x2 =aiObj:GetSceneData(2) x3 = aiObj:GetSceneData(3) x4 = aiObj:GetSceneData(4) x5 = aiObj:GetSceneData(5)
            if x1 ==1 and x2 ==1 and x3 ==1 and x4 == 1 and x5 == 1 then
                aiObj:ChangeFaction(9)		--改变阵营为普通怪物
                aiObj:SetSceneData(1,0)  --- 转换阵营使用
                aiObj:SetSceneData(2,0)  --- 转换阵营使用
                aiObj:SetSceneData(3,0)  --- 转换阵营使用
                aiObj:SetSceneData(4,0)  --- 转换阵营使用
                aiObj:SetSceneData(5,0)  --- 转换阵营使用
            end
            if x1 ==1 then
                aiObj:ActiveSpawner(333,false)	--激活或者取消控制器
            end
            if x2 ==1 then
                aiObj:ActiveSpawner(334,false)	--激活或者取消控制器
            end
            if x3 ==1 then
                aiObj:ActiveSpawner(335,false)	--激活或者取消控制器
            end
            if x4 ==1 then
                aiObj:ActiveSpawner(336,false)	--激活或者取消控制器
            end
            if x5 ==1 then
                aiObj:ActiveSpawner(337,false)	--激活或者取消控制器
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


