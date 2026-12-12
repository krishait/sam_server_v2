--[[
	Название: Дух-всадник (ID: 23113)
	Политика: 258
	Локация: Ледник (Map ID: 10)
	Координаты: (-146, 2, 187)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Дух-всадник[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>Ледник(-146,2,187)><10|1|-146|2|187>][u][[00ffff]Ледник(-146,187)[-]][-][/u][/url]!"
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
