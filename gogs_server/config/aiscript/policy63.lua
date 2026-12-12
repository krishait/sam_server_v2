--[[
	创建人：江厚博
	用途：跨服阵营战
]]--
--[[

]]--

--[[
local a = {1,3,4}
print (table.getn(a))

table.remove(a,1)
print (table.getn(a))
table.remove(a,1)
print (table.getn(a))
table.remove(a,1)
print (table.getn(a))
]]--


local Battle_Prepare = false  		--阵营战是否开始准备阶段
local Battle = false					--阵营战是否进行中

local Red_Boss = false			--红方BOSS是否存在
local Blue_Boss = false			--蓝方BOSS

local FeiEn_Emergency = false						--费恩事件开启
local KeLuoEr_Emergency = false					--科罗尔事件开启
local BaYi_Emergency = false							--巴依事件开启
local XinNaiWaLi_Emergency = false				--辛奈瓦里事件开启

local Redflag_Red = false						--红方红色据点是否喊过话
local Redflag_Blue = false						--红方蓝色据点是否喊过话
local Blueflag_Red = false						--蓝方红色据点是否喊过话
local Blueflag_Blue = false						--蓝方蓝色据点是否喊过话

local Emergency = {1,2,3,4}					--事件table
local Random_Emergency = 0
local Emergency_length = 0

local Red_Tower = 0								--记录塔是否被摧毁
local Blue_Tower = 0

local off1 = 0
local off2 = 0
local off3 = 0
local off4 = 0
local off5 = 0
local off6 = 0


local Balence_Time = false						--限时平衡

function Main (aiObj) --战斗外

	local tid = aiObj:GetSelfTID()
	if tid == 10596 then 							--主控怪
		aiObj:SetSceneData(101,0)
		aiObj:SetSceneData(102,0)
		aiObj:SetSceneData(103,0)
		aiObj:SetSceneData(104,0)
		aiObj:SetSceneData(2000,0)				--判断阵营战是否结束
		--aiObj:SetSceneData(1001,0)				--判断事件1是否开启
		--aiObj:SetSceneData(1002,0)				--判断事件2是否开启
		--aiObj:SetSceneData(1003,0)				--判断事件3是否开启
		--aiObj:SetSceneData(1004,0)				--判断事件4是否开启
		aiObj:SetSceneData(1010,10)				--此时没有据点和传送门
		aiObj:SetSceneData(1011,10)				--此时没有据点和传送门
		aiObj:SetSceneData(1020,0)				--红方召唤BOSS值
		aiObj:SetSceneData(1021,0)				--蓝方召唤BOSS值
		aiObj:SetSceneData(1022,0)				--红方召唤BOSS
		aiObj:SetSceneData(1023,0)				--蓝方召唤BOSS
		aiObj:SetSceneData(1030,0)				--红方箭塔
		aiObj:SetSceneData(1031,0)				--蓝方箭塔
		aiObj:SetSceneData(1040,0)				--红方将军
		aiObj:SetSceneData(1041,0)				--蓝方将军
		Red_Tower = 0									--箭塔用
		Blue_Tower = 0
		aiObj:ActiveSpawner(723,true)			--开启准备区域
		aiObj:ActiveSpawner(724,false)			--关闭阵营战区域
		aiObj:ActiveSpawner(725,false)			--关闭事件1
		aiObj:ActiveSpawner(726,false)			--关闭事件2
		aiObj:ActiveSpawner(727,false)			--关闭事件3
		aiObj:ActiveSpawner(728,false)			--关闭事件4
		aiObj:ActiveSpawner(729,false)			--关闭红方BOSS
		aiObj:ActiveSpawner(730,false)			--关闭蓝方BOSS
		aiObj:ActiveSpawner(731,false)			--关闭中路出兵事件
		--aiObj:ActiveSpawner(732,true)			----开启事件2_巡逻的科罗尔
		--aiObj:ActiveSpawner(733,true)			----开启事件3_展示用梅丽
		--aiObj:ActiveSpawner(734,true)			----开启事件4_展示用巡林者
		aiObj:ActiveSpawner(735,false)			--关闭红方红色传送门
		aiObj:ActiveSpawner(736,false)			--关闭红方蓝色传送门
		aiObj:ActiveSpawner(737,false)			--关闭蓝方红色传送们
		aiObj:ActiveSpawner(738,false)			--关闭蓝方蓝色传送门
		aiObj:ActiveSpawner(739,true)			--开启所有将军箭塔
		aiObj:ActiveSpawner(742,false)			--开启传送基地的区域
		aiObj:CreateTimer(6, 3, 1, false, 0)		--3秒休息时间
		aiObj:CreateTimer(11, 10, 0, false, 0)	--检测限时平衡
	--[[elseif tid == 15418 then -----------------西格左护法
		aiObj:Say("西格左护法",0)
		aiObj:CreateTimer(21, 2, 0, false, 0)
	elseif tid == 15419 then -----------------西格右护法
		aiObj:CreateTimer(22, 2, 0, false, 0)
	elseif tid == 15420 then -----------------哈坎左护法
			aiObj:Say("哈坎左护法",0)
		aiObj:CreateTimer(23, 2, 0, false, 0)
	elseif tid == 15421 then -----------------哈坎右护法
		aiObj:CreateTimer(24, 2, 0, false, 0)
	elseif tid == 10594 then -----------------哈坎
			aiObj:Say("哈坎",0)
		aiObj:CreateTimer(25, 2, 0, false, 0)
	elseif tid == 10595 then -----------------西格
		aiObj:Say("西格",0)
		aiObj:CreateTimer(26, 2, 0, false, 0)--]]
	end
	if tid == 10594 then
		aiObj:SelfBuff(1012, 1)
	elseif tid == 10595 then
		aiObj:SelfBuff(1012, 1)
	end
