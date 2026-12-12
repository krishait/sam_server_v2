--[[
	Название: Дух славы (ID: 23118)
	Политика: 263
	Локация: Святая гора (Map ID: 13)
	Координаты: (92, 64, -23)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Дух славы[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Святая гора(92,64,-23)><13|1|92|64|-23>][u][[00ffff]Святая гора(92,-23)[-]][-][/u][/url]!"
	aiObj:Say(msg, 2, true)
end

function Main(aiObj)
	Announce(aiObj)
	while true do
		aiObj:Sleep(3600)
	end
end

function Battle(aiObj)
end

function OnDeath(aiObj, idAttacker)
end

function OnReborn(aiObj)
end

function OnStartCombat(aiObj)
end

function OnEndCombat(aiObj)
end

function OnPathEnd(aiObj, pathid)
end

function OnKillTarget(aiObj, idWho)
end

function OnGreeting(aiObj, who, faction)
end

function OnScriptEvent(aiObj, who, param1, param2)
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
end
