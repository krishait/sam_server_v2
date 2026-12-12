--**********************************************************************************
--LBaseAPI
--**********************************************************************************
--static int GetLeagueIdOfAttacker(lua_State* L, int worldID);
--static int GetLeagueIdOfDefender(lua_State* L, int worldID);
--static int GetLeagueLevel(lua_State* L, int64_t leagueID);
--static int GetLeagueReputation(lua_State* L, int64_t leagueID, int reputationID);
--static int ModifyLeagueReputation(lua_State* L, int64_t leagueID, int reputationID, int delta); 
--static int GetSceneData(lua_State* L, int worldID, int index); 
--static int SetSceneData(lua_State* L, int worldID, int index, int value); 
--static int ModifySceneData(lua_State* L, int worldID, int index, int offset);
--static int OpenCtrl(lua_State* L, int worldID, int ctrl);
--static int CloseCtrl(lua_State* L, int worldID, int ctrl);

local att_base_ctrl = {
    [1] = {[0] = 0, 81000, 81001, 81002, 81003,},  --> hall
    [2] = {[0] = 0, 81010, 81011, 81012, 81013,},  --> deport
    [3] = {[0] = 0, 81020, 81021, 81022, 81023,},  --> shop
    [4] = {[0] = 0, 81030, 81031, 81032, 81033,},  --> tech
    [5] = {[0] = 0, 81040, 81041, 81042, 81043,},  --> arsenal
    [6] = {[0] = 0, 81050, 81051, 81052, 81053,},  --> barracks
    [7] = {[0] = 0, 81060, 81061, 81062, 81063,},  --> monster
} --> 攻方建筑控制器

local def_base_ctrl = {
    [1] = {[0] = 0, 81093, 81094, 81095, 81096,},  --> hall
    [2] = {[0] = 0, 81097, 81098, 81099, 81100,},  --> deport
    [3] = {[0] = 0, 81101, 81102, 81103, 81104,},  --> shop
    [4] = {[0] = 0, 81105, 81106, 81107, 81108,},  --> tech
    [5] = {[0] = 0, 81109, 81110, 81111, 81112,},  --> arsenal
    [6] = {[0] = 0, 81113, 81114, 81115, 81116,},  --> barracks
    [7] = {[0] = 0, 81117, 81118, 81119, 81120,},  --> monster
} --> 守方建筑控制器

local att_rep = {2, 1, 1, 1, 1, 1, 1,} --> 攻方军团声望
local def_rep = {2, 1, 1, 1, 1, 1, 1,} --> 守方军团声望

local war_ctrl = {init = 81066, del = 81067,}

local att_doors_tid = {24245, 24246, 24247, 24248, 24249,} --> 攻方防御门
local def_doors_tid = {24251, 24252, 24253, 24254, 24255,} --> 守方防御门

local att_crystal = {
    citygate = {tid = 24250, ctrl = 81143,},
    barracks = {tid = 24391, ctrl = 81131,},
    arsenal  = {tid = 24392, ctrl1 = 81133, ctrl2 = 81135,},
    monster  = {tid = 24393, ctrl1 = 81137, ctrl2 = 81139, ctrl3 = 81141,},
    destruction = 0,
} --> 城门、战神、火神、牧神水晶

local def_crystal = {
    citygate = {tid = 24256, ctrl = 81144,},
    barracks = {tid = 24394, ctrl = 81132,},
    arsenal  = {tid = 24395, ctrl1 = 81134, ctrl2 = 81136,},
    monster  = {tid = 24396, ctrl1 = 81138, ctrl2 = 81140, ctrl3 = 81142,},
    destruction = 0,
} --> 城门、战神、火神、牧神水晶

local att_boss = {tid = 24386, boss_ctrl = 81127, door_ctrl = 81129,}
local def_boss = {tid = 24388, boss_ctrl = 81128, door_ctrl = 81130,}
local jud_boss = {tid = 23444, boss_ctrl = 81066,}

local jud_scenedata = 100 --> 胜负判断场景参数id。该场景参数的默认值为0：战斗为结束；值为1：攻方取胜；值为2：守方取胜；值为3：平局
local att_scenedata = 101 --> 攻方积分场景参数id
local def_scenedata = 102 --> 守方积分场景参数id

