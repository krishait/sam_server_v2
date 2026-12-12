--[[
-- PolicyGroup[策略ID] = { 策略的TriggerID, ... }
PolicyGroup = {}
PolicyGroup[1] = { 1, 20, 30 }
PolicyGroup[2] = { 32, 10, 43 }
--]]

dofile("config/script/policydata.lua")

ValidPolicyGroup = {}

function TblPushVal(cfg_tbl,val)
	if cfg_tbl and type(cfg_tbl) == "table" then
		cfg_tbl[#cfg_tbl + 1] = val
	else
		print("TblPushVal error type.")
	end
end

function CheckPolicy(policy_tbl)
	if policy_tbl and type(policy_tbl) == "table" then
		for k,v in pairs(policy_tbl) do
			if v == nil or type(v) ~= "number" then
				return false
			end
		end
		return true
	end

	return false
end

function CheckPolicyGroupCfg()
	local err_tbl   = {}
	local grp_num   = 0
	local err_num   = 0
	TblPushVal(err_tbl,grp_num)
	TblPushVal(err_tbl,err_num)

	ValidPolicyGroup = {}

	for k,v in pairs(PolicyGroup) do
		if CheckPolicy(v) == true then
			grp_num = grp_num + 1
			ValidPolicyGroup[#ValidPolicyGroup + 1] = k
		else
			err_num = err_num + 1
			err_tbl[#err_tbl + 1] = k
		end
	end
	err_tbl[1] = grp_num
	err_tbl[2] = err_num

	return unpack(err_tbl)
end

function GetValidPolicyGroupCfg(grp_idx)
	local cfg_tbl = {}
	local grp_id  = ValidPolicyGroup[grp_idx]
	if grp_idx and type(grp_id) == "number" and grp_id then
		--正确
		TblPushVal(cfg_tbl,true)
		--Policy组的组ID
		TblPushVal(cfg_tbl,grp_id)
		--Policy的trigger id个数
		TblPushVal(cfg_tbl,#PolicyGroup[grp_id])
		for i=1,#PolicyGroup[grp_id] do
			TblPushVal(cfg_tbl,PolicyGroup[grp_id][i])
		end
			
	else
		--错误
		TblPushVal(cfg_tbl,false)
	end

	return unpack(cfg_tbl)
end


