--[[
	创建人：guoshen
	用途：活动-魔界夺魂-组队-主控怪物策略
]]--

local monster_list1 = {
[1] = 4646 ,--爬行恶魔召唤包
[2] = 4645 ,--飞行恶魔召唤包
[3] = 4647 ,--潜伏者召唤包
}
local monster_list2 ={
[1] = 4648 ,--沙漠刀兵召唤包
[2] = 4649 ,--沙漠弓兵召唤包
[3] = 4650 ,--沙漠土狼召唤包
}
local monster_list3 ={
[1] = 4651 ,--沙漠仙人掌召唤包
[2] = 4652 ,--仙人掌王召唤包
}
local Boss_list ={
[1] = 4640 ,--boss艾尼克斯召唤包
[2] = 4638 ,--boss布鲁克召唤包
[3] = 4641 ,--boss九色鹿召唤包
[4] = 4642 ,--boss沙暴龙召唤包
[5] = 4639 ,--boss雌龙召唤包
}

local Teshu_list= {
[1]= 4643, --翅膀飞行恶魔召唤包
[2]= 4644, --翅膀天使召唤包
 }

local  monsterSum ={
 [1] = {100,95,90,80,0,55,50,40,40,0,25,25,25,25,25},
 [2] ={0,5,10,15,20,25,30,35,35,0,45,45,45,45,45},
 [3] ={0,0,0,0,0,15,15,20,20,0,20,20,20,20,20},
 [4] ={0,0,0,5,0,5,5,5,5,0,10,10,10,10,10,10},
 }

local BoNum = 0 --刷怪波数
local monsterMax = 0 --每波怪物总数
local monster1TypeNum = table.getn(monster_list1) --获取1星怪的种类数量
local monster2TypeNum = table.getn(monster_list2) --获取2星怪的种类数量
local monster3TypeNum = table.getn(monster_list3) --获取3星怪的种类数量
local BossTypeNum = table.getn(Boss_list) --获取3星怪的种类数量
local TeTypeNum = table.getn(Teshu_list) --获取3星怪的种类数量

