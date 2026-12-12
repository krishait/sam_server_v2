--[[
	创建人：zhukewei
	用途：炼狱挑战-遗骸争夺战
]]--

local skilllevel = 1 ---------------------------地狱难度判定
local off1 = 0 ---------------------------开启燃着原油的提示开关
function Main(aiObj)

---主函数，在非战斗状态会被持续执行
local tid = aiObj:GetSelfTID()
    if tid == 15562 then --------------------------------------主控怪
        aiObj:SetSceneData(1,0)	--修改某场景数据
        aiObj:SetSceneData(2,0) --------------------------------重置地狱小怪出生
        if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
            --aiObj:Say("难度地狱执行16号定时器，每2S检测场景参数",1,true)
			skilllevel=2
            aiObj:CreateTimer(16, 2, 0, false, 0) ------------------------------每两秒检测地狱小怪死了没
           -- aiObj:Say("检测到主控怪，难度为2",1,true)
		else
			skilllevel=1
		end
    elseif tid == 15553 then ---机械蝎子boss
        aiObj:Say("$dialog935",1,0) --开场语音
        if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
    elseif tid == 15555 then --- 米蕾迪
        aiObj:CreateTimer(10, 2, 0, true, 0)
    elseif tid == 15554 then --- 白金汉
        aiObj:CreateTimer(11, 5, 1, true, 0)

    ----新增怪物
    elseif tid == 17799 then ---机械蝎子boss
        aiObj:Say("$dialog935",1,0) --开场语音
        if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
    elseif tid == 17801 then --- 米蕾迪
        aiObj:CreateTimer(10, 2, 0, true, 0)
    elseif tid == 17800 then --- 白金汉
        aiObj:CreateTimer(11, 5, 1, true, 0)
    elseif tid == 15558 then --- 静止的机械蝎子
        aiObj:CreateTimer(12, 2, 0, true, 0)
    end
end

