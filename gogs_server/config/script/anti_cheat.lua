--
--//0
--	ACTIVITY_CHANGE_REASON_AUCTION = 0,		//ÅÄÂô³É¹¦Âô³ön¸öÎïÆ·
--	ACTIVITY_CHANGE_REASON_MAIL,			//ÓÊ¼ÄÎïÆ·³¬¹ýn¸ö
--	ACTIVITY_CHANGE_REASON_NO_UIEVENT,		//ÀúÊ·ÉÏÃ»ÓÐ½çÃæµã»÷ÊÂ¼þ
--	ACTIVITY_CHANGE_REASON_CLICK,			//Á¬Ðø5´Îµã»÷Í¬Ò»¿Ø¼þµÄÍ¬Ò»Î»ÖÃ
--	ACTIVITY_CHANGE_REASON_NO_MANUAL_MOVE,		//ÀúÊ·²»Ê¹ÓÃÊÖ¶¯ÒÆ¶¯(ËãPCÄ£ÄâÆ÷µÄasdwÒÆ¶¯)
--//5
--	ACTIVITY_CHANGE_REASON_FRIENDS,			//Õý³£ºÅÔÚºÃÓÑÖÐµÄ±ÈÖØ
--	ACTIVITY_CHANGE_REASON_NO_LEAGUE,		//Ã»ÓÐ¹«»á
--	ACTIVITY_CHANGE_REASON_CHAT,			//ÀúÊ·¹«»á¡¢ºÃÓÑÁÄÌì×ÜÊýÐ¡ÓÚÄ³Öµ
--	ACTIVITY_CHANGE_REASON_NAME,			//Ê¹ÓÃËæ»úÃû×Ö
--	ACTIVITY_CHANGE_REASON_VIP,			//VIP
--//10
--	ACTIVITY_CHANGE_REASON_WEEK_CARD,		//¼¤»îÖÜ¿¨
--	ACTIVITY_CHANGE_REASON_MONTH_CARD,		//¼¤»îÔÂ¿¨
--	ACTIVITY_CHANGE_REASON_TEAM_PLATFORM,		//Ê¹ÓÃ×é¶ÓÆ½Ì¨Æ¥Åä¹¦ÄÜ
--	ACTIVITY_CHANGE_REASON_3V3,			//3v3¾º¼¼³¡
--	ACTIVITY_CHANGE_REASON_BATTLE,			//»ìãçÕ½³¡»òÕßÕ½³¡
--//15
--	ACTIVITY_CHANGE_REASON_HELL_INSTANCE,		//Íê³ÉµØÓü¸±±¾ÈÕ³£
--	ACTIVITY_CHANGE_REASON_FANGLANGWANG,		//Íê³É·ÅÀËÍõÈÕ³£

--weight½ö¶ÔÁÄÌìÓë¼¸¸ö×é¶Ó¸±±¾ÉúÐ§
-- > threshold
--

_take_effect = 0

_data = 
{
	--AUCTION
	[0] =
	{
		threshold	= 3,
		punish		= 10,	
		weight		= 0,
	},
	--SENDMAIL
	[1] =
	{
		threshold	= 3,
		punish		= 10,	
		weight		= 0,
	},
	--NO_UIEVENT
	[2] =
	{
		threshold	= 0,
		punish		= 150,	
		weight		= 0,
	},
	--CLICK
	[3] =
	{
		threshold	= 0,
		punish		= 30,	
		weight		= 0,
	},
	--MANUAL_MOVE
	[4] =
	{
		threshold	= 5,
		punish		= 20,	
		weight		= 0,
	},
	--FRIENDS
	[5] =
	{
		threshold	= 6,	--<=
		punish		= 6,	
		weight		= 1,
	},
	--NO_LEAGUE
	[6] =
	{
		threshold	= 0,
		punish		= 5,	
		weight		= 0,
	},
	--CHAT
	[7] =
	{
		threshold	= 5,
		punish		= 5,	
		weight		= 1,
	},
	--RANDOM_NAME
	[8] =
	{
		threshold	= 0,
		punish		= 20,	
		weight		= 0,
	},
	--WEEK
	[10] =
	{
		threshold	= 0,
		punish		= 50,	--½±Àø
		weight		= 0,
	},
	--MONTH
	[11] =
	{
		threshold	= 0,
		punish		= 50,	--½±Àø
		weight		= 0,
	},
	--TEAM_PLATFORM
	[12] =
	{
		threshold	= 10,
		punish		= 0,	
		weight		= 1,
	},
	--3v3
	[13] =
	{
		threshold	= 5,
		punish		= 0,	
		weight		= 2,
	},
	--BATTLE
	[14] =
	{
		threshold	= 5,
		punish		= 0,	
		weight		= 2,
	},

}
