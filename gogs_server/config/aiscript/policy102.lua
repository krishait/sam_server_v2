--[[
	创建人：huobainian
	用途：混乱觉醒-沙暴龙
]]--


function Main(aiObj)
---主函数，在非战斗状态会被持续执行
---aiObj:Say("我在战斗外！",0)
        aiObj:ActiveSpawner(809,false)
		aiObj:SetSceneData(111,0)
		aiObj:SetSceneData(112,0)
		aiObj:SetSceneData(113,0)
		aiObj:SetSceneData(114,0)
		aiObj:SetSceneData(115,0)
end

function Battle(aiObj)
        aiObj:CreateTimer(1, 4, 1, true, 0)                            ---创建技能1定时器,定时器1用于第一次释放技能1
		aiObj:CreateTimer(8, 30, 1, true, 0)                            ---创建特殊机制定时器,定时器8用于第一次释放特殊机制
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
                        ---释放技能1
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1794, 1)
                end
				 aiObj:RemoveTimer(1)	--删除定时器1
                 aiObj:CreateTimer(2, 10, 1, true, 0)    --创建技能2定时器
        end
        if timerid == 2 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1795, 1)
                end
                 aiObj:RemoveTimer(2)	--删除定时器2
                 aiObj:CreateTimer(3, 10, 1, true, 0)    --创建技能3定时器
        end
        if timerid == 3 then
                        ---释放技能3
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1796, 1)
                end
                 aiObj:RemoveTimer(3)	--删除定时器3
                 aiObj:CreateTimer(4, 12, 1, true, 0)    --创建技能4定时器
        end
        if timerid == 4 then
                        ---释放技能4
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1797, 1)
                end
                 aiObj:RemoveTimer(4)	--删除定时器4
				 aiObj:CreateTimer(5, 12, 1, true, 0)    --创建技能4定时器
        end
        if timerid == 5 then
                        ---释放技能4
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1797, 1)
                end
                 aiObj:RemoveTimer(5)	--删除定时器5
				 aiObj:CreateTimer(6, 10, 1, true, 0)    --创建技能5定时器
        end
        if timerid == 6 then
                        ---释放技能5
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1798, 1)
                end
                 aiObj:RemoveTimer(6)	--删除定时器6
				 aiObj:CreateTimer(7, 14, 1, true, 0)    --创建技能6定时器
        end
        if timerid == 7 then
                        ---释放技能6
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , 1799, 1)
                end
                aiObj:RemoveTimer(7)	--删除定时器7
				aiObj:CreateTimer(1, 10, 1, true, 0)    --创建技能1定时器
		end
        if timerid == 8 then    ---释放特殊机制
		        aiObj:Say("$dialog3431",1,0) --屏幕中心提醒
                aiObj:ActiveSpawner(809,true) -----开启水晶控制器
		        aiObj:RemoveTimer(8)
                aiObj:CreateTimer(9, 5, 0, true, 0)---创建场景检测定时器，检测矿物情况						           					     	
        end
        if timerid == 9 then			    
                if aiObj:GetSceneData(111)+aiObj:GetSceneData(112)+aiObj:GetSceneData(113)+aiObj:GetSceneData(114)+aiObj:GetSceneData(115) == 5 then
	                     aiObj:CastSkill(aiObj:GetSelfID(), 1844, 1)--施加减防debuff
		                 aiObj:Say("$dialog3432",1,0) --屏幕中心提醒 
						 aiObj:SetSceneData(111,0)
						 aiObj:SetSceneData(112,0)
						 aiObj:SetSceneData(113,0)
						 aiObj:SetSceneData(114,0)
						 aiObj:SetSceneData(115,0)
				         aiObj:ActiveSpawner(809,false)  ---关闭控制器
		                 aiObj:RemoveTimer(9)						 
						 aiObj:CreateTimer(8, 30, 1, true, 0)
                end
		end
		
end
function OnDeath(aiObj,idAttacker)
---当AI对象死亡时会被调用
        aiObj:ActiveSpawner(809,false)
		aiObj:SetSceneData(111,0)
		aiObj:SetSceneData(112,0)
		aiObj:SetSceneData(113,0)
		aiObj:SetSceneData(114,0)
		aiObj:SetSceneData(115,0)
  local tid = aiObj:GetSelfTID()
	if tid == 17135 then
		aiObj:SetGlobalData(3001,1)    --修改全局参数，沙暴龙被首杀
	    aiObj:Say("$dialog3456",1,0)---喊话，预告刷新下一只BOSS
    elseif tid == 17702 then
	    aiObj:Say("$dialog3457",1,0)---喊话，预告下一只普通BOSS		
	end	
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
        aiObj:ActiveSpawner(809,false)
		aiObj:SetSceneData(111,0)
		aiObj:SetSceneData(112,0)
		aiObj:SetSceneData(113,0)
		aiObj:SetSceneData(114,0)
		aiObj:SetSceneData(115,0)		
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

function OnScriptEvent(aiObj, who, param1, param2)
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
