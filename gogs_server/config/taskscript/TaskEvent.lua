local ScriptInit =
{
	-- 辅助函数库 -------------------------------------------------
	"config/taskscript/Utils.lua",
	"config/taskscript/TaskApi.lua",
};

local TaskEventScripts =
{
	-- 事件处理代码加载
	-- 新任务处理添加在这里
	---------------------------------------------------------------
};
local loadErrorStrs = {};

function LoadScripts(scriptList)
	for i, scriptName in pairs(scriptList) do
		local status, err = pcall(dofile, scriptName)
		if not status then
			local errstr = "LoadScript(" ..tostring(scriptName) .."), result = " .. tostring(status) .. ", err = " .. tostring(err)
			print(errstr)
			table.insert(loadErrorStrs, errstr);
		end
	end
end

LoadScripts(ScriptInit)

function LoadTaskScripts(list)
	for _, name in pairs(list) do
		local trunk, err = loadfile(name)
		if not trunk then
			local msg = string.format("LoadTaskScripts failed: %s", name)
			print(msg)
			table.insert(loadErrorStrs, msg);
		else
			local env = {}
			setmetatable(env, {__index = _G})
			setfenv(trunk, env)
			local success, err = pcall(trunk)
			if not success then
				local msg = string.format("LoadTaskScripts failed: %s", name)
			print(msg)
			table.insert(loadErrorStrs, msg);
        	end
        end
    end
end

local dynamic_loaded = {}
function DynamicLoadTaskScript(tid)
	if dynamic_loaded[tid] ~= nil then
		return
	end

	local path = string.format("config/taskscript/tasks/task%d.lua", tid)
	local chunk, err = loadfile(path)
	if chunk then
		local task_api = TaskApi.ForTask(tid)
		local env = {_TASK_ID = tid, TaskApi = task_api}
		setmetatable(env, {__index = _G})
		setfenv(chunk, env)
		--TaskApi.Print("Dynamic load: " .. path)
		local success, err = pcall(chunk)
		dynamic_loaded[tid] = success ~= false
		if not success then
			TaskApi.Print("Dynamic load failed: " .. err)
		end
	else
		--TaskApi.Print("Dynamic load failed: " .. path)
		dynamic_loaded[tid] = false
	end
end

TaskErrorCode =
{
	TASK_ERR_SUCCESS			= 0,
	TASK_ERR_INDETERMINATE			= 1,
	TASK_ERR_SAME_TASK			= 2,
	TASK_ERR_FULL				= 3,
	TASK_ERR_CANT_REDO			= 4,
	TASK_ERR_FINISH_COUNT			= 5,
	TASK_ERR_WRONG_TIME			= 6,
	TASK_ERR_LEVEL				= 7,
	TASK_ERR_FIGHT				= 8,
	TASK_ERR_TITLE				= 9,
	TASK_ERR_VITAL				= 10,
	TASK_ERR_BATTLE_SCORE			= 11,
	TASK_ERR_REPU				= 12,
	TASK_ERR_PREV_TASK			= 13,
	TASK_ERR_PROF				= 14,
	TASK_ERR_PK_VALUE			= 15,
	TASK_ERR_SKILL				= 16,
	TASK_ERR_BUFF				= 17,
	TASK_ERR_ACCOMP				= 18,
	TASK_ERR_ITEM				= 19,
	TASK_ERR_REGION				= 20,
	TASK_ERR_ZONE				= 21,
	TASK_ERR_ACHIEVEMENT_POINT		= 22,
	TASK_ERR_GLOBAL_KEYVAL			= 23,
	TASK_ERR_LUA_CALL			= 24,
	TASK_ERR_DEAD_UNRECEIVE			= 25,

	TASK_ERR_MAX_RCV			= 26,
	TASK_ERR_NO_TASK_TEMPL			= 27,
	TASK_ERR_NOT_CAPTAIN			= 28,
	TASK_ERR_IN_INSTANCE			= 29,
	TASK_ERR_INSTANCE_NOT_EXIST		= 30,
	TASK_ERR_INSTANCE_VITAL			= 31,
	TASK_ERR_INSTANCE_COUNT			= 32,
	TASK_ERR_ENTER_INSTANCE			= 33,
	TASK_ERR_CREATE_INSTANCE		= 34,
};

