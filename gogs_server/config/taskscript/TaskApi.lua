if TaskApi == nil then TaskApi = {} end

TaskApi.TaskType =
{
	KEY	= 0,
	REGION	= 1,
}

---------------------------------------------------------------
-- 下面是C导出的底层API
--
------------------------------------------------------
-- TaskApi.ChatMessage( msg, channel )
-- 代替玩家发送聊天信息
-- msg 是字符串
-- channel 号见 TaskApi.ChatChannel
-- 部分编号无效，比如由于没有指定对象，WHISPER无效
TaskApi.ChatChannel =
{
	TASK_MSG_CHANNEL_LOCAL = 0,
	TASK_MSG_CHANNEL_WORLD = 1,
	TASK_MSG_CHANNEL_SECRET = 2,
	TASK_MSG_CHANNEL_KINGDOM = 3,
	TASK_MSG_CHANNEL_ARMY = 4,
	TASK_MSG_CHANNEL_SYSTEM = 8,
	TASK_MSG_CHANNEL_BROADCAST = 9,
}
------------------------------------------------------
-- {id1, id2,... } = TaskApi.GetActiveTaskList()
-- 获得当前ActiveTaskList。当任务状态不正常时，返回{}

------------------------------------------------------
-- {[0]=id, [1]=id, ...,[31]=id} = TaskApi.GetEquipList()
-- 获得当前装备列表上装备id。32个装备位，编号见ElementData配置。对应位无装备的话id为0

------------------------------------------------------
-- num = TaskApi.GetDouble( propClassId, typeId, index )
-- 读取一个值，例如物品数量，任务数量，经验值

------------------------------------------------------
-- TaskApi.DeliverAsMuch( propClassId, typeId, index, value, taskId )
-- 发放一个值，例如物品，发任务，经验
-- 这是一个底层API，不需要直接使用。大部分功能都被封装成了二次Api，如TaskApi.GetRepu。
--
-- 使用时，propClassId对应typeId以及 index见下表，如果typeId或者Index不存在则填0
-- 并不是每个类型都可以取值或者Deliver
TaskApi.PropClass =
{
	INVALID			= 0,
	REPU			= 1,
	VITAL			= 2,
	BIND_MONEY		= 3,
	ITEM			= 4,
	EXP			= 5,
	LEVEL			= 6,
	PACK_SPACE		= 7,
	PACK_SIZE		= 8,
	TASK_SPACE		= 9,
	TASK_COUNTER		= 10,
	ACTIVE_TASK		= 11,
	HAS_FINISH_SUCCESS_TASK	= 12,
	CAN_DELIVER_TASK	= 13,
	IS_MALE			= 14,
	BUFF			= 15,
	SKILL			= 16,
	DOUBLE_EXP_TIME		= 17,
	CURRENT_TIME		= 18,
	STAGE_KEY_VALUE		= 19,
	GLOBAL_DAILY_RANDOM	= 20,
	VIP_LEVEL		= 21,
	BIND_CASH		= 22,
	DEBUG_MODE		= 100,

	[0]  = { name = "INVALID", },
	[1]  = { name = "REPU", typeId={region=0, league=1, league_inc=2}, index=true },
	[2]  = { name = "VIAL" },
	[3]  = { name = "BIND_MONEY" },
	[4]  = { name = "ITEM", typeId={unbind=0, bind=1}, index=true },
	[5]  = { name = "EXP" },
	[6]  = { name = "LEVEL" },
	[7]  = { name = "PACK_SPACE" },
	[8]  = { name = "PACK_SIZE" },
	[9]  = { name = "TASK_SPACE", typeId={key=0, region=1} },
	[10] = { name = "TASK_COUNTER", index = true },
	[11] = { name = "ACTIVE_TASK", index = true },
	[12] = { name = "HAS_FINISH_SUCCESS_TASK", index = true },
	[13] = { name = "CAN_DELIVER_TASK", index = true },
	[14] = { name = "IS_MALE" },
	[15] = { name = "BUFF", typeId={buff_level=0, buff_remain_time=1}, index = true },
	[16] = { name = "SKILL", index = true },
	[17] = { name = "DOUBLE_EXP_TIME" },
	[18] = { name = "CURRENT_TIME" },
	[19] = { name = "STAGE_KEY_VALUE", index=true },
	[20] = { name = "GLOBAL_DAILY_RANDOM", index = true },
	[21] = { name = "VIP_LEVEL" },
	[22] = { name = "BIND_CASH" },
	[100]= { name = "DEBUG_MODE" },
}

