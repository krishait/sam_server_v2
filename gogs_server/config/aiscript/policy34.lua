--[[
	创建人：wangtianwen
	用途：大圣

]]--

local skilllevel = 1
local off1 = 0

function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()--取得自己的ID
	   if tid == 8027 then ----大圣boss
				aiObj:SetSceneData(101,0)         			--- 场景参数用于开启第二，三波小怪
				aiObj:SetSceneData(102,0)                      ---场景参数用于检测BOSS战内召唤小怪
				aiObj:CreateTimer(10, 2, 0, true , 0)	--创建一个定时器10,检测场景参数101，用于开启第二波小怪控制器 520 第三波小怪 521，转换大圣阵营为敌对
				aiObj:ChangeFaction(10)		        --改变大圣阵营为中立不可攻击
				  if aiObj:GetInstanceDifficulty()>2 then   -----读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
					  skilllevel=2
				 else
					  skilllevel=1
				end
	   end
	   local tid = aiObj:GetSelfTID()--取得自己的ID
	   if aiObj:GetSelfTID() == 8130 then ----大圣boss分身
	             aiObj:CreateTimer(13, 1, 0, true , 0)

	   end
end

function Battle(aiObj) --战斗主函数

		if  aiObj:GetSelfTID() == 8027 then
		aiObj:CreateTimer(11, 1, 1, true , 0) ---判断大圣进战斗开始技能的定时器
		aiObj:Say(aiObj:GetString(34, 1),1)
		end
         if aiObj:GetSelfTID() == 8130 then
		aiObj:CreateTimer(12, 1, 1, true , 0) ---判断分身进入战斗的定时器
		aiObj:Say(aiObj:GetString(34, 7),1)
		end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
if timerid == 10 then                     ------------------开启小怪控制器
				if aiObj:GetSceneData(101) == 0 then
				 if off1 == 0 then
					aiObj:Say("$dialog2464",1,0)
					end
						off1= 1
				end
				if  aiObj:GetSceneData(101) == 5 then
                    aiObj:ActiveSpawner(520,true)	--激活或者取消控制器
					aiObj:Say("$dialog2464",1,0)
					 aiObj:ActiveSpawner(519,false)
                    aiObj:SetSceneData(101,6)  --- 开启控制器 520 521使用
				end
				if  aiObj:GetSceneData(101) == 11 then
                    aiObj:ActiveSpawner(521,true)    ----开启521
					aiObj:Say("$dialog2464",1,0)
				    aiObj:ActiveSpawner(520,false)					--取消控制器520
                    aiObj:SetSceneData(101,12)  --- 开启控制器 520 521使用
				end
				if  aiObj:GetSceneData(101) == 17 then
                    aiObj:SetSceneData(101,20)					--- 把场景参数调为关
					 aiObj:ActiveSpawner(521,false)           ---关闭521
					aiObj:ChangeFaction(9)		--改变阵营为普通怪物
				-----------------------------------------------aiObj:Say("$dialog2466",1,0) --开场语音
				end
end
if timerid == 13 then
					if  aiObj:GetSceneData(102) < 5 then
									skilllevel = 10
								end
	end
if timerid == 11 then
						aiObj:CreateTimer(1,1, 1, true, 0)	--- 吃我一棒准备

	end
	                                                                                                                                                                                ---大圣BOSS技能循环开始
	if timerid == 1 then
			aiObj:Say(aiObj:GetString(34, 6),1)        -------------震颤吧，大地
				if aiObj:TargetFirst() ~= ffffffffffffffff then   ------------吃我一棒释放
									local target = aiObj:TargetFirst()
									local skill = 1031
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
			aiObj:SetSceneData(102,0)
			aiObj:RemoveTimer(1)
						aiObj:CreateTimer(2,12, 1, true, 0)	--- 千钧之力准备

	end

	if timerid == 2 then    ---释放千钧之力
	 aiObj:Say(aiObj:GetString(34, 2),1) --------- "感受这，强大的力量!!"
				if aiObj:TargetFirst() ~= ffffffffffffffff then
									local target = aiObj:TargetFirst()
									local skill = 1032
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
			aiObj:RemoveTimer(2)
			aiObj:CreateTimer(8,2, 1, true, 0) ------------------------喊话专用
    end
if timerid == 8 then ---------------------------------------------喊话
						aiObj:Say("$dialog2472",1,0) -------------------------------大圣加防了
	                    aiObj:Say(aiObj:GetString(34, 3),1) -------------------- "有没有人告诉你，我的族群很大？"
						aiObj:CreateTimer(3,18, 1, true, 0)	--- 大闹天宫准备
						end
	if timerid == 3 then  ---释放大闹天宫
             aiObj:Say(aiObj:GetString(34, 4),1) ---------------看来我需要更加强大的战力，出来吧！我的影侍
				if aiObj:TargetFirst() ~= ffffffffffffffff then
									local target = aiObj:TargetFirst()
									local skill =1033
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
            aiObj:RemoveTimer(3)
			aiObj:CreateTimer(4,20, 1, true, 0)    --- 释放吃我一棒

	end

	if timerid == 4 then   --------------------吃我一棒
			 aiObj:Say(aiObj:GetString(34, 6),1) -------------- "震颤吧，大地"
				if aiObj:TargetFirst() ~= ffffffffffffffff then
									local target = aiObj:TargetFirst()
									local skill = 1031
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
			aiObj:RemoveTimer(1)
			aiObj:CreateTimer(5,14, 1, true, 0)	--- 释放流光幻影
	end


   if timerid == 5 then  ---释放流光幻影
              aiObj:Say(aiObj:GetString(34, 8),1) -------------- "流光幻影！"
				if aiObj:TargetFirst() ~= ffffffffffffffff then
									local target = aiObj:TargetFirst()
									local skill = 1034
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
            aiObj:RemoveTimer(4)
						aiObj:CreateTimer(1,12, 1, true, 0)	--- 释放吃我一棒
	end
                                                                                                                                                                                 -----------大圣技能循环结束

	if timerid == 12 then
				aiObj:Say("$dialog2466",1,0) -------------------尽快清光场上的猿猴
            aiObj:CreateTimer(6,5,1,true,0)               ------分身开启技能循环
	 end

																																												 -----------大圣分身技能循环
if timerid == 6 then
			 aiObj:Say(aiObj:GetString(34, 5),1) -- "颤抖吧，凡人！"
				if aiObj:TargetFirst() ~= ffffffffffffffff then
									local target = aiObj:TargetFirst()
									local skill = 1031
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
			aiObj:RemoveTimer(1)
			aiObj:CreateTimer(7,10, 1, true, 0)	--- 释放流光幻影
	end

if timerid == 7 then  ---释放流光幻影
      ---------------------------------------aiObj:Say(aiObj:GetString(80, 4),1) -- "看我的，流光幻影！！！！"
				if aiObj:TargetFirst() ~= ffffffffffffffff then
									local target = aiObj:TargetFirst()
									local skill = 1034
									local skill_level =skilllevel
									aiObj:CastSkill(target, skill, skill_level)
				end
            aiObj:RemoveTimer(4)
						aiObj:CreateTimer(6, 10 ,true, 0)	--- 释放吃我一棒
	end


end





function OnDeath(aiObj,idAttacker)
--------------------------------aiObj:Say("$dialog782",1,0)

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
