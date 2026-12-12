--[[
	创建人：王天文
	用途：混乱迷宫总成
]]--
local boss_cast = 1 ---------------------------------------------------------------------BOSS技能列表对应
local skill_count = 1 ---------------------------------------------------------------------计算技能个数
local skillcountmax = 1 -----------------------------------------------------------------计算技能个数最大值+1
local sum_cd = 1 ------------------------------------------------------------------------单个boss策略的所有技能cd和
local skill_list = {  -----------------------------------------------------------------------各BOSS策略合集
------------------------------枭翼技能列表----------------------------------
						[1] = {
									[1] = {id = 360 , level = 1 , cd = 6 },-----大跳
									[2] = {id = 361 , level = 1 , cd = 12 },----旋风
									[3] = {id = 362 , level = 1 , cd = 3 }, ----地狱普攻
								},
-----------------------------梦幻技能列表----------------------------------------------
						[2] = {
									[1] = {id = 95 , level = 1 , cd = 5 }, ----普攻
									[2] = {id = 96 , level = 1 , cd = 7 },----召雷
									[3] = {id = 97 , level = 1 , cd = 7 }, ----光速冲顶
									[4] = {id = 98 , level = 1 , cd = 10 },----连续冲顶
									[5] = {id = 99 , level = 1 , cd = 3 }, ----奔窜顶击
								},
-----------------------------布鲁克技能列表----------------------------------------------
						[3] = {
									[1] = {id = 40 , level = 1 , cd = 12 }, ----快刀乱麻
									[2] = {id = 41 , level = 1 , cd = 9 }, ----大跳
								},
-----------------------------艾尼克斯技能列表----------------------------------------------
						[4] = {
									[1] = {id = 163 , level = 1 , cd = 7 }, ----冲锋
									[2] = {id = 164 , level = 1 , cd = 14  }, ----焚烧
									[3] = {id = 165 , level = 1 , cd = 10 }, ----落石
									[4] = {id = 166 , level = 1 , cd = 6 }, ----股镰
								},
-----------------------------沙暴龙&沙暴龙母技能列表----------------------------------------------
						[5] = {
									[1] = {id = 665 , level = 1 , cd = 3 }, ----进战斗
									[2] = {id = 28 , level = 1 , cd = 7  }, ----沙痰
									[3] = {id = 29 , level = 1 , cd = 10 }, ----龙卷
									[4] = {id = 34 , level = 1 , cd = 7 }, ----头槌
									[5] = {id = 38 , level = 1 , cd = 9 }, ----甩尾
									[6] = {id = 173 , level = 1 , cd = 7 }, ----龙车
									[7] = {id = 666 , level = 1 , cd = 15 }, ----沙下龙车
								},
-----------------------------艾琳技能列表----------------------------------------------
						[6] = {
									[1] = {id = 254 , level = 1 , cd = 6 }, ----寒冰爆裂
									[2] = {id = 255 , level = 1 , cd = 8  }, ----寒冰流星
									[3] = {id = 256 , level = 1 , cd = 15 }, ----献祭需要额外策略平移
									[4] = {id = 287 , level = 1 , cd = 8 }, ----黑暗寒冰流星
									[5] = {id = 288 , level = 1 , cd = 6 }, ----黑暗寒冰爆裂
								},
-----------------------------蛮后希娅技能列表----------------------------------------------
						[7] = {
									[1] = {id = 289 , level = 1 , cd = 8 }, ----七连发
									[2] = {id = 290 , level = 1 , cd = 9  }, ----眩晕箭
									[3] = {id = 292 , level = 1 , cd = 5 }, ----后跳
								},
-----------------------------寒极鸟技能列表----------------------------------------------
						[8] = {
									[1] = {id = 453 , level = 1 , cd = 20 }, ----七连发
									[2] = {id = 454 , level = 1 , cd = 10  }, ----眩晕箭
									[3] = {id = 455 , level = 1 , cd = 12 }, ----后跳
									[3] = {id = 456 , level = 1 , cd = 7 }, ----后跳
								},
-----------------------------费尔斯技能列表----------------------------------------------
						[9] = {
									[1] = {id = 286 , level = 1 , cd = 5 }, ----龙卷风
									[2] = {id = 291 , level = 1 , cd = 8  }, ----荆棘
									[3] = {id = 276 , level = 1 , cd = 12 }, ----取消隐身
									[4] = {id = 277 , level = 1 , cd = 2 }, ----闪现表现技能
									[5] = {id = 275 , level = 1 , cd = 7 }, ----隐身
								},
-----------------------------软泥怪技能列表----------------------------------------------
						[10] = {
									[1] = {id = 294 , level = 1 , cd = 5 }, ----水泡
									[2] = {id = 295 , level = 1 , cd = 8  }, ----三连发
									[3] = {id = 296 , level = 1 , cd = 12 }, ----分裂
									[4] = {id = 297 , level = 1 , cd = 2 }, ----扇形喷涂
								},
-----------------------------影煌技能列表----------------------------------------------
						[11] = {
									[1] = {id = 460 , level = 1 , cd = 16 }, ----黑衣漩涡
									[2] = {id = 353 , level = 1 , cd = 10  }, ----黑龙坠落
									[3] = {id = 354 , level = 1 , cd = 10 }, ----龙涎
									[4] = {id = 461 , level = 1 , cd = 12 }, ----龙吼
									[5] = {id = 462 , level = 1 , cd = 5 }, ----时空裂隙
								},
-----------------------------机械蝎子技能列表----------------------------------------------
						[12] = {
									[1] = {id = 740 , level = 1 , cd = 10 }, ----冲锋
									[2] = {id = 741 , level = 1 , cd = 11  }, ----死亡射线
									[3] = {id = 747 , level = 1 , cd = 7 }, ----目标圆
									[4] = {id = 743 , level = 1 , cd = 12 }, ----扇形喷油
								},
-----------------------------机械桑德鲁技能列表----------------------------------------------
						[13] = {
									[1] = {id = 744 , level = 1 , cd = 9 }, ----甩鞭子
									[2] = {id = 745 , level = 1 , cd = 10  }, ----砰砰
									[3] = {id = 747 , level = 1 , cd = 7 }, ----分身
								},
-----------------------------炎极鸟技能列表----------------------------------------------
						[14] = {
									[1] = {id = 748 , level = 1 , cd = 15 }, ----冲锋
									[2] = {id = 749 , level = 1 , cd = 8  }, ----火球
									[3] = {id = 750 , level = 1 , cd = 11 }, ---俯冲
									[4] = {id = 751 , level = 1 , cd = 18 }, ----扇风
								},
-----------------------------魔化西格技能列表----------------------------------------------
						[15] = {
									[1] = {id = 828 , level = 1 , cd = 5 }, ----冲锋
									[2] = {id = 826 , level = 1 , cd = 6  }, ----火球
									[3] = {id = 830 , level = 1 , cd = 8 }, ---俯冲
									[4] = {id = 831 , level = 1 , cd = 7 }, ----扇风
								},
-----------------------------加仑技能列表----------------------------------------------
						[16] = {
									[1] = {id = 832 , level = 1 , cd = 6 }, ----冲锋
									[2] = {id = 833 , level = 1 , cd = 8  }, ----火球
									[3] = {id = 834 , level = 1 , cd = 8 }, ---俯冲
									[4] = {id = 835 , level = 1 , cd = 10 }, ----扇风
								},
-----------------------------雪暴龙技能列表----------------------------------------------
						[17] = {
									[1] = {id = 837 , level = 1 , cd = 6 }, ----冲锋
									[2] = {id = 838 , level = 1 , cd = 6  }, ----火球
									[3] = {id = 839 , level = 1 , cd = 10 }, ---俯冲
									[4] = {id = 840 , level = 1 , cd = 7 }, ----扇风
									[5] = {id = 841 , level = 1 , cd = 8 }, ---俯冲
									[6] = {id = 842 , level = 1 , cd = 14 }, ----扇风
								},
-----------------------------大圣技能列表----------------------------------------------
						[18] = {
									[1] = {id = 1031 , level = 1 , cd = 12 }, ----吃我一棒
									[2] = {id = 1032 , level = 1 , cd = 20  }, ----千钧之力
									[3] = {id = 1033 , level = 1 , cd = 20 }, ---大闹天宫
									[4] = {id = 1034 , level = 1 , cd = 14 }, ----流光幻影
								},
-----------------------------真理女神技能列表----------------------------------------------
						[19] = {
									[1] = {id = 1048 , level = 1 , cd = 9 }, ----真理裁决
									[2] = {id = 1051 , level = 1 , cd = 16 }, ----终极审判
								},
-----------------------------煌影技能列表----------------------------------------------
						[20] = {
									[1] = {id = 1292 , level = 1 , cd = 15 }, ----金球
									[2] = {id = 1293 , level = 1 , cd = 15  }, ----甩尾
									[3] = {id = 1294 , level = 1 , cd = 15 }, ---大招
								},
-----------------------------大头技能列表----------------------------------------------
						[21] = {
									[1] = {id = 1446 , level = 1 , cd = 8 }, ----天罚
									[2] = {id = 1412 , level = 1 , cd = 10  }, ----甩尾
									[3] = {id = 1413 , level = 1 , cd = 8 }, ---横扫
									[4] = {id = 1414 , level = 1 , cd = 8 }, ---纵扫
								},
----------------------------卡西迪奥技能列表----------------------------------------------
						[22] = {
									[1] = {id = 1535 , level = 1 , cd = 8 }, ----天罚
									[2] = {id = 1536 , level = 1 , cd = 10  }, ----甩尾
									[3] = {id = 1537 , level = 1 , cd = 8 }, ---横扫
									[4] = {id = 1538 , level = 1 , cd = 8 }, ---纵扫
								},
--[[----------------------------卡西迪奥技能列表----------------------------------------------
							[23 = {
									[1] = {id = 1292 , level = 1 , cd = 15 }, ----金球
									[2] = {id = 1293 , level = 1 , cd = 15  }, ----甩尾
									[3] = {id = 1294 , level = 1 , cd = 15 }, ---大招
								},]]
----------------------------艾格拉技能列表----------------------------------------------
						[24] = {
							[1] = {id = 1545 , level = 1 , cd = 8 }, ----天罚
							[2] = {id = 1546 , level = 1 , cd = 10  }, ----甩尾
							[3] = {id = 1548 , level = 1 , cd = 8 }, ---横扫
							[4] = {id = 1547 , level = 1 , cd = 8 }, ---纵扫
						},
----------------------------血石魔技能列表----------------------------------------------
						[25] = {
							[1] = {id = 1771 , level = 1 , cd = 8 }, ----天罚
							[2] = {id = 1770 , level = 1 , cd = 10  }, ----甩尾
						},
						}

function Main (aiObj) --战斗外

	local tid = aiObj:GetSelfTID()--取得自己的ID
			if tid == 13802 then -------梦幻BOSS
				boss_cast = 2
			elseif tid == 13773 then -------布鲁克BOSS
				boss_cast = 3
			--elseif tid == 11120 then -------艾尼克斯BOSS
				--boss_cast = 4
			elseif tid == 13790 then -------沙暴龙BOSS
				boss_cast = 5
			elseif tid == 13760 then -------艾琳BOSS
				boss_cast = 6
			elseif tid == 13761 then -------蛮后希娅BOSS
				boss_cast = 7
			elseif tid == 13762 then -------寒极鸟BOSS
				boss_cast = 8
			elseif tid == 13770 then -------费尔斯BOSS
				boss_cast = 9
			--elseif tid == 11126 then -------拉墨苏斯BOSS
				--boss_cast = 10
			elseif tid == 13782 then -------影煌BOSS
				boss_cast = 11
			elseif tid == 13792 then -------机械蝎子BOSS
				boss_cast = 12
			elseif tid == 13793 then -------桑德鲁BOSS
				boss_cast = 13
			elseif tid == 13791 then -------炎极鸟BOSS
				boss_cast = 14
			elseif tid == 13783 then -------西格BOSS
				boss_cast = 15
			--elseif tid == 11132 then -------加仑BOSS
				--boss_cast = 16
			elseif tid == 13763 then -------雪暴龙BOSS
				boss_cast = 17
			elseif tid == 13800 then -------大圣BOSS
				boss_cast = 18
			elseif tid == 13781 then -------真理BOSS
				boss_cast = 19
			elseif tid == 13803 then -------煌影BOSS
				boss_cast = 20
			--[[elseif tid == 11137 then -------大头BOSS
				boss_cast = 21
			elseif tid == 11138 then -------卡西迪奥
				boss_cast = 22]]
			elseif tid == 13780 then -------艾格拉
				boss_cast = 24
			elseif tid == 13772 then -------艾格拉
				boss_cast = 25
			else
				boss_cast = 0
			end
		--aiObj:Say("我出生了",1,true)
end

function Battle(aiObj)
	local k = 0
	local skill_count =  #skill_list[boss_cast]
	for k = 1, skill_count, 1 do   -----------------------------------------------------------对技能cd进行计算，得出总cd和
		--aiObj:Say("进入k值自循环，遍历所有技能cd",1,true)
		sum_cd = sum_cd + skill_list[boss_cast][k].cd -----------------------------------------叠加技能cd
		--aiObj:Say("sumcd自加，第"..k.."个cd为："..skill_list[boss_cast][k].cd.."！",1,true)
		--aiObj:Say("输出sumcd"..sum_cd.."！",1,true)
		k = k + 1
		--aiObj:Say("k自加后为："..k.."！",1,true)
	end
	----aiObj:Say("输出最终的sumcd，为"..sum_cd.."！",1,true)
	aiObj:CreateTimer(10, 5, 1, true, 0) ---------------------------------------------------开始进入循环，5S后进行策略攻击
	aiObj:CreateTimer( 11 , sum_cd, 0, true, 0) --------------------------------------------总cd时长过后再次执行定时器循环技能开始
	local skill_count =  #skill_list[boss_cast]
	--aiObj:Say("获取当前技能数量，结果"..skill_count.."！",1,true)
	--skillcountmax = skill_count + 1   -----------------------------------------------------
	--aiObj:CreateTimer( skillcountmax , sum_cd, 0, true, 0)
	--aiObj:Say("进战斗后5S创建了定时器1，准备释放第一个技能",1,true)

end

function OnScriptTimer(aiObj, timerid, remain_count, arg)---当计时器到时后如何操作。
	local i = 1
	local skill_count =  #skill_list[boss_cast]
	aiObj:Say("获取当前技能数量，结果"..skill_count.."！",1,true)
		if timerid == 10 or timerid == 11 then
			for i = 1, skill_count , 1 do
				aiObj:Say("进入for循环，此时i="..i.."!",1,true)
					if aiObj:TargetFirst() ~= ffffffffffffffff then
						local target = aiObj:TargetFirst()
						local skill = skill_list[boss_cast][i].id
						local skill_level =skill_list[boss_cast][i].level
						aiObj:CastSkill(target, skill, skill_level)
						aiObj:Say("释放技能"..skill.."!",1,true)
					end
					local t = skill_list[boss_cast][i].cd
					aiObj:Sleep(t)
					aiObj:Say("等待"..t.."S",1,true)
				end
		end

-------------------------------------------------------------------------------------------------------------------------------------------

end

function OnDeath(aiObj,idAttacker)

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


