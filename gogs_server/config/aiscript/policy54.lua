--[[
	创建人：zxy
	用途：新手副本主控
]]--

local monster_list ={
	[1]= 35 ,--天使召唤包
	[2] = 27,--恶魔召唤包
}
local state = 0 --副本阶段
local monsterMax = 1
local ctlList ={quyu = 127,boss =150,cam= 128,boss2= 198,boss3= 224}

function Main (aiObj) --战斗外
--	aiObj:Say("开始新手",1,0)
	aiObj:SetSceneData(1,0) -- 将场景参数1设置为0
	aiObj:SetSceneData(2,0) -- 艾格拉是否死亡
	aiObj:CreateTimer(2, 1, 1, false, 0)	--- 创建开始说话定时器
	aiObj:CreateTimer(10, 5, 1, false, 0)	--- 创建开始说话定时器
	aiObj:CreateTimer(3, 15, 1, false, 0)	--- 创建阶段转换定时器
end


function Battle(aiObj) --战斗主函数


end

function OnScriptTimer(aiObj, timerid, remain_count, arg)

	if timerid == 2 then
		--初始阶段
	--	aiObj:Say("定时器2到时",1,0)
		aiObj:Say("$dialog122",1,0)
		aiObj:CreateTimer(1, 1, 0, false, 0)	--- 创建心跳
	 end
	if timerid == 10 then
				aiObj:ActiveSpawner(151,true)
	 end
---当计时器到时后如何操作。
	if timerid == 1 then --初始和第一阶段刷怪
		--aiObj:Say("定时器1到时",1,0)
		if aiObj:GetSceneData(1) < monsterMax then
			--aiObj:Say("刷怪",1,0)
			if state <1 then
			--	aiObj:Say("刷天使",1,0)
				aiObj:CreateMob(monster_list[1], 116, 0, 0, 0, 10)
				aiObj:ModifySceneData(1,1)
			elseif state <2	then
				--aiObj:Say("刷恶魔",1,0)
				aiObj:CreateMob(monster_list[2], 116, 0, 0, 0, 10)
				aiObj:ModifySceneData(1,1)
			elseif state <3 then
				local x =math.random(1,2)
				--aiObj:Say("随机刷",1,0)
				aiObj:CreateMob(monster_list[x], 116, 0, 0, 0, 10)
				aiObj:ModifySceneData(1,1)
			end
		end
	end
	 if timerid == 3 then
		state =1
		monsterMax = 2
		--aiObj:Say("定时器3到时",1,0)
		aiObj:CreateTimer(7, 10, 1, false, 0)	--- 创建阶段转换定时器（22秒）
		--说第一阶段对白
		aiObj:Say("$dialog116",1,0)
	 end
	 if timerid == 7 then
		state =2
		monsterMax = 3
		--aiObj:Say("定时器7到时",1,0)
		aiObj:CreateTimer(4,1, 1, false, 0)	--- 创建阶段转换定时器（15秒）
		--说第一阶段对白
		--aiObj:Say("$dialog120",1,0)
	 end
	 if timerid ==4 then --进入第二阶段,停止刷新怪
		state = 3
		--aiObj:Say("定时器4到时",1,0)
		aiObj:RemoveTimer(1) --关闭第一阶段定时器
		--创建监测最后一波怪
		aiObj:CreateTimer(5, 1, 0, false, 0)
	 end

	 if timerid == 5 then
		if aiObj:GetSceneData(1) <= 0 then
			aiObj:CreateTimer(6, 6, 1, false, 0)--延迟几秒后开启BOSS刷新和
			aiObj:ActiveSpawner(ctlList.quyu,true)
			aiObj:Say("$dialog117",1,0)
			aiObj:CreateTimer(8, 6,  1, false, 0)--艾格拉出现计时
			aiObj:RemoveTimer(5) --关闭第一阶段定时器
		end
	 end

	 if timerid ==6 then ----boss摄像机播放
		--开启BOSS刷新控制器
		aiObj:ActiveSpawner(ctlList.cam,true)
		--说BOSS阶段对白
		--aiObj:Say("$dialog125",1,0)
       -- aiObj:CreateTimer(8, 1, 1, false, 0)--艾格拉出现计时
	 end

	 if timerid ==8 then  ----艾格拉刷新
	 --aiObj:Say("艾格拉出场",1,0)
		aiObj:ActiveSpawner(ctlList.boss,true)
		aiObj:CreateTimer(9, 7, 1, false, 0)--卡西迪奥a出现计时
		aiObj:CameraLockPos(1,17.26,3.55,-26.12,15)
	 end

	 if timerid ==9 then  ---卡西迪奥a表现出现
	-- aiObj:Say("卡西迪奥出场a",1,0)
		aiObj:Say("$dialog119",1,0)
		aiObj:ActiveSpawner(ctlList.boss2,true)
	aiObj:CreateTimer(11, 9, 1, false, 0)--卡西迪奥b出现计时
	 end
	if timerid ==11 then  ---卡西迪奥b战斗出现
	 --aiObj:Say("卡西迪奥b出场",1,0)
		aiObj:ActiveSpawner(ctlList.boss3,true)
	 end
end
function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用
	if aiObj:GetSceneData(1) > 0 then
		aiObj:ModifySceneData(1,-1)
	end
	local  a, b,c,d,e, f, g, h, i, tid, j, k, l, m, n, o= aiObj:QueryObject(aiObj)
	if tid == 37 then
		--说BOSS死亡对白

		aiObj:Say("$dialog133",1,0)
	end
end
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
