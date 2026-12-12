--[[
	创建人：西瓜
	用途：活动-炼狱岛-怪物
]]--
local monster_state = 0
local off = 0
local off2 = 0 --刷怪检查开关
local off3 = 0 --随机刷大矿开关
local off4 = 0 --卡西迪奥刷新开关
local monster_level = 0
local off_fight = 0

function Main(aiObj)--主函数，在非战斗状态会被持续执行
	aiObj:SetGlobalData(1004,0)-- 将检测boss艾格拉状态用全局参数归0
	aiObj:SetGlobalData(1009,0)-- 将检测boss卡西迪奥状态用全局参数归0
	local tid = aiObj:GetSelfTID()
	--aiObj:Say("TID="..tid,0,true)
	--检查自己是否是主控怪
	if tid == 4896 then--炼狱岛血兽
		monster_state = 2
	elseif tid == 4898 then --炼狱岛BUFF怪
		monster_state = 3
		aiObj:CreateTimer(1, 15, 0, false, 0)	--创建一个定时器
		--aiObj:Say("狂暴吧！冒险者",1,true)--说一句话
	elseif tid == 5413 then 	--炼狱岛艾格拉刷新主控怪。
		aiObj:CreateTimer(11, 10, 0, false, 0)	--创建一个定时器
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
	if timerid == 11 then
		--aiObj:Say("判断时间",0,true)
		if monster_level ==0 then
		--根据全服等级刷炼狱岛怪
			local level = aiObj:GetLevelTop(100)
			--aiObj:Say("全服平均等级"..level,1,true)--说一句话
			if level <55 then
				---aiObj:ActiveSpawner(319,true)--刷40级怪
				monster_level =55
			elseif level <65 then
				---aiObj:ActiveSpawner(320,true)--刷50级怪
				monster_level =65
			elseif level <75 then
				---aiObj:ActiveSpawner(321,true)--刷60级怪
				monster_level =75
			elseif level <85 then
				---aiObj:ActiveSpawner(322,true)--刷70级怪
				monster_level =85
			else
				---aiObj:ActiveSpawner(323,true)--刷80级怪
				monster_level =95
			end
		end
		local tw = tonumber(os.date("%w"))--获取星期
		local th = tonumber(os.date("%H")) -- 取得服务器时间小时
		local tm = tonumber(os.date("%M")) -- 取得服务器时间分钟
		if  th ==22 and tm >= 10 and tm < 25	 and off == 0  then		--当时间为每日12:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(100)
			if level >=30 and level <40  then -- 如果玩家等级大于等于30且小于40则开启控制器 19
				aiObj:ActiveSpawner(19,true) -- 开启20-40级boss控制器 19 50级艾格拉
				aiObj:DoLog("bosscreat1")
				off =1
			elseif level >=40 and level <50  then -- 如果玩家等级大于等于40且小于50则开启控制器 19
				aiObj:ActiveSpawner(19,true) -- 开启20-50级boss控制器 19 50级艾格拉
				aiObj:DoLog("bosscreat2")
				off =1
			elseif level >=50 and level <60  then -- 如果玩家等级大于等于50且小于60则开启控制器20
				aiObj:ActiveSpawner(20,true) -- 开启20-60级boss控制器 20 60级艾格拉
				aiObj:DoLog("bosscreat3")
				off =1
			elseif level >=60 and level <70  then -- 如果玩家等级大于等于70且小于80则开启控制器21
				aiObj:ActiveSpawner(21,true) -- 开启20-70级boss控制器 21 70级艾格拉
				aiObj:DoLog("bosscreat4")
				off =1
			elseif level >=70 and level <80  then -- 如果玩家等级大于等于70且小于80则开启控制器22
				aiObj:ActiveSpawner(22,true) -- 开启20-80级boss控制器 22 80级艾格拉
				aiObj:DoLog("bosscreat5")
				off =1
			elseif level >=80 and level <200  then -- 如果玩家等级大于等于80且小于100则开启控制器 23
				aiObj:ActiveSpawner(23,true) -- 开启20-80级boss控制器 23 90级艾格拉
				aiObj:DoLog("bosscreat6")
				off =1
			end
		end
		if tw == 0 and aiObj:GetGlobalData(1004) == 1  and off4 == 0  then		--当时间为每日22:10分时检测全服玩家前十的平均等级
			local level = aiObj:GetLevelTop(100)
			if level >=30 and level <40  then -- 如果玩家等级大于等于30且小于40则开启控制器 24
				aiObj:ActiveSpawner(24,true) -- 开启20-40级boss控制器 24 50级卡西迪奥
				aiObj:DoLog("bosscreat7")
				off4 =1
			elseif level >=40 and level <50  then -- 如果玩家等级大于等于40且小于50则开启控制器 24
				aiObj:ActiveSpawner(24,true) -- 开启20-50级boss控制器 24 50级卡西迪奥
				aiObj:DoLog("bosscreat8")
				off4 =1
			elseif level >=50 and level <60  then -- 如果玩家等级大于等于50且小于60则开启控制器25
				aiObj:ActiveSpawner(25,true) -- 开启20-60级boss控制器 25 60级卡西迪奥
				aiObj:DoLog("bosscreat9")
				off4 =1
			elseif level >=60 and level <70  then -- 如果玩家等级大于等于70且小于80则开启控制器26
				aiObj:ActiveSpawner(26,true) -- 开启20-70级boss控制器 26 70级卡西迪奥
				aiObj:DoLog("bosscreat10")
				off4 =1
			elseif level >=70 and level <80  then -- 如果玩家等级大于等于70且小于80则开启控制器27
				aiObj:ActiveSpawner(27,true) -- 开启20-80级boss控制器 27 80级卡西迪奥
				aiObj:DoLog("bosscreat11")
				off4 =1
			elseif level >=80 and level <200  then -- 如果玩家等级大于等于80且小于100则开启控制器 28
				aiObj:ActiveSpawner(28,true) -- 开启20-80级boss控制器 28 90级卡西迪奥
				aiObj:DoLog("bosscreat12")
				off4 =1
			end
		end
		if  tm >= 25 and off == 1 then
			off = 0
		end
		if tw >=1 and tm >=58  and tm <=60   then --在58分后的四分钟检测全局参数1001并归0，用于保证boss的追踪任务可以正常接取
			off4 = 0
			if aiObj:GetGlobalData(1004) == 1 then
				aiObj:SetGlobalData(1004,0) -- 将检测boss艾格拉状态用全局参数归0
			end
			if aiObj:GetGlobalData(1009) == 1 then
				aiObj:SetGlobalData(1009,0) -- 将检测boss卡西迪奥状态用全局参数归0a
			end
		end
		--凌晨6点刷新怪物等级
		if th ==6 and tm ==1 and off2 ==0 then
			local level = aiObj:GetLevelTop(100)
			if level>monster_level then --如果服务器平均等级大于当前怪物等级
				if level <55 then
					---aiObj:ActiveSpawner(319,true)--刷40级怪
					---aiObj:ActiveSpawner(320,false)
					---aiObj:ActiveSpawner(321,false)
					---aiObj:ActiveSpawner(322,false)
					---aiObj:ActiveSpawner(323,false)
					monster_level =55
				elseif level <65 then
					---aiObj:ActiveSpawner(320,true)--刷50级怪
					---aiObj:ActiveSpawner(319,false)
					---aiObj:ActiveSpawner(321,false)
					---aiObj:ActiveSpawner(322,false)
					---aiObj:ActiveSpawner(323,false)
					monster_level =65
				elseif level <75 then
					---aiObj:ActiveSpawner(321,true)--刷60级怪
					---aiObj:ActiveSpawner(320,false)
					---aiObj:ActiveSpawner(319,false)
					---aiObj:ActiveSpawner(322,false)
					---aiObj:ActiveSpawner(323,false)
					---monster_level =75
				elseif level <85 then
					---aiObj:ActiveSpawner(322,true)--刷70级怪
					---aiObj:ActiveSpawner(320,false)
					---aiObj:ActiveSpawner(321,false)
					---aiObj:ActiveSpawner(319,false)
					---aiObj:ActiveSpawner(323,false)
					monster_level =85
				else
					---aiObj:ActiveSpawner(323,true)--刷80级怪
					---aiObj:ActiveSpawner(320,false)
					---aiObj:ActiveSpawner(321,false)
					---aiObj:ActiveSpawner(322,false)
					---aiObj:ActiveSpawner(319,false)
					monster_level =95
				end
			end
			off2 =1
		end
		if th > 6 and off2 ==1 then
			off2 = 0
		end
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
		if aiObj:IsPurgatoryWarDay() == true then
			--	aiObj:Say("今天是炼狱岛公会开启日",0,true)
			--开启
			if th == 20 and tm >=5 and tm <45 and off_fight ==0  then
			--	aiObj:Say("开启公会战旗帜",0,true)
				off_fight =1
				aiObj:ActiveSpawner(401,true)--激活公会战区域
			end
			--关闭
			if off_fight ==1 and tm>=45 then ---公会战时间结束
				off_fight =0
				aiObj:ActiveSpawner(401,false)--激活公会战区域
			end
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
