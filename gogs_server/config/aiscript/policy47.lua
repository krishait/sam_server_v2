--[[
	创建人：guoshilei
	用途：召唤辅助影子怪
]]--
local playerlist= {
[1] =  { ID = 0 , lv = 0 ,fac = 0},
[2] =  { ID = 0 , lv = 0 ,fac = 0},
[3] =  { ID = 0 , lv = 0 ,fac = 0},
[4] =  { ID = 0 , lv = 0 ,fac = 0},
[5] =  { ID = 0 , lv = 0 ,fac = 0},
[6] =  { ID = 0 , lv = 0 ,fac = 0},
} -----------------------------------------------------  玩家ID

local TeamRed = {
[1] =  { ID = 0 , lv = 0},
[2] =  { ID = 0 , lv = 0},
[3] =  { ID = 0 , lv = 0},
} ----------------------------------------------------对阵攻方，红色
local TeamBlue = {
[1] =  { ID = 0 , lv = 0},
[2] =  { ID = 0 , lv = 0},
[3] =  { ID = 0 , lv = 0},
} -------------------------------------------------------对阵攻方，蓝色


local off1 = 0

function Main (aiObj) --战斗外

	local tid = aiObj:GetSelfTID()
			if tid == 9469 then --------------------3V3主控怪
					aiObj:CreateTimer(2, 2, 0, false, 0) ------------------反复检测人员到场

			end
	end

function Battle(aiObj)

 end

