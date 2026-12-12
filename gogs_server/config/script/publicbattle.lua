function GetAward(battletid, playerlevel, rank, score, result)
local item_id = 0
local item_count = 0
local exp = 0
local bind_money = 0
local money = 0
local repu_id = 8
local repu_value = 0
local timeplus = 1
local weekplus = 1
local temptime = os.time()
local weeks =  os.date("%w",temptime)
local hours = os.date("%H",temptime)
local weeks = tonumber(weeks)
local hours = tonumber(hours)

--[[
if weeks == 6 or weeks == 0 then
    weekplus = 2
end

if hours > 10 then
    timeplus = 2
end
--]]
exp = (39*playerlevel*playerlevel-1644*playerlevel+19056)*(1-0.5*result)*weekplus*timeplus
repu_value = score*weekplus*timeplus
--item_count = score*0.1
return item_id, item_count, exp, bind_money, money, repu_id, repu_value	
end

