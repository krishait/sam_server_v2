
RANK_TYPE_PERSON  = 1;   --用于个人排行
RANK_TYPE_FACTION   = 2;   --用于帮派排行

rank_list = {}
--+2000说明是小时榜，+4000是日榜，+6000是周榜
--这个表的初始化应根据需要重新设置
--小时榜
rank_list[1 + 2000] = {id = 1 + 2000, type = RANK_TYPE_PERSON}   	--个人等级小时

rank_list[2 + 2000] = {id = 2 + 2000, type = RANK_TYPE_PERSON}   	--个人战斗力小时

rank_list[3 + 2000] = {id = 3 + 2000, type = RANK_TYPE_PERSON}   	--装备战力

rank_list[4 + 2000] = {id = 4 + 2000, type = RANK_TYPE_PERSON}   	--技能战力

rank_list[5 + 2000] = {id = 5 + 2000, type = RANK_TYPE_PERSON}   	--坐骑战力

rank_list[6 + 2000] = {id = 6 + 2000, type = RANK_TYPE_PERSON}   	--翅膀战力

rank_list[7 + 2000] = {id = 7 + 2000, type = RANK_TYPE_PERSON}   	--魔灵战力

rank_list[8 + 2000] = {id = 8 + 2000, type = RANK_TYPE_PERSON}   	--战士等级

rank_list[9 + 2000] = {id = 9 + 2000, type = RANK_TYPE_PERSON}   	--狩魔等级

rank_list[10 + 2000] = {id = 10 + 2000, type = RANK_TYPE_PERSON}   	--法师等级

rank_list[11 + 2000] = {id = 11 + 2000, type = RANK_TYPE_PERSON}   	--舞娘等级

rank_list[12 + 2000] = {id = 12 + 2000, type = RANK_TYPE_PERSON}   	--杀戮榜

rank_list[14 + 2000] = {id = 14 + 2000, type = RANK_TYPE_PERSON}   	--成就榜

rank_list[15 + 2000] = {id = 15 + 2000, type = RANK_TYPE_PERSON}   	--威望榜

rank_list[16 + 2000] = {id = 16 + 2000, type = RANK_TYPE_PERSON}   	--游侠等级榜

rank_list[17 + 2000] = {id = 17 + 2000, type = RANK_TYPE_PERSON}   	--家园榜

rank_list[19 + 2000] = {id = 19 + 2000, type = RANK_TYPE_PERSON}   		--百层塔战士

rank_list[20 + 2000] = {id = 20 + 2000, type = RANK_TYPE_PERSON}   		--百层塔狩魔

rank_list[21 + 2000] = {id = 21 + 2000, type = RANK_TYPE_PERSON}   		--百层塔法师

rank_list[22 + 2000] = {id = 22 + 2000, type = RANK_TYPE_PERSON}   		--百层塔舞娘

rank_list[23 + 2000] = {id = 23 + 2000, type = RANK_TYPE_PERSON}   		--百层塔游侠

rank_list[24 + 2000] = {id = 24 + 2000, type = RANK_TYPE_PERSON}   		--迅刺等级

--周榜
rank_list[13 + 6000] = {id = 13 + 6000, type = RANK_TYPE_PERSON}   	--鲜花榜

rank_list[8003] = {id = 8003, type = RANK_TYPE_PERSON}   		--3v3







local function get_rank_table(k)
   if (rank_list[k]) then
       return _G["tab"..rank_list[k].id]
   end
end


local function init_title(tab, type)
  local k, k1, v;
   for k, v in pairs(rank_list) do
   		 if v.type == type then
			local onerank = get_rank_table(k)
			if onerank then
				for k1, _ in pairs(onerank) do
					if  tab[k1] == nil then     --k1 roleid / leagueid
						tab[k1] = {}
					end
				end
			end
    		end
  	end
end

local function add_title(tab, id)
     if tab == nil then
        tab = {};
     end
     table.insert(tab, id);
end

