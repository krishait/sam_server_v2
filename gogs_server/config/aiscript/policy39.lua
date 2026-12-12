--[[
	创建人：田明东
	用途：活动-炼狱岛2层-怪物
]]--
local monster_state = 0
local off = 0
local off2 = 0 --刷怪检查开关
local off3 = 0 --随机刷大矿开关
local off4 = 0 --卡西迪奥刷新开关
local monster_level = 0
local off_fight = 0

function Main(aiObj)--主函数，在非战斗状态会被持续执行
	local tid = aiObj:GetSelfTID()
	--aiObj:Say("TID="..tid,0,true)
	--检查自己是否是主控怪
	if tid == 4896 then--炼狱岛血兽
		monster_state = 2
	elseif tid == 4898 then --炼狱岛BUFF怪
		monster_state = 3
		aiObj:CreateTimer(1, 15, 0, false, 0)	--创建一个定时器
		--aiObj:Say("狂暴吧！冒险者",1,true)--说一句话
	elseif tid == 5413 then 	--炼狱岛主控怪
		aiObj:CreateTimer(4, 10, 0, true, 0)	--创建一个定时器
	elseif tid == 5424 then --炼狱岛自爆青蛙
		aiObj:CastSkill(aiObj:GetSelfID(), 762, 1)--释放毒爆蛙自爆技能
	else
		aiObj:CreateTimer(3, 2, 0, true, 0)	--创建一个定时器
	end
end
function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消

aiObj:CreateTimer(10, 2, 0, true, 0)
	if monster_state == 2 then
		aiObj:CreateTimer(2, 2, 0, true, 0)	--创建一个定时器
		--aiObj:Say("呱呱呱！！",1,true)--说一句话
	end
end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用

end
function OnReborn(aiObj)--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作

end
function OnStartCombat(aiObj)--当战斗开始时调用，此调用早于Battle开始执行
	--if aiObj:TargetFirst() ~= ffffffffffffffff then
--		local target =  aiObj:TargetFirst()--取得目标id释放技能召唤子物体
--		local skill = 637
--		local skill_level =1
--			aiObj:CastSkill(target, skill, skill_level)
--		end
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
	if timerid ==1 then
		--aiObj:Say("狂暴吧！冒险者",1,true)--说一句话
		aiObj:CastSkill(aiObj:GetSelfID(), 674, 1)
	end
	if timerid ==2 then
		if aiObj:TargetFirst() ~= ffffffffffffffff then
			local ram = math.random(1,5)
			if ram == 5 then
				aiObj:CastSkill(aiObj:GetSelfID(), 762, 1)--释放毒爆蛙自爆技能
			else
				local target = aiObj:TargetFirst()			--返回仇恨列表第一个
				aiObj:Flee(target)				--开始远离目标
			--	aiObj:Say("噜啦啦~！",1,true)--说一句话
			end
		end
	end
	if timerid ==3 then
		if aiObj:GetSceneData(2) == 1 then
			aiObj:SelfDisappear()			   --自消失
		end
	end
	if timerid == 4 then
		--aiObj:Say("判断时间",0,true)
		local tw = tonumber(os.date("%w"))--获取星期
		local th = tonumber(os.date("%H")) -- 取得服务器时间小时
		local tm = tonumber(os.date("%M")) -- 取得服务器时间分钟
		--凌晨6点刷新怪物等级
		---if tm ==1 and  off3 == 0 then --每个整点随机刷一波大矿
			---local rdm = math.random(1,100)
			---if rdm >60 then
				---aiObj:ActiveSpawner(359,false)
				---local level = aiObj:GetLevelTop(50)
				---if level >40 then
					---aiObj:Say(aiObj:GetString(27,1),2)
				---end
			---end
			---off3 =1
		---end
		---if tm >1 and  off3 == 1 then --重置开关
			---off3 =0
		---end
		--公会战开关逻辑********************************************************************************************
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
