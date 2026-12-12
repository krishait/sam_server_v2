--[[
	创建人：liwenhui
	用途：英杰试炼德鲁伊boss
]]--


local skilllevel = 1 ---------------------------地狱难度判定
local rand = 1 -------------------------------随机传送闪现判定
local off1 = 0 --------------------------------只出现一次黑夜降临开关
local off2 = 0 --------------------------------隐身驱散开关

function Main (aiObj) --战斗外
------------------------------------------------------------------------------------------------------------------
local tid = aiObj:GetSelfTID()
if tid == 15538 then ---德鲁伊
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
	elseif tid == 15551 then ------------驱散怪
		aiObj:CreateTimer(6,3 , 0, false, 0)	--- 检测到驱散怪创建定时器驱散BOSS无敌
   end
   if tid == 17785 then ---德鲁伊
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
   end
end

function Battle(aiObj) --战斗主函数
		local tid = aiObj:GetSelfTID()
			if tid == 15538 then ---德鲁伊
				aiObj:Say("$dialog858",1,0) -- 开场对话
				aiObj:CreateTimer(1,5 , 1, true, 0)	--- 释放叶之风
			end
			if tid == 17785 then ---德鲁伊
				aiObj:Say("$dialog858",1,0) -- 开场对话
				aiObj:CreateTimer(1,5 , 1, true, 0)	--- 释放叶之风
			end
end


function OnScriptTimer(aiObj, timerid, remain_count, arg)---当计时器到时后如何操作。

	if timerid == 1 then --------------------------释放叶之风
		aiObj:Say(aiObj:GetString(87, 2),1) --"春天来了"
		if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 286
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
		end
		if skilllevel == 2 then
			aiObj:Say("$dialog2603",1,0) ---------------------------------------地狱花苞提示
		end
		aiObj:RemoveTimer(1)
		aiObj:CreateTimer(2,5 , 1, true, 0)	--- 释放荆棘
	end

	if timerid == 2 then --------------------------释放荆棘
		if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 291
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
		end
		aiObj:RemoveTimer(2)
		aiObj:CreateTimer(3,8 , 1, true, 0)	--- 释放闪现
	end

	if timerid == 3 then --------------------------释放闪现
	      local rand = math.random(1,5)
		if rand <=3 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then --------------------闪现表现技能
					local target = aiObj:TargetFirst()
					local skill = 277
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(7,2, 1, true, 0) -------------------------专门释放传送到一边
		else
			if aiObj:TargetFirst() ~= ffffffffffffffff then --------------------闪现表现技能
						local target = aiObj:TargetFirst()
						local skill = 277
						local skill_level =skilllevel
						aiObj:CastSkill(target, skill, skill_level)
			end
			aiObj:CreateTimer(8,2, 1, true, 0) -------------------------专门释放传送到另一边
		end
		aiObj:RemoveTimer(3)
		if off1 == 0 then
			aiObj:CreateTimer(4,8 , 1, true, 0)	---------------------- 黑夜降临
		else
			aiObj:CreateTimer(1,7 , 1, true, 0)  -----------------------重新循环
		end

	end

	if timerid == 4 then --------------------------黑夜降临
	    if off1 == 0 and aiObj:GetSceneData(2)<=5 then
			aiObj:ActiveSpawner(743,true) -------------开启不脱战小怪
			aiObj:Say(aiObj:GetString(87, 3),1) --"黑夜来临，狂风骤雨"
			aiObj:ActiveSpawner(204,true)  ---分身出现
				if aiObj:TargetFirst() ~= ffffffffffffffff then --------------------中央区域传送
					local target = aiObj:TargetFirst() ------------------------------------闪现到中央区域
					local skill = 277
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
				end
				aiObj:SetSceneData(2,0) ---------------设置场景参数2，重置为0
				if skilllevel == 2 then
					aiObj:Say("$dialog2604",1,0)
					aiObj:ActiveSpawner(598,true)  -----------------------------------地狱本小怪出现
					aiObj:Say("$dialog2605",1,0)  ------------------------------地狱雷击提示
				end
			aiObj:CreateTimer(9,3, 1, true, 0) -------------------------专门释放传送到中央
			off1 = 1
			aiObj:SetForbidBeSelected(true) -----------------------------不可被选择
			aiObj:CreateTimer(5,2 , 0, false, 0)	--- 反复检测场景参数2，等于5的时候释放驱散隐身效果
		end
			aiObj:RemoveTimer(4)
	end

	if timerid == 5 then ------------------------------循环检测场景参数2,等于5时释放消失
		if aiObj:GetSceneData(2)==5 and off2 == 0 then
			aiObj:ActiveSpawner(605,true) ---------------打开BOSS隐身驱散怪
			off2 = 1  -----------------------------------开关改变值，只运行一次有效过程
			aiObj:SetForbidBeSelected(false) -----------BOSS可被重新选择
			aiObj:ActiveSpawner(204,false) -------------关闭分身控制器
			aiObj:ActiveSpawner(743,false) -------------关闭不脱战小怪
			aiObj:CreateTimer(1,7 , 1, true, 0) ----------重新开始循环
			aiObj:RemoveTimer(5)
		end
	end

	if timerid == 6 then  -------------------------驱散小怪开始释放驱散
			if aiObj:GetSelfID() ~= ffffffffffffffff then -- 驱散隐身效果
				local target = aiObj:GetSelfID()
				local skill =276
				local skill_level =skilllevel
				aiObj:CastSkill(target, skill, skill_level)
			end
	end

	if timerid == 7 then  -------------------------传送到一边
		aiObj:LongJump(-43, 19.15, -220.1)
		aiObj:Say(aiObj:GetString(87, -4),1) --"蠢货，我在这儿那"
	end

	if timerid == 8 then  -------------------------传送到另一边
		aiObj:LongJump(-72.9, 19.15, -215.4)
		aiObj:Say(aiObj:GetString(87, -4),1) --"蠢货，我在这儿那"
	end

	if timerid == 9 then  -------------------------传送到中央
		aiObj:LongJump(-51.3, 19.15, -216.2)
		if aiObj:GetSelfID() ~= ffffffffffffffff then -------------------无敌隐身
					local target = aiObj:GetSelfID()
					local skill =275
					local skill_level =skilllevel
					aiObj:CastSkill(target, skill, skill_level)
		end
	end



end




function OnDeath(aiObj,idAttacker)
aiObj:Say("$dialog859",1,0)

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
function OnScriptEvent(aiObj,who,param1,param2)  --

end
function OnSkillAttacked(aiObj, who, master, skill_id)
end		--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id

function OnTriggerQte(aiObj, target)				---当触发QTE时调用


end

	--*****************************************************************************************
---------副本专用事件函数，
function InstOnPlayerAccess(aiObj, who, action, num)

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