ScriptTaskRouter = {
	set = function(tid, o)
		if type(tid) ~= "number" then return end
		if ScriptTaskRouter[tid] then
			TaskApi.Print(string.format("^ff0000ScriptTask Warnning: task %d duplicated script handlers!!", tid))
		end
		ScriptTaskRouter[tid] = o
	end,

	get = function(tid)
		if type(tid) ~= "number" then return end
		return ScriptTaskRouter[tid]
	end
}
ScriptTask = {
	CanDeliver = function(tid) return 0 end,
	OnDeliver = function(tid) end,
	CanAward = function(tid, bSuccess) return 0 end,
	OnAward = function(tid, bSuccess) end,
}
function ScriptTask:new(tid, ...)
	local o = {}
	setmetatable(o, self)
	self.__index = self

	for _, v in ipairs({tid, unpack(arg)}) do
		if type(v) == "number" then
			ScriptTaskRouter.set(v, o)
		elseif type(v) == "table" then
			local from = v.from or 0
			local to = v.to or 0
			if from > 0 and to > 0 then
				for i = from,to do
					ScriptTaskRouter.set(i, o)
				end
			end
		end
	end
	return o
end

local function safe_call(func, ...)
	local result = {pcall(func, unpack(arg))}
	if result[1] then
		return unpack(result, 2)
	else
		TaskApi.Print(result[2])
	end
end

----------------------------------------------------
--C++事件调用入口
-- 目前是四个接口: CanDeliver, IsFailed, OnDeliver; OnSubFinish, OnFinish
-- 如果任务接受条件勾选了脚本选项，那么在发任务前置条件判断中触发CanDeliver
-- 如果任务接受操作勾选了脚本选项，那么在发任务后触发OnDeliver
-- 如果任务失败条件勾选了脚本选项，那么在失败条件判断中触发IsFailed
-- 如果子目标完成操作勾选了脚本选项，那么在子目标完成后会调用OnSubFinish
-- 如果任务完成操作勾选了脚本选项，那么在任务完成后会调用OnFinish
-- 返回的编码（见TaskErrorCode)将通知客户端。 --
-- 目前代码仅在服务器端执行，没有客户端表现
----------------------------------------------------
-- TaskErrorCode = CanDeliver(tid) 判断能否发任务 -- 在脚本任务发放之前触发。如果不阻止任务发放，该函数须返回0。 -- 如果返回其他值，那么任务将跳过该轮完成，等待下次触发（定时触发/NPC交任务)
function CanDeliver(tid)
	DynamicLoadTaskScript(tid)
	local task = ScriptTaskRouter[tid]
	if type(task) == "table" and type(task.CanDeliver) == "function" then
		return safe_call(task.CanDeliver, tid) or 0
	end
	return 0
end

function OnDeliver(tid)
	DynamicLoadTaskScript(tid)
	local task = ScriptTaskRouter.get(tid)
	if task then
		safe_call(task.OnDeliver, tid)
	end
	TaskApi._event_handlers.handle("deliver", tid)
	return 0
end


-- TaskErrorCode = IsFailed(tid, bSuccess) 判断是否失败
function IsFailed(tid)
	DynamicLoadTaskScript(tid)
	local task = ScriptTaskRouter.get(tid)
	if task then
		return safe_call(task.IsFailed, tid, bSuccess) or 0
	end
	return 0
end

function OnSubFinish(tid, idx)
	DynamicLoadTaskScript(tid)
	local task = ScriptTaskRouter.get(tid)
	if task then
		safe_call(task.OnSubFinish, tid, idx)
	end
	TaskApi._event_handlers.handle(bSuccess and "success" or "failed", tid)
	return 0
end

function OnFinish(tid, bSuccess)
	DynamicLoadTaskScript(tid)
	local task = ScriptTaskRouter.get(tid)
	if task then
		safe_call(task.OnFinish, tid, bSuccess)
	end
	TaskApi._event_handlers.handle(bSuccess and "success" or "failed", tid)
	return 0
end

-- OnPlayerEnterWorld
-- 玩家进入世界时触发
function OnPlayerEnterWorld()
	for _, v in ipairs(loadErrorStrs) do
		TaskApi.Print(v)
	end
end

LoadTaskScripts(TaskEventScripts)

