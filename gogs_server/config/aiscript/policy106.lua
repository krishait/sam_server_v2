--[[
	创建人：我是西瓜小太郎
	用途：雨中训练营-影煌2 tid = 1101
             雨中训练营释放旋风的怪 tid = 1127
			 魔化凯文 tid = 2570
			 透明怪释放灵魂 tid = 1146
			 重伤2的艾丽卡 tid = 1513
			 主线副本_雨中训练营__释放黑圈的影煌 tid = 1097
			 主线副本_雨中训练营_黑衣人 tid = 2361
			 魔化前的凯文 tid = 1460
			 前两场考试的凯文 tid = 1082
]]--




--创建技能列表

-- 创建位置列表
--local pos_list = {[1] = {x = -59.94, y = -0.79, z = 191.12},--创建位置列表
--						[2] = {x = -76.85, y = -0.79, z = 209.96},
--						[3] = {x = -85.02, y = -0.79, z = 168.78},
--						}
local skillgoing = false
local state = 0
local off1 =0 ---决战影煌
local off2 = 0  ---魔化前走路的凯文
local off3 = 0  ---决战影煌断线处理
local targetId = 0
function Main (aiObj) --战斗外
     local tid = aiObj:GetSelfTID()
	 if tid == 1101 then ---决战影煌
         aiObj:SetSceneData(11,0)  ---用于完成任务
		 aiObj:SetSceneData(12,0)  ---用于断线处理
         aiObj:SetSceneData(99,0)  ---用判断飞行
         aiObj:CreateTimer(1,8, 0, false, 0)	--- 释放技能1
		 -- aiObj:CreateTimer(1, 1 , 1, true, 0)	--- 用于检查死亡数量的计时器
         -- aiObj:CreateTimer(1, 14 , 1, true, 0)	--- 用于检查死亡数量的计时器
         while 1 == 1 do   ---循环检测场景参数
			 if aiObj:GetSceneData(99) >= 2 and off1 == 0 then
		         aiObj:SetForbidBeSelected(0)	---设置是否能被选中
		         aiObj:CreateTimer(4,23, 1, false, 0)	--- 创建4号定时器（用于走路径）
			     off1 = 1
		     end
		     if off1 == 1 then   ---全部开关都关闭后，关闭循环
			     break
		     end
			 aiObj:Sleep(1)
	     end
		 while 2 == 2 do   ---循环检测场景参数
			 if aiObj:GetSceneData(12) >= 0 and state == 1 and off3 == 0 then
			     aiObj:CameraLockLook(1,1101,0)
		         aiObj:SetForbidBeSelected(0)	---设置是否能被选中
		         aiObj:CreateTimer(4,23, 1, false, 0)	--- 创建4号定时器（用于走路径）
				 state = 2
			     aiObj:ClearAITask()
                 aiObj:RemoveTimer(1)
			     aiObj:RemoveTimer(3)
			     aiObj:SetSceneData(11,10)  ---用来完成主任务
			     aiObj:ChangeFaction(1)
			     aiObj:CreateTimer(5,1, 1, false, 0)
			     off3 = 1
		     end
		     if off3 == 1 then   ---全部开关都关闭后，关闭循环
			     break
		     end
			 aiObj:Sleep(1)
	     end
	 elseif tid == 2570 then ---魔化凯文
			 aiObj:SetSceneData(6,0)  ---控制判断任务上身
	         aiObj:SetSceneData(7,0)  ---控制判断任务失败
	         aiObj:SetSceneData(8,0)  ---用于完成主任务
			 aiObj:SetSceneData(9,0)  ---用于自杀
	         aiObj:Say(aiObj:GetString(106,1),1) ---"我好难受，这就是所谓的“魔化”吗？"
			 aiObj:CreateTimer(8,5, 1, true, 0)	--- 创建8号定时器（用于改变阵营）
	         ---aiObj:CreateTimer(9,6, 1, true, 0)	--- 创建9号定时器（用于说话1）
	         aiObj:CreateTimer(10,1, 1, true, 0)	--- 创建10号定时器（用于释放魔化）
	 elseif tid == 1146 then ---灵魂
	         aiObj:CreateTimer(16,1, 1, true, 0)	--- 创建16号定时器（用于释放灵魂1）
	 elseif tid == 1513 then ---重伤艾丽卡
	         aiObj:CreateTimer(18,1, 1, true, 0)	--- 创建18号定时器（用于摆动作）
	 elseif tid == 1097 then ---初战影煌
	         ---aiObj:CameraLockLook(1,1097,10)
             aiObj:SetSceneData(4,0)
             aiObj:SetSceneData(5,0)
	 elseif tid == 2361 then ---黑衣人
	         aiObj:CreateTimer(21,10, 1, true, 0)	--- 创建21号定时器（用于激活影煌）
             aiObj:SetSceneData(6,0)
	 elseif tid == 1460 then ---魔化前凯文
	         aiObj:SetSceneData(2,0)
	         local off2 = 0  ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
             while 2 == 2 do   ---循环检测场景参数
				 if aiObj:GetSceneData(2) >= 10 and off2 == 0 then
			         aiObj:Say(aiObj:GetString(106,2),1,ture) ---"我，我好难受。我的身体怎么了？"
                     ---aiObj:CreateTimer(1,1, 1, true, 0)	--- 创建1号定时器（用于释放魔化）
                     aiObj:CreateTimer(22,4, 1, true, 0)	--- 创建2号定时器（用于走路1）
                     aiObj:CreateTimer(27,90, 1, false, 0)	--- 创建7号定时器（用于自消失）
			         aiObj:CreateTimer(28,1, 1, true, 0)	--- 创建8号定时器（用于释放魔化）
                     off2 = 1
		         end
		         if off2 == 1 then   ---全部开关都关闭后，关闭循环
			         break
		         end
				 aiObj:Sleep(1)
             end
	 end
