	--[[
	创建人：zhukewei
	用途：炼狱挑战星月池塘
]]--

local x6=0
local x7=0
local x8=0
local x9=2 --召唤食人花上限
local skilllevel=1
--创建技能列表

-- 创建位置列表
--local pos_list = {[1] = {x = -59.94, y = -0.79, z = 191.12},--创建位置列表
--						[2] = {x = -76.85, y = -0.79, z = 209.96},
--						[3] = {x = -85.02, y = -0.79, z = 168.78},
--						}
local shuzi=0 --池塘数字
local chufa=0  --软泥怪触发
local chufa2=0  --食人花触发

function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()
	if tid == 17362 then ---拉墨苏斯
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
		aiObj:SetSceneData(1,0)  --- 软泥怪单次是否死亡
	    aiObj:SetSceneData(11,0)  --- 设置场景参数11为0不在刷新怪物及喊话
	    aiObj:Say("$dialog529",1,0)--说一句话
	end
	if tid == 17795 then ---拉墨苏斯
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
		aiObj:SetSceneData(1,0)  --- 软泥怪单次是否死亡
	    aiObj:SetSceneData(11,0)  --- 设置场景参数11为0不在刷新怪物及喊话
	    aiObj:Say("$dialog529",1,0)--说一句话
	end

end

function Battle(aiObj) --战斗主函数
local tid = aiObj:GetSelfTID()
	if tid == 17362 then ---拉墨苏斯

			aiObj:CreateTimer(1, 12 , 0, true, 0)	--- 释放分裂软泥怪
			aiObj:CreateTimer(3, 7 , 1, true, 0)	--- 释放吐水泡
			aiObj:CreateTimer(4, 15 , 1, true, 0)	--- 释放三连发
			aiObj:CreateTimer(5, 27 , 1, true, 0)	--- 释放喷吐
	elseif  tid == 17370 then
			aiObj:CreateTimer(9, 1 , 1, true, 0)	--- 释放吐水泡
	end
---新加怪物

	if tid == 17795 then ---拉墨苏斯

			aiObj:CreateTimer(1, 12 , 0, true, 0)	--- 释放分裂软泥怪
			aiObj:CreateTimer(3, 7 , 1, true, 0)	--- 释放吐水泡
			aiObj:CreateTimer(4, 15 , 1, true, 0)	--- 释放三连发
			aiObj:CreateTimer(5, 27 , 1, true, 0)	--- 释放喷吐
	elseif  tid == 17798 then
			aiObj:CreateTimer(9, 1 , 1, true, 0)	--- 释放吐水泡
	end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 and x9>0 then  ---释放分裂软泥怪
				x9=x9-1
				math.randomseed(os.clock()*10000)  ---产生随机数字，激活随机笼子
			 shuzi=math.random(1,4)
			 chufa=shuzi+208  --调整为触发器编号
			 chufa2=chufa+4  --对应的食人花编号
				aiObj:ActiveSpawner(chufa,true)
				aiObj:CreateTimer(2, 9, 1, true, 0)  ---倒计时
				aiObj:SetSceneData(1,0)
				aiObj:ClearAITask()
		   if aiObj:TargetFirst() ~= ffffffffffffffff then  ---分裂动作
				local target = aiObj:TargetFirst()
				local skill =296
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
		   end
	end
	if timerid == 2 then  ---清算软泥怪，出现食人花
		if aiObj:GetSceneData(1)<1 then
				aiObj:ActiveSpawner(chufa2,false)
				aiObj:ActiveSpawner(chufa2,true)
				aiObj:ActiveSpawner(chufa,false)
		end
	end
	if timerid == 3 then  ---吐水泡
		if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =294
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
		end
		if x6==0 then
			aiObj:CreateTimer(6,1, 1, true, 0)
			x6=1
		end
	end
				if timerid == 6 then  ---6号计时器辅助
			aiObj:CreateTimer(3,24, 0, true, 0)
				end
	 	if timerid == 4 then  ---三连发
 			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =295
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
            end
			if x7==0 then
				aiObj:CreateTimer(7,1, 1, true, 0)
				x6=1
			end
		end
		if timerid == 7 then  ---6号计时器辅助
			aiObj:CreateTimer(4,24, 0, true, 0)
		end
	 	if timerid == 5 then  ---喷吐
 			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =297
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
            end
			if x8==0 then
				aiObj:CreateTimer(8,1, 1, true, 0)
				x8=1
			end
		end
		if timerid == 8 then  ---6号计时器辅助
			aiObj:CreateTimer(5,24, 0, true, 0)
		end
	-----------------------------------------------地狱本小怪流程-----------------------------------------------------------------
		if timerid == 9 then  ---吐水泡
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =294
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
			 aiObj:RemoveTimer(9)	--删除定时器2
			aiObj:CreateTimer(10, 9 , 1, true, 0)	--- 释放三连发
        end
		if timerid == 10 then  ---三连发
 			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =295
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
            end
			 aiObj:RemoveTimer(10)	--删除定时器2
			aiObj:CreateTimer(11, 15 , 1, true, 0)	--- 释放三连发
		end
		if timerid == 11 then  ---喷吐
 			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill =297
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
            end
			 aiObj:RemoveTimer(11)	--删除定时器2
			aiObj:CreateTimer(9, 15 , 1, true, 0)	--- 释放三连发
		end
end




function OnDeath(aiObj,idAttacker)
aiObj:ActiveSpawner(209,false)  ---脱战消除所有召唤物
aiObj:ActiveSpawner(211,false)
aiObj:ActiveSpawner(212,false)
aiObj:ActiveSpawner(213,false)
aiObj:ActiveSpawner(214,false)
aiObj:ActiveSpawner(215,false)
aiObj:ActiveSpawner(216,false)
aiObj:ActiveSpawner(210,false)

end				--当AI对象死亡时会被调用
function OnReborn(aiObj)
end					--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
function OnStartCombat(aiObj)
end					--当战斗开始时调用，此调用早于Battle开始执行
function OnEndCombat(aiObj)
aiObj:ActiveSpawner(209,false)  ---脱战消除所有召唤物
aiObj:ActiveSpawner(211,false)
aiObj:ActiveSpawner(212,false)
aiObj:ActiveSpawner(213,false)
aiObj:ActiveSpawner(214,false)
aiObj:ActiveSpawner(215,false)
aiObj:ActiveSpawner(216,false)
aiObj:ActiveSpawner(210,false)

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
