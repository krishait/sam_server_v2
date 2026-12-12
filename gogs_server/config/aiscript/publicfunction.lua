--注意：本文件为ANSI编码

PUBFUNC = {}

--***************************************************************
--预加载自定义函数
--***************************************************************

function PUBFUNC:Test()
	return "this is a test"
end

--***************************************************************
--ScriptEvent中参数1的含义约定
--***************************************************************

PUBFUNC.ARG1 = {

	IS_ALIVE		= 0,	--参数1：ai自身是否死亡								参数2：1表示存活，2表示死亡
	AREA_ENTER		= 1,	--参数1：玩家进入buff区域							参数2：buff区域中剩余玩家人数
	AREA_LEAVE		= 2,	--参数1：玩家离开buff区域							参数2：buff区域中剩余玩家人数
	IS_IN_COMBAT	= 3,	--参数1：询问目标ai或报告自身ai是否处于战斗状态		参数2：1表示询问，2报告自身未战斗，3报告自身正在战斗
	ATTACK_TARGET	= 4,	--参数1：请求tgt_NPC攻击							参数2：要攻击的目标id
	TARGET_ID		= 5,	--参数1：询问目标ai，或报告ai自身当前目标id			参数2：0表示询问，其它整数表示自身目标id
	HEAL			= 6,	--参数1：请求或告之治疗行为							参数2：1表示请求治疗自己，2告之已对其治疗
	REBORN			= 7,	--参数1：src_NPC刷出								参数2：无
}


--***************************************************************
--脚本策略用到的全局变量在此约定
--***************************************************************

--全局变量

--各线本线变量

--各地图本地图变量（剧本专用）


--***************************************************************
--各地图NPC注册姓名在此约定
--***************************************************************

PUBFUNC.NAME = {
	--S1：威尼斯
	S1 	= {},
	--S2：希腊
	S2 	= {},
	--S3：埃及
	S3 	= {},
	--S6：小游戏测试地图
	S6 	= {
		DIRECTOR = 1,		--礼物掉落导演
	},
	--B01：灯塔剧本
	B01 = {},
	--B02：道标要塞剧本
	B02 = {},
	--B03：天空之城剧本
	B03 = {},
}

--[[*************************************
**自建函数区域,所有自建函数编写在此进行**
***************************************]]

PUBFUNC.Skill_timer_add = 100

--传入一个文本表，随机取其中一句话
function PUBFUNC.GetRandMsg(msg_list)
	local idx = math.random(1, #msg_list)
	return msg_list[idx]
end

--NPC技能释放的函数(开始计时，该函数在Battle中调用）
function PUBFUNC.SkillUseTimer(aiObj,skill_list)
	local num = 1
	for key,value in pairs(skill_list) do
		aiObj:CreateTimer(PUBFUNC.Skill_timer_add+num, skill_list[key].cooldown, 0, true, 0)
		num = num + 1
	end
end

--NPC技能释放的函数(停止所有技能计数，该函数在Battle中调用）
function PUBFUNC.SkillOffTimer(ai,skill_list)
	local num = 1
	for key,value in pairs(skill_list) do
		ai:RemoveTimer(PUBFUNC.Skill_timer_add+num)
		num = num + 1
	end
end

--NPC技能释放的函数(到时释放，该函数在OnScriptTimer中调用，需要在Battle中先调用SkillUseTimer）
function PUBFUNC.SkillUseOn(aiObj,timerid,skill_list)
	local skill_tar ={
	[0]=aiObj:GetSelf(),			--自己
	[1]=aiObj:TargetFirst(),	--仇恨列表第一个
	[2]=aiObj:TargetSecond(),	--仇恨列表第二个
	[3]=aiObj:TargetSecRand(),--仇恨列表第二名开始到最后一个的随机一个对象
	[4]=aiObj:TargetLeastHP(),--最小HP者
	[5]=aiObj:TargetMostHP(),	--最大HP者
	[6]=aiObj:TargetMostMP()	--最大MP者
	}
	for key,value in pairs(skill_list) do
		if timerid == key+PUBFUNC.Skill_timer_add then
			local hp,max_hp = aiObj:GetHP()
			if (hp/max_hp)<= skill_list[key].hpPercent then
				aiObj:CastSkill(skill_tar[skill_list[key].targetype], skill_list[key].id, skill_list[key].level)
				if skill_list[key].word ~= nil then
					aiObj:Say(skill_list[key].word)
				end
			end
		end	
	end			
end

--指定人数,返回怪物仇恨列表中指定数量的玩家ID,为一个表
function PUBFUNC.TargetRandN(aiObj,number)
	local total = aiObj:AggroCount()
	--aiObj:Say("仇恨列表中有"..total.."人")
	local aggro_table = {num=0}
	local aggro_value = 0
	for i=1,total do
		aggro_table[i],aggro_value = aiObj:AggroValue(i-1)
		aggro_table.num = aggro_table.num + 1
	end
	--aiObj:Say("累计仇恨列表中玩家"..aggro_table.num.."人")
	if number >= total then
		number = total
	end
	local res_table = {}
	for i=1,number do
		--aiObj:Say("第"..i.."次循环,共"..number.."次")
		local tmp_rand = math.random(1,aggro_table.num)
		--aiObj:Say("随机数为:"..tmp_rand)
		res_table[i] = aggro_table[tmp_rand]
		aggro_table[tmp_rand] = nil
		for j=tmp_rand,aggro_table.num do
			aggro_table[j]=aggro_table[j+1]
		end	
		aggro_table.num = aggro_table.num - 1
	end
	return res_table
end