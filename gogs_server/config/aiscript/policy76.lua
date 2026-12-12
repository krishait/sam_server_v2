--[[
	创建人：nawenqiang
	用途：影子怪
	         竞技场赛尔：830
]]--

--cd、 curcd、 curskill_index不用填写
--战士风系基础套路
local prof_skills_list = {
	[1] = 		  {
						[1] =  {
						[1] = {id = 4, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {5,6}},
						[6] = {id = 23, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
						[5] = {id = 7, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {268}},
						[4] = {id = 21, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
						[7] = {id = 819, level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 10, curskill_index = 0, extra = {8}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
  	-----------------------------------------------------------------
	--狩魔人基础套路
	[2] =			{
						[1] = 	{
                        [1] = {id = 84, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {85,86}},
                        [6] = {id = 89, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [5] = {id = 87, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {267}},
                        [4] = {id = 90, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [7] = {id = 91, level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {244,272,273,274}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
--法师水系基础套路
[3] =			{
						[1] = 	{
                        [1] = {id = 15, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {25,26}},
                        [6] = {id = 17, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [5] = {id = 19, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [4] = {id = 16, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 4, curskill_index = 0, extra = {251}},
                        [7] = {id = 18, level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 4, curskill_index = 0, extra = {24}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
 --舞娘初始
 [4] =   {
      [1] =  {
                        [1] = {id = 59, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {60,61}},
                        [6] = {id = 62, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {677,678}},
                        [5] = {id = 63, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
                        [4] = {id = 64, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
                        [7] = {id = 65, level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
						[8] = {id = 707, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
						[9] = {id = 679, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
						[10] = {id = 686, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
						[11] = {id = 696, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
						[12] = {id = 700, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	--------------------------------------------------------------
  	--游侠初始
 [5] =   {
      [1] =  {
                        [1] = {id = 1056, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {1057,1058}},
                        [6] = {id = 1071, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 4, curskill_index = 0, extra = {1072,1073}},
                        [5] = {id = 1095, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [4] = {id = 1103, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [7] = {id = 1112, level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
  	-----------------------------------------------------------------
	--战士风系符文3
	[6] =			{
						[1] = 	{
									[1] = {id = 4, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {5,6}},
									[4] = {id = 152, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {204}},
									[5] = {id = 145, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {195}},
									[6] = {id = 138, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 159,level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {373,421,422,423}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
  	-----------------------------------------------------------------
	 	--战士光系符文1
	[7] =			{
						[1] = 	{
									[1] = {id = 132, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {133,134}},
									[4] = {id = 487, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {260}},
									[5] = {id = 146, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {386}},
									[6] = {id = 139, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 160,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {389,427,428,429}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	--------------------------------------------------------------
  	--战士光系符文2
	[8] =			{
						[1] = 	{
									[1] = {id = 132, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {133,134}},
									[4] = {id = 154, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {261}},
									[5] = {id = 147, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {386}},
									[6] = {id = 140, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 161,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {391,424,425,426}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
  	-----------------------------------------------------------------
	--战士光系符文3
	[9] =			{
						[1] = 	{
									[1] = {id = 132, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {133,134}},
									[4] = {id = 155, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {262}},
									[5] = {id = 148, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {387}},
									[6] = {id = 141, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 162,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {390,430,431,432}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
  	-----------------------------------------------------------------
	--狩魔人暗系符文1
	[10] =			{
						[1] = 	{
									[1] = {id = 84, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {85,86}},
									[4] = {id = 110, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[5] = {id = 107, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {267}},
									[6] = {id = 104, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 91,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {244,272,273,274}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
	--狩魔人暗系符文2
	[11] =			{
						[1] = 	{
									[1] = {id = 84, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {85,86}},
									[4] = {id = 111, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[5] = {id = 108, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {267}},
									[6] = {id = 105, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 91,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {244,272,273,274}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
	--狩魔人暗系符文3
	[12] =			{
						[1] = 	{
									[1] = {id = 84, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {85,86}},
									[4] = {id = 112, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[5] = {id = 109, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {267}},
									[6] = {id = 106, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 91,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {244,272,273,274}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
	--狩魔人火系符文1
	[13] =			{
						[1] = 	{
									[1] = {id = 113, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {114,115}},
									[4] = {id = 129, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[5] = {id = 125, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {399}},
									[6] = {id = 121, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 116,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {395,396,397,398}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
	--狩魔人火系符文2
	[14] =			{
						[1] = 	{
									[1] = {id =113, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {114,115}},
									[4] = {id = 130, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[5] = {id = 126, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {399}},
									[6] = {id = 122, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 91,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {395,396,397,398}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
	--狩魔人火系符文3
	[15] =			{
						[1] = 	{
									[1] = {id = 113, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {114,115}},
									[4] = {id = 131, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[5] = {id = 127, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {401}},
									[6] = {id = 123, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 91,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {395,396,397,398}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
	--法师火系符文1
[16] =			{
						[1] = 	{
									[1] = {id = 15, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {25,26}},
									[4] = {id = 321, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {322}},
									[5] = {id = 303, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[6] = {id = 299, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 333,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {336}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
	--法师火系符文2
[17] =			{
						[1] = 	{
									[1] = {id = 15, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {25,26}},
									[4] = {id = 323, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {324}},
									[5] = {id = 304, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[6] = {id = 300, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 334,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {337}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
	--法师火系符文3
[18] =			{
						[1] = 	{
									[1] = {id = 15, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {25,26}},
									[4] = {id = 325, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {326}},
									[5] = {id = 305, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[6] = {id = 301, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 335,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {338,367,368,369,370}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
	--法师水系符文1
[19] =			{
						[1] = 	{
									[1] = {id = 345, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {346,347}},
									[4] = {id = 327, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {330}},
									[5] = {id = 306, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[6] = {id = 310, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 342,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {339}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
	--法师水系符文2
[20] =			{
						[1] = 	{
									[1] = {id = 345, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {346,347}},
									[4] = {id = 328, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {331}},
									[5] = {id = 307, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[6] = {id = 311, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 343,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {340}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
	--法师水系符文3
[21] =			{
						[1] = 	{
									[1] = {id = 345, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {346,347}},
									[4] = {id = 329, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {332}},
									[5] = {id = 308, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {359}},
									[6] = {id = 312, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 344,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {341}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	---------------------------------------------------------------
	--战士光系基础套路
	[22] =			{
						[1] = 	{
									[1] = {id = 132, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {133,134}},
									[4] = {id = 149, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {259}},
									[5] = {id = 142, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {386}},
									[6] = {id = 135, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
									[7] = {id = 156,level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {388,412,413,414}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
  	-----------------------------------------------------------------
--光系舞娘
 [23] =   {
      [1] =  {
                        [1] = {id = 59, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {60,61}},
                        [6] = {id = 752, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {753,754}},
                        [5] = {id = 689, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [4] = {id = 695, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [7] = {id = 703, level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },

	-----------------------------------------------------------------
--暗系舞娘
 [24] =   {
      [1] =  {
                        [1] = {id = 707, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {708,709}},
                        [6] = {id = 685, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
                        [5] = {id = 692, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [4] = {id = 699, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
                        [7] = {id = 706, level = 1, weight = 170, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
	[25] =			{
						[1] = 	{
								[1] = {id = 707, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {60,61}},
								[6] = {id = 679, level = 1, weight = 160, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {677,678}},
								[5] = {id = 686, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								[4] = {id = 696, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								[7] = {id = 700, level = 1, weight = 17000, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								[8] = {id = 59, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {}},
								[9] = {id = 62, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								[10] = {id = 63, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								[11] = {id = 64, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								[12] = {id = 65, level = 1, weight = 0, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 3, curskill_index = 0, extra = {}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 1,		--智能等级
									["output_reg_max"] = 3,			--最佳最大区间
									["output_reg_min"] = 1,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.5,				--区间内移动概率
									["movrate4"] = 0.5,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
								},

--舞娘暗系符文

--混乱雨林战士
	[26] = 		  {
						[1] =  {
						[1] = {id = 4, level = 1, weight = 5, addweight = 1, aiaddweight = 5000, word = "基础攻击技能1", cd = 0, curcd = 0, duration = 1, curskill_index = 0, extra = {5,6}},
						[6] = {id = 1517, level = 1, weight = 300, addweight = 1, aiaddweight = 5000, word = "群体技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
						[5] = {id = 1519, level = 1, weight = 100, addweight = 1, aiaddweight = 5000, word = "控制技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
						[4] = {id = 1518, level = 1, weight = 140, addweight = 1, aiaddweight = 5000, word = "防御技能", cd = 0, curcd = 0, duration = 5, curskill_index = 0, extra = {}},
						[7] = {id = 1520, level = 1, weight = 150, addweight = 1, aiaddweight = 5000, word = "爆发技能", cd = 0, curcd = 0, duration = 10, curskill_index = 0, extra = {}},
								},
						[2] = 	{
									["shiftid"] = 5,				--位移技能对应skills_list索引，无位移技能用0
									["intelligent_level"] = 3,		--智能等级
									["output_reg_max"] = 4,			--最佳最大区间
									["output_reg_min"] = 2,			--最佳最小区间

									["radius"] = 40,				--扫描敌人半径

									--移动概率
									["movrate3"] = 0.1,				--区间内移动概率
									["movrate4"] = 1,				--不可攻击状态区间内移动概率

									--转火概率
									["turnfire2_rate"] = 0.01,		--目标身上获得无敌BUFF时，切换目标概率
									["turnfire3_rate"] = 0.5,		--集火时，切换目标概率
									["turnfire3_subrate"] = 0.1,	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
									["turnfire_hprate"] = 0.3, 		--集火时，一个敌方单位的血量低于30%时
									["turnfire_rate"] = 0.8,		--距离转火概率

									--技能
									["objnum"] = 3,					--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
								},
                    },
				}
---进入战斗时
local battlein_string = {
							[1] = "来与我一战吧！",
							[2] = "居然敢来挑战我？！",
							[3] = "为什么非要选中我啊！！",
						}

---成功释放控制技能时
local castskill_string = {
							[1] = "我已经控制了目标，快来集火他！",
							[2] = "这家伙被我控制了，使劲抽他啊！",
							[3] = "你倒是动一下试试啊！哈哈哈！",
						 }


local hprate1 = 0.3 	---自身血量低于30%时喊话
local hprate1_string = {
							[1] = "我快不行了，快来救我啊！",
							[2] = "我跟你拼了！",
							[3] = "打不过啦，我能投降么？",
						}

---杀死一个目标时
local killobj_string = {
							[1] = "我的手上又添一枚亡魂！",
							[2] = "这么弱，一个能打的都没有么？",
							[3] = "知道我的厉害了吧！",
						}


---自己死亡时
local death_string = {
						[1] = "不是我太弱，实在是敌人太强了……",
						[2] = "不怕神一样的对手，就怕……",
						[3] = "下一次，我会更强！",
					 }








-------------------------------------------------------------------------------------------------------------------------

bit={data32={}}

for i=1,32 do
    bit.data32[i]=2^(32-i)
end

function bit:d2b(arg)
    local   tr={}
    for i=1,32 do
        if arg >= self.data32[i] then
        tr[i]=1
        arg=arg-self.data32[i]
        else
        tr[i]=0
        end
    end
    return   tr
end   --bit:d2b

function bit:b2d(arg)
    local   nr=0
    for i=1,32 do
        if arg[i] ==1 then
        nr=nr+2^(32-i)
        end
    end
    return  nr
end   --bit:b2d

function bit:_xor(a,b)
    local   op1=self:d2b(a)
    local   op2=self:d2b(b)
    local   r={}

    for i=1,32 do
        if op1[i]==op2[i] then
            r[i]=0
        else
            r[i]=1
        end
    end
    return  self:b2d(r)
end --bit:xor

function bit:_and(a,b)
    local   op1=self:d2b(a)
    local   op2=self:d2b(b)
    local   r={}

    for i=1,32 do
        if op1[i]==1 and op2[i]==1 then
            r[i]=1
        else
            r[i]=0
        end
    end
    return  self:b2d(r)

end --bit:_and

function bit:_or(a,b)
    local   op1=self:d2b(a)
    local   op2=self:d2b(b)
    local   r={}

    for i=1,32 do
        if  op1[i]==1 or op2[i]==1 then
            r[i]=1
        else
            r[i]=0
        end
    end
    return  self:b2d(r)
end --bit:_or

function bit:_not(a)
    local   op1=self:d2b(a)
    local   r={}

    for i=1,32 do
        if  op1[i]==1   then
            r[i]=0
        else
            r[i]=1
        end
    end
    return  self:b2d(r)
end --bit:_not

function bit:_rshift(a,n)
    local   op1=self:d2b(a)
    local   r=self:d2b(0)

    if n < 32 and n > 0 then
        for i=1,n do
            for i=32,1,-1 do
                op1[i+1]=op1[i]
            end
            op1[1]=0
        end
    r=op1
    end
    return  self:b2d(r)
end --bit:_rshift

function bit:_lshift(a,n)
    local   op1=self:d2b(a)
    local   r=self:d2b(0)

    if n < 32 and n > 0 then
        for i=1,n   do
            for i=1,31 do
                op1[i]=op1[i+1]
            end
            op1[32]=0
        end
    r=op1
    end
    return  self:b2d(r)
end --bit:_lshift


local STATE_SILENT            = 0x20000000   --是否沉默
local STATE_MELEE             = 0x40000000   --是否禁攻
local STATE_IDLE              = 0x80000000   --是否击晕



local targetid
local self_worldid

local skills_list
local shiftid				--位移技能对应skills_list索引，无位移技能用0
local intelligent_level 	--智能等级
local output_reg_max  		--最佳最大区间
local output_reg_min 		--最佳最小区间

local radius 				--扫描敌人半径
local off = 0            --判断血量时的开关

--移动概率
local movrate3  			--区间内移动概率
local movrate4  			--不可攻击状态区间内移动概率

--转火概率
local turnfire2_rate 		--目标身上获得无敌BUFF时，切换目标概率
local turnfire3_rate 		--集火时，切换目标概率
local turnfire3_subrate 	--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
local turnfire_hprate 		--集火时，一个敌方单位的血量低于30%时
local turnfire_rate 		--距离转火概率

--技能
local objnum 				--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
local cur_luck_skill_id = 0 --魔灵缘分技能
local cur_luck_skill_level = 0 --魔灵缘分技能
local cast_luck_skill_hprate = 0.3 --释放魔灵缘分技能Hp比例
local cast_luck_skill_cd = 60 --释放魔灵缘分技能cd
local cast_luck_skill_tm = 0 --释放魔灵缘分技能tn

function FillMonInfo(i)

	skills_list = prof_skills_list[i][1]

	shiftid = prof_skills_list[i][2]["shiftid"]								--位移技能对应skills_list索引，无位移技能用0
	intelligent_level = prof_skills_list[i][2]["intelligent_level"]				--智能等级
	output_reg_max = prof_skills_list[i][2]["output_reg_max"]					--最佳最大区间
	output_reg_min = prof_skills_list[i][2]["output_reg_min"]					--最佳最小区间

	radius = prof_skills_list[i][2]["radius"]									--扫描敌人半径

	--移动概率
	movrate3 = prof_skills_list[i][2]["movrate3"]								--区间内移动概率
	movrate4 = prof_skills_list[i][2]["movrate4"]								--不可攻击状态区间内移动概率

	--转火概率
	turnfire2_rate = prof_skills_list[i][2]["turnfire2_rate"]					--目标身上获得无敌BUFF时，切换目标概率
	turnfire3_rate = prof_skills_list[i][2]["turnfire3_rate"]					--集火时，切换目标概率
	turnfire3_subrate = prof_skills_list[i][2]["turnfire3_subrate"]				--集火时，如果自己的当前目标的血量低于该目标或者也处于眩晕状态，则降低这个概率
	turnfire_hprate = prof_skills_list[i][2]["turnfire_hprate"] 				--集火时，一个敌方单位的血量低于30%时
	turnfire_rate = prof_skills_list[i][2]["turnfire_rate"]						--距离转火概率

	--技能
	objnum = prof_skills_list[i][2]["objnum"]									--自身范围内的敌对目标数目大于N的时候提高群体技能的权重值
end

function SkillHandler(aiObj,skillid,curtimerid)

	if(targetid == 0) then
		targetid = aiObj:TargetFirst()
	end

	--if targetid ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetid) then
	if targetid ~= ffffffffffffffff  then

		local allweight = 2
		local res, x1, y1, z1, _, _, _, hp, _, _, _, max_hp, _, _, worldid, iszombie = aiObj:QueryObject(targetid)
		if res == true and worldid == self_worldid and iszombie == false then
			--挑选技能

			--local curtm = os.time()
			local curtm = aiObj:GetSystemTime()
			local tmptable = {}
			for k,v in pairs(skills_list) do
				if v and (type(v) == "table")then

					--aiObj:Say("curtm=" .. curtm .. "cd=" .. v.curcd + v.cd,0)
					if curtm >= (v.cd + v.curcd) or v.curskill_index > 0 then
						tmptable[#tmptable + 1] = {ind = k,id = v.id,weight = v.weight}

						if k == 4 then
							if aiObj:CheckCurSkillType(targetid,0) or aiObj:CheckCurSkillType(targetid,1) then
								tmptable[#tmptable].weight = tmptable[#tmptable].weight + v.addweight * intelligent_level
							end
						elseif k == 5 then
							--aiObj:Say("max_hp = " .. max_hp .. "hp = " .. hp,0)
							tmptable[#tmptable].weight = tmptable[#tmptable].weight + v.addweight * hp / max_hp
						elseif k == 6 then
							if aiObj:AggroCount() > objnum then
								tmptable[#tmptable].weight = tmptable[#tmptable].weight + v.addweight
							end
						elseif k == 7 then
							tmptable[#tmptable].weight = tmptable[#tmptable].weight + v.addweight * intelligent_level
						end

						if v.curskill_index > 0 then
							tmptable[#tmptable].weight = tmptable[#tmptable].weight + v.aiaddweight
						end

						allweight = allweight + tmptable[#tmptable].weight
					else

					end
				end
			end

			if allweight > 50000 then
				allweight = 50000
			end

			local tarind = 0
			if #tmptable > 0 then
				local randweight = math.random(1,allweight)
				--aiObj:Say("randweight = " .. randweight,0)

				table.sort(tmptable,function(x,y) return x.weight > y.weight end)
				local all = 0
				for k,v in ipairs(tmptable) do
					if(v and (type(v) == "table")) then
						--aiObj:Say("kill = " .. v.id .. " weight = " .. v.weight ,0)
						all = all + v.weight
						if(all >= randweight) then
							tarind = v.ind
							break
						end
					end
				end
			else
				if aiObj:AddTimerCount(3) == false then
					aiObj:CreateTimer(3, 1, 1, true, 0)
				end
				return
			end

			--释放技能
			if tarind ~= 0 then

				local finalsid = 0
				if skills_list[tarind].curskill_index > 0 then
					local ind = skills_list[tarind].curskill_index
					finalsid = skills_list[tarind].extra[ind]
				else
					finalsid = skills_list[tarind].id
				end

				if cur_luck_skill_id > 0 and curtm - cast_luck_skill_tm > cast_luck_skill_cd then
					local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取当前血量和最大血量
	        		local boss_hprate = boss_hp / boss_maxhp --- 计算当前血量百分比
	        		if boss_hprate < cast_luck_skill_hprate then
	        			finalsid = cur_luck_skill_id
	        		end
	        	end
				--aiObj:Say("finalsid = " .. finalsid,0)

				local high,low = aiObj:GetSelfState()
				--aiObj:Say("aiObj:GetSelfState() = " .. st,0)
				if 	bit:_and(high,STATE_SILENT) ~= 0  or bit:_and(low,STATE_SILENT) ~= 0
					or bit:_and(high,STATE_MELEE) ~= 0 or bit:_and(low,STATE_MELEE) ~= 0
					or bit:_and(high,STATE_IDLE) ~= 0 or bit:_and(low,STATE_IDLE) ~= 0 then

					---aiObj:Say("distance > skilldis 同时被控状态",0)
					if aiObj:AddTimerCount(3) == false then
						aiObj:CreateTimer(3, 1, 1, true, 0)
					end
					return
				end

				local x2,y2,z2 = aiObj:GetSelfPos()
				local distance = ((x2-x1)^2 + (z2-z1)^2)^0.5
				local skilldis = aiObj:GetSkillDistance(finalsid,targetid)
				--aiObj:Say("skilldis = " .. skilldis,0)
				if distance > skilldis then
					if shiftid > 0 and curtm < (skills_list[shiftid].curcd + skills_list[shiftid].cd) then

						---aiObj:Say("distance > skilldis 同时位移技能CD中",0)
						if aiObj:AddTimerCount(3) == false then
							aiObj:CreateTimer(3, 1, 1, true, 0)
						end
						return
					else
                        if shiftid > 0 then
                                --aiObj:Say("释放技能" .. shiftid,0)
                                local shift_dis = aiObj:GetSkillDistance(shiftid,targetid)
                                if shift_dis >= distance then
                                        aiObj:ClearAITask()
                                        aiObj:CastSkill(targetid, shiftid, skills_list[shiftid].level)
                                        return
                                end
                        end

						if aiObj:AddTimerCount(3) == false then
							aiObj:CreateTimer(3, 1, 1, true, 0)
						end
						return
                        ---aiObj:Say("无位移技能",0)
					end
				else
					--aiObj:Say("释放技能" .. finalsid,0)
					aiObj:ClearAITask()
					if finalsid == cur_luck_skill_id then
						aiObj:CastSkill(targetid, finalsid, cur_luck_skill_level)
					else
						aiObj:CastSkill(targetid, finalsid, skills_list[tarind].level)
					end
				end
			else
				---aiObj:Say("tarind == ",0)
				if aiObj:AddTimerCount(3) == false then
					aiObj:CreateTimer(3, 1, 1, true, 0)
				end
				return
			end
		else
			---aiObj:Say("目标无效！",0)
			if aiObj:AddTimerCount(3) == false then
				aiObj:CreateTimer(3, 1, 1, true, 0)
			end
			return
		end
	else
		---aiObj:Say("无目标！",0)
		if aiObj:AddTimerCount(3) == false then
			aiObj:CreateTimer(3, 1, 1, true, 0)
		end
		return
	end

end

function ShadowMove(aiObj)
	if targetid ~= ffffffffffffffff and aiObj:IsTargetPlayer(targetid) then
		---aiObj:Say("移动有目标！",0)
		local res,x1,y1,z1,gender,level,hp,mp,tid,leagueid = aiObj:QueryObject(targetid)
		if res == true  then

			local x2,y2,z2 = aiObj:GetSelfPos()
			local distance = ((x2-x1)^2 + (z2-z1)^2)^0.5
			--aiObj:Say(distance,0)
			local high,low = aiObj:GetSelfState()
			--aiObj:Say("aiObj:GetSelfState() = " .. high .. low,0)

--[[			if bit:_and(low,STATE_MELEE) ~= 0 or bit:_and(high,STATE_MELEE) ~= 0 or bit:_and(low,STATE_SILENT) ~= 0 or bit:_and(high,STATE_SILENT) ~= 0 then
				if(intelligent_level * movrate4 >= math.random()) then
					local randdis = math.random(output_reg_min,output_reg_max)
					local randangle = math.random(0,360);
					z2 = z1 + math.sin(randangle) * randdis
					x2 = x1 + math.cos(randangle) * randdis
					aiObj:Say("被控状态移动啦！",0)
					--aiObj:AddMoveTask(x2,y2,z2)
					--aiObj:MoveTo(x2,y2,z2)
				end		--]]
			if distance > output_reg_max then
				local movdis = distance - output_reg_max + (output_reg_max - output_reg_min)/2
				z2 = z2 - movdis/distance * (z2-z1)
				x2 = x2 - movdis/distance * (x2-x1)
				---aiObj:Say("超过最大距离移动啦！" .. "x2" .. x2 .. "z2" .. z2,0)
				--aiObj:AddMoveTask(x2,y2,z2)
				aiObj:MoveTo(x2,y2,z2)
			elseif distance < output_reg_min then
				z2 = z2 + output_reg_min * (z2 - z1) / distance
				x2 = x2 + output_reg_min * (x2 - x1) / distance
				---aiObj:Say("小于最小距离移动啦！" .. "x2" .. x2 .. "z2" .. z2,0)
				--aiObj:AddMoveTask(x2,y2,z2)
				aiObj:MoveTo(x2,y2,z2)
			elseif distance <= output_reg_max and distance >= output_reg_min then
				if(intelligent_level * movrate3 >= math.random()) then
					local randdis = math.random(output_reg_min,output_reg_max)
					local randangle = math.random(0,360);
					z2 = z1 + math.sin(randangle) * randdis
					x2 = x1 + math.cos(randangle) * randdis
					---aiObj:Say("区间内移动啦！" .. "x2" .. x2 .. "z2" .. z2,0)
					--aiObj:AddMoveTask(x2,y2,z2)
					aiObj:MoveTo(x2,y2,z2)
				end
			end
		end
	end
end

--[[
allskill =
{
	[1] button =
		{
			[1] = level,
			[2] = skill_id,
			...
		}
	[2] =
		{
			[1] = level,
			[2] = skill_id,
			...
		}
		。。。
}
--]]

function FillAllSkillInfo(aiObj)
	local allskill, luck_skill_id, luck_skill_level = aiObj:GetPortraitSkillInfo()
	--aiObj:Say("FillAllSkillInfo",0)

	if #allskill > 0 then
		--print("#allskill" .. #allskill)

		for k = 1, #allskill do
			local v = allskill[k]
		--for k,v in pairs(allskill) do
			--if k and v then
			if v then
				if #v > 0 then
					--print("#v = " .. #v)

					local index = 0

					if k == 1 then
						index = 6
					elseif k == 2 then
						index = 5
					elseif k == 3 then
						index = 4
					elseif k == 4 then
						index = 7
					elseif k == 5 then
						index = 1
					end
					--print("index = " .. index)
					skills_list[index].extra = {}

					local extra_ind = 1
					for k1,v1 in pairs(v) do
						--print("k1=" .. k1 .. "v1=" .. v1)

						if k1 and v1 then
							if k1 == 1 then
								skills_list[index].level = v1
							elseif k1 == 2 then
								skills_list[index].id = v1
							else
								skills_list[index].extra[extra_ind] = v1
								extra_ind = extra_ind + 1
							end
						end
					end

				end
			end
		end
	end

	if luck_skill_id then
		cur_luck_skill_id = luck_skill_id
		cur_luck_skill_level = luck_skill_level
	end
end

function LearnSkill(aiObj)
	for k,v in pairs(skills_list) do
		if v and (type(v) == "table")then
			aiObj:LearnSkillToTemplateLevel(v.id)
		end
	end

end

function Main(aiObj)--主函数，在非战斗状态会被持续执行
	local tid = aiObj:GetSelfTID()
	if  tid == 13029 then ------------------zs出生
		aiObj:Say("$dialog3372",1,0)
	elseif  tid == 13030 then ------------------fs出生
		aiObj:Say("$dialog3373",1,0)
	elseif  tid == 13031 then ------------------wn出生
		aiObj:Say("$dialog3374",1,0)
	end
	---aiObj:Say("我在战斗外！",0)
	math.randomseed(tostring(os.time()):reverse():sub(1, 6))
	local prof_id = aiObj:GetFakeProfID()
	FillMonInfo(prof_id)
	LearnSkill(aiObj)
	FillAllSkillInfo(aiObj)
	--aiObj:Say("Main",0)

	--if prof_id == 2 then
	--	aiObj:Say("i'm deamon")
	--	skills_list = prof_skills_list[2]
	--end

	while 1 do
		aiObj:ScanEnemy(radius,true,false)
		aiObj:Sleep(1)
	end
end


function Battle(aiObj)--战斗函数，每次战斗开始都会从头开始持续执行，战斗结束后此执行会被取消
	---aiObj:Say("我进战斗啦！",0)
	local tid = aiObj:GetSelfTID()
	if  tid == 13032 then
		aiObj:CastSkill(13032, 1598, 1) --------------------------------------战士黑化
		aiObj:Say("$dialog3375",1,0)
	elseif tid == 13033 then
		aiObj:CastSkill(13033, 1598, 1)--------------------------------------法师黑化
		aiObj:Say("$dialog3376",1,0)
	elseif tid == 13034 then
		aiObj:CastSkill(13034, 1598, 1)--------------------------------------舞娘黑化
		aiObj:Say("$dialog3377",1,0)
	 end

	targetid = 0
	self_worldid = aiObj:GetSelfWorldID()

	---aiObj:Say("self_worldid = " .. self_worldid,0)

	for k,v in pairs(skills_list) do
		if(v and (type(v) == "table")) then
			local skillcd = aiObj:GetSkillCD(v.id,v.level);
			---aiObj:Say("skillcd=" .. skillcd,0)
			v.cd = skillcd / 1000
		end
	end

    if targetid == 0 then
        targetid = aiObj:TargetFirst()
        if targetid ~= ffffffffffffffff then
			aiObj:StartMoveWhileSkilling(output_reg_min,output_reg_max,targetid,intelligent_level,movrate4,movrate3)
        else
            targetid = 0
        end
    end

	if targetid ~= 0 then
        aiObj:CreateTimer(1, 2, 0, true, 0)	--- 创建1号定时器(用于血量检查定时器）

        aiObj:CreateTimer(2, 1, 0, true, 0)	--- 创建2号定时器(用于转火）

        aiObj:CreateTimer(3, 1, 1, true, 0)	--- 创建3号定时器（用于技能释放）
    end
end

function OnDeath(aiObj,idAttacker)--当AI对象死亡时会被调用
	local tid = aiObj:GetSelfTID()
	if  tid == 830 then
		     aiObj:Say(aiObj:GetString(200, 5),0)
		 elseif tid == 1006 then
			 aiObj:Say(aiObj:GetString(200, 6),0)
		 elseif tid == 1007 then
			 aiObj:Say(aiObj:GetString(200, 7),0)
		 elseif tid == 1008 then
			 aiObj:Say(aiObj:GetString(200, 8),0)
		 elseif tid == 8187 then
			 aiObj:Say(aiObj:GetString(200, 14),0)
		 elseif tid == 8189 then
			 aiObj:Say(aiObj:GetString(200, 15),0)
		 elseif  tid ~=830 and tid ~=1006 and tid ~=1007 and tid ~=1008 and tid ~=8187 and tid ~=8189 then
		     local ind = math.random(1,#death_string);
			 --aiObj:Say(death_string[ind],0)
	 end
end

function OnReborn(aiObj)--当AI对象死亡后又重新刷出时进行调用， 此时应做必要的清理操作

end
function OnStartCombat(aiObj)--当战斗开始时调用，此调用早于Battle开始执行

end
function OnEndCombat(aiObj)--战斗结束时调用

end

function OnPathEnd(aiObj,pathid)--当走完一条路线时调用

end
function OnKillTarget(aiObj,idWho)--当杀死一个对象时调用
	local ind = math.random(1,#killobj_string);
	--aiObj:Say(killobj_string[ind],0)
end
function OnGreeting(aiObj,who,faction)--当服务NPC呗玩家对话时调用

end

function OnScriptEvent(aiObj, who, param1, param2) --当其他NPC给此对象发送策略时调用
	--玩家进入buf区域后，是会给怪物发送Event的，可以在脚本中定义收到Event后的行为.
	--who是玩家id, param1为1时表示进入，为2时表示离开, param2为当前区域的人数。

end

function OnSkillAttacked(aiObj, who, master, skill_id)--当其它对象用某技能id攻击ai时调用 who-攻击者，master－若被宠物攻击，其主人id

end
local off = 0
function OnScriptTimer(aiObj, timerid, remain_count, arg)
	---用于血量检查定时器
    if timerid == 1 then
    	---aiObj:Say("定时器1到了,检查血量！",0)
        local boss_hp, boss_maxhp = aiObj:GetSelfHP() --- 获取当前血量和最大血量
        local boss_hprate = boss_hp / boss_maxhp --- 计算当前血量百分比
		local tid = aiObj:GetSelfTID()
		if boss_hprate < hprate1 and tid == 830 and off == 0 then
		     aiObj:Say(aiObj:GetString(200, 9),0)
			 off = 1
		 elseif boss_hprate < hprate1 and tid == 1006 and off == 0 then
			 aiObj:Say(aiObj:GetString(200, 10),0)
			 off = 1
		 elseif boss_hprate < hprate1 and tid == 1007 and off == 0 then
			 aiObj:Say(aiObj:GetString(200, 11),0)
			 off = 1
		 elseif boss_hprate < hprate1 and tid == 1008 and off == 0 then
			 aiObj:Say(aiObj:GetString(200, 12),0)
			 off = 1
		 elseif boss_hprate < hprate1  and tid ~=830 and tid ~=1006 and tid ~=1007 and tid ~=1008 and off == 0 then
			 local ind = math.random(1,#hprate1_string);
			 ---aiObj:Say(hprate1_string[ind],0)
			 off = 1
		end

	---用于转火
	elseif timerid == 2 then
		---aiObj:Say("定时器2到了，挑选目标！",0)

        if targetid ~= ffffffffffffffff then
	        local oldtid = targetid
			local x2,y2,z2 = aiObj:GetSelfPos()
			local r, _, _, _, _, _, _, hp, _, _, _, _, high, low, worldid, iszombie = aiObj:QueryObject(targetid)

			if r ~= true or worldid ~= self_worldid or iszombie == true then
				aiObj:RemoveAggroTar(targetid)
				targetid = aiObj:TargetNear()
				if targetid ~= ffffffffffffffff then
					aiObj:ChangeTarget(targetid)
				end
				return
			end

	        local alltarget = aiObj:GetAllTargetid()
			if oldtid == targetid and #alltarget > 0 then
				if r == true then
					local tmprate = turnfire3_rate

					local tmptable = {}
					for k,v in pairs(alltarget) do
						if v and v ~= targetid then
							local r, _, _, _, _, _, _, hp1, _, _, _, max_hp, high, low = aiObj:QueryObject(v)
							--aiObj:Say("max_hp=" .. max_hp,0)
							--aiObj:Say("st=" .. high .. low,0)
							if r == true then
								local hprate = hp1 / max_hp
								if hprate < turnfire_hprate or bit:_and(high,STATE_IDLE) ~= 0  or bit:_and(low,STATE_IDLE) ~= 0 then
									tmptable[#tmptable + 1] = {id = v,hp = hp1}
								end
							end
						end
					end
					---aiObj:Say("集火 #tmptable > 0",0)

					if(#tmptable > 0) then
						local tmpind= math.random(1,#tmptable)
						if tmptable[tmpind].hp > hp or bit:_and(high,STATE_IDLE) or bit:_and(low,STATE_IDLE) then
							tmprate = tmprate - turnfire3_subrate
						end

						if math.random() <= intelligent_level * tmprate then
							targetid = tmptable[tmpind].id
							---aiObj:Say("集火",0)
						end
					end
				end
			end

			if oldtid == targetid then
				local res,lefttm = aiObj:GetInvincibleBuffInfo(targetid)

				---aiObj:Say("转火 InvincibleBuff",0)

				if res == true and lefttm > 2 then
					---aiObj:Say("lefttm" .. lefttm,0)
					local tmptable = {}
					for k,v in pairs(alltarget) do
						if v and v ~= targetid then
							local r,x1,y1,z1 = aiObj:QueryObject(v)
							if r == true then
								local distance = ((x2-x1)^2 + (z2-z1)^2)^0.5
								if distance <= output_reg_max and distance >= output_reg_min then
									tmptable[#tmptable + 1] = v
								end
							end
						end
					end

					if(#tmptable > 0) then
						if math.random() <= intelligent_level * turnfire2_rate then
							targetid = tmptable[math.random(1,#tmptable)]
						end
					end
				end
			end

	        if oldtid == targetid then
				--aiObj:Say("根据距离转火",0)
	        	if math.random() <= turnfire_rate then
	        		targetid = aiObj:TargetNear()
		     		---aiObj:Say("根据距离转火" .. targetid,0)
		     	end
	        end

	        if oldtid ~= targetid then
				aiObj:ChangeTarget(targetid)
	        end
		else
			targetid = aiObj:TargetNear()
			if targetid ~= ffffffffffffffff then
				aiObj:ChangeTarget(targetid)
			end
        end


	elseif timerid == 3 then
		---aiObj:Say("定时器3到了,选放技能！",0)
		SkillHandler(aiObj,0,3)
	elseif timerid == 4 then
		---aiObj:Say("定时器4到了,选放技能！",0)
		--SkillHandler(aiObj,0,4)

--[[	elseif timerid == 11 then
		aiObj:Say("定时器" .. 11 .. "到了",0)
		skills_list[1].curskill_index = 0--]]
	else
		for k,v in pairs(skills_list) do
			if timerid == (k+10) then
				---aiObj:Say("定时器" .. k+10 .. "到了",0)
				v.curskill_index = 0
				return
			end
		end
	end
end


function OnMoveToEnd()--当moveto结束后调用
end

function InstOnPlayerAccess(aiObj, who, action)--当玩家进入或退出副本时调用
	--who是玩家id, action为玩家行为,1表示进入,2表示离开,该函数只作用于玩家,对宠物不起作用

end
function InstOnDeath(aiObj, killer, master, victim) --当副本内玩家或怪物死亡时调用
	--killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id

end
function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level) --当副本内怪物使用技能时调用,仅限首领级怪物
	--caster为释放者id,target为其目标id,skill_id为使用的技能id,skill_level为使用技能的等级
end

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end

function OnSkillStart(aiObj, skillid)				---当自身技能开始时调用
	--aiObj:Say("OnSkillStart " .. skillid .. "tm" .. tm,0)

	local tm = aiObj:GetSystemTime()
	if cur_luck_skill_id == skillid then
		cast_luck_skill_tm = tm
		return
	end

	for k,v in pairs(skills_list) do
		if(v and (type(v) == "table")) then
			--aiObj:Say("v.id = " .. v.id,0)
			if v.id == skillid then

				v.curcd = tm
				if #v.extra > 0 and v.curskill_index == 0 then
						--aiObj:Say("#v.extra > 0 and v.curskill_index == 0" .. skillid,0)

						v.curskill_index = v.curskill_index + 1
						aiObj:RemoveTimer(k+10)
						aiObj:CreateTimer(k+10, v.duration, 1, true, 0)
				end
				return

			elseif #v.extra > 0 and v.curskill_index > 0 then
				--aiObj:Say("#v.extra > 0 and v.curskill_index > 0" .. skillid,0)
				if v.extra[v.curskill_index] == skillid then

					if v.curskill_index >= #v.extra then
						v.curskill_index = 0
						aiObj:RemoveTimer(k+10)
					else
						v.curskill_index = v.curskill_index + 1
						aiObj:RemoveTimer(k+10)
						aiObj:CreateTimer(k+10, v.duration, 1, true, 0)
					end

					return
				end
			end
		end
	end
end

local last_skillend_tm = 0

function OnSkillEnd(aiObj, skillid)				---当自身技能结束调用
	--aiObj:Say("OnSkillEnd SkillHandler",0)
	if aiObj:AddTimerCount(3) == false then
			aiObj:CreateTimer(3, 1, 1, true, 0)
	end
	--[[	local tm = aiObj:GetSystemTime()
	if tm - last_skillend_tm < 0.5 then
		last_skillend_tm = tm



		if aiObj:AddTimerCount(3) == false then
			aiObj:CreateTimer(3, 1, 1, true, 0)
		end

		---aiObj:Say("OnSkillEnd create timer",0)

		return
	end
	last_skillend_tm = tm

	---aiObj:Say("OnSkillEnd SkillHandler",0)
	SkillHandler(aiObj,skillid,3)]]
end
