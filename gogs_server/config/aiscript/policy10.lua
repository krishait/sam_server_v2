--[[
	创建人：guoshilei
	用途：60级副本-魔化西格
]]--
local skill = {
    {id= 828, level= 1, cd =5},
    {id= 829, level= 1, cd =5},
    {id= 830, level= 1, cd =5},
    {id= 831, level= 1, cd =7}
    }
off1=0
off2=0
function Main (aiObj) --战斗外
    local tid = aiObj:GetSelfTID()
    if tid == 6288 then ---boss
        aiObj:CreateTimer(22, 4, 1, false, 0)
        aiObj:ChangeFaction(10)		--改变阵营
        aiObj:SetSceneData(1,0)  --- 开启控制器 324 325使用
        aiObj:CreateTimer(10, 2, 0, true, 0) -- 创建定时器10 检测场景参数1 用于开启第二波小怪控制器 324 第三波小怪控制器 325
    end
end
function Battle(aiObj)
--aiObj:Say("zhandouzhandou",0, 1, true)
    local tid = aiObj:GetSelfTID()
        	if tid == 14507 then ---弓兵
                --aiObj:Say("create timer 11",0, 1, true)
                aiObj:CreateTimer(11, 20, 0, true, 0)
            end
            if tid == 14508 then
                aiObj:CreateTimer(23, 20, 0, true, 0)
                aiObj:CreateTimer(11, 20, 0, true, 0)
            end
            if tid == 6288 then ---boss
                if aiObj:GetInstanceDifficulty()>2 then
                --aiObj:Say("create timer 12",0, 1, true)
                    aiObj:CreateTimer(12, 5, 1, true, 0)
                    aiObj:Say("create timer 24",0, 1, true)
                    aiObj:CreateTimer(24, 1, 1, true, 0)
                    aiObj:ActiveSpawner(806,true)
                else
               -- aiObj:Say("create timer 1",0, 1, true)
                    aiObj:CreateTimer(1, 5, 1, true, 0)                                    ---创建简单难度技能定时器1
                end
            end
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1  then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
                        ---释放技能1
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , skill[1].id, skill[1].level)
            end
            aiObj:CreateTimer(2, skill[1].cd, 1, true, 0)    --创建技能2定时器
        end
        if timerid == 2 then
                        ---释放技能2
            if  aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , skill[4].id, skill[4].level)
            end
             aiObj:RemoveTimer(2)	--删除定时器2
             aiObj:CreateTimer(3, skill[4].cd, 1, true, 0)    --创建技能3定时器
        end
        if timerid == 3 then
                        ---释放技能2
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                     aiObj:CastSkill(aiObj:TargetFirst() , skill[2].id, skill[2].level)
            end
             aiObj:RemoveTimer(3)	--删除定时器3
             aiObj:CreateTimer(4, skill[2].cd, 1, true, 0)    --创建技能3定时器
        end
        if timerid == 4 then
                        ---释放技能2
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                     aiObj:CastSkill(aiObj:TargetFirst() , skill[1].id, skill[1].level)
            end
             aiObj:RemoveTimer(4)	--删除定时器4
             aiObj:CreateTimer(5,skill[1].cd, 1, true, 0)    --创建6号定时器
        end
        if timerid == 5 then
                        ---释放技能2
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                     aiObj:CastSkill(aiObj:TargetFirst() , skill[4].id, skill[4].level)
            end
             aiObj:RemoveTimer(5)	--删除定时器4
             aiObj:CreateTimer(6,skill[4].cd, 1, true, 0)    --创建6号定时器
        end
        if timerid == 6 then
                        ---释放技能2
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                     aiObj:CastSkill(aiObj:TargetFirst() , skill[3].id, skill[3].level)
            end
             aiObj:RemoveTimer(6)	--删除定时器4
             aiObj:CreateTimer(1,skill[3].cd, 1, true, 0)    --创建6号定时器
        end
        if timerid == 10 then
            if  aiObj:GetSceneData(1) == 5 then
                aiObj:ActiveSpawner(324,true)	--激活或者取消控制器
                aiObj:SetSceneData(1,6)  --- 开启控制器 324 325使用
            end
            if  aiObj:GetSceneData(1) == 11 then
                aiObj:ActiveSpawner(325,true)	--激活或者取消控制器
                aiObj:SetSceneData(1,12)  --- 开启控制器 324 325使用
            end
            if  aiObj:GetSceneData(1) == 17 then
                aiObj:ChangeFaction(9)		--改变阵营为普通怪物
                aiObj:SetSceneData(1,0)  --- 开启控制器 324 325使用
            end
        end
        if timerid == 11 then
            ---aiObj:Say("come to timer 11",0, 1, true)
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFar() , 1738, 1)
                --aiObj:Say("skill jian",0, 1, true)
            end
        end
        if timerid == 12 then
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFar() , 1755, 1)    ----波动拳释放
            end
            aiObj:CreateTimer(13,4, 1, true, 0)    --创建13号定时器
        end
        if timerid == 13 then
            aiObj:RemoveTimer(12)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() , 828, 2)  ----冲锋释放
            end
            aiObj:CreateTimer(14,4, 1, true, 0)    --创建14号定时器
        end
        if timerid == 14 then
            aiObj:RemoveTimer(13)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() ,1760, 1)     ----百烈拳释放
            end
            aiObj:CreateTimer(15,4, 1, true, 0)    --创建15号定时器
        end
        if timerid == 15 then
            aiObj:RemoveTimer(14)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() , 1754, 1)    ----剁地释放
            end
            aiObj:CreateTimer(16,4, 1, true, 0)    --创建15号定时器
        end
        if timerid == 16 then
            aiObj:RemoveTimer(15)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() , 828, 1)   ----百烈拳释放
            end
            aiObj:CreateTimer(17,4, 1, true, 0)    --创建15号定时器
        end
        if timerid == 17 then
            aiObj:RemoveTimer(16)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() , 1754, 1)    ----剁地释放
            end
            aiObj:CreateTimer(18,3, 1, true, 0)    --创建15号定时器
        end
        if timerid == 18 then
            aiObj:RemoveTimer(17)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() , 1753, 1)   ----曝气释放
            end
            aiObj:CreateTimer(19,7, 1, true, 0)    --创建15号定时器
        end
        if timerid == 19 then
            aiObj:RemoveTimer(18)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFar() , 1761, 1)   ----重伤百烈拳
            end
            aiObj:CreateTimer(20,7, 1, true, 0)    --创建15号定时器
        end
        if timerid == 20 then
            aiObj:RemoveTimer(19)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFirst() , 1753, 1)   ----曝气释放
            end
            aiObj:CreateTimer(21,7, 1, true, 0)    --创建15号定时器
        end
        if timerid == 21 then
            aiObj:RemoveTimer(20)	--删除定时器11
            if aiObj:TargetFirst() ~= ffffffffffffffff then
               aiObj:CastSkill(aiObj:TargetFar() , 1761, 1)   ----重伤百烈拳
            end
            aiObj:CreateTimer(12,12, 1, true, 0)    --创建15号定时器
        end
        if timerid == 22 then
            if off1 == 0 then
                aiObj:Say("$dialog1602",1,0) --开场对话
                off1=1
            end
        end
        if timerid == 23 then
            aiObj:Say("$dialog3423",1,0)
        end
        if timerid == 24 then
            if off2 == 0 then
                aiObj:Say("come to timer 24",0, 1, true)
                aiObj:Say("$dialog3424",1,0) --开场对话
                off2=1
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
