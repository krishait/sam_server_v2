--[[
	创建人：gexinxin
	用途：80级主线副本【魔神归来】 副本id 9640
]]--
local off1 = 0
local off2 = 0
local off3 = 0
local x =40
function Main (aiObj) --战斗外
	aiObj:SetSceneData(99,0)  --- 判断刷怪
	aiObj:SetSceneData(98,0)
    ---aiObj:Say("$dialog1603",1,0) --开场对话
     local tid = aiObj:GetSelfTID()
	 if tid == 9643 then ---真理女神初始位置
		 aiObj:CreateTimer(1,3, 1, false, 0)---第2秒，卡西迪奥，你居然如此虚弱。
		 aiObj:CreateTimer(2,7, 1, false, 0)---第3秒，要恢复实力，你必须要借助圣山的力量。
		 aiObj:CreateTimer(3,12, 1, false, 0)---第4秒，上一次见到你这幅样子，还是你刚刚晋升为大天使的时候。
		 aiObj:CreateTimer(4,17, 1, false, 0)---第6秒，我是阿塔琳，原本的四大主宰之一【聆听者】，如今的真理之神。
		 aiObj:CreateTimer(5,23, 1, false, 0)---第7秒，我没有消散，我的灵魂一直潜伏在你的体内，等待苏醒的机会。
		 aiObj:CreateTimer(6,28, 1, false, 0)---第8秒，神魂不灭，真理不灭，我依旧存在。

		 ---真理女神中间位置喊话
		 aiObj:CreateTimer(7,4+x,1, false, 0)---第20秒，这里是神魔战场，当年我们和深渊恶魔们交战的地方！
		 aiObj:CreateTimer(8,11+x,1, false, 0)---第20秒，你曾经在这片战场中战斗，维护诸神的荣光。
		 aiObj:CreateTimer(9,18+x,1, false, 0)---第20秒，但曾经的战绩和荣耀却变成了你的负担，它们化为了幻影，成为了你的心魔。
		 aiObj:CreateTimer(10,25+x,1, false, 0)---第20秒，卡西迪奥，你必须克服过去的幻影，消灭这些驻扎在你身体中的心魔。
		 aiObj:CreateTimer(11,30+x,1, false, 0)---第20秒，卡西迪奥，对于过去的事情，我很抱歉。
		 aiObj:CreateTimer(12,35+x,1, false, 0)---第20秒，但那是【秩序】的意志，我无法违背。
         ---当场景参数改变时喊话
		 aiObj:CreateTimer(14,1,0,false, 0)---定时器14，每一秒检测场景参数99
		 aiObj:CreateTimer(23,1, 0, true, 0)---检测场景参数98
     end
	 if tid == 9644 then ---主控怪
		 aiObj:CreateTimer(13,1,0, false, 0)---定时器13，每一秒检测场景参数99
     end
end
function Battle(aiObj)

