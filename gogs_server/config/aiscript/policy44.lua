--[[
	创建人：guoshilei
	用途：召唤辅助影子怪
]]--
local playerlist= {
[1] =  { ID = 0 , lv = 0 },
[2] =  { ID = 0 , lv = 0 },
[3] =  { ID = 0 , lv = 0 },
[4] =  { ID = 0 , lv = 0 },
[5] =  { ID = 0 , lv = 0 },
} --  玩家 ID & Lv




function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()
		if tid == 9097 then ---主控怪
                aiObj:CreateTimer(1, 2, 1, false, 0)  ---判断玩家数量，是否需要补充机器人
        end
		if tid == 9454 then --------灵魂虚空专用召唤怪
			   aiObj:CreateTimer(2, 10, 1, false, 0)   --判断玩家数量，是否需要补充机器人
			   aiObj:CreateTimer(3, 20, 1, false, 0)   --判断玩家数量，是否需要补充机器人
		end

end
function Battle(aiObj)
 end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
		if timerid ==1 then----------------------------------------检测玩家数量，是否需要补充机器人
			local playercount,robotcall,dungeonlevel = aiObj:GetTeamInstMemberCount()
						------if robotcall == true then
						----	aiObj:Say("有"..playercount.."名玩家，服务器判断为1,副本等级为"..dungeonlevel.."。",1,true)--说一句话
						-----else
						-----aiObj:Say("有"..playercount.."名玩家，服务器判断为0,副本等级为"..dungeonlevel.."。",1,true)--说一句话
						-----end
			if playercount < 5 and robotcall == true  then
			--	aiObj:Say("程序已执行到判断玩家数量",1,true)
				if aiObj:GetInstanceDifficulty()>2 then ---读取副本难度,并设置技能等级,大于2为地狱或者炼狱难度
					while playercount < 5 do
							local rand = math.random(dungeonlevel,dungeonlevel+10)
								if rand >= 85 then-------------------------------------------对随机数进行限制，最高100级
									rand =85
								elseif rand <=1 then
									rand=10
								end
							aiObj:CreateMob(rand+9310+15, 0, 0, 0, 0, 2)-----------------9107是模版项第一个影子怪前面序号，9107+1为1级影子怪,15是地狱本调整
							playercount=playercount+1
					end
				else
					 --aiObj:Say("进入else",1,true)
					while playercount < 5 do
						 --aiObj:Say("进入while循环",1,true)
						local rand = math.random(dungeonlevel,dungeonlevel+10)
						 --aiObj:Say("rand取值为"..rand.."。",1,true)
								if rand >= 85 then-------------------------------------------对随机数进行限制，最高100级
									rand =85
								elseif rand <=1 then
									rand=10
								end
						local  x , y , z = aiObj:GetSelfPos()
						aiObj:CreateMob(rand+9310, 0, x, y, z, 2)-----------------9107是模版项第一个影子怪前面序号，9107+1为1级影子怪,15是地狱本调整
					 --aiObj:Say("召唤怪物成功",true)
						playercount=playercount+1
					 --aiObj:Say("此时玩家数"..playercount.."。",1,true)
					end
				end
			end
        end

		if timerid ==2 then ----------------------------------------------------------------------灵魂虚空
			local playercount,robotcall,dungeonlevel = aiObj:GetTeamInstMemberCount()
			local realcount = playercount
			if playercount < 5 and robotcall == true  then
			 --aiObj:Say("灵魂虚空进入定时器2",1,true)
				while playercount < 5 do
					 --aiObj:Say("灵魂虚空进入while循环",1,true)
						local averagelevel = (playerlist[1].lv + playerlist[2].lv +playerlist[3].lv +playerlist[4].lv +playerlist[5].lv) / realcount
					 --aiObj:Say("平均等级"..averagelevel.."！",1,true)
						local rand = math.random(averagelevel,averagelevel+10)
								--				aiObj:Say("rand取值为"..rand.."。",1,true)
								if rand >= 85 then-------------------------------------------对随机数进行限制，最高100级
									rand =85
								elseif rand <=1 then
									rand=10
								end
						local  x , y , z = aiObj:GetSelfPos()
						aiObj:CreateMob(rand+9310, 0, x, y, z, 2)-----------------9107是模版项第一个影子怪前面序号，9107+1为1级影子怪,15是地狱本调整
						--aiObj:Say("召唤怪物成功",true)
						playercount=playercount+1
						--aiObj:Say("此时玩家数"..playercount.."。",1,true)
				end
			end
		end

--		if timerid ==3 then
--			aiObj:Say("阵列1等级"..playerlist[1].lv..",ID"..playerlist[1].ID.."!阵列2等级"..playerlist[2].lv..",ID"..playerlist[2].ID.."阵列3等级"..playerlist[3].lv..",ID"..playerlist[3].ID.."阵列4等级"..playerlist[4].lv..",ID"..playerlist[4].ID.."阵列5等级"..playerlist[5].lv..",ID"..playerlist[5].ID.."!",1,true)
--		end

end

--*****************************************************************************************
function OnSkillAttacked(aiObj, who, master, skill_id)
--[[当其它对象用某技能id攻击aiObj时调用
who-攻击者，master－若被宠物攻击，其主人id
]]--
end

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end

--*****************************************************************************************
---------副本专用事件函数，
function InstOnPlayerAccess(aiObj, who, action)
--[[当玩家进入或退出副本时调用
who是玩家id, action为玩家行为,1表示进入,2表示离开, num为还在副本中的玩家人数,该函数只作用于玩家,对宠物不起作用
]]--

        if action==1 then
		 --aiObj:Say("玩家进入副本",0,true)
			local x = 0
			for i = 1, 5  do
			 --aiObj:Say("进入for循环",1,true)
				if x == 0 and playerlist[i].ID~=who then
				 --aiObj:Say("进入for下一级if体，成功走到i ID",1,true)
				   if playerlist[i].ID == 0 and playerlist[i].lv == 0 then
				     --aiObj:Say("进入for下二级if体，成功走到三项判断",1,true)
						local A,X1,Y1,Z1,C,D,E,F,G,H,I,J,K,L,M,N,O = aiObj:QueryObject(who)
					 --aiObj:Say("查询值成功，输出"..who..","..E..","..O.."!",1,true)
						playerlist[i].ID = who
						playerlist[i].lv= E
					 --aiObj:Say("赋值阶段完成,阵营信息"..O.."!",1,true)
						x=1
					end
				end
			end
        end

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
function OnStartCombat(aiObj)
end					--当战斗开始时调用，此调用早于Battle开始执行
