--[[
	创建人：guoshilei
	用途：68级副本-沙暴龙讨伐战
]]--
local skill = {
					{id= 837, level= 1, cd =6},
					{id= 838, level= 1, cd =6},
					{id= 839, level= 1, cd =10},
					{id= 840, level= 1, cd =7},
					{id= 841, level= 1, cd =8},
					{id= 842, level= 1, cd =14}
					}


function Battle(aiObj)
aiObj:CreateTimer(1, 6, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1 then --定时1到时释放技能1,并且重新创建定时器1,创建定时器2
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
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , skill[3].id, skill[3].level)
                end
                 aiObj:RemoveTimer(3)	--删除定时器3
                 aiObj:CreateTimer(4, skill[3].cd, 1, true, 0)    --创建技能4定时器
        end
        if timerid == 4 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , skill[4].id, skill[4].level)
                end
                 aiObj:RemoveTimer(4)	--删除定时器4
				 aiObj:CreateTimer(5, skill[4].cd, 1, true, 0)    --创建技能5定时器
        end
        if timerid == 5 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , skill[5].id, skill[5].level)
                end
                 aiObj:RemoveTimer(5)	--删除定时器5
				 aiObj:CreateTimer(6, skill[5].cd, 1, true, 0)    --创建技能6定时器
        end
        if timerid == 6 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , skill[6].id, skill[6].level)
                end
                 aiObj:RemoveTimer(6)	--删除定时器6
                 aiObj:CreateTimer(7, skill[6].cd, 1, true, 0)    --创建技能1定时器
        end
         if timerid == 7 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , skill[6].id, skill[6].level)
                end
                 aiObj:RemoveTimer(7)	--删除定时器6
                 aiObj:CreateTimer(8, skill[6].cd, 1, true, 0)    --创建技能1定时器
        end
         if timerid == 8 then
                        ---释放技能2
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                         aiObj:CastSkill(aiObj:TargetFirst() , skill[6].id, skill[6].level)
                end
                 aiObj:RemoveTimer(8)	--删除定时器6
                 aiObj:CreateTimer(1, skill[6].cd, 1, true, 0)    --创建技能1定时器
        end
end
function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end
--*****************************************************************************************