function Main(aiObj)--主函数，在非战斗状态会被持续执行
aiObj:SetSceneData(1,0) -- 将场景参数1设置为0
aiObj:CreateTimer(1, 5, 1, true, 0)	--创建一个定时器 用于刷新第一波一星怪物
aiObj:CreateTimer(3, 235, 1, true, 0)	--创建一个定时器 用于刷新第一波一星怪物
aiObj:CreateTimer(4, 50, 4, true, 0)	--创建一个定时器 用于刷新第一波一星怪物
aiObj:CreateTimer(5, 2, 0, true, 0)	--创建一个定时器 用于检测场景参数3并召唤透明自杀怪物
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
	if timerid ==1 then -- 刷新第一波怪
		local mIndex = math.random(1,monster1TypeNum)--第一种怪的第几个怪物
		aiObj:CreateMob(monster_list1[mIndex], 109, 0, 0, 0, 10)-- 召唤列表中的随机出的怪物
		---aiObj:Say("随机召唤"..monster_list1[mIndex].."号怪物",0) --说一句话
		monsterMax =6 -- 设置怪物数量
		--第一波
		BoNum= 1 -- 设置波数
		aiObj:CreateTimer(2, 2, 0, true, 0)	--创建一个定时器 用于刷新怪物组1
		---aiObj:Say("创建2号定时器",0) --说一句话
	end
	if timerid ==2 then -- 定时检测场景参数
		if aiObj:GetSceneData(1) >= monsterMax then -- 检测场景参数是否等于怪物的最大数量，如果是则刷新下一波怪
			BoNum = BoNum+1 -- 取得波次
			---aiObj:Say("啊！怪死完了！"..monsterMax.."只怪物",0) --说一句话
			if BoNum == 5 or BoNum ==10  then
				aiObj:SetSceneData(1,0) --重置场景参数
				local TeIndex = math.random(1,TeTypeNum)
				aiObj:CreateMob(Teshu_list[TeIndex], 109, 0, 0, 0, 10)-- 召唤列表中的随机出的怪物
				---aiObj:Say("第五波！随机召唤"..Teshu_list[TeIndex].."号怪物",0) --说一句话
				local target = aiObj:GetSelfID()--取得自己的ID
					aiObj:Say("我选中了自己！",0)
					local skill =219
					local skill_level =BoNum
					aiObj:CastSkill(target, skill, skill_level)
					---aiObj:Say("我释放技能219",0)
				monsterMax =6
			--elseif BoNum == 10 then
				--aiObj:SetSceneData(1,0) --重置场景参数
				--local TeIndex = math.random(1,TeTypeNum)
				--aiObj:CreateMob(Teshu_list[TeIndex], 109, 0, 0, 0, 10)-- 召唤列表中的随机出的怪物
				--aiObj:Say("第五波！随机召唤"..Teshu_list[TeIndex].."号怪物",0) --说一句话
				--local target = aiObj:GetSelfID()--取得自己的ID
				--	aiObj:Say("我选中了自己！",0)
				--	local skill =219
				--	local skill_level =BoNum
				--	aiObj:CastSkill(target, skill, skill_level)
				--	aiObj:Say("我释放技能219",0)
				--monsterMax =10
			else --随机刷几星怪
				local x = math.random(1,100)
					if x <= monsterSum[1][BoNum] then -- 刷新一星怪
						local mIndex = math.random(1,monster1TypeNum)
						aiObj:SetSceneData(1,0) --重置场景参数
						aiObj:CreateMob(monster_list1[mIndex], 109, 0, 0, 0, 10)
						---aiObj:Say("随机召唤"..monster_list1[mIndex].."号怪物",0) --说一句话
							local target = aiObj:GetSelfID()--取得自己的ID
							---aiObj:Say("我选中了自己！",0)
							local skill =219
							local skill_level =BoNum
							aiObj:CastSkill(target, skill, skill_level)
							---aiObj:Say("我释放技能219",0)
						monsterMax =6
					elseif x <= monsterSum[1][BoNum]+ monsterSum[2][BoNum] then -- 刷新2星
						local mIndex = math.random(1,monster1TypeNum)
						local mIndex2= math.random(1,monster2TypeNum)
						aiObj:SetSceneData(1,0) --重置场景参数
						aiObj:CreateMob(monster_list1[mIndex], 109, 0, 0, 0, 10)
						aiObj:CreateMob(monster_list2[mIndex2], 109, 0, 0, 0, 5)
						---aiObj:Say("随机召唤一星"..monster_list1[mIndex].."号怪物",0) --说一句话
						---aiObj:Say("随机召唤二星"..monster_list2[mIndex2].."号怪物",0) --说一句话
							local target = aiObj:GetSelfID()--取得自己的ID
							---aiObj:Say("我选中了自己！",0)
							local skill =219
							local skill_level =BoNum
							aiObj:CastSkill(target, skill, skill_level)
							---aiObj:Say("我释放技能219",0)
						monsterMax =9
					else		--刷3星
						local mIndex = math.random(1,monster1TypeNum)
						local mIndex3= math.random(1,monster3TypeNum)
						aiObj:SetSceneData(1,0) --重置场景参数
						aiObj:CreateMob(monster_list1[mIndex], 109, 0, 0, 0, 10)
						aiObj:CreateMob(monster_list3[mIndex3], 109, 0, 0, 0, 3)
						---aiObj:Say("随机召唤一星"..monster_list1[mIndex].."号怪物",0) --说一句话
						---aiObj:Say("随机召唤二星"..monster_list3[mIndex3].."号怪物",0) --说一句话
							local target = aiObj:GetSelfID()--取得自己的ID
							---aiObj:Say("我选中了自己！",0)
							local skill =219
							local skill_level =BoNum
							aiObj:CastSkill(target, skill, skill_level)
							---aiObj:Say("我释放技能219",0)
						monsterMax =8
					end
			end
		end
	end
	if timerid == 3 then
		aiObj:RemoveTimer(2)		--删除一个定时器
		aiObj:SetSceneData(2,1) --重置场景参数
		local BIndex = math.random(1,BossTypeNum)
		---aiObj:Say("BOSS索引号为"..BIndex.."BOSS召唤包ID为"..Boss_list[BIndex],0)
		aiObj:CreateMob(Boss_list[BIndex], 109, 0, 0, 0, 10)-- 召唤列表中的随机出的怪物
			local target = aiObj:GetSelfID()--取得自己的ID
			---aiObj:Say("我选中了自己！",0)
			local skill =219
			local skill_level =10
			aiObj:CastSkill(target, skill, skill_level)
			---aiObj:Say("我释放技能219",0)
	end
	if timerid == 4 then
		aiObj:CreateMob(809, 109, 0, 0, 0, 10)
	end
	if timerid == 5 then
		if aiObj:GetSceneData(3) ==1 then
			aiObj:CreateMob(955, 109, 0, 5, 0, 10)
			aiObj:SetSceneData(3,0) --重置场景参数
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