local att_name = 0 -->攻方军团名
local def_name = 0 -->守方军团名

function lbase_on_open(world_id)
	LBaseAPI.BroadcastMessage(world_id.."OnOpen");
	LBaseAPI.OpenCtrl(world_id, 81064)
end

function lbase_on_dismiss(world_id)
	LBaseAPI.BroadcastMessage(world_id.."OnDismiss");
	LBaseAPI.OpenCtrl(world_id, 81065)
end

function lbase_on_start_war(world_id)
	LBaseAPI.BroadcastMessage(world_id..": 战争准备进行中...")
	LBaseAPI.OpenCtrl(world_id, war_ctrl.init)
    local att_id = LBaseAPI.GetLeagueIdOfAttacker(world_id)
    local def_id = LBaseAPI.GetLeagueIdOfDefender(world_id)
    att_name = att_id
    def_name = def_id
--	LBaseAPI.BroadcastMessage(world_id..": att_id: "..att_id)
--	LBaseAPI.BroadcastMessage(world_id..": def_id: "..def_id)
--    for i = 1, 7 do
--	    LBaseAPI.BroadcastMessage(world_id..": loop: "..i)
--	    LBaseAPI.BroadcastMessage(world_id..": att_rep"..i.."="..att_rep[i])
--	    LBaseAPI.BroadcastMessage(world_id..": def_rep"..i.."="..def_rep[i])
--    end
    for i = 1, 7 do
--	    LBaseAPI.BroadcastMessage(world_id..": loop: "..i)
        att_rep[i] = LBaseAPI.GetLeagueReputation(att_id, i-1)
        def_rep[i] = LBaseAPI.GetLeagueReputation(def_id, i-1)
--	    LBaseAPI.BroadcastMessage(world_id..": att_rep"..i..": "..att_rep[i])
--	    LBaseAPI.BroadcastMessage(world_id..": def_rep"..i..": "..def_rep[i])
    end
    att_rep[1] = att_rep[1] - 1
    def_rep[1] = def_rep[1] - 1

--	LBaseAPI.BroadcastMessage(world_id.."transform...")
--	LBaseAPI.BroadcastMessage(world_id.."transform...")
--	LBaseAPI.BroadcastMessage(world_id.."transform...")

    for i = 1, 7 do
        att_rep[i] = (att_rep[i] > att_rep[1]) and att_rep[1] or att_rep[i]
        def_rep[i] = (def_rep[i] > def_rep[1]) and def_rep[1] or def_rep[i]
--	    LBaseAPI.BroadcastMessage(world_id..": att_rep"..i..": "..att_rep[i])
--	    LBaseAPI.BroadcastMessage(world_id..": def_rep"..i..": "..def_rep[i])
    end
    
    for i = 1, 7 do
        LBaseAPI.OpenCtrl(world_id, att_base_ctrl[i][ att_rep[i] ])
        LBaseAPI.OpenCtrl(world_id, def_base_ctrl[i][ def_rep[i] ])
--	    LBaseAPI.BroadcastMessage(world_id..": open ctrl "..att_base_ctrl[i][att_rep[i]])
--	    LBaseAPI.BroadcastMessage(world_id..": open ctrl "..def_base_ctrl[i][def_rep[i]])
    end

	LBaseAPI.OpenCtrl(world_id, att_boss.door_ctrl)
	LBaseAPI.OpenCtrl(world_id, def_boss.door_ctrl)
--	LBaseAPI.OpenCtrl(world_id, att_boss.boss_ctrl)
--	LBaseAPI.OpenCtrl(world_id, def_boss.boss_ctrl)

	LBaseAPI.OpenCtrl(world_id, att_crystal.citygate.ctrl)
	LBaseAPI.OpenCtrl(world_id, def_crystal.citygate.ctrl)
	LBaseAPI.OpenCtrl(world_id, att_crystal.barracks.ctrl)
	LBaseAPI.OpenCtrl(world_id, def_crystal.barracks.ctrl)
