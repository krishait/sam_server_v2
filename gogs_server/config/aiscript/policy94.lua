--[[
	创建人：guoshen
	用途：英杰试炼主控 tid == 15537，
			森林幼龙 tid == 15545
			花精灵 tid == 4164
			德鲁伊兄弟 tid == 15543 15546
			德鲁伊分身 tid == 15542 -- 90
			透明传送怪1 tid == 15539 --91
			透明传送怪2 tid == 15540 -- 89
			透明传送怪3 tid == 15541 -- 92
]]--




--创建技能列表

-- 创建位置列表
--local pos_list = {[1] = {x = -59.94, y = -0.79, z = 191.12},--创建位置列表
--						[2] = {x = -76.85, y = -0.79, z = 209.96},
--						[3] = {x = -85.02, y = -0.79, z = 168.78},
--						}
local skilllevel = 1

function Main (aiObj) --战斗外
	local tid = aiObj:GetSelfTID()
		if tid == 15537 then-- 主控怪
	---------------------------------地狱本难度------------------------
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
	---------------------------------地狱本难度---------------------------------
			aiObj:SetSceneData(1,0)  --分身怪物击杀计数
			aiObj:SetSceneData(2,0)  --黑夜来临分身怪物击杀计数
			aiObj:SetSceneData(3,0)  --传送2  中心
			aiObj:SetSceneData(10,0)  --森林幼龙怪物击杀计数
			aiObj:SetSceneData(11,0)  --花精灵怪物击杀计数
			aiObj:SetSceneData(12,0)  --德鲁伊兄弟怪物击杀计数，死一个加1
			aiObj:CreateTimer(1, 1, 0, true, 0)
			aiObj:CreateTimer(2, 5, 1, true, 0)
		elseif tid == 15545 then -- 森林幼龙
			local off1 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
				while 1 == 1 do   ---循环检测场景参数
					if aiObj:GetSceneData(1) == 1 then
						aiObj:AddMoveTask(-51.57,19.2,-215.8)		--场景参数等于1时，幼龙移动到
						aiObj:Say("$dialog524",1,0)--说一句话
						off1 = 1
					end
					if off1 == 1 then
						break
					end
						 aiObj:Sleep(1)
				end
		elseif tid == 15544 then -- 花精灵
			local off1 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
				while 1 == 1 do   ---循环检测场景参数
					if aiObj:GetSceneData(10) == 1 then
						aiObj:AddMoveTask(-51.57,19.2,-215.8)		--场景参数等于1时，幼龙移动到
						aiObj:Say("$dialog525",1,0)--说一句话
						off1 = 1
					end
					if off1 == 1 then
						break
					end
						 aiObj:Sleep(1)
				end
		elseif tid == 15543 or tid == 15546 then --德鲁伊兄弟
			local off1 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
				while 1 == 1 do   ---循环检测场景参数
					if aiObj:GetSceneData(11) == 1 then
						aiObj:AddMoveTask(-51.57,19.2,-215.8)		--场景参数等于1时，幼龙移动到
						aiObj:Say("$dialog526",1,0)--说一句话
						off1 = 1
					end
					if off1 == 1 then
						break
					end
						 aiObj:Sleep(1)
				end
		elseif tid == 15542 then -- 德鲁伊分身
			if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
				skilllevel=2
			else
				skilllevel=1
			end

---加层怪物
	elseif tid == 17789 then -- 森林幼龙
			local off1 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
				while 1 == 1 do   ---循环检测场景参数
					if aiObj:GetSceneData(1) == 1 then
						aiObj:AddMoveTask(-51.57,19.2,-215.8)		--场景参数等于1时，幼龙移动到
						aiObj:Say("$dialog524",1,0)--说一句话
						off1 = 1
					end
					if off1 == 1 then
						break
					end
						 aiObj:Sleep(1)
				end
		elseif tid == 17788 then -- 花精灵
			local off1 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
				while 1 == 1 do   ---循环检测场景参数
					if aiObj:GetSceneData(10) == 1 then
						aiObj:AddMoveTask(-51.57,19.2,-215.8)		--场景参数等于1时，幼龙移动到
						aiObj:Say("$dialog525",1,0)--说一句话
						off1 = 1
					end
					if off1 == 1 then
						break
					end
						 aiObj:Sleep(1)
				end
		elseif tid == 17787 or tid == 17790 then --德鲁伊兄弟
			local off1 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
				while 1 == 1 do   ---循环检测场景参数
					if aiObj:GetSceneData(11) == 1 then
						aiObj:AddMoveTask(-51.57,19.2,-215.8)		--场景参数等于1时，幼龙移动到
						aiObj:Say("$dialog526",1,0)--说一句话
						off1 = 1
					end
					if off1 == 1 then
						break
					end
						 aiObj:Sleep(1)
				end
		elseif tid == 17786 then -- 德鲁伊分身
			if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
				skilllevel=2
			else
				skilllevel=1
			end

			while 1 == 1 do   ---循环检测场景参数
				 if aiObj:GetSelfID() ~= ffffffffffffffff then
					local target = aiObj:GetSelfID()
					local skill =282
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
				end
				 aiObj:Sleep(2)
			end
		end