end

function Battle(aiObj)
	local tid = aiObj:GetSelfTID()  ---取得npcid
	if tid == 10688 then 			--如果是红方的守护神
		aiObj:CreateTimer(20, 2, 1, false, 0)
	end
	if tid == 10690 then         --如果是蓝方守护神
		aiObj:CreateTimer(20, 2,1, false, 0)
	end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
    if timerid == 1  then 											--1分钟倒计时后
		aiObj:Say("$dialog2590",1,0)								--喊话：开始了
		aiObj:ActiveSpawner(723,false)							--关闭碰撞墙
		aiObj:CreateTimer(2, 1, 0, false, 0)						--AI心跳判断(核心！)
		aiObj:CreateTimer(3, 60, 1, false, 0)					--1分钟后开启据点和传送门
		--aiObj:CreateTimer(4, 300, 0, false, 0)					--每隔N分钟开启一个事件
		aiObj:CreateTimer(5, 50, 0, false, 0)					--每隔30秒出一波兵
		aiObj:ActiveSpawner(740,true)							--刷第一波红方小兵
		aiObj:ActiveSpawner(741,true)							--刷第一波蓝方小兵
	end
	if timerid == 2  then 											--主控怪1秒心跳检测（核心逻辑！！！！！）
																																								--判断据点归属逻辑
		--[[if aiObj:GetSceneData(1010) == 0 and Redflag_Red == false then				--红色据点被红方占领
			aiObj:ActiveSpawner(735,true)
			aiObj:ActiveSpawner(737,false)
			Redflag_Red = true
			Blueflag_Red = false
			aiObj:Say("$dialog2995",1,0)
		end
		if aiObj:GetSceneData(1010) == 1 and Blueflag_Red == false then				--红色据点被蓝方占领
			aiObj:ActiveSpawner(735,false)
			aiObj:ActiveSpawner(737,true)
			Redflag_Red = false
			Blueflag_Red = true
			aiObj:Say("$dialog2996",1,0)
		end
		if aiObj:GetSceneData(1011) == 0 and Redflag_Blue == false then				--蓝色据点被红方占领
			aiObj:ActiveSpawner(736,true)
			aiObj:ActiveSpawner(738,false)
			Redflag_Blue = true
			Blueflag_Blue = false
			aiObj:Say("$dialog2997",1,0)
		end
		if aiObj:GetSceneData(1011) == 1 and Blueflag_Blue == false then				--蓝色据点被蓝方占领
			aiObj:ActiveSpawner(736,false)
			aiObj:ActiveSpawner(738,true)
			Redflag_Blue = false
			Blueflag_Blue = true
			aiObj:Say("$dialog2998",1,0)
		end]]--注释掉据点脚本
																																								--守护神召唤逻辑
		if aiObj:GetSceneData(1020) >= 100 and aiObj:GetSceneData(1022) == 0 then
			aiObj:ActiveSpawner(729,false)
			aiObj:SetSceneData(1022,1)			--红方BOSS死亡时该值-1为0
			aiObj:SetSceneData(1020,0)			--召唤出之后红方召唤值归0
			aiObj:Say("$dialog3003",1,0)
			aiObj:CreateTimer(9, 2, 1, false, 0)
		end
		if aiObj:GetSceneData(1021) >= 100 and aiObj:GetSceneData(1023) == 0 then
			aiObj:ActiveSpawner(730,false)
			aiObj:SetSceneData(1023,1)			--蓝方BOSS死亡时该值-1为0
			aiObj:SetSceneData(1021,0)			--召唤出之后蓝方召唤值归0
			aiObj:Say("$dialog3004",1,0)
			aiObj:CreateTimer(10, 2, 1, false, 0)
		end
		if aiObj:GetSceneData(1022) == 1 then														--如果守护神在场，召唤值不断清零
			aiObj:SetSceneData(1020,0)
		end
		if aiObj:GetSceneData(1023) == 1 then
			aiObj:SetSceneData(1021,0)
		end
																																								--破塔喊话
		if Red_Tower ~= aiObj:GetSceneData(1030) then
			Red_Tower = aiObj:GetSceneData(1030)
			aiObj:Say("$dialog2618",1,0)
		end
		if Blue_Tower ~= aiObj:GetSceneData(1031) then
			Blue_Tower = aiObj:GetSceneData(1031)
			aiObj:Say("$dialog2619",1,0)
		end

																																								--判断关闭
		if aiObj:GetSceneData(2000) == 1 then		--结束了
			aiObj:RemoveTimer(4)						--关闭事件
			aiObj:RemoveTimer(5)						--关闭出兵
			--aiObj:SetSceneData(1001,0)				--判断事件1是否开启
			--aiObj:SetSceneData(1002,0)				--判断事件2是否开启
			--aiObj:SetSceneData(1003,0)				--判断事件3是否开启
			--aiObj:SetSceneData(1004,0)				--判断事件4是否开启
			aiObj:SetSceneData(1010,10)				--此时没有据点和传送门
			aiObj:SetSceneData(1011,10)				--此时没有据点和传送门
			aiObj:SetSceneData(1020,0)				--红方召唤BOSS值
			aiObj:SetSceneData(1021,0)				--蓝方召唤BOSS值
			aiObj:SetSceneData(1022,0)				--红方召唤BOSS
			aiObj:SetSceneData(1023,0)				--蓝方召唤BOSS
			aiObj:SetSceneData(1030,0)				--红方箭塔
			aiObj:SetSceneData(1031,0)				--蓝方箭塔
			Red_Tower = 0
			Blue_Tower = 0
			aiObj:ActiveSpawner(723,true)			--开启碰撞墙
			aiObj:ActiveSpawner(724,false)			--重新开启阵营战区域
			aiObj:ActiveSpawner(725,false)			--关闭事件1
			aiObj:ActiveSpawner(726,false)			--关闭事件2
			aiObj:ActiveSpawner(727,false)			--关闭事件3
			aiObj:ActiveSpawner(728,false)			--关闭事件4
			aiObj:ActiveSpawner(729,false)			--关闭红方BOSS
			aiObj:ActiveSpawner(730,false)			--关闭蓝方BOSS
			aiObj:ActiveSpawner(731,false)			--关闭中路出兵事件
			--aiObj:ActiveSpawner(732,true)			----开启事件2_巡逻的科罗尔
			--aiObj:ActiveSpawner(733,true)			----开启事件3_展示用梅丽
			--aiObj:ActiveSpawner(734,true)			----开启事件4_展示用巡林者
			aiObj:ActiveSpawner(735,false)			--关闭红方红色传送门
			aiObj:ActiveSpawner(736,false)			--关闭红方蓝色传送门
			aiObj:ActiveSpawner(737,false)			--关闭蓝方红色传送们
			aiObj:ActiveSpawner(738,false)			--关闭蓝方蓝色传送门
			aiObj:ActiveSpawner(739,false)			--先关闭所有将军箭塔
			aiObj:ActiveSpawner(742,true)			--开启传送会基地区域
			aiObj:CreateTimer(6, 3, 1, false, 0)		--3秒后再次开启阵营战
			aiObj:CreateTimer(7, 2, 1, false, 0)		--一秒后刷出将军箭塔

			aiObj:RemoveTimer(2)						--关闭心跳
		end
	end

	--[[if timerid == 3  then 							--1分钟后开启据点和传送门
		aiObj:SetSceneData(1010,0)				--红色据点被红方占领
		aiObj:SetSceneData(1011,1)				--蓝方据点被蓝方占领
	end]]--没看明白此段有何作用

	--[[if timerid == 4  then 							--判断开启事件
		aiObj:ActiveSpawner(725,false)
		aiObj:ActiveSpawner(726,false)
		aiObj:ActiveSpawner(727,false)
		aiObj:ActiveSpawner(728,false)
		aiObj:SetSceneData(1001,0)				--判断事件1是否开启
		aiObj:SetSceneData(1002,0)				--判断事件2是否开启
		aiObj:SetSceneData(1003,0)				--判断事件3是否开启
		aiObj:SetSceneData(1004,0)				--判断事件4是否开启
		aiObj:ActiveSpawner(732,true)
		aiObj:ActiveSpawner(733,true)
		aiObj:ActiveSpawner(734,true)
		FeiEn_Emergency = false
		KeLuoEr_Emergency = false
		BaYi_Emergency = false
		XinNaiWaLi_Emergency = false
																																								--随机刷事件逻辑
		if table.getn(Emergency) > 0 then
			Emergency_length = table.getn(Emergency)
		elseif table.getn(Emergency) == 0 then
			Emergency_length = 4
			Emergency = {1,2,3,4}
		end
		Random_Emergency = math.random(1,Emergency_length)
		aiObj:CreateTimer(8, 2, 1, false, 0)
	end]]--z注释掉随机事件

	if timerid == 5  then
		aiObj:ActiveSpawner(740,true)							--刷一波红方小兵
		aiObj:ActiveSpawner(741,true)							--刷一波蓝方小兵
	end

	if timerid == 6  then
		aiObj:SetSceneData(2000,0)								--重新开始
		aiObj:SetSceneData(1040,0)								--红方将军
		aiObj:SetSceneData(1041,0)								--蓝方将军
		aiObj:ActiveSpawner(724,true)							--开始阵营战
		aiObj:ActiveSpawner(742,false)							--关闭传送回基地区域
		aiObj:CreateTimer(1, 60, 1, false, 0)					--60秒倒计时
	end
	if timerid == 7 then
		aiObj:ActiveSpawner(739,true)							--再开启所有将军箭塔
	end
	--[[if timerid == 8 then
		if Emergency[Random_Emergency] == 1 and FeiEn_Emergency == false then
				aiObj:ActiveSpawner(725,true)
				FeiEn_Emergency = true
				aiObj:SetSceneData(1001,1)
				aiObj:Say("$dialog2999",1,0)
			elseif Emergency[Random_Emergency] == 2 and KeLuoEr_Emergency == false then
				aiObj:ActiveSpawner(726,true)
				aiObj:ActiveSpawner(732,false)			----关闭事件2_巡逻的科罗尔
				KeLuoEr_Emergency = true
				aiObj:SetSceneData(1002,1)
				aiObj:Say("$dialog3000",1,0)
			elseif Emergency[Random_Emergency] == 3 and BaYi_Emergency == false then
				aiObj:ActiveSpawner(727,true)
				aiObj:ActiveSpawner(733,false)			----关闭事件3_展示用梅丽
				BaYi_Emergency = true
				aiObj:SetSceneData(1003,1)
				--aiObj:Say("$dialog3001",1,0)
			elseif Emergency[Random_Emergency] == 4 and XinNaiWaLi_Emergency == false then
				aiObj:ActiveSpawner(728,true)
				aiObj:ActiveSpawner(734,false)			----关闭事件4_展示用巡林者
				XinNaiWaLi_Emergency = true
				aiObj:SetSceneData(1004,1)
				aiObj:Say("$dialog3002",1,0)
			end
		table.remove(Emergency,Random_Emergency)
	end]]
	if timerid == 9 then
		aiObj:ActiveSpawner(729,true)
	end
	if timerid == 10 then
		aiObj:ActiveSpawner(730,true)
	end
	--[[if timerid == 11 then
		local Time_H = tonumber(os.date("%H"))
		if Time_H == 19 and Balence_Time == false then
			aiObj:ActiveSpawner(744,true)
			Balence_Time = true
		end
		if Time_H ~= 19  and Balence_Time == true then
			aiObj:ActiveSpawner(744,false)
			Balence_Time = false
		end
	end--]]

	if timerid == 20  then  -----------守护神进入战斗释放技能
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				local target = aiObj:TargetFirst()
				local skill = 1344
				local skill_level =1
				aiObj:CastSkill(target, skill, skill_level)
			end
		aiObj:CreateTimer(21, 20, 0, false, 0)
	end
end

function OnDeath(aiObj,idAttacker)
	--[[local tid = aiObj:GetSelfTID()
	if tid == 8876 then
		Red_Boss = false
		aiObj:SetSceneData(1007,0)
		aiObj:ActiveSpawner(648,true)			--激活红方矿
		aiObj:Say("$dialog2595",1,0)
	end
	if tid == 8875 then
		Blue_Boss = false
		aiObj:SetSceneData(1008,0)
		aiObj:ActiveSpawner(649,true)			--激活蓝方矿
		aiObj:Say("$dialog2596",1,0)
	end]]--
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


