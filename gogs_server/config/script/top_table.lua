---排行榜定义表

local rank_list = {}

do                              	--定义排行榜初始信息，包含id,类型（个人，结义，军团），后缀（此脚本无用）
    rank_list[1] = {id = 1}         --个人等级
    rank_list[2] = {id = 2}         --个人金币
    rank_list[10] = {id = 10}       --个人声望00
    rank_list[11] = {id = 11}       --个人声望01
    rank_list[300] = {id = 300}     --个人本周增量声望00
    rank_list[101] = {id = 101}     --家族等级
    rank_list[102] = {id = 102}     --家族活跃度

    rank_list[110] = {id = 110}     --家族声望00
    rank_list[400] = {id = 400}     --家族周增量声望00
    rank_list[201] = {id = 201}     --盟会等级
    rank_list[202] = {id = 202}     --盟会建设度

    rank_list[210] = {id = 210}     --盟会声望00
    rank_list[500] = {id = 500}     --盟会周增量声望00

---------------------------------------吴鹏飞添加---------------------------------------
    rank_list[5000] = {id = 5000, type = RANK_TYPE_LEAGUE}   --军团内部等级
    rank_list[5001] = {id = 5001, type = RANK_TYPE_LEAGUE}   --军团内部活跃度本周增量
    rank_list[5002] = {id = 5002, type = RANK_TYPE_LEAGUE}   --军团内部活跃度上周增量
    rank_list[5003] = {id = 5003, type = RANK_TYPE_LEAGUE}   --军团内部贡献度本周增量
    rank_list[5004] = {id = 5004, type = RANK_TYPE_LEAGUE}   --军团内部贡献度上周增量
    rank_list[5005] = {id = 5005, type = RANK_TYPE_LEAGUE}   --军团内部功勋本周增量
    rank_list[5006] = {id = 5006, type = RANK_TYPE_LEAGUE}   --军团内部功勋上周增量
---------------------------------------吴鹏飞添加---------------------------------------
end

--测试称号ID 1003-1007

---------------------------------------吴鹏飞添加---------------------------------------
--每个军团都有多个内部排行榜，因此整体来看有非常多的内部排行，这些排行榜的id都是从10000开始，
--确定一个榜示内部排行榜还是全局榜，是军团内部的什么排行榜，我们提供了函数GetLeagueTableType，其用法如下：
--type = GetLeagueTableType(tableid)
--如果是全局榜type 为-1 ，当ret>0时，type标明是哪种内部排行榜（值为 5000~5006）
---------------------------------------吴鹏飞添加---------------------------------------



local personList = {}

do      --定义个人排行榜发奖信息
personList[1] =	{
					rank = 1,
					high = 1,
					low = 1,			            --个人等级排行
					[1]={rank= 1,titleId = 1020},   --情人的礼物
					[2]={rank= 4,titleId = 1021},   --另一种幸福
				}

personList[2] =	{
					rank = 5,
					high = 5,
					low = 10,			            --个人金币排行
					[1]={rank= 1,titleId = 1015},   --智者归来
					[2]={rank= 5,titleId = 1014},   --英雄归来
				}
end

local legionList = {}

do      --定义盟会排行榜发奖信息
legionList[201] =	{
						rank = 1,
						high = 1,
						low = 1,                    --盟会等级排行
						[1]={rank= 1,titleId = 1003},
					}

legionList[202] = 	{
						rank = 1,
						high = 1,
						low = 1,                    --盟会建设度排行
						[1]={rank= 1,titleId = 1004},
					}

legionList[210] = 	{
						rank = 1,
						high = 1,
						low = 1,                    --盟会声望00排行
						[1]={rank= 1,titleId = 1005},
					}

legionList[500] = 	{
						rank = 1,
						high = 1,
						low = 1,                    --盟会周增量声望00排行
						[1]={rank= 1,titleId = 1006},
					}
end

local mafiaList = {}
do		--定义家族排行榜发奖信息

mafiaList[101] = 	{
						rank = 1,
						high = 1,
						low = 1, 					--家族等级排行
						[1]={rank= 1,titleId = 1007},
					}

mafiaList[102] = 	{
						rank = 1,
						high = 1,
						low = 1, 					--家族活跃度排行
						[1]={rank= 1,titleId = 1006},
					}

mafiaList[110] = 	{
						rank = 1,
						high = 1,
						low = 1, 					--家族声望00排行
						[1]={rank= 1,titleId = 1005},
					}

mafiaList[400] = 	{
						rank = 1,
						high = 1,
						low = 1, 					--家族周增量声望00排行
						[1]={rank= 1,titleId = 1004},
					}
end

