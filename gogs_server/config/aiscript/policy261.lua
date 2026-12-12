--[[
	Название: Морозный дух (ID: 23116)
	Политика: 261
	Локация: Мерзлота (Map ID: 12)
	Координаты: (-210, -7, -85)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Морозный дух[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Мерзлота(-210,-7,-85)><12|1|-210|-7|-85>][u][[00ffff]Мерзлота(-210,-85)[-]][-][/u][/url]!"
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