local function grant_title()
	local k, v

	local level = get_rank_table(2001)
	for k, v in pairs(person_title) do

		if level and level[k] then
			if level[k].rank <= 1 then
				add_title(v, title_definition2['等级排行1'].id)
			elseif level[k].rank <= 3 then
				add_title(v, title_definition2['等级排行2-3'].id)
			elseif level[k].rank <= 10 then
				add_title(v, title_definition2['等级排行4-10'].id)
			end
		end
	end

	local  all_fight = get_rank_table(2002)
	for k, v in pairs(person_title) do
		if all_fight and all_fight[k] then
			if all_fight[k].rank <= 1 then
			    add_title(v, title_definition3['战斗力1'].id)
			elseif all_fight[k].rank <= 3 then
			    add_title(v, title_definition3['战斗力2-3'].id)
			elseif all_fight[k].rank <= 10 then
			    add_title(v, title_definition3['战斗力4-10'].id)
			end
		end
	end

	local  equip_fight = get_rank_table(2003)
	for k, v in pairs(person_title) do
		if equip_fight and equip_fight[k] then
			if equip_fight[k].rank <= 1 then
			    add_title(v, title_definition4['装备战力1'].id)
			elseif equip_fight[k].rank <= 3 then
			    add_title(v, title_definition4['装备战力2-3'].id)
			elseif equip_fight[k].rank <= 10 then
			    add_title(v, title_definition4['装备战力4-10'].id)
			end
		end
	end

	local  skill_fight = get_rank_table(2004)
	for k, v in pairs(person_title) do
		if skill_fight and skill_fight[k] then
			if skill_fight[k].rank <= 1 then
			    add_title(v, title_definition5['技能战力1'].id)
			elseif skill_fight[k].rank <= 3 then
			    add_title(v, title_definition5['技能战力2-3'].id)
			elseif skill_fight[k].rank <= 10 then
			    add_title(v, title_definition5['技能战力4-10'].id)
			end
		end
	end

	local  mount_fight = get_rank_table(2005)
	for k, v in pairs(person_title) do
		if mount_fight and mount_fight[k] then
			if mount_fight[k].rank <= 1 then
			    add_title(v, title_definition6['坐骑战力1'].id)
			elseif mount_fight[k].rank <= 3 then
			    add_title(v, title_definition6['坐骑战力2-3'].id)
			elseif mount_fight[k].rank <= 10 then
			    add_title(v, title_definition6['坐骑战力4-10'].id)
			end
		end
	end

	local  wing_fight = get_rank_table(2006)
	for k, v in pairs(person_title) do
		if wing_fight and wing_fight[k] then
			if wing_fight[k].rank <= 1 then
			    add_title(v, title_definition7['翅膀战力1'].id)
			elseif wing_fight[k].rank <= 3 then
			    add_title(v, title_definition7['翅膀战力2-3'].id)
			elseif wing_fight[k].rank <= 10 then
			    add_title(v, title_definition7['翅膀战力4-10'].id)
			end
		end
	end

	local  servant_fight = get_rank_table(2007)
	for k, v in pairs(person_title) do
		if servant_fight and servant_fight[k] then
			if servant_fight[k].rank <= 1 then
			    add_title(v, title_definition8['魔灵战力1'].id)
			elseif servant_fight[k].rank <= 3 then
			    add_title(v, title_definition8['魔灵战力2-3'].id)
			elseif servant_fight[k].rank <= 10 then
			    add_title(v, title_definition8['魔灵战力4-10'].id)
			end
		end
	end

	local  warrior_level = get_rank_table(2008)
	for k, v in pairs(person_title) do
		if warrior_level and warrior_level[k] then
			if warrior_level[k].rank <= 1 then
			    add_title(v, title_definition9['战士等级1'].id)
			elseif warrior_level[k].rank <= 3 then
			    add_title(v, title_definition9['战士等级2-3'].id)
			elseif warrior_level[k].rank <= 10 then
			    add_title(v, title_definition9['战士等级4-10'].id)
			end
		end
	end

	local  demon_level = get_rank_table(2009)
	for k, v in pairs(person_title) do
		if demon_level and demon_level[k] then
			if demon_level[k].rank <= 1 then
			    add_title(v, title_definition10['狩魔等级1'].id)
			elseif demon_level[k].rank <= 3 then
			    add_title(v, title_definition10['狩魔等级2-3'].id)
			elseif demon_level[k].rank <= 10 then
			    add_title(v, title_definition10['狩魔等级4-10'].id)
			end
		end
	end

	local  mage_level = get_rank_table(2010)
	for k, v in pairs(person_title) do
		if mage_level and mage_level[k] then
			if mage_level[k].rank <= 1 then
			    add_title(v, title_definition11['法师等级1'].id)
			elseif mage_level[k].rank <= 3 then
			    add_title(v, title_definition11['法师等级2-3'].id)
			elseif mage_level[k].rank <= 10 then
			    add_title(v, title_definition11['法师等级4-10'].id)
			end
		end
	end

	local  dancer_level = get_rank_table(2011)
	for k, v in pairs(person_title) do
		if dancer_level and dancer_level[k] then
			if dancer_level[k].rank <= 1 then
			    add_title(v, title_definition12['舞娘等级1'].id)
			elseif dancer_level[k].rank <= 3 then
			    add_title(v, title_definition12['舞娘等级2-3'].id)
			elseif dancer_level[k].rank <= 10 then
			    add_title(v, title_definition12['舞娘等级4-10'].id)
			end
		end
	end
	local  duelist_level = get_rank_table(2024)
	for k, v in pairs(person_title) do
		if duelist_level and duelist_level[k] then
			if duelist_level[k].rank <= 1 then
			    add_title(v, title_definition24['迅刺等级1'].id)
			elseif duelist_level[k].rank <= 3 then
			    add_title(v, title_definition24['迅刺等级2-3'].id)
			elseif duelist_level[k].rank <= 10 then
			    add_title(v, title_definition24['迅刺等级4-10'].id)
			end
		end
	end

	local  pk_value = get_rank_table(2012)
	for k, v in pairs(person_title) do
		if pk_value and pk_value[k] then
			if pk_value[k].rank <= 1 then
			    add_title(v, title_definition14['杀戮榜1'].id)
			elseif pk_value[k].rank <= 3 then
			    add_title(v, title_definition14['杀戮榜2-3'].id)
			elseif pk_value[k].rank <= 10 then
			    add_title(v, title_definition14['杀戮榜4-10'].id)
			end
		end
	end

	local  ach_value = get_rank_table(2014)
	for k, v in pairs(person_title) do
		if ach_value and ach_value[k] then
			if ach_value[k].rank <= 1 then
			    add_title(v, title_definition16['成就榜1'].id)
			elseif ach_value[k].rank <= 3 then
			    add_title(v, title_definition16['成就榜2-3'].id)
			elseif ach_value[k].rank <= 10 then
			    add_title(v, title_definition16['成就榜4-10'].id)
			end
		end
	end

	local  reverence_value = get_rank_table(2015)
	for k, v in pairs(person_title) do
		if reverence_value and reverence_value[k] then
			if reverence_value[k].rank <= 1 then
			    add_title(v, title_definition17['威望榜1'].id)
			elseif reverence_value[k].rank <= 3 then
			    add_title(v, title_definition17['威望榜2-3'].id)
			elseif reverence_value[k].rank <= 10 then
			    add_title(v, title_definition17['威望榜4-10'].id)
			end
		end
	end

	local  archer_level = get_rank_table(2016)
	for k, v in pairs(person_title) do
		if archer_level and archer_level[k] then
			if archer_level[k].rank <= 1 then
			    add_title(v, title_definition13['游侠等级1'].id)
			elseif archer_level[k].rank <= 3 then
			    add_title(v, title_definition13['游侠等级2-3'].id)
			elseif archer_level[k].rank <= 10 then
			    add_title(v, title_definition13['游侠等级4-10'].id)
			end
		end
	end

	local  weekly_flowers = get_rank_table(6013)
	for k, v in pairs(person_title) do
		if weekly_flowers and weekly_flowers[k] then
			if weekly_flowers[k].rank <= 1 then
			    add_title(v, title_definition15['鲜花榜1'].id)
			elseif weekly_flowers[k].rank <= 3 then
			    add_title(v, title_definition15['鲜花榜2-3'].id)
			elseif weekly_flowers[k].rank <= 10 then
			    add_title(v, title_definition15['鲜花榜4-10'].id)
			end
		end
	end

	local  pk_3v3_value = get_rank_table(8003)
	for k, v in pairs(person_title) do
		if pk_3v3_value and pk_3v3_value[k] then
			if pk_3v3_value[k].rank <= 3 then
			    add_title(v, title_definition1['竞技场排行1-3'].id)
			elseif pk_3v3_value[k].rank <= 6 then
			    add_title(v, title_definition1['竞技场排行4-6'].id)
			elseif pk_3v3_value[k].rank <= 10 then
			    add_title(v, title_definition1['竞技场排行7-10'].id)
			elseif pk_3v3_value[k].rank <= 15 then
			    add_title(v, title_definition1['竞技场排行11-15'].id)
			elseif pk_3v3_value[k].rank <= 20 then
			    add_title(v, title_definition1['竞技场排行16-20'].id)
			elseif pk_3v3_value[k].rank <= 30 then
			    add_title(v, title_definition1['竞技场排行21-30'].id)
			elseif pk_3v3_value[k].rank <= 40 then
			    add_title(v, title_definition1['竞技场排行31-40'].id)
			elseif pk_3v3_value[k].rank <= 50 then
			    add_title(v, title_definition1['竞技场排行41-50'].id)
			elseif pk_3v3_value[k].rank <= 60 then
			    add_title(v, title_definition1['竞技场排行51-60'].id)
			elseif pk_3v3_value[k].rank <= 70 then
			    add_title(v, title_definition1['竞技场排行61-70'].id)
			elseif pk_3v3_value[k].rank <= 80 then
			    add_title(v, title_definition1['竞技场排行71-90'].id)
			elseif pk_3v3_value[k].rank <= 90 then
			    add_title(v, title_definition1['竞技场排行91-110'].id)
			elseif pk_3v3_value[k].rank <= 100 then
			    add_title(v, title_definition1['竞技场排行111-130'].id)
			elseif pk_3v3_value[k].rank <= 110 then
			    add_title(v, title_definition1['竞技场排行131-150'].id)
			elseif pk_3v3_value[k].rank <= 120 then
			    add_title(v, title_definition1['竞技场排行151-170'].id)
			elseif pk_3v3_value[k].rank <= 130 then
			    add_title(v, title_definition1['竞技场排行171-200'].id)
			elseif pk_3v3_value[k].rank <= 140 then
			    add_title(v, title_definition1['竞技场排行201-230'].id)
			elseif pk_3v3_value[k].rank <= 150 then
			    add_title(v, title_definition1['竞技场排行231-260'].id)
			elseif pk_3v3_value[k].rank <= 160 then
			    add_title(v, title_definition1['竞技场排行261-290'].id)
			elseif pk_3v3_value[k].rank <= 170 then
			    add_title(v, title_definition1['竞技场排行291-320'].id)
			elseif pk_3v3_value[k].rank <= 180 then
			    add_title(v, title_definition1['竞技场排行321-350'].id)
			elseif pk_3v3_value[k].rank <= 190 then
			    add_title(v, title_definition1['竞技场排行351-380'].id)
			elseif pk_3v3_value[k].rank <= 210 then
			    add_title(v, title_definition1['竞技场排行381-420'].id)
			elseif pk_3v3_value[k].rank <= 230 then
			    add_title(v, title_definition1['竞技场排行421-460'].id)
			elseif pk_3v3_value[k].rank <= 250 then
			    add_title(v, title_definition1['竞技场排行461-500'].id)
			elseif pk_3v3_value[k].rank <= 300 then
			    add_title(v, title_definition1['竞技场排行501-600'].id)
			elseif pk_3v3_value[k].rank <= 350 then
			    add_title(v, title_definition1['竞技场排行601-700'].id)
			elseif pk_3v3_value[k].rank <= 400 then
			    add_title(v, title_definition1['竞技场排行701-800'].id)
			elseif pk_3v3_value[k].rank <= 450 then
			    add_title(v, title_definition1['竞技场排行801-900'].id)
			elseif pk_3v3_value[k].rank <= 500 then
			    add_title(v, title_definition1['竞技场排行901-1000'].id)
			end
		end
	end


	local  home_value = get_rank_table(2017)
	for k, v in pairs(person_title) do
		if home_value and home_value[k] then
			if home_value[k].rank <= 1 then
			    add_title(v, title_definition18['家园榜1'].id)
			elseif home_value[k].rank <= 3 then
			    add_title(v, title_definition18['家园榜2-3'].id)
			elseif home_value[k].rank <= 10 then
			    add_title(v, title_definition18['家园榜4-10'].id)
			end
		end
	end

	local  hundred_tower_warrior = get_rank_table(2019)
	for k, v in pairs(person_title) do
		if hundred_tower_warrior and hundred_tower_warrior[k] then
			if hundred_tower_warrior[k].rank <= 1 then
			    add_title(v, title_definition19['百层塔战士1'].id)
			elseif hundred_tower_warrior[k].rank <= 10 then
			    add_title(v, title_definition19['百层塔战士2-10'].id)
			end
		end
	end

	local  hundred_tower_demon = get_rank_table(2020)
	for k, v in pairs(person_title) do
		if hundred_tower_demon and hundred_tower_demon[k] then
			if hundred_tower_demon[k].rank <= 1 then
			    add_title(v, title_definition20['百层塔狩魔1'].id)
			elseif hundred_tower_demon[k].rank <= 10 then
			    add_title(v, title_definition20['百层塔狩魔2-10'].id)
			end
		end
	end

	local  hundred_tower_mega = get_rank_table(2021)
	for k, v in pairs(person_title) do
		if hundred_tower_mega and hundred_tower_mega[k] then
			if hundred_tower_mega[k].rank <= 1 then
			    add_title(v, title_definition21['百层塔法师1'].id)
			elseif hundred_tower_mega[k].rank <= 10 then
			    add_title(v, title_definition21['百层塔法师2-10'].id)
			end
		end
	end

	local  hundred_tower_dancer = get_rank_table(2022)
	for k, v in pairs(person_title) do
		if hundred_tower_dancer and hundred_tower_dancer[k] then
			if hundred_tower_dancer[k].rank <= 1 then
			    add_title(v, title_definition22['百层塔舞娘1'].id)
			elseif hundred_tower_dancer[k].rank <= 10 then
			    add_title(v, title_definition22['百层塔舞娘2-10'].id)
			end
		end
	end

	local  hundred_tower_archer = get_rank_table(2023)
	for k, v in pairs(person_title) do
		if hundred_tower_archer and hundred_tower_archer[k] then
			if hundred_tower_archer[k].rank <= 1 then
			    add_title(v, title_definition23['百层塔游侠1'].id)
			elseif hundred_tower_archer[k].rank <= 10 then
			    add_title(v, title_definition23['百层塔游侠2-10'].id)
			end
		end
	end

   --下面的for语句逐个检查帮派
   for k, v in pairs(faction_title) do
      --根据帮派的排行榜可设置玩家的称谓
   end

end


function main()
	person_title = {};   --个人的称谓表
	init_title(person_title, RANK_TYPE_PERSON);
	faction_title = {};  --帮派的称谓表
	init_title(faction_title, RANK_TYPE_FACTION);

	grant_title()
end



