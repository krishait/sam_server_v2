--[[
	创建人：zhukewei
	用途：炼狱挑战本-艾琳
]]--
local x=3--限定献祭的次数
local y=5--亡灵额外存活的时间，相关定时器也需同步延长
local state_hprate = 0.2--boss血量
local x10 = 1
function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我在战斗外！",0)
    local tid = aiObj:GetSelfTID()
    if tid == 15580 then ---艾琳
        if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度，并设置技能等级，大于2位地狱或者炼狱
            skilllevel=2
            x =15
        else
            skilllevel=1
            x = 3
        end
    end
	    if tid == 17772 then ---艾琳
        if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度，并设置技能等级，大于2位地狱或者炼狱
            skilllevel=2
            x =15
        else
            skilllevel=1
            x = 3
        end
    end
    if tid == 15588 then -- 异鬼策略
		aiObj:CreateTimer(1, 2, 1, true, 0) --到时异鬼移动
		aiObj:CreateTimer(3, 1, 0, true, 0) -- 检测boss血量
		aiObj:CreateTimer(4, 1, 0, true, 0) -- 检测boss血量
	elseif tid ==15586 or tid ==3499 then -- 碎裂冰棺
		aiObj:CreateTimer(5, 2, 0, true, 0)	--创建一个定时器
	elseif tid == 15587 then -- 冰冻的艾琳
		local off1 = 0
		while 1 == 1 do   ---循环检测场景参数
			if aiObj:GetSceneData(4) ==1 then
				aiObj:SelfDisappear()			--自消失
				off1 = 1
			end
			aiObj:Sleep(1)
		end
	elseif tid == 15582 then -- 召唤出的食尸鬼
		aiObj:SetSceneData(98,0)	--修改某场景数据
		aiObj:CreateTimer(6, 18, 1, true, 0)   ---主函数，在非战斗状态会被持续执行
	elseif tid == 15581 then -- 透明穿送怪
		aiObj:CreateTimer(9, 10, 0, true, 0)	--- 用于检查死亡数量的计时器
         local aid=aiObj:QueryByName(20001)		--根据一个名字查询到对象ID
				aiObj:SendScriptEvent(aid, 2, 2)
			    --aiObj:Say("我发消息给艾琳啦！",1)
	end
	    if tid == 17776 then -- 异鬼策略
		aiObj:CreateTimer(1, 2, 1, true, 0) --到时异鬼移动
		aiObj:CreateTimer(3, 1, 0, true, 0) -- 检测boss血量
		aiObj:CreateTimer(4, 1, 0, true, 0) -- 检测boss血量
	elseif tid ==15586 or tid ==3499 then -- 碎裂冰棺
		aiObj:CreateTimer(5, 2, 0, true, 0)	--创建一个定时器
	elseif tid == 15587 then -- 冰冻的艾琳
		local off1 = 0
		while 1 == 1 do   ---循环检测场景参数
			if aiObj:GetSceneData(4) ==1 then
				aiObj:SelfDisappear()			--自消失
				off1 = 1
			end
			aiObj:Sleep(1)
		end
	elseif tid == 17773 then -- 召唤出的食尸鬼
		aiObj:SetSceneData(98,0)	--修改某场景数据
		aiObj:CreateTimer(6, 18, 1, true, 0)   ---主函数，在非战斗状态会被持续执行
	elseif tid == 15581 then -- 透明穿送怪
		aiObj:CreateTimer(9, 10, 0, true, 0)	--- 用于检查死亡数量的计时器
         local aid=aiObj:QueryByName(20001)		--根据一个名字查询到对象ID
				aiObj:SendScriptEvent(aid, 2, 2)
			    --aiObj:Say("我发消息给艾琳啦！",1)
	end
