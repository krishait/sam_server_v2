--[[
	创建人：liwenhui
	用途：蛮族营地boss希娅
]]--


local x5=0
local x6=0
local x8=0
--创建技能列表

-- 创建位置列表
--local pos_list = {[1] = {x = -59.94, y = -0.79, z = 191.12},--创建位置列表
--						[2] = {x = -76.85, y = -0.79, z = 209.96},
--						[3] = {x = -85.02, y = -0.79, z = 168.78},
--						}

function Main (aiObj) --战斗外
--aiObj:Say("我叫20002",1)
local tid = aiObj:GetSelfTID()--取得自己的ID
aiObj:RegisterNameID(20002)
aiObj:SetSceneData(2,0)
  -- aiObj:CreateTimer(1, 14 , 1, true, 0)	--- 用于检查死亡数量的计时器
   if tid == 1028 then ----希娅boss
	      if aiObj:GetInstanceDifficulty()>2 then   -----读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
		      skilllevel=2
		 else
		      skilllevel=1
		end
		end
end

function Battle(aiObj) --战斗主函数

aiObj:Say("$dialog781",1,0) --开场语音
aiObj:CreateTimer(1,1 , 0, true, 0)	--- 释放野兽
aiObj:CreateTimer(2,3, 0, true, 0)	--- 创建2号定时器（用于返回原地）
aiObj:CreateTimer(3,7, 1, true, 0)	--- 释放七连发
aiObj:CreateTimer(4,15, 1, true, 0)	--- 释放眩晕箭
aiObj:CreateTimer(7,11, 1, true, 0)	--- 释放后跳
aiObj:CreateTimer(9,5, 0, true, 0)
end


function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
if timerid == 1 then
 local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取BOSS当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算BOSS当前血量百分比
if boss_hprate<0.8 then
math.randomseed(os.clock()*10000)  ---产生随机数字，激活随机笼子
local longzi=math.random(1,3)
if longzi==1 then
aiObj:Say(aiObj:GetString(80, 1),1) --"它是不是很可爱？"
elseif longzi ==2 then
aiObj:Say(aiObj:GetString(80, 2),1) -- "我在一个暴风雪的夜晚找到了她......"
elseif longzi ==3 then
aiObj:Say(aiObj:GetString(80, 3),1) -- "享受战斗和献血吧，戈尔！"
end
--aiObj:Say( string.format( "即将攻击笼子%d号", longzi ),1)
aiObj:SetSceneData(2,longzi)
aiObj:RemoveTimer(1)
end
end

	if timerid == 2 then
	--aiObj:Say("计算距离！",1)
	    local x,y,z = aiObj:GetSelfPos()    ---定义当前BOSS的位置坐标
		--targetId = aiObj:TargetFirst()
		--local x1,y1,z1=aiObj:QueryObject(targetId)
        local tjuli = math.abs((108-x)*(108-x)+(-95-z)*(-95-z) )   ---计算为指标中的点与BOSS的距离
		--aiObj:Say( string.format( "距离为%d米", tjuli ),1)
				if tjuli >= 30 then
				local fuhao1=(x-108)*0.9+108
				local fuhao2=(z+95)*0.9-95
                   aiObj:AddMoveTask(fuhao1,y,fuhao2)
				   				--aiObj:AddMoveTask(-95,3.1,-135)
				end

    end

		if timerid == 3 then  ---释放七连发
		aiObj:Say(aiObj:GetString(80, 4),1) -- "七连发，很强大"
	if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 289
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
  if x5==0 then
		aiObj:CreateTimer(5,1, 1, true, 0)
        x5=1
	end
end


		if timerid == 5 then  ---3号计时器辅助
			aiObj:CreateTimer(3,16, 0, true, 0)
       end




		if timerid == 4 then  ---释放眩晕箭
				--aiObj:Say("我不是白虎",1)
	if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 290
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
			  if x6==0 then
		aiObj:CreateTimer(6,1, 1, true, 0)
        x6=1
	end
	end
			if timerid == 6 then  ---4号计时器辅助
			aiObj:CreateTimer(4,16, 0, true, 0)
end


if timerid == 7 then  ---释放后跳
local x,y,z = aiObj:GetSelfPos()
local target = aiObj:TargetFirst()
 local targetexist,posx, posy, posz, class, gender, level, hp, mp, tid, race = aiObj:QueryObject(target)
 local tjuli2 =math.abs((posx-x)^2+(posz-z)^2)^0.5
 if tjuli2<5 then
 aiObj:Say(aiObj:GetString(80, 5),1)--"吃灰尘吧！"
 if aiObj:TargetFirst() ~= ffffffffffffffff then
                        local target = aiObj:TargetFirst()
                        local skill = 292
                        local skill_level =skilllevel
                        aiObj:CastSkill(target, skill, skill_level)
            end
 end
 			  if x8==0 then
		aiObj:CreateTimer(8,1, 1, true, 0)
        x8=1
	end
	end
			if timerid == 8 then  ---7号计时器辅助
			aiObj:CreateTimer(7,16, 0, true, 0)
end

if timerid == 9 then ---技能循环
if ( x5==1 and x6==1 and x8==1 ) then
	x5 = 0
	x6 = 0
	x8 = 0
end

end
end





function OnDeath(aiObj,idAttacker)
aiObj:Say("$dialog782",1,0)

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
function OnScriptEvent(aiObj,who,param1,param2)  --
if param1==2 and param2 ==2  then   ---接收到消息后，攻击笼子
aiObj:ClearAITask()
--aiObj:Say("即将释放野兽",1)
		 if who ~= ffffffffffffffff then
			 local target = who
			 local skill = 263
			 local skill_level =1
             aiObj:CastSkill(target, skill, skill_level)
		end
	end
end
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
