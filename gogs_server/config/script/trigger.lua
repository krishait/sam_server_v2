--[[
--条件1	条件1的参数	条件2	条件2的参数	条件3	条件3的参数			
--行为	行为参数	几率
TriggerGroup = {}
TriggerGroup[1] = 	--自身血量小于50%时，逃跑
{
	is_active = 0,
	is_attack_valid = 0,
	name = "自身血量小于50%时，逃跑",
	CondLogic = 0,
	Event = {2, .5, 0, 0},
	CondParam = {{0, 0, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}},
	Operation = {[1] = {Param = {4, 1, 2, 0, 0, 0}, Target = {0, 0}}, }
}
TriggerGroup[2] = 	--自身破绽大于50%时，执行移动
{
	is_active = 0,
	is_attack_valid = 0,
	name = "自身破绽大于50%时，执行移动",
	CondLogic = 0,
	Event = {3, .5, 0, 0},
	CondParam = {{3, .5, 0, 0}, {0, 0, 0, 0}, {0, 0, 0, 0}},
	Operation = {[1] = {Param = {2, 1, 1, 0, 0, 0}, Target = {0, 0}}, }
}
--]]

dofile("config/script/triggerdata.lua")

ValidTriggerGroup = {}

function TblPushVal(cfg_tbl,val)
	if cfg_tbl and type(cfg_tbl) == "table" then
		cfg_tbl[#cfg_tbl + 1] = val
	else
		print("TblPushVal error type.")
	end
end

function TblPushTbl(cfg_tbl,tbl)
	if cfg_tbl and tbl and type(cfg_tbl) == "table" and type(tbl) == "table" then
		for i=1,#tbl do
			cfg_tbl[#cfg_tbl + 1] = tbl[i]
		end
	else
		print("TblPushTbl error type.")
	end
end


function CheckTrigger(trigger_tbl)
	if trigger_tbl and type(trigger_tbl) == "table" then
		if type(trigger_tbl.is_active) ~= "number" then
			return false
		end
		if type(trigger_tbl.is_attack_valid) ~= "number" then
			return false
		end
		if type(trigger_tbl.name) ~= "string" then
			return false
		end
		if type(trigger_tbl.CondLogic) ~= "number" then
			return false
		end
		--检查类型
		if trigger_tbl.CondParam and trigger_tbl.Operation and 
			type(trigger_tbl.Event) == "table" and 
			type(trigger_tbl.CondParam) == "table" and 
			type(trigger_tbl.Operation) == "table" and
			#trigger_tbl.Event == 4 and
			#trigger_tbl.CondParam == 3 then
			--检查事件参数类型
			for k,v in pairs(trigger_tbl.Event) do 
				if v == nil or type(v) ~= "number"then
					return false
				end
			end
			--检查条件参数类型
			for k,v in pairs(trigger_tbl.CondParam) do 
				if v == nil or type(v) ~= "table" or #v ~= 4 then
					return false
				end
				for i=1,#v do
					if v[i] == nil or type(v[i]) ~= "number" then
						return false
					end
				end
			end
			--检查行为参数类型
			for k,v in pairs(trigger_tbl.Operation) do 
				if v == nil or type(v) ~= "table" or
					v.Target == nil or v.Param == nil or
					type(v.Target) ~= "table" or #v.Target ~= 2 or
					type(v.Param) ~= "table" or #v.Param ~= 7 then
					return false
				end
				for i=1,#v.Param do
					if v.Param[i] == nil or type(v.Param[i]) ~= "number" then
						return false
					end
				end
				for j=1,#v.Target do
					if v.Target[j] == nil or type(v.Target[j]) ~= "number" then
						return false
					end
				end
			end
			return true
		end
	end
	return false
end

--代码解数据:
--[[
struct CheckRet
{
	grp_num,err_num {group_id},
}
--]]

function CheckTriggerGroupCfg()
	local err_tbl   = {}
	local grp_num	= 0
	local err_num   = 0
	TblPushVal(err_tbl,grp_num)
	TblPushVal(err_tbl,err_num)

	ValidTriggerGroup = {}

	for k,v in pairs(TriggerGroup) do
		if CheckTrigger(v) == true then
			grp_num = grp_num + 1
			ValidTriggerGroup[#ValidTriggerGroup + 1] = k
		else
			err_num = err_num + 1
			err_tbl[#err_tbl + 1] = k
		end
	end
	err_tbl[1] = grp_num
	err_tbl[2] = err_num

	return unpack(err_tbl)
end

--代码解数据:
--[[
struct GetRet
{
	success,
	id_group,
	cond_num   {param1,param2,param3,param4},
	operation_num {param1,param2,param3,param4,param5,param6,target1,target2}
}
--]]

function GetValidTriggerGroupCfg(grp_idx)
	local cfg_tbl  = {}
	local grp_id   = ValidTriggerGroup[grp_idx]
	if grp_idx and type(grp_idx) == "number" and grp_id then
		--正确
		TblPushVal(cfg_tbl,true)
		--Trigger组的组ID
		TblPushVal(cfg_tbl,grp_id)
		--Trigger的is_active
		TblPushVal(cfg_tbl,TriggerGroup[grp_id].is_active)
		--Trigger的is_attack_valid
		TblPushVal(cfg_tbl,TriggerGroup[grp_id].is_attack_valid)
		--Trigger的name
		TblPushVal(cfg_tbl,TriggerGroup[grp_id].name)
		--Trigger的CondLogic
		TblPushVal(cfg_tbl,TriggerGroup[grp_id].CondLogic)
		--Trigger的Event
		for i=1,#TriggerGroup[grp_id].Event do
			TblPushVal(cfg_tbl,TriggerGroup[grp_id].Event[i])
		end
		--Trigger的条件个数
		TblPushVal(cfg_tbl,#TriggerGroup[grp_id].CondParam)
		--Trigger的条件参数
		for i=1,#TriggerGroup[grp_id].CondParam do
			for j=1,#TriggerGroup[grp_id].CondParam[i] do
				TblPushVal(cfg_tbl,TriggerGroup[grp_id].CondParam[i][j])
			end
		end
	
		--Trigger的行为个数
		TblPushVal(cfg_tbl,#TriggerGroup[grp_id].Operation)
		for i=1,#TriggerGroup[grp_id].Operation do	
			--Trigger的行为参数
			for j=1,#TriggerGroup[grp_id].Operation[i].Param do
				TblPushVal(cfg_tbl,TriggerGroup[grp_id].Operation[i].Param[j])
			end
			--Trigger的Target
			for j=1,#TriggerGroup[grp_id].Operation[i].Target do
				TblPushVal(cfg_tbl,TriggerGroup[grp_id].Operation[i].Target[j])
			end
		end
	else
		--错误
		TblPushVal(cfg_tbl,false)
	end

	return unpack(cfg_tbl)
end

--代码解数据:
--[[
struct TriggerGroup
{
	id_group,
	cond_num   {param1,param2,param3,param4},
	operation_num {param1,param2,param3,param4,param5,param6,target1,target2}
}

struct TriggerCfg
{
	group_num
	{AIGroup}
}

struct RetCfg
{
	err_num {group_id},
	TriggerCfg
}
--]]

function GetTriggerGroupCfg()
	local trigger_tbl = {}
	local cfg_tbl     = {}
	local err_tbl     = {}
	local grp_num     = 0
	local err_num     = 0

	--总Trigger组的总个数
	TblPushVal(err_tbl,0)
	TblPushVal(cfg_tbl,0)
	for k,v in pairs(TriggerGroup) do
		if CheckTrigger(v) == true then
			grp_num = grp_num + 1
			--Trigger组的组ID
			TblPushVal(cfg_tbl,k)
			--Trigger的is_active
			TblPushVal(cfg_tbl,TriggerGroup[grp_id].is_active)
			--Trigger的is_attack_valid
			TblPushVal(cfg_tbl,TriggerGroup[grp_id].is_attack_valid)
			--Trigger的name
			TblPushVal(cfg_tbl,TriggerGroup[grp_id].name)
			--Trigger的CondLogic
			TblPushVal(cfg_tbl,TriggerGroup[grp_id].CondLogic)
			--Trigger的条件个数
			TblPushVal(cfg_tbl,#v.CondParam)
			--AI的条件参数
			for i=1,#v.CondParam do
				for j=1,#v.CondParam[i] do
					TblPushVal(cfg_tbl,v.CondParam[i][j])
				end
			end
			--Trigger的行为个数
			TblPushVal(cfg_tbl,#v.Operation)
			for i=1,#v.Operation do	
				--Trigger的行为参数
				for j=1,#v.Operation[i].Param do
					TblPushVal(cfg_tbl,v.Operation[i].Param[j])
				end
				--Trigger的目标
				for j=1,#v.Operation[i].Target do
					TblPushVal(cfg_tbl,v.Operation[i].Target[j])
				end
			end
		else
			err_num = err_num + 1
			err_tbl[#err_tbl + 1] = k
		end
	end
	err_tbl[1] = err_num
	cfg_tbl[1] = grp_num

	TblPushTbl(trigger_tbl,err_tbl)
	TblPushTbl(trigger_tbl,cfg_tbl)

	return unpack(trigger_tbl)
end

--测试:
--print(GetTriggerGroupCfg())

--[[
local grp_num = CheckTriggerGroupCfg()
print(grp_num)
for i=1,grp_num do
	print(GetValidTriggerGroupCfg(i))
end
--]]

