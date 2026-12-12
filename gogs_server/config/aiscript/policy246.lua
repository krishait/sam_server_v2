--[[
	Название: Дух магии (ID: 23119)
	Политика: 246
	Локация: Глаз мага (Map ID: 20)
	Координаты: (152, 0, -29)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Дух магии[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Глаз мага(152,0,-29)><20|1|152|0|-29>][u][[00ffff]Глаз мага(152,-29)[-]][-][/u][/url]!"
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