--    LBaseAPI.BroadcastMessage(world_id..": open ctrl "..att_crystal.citygate.ctrl)
--    LBaseAPI.BroadcastMessage(world_id..": open ctrl "..def_crystal.citygate.ctrl)
--    LBaseAPI.BroadcastMessage(world_id..": open ctrl "..att_crystal.barracks.ctrl)
--    LBaseAPI.BroadcastMessage(world_id..": open ctrl "..def_crystal.barracks.ctrl)

    LBaseAPI.SetSceneData(world_id, att_scenedata, 0)
--    local att_point = LBaseAPI.GetSceneData(world_id, att_scenedata) 
--    LBaseAPI.BroadcastMessage(world_id..": att scene data "..att_scenedata.." == "..att_point)

    LBaseAPI.SetSceneData(world_id, def_scenedata, 0) 
--    local def_point = LBaseAPI.GetSceneData(world_id, def_scenedata) 
--    LBaseAPI.BroadcastMessage(world_id..": def scene data "..def_scenedata.." == "..def_point)

    LBaseAPI.SetSceneData(world_id, jud_scenedata, 0)
--    local jud_point = LBaseAPI.GetSceneData(world_id, jud_scenedata) 
--    LBaseAPI.BroadcastMessage(world_id..": jud scene data "..jud_scenedata.." == "..jud_point)

end

function lbase_on_end_war(world_id)
	LBaseAPI.BroadcastMessage(world_id.."战场清理中...");
	LBaseAPI.CloseCtrl(world_id, war_ctrl.init)
	LBaseAPI.CloseCtrl(world_id, att_boss.boss_ctrl)
	LBaseAPI.CloseCtrl(world_id, att_boss.door_ctrl)
	LBaseAPI.CloseCtrl(world_id, def_boss.boss_ctrl)
	LBaseAPI.CloseCtrl(world_id, def_boss.door_ctrl)
	LBaseAPI.CloseCtrl(world_id, att_crystal.citygate.ctrl)
	LBaseAPI.CloseCtrl(world_id, def_crystal.citygate.ctrl)
	LBaseAPI.CloseCtrl(world_id, att_crystal.barracks.ctrl)
	LBaseAPI.CloseCtrl(world_id, def_crystal.barracks.ctrl)
end

function lbase_on_player_death(world_id, faction, killer, master)
--	LBaseAPI.BroadcastMessage(world_id.." OnPlayerDeath: "..faction)
    --if faction == 16 then
--	LBaseAPI.BroadcastMessage(faction.." 阵营的玩家被杀死了。")
    if faction == 1 then
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 2) 
	    LBaseAPI.BroadcastMessage(killer.."杀敌，守方军团 "..def_name.." 积分增加 2 点")
    --elseif faction == 32 then
    elseif faction == 2 then
        LBaseAPI.ModifySceneData(world_id, att_scenedata, 2) 
	    LBaseAPI.BroadcastMessage(killer.."杀敌，攻方军团 "..att_name.." 积分增加 2 点")
    end
end

function lbase_on_npc_death(world_id, faction, killer, master, npc_tid)
--	LBaseAPI.BroadcastMessage(world_id.." 1 OnNpcDeath: "..npc_tid)
    if npc_tid >= att_doors_tid[1] and npc_tid <= att_doors_tid[5] then
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 20) 
	    LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方防御门，守方军团 "..def_name.." 积分增加 20 点")
    end
    if npc_tid >= def_doors_tid[1] and npc_tid <= def_doors_tid[5] then
        LBaseAPI.ModifySceneData(world_id, att_scenedata, 20) 
	    LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方防御门，攻方军团 "..att_name.." 积分增加 20 点")
    end

