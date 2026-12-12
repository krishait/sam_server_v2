--[[
	创建人：王天文
	用途：78级副本煌影讨伐战策略
]]--
local off1 = 0 ---------------------------------------------------两次黑龙开关
local off2 = 0 ---------------------------------------------------两次黑龙开关
local off3 = 0
local off4 = 0 ---------------------------------------------------回血到80%之后又可以打黑龙
local off5 = 0 ---------------------------------------------------回血到40%之上又可以大黑龙
local off6 = 0 ---------------------------------------------------金球提示开关
local off7 = 0
local skilllevel=1
function Main(aiObj) --------------------------------------------主函数，在非战斗状态会被持续执行
    local tid = aiObj:GetSelfTID()
    if tid == 8517 then -------------------------------------------煌影
        if aiObj:GetInstanceDifficulty()>2 then -----------------------读取副本难度，并设置技能等级，大于2位地狱或者炼狱
            skilllevel=2
        else
            skilllevel=1
        end
	    aiObj:SetSceneData(101,0) ------------------------------------黑龙场景参数重置
		aiObj:CreateTimer(18,2,0,false,0) -------------------------------反复检测开关4和5，使血量在80以下死亡马上站起不会重新打黑龙。
    end
end
function Battle(aiObj) -------------------------------------------战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
	  local tid = aiObj:GetSelfTID()
		if tid == 8517 then --------------------------------------------煌影
			  off1 = 0 ------------------------------------------------------黑龙开关重置
			  off2 = 0 ------------------------------------------------------黑龙开关重置
			  aiObj:CreateTimer(1, 5, 0, true, 0)    --------------------------每5秒检测血量，当血量到80% 40%时开启传送门
			  aiObj:CreateTimer(2, 4, 1, true, 0)    --------------------------煌影进战斗
		elseif tid == 8522  then----黑龙
		      aiObj:ActiveSpawner(578,true) --------------------------------黑龙传送门开启
			  aiObj:ActiveSpawner(595,true) --------------------------------黑龙传送怪开启
			  aiObj:CreateTimer(6, 2, 1, true, 0)    ----------------------------煌影进战斗
		----elseif tid == 8826 then -------------------------------------------不脱战小怪
		     ----- aiObj:CreateTimer(14,2,0,true,0)	--创建一个定时器
		elseif tid == 8846 then----------------------------------------------金龙地雷伤害怪
			  aiObj:CreateTimer(15,2,0,true,0)
	    elseif tid == 8847 then----------------------------------------------黑龙地雷伤害怪
			  aiObj:CreateTimer(16,2,0,true,0)
		end
   end


function OnScriptTimer(aiObj, timerid, remain_count, arg) -------------------------------------当计时器到时后如何操作。
        if timerid == 1 then ---------------------------------------------------------------------普攻，之后创建定时器释放近求召唤
			 local boss_hp, boss_maxhp = aiObj:GetSelfHP() -------------------------------------- 获取BOSS当前血量和最大血量
             local boss_hprate = boss_hp / boss_maxhp ------------------------------------------ 计算BOSS当前血量百分比
				if boss_hprate <= 0.8 and boss_hprate >= 0.4 and off1 == 0 and off4 == 0 then ------------------小于80%开启黑龙
				     aiObj:SetSceneData(101,0)
					 aiObj:RemoveTimer(2) ------------------------------------------------------------移除正常boss技能流程
					 aiObj:RemoveTimer(4) ------------------------------------------------------------移除正常boss技能流程
					 aiObj:RemoveTimer(5) ------------------------------------------------------------移除正常boss技能流程
					 aiObj:ActiveSpawner(577,true) -------------------------金龙传送门
					 aiObj:ActiveSpawner(578,true) -------------------------黑龙传送门开启
					 aiObj:CreateTimer(9, 1, 1, true, 0) ----------------------开门动作
					 off1 = 1
					 off4 = 1
				elseif  boss_hprate <= 0.4 and boss_hprate >= 0.2 and off2 == 0 and off5 == 0 and aiObj:GetSceneData(101) == 0 then ---------------小于40%开启黑龙
				     aiObj:SetSceneData(101,0)
					 aiObj:RemoveTimer(2) ------------------------------------------------------------移除正常boss技能流程
					 aiObj:RemoveTimer(4) ------------------------------------------------------------移除正常boss技能流程
					 aiObj:RemoveTimer(5) ------------------------------------------------------------移除正常boss技能流程
					 aiObj:ActiveSpawner(577,true) -------------------------金龙传送门
					 aiObj:ActiveSpawner(578,true) -------------------------黑龙传送门开启
					 aiObj:CreateTimer(9, 1, 1, true, 0) ----------------------开门动作
					 off2 = 1
					 off5 = 1
				end
        end

		if timerid == 18 then ---------------------------------------------------------------------当金龙回血没到80和40的时候不会重新打一遍黑龙
			 local boss_hp, boss_maxhp = aiObj:GetSelfHP() -------------------------------------- 获取BOSS当前血量和最大血量
             local boss_hprate = boss_hp / boss_maxhp ------------------------------------------ 计算BOSS当前血量百分比
				if boss_hprate >= 0.8  then ------------------大于80%重新可以打黑龙
				    off4 = 0 -----------------------------------回血超过80%才可以重打第一遍黑龙
				elseif  boss_hprate >= 0.4 then ---------------小于40%开启黑龙
				    off5 = 0 -----------------------------------回血超过40%才可以重打第二波黑龙
				end
        end