TaskApi._event_handlers = {
	handle = function(event, tid, ...)
		for _,v in ipairs(TaskApi._event_handlers) do
		    v(event, tid, unpack(arg))
		end
	end
}

local _api = TaskApi
local api_proxy_mt = {
	__index = function(t, k)
		if type(_api[k]) == "function" then
			local func = _api[k]
			local task_id = rawget(t, "_TASK_ID")
			return function(...)
				local env = { _TASK_ID = task_id }
				setmetatable(env, {__index = _G})
				setfenv(func, env)
				return func(unpack(arg))
			end
		end
		return rawget(t, k)
	end
}

TaskApi.ForTask = function(task_id)
	local proxy = { _TASK_ID = task_id }
	setmetatable(proxy, api_proxy_mt)
	return proxy
end

------------------------------------------------------
-- 下面是再次封装的Api
------------------------------------------------------
-- 发送调试信息，仅服务器Debug模式有效
TaskApi.Print = function(x)
	if not TaskApi.GetDouble then print(x) end -- when TaskApi.GetDouble is not ready
	if not TaskApi.IsDebugMode() then return end
	local channel = TaskApi.ChatChannel.TASK_MSG_CHANNEL_LOCAL

	if( type(x) ~= "table" ) then
		TaskApi.DebugMessage(tostring(x), channel)
	else
		local count = 0
		for k, v in pairs(x) do
			if count == 0 then
				TaskApi.DebugMessage(tostring(x) .. "{", channel)
			end
			count = count + 1;
			TaskApi.DebugMessage("  " .. tostring(k) .. "=" .. tostring(v), channel)
		end
		if count == 0 then
			TaskApi.DebugMessage(tostring(x) .. "{}", channel)
		else
			TaskApi.DebugMessage("}", channel)
		end
	end
end

------------------------------------------------------
-- 获取当前时间。返回值是自1970年1月1日起至今所经过的秒数。
TaskApi.GetCurTime = function()
	return TaskApi.GetDouble(TaskApi.PropClass.CURRENT_TIME, 0, 0);
end
------------------------------------------------------
-- 获取当前时间。返回值是一个table：
-- {
--		year	= 2011,	-- 年
--		month	= 5, 		-- 月(1-12)
--		day	= 27,		-- 日(1-31)
--		hour	= 16,		-- 小时(0-23)
--		min	= 28,		-- 分钟(0-59)
--		sec	= 15,		-- 秒(0-59)
--		wday	= 5,		-- 星期(0为周日, 1为周一，...6为周六）
--		yday	= 147，	-- 一年中的第几天
-- }
TaskApi.GetCurTimeDetail = function()
	local time = TaskApi.GetCurTime()
	local result = os.date("*t", time)
	if result.wday then
		result.wday = result.wday - 1
	end
	return result
end
------------------------------------------------------
-- 读取声望。 typeId = 0 个人， 1 军团，index 为声望编号
TaskApi.GetRepu = function(typeId, index)
	return TaskApi.GetDouble(TaskApi.PropClass.REPU, typeId, index);
end
------------------------------------------------------
-- 发放和扣去声望。
-- type可以是以下类型：
-- 0 = 个人声望
-- 1 = 军团声望
-- 2 = 军团增量声望
-- 3 = 个人增量声望
-- 4 = 军团部分增量声望-日
-- 5 = 军团部分增量声望-周
-- 6 = 军团部分增量声望-月
-- 7 = 个人部分增量声望-日
-- 8 = 个人部分增量声望-周
-- 9 = 个人部分增量声望-月
-- id 为声望编号，value > 0 发放, <0 收
TaskApi.DeliverRepu = function(type, id, value)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.REPU, type, id, value, task_id)
end
------------------------------------------------------
-- 设置声望。 typeId = 0 个人， 1 军团， index 为声望编号，value > 0 发放, <0 收
TaskApi.SetRepu = function( typeId, index, value)
	local repu = TaskApi.GetRepu(typeId, index)
	local delta = value - repu
	return TaskApi.DeliverRepu(typeId, index, delta)
end
------------------------------------------------------
-- 读取体力值
TaskApi.GetVital = function()
	return TaskApi.GetDouble(TaskApi.PropClass.VITAL, 0, 0);