--	LBaseAPI.BroadcastMessage(world_id.." 2 OnNpcDeath: "..npc_tid)
    if npc_tid == att_crystal.citygate.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方基地大门，守方军团 "..def_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("攻方军团 "..att_name.." 的防御水晶受到威胁，城防系统启动")
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 50) 
	    LBaseAPI.CloseCtrl(world_id, att_crystal.citygate.ctrl)
	    LBaseAPI.OpenCtrl(world_id, att_crystal.arsenal.ctrl1)
	    LBaseAPI.OpenCtrl(world_id, att_crystal.monster.ctrl1)
        if att_rep[5] >= 2 then
	        LBaseAPI.OpenCtrl(world_id, att_crystal.arsenal.ctrl2)
        end
        if att_rep[7] >= 2 then
	        LBaseAPI.OpenCtrl(world_id, att_crystal.monster.ctrl2)
        end
        if att_rep[7] >= 3 then
	        LBaseAPI.OpenCtrl(world_id, att_crystal.monster.ctrl3)
        end
    end

--	LBaseAPI.BroadcastMessage(world_id.." 3 OnNpcDeath: "..npc_tid)
    if npc_tid == def_crystal.citygate.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方基地大门，攻方军团 "..att_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("守方军团 "..def_name.." 的防御水晶受到威胁，城防系统启动")
	    LBaseAPI.CloseCtrl(world_id, def_crystal.citygate.ctrl)
	    LBaseAPI.OpenCtrl(world_id, def_crystal.arsenal.ctrl1)
	    LBaseAPI.OpenCtrl(world_id, def_crystal.monster.ctrl1)
        if def_rep[5] >= 2 then
	        LBaseAPI.OpenCtrl(world_id, def_crystal.arsenal.ctrl2)
        end
        if def_rep[7] >= 2 then
	        LBaseAPI.OpenCtrl(world_id, def_crystal.monster.ctrl2)
        end
        if def_rep[7] >= 3 then
	        LBaseAPI.OpenCtrl(world_id, def_crystal.monster.ctrl3)
        end
    end

    if npc_tid == att_crystal.barracks.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方战神水晶，守方军团 "..def_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("攻方军团 "..att_name.." 佣兵招募功能瘫痪")
	    LBaseAPI.CloseCtrl(world_id, att_crystal.barracks.ctrl)
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 50) 
        att_crystal.destruction = att_crystal.destruction + 1
    end

    if npc_tid == def_crystal.barracks.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方战神水晶，攻方军团 "..att_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("守方军团 "..def_name.." 佣兵招募功能瘫痪")
	    LBaseAPI.CloseCtrl(world_id, def_crystal.barracks.ctrl)
        LBaseAPI.ModifySceneData(world_id, att_scenedata, 50) 
        def_crystal.destruction = def_crystal.destruction + 1
    end

    if npc_tid == att_crystal.arsenal.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方火神水晶，守方军团 "..def_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("攻方军团 "..att_name.." 战车制造功能瘫痪")
	    LBaseAPI.CloseCtrl(world_id, att_crystal.arsenal.ctrl1)
	    LBaseAPI.CloseCtrl(world_id, att_crystal.arsenal.ctrl2)
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 50) 
        att_crystal.destruction = att_crystal.destruction + 1
    end

    if npc_tid == def_crystal.arsenal.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方火神水晶，攻方军团 "..att_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("守方军团 "..def_name.." 战车制造功能瘫痪")
	    LBaseAPI.CloseCtrl(world_id, def_crystal.arsenal.ctrl1)
	    LBaseAPI.CloseCtrl(world_id, def_crystal.arsenal.ctrl2)
        LBaseAPI.ModifySceneData(world_id, att_scenedata, 50) 
        def_crystal.destruction = def_crystal.destruction + 1
    end

    if npc_tid == att_crystal.monster.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方牧神水晶，守方军团 "..def_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("攻方军团 "..att_name.." 神兽培育功能瘫痪")
	    LBaseAPI.CloseCtrl(world_id, att_crystal.monster.ctrl1)
	    LBaseAPI.CloseCtrl(world_id, att_crystal.monster.ctrl2)
	    LBaseAPI.CloseCtrl(world_id, att_crystal.monster.ctrl3)
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 50) 
        att_crystal.destruction = att_crystal.destruction + 1
    end

    if npc_tid == def_crystal.monster.tid then
    	LBaseAPI.BroadcastMessage(killer.." 摧毁了敌方牧神水晶，攻方军团 "..att_name.." 积分增加 50 点")
    	LBaseAPI.BroadcastMessage("守方军团 "..def_name.." 神兽培育功能瘫痪")
	    LBaseAPI.CloseCtrl(world_id, def_crystal.monster.ctrl1)
	    LBaseAPI.CloseCtrl(world_id, def_crystal.monster.ctrl2)
	    LBaseAPI.CloseCtrl(world_id, def_crystal.monster.ctrl3)
        LBaseAPI.ModifySceneData(world_id, att_scenedata, 50) 
        def_crystal.destruction = def_crystal.destruction + 1
    end

    if att_crystal.destruction == 3 then
    	LBaseAPI.BroadcastMessage("攻方的防御水晶全部被摧毁，大厅的首领失去了保护")
	    LBaseAPI.CloseCtrl(world_id, att_boss.door_ctrl)
	    LBaseAPI.OpenCtrl(world_id, att_boss.boss_ctrl)
    end

    if def_crystal.destruction == 3 then
    	LBaseAPI.BroadcastMessage("守方的防御水晶全部被摧毁，大厅的首领失去了保护")
	    LBaseAPI.CloseCtrl(world_id, def_boss.door_ctrl)
	    LBaseAPI.OpenCtrl(world_id, def_boss.boss_ctrl)
    end

    if npc_tid == att_boss.tid then
