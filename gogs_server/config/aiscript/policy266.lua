--[[
	Название: Ядро эрозии (ID: 23911)
	Политика: 266
	Локация: Глаз мага (Map ID: 20)
	Координаты: (-4, 2, -49)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Ядро эрозии[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Глаз мага(-4,2,-49)><20|1|-4|2|-49>][u][[00ffff]Глаз мага(-4,-49)[-]][-][/u][/url]!"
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
