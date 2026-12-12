--[[
	创建人：朱可为
	用途：炼狱挑战本-荒漠水塔
			 布鲁克策略 tid = 15490
	         布鲁克的透明怪 tid = 15497
			 被困的沙暴龙 tid = 15496
			 布鲁克召唤的沙漠刀兵 tid = 15499
			 布鲁克召唤的沙漠弓兵 tid = 15500
]]--
local boss_phase = 0 ---BOSS阶段
local boss_hp_checktime = 2 --- BOSS 血量检查时间间隔
local state_hprate = 0.75 --- BOSS 血量控制
local state_hprate2 = 0.5 --- BOSS 血量控制2
local state_hprate3 = 0.07 --- BOSS 血量控制3
local targetId = 0
local targetId_sha = 0
local targetPosx    ---定义龙车目标位置的三个坐标
local targetPosy
local targetPosz
local boss_state = 0
---创建技能表
local skills_list = {[1] = {id = 40, level = 1, cooldown = 1,  word = "快刀乱麻"},
                     [2] = {id = 41, level = 1, cooldown = 1, word = "大跳"},
                     [3] = {id = 42, level = 1, cooldown = 1, word = "逃跑"},
					 [4] = {id = 43, level = 1, cooldown = 1, word = "驱散逃跑"},
					 [5] = {id = 44, level = 1, cooldown = 1, word = "召唤小怪"},
					 [6] = {id = 45, level = 1, cooldown = 1, word = "嗑药"},
					 [7] = {id = 47, level = 1, cooldown = 1, word = "激励"},
					 [8] = {id = 48, level = 1, cooldown = 1, word = "嗑药自杀"},
					 [9] = {id = 49, level = 1, cooldown = 1, word = "真自杀"},
                    }
---创建位置表（逃跑用）
local pos_list = {[1] = {x = -1.207761, y = -3.897853, z = 72.40436},
                  [2] = {x = 0.6442714, y = -3.897853, z = 77.73441},
				  [3] = {x = 8.602716, y = -3.8978535, z = 82.10276},
				  [4] = {x = 14.55246, y = -3.897853, z = 80.09364},
                  [5] = {x = 18.29374, y = -3.897853, z = 72.3389},
				  [6] = {x = 14.3371, y = -3.897853, z = 64.13409},
				  [7] = {x = 8.493083, y = -3.8978536, z = 62.48285},
                  [8] = {x = 1.802275, y = -3.897853, z = 65.42844},
                 }

