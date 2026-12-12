--[[
	创建人：zhukewei
	用途：炼狱挑战本-恶魔法阵
]]--

local skills_list = {[1] = {id = 163, level = 1, cooldown = 1,  word = "冲锋"},
                     [2] = {id = 164, level = 1, cooldown = 1, word = "焚烧"},
                     [3] = {id = 165, level = 1, cooldown = 1, word = "落石"},
					 [4] = {id = 166, level = 1, cooldown = 1, word = "骨镰"},
					 [5] = {id = 30, level = 1, cooldown = 1, word = "倒地"},
					     }
function Main(aiObj)--主函数，在非战斗状态会被持续执行
local tid = aiObj:GetSelfTID()
	if tid == 15509 then	--恶魔法阵主控怪
		aiObj:CreateTimer(11, 2, 0, false, 0)	--创建一个定时器
		aiObj:CreateTimer(12, 1, 1, false, 0)	--创建一个定时器
	aiObj:Say("$dialog760",1,0)
	elseif tid == 17769 then	--恶魔法阵主控怪
	aiObj:Say("asdfsadfsadfg760",1,0)
		aiObj:CreateTimer(16, 2, 0, false, 0)	--创建一个定时器
		aiObj:Say("create16",1,0)
		aiObj:CreateTimer(12, 1, 1, false, 0)	--创建一个定时器
	aiObj:Say("$dialog760",1,0)
	elseif tid == 15519 then	--镇压者天使
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
		aiObj:CreateTimer(15, 5, 0, true, 0)	--创建一个定时器用于释放锁链及自消失
	end
	if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
		skilllevel=2
	else
		skilllevel=1
	end
