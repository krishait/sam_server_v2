--[[
	Название: Лесной дух (ID: 23114)
	Политика: 259
	Локация: Колдовской лес (Map ID: 8)
	Координаты: (-38, 19, -224)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Лесной дух[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Колдовской лес(-38,19,-224)><8|1|-38|19|-224>][u][[00ffff]Колдовской лес(-38,-224)[-]][-][/u][/url]!"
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
