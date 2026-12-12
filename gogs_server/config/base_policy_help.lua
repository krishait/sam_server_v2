--[[
AI½Å±¾½Ó¿Ú´úÂë0.1a ²âÊÔ°æ

	¹ØÓÚAI½Å±¾ÏµÍ³£¬AI½Å±¾ÏµÍ³ÊÇÊÔÍ¼¿ØÖÆAI¶ÔÏó×ö³öÂß¼­ĞĞÎªºÍ¿ØÖÆĞĞÎªµÄ´úÂë£¬ÓÉCÖ§³Ö´úÂë¡¢LUA½Ó¿Ú´úÂë¡¢
	LUA½Å±¾Âß¼­´úÂëÈı²¿·Ö×é³É¡£ Òª½øĞĞ±àÖÆÂß¼­µÄ²¿·ÖÊÇ×îºóÒ»²¿·Ö£¬ºóÃæ½«´Ë²¿·Ö³ÆÎª"AI½Å±¾"¡£

	Ã¿¸öAI½Å±¾¶ÔÏó£¬»áÓµÓĞÒ»Ì×µ¥¶ÀµÄ»·¾³£¬²»Í¬µÄ¶ÔÏóÖ®¼äÃ»ÓĞÁªÏµ¡£Ã¿ÀàAI½Å±¾µÄÂß¼­Ó¦¼¯ºÏÔÚÒ»¸öÔ´ÎÄ¼şÖĞ,
	²»Ó¦Ê¹ÓÃdofile include require...²Ù×÷¼ÓÔØÆäËûÄÚÈİ¡£ AI½Å±¾¶ÔÏóÅĞ¶ÏÀàËÆaipolicyµÄ»úÖÆ¡£

----------------------------------------------------------------------------------------------------------------------------------------------------------------
Ò»¸öAI½Å±¾¿ÉÒÔÊ¹ÓÃÈçÏÂµÄÓëaiObjÏà¹ØµÄ½Ó¿Ú

-- ·ÇÊ±¼äº¯Êı
aiObj:Say(str, type, bub)		ËµÒ»¾ä»°£¬Ëµ»°µÄ¸ñÊ½ºÍaipolicyÀïµÄÍêÈ«Ò»ÖÂ 
							str 	string 	ÒªËµµÄ»°£¬¸ñÊ½ÎªUTF-8£¨¶ÔÓÚÓ¢ÎÄÖ±½ÓÊäÈë¼´¿É£© ×¢Òâ²»Òª¹ı³¤£¬·ñÔò¿ÉÄÜ»áÔì³É¶ÏÏß
							type    enum ±íÊ¾º°»°·¶Î§µÄÃ¶¾ÙÀàĞÍ 
								0 - Ä¬ÈÏÖµ ¸½½üº°»°
								1 - ±¾µØÍ¼º°»° 
								2 - È«ÊÀ½ç´óÀ®°È(Ä¿Ç°Ö»Ö§³ÖÕâÖÖÀàĞÍ)
								3 - ¾üÍÅº°»°£¨Ö»ÔÚ¾üÍÅ»ùµØÄÚÉúĞ§£©
							bub boolean ÊÇ·ñÏÔÊ¾ÅİÅİ
							ÎŞ·µ»ØÖµ

aiObj:Wisper(idWho,str)			¶ÔÖ¸¶¨µÄÍæ¼ÒËµÒ»¾ä»°£¬Ö»ÓĞ¸ÃÍæ¼ÒÏÔÊ¾
					idWho 	int 	Òª¶ÔË­Ëµ»°£¬ÕâÊÇÍæ¼ÒµÄID
					str	string	ÒªËµµÄ»°£¬¸ñÊ½ÎªUTF-8 ÒªÇóÍ¬Say
					ÎŞ·µ»ØÖµ

aiObj:GetSelfMovePos(x,y,z)		¼ì²é¸ÃµãÊÇ·ñ¿É´ï
					·µ»ØÖµ
						bool	ÊÇ·ñ¿É´ï
						x	×ø±êÎ»ÖÃ
						y
						z

aiObj:GetSelfPos()			È¡µÃ×Ô¼º×ø±ê
					·µ»Ø 	float x
						float y
						float z

aiObj:GetSelfID()			È¡µÃ×Ô¼ºµÄID
					·µ»Ø 	int id

aiObj:GetSelfHP()			È¡µÃ×Ô¼ºµÄÑªÁ¿
					·µ»Ø 	int hp
						int max_hp
aiObj:GetSelfBP()			È¡µÃ×Ô¼ºµÄbreak value
					·µ»Ø 	int bp 
						int max_bp

aiObj:ActiveSpawner(ctrlid,active)	¼¤»î»òÕßÈ¡Ïû¿ØÖÆÆ÷
					ctrlid 	int 	¿ØÖÆID
					active 	boolean ÊÇ·ñ¼¤»î
					ÎŞ·µ»ØÖµ

aiObj:SelfDisappear()			×ÔÏûÊ§
					ÎŞ·µ»ØÖµ

aiObj:ChangeStrongFactor(strong_factor, scale_time)
					¸ü¸ÄÇ¿×³ÏµÊı
					strong_factor	Ç¿×³ÏµÊı
					scale_time	³ÖĞøÊ±¼ä(ºÁÃë)

aiObj:NPCTransform(tid)			±äÉí
					tid		Ä£°åid

aiObj:SimpleTransform(tid)		¼òµ¥±äÉí
					tid		Ä£°åid

aiObj:ChangePath(pathid, pathtype, move_mode)	
					¿ªÊ¼ÒÔÁíÍâÒ»ÌõÂ·ÏßĞĞ½ø
					pathid 	int	Â·ÏßID
					pathtype int    Ñ­»·ÀàĞÍ£º0 ÖÕµãÍ£Ö¹£¬ 1 Ô­Â··µ»ØÑ­»·£¬ 2 Ê×Î²Ïà½ÓÑ­»·
					move_mode int   ÊÇ·ñÊÇ¸ßËÙÒÆ¶¯
					ÎŞ·µ»ØÖµ

aiObj:CreateMine(tid)			´´½¨¿óÎï
					tid	int	¿óÎïµÄÄ£°åID
					ÎŞ·µ»ØÖµ

aiObj:CreateMob(tid, mapid, x, y, z, range)
					´´½¨Ò»¸ö¹ÖÎï
					tid		int	¹ÖÎïµÄÄ£°åID
					mapid		int 	ÕÙ»½µ½Ö¸¶¨µØµã£¬ÈômapIdÎª0ÔòºöÂÔ
					x,y,z		float	×ø±ê
					range		float	ÒÔ×ÔÉíÎªÖĞĞÄ¶àÔ¶À´Ëæ»ú´´½¨
					ÎŞ·µ»ØÖµ

aiObj:DropItem(drop_table_id)
					¶ª³öÒ»¸öÎïÆ·,×¢Òâ²»Òª¶ª³öÈÎºÎĞÎÊ½µÄÈËÃñ±ÒÎïÆ·
					drop_table_id	int	µôÂä±í
					ÎŞ·µ»ØÖµ

aiObj:IsTargetPlayer(id)		¼ì²éÒ»¸öIDÊÇ·ñÍæ¼Ò
					id 		int	Íæ¼Ò»òÕßÄ³¸ö¶ÔÏóµÄID
					·µ»Ø		true Èç¹ûÊÇÍæ¼ÒID(×¢Òâ£¬Õâ²¢²»´ú±í´ËÍæ¼ÒÔÚÏß), false·Ç·¨µÄ»òÕß·ÇÍæ¼Òid(±ÈÈç NPC,³èÎï£¬¿óÎïµÈ)


aiObj:GetSelfTID()			·µ»Ø×Ô¼ºµÄÄ£°åID
					·µ»Ø		int	×Ô¼ºµÄÄ£°åID

aiObj:IsSelfInCombat()			·µ»Ø×Ô¼ºÊÇ·ñ´¦ÓÚÕ½¶·×´Ì¬
					·µ»Ø		true Èç¹û´¦ÓÚÕ½¶·×´Ì¬  false Èç¹û´¦ÓÚ·ÇÕ½¶·×´Ì¬

aiObj:ChangeFaction(factionid)		¸Ä±äÕóÓª
					factionid	int	ÕóÓªid
					ÎŞ·µ»ØÖµ

aiObj:GetSelfProfession()		»ñµÃÖ°Òµ ·µ»ØÖµ Ö°Òµ

aiObj:GetPortraitSkillLevel(skill_id)   »ñµÃÖ¸¶¨¼¼ÄÜµÄµÈ¼¶

aiObj:GetSelfState()			»ñµÃ×Ô¼º×´Ì¬
					·µ»ØÖµ
							high	¸ßÎ»×´Ì¬ÑÚÂë
							low	µÍÎ»×´Ì¬ÑÚÂë

aiObj:GetAllTargetid()			»ñµÃ³ğºŞÁĞ±íÖĞËùÒÔ¶ÔÏóid
					·µ»ØÖµ		
						       table	¶ÔÏóid±í
							
aiObj:GetInvincibleBuffInfo(tarid)	»ñÈ¡Ä¿±êÎŞµĞbuffĞÅÏ¢
					tarid			¶ÔÏóid
					·µ»ØÖµ		
						     true/false	´æÔÚ/²»´æÔÚ¸Ãbuff
							time	Ê£ÓàbuffÊ±¼ä(Ãë)

aiObj:GetSkillCD(skillid,level)		»ñÈ¡×Ô¼º¼¼ÄÜÀäÈ´Ê±¼ä
					skillid			¼¼ÄÜid
					level
					·µ»ØÖµ		  	cd	ºÁÃë


aiObj:CheckCurSkillType(tarid,typeid)	»ñÈ¡µ±Ç°ÊÍ·Å¼¼ÄÜÀàĞÍ
					tarid			¶ÔÏóid
					typeid		0	¿ØÖÆ¼¼ÄÜ
							1	±¬·¢¼¼ÄÜ
					·µ»ØÖµ
						     true/false ¸Ã¼¼ÄÜÊÇ·ñÊÇtypeidÀàĞÍ
	
aiObj:ChangeTarget(dst)	¸ü¸ÄÒÆ¶¯Ê©·¨µÄÄ¿±ê
					dst			Ä¿±ê¶ÔÏóid
					ÎŞ·µ»ØÖµ

aiObj:GetSkillDistance(skillid,target)	¸ü¸ÄÄ¿±ê
					skillid			¼¼ÄÜid
					target			Ä¿±ê¶ÔÏóid
					·µ»ØÖµ 	     distance	¾àÀë

aiObj:StartMoveWhileSkilling(mindis,maxdis,target,intellv,mvrate,mvrate_between)	
					Æô¶¯ÒÆ¶¯¹¥»÷
					mindis		×îĞ¡¾àÀë
					maxdis		×î´ó¾àÀë
					target		Ä¿±ê
					intellv		ÖÇÄÜµÈ¼¶
					mvrate		ÒÆ¶¯±ÈÂÊ
					mvrate_between	Çø¼äÒÆ¶¯±ÈÂÊ
					ÎŞ·µ»ØÖµ	

aiObj:GetSystemTime()			»ñÈ¡ÏµÍ³Ê±¼ä
					·µ»ØÖµ		tm	Ê±¼ä(¾«È·µ½Ãë) 

aiObj:GetSelfWorldID()			»ñÈ¡×Ô¼ºÊÀ½çID
					·µ»ØÖµ		worldid

aiObj:DoLog(log_content)		¼ÇÂ¼Ò»ÌõÈÕÖ¾
					log_content	string	Òª¼ÇÂ¼ÈÕÖ¾µÄÄÚÈİ£¬×¢Òâ±ØĞëÊÇÓ¢ÎÄ×ÖÄ¸
					·µ»Ø
--³ğºŞ¿ØÖÆº¯Êı£¨·ÇÊ±¼ä£©
aiObj:AggroFade()			ËùÓĞ³ğºŞÌõÄ¿µÄ³ğºŞ¾ùÏ÷¼õÒ»°ë£¬×îĞ¡ÖµÎª1£¬²»¸ü¸Ä³ğºŞË³Ğò
					ÎŞ·µ»ØÖµ

aiObj:AggroTargetFade(target)		¶ÔÏó´æÔÚ½«³ğºŞ±ä³É1£¬ÇÒÒÆ¶¯µ½×îºó£»Èô²»´æÔÚ¸Ã¶ÔÏó£¬²»Ò»¶¨ÒÆ¶¯µ½×îºó
					target		Ö¸¶¨¶ÔÏóµÄID
					ÎŞ·µ»ØÖµ

aiObj:AggroTaunted(target)		±»Ä³¶ÔÏó³°·í £¬½«´Ë¶ÔÏóÔİÊ±·ÅÓÚ³ğºŞÁĞ±íµÚÒ»µÄÎ»ÖÃÉÏ
					target		Ö¸¶¨¶ÔÏóµÄID
					ÎŞ·µ»ØÖµ

aiObj:AggroSwap(index1,index2)		½»»»³ğºŞÁĞ±íÖĞÁ½¸ö¶ÔÏóµÄ³ğºŞ
					index1		³ğºŞÁĞ±íÖĞÎ»ÖÃÒ»
					index2		³ğºŞÁĞ±íÖĞÎ»ÖÃ¶ş
					ÎŞ·µ»ØÖµ

aiObj:AggroRegroup()			³ğºŞÁĞ±íÖĞËùÓĞ¶ÔÏó³ğºŞ¾ù±ä³É1
					ÎŞ·µ»ØÖµ

aiObj:AggroCount()			µÃµ½µ±Ç°³ğºŞÁĞ±íÖĞµÄÔªËØÊıÄ¿
					·µ»Ø		int	³ğºŞÁĞ±íÌõÄ¿Êı

aiObj:AggroValue(index)			·µ»Ø³ğºŞÁĞ±íÄ³¸öË÷ÒıµÄ³ğºŞÖµºÍid		
					index	int	´Ó0¿ªÊ¼£¬×î´óÖµÎªAggroCount -1
					·µ»ØÖµ:
					target_id	Ä¿±êid		ÎªÁã±íÊ¾µ÷ÓÃÊ§°Ü
					target_aggro	Ä¿±ê³ğºŞÖµ	ÎªÁã±íÊ¾µ÷ÓÃÊ§°Ü

aiObj:AggroAdd( id, aggro)		¶ÔÄ³¸öIDµÄ¶ÔÏóÔö¼Ó³ğºŞ
					id	int	¶ÔÏóID
					aggro	int	¶ÔÏóÒªĞŞ¸ÄµÄ³ğºŞÖµ
					·µ»ØÖµ£º	ÎŞ

aiObj:ScanEnemy(radius, find_npc, find_player)	¶ÔÖ¸¶¨·¶Î§ÄÚ½øĞĞÉ¨Ãè£¬Ñ°ÕÒµĞ¶ÔÕóÓªµÄ¶ÔÏó
					radius		float	É¨ÃèµÄ·¶Î§£¬ ÊıÖµ²»ÒË¹ı´ó
					find_npc	boolean	ÊÇ·ñÑ°ÕÒnpc
					find_player	boolean	ÊÇ·ñÑ°ÕÒÍæ¼Ò£¬¶ÔÓÚÖ÷¶¯µÄNPC£¬Õâ¸ö²ÎÊı²»±ØÉèÖÃ£¬³ı·ÇÊÇÔÚÕ½¶·ÖĞÏëÔÙ´ÎË÷µĞ¡£

aiObj:SeekHelp(target_tid, radius)	¹ÖÎïºô¾È
					target_tid	int 	ºô¾ÈÄ¿±êµÄtid
					radius		float	ºô¾ÈµÄ·¶Î§

--¶¯×÷²Ù×÷º¯Êı£¨·ÇÊ±¼äº¯Êı£¬µ«²»»áÁ¢¿ÌÖ´ĞĞ£©
aiObj:Flee(target)				¿ªÊ¼Ô¶ÀëÄ¿±ê
					target		Ö¸¶¨Ä¿±êµÄID
					ÎŞ·µ»ØÖµ

aiObj:CastSkill(target, skill, skill_level)	¶ÔÄ³Ä¿±êÊÍ·Å¼¼ÄÜ£¬Ğ§¹ûÍ¬²ßÂÔ,ÓĞ¿ÉÄÜ»áÑÓ³Ù£¬Ò²ÓĞ¼¸ÂÊ·Å²»³öÀ´
					target		ÊÍ·ÅÄ¿±ê£¬¿ÉÒÔÊÇ×Ô¼º»òÎŞĞ§ID£¨Èç0£©£¬ÊÓ¼¼ÄÜ¶ø¶¨
					skill		¼¼ÄÜID
					skill_level	¼¼ÄÜ¶ÔÓ¦µÄ¼¶±ğ
					ÎŞ·µ»ØÖµ

aiObj:SelfBuff(buff_id, param)		¶Ô×Ô¼ºÊÍ·ÅBUFF£¬Ğ§¹ûÍ¬²ßÂÔ
					buff_id
					param 0Çåbuff 1¼Óbuff
					ÎŞ·µ»ØÖµ

aiObj:Attack(target)			¿ªÊ¼¹¥»÷Ä³¶ÔÏó
					target		Òª¹¥»÷µÄÄ¿±ê
					ÎŞ·µ»ØÖµ

aiObj:InstantSkill(target, skill, skill_level)	Ê¹ÓÃË²·¢¼¼ÄÜ£¬´Ë¼¼ÄÜÈçÓĞĞ§£¬ÔòÒ»¶¨»áÊÍ·Å³É¹¦
					target		ÊÍ·ÅÄ¿±ê£¬¿ÉÒÔÊÇ×Ô¼º»òÎŞĞ§ID£¨Èç0£©£¬ÊÓ¼¼ÄÜ¶ø¶¨
					skill		¼¼ÄÜID
					skill_level	¼¼ÄÜ¶ÔÓ¦µÄ¼¶±ğ
					ÎŞ·µ»ØÖµ

aiObj:KeepSilence(second)		ÊÔÍ¼¼ÓÈëÒ»¸ö¾²Ö¹µÄÈÎÎñ£¬Õâ¸öÈÎÎñ»áÔÚµ±Ç°µÄËùÓĞÈÎÎñÖ´ĞĞÍêºóÖ´ĞĞ£¬ÓÉÓÚÈÎÎñ¶ÓÁĞµÄÔ­Òò£¬Õâ¸ö²Ù×÷¿ÉÄÜ»áÊ§°Ü¡£
					second		Í£Ö¹µÄÊ±¼ä£¬µ¥Î»ÊÇÃë
					ÎŞ·µ»ØÖµ

aiObj:ClearAITask()			Çå³ıµ±Ç°µÄAIÈÎÎñºÍÈÎÎñÁĞ±íµÄÄÚÈİ
					ÎŞ·µ»ØÖµ


aiObj:ServerID()			·µ»Øµ±Ç°·şÎñÆ÷µÄÏßºÅ
					·µ»Ø		int	·şÎñÆ÷µÄÏßºÅ

aiObj:MapID()				·µ»Øµ±Ç°µØÍ¼ºÅ
					·µ»Ø		int	µ±Ç°µØÍ¼ºÅ

aiObj:RegisterNameID(name)		½«×Ô¼º×¢²áÎªÄ³Ò»¸öÃû×ÖID£¬Ò»ÕÅµØÍ¼´ËÃû×ÖIDÖ»ÄÜ±»×¢²áÒ»´Î¡£ ×¢²áÃû×ÖIDºó£¬±¾¶ÔÏó¾Í¿ÉÒÔÈÏÎªÊÇÒ»¸öÃüÃû¶ÔÏó£¬
								ÆäËûµÄNPCÂß¼­¿ÉÒÔÕë¶ÔÕâ¸öÃüÃû¶ÔÏóÀ´²éÕÒ¶ÔÓ¦µÄ¶ÔÏóID¡£´Ó¶ø×ö³öÒ»Ğ©²Ù×÷ºÍÅĞ¶Ï¡£
					name		int	Ãû×ÖID£¬Ó¦Îª´óÓÚ0µÄÕûÊı
					ÎŞ·µ»ØÖµ

aiObj:UnregisterNameID()		½«×Ô¼º×¢²áµÄÃû×ÖIDÈ¡Ïû
					ÎŞ·µ»ØÖµ

aiObj:GetNameID()			È¡µÃ×Ô¼ºµÄÃû×ÖID, Èô·µ»Øfalse£¬Ôò±íÃ÷Ã»ÓĞ×¢²áÃû×ÖID
					·µ»Ø×Ô¼ºµ±Ç°µÄÃû×ÖID  Èç¹û·µ»Øfalse£¬Ôò±íÊ¾Ã»ÓĞÃû×ÖID£¬·ñÔò·µ»ØÒ»¸öintµÄÃû×ÖID

aiObj:SendScriptEvent(target, param1, param2) ¸øÄ³¸ö¶ÔÏó·¢ËÍ½Å±¾ÊÂ¼şÏûÏ¢£¬»áÒı·¢ÆäËû¶ÔÏóµÄOnEvent
					target 		int 	¸øË­·¢ËÍÏûÏ¢
					param1		int	ÏûÏ¢µÄ²ÎÊıÒ»
					param2		int	ÏûÏ¢µÄ²ÎÊı¶ş
					·µ»Ø
					
aiObj:QueryByName(nameid)		¸ù¾İÒ»¸öÃû×Ö²éÑ¯µ½¶ÔÏóID
					nameid		int	ÏëÒª²éÑ¯µÄÃû×ÖID
					·µ»Ø
							int	Èô·µ»ØÖµ·Ç0£¬Ôò±íÊ¾´ËnameidËù¶ÔÓ¦µÄÃüÃû¶ÔÏóµÄ¶ÔÏóID

aiObj:QueryObject(id)			²éÑ¯Ò»¸ö¶ÔÏóµÄ»ù±¾Êı¾İ
					id		int	¶ÔÏóµÄID
					·µ»Ø
							Èç¹ûÊ§°Ü ·µ»Ø false
							Èç¹û³É¹¦ ·µ»Ø true, posx, posy, posz, prof, gender, level, hp, mp, tid, leagueid, maxhp, high, low, worldid, iszombie,

	
									1    2     3      4     5     6       7     8   9   10  11	   12	  13	14	15	16
							posx		¶ÔÏóµÄx×ø±ê
							posy		¶ÔÏóµÄy×ø±ê
							posz		¶ÔÏóµÄz×ø±ê
							prof		¶ÔÏóµÄÖ°Òµ£¬¶ÔÓÚNPCÎŞĞ§
							gender		¶ÔÏóµÄĞÔ±ğ£¬¶ÔÓÚNPCÎŞĞ§  1Îª´ÆĞÔ  0 ÎªĞÛĞÔ
							level		¶ÔÏóµÄµÈ¼¶
							hp		¶ÔÏóµ±Ç°µÄhp£¨²¢²»Ê®·Ö¾«È·£©
							mp		¶ÔÏóµ±Ç°µÄmp£¨²¢²»Ê®·Ö¾«È·£©
							tid		¶ÔÏóÈç¹ûÊÇNPC£¬ËüµÄtemplate IDÊÇ¶àÉÙ£¬¶ÔÓÚÍæ¼Ò¶øÑÔÎŞĞ§
							leagueid	¶ÔÏóµÄ¹«»á
							maxhp 		¶ÔÏóµÄ×î´óhp
							high		¶ÔÏóµÄÑ£ÔÎµÈ×´Ì¬(¸ßÎ»£©
							low				(µÍÎ»£©
							worldid		ÊÀ½çID
							iszombie	ËÀÍö£¨true£©
							faction		ÕóÓª

--ÒÆ¶¯ËÙ¶È
aiObj:ChgMoveSpeed(b_high_speed)	ÉèÖÃnpc¸ßËÙ/µÍËÙÒÆ¶¯£¬
					b_high_speed 	int(0/1)	1¾ÍÊÇ¸ßËÙ£¬0¾ÍÊÇµÍËÙ


--È·¶¨Ä¿±êº¯Êı £¨·ÇÊ±¼ä£©
--Ä¿±êº¯ÊıÈç¹û·µ»Ø0£¬Ôò±íÊ¾Ã»ÓĞºÏÊÊµÄÄ¿±ê
aiObj:TargetCombo(combo)		¸ù¾İcommboËùÂú×ãµÄÖ°Òµ×éºÏÖĞËæ»úÌôÑ¡Ò»¸öÄ¿±ê

aiObj:TargetMostMP()			·µ»Ø×î´óMPÕß

aiObj:TargetMostHP()			·µ»Ø×î´óHPÕß

aiObj:TargetLeastHP()			·µ»Ø×îĞ¡HPÕß

aiObj:TargetSecRand()			·µ»Ø´Ó³ğºŞÁĞ±íµÚ¶şÃû¿ªÊ¼µ½×îºóÒ»¸öµÄËæ»úÒ»¸ö¶ÔÏóID

aiObj:TargetSecond()			·µ»Ø³ğºŞÁĞ±íµÚ¶ş¸ö

aiObj:TargetFirst()			·µ»Ø³ğºŞÁĞ±íµÚÒ»¸ö

aiObj:TargetFar()			·µ»Ø³ğºŞÁĞ±íÖĞ×îÔ¶µÄÒ»¸ö£¬¾àÀë²»ÄÜ³¬¹ı40

aiObj:TargetNear()			·µ»Ø³ğºŞÁĞ±íÖĞ×î½üµÄÒ»¸ö£¬¾àÀë²»ÄÜ³¬¹ı40

-È«¾ÖÊı¾İ¿ØÖÆº¯Êı
aiObj:GetGlobalData(index)		»ñÈ¡Ä³È«¾ÖÊı¾İ
					index		È«¾ÖÊı¾İµÄË÷Òı
					·µ»ØË÷Òı¶ÔÓ¦µÄÈ«¾ÖÊı¾İ£¬Èç¹û¸ÃÈ«¾Ö±äÁ¿²»´æÔÚ£¬»á·µ»Ønil£¬×¢Òâ´ËÊ±ĞèÒªÏÈÅĞ¶ÏÊÇ·ñ´æÔÚ

aiObj:ModifyGlobalData(index,value)	ĞŞ¸ÄÄ³È«¾ÖÊı¾İ
					index		È«¾ÖÊı¾İµÄË÷Òı
					value		¸ÃÈ«¾ÖÊı¾İµÄ±ä»¯Á¿
					ÎŞ·µ»ØÖµ


aiObj:SetGlobalData(index,value)	ĞŞ¸ÄÄ³È«¾ÖÊı¾İ
					index		È«¾ÖÊı¾İµÄË÷Òı
					value		ĞÂµÄÊıÖµ
					ÎŞ·µ»ØÖµ

aiObj:GetSceneData(index)		»ñÈ¡Ä³³¡¾°Êı¾İ
					index		Êı¾İµÄË÷Òı
					·µ»ØË÷Òı¶ÔÓ¦µÄÊı¾İ£¬Í¬ÉÏ£¬Èç¹û¸Ã±äÁ¿²»´æÔÚ£¬»á·µ»Ønil¡£

aiObj:ModifySceneData(index,value)	ĞŞ¸ÄÄ³³¡¾°Êı¾İ
					index		Êı¾İµÄË÷Òı
					value		¸ÃÈ«¾ÖÊı¾İµÄ±ä»¯Á¿
					ÎŞ·µ»ØÖµ


aiObj:SetSceneData(index,value)	ĞŞ¸ÄÄ³³¡¾°Êı¾İ
					index		Êı¾İµÄË÷Òı
					value		ĞÂµÄÊıÖµ
					ÎŞ·µ»ØÖµ
--È¡·şÎñÆ÷¶Ë×Ö·û´®
aiObj:GetString(space, str_id)		»ñÈ¡È«¾Ö×Ö·û´®
					space		¿Õ¼äºÅ
					str_id		×Ö·û´®ºÅ
					·µ»ØÖµ
					ÕÒµ½×Ö·û´®	·µ»Ø¸Ã´®
					Ã»ÓĞÕÒµ½	·µ»Ønil

aiObj:GetHeight(x, z)			²éÑ¯Ö¸¶¨Î»ÖÃµÄ¸ß¶ÈÖµ Y
					x		XÖáÎ»ÖÃ
					z		ZÖáÎ»ÖÃ
					·µ»ØÖµ		(x, z)µãµÄ¸ß¶È

aiObj:RemoveAggroTar(tar)		´Ó³ğºŞÁĞ±íÉ¾³ı³ğºŞÄ¿±ê

					tar		Ä¿±êid
					ÎŞ·µ»ØÖµ		

aiObj:GetFakeProfID()			»ñÈ¡Ó°×Ó¹ÖËù¹ÒÊıÖµid
					·µ»ØÖµ		id	

aiObj:SetForbidBeSelected(state)	ÉèÖÃÊÇ·ñÄÜ±»Ñ¡ÖĞ
					state		bool

aiObj:LongJump(x, y, z)			´«ËÍµ½±¾µØÍ¼Ä³Ò»µã
					x		XÖáÎ»ÖÃ
					y		yÖáÎ»ÖÃ
					z		ZÖáÎ»ÖÃ

aiObj:ForceMove(forcemove_id)		Ç¿ÖÆÒÆ¶¯
					forcemove_id	ÒÆ¶¯id
					
--¶¨Ê±Æ÷
aiObj:CreateTimer(timerid, timer_period, timer_count, timer_in_battle, timer_arg)	´´½¨Ò»¸ö¶¨Ê±Æ÷
					timerid		int	¶¨Ê±Æ÷ID
					timer_period	int	¶¨Ê±Æ÷ÖÜÆÚ£¬µ¥Î»ÎªÃë
					timer_count	int	¶¨Ê±Æ÷´ÎÊı£¬0ÎªÎŞÏŞ
					timer_in_battle	bool	ÊÇ·ñÕ½¶·¶¨Ê±Æ÷£¬Èç¹ûÎªtrue¡£ÔòÕ½¶·½áÊøÊ±£¬Õ½¶·¶¨Ê±Æ÷»á±»×Ô¶¯Çå³ı
					timer_arg	Ëæ±ã	ÊÇÕâ¸ö¶¨Ê±Æ÷Ëù¹ØÁªµÄÊı¾İ
					·µ»ØÖµ
							true	³É¹¦
							false	Ê§°Ü
					
aiObj:RemoveTimer(timerid)		É¾³ıÒ»¸ö¶¨Ê±Æ÷
					·µ»ØÖµ 		ÎŞ

--Ê±¼äº¯Êı
aiObj:MoveTo(x,y,z)			ÒÆ¶¯µ½Ö¸¶¨×ø±ê´¦£¬Í¨¹ıÑ°Â·ÏµÍ³Íê³É£¬»áºÄ·ÑÒ»¶¨Ê±¼äµ½´ïÄ¿±ê£¬Òò´Ë²»ÒªºÍµ±Ç°Ä¿±ê¾àÀë¹ıÔ¶
					x		float	x×ø±ê
					y		float	y×ø±ê
					z		float	z×ø±ê
					ÎŞ·µ»ØÖµ

aiObj:AddMoveTask(x,y,z)		Ôö¼ÓÒ»¸öÒÆ¶¯ÈÎÎñ£¬ĞèÒªÖ÷¶¯È¥´ò¶Ï
					x		float	x×ø±ê
					y		float	y×ø±ê
					z		float	z×ø±ê
					ÎŞ·µ»ØÖµ

aiObj:Sleep(t)				µÈ´ıÒ»¶¨Ê±¼ä
					t		int	ÒªµÈ´ıµÄÃëÊı
					ÎŞ·µ»ØÖµ

aiObj:GetLevelTop(num)			È¡È«·şµÈ¼¶Ç°num¸öµÄÆ½¾ùÖµ£¬²»¿ÉÓÃÓÚ¸±±¾¹Ö£¬·ñÔòÔÚ¿ç·şÈ¡²»µ½ÆÚÍûµÄÖµ

aiObj:DeliverTask(who, taskid)		ÏòÄ¿±ê·¢ÈÎÎñ
					who		Ä¿±êid
					taskid		ÈÎÎñid

aiObj:GiveUpTask(who, taskid)		Ä¿±ê·ÅÆúÈÎÎñ(ÈÎÎñÍê³É²»ÄÜ·¢ÎïÆ·»ò½ğÇ®)
					who		Ä¿±êid
					taskid		ÈÎÎñid

aiObj:ReCall(who, x, y, z)		ÕÙ»½Ä¿±êÍæ¼Òµ½Ö¸¶¨Î»ÖÃ,Ö»¿Éµ½±¾µØÍ¼
					x	×ø±êÎ»ÖÃ
					y
					z

aiObj:IsPurgatoryWarDay()		½ñÌìÊÇ·ñÊÇÁ¶Óüµº¹«»áÕ½¿ªÆôÈÕ

aiObj:GetOnlineNumber()			»ñÈ¡ÔÚÏßÍæ¼ÒÊıÁ¿£¬²»ÊÇÊµÊ±Êı¾İ
					·µ»ØÖµ		int	Íæ¼ÒÊıÁ¿
					
aiObj:IsCampWarDay()		        ½ñÌìÊÇ·ñÊÇÕóÓªÕ½¿ªÆôÈÕ

aiObj:GetTeamInstMemberCount()		»ñÈ¡×é¶Ó¸±±¾³õÊ¼ÈËÊı
					·µ»ØÖµ		int	Íæ¼ÒÊıÁ¿£¬²»ÊÇ×é¶Ó¸±±¾·µ»Ø0
							bool	ÊÇ·ñĞèÒª²¹³ä»úÆ÷ÈË
							int	¸±±¾µÈ¼¶
aiObj:GetHouseInfo(house_id)		»ñÈ¡¼ÒÔ°ĞÅÏ¢				
					·µ»ØÖµ		int	ÊÇ·ñÒÑÂô³ö(1Âô³ö£¬0¹«Ê¾ÆÚÖĞ)
							int	¸Ã½¨ÖşµÄµØ±êÀàĞÍ(2ºÀ»ª, 3¹ó×å)
							bool 	²éÕÒ³É¹¦true Ê§°Üfalse

************************************************************************************************************************8

	¶ÔÒ»¸ö¶ÔÏó¶øÑÔ£¬ËÀÍö²»»áÈÃ½Å±¾»·¾³ÊÍ·Å£¬¸´»îºóÈÔÈ»ÊÇÍ¬Ò»¸ö»·¾³£¬×´Ì¬Ò²»á±£Áô£¬ÕâÊÇĞèÒªÔÚOnReborn
º¯ÊıÖĞÇå³ıÒ»Ğ©×´Ì¬¡£ ¿ØÖÆÆ÷¿ª¹Ø¿ØÖÆµÄ¶ÔÏó£¬»áÖØĞÂÉú³É½Å±¾»·¾³¡£

AI½Å±¾¶ÔÏóµÄaipolicy²¿·Ö×Ô¶¯Ê§Ğ§¡£

	ÆäÖĞMainº¯ÊıºÍBattleº¯ÊıÊÇ³ÖĞøÖ´ĞĞµÄ,£¬ËùÒÔ²»ÄÜ²»Í£µÄÖ´ĞĞÃüÁî£¬±ØĞëÊ¹ÓÃMoveTo»òÕßSleepµÈĞèÒªÕ¼ÓÃÊ±¼äµÄº¯ÊıÀ´½øĞĞµÈ´ı²Ù×÷¡£
¶øÔÚÆäËûº¯Êı(ÈçOnDeathµÈ)Àïµ÷ÓÃĞèÒªÊ±¼äµÄ²Ù×÷»áÃ»ÓĞÖ´ĞĞĞ§¹û£¬ºÜÖØÒª£¡

ÔÚOnScriptTimerº¯ÊıÖĞ£¬Èô×öÉ¾³ı×ÔÉí¶¨Ê±Æ÷Ê±£¬Ò»¶¨Òª×¢ÒâË³Ğò£¬ÏÈCreateTimerÌí¼ÓÆäËû¶¨Ê±Æ÷ÔÙRemoveTimerÉ¾³ı×ÔÉí¶¨Ê±Æ÷.

Ò»¸öAI½Å±¾±ØĞëÊµÏÖÈçÏÂµÄº¯Êı
function Main(aiObj)						Ö÷º¯Êı£¬ÔÚ·ÇÕ½¶·×´Ì¬»á±»³ÖĞøÖ´ĞĞ
function Battle(aiObj)						Õ½¶·º¯Êı£¬Ã¿´ÎÕ½¶·¿ªÊ¼¶¼»á´ÓÍ·¿ªÊ¼³ÖĞøÖ´ĞĞ£¬Õ½¶·½áÊøºó´ËÖ´ĞĞ»á±»È¡Ïû
function OnDeath(aiObj,idAttacker)				µ±AI¶ÔÏóËÀÍöÊ±»á±»µ÷ÓÃ
function OnPathEnd(aiObj,pathid)				µ±×ßÍêÒ»ÌõÂ·ÏßÊ±µ÷ÓÃ
function OnEndCombat(aiObj)					Õ½¶·½áÊøÊ±µ÷ÓÃ
function OnStartCombat(aiObj)					µ±Õ½¶·¿ªÊ¼Ê±µ÷ÓÃ£¬´Ëµ÷ÓÃÔçÓÚBattle¿ªÊ¼Ö´ĞĞ
function OnReborn(aiObj)					µ±AI¶ÔÏóËÀÍöºóÓÖÖØĞÂË¢³öÊ±½øĞĞµ÷ÓÃ£¬ ´ËÊ±Ó¦×ö±ØÒªµÄÇåÀí²Ù×÷
function OnKillTarget(aiObj,idWho)				µ±É±ËÀÒ»¸ö¶ÔÏóÊ±µ÷ÓÃ
function OnMoveToEnd(aiObj)					µ±moveto½áÊøºóµ÷ÓÃ
function OnTriggerQte(aiObj, target)				µ±´¥·¢QTEÊ±µ÷ÓÃ
function OnGreeting(aiObj,who,faction)				µ±·şÎñNPCßÂÍæ¼Ò¶Ô»°Ê±µ÷ÓÃ
function OnSkillAttacked(aiObj, who, master, skill_id)		µ±ÆäËü¶ÔÏóÓÃÄ³¼¼ÄÜid¹¥»÷aiÊ±µ÷ÓÃ
								who-¹¥»÷Õß£¬
								master£­Èô±»³èÎï¹¥»÷£¬ÆäÖ÷ÈËid
function OnScriptEvent(aiObj, who, param1, pararm2) 		µ±ÆäËûNPC¸ø´Ë¶ÔÏó·¢ËÍ²ßÂÔÊ±µ÷ÓÃ
								Íæ¼Ò½øÈëbufÇøÓòºó£¬ÊÇ»á¸ø¹ÖÎï·¢ËÍEventµÄ£¬
								¿ÉÒÔÔÚ½Å±¾ÖĞ¶¨ÒåÊÕµ½EventºóµÄĞĞÎª¡£
								whoÊÇÍæ¼Òid, param1Îª1Ê±±íÊ¾½øÈë£¬Îª2Ê±±íÊ¾Àë¿ª,
								param2Îªµ±Ç°ÇøÓòµÄÈËÊı¡£
function OnScriptTimer(aiObj, timerid, remain_count, arg)	µ±¼ÆÊ±Æ÷µ½Ê±ºóÈçºÎ²Ù×÷£
								remain_count: =0±íÊ¾ÎŞÏŞ´Î; >0 remain_count-1±íÊ¾Ê£Óà´ÎÊı
								arg ±íÊ¾¸½¼Ó¶îÍâ²ÎÊı

¸±±¾×¨ÓÃÊÂ¼şº¯Êı£¬ 2009.9.27ĞÂÔö
function InstOnPlayerAccess(aiObj, who, action)	µ±Íæ¼Ò½øÈë»òÍË³ö¸±±¾Ê±µ÷ÓÃ
								whoÊÇÍæ¼Òid, actionÎªÍæ¼ÒĞĞÎª,1±íÊ¾½øÈë,2±íÊ¾Àë¿ª,
								¸Ãº¯ÊıÖ»×÷ÓÃÓÚÍæ¼Ò,¶Ô³èÎï²»Æğ×÷ÓÃ
function InstOnDeath(aiObj, killer, master, victim)		µ±¸±±¾ÄÚÍæ¼Ò»ò¹ÖÎïËÀÍöÊ±µ÷ÓÃ
								killerÊÇÉ±ÈËÕßid,
								masterÊÇµ±É±ÈËÕßÎª³èÎïÊ±,ÆäÖ÷ÈËµÄid,
								victimÎª±»É±ÕßµÄid
function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level) µ±¸±±¾ÄÚ¹ÖÎïÊ¹ÓÃ¼¼ÄÜÊ±µ÷ÓÃ,½öÏŞÊ×Áì¼¶¹ÖÎï
								casterÎªÊÍ·ÅÕßid,
								targetÎªÆäÄ¿±êid,
								skill_idÎªÊ¹ÓÃµÄ¼¼ÄÜid,
								skill_levelÎªÊ¹ÓÃ¼¼ÄÜµÄµÈ¼¶

Ó°×Ó¹ÖÌí¼Ó£º
OnSkillStart(aiObj,skillid)					¼¼ÄÜ¿ªÊ¼ÊÍ·Åµ÷ÓÃ
OnSkillEnd(aiObj,skillid)					¼¼ÄÜÊÍ·Å½áÊøºóµ÷ÓÃ	

OnForceMoveEnd(aiObj, forcemove_id)				Ç¿ÖÆÒÆ¶¯½áÊø


--]]						