--      local jud_point = LBaseAPI.GetSceneData(world_id, jud_scenedata) 
--      LBaseAPI.BroadcastMessage(world_id..": jud scene data "..jud_scenedata.." == "..jud_point)
        LBaseAPI.SetSceneData(world_id, jud_scenedata, 2) 
--      local jud_point = LBaseAPI.GetSceneData(world_id, jud_scenedata) 
--      LBaseAPI.BroadcastMessage(world_id..": jud scene data "..jud_scenedata.." == "..jud_point)
--    	LBaseAPI.BroadcastMessage(world_id.."守方胜利！")

	    LBaseAPI.CloseCtrl(world_id, def_boss.boss_ctrl)
        LBaseAPI.ModifySceneData(world_id, def_scenedata, 100) 
    	LBaseAPI.BroadcastMessage(killer.." 击杀了敌方首领，守方军团 "..def_name.." 胜利！")
        local def_point = LBaseAPI.GetSceneData(world_id, def_scenedata) 
        local att_point = LBaseAPI.GetSceneData(world_id, att_scenedata) 
    	LBaseAPI.BroadcastMessage("守方军团 "..def_name.." 战场积分 "..def_point .." 点")
    	LBaseAPI.BroadcastMessage("攻方军团 "..att_name.." 战场积分 "..att_point .." 点")
    end

    if npc_tid == def_boss.tid then
--      local jud_point = LBaseAPI.GetSceneData(world_id, jud_scenedata) 
--      LBaseAPI.BroadcastMessage(world_id..": jud scene data "..jud_scenedata.." == "..jud_point)
        LBaseAPI.SetSceneData(world_id, jud_scenedata, 1) 
--      local jud_point = LBaseAPI.GetSceneData(world_id, jud_scenedata) 
--      LBaseAPI.BroadcastMessage(world_id..": jud scene data "..jud_scenedata.." == "..jud_point)
--    	LBaseAPI.BroadcastMessage(world_id.."攻方胜利！")

	    LBaseAPI.CloseCtrl(world_id, att_boss.boss_ctrl)
        LBaseAPI.ModifySceneData(world_id, att_scenedata, 100) 
    	LBaseAPI.BroadcastMessage(killer.." 击杀了敌方首领，攻方军团 "..att_name.." 胜利！")
        local def_point = LBaseAPI.GetSceneData(world_id, def_scenedata) 
        local att_point = LBaseAPI.GetSceneData(world_id, att_scenedata) 
    	LBaseAPI.BroadcastMessage("攻方军团 "..att_name.." 战场积分 "..att_point .." 点")
    	LBaseAPI.BroadcastMessage("守方军团 "..def_name.." 战场积分 "..def_point .." 点")
    end
end

function lbase_on_mined(world_id, faction, mine_tid)
--	LBaseAPI.BroadcastMessage(world_id.."OnMined");
end
