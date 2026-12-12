--[[
	创建人：田明东
	用途：主线副本_开启传送门_主控怪 tid = 1053
	魔法师-释放光线 tid = 1072
	黑栗鼠移动 tid = 1055
	小黑栗鼠移动 tid = 4899
	小恶魔移动 tid = 1056
	大恶魔移动 tid = 1059
	毒爆蛙移动 tid = 1058
	异鬼骑士移动 tid = 1060(已改为策略)
]]--



local targetId = 0

function Main(aiObj)
     local tid = aiObj:GetSelfTID()
	 if tid == 1053 then ---主控怪
---主函数，在非战斗状态会被持续执行
     ---aiObj:Say("我是主控怪！我在战斗外！",0)
		 aiObj:SetSceneData(1,0)
		 local off1,off2,off3,off4,off5,off6,off7 = 0,0,0,0,0,0,0---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
		 while 1 == 1 do   ---循环检测场景参数
			 if aiObj:GetSceneData(1) >= 10 and off1 == 0 then
				 ---aiObj:Say("激活1-1",0)
				 aiObj:ActiveSpawner(162,true) ---激活1-1波怪，4只魔化松栗鼠
				 off1 = 1
				 elseif aiObj:GetSceneData(1) >= 50 and aiObj:GetSceneData(1) < 60 and off2 == 0 then
					 ---aiObj:Say("激活1-2",0)
					 aiObj:ActiveSpawner(163,true) ---激活1-2波怪，4只魔化松栗鼠
					 aiObj:CreateTimer(1,4, 1, true, 0)	--- 创建1号定时器（用于激活1-3波怪）
					 off2 = 1
					 elseif aiObj:GetSceneData(1) >= 170 and aiObj:GetSceneData(1) < 180 and off3 == 0 then
						 ---aiObj:Say("激活1-5",0)
						 aiObj:ActiveSpawner(166,true) ---激活1-5波怪
						 off3 = 1
						 elseif aiObj:GetSceneData(1) >= 250 and aiObj:GetSceneData(1) < 260 and off4 == 0 then
							 ---aiObj:Say("关闭初始传送门",0)
							 aiObj:ActiveSpawner(161,false) ---关闭初始4个传送门
							 aiObj:CreateTimer(3,7, 1, true, 0)	--- 创建3号定时器（用于激活2-1波怪）
							 off4 = 1
							 elseif aiObj:GetSceneData(1) >= 380 and aiObj:GetSceneData(1) < 390 and off5 == 0 then
								 ---aiObj:Say("关闭第二波传送门",0)
								 aiObj:ActiveSpawner(167,false) ---关闭第二波的传送门
								 aiObj:CreateTimer(6,4, 1, true, 0)	--- 创建4号定时器（用于激活3-1波怪）
								 off5 = 1
								 elseif aiObj:GetSceneData(1) >= 390 and aiObj:GetSceneData(1) < 400 and off6 == 0 then
									 ---aiObj:Say("激活3-2",0)
									 aiObj:ActiveSpawner(171,true) ---激活3-2波怪
									 aiObj:CreateTimer(7,8, 1, true, 0)	--- 创建7号定时器（用于激活3-3波怪）
									 off6 = 1
									 elseif aiObj:GetSceneData(1) >= 630 and off7 == 0 then
										 ---aiObj:Say("关闭第三波传送门",0)
										 aiObj:ActiveSpawner(170,false) ---关闭第三波的传送门
										 aiObj:CreateTimer(9,4, 1, true, 0)	--- 创建9号定时器（用于激活4-1波怪）
										 off7 = 1
			 end
			 if off1 == 1 and  off2 == 1 and off3 == 1 and off4 == 1 and off5 == 1 and off6 == 1 and off7 == 1 then   ---全部开关都关闭后，关闭循环
				 ---aiObj:Say("循环停止！",0)
				 break
			 end
			 aiObj:Sleep(1)
		 end
	 elseif tid == 1072 then ---魔法师
	         aiObj:CreateTimer(12,6, 0, true, 0)	--- 创建12号定时器（用于释放吟唱技能）
	 elseif tid == 1055 then ---黑栗鼠
	         ---aiObj:Say("开始！",0)
			 aiObj:CreateTimer(14,1, 1, true, 0)	--- 创建14号定时器（用于移动）
	         aiObj:CreateTimer(13,1, 0, true, 0)	--- 创建13号定时器（用于索敌）
	 elseif tid == 4899 then ---小黑栗鼠
			 aiObj:CreateTimer(18,1, 1, true, 0)	--- 创建18号定时器（用于移动）
	         aiObj:CreateTimer(19,1, 0, true, 0)	--- 创建19号定时器（用于索敌）
	 elseif tid == 1056 then ---小恶魔
	         aiObj:CreateTimer(15,1, 1, true, 0)	--- 创建15号定时器（用于移动）
	         aiObj:CreateTimer(20,1, 0, true, 0)	--- 创建20号定时器（用于索敌）
	 elseif tid == 1059 then ---大恶魔
	         aiObj:CreateTimer(21,1, 1, true, 0)	--- 创建21号定时器（用于移动）
	         aiObj:CreateTimer(22,1, 0, true, 0)	--- 创建22号定时器（用于索敌）
	 elseif tid == 1058 then ---毒爆蛙
	         aiObj:CreateTimer(16,1, 1, true, 0)	--- 创建16号定时器（用于移动）
	         aiObj:CreateTimer(23,1, 0, true, 0)	--- 创建23号定时器（用于索敌）
	 elseif tid == 1060 then ---异鬼骑士
	         aiObj:CreateTimer(17,1, 1, true, 0)	--- 创建17号定时器（用于移动）
			 aiObj:CreateTimer(24,1, 0, true, 0)	--- 创建24号定时器（用于索敌）
	 end