---------------------------------------吴鹏飞添加---------------------------------------
local leagueList = {}
do --定义军团内部排行榜的发奖信息
leagueList[5000] =	{
				 		rank = 1, 
						high = 3, 
						low = 4,
				        [1]={rank= 1,titleId = 1013},   --遗忘之路的探险家
				        [2]={rank= 4,titleId = 1012},   --宿命的见证者
					}
leagueList[5001] =	{
						rank = 1, 
						high = 1, 
						low = 1,
						[1] = {rank = 1, titleID = 1011},--嘉米尔之星
					}
leagueList[5002] =	{
						rank = 1, 
						high = 1, 
						low = 1,
						[1] = {rank = 1, titleID = 1010}, --嘉米尔守护者
					}
leagueList[5003] =	{
						rank = 1, 
						high = 1, 
						low = 1,
						[1] = {rank = 1, titleID = 1009},  --樱花的使者
					}
leagueList[5004] =	{
						rank = 1, 
						high = 1, 
						low = 1,
						[1] = {rank = 1, titleID = 1008},  --女神的圣斗士
					}
leagueList[5005] =	{
						rank = 1, 
						high = 1, 
						low = 1,
						[1] = {rank = 1, titleID = 1007},   --圣斗士之魂
					}
leagueList[5006] =	{
						rank = 1, 
						high = 1, 
						low = 1,
						[1] = {rank = 1, titleID = 1007},   --圣斗士之魂
					}
end
---------------------------------------吴鹏飞添加---------------------------------------

--得到排行榜具体数据

--以11号排行榜为例，返回如下
--tab11[角色id1]={rank=???,val=???}
--tab11[角色id2]={rank=???,val=???}
--...
local function get_rank_table(k)
	if (k < 5000) then 		--全局表 
		return _G["tab"..rank_list[k].id]
	end
	
	--军团内部表
	return _G["tab".. k]
end


local function add_title(tab, id)
	local rt = tab or {}
	if id ~=nil then
		table.insert(rt, id)
	end
	return rt
end

---------------------------------------吴鹏飞添加---------------------------------------
local function init_league_table(tab)
	tab[5000] = {count = 0}				--所有军团的等级榜
	tab[5001] = {count = 0}
	tab[5002] = {count = 0}
	tab[5003] = {count = 0}
	tab[5004] = {count = 0}
	tab[5005] = {count = 0}
	tab[5006] = {count = 0}

	local tableid = 5000 		--军团内部榜id从10000开始分配
	local ranktable = get_rank_table(tableid)
	while ranktable do
		_type = GetLeagueTableType(tableid)
		if(_type > 0) then		--军团内部榜的_type>0
			if(_type >= 5000 and _type <= 5006) then
				local tmpindex = tab[_type].count
				tab[_type][tmpindex+1] = ranktable
				tab[_type].count = tmpindex + 1
			end
		end
		tableid = tableid + 1
		ranktable = get_rank_table(tableid)
	end
end

local function init_league_title(person_title, league_table, type)
	--因为军团内部只有等级排行是完整的，其实的可能就排前几十名不完整，所以用军团内等级排行榜做初始化
	local leveltable = league_table[5000]
	local itemcount = leveltable.count

	local index = 1
	while index <= itemcount do
		local innertop = leveltable[index]
		local k
		for k, _ in pairs(innertop) do
			if person_title[k] == nil then
				person_title[k] = {}
			end
		end
		index = index + 1
	end
end

local function grant_league_title(person_title, league_table)
	--依次遍历league_table下面的所有军团内部排行榜，然后决定如何发奖
	local index = 5000
	while index <= 5006 do
		--首先取得所有同类型的军团内部排行榜
		local alltables = league_table[index]
		local count = alltables.count
		local tmpcount = 1
		while tmpcount <= count do
			--取得其中一个内部排行榜
			local singletable = alltables[tmpcount];

			--根据这一个内部排行榜进行发奖，首先获得开启条件
			local condition = leagueList[index]
			local val 	--门限值
			for k, v in pairs(singletable) do
				if v.rank >= condition.rank and 
						v.val >= condition.high then
					if val == nil then
						val = v.val
					else
						if val > v.val then
							val = v.val
						end
					end
				end
			end

			if val ~= nil then
				
				--然后根据开启条件，然后来发奖
				for k, v in pairs(singletable) do
					snRank = 1
					while condition[snRank] do
						if v.rank <= condition[snRank].rank and v.val >= condition.low then
							add_title(person_title[k], condition[snRank].titleId)
							break;
						end
						snRank = snRank + 1
					end
				end
			end
			tmpcount = tmpcount + 1
		end
		index = index + 1
	end
end
---------------------------------------吴鹏飞添加---------------------------------------

