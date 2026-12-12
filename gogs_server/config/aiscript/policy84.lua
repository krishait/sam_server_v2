--[[
创建人：王天文
用途：新手本卡西迪奥，世界boss卡西迪奥
]]--

local checktime = 5 --- 时间检查时间间隔
local off1 = 0 ----------开启场景101参数的开关
local off2 = 0

function Main (aiObj) --战斗外
	aiObj:CreateTimer(1,checktime, 0, false, 0)	--- 创建9号定时器（用于定时检测）
	aiObj:SetSceneData(101,0)
end

function Battle(aiObj) --战斗主函数

end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
	---当计时器到时后如何操作。
		if timerid == 1 then
			local tm = tonumber(os.date("%M"))--获取分钟
			local th = tonumber(os.date("%H"))--获取小时
			--aiObj:Say("获取小时，分钟",2)
			local tw = tonumber(os.date("%w"))--获取周几
			--aiObj:Say("当前时间"..th.."点"..tm.."分，星期"..tw.."!",2)
			-- renshu = aiObj:GetOnlineNumber()
				if tw == 2 or tw == 4 or tw == 0 then ----------------预告
					--aiObj:Say("进入周2,4,7判断，此时off1="..off1.."!off2="..off2.."!",2)
					if th== 20 and tm >= 50 and tm < 55 and off2 == 0 then
						aiObj:Say("$dialog3425",2,0)
						--aiObj:Say("混乱迷宫还有10分钟就要开始了！！",2)
						off2 = 1
					end
				end
				if tw == 2 and th== 21 and tm >= 0 and tm < 60 and off1 == 0 then ----------------周二晚上21点
					aiObj:SetSceneData(101,1)
					--aiObj:Say("周2九点，混乱开始了。101置1",2)
					aiObj:Say("$dialog3426",2,0)
					off1 = 1
				end
				if tw == 4 and th== 21 and tm >= 0 and tm < 60 and off1 == 0 then ----------------周四晚上21点
					aiObj:SetSceneData(101,1)
					aiObj:Say("$dialog3426",2,0)
					--aiObj:Say("周4九点，混乱开始了101置1",2)
					off1 = 1
				end
				if tw == 0 and th== 21 and tm >= 0 and tm < 60 and off1 == 0 then ----------------周日晚上21点
					aiObj:SetSceneData(101,1)
					aiObj:Say("$dialog3426",2,0)
					--aiObj:Say("周7九点，混乱开始了101置1",2)
					off1 = 1
				end
				if th >= 22 and off1 >= 1 then -----------------------------------------------------晚上10点关闭活动
					aiObj:SetSceneData(101,0)
					--aiObj:Say("10点拉，101置0",2)
					off1 = 0
					off2 = 0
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
	aiObj:ClearAITask()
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