end
------------------------------------------------------
-- 发放体力值
TaskApi.DeliverVital = function(value)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.VITAL, 0, 0, value, task_id);
end
------------------------------------------------------
-- 读取绑定金钱。
TaskApi.GetBindMoney = function()
	return TaskApi.GetDouble(TaskApi.PropClass.BIND_MONEY, 0, 0);
end
------------------------------------------------------
-- 发放和扣去绑定金钱。value > 0 发放, <0 收
TaskApi.DeliverBindMoney = function(value)
	local task_id = _TASK_ID or 0 
	TaskApi.Print("TaskApi.DeliverBindMoney task_id = " .. task_id)
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.BIND_MONEY, 0, 0, value, task_id)
end
------------------------------------------------------
-- 读取物品数量。 item_id: 物品id
TaskApi.GetItemCount = function(item_id)
	return TaskApi.GetDouble(TaskApi.PropClass.ITEM, 0, item_id);
end
------------------------------------------------------
-- 发放和扣去物品。 id: 物品ID, count: 物品数量, is_bind: 是否绑定物品（不填默认为不绑定）
TaskApi.DeliverItem = function(id, count, is_bind)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.ITEM, is_bind and 1 or 0, id, count, task_id)
end
------------------------------------------------------
-- 发放经验，value > 0
TaskApi.DeliverExp = function(value)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.EXP, 0, 0, value, task_id)
end
------------------------------------------------------
-- 读取级别
TaskApi.GetLevel = function()
	return TaskApi.GetDouble(TaskApi.PropClass.LEVEL, 0, 0);
end
------------------------------------------------------
-- 读取包裹剩余空间
TaskApi.GetPackSpace = function()
	return TaskApi.GetDouble(TaskApi.PropClass.PACK_SPACE, 0, 0);
end
------------------------------------------------------
-- 获得玩家背包大小
TaskApi.GetPackSize = function()
	return TaskApi.GetDouble(TaskApi.PropClass.PACK_SIZE, 0, 0)
end
------------------------------------------------------
-- 增加玩家背包大小
TaskApi.AddPackSize = function(count)
	local task_id = _TASK_ID or 0 
	if type(count) ~= "number" or count <= 0 then return end
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.PACK_SIZE, 0, 0, count, task_id)
end
------------------------------------------------------
-- 设置玩家背包大小 (只能增加，若参数size小于目前背包大小，则调用无效果)
TaskApi.SetPackSize = function(size)
	local task_id = _TASK_ID or 0 
	local current = TaskApi.GetCommonPackSize()
	if type(size) ~= "number" or size <= current then return end
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.PACK_SIZE, 0, 0, size - current, task_id)
end
------------------------------------------------------
-- 读取任务剩余空间, typeId = 0 主线， 1 区域
TaskApi.GetTaskSpace = function(typeId)
	return TaskApi.GetDouble(TaskApi.PropClass.TASK_SPACE, typeId, 0);
end
------------------------------------------------------
-- 获取任务完计数
TaskApi.GetFinishedCounter = function(id)
	return TaskApi.GetDouble(TaskApi.PropClass.TASK_COUNTER, 0, id)
end
------------------------------------------------------
-- 增加任务完成计数
TaskApi.IncreaseFinishedCounter = function(id, count)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.TASK_COUNTER, 0, id, count, task_id)
end
------------------------------------------------------
-- 清除任务完成计数
TaskApi.ClearFinishedCounter = function(id)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.TASK_COUNTER, 0, id, -1, task_id)
end
------------------------------------------------------
-- 检查任务是否在身上, index为任务模板号，返回布尔
TaskApi.HasTask = function(index)
	return TaskApi.GetDouble(TaskApi.PropClass.ACTIVE_TASK, 0, index) ~= 0;
end
------------------------------------------------------
-- 发任务, index为任务模板号
TaskApi.DeliverTask = function(index)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.ACTIVE_TASK, 0, index, 1, task_id)
end
------------------------------------------------------
-- 任务是否成功完成, index为任务模板号，返回布尔
TaskApi.HasFinishSuccessTask = function(index)
	return TaskApi.GetDouble(TaskApi.PropClass.HAS_FINISH_SUCCESS_TASK, 0, index) ~= 0
end
------------------------------------------------------
-- 判断是否可以发放任务, index为任务模板编号，注意！返回TaskErrorCode, 返回0表示成功
TaskApi.CanDeliverTask = function(index)
	return TaskApi.GetDouble(TaskApi.PropClass.CAN_DELIVER_TASK, 0, index);
