-- 通用冷却时间配置文件

_data = {}

-- _data[0] =
-- {
-- 	daily_limit = {20,30,40}, -- 每日次数限制，按VIP等级算，VIP0-15，没写到的VIP等级使用最后一个数
-- 	daily_limit = {}, -- 无次数限制则填空列表
-- 	cooldown_once = 1800, -- 每次操作增加的冷却时间，无冷却限制写0
-- 	cooldown_threshold = 1800, -- 进入冷却时间的阈值，无冷却限制写0
-- 	dec_cooldown_price_cash = 1, -- 清除单位冷却时间花费（元宝），不可购买写0
-- 	dec_cooldown_price_bind_cash = 4, -- 清除单位冷却时间花费（绑定元宝），不可购买写0
-- }

_data[0] = -- 挑战入侵者
{
	daily_limit = {20,},
	cooldown_once = 1800,
	cooldown_threshold = 1800,
	dec_cooldown_price_cash = 1,
	dec_cooldown_price_bind_cash = 4,
}

_data[1] = -- 摇晃灵魂树普通奖励
{
	daily_limit = {5,},
	cooldown_once = 1800,
	cooldown_threshold = 1800,
	dec_cooldown_price_cash = 0.5,
	dec_cooldown_price_bind_cash = 2,
}

_data[2] = -- 摇晃灵魂树元宝奖励
{
	daily_limit = {},
	cooldown_once = 79200,
	cooldown_threshold = 79200,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}

_data[3] = -- 祈福
{
	daily_limit = {},
	cooldown_once = 3600,
	cooldown_threshold = 3600,
	dec_cooldown_price_cash = 1,
	dec_cooldown_price_bind_cash = 4,
}

_data[4] = -- 删除好友
{
	daily_limit = {3,},
	cooldown_once = 0,
	cooldown_threshold = 0,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}

-- 废弃，购买体力的次数在VIP配置中，此段勿删
_data[5] = -- 购买体力
{
	daily_limit = {10,},
	cooldown_once = 0,
	cooldown_threshold = 0,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}

_data[6] = -- 副本扫荡
{
	daily_limit = {},
	cooldown_once = 900,
	cooldown_threshold = 3600,
	dec_cooldown_price_cash = 1,
	dec_cooldown_price_bind_cash = 4,
}

_data[7] = -- 离线竞技场
{
	daily_limit = {}, -- 离线竞技场次数限制单独做，这里务必填空列表
	cooldown_once = 600,
	cooldown_threshold = 900,
	dec_cooldown_price_cash = 1,
	dec_cooldown_price_bind_cash = 4,
}

_data[8] = -- 当期彩票抽奖次数限制
{
	daily_limit = {100,},
	cooldown_once = 0, -- 彩票没有冷却时间
	cooldown_threshold = 0,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}

_data[9] = -- 免费立即到达次数限制
{
	daily_limit = {0, 10, 12, 14, 16, 18, 20,},
	cooldown_once = 0, -- 免费立即到达没有冷却时间
	cooldown_threshold = 0,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}

_data[10] = -- 增加亲密度的冷却时间
{
	daily_limit = {},
	cooldown_once = 0,
	cooldown_threshold = 0,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}

_data[11] = -- 世界聊天冷却限制
{
	daily_limit = {200, 300, 500, 1000,},
	cooldown_once = 60,
	cooldown_threshold = 300,
	dec_cooldown_price_cash = 0,
	dec_cooldown_price_bind_cash = 0,
}