function Main(aiObj)
---主函数，在非战斗状态会被持续执行
     ---aiObj:Say("我是布鲁克！我在战斗外！",0)
	 local tid = aiObj:GetSelfTID()
	 if tid == 15490 then ---布鲁克
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
	     aiObj:RegisterNameID(20003)
	     ---aiObj:Say("我给自己起名20003",0)
		 aiObj:SetSceneData(1,0)
	     aiObj:SetSceneData(2,0)
	     aiObj:SetSceneData(3,0)
	     local off1,off2,off3,off4 = 0,0,0,0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
         while 1 == 1 do   ---循环检测场景参数
             if aiObj:GetSceneData(1) >= 10 and off1 == 0 then   ---与怪物交战后BOSS喊话
	             aiObj:Say(aiObj:GetString(146, 1),0,1) ---"杀了这些入侵者！还有那头该死的蜥蜴！"
			     off1 = 1
		     end
		     if aiObj:GetSceneData(2) >= 100 and aiObj:GetSceneData(2) < 200 and off2 == 0 then   ---怪物死亡10只以上BOSS喊话
			     aiObj:Say(aiObj:GetString(146, 2),0,1) ---"蠢货们！难道你们不知道刀刃在哪一面吗？"
			     aiObj:ActiveSpawner(145,true)
			     off2 = 1
			     elseif aiObj:GetSceneData(2) >= 170 and aiObj:GetSceneData(2) < 290 and off3 == 0 then   ---怪物死亡20只以上BOSS喊话
						 aiObj:Say(aiObj:GetString(146, 3),0,1) ---"如果你们还不离开这里，我就要亲自上场了！"
					     aiObj:ActiveSpawner(146,true)
					     off3 = 1
					     elseif aiObj:GetSceneData(2) >= 290 and off4 == 0 then   ---29只怪物全部死亡后BOSS喊话
								 aiObj:Say(aiObj:GetString(146, 4),0,1) ---"到此为止！让你们看看布鲁克的厉害！"
							     aiObj:ActiveSpawner(102,true) ---激活透明怪
							     aiObj:ActiveSpawner(110,true) ---激活进入战斗摄像机
							     off4 = 1
							     aiObj:SetSceneData(3,10) ---设置场景参数3为10，用来让透明怪给自己发消息
							     aiObj:CreateTimer(39,2, 1, true, 0)	--- 创建39号定时器（用于关闭进入战斗摄像机）
		     end
		     if off1 == 1 and  off2 == 1 and off3 == 1 and off4 == 1 then   ---全部开关都关闭后，关闭循环
		     ---aiObj:Say("循环停止！",0)
	             break
		     end
			 aiObj:Sleep(1)
         end
	 elseif tid == 17749 then ---布鲁克
	 aiObj:Say("aaaaaaaaaaaaa",0)
		if aiObj:GetInstanceDifficulty()>0 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
			skilllevel=2
		else
			skilllevel=1
		end
	     aiObj:RegisterNameID(20003)
	     ---aiObj:Say("我给自己起名20003",0)
		 aiObj:SetSceneData(1,0)
	     aiObj:SetSceneData(2,0)
	     aiObj:SetSceneData(3,0)
	     local off1,off2,off3,off4 = 0,0,0,0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
         while 1 == 1 do   ---循环检测场景参数
             if aiObj:GetSceneData(1) >= 10 and off1 == 0 then   ---与怪物交战后BOSS喊话
	             aiObj:Say(aiObj:GetString(146, 1),0,1) ---"杀了这些入侵者！还有那头该死的蜥蜴！"
			     off1 = 1
		     end
		     if aiObj:GetSceneData(2) >= 100 and aiObj:GetSceneData(2) < 200 and off2 == 0 then   ---怪物死亡10只以上BOSS喊话
			     aiObj:Say(aiObj:GetString(146, 2),0,1) ---"蠢货们！难道你们不知道刀刃在哪一面吗？"
			     aiObj:ActiveSpawner(145,true)
			     off2 = 1
			     elseif aiObj:GetSceneData(2) >= 170 and aiObj:GetSceneData(2) < 290 and off3 == 0 then   ---怪物死亡20只以上BOSS喊话
						 aiObj:Say(aiObj:GetString(146, 3),0,1) ---"如果你们还不离开这里，我就要亲自上场了！"
					     aiObj:ActiveSpawner(146,true)
					     off3 = 1
					     elseif aiObj:GetSceneData(2) >= 290 and off4 == 0 then   ---29只怪物全部死亡后BOSS喊话
								 aiObj:Say(aiObj:GetString(146, 4),0,1) ---"到此为止！让你们看看布鲁克的厉害！"
							     aiObj:ActiveSpawner(102,true) ---激活透明怪
							     aiObj:ActiveSpawner(110,true) ---激活进入战斗摄像机
							     off4 = 1
							     aiObj:SetSceneData(3,10) ---设置场景参数3为10，用来让透明怪给自己发消息
							     aiObj:CreateTimer(39,2, 1, true, 0)	--- 创建39号定时器（用于关闭进入战斗摄像机）
		     end
		     if off1 == 1 and  off2 == 1 and off3 == 1 and off4 == 1 then   ---全部开关都关闭后，关闭循环
		     ---aiObj:Say("循环停止！",0)
	             break
		     end
			 aiObj:Sleep(1)
		end
	 elseif tid == 15497 then  ---布鲁克透明怪
			 local off5 = 0   ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
             while 2 == 2 do   ---循环检测场景参数
			 ---aiObj:Say("透明怪循环",0)
	         ---aiObj:Say("data=" .. aiObj:GetInstanceData(3),0)
				 if aiObj:GetSceneData(3) >= 10 and off5 == 0 then   ---场景参数为3时，准备给布鲁克发消息，让其冲锋自己
	                 ---aiObj:Say("透明怪接收到场景参数了！",0)
					 aiObj:CreateTimer(40,2, 1, true, 0)  ---创建40号定时器（用来向布鲁克发送消息）
			         off5 = 1
			         break
		         end
		         aiObj:Sleep(1)
             end
	 elseif tid == 15496 then   ---沙暴龙
	         aiObj:RegisterNameID(20008)
	 end
end