local function init_title(tab, type)
	local k, k1, v;
	for k, v in pairs(rank_list) do
		if v.type == type then
			local onerank = get_rank_table(k)
			if onerank then
				for k1, _ in pairs(onerank) do
					if  tab[k1] == nil then
						tab[k1] = {}
					end
				end
			end
		end
	end
end

local function grant_title()
	local snTitle,valTitle,snList,valList,snRank = 0,0,0,0,0
	local val = {}													--放入排行开启条件
	for snList,valList in pairs(personList) do						--得到个人排行榜数据
		valList.listInfo = get_rank_table(snList)
	end

	for snTitle, valTitle in pairs(person_title) do					--得到个人排行称谓开启条件
		for snList,valList in pairs(personList) do
			if valList.listInfo and valList.listInfo[snTitle] then
				if valList.listInfo[snTitle].rank == valList.rank then
					val[snList] = valList.listInfo[snTitle].val
				end
			end
		end
	end

	for snTitle, valTitle in pairs(person_title) do					--发放个人称谓及条件限制
		for snList,valList in pairs(personList) do
			if valList.listInfo and valList.listInfo[snTitle] then
				if val[snList] and val[snList]>=valList.high then
					snRank = 1
					while valList[snRank] do
						if valList.listInfo[snTitle].rank <= valList[snRank].rank and valList.listInfo[snTitle].val >= valList.low then
							add_title(valTitle,valList[snRank].titleId)
							break
						end
						snRank = snRank + 1
					end
				end
			end
		end
    end

	for snList,valList in pairs(legionList) do						--得到盟会排行榜数据
		valList.listInfo = get_rank_table(snList)
	end

	for snTitle, valTitle in pairs(legion_title) do					--得到盟会排行称谓开启条件
		for snList,valList in pairs(legionList) do
			if valList.listInfo and valList.listInfo[snTitle] then
				if valList.listInfo[snTitle].rank == valList.rank then
					val[snList] = valList.listInfo[snTitle].val
				end
			end
		end
	end

	for snTitle, valTitle in pairs(legion_title) do					--发放盟会称谓及条件限制
		for snList,valList in pairs(legionList) do
			if valList.listInfo and valList.listInfo[snTitle] then
				if val[snList]  and val[snList]>=valList.high then
					snRank = 1
					while valList[snRank] do
						if valList.listInfo[snTitle].rank <= valList[snRank].rank and valList.listInfo[snTitle].val >= valList.low then
							person_title[valList.listInfo[snTitle].prof_master] = add_title(person_title[valList.listInfo[snTitle].prof_master],valList[snRank].titleId)
							break
						end
						snRank = snRank + 1
					end
				end
			end
		end
    end

	for snList,valList in pairs(mafiaList) do						--得到家族排行榜数据
		valList.listInfo = get_rank_table(snList)
	end

	for snTitle, valTitle in pairs(mafia_title) do					--得到家族排行称谓开启条件
		for snList,valList in pairs(mafiaList) do
			if valList.listInfo and valList.listInfo[snTitle] then
				if valList.listInfo[snTitle].rank == valList.rank then
					val[snList] = valList.listInfo[snTitle].val
				end
			end
		end
	end

	for snTitle, valTitle in pairs(mafia_title) do					--发放家族称谓及条件限制
		for snList,valList in pairs(mafiaList) do
			if valList.listInfo and valList.listInfo[snTitle] then
				if val[snList]  and val[snList]>=valList.high then
					snRank = 1
					while valList[snRank] do
						if valList.listInfo[snTitle].rank <= valList[snRank].rank and valList.listInfo[snTitle].val >= valList.low then
							person_title[valList.listInfo[snTitle].prof_master] = add_title(person_title[valList.listInfo[snTitle].prof_master],valList[snRank].titleId)
							break
						end
						snRank = snRank + 1
					end
				end
			end
		end
    end
end

function main()

	person_title = {}--个人的称谓表
	init_title(person_title)

	mafia_title = {}--家族的称谓表
	init_title(mafia_title, RANK_TYPE_MAFIA)

	legion_title = {}--盟会的称谓表
	init_title(legion_title, RANK_TYPE_LEGION)

	faction_title = {}--阵营的称谓表
	init_title(faction_title, RANK_TYPE_FACTION)

	grant_title()


---------------------------------------吴鹏飞添加---------------------------------------
	league_table = {}
	init_league_table(league_table)		--收集军团内部表
	init_league_title(person_title, league_table)		--军团内部的奖励也是发给个人，直接在原有的person_title基础上做
	grant_league_title(person_title, league_table)
---------------------------------------吴鹏飞添加---------------------------------------
end