end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        if timerid == 1  then --定时器1，喊话加前进一小段
            aiObj:Say(aiObj:GetString(50, 1), 0, true)--说一句话，前进到中间位置
			aiObj:AddMoveTask(-2,-5.5,78)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
		if timerid == 2 then
		 aiObj:Say(aiObj:GetString(50, 2),0,1)
		end
	    if timerid == 3 then
		 aiObj:Say(aiObj:GetString(50, 3),0,1)
		end
	    if timerid == 4 then
		 aiObj:Say(aiObj:GetString(50, 4),0,1)
		end
	    if timerid == 5 then
		 aiObj:Say(aiObj:GetString(50, 5),0,1)
		end
	    if timerid == 6 then
		 aiObj:Say(aiObj:GetString(50, 6),0,1)
		 aiObj:AddMoveTask(1.4,-5.45,67)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
		if timerid == 7 then---定时器7，站在中间位置喊话
		 aiObj:Say(aiObj:GetString(50, 7),0,1)
		end
	    if timerid == 8 then
		 aiObj:Say(aiObj:GetString(50, 8),0,1)
		 aiObj:AddMoveTask(0.15,-5.45,60)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
	    if timerid == 9 then
		 aiObj:Say(aiObj:GetString(50, 9),0,1)
		end
	    if timerid == 10 then
		 aiObj:Say(aiObj:GetString(50, 10),0,1)
		end
	    if timerid == 11 then
		 aiObj:Say(aiObj:GetString(50, 11),0,1)
		end
		if timerid == 12  then --20秒后定时器12，再次前进
            aiObj:Say(aiObj:GetString(50, 12), 0, true)--说一句话，前进
			aiObj:AddMoveTask(2,-5.58,54)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
		if timerid == 13 then ---主控怪
		    local data1 = aiObj:GetSceneData(99)
                 if data1 >= 10 and off1 == 0 then
			     aiObj:ActiveSpawner(681,false)--关闭控制器1
			     aiObj:ActiveSpawner(682,true)--打开控制器2
				 off1 = 1
			  end
		end
		if timerid == 14 then ---真理女神检测场景参数99
		    local data2 = aiObj:GetSceneData(99)
                 if data2 >= 10 and off3 == 0 then
				 aiObj:CreateTimer(15,2, 1, false, 0)
		         aiObj:CreateTimer(16,8, 1, false, 0)
		         aiObj:CreateTimer(17,16, 1, false, 0)
		         aiObj:CreateTimer(18,25, 1, false, 0)
				 off3 = 1
			  end
		end

		if timerid == 23 then ---真理女神检测场景参数98
		    local data = aiObj:GetSceneData(98)
                 if data >= 1 and off2 == 0 then
				 aiObj:CreateTimer(19,2, 1, false, 0)---真理无善恶，我只守护秩序的真理。
		         aiObj:CreateTimer(20,9, 1, false, 0)---凡人无法理解真正的神谕。
		         aiObj:CreateTimer(21,16, 1, false, 0)---还有一点点，你就要恢复全部的力量了！
		         aiObj:CreateTimer(22,23, 1, false, 0)---消灭她！获得圣山所有的控制权！
				 off2 = 1
			  end
		end
		 if timerid == 15  then --定时器1，喊话加前进一小段
            aiObj:Say(aiObj:GetString(50, 13), 0, true)---世间一切事物都应遵循秩序的法则。
		end
		if timerid == 16 then
		   aiObj:Say(aiObj:GetString(50, 14),0,1)---三大主宰已不听从神谕，只有我才能维护秩序。
		   aiObj:AddMoveTask(2,-0,15)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
	    if timerid == 17 then
		   aiObj:Say(aiObj:GetString(50, 15),0,1)---卡西迪奥，请原谅我，一切都是为了秩序。
		end
	    if timerid == 18 then
		   aiObj:Say(aiObj:GetString(50, 16),0,1)---打碎水晶，吸收圣山的力量吧！
		end
		---打完水晶后
		 if timerid == 19  then --定时器1，喊话
            aiObj:Say(aiObj:GetString(50, 17), 0, true)---真理无善恶，我只守护秩序的真理。
			aiObj:AddMoveTask(6,-0,4.9)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
		if timerid == 20 then
		   aiObj:Say(aiObj:GetString(50, 18),0,1)---凡人无法理解真正的神谕。
		   aiObj:AddMoveTask(2,0,1.8)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
		end
	    if timerid == 21 then
		   aiObj:Say(aiObj:GetString(50, 19),0,1)---还有一点点，你就要恢复全部的力量了！
		end
	    if timerid == 22 then
		   aiObj:Say(aiObj:GetString(50, 20),0,1)---消灭她！获得圣山所有的控制权！
		   aiObj:AddMoveTask(-8,-0.18,6.25)	--移动到指定坐标处，通过寻路系统完成，会耗费一定时间到达目标，因此不要和当前目标距离过远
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