end

function Battle(aiObj)
aiObj:RemoveTimer(12)	--- 停止使用吟唱技能
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1 then
			---aiObj:Say("定时器1到了，开启164号控制器，1-3波怪",0)
			aiObj:ActiveSpawner(164,true) ---激活1-3波怪，1只魔化松栗鼠
			aiObj:CreateTimer(2,4, 1, true, 0)	--- 创建2号定时器（用于激活1-4波怪）
        end
		if timerid == 2 then
			---aiObj:Say("定时器2到了，开启165号控制器，1-4波怪",0)
			aiObj:ActiveSpawner(165,true) ---激活1-4波怪，1只魔化松栗鼠
        end
		if timerid == 3 then
			---aiObj:Say("定时器3到了，开启167号控制器，2-1波怪",0)
			aiObj:ActiveSpawner(167,true) ---激活2-1波怪，2只小恶魔，1只大恶魔
			aiObj:CreateTimer(4,10, 1, true, 0)	--- 创建4号定时器（用于激活2-2波怪）
        end
		if timerid == 4 then
			---aiObj:Say("定时器4到了，开启168号控制器，2-2波怪",0)
			aiObj:ActiveSpawner(168,true) ---激活2-2波怪，2只小恶魔，1只大恶魔
			aiObj:CreateTimer(5,10, 1, true, 0)	--- 创建5号定时器（用于激活2-3波怪）
        end
		if timerid == 5 then
			---aiObj:Say("定时器5到了，开启169号控制器，2-3波怪",0)
			aiObj:ActiveSpawner(169,true) ---激活2-3波怪，3只大恶魔
        end
		if timerid == 6 then
			---aiObj:Say("定时器6到了，开启170号控制器，3-1波怪",0)
			aiObj:ActiveSpawner(170,true) ---激活3-1波怪，1朵花
			aiObj:CreateTimer(11,2, 1, true, 0)	--- 创建11号定时器（用于激活3-0波怪-摄像机吸附区域）
        end
		if timerid == 7 then
			---aiObj:Say("定时器7到了，开启172号控制器，3-3波怪",0)
			aiObj:ActiveSpawner(172,true) ---激活3-3波怪，2只蛙，1朵花
			aiObj:CreateTimer(8,10, 1, true, 0)	--- 创建8号定时器（用于激活3-4波怪）
        end
		if timerid == 8 then
			---aiObj:Say("定时器8到了，开启173号控制器，3-4波怪",0)
			aiObj:ActiveSpawner(173,true) ---激活3-3波怪，2只蛙，2朵花
        end
		if timerid == 9 then
			---aiObj:Say("定时器9到了，开启174号控制器，4-1波怪",0)
			---aiObj:ActiveSpawner(174,true) ---激活4-1波怪，1个异鬼骑士BOSS
			aiObj:ActiveSpawner(231,true) ---激活4-2波怪，摄像机吸附区域
			aiObj:CreateTimer(10,2, 1, true, 0)	--- 创建10号定时器（用于激活4-1波怪）
        end
		if timerid == 10 then
			---aiObj:Say("定时器10到了，开启231号控制器，4-2波怪",0)
			aiObj:ActiveSpawner(174,true) ---激活4-1波怪，1个异鬼骑士BOSS
        end
		if timerid == 11 then
			---aiObj:Say("定时器11到了，开启232号控制器，3-0波怪",0)
			aiObj:ActiveSpawner(232,true) ---激活3-0波怪，摄像机吸附区域
        end
		 if timerid == 12 then
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 魔法师使用光线技能
			 local target = aiObj:GetSelfID()
             local skill = 264
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
			 end
         end
		 if timerid == 13 then
			aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
		 if timerid == 14 then
		    local x1 = -16
			local y1 = 14.3111
			local z1= -45
			aiObj:AddMoveTask(x1,y1,z1)
         end
		 if timerid == 15 then
		    local x2 = -7.76
			local y2 = 14.3111
			local z2 = -41.6
			aiObj:AddMoveTask(x2,y2,z2)
         end
		 if timerid == 16 then
		    local x3 = -7.4
			local y3 = 14.3111
			local z3= -27
			aiObj:AddMoveTask(x3,y3,z3)
         end
		 if timerid == 17 then
		    local x4= -15
			local y4 = 14.3111
			local z4 = -23.7
			aiObj:AddMoveTask(x4,y4,z4)
         end
		 if timerid == 18 then
		    local x5 = -16
			local y5 = 14.3111
			local z5 = -45
			aiObj:AddMoveTask(x5,y5,z5)
         end
		 if timerid == 19 then
			aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
		 if timerid == 20 then
			aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
		 if timerid == 21 then
		    local x = -7.76
			local y = 14.3111
			local z = -41.6
			aiObj:AddMoveTask(x,y,z)
         end
		 if timerid == 22 then
			aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
		 if timerid == 23 then
			aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
		 if timerid == 24 then
			aiObj:ScanEnemy(10, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
         end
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
aiObj:CreateTimer(12,2.5, 0, true, 0)	--- 创建1号定时器（用于释放吟唱技能）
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
