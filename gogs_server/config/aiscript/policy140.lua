--[[
	创建人：田明东
	用途：马里奥火球怪 tid = 4901
			一二三喷火怪 tid = 4903
			一齐喷火怪 tid = 4904
			一一零喷火怪 tid = 4905
			冰风之壶 tid = 5035
			冰锥1 tid = 5036
			冰锥2 tid = 5037
			冰锥3 tid = 5038
			10级副本排列旋风透明怪 tid = 6569
]]--


local targetId = 0

function Main(aiObj)
     local tid = aiObj:GetSelfTID()
---主函数，在非战斗状态会被持续执行
     ---aiObj:Say("我在吟唱！我在战斗外！",0)
	 if tid == 4901 then
		 aiObj:CreateTimer(1,1, 1, true, 0)
	 elseif tid== 5035 then
	     aiObj:CreateTimer(5,1, 1, true, 0)
	 elseif tid== 6569  and aiObj:GetInstanceDifficulty()>2 then   --只在地狱及以上难度才放技能
	     aiObj:CreateTimer(15,5, 0, true, 0)
	 end
end
function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
     local tid = aiObj:GetSelfTID()
     if tid == 4903 then
		 aiObj:CreateTimer(2,1, 1, true, 0)
	 elseif tid== 4904 then
	     aiObj:CreateTimer(3,1, 1, true, 0)
     elseif tid== 4905 then
	     aiObj:CreateTimer(4,1, 1, true, 0)
	 elseif tid== 5036 then
	     aiObj:CreateTimer(6,1, 1, true, 0)
	 elseif tid== 5037 then
	     aiObj:CreateTimer(7,1, 1, true, 0)
	 elseif tid== 5038 then
	     aiObj:CreateTimer(8,1, 1, true, 0)
	 end
end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用
end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then  ---马里奥火球
	  if aiObj:GetSelfID() ~= ffffffffffffffff then
			local target = aiObj:GetSelfID()
			local skill = 623
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 2 then ---一二三喷火怪
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 624
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(9,4, 0, true, 0)	--- 创建9号定时器（用于释放下一步技能）
		end
     end
	 if timerid == 3 then ---一齐喷火怪
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 630
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(10,4, 0, true, 0)	--- 创建10号定时器（用于释放下一步技能）
		end
     end
	 if timerid == 4 then ---一一零喷火怪
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 631
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(11,7, 0, true, 0)	--- 创建11号定时器（用于释放下一步技能）
		end
     end
	 if timerid == 5 then ---冰风之壶
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 660
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 6 then ---冰锥1
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 662
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(12,4, 0, true, 0)	--- 创建12号定时器（用于释放下一步技能）
		end
     end
	 if timerid == 7 then ---冰锥2
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 663
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(13,4, 0, true, 0)	--- 创建13号定时器（用于释放下一步技能）
		end
     end
	 if timerid == 8 then ---冰锥3
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 661
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
			aiObj:CreateTimer(14,7, 0, true, 0)	--- 创建14号定时器（用于释放下一步技能）
		end
     end
	 if timerid == 9 then ---一二三喷火怪
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 624
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 10 then ---一齐喷火怪
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 630
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 11 then ---一一零喷火怪
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 631
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 12 then ---冰锥1
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 662
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 13 then ---冰锥2
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 663
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 14 then ---冰锥3
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 661
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)
		end
     end
	 if timerid == 15 then ---排列旋风
         if aiObj:GetSelfID() ~= ffffffffffffffff then
		    local target = aiObj:GetSelfID()
			local skill = 854
			if aiObj:GetSceneData(3) >= 30 then
				local skill_level = 2
			else
				local skill_level = 1
			end
						aiObj:CastSkill(target, skill, skill_level)
		end
     end
end

function OnReborn(aiObj)--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作

end
function OnStartCombat(aiObj)--当战斗开始时调用，此调用早于Battle开始执行

end
function OnEndCombat(aiObj)--战斗结束时调用

end
function OnPathEnd(aiObj,pathid)--当走完一条路线时调用

end

function OnEndCombat(aiObj)
---战斗结束时调用

end
function OnKillTarget(aiObj,idWho)--当杀死一个对象时调用

end
function OnGreeting(aiObj,who,faction)--当服务NPC呗玩家对话时调用

end
function OnScriptEvent(aiObj, who, param1, pararm2) --当其他NPC给此对象发送策略时调用
	--玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为.
	--who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。

end
function OnSkillAttacked(aiObj, who, master, skill_id)--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id

end

function OnMoveToEnd()--当moveto结束后调用

end
function InstOnPlayerAccess(aiObj, who, action)--当玩家进入或退出副本时调用
	--who是玩家id, action为玩家行为,1表示进入,2表示离开,该函数只作用于玩家,对宠物不起作用

end
function InstOnDeath(aiObj, killer, master, victim) --当副本内玩家或怪物死亡时调用
	--killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id

end
function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level) --当副本内怪物使用技能时调用,仅限首领级怪物
	--caster为释放者id,target为其目标id,skill_id为使用的技能id,skill_level为使用技能的等级

end
function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
