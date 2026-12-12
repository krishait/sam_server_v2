--[[
	创建人：guoshen
	用途：蛮族营地主控 tid == 1027
	笼子 123号自消失，三怪物的攻击。
	笼子tid 1037 1042 1043 怪物 1044 1045 1046 猛犸象 tid == 3498
]]--
--创建技能列表

-- 创建位置列表
--local pos_list = {[1] = {x = -59.94, y = -0.79, z = 191.12},--创建位置列表
--						[2] = {x = -76.85, y = -0.79, z = 209.96},
--						[3] = {x = -85.02, y = -0.79, z = 168.78},
--						}

function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()
	if tid == 1027 then
	     aiObj:ActiveSpawner(227,true) -- 开启第三波小怪
		aiObj:SetSceneData(1,0)	--修改场景数据2作为笼子死亡开关
		aiObj:SetSceneData(2,0)	--修改场景数据2作为笼子死亡开关
		aiObj:SetSceneData(3,0)	--修改场景数据3作为逃跑的猛犸笼子死亡开关
		aiObj:CreateTimer(1, 2, 1, true, 0)
		local off1,off2,off3,off4 = 0,0,0,0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
		 while 1 == 1 do   ---循环检测场景参数
			 if aiObj:GetSceneData(1) >= 10 and off1 == 0 then   ---与怪物交战后BOSS喊话
				aiObj:ActiveSpawner(228,true)
				aiObj:ActiveSpawner(227,false)
				aiObj:SetSceneData(3,1)	--修改场景数据3作为逃跑的猛犸笼子死亡开关
				off1 = 1
			end
			if aiObj:GetSceneData(1) >= 5 and  aiObj:GetSceneData(1) < 10 and off2 == 0 then   ---与怪物交战后BOSS喊话
				aiObj:ActiveSpawner(226,true)
				off2 = 1
			end
			aiObj:Sleep(1)

		end
	elseif tid == 1037 then
		aiObj:CreateTimer(2, 1 , 0, true, 0)	--- 笼子1用于检查死亡数量的计时器
	elseif tid == 1042 then
		aiObj:CreateTimer(3, 1 , 0, true, 0)	--- 笼子2用于检查死亡数量的计时器
	elseif tid == 1043 then
		aiObj:CreateTimer(4, 1 , 0, true, 0)	--- 笼子3用于检查死亡数量的计时器
	elseif tid == 1044 then
		aiObj:CreateTimer(5, 1 , 0, true, 0)	--- 怪物1用于检查死亡数量的计时器
	elseif tid == 1045 then
		aiObj:CreateTimer(6, 1 , 0, true, 0)	--- 怪物2用于检查死亡数量的计时器
	elseif tid == 1046 then
		aiObj:CreateTimer(7, 1 , 0, true, 0)	--- 怪物3用于检查死亡数量的计时器
	elseif tid == 3498 then
		aiObj:CreateTimer(17, 1 , 0, true, 0)	--- 怪物3用于检查死亡数量的计时器
		aiObj:CreateTimer(18, 1 , 0, true, 0)	--- 怪物3用于检查死亡数量的计时器
	end
	if tid == 1046 or tid == 1045 or tid == 1044 then
		if aiObj:GetInstanceDifficulty()>2 then -----读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
		       skilllevel=2
			else
			   skilllevel=1
			end
	end

end

function Battle(aiObj) --战斗主函数