------------------------------------煌影技能循环----------------------------------------------------------------------------------------------
        if timerid == 2 then ---------------------------------------------金龙召唤金球
               if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 1292
                    local skill_level =skilllevel
				    aiObj:CastSkill(target,skill,skill_level)
				end
				if off6 == 0 then
					aiObj:Say("$dialog2529",1,0)    ------------------------传送门打开了
					off6 =1
				end
					aiObj:RemoveTimer(2)	-------------------------------------删除定时器3
					aiObj:CreateTimer(4, 15, 1, true, 0)    -------------------------准备释放甩尾
        end
        if timerid == 4 then
                if aiObj:TargetFirst() ~= ffffffffffffffff then --------------------释放甩尾
                    local target = aiObj:TargetFirst()
                    local skill = 1293
                    local skill_level =skilllevel
					aiObj:CastSkill(target,skill,skill_level)
                end
					aiObj:RemoveTimer(4)	-------------------------------------删除定时器4
					aiObj:CreateTimer(5, 15, 1, true, 0)    -----------------------准备释放圣光爆发
        end
        if timerid == 5 then ---释放技能5
				if aiObj:TargetFirst() ~= ffffffffffffffff then --------------------释放大招！！！
					local target = aiObj:TargetFirst()
                    local skill = 1294
                    local skill_level =skilllevel
                         aiObj:CastSkill(target,skill,skill_level)
                end
					aiObj:RemoveTimer(5)	-------------------------------------删除定时器5
					aiObj:RemoveTimer(13)
					aiObj:CreateTimer(2, 15, 1, true, 0)    ------------------------创建技能6定时器
        end
	-------------------------------------------------------------P2-----金龙进入直面阴影阶段-----P2--------------------------------------------------------------------------------------------
		if timerid == 9 then ----------------------------------------------释放传送门点名
				local hatredlist= aiObj:GetAllTargetid() ---------------------------将仇恨列表赋值
				local count = 0
				local firstplayer = 1
				for k,v in pairs(hatredlist) do ------------------------------------遍历table值
					local pid = aiObj:IsTargetPlayer(v)
					--aiObj:Say("进入kv遍历,输出v"..v..",",1,true)
						if pid == true and off7 == 0 then ---------------------------第一次遍历对第一名玩家释放点名
							firstplayer = v
							--aiObj:Say("系统判断为玩家,此时firstplayer为"..firstplayer.."!",1,true)
							local target = v
							local skill = 1295
							local skill_level =skilllevel
							aiObj:CastSkill(target,skill,skill_level)
							count = count + 1
							--aiObj:Say("技能1释放完毕，查数："..count.."！",1,true)
							off7 = 1
						elseif pid == true and v ~= firstplayer and count < 3 then ----------------对另外两名玩家释放
							--aiObj:Say("进入第二次点名，此时玩家仇恨ID："..v.."!",1,true)
							local target = v
							local skill = 1399
							local skill_level = skilllevel
							aiObj:CastSkill(target,skill,skill_level)
							count = count + 1
							--aiObj:Say("释放小点名完毕,此时查数为"..count.."！",1,true)
						end
				end
					off3 = 0 ----------------------------------------------开关重置
					aiObj:RemoveTimer(9)	-------------------------------删除定时器9
					aiObj:CreateTimer(10, 10, 1, true, 0)    ------------------加防技能
					aiObj:CreateTimer(3, 60, 1, false, 0) ------------------ 黑龙开关关闭
					aiObj:ActiveSpawner(596,true) -------------------------不脱战小怪
		end

		if timerid == 10 then ------------------------------------------加防技能
					aiObj:Say("$dialog2526",1,0)    ------------------------传送门打开了
					aiObj:ActiveSpawner(594,true) -------------------------金龙传送怪
					aiObj:ActiveSpawner(576,true)  ------------------------暗影形态开启
				if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 1314
                    local skill_level =skilllevel
					aiObj:CastSkill(target,skill,skill_level)
				end
					aiObj:CreateTimer(17,5, 1, false, 0)  	----------------------喊话
					aiObj:CreateTimer(11, 3, 0, false, 0)  	----------------------检测场景蚕食101---黑龙死了没
					aiObj:CreateTimer(5, 5, 1, true, 0)    -----------------------创建技能6定时器
					aiObj:RemoveTimer(10)	--------------------------------删除定时器9
		end

		if timerid == 17 then --------------------------------------------喊话专用
				    aiObj:Say("$dialog2528",1,0) ------------------------------快进去击杀黑龙啊！！！
        end

		if timerid == 3 then --------------------------------------------3号到时关闭金龙传送控制器，重置黑龙开关
                     aiObj:ActiveSpawner(576,false) --------------------------暗影形态关
					 aiObj:ActiveSpawner(577,false) --------------------------金龙传送门关
					 aiObj:ActiveSpawner(594,false) --------------------------金龙传送怪
					 aiObj:RemoveTimer(3)	----------------------------------删除定时器3
					  aiObj:CreateTimer(12, 50, 1, true, 0) ---------------------再过50秒后关闭传送门模型
					   aiObj:SetSceneData(101,0) ------------------------------------------------60S之后将场景参数置0，可重新出现黑龙
        end

		if timerid == 12 then ------------------------------------------加防技能
				 aiObj:ActiveSpawner(595,false) ---------------------------黑龙传送怪关闭
				 aiObj:ActiveSpawner(595,true)
				 aiObj:RemoveTimer(12)	--------------------------------删除定时器9
		end
		-----------------------------------------------------------------检测黑龙死亡扣血---------------------------------------------------------------------------------------------
		if timerid == 11 then -------------------------------------------------------------黑龙被击杀直接扣血20%
				if aiObj:GetSceneData(101) == 1 and off3 == 0 then--------------------------判断黑龙死亡
					 aiObj:RemoveTimer(2) ----------------------------------------------------移除正常boss技能流程
					 aiObj:RemoveTimer(4) ----------------------------------------------------移除正常boss技能流程
					 aiObj:RemoveTimer(5) ----------------------------------------------------移除正常boss技能流程
				     aiObj:CreateTimer(13, 2, 1, true, 0)
					 off3 = 1
					 aiObj:Say("$dialog2527",1,0) -----------------------------------------------黑龙死了，干的漂亮！
				end
		end
		if timerid == 13 then
		            if aiObj:TargetFirst() ~= ffffffffffffffff then ----------------------------------释放减血
						local target =  aiObj:TargetFirst()
						local skill = 1315
						local skill_level =skilllevel
						 aiObj:CastSkill(target,skill,skill_level)
				    end
					aiObj:ActiveSpawner(596,false) -------------------------不脱战小怪
					aiObj:CreateTimer(5, 5, 1, true, 0)    ----------------------------------------创建技能6定时器
		end
