--[[
	创建人：田明东
	用途：38级主线副本-大主教加仑 6588
             冰墙1 6595
             冰墙2 6598
			 战斗用加仑 6609
]]--
local skill = {
					{id= 832, level= 1, cd =6},
					{id= 835, level= 1, cd =10},
					{id= 834, level= 1, cd =8},
					{id= 835, level= 1, cd =10}
					}
local state_hprate = 0.2 --- BOSS 血量控制
local off1 = 0 --- 激活第二波尸兵开关
local off2 = 0 --- 第二波尸兵死后，激活第一次走路开关
local off3 = 0 --- 玩家到达位置后，激活使徒开关
local off4 = 0 --- 教徒死后，激活第二次走路开关
local off5 = 0 --- 玩家到达位置后，激活天使开关
local off6 = 0 --- 天使死后，激活第三次走路开关
local off7 = 0 --- 玩家到达位置后，加仑改变阵营
local off8 = 0 --- 血量判断开关
local off9 = 0 --- 冰墙1自杀
local off10 = 0 --- 冰墙2自杀

function Main (aiObj) --战斗外
	aiObj:SetSceneData(1,0)  --- 判断是否击败加仑
    aiObj:SetSceneData(2,0)  --- 判断第一波尸兵是否死亡
    aiObj:SetSceneData(3,0)  --- 判断玩家是否抵达教徒的位置
    aiObj:SetSceneData(4,0)  --- 转换阵营使用
    aiObj:SetSceneData(5,0)  --- 转换阵营使用
    ---aiObj:Say("$dialog1603",1,0) --开场对话
     local tid = aiObj:GetSelfTID()
	 if tid == 6595 then ---冰墙1
         aiObj:CreateTimer(6, 1, 0, false, 0)
     elseif tid == 6598 then ---冰墙2
         aiObj:CreateTimer(7, 1, 0, false, 0)
     elseif tid == 6588 then ---加仑
         aiObj:CreateTimer(5, 2, 0, true, 0) -- 创建定时器5 检测场景参数1
     end
end
function Battle(aiObj)
     local tid = aiObj:GetSelfTID()
	 if tid == 6609 then ---战斗用加仑
         aiObj:CreateTimer(1, 6, 1, true, 0)    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
		 aiObj:CreateTimer(10, 2, 0, true, 0) -- 创建定时器10，定时检测
     end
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
             --第一波尸兵被杀，第二波尸兵出现
		     if aiObj:GetSceneData(2) >= 6 and aiObj:GetSceneData(2) < 14 and off1 == 0 then
			 aiObj:ActiveSpawner(349,true)--激活第二波尸兵
			 off1 = 1
             elseif aiObj:GetSceneData(2) >= 14 and off2 == 0 then ---第二波尸兵死光，加仑移动
			     ---aiObj:Say("123",1,1)
			     local x1 = 34.401
			     local y1 = -1.299809
			     local z1 = 196.4809
                 aiObj:AddMoveTask(x1,y1,z1)
				 aiObj:ActiveSpawner(353,true)--激活哈坎幻象
                 off2 = 1
             elseif aiObj:GetSceneData(3) >= 10 and aiObj:GetSceneData(3) < 20 and off3 == 0 then ---玩家到位置后，激活教徒
			     ---aiObj:Say("123",1,1)
                 aiObj:ActiveSpawner(350,true)--激活教徒
                 off3 = 1
             elseif aiObj:GetSceneData(4) >= 6 and off4 == 0 then ---教徒死光后，阻挡墙1消失，加仑继续走路
			     ---aiObj:Say("123",1,1)
                 aiObj:ActiveSpawner(346,false)--关闭阻挡墙1
				 aiObj:Say("$dialog1618",1,0) --对话
			     local x2 = 113.7294
			     local y2 = -0.5497828
			     local z2 = 203.9325
                 aiObj:AddMoveTask(x2,y2,z2)
                 off4 = 1
             elseif aiObj:GetSceneData(3) >= 20 and aiObj:GetSceneData(3) < 30 and off5 == 0 then ---玩家到位置后，激活天使
			     ---aiObj:Say("123",1,1)
                 aiObj:ActiveSpawner(351,true)--激活天使
                 off5 = 1
             elseif aiObj:GetSceneData(5) >= 4 and off6 == 0 then ---天使死光后，阻挡墙2消失，加仑继续走路
			     ---aiObj:Say("123",1,1)
                 aiObj:ActiveSpawner(347,false)--关闭阻挡墙1
			     local x3 = 149.1162
			     local y3 = 7.000748
			     local z3 = 171.0038
                 aiObj:AddMoveTask(x3,y3,z3)
                 off6 = 1
             elseif aiObj:GetSceneData(3) >= 30 and off7 == 0 then ---玩家到位置后，加仑自消失
			     ---aiObj:Say("123",1,1)
				 aiObj:ClearAITask()
                 aiObj:SelfDisappear() ---自消失
                 off7 = 1
             end
        end
         if timerid == 6 then
             if aiObj:GetSceneData(4) >= 6 and off9 == 0 then ---教徒死光后，冰墙1自杀
                 if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 自杀
                     local target = aiObj:GetSelfID()
                     local skill = 818
                     local skill_level =1
                     aiObj:CastSkill(target, skill, skill_level)
                 end
                 off9 = 1
            end
        end
         if timerid == 7 then
             if aiObj:GetSceneData(5) >= 4 and off10 == 0 then ---教徒死光后，冰墙1自杀
                 if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 自杀
                     local target = aiObj:GetSelfID()
                     local skill = 818
                     local skill_level =1
                     aiObj:CastSkill(target, skill, skill_level)
                 end
                 off10 = 1
            end
        end
		if timerid == 8 then
             if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 虚弱
				 local target = aiObj:GetSelfID()
                 local skill = 860
				 local skill_level =1
				 aiObj:CastSkill(target, skill, skill_level)
			 end
			 aiObj:Say(aiObj:GetString(13, 1),1,1) --"还...还没有结束，真理女神会赐予我无穷的力量！"
			 aiObj:CreateTimer(9, 11, 0, false, 0)    --创建9号定时器
        end
		if timerid == 9 then
             if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 虚弱
				 local target = aiObj:GetSelfID()
                 local skill = 860
				 local skill_level =1
				 aiObj:CastSkill(target, skill, skill_level)
			 end
        end
		if timerid == 10 then
             local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
             local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
             if boss_hprate < state_hprate and off8 == 0 then
                 aiObj:SetSceneData(1,10)  --- 加仑失败改变场景参数，用于任务判断
                 ---aiObj:ActiveSpawner(352,true) ---激活真理女神
				 aiObj:CreateTimer(8, 1, 1, false, 0)    --创建8号定时器
                 aiObj:ClearAITask()
			     aiObj:RemoveTimer(1)
			     aiObj:RemoveTimer(2)
			     aiObj:RemoveTimer(3)
                 aiObj:RemoveTimer(4)
                 off8 = 1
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