end

function Battle(aiObj) --战斗主函数
	local tid = aiObj:GetSelfTID()
		---------------------------------------------地狱副本----------------------------------------------------------------------------------------
		if tid ==15547 then -- 地狱森林幼龙
             aiObj:CreateTimer(3,4, 0, true, 0) ---------------------加防光环
		elseif tid == 15548 then -- 花精灵
			 aiObj:CreateTimer(4,4, 0, true, 0)---------------------加血光环
		elseif tid == 15549 then --德鲁伊哥哥
			 aiObj:CreateTimer(5,4, 0, true, 0)---------------------减防光环
		elseif tid == 15550 then --德鲁伊弟弟
			 aiObj:CreateTimer(6,4, 0, true, 0)---------------------加攻光环
		end
		--加层怪物
		if tid ==17789 then -- 地狱森林幼龙
             aiObj:CreateTimer(3,4, 0, true, 0) ---------------------加防光环
		elseif tid == 17792 then -- 花精灵
			 aiObj:CreateTimer(4,4, 0, true, 0)---------------------加血光环
		elseif tid == 17793 then --德鲁伊哥哥
			 aiObj:CreateTimer(5,4, 0, true, 0)---------------------减防光环
		elseif tid == 17794 then --德鲁伊弟弟
			 aiObj:CreateTimer(6,4, 0, true, 0)---------------------加攻光环
		end
	-----------------------------------------------------------
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then
		if aiObj:GetSceneData(1)==10 then
			aiObj:ActiveSpawner(201,true)
		end
		if aiObj:GetSceneData(1)==20 then
			aiObj:ActiveSpawner(202,true)
		end
		if aiObj:GetSceneData(12)==2 then
			aiObj:ActiveSpawner(203,true)
		end
	end
	if timerid == 2 then
		aiObj:SetSceneData(1,1)  --设置场景参数1为1，驱动花精灵移动
	end
	----------------------------------------------地狱本调整--------------------------
	if timerid == 3 then  --幼龙加防
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:GetSelfID()--取得自己的ID
			local skill = 1359
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 4 then  --花仙子回血
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:GetSelfID()--取得自己的ID
			local skill = 1360
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 5 then  --德鲁伊哥哥减伤
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:GetSelfID()--取得自己的ID
			local skill = 1361
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 6 then  --德鲁伊弟弟加攻
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:GetSelfID()--取得自己的ID
			local skill = 1362
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	-------------------------------------------------------------------------------------------------------------------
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
	local tid = aiObj:GetSelfTID()
		if tid == 15545 then -- 森林幼龙
			aiObj:ChangeFaction(9)		--改变阵营
			aiObj:SetSceneData(1,0)
		elseif tid == 15544 then -- 花精灵
			aiObj:ChangeFaction(9)		--改变阵营
			aiObj:SetSceneData(10,0)
		elseif tid == 15543 or tid == 15546 then --德鲁伊兄弟
			aiObj:ChangeFaction(9)		--改变阵营
			aiObj:SetSceneData(11,0)
		end
		----加层怪物
		if tid == 17789 then -- 森林幼龙
			aiObj:ChangeFaction(9)		--改变阵营
			aiObj:SetSceneData(1,0)
		elseif tid == 17788 then -- 花精灵
			aiObj:ChangeFaction(9)		--改变阵营
			aiObj:SetSceneData(10,0)
		elseif tid == 17787 or tid == 17790 then --德鲁伊兄弟
			aiObj:ChangeFaction(9)		--改变阵营
			aiObj:SetSceneData(11,0)
		end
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
