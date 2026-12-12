--[[
	Название: Каменный дух (ID: 23115)
	Политика: 260
	Локация: Пустыня затмения (Map ID: 3)
	Координаты: (-162, 0, 195)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Каменный дух[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Пустыня затмения(-162,0,195)><3|1|-162|0|195>][u][[00ffff]Пустыня затмения(-162,195)[-]][-][/u][/url]!"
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