function OnScriptTimer(aiObj, timerid, remain_count, arg)

	if timerid == 1 then --------------------------喊话吧
	aiObj:Say("定时器1创建完毕，开始执行for循环",1,true)
		local m = 1
		local n = 1
			for i = 1, 6  do
				aiObj:Say("进入for循环",1,true)
				if  playerlist[i].fac==16 then --------------攻防阵营，红
					aiObj:Say("红方判断阵营开始,此时目标ID"..playerlist[i].ID.."，teamredId："..TeamRed[m].ID,1,true)
					TeamRed[m].ID = playerlist[i].ID
					aiObj:Say("赋值完成此时teamredid"..TeamRed[m].ID.."!",1,true)
					TeamRed[m].lv = playerlist[i].lv
					aiObj:Say("分组开始，玩家ID "..TeamRed[m].ID.."，等级 "..TeamRed[m].lv.."!",1,true)
					m=m+1
					aiObj:Say("自加结束，此时M值"..m..".",1,true)
				elseif playerlist[i].fac==32 then -----------守方阵营，蓝
					aiObj:Say("蓝方判断阵营开始"..playerlist[i].ID.."，teamblueId："..TeamBlue[n].ID.."!",1,true)
					TeamBlue[n].ID = playerlist[i].ID
					aiObj:Say("赋值完成此时teamblueid"..TeamBlue[n].ID.."!",1,true)
					TeamBlue[n].lv = playerlist[i].lv
					aiObj:Say("分组开始，玩家ID ".. TeamBlue[n].ID.."，等级 ".. TeamBlue[n].lv.."!",1,true)
					n=n+1
					aiObj:Say("自加结束，此时N值"..n..".",1,true)
				else
					aiObj:Say("找不到",1,true)
				end
			end

			local TopRed = math.max(TeamRed[1].lv,TeamRed[2].lv,TeamRed[3].lv) ---------------红方大哥
			local RedRange = math.floor(TopRed/10) ---------------判断红方等级段，取整
			local RedBoss = TopRed%10  -----------------------------------红方段内等级
			aiObj:Say("红方大哥等级为"..TopRed..",红队等级段："..RedRange..",等级段后零头为："..RedBoss.."！",1,true)
			local TopBlue = math.max(TeamBlue[1].lv,TeamBlue[2].lv,TeamBlue[3].lv)---------------蓝方大哥
			local BlueRange = math.floor(TopBlue/10) --------------判断蓝方等级段，取整
			local BlueBoss = TopBlue%10
			aiObj:Say("蓝方大哥等级为"..TopBlue..",蓝队等级段："..BlueRange..",等级段后零头为："..BlueBoss.."！",1,true)
			if RedRange > BlueRange and RedRange - BlueRange > 1 then ----------------------红方跨段超过一段，全加5
				aiObj:Say("检测跨段1段以上，蓝队全员加5",1,true)
				aiObj:CastSkill(TeamBlue[1].ID, 1384, 10)
				aiObj:CastSkill(TeamBlue[2].ID, 1384, 10)
				aiObj:CastSkill(TeamBlue[3].ID, 1384, 10)
			elseif RedRange > BlueRange and RedRange - BlueRange == 1 then -----------------跨一段，接着判断等级差距
				aiObj:Say("检测跨段1段，蓝队低等级成员加到中段",1,true)
				for i = 1, 3 do
					local PerRange = math.floor(TeamBlue[i].lv/10)
					if RedRange - PerRange > 1 then ----------------判断等级段差距，跨越1段以上加10等级
						aiObj:CastSkill(TeamBlue[i].ID, 1384, 10)
						aiObj:Say("有一人低于1段以上，加10",1,true)
					elseif RedRange - PerRange == 1 and TeamBlue[i].lv%10<8 then ------------跨一段，判断零头是否小于8
						aiObj:CastSkill(TeamBlue[i].ID, 1384, 8-(TeamBlue[i].lv%10))
						aiObj:Say("有一人低1段，加到8",1,true)
					end
				end
			elseif RedRange < BlueRange and BlueRange - RedRange > 1 then ------------------蓝方跨段超过一段，红方全加5
				aiObj:Say("检测跨段1段以上，红队全员加5",1,true)
				aiObj:CastSkill(TeamRed[1].ID, 1384, 10)
				aiObj:CastSkill(TeamRed[2].ID, 1384, 10)
				aiObj:CastSkill(TeamRed[3].ID, 1384, 10)
			elseif RedRange < BlueRange and BlueRange - RedRange == 1 then -----------------跨一段，接着判断等级差距
				aiObj:Say("检测跨段1段，蓝队低等级成员加到中段",1,true)
				for i = 1, 3 do
					local PerRange = math.floor(TeamRed[i].lv/10)
					if BlueRange - PerRange > 1 then ----------------判断等级段差距，跨越1段以上加10等级
						aiObj:CastSkill(TeamRed[i].ID, 1384, 10)
						aiObj:Say("有一人低于1段以上，加10",1,true)
					elseif BlueRange - PerRange == 1 and TeamRed[i].lv%10<8 then ------------跨一段，判断零头是否小于8
						aiObj:CastSkill(TeamRed[i].ID, 1384, 8-(TeamRed[i].lv%10))
						aiObj:Say("有一人低1段，加到8",1,true)
					end
				end
			elseif RedRange == BlueRange and RedBoss >=5 and BlueBoss < 5 then -----------------同等级段，红方优势
			aiObj:Say("检测同段，并且红队优势，蓝队低等级成员加到中段",1,true)
				for i = 1, 3 do
					local PerRange = math.floor(TeamBlue[i].lv/10)
					if RedRange - PerRange > 1 then ----------------判断等级段差距，跨越1段以上加10等级
						aiObj:CastSkill(TeamBlue[i].ID, 1384, 10)
						aiObj:Say("有一人低于1段以上，加10",1,true)
					elseif RedRange - PerRange == 1 and TeamBlue[i].lv%10<8 then ------------跨一段，判断零头是否小于8
						aiObj:CastSkill(TeamBlue[i].ID, 1384, 8-(TeamBlue[i].lv%10))
						aiObj:Say("有一人低1段，加到8",1,true)
					elseif RedRange - PerRange == 0 and TeamBlue[i].lv%10<5 then ------------同段，优势方大于中段
						aiObj:CastSkill(TeamBlue[i].ID, 1384, 5-(TeamBlue[i].lv%10))
						aiObj:Say("有一人在同段内，并且低于中段，加到5",1,true)
					end
				end
			elseif BlueRange == RedRange and BlueBoss>=5 and RedBoss < 5 then -----------------同等级段，蓝方优势
			aiObj:Say("检测同段，并且蓝队优势，红队低等级成员加到中段",1,true)
				for i = 1, 3 do
					local PerRange = math.floor(TeamRed[i].lv/10)
					if BlueRange - PerRange> 1 then ----------------判断等级段差距，跨越1段以上加10等级
						aiObj:CastSkill(TeamRed[i].ID, 1384, 10)
						aiObj:Say("有一人低于1段以上，加10",1,true)
					elseif BlueRange - PerRange == 1 and TeamRed[i].lv%10<8 then ------------跨一段，判断零头是否小于8
						aiObj:CastSkill(TeamRed[i].ID, 1384, 8-(TeamRed[i].lv%10))
						aiObj:Say("有一人低1段，加到8",1,true)
					elseif BlueRange - PerRange == 0 and TeamRed[i].lv%10<5 then ------------同段，优势方大于中段
						aiObj:CastSkill(TeamRed[i].ID, 1384, 5-(TeamRed[i].lv%10))
						aiObj:Say("有一人在同段内，并且低于中段，加到5",1,true)
					end
				end
			end



	end



	if timerid == 2 then
		--------------------------------------------------------------------------------------------------------------------------------
		if playerlist[6].lv > 0 and off1 == 0 then ----------------判断6人是否到场
			aiObj:Say("玩家1ID"..playerlist[1].ID.."玩家等级"..playerlist[1].lv.."玩家阵营"..playerlist[1].fac.."！",1,true)-------------------------
			aiObj:Say("玩家2ID"..playerlist[2].ID.."玩家等级"..playerlist[2].lv.."玩家阵营"..playerlist[2].fac.."！",1,true)---------------------------
			aiObj:Say("玩家3ID"..playerlist[3].ID.."玩家等级"..playerlist[3].lv.."玩家阵营"..playerlist[3].fac.."！",1,true)----------------------------
			aiObj:Say("玩家4ID"..playerlist[4].ID.."玩家等级"..playerlist[4].lv.."玩家阵营"..playerlist[4].fac.."！",1,true)------------------------------
			aiObj:Say("玩家5ID"..playerlist[5].ID.."玩家等级"..playerlist[5].lv.."玩家阵营"..playerlist[5].fac.."！",1,true)-----------------------------
			aiObj:Say("玩家6ID"..playerlist[6].ID.."玩家等级"..playerlist[6].lv.."玩家阵营"..playerlist[6].fac.."！",1,true)-----------------------------------
					 aiObj:CreateTimer(1, 5, 1, false, 0)  ---喊话判断----检测所有人是否进入竞技场
					 off1 = 1
		end
	end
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
			print("........INstOnPlayerAccess" .. action)
        if action==1 then
		 aiObj:Say("玩家进入副本",0,true)
			local x = 0
			for i = 1, 6  do
			 aiObj:Say("进入for循环",1,true)
					if x == 0 and playerlist[i].ID~=who then
						aiObj:Say("进入for下一级if体，成功走到i ID",1,true)
						   if playerlist[i].ID == 0 and playerlist[i].lv == 0 and playerlist[i].fac == 0 then
								 aiObj:Say("进入for下二级if体，成功走到三项判断",1,true)
									local A,X1,Y1,Z1,C,D,E,F,G,H,I,J,K,L,M,N,O = aiObj:QueryObject(who)
								 aiObj:Say("查询值成功，输出"..who..","..E..","..O.."!",1,true)
									playerlist[i].ID = who
									playerlist[i].lv= E
									playerlist[i].fac=O
								 aiObj:Say("赋值阶段完成,阵营信息"..O.."!",1,true)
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
