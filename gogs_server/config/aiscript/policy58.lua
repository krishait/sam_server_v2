--[[
	创建人：田明东
	用途：主线副本_刺甲人变身_主控怪 tid = 816
	         小树精 tid = 927
			 树精BOSS tid = 926
]]--



local targetId = 0
local skillcastcd1 = 16 --技能cd1
local skillcastcd2 = 16 --技能cd2
local skillcastcd3 = 35 --技能cd3
local skillcastcd4 = 35 --技能cd4
local iii=0

--创建技能列表
local skill_list = {[1] = {id = 193, level = 1, cooldown = 1, word = "飞镖"},--创建技能列表
                              [2] = {id = 194, level = 1, cooldown = 1, word = "水爆"},
							  [3] = {id = 180, level = 1, cooldown = 1, word = "连攻"},
							  [4] = {id = 181, level = 1, cooldown = 1, word = "飞扑"},
							  [5] = {id = 183, level = 1, cooldown = 1, word = "冲锋补充"},
		           }

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
     ---aiObj:Say("我是主控怪！我在战斗外！",0)
	 local tid = aiObj:GetSelfTID()
	 if tid == 816 then
	     aiObj:SetSceneData(1,0)
	     local off1,off2,off3,off4,off5,off6  = 0,0,0,0,0,0---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
         while 1 == 1 do   ---循环检测场景参数
             if aiObj:GetSceneData(1) >= 60 and off1 == 0 then
	         ---aiObj:Say("激活第一批",0)
			     aiObj:ActiveSpawner(129,true) ---激活第一批怪
			     off1 = 1
		         elseif aiObj:GetSceneData(1) >= 110 and aiObj:GetSceneData(1) < 180 and off2 == 0 then
				 ---aiObj:Say("激活第二批",0)
					 aiObj:ActiveSpawner(130,true) ---激活第二批怪
			         off2 = 1
		             elseif aiObj:GetSceneData(1) >= 140 and aiObj:GetSceneData(1) < 260 and off3 == 0 then
					 ---aiObj:Say("激活第三批",0)
			             aiObj:ActiveSpawner(131,true) ---激活第三批怪
			             off3 = 1
		                 elseif aiObj:GetSceneData(1) >= 200 and aiObj:GetSceneData(1) < 350 and off4 == 0 then
	                     ---aiObj:Say("激活第四批",0)
			                 aiObj:ActiveSpawner(132,true) ---激活第四批怪
			                 off4 = 1
		                     elseif aiObj:GetSceneData(1) >= 250 and aiObj:GetSceneData(1) < 400 and off5 == 0 then
	                         ---aiObj:Say("激活第五批",0)
			                     aiObj:ActiveSpawner(133,true) ---激活第五批怪
			                     off5 = 1
							     elseif aiObj:GetSceneData(1) >= 300 and off6 == 0 then
								 ---aiObj:Say("激活第六批",0)
			                         aiObj:ActiveSpawner(134,true) ---激活第六批怪
			                         off6 = 1
             end
		     if off1 == 1 and  off2 == 1 and off3 == 1 and off4 == 1 and off5 == 1 and off6 == 1 then   ---全部开关都关闭后，关闭循环
		     ---aiObj:Say("循环停止！",0)
	            break
		     end
		     aiObj:Sleep(1)
         end
	 elseif tid == 927 then ---小树精
	         aiObj:CreateTimer(1,2.5, 0, true, 0)	--- 创建1号定时器（用于释放吟唱技能）
     end

end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)
     aiObj:RemoveTimer(1)	--- 停止使用吟唱技能
	 local tid = aiObj:GetSelfTID()
	 if tid == 926 then ---大树精
	     if targetId == 0 then
			targetId = aiObj:TargetFirst()
                 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
	                 aiObj:SetPortraitInfo(targetId,1.0)
	             else
		         targetId = 0
		         end
         end
		 aiObj:CreateTimer(2, 4, 0, true, 0)	--- 用于打开其他技能的开始
	 end
end
---
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
     if timerid == 1 then
         if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己使用吟唱技能
			 local target = aiObj:GetSelfID()
             local skill = 230
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 2 then
			---aiObj:Say("开启新技能！",0)
		 if iii==4 then
             aiObj:RemoveTimer(5)
				---aiObj:Say("技能全部开启！",0)
			 iii=iii+1
		 end
		 if iii==3 then
			 iii=iii+1
		 end
		 if iii==2 then
             aiObj:CreateTimer(4, skillcastcd4, 0, true, 0)	--- 创建3号定时器(用于 BOSS 释放aoe）
			 iii=iii+1
		 end
		 if iii==1 then
			 iii=iii+1
		 end
		 if iii==0 then
             aiObj:CreateTimer(3, skillcastcd1, 0, true, 0)	--- 创建2号定时器(用于 BOSS 释放aoe）
			 iii=iii+1
         end
		 if iii == 1 then
			---aiObj:Say("定时器1到了，看飞镖！",0)
			     if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill =193
                    local skill_level =1
                    aiObj:CastSkill(target, skill, skill_level)
                 end
         end
		if iii == 3 then
			---aiObj:Say("定时器4到了，水爆准备。。",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
				 local target = aiObj:TargetFirst()
				 local skill =194
				 local skill_level =1
				 aiObj:CastSkill(target, skill, skill_level)
            end
         end
     end
	if timerid == 3 then
		 if aiObj:TargetFirst() ~= ffffffffffffffff then
			 local target = aiObj:TargetFirst()
			 local skill =193
             local skill_level =1
             aiObj:CastSkill(target, skill, skill_level)
		 end
    end
	 if timerid == 4 then
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill =194
                    local skill_level =1
                    aiObj:CastSkill(target, skill, skill_level)
		 end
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
---战斗结束时调用
---aiObj:Say("战斗结束，你们这些残渣！",0)
     aiObj:CreateTimer(1,2.5, 0, true, 0)	--- 创建1号定时器（用于释放吟唱技能）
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