function Battle(aiObj)
local tid = aiObj:GetSelfTID()
    if tid == 15553 then ---机械蝎子boss
        aiObj:CreateTimer(1, 10, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
    elseif tid == 15560 then -----------------------------------------地狱白金汉
        aiObj:Say("$dialog2953",1,0) ---------------------------------我又回来啦！本大爷白金汉要让你们尝尝我的新招
        aiObj:CreateTimer(15, 10, 0, true, 0) ------------------------------释放地狱横扫
    elseif tid == 15561 then ----------------------------------------地狱米蕾迪
        aiObj:CreateTimer(17, 10, 0, true, 0)
        aiObj:Say("$dialog2954",1,0) ---------------------------------决不能让你们独享这个秘密
     elseif tid == 15559 then ---地狱本-易燃原油
        aiObj:CreateTimer(14, 1, 1, true, 0) ------------------------------原油小怪出生释放自身认证减速状态
        aiObj:CreateTimer(13, 2, 0, true, 0) ------------------------------每1秒检测是否在可燃状态
    end
      if tid == 17799 then ---机械蝎子boss
        aiObj:CreateTimer(1, 10, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
    elseif tid == 17802 then -----------------------------------------地狱白金汉
        aiObj:Say("$dialog2953",1,0) ---------------------------------我又回来啦！本大爷白金汉要让你们尝尝我的新招
        aiObj:CreateTimer(15, 10, 0, true, 0) ------------------------------释放地狱横扫
    elseif tid == 17803 then ----------------------------------------地狱米蕾迪
        aiObj:CreateTimer(17, 10, 0, true, 0)
        aiObj:Say("$dialog2954",1,0) ---------------------------------决不能让你们独享这个秘密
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
function OnScriptTimer(aiObj, timerid, remain_count, arg) ---当计时器到时后如何操作。

    if timerid == 1 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2 ---释放技能1
        if aiObj:TargetFirst() ~= ffffffffffffffff then
                local target = aiObj:TargetFirst()
				local skill = 740
				local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level) -- 740
            aiObj:Say(aiObj:GetString(5, 1),1) --"冲！冲！冲！"
        end
        aiObj:RemoveTimer(1)	--删除定时器2
        aiObj:CreateTimer(2, 10, 1, true, 0)    --创建技能2定时器
    end

    if timerid == 2 then ---释放技能2
        off1 = off1 + 1
        if off1 == 2 or off1 == 4 or off1 == 6 then
            aiObj:Say("$dialog2956",1,0) -------------------
        end
        --aiObj:Say("开始释放741自身圆技能",1,true)
        if aiObj:TargetFirst() ~= ffffffffffffffff then
                local target = aiObj:TargetFirst()
				local skill = 741
				local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
            aiObj:Say(aiObj:GetString(5, 2),1,0) --"靠近我？"
        end
            --aiObj:Say("自身圆减血么？",1,true)
        aiObj:RemoveTimer(2)	--删除定时器2
        if skilllevel == 1 then
            aiObj:CreateTimer(3, 11, 1, true, 0)    --创建技能3定时器
        elseif skilllevel == 2 then
            aiObj:CastSkill(15553, 1482, 1)
            aiObj:CastSkill(17799, 1482, 1)
            aiObj:CreateTimer(5, 11, 1, true, 0)    --创建技能3定时器
        end
    end

    if timerid == 3 then ---释放技能2
     --aiObj:Say("开始释放742技能",1,true)
        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 742
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
            aiObj:Say(aiObj:GetString(5, 3),1) --"跑起来，可恶的有机体！"
        end
         -- aiObj:Say("742减血么？",1,true)
            aiObj:RemoveTimer(3)	--删除定时器3
            aiObj:CreateTimer(4, 7, 1, true, 0)    --创建技能3定时器
    end

    if timerid == 4 then ---释放技能2
        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 743
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
            aiObj:Say(aiObj:GetString(5, 4),1) --"看我的厉害！"
        end
        if skilllevel == 2 then
            aiObj:CastSkill(15553, 1482, 1)
            aiObj:CastSkill(17799, 1482, 1)
        end
            aiObj:RemoveTimer(4)	--删除定时器4
            aiObj:SetSceneData(1,4)	--第一轮技能放完后将场景参数改为4，地狱小怪准备出生
            aiObj:CreateTimer(1, 10, 1, true, 0)    --创建技能1定时器
    end

    if timerid == 5 then ---地狱本在2之后接此技能，再回到3技能循环中
        aiObj:Say("$dialog2955",1,0) -------------------------原油喷吐之后提示玩家注意躲避原油
        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 1470
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
        end
            aiObj:RemoveTimer(5)	--删除定时器4
            aiObj:CreateTimer(3, 10, 1, true, 0)    --创建技能1定时器
    end

    if timerid == 10 then
        if aiObj:GetSceneData(1) == 1 then		--获取某场景数据
            aiObj:SetSceneData(1,2)	--修改某场景数据
            aiObj:ChangeFaction(9)		--改变阵营
            aiObj:Say("$dialog934",1,0) --开场语音
        end
    end

    if timerid == 11 then
        aiObj:Say("$dialog932",1,0) --开场语音
    end

    if timerid == 12 then
        if aiObj:GetSceneData(1) == 3 then		--获取某场景数据
            aiObj:ActiveSpawner(263,true)	--激活或者取消控制器
            aiObj:SelfDisappear()			--自消失
        end
    end

    if timerid == 13 then -------------------------------------------易燃原油循环减速

        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 1471
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
        end
    end
    if timerid == 14 then -------------------------------------------原油自身认证
        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 1476
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
        end
        aiObj:RemoveTimer(14)
    end
    if timerid == 15 then -------------------------------------------白金汉地狱技能
        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 1480
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
        end
    end
    if timerid == 16 then -------------------------------------------主控怪检测地狱怪死了没
        --local SD1 = aiObj:GetSceneData(1)
        --local SD2 = aiObj:GetSceneData(2)
        --aiObj:Say("当前场景参数1"..SD1..",场景参数2"..SD2..".",1,true)
        if aiObj:GetSceneData(1) == 4 and aiObj:GetSceneData(2) == 0 then
            aiObj:ActiveSpawner(717,true) ----------------------------------白金汉+米蕾迪重新出现
        elseif  aiObj:GetSceneData(2) == 2 then ----------------------检测到两个小怪死光了20S后重新召唤
            aiObj:CreateTimer(18, 30, 1, false, 0)
        end
    end
    if timerid == 17 then -------------------------------------------米蕾迪地狱技能
        if aiObj:TargetFirst() ~= ffffffffffffffff then
            local target = aiObj:TargetFirst()
            local skill = 1481
            local skill_level =skilllevel
            aiObj:CastSkill(target, skill, skill_level)
        end
    end
    if timerid == 18 then -------------------------------------------主控怪检测地狱怪死了没
            aiObj:SetSceneData(2,0)
            aiObj:ActiveSpawner(717,false)
        aiObj:RemoveTimer(18)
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