end
function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
local tid = aiObj:GetSelfTID()
	if tid == 15508 then  ---艾尼克斯
		aiObj:Say("$dialog761",1,0)
		aiObj:CreateTimer(1, 2, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
		aiObj:CreateTimer(6, 40, 0, true, 0)
	end
	if tid == 17766 then  ---艾尼克斯
		aiObj:Say("$dialog761",1,0)
		aiObj:CreateTimer(1, 2, 1, true, 0)                                    ---创建技能1定时器和定时器5,定时器1用于第一次释放技能1,定时器5用于周期释放技能1
		aiObj:CreateTimer(6, 40, 0, true, 0)
	end
end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用
---aiObj:Say("我死啦！",0)
aiObj:ActiveSpawner(143,true) ---激活死亡摄像机
aiObj:Say("$dialog762",1,0)
end

function OnReborn(aiObj)--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作

end
function OnStartCombat(aiObj)--当战斗开始时调用，此调用早于Battle开始执行

end
function OnEndCombat(aiObj)--战斗结束时调用

end
function OnPathEnd(aiObj,pathid)--当走完一条路线时调用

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
function OnScriptTimer(aiObj, timerid, remain_count, arg)--当计时器到时后如何操作。
	if timerid == 1  or timerid ==6 then
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()			--返回仇恨列表第一个，释放技能骨镰
			---aiObj:Say("锁定第一仇恨",0)--说一句话
			local skill = 166
			local skill_level = skilllevel
			aiObj:CastSkill(target, skill, skill_level)	--对某目标释放技能，效果同策略,有可能会延迟，也有几率放不出来
			---aiObj:Say("释放技能冲锋",0)--说一句话
		end
		aiObj:CreateTimer(2, 10, 1, true, 0)    --创建技能2定时器
	end
	if timerid == 2 then
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()			--返回仇恨列表第一个，释放技能冲锋
			---aiObj:Say("锁定第一仇恨",0)--说一句话
			local skill = 163
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)	--对某目标释放技能，效果同策略,有可能会延迟，也有几率放不出来
		end
		aiObj:CreateTimer(3, 10, 1, true, 0)    --创建技能2定时器
	end
	if timerid == 3 then
		if aiObj:TargetFar() ~= ffffffffffffffff then
			local target = aiObj:TargetFar()			--返回仇恨列表第一个，释放技能焚烧
			local skill = 164
			local skill_level = 1
			aiObj:CastSkill(target, skill, skill_level)	--对某目标释放技能，效果同策略,有可能会延迟，也有几率放不出来
		end
		aiObj:CreateTimer(4, 10, 1, true, 0)    --创建技能2定时器
	end
	if timerid == 4 then
		if aiObj:GetInstanceDifficulty()>0 then --地狱难度召唤怪物包攻击天使
			local x = math.random(1,100)
			if x <= 33 then
				aiObj:CreateMob(17378, 106, -73.17, 1, 206.6, 0) -- 召唤小怪攻击天使
				aiObj:Say("$dialog1992",1,0) -- 刷新恶魔指示喊话
			elseif x >= 67 then
				aiObj:CreateMob(17378, 106, -85.727, 1, 184.85, 0) -- 召唤小怪攻击天使
				aiObj:Say("$dialog1992",1,0) -- 刷新恶魔指示喊话
			else
				aiObj:CreateMob(17378, 106, -60.613, 1, 184.85, 0) -- 召唤小怪攻击天使
				aiObj:Say("$dialog1992",1,0) -- 刷新恶魔指示喊话
			end
		end
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local target = aiObj:TargetFirst()			--返回仇恨列表第一个，释放技能落石
			local skill = 165
			local skill_level = skilllevel
			aiObj:CastSkill(target, skill, skill_level)	--对某目标释放技能，效果同策略,有可能会延迟，也有几率放不出来
		end
		aiObj:RemoveTimer(4)	--删除定时器4
	end
	if timerid==11 then
		if aiObj:GetSceneData(1) == 5 then   --修改某场景数据
			--aiObj:CreateMob(380, 106, -86.1, -0.01, 194, 0) --召唤怪物包
			aiObj:SetSceneData(1,10)
		end
		if aiObj:GetSceneData(2) == 5 then   --修改某场景数据
			--aiObj:CreateMob(380, 106, -68.06, -0.52, 201.8, 0) --召唤怪物包
			aiObj:SetSceneData(2,10)
		end
		if aiObj:GetSceneData(3) == 5 then   --修改某场景数据s
			--aiObj:CreateMob(380, 106, -62.4, -0.5, 180.1, 0) --召唤怪物包
			aiObj:SetSceneData(3,10)
		end
		local a = aiObj:GetSceneData(1)		--修改某场景数据
			---aiObj:Say("场景参数a为！"..a,0)
		local b = aiObj:GetSceneData(2)		--修改某场景数据
			---aiObj:Say("场景参数b为！"..b,0)
		local c = aiObj:GetSceneData(3)		--修改某场景数据
			---aiObj:Say("场景参数c为！"..c,0)
		if a == 10  and b == 10 and c == 10 then
			--aiObj:CreateMob(940, 106, -86.1, -0.01, 194, 0) --召唤怪物包
			--aiObj:CreateMob(940, 106, -68.06, -0.52, 201.8, 0) --召唤怪物包
			--aiObj:CreateMob(940, 106, -62.4, -0.5, 180.1, 0) --召唤怪物包
			aiObj:SetSceneData(1,11)
			aiObj:SetSceneData(2,11)
			aiObj:SetSceneData(3,11)
			aiObj:CreateTimer(13, 3, 1, false, 0)	--创建一个定时器
		end
		if aiObj:GetSceneData(5) == 1 then   --修改某场景数据
			local target = aiObj:GetSelfID()--取得自己的ID释放自杀
			---aiObj:Say("我选中了自己！",0)
			local skill =189
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			---aiObj:Say("我释放技能189",0)
		end
	end
	if timerid==12 then
		aiObj:SetSceneData(1,0)
		---aiObj:Say("我把场景参数1设为0啦！",0)
		aiObj:SetSceneData(2,0)
		---aiObj:Say("我把场景参数2设为0啦！",0)
		aiObj:SetSceneData(3,0)
		---aiObj:Say("我把场景参数3设为0啦！",0)
		aiObj:SetSceneData(4,0)
		---aiObj:Say("我把场景参数1设为0啦！",0)
	end
	if timerid ==13 then
		aiObj:RemoveTimer(11)		--删除一个定时器
		aiObj:CreateMob(17376, 243, -73.17, 1, 206.6, 0) --召唤怪物包
		aiObj:CreateMob(17376, 243, -85.727, 1, 184.85, 0) --召唤怪物包
		aiObj:CreateMob(17376, 243, -60.613, 1, 184.85, 0) --召唤怪物包
		aiObj:CreateTimer(14, 5, 1, false, 0)	--创建一个定时器
	end
	if timerid == 14 then
		aiObj:RemoveTimer(13)		--删除一个定时器
		aiObj:Say("$dialog1621",1,0) -- 绿圈指示喊话
		aiObj:CreateMob(17374, 243, -73.17, 1, 192.1, 0) --召唤怪物包
		aiObj:ActiveSpawner(355,true)	--激活指示绿圈
		---aiObj:Say("召唤boss啦",0)
	end
	if timerid ==15 then
		local target = aiObj:GetSelfID()--取得自己的ID
		local skill = 233
		local skill_level =skilllevel
		aiObj:CastSkill(target, skill, skill_level)
		---aiObj:Say("我释放技能233",0)
		if  aiObj:GetSceneData(5) ==1 then --修改某场景数据
			aiObj:SelfDisappear()			--自消失
		end
	end
		if timerid==16 then
		if aiObj:GetSceneData(1) == 5 then   --修改某场景数据
			--aiObj:CreateMob(380, 106, -86.1, -0.01, 194, 0) --召唤怪物包
			aiObj:SetSceneData(1,10)
		end
		if aiObj:GetSceneData(2) == 5 then   --修改某场景数据
			--aiObj:CreateMob(380, 106, -68.06, -0.52, 201.8, 0) --召唤怪物包
			aiObj:SetSceneData(2,10)
		end
		if aiObj:GetSceneData(3) == 5 then   --修改某场景数据s
			--aiObj:CreateMob(380, 106, -62.4, -0.5, 180.1, 0) --召唤怪物包
			aiObj:SetSceneData(3,10)
		end
		local a = aiObj:GetSceneData(1)		--修改某场景数据
			---aiObj:Say("场景参数a为！"..a,0)
		local b = aiObj:GetSceneData(2)		--修改某场景数据
			---aiObj:Say("场景参数b为！"..b,0)
		local c = aiObj:GetSceneData(3)		--修改某场景数据
			---aiObj:Say("场景参数c为！"..c,0)
		if a == 10  and b == 10 and c == 10 then
			--aiObj:CreateMob(940, 106, -86.1, -0.01, 194, 0) --召唤怪物包
			--aiObj:CreateMob(940, 106, -68.06, -0.52, 201.8, 0) --召唤怪物包
			--aiObj:CreateMob(940, 106, -62.4, -0.5, 180.1, 0) --召唤怪物包
			aiObj:SetSceneData(1,11)
			aiObj:SetSceneData(2,11)
			aiObj:SetSceneData(3,11)
			aiObj:CreateTimer(17, 3, 1, false, 0)	--创建一个定时器
		end
		if aiObj:GetSceneData(5) == 1 then   --修改某场景数据
			local target = aiObj:GetSelfID()--取得自己的ID释放自杀
			---aiObj:Say("我选中了自己！",0)
			local skill =189
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			---aiObj:Say("我释放技能189",0)
		end
	end
		if timerid ==17 then
		aiObj:RemoveTimer(16)		--删除一个定时器
		aiObj:CreateMob(17376, 243, -73.17, 1, 206.6, 0) --召唤怪物包
		aiObj:CreateMob(17376, 243, -85.727, 1, 184.85, 0) --召唤怪物包
		aiObj:CreateMob(17376, 243, -60.613, 1, 184.85, 0) --召唤怪物包
		aiObj:CreateTimer(18, 5, 1, false, 0)	--创建一个定时器
	end
		if timerid == 18 then
		aiObj:RemoveTimer(17)		--删除一个定时器
		aiObj:Say("$dialog1621",1,0) -- 绿圈指示喊话
		aiObj:CreateMob(17771, 243, -73.17, 1, 192.1, 0) --召唤怪物包
		aiObj:ActiveSpawner(355,true)	--激活指示绿圈
		---aiObj:Say("召唤boss啦",0)
	end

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
	boss_state = 0 ---BOSS恢复正常状态
	aiObj:ClearAITask()
	---aiObj:Say("我倒地了！",0)
	if aiObj:GetSelfID() ~= ffffffffffffffff then --- 对自己使用技能倒地
		 local target = aiObj:GetSelfID()
		 local skill =198
		 local skill_level =1
		 aiObj:CastSkill(target, skill, skill_level)
	end
end

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