function Battle(aiObj)
---战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
---aiObj:Say("我进战斗啦！",0)
     local tid = aiObj:GetSelfTID()
	 if tid == 15490 then  ---布鲁克
         aiObj:Say("$dialog758",1,0)
		 aiObj:SetSceneData(4,0)
         ---进入P1阶段
         if targetId == 0 then
             targetId = aiObj:TargetFirst()
             if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
             aiObj:SetPortraitInfo(targetId, 1.0)
             else
             targetId = 0
             end
         end
		 if targetId ~= 0 then
		     boss_phase = 1
             aiObj:CreateTimer(1, boss_hp_checktime, 0, true, 0)	--- 创建1号定时器(用于 BOSS 血量检查定时器）
		     aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的普攻1）
         end
	 end
	 if tid == 17749 then  ---布鲁克
         aiObj:Say("$dialog758",1,0)
		 aiObj:SetSceneData(4,0)
         ---进入P1阶段
         if targetId == 0 then
             targetId = aiObj:TargetFirst()
             if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
             aiObj:SetPortraitInfo(targetId, 1.0)
             else
             targetId = 0
             end
         end
		 if targetId ~= 0 then
		     boss_phase = 1
             aiObj:CreateTimer(1, boss_hp_checktime, 0, true, 0)	--- 创建1号定时器(用于 BOSS 血量检查定时器）
		     aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的普攻1）
         end
	 end
	 if tid == 15496 then  ---沙暴龙
		     aiObj:CreateTimer(41,1, 1, true, 0)	--- 创建41号定时器（用于释放钻入）
	 end
	 if tid == 15499 then  ---沙漠刀兵
	     aiObj:ModifySceneData(1,10)
         if targetId == 0 then
             targetId = aiObj:TargetFirst()
			 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                 aiObj:SetPortraitInfo(targetId, 1.0)
             else
                 targetId = 0
             end
		 end
	     if targetId ~= 0 then
		     aiObj:CreateTimer(45,3, 1, true, 0)	--- 创建42号定时器（用于释放扇形攻击）
		     aiObj:CreateTimer(46,1, 0, true, 0)	--- 创建43号定时器（用于检测消失）
         end
	 end
	 if tid == 15500 then  ---沙漠弓兵
	     if targetId == 0 then
             targetId = aiObj:TargetFirst()
             if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                 aiObj:SetPortraitInfo(targetId, 1.0)
             else
                 targetId = 0
             end
         end
	     if targetId ~= 0 then
		     aiObj:CreateTimer(48,1, 0, true, 0)	--- 创建44号定时器（用于检测消失）
         end
	 end
	 	 if tid == 17753 then  ---沙漠刀兵
	     aiObj:ModifySceneData(1,10)
         if targetId == 0 then
             targetId = aiObj:TargetFirst()
			 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                 aiObj:SetPortraitInfo(targetId, 1.0)
             else
                 targetId = 0
             end
		 end
	     if targetId ~= 0 then
		     aiObj:CreateTimer(45,3, 1, true, 0)	--- 创建42号定时器（用于释放扇形攻击）
		     aiObj:CreateTimer(46,1, 0, true, 0)	--- 创建43号定时器（用于检测消失）
         end
	 end
	 if tid == 17754 then  ---沙漠弓兵
	     if targetId == 0 then
             targetId = aiObj:TargetFirst()
             if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                 aiObj:SetPortraitInfo(targetId, 1.0)
             else
                 targetId = 0
             end
         end
	     if targetId ~= 0 then
		     aiObj:CreateTimer(48,1, 0, true, 0)	--- 创建44号定时器（用于检测消失）
         end
	 end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
         if timerid == 1 then
			 local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
             local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
		     if boss_hprate >= state_hprate and boss_phase == 2 then
		    boss_phase = 1
			aiObj:ClearAITask()
			aiObj:RemoveTimer(10)	--- 停止使用P2的逃跑1
			aiObj:RemoveTimer(11)	--- 停止使用P2的招怪1
			aiObj:RemoveTimer(12)	--- 停止使用P2的逃跑2
			aiObj:RemoveTimer(13)	--- 停止使用P2的招怪2
			aiObj:RemoveTimer(14)	--- 停止使用P2的逃跑3
            aiObj:RemoveTimer(15)	--- 停止使用P2普攻1
			aiObj:RemoveTimer(16)	--- 停止使用P2的嗑药
			aiObj:RemoveTimer(17)	--- 停止使用P2的普攻2
			aiObj:RemoveTimer(18)	--- 停止使用P2的快刀乱麻
			aiObj:RemoveTimer(19)	--- 停止P2的三连大跳计时
			aiObj:RemoveTimer(20)	--- 停止使用P2的三连大跳
			aiObj:RemoveTimer(21)	--- 停止使用P2的普攻3
			boss_state =0 ---BOSS恢复正常状态
            aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的普攻1）
		     end
		     if boss_hprate >= state_hprate and boss_phase == 3 then
		    boss_phase = 1
			aiObj:ClearAITask()
			aiObj:RemoveTimer(22)	--- 停止使用P3的逃跑1
			aiObj:RemoveTimer(23)	--- 停止使用P3的招怪1
			aiObj:RemoveTimer(24)	--- 停止使用P3的逃跑2
			aiObj:RemoveTimer(25)	--- 停止使用P3的招怪2
			aiObj:RemoveTimer(26)	--- 停止使用P3的逃跑3
            aiObj:RemoveTimer(27)	--- 停止使用P3普攻1
			aiObj:RemoveTimer(28)	--- 停止使用P3的嗑药
			aiObj:RemoveTimer(29)	--- 停止使用P3的普攻2
			aiObj:RemoveTimer(30)	--- 停止使用P3的快刀乱麻
			aiObj:RemoveTimer(31)	--- 停止P3的三连大跳计时
			aiObj:RemoveTimer(32)	--- 停止使用P3的三连大跳
			aiObj:RemoveTimer(33)	--- 停止使用P3的普攻3
			boss_state =0 ---BOSS恢复正常状态
            aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的普攻1）
		     end
             if boss_hprate <= state_hprate and boss_phase == 1 then ---BOSS血量低于70%后转为P2阶段
            boss_phase = 2
            aiObj:ClearAITask()
			---aiObj:Say("我进入P2啦！",0)
            aiObj:RemoveTimer(2)	--- 停止使用P1的普攻1
			aiObj:RemoveTimer(3)	--- 停止使用P1的三连普攻1
			aiObj:RemoveTimer(4)	--- 停止使用P1的快刀乱麻
			aiObj:RemoveTimer(5)	--- 停止使用P1的普攻2
			aiObj:RemoveTimer(6)	--- 停止使用P1的二连普攻2
			aiObj:RemoveTimer(7)	--- 停止使用P1的大跳1
			aiObj:RemoveTimer(8)	--- 停止使用P1的大跳2
			aiObj:RemoveTimer(9)	--- 停止使用P1的返回定时器2
			boss_state =0 ---BOSS恢复正常状态
            aiObj:CreateTimer(10,2, 1, true, 0)	--- 创建10号定时器（用于P2阶段逃跑1）
             end
		     if boss_hprate <= state_hprate2 and boss_phase == 2 then ---BOSS血量低于40%后转为P3阶段
		    boss_phase = 3
            aiObj:ClearAITask()
			---aiObj:Say("我进入P3啦！",0)
			aiObj:RemoveTimer(10)	--- 停止使用P2的逃跑1
			aiObj:RemoveTimer(11)	--- 停止使用P2的招怪1
			aiObj:RemoveTimer(12)	--- 停止使用P2的逃跑2
			aiObj:RemoveTimer(13)	--- 停止使用P2的招怪2
			aiObj:RemoveTimer(14)	--- 停止使用P2的逃跑3
            aiObj:RemoveTimer(15)	--- 停止使用P2普攻1
			aiObj:RemoveTimer(16)	--- 停止使用P2的嗑药
			aiObj:RemoveTimer(17)	--- 停止使用P2的普攻2
			aiObj:RemoveTimer(18)	--- 停止使用P2的快刀乱麻
			aiObj:RemoveTimer(19)	--- 停止P2的三连大跳计时
			aiObj:RemoveTimer(20)	--- 停止使用P2的三连大跳
			aiObj:RemoveTimer(21)	--- 停止使用P2的普攻3
			boss_state =0 ---BOSS恢复正常状态
			aiObj:CreateTimer(22,2, 1, true, 0)	--- 创建22号定时器（用于P3阶段逃跑1）
		     end
         end
	     if timerid == 2 then
			---aiObj:Say("定时器2到了，看我大刀！！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 92
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(3,3, 3, true, 0)	--- 创建3号定时器（用于P1阶段的三连普攻1）
			aiObj:CreateTimer(4,12, 1, true, 0)	--- 创建4号定时器（用于P1阶段的快刀乱麻）
	     end
		 if timerid == 3 then
			---aiObj:Say("定时器3到了，看我大刀！！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 92
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
	     end
	     if timerid == 4 then
			---aiObj:Say("定时器4到了，快刀斩乱麻！",0)
			aiObj:ClearAITask()
                if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 40
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
                end
			aiObj:CreateTimer(5,10, 1, true, 0)	--- 创建5号定时器（用于P1阶段的普攻2）
        end
		if timerid == 5 then
			---aiObj:Say("定时器5到了，看我大刀！！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 92
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(6,3, 2, true, 0)	--- 创建6号定时器（用于P1阶段的二连普攻2）
			aiObj:CreateTimer(7,9, 1, true, 0)	--- 创建7号定时器（用于P1阶段的大跳）
        end
		if timerid == 6 then
			---aiObj:Say("定时器6到了，看我大刀！！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 92
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
        end
		if timerid == 7 then
			---aiObj:Say("定时器7到了，对最远的人大跳！",0)
			if aiObj:TargetFar() ~= ffffffffffffffff then
                        local target = aiObj:TargetFar()
                        local skill = 41
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(8,5, 1, true, 0)	--- 创建8号定时器（用于P1阶段的大跳2）
        end
		if timerid == 8 then
			---aiObj:Say("定时器8到了，对最远的人大跳！",0)
			if aiObj:TargetFar() ~= ffffffffffffffff then
                        local target = aiObj:TargetFar()
                        local skill = 41
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(9,5, 1, true, 0)	--- 创建9号定时器（用于P1阶段返回定时器2）
        end
		if timerid == 9 then
			---aiObj:Say("定时器9到了，返回定时器2！",0)
			aiObj:CreateTimer(2,1, 1, true, 0)	--- 创建2号定时器（用于释放P1阶段的普攻1）
        end
		if timerid == 10 then
			---aiObj:Say("定时器10到了，要逃跑了哦！",0)
			aiObj:ClearAITask()
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 42
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						---aiObj:Say("42加上了！",0)
            end
			local maxJuLi = 0   ---定义最大距离
			for i = 1,8 do      ---for循环一次检测位置表中的8组坐标
				local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
				---local TargetJuLi = math.abs((pos_list[i].x*pos_list[i].x+pos_list[i].y*pos_list[i].y+pos_list[i].z*pos_list[i].z)-(x*x+y*y+z*z) )   ---计算为指标中的点与BOSS的距离
				local TargetJuLi = math.abs((pos_list[i].x-x)*(pos_list[i].x-x)+(pos_list[i].z-z)*(pos_list[i].z-z) )   ---计算为指标中的点与BOSS的距离
				if TargetJuLi >= maxJuLi then
				    maxJuLi = TargetJuLi
					targetPosx,targetPosy,targetPosz = pos_list[i].x,pos_list[i].y,pos_list[i].z   ---距离最远的点被赋值为逃跑的目标
				end
			end
			---aiObj:Say("目标点x="..targetPosx.."Y ="..targetPosy.."Z="..targetPosz,0)
			boss_state = 1 ---BOSS进入逃跑状态
			aiObj:AddMoveTask(targetPosx,targetPosy,targetPosz)
			aiObj:Say(aiObj:GetString(146, 5),0,1) ---"不！不要再打布鲁克了！！"
            ---aiObj:CreateTimer(2,8, 1, true, 0)	--- 创建2号定时器（用于走路1）
			aiObj:CreateTimer(11,2, 1, true, 0)	--- 创建11号定时器（用于P2阶段招怪1）
        end
		if timerid == 11 then
			aiObj:Say("timer11 come",0)
			boss_state = 0 ---BOSS恢复正常状态
			---aiObj:CreateMob(123,0,0,0,0, 5) --在身边召唤怪物npc包
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 驱散逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 43
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:Say("summon1",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then  --- 使用技能召唤激励小弟
                        local target = aiObj:TargetFirst()
                        local skill = 47
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say(aiObj:GetString(146, 6),0,1) ---"都给我出来！快来帮我！"
            end
			aiObj:CreateTimer(12,7, 1, true, 0)	--- 创建12号定时器（用于P2阶段逃跑2）
        end
		if timerid == 12 then
			aiObj:Say("timer12 come",0)
			aiObj:ClearAITask()
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 42
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			local maxJuLi = 0   ---定义最大距离
			for i = 1,8 do      ---for循环一次检测位置表中的8组坐标
				local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
				---local TargetJuLi = math.abs((pos_list[i].x*pos_list[i].x+pos_list[i].y*pos_list[i].y+pos_list[i].z*pos_list[i].z)-(x*x+y*y+z*z) )   ---计算为指标中的点与BOSS的距离
				local TargetJuLi = math.abs((pos_list[i].x-x)*(pos_list[i].x-x)+(pos_list[i].z-z)*(pos_list[i].z-z) )   ---计算为指标中的点与BOSS的距离
				if TargetJuLi >= maxJuLi then
				    maxJuLi = TargetJuLi
					targetPosx,targetPosy,targetPosz = pos_list[i].x,pos_list[i].y,pos_list[i].z   ---距离最远的点被赋值为逃跑的目标
				end
			end
			---aiObj:Say("目标点x="..targetPosx.."Y ="..targetPosy.."Z="..targetPosz,0)
			aiObj:AddMoveTask(targetPosx,targetPosy,targetPosz)
			aiObj:Say(aiObj:GetString(146, 7),0,1) ---"你们这些家伙到哪去了？"
			boss_state = 1 ---BOSS进入逃跑状态
			aiObj:CreateTimer(13,2, 1, true, 0)	--- 创建13号定时器（用于P2阶段招怪2）
			aiObj:Say("timer13 create",0)
        end
		if timerid == 13 then
		aiObj:Say( time13, 0)--说一句话
			---aiObj:Say("定时器13到了，小的们，快来帮我！",0)
			boss_state = 0 ---BOSS恢复正常状态
			---aiObj:CreateMob(123,0,0,0,0, 5) --在身边召唤怪物npc包
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 驱散逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 43
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:Say("skill43 over",0)
			aiObj:Say( skill43over, 0)--说一句话
			if aiObj:TargetFirst() ~= ffffffffffffffff then  --- 使用技能召唤激励小弟
                        local target = aiObj:TargetFirst()
                        local skill = 47
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say(aiObj:GetString(146, 8),0,1) ---"都给我出来！快来帮我！"
						---aiObj:Say("47加上了！",0)
            end
			aiObj:Say("summon2",0)
			aiObj:CreateTimer(15,2, 1, true, 0)	--- 创建14号定时器（用于停止P2阶段逃跑2）
			aiObj:Say("timer15 create",0)
        end
		---if timerid == 14 then
        ---end
		if timerid == 15 then
			---aiObj:Say("定时器15到了，看我大刀！！",0)
			boss_state = 0 ---BOSS恢复正常状态
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 驱散逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 43
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(16,2, 1, true, 0)	--- 创建16号定时器（用于P2阶段的嗑药）
        end
		if timerid == 16 then
			---aiObj:Say("定时器16到了，布鲁克有药吃！！",0)
			if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 45
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say("$dialog759",1,0)
            end
			aiObj:CreateTimer(17,6, 1, true, 0)	--- 创建17号定时器（用于P2阶段的普攻2）
        end
		if timerid == 17 then
			---aiObj:Say("定时器17到了，看我大刀！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 92
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(18,4, 1, true, 0)	--- 创建18号定时器（用于P2阶段的快刀乱麻）
        end
		if timerid == 18 then
			---aiObj:Say("定时器18到了，快刀斩乱麻！",0)
			aiObj:ClearAITask()
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 40
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(19,7, 1, true, 0)	--- 创建19号定时器（用于P2阶段的三连大跳计时）
        end
		if timerid == 19 then
			---aiObj:Say("定时器19到了，三连大跳预备！",0)
			aiObj:CreateTimer(20,4, 3, true, 0)	--- 创建20号定时器（用于P2阶段的三连大跳）
			aiObj:CreateTimer(21,15, 1, true, 0)	--- 创建21号定时器（用于P2阶段的普攻3）
        end
		if timerid == 20 then
			---aiObj:Say("定时器19到了，向最远的敌人大跳！",0)
			if aiObj:TargetFar() ~= ffffffffffffffff then
                        local target = aiObj:TargetFar()
                        local skill = 41
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
        end
		if timerid == 21 then
			---aiObj:Say("定时器21到了，看我大刀！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 92
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(17,4, 1, true, 0)	--- 创建17号定时器（用于P2阶段的普攻2）
        end
		if timerid == 22 then
			---aiObj:Say("定时器22到了，要逃跑了哦！",0)
			aiObj:ClearAITask()
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 42
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			local maxJuLi = 0   ---定义最大距离
			for i = 1,8 do      ---for循环一次检测位置表中的8组坐标
				local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
				---local TargetJuLi = math.abs((pos_list[i].x*pos_list[i].x+pos_list[i].y*pos_list[i].y+pos_list[i].z*pos_list[i].z)-(x*x+y*y+z*z) )   ---计算为指标中的点与BOSS的距离
				local TargetJuLi = math.abs((pos_list[i].x-x)*(pos_list[i].x-x)+(pos_list[i].z-z)*(pos_list[i].z-z) )   ---计算为指标中的点与BOSS的距离
				if TargetJuLi >= maxJuLi then
				    maxJuLi = TargetJuLi
					targetPosx,targetPosy,targetPosz = pos_list[i].x,pos_list[i].y,pos_list[i].z   ---距离最远的点被赋值为逃跑的目标
				end
			end
			---aiObj:Say("目标点x="..targetPosx.."Y ="..targetPosy.."Z="..targetPosz,0)
			aiObj:AddMoveTask(targetPosx,targetPosy,targetPosz)
			aiObj:Say(aiObj:GetString(146, 9),0,1) ---"快别打了！！"
			boss_state = 1 ---BOSS进入逃跑状态
			aiObj:CreateTimer(23,2, 1, true, 0)	--- 创建23号定时器（用于P3阶段招怪1）
        end
		if timerid == 23 then
			---aiObj:Say("定时器23到了，小的们，快来帮我！",0)
			---aiObj:CreateMob(123,0,0,0,0, 5) --在身边召唤怪物npc包
			boss_state = 0 ---BOSS恢复正常状态
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 驱散逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 43
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			if aiObj:TargetFirst() ~= ffffffffffffffff then  --- 使用技能召唤激励小弟
                        local target = aiObj:TargetFirst()
                        local skill = 47
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say(aiObj:GetString(146, 6),0,1) ---"都给我出来！快来帮我！"
						---aiObj:Say("47加上了！",0)
            end
			aiObj:CreateTimer(24,7, 1, true, 0)	--- 创建24号定时器（用于P3阶段逃跑2）
        end
		if timerid == 24 then
			---aiObj:Say("定时器24到了，要逃跑了哦！",0)
			aiObj:ClearAITask()
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己加上逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 42
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			local maxJuLi = 0   ---定义最大距离
			for i = 1,8 do      ---for循环一次检测位置表中的8组坐标
				local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
				---local TargetJuLi = math.abs((pos_list[i].x*pos_list[i].x+pos_list[i].y*pos_list[i].y+pos_list[i].z*pos_list[i].z)-(x*x+y*y+z*z) )   ---计算为指标中的点与BOSS的距离
				local TargetJuLi = math.abs((pos_list[i].x-x)*(pos_list[i].x-x)+(pos_list[i].z-z)*(pos_list[i].z-z) )   ---计算为指标中的点与BOSS的距离
				if TargetJuLi >= maxJuLi then
				    maxJuLi = TargetJuLi
					targetPosx,targetPosy,targetPosz = pos_list[i].x,pos_list[i].y,pos_list[i].z   ---距离最远的点被赋值为逃跑的目标
				end
			end
			---aiObj:Say("目标点x="..targetPosx.."Y ="..targetPosy.."Z="..targetPosz,0)
			aiObj:AddMoveTask(targetPosx,targetPosy,targetPosz)
			aiObj:Say(aiObj:GetString(146, 11),0,1) ---"布鲁克好疼啊！布鲁克要死啦！"
			boss_state = 1 ---BOSS进入逃跑状态
			aiObj:CreateTimer(25,2, 1, true, 0)	--- 创建25号定时器（用于P3阶段招怪2）
        end
		if timerid == 25 then
			---aiObj:Say("定时器25到了，小的们，快来帮我！",0)
			boss_state = 0 ---BOSS恢复正常状态
			---aiObj:CreateMob(123,0,0,0,0, 5) --在身边召唤怪物npc包
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 驱散逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 43
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			if aiObj:TargetFirst() ~= ffffffffffffffff then  --- 使用技能召唤激励小弟
                        local target = aiObj:TargetFirst()
                        local skill = 47
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say(aiObj:GetString(146, 8),0,1) ---"都给我出来！快来帮我！"
						---aiObj:Say("47加上了！",0)
            end
			aiObj:CreateTimer(27,2, 1, true, 0)	--- 创建26号定时器（用于停止阶段返逃跑）
        end
		---if timerid == 26 then
        ---end
		if timerid == 27 then
			---aiObj:Say("定时器27到了，看我大刀！！",0)
			boss_state = 0 ---BOSS恢复正常状态
			if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 驱散逃跑状态
                        local target = aiObj:GetSelfID()
                        local skill = 43
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(28,2, 1, true, 0)	--- 创建28号定时器（用于P3阶段的嗑药）
        end
		if timerid == 28 then
			---aiObj:Say("定时器28到了，布鲁克有药吃！！",0)
			if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 45
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say("$dialog759",1,0)
            end
			aiObj:CreateTimer(29,6, 1, true, 0)	--- 创建29号定时器（用于P3阶段的普攻2）
        end
		if timerid == 29 then
			---aiObj:Say("定时器29到了，看我大刀！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 3
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(30,3, 1, true, 0)	--- 创建30号定时器（用于P3阶段的快刀乱麻）
        end
		if timerid == 30 then
			---aiObj:Say("定时器30到了，快刀斩乱麻！",0)
			aiObj:ClearAITask()
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 40
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(31,7, 1, true, 0)	--- 创建31号定时器（用于P3阶段的三连大跳计时）
        end
		if timerid == 31 then
			---aiObj:Say("定时器31到了，三连大跳预备！",0)
			aiObj:CreateTimer(32,4, 3, true, 0)	--- 创建32号定时器（用于P3阶段的三连大跳）
			aiObj:CreateTimer(33,15, 1, true, 0)	--- 创建33号定时器（用于P3阶段的普攻3）
        end
		if timerid == 32 then
			---aiObj:Say("定时器32到了，向最远的敌人大跳！",0)
			if aiObj:TargetFar() ~= ffffffffffffffff then
                        local target = aiObj:TargetFar()
                        local skill = 41
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
        end
		if timerid == 33 then
			---aiObj:Say("定时器33到了，看我大刀！",0)
			if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 3
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(29,4, 1, true, 0)	--- 创建29号定时器（用于P3阶段的普攻2）
        end
		if timerid == 34 then
			---aiObj:Say("定时器34到了，我嗑药给你看！",0)
			if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 48
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(35,4, 1, true, 0)	--- 创建35号定时器（用于P4阶段自杀前喊话）
        end
		if timerid == 35 then
			aiObj:Say(aiObj:GetString(146, 11),0,1) ---"唔?好难受...不！布鲁克吃错药了！！...呜哇...呃...布鲁克还不想...死..."
			if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 82
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
			aiObj:CreateTimer(36,4, 1, true, 0)	--- 创建36号定时器（用于P4阶段自杀前喊话）
        end
		if timerid == 36 then
			---aiObj:Say("定时器36到了，自杀！",0)
            if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 49
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
            end
        end
		if timerid == 37 then
			aiObj:ChangePath(10112, 0, 0)
			aiObj:CreateTimer(38,3, 1, true, 0)	--- 创建38号定时器（用于改变阵营）
        end
		if timerid == 38 then
			aiObj:ChangeFaction(9)
        end
		if timerid == 39 then
			aiObj:ActiveSpawner(110,false)
        end
		if timerid == 40 then
         local BrukeId=aiObj:QueryByName(20003)		--根据一个名字查询到对象ID
			     aiObj:SendScriptEvent(BrukeId, 1, 1)
			     ---aiObj:Say("我发消息给布鲁克啦！",0)
		end
		if timerid == 41 then
             aiObj:ClearAITask()
		     if aiObj:GetSelfID() ~= ffffffffffffffff then
						local target = aiObj:GetSelfID()
                        local skill = 247
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
		     end
			aiObj:CreateTimer(42,12, 1, true, 0)	--- 创建42号定时器（用于释放钻出）
	    end
	    if timerid == 42 then
		 ---aiObj:Say("42号定时器到了",0,1)
             ---aiObj:ClearAITask()
			 ---if aiObj:TargetFirst() ~= ffffffffffffffff then  ---杀人技能
                        ---local target = aiObj:TargetFirst()
                        ---local skill =247
                        ---local skill_level =1
                        ---aiObj:CastSkill(target, skill, skill_level)
			 ---end
		     aiObj:CreateTimer(43,1, 1, true, 0)	--- 创建43号定时器（用于给场景参数2增加10）
		     aiObj:CreateTimer(44,1, 1, true, 0)	--- 创建44号定时器（用于自消失）
	     end
	     if timerid == 43 then
	         ---aiObj:Say("沙暴龙让场景参数2+10",0)
		     aiObj:ModifySceneData(2,10)
	     end
	     if timerid == 44 then
	         aiObj:ClearAITask()
			 aiObj:SelfDisappear()
	     end
		 if timerid == 45 then
         if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill =39
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
			 end
		     aiObj:CreateTimer(47,8, 0, true, 0)	--- 创建47号定时器（用于释放扇形攻击）
	     end
	     if timerid == 46 then
             if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill =39
                        local skill_level =1
                        aiObj:CastSkill(target, skill, skill_level)
		     end
	     end
	     if timerid == 47 then
	         if aiObj:GetSceneData(4) == 10 then
		         aiObj:SelfDisappear()
	         end
	     end
		 if timerid == 48 then
	         if aiObj:GetSceneData(4) == 10 then
		         aiObj:SelfDisappear()
	         end
	     end
end
function OnDeath(aiObj,idAttacker)
---当AI对象死亡时会被调用
     local tid = aiObj:GetSelfTID()
     if tid == 15490 then ---布鲁克
         aiObj:SetSceneData(4,10)
	     ---aiObj:Say("我死啦！",0)
         ---aiObj:ActiveSpawner(111,true) ---激活死亡摄像机
	 end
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

function OnScriptEvent(aiObj, who, param1, param2)
--[[当其他NPC给此对象发送策略时调用
玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为。
who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。
]]--
     local tid = aiObj:GetSelfTID()
	 if tid == 15490 then ---布鲁克
	     if param1==1 and param2 ==1  then   ---接收到消息后，对布鲁克透明怪使用大跳
			 ---aiObj:Say("布鲁克收到消息了！",0)
		     if who ~= ffffffffffffffff then
			     local target = who
			     local skill = 41
			     local skill_level =1
                 aiObj:CastSkill(target, skill, skill_level)
			     ---aiObj:Say("布鲁克对透明怪放技能了！",0)
		     end
		     aiObj:CreateTimer(37,5, 1, true, 0)	--- 创建37号定时器（用于走路径）
	     end
	 end
		 if tid == 17749 then ---布鲁克
	     if param1==1 and param2 ==1  then   ---接收到消息后，对布鲁克透明怪使用大跳
			 ---aiObj:Say("布鲁克收到消息了！",0)
		     if who ~= ffffffffffffffff then
			     local target = who
			     local skill = 41
			     local skill_level =1
                 aiObj:CastSkill(target, skill, skill_level)
			     ---aiObj:Say("布鲁克对透明怪放技能了！",0)
		     end
		     aiObj:CreateTimer(37,5, 1, true, 0)	--- 创建37号定时器（用于走路径）
	     end
	 end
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