end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
	if timerid == 1 then  --开启第一波小怪
		aiObj:ActiveSpawner(225,true)
	end
	if timerid == 2 then  --任意笼子1被激活则关闭ai
		if aiObj:GetSceneData(2)>3 then
			aiObj:RemoveTimer(2)
		end
		if 	aiObj:GetSceneData(2)==1 then  ---转变阵营
			aiObj:ChangeFaction(1)
			aiObj:CreateTimer(8, 1 , 1, true, 0)
			aiObj:SetSceneData(2,4)
		end
	end
	if timerid == 3 then  --任意笼子2被激活则关闭ai
		if aiObj:GetSceneData(2)>3 then
			aiObj:RemoveTimer(3)
		end
		if 	aiObj:GetSceneData(2)==2 then  ---转变阵营
			aiObj:ChangeFaction(1)
			aiObj:CreateTimer(10, 1 , 1, true, 0)
			aiObj:SetSceneData(2,4)
		end
	end
	if timerid == 4 then  --任意笼子3被激活则关闭ai
		if aiObj:GetSceneData(2)>3 then
			aiObj:RemoveTimer(4)
		end
		if 	aiObj:GetSceneData(2)==3 then  ---转变阵营
			aiObj:ChangeFaction(1)
			aiObj:CreateTimer(12, 1 , 1, true, 0)
			aiObj:SetSceneData(2,4)
		end
	end
	if timerid == 5 then
		if aiObj:GetSceneData(2)==8 then
			aiObj:RemoveTimer(5)
		end
		if 	aiObj:GetSceneData(2)==5 then
			aiObj:ChangeFaction(9)
			aiObj:SetSceneData(2,8)
			aiObj:CreateTimer(14, 12 , 0, true, 0)	--- 开启技能
		end
	end
	if timerid == 6 then
		if aiObj:GetSceneData(2)==8 then
			aiObj:RemoveTimer(6)
		end
		if 	aiObj:GetSceneData(2)==6 then
			aiObj:ChangeFaction(9)
			aiObj:SetSceneData(2,8)
			aiObj:CreateTimer(15, 8 , 0, true, 0)	--- 开启技能
		end
	end
	if timerid == 7 then
		if aiObj:GetSceneData(2)==8 then
			aiObj:RemoveTimer(7)
		end
		if 	aiObj:GetSceneData(2)==7 then
			aiObj:ChangeFaction(9)
			aiObj:SetSceneData(2,8)
			aiObj:CreateTimer(16, 7 , 0, true, 0)	--- 开启技能
		end
	end
	if timerid == 8 then    ---使希娅攻击笼子1
	local aid=aiObj:QueryByName(20002)
		aiObj:SendScriptEvent(aid, 2, 2)
		aiObj:CreateTimer(9, 4 , 0, true, 0)
	end
	if timerid == 9 then    ---使希娅攻击笼子1
		if aiObj:GetSceneData(2)>4 then
			aiObj:RemoveTimer(9)
		else
		 local aid=aiObj:QueryByName(20002)
				aiObj:SendScriptEvent(aid, 2, 2)
		end
	end
	if timerid == 10 then    ---使希娅攻击笼子2
		 local aid=aiObj:QueryByName(20002)
			aiObj:SendScriptEvent(aid, 2, 2)
			aiObj:CreateTimer(11, 4 , 0, true, 0)
	end
	if timerid == 11 then    ---使希娅攻击笼子2
		if aiObj:GetSceneData(2)>4 then
			aiObj:RemoveTimer(11)
		else
		 local aid=aiObj:QueryByName(20002)
				aiObj:SendScriptEvent(aid, 2, 2)
		end
	end
	if timerid == 12 then    ---使希娅攻击笼子3
	 local aid=aiObj:QueryByName(20002)
			aiObj:SendScriptEvent(aid, 2, 2)
			aiObj:CreateTimer(13, 4 , 0, true, 0)
	end
	if timerid == 13 then    ---使希娅攻击笼子3
		if aiObj:GetSceneData(2)>4 then
			aiObj:RemoveTimer(13)
		else
		 local aid=aiObj:QueryByName(20002)
			aiObj:SendScriptEvent(aid, 2, 2)
		end
	end
	if timerid == 14 then  ---释放野兽技能1
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 320
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 15 then  ---释放野兽技能2
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 316
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 16 then  ---释放野兽技能3
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()
			local skill = 319
			local skill_level =skilllevel
			aiObj:CastSkill(target, skill, skill_level)
		end
	end
	if timerid == 17 then
		if aiObj:GetSceneData(3) == 1 then
			aiObj:SelfDisappear()			--自消失
		end
	end
	if timerid == 18 then
		aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
	end
end




function OnDeath(aiObj,idAttacker)
local tid = aiObj:GetSelfTID()
	if tid == 1037 then
		aiObj:SetSceneData(2,5)
	elseif tid == 1042 then
		aiObj:SetSceneData(2,6)
	elseif tid == 1043 then
		aiObj:SetSceneData(2,7)
	end
end

			--当AI对象死亡时会被调用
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
