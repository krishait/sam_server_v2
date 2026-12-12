--[[
	创建人：赵熙昀
	用途：放浪王的欢乐宫活动策略
]]--

--require('mobdebug').start("192.168.1.4")

local gametype =0
local playerID ={
[1] =0,
[2]= 0,
[3]= 0,
[4]= 0,
[5]= 0,
} --玩家ID
local playerCount =0 --玩家总数
local game1_playerQuality = 0 --玩家总重量
local gameCount = 0
local poslist ={
	[1] = {x= 7.3,y=88.4,z=2.85},
	[2] = {x= -8.15,y=88.4,z=2.6},
	[3] = {x= -153.64,y=4.6,z=115.5},
	[4] = {x= 7.6,y=88.4,z=-5.2},
	[5] = {x= 7.7,y=88.4,z=10.6},
	[6] = {x= -8,y=88.4,z=10.75},
	[7] = {x= -8.34,y=88.4,z=-5},
}
local game1taskID= {1347,1348,1349,1350,1359,1360}
local game2taskID= {
[1]="$dialog1716",
[2]="$dialog1723",
[3]="$dialog1724",
[4]="$dialog1725",
}
local game1monsterID = {6801,6809,6810,6811,6812,6813,6814,6815,6816}
local playerTarget =0
local rightNum = 0
local game2monsterID = {
[1]= 6877,
[2]= 6878,
[3]= 6879,
[4]= 6880,
}
local monsterIndex = 0
--抢金币变量
local JinBi_count =0 --已刷金币数量
local JinBi_max = 0 --最多刷多少个金币


function Main(aiObj)
---主函数，在非战斗状态会被持续执行
	--print("脚本怪创建")
		aiObj:SetSceneData(1,0) -- 将场景参数1设置为0--用来判断关卡计分
		aiObj:SetSceneData(2,0) -- 将场景参数1设置为0
		aiObj:CreateTimer(5,8,1, false, 0)	--- 创建5号定时器（开场）
		if gametype ==0 then
			local playerlevel = aiObj:GetLevelTop(100)
			local rdm = math.random(1,100)
			--aiObj:Say("服务器平均等级："..playerlevel.."游戏随机参数为："..rdm,2,true)
			if rdm < 15 then
				gametype =1
			elseif rdm >=15 and rdm <40 then
				gametype =2
			elseif rdm <=70  then
				gametype =3
			else
				gametype =4
			end
		end
		math.randomseed(os.time())
end
function Battle(aiObj)

end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
--当计时器到时后如何操作。
	--称重量逻辑定时器
        if timerid == 1 then --心跳
        end

		if timerid == 5 then
			--根据随机游戏内容
			if gametype ==1 then	--开启称重量说明
				aiObj:Say("随机游戏内容为称重量：",0,true)
				aiObj:Say("$dialog1629",0,0)
				--刷出蓝圈和红圈
				aiObj:Say("刷出蓝圈和红圈",0,true)
				aiObj:ActiveSpawner(361,true)
				--创建每回合结算定时器
				aiObj:Say("40秒之后开始正式游戏",0,true)
				aiObj:CreateTimer(7,40,1, false, 0)	--- 创建游戏初始化定时器
				aiObj:CreateTimer(9,10,1, false, 0)	--- 创建演示开始定时器
				aiObj:CreateTimer(10,25,1, false, 0)	--- 创建演示开始定时器
				aiObj:CreateTimer(11,35,1, false, 0)	--- 创建演示结束
				gameCount =5
			elseif gametype == 2 then--开启数个数说明
				aiObj:Say("$dialog1711",0,0)
				aiObj:CreateTimer(13,35,1, false, 0)	--- 创建游戏初始化定时器
				aiObj:ActiveSpawner(362,true)
				gameCount = 5
			elseif gametype == 3 then--开启抢金币
				aiObj:Say("$dialog2495",1,0)
				JinBi_max = 225
				aiObj:Say("金币总数为"..JinBi_max,1,0)
				aiObj:CreateTimer(15,15,1,false ,0)
			elseif gametype == 4 then--开启跟我来
				aiObj:Say("$dialog2521",1,0)
				aiObj:CreateTimer(19,15,1,false ,0)
				aiObj:CreateTimer(18,575,1,false ,0)
			end
			--aiObj:CreateTimer(6,15,0, true, 0)	--- 创建5号定时器（用于延迟初始化）
		end