end
------------------------------------------------------
-- 判断是否男性
TaskApi.IsMale = function()
	return TaskApi.GetDouble(TaskApi.PropClass.IS_MALE, 0, 0) ~= 0;
end
------------------------------------------------------
-- 获得玩家Buff层数，若没有该buff则返回0
TaskApi.GetBuff = function(buff_id)
	return TaskApi.GetDouble(TaskApi.PropClass.BUFF, 0, buff_id)
end
------------------------------------------------------
-- 获得玩家Buff剩余时间(秒)，若没有该buff则返回-1
TaskApi.GetBuffRemainTime = function(buff_id)
	return TaskApi.GetDouble(TaskApi.PropClass.BUFF, 1, buff_id)
end
------------------------------------------------------
-- 给玩家发放Buff，注意是通过技能发放，参数为技能id和技能等级
TaskApi.DeliverBuff = function(skill_id, skill_level)
	local task_id = _TASK_ID or 0 
	skill_level = skill_level or 1
	if skill_level < 0 then
		return
	end
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.BUFF, 0, skill_id, skill_level, task_id)
end
------------------------------------------------------
-- 给玩家驱散Buff，注意参数是buff id
TaskApi.TakeAwayBuff = function(buff_id)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.BUFF, 0, buff_id, -1, task_id)
end
------------------------------------------------------
-- 获取玩家技能等级，未学习该技能则返回0
TaskApi.GetSkillLevel = function(id)
	return TaskApi.GetDouble(TaskApi.PropClass.SKILL, 0, id)
end
------------------------------------------------------
-- 玩家学习技能，不填level则该技能升一级
TaskApi.LearnSkill = function(id, level)
	local task_id = _TASK_ID or 0 
	if not level or level <= 0 then
		level = TaskApi.GetSkillLevel(id) + 1
	end
	return TaskApi.DeliverAsMuch( TaskApi.PropClass.SKILL, 0, id, level, task_id)
end
------------------------------------------------------
-- 玩家遗忘技能
TaskApi.ForgetSkill = function(id)
	return TaskApi.GetDouble(TaskApi.PropClass.SKILL, 0, id, -1)
end
------------------------------------------------------
-- 获得玩家双倍经验时间（秒）
TaskApi.GetDoubleExpTime = function()
	return TaskApi.GetDouble(TaskApi.PropClass.DOUBLE_EXP_TIME, 0, 0)
end
------------------------------------------------------
-- 给玩家发放双倍经验时间（秒）
TaskApi.DeliverDoubleExpTime = function(double_exp_time)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.DOUBLE_EXP_TIME, 0, 0, double_exp_time, task_id)
end
------------------------------------------------------
-- 获取场景参数
TaskApi.GetStageValue = function(id)
	return TaskApi.GetDouble(TaskApi.PropClass.STAGE_KEY_VALUE, 0, id)
end
------------------------------------------------------
-- 增加场景参数, delta可为负值
TaskApi.AddStageValue = function(id, delta)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.STAGE_KEY_VALUE, 0, id, delta, task_id)
end
------------------------------------------------------
-- 设置场景参数
TaskApi.SetStageValue = function(id, value)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.STAGE_KEY_VALUE, 0, -id, value, task_id)
end
------------------------------------------------------
-- 获得全局每日随机数
TaskApi.GlobalDailyRand = function(seed)
	if type(seed) ~= "number" then seed = 0 end
	return TaskApi.GetDouble(TaskApi.PropClass.GLOBAL_DAILY_RANDOM, 0, seed)
end
-- 获得VIP等级
TaskApi.GetVipLevel = function()
	return TaskApi.GetDouble(TaskApi.PropClass.VIP_LEVEL, 0, 0)
end
------------------------------------------------------
-- 奖励绑定元宝
TaskApi.DeliverBindCash = function(value)
	local task_id = _TASK_ID or 0 
	return TaskApi.DeliverAsMuch(TaskApi.PropClass.BIND_CASH, 0, 0, value, task_id)
end
------------------------------------------------------
-- 判断是否调试模式
TaskApi.IsDebugMode = function()
	return TaskApi.GetDouble(TaskApi.PropClass.DEBUG_MODE, 0, 0) ~= 0 end
------------------------------------------------------
-- 添加事件处理函数，该函数至少需要两个参数：event, tid
-- 在事件处理函数被调用时，event可能取值为"deliver", "award" 或 "failed"
TaskApi.AddEventHandler = function(handler)
	if type(handler) == "function" then
		table.insert(TaskApi._event_handlers, handler)
	end
end
