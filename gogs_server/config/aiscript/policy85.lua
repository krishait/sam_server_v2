--[[
	创建人：朱可为
	用途： 炼狱挑战本-命运之路
			 命运之路_狮鹫 tid = 15477
	         命运之路_三姐妹消失 tid = 15466\15467\15470
			 命运之路_托尔 tid = 15465
]]--

local targetId = 0

function Main (aiObj) --战斗外
     local tid = aiObj:GetSelfTID()
	 if tid == 15477 then
		 if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
	     aiObj:CreateTimer(5,1, 1, true, 0)	--- 用于改变场景参数2，让托尔消失
	 elseif tid == 17728 then
		 if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
	     aiObj:CreateTimer(5,1, 1, true, 0)	--- 用于改变场景参数2，让托尔消失
	 elseif tid == 15466 then
			 aiObj:CreateTimer(6, 20, 1, true, 0)	--- 创建6号定时器(用于自消失）
	 elseif tid == 15467 then
			 aiObj:CreateTimer(6, 20, 1, true, 0)	--- 创建6号定时器(用于自消失）
	 elseif tid == 15470 then
			 aiObj:CreateTimer(6, 20, 1, true, 0)	--- 创建6号定时器(用于自消失）
	 elseif tid == 15465 then  --托尔
				aiObj:CreateTimer(31,2, 1, true, 0)----测试
			 aiObj:SetSceneData(2,0)
			 aiObj:SetSceneData(3,0)
	         local off1 = 0  ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
			 local off2 = 0  ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
			 while 1 == 1 do   ---循环检测场景参数
		         if aiObj:GetSceneData(2) >= 10 and off1 == 0 then
                     ---aiObj:CreateTimer(7,1, 1, true, 0)	--- 创建7号定时器（用于说话）
                     off1 = 1
		         end
				 if aiObj:GetSceneData(3) >= 30 and off2 == 0 then
                     aiObj:CreateTimer(12,1, 1, true, 0)	--- 创建12号定时器（用于激活狮鹫）
					 aiObj:CreateTimer(7,3, 1, true, 0)	--- 创建7号定时器（用于说话）
					 aiObj:Say(aiObj:GetString(110, 1),1) --"接下来该轮到...嗯？我背后有什么？"ww
                     off2 = 1
		         end
		         if off1 == 1 and off2 == 1 then   ---全部开关都关闭后，关闭循环
			         break
		         end
		         aiObj:Sleep(1)
             end
	 end
end

function Battle(aiObj) --战斗主函数
     if targetId == 0 then
        targetId = aiObj:TargetFirst()
        if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
            aiObj:SetPortraitInfo(targetId, 1.0)
        else
            targetId = 0
        end
    end
aiObj:CreateTimer(1,5, 1, true, 0)	--- 释放技能1
aiObj:CreateTimer(3,25, 0, true, 0)	--- 移动
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then  ---狮鹫BOSS
		 if aiObj:TargetFar() ~= ffffffffffffffff then
             local target = aiObj:TargetFar()
			 local skill = 360
			 local skill_level =skilllevel
             aiObj:CastSkill(target, skill, skill_level)
	    end
		aiObj:CreateTimer(2,15, 0, true, 0)	--- 释放技能1
				if skilllevel==2 then
			aiObj:CreateTimer(13,3,4,true,0)    ---创建地狱普攻定时器
		end
    end
	if timerid == 2 then  ---狮鹫BOSS
		 if aiObj:TargetFar() ~= ffffffffffffffff then
             local target = aiObj:TargetFar()
			 local skill = 360
			 local skill_level =skilllevel
             aiObj:CastSkill(target, skill, skill_level)
	    end
    end
	if timerid == 3 then  ---狮鹫BOSS
			 aiObj:RemoveTimer(2)
			aiObj:CreateTimer(4,2, 1, true, 0)	--- 释放技能2
    end
	if timerid == 4 then  ---狮鹫BOSS
		 if aiObj:GetSelfID() ~= ffffffffffffffff then
             local target = aiObj:GetSelfID()
			 local skill = 361						--冲锋大跳
			 local skill_level =skilllevel
             aiObj:CastSkill(target, skill, skill_level)
	    end
		aiObj:CreateTimer(2,15, 0, true, 0)	--- 释放技能1
		if skilllevel==2 then
			aiObj:CreateTimer(13,3,4,true,0)    ---创建地狱普攻定时器
		end
    end
	if timerid == 13 then  ---狮鹫释放地狱普攻
		if aiObj:TargetFar() ~= ffffffffffffffff then
             local target = aiObj:TargetFar()
			 local skill = 362
			 local skill_level =skilllevel
             aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 5 then  ---狮鹫BOSS
		 aiObj:SetSceneData(2,10)
    end
	if timerid == 6 then  ---三姐妹
		 aiObj:SelfDisappear()
    end
	if timerid == 7 then  ---托尔
		 ---aiObj:Say("接下来该轮到...嗯？我背后有什么？",1)
		 aiObj:CreateTimer(8,3, 1, true, 0)	--- 创建8号定时器（用于走路）
	end
	if timerid == 8 then  ---托尔
		 local x = -15.0236
		 local y = 14.6176
		 local z = 220.4717
		 aiObj:AddMoveTask(x,y,z)
		 aiObj:CreateTimer(9,2, 1, true, 0)	--- 创建9号定时器（用于说话）
	end
	if timerid == 9 then  ---托尔
		 aiObj:Say(aiObj:GetString(110, 2),1) --"哇，我最讨厌鸟了！本大爷先闪了！不要追我啊！"
		 aiObj:CreateTimer(10,2, 1, true, 0)	--- 创建10号定时器（用于逃跑）
	end
	if timerid == 10 then  ---托尔
		 local x = -15.5843
		 local y = 13.7126
		 local z = 243.5879
		 aiObj:AddMoveTask(x,y,z)
		 aiObj:CreateTimer(11,5, 1, true, 0)	--- 创建11号定时器（用于自消失）
	end
	if timerid == 11 then  ---托尔
		 aiObj:SelfDisappear()
	end
	if timerid == 12 then  ---托尔
		 aiObj:ActiveSpawner(196,true)
	end
		if timerid == 31 then  ---托尔
		 aiObj:Say(adsfasdggasdgas, 1, 0)--说一句话
	end
end




function OnDeath(aiObj,idAttacker)

end				--当AI对象死亡时会被调用
function OnReborn(aiObj)
end					--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
function OnStartCombat(aiObj)
end					--当战斗开始时调用，此调用早于Battle开始执行
function OnEndCombat(aiObj)

end					--战斗结束时调用
function OnPathEnd(aiObj,pathid)
end				--当走完一条路线时调用
function OnKillTarget(aiObj,idWho)
end				--当杀死一个对象时调用
function OnGreeting(aiObj,who,faction)
end				--当服务NPC呗玩家对话时调用
--function OnScriptEvent(aiObj, who, param1, pararm2) 		--当其他NPC给此对象发送策略时调用
									--玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为。
									--who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。
function OnScriptEvent(aiObj,who,param1,param2)  --当沙暴龙发送1，1时，查询沙暴龙坐标

end
function OnSkillAttacked(aiObj, who, master, skill_id)
end		--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id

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
