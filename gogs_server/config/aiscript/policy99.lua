--[[
	创建人：guoshilei
	用途：55级副本战争堡垒-boss桑德鲁
]]--
local off1=0
local off2=0
local off3=0
local off4=0
local skilllevel = 1 ---------------------------地狱难度判定
function Main(aiObj)---主函数，在非战斗状态会被持续执行
    local tid = aiObj:GetSelfTID()
    if tid == 15563 then
        if aiObj:GetInstanceDifficulty()>0 then    ---BOSS
            aiObj:Say("$dialog936",1,0) --开场语音
            aiObj:ChangeFaction(10)		--改变阵营
            aiObj:SetSceneData(1,0)	--修改某场景数据
            aiObj:SetSceneData(2,0)
            aiObj:SetSceneData(3,0)
            aiObj:SetSceneData(4,0)
            aiObj:SetSceneData(5,0)
            aiObj:SetSceneData(6,0)
           aiObj:ActiveSpawner(803,true)
           skilllevel=2
           aiObj:ActiveSpawner(801,false)
           aiObj:ActiveSpawner(802,false)
           aiObj:ActiveSpawner(804,false)
           aiObj:ActiveSpawner(805,false)
            aiObj:CreateTimer(8, 2, 0, true, 0)
        else
            aiObj:Say("$dialog936",1,0) --开场语音
            aiObj:ChangeFaction(10)		--改变阵营
            aiObj:SetSceneData(1,0)	--修改某场景数据
            aiObj:CreateTimer(6, 2, 0, true, 0)
        end
    end
    ----新加层数
        if tid == 17804 then
        if aiObj:GetInstanceDifficulty()>0 then    ---BOSS
            aiObj:Say("$dialog936",1,0) --开场语音
            aiObj:ChangeFaction(10)		--改变阵营
            aiObj:SetSceneData(1,0)	--修改某场景数据
            aiObj:SetSceneData(2,0)
            aiObj:SetSceneData(3,0)
            aiObj:SetSceneData(4,0)
            aiObj:SetSceneData(5,0)
            aiObj:SetSceneData(6,0)
           aiObj:ActiveSpawner(803,true)
           skilllevel=2
           aiObj:ActiveSpawner(801,false)
           aiObj:ActiveSpawner(802,false)
           aiObj:ActiveSpawner(804,false)
           aiObj:ActiveSpawner(805,false)
            aiObj:CreateTimer(8, 2, 0, true, 0)
        else
            aiObj:Say("$dialog936",1,0) --开场语音
            aiObj:ChangeFaction(10)		--改变阵营
            aiObj:SetSceneData(1,0)	--修改某场景数据
            aiObj:CreateTimer(6, 2, 0, true, 0)
        end
    end
    if tid== 15574 then
        aiObj:Say("$dialog936",1,0)
        aiObj:CastSkill(15574,1675,2)
    end
      if tid== 17813 then
        aiObj:Say("$dialog936",1,0)
        aiObj:CastSkill(15574,1675,2)
    end
