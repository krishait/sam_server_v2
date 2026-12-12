--[[
	Название: Дух-жнец (ID: 23112)
	Политика: 257
	Локация: 1 уровень Чистилища (Map ID: 9)
	Координаты: (193, 18, 217)
]]--

local function Announce(aiObj)
	local msg = "[F50000]Мировой босс [00ffff]Дух-жнец[F50000] появился на 1 канале в локации [FFFFFF][url=<4><>1 уровень Чистилища(193,18,217)><9|1|193|18|217>][u][[00ffff]1 уровень Чистилища(193,217)[-]][-][/u][/url]!"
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