--称重量游戏逻辑**************************************************************************************************************************
        if timerid == 7 then--进入下一轮称重量
			--初始化两边重量
			local ACount = 0
			local BCount = 0
			if playerCount>= 5 then
				 ACount =5-math.random(1,5)
				 BCount =5-math.random(-4,1)
			elseif playerCount==4 then
				 ACount =5-math.random(1,3)
				 BCount =5-math.random(-3,1)
			elseif playerCount==3 then
				 ACount =5-math.random(1,2)
				 BCount =5-math.random(-2,-1)
			elseif playerCount <3 then
				 ACount =5-math.random(1,2)
				 BCount =5-math.random(-1,0)
			end
			aiObj:SetSceneData(1513,ACount)
			aiObj:SetSceneData(1514,BCount)
			aiObj:Say("蓝色光圈数值为"..aiObj:GetSceneData(1513),0,true)
			aiObj:Say("红色光圈数值为"..aiObj:GetSceneData(1514),0,true)
			aiObj:CreateMob(game1monsterID[ACount], 151, poslist[1].x, poslist[1].Y, poslist[1].z,1.5)
			aiObj:CreateMob(game1monsterID[BCount], 151, poslist[2].x, poslist[2].Y, poslist[2].z,1.5)
			--创建结算倒计时
			aiObj:CreateTimer(8,30,1, false, 0)
			aiObj:Say("$dialog1630",1,0)
        end
        if timerid == 8 then
			aiObj:Say("现在蓝色积分"..aiObj:GetSceneData(1513),0,true)
			--aiObj:Say("$dialog1629",1,0)--说结算台词
			--根据玩家位置加分
			--aiObj:Say("玩家总数为"..#playerID,0,true)
			for i = 1, 5  do
				if playerID[i] ~= ffffffffffffffff then
					local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
					if A == true then
						local distanceA = ((poslist[1].x-X1)^2 + (poslist[1].z-Z1)^2)^0.5
						local distanceB = ((poslist[2].x-X1)^2 + (poslist[2].z-Z1)^2)^0.5
						--aiObj:Say("玩家"..playerID[i].."离蓝圈"..distanceA.."米，离红圈"..distanceB,0,true)
						local playerIndex =math.floor(i*0.5+0.5)
						--玩家在A圈内
						if distanceA<3 then
							aiObj:ModifySceneData(1513,playerIndex)--增加计分场景参数
							aiObj:Say("玩家"..playerID[i].."在蓝圈内，增加积分"..playerIndex.."变为："..aiObj:GetSceneData(1513),0,true)
						end
						--玩家在B圈内
						if distanceB<3 then
							aiObj:ModifySceneData(1514,playerIndex)--增加计分场景参数
							aiObj:Say("玩家"..playerID[i].."在红圈内，增加积分"..playerIndex.."变为："..aiObj:GetSceneData(1514),0,true)
						end
					end
				end
			end
			aiObj:CreateTimer(12,1,1, false, 0)
			aiObj:Say("计分结束：蓝色光圈数值为【"..aiObj:GetSceneData(1513).."】红色光圈数值为【"..aiObj:GetSceneData(1514),0,true)
	end
		if timerid ==12 then
			--判断两边重量是否相等
			if aiObj:GetSceneData(1513)==aiObj:GetSceneData(1514) then
				--说两边平衡台词
				aiObj:Say("$dialog1641",1,0)
			--	aiObj:Say("蓝色光圈数值为"..aiObj:GetSceneData(1513).."红色光圈数值为"..aiObj:GetSceneData(1514),0,true)
				aiObj:ModifySceneData(1,1)--增加计分场景参数
				aiObj:CreateMine(6982)
				for i = 1,5  do
					local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
					if A == true then
						aiObj:DeliverTask(playerID[i], 1390)
					end
				end
			else
				--说两边不平衡的台词
				aiObj:Say("$dialog1642",1,0)
			--	aiObj:Say("蓝色光圈数值为"..aiObj:GetSceneData(1513).."红色光圈数值为"..aiObj:GetSceneData(1514),0,true)
				aiObj:ModifySceneData(2,1)--增加计分场景参数
				for i = 1,5  do
					local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
					if A == true then
						aiObj:Say("给玩家"..playerID[i].."惩罚",0,true)
						aiObj:CastSkill(playerID[i], 888, i)
					end
				end
			end
		--判断副本是否应该结束
			if aiObj:GetSceneData(1) >= gameCount then
				--aiObj:RemoveTimer(1)d
						aiObj:Say("$dialog1710",1,0)--说结束语
						for i = 1,5  do
							local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
							if A == true then
								if aiObj:GetSceneData(2) <2 then
									aiObj:DeliverTask(playerID[i], 385)
									aiObj:DeliverTask(playerID[i], 384)
									aiObj:DeliverTask(playerID[i], 383)
								elseif aiObj:GetSceneData(2)<4 then
									aiObj:DeliverTask(playerID[i], 384)
									aiObj:DeliverTask(playerID[i], 383)
								else
									aiObj:DeliverTask(playerID[i], 383)
								end
							end
						end
						aiObj:CreateMob(6823, 151, poslist[1].x, poslist[1].Y, poslist[1].z,3)
			else
				aiObj:CreateTimer(7,15,1, false, 0)	--- 创建5号定时器（开场）--创建定时器在X秒后进入下一轮
			end
		end
		if timerid ==9 then
			aiObj:ActiveSpawner(365,true)
		end
		if timerid == 10 then
			aiObj:ActiveSpawner(366,true)
		end
		if timerid == 11 then
			aiObj:ActiveSpawner(365,false)
			aiObj:ActiveSpawner(366,false)
			--将所有玩家变身，并记录各个玩家的重量
			for i = 1,5  do
				local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
				if A == true then
					aiObj:Say("将玩家"..playerID[i].."变身",0,true)
					aiObj:CastSkill(playerID[i], 868, i)
				end
			end
		end
--数动物游戏逻辑*************************************************************************************************************************
	if timerid == 13 then
		aiObj:Say("开始一轮答题",0,true)
		--随机答题玩家
		local whilecount = 0
		while(playerTarget == 0)
		do
			local x = math.random(1,5)
			local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[x])
			if A == true then
					aiObj:Say("将玩家"..playerID[x].."选为答题者",0,true)
					playerTarget = playerID[x]
					aiObj:CastSkill(playerTarget, 874, 1)
			end
			whilecount = whilecount +1
			if whilecount > 20 then
				break
			end
		end
		--随机正确的动物
		monsterIndex =  math.random(1,4)
		aiObj:Say("动物类型为"..monsterIndex,0,true)
		--说游戏开始对白
		aiObj:Say(game2taskID[monsterIndex],1,0)
		--随机正确的数量
		rightNum = math.random(4,7)
		aiObj:Say("正确数量为"..rightNum,0,true)
		--生成动物
		for i = 0, rightNum do
			aiObj:CreateMob(game2monsterID[monsterIndex], 151, poslist[1].x, poslist[1].Y, poslist[1].z,20)
		end
		local m2 =5-monsterIndex
		for i = 0, math.random(4,7) do
			aiObj:CreateMob(game2monsterID[m2], 151, poslist[1].x, poslist[1].Y, poslist[1].z,20)
		end
		local m3 = 7-m2
		if m3 >4 then
			m3 = m3-4
		end
		for i = 0, math.random(4,7) do
			aiObj:CreateMob(game2monsterID[m3], 151, poslist[1].x, poslist[1].Y, poslist[1].z,20)
		end
		--创建结算定时器
		aiObj:CreateTimer(14,32,1, false, 0)
	end
	if timerid == 14 then

		aiObj:Say("开始结算",0,true)
	--	if playerTarget ~= ffffffffffffffff then
		local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerTarget)
		if A == true then
			local distance = ((poslist[rightNum].x-X1)^2 + (poslist[rightNum].z-Z1)^2)^0.5
			if distance<5 then
				aiObj:Say("玩家"..playerTarget.."在圈内",0,true)
				aiObj:ModifySceneData(1,1)--增加计分场景参数
				aiObj:CreateMine(6982)
				for i = 1,5  do
					local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
					if A == true then
							aiObj:DeliverTask(playerID[i], 1390)
					end
				end
				--说正确台词
				aiObj:Say("$dialog1717",1,0)
			else
				aiObj:Say("$dialog1718",1,0)
				aiObj:ModifySceneData(2,1)--增加计分场景`loacl参数
				for i = 1,5  do
					local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
					if A == true then
						aiObj:Say("给玩家"..playerID[i].."惩罚",0,true)
						aiObj:CastSkill(playerID[i], 888, i)
					end
				end
			end
		end
				--判断副本是否应该结束
			if aiObj:GetSceneData(1) >= gameCount then
				--aiObj:RemoveTimer(1)d
				aiObj:Say("$dialog1710",1,0)--说结束语
				for i = 1,5  do
					local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(playerID[i])
					if A == true then
						if aiObj:GetSceneData(2) <2 then
							aiObj:DeliverTask(playerID[i], 385)
							aiObj:DeliverTask(playerID[i], 384)
							aiObj:DeliverTask(playerID[i], 383)
						elseif aiObj:GetSceneData(2)<4 then
							aiObj:DeliverTask(playerID[i], 384)
							aiObj:DeliverTask(playerID[i], 383)
						else
							aiObj:DeliverTask(playerID[i], 383)
						end
					end
				end
				aiObj:CreateMob(6823, 151, poslist[1].x, poslist[1].Y, poslist[1].z,3)
			else
				aiObj:CreateTimer(13,15,1, false, 0)	--创建定时器在X秒后进入下一轮
				if playerTarget ~= ffffffffffffffff then
					aiObj:CastSkill(playerTarget,875, 1)
				end
				playerTarget = 0
			end
	end
--抢金币游戏逻辑
	if timerid ==15 then
		aiObj:Say("开始刷金币定时器",1,0)
		aiObj:CreateTimer(16,2,0,false,0)
		aiObj:CreateTimer(17,15,0,false,0)
		aiObj:CreateMob(8369, 151, poslist[1].x, poslist[1].Y, poslist[1].z,15)--创建守护者
	end
	if timerid == 16 then
		if JinBi_count< JinBi_max then
			JinBi_count =JinBi_count +1
			aiObj:Say("已刷金币"..JinBi_count,1,0)
			aiObj:ModifySceneData(1,1)
			aiObj:CreateMine(8305)
		else
			aiObj:RemoveTimer(16)
			aiObj:Say("$dialog1710",1,0)--说结束语
			aiObj:CreateMob(6823, 151, poslist[1].x, poslist[1].Y, poslist[1].z,3)--创建结束副本怪物
		end
	end
	if timerid == 17 then
		aiObj:CreateMob(8369, 151, poslist[1].x, poslist[1].Y, poslist[1].z,15)--创建守护者
	end

	if timerid == 18 then
		aiObj:Say("$dialog1710",1,0)--说结束语
		aiObj:CreateMob(6823, 151, poslist[1].x, poslist[1].Y, poslist[1].z,3)--创建结束副本怪物
	end
	if timerid == 19 then
		aiObj:ActiveSpawner(567,true)
	end
--跟我来逻辑
end

function OnDeath(aiObj,idAttacker)
---aiObj:Say("我死啦！",0)
---当AI对象死亡时会被调用
end

function OnReborn(aiObj)
---当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作
end

function OnStartCombat(aiObj)
---当战斗开始时调用，此调用早于Battle开始执行
end

local function featureAI(aiObj)
---BOSS战特征策略
end

function OnEndCombat(aiObj)
---战斗结束时调用
---aiObj:Say("战斗结束，你们这些残渣！",0)
end

function OnPathEnd(aiObj,pathid)
---当走完一条路线时调用
end

function OnKillTarget(aiObj,idWho)
---当杀死一个对象时调用
end

function OnGreeting(aiObj,who,faction)
---当服务NPC呗玩家对话时调用
end

function OnScriptEvent(aiObj, who, param1, pararm2)
--[[当其他NPC给此对象发送策略时调用
玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为。
who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。
]]--


end

function OnSkillAttacked(aiObj, who, master, skill_id)
--[[当其它对象用某技能id攻击aiObj时调用
who-攻击者，master－若被宠物攻击，其主人id
]]--
end

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end

--*****************************************************************************************
---------副本专用事件函数，
function InstOnPlayerAccess(aiObj, who, action)
--[[当玩家进入或退出副本时调用
who是玩家id, action为玩家行为,1表示进入,0表示离开, num为还在副本中的玩家人数,该函数只作用于玩家,对宠物不起作用
]]--
	if gametype ==0 then
		local playerlevel = aiObj:GetLevelTop(100)
		local rdm = math.random(1,10)
		--aiObj:Say("服务器平均等级："..playerlevel.."游戏随机参数为："..rdm,2,true)
		if rdm == 1 and playerlevel > 45 then
			gametype =1
		elseif rdm >1 and rdm <=3 and playerlevel >40 then
			gametype =2
		elseif rdm <= 6 then
			gametype =3
		else
			gametype =4
		end
	end
	if action ==1 then
		--table.insert(playerID,who)
		aiObj:Say("玩家进入副本",0,true)
		local x = 0
		for i = 1, 5  do
			if x == 0 and playerID[i]~=who then
				if playerID[i] == 0 then
				aiObj:Say("给玩"..who.."发任务",0,true)
				if gametype<3 then
					aiObj:DeliverTask(who, 1351)
				elseif gametype==3  then
					aiObj:DeliverTask(who, 1838)
					aiObj:DeliverTask(who, 1840)
				elseif gametype ==4 then
					aiObj:DeliverTask(who, 1844)
				end
				aiObj:Say("将玩家"..who.."加入到列表中第"..i.."位",0,true)
				playerID[i]= who
				x=1
				end
			end
		end
		playerCount = playerCount +1
		aiObj:Say("玩家总数为："..playerCount,0,true)
	end
	if action == 0 then
		playerCount =playerCount -1
		aiObj:Say("玩家总数为："..playerCount,0,true)
	end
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
