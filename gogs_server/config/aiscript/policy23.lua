--[[
	创建人：guoshen
	用途：沙漠副本-恶魔法阵-主控怪 tid == 374
			天使锁链怪-释放锁链及消失 tid == 938
]]--

function Main(aiObj)--主函数，在非战斗状态会被持续执行
local tid = aiObj:GetSelfTID()
	if tid == 374 then	--恶魔法阵主控怪
		aiObj:CreateTimer(1, 2, 0, false, 0)	--创建一个定时器
			---aiObj:Say("我创建定时器1啦！",0)
		aiObj:CreateTimer(2, 1, 1, false, 0)	--创建一个定时器
			---aiObj:Say("我创建定时器2啦！",0)
	elseif tid == 938 then	--镇压者天使
		if aiObj:GetInstanceDifficulty()>2 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
		aiObj:CreateTimer(5, 5, 0, true, 0)	--创建一个定时器用于释放锁链及自消失
	end
end
function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消

end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用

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
	if timerid==1 then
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
			aiObj:CreateTimer(3, 3, 1, false, 0)	--创建一个定时器
		end
--		if aiObj:GetSceneData(4) == 3 then   --修改某场景数据
--			aiObj:CreateMob(940, 106, -19.1, -0.11, 193.4,0) --召唤怪物包，在场地中心召唤法阵石柱1减攻击
--			aiObj:CreateMob(940, 106, -68.4, -0.61, 199.3,0) --召唤怪物包，在场地中心召唤法阵石柱2减防御
--			aiObj:CreateMob(940, 106, -65.7, -0.8, 183.5, 0) --召唤怪物包，在场地中心召唤法阵石柱3直接伤害
--			aiObj:CreateMob(382, 106, -68.07, -0.81, 194.76, 0) --召唤怪物包
--			aiObj:Say("召唤boss啦",0)
--			aiObj:SetSceneData(4,10)--
--		end
		if aiObj:GetSceneData(5) == 1 then   --修改某场景数据
			local target = aiObj:GetSelfID()--取得自己的ID释放自杀
			---aiObj:Say("我选中了自己！",0)
			local skill =189
			local skill_level =1
			aiObj:CastSkill(target, skill, skill_level)
			---aiObj:Say("我释放技能189",0)
		end
	end
	if timerid==2 then
		aiObj:SetSceneData(1,0)
		---aiObj:Say("我把场景参数1设为0啦！",0)
		aiObj:SetSceneData(2,0)
		---aiObj:Say("我把场景参数2设为0啦！",0)
		aiObj:SetSceneData(3,0)
		---aiObj:Say("我把场景参数3设为0啦！",0)
		aiObj:SetSceneData(4,0)
		---aiObj:Say("我把场景参数1设为0啦！",0)
	end
	if timerid ==3 then
		aiObj:RemoveTimer(1)		--删除一个定时器
		aiObj:CreateMob(940, 106, -73.17, 1, 206.6, 0) --召唤怪物包
		aiObj:CreateMob(940, 106, -85.727, 1, 184.85, 0) --召唤怪物包
		aiObj:CreateMob(940, 106, -60.613, 1, 184.85, 0) --召唤怪物包
		aiObj:CreateTimer(4, 5, 1, false, 0)	--创建一个定时器
	end
	if timerid == 4 then
		aiObj:RemoveTimer(3)		--删除一个定时器
		aiObj:Say("$dialog1621",1,0) -- 绿圈指示喊话
		aiObj:CreateMob(382, 106, -73.17, 1, 192.1, 0) --召唤怪物包
		aiObj:ActiveSpawner(355,true)	--激活指示绿圈
		aiObj:CameraLockPos(1,-73,-0.39,192,10) -- 摄像机吸附
		---aiObj:Say("召唤boss啦",0)
	end
	if timerid ==5 then
		local target = aiObj:GetSelfID()--取得自己的ID
		local skill = 233
		local skill_level =skilllevel
		aiObj:CastSkill(target, skill, skill_level)
		---aiObj:Say("我释放技能233",0)
		if  aiObj:GetSceneData(5) ==1 then --修改某场景数据
			aiObj:SelfDisappear()			--自消失
		end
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
end

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
