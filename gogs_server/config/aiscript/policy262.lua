--[[
	Название: Дух возрождения (ID: 23117)
	Политика: 262
	Локация: Лазурная степь (Map ID: 6)
	Координаты: (-159, -12, -50)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Дух возрождения[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Лазурная степь(-159,-12,-50)><6|1|-159|-12|-50>][u][[00ffff]Лазурная степь(-159,-50)[-]][-][/u][/url]!"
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