-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
             --------------------------------0-0-0-0-0-0-0-0-0-暗影形态-0-0-0-0-0-0-0-0-0-黑龙技能循环-0-0-0-0-0-0--0-0-0--0----------------------------------------------
-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
		if timerid == 6 then ----------------------------------------------召唤黑球
		           aiObj:ActiveSpawner(595,false) -----------------------------黑龙传送怪关闭
				   aiObj:ActiveSpawner(595,true) -----------------------------黑龙传送怪开启
				   aiObj:ActiveSpawner(578,true) -----------------------------黑龙传送门开启
				if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 1296
                    local skill_level =skilllevel
				  aiObj:CastSkill(target,skill,skill_level)
				end
			   aiObj:RemoveTimer(6)	---------------------------------------删除定时器6
			   aiObj:CreateTimer(7, 8, 1, true, 0)    ----------------------------准备释放甩尾
        end

        if timerid == 7 then
			    aiObj:ActiveSpawner(595,false) -----------------------------黑龙传送怪关闭
				aiObj:ActiveSpawner(595,true) -----------------------------黑龙传送怪开启
               if aiObj:TargetFirst() ~= ffffffffffffffff then -----------------------甩尾
                    local target = aiObj:TargetFirst()
                    local skill = 1297
                    local skill_level =skilllevel
                        aiObj:CastSkill(target,skill,skill_level)
               end
               aiObj:RemoveTimer(7)	----------------------------------------删除定时器6
			   aiObj:CreateTimer(8, 8, 1, true, 0)    ----------------------------黑暗旋风
        end

        if timerid == 8 then -------------------------------------------------黑暗旋风
				if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 1298
                    local skill_level =skilllevel
                        aiObj:CastSkill(target,skill,skill_level)
               end
			   aiObj:RemoveTimer(8)	-----------------------------------------删除定时器6
			   aiObj:CreateTimer(6, 14, 1, true, 0)    ------------------------------黑暗旋风
        end
-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
             --------------------------------0-0-0-0-0-0-0-0-0-不脱战小怪-0-0-0-0-0-0--0-0-0--0----------------------------------------------
-----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------
 if timerid == 14 then -------------------------------------------------黑暗旋风
				if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = 8517
                    local skill = 1338
                    local skill_level =skilllevel
                        aiObj:CastSkill(target,skill,skill_level)
               end
 end

 if timerid == 15 then -------------------------------------------------金龙地雷
				if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 1339
                    local skill_level =skilllevel
                        aiObj:CastSkill(target,skill,skill_level)
               end
 end
 if timerid == 16 then -------------------------------------------------黑龙地雷
				if aiObj:TargetFirst() ~= ffffffffffffffff then
                    local target = aiObj:TargetFirst()
                    local skill = 1340
                    local skill_level =skilllevel
                        aiObj:CastSkill(target,skill,skill_level)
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