end

function Battle(aiObj) --战斗主函数
     local tid = aiObj:GetSelfTID()
	 if tid == 1101 then ---决战影煌
         aiObj:RemoveTimer(1)--终止战斗外落雷
         aiObj:CreateTimer(2,1,0, true, 0)	--- 心跳定时器
         skillgoing = false
	 elseif tid == 1127 then ---旋风
			 if targetId == 0 then
				 targetId = aiObj:TargetFirst()
				 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                     aiObj:SetPortraitInfo(targetId, 1.0)
                 else
				     targetId = 0
                 end
             end
         aiObj:CreateTimer(6,1, 1, true, 0)	--- 创建6号定时器（用于释放第一次旋风）
	 elseif tid == 2570 then ---魔化凯文
	         if targetId == 0 then
		         targetId = aiObj:TargetFirst()
		         if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
			         aiObj:SetPortraitInfo(targetId, 1.0)
				 else
			         targetId = 0
		         end
	         end
	         --进入战斗释放蓄力斩
	         if aiObj:TargetFirst() ~= ffffffffffffffff then
	             aiObj:Say("$dialog701",1,0)
		         local target = aiObj:TargetFirst()
		         local skill = 408
		         local skill_level = 1
		         aiObj:CastSkill(target, skill, skill_level)
	         end
	         aiObj:CreateTimer(11,5,1, true, 0)	--- 创建11号定时器（用于任务判断1）
	         aiObj:CreateTimer(12,10, 1, true, 0)	--- 创建12号定时器（第二次释放蓄力斩）
	         aiObj:CreateTimer(13,4, 1, true, 0)
			 while 1 == 1 do   ---循环检测场景参数
		         if aiObj:GetSceneData(9) >= 10 and off1 == 0 then
			         off1 = 1
		         end
		         if off1 == 1 then   ---全部开关都关闭后，关闭循环
					 break
		         end
		         aiObj:Sleep(1)
	         end
	 elseif tid == 1097 then ---初战影煌
			 ---aiObj:CameraLockLook(1,1097,10)
			 if targetId == 0 then
                 argetId = aiObj:TargetFirst()
                 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                     aiObj:SetPortraitInfo(targetId, 1.0)
                 else
				 targetId = 0
                 end
             end
	         aiObj:CreateTimer(19,2,1, true, 0)	--- 用于飞行释放黑圈
	 elseif tid == 1460 then ---魔化前凯文
			 if targetId == 0 then
				 targetId = aiObj:TargetFirst()
				 if targetId ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetId) then
                     aiObj:SetPortraitInfo(targetId, 1.0)
                 else
                     targetId = 0
                 end
             end
			 local off3 = 0  ---用来关闭循环的开关，为1时关闭（用于那些只做一次的行为）
	         while 3== 3 do   ---循环检测场景参数
		         if aiObj:GetSceneData(10) >= 10 and off2 == 0 then
		             aiObj:ClearAITask()
			         aiObj:SelfDisappear()
                     off3 = 1
		         end
		         if off3 == 1 then   ---全部开关都关闭后，关闭循环
			         break
		         end
		         aiObj:Sleep(1)
             end
	 elseif tid == 1082 then ---前两场考试的凯文
	         aiObj:CreateTimer(29,5, 1, true, 0)	--- 创建29号定时器（用于触发对话270）
	 end
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
	if timerid == 1 then
             local target = aiObj:GetSelfID()
			 local skill = 352
			 local skill_level =1
             aiObj:CastSkill(target, skill, skill_level)
    end
	if timerid == 2 then
		--检查血量，释放大招龙吼
		local selfHP,selfMaxHP =aiObj:GetSelfHP()
		if selfHP/selfMaxHP < 0.7 and state == 0 then
			--释放龙吼技能
			state = 1
			aiObj:Say("$dialog516",1,0)
			aiObj:ClearAITask()
			local target = aiObj:TargetFirst()
			local skill = 355
			local skill_level =1
            aiObj:CastSkill(target, skill, skill_level)
			--开启摄像机区域
			---aiObj:ActiveSpawner(229,true)
			aiObj:RemoveTimer(3)
			skillgoing = true
			aiObj:CreateTimer(3,10, 1, true, 0)
			local x,y,z = aiObj:GetSelfPos()
			aiObj:CameraLockPos(1,x,y,z,5)
		end
		if selfHP/selfMaxHP < 0.1 and state == 1  then
			--开飞
			state = 2
			aiObj:ClearAITask()
            aiObj:RemoveTimer(1)
			aiObj:RemoveTimer(3)
			aiObj:SetSceneData(11,10)  ---用来完成主任务
			aiObj:ChangeFaction(1)
			aiObj:CreateTimer(5,1, 1, false, 0)
			--aiObj:CreateTimer(3,2, 1, true, 0)	--- 创建3号定时器（用于自杀2）
		end
		--常规释放技能
		if skillgoing == false then
			aiObj:Say(aiObj:GetString(106,3),1,0) ---"准备释放技能"
			local rand = math.random(1,100)
			if rand >50 then
				local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(aiObj:TargetFirst())
				if A == true  then
					local X2,Y2,Z2 = aiObj:GetSelfPos()
					local distance = ((X2-X1)^2 + (Z2-Z1)^2)^0.5
					if distance<5 then
						--释放近战技能
						local target = aiObj:TargetFirst()
						local skill = 353
						local skill_level =1
						aiObj:CastSkill(target, skill, skill_level)
						--- 释放技能计时器
						skillgoing =true
						aiObj:CreateTimer(3,10, 1, true, 0)
					else
						--释放远程技能
						local target = aiObj:TargetFirst()
						local skill = 354
						local skill_level =1
						aiObj:CastSkill(target, skill, skill_level)
						--- 释放技能计时器
						skillgoing =true
						aiObj:CreateTimer(3,10, 1, true, 0)
					end
				end
			else
				 local target = aiObj:TargetFirst()
				 local skill = 352
				 local skill_level =1
				 aiObj:CastSkill(target, skill, skill_level)
			end
		end
    end
	if timerid == 3 then
		skillgoing =false
    end
	if timerid == 4 then
		aiObj:ChangePath(2780, 1, 1)
		aiObj:CameraLockLook(1,1101,0)
    end
	if timerid == 5 then
	     aiObj:CameraLockLook(1,1101,0)
		 local target = aiObj:GetSelfID()
		 local skill = 671
		 local skill_level =1
         aiObj:CastSkill(target, skill, skill_level)
    end
	if timerid == 6 then  ---旋风
	     if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 283
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
         end
         aiObj:CreateTimer(7,5, 0, true, 0)	--- 创建7号定时器（用于释放后面的旋风）
     end
	 if timerid == 7 then  ---旋风
	     if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 283
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 8 then  ---魔化凯文
		aiObj:Say(aiObj:GetString(106,4),1) ---"去死吧！都去死吧！"
		aiObj:ChangeFaction(9)
		aiObj:CreateTimer(14,5, 1, true, 0)	--- 创建14号定时器（用于说话）
		aiObj:ScanEnemy(30, 1, 0)	---对指定范围内进行扫描，寻找敌对阵营的对象
	 end
     if timerid == 9 then  ---魔化凯文
		 ---aiObj:Say("还好你没事，果然是我太弱了。",1)
	     aiObj:CreateTimer(13,6, 1, true, 0)	--- 创建13号定时器（用于说话2）
     end
	 if timerid == 10 then  ---魔化凯文
		 if aiObj:GetSelfID() ~= ffffffffffffffff then
		     local target = aiObj:GetSelfID()
		     local skill = 407
		     local skill_level = 1
		     aiObj:CastSkill(target, skill, skill_level)
	     end
     end
	 if timerid == 11 then   ---魔化凯文
		 aiObj:SetSceneData(7,10) ---让辅助任务失败
	     aiObj:SetSceneData(6,10) ---让辅助任务上身
	     aiObj:CreateTimer(15,1,1, true, 0)	--- 创建10号定时器（用于关闭任务上身）
     end
	 if timerid == 12 then   ---魔化凯文
	     if off1 == 0 then
			 aiObj:CreateTimer(11,5,1, true, 0)	--- 创建9号定时器（用于任务判断1）
			 aiObj:Say("$dialog701",1,0)
		     if aiObj:TargetFirst() ~= ffffffffffffffff then
			     local target = aiObj:TargetFirst()
				 local skill = 408
			     local skill_level = 1
			     aiObj:CastSkill(target, skill, skill_level)
		     end
		 aiObj:CreateTimer(13,4, 1, true, 0)
		 aiObj:CreateTimer(31,10, 1, true, 0)	--- 创建31号定时器（第三次释放蓄力斩）
	     else
		     aiObj:Say(aiObj:GetString(106,5),1) ---"我宁愿自己死去，也不要伤害你！！"
		     aiObj:RemoveTimer(8)
		     aiObj:RemoveTimer(9)
			 aiObj:RemoveTimer(10)
		     aiObj:RemoveTimer(11)
		     aiObj:RemoveTimer(12)
			 aiObj:CreateMine(2574)
		     aiObj:SetSceneData(8,10)  ---用来完成主任务
		     if aiObj:GetSelfID() ~= ffffffffffffffff then
			     local target = aiObj:GetSelfID()
			     local skill = 348
			     local skill_level = 1
			     aiObj:CastSkill(target, skill, skill_level)
		     end
	     end
     end
     if timerid == 13 then   ---魔化凯文
	     aiObj:Say(aiObj:GetString(106,6),1) ---"不行，我快要失控了！离我远点！离我远点！"
     end
     if timerid == 14 then   ---魔化凯文
	     aiObj:Say(aiObj:GetString(106,7),1) ---"我不能控制自己，我只想杀戮！"
     end
	 if timerid == 15 then   ---魔化凯文
	     aiObj:SetSceneData(11,0) ---让辅助任务不要连续上身
     end
	 if timerid == 16 then   ---灵魂
           if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 351
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
         end
         aiObj:CreateTimer(17,2, 0, true, 0)	--- 创建17号定时器（用于释放灵魂2）
     end
     if timerid == 17 then   ---灵魂
	     if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 351
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 18 then   ---重伤艾丽卡
		 if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 407
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 19 then  ---初战影煌
		    ---aiObj:CreateTimer(4,4,1, true, 0)	--- 用于判断玩家是否躲开了技能
		 ---aiObj:CameraLockLook(1,1097,10)
		 if aiObj:TargetFirst() ~= ffffffffffffffff then
             local target = aiObj:TargetFirst()
             local skill = 383
             local skill_level = 1
             aiObj:CastSkill(target, skill, skill_level)
         end
		 aiObj:CreateTimer(20,6,0, true, 0)	--- 用于飞行释放黑圈
     end
     if timerid == 20 then  ---初战影煌
		 ---aiObj:CreateTimer(4,4,1, true, 0)	--- 用于判断玩家是否躲开了技能
	     if aiObj:TargetFirst() ~= ffffffffffffffff then
             local target = aiObj:TargetFirst()
             local skill = 383
             local skill_level = 1
             aiObj:CastSkill(target, skill, skill_level)
			 aiObj:Say("$dialog1251",1,0)
	     end
     end
	 if timerid == 21 then  ---黑衣人
		 aiObj:Say(aiObj:GetString(106,8),1) ---"影煌，处决他们！"
		 aiObj:ActiveSpawner(194,true) ---激活影煌
	     aiObj:SetSceneData(6,10)
     end
     if timerid == 22 then  ---魔化前凯文
            aiObj:Say(aiObj:GetString(106,9),1,ture) ---"不用管我了...艾丽卡还在训练营里，我们要赶快回去..."
            local x1 = 92.2461
	        local y1 = 0.03
			local z1 = 55.4
			aiObj:AddMoveTask(x1,y1,z1)
            aiObj:CreateTimer(23,8, 1, true, 0)	--- 创建23号定时器（用于走路2）
     end
     if timerid == 23 then  ---魔化前凯文
	        aiObj:Say(aiObj:GetString(106,10),1,ture) ---"...这些风也许是刚才那条黑龙释放的，不要被它们碰到..."
            local x2 = 75.21848
			local y2 = 0.2567725
	        local z2 = 49.85197
			aiObj:AddMoveTask(x2,y2,z2)
            aiObj:CreateTimer(24,12, 1, true, 0)	--- 创建24号定时器（用于走路3）
     end
     if timerid == 24 then  ---魔化前凯文
           aiObj:Say(aiObj:GetString(106,11),1,ture) ---"...其实，我一直很嫉妒你，无论做什么都不如你..."
            local x3 = 77.10332
	        local y3 = 0.0005912781
	        local z3 = 35.16867
			aiObj:AddMoveTask(x3,y3,z3)
            aiObj:CreateTimer(25,12, 1, true, 0)	--- 创建25号定时器（用于走路4）
     end
     if timerid == 25 then  ---魔化前凯文
           aiObj:Say(aiObj:GetString(106,12),1,ture) ---"...但你用热诚鼓舞了我，让我感受到了拥有同伴的意义..."
            local x4 = 94.03412
	        local y4 = 0.02295828
	        local z4 = 29.36772
	        aiObj:AddMoveTask(x4,y4,z4)
            aiObj:CreateTimer(26,12, 1, true, 0)	--- 创建26号定时器（用于走路4）
     end
     if timerid == 26 then  ---魔化前凯文
           aiObj:Say(aiObj:GetString(106,13),1,ture) ---"...真想永远，永远，陪在你的身边..."
            local x5 = 93.20029
	        local y5 = 0.1335683
			local z5 = 18.18546
	        aiObj:AddMoveTask(x5,y5,z5)
     end
     if timerid == 27 then  ---魔化前凯文
           aiObj:Say(aiObj:GetString(106,14),1,ture) ---"...心里好热，也许这是我最后一次陪你同行了..."
           aiObj:SelfDisappear()
     end
	 if timerid == 28 then  ---魔化前凯文
		 if aiObj:GetSelfID() ~= ffffffffffffffff then
                        local target = aiObj:GetSelfID()
                        local skill = 407
                        local skill_level = 1
                        aiObj:CastSkill(target, skill, skill_level)
         end
     end
	 if timerid == 29 then
	     aiObj:Say("$dialog270",1,0)
		 aiObj:CreateTimer(30,1, 1, true, 0)	--- 创建30号定时器（用于给自己上无敌）
     end
	 if timerid == 30 then
		 if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己使用无敌技能
			 local target = aiObj:GetSelfID()
             local skill = 280
             local skill_level =1
			 aiObj:CastSkill(target, skill, skill_level)
	     end
     end
	 if timerid == 31 then   ---魔化凯文
	     if off1 == 0 then
			 aiObj:CreateTimer(11,5,1, true, 0)	--- 创建9号定时器（用于任务判断1）
			 aiObj:Say("$dialog701",1,0)
		     if aiObj:TargetFirst() ~= ffffffffffffffff then
			     local target = aiObj:TargetFirst()
				 local skill = 408
			     local skill_level = 1
			     aiObj:CastSkill(target, skill, skill_level)
		     end
		 aiObj:CreateTimer(13,4, 1, true, 0)
		 aiObj:CreateTimer(32,5, 1, true, 0)	--- 创建32号定时器（用于自杀）
	     else
		     aiObj:Say(aiObj:GetString(106,5),1) ---"我宁愿自己死去，也不要伤害你！！"
		     aiObj:RemoveTimer(8)
		     aiObj:RemoveTimer(9)
			 aiObj:RemoveTimer(10)
		     aiObj:RemoveTimer(11)
		     aiObj:RemoveTimer(12)
			 aiObj:CreateMine(2574)
		     aiObj:SetSceneData(8,10)  ---用来完成主任务
		     if aiObj:GetSelfID() ~= ffffffffffffffff then
			     local target = aiObj:GetSelfID()
			     local skill = 348
			     local skill_level = 1
			     aiObj:CastSkill(target, skill, skill_level)
		     end
	     end
	 end
	 if timerid == 32 then   ---魔化凯文
		     aiObj:Say(aiObj:GetString(106,5),1) ---"我宁愿自己死去，也不要伤害你！！"
		     aiObj:RemoveTimer(8)
		     aiObj:RemoveTimer(9)
			 aiObj:RemoveTimer(10)
		     aiObj:RemoveTimer(11)
		     aiObj:RemoveTimer(12)
			 aiObj:CreateMine(2574)
		     aiObj:SetSceneData(8,10)  ---用来完成主任务
		     if aiObj:GetSelfID() ~= ffffffffffffffff then
			     local target = aiObj:GetSelfID()
			     local skill = 348
			     local skill_level = 1
			     aiObj:CastSkill(target, skill, skill_level)
		     end
     end
end




function OnDeath(aiObj,idAttacker)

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
