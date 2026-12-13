
function ClearAll(debugmode)
-- 关闭所有应该关闭的内容
	local ns = {};
	ns.date = os.date;
	ns.time = os.time;
	os = ns;
	io = nil;
	file = nil;
	if(not debugmode) then
	--	xdofile = nil
	end
	--dofile = nil;
	load = nil;
	loadstring = nil;
	--loadfile = nil;
	package = nil;
	math.random = __ABASE_Random;

end

function InitClear()
-- do nothing here
end

local IndexToFile =
{
	[0] = "config/taskscript/task_preload.lua",
	[1] = "config/script/instance.lua",
	[2] = "config/script/single_challenge.lua",
	[3] = "config/script/publicbattle.lua",
	[4] = "config/script/specialdrop.lua",
	[5] = "config/script/trigger.lua",
	[6] = "config/script/policy.lua",
	[7] = "config/script/pvpladder.lua",
}

function Init(index, debugmode)
	xdofile = dofile
	ClearAll(debugmode);
	return IndexToFile[index];
end