end
function Battle(aiObj)
    local tid = aiObj:GetSelfTID()
    if tid == 15563 then ---BOSS
        aiObj:CreateTimer(1, 10, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
        aiObj:CreateTimer(5, 38, 0, true, 0)
    end
    if tid == 15571 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 15573 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 15575 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 15576 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 15574 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
        aiObj:CreateTimer(10, 1, 1, true, 0)                                  ---用于教学喊话
    end
    ----新加层数-

        if tid == 17804 then ---BOSS
        aiObj:CreateTimer(1, 10, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
        aiObj:CreateTimer(5, 38, 0, true, 0)
    end
    if tid == 17810 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 17812 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 17814 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 17815 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
    end
    if tid == 17813 then ---BOSS
        aiObj:CreateTimer(9, 5, 0, true, 0)                                    ---创建定时器9，循环释放重伤子物体技能
        aiObj:CreateTimer(10, 1, 1, true, 0)                                  ---用于教学喊话
    end
   --[[ if tid == 13918 then ---BOSS
        aiObj:CreateTimer(11, 5, 1, true, 0)                                    ---创建定时器11，用于炸弹自爆
    end--]]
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
		if timerid == 1 or timerid ==5 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2 ---释放技能1
           -- aiObj:Say("come to timer 1or5",0, 1, true)
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , 744, skilllevel)
                aiObj:Say(aiObj:GetString(8, 1),1) --"走开，可恶的有机生物！"
            end
            aiObj:CreateTimer(2, 9, 1, true, 0)    --创建技能2定时器
            --aiObj:Say("Create timer 2",0, 1, true)
		end
		if timerid == 2 then---释放技能2
            --aiObj:Say("come to timer 2",0, 1, true)
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst() , 745, skilllevel)
                aiObj:Say(aiObj:GetString(8, 2),1) --"砰！砰！"
            end
            aiObj:CreateTimer(3, 10, 1, true, 0)    --创建技能3定时器
            --aiObj:Say("Create timer 3",0, 1, true)
            aiObj:RemoveTimer(2)	--删除定时器2
            --aiObj:Say("delete timer 2",0, 1, true)
		end
		if timerid == 3 then---释放技能2
            --if aiObj:TargetFirst() ~= ffffffffffffffff then
                --aiObj:CastSkill(aiObj:TargetFirst() , 746, 1)
                --aiObj:Say("来帮忙，我的小宝贝儿们！",1)
              --  aiObj:Say("come to timer 3",0, 1, true)
                aiObj:CastSkill(15563, 746, skilllevel)
            aiObj:CreateTimer(4, 9, 1, true, 0)    --创建技能3定时器
             --aiObj:Say("Create timer 4",0, 1, true)
                aiObj:RemoveTimer(3)	--删除定时器3
               --  aiObj:Say("delete timer 3",0, 1, true)
		end
		if timerid == 4 then---释放技能2
            aiObj:Say("come to timer 4",0, 1, true)
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFar(), 747, skilllevel)
                aiObj:Say(aiObj:GetString(8, 3),1) --"哪个才是真的我？"
            end
            if aiObj:GetInstanceDifficulty()>0 then
                aiObj:CreateTimer(7, 2, 0, true, 0)
                if off1 == 0 then
                    aiObj:ActiveSpawner(801,true)
                    off1=1
                elseif off2 == 0 then
                    aiObj:ActiveSpawner(802,true)
                    off2=1
                elseif off3 == 0 then
                    aiObj:ActiveSpawner(804,true)
                    off3=1
                elseif off4 == 0 then
                    aiObj:ActiveSpawner(805,true)
                    off4=1
                end
            end
            aiObj:RemoveTimer(4)	--删除定时器4
        end
		if timerid == 6 then
			if aiObj:GetSceneData(1) >= 15 then		--获取某场景数据
				aiObj:ChangeFaction(9)		--改变阵营
				aiObj:SetSceneData(1,13)	--修改某场景数据
			end
		end
		if timerid == 7 then---控制开关
            if aiObj:GetSceneData(3) == 1 then
                aiObj:ActiveSpawner(801,false)
                aiObj:SetSceneData(3,0)
                off1=0
            elseif aiObj:GetSceneData(4) == 1 then
                aiObj:ActiveSpawner(802,false)
                aiObj:SetSceneData(4,0)
                off2=0
            elseif  aiObj:GetSceneData(5) == 1 then
                aiObj:ActiveSpawner(804,false)
                aiObj:SetSceneData(5,0)
                off3=0
            elseif aiObj:GetSceneData(6) == 1 then
                aiObj:ActiveSpawner(805,false)
                aiObj:SetSceneData(6,0)
                off4=0
            end
		end
        if timerid ==8 then
			if aiObj:GetSceneData(1) >= 17 then		--获取某场景数据
				aiObj:ChangeFaction(9)		--改变阵营
				aiObj:SetSceneData(1,13)	--修改某场景数据
			end
		end
        if timerid ==9 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFar(), 1675, skilllevel)	--对最远的人放技能
			end
		end
        if timerid ==10 then
			aiObj:Say("$dialog3411",1,0)
		end
       --[[ if timerid ==11 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                aiObj:CastSkill(aiObj:TargetFirst(), 775, 2)	---炸弹自爆
			end
		end--]]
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

