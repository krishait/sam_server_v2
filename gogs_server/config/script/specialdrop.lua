
math.randomseed(os.time())

function PersonalDrop(monster_tid,player_id)

end

--[[
DropAPI = {}
function DropAPI.GetPlayerLevel(player_id)
	return 30
end
function DropAPI.GetPlayerReputation(player_id, repu_id)
	return 5
end
function DropAPI.ModifyPlayerReputation(player_id, repu_id, repu_offset)
	return 1
end
function DropAPI.GetPlayerProfession(player_id)
	return 2
end
print(PersonalDrop(1539,30))
]]