end
function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
 local tid = aiObj:GetSelfTID()
    if tid == 15580 then ---艾琳
        aiObj:CreateTimer(11, 2, 1, true, 0)                                    ---创建技能1定时器和定时器7,定时器1用于第一次释放技能1,定时器7用于周期释放技能1
        aiObj:CreateTimer(17, 75+y, 0, true, 0)
        aiObj:Say("$dialog785",1,0)
    end
	if tid == 17772 then ---艾琳
        aiObj:CreateTimer(11, 2, 1, true, 0)                                    ---创建技能1定时器和定时器7,定时器1用于第一次释放技能1,定时器7用于周期释放技能1
        aiObj:CreateTimer(17, 75+y, 0, true, 0)
        aiObj:Say("$dialog785",1,0)
    end
	if tid == 15588 then  ---异鬼骑士
			aiObj:ActiveSpawner(221,true)
			aiObj:ActiveSpawner(222,true)
			aiObj:SetSceneData(1,15)	--修改某场景数据
			aiObj:CreateTimer(9, 15, 1, true, 0) -- 异鬼进入战斗后创建定时器，到时执行定时器3的操作
		elseif tid == 15582 then  --- 王族召唤亡灵
			aiObj:CreateTimer(7, 23, 1, true, 0)   ---主函数，在非战斗状态会被持续执行
	end
	if tid == 17776 then  ---异鬼骑士
			aiObj:ActiveSpawner(221,true)
			aiObj:ActiveSpawner(222,true)
			aiObj:SetSceneData(1,15)	--修改某场景数据
			aiObj:CreateTimer(9, 15, 1, true, 0) -- 异鬼进入战斗后创建定时器，到时执行定时器3的操作
		elseif tid == 17773 then  --- 王族召唤亡灵
			aiObj:CreateTimer(7, 23, 1, true, 0)   ---主函数，在非战斗状态会被持续执行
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
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
if timerid == 1 then  ---异鬼移动
		aiObj:ChangeFaction(10)		--改变阵营为普通npc
		aiObj:AddMoveTask(-144,5.6,87.6)			--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		aiObj:CreateTimer(2, 3, 1, true, 0)
	end
	if timerid == 2 then  ---异鬼对白
		aiObj:Say("$dialog521",1,0)--说一句话
		--aiObj:ChangeFaction(9)		--改变阵营为普通怪物
	end
	if timerid == 3 then  ---检测血量触发策略
		local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
			if boss_hprate <= state_hprate then
				aiObj:RemoveTimer(9)		--删除一个定时器
				aiObj:SetSceneData(3,1)	--修改某场景数据用于冰块碎裂
				--aiObj:SetSceneData(4,1)	--修改某场景数据用于站立艾琳自消失
				aiObj:ActiveSpawner(242,false)
				aiObj:SetSceneData(5,1)	--修改某场景数据
				aiObj:Say("$dialog522",1,0)--说一句话
				aiObj:SelfDisappear()			--自消失
			end
	end
	if timerid == 4 and aiObj:GetSceneData(1) == 15 and x10  == 1	then  -----判断小怪是否全部杀死
		aiObj:ChangeFaction(9)		--改变阵营为普通怪物
		x10 =0
	end
	 if timerid == 5 then
			if aiObj:GetSceneData(3)==1 then
				local target = aiObj:GetSelfID()--取得自己的ID释放自杀
				local skill =189
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
				aiObj:SetSceneData(3,0)	--修改某场景数据
			end
			---aiObj:Say("我释放技能189",0)
	end
	if timerid == 6 or timerid ==7 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
		aiObj:ClearAITask()
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			 aiObj:CastSkill(aiObj:TargetFirst() , 667,1)
			 --aiObj:Say("愿为您,再次的死亡!",1)
			 aiObj:CreateTimer(8, 5, 1, true, 0) -- 创建消失定时器

		end
		aiObj:SetSceneData(98,1)	--修改某场景数据
	end
	if timerid == 8 then --到时自消失
		aiObj:SelfDisappear()
	end
	if timerid == 9 then --执行定时器3的所有操作并删除定时器3的检测
		aiObj:RemoveTimer(3)		--删除一个定时器
		aiObj:SetSceneData(3,1)	--修改某场景数据用于冰块碎裂
		aiObj:ActiveSpawner(242,false)
		aiObj:SetSceneData(5,1)	--修改某场景数据
		aiObj:Say("$dialog522",1,0)--说一句话
		aiObj:SelfDisappear()			--自消失
	end
    -----上面是异鬼策略 tid == 15588 冰冻pos艾琳 tid == 15587 碎裂冰棺 tid == 15586 召唤的食尸鬼 tid == 15582 寒冰陵墓透明传送怪1 tid ==15581
    ----下面是寒冰艾琳策略
        if timerid == 11 or timerid ==17 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
                    ---释放技能1
            if aiObj:TargetFirst() ~= ffffffffffffffff then
                local target = aiObj:TargetFar()
                local skill = 255
                local skill_level =skilllevel
                     aiObj:CastSkill(target,skill,skill_level)
                     aiObj:Say(aiObj:GetString(149, 1),1) --"感受这彻骨的寒冷!"
            end
            aiObj:CreateTimer(12, 8, 1, true, 0)    --创建技能2定时器
        end
        if timerid == 12 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 254
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                         aiObj:Say(aiObj:GetString(149, 2),1) --"寒冰爆裂!"
                end
                aiObj:RemoveTimer(12)	--删除定时器2
                aiObj:CreateTimer(13, 6, 1, true, 0)    --创建技能3定时器
        end
        if timerid == 13 and x>0 then
                aiObj:Say("$dialog787",1,0) --绿色屏幕中心提醒
                aiObj:ActiveSpawner(218,true) --开启召唤亡灵控制器
                aiObj:CreateTimer(18, 22+y, 1, true, 0)    --创建关闭亡灵的定时器
                aiObj:CreateTimer(19, 5+y, 1, true, 0)    --延迟5+y秒放技能3
                aiObj:CreateTimer(20, 2, 1, true, 0)    --延迟2秒插入1次技能2
                aiObj:RemoveTimer(13)	--删除定时器3
                aiObj:CreateTimer(14, 25+y, 1, true, 0)    --创建技能4定时器
                x=x-1
        end
        if timerid == 14 then
                        ---释放技能4
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                 local target = aiObj:TargetFirst()
                    local skill = 287
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                         aiObj:Say(aiObj:GetString(149, 3),1) --"尝尝这无边的黑暗!"
                end
                 aiObj:RemoveTimer(14)	--删除定时器4
                 aiObj:CreateTimer(15, 8, 1, true, 0)    --创建技能5定时器
        end
        if timerid == 15 then
                        ---释放技能5
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFar(), 288, 1)
                         aiObj:Say(aiObj:GetString(149, 4),1) --"暗影爆裂"
                end
                 aiObj:RemoveTimer(15)	--删除定时器5
                 aiObj:CreateTimer(16, 6, 1, true, 0)    --创建技能6定时器
        end
         if timerid == 16  and x>0 then
                 aiObj:Say("$dialog787",1,0) --绿色屏幕中心提醒
                 aiObj:ActiveSpawner(218,true) --开启召唤亡灵控制器
                 aiObj:CreateTimer(18, 22+y, 1, true, 0)    --创建关闭亡灵的定时器
                 aiObj:CreateTimer(19, 5+y, 1, true, 0)
                 aiObj:CreateTimer(20, 2, 1, true, 0)    --延迟2秒插入1次技能2
                 aiObj:RemoveTimer(16)	--删除定时器6
                 x=x-1
        end
        if timerid == 19 then---释放技能3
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
               aiObj:RemoveTimer(19)	--删除定时器6
        end
        if timerid == 18 then --关闭召唤亡灵控制器
               aiObj:ActiveSpawner(218,false)
        end
        if timerid == 20 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 254
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                         aiObj:Say(aiObj:GetString(149, 2),1)---寒冰爆裂
                end
                aiObj:RemoveTimer(20)	--删除定时器2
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
	local tid = aiObj:GetSelfTID()
		if tid == 15588 then ----异鬼
			aiObj:SetSceneData(3,1)	--修改某场景数据
			--aiObj:SetSceneData(4,1)	--修改某场景数据
			aiObj:ActiveSpawner(242,false)
			aiObj:SetSceneData(5,1)	--修改某场景数据
		end
		if tid == 17776 then ----异鬼
			aiObj:SetSceneData(3,1)	--修改某场景数据
			--aiObj:SetSceneData(4,1)	--修改某场景数据
			aiObj:ActiveSpawner(242,false)
			aiObj:SetSceneData(5,1)	--修改某场景数据
		end
end
--[[当副本内玩家或怪物死亡时调用
killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id,
skill_id, skill_level为杀人者最后一击使用的技能和等级(持续掉血技能死亡如何处理?)
]]--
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
