package uproto

import "samnet/internal/gnet"

// Ctrl / GS / Mail / Social protocol IDs extracted from DWARF debug info of `ctrl`.
const (
	TypeEnterWorldEx          uint32 = 19
	TypePlayerOffline          uint32 = 21
	TypePlayerOfflineRe        uint32 = 22
	TypeFunctionSwitchNotify   uint32 = 34
	TypePlayerOnlineNumNotify  uint32 = 39
	TypeWorldRegister          uint32 = 83
	TypeSetGameConfig          uint32 = 86
	TypeSetGameConfigRe        uint32 = 87
	TypeGetGameConfig          uint32 = 88
	TypeGetGameConfigRe        uint32 = 89
	TypeGetPlayerBaseInfo      uint32 = 129
	TypeGetPlayerBaseInfoRe    uint32 = 130
	TypePlayerChangeLine       uint32 = 140
	TypePlayerChangeWorld      uint32 = 142
	TypePlayerChangeWorldRe    uint32 = 143
	TypeSyncRoleData           uint32 = 145
	TypeRenameRole             uint32 = 147
	TypeSyncRenameRoleInfo     uint32 = 150
	TypeSyncArenaData          uint32 = 151
	TypeVDataEndSync           uint32 = 82
	TypeCommonDataSync         uint32 = 221
	TypeCommonDataChange       uint32 = 222 // RPC
	TypeCheckNewMail           uint32 = 400
	TypeAnnounceNewMail        uint32 = 401
	TypeGetMailList            uint32 = 402
	TypeGetMailListRe          uint32 = 403
	TypeGetMail                uint32 = 404
	TypeGetMailRe              uint32 = 405
	TypeGetMailAttach          uint32 = 406
	TypeGetMailAttachRe        uint32 = 407
	TypeDeleteMail             uint32 = 408
	TypeDeleteMailRe           uint32 = 409
	TypePreserveMail           uint32 = 410
	TypePreserveMailRe         uint32 = 411
	TypePlayerSendMail         uint32 = 412
	TypePlayerSendMailRe       uint32 = 413
	TypeSystemSendMail         uint32 = 416
	TypeGetExpFromMail         uint32 = 423
	TypeGetAllMailAttach       uint32 = 424
	TypeGetAllMailAttachRe     uint32 = 425
	TypeGGetAllMailAttach      uint32 = 426
	TypeBlockPlayerMail        uint32 = 429
	TypeBlockPlayerMailRe      uint32 = 430
	TypeGetMailAndFriend       uint32 = 433
	TypeGetMailAndFriendRe     uint32 = 434
	TypeGetMessage             uint32 = 435
	TypeGetMessageRe           uint32 = 436
	TypeGetNewMessage          uint32 = 437
	TypeGetNewMessageRe        uint32 = 438
	TypeNotifyNewMessage       uint32 = 439
	TypeQueryNewNotify         uint32 = 440
	TypeQueryNewNotifyRe       uint32 = 441
	TypeAnnounceBillClusterid  uint32 = 504
	TypeInstanceServerRegister uint32 = 651
	TypeInstanceCreate         uint32 = 652 // RPC
	TypeInstanceCreateRe       uint32 = 653
	TypeInstanceEnter          uint32 = 654
	TypeInstanceEnterRe        uint32 = 655
	TypeInstanceCreateRequest  uint32 = 656
	TypeInstanceLeave          uint32 = 657
	TypeInstanceDestroy        uint32 = 658
	TypeGInstanceTeamInfo      uint32 = 659
	TypeTeamInstanceNotify     uint32 = 660
	TypeTeamInstanceEnter      uint32 = 661
	TypeTeamInstanceLeave      uint32 = 662
	TypeInstanceStatusSync     uint32 = 663
	TypeTeamChat               uint32 = 120
	TypeTeamApply              uint32 = 601
	TypeTeamApplyRe            uint32 = 602
	TypeTeamInvite             uint32 = 603
	TypeTeamInviteRe           uint32 = 604
	TypeTeamLineNotify         uint32 = 608
	TypeTeamJoinMember         uint32 = 610
	TypeTeamLeave              uint32 = 611
	TypeTeamLeaveRe            uint32 = 612
	TypeTeamInstanceReset      uint32 = 613
	TypeTeamInstanceResetRe    uint32 = 614
	TypeTeamStatus             uint32 = 615
	TypeTeamInstanceInfo       uint32 = 616
	TypeGTeamInstanceReset     uint32 = 617
	TypeGTeamInstanceResetRe   uint32 = 618
	TypeTeamAbdicate           uint32 = 619
	TypeTeamAbdicateRe         uint32 = 620
	TypeGTeamMemberInfo        uint32 = 621
	TypeTeamMemberInfoNotify   uint32 = 622
	TypeTeamMemberNotify       uint32 = 623
	TypeTeamPickup             uint32 = 624
	TypeGTeamPickup            uint32 = 625
	TypeTeamMessageNotify      uint32 = 626
	TypeGTeamNotifyAddVital    uint32 = 627
	TypeGTeamNotifyResetInstanceTimes uint32 = 628
	TypeTeamNotifyAddVital     uint32 = 629
	TypeTeamNotifyResetInstanceTimes uint32 = 630
	TypePlatformRegister             uint32 = 701
	TypePlatformRegisterRe           uint32 = 702
	TypeGPlatformRegisterJudge       uint32 = 703
	TypeGPlatformRegisterJudgeRe     uint32 = 704
	TypePlatformCancel               uint32 = 705
	TypePlatformCancelRe             uint32 = 706
	TypePlatformRegisterInfo         uint32 = 707
	TypePlatformRegisterInfoRe       uint32 = 708
	TypePlatformTeamInvite           uint32 = 709
	TypePlatformTeamInviteRe         uint32 = 710
	TypePlatformTeamInviteStatus     uint32 = 711
	TypePlatformTeamInviteReject     uint32 = 712
	TypePlatformCancelByGS           uint32 = 713
	TypePlatformMoveToCross          uint32 = 714
	TypePlatformMoveToCrossRe        uint32 = 715
	TypePlatformDeQueueNotify        uint32 = 716
	TypePlatformPlayerLogout         uint32 = 717
	TypePlatformPlayerLeave          uint32 = 718
	TypePlatformTeamDisband          uint32 = 719
	TypePlatformTeamChangeLeader     uint32 = 720
	TypePlatformTeamCancelRe         uint32 = 721
	TypeGPlatformRandRegisterJudge   uint32 = 722
	TypeGPlatformRandRegisterJudgeRe uint32 = 723
	TypeLoadExchange                 uint32 = 751
	TypePlayerChangeCS               uint32 = 752
	TypePlayerChangeCSRe             uint32 = 753
	TypeChangeCS                     uint32 = 754
	TypeSendDataAndIdentity          uint32 = 762
	TypeSendDataAndIdentityRe        uint32 = 763
	TypeRemoteLoginQuery             uint32 = 768
	TypeRemoteLoginQueryRe           uint32 = 769
	TypeRemoteLogout                 uint32 = 770
	TypeKickoutRemoteAccount         uint32 = 771
	TypeKickoutRemoteAccountRe       uint32 = 772
	TypeSendDataNoIdentity           uint32 = 773
	TypeSendDataNoIdentityRe         uint32 = 774
	TypeUnFreezeRole                 uint32 = 775
	TypeJoinCampToCentral            uint32 = 1125
	TypeJoinCampToCentralRe          uint32 = 1126
	TypeSyncClearDBToSrc             uint32 = 1128
	TypePlayerEnterCamp              uint32 = 1129
	TypePlayerEnterCampRe            uint32 = 1130
	TypeSyncCentralCampInfo          uint32 = 1131
	TypeInitCentralCampInfo          uint32 = 1132
	TypeInitCentralCampInfoRe        uint32 = 1133
	TypeAddFriend              uint32 = 801
	TypeAddFriendRe            uint32 = 802
	TypeAddFriendResponse      uint32 = 803
	TypeGetTempFriends         uint32 = 804
	TypeDelFriend              uint32 = 805
	TypeDelFriendRe            uint32 = 806
	TypeGetFriends             uint32 = 807
	TypeGetFriendsRe           uint32 = 808
	TypeGetTempFriendsRe       uint32 = 809
	TypeFriendStatus           uint32 = 813
	TypeAddToBlackList         uint32 = 814
	TypeAddToBlackListRe       uint32 = 815
	TypeDelFromBlackList       uint32 = 817
	TypeDelFromBlackListRe     uint32 = 818
	TypeAddEnemy               uint32 = 819
	TypeDelEnemy               uint32 = 820
	TypeDelEnemyRe             uint32 = 821
	TypeAddTempFriend          uint32 = 822
	TypeDelTempFriend          uint32 = 823
	TypeDelTempFriendRe        uint32 = 824
	TypeGetExtraInfo           uint32 = 825
	TypeGetExtraInfoRe         uint32 = 826
	TypeGetBlackList           uint32 = 828
	TypeGetBlackListRe         uint32 = 829
	TypeGetEnemyList           uint32 = 830
	TypeGetEnemyListRe         uint32 = 831
	TypeSyncSocialInfo         uint32 = 832
	TypeAuctionOpen            uint32 = 1000
	TypeAuctionOpenRe          uint32 = 1001
	TypeAuctionGetItem         uint32 = 1002
	TypeAuctionGetItemRe       uint32 = 1003
	TypeAuctionGet             uint32 = 1004
	TypeAuctionGetRe           uint32 = 1005
	TypeAuctionBid             uint32 = 1006
	TypeAuctionBidRe           uint32 = 1007
	TypeAuctionClose           uint32 = 1018
	TypeAuctionCloseRe         uint32 = 1019
	TypeAuctionList            uint32 = 1021
	TypeAuctionOpenSelfShop    uint32 = 1025
	TypeAuctionOpenSelfShopRe  uint32 = 1026
	TypeGAuctionOpen           uint32 = 1027
	TypeGAuctionBid            uint32 = 1028
	TypeAuctionReOpen          uint32 = 1031
	TypeGAuctionReOpen         uint32 = 1032
	TypeGetAuctionMailAttach   uint32 = 1034
	TypeGetAuctionMailAttachRe uint32 = 1035
	TypeGGetAuctionMailAttach  uint32 = 1036
	TypeAuctionReOpenRe        uint32 = 1038
	TypeAuctionNotify          uint32 = 1039
	TypeUnlockAuctionBar       uint32 = 1044
	TypeGUnlockAuctionBar      uint32 = 1045
	TypeUnlockAuctionBarRe     uint32 = 1046
	TypeGetIntimeTop           uint32 = 852
	TypeGetIntimeTopRe         uint32 = 853
	TypePVPLadderCommand       uint32 = 857
	TypeGetPvpTopSpecRe        uint32 = 859
	TypePvpLadderEventNotify   uint32 = 861
	TypeGetPvpladderRecordRe   uint32 = 862
	TypeSyncCurFightValue      uint32 = 863
	TypeAddPvpladderChallengeCount uint32 = 864
	TypeGetPvpladderRecord     uint32 = 865
	TypeGetSnapshotForTitle    uint32 = 867 // RPC
	TypeTopTableRefreshNotify  uint32 = 868
	TypeLeagueChat             uint32 = 110
	TypeCreateLeagueRe         uint32 = 901
	TypeDismissLeague          uint32 = 908
	TypeDismissLeagueRe        uint32 = 909
	TypeLeagueInvite           uint32 = 910
	TypeLeagueInviteRe         uint32 = 911
	TypeApplyJoinLeague        uint32 = 912
	TypeApplyJoinLeagueRe      uint32 = 913
	TypeLeagueAuditApply       uint32 = 914
	TypeLeagueAuditApplyRe     uint32 = 915
	TypeWithdrawLeague         uint32 = 916
	TypeWithdrawLeagueRe       uint32 = 917
	TypeLeagueResign           uint32 = 918
	TypeLeagueResignRe         uint32 = 919
	TypeLeagueDemise           uint32 = 920
	TypeLeagueDemiseRe         uint32 = 921
	TypeLeagueCommission       uint32 = 922
	TypeLeagueCommissionRe     uint32 = 923
	TypeLeagueModifyRights     uint32 = 924
	TypeLeagueModifyRightsRe   uint32 = 925
	TypeLeagueModifyCasteName  uint32 = 926
	TypeLeagueModifyCasteNameRe uint32 = 927
	TypeLeagueExpel            uint32 = 928
	TypeLeagueExpelRe          uint32 = 929
	TypeLeagueBroadcast        uint32 = 932
	TypeUndoDismissLeague      uint32 = 933
	TypeUndoDismissLeagueRe    uint32 = 934
	TypeLeagueUpgrade          uint32 = 935
	TypeLeagueUpgradeRe        uint32 = 936
	TypeGetLeagueBasicInfoList uint32 = 937
	TypeGetLeagueBasicInfoListRe uint32 = 938
	TypeGetLeagueApplyList     uint32 = 939
	TypeGetLeagueApplyListRe   uint32 = 940
	TypeGPlayerCreateLeague    uint32 = 941
	TypeAgreeJoinLeague        uint32 = 943
	TypeAgreeJoinLeagueRe      uint32 = 944
	TypeLeagueSync             uint32 = 945
	TypeGetLeagueMemberInfo    uint32 = 946
	TypeGetLeagueMemberInfoRe  uint32 = 947
	TypeLeagueGet              uint32 = 948
	TypeLeagueGetRe            uint32 = 949
	TypeGLeagueSync            uint32 = 950
	TypeNewApplyJoinLeague     uint32 = 951
	TypeJoinLeagueResult       uint32 = 952
	TypeNotifyLeagueInvite     uint32 = 954
	TypeLeagueAddMember        uint32 = 955
	TypeLeagueSyncMember       uint32 = 956
	TypeGetLeagueBriefInfo     uint32 = 957
	TypeGetLeagueBriefInfoRe   uint32 = 958
	TypeNotifyLeagueKickout    uint32 = 959
	TypeModifyLeagueAnnounce   uint32 = 960
	TypeModifyLeagueAnnounceRe uint32 = 961
	TypeGLeagueModifyReputation uint32 = 964
	TypeLeagueSyncReputation   uint32 = 965
	TypeLeagueReputationNotify uint32 = 966
	TypeLeagueRename           uint32 = 970
	TypeLeagueRenameRe         uint32 = 971
	TypeGPlayerLeagueRename    uint32 = 972
	TypeSetAutoJoinLeagueCfg   uint32 = 974
	TypeSetAutoJoinLeagueCfgRe uint32 = 975
	TypeLeagueRefuseAllApply   uint32 = 976
	TypeLeagueRefuseAllApplyRe uint32 = 977
	TypeSyncRenameLeagueInfo   uint32 = 994
	TypeLeagueImpeachApply     uint32 = 1151
	TypeLeagueImpeachApplyRe   uint32 = 1152
	TypeGetLeagueActivity      uint32 = 980
	TypeGetLeagueActivityRe    uint32 = 981
	TypeGetAllMapOwnerLeague   uint32 = 982
	TypeGetAllMapOwnerLeagueRe uint32 = 983
	TypeGetLeagueActivityCfg   uint32 = 984
	TypeGetLeagueActivityCfgRe uint32 = 985
	TypeGetArenaInfo           uint32 = 664
	TypeGetArenaInfoRe         uint32 = 665
	TypeCommonCommand          uint32 = 998
	TypeSyncCreateLeagueInfo   uint32 = 1071
	TypeGetCampInfoRe          uint32 = 1101
	TypeJoinCamp               uint32 = 1103
	TypeJoinCampRe             uint32 = 1104
	TypeCampSync               uint32 = 1106
	TypeGetAllCampInfo         uint32 = 1107
	TypeGetAllCampInfoRe       uint32 = 1108
	TypeGAddCampRes            uint32 = 1109
	TypeGGetCampInfo           uint32 = 1110
	TypeGSyncCampInfo          uint32 = 1113
	TypeGetCampRoleRank        uint32 = 1115
	TypeGetCampRoleRankRe      uint32 = 1116
	TypeNotifyCampStatus       uint32 = 1119
	TypeClearCampRewardState   uint32 = 1121
	TypeGGetAllCampScore       uint32 = 1122
	TypeAllCampScoreSync       uint32 = 1123
	TypeGetRandomRoleName      uint32 = 1568
	TypeGetRandomRoleNameRe    uint32 = 1569
	TypeAnnounceHestiaClusterid uint32 = 1701
	TypeSyncAddCashInfo        uint32 = 1703
	TypeGetAccountInviteInfo   uint32 = 1706
	TypeGetAccountInviteInfoRe uint32 = 1707
	TypeGetSpreadInfo          uint32 = 2006
	TypeGetSpreadInfoRe            uint32 = 2007
	TypeSetOfflineTime             uint32 = 2222
	TypeGetEngagedRequest          uint32 = 871
	TypeGetEngagedResponse         uint32 = 873
	TypeGetEngage                  uint32 = 874 // RPC Ctrl -> GS
	TypeMarryInfoNotify            uint32 = 876
	TypeRemoveEngagement           uint32 = 877
	TypeRemoveEngagementRe         uint32 = 878
	TypeSelectWedding              uint32 = 880
	TypeSyncCoupleInfoToClient     uint32 = 882
	TypeGetMarriedRequest          uint32 = 883
	TypeGetMarried                 uint32 = 885 // RPC Ctrl -> GS
	TypeFormMarriageRelation       uint32 = 886 // Ctrl -> GS
	TypeGetMarriedResponse         uint32 = 887
	TypeDivorce                    uint32 = 888
	TypeDivorceRe                  uint32 = 889
	TypeWeddingInvitation          uint32 = 890
	TypeGetWeddingIndex            uint32 = 892
	TypeGetWeddingIndexRe          uint32 = 893
	TypeSendCoupleModify           uint32 = 894
	TypeGetCoupleLineInfo          uint32 = 895 // RPC GS -> Ctrl
	TypeGetCouplePosInfo           uint32 = 896 // RPC Ctrl -> GS
	TypeSyncSelectWedding          uint32 = 897
	TypeSyncWeddingInvitation      uint32 = 898
	TypePlayerSendRedPacket        uint32 = 3001
	TypePlayerSendRedPacketRe      uint32 = 3002
	TypePlayerReceiveRedPacket     uint32 = 3004
	TypePlayerReceiveRedPacketRe   uint32 = 3005
	TypeQueryRedPacketBrief        uint32 = 3007
	TypeQueryRedPacketBriefRe      uint32 = 3008
	TypeQueryRedPacketDetail       uint32 = 3009
	TypeQueryRedPacketDetailRe     uint32 = 3010
	TypeRefreshRedPacket           uint32 = 3011
	TypeChaosMazeRegister          uint32 = 4001
	TypeChaosMazeLeave             uint32 = 4002
	TypeSyncChaosMazeStatus        uint32 = 4003
	TypeChaosMazeEnterRe           uint32 = 4004
)

func init() {
	ctrlProtos := []ProtoInfo{
		{ID: TypeEnterWorldEx, Name: "EnterWorldEx", Kind: "protocol"},
		{ID: TypePlayerOffline, Name: "PlayerOffline", Kind: "protocol"},
		{ID: TypePlayerOfflineRe, Name: "PlayerOffline_Re", Kind: "protocol"},
		{ID: TypeFunctionSwitchNotify, Name: "FunctionSwitchNotify", Kind: "protocol"},
		{ID: TypePlayerOnlineNumNotify, Name: "PlayerOnlineNumNotify", Kind: "protocol"},
		{ID: TypeWorldRegister, Name: "WorldRegister", Kind: "protocol"},
		{ID: TypeSetGameConfig, Name: "SetGameConfig", Kind: "protocol"},
		{ID: TypeSetGameConfigRe, Name: "SetGameConfig_Re", Kind: "protocol"},
		{ID: TypeGetGameConfig, Name: "GetGameConfig", Kind: "protocol"},
		{ID: TypeGetGameConfigRe, Name: "GetGameConfig_Re", Kind: "protocol"},
		{ID: TypeGetPlayerBaseInfo, Name: "GetPlayerBaseInfo", Kind: "protocol"},
		{ID: TypeGetPlayerBaseInfoRe, Name: "GetPlayerBaseInfo_Re", Kind: "protocol"},
		{ID: TypePlayerChangeLine, Name: "PlayerChangeLine", Kind: "protocol"},
		{ID: TypePlayerChangeWorld, Name: "PlayerChangeWorld", Kind: "protocol"},
		{ID: TypePlayerChangeWorldRe, Name: "PlayerChangeWorld_Re", Kind: "protocol"},
		{ID: TypeSyncRoleData, Name: "SyncRoleData", Kind: "protocol"},
		{ID: TypeRenameRole, Name: "RenameRole", Kind: "protocol"},
		{ID: TypeSyncRenameRoleInfo, Name: "SyncRenameRoleInfo", Kind: "protocol"},
		{ID: TypeSyncArenaData, Name: "SyncArenaData", Kind: "protocol"},
		{ID: TypeVDataEndSync, Name: "VDataEndSync", Kind: "protocol"},
		{ID: TypeCommonDataSync, Name: "CommonDataSync", Kind: "protocol"},
		{ID: TypeCommonDataChange, Name: "CommonDataChange", Kind: "rpc", ArgType: "CommonDataChangeReq", ResType: "CommonDataChangeRes"},
		{ID: TypeCheckNewMail, Name: "CheckNewMail", Kind: "protocol"},
		{ID: TypeAnnounceNewMail, Name: "AnnounceNewMail", Kind: "protocol"},
		{ID: TypeGetMailList, Name: "GetMailList", Kind: "protocol"},
		{ID: TypeGetMailListRe, Name: "GetMailList_Re", Kind: "protocol"},
		{ID: TypeGetMail, Name: "GetMail", Kind: "protocol"},
		{ID: TypeGetMailRe, Name: "GetMail_Re", Kind: "protocol"},
		{ID: TypeGetMailAttach, Name: "GetMailAttach", Kind: "protocol"},
		{ID: TypeGetMailAttachRe, Name: "GetMailAttach_Re", Kind: "protocol"},
		{ID: TypeDeleteMail, Name: "DeleteMail", Kind: "protocol"},
		{ID: TypeDeleteMailRe, Name: "DeleteMail_Re", Kind: "protocol"},
		{ID: TypePreserveMail, Name: "PreserveMail", Kind: "protocol"},
		{ID: TypePreserveMailRe, Name: "PreserveMail_Re", Kind: "protocol"},
		{ID: TypePlayerSendMail, Name: "PlayerSendMail", Kind: "protocol"},
		{ID: TypePlayerSendMailRe, Name: "PlayerSendMail_Re", Kind: "protocol"},
		{ID: TypeSystemSendMail, Name: "SystemSendMail", Kind: "protocol"},
		{ID: TypeGetExpFromMail, Name: "GetExpFromMail", Kind: "protocol"},
		{ID: TypeGetAllMailAttach, Name: "GetAllMailAttach", Kind: "protocol"},
		{ID: TypeGetAllMailAttachRe, Name: "GetAllMailAttach_Re", Kind: "protocol"},
		{ID: TypeGGetAllMailAttach, Name: "GGetAllMailAttach", Kind: "protocol"},
		{ID: TypeBlockPlayerMail, Name: "BlockPlayerMail", Kind: "protocol"},
		{ID: TypeBlockPlayerMailRe, Name: "BlockPlayerMail_Re", Kind: "protocol"},
		{ID: TypeGetMailAndFriend, Name: "GetMailAndFriend", Kind: "protocol"},
		{ID: TypeGetMailAndFriendRe, Name: "GetMailAndFriend_Re", Kind: "protocol"},
		{ID: TypeGetMessage, Name: "GetMessage", Kind: "protocol"},
		{ID: TypeGetMessageRe, Name: "GetMessage_Re", Kind: "protocol"},
		{ID: TypeGetNewMessage, Name: "GetNewMessage", Kind: "protocol"},
		{ID: TypeGetNewMessageRe, Name: "GetNewMessage_Re", Kind: "protocol"},
		{ID: TypeNotifyNewMessage, Name: "NotifyNewMessage", Kind: "protocol"},
		{ID: TypeQueryNewNotify, Name: "QueryNewNotify", Kind: "protocol"},
		{ID: TypeQueryNewNotifyRe, Name: "QueryNewNotify_Re", Kind: "protocol"},
		{ID: TypeAnnounceBillClusterid, Name: "AnnounceBillClusterid", Kind: "protocol"},
		{ID: TypeInstanceServerRegister, Name: "InstanceServerRegister", Kind: "protocol"},
		{ID: TypeInstanceCreate, Name: "InstanceCreate", Kind: "rpc", ArgType: "InstanceCreateReq", ResType: "InstanceCreateRes"},
		{ID: TypeInstanceCreateRe, Name: "InstanceCreate_Re", Kind: "protocol"},
		{ID: TypeInstanceEnter, Name: "InstanceEnter", Kind: "protocol"},
		{ID: TypeInstanceEnterRe, Name: "InstanceEnter_Re", Kind: "protocol"},
		{ID: TypeInstanceCreateRequest, Name: "InstanceCreateRequest", Kind: "protocol"},
		{ID: TypeInstanceLeave, Name: "InstanceLeave", Kind: "protocol"},
		{ID: TypeInstanceDestroy, Name: "InstanceDestroy", Kind: "protocol"},
		{ID: TypeGInstanceTeamInfo, Name: "GInstanceTeamInfo", Kind: "protocol"},
		{ID: TypeTeamInstanceNotify, Name: "TeamInstanceNotify", Kind: "protocol"},
		{ID: TypeTeamInstanceEnter, Name: "TeamInstanceEnter", Kind: "protocol"},
		{ID: TypeTeamInstanceLeave, Name: "TeamInstanceLeave", Kind: "protocol"},
		{ID: TypeInstanceStatusSync, Name: "InstanceStatusSync", Kind: "protocol"},
		{ID: TypeTeamChat, Name: "TeamChat", Kind: "protocol"},
		{ID: TypeTeamApply, Name: "TeamApply", Kind: "protocol"},
		{ID: TypeTeamApplyRe, Name: "TeamApply_Re", Kind: "protocol"},
		{ID: TypeTeamInvite, Name: "TeamInvite", Kind: "protocol"},
		{ID: TypeTeamInviteRe, Name: "TeamInvite_Re", Kind: "protocol"},
		{ID: TypeTeamLineNotify, Name: "TeamLineNotify", Kind: "protocol"},
		{ID: TypeTeamJoinMember, Name: "TeamJoinMember", Kind: "protocol"},
		{ID: TypeTeamLeave, Name: "TeamLeave", Kind: "protocol"},
		{ID: TypeTeamLeaveRe, Name: "TeamLeave_Re", Kind: "protocol"},
		{ID: TypeTeamInstanceReset, Name: "TeamInstanceReset", Kind: "protocol"},
		{ID: TypeTeamInstanceResetRe, Name: "TeamInstanceReset_Re", Kind: "protocol"},
		{ID: TypeTeamStatus, Name: "TeamStatus", Kind: "protocol"},
		{ID: TypeTeamInstanceInfo, Name: "TeamInstanceInfo", Kind: "protocol"},
		{ID: TypeGTeamInstanceReset, Name: "GTeamInstanceReset", Kind: "protocol"},
		{ID: TypeGTeamInstanceResetRe, Name: "GTeamInstanceReset_Re", Kind: "protocol"},
		{ID: TypeTeamAbdicate, Name: "TeamAbdicate", Kind: "protocol"},
		{ID: TypeTeamAbdicateRe, Name: "TeamAbdicate_Re", Kind: "protocol"},
		{ID: TypeGTeamMemberInfo, Name: "GTeamMemberInfo", Kind: "protocol"},
		{ID: TypeTeamMemberInfoNotify, Name: "TeamMemberInfoNotify", Kind: "protocol"},
		{ID: TypeTeamMemberNotify, Name: "TeamMemberNotify", Kind: "protocol"},
		{ID: TypeTeamPickup, Name: "TeamPickup", Kind: "protocol"},
		{ID: TypeGTeamPickup, Name: "GTeamPickup", Kind: "protocol"},
		{ID: TypeTeamMessageNotify, Name: "TeamMessageNotify", Kind: "protocol"},
		{ID: TypeGTeamNotifyAddVital, Name: "GTeamNotifyAddVital", Kind: "protocol"},
		{ID: TypeGTeamNotifyResetInstanceTimes, Name: "GTeamNotifyResetInstanceTimes", Kind: "protocol"},
		{ID: TypeTeamNotifyAddVital, Name: "TeamNotifyAddVital", Kind: "protocol"},
		{ID: TypeTeamNotifyResetInstanceTimes, Name: "TeamNotifyResetInstanceTimes", Kind: "protocol"},
		{ID: TypePlatformRegister, Name: "PlatformRegister", Kind: "protocol"},
		{ID: TypePlatformRegisterRe, Name: "PlatformRegister_Re", Kind: "protocol"},
		{ID: TypeGPlatformRegisterJudge, Name: "GPlatformRegisterJudge", Kind: "protocol"},
		{ID: TypeGPlatformRegisterJudgeRe, Name: "GPlatformRegisterJudge_Re", Kind: "protocol"},
		{ID: TypePlatformCancel, Name: "PlatformCancel", Kind: "protocol"},
		{ID: TypePlatformCancelRe, Name: "PlatformCancel_Re", Kind: "protocol"},
		{ID: TypePlatformRegisterInfo, Name: "PlatformRegisterInfo", Kind: "protocol"},
		{ID: TypePlatformRegisterInfoRe, Name: "PlatformRegisterInfo_Re", Kind: "protocol"},
		{ID: TypePlatformTeamInvite, Name: "PlatformTeamInvite", Kind: "protocol"},
		{ID: TypePlatformTeamInviteRe, Name: "PlatformTeamInvite_Re", Kind: "protocol"},
		{ID: TypePlatformTeamInviteStatus, Name: "PlatformTeamInviteStatusNotify", Kind: "protocol"},
		{ID: TypePlatformTeamInviteReject, Name: "PlatformTeamInviteRejectNotify", Kind: "protocol"},
		{ID: TypePlatformCancelByGS, Name: "PlatformCancelByGS", Kind: "protocol"},
		{ID: TypePlatformMoveToCross, Name: "PlatformMoveToCross", Kind: "protocol"},
		{ID: TypePlatformMoveToCrossRe, Name: "PlatformMoveToCross_Re", Kind: "protocol"},
		{ID: TypePlatformDeQueueNotify, Name: "PlatformDeQueueNotify", Kind: "protocol"},
		{ID: TypePlatformPlayerLogout, Name: "PlatformPlayerLogout", Kind: "protocol"},
		{ID: TypePlatformPlayerLeave, Name: "PlatformPlayerLeave", Kind: "protocol"},
		{ID: TypePlatformTeamDisband, Name: "PlatformTeamDisband", Kind: "protocol"},
		{ID: TypePlatformTeamChangeLeader, Name: "PlatformTeamChangeLeader", Kind: "protocol"},
		{ID: TypePlatformTeamCancelRe, Name: "PlatformTeamCancel_Re", Kind: "protocol"},
		{ID: TypeGPlatformRandRegisterJudge, Name: "GPlatformRandRegisterJudge", Kind: "protocol"},
		{ID: TypeGPlatformRandRegisterJudgeRe, Name: "GPlatformRandRegisterJudge_Re", Kind: "protocol"},
		{ID: TypeLoadExchange, Name: "LoadExchange", Kind: "protocol"},
		{ID: TypePlayerChangeCS, Name: "PlayerChangeCS", Kind: "protocol"},
		{ID: TypePlayerChangeCSRe, Name: "PlayerChangeCS_Re", Kind: "protocol"},
		{ID: TypeChangeCS, Name: "ChangeCS", Kind: "protocol"},
		{ID: TypeSendDataAndIdentity, Name: "SendDataAndIdentity", Kind: "protocol"},
		{ID: TypeSendDataAndIdentityRe, Name: "SendDataAndIdentity_Re", Kind: "protocol"},
		{ID: TypeRemoteLoginQuery, Name: "RemoteLoginQuery", Kind: "protocol"},
		{ID: TypeRemoteLoginQueryRe, Name: "RemoteLoginQuery_Re", Kind: "protocol"},
		{ID: TypeRemoteLogout, Name: "RemoteLogout", Kind: "protocol"},
		{ID: TypeKickoutRemoteAccount, Name: "KickoutRemoteAccount", Kind: "protocol"},
		{ID: TypeKickoutRemoteAccountRe, Name: "KickoutRemoteAccount_Re", Kind: "protocol"},
		{ID: TypeSendDataNoIdentity, Name: "SendDataNoIdentity", Kind: "protocol"},
		{ID: TypeSendDataNoIdentityRe, Name: "SendDataNoIdentity_Re", Kind: "protocol"},
		{ID: TypeUnFreezeRole, Name: "UnFreezeRole", Kind: "protocol"},
		{ID: TypeJoinCampToCentral, Name: "JoinCampToCentral", Kind: "protocol"},
		{ID: TypeJoinCampToCentralRe, Name: "JoinCampToCentral_Re", Kind: "protocol"},
		{ID: TypeSyncClearDBToSrc, Name: "SyncClearDBToSrc", Kind: "protocol"},
		{ID: TypePlayerEnterCamp, Name: "PlayerEnterCamp", Kind: "protocol"},
		{ID: TypePlayerEnterCampRe, Name: "PlayerEnterCamp_Re", Kind: "protocol"},
		{ID: TypeSyncCentralCampInfo, Name: "SyncCentralCampInfo", Kind: "protocol"},
		{ID: TypeInitCentralCampInfo, Name: "InitCentralCampInfo", Kind: "protocol"},
		{ID: TypeInitCentralCampInfoRe, Name: "InitCentralCampInfo_Re", Kind: "protocol"},
		{ID: TypeAddFriend, Name: "AddFriend", Kind: "protocol"},
		{ID: TypeAddFriendRe, Name: "AddFriend_Re", Kind: "protocol"},
		{ID: TypeAddFriendResponse, Name: "AddFriendResponse", Kind: "protocol"},
		{ID: TypeGetTempFriends, Name: "GetTempFriends", Kind: "protocol"},
		{ID: TypeDelFriend, Name: "DelFriend", Kind: "protocol"},
		{ID: TypeDelFriendRe, Name: "DelFriend_Re", Kind: "protocol"},
		{ID: TypeGetFriends, Name: "GetFriends", Kind: "protocol"},
		{ID: TypeGetFriendsRe, Name: "GetFriends_Re", Kind: "protocol"},
		{ID: TypeGetTempFriendsRe, Name: "GetTempFriends_Re", Kind: "protocol"},
		{ID: TypeFriendStatus, Name: "FriendStatus", Kind: "protocol"},
		{ID: TypeAddToBlackList, Name: "AddToBlackList", Kind: "protocol"},
		{ID: TypeAddToBlackListRe, Name: "AddToBlackList_Re", Kind: "protocol"},
		{ID: TypeDelFromBlackList, Name: "DelFromBlackList", Kind: "protocol"},
		{ID: TypeDelFromBlackListRe, Name: "DelFromBlackList_Re", Kind: "protocol"},
		{ID: TypeAddEnemy, Name: "AddEnemy", Kind: "protocol"},
		{ID: TypeDelEnemy, Name: "DelEnemy", Kind: "protocol"},
		{ID: TypeDelEnemyRe, Name: "DelEnemy_Re", Kind: "protocol"},
		{ID: TypeAddTempFriend, Name: "AddTempFriend", Kind: "protocol"},
		{ID: TypeDelTempFriend, Name: "DelTempFriend", Kind: "protocol"},
		{ID: TypeDelTempFriendRe, Name: "DelTempFriend_Re", Kind: "protocol"},
		{ID: TypeGetExtraInfo, Name: "GetExtraInfo", Kind: "protocol"},
		{ID: TypeGetExtraInfoRe, Name: "GetExtraInfo_Re", Kind: "protocol"},
		{ID: TypeGetBlackList, Name: "GetBlackList", Kind: "protocol"},
		{ID: TypeGetBlackListRe, Name: "GetBlackList_Re", Kind: "protocol"},
		{ID: TypeGetEnemyList, Name: "GetEnemyList", Kind: "protocol"},
		{ID: TypeGetEnemyListRe, Name: "GetEnemyList_Re", Kind: "protocol"},
		{ID: TypeSyncSocialInfo, Name: "SyncSocialInfo", Kind: "protocol"},
		{ID: TypeAuctionOpen, Name: "AuctionOpen", Kind: "protocol"},
		{ID: TypeAuctionOpenRe, Name: "AuctionOpen_Re", Kind: "protocol"},
		{ID: TypeAuctionGetItem, Name: "AuctionGetItem", Kind: "protocol"},
		{ID: TypeAuctionGetItemRe, Name: "AuctionGetItem_Re", Kind: "protocol"},
		{ID: TypeAuctionGet, Name: "AuctionGet", Kind: "protocol"},
		{ID: TypeAuctionGetRe, Name: "AuctionGet_Re", Kind: "protocol"},
		{ID: TypeAuctionBid, Name: "AuctionBid", Kind: "protocol"},
		{ID: TypeAuctionBidRe, Name: "AuctionBid_Re", Kind: "protocol"},
		{ID: TypeAuctionClose, Name: "AuctionClose", Kind: "protocol"},
		{ID: TypeAuctionCloseRe, Name: "AuctionClose_Re", Kind: "protocol"},
		{ID: TypeAuctionList, Name: "AuctionList", Kind: "protocol"},
		{ID: TypeAuctionOpenSelfShop, Name: "AuctionOpenSelfShop", Kind: "protocol"},
		{ID: TypeAuctionOpenSelfShopRe, Name: "AuctionOpenSelfShop_Re", Kind: "protocol"},
		{ID: TypeGAuctionOpen, Name: "GAuctionOpen", Kind: "protocol"},
		{ID: TypeGAuctionBid, Name: "GAuctionBid", Kind: "protocol"},
		{ID: TypeAuctionReOpen, Name: "AuctionReOpen", Kind: "protocol"},
		{ID: TypeGAuctionReOpen, Name: "GAuctionReOpen", Kind: "protocol"},
		{ID: TypeGetAuctionMailAttach, Name: "GetAuctionMailAttach", Kind: "protocol"},
		{ID: TypeGetAuctionMailAttachRe, Name: "GetAuctionMailAttach_Re", Kind: "protocol"},
		{ID: TypeGGetAuctionMailAttach, Name: "GGetAuctionMailAttach", Kind: "protocol"},
		{ID: TypeAuctionReOpenRe, Name: "AuctionReOpen_Re", Kind: "protocol"},
		{ID: TypeAuctionNotify, Name: "AuctionNotify", Kind: "protocol"},
		{ID: TypeUnlockAuctionBar, Name: "UnlockAuctionBar", Kind: "protocol"},
		{ID: TypeGUnlockAuctionBar, Name: "GUnlockAuctionBar", Kind: "protocol"},
		{ID: TypeUnlockAuctionBarRe, Name: "UnlockAuctionBar_Re", Kind: "protocol"},
		{ID: TypeGetIntimeTop, Name: "GetIntimeTop", Kind: "protocol"},
		{ID: TypeGetIntimeTopRe, Name: "GetIntimeTop_Re", Kind: "protocol"},
		{ID: TypePVPLadderCommand, Name: "PVPLadderCommand", Kind: "protocol"},
		{ID: TypeGetPvpTopSpecRe, Name: "GetPvpTopSpec_Re", Kind: "protocol"},
		{ID: TypePvpLadderEventNotify, Name: "PvpLadderEventNotify", Kind: "protocol"},
		{ID: TypeGetPvpladderRecordRe, Name: "GetPvpladderRecord_Re", Kind: "protocol"},
		{ID: TypeSyncCurFightValue, Name: "SyncCurFightValue", Kind: "protocol"},
		{ID: TypeAddPvpladderChallengeCount, Name: "AddPvpladderChallengeCount", Kind: "protocol"},
		{ID: TypeGetPvpladderRecord, Name: "GetPvpladderRecord", Kind: "protocol"},
		{ID: TypeGetSnapshotForTitle, Name: "GetSnapshotForTitle", Kind: "rpc", ArgType: "GetSnapshotForTitleReq", ResType: "GetSnapshotForTitleRes"},
		{ID: TypeTopTableRefreshNotify, Name: "TopTableRefreshNotify", Kind: "protocol"},
		{ID: TypeLeagueChat, Name: "LeagueChat", Kind: "protocol"},
		{ID: TypeCreateLeagueRe, Name: "CreateLeague_Re", Kind: "protocol"},
		{ID: TypeDismissLeague, Name: "DismissLeague", Kind: "protocol"},
		{ID: TypeDismissLeagueRe, Name: "DismissLeague_Re", Kind: "protocol"},
		{ID: TypeLeagueInvite, Name: "LeagueInvite", Kind: "protocol"},
		{ID: TypeLeagueInviteRe, Name: "LeagueInvite_Re", Kind: "protocol"},
		{ID: TypeApplyJoinLeague, Name: "ApplyJoinLeague", Kind: "protocol"},
		{ID: TypeApplyJoinLeagueRe, Name: "ApplyJoinLeague_Re", Kind: "protocol"},
		{ID: TypeLeagueAuditApply, Name: "LeagueAuditApply", Kind: "protocol"},
		{ID: TypeLeagueAuditApplyRe, Name: "LeagueAuditApply_Re", Kind: "protocol"},
		{ID: TypeWithdrawLeague, Name: "WithdrawLeague", Kind: "protocol"},
		{ID: TypeWithdrawLeagueRe, Name: "WithdrawLeague_Re", Kind: "protocol"},
		{ID: TypeLeagueResign, Name: "LeagueResign", Kind: "protocol"},
		{ID: TypeLeagueResignRe, Name: "LeagueResign_Re", Kind: "protocol"},
		{ID: TypeLeagueDemise, Name: "LeagueDemise", Kind: "protocol"},
		{ID: TypeLeagueDemiseRe, Name: "LeagueDemise_Re", Kind: "protocol"},
		{ID: TypeLeagueCommission, Name: "LeagueCommission", Kind: "protocol"},
		{ID: TypeLeagueCommissionRe, Name: "LeagueCommission_Re", Kind: "protocol"},
		{ID: TypeLeagueModifyRights, Name: "LeagueModifyRights", Kind: "protocol"},
		{ID: TypeLeagueModifyRightsRe, Name: "LeagueModifyRights_Re", Kind: "protocol"},
		{ID: TypeLeagueModifyCasteName, Name: "LeagueModifyCasteName", Kind: "protocol"},
		{ID: TypeLeagueModifyCasteNameRe, Name: "LeagueModifyCasteName_Re", Kind: "protocol"},
		{ID: TypeLeagueExpel, Name: "LeagueExpel", Kind: "protocol"},
		{ID: TypeLeagueExpelRe, Name: "LeagueExpel_Re", Kind: "protocol"},
		{ID: TypeLeagueBroadcast, Name: "LeagueBroadcast", Kind: "protocol"},
		{ID: TypeUndoDismissLeague, Name: "UndoDismissLeague", Kind: "protocol"},
		{ID: TypeUndoDismissLeagueRe, Name: "UndoDismissLeague_Re", Kind: "protocol"},
		{ID: TypeLeagueUpgrade, Name: "LeagueUpgrade", Kind: "protocol"},
		{ID: TypeLeagueUpgradeRe, Name: "LeagueUpgrade_Re", Kind: "protocol"},
		{ID: TypeGetLeagueBasicInfoList, Name: "GetLeagueBasicInfoList", Kind: "protocol"},
		{ID: TypeGetLeagueBasicInfoListRe, Name: "GetLeagueBasicInfoList_Re", Kind: "protocol"},
		{ID: TypeGetLeagueApplyList, Name: "GetLeagueApplyList", Kind: "protocol"},
		{ID: TypeGetLeagueApplyListRe, Name: "GetLeagueApplyList_Re", Kind: "protocol"},
		{ID: TypeGPlayerCreateLeague, Name: "GPlayerCreateLeague", Kind: "protocol"},
		{ID: TypeAgreeJoinLeague, Name: "AgreeJoinLeague", Kind: "protocol"},
		{ID: TypeAgreeJoinLeagueRe, Name: "AgreeJoinLeague_Re", Kind: "protocol"},
		{ID: TypeLeagueSync, Name: "LeagueSync", Kind: "protocol"},
		{ID: TypeGetLeagueMemberInfo, Name: "GetLeagueMemberInfo", Kind: "protocol"},
		{ID: TypeGetLeagueMemberInfoRe, Name: "GetLeagueMemberInfo_Re", Kind: "protocol"},
		{ID: TypeLeagueGet, Name: "LeagueGet", Kind: "protocol"},
		{ID: TypeLeagueGetRe, Name: "LeagueGet_Re", Kind: "protocol"},
		{ID: TypeGLeagueSync, Name: "GLeagueSync", Kind: "protocol"},
		{ID: TypeNewApplyJoinLeague, Name: "NewApplyJoinLeague", Kind: "protocol"},
		{ID: TypeJoinLeagueResult, Name: "JoinLeagueResult", Kind: "protocol"},
		{ID: TypeNotifyLeagueInvite, Name: "NotifyLeagueInvite", Kind: "protocol"},
		{ID: TypeLeagueAddMember, Name: "LeagueAddMember", Kind: "protocol"},
		{ID: TypeLeagueSyncMember, Name: "LeagueSyncMember", Kind: "protocol"},
		{ID: TypeGetLeagueBriefInfo, Name: "GetLeagueBriefInfo", Kind: "protocol"},
		{ID: TypeGetLeagueBriefInfoRe, Name: "GetLeagueBriefInfo_Re", Kind: "protocol"},
		{ID: TypeNotifyLeagueKickout, Name: "NotifyLeagueKickout", Kind: "protocol"},
		{ID: TypeModifyLeagueAnnounce, Name: "ModifyLeagueAnnounce", Kind: "protocol"},
		{ID: TypeModifyLeagueAnnounceRe, Name: "ModifyLeagueAnnounce_Re", Kind: "protocol"},
		{ID: TypeGLeagueModifyReputation, Name: "GLeagueModifyReputation", Kind: "protocol"},
		{ID: TypeLeagueSyncReputation, Name: "LeagueSyncReputation", Kind: "protocol"},
		{ID: TypeLeagueReputationNotify, Name: "LeagueReputationNotify", Kind: "protocol"},
		{ID: TypeLeagueRename, Name: "LeagueRename", Kind: "protocol"},
		{ID: TypeLeagueRenameRe, Name: "LeagueRename_Re", Kind: "protocol"},
		{ID: TypeGPlayerLeagueRename, Name: "GPlayerLeagueRename", Kind: "protocol"},
		{ID: TypeSetAutoJoinLeagueCfg, Name: "SetAutoJoinLeagueCfg", Kind: "protocol"},
		{ID: TypeSetAutoJoinLeagueCfgRe, Name: "SetAutoJoinLeagueCfg_Re", Kind: "protocol"},
		{ID: TypeLeagueRefuseAllApply, Name: "LeagueRefuseAllApply", Kind: "protocol"},
		{ID: TypeLeagueRefuseAllApplyRe, Name: "LeagueRefuseAllApply_Re", Kind: "protocol"},
		{ID: TypeSyncRenameLeagueInfo, Name: "SyncRenameLeagueInfo", Kind: "protocol"},
		{ID: TypeLeagueImpeachApply, Name: "LeagueImpeachApply", Kind: "protocol"},
		{ID: TypeLeagueImpeachApplyRe, Name: "LeagueImpeachApply_Re", Kind: "protocol"},
		{ID: TypeGetLeagueActivity, Name: "GetLeagueActivity", Kind: "protocol"},
		{ID: TypeGetLeagueActivityRe, Name: "GetLeagueActivity_Re", Kind: "protocol"},
		{ID: TypeGetAllMapOwnerLeague, Name: "GetAllMapOwnerLeague", Kind: "protocol"},
		{ID: TypeGetAllMapOwnerLeagueRe, Name: "GetAllMapOwnerLeague_Re", Kind: "protocol"},
		{ID: TypeGetLeagueActivityCfg, Name: "GetLeagueActivityCfg", Kind: "protocol"},
		{ID: TypeGetLeagueActivityCfgRe, Name: "GetLeagueActivityCfg_Re", Kind: "protocol"},
		{ID: TypeGetArenaInfo, Name: "GetArenaInfo", Kind: "protocol"},
		{ID: TypeGetArenaInfoRe, Name: "GetArenaInfo_Re", Kind: "protocol"},
		{ID: TypeCommonCommand, Name: "CommonCommand", Kind: "protocol"},
		{ID: TypeSyncCreateLeagueInfo, Name: "SyncCreateLeagueInfo", Kind: "protocol"},
		{ID: TypeGetCampInfoRe, Name: "GetCampInfo_Re", Kind: "protocol"},
		{ID: TypeJoinCamp, Name: "JoinCamp", Kind: "protocol"},
		{ID: TypeJoinCampRe, Name: "JoinCamp_Re", Kind: "protocol"},
		{ID: TypeCampSync, Name: "CampSync", Kind: "protocol"},
		{ID: TypeGetAllCampInfo, Name: "GetAllCampInfo", Kind: "protocol"},
		{ID: TypeGetAllCampInfoRe, Name: "GetAllCampInfo_Re", Kind: "protocol"},
		{ID: TypeGAddCampRes, Name: "GAddCampRes", Kind: "protocol"},
		{ID: TypeGGetCampInfo, Name: "GGetCampInfo", Kind: "protocol"},
		{ID: TypeGSyncCampInfo, Name: "GSyncCampInfo", Kind: "protocol"},
		{ID: TypeGetCampRoleRank, Name: "GetCampRoleRank", Kind: "protocol"},
		{ID: TypeGetCampRoleRankRe, Name: "GetCampRoleRank_Re", Kind: "protocol"},
		{ID: TypeNotifyCampStatus, Name: "NotifyCampStatus", Kind: "protocol"},
		{ID: TypeClearCampRewardState, Name: "ClearCampRewardState", Kind: "protocol"},
		{ID: TypeGGetAllCampScore, Name: "GGetAllCampScore", Kind: "protocol"},
		{ID: TypeAllCampScoreSync, Name: "AllCampScoreSync", Kind: "protocol"},
		{ID: TypeGetRandomRoleName, Name: "GetRandomRoleName", Kind: "protocol"},
		{ID: TypeGetRandomRoleNameRe, Name: "GetRandomRoleName_Re", Kind: "protocol"},
		{ID: TypeAnnounceHestiaClusterid, Name: "AnnounceHestiaClusterid", Kind: "protocol"},
		{ID: TypeSyncAddCashInfo, Name: "SyncAddCashInfo", Kind: "protocol"},
		{ID: TypeGetAccountInviteInfo, Name: "GetAccountInviteInfo", Kind: "protocol"},
		{ID: TypeGetAccountInviteInfoRe, Name: "GetAccountInviteInfo_Re", Kind: "protocol"},
		{ID: TypeGetSpreadInfo, Name: "GetSpreadInfo", Kind: "protocol"},
		{ID: TypeGetSpreadInfoRe, Name: "GetSpreadInfo_Re", Kind: "protocol"},
		{ID: TypeSetOfflineTime, Name: "SetOfflineTime", Kind: "protocol"},
		{ID: TypeGetEngagedRequest, Name: "GetEngagedRequest", Kind: "protocol"},
		{ID: TypeGetEngagedResponse, Name: "GetEngagedResponse", Kind: "protocol"},
		{ID: TypeGetEngage, Name: "GetEngage", Kind: "rpc", ArgType: "GetEngageReq", ResType: "GetEngageRes"},
		{ID: TypeMarryInfoNotify, Name: "MarryInfoNotify", Kind: "protocol"},
		{ID: TypeRemoveEngagement, Name: "RemoveEngagement", Kind: "protocol"},
		{ID: TypeRemoveEngagementRe, Name: "RemoveEngagement_Re", Kind: "protocol"},
		{ID: TypeSelectWedding, Name: "SelectWedding", Kind: "protocol"},
		{ID: TypeSyncCoupleInfoToClient, Name: "SyncCoupleInfoToClient", Kind: "protocol"},
		{ID: TypeGetMarriedRequest, Name: "GetMarriedRequest", Kind: "protocol"},
		{ID: TypeGetMarried, Name: "GetMarried", Kind: "rpc", ArgType: "GetMarriedReq", ResType: "GetMarriedRes"},
		{ID: TypeFormMarriageRelation, Name: "FormMarriageRelation", Kind: "protocol"},
		{ID: TypeGetMarriedResponse, Name: "GetMarriedResponse", Kind: "protocol"},
		{ID: TypeDivorce, Name: "Divorce", Kind: "protocol"},
		{ID: TypeDivorceRe, Name: "Divorce_Re", Kind: "protocol"},
		{ID: TypeWeddingInvitation, Name: "WeddingInvitation", Kind: "protocol"},
		{ID: TypeGetWeddingIndex, Name: "GetWeddingIndex", Kind: "protocol"},
		{ID: TypeGetWeddingIndexRe, Name: "GetWeddingIndex_Re", Kind: "protocol"},
		{ID: TypeSendCoupleModify, Name: "SendCoupleModify", Kind: "protocol"},
		{ID: TypeGetCoupleLineInfo, Name: "GetCoupleLineInfo", Kind: "rpc", ArgType: "GetCoupleLineInfoReq", ResType: "GetCoupleLineInfoRes"},
		{ID: TypeGetCouplePosInfo, Name: "GetCouplePosInfo", Kind: "rpc", ArgType: "GetCouplePosInfoReq", ResType: "GetCouplePosInfoRes"},
		{ID: TypeSyncSelectWedding, Name: "SyncSelectWedding", Kind: "protocol"},
		{ID: TypeSyncWeddingInvitation, Name: "SyncWeddingInvitation", Kind: "protocol"},
		{ID: TypePlayerSendRedPacket, Name: "PlayerSendRedPacket", Kind: "protocol"},
		{ID: TypePlayerSendRedPacketRe, Name: "PlayerSendRedPacket_Re", Kind: "protocol"},
		{ID: TypePlayerReceiveRedPacket, Name: "PlayerReceiveRedPacket", Kind: "protocol"},
		{ID: TypePlayerReceiveRedPacketRe, Name: "PlayerReceiveRedPacket_Re", Kind: "protocol"},
		{ID: TypeQueryRedPacketBrief, Name: "QueryRedPacketBrief", Kind: "protocol"},
		{ID: TypeQueryRedPacketBriefRe, Name: "QueryRedPacketBrief_Re", Kind: "protocol"},
		{ID: TypeQueryRedPacketDetail, Name: "QueryRedPacketDetail", Kind: "protocol"},
		{ID: TypeQueryRedPacketDetailRe, Name: "QueryRedPacketDetail_Re", Kind: "protocol"},
		{ID: TypeRefreshRedPacket, Name: "RefreshRedPacket", Kind: "protocol"},
		{ID: TypeChaosMazeRegister, Name: "ChaosMazeRegister", Kind: "protocol"},
		{ID: TypeChaosMazeLeave, Name: "ChaosMazeLeave", Kind: "protocol"},
		{ID: TypeSyncChaosMazeStatus, Name: "SyncChaosMazeStatus", Kind: "protocol"},
		{ID: TypeChaosMazeEnterRe, Name: "ChaosMazeEnter_Re", Kind: "protocol"},
	}
	for _, p := range ctrlProtos {
		if _, exists := Registry[p.ID]; !exists {
			Registry[p.ID] = p
		}
	}
}

type RoleListRe struct {
	Result          int32
	Handle          int32
	Accountid       []byte
	UclientSid      uint32
	Roleinfo        NetRoleInfo
	IsReturncs      uint32
	Createrolebegin uint32
	Createroleend   uint32
}

func (m *RoleListRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I32(m.Handle)
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	m.Roleinfo.Encode(w)
	w.U32(m.IsReturncs)
	w.U32(m.Createrolebegin)
	w.U32(m.Createroleend)
}

func (m *RoleListRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Handle = r.I32()
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	if err := m.Roleinfo.Decode(r); err != nil {
		return err
	}
	m.IsReturncs = r.U32()
	m.Createrolebegin = r.U32()
	m.Createroleend = r.U32()
	return r.Err()
}

type CreateRoleMsg struct {
	Accountid  []byte
	UclientSid uint32
	Roleinfo   CreateRoleInfo
}

func (m *CreateRoleMsg) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.U32(m.UclientSid)
	m.Roleinfo.Encode(w)
}

func (m *CreateRoleMsg) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.UclientSid = r.U32()
	return m.Roleinfo.Decode(r)
}

type CreateRoleReFull struct {
	Result     int32
	Roleid     int64
	UclientSid uint32
	Roleinfo   NetRoleInfo
}

func (m *CreateRoleReFull) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Roleinfo.Encode(w)
}

func (m *CreateRoleReFull) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.Roleinfo.Decode(r)
}

type PlayerOffline struct {
	Roleid     int64
	Reason     int32
	GateID     int32
	UclientSid uint32
}

func (m *PlayerOffline) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Reason)
	w.I32(m.GateID)
	w.U32(m.UclientSid)
}

func (m *PlayerOffline) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Reason = r.I32()
	m.GateID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlayerOfflineRe struct {
	Result int32
	Roleid int64
	Reason int32
}

func (m *PlayerOfflineRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.I32(m.Reason)
}

func (m *PlayerOfflineRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.Reason = r.I32()
	return r.Err()
}

type FunctionSwitchNotify struct {
	FuncMask int64
}

func (m *FunctionSwitchNotify) Encode(w *gnet.Writer) { w.I64(m.FuncMask) }
func (m *FunctionSwitchNotify) Decode(r *gnet.Reader) error {
	m.FuncMask = r.I64()
	return r.Err()
}

type PlayerOnlineNumNotify struct {
	OnlineNumber int32
}

func (m *PlayerOnlineNumNotify) Encode(w *gnet.Writer) { w.I32(m.OnlineNumber) }
func (m *PlayerOnlineNumNotify) Decode(r *gnet.Reader) error {
	m.OnlineNumber = r.I32()
	return r.Err()
}

type SetGameConfig struct {
	Roleid     int64
	GameConfig []byte
	UclientSid uint32
}

func (m *SetGameConfig) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.GameConfig)
	w.U32(m.UclientSid)
}

func (m *SetGameConfig) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.GameConfig = r.Octets()
	m.UclientSid = r.U32()
	return r.Err()
}

type SetGameConfigRe struct {
	Result     int32
	Roleid     int64
	UclientSid uint32
}

func (m *SetGameConfigRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *SetGameConfigRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetPlayerBaseInfo struct {
	Roleid     int64
	UclientSid uint32
	Playerlist []int64
}

func (m *GetPlayerBaseInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.Playerlist)))
	for _, id := range m.Playerlist {
		w.I64(id)
	}
}

func (m *GetPlayerBaseInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Playerlist = make([]int64, n)
	for i := range m.Playerlist {
		m.Playerlist[i] = r.I64()
	}
	return r.Err()
}

type ElsePlayerBaseInfo struct {
	Version    uint8
	ID         int64
	Accountid  []byte
	Name       []byte
	RenameTime uint16
	Gender     uint8
	Prof       uint8
	Branch     uint8
	SkinID     uint16
	Weapon     RoleItem
	SpouseID   int64
	LeagueID   int64
}

func (m *ElsePlayerBaseInfo) Encode(w *gnet.Writer) {
	w.U8(m.Version)
	w.I64(m.ID)
	w.Octets(m.Accountid)
	w.Octets(m.Name)
	w.U16(m.RenameTime)
	w.U8(m.Gender)
	w.U8(m.Prof)
	w.U8(m.Branch)
	w.U16(m.SkinID)
	m.Weapon.Encode(w)
	w.I64(m.SpouseID)
	w.I64(m.LeagueID)
}

func (m *ElsePlayerBaseInfo) Decode(r *gnet.Reader) error {
	m.Version = r.U8()
	m.ID = r.I64()
	m.Accountid = r.Octets()
	m.Name = r.Octets()
	m.RenameTime = r.U16()
	m.Gender = r.U8()
	m.Prof = r.U8()
	m.Branch = r.U8()
	m.SkinID = r.U16()
	if err := m.Weapon.Decode(r); err != nil {
		return err
	}
	m.SpouseID = r.I64()
	m.LeagueID = r.I64()
	return r.Err()
}

type GetPlayerBaseInfoRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	Player     ElsePlayerBaseInfo
}

func (m *GetPlayerBaseInfoRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Player.Encode(w)
}

func (m *GetPlayerBaseInfoRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.Player.Decode(r)
}

type CommonDataSync struct {
	SessionKey int32
	DataType   int32
	Data       []byte
}

func (m *CommonDataSync) Encode(w *gnet.Writer) {
	w.I32(m.SessionKey)
	w.I32(m.DataType)
	w.Octets(m.Data)
}

func (m *CommonDataSync) Decode(r *gnet.Reader) error {
	m.SessionKey = r.I32()
	m.DataType = r.I32()
	m.Data = r.Octets()
	return r.Err()
}

type CommonDataChangeReq struct {
	SessionKey int32
	DataType   int32
	Data       []byte
	UserData   int64
}

func (m *CommonDataChangeReq) Encode(w *gnet.Writer) {
	w.I32(m.SessionKey)
	w.I32(m.DataType)
	w.Octets(m.Data)
	w.I64(m.UserData)
}

func (m *CommonDataChangeReq) Decode(r *gnet.Reader) error {
	m.SessionKey = r.I32()
	m.DataType = r.I32()
	m.Data = r.Octets()
	m.UserData = r.I64()
	return r.Err()
}

type CommonDataChangeRes struct {
	SessionKey int32
	Result     int32
	Data       []byte
}

func (m *CommonDataChangeRes) Encode(w *gnet.Writer) {
	w.I32(m.SessionKey)
	w.I32(m.Result)
	w.Octets(m.Data)
}

func (m *CommonDataChangeRes) Decode(r *gnet.Reader) error {
	m.SessionKey = r.I32()
	m.Result = r.I32()
	m.Data = r.Octets()
	return r.Err()
}

type CheckNewMail struct {
	Roleid     int64
	UclientSid uint32
}

func (m *CheckNewMail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *CheckNewMail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type AnnounceNewMail struct {
	Roleid      int64
	UclientSid  uint32
	UnreadCount int32
	MailIDs     []uint16
}

func (m *AnnounceNewMail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I32(m.UnreadCount)
	w.CompactUint(uint32(len(m.MailIDs)))
	for _, id := range m.MailIDs {
		w.U16(id)
	}
}

func (m *AnnounceNewMail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.UnreadCount = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.MailIDs = make([]uint16, n)
	for i := range m.MailIDs {
		m.MailIDs[i] = r.U16()
	}
	return r.Err()
}

type GetMailList = CheckNewMail

type GetMailListRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	MailList   []MailHeader
}

func (m *GetMailListRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.MailList)))
	for i := range m.MailList {
		m.MailList[i].Encode(w)
	}
}

func (m *GetMailListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.MailList = make([]MailHeader, n)
	for i := range m.MailList {
		if err := m.MailList[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetMail struct {
	Roleid     int64
	UclientSid uint32
	MailID     uint16
}

func (m *GetMail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailID)
}

func (m *GetMail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailID = r.U16()
	return r.Err()
}

type GetMailRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	Mail       Mail
}

func (m *GetMailRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Mail.Encode(w)
}

func (m *GetMailRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.Mail.Decode(r)
}

type GetMailAttach struct {
	Roleid     int64
	UclientSid uint32
	MailID     uint16
	Vdata      VitalRoleData
}

func (m *GetMailAttach) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailID)
	m.Vdata.Encode(w)
}

func (m *GetMailAttach) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailID = r.U16()
	return m.Vdata.Decode(r)
}

type GetExpFromMail struct {
	MailId            MailID
	Exp               int64
	AddCashReputation int32 // VIP reputation (63) of the crystals in the mail
	Reputations       []ReputationInfo
}

func (m *GetExpFromMail) Encode(w *gnet.Writer) {
	m.MailId.Encode(w)
	w.I64(m.Exp)
	w.I32(m.AddCashReputation)
	w.CompactUint(uint32(len(m.Reputations)))
	for i := range m.Reputations {
		m.Reputations[i].Encode(w)
	}
}

func (m *GetExpFromMail) Decode(r *gnet.Reader) error {
	if err := m.MailId.Decode(r); err != nil {
		return err
	}
	m.Exp = r.I64()
	m.AddCashReputation = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Reputations = make([]ReputationInfo, n)
	for i := range m.Reputations {
		if err := m.Reputations[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetAllMailAttach struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetAllMailAttach) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetAllMailAttach) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetAllMailAttachRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	MailIDs    []uint16
}

func (m *GetAllMailAttachRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.MailIDs)))
	for _, id := range m.MailIDs {
		w.U16(id)
	}
}

func (m *GetAllMailAttachRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.MailIDs = make([]uint16, n)
	for i := range m.MailIDs {
		m.MailIDs[i] = r.U16()
	}
	return r.Err()
}

type GGetAllMailAttach struct {
	Roleid     int64
	UclientSid uint32
	Vdata      VitalRoleData
}

func (m *GGetAllMailAttach) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Vdata.Encode(w)
}

func (m *GGetAllMailAttach) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.Vdata.Decode(r)
}

type GetMailAttachRe struct {
	Retcode     int32
	MailID      uint16
	NewReceiver int64
	UclientSid  uint32
}

func (m *GetMailAttachRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U16(m.MailID)
	w.I64(m.NewReceiver)
	w.U32(m.UclientSid)
}

func (m *GetMailAttachRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.MailID = r.U16()
	m.NewReceiver = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DeleteMail = GetMail

type DeleteMailRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	MailID     uint16
}

func (m *DeleteMailRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailID)
}

func (m *DeleteMailRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailID = r.U16()
	return r.Err()
}

type PreserveMail struct {
	Roleid     int64
	UclientSid uint32
	MailID     uint16
	Preserve   uint8
}

func (m *PreserveMail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailID)
	w.U8(m.Preserve)
}

func (m *PreserveMail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailID = r.U16()
	m.Preserve = r.U8()
	return r.Err()
}

type PreserveMailRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	MailID     uint16
	Preserve   uint8
}

func (m *PreserveMailRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailID)
	w.U8(m.Preserve)
}

func (m *PreserveMailRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailID = r.U16()
	m.Preserve = r.U8()
	return r.Err()
}

type PlayerSendMail struct {
	Roleid       int64
	UclientSid   uint32
	Receiver     int64
	Title        []byte
	Context      []byte
	Location     int32
	AttachObjPos int32
	AttachObjNum int32
	ReceiverName []byte
	SenderName   []byte
	Vdata        []byte
}

func (m *PlayerSendMail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.Receiver)
	w.Octets(m.Title)
	w.Octets(m.Context)
	w.I32(m.Location)
	w.I32(m.AttachObjPos)
	w.I32(m.AttachObjNum)
	w.Octets(m.ReceiverName)
	w.Octets(m.SenderName)
	w.Octets(m.Vdata)
}

func (m *PlayerSendMail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Receiver = r.I64()
	m.Title = r.Octets()
	m.Context = r.Octets()
	m.Location = r.I32()
	m.AttachObjPos = r.I32()
	m.AttachObjNum = r.I32()
	m.ReceiverName = r.Octets()
	m.SenderName = r.Octets()
	m.Vdata = r.Octets()
	return r.Err()
}

type PlayerSendMailRe struct {
	Retcode      int32
	Roleid       int64
	UclientSid   uint32
	Receiver     int64
	AttachObjNum int32
	AttachObjPos int32
}

func (m *PlayerSendMailRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.Receiver)
	w.I32(m.AttachObjNum)
	w.I32(m.AttachObjPos)
}

func (m *PlayerSendMailRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Receiver = r.I64()
	m.AttachObjNum = r.I32()
	m.AttachObjPos = r.I32()
	return r.Err()
}

type SystemSendMail struct {
	Mail            Mail
	ForceAttachCash int32
}

func (m *SystemSendMail) Encode(w *gnet.Writer) {
	m.Mail.Encode(w)
	w.I32(m.ForceAttachCash)
}

func (m *SystemSendMail) Decode(r *gnet.Reader) error {
	if err := m.Mail.Decode(r); err != nil {
		return err
	}
	m.ForceAttachCash = r.I32()
	return r.Err()
}

type AnnounceBillClusterid struct {
	ClusterID     int32
	AllowChannels []int32
	DenyChannels  []int32
}

func (m *AnnounceBillClusterid) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.CompactUint(uint32(len(m.AllowChannels)))
	for _, c := range m.AllowChannels {
		w.I32(c)
	}
	w.CompactUint(uint32(len(m.DenyChannels)))
	for _, c := range m.DenyChannels {
		w.I32(c)
	}
}

func (m *AnnounceBillClusterid) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	n1 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.AllowChannels = make([]int32, n1)
	for i := range m.AllowChannels {
		m.AllowChannels[i] = r.I32()
	}
	n2 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.DenyChannels = make([]int32, n2)
	for i := range m.DenyChannels {
		m.DenyChannels[i] = r.I32()
	}
	return r.Err()
}

type AnnounceHestiaClusterid struct {
	ClusterID int32
}

func (m *AnnounceHestiaClusterid) Encode(w *gnet.Writer) { w.I32(m.ClusterID) }
func (m *AnnounceHestiaClusterid) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	return r.Err()
}

// SyncAddCashInfo (1703) ctrl -> hestia after each AddCash: cumulative
// recharge and VIP level of the account.
type SyncAddCashInfo struct {
	Accountid   []byte
	ProviderKey []byte
	ClusterId   int32
	AddCash     int32
	VipLevel    int32
}

func (m *SyncAddCashInfo) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.Octets(m.ProviderKey)
	w.I32(m.ClusterId)
	w.I32(m.AddCash)
	w.I32(m.VipLevel)
}
func (m *SyncAddCashInfo) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.ProviderKey = r.Octets()
	m.ClusterId = r.I32()
	m.AddCash = r.I32()
	m.VipLevel = r.I32()
	return r.Err()
}

type InstanceOpenInfo struct {
	TID             int32
	WorldTID        int32
	InstanceType    int32
	Mode            uint8
	ResumeOnRelogin uint8
}

func (m *InstanceOpenInfo) Encode(w *gnet.Writer) {
	w.I32(m.TID)
	w.I32(m.WorldTID)
	w.I32(m.InstanceType)
	w.U8(m.Mode)
	w.U8(m.ResumeOnRelogin)
}

func (m *InstanceOpenInfo) Decode(r *gnet.Reader) error {
	m.TID = r.I32()
	m.WorldTID = r.I32()
	m.InstanceType = r.I32()
	m.Mode = r.U8()
	m.ResumeOnRelogin = r.U8()
	return r.Err()
}

type InstanceServerRegister struct {
	LineID   int32
	OpenList []InstanceOpenInfo
}

func (m *InstanceServerRegister) Encode(w *gnet.Writer) {
	w.I32(m.LineID)
	w.CompactUint(uint32(len(m.OpenList)))
	for i := range m.OpenList {
		m.OpenList[i].Encode(w)
	}
}

func (m *InstanceServerRegister) Decode(r *gnet.Reader) error {
	m.LineID = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.OpenList = make([]InstanceOpenInfo, n)
	for i := range m.OpenList {
		if err := m.OpenList[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type LoadExchange struct {
	ClusterID         int32
	GateVersion       int32
	DataDataVersion   int32
	DataStructVersion int32
	TaskDataVersion   int32
	TaskStructVersion int32
	ServerLimit       int32
	ServerCount       int32
	LineStatus        []LinePlayerLimit
}

func (m *LoadExchange) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.I32(m.GateVersion)
	w.I32(m.DataDataVersion)
	w.I32(m.DataStructVersion)
	w.I32(m.TaskDataVersion)
	w.I32(m.TaskStructVersion)
	w.I32(m.ServerLimit)
	w.I32(m.ServerCount)
	w.CompactUint(uint32(len(m.LineStatus)))
	for i := range m.LineStatus {
		m.LineStatus[i].Encode(w)
	}
}

func (m *LoadExchange) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	m.GateVersion = r.I32()
	m.DataDataVersion = r.I32()
	m.DataStructVersion = r.I32()
	m.TaskDataVersion = r.I32()
	m.TaskStructVersion = r.I32()
	m.ServerLimit = r.I32()
	m.ServerCount = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.LineStatus = make([]LinePlayerLimit, n)
	for i := range m.LineStatus {
		if err := m.LineStatus[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetBlackList struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetBlackList) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetBlackList) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetBlackListRe struct {
	Retcode    int32
	Value      []BlackInfo
	UclientSid uint32
}

func (m *GetBlackListRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.CompactUint(uint32(len(m.Value)))
	for i := range m.Value {
		m.Value[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetBlackListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Value = make([]BlackInfo, n)
	for i := range m.Value {
		if err := m.Value[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type GetEnemyList = GetBlackList

type GetEnemyListRe struct {
	Retcode    int32
	Value      []EnemyInfo
	UclientSid uint32
}

func (m *GetEnemyListRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.CompactUint(uint32(len(m.Value)))
	for i := range m.Value {
		m.Value[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetEnemyListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Value = make([]EnemyInfo, n)
	for i := range m.Value {
		if err := m.Value[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type LeagueReputationEntry struct {
	Leagueid   int64
	Reputation []byte
}

func (m *LeagueReputationEntry) Encode(w *gnet.Writer) {
	w.I64(m.Leagueid)
	w.Octets(m.Reputation)
}

func (m *LeagueReputationEntry) Decode(r *gnet.Reader) error {
	m.Leagueid = r.I64()
	m.Reputation = r.Octets()
	return r.Err()
}

type LeagueSyncReputation struct {
	Category int8
	List     []LeagueReputationEntry
}

func (m *LeagueSyncReputation) Encode(w *gnet.Writer) {
	w.I8(m.Category)
	w.CompactUint(uint32(len(m.List)))
	for i := range m.List {
		m.List[i].Encode(w)
	}
}

func (m *LeagueSyncReputation) Decode(r *gnet.Reader) error {
	m.Category = r.I8()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.List = make([]LeagueReputationEntry, n)
	for i := range m.List {
		if err := m.List[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetAccountInviteInfo struct {
	Roleid    int64
	Accountid []byte
}

func (m *GetAccountInviteInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Accountid)
}

func (m *GetAccountInviteInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Accountid = r.Octets()
	return r.Err()
}

type AccountInviteEntry struct {
	Accountid []byte
	Time      int32
	Roleid    int64
	Status    int32
}

func (m *AccountInviteEntry) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I32(m.Time)
	w.I64(m.Roleid)
	w.I32(m.Status)
}

func (m *AccountInviteEntry) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Time = r.I32()
	m.Roleid = r.I64()
	m.Status = r.I32()
	return r.Err()
}

type GetAccountInviteInfoRe struct {
	Roleid     int64
	Invites    []AccountInviteEntry
	UclientSid uint32
}

func (m *GetAccountInviteInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.CompactUint(uint32(len(m.Invites)))
	for i := range m.Invites {
		m.Invites[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetAccountInviteInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Invites = make([]AccountInviteEntry, n)
	for i := range m.Invites {
		if err := m.Invites[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type SetOfflineTime struct {
	Roleid int64
	Time   int32
}

func (m *SetOfflineTime) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Time)
}

func (m *SetOfflineTime) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Time = r.I32()
	return r.Err()
}

type QueryRedPacketBrief struct {
	Roleid     int64
	PacketType uint8
}

func (m *QueryRedPacketBrief) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.PacketType)
}

func (m *QueryRedPacketBrief) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PacketType = r.U8()
	return r.Err()
}

type RedPacketBriefEntry struct {
	ID          uint32
	SenderID    int64
	SenderName  []byte
	TotalAmount int32
}

func (m *RedPacketBriefEntry) Encode(w *gnet.Writer) {
	w.U32(m.ID)
	w.I64(m.SenderID)
	w.Octets(m.SenderName)
	w.I32(m.TotalAmount)
}

func (m *RedPacketBriefEntry) Decode(r *gnet.Reader) error {
	m.ID = r.U32()
	m.SenderID = r.I64()
	m.SenderName = r.Octets()
	m.TotalAmount = r.I32()
	return r.Err()
}

type QueryRedPacketBriefRe struct {
	Roleid        int64
	RedpacketList []RedPacketBriefEntry
}

func (m *QueryRedPacketBriefRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.CompactUint(uint32(len(m.RedpacketList)))
	for i := range m.RedpacketList {
		m.RedpacketList[i].Encode(w)
	}
}

func (m *QueryRedPacketBriefRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.RedpacketList = make([]RedPacketBriefEntry, n)
	for i := range m.RedpacketList {
		if err := m.RedpacketList[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type DeleteRole struct {
	Roleid     int64
	UclientSid uint32
}

func (m *DeleteRole) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *DeleteRole) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type UndoDeleteRole = DeleteRole

type ChatBroadCast struct {
	Channel   uint8
	Emotion   uint8
	SrcVip    uint8
	SrcRoleid int64
	Msg       []byte
	Data      []byte
}

func (m *ChatBroadCast) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.SrcRoleid)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *ChatBroadCast) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.SrcRoleid = r.I64()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type PlayerChangeLine struct {
	Roleid     int64
	UclientSid uint32
	LineID     int32
	WorldPos   UCoordinate
	WorldTid   int32
	Reason     int32
}

func (m *PlayerChangeLine) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I32(m.LineID)
	m.WorldPos.Encode(w)
	w.I32(m.WorldTid)
	w.I32(m.Reason)
}

func (m *PlayerChangeLine) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.LineID = r.I32()
	if err := m.WorldPos.Decode(r); err != nil {
		return err
	}
	m.WorldTid = r.I32()
	m.Reason = r.I32()
	return r.Err()
}

type SyncRoleData struct {
	Roleid            int64
	Prof              uint8
	Branch            uint8
	Level             uint8
	VipLevel          uint8
	Contribution      uint32
	ContributionTotal uint32
	WorldTid          int32
	WorldType         int32
	ClickPunish       uint8
	Activity          int32
	ExtraInfo         []byte
}

func (m *SyncRoleData) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Prof)
	w.U8(m.Branch)
	w.U8(m.Level)
	w.U8(m.VipLevel)
	w.U32(m.Contribution)
	w.U32(m.ContributionTotal)
	w.I32(m.WorldTid)
	w.I32(m.WorldType)
	w.U8(m.ClickPunish)
	w.I32(m.Activity)
	w.Octets(m.ExtraInfo)
}

func (m *SyncRoleData) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Prof = r.U8()
	m.Branch = r.U8()
	m.Level = r.U8()
	m.VipLevel = r.U8()
	m.Contribution = r.U32()
	m.ContributionTotal = r.U32()
	m.WorldTid = r.I32()
	m.WorldType = r.I32()
	m.ClickPunish = r.U8()
	m.Activity = r.I32()
	m.ExtraInfo = r.Octets()
	return r.Err()
}

type GetSnapshotForTitleReq struct {
	TopTypeMask int32
}

func (m *GetSnapshotForTitleReq) Encode(w *gnet.Writer) { w.I32(m.TopTypeMask) }
func (m *GetSnapshotForTitleReq) Decode(r *gnet.Reader) error {
	m.TopTypeMask = r.I32()
	return r.Err()
}

type GetSnapshotForTitleRes struct {
	Tables  []TopTable
	Retcode int32
}

func (m *GetSnapshotForTitleRes) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Tables)))
	for i := range m.Tables {
		m.Tables[i].Encode(w)
	}
	w.I32(m.Retcode)
}

func (m *GetSnapshotForTitleRes) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Tables = make([]TopTable, n)
	for i := range m.Tables {
		if err := m.Tables[i].Decode(r); err != nil {
			return err
		}
	}
	m.Retcode = r.I32()
	return r.Err()
}

type WorldRegister struct {
	LineID               int32
	WorldType            int32
	WorldID              int32
	WorldTid             int32
	WorldPriority        int32
	PlayerCount          int32
	MaxPlayerCount       int32
	LinePlayerCount      int32
	LineMaxPlayerCount   int32
}

func (m *WorldRegister) Encode(w *gnet.Writer) {
	w.I32(m.LineID)
	w.I32(m.WorldType)
	w.I32(m.WorldID)
	w.I32(m.WorldTid)
	w.I32(m.WorldPriority)
	w.I32(m.PlayerCount)
	w.I32(m.MaxPlayerCount)
	w.I32(m.LinePlayerCount)
	w.I32(m.LineMaxPlayerCount)
}

func (m *WorldRegister) Decode(r *gnet.Reader) error {
	m.LineID = r.I32()
	m.WorldType = r.I32()
	m.WorldID = r.I32()
	m.WorldTid = r.I32()
	m.WorldPriority = r.I32()
	m.PlayerCount = r.I32()
	m.MaxPlayerCount = r.I32()
	m.LinePlayerCount = r.I32()
	m.LineMaxPlayerCount = r.I32()
	return r.Err()
}

type PlayerChangeWorld struct {
	Roleid          int64
	DstLineID       int32
	WorldTid        int32
	WorldPos        UCoordinate
	ForceChooseLine int8
}

func (m *PlayerChangeWorld) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.DstLineID)
	w.I32(m.WorldTid)
	m.WorldPos.Encode(w)
	w.I8(m.ForceChooseLine)
}

func (m *PlayerChangeWorld) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.DstLineID = r.I32()
	m.WorldTid = r.I32()
	if err := m.WorldPos.Decode(r); err != nil {
		return err
	}
	m.ForceChooseLine = r.I8()
	return r.Err()
}

type PlayerChangeWorldRe struct {
	Roleid   int64
	WorldTid int32
	WorldPos UCoordinate
}

func (m *PlayerChangeWorldRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.WorldTid)
	m.WorldPos.Encode(w)
}

func (m *PlayerChangeWorldRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.WorldTid = r.I32()
	return m.WorldPos.Decode(r)
}

type InstanceRoleInfo struct {
	Accountid      []byte
	Roleid         int64
	Name           []byte
	Level          uint8
	Prof           uint8
	Gender         uint8
	SrcClusterID   int32
	RandomRegister int8
}

func (m *InstanceRoleInfo) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.U8(m.Level)
	w.U8(m.Prof)
	w.U8(m.Gender)
	w.I32(m.SrcClusterID)
	w.I8(m.RandomRegister)
}

func (m *InstanceRoleInfo) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Level = r.U8()
	m.Prof = r.U8()
	m.Gender = r.U8()
	m.SrcClusterID = r.I32()
	m.RandomRegister = r.I8()
	return r.Err()
}

type InstanceCreateReq struct {
	From          uint8
	PlatformType  int32
	WorldType     int32
	TID           int32
	CreatorID     int64
	TeamID        int64
	RoleList      []InstanceRoleInfo
	TeamID2       int64
	RoleList2     []InstanceRoleInfo
	Param         []byte
	RealCreatorID int64
}

func (m *InstanceCreateReq) Encode(w *gnet.Writer) {
	w.U8(m.From)
	w.I32(m.PlatformType)
	w.I32(m.WorldType)
	w.I32(m.TID)
	w.I64(m.CreatorID)
	w.I64(m.TeamID)
	w.CompactUint(uint32(len(m.RoleList)))
	for i := range m.RoleList {
		m.RoleList[i].Encode(w)
	}
	w.I64(m.TeamID2)
	w.CompactUint(uint32(len(m.RoleList2)))
	for i := range m.RoleList2 {
		m.RoleList2[i].Encode(w)
	}
	w.Octets(m.Param)
	w.I64(m.RealCreatorID)
}

func (m *InstanceCreateReq) Decode(r *gnet.Reader) error {
	m.From = r.U8()
	m.PlatformType = r.I32()
	m.WorldType = r.I32()
	m.TID = r.I32()
	m.CreatorID = r.I64()
	m.TeamID = r.I64()
	n1 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.RoleList = make([]InstanceRoleInfo, n1)
	for i := range m.RoleList {
		if err := m.RoleList[i].Decode(r); err != nil {
			return err
		}
	}
	m.TeamID2 = r.I64()
	n2 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.RoleList2 = make([]InstanceRoleInfo, n2)
	for i := range m.RoleList2 {
		if err := m.RoleList2[i].Decode(r); err != nil {
			return err
		}
	}
	m.Param = r.Octets()
	m.RealCreatorID = r.I64()
	return r.Err()
}

type InstanceCreateRes struct {
	Retcode    int32
	InstanceID uint32
}

func (m *InstanceCreateRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U32(m.InstanceID)
}

func (m *InstanceCreateRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.InstanceID = r.U32()
	return r.Err()
}

type InstanceCreateRe struct {
	Retcode    int32
	TID        int32
	CreatorID  int64
	TeamID     int64
	LineID     int32
	InstanceID uint32
	NotifierID int64
}

func (m *InstanceCreateRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I32(m.TID)
	w.I64(m.CreatorID)
	w.I64(m.TeamID)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
	w.I64(m.NotifierID)
}

func (m *InstanceCreateRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.TID = r.I32()
	m.CreatorID = r.I64()
	m.TeamID = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	m.NotifierID = r.I64()
	return r.Err()
}

type InstanceEnter struct {
	Roleid     int64
	TeamID     int64
	LineID     int32
	InstanceID uint32
	TID        int32
}

func (m *InstanceEnter) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TeamID)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
	w.I32(m.TID)
}

func (m *InstanceEnter) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TeamID = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	m.TID = r.I32()
	return r.Err()
}

type InstanceEnterRe struct {
	Retcode int32
	Roleid  int64
	TID     int32
}

func (m *InstanceEnterRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.TID)
}

func (m *InstanceEnterRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.TID = r.I32()
	return r.Err()
}

type InstanceCreateRequest struct {
	From          uint8
	PlatformType  int32
	WorldType     int32
	TID           int32
	Roleid        int64
	TeamID        int64
	RoleList      []InstanceRoleInfo
	TeamID2       int64
	RoleList2     []InstanceRoleInfo
	Param         []byte
	RealCreatorID int64
}

func (m *InstanceCreateRequest) Encode(w *gnet.Writer) {
	w.U8(m.From)
	w.I32(m.PlatformType)
	w.I32(m.WorldType)
	w.I32(m.TID)
	w.I64(m.Roleid)
	w.I64(m.TeamID)
	w.CompactUint(uint32(len(m.RoleList)))
	for i := range m.RoleList {
		m.RoleList[i].Encode(w)
	}
	w.I64(m.TeamID2)
	w.CompactUint(uint32(len(m.RoleList2)))
	for i := range m.RoleList2 {
		m.RoleList2[i].Encode(w)
	}
	w.Octets(m.Param)
	w.I64(m.RealCreatorID)
}

func (m *InstanceCreateRequest) Decode(r *gnet.Reader) error {
	m.From = r.U8()
	m.PlatformType = r.I32()
	m.WorldType = r.I32()
	m.TID = r.I32()
	m.Roleid = r.I64()
	m.TeamID = r.I64()
	n1 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.RoleList = make([]InstanceRoleInfo, n1)
	for i := range m.RoleList {
		if err := m.RoleList[i].Decode(r); err != nil {
			return err
		}
	}
	m.TeamID2 = r.I64()
	n2 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.RoleList2 = make([]InstanceRoleInfo, n2)
	for i := range m.RoleList2 {
		if err := m.RoleList2[i].Decode(r); err != nil {
			return err
		}
	}
	m.Param = r.Octets()
	m.RealCreatorID = r.I64()
	return r.Err()
}

type InstanceLeave struct {
	Roleid       int64
	TeamID       int64
	LineID       int32
	InstanceID   uint32
	TargetLineID int32
	WorldTid     int32
	Posx         float32
	Posy         float32
	Posz         float32
}

func (m *InstanceLeave) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TeamID)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
	w.I32(m.TargetLineID)
	w.I32(m.WorldTid)
	w.F32(m.Posx)
	w.F32(m.Posy)
	w.F32(m.Posz)
}

func (m *InstanceLeave) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TeamID = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	m.TargetLineID = r.I32()
	m.WorldTid = r.I32()
	m.Posx = r.F32()
	m.Posy = r.F32()
	m.Posz = r.F32()
	return r.Err()
}

type InstanceDestroy struct {
	LineID     int32
	InstanceID uint32
}

func (m *InstanceDestroy) Encode(w *gnet.Writer) {
	w.I32(m.LineID)
	w.U32(m.InstanceID)
}

func (m *InstanceDestroy) Decode(r *gnet.Reader) error {
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	return r.Err()
}

type InstanceStatusSync struct {
	LineID     int32
	InstanceID uint32
	Status     uint8
}

func (m *InstanceStatusSync) Encode(w *gnet.Writer) {
	w.I32(m.LineID)
	w.U32(m.InstanceID)
	w.U8(m.Status)
}

func (m *InstanceStatusSync) Decode(r *gnet.Reader) error {
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	m.Status = r.U8()
	return r.Err()
}

type GetGameConfig struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetGameConfig) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetGameConfig) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetGameConfigRe struct {
	Result     int32
	Roleid     int64
	GameConfig []byte
	UclientSid uint32
}

func (m *GetGameConfigRe) Encode(w *gnet.Writer) {
	w.I32(m.Result)
	w.I64(m.Roleid)
	w.Octets(m.GameConfig)
	w.U32(m.UclientSid)
}

func (m *GetGameConfigRe) Decode(r *gnet.Reader) error {
	m.Result = r.I32()
	m.Roleid = r.I64()
	m.GameConfig = r.Octets()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetMailAndFriend struct {
	Roleid     int64
	FriendVer  int32
	UclientSid uint32
}

func (m *GetMailAndFriend) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.FriendVer)
	w.U32(m.UclientSid)
}

func (m *GetMailAndFriend) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.FriendVer = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetMailAndFriendRe struct {
	Retcode         int32
	Roleid          int64
	FriendVer       int32
	UnreadMailCount int32
	TempFriendCount int32
	BlackCount      int32
	Friends         []FriendInfo
	Messages        []MessageInfo
	UclientSid      uint32
}

func (m *GetMailAndFriendRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.FriendVer)
	w.I32(m.UnreadMailCount)
	w.I32(m.TempFriendCount)
	w.I32(m.BlackCount)
	w.CompactUint(uint32(len(m.Friends)))
	for i := range m.Friends {
		m.Friends[i].Encode(w)
	}
	w.CompactUint(uint32(len(m.Messages)))
	for i := range m.Messages {
		m.Messages[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetMailAndFriendRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.FriendVer = r.I32()
	m.UnreadMailCount = r.I32()
	m.TempFriendCount = r.I32()
	m.BlackCount = r.I32()
	n1 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Friends = make([]FriendInfo, n1)
	for i := range m.Friends {
		if err := m.Friends[i].Decode(r); err != nil {
			return err
		}
	}
	n2 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Messages = make([]MessageInfo, n2)
	for i := range m.Messages {
		if err := m.Messages[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type QueryNewNotify struct {
	Roleid     int64
	UclientSid uint32
}

func (m *QueryNewNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *QueryNewNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type QueryNewNotifyRe struct {
	Roleid     int64
	Flag       int32
	UclientSid uint32
}

func (m *QueryNewNotifyRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Flag)
	w.U32(m.UclientSid)
}

func (m *QueryNewNotifyRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flag = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetIntimeTop struct {
	Roleid     int64
	TID        int32
	PageID     int32
	UclientSid uint32
}

func (m *GetIntimeTop) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.TID)
	w.I32(m.PageID)
	w.U32(m.UclientSid)
}

func (m *GetIntimeTop) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TID = r.I32()
	m.PageID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type IntimeTopItem struct {
	Roleid   int64
	Name     []byte
	OldRank  int32
	Prof     uint8
	Gender   uint8
	Value    int64
	Value2   int64
	VipLevel uint8
	Show1    int64
	Show2    int64
	Extdata  []byte
}

func (m *IntimeTopItem) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.I32(m.OldRank)
	w.U8(m.Prof)
	w.U8(m.Gender)
	w.I64(m.Value)
	w.I64(m.Value2)
	w.U8(m.VipLevel)
	w.I64(m.Show1)
	w.I64(m.Show2)
	w.Octets(m.Extdata)
}

func (m *IntimeTopItem) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.OldRank = r.I32()
	m.Prof = r.U8()
	m.Gender = r.U8()
	m.Value = r.I64()
	m.Value2 = r.I64()
	m.VipLevel = r.U8()
	m.Show1 = r.I64()
	m.Show2 = r.I64()
	m.Extdata = r.Octets()
	return r.Err()
}

type GetIntimeTopRe struct {
	Items      []IntimeTopItem
	TID        int32
	SelfRank   int32
	UclientSid uint32
	MaxSize    int32
	PageID     int32
}

func (m *GetIntimeTopRe) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Items)))
	for i := range m.Items {
		m.Items[i].Encode(w)
	}
	w.I32(m.TID)
	w.I32(m.SelfRank)
	w.U32(m.UclientSid)
	w.I32(m.MaxSize)
	w.I32(m.PageID)
}

func (m *GetIntimeTopRe) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Items = make([]IntimeTopItem, n)
	for i := range m.Items {
		if err := m.Items[i].Decode(r); err != nil {
			return err
		}
	}
	m.TID = r.I32()
	m.SelfRank = r.I32()
	m.UclientSid = r.U32()
	m.MaxSize = r.I32()
	m.PageID = r.I32()
	return r.Err()
}

type GetLeagueActivity struct {
	Roleid       int64
	UclientSid   uint32
	ActivityType uint8
}

func (m *GetLeagueActivity) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.ActivityType)
}

func (m *GetLeagueActivity) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ActivityType = r.U8()
	return r.Err()
}

type GetLeagueActivityRe struct {
	Retcode      int32
	Roleid       int64
	UclientSid   uint32
	ActivityType uint8
	LineID       uint32
	MapID        uint32
	PosX         float32
	PosY         float32
	PosZ         float32
	OpenState    uint8
}

func (m *GetLeagueActivityRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.ActivityType)
	w.U32(m.LineID)
	w.U32(m.MapID)
	w.F32(m.PosX)
	w.F32(m.PosY)
	w.F32(m.PosZ)
	w.U8(m.OpenState)
}

func (m *GetLeagueActivityRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ActivityType = r.U8()
	m.LineID = r.U32()
	m.MapID = r.U32()
	m.PosX = r.F32()
	m.PosY = r.F32()
	m.PosZ = r.F32()
	m.OpenState = r.U8()
	return r.Err()
}

type GetAllMapOwnerLeague struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetAllMapOwnerLeague) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetAllMapOwnerLeague) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type MapOwnerLeagueInfo struct {
	MapTid     uint32
	LeagueID   int64
	LeagueName []byte
}

func (m *MapOwnerLeagueInfo) Encode(w *gnet.Writer) {
	w.U32(m.MapTid)
	w.I64(m.LeagueID)
	w.Octets(m.LeagueName)
}

func (m *MapOwnerLeagueInfo) Decode(r *gnet.Reader) error {
	m.MapTid = r.U32()
	m.LeagueID = r.I64()
	m.LeagueName = r.Octets()
	return r.Err()
}

type GetAllMapOwnerLeagueRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	OwnerInfos []MapOwnerLeagueInfo
}

func (m *GetAllMapOwnerLeagueRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.OwnerInfos)))
	for i := range m.OwnerInfos {
		m.OwnerInfos[i].Encode(w)
	}
}

func (m *GetAllMapOwnerLeagueRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.OwnerInfos = make([]MapOwnerLeagueInfo, n)
	for i := range m.OwnerInfos {
		if err := m.OwnerInfos[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetLeagueActivityCfg struct {
	Roleid     int64
	UclientSid uint32
	ActType    uint32
}

func (m *GetLeagueActivityCfg) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.ActType)
}

func (m *GetLeagueActivityCfg) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ActType = r.U32()
	return r.Err()
}

type GetLeagueActivityCfgRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
	ActType    uint32
	RemainTime int32
}

func (m *GetLeagueActivityCfgRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.ActType)
	w.I32(m.RemainTime)
}

func (m *GetLeagueActivityCfgRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ActType = r.U32()
	m.RemainTime = r.I32()
	return r.Err()
}

type LeagueGet = GetGameConfig

type LeagueGetRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	LeagueInfo LeagueInfo
}

func (m *LeagueGetRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.LeagueInfo.Encode(w)
}

func (m *LeagueGetRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.LeagueInfo.Decode(r)
}

type VDataEndSync struct {
	TID     uint32
	Retcode int32
	Roleid  int64
	Vdata   VitalRoleData
}

func (m *VDataEndSync) Encode(w *gnet.Writer) {
	w.U32(m.TID)
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	m.Vdata.Encode(w)
}

func (m *VDataEndSync) Decode(r *gnet.Reader) error {
	m.TID = r.U32()
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type RenameRole struct {
	Roleid       int64
	NewName      []byte
	Cash         int32
	ItemTid      int32
	ItemLocation int32
	RandomName   int8
	Vdata        VitalRoleData
}

func (m *RenameRole) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.NewName)
	w.I32(m.Cash)
	w.I32(m.ItemTid)
	w.I32(m.ItemLocation)
	w.I8(m.RandomName)
	m.Vdata.Encode(w)
}

func (m *RenameRole) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.NewName = r.Octets()
	m.Cash = r.I32()
	m.ItemTid = r.I32()
	m.ItemLocation = r.I32()
	m.RandomName = r.I8()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type RenameRoleRe struct {
	Retcode    int32
	Roleid     int64
	NewName    []byte
	UclientSid uint32
}

func (m *RenameRoleRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.Octets(m.NewName)
	w.U32(m.UclientSid)
}

func (m *RenameRoleRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.NewName = r.Octets()
	m.UclientSid = r.U32()
	return r.Err()
}

type SyncRenameRoleInfo struct {
	Roleid     int64
	OldName    []byte
	NewName    []byte
	RenameTime uint16
	CostCash   int32
}

func (m *SyncRenameRoleInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.OldName)
	w.Octets(m.NewName)
	w.U16(m.RenameTime)
	w.I32(m.CostCash)
}

func (m *SyncRenameRoleInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.OldName = r.Octets()
	m.NewName = r.Octets()
	m.RenameTime = r.U16()
	m.CostCash = r.I32()
	return r.Err()
}

type GetRandomRoleName struct {
	Roleid     int64
	Gender     uint8
	UclientSid uint32
}

func (m *GetRandomRoleName) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Gender)
	w.U32(m.UclientSid)
}

func (m *GetRandomRoleName) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Gender = r.U8()
	m.UclientSid = r.U32()
	return r.Err()
}

type RandomRoleName struct {
	Name []byte
}

func (m *RandomRoleName) Encode(w *gnet.Writer) {
	w.Octets(m.Name)
}

func (m *RandomRoleName) Decode(r *gnet.Reader) error {
	m.Name = r.Octets()
	return r.Err()
}

type GetRandomRoleNameRe struct {
	Names      []RandomRoleName
	UclientSid uint32
}

func (m *GetRandomRoleNameRe) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.Names)))
	for i := range m.Names {
		m.Names[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetRandomRoleNameRe) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Names = make([]RandomRoleName, n)
	for i := range m.Names {
		if err := m.Names[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type CommonCommand struct {
	Cmd   int32
	P1_64 int64
	P2_64 int64
	P1    int32
	P2    int32
	Data  []byte
}

func (m *CommonCommand) Encode(w *gnet.Writer) {
	w.I32(m.Cmd)
	w.I64(m.P1_64)
	w.I64(m.P2_64)
	w.I32(m.P1)
	w.I32(m.P2)
	w.Octets(m.Data)
}

func (m *CommonCommand) Decode(r *gnet.Reader) error {
	m.Cmd = r.I32()
	m.P1_64 = r.I64()
	m.P2_64 = r.I64()
	m.P1 = r.I32()
	m.P2 = r.I32()
	m.Data = r.Octets()
	return r.Err()
}

type PlatformMemberInfo struct {
	Accountid      []byte
	Roleid         int64
	Name           []byte
	Level          uint8
	Prof           uint8
	Gender         uint8
	Score          int32
	GateSid        uint32
	UclientSid     uint32
	ClusterID      int32
	RandomRegister int8
}

func (m *PlatformMemberInfo) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.U8(m.Level)
	w.U8(m.Prof)
	w.U8(m.Gender)
	w.I32(m.Score)
	w.U32(m.GateSid)
	w.U32(m.UclientSid)
	w.I32(m.ClusterID)
	w.I8(m.RandomRegister)
}

func (m *PlatformMemberInfo) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Level = r.U8()
	m.Prof = r.U8()
	m.Gender = r.U8()
	m.Score = r.I32()
	m.GateSid = r.U32()
	m.UclientSid = r.U32()
	m.ClusterID = r.I32()
	m.RandomRegister = r.I8()
	return r.Err()
}

type PlatformRegister struct {
	Roleid         int64
	PlatformType   int32
	TID            int32
	PoolID         int32
	TeamID         int64
	ClusterID      int32
	RandomRegister int8
	UclientSid     uint32
	MemberList     []PlatformMemberInfo
}

func (m *PlatformRegister) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.I64(m.TeamID)
	w.I32(m.ClusterID)
	w.I8(m.RandomRegister)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.MemberList)))
	for i := range m.MemberList {
		m.MemberList[i].Encode(w)
	}
}

func (m *PlatformRegister) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.TeamID = r.I64()
	m.ClusterID = r.I32()
	m.RandomRegister = r.I8()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.MemberList = make([]PlatformMemberInfo, n)
	for i := range m.MemberList {
		if err := m.MemberList[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type PlatformRegisterRe struct {
	Retcode        int32
	Roleid         int64
	PlatformType   int32
	TID            int32
	PoolID         int32
	TeamID         int64
	ErrRole        int64
	ClusterID      int32
	RandomRegister int8
	UclientSid     uint32
	MemberList     []PlatformMemberInfo
}

func (m *PlatformRegisterRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.I64(m.TeamID)
	w.I64(m.ErrRole)
	w.I32(m.ClusterID)
	w.I8(m.RandomRegister)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.MemberList)))
	for i := range m.MemberList {
		m.MemberList[i].Encode(w)
	}
}

func (m *PlatformRegisterRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.TeamID = r.I64()
	m.ErrRole = r.I64()
	m.ClusterID = r.I32()
	m.RandomRegister = r.I8()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.MemberList = make([]PlatformMemberInfo, n)
	for i := range m.MemberList {
		if err := m.MemberList[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type PlatformCancel struct {
	Roleid       int64
	PlatformType int32
	TID          int32
	UclientSid   uint32
}

func (m *PlatformCancel) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.U32(m.UclientSid)
}

func (m *PlatformCancel) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlatformCancelRe struct {
	Retcode      int32
	Roleid       int64
	PlatformType int32
	TID          int32
	PoolID       int32
	GateSid      uint32
	UclientSid   uint32
}

func (m *PlatformCancelRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.U32(m.GateSid)
	w.U32(m.UclientSid)
}

func (m *PlatformCancelRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.GateSid = r.U32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlatformRegisterInfo struct {
	Roleid       int64
	PlatformType int32
	UclientSid   uint32
}

func (m *PlatformRegisterInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.U32(m.UclientSid)
}

func (m *PlatformRegisterInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type RegisterInfo struct {
	TID    int32
	TeamID int64
}

func (m *RegisterInfo) Encode(w *gnet.Writer) {
	w.I32(m.TID)
	w.I64(m.TeamID)
}

func (m *RegisterInfo) Decode(r *gnet.Reader) error {
	m.TID = r.I32()
	m.TeamID = r.I64()
	return r.Err()
}

type PlatformRegisterInfoRe struct {
	Roleid       int64
	PlatformType int32
	InfoList     []RegisterInfo
	UclientSid   uint32
}

func (m *PlatformRegisterInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.CompactUint(uint32(len(m.InfoList)))
	for i := range m.InfoList {
		m.InfoList[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *PlatformRegisterInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.InfoList = make([]RegisterInfo, n)
	for i := range m.InfoList {
		if err := m.InfoList[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}





type GPlayerCreateLeague struct {
	Roleid     int64
	UclientSid uint32
	CostType   uint8
	LeagueName []byte
	Vdata      VitalRoleData
}

func (m *GPlayerCreateLeague) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.CostType)
	w.Octets(m.LeagueName)
	m.Vdata.Encode(w)
}

func (m *GPlayerCreateLeague) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.CostType = r.U8()
	m.LeagueName = r.Octets()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type CreateLeagueRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	LeagueInfo LeagueInfo
}

func (m *CreateLeagueRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.LeagueInfo.Encode(w)
}

func (m *CreateLeagueRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.LeagueInfo.Decode(r)
}

type LeagueSync struct {
	Roleid      int64
	LeagueId    int64
	Rank        uint8
	LeagueLevel uint8
	Param       uint32
}

func (m *LeagueSync) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.LeagueId)
	w.U8(m.Rank)
	w.U8(m.LeagueLevel)
	w.U32(m.Param)
}

func (m *LeagueSync) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.LeagueId = r.I64()
	m.Rank = r.U8()
	m.LeagueLevel = r.U8()
	m.Param = r.U32()
	return r.Err()
}

type SyncCreateLeagueInfo struct {
	Roleid   int64
	CostCash int32
}

func (m *SyncCreateLeagueInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.CostCash)
}

func (m *SyncCreateLeagueInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.CostCash = r.I32()
	return r.Err()
}

type GetLeagueBasicInfoList struct {
	Roleid     int64
	UclientSid uint32
	PageNum    uint32
}

func (m *GetLeagueBasicInfoList) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.PageNum)
}

func (m *GetLeagueBasicInfoList) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.PageNum = r.U32()
	return r.Err()
}

type LeagueBasicInfo struct {
	LeagueId     int64
	LeagueName   []byte
	ChairmanName []byte
	Level        uint16
	MemberNum    uint16
	Development  uint32
	Status       uint32
	CampId       uint8
}

func (m *LeagueBasicInfo) Encode(w *gnet.Writer) {
	w.I64(m.LeagueId)
	w.Octets(m.LeagueName)
	w.Octets(m.ChairmanName)
	w.U16(m.Level)
	w.U16(m.MemberNum)
	w.U32(m.Development)
	w.U32(m.Status)
	w.U8(m.CampId)
}

func (m *LeagueBasicInfo) Decode(r *gnet.Reader) error {
	m.LeagueId = r.I64()
	m.LeagueName = r.Octets()
	m.ChairmanName = r.Octets()
	m.Level = r.U16()
	m.MemberNum = r.U16()
	m.Development = r.U32()
	m.Status = r.U32()
	m.CampId = r.U8()
	return r.Err()
}

type GetLeagueBasicInfoListRe struct {
	Roleid     int64
	UclientSid uint32
	PageNum    uint32
	PageTotal  uint32
	Leagues    []LeagueBasicInfo
}

func (m *GetLeagueBasicInfoListRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.PageNum)
	w.U32(m.PageTotal)
	w.CompactUint(uint32(len(m.Leagues)))
	for i := range m.Leagues {
		m.Leagues[i].Encode(w)
	}
}

func (m *GetLeagueBasicInfoListRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.PageNum = r.U32()
	m.PageTotal = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Leagues = make([]LeagueBasicInfo, n)
	for i := range m.Leagues {
		if err := m.Leagues[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetSpreadInfo struct {
	Roleid int64
}

func (m *GetSpreadInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *GetSpreadInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type SpreadMemberInfo struct {
	Roleid      int64
	Name        []byte
	Level       uint8
	VipLevel    uint32
	Timeout     uint32
	AwardStatus uint64
	Prof        uint8
	Gender      uint8
}

func (m *SpreadMemberInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.U8(m.Level)
	w.U32(m.VipLevel)
	w.U32(m.Timeout)
	w.U64(m.AwardStatus)
	w.U8(m.Prof)
	w.U8(m.Gender)
}

func (m *SpreadMemberInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Level = r.U8()
	m.VipLevel = r.U32()
	m.Timeout = r.U32()
	m.AwardStatus = r.U64()
	m.Prof = r.U8()
	m.Gender = r.U8()
	return r.Err()
}

type SpreadInfo struct {
	Leader            SpreadMemberInfo
	Followers         []SpreadMemberInfo
	FollowersCapacity uint8
}

func (m *SpreadInfo) Encode(w *gnet.Writer) {
	m.Leader.Encode(w)
	w.CompactUint(uint32(len(m.Followers)))
	for i := range m.Followers {
		m.Followers[i].Encode(w)
	}
	w.U8(m.FollowersCapacity)
}

func (m *SpreadInfo) Decode(r *gnet.Reader) error {
	if err := m.Leader.Decode(r); err != nil {
		return err
	}
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Followers = make([]SpreadMemberInfo, n)
	for i := range m.Followers {
		if err := m.Followers[i].Decode(r); err != nil {
			return err
		}
	}
	m.FollowersCapacity = r.U8()
	return r.Err()
}

type GetSpreadInfoRe struct {
	Retcode       int32
	Info          SpreadInfo
	UclientSid    uint32
	OnlineMembers []int64
}

func (m *GetSpreadInfoRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	m.Info.Encode(w)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.OnlineMembers)))
	for _, id := range m.OnlineMembers {
		w.I64(id)
	}
}

func (m *GetSpreadInfoRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	if err := m.Info.Decode(r); err != nil {
		return err
	}
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.OnlineMembers = make([]int64, n)
	for i := range m.OnlineMembers {
		m.OnlineMembers[i] = r.I64()
	}
	return r.Err()
}

type LeagueBriefInfo struct {
	LeagueId   int64
	LeagueName []byte
	Level      uint16
	Status     uint32
}

func (m *LeagueBriefInfo) Encode(w *gnet.Writer) {
	w.I64(m.LeagueId)
	w.Octets(m.LeagueName)
	w.U16(m.Level)
	w.U32(m.Status)
}

func (m *LeagueBriefInfo) Decode(r *gnet.Reader) error {
	m.LeagueId = r.I64()
	m.LeagueName = r.Octets()
	m.Level = r.U16()
	m.Status = r.U32()
	return r.Err()
}

type GetLeagueBriefInfo struct {
	Roleid     int64
	UclientSid uint32
	LeagueId   int64
}

func (m *GetLeagueBriefInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.LeagueId)
}

func (m *GetLeagueBriefInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.LeagueId = r.I64()
	return r.Err()
}

type GetLeagueBriefInfoRe struct {
	Roleid     int64
	UclientSid uint32
	LeagueInfo LeagueBriefInfo
}

func (m *GetLeagueBriefInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.LeagueInfo.Encode(w)
}

func (m *GetLeagueBriefInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.LeagueInfo.Decode(r)
}

type GetLeagueMemberInfo struct {
	Roleid     int64
	UclientSid uint32
	Page       uint32
}

func (m *GetLeagueMemberInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Page)
}

func (m *GetLeagueMemberInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Page = r.U32()
	return r.Err()
}

type GetLeagueMemberInfoRe struct {
	Roleid     int64
	UclientSid uint32
	Page       uint32
	PageTotal  uint32
	Members    []LeagueMemberInfo
}

func (m *GetLeagueMemberInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Page)
	w.U32(m.PageTotal)
	w.CompactUint(uint32(len(m.Members)))
	for i := range m.Members {
		m.Members[i].Encode(w)
	}
}

func (m *GetLeagueMemberInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Page = r.U32()
	m.PageTotal = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Members = make([]LeagueMemberInfo, n)
	for i := range m.Members {
		if err := m.Members[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetLeagueApplyList = GetLeagueBasicInfoList

type GetLeagueApplyListRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	PageNum    uint32
	PageTotal  uint32
	ApplyInfos []LeagueApplyInfo
}

func (m *GetLeagueApplyListRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.PageNum)
	w.U32(m.PageTotal)
	w.CompactUint(uint32(len(m.ApplyInfos)))
	for i := range m.ApplyInfos {
		m.ApplyInfos[i].Encode(w)
	}
}

func (m *GetLeagueApplyListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.PageNum = r.U32()
	m.PageTotal = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.ApplyInfos = make([]LeagueApplyInfo, n)
	for i := range m.ApplyInfos {
		if err := m.ApplyInfos[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type LeagueSimpleReq struct {
	Roleid     int64
	UclientSid uint32
}

func (m *LeagueSimpleReq) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *LeagueSimpleReq) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type LeagueSimpleRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
}

func (m *LeagueSimpleRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *LeagueSimpleRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type LeagueTargetReq struct {
	Roleid         int64
	UclientSid     uint32
	TargetPlayerId int64
}

func (m *LeagueTargetReq) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.TargetPlayerId)
}

func (m *LeagueTargetReq) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.TargetPlayerId = r.I64()
	return r.Err()
}

type LeagueTargetRe struct {
	Retcode        uint32
	Roleid         int64
	UclientSid     uint32
	TargetPlayerId int64
}

func (m *LeagueTargetRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.TargetPlayerId)
}

func (m *LeagueTargetRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.TargetPlayerId = r.I64()
	return r.Err()
}

type ApplyJoinLeague = GetLeagueBriefInfo

type ApplyJoinLeagueRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	LeagueId   int64
}

func (m *ApplyJoinLeagueRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.LeagueId)
}

func (m *ApplyJoinLeagueRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.LeagueId = r.I64()
	return r.Err()
}

type LeagueAuditApply struct {
	Roleid        int64
	UclientSid    uint32
	ApplyPlayerId int64
	BAgree        uint8
}

func (m *LeagueAuditApply) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.ApplyPlayerId)
	w.U8(m.BAgree)
}

func (m *LeagueAuditApply) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ApplyPlayerId = r.I64()
	m.BAgree = r.U8()
	return r.Err()
}

type LeagueAuditApplyRe struct {
	Retcode       uint32
	Roleid        int64
	UclientSid    uint32
	ApplyPlayerId int64
	BAgree        uint8
}

func (m *LeagueAuditApplyRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.ApplyPlayerId)
	w.U8(m.BAgree)
}

func (m *LeagueAuditApplyRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.ApplyPlayerId = r.I64()
	m.BAgree = r.U8()
	return r.Err()
}

type LeagueCommission struct {
	Roleid         int64
	UclientSid     uint32
	TargetPlayerId int64
	Caste          uint8
}

func (m *LeagueCommission) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.TargetPlayerId)
	w.U8(m.Caste)
}

func (m *LeagueCommission) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.TargetPlayerId = r.I64()
	m.Caste = r.U8()
	return r.Err()
}

type LeagueCommissionRe struct {
	Retcode        uint32
	Roleid         int64
	UclientSid     uint32
	TargetPlayerId int64
	Caste          uint8
}

func (m *LeagueCommissionRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.TargetPlayerId)
	w.U8(m.Caste)
}

func (m *LeagueCommissionRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.TargetPlayerId = r.I64()
	m.Caste = r.U8()
	return r.Err()
}

type LeagueModifyRights struct {
	Roleid     int64
	UclientSid uint32
	Rights     []LeagueRightsInfo
}

func (m *LeagueModifyRights) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.Rights)))
	for i := range m.Rights {
		m.Rights[i].Encode(w)
	}
}

func (m *LeagueModifyRights) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Rights = make([]LeagueRightsInfo, n)
	for i := range m.Rights {
		if err := m.Rights[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type LeagueModifyRightsRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	Rights     []LeagueRightsInfo
}

func (m *LeagueModifyRightsRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.Rights)))
	for i := range m.Rights {
		m.Rights[i].Encode(w)
	}
}

func (m *LeagueModifyRightsRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	m.Rights = make([]LeagueRightsInfo, n)
	for i := range m.Rights {
		if err := m.Rights[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type LeagueModifyCasteName struct {
	Roleid     int64
	UclientSid uint32
	Caste      uint8
	CasteName  []byte
}

func (m *LeagueModifyCasteName) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.Caste)
	w.Octets(m.CasteName)
}

func (m *LeagueModifyCasteName) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Caste = r.U8()
	m.CasteName = r.Octets()
	return r.Err()
}

type AgreeJoinLeague struct {
	Roleid     int64
	UclientSid uint32
	LeagueId   int64
	InviterId  int64
	Agree      uint8
}

func (m *AgreeJoinLeague) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.LeagueId)
	w.I64(m.InviterId)
	w.U8(m.Agree)
}

func (m *AgreeJoinLeague) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.LeagueId = r.I64()
	m.InviterId = r.I64()
	m.Agree = r.U8()
	return r.Err()
}

type AgreeJoinLeagueRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	Agree      uint8
}

func (m *AgreeJoinLeagueRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.Agree)
}

func (m *AgreeJoinLeagueRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Agree = r.U8()
	return r.Err()
}

type GLeagueSync struct {
	Roleid       int64
	LeagueId     int64
	Contribution uint32
}

func (m *GLeagueSync) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.LeagueId)
	w.U32(m.Contribution)
}

func (m *GLeagueSync) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.LeagueId = r.I64()
	m.Contribution = r.U32()
	return r.Err()
}

type JoinLeagueResult struct {
	Roleid     int64
	UclientSid uint32
	BAgree     uint8
}

func (m *JoinLeagueResult) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.BAgree)
}

func (m *JoinLeagueResult) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.BAgree = r.U8()
	return r.Err()
}

type NotifyLeagueInvite struct {
	Roleid        int64
	UclientSid    uint32
	InviterId     int64
	InviterName   []byte
	InviterLevel  uint8
	InviterProf   uint8
	InviterGender uint8
	LeagueId      int64
	LeagueName    []byte
}

func (m *NotifyLeagueInvite) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.InviterId)
	w.Octets(m.InviterName)
	w.U8(m.InviterLevel)
	w.U8(m.InviterProf)
	w.U8(m.InviterGender)
	w.I64(m.LeagueId)
	w.Octets(m.LeagueName)
}

func (m *NotifyLeagueInvite) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.InviterId = r.I64()
	m.InviterName = r.Octets()
	m.InviterLevel = r.U8()
	m.InviterProf = r.U8()
	m.InviterGender = r.U8()
	m.LeagueId = r.I64()
	m.LeagueName = r.Octets()
	return r.Err()
}

type LeagueAddMember struct {
	Roleid     int64
	UclientSid uint32
	MemberInfo LeagueMemberInfo
}

func (m *LeagueAddMember) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.MemberInfo.Encode(w)
}

func (m *LeagueAddMember) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.MemberInfo.Decode(r)
}

type LeagueMemberChangeInfo struct {
	Roleid            int64
	Level             uint16
	OfflineTime       int64
	Caste             uint8
	Status            uint32
	Contribution      uint32
	ContributionTotal uint32
}

func (m *LeagueMemberChangeInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U16(m.Level)
	w.I64(m.OfflineTime)
	w.U8(m.Caste)
	w.U32(m.Status)
	w.U32(m.Contribution)
	w.U32(m.ContributionTotal)
}

func (m *LeagueMemberChangeInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Level = r.U16()
	m.OfflineTime = r.I64()
	m.Caste = r.U8()
	m.Status = r.U32()
	m.Contribution = r.U32()
	m.ContributionTotal = r.U32()
	return r.Err()
}

type LeagueSyncMember struct {
	Roleid           int64
	UclientSid       uint32
	MemberChangeInfo LeagueMemberChangeInfo
}

func (m *LeagueSyncMember) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.MemberChangeInfo.Encode(w)
}

func (m *LeagueSyncMember) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return m.MemberChangeInfo.Decode(r)
}

type ModifyLeagueAnnounce struct {
	Roleid         int64
	UclientSid     uint32
	LeagueAnnounce []byte
}

func (m *ModifyLeagueAnnounce) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.Octets(m.LeagueAnnounce)
}

func (m *ModifyLeagueAnnounce) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.LeagueAnnounce = r.Octets()
	return r.Err()
}

type GLeagueModifyReputation struct {
	LeagueId        int64
	ReputationId    int32
	ReputationValue int32
	Category        int8
	Setted          int8
}

func (m *GLeagueModifyReputation) Encode(w *gnet.Writer) {
	w.I64(m.LeagueId)
	w.I32(m.ReputationId)
	w.I32(m.ReputationValue)
	w.I8(m.Category)
	w.I8(m.Setted)
}

func (m *GLeagueModifyReputation) Decode(r *gnet.Reader) error {
	m.LeagueId = r.I64()
	m.ReputationId = r.I32()
	m.ReputationValue = r.I32()
	m.Category = r.I8()
	m.Setted = r.I8()
	return r.Err()
}

type LeagueReputationNotify struct {
	LeagueId   int64
	Category   int8
	Reputation []byte
}

func (m *LeagueReputationNotify) Encode(w *gnet.Writer) {
	w.I64(m.LeagueId)
	w.I8(m.Category)
	w.Octets(m.Reputation)
}

func (m *LeagueReputationNotify) Decode(r *gnet.Reader) error {
	m.LeagueId = r.I64()
	m.Category = r.I8()
	m.Reputation = r.Octets()
	return r.Err()
}

type SetAutoJoinLeagueCfg struct {
	Roleid         int64
	UclientSid     uint32
	AutoJoinSwitch uint8
	LevelMin       uint8
}

func (m *SetAutoJoinLeagueCfg) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.AutoJoinSwitch)
	w.U8(m.LevelMin)
}

func (m *SetAutoJoinLeagueCfg) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AutoJoinSwitch = r.U8()
	m.LevelMin = r.U8()
	return r.Err()
}

type SetAutoJoinLeagueCfgRe struct {
	Retcode        int32
	Roleid         int64
	UclientSid     uint32
	AutoJoinSwitch uint8
	LevelMin       uint8
}

func (m *SetAutoJoinLeagueCfgRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.AutoJoinSwitch)
	w.U8(m.LevelMin)
}

func (m *SetAutoJoinLeagueCfgRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AutoJoinSwitch = r.U8()
	m.LevelMin = r.U8()
	return r.Err()
}

type LeagueChat struct {
	Channel  uint8
	Emotion  uint8
	SrcVip   uint8
	Roleid   int64
	LeagueId int64
	Msg      []byte
	Data     []byte
}

func (m *LeagueChat) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.Roleid)
	w.I64(m.LeagueId)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *LeagueChat) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.Roleid = r.I64()
	m.LeagueId = r.I64()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

type LeagueBroadcast struct {
	MsgInfo LeagueMessageInfo
}

func (m *LeagueBroadcast) Encode(w *gnet.Writer) {
	m.MsgInfo.Encode(w)
}

func (m *LeagueBroadcast) Decode(r *gnet.Reader) error {
	return m.MsgInfo.Decode(r)
}

type LeagueRenameRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
}

func (m *LeagueRenameRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *LeagueRenameRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GPlayerLeagueRename = GPlayerCreateLeague

type SyncLeagueName struct {
	Leagueid   int64
	LeagueName []byte
}

func (m *SyncLeagueName) Encode(w *gnet.Writer) {
	w.I64(m.Leagueid)
	w.Octets(m.LeagueName)
}

func (m *SyncLeagueName) Decode(r *gnet.Reader) error {
	m.Leagueid = r.I64()
	m.LeagueName = r.Octets()
	return r.Err()
}

type SyncRenameLeagueInfo struct {
	Roleid   int64
	NewName  []byte
	CostCash int32
}

func (m *SyncRenameLeagueInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.NewName)
	w.I32(m.CostCash)
}

func (m *SyncRenameLeagueInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.NewName = r.Octets()
	m.CostCash = r.I32()
	return r.Err()
}

type LeagueImpeachApply struct {
	Roleid int64
	Option int32
}

func (m *LeagueImpeachApply) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Option)
}

func (m *LeagueImpeachApply) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Option = r.I32()
	return r.Err()
}

type LeagueImpeachApplyRe struct {
	Roleid     int64
	CanImpeach int32
	Impeached  int32
	StartTime  int32
	Retcode    uint32
	UclientSid uint32
}

func (m *LeagueImpeachApplyRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.CanImpeach)
	w.I32(m.Impeached)
	w.I32(m.StartTime)
	w.U32(m.Retcode)
	w.U32(m.UclientSid)
}

func (m *LeagueImpeachApplyRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.CanImpeach = r.I32()
	m.Impeached = r.I32()
	m.StartTime = r.I32()
	m.Retcode = r.U32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PVPLadderCommand struct {
	Command int32
	Data    []byte
}

func (m *PVPLadderCommand) Encode(w *gnet.Writer) {
	w.I32(m.Command)
	w.Octets(m.Data)
}

func (m *PVPLadderCommand) Decode(r *gnet.Reader) error {
	m.Command = r.I32()
	m.Data = r.Octets()
	return r.Err()
}

type GetPvpTopSpecRe struct {
	Roleid     int64
	Tid        int32
	SelfRank   int32
	MaxSize    int32
	PosList    []int32
	Items      []TopItem
	UclientSid uint32
	HighRank   int32
}

func (m *GetPvpTopSpecRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Tid)
	w.I32(m.SelfRank)
	w.I32(m.MaxSize)
	w.CompactUint(uint32(len(m.PosList)))
	for _, pos := range m.PosList {
		w.I32(pos)
	}
	w.CompactUint(uint32(len(m.Items)))
	for i := range m.Items {
		m.Items[i].Encode(w)
	}
	w.U32(m.UclientSid)
	w.I32(m.HighRank)
}

func (m *GetPvpTopSpecRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Tid = r.I32()
	m.SelfRank = r.I32()
	m.MaxSize = r.I32()
	np := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(np) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.PosList = make([]int32, np)
	for i := range m.PosList {
		m.PosList[i] = r.I32()
	}
	ni := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(ni) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Items = make([]TopItem, ni)
	for i := range m.Items {
		if err := m.Items[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	m.HighRank = r.I32()
	return r.Err()
}

type PvpLadderEventNotify struct {
	Attacker         int64
	Defender         int64
	AttackerName     []byte
	DefenderName     []byte
	AttackerOldCombo int32
	AttackerNewCombo int32
	AttackerOldRank  int32
	AttackerNewRank  int32
	DefenderOldCombo int32
	DefenderNewCombo int32
	DefenderOldRank  int32
	DefenderNewRank  int32
	BattleResult     int32
	UclientSid       uint32
	IsKO             int8
}

func (m *PvpLadderEventNotify) Encode(w *gnet.Writer) {
	w.I64(m.Attacker)
	w.I64(m.Defender)
	w.Octets(m.AttackerName)
	w.Octets(m.DefenderName)
	w.I32(m.AttackerOldCombo)
	w.I32(m.AttackerNewCombo)
	w.I32(m.AttackerOldRank)
	w.I32(m.AttackerNewRank)
	w.I32(m.DefenderOldCombo)
	w.I32(m.DefenderNewCombo)
	w.I32(m.DefenderOldRank)
	w.I32(m.DefenderNewRank)
	w.I32(m.BattleResult)
	w.U32(m.UclientSid)
	w.I8(m.IsKO)
}

func (m *PvpLadderEventNotify) Decode(r *gnet.Reader) error {
	m.Attacker = r.I64()
	m.Defender = r.I64()
	m.AttackerName = r.Octets()
	m.DefenderName = r.Octets()
	m.AttackerOldCombo = r.I32()
	m.AttackerNewCombo = r.I32()
	m.AttackerOldRank = r.I32()
	m.AttackerNewRank = r.I32()
	m.DefenderOldCombo = r.I32()
	m.DefenderNewCombo = r.I32()
	m.DefenderOldRank = r.I32()
	m.DefenderNewRank = r.I32()
	m.BattleResult = r.I32()
	m.UclientSid = r.U32()
	m.IsKO = r.I8()
	return r.Err()
}

type GetPvpladderRecord struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetPvpladderRecord) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetPvpladderRecord) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetPvpladderRecordRe struct {
	Roleid     int64
	Combo      int32
	Events     []PlayerPvpLadderEvent
	UclientSid uint32
}

func (m *GetPvpladderRecordRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Combo)
	w.CompactUint(uint32(len(m.Events)))
	for i := range m.Events {
		m.Events[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetPvpladderRecordRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Combo = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Events = make([]PlayerPvpLadderEvent, n)
	for i := range m.Events {
		if err := m.Events[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type SyncCurFightValue struct {
	Roleid     int64
	FightValue uint32
}

func (m *SyncCurFightValue) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.FightValue)
}

func (m *SyncCurFightValue) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.FightValue = r.U32()
	return r.Err()
}

type AddPvpladderChallengeCount struct {
	Roleid int64
}

func (m *AddPvpladderChallengeCount) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *AddPvpladderChallengeCount) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type TopTableRefreshNotify struct {
	TopTypeMask int32
}

func (m *TopTableRefreshNotify) Encode(w *gnet.Writer) {
	w.I32(m.TopTypeMask)
}

func (m *TopTableRefreshNotify) Decode(r *gnet.Reader) error {
	m.TopTypeMask = r.I32()
	return r.Err()
}


// --- Cross-server Platform, Transfer & Camp Protocols (Stage 3) ---

type GPlatformRegisterJudge struct {
	Roleid         int64
	RegID          int32
	PlatformType   int32
	TID            int32
	RandomRegister int8
}

func (m *GPlatformRegisterJudge) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.RegID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I8(m.RandomRegister)
}

func (m *GPlatformRegisterJudge) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.RegID = r.I32()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.RandomRegister = r.I8()
	return r.Err()
}

type GPlatformRegisterJudgeRe struct {
	Retcode      int32
	Roleid       int64
	RegID        int32
	PlatformType int32
	TID          int32
}

func (m *GPlatformRegisterJudgeRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.RegID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
}

func (m *GPlatformRegisterJudgeRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.RegID = r.I32()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	return r.Err()
}

type PlatformTeamInvite struct {
	Roleid       int64
	PlatformType int32
	TID          int32
	PoolID       int32
	WaitTeamID   int64
	Timeout      int32
	MemberList   []PlatformMemberInfo
	UclientSid   uint32
}

func (m *PlatformTeamInvite) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.I64(m.WaitTeamID)
	w.I32(m.Timeout)
	encodePlatformMemberList(w, m.MemberList)
	w.U32(m.UclientSid)
}

func (m *PlatformTeamInvite) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.WaitTeamID = r.I64()
	m.Timeout = r.I32()
	var err error
	m.MemberList, err = decodePlatformMemberList(r)
	if err != nil {
		return err
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type PlatformTeamInviteRe struct {
	Retcode      int32
	Roleid       int64
	PlatformType int32
	TID          int32
	PoolID       int32
	WaitTeamID   int64
	UclientSid   uint32
}

func (m *PlatformTeamInviteRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.I64(m.WaitTeamID)
	w.U32(m.UclientSid)
}

func (m *PlatformTeamInviteRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.WaitTeamID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlatformTeamInviteStatusNotify struct {
	Roleid       int64
	PlatformType int32
	TID          int32
	PoolID       int32
	WaitTeamID   int64
	AcceptList   []PlatformMemberInfo
	WaitList     []PlatformMemberInfo
	GateSid      uint32
	UclientSid   uint32
}

func (m *PlatformTeamInviteStatusNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.I64(m.WaitTeamID)
	encodePlatformMemberList(w, m.AcceptList)
	encodePlatformMemberList(w, m.WaitList)
	w.U32(m.GateSid)
	w.U32(m.UclientSid)
}

func (m *PlatformTeamInviteStatusNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.WaitTeamID = r.I64()
	var err error
	if m.AcceptList, err = decodePlatformMemberList(r); err != nil {
		return err
	}
	if m.WaitList, err = decodePlatformMemberList(r); err != nil {
		return err
	}
	m.GateSid = r.U32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlatformTeamInviteRejectNotify struct {
	Roleid       int64
	RejectorID   int64
	PlatformType int32
	TID          int32
	PoolID       int32
	WaitTeamID   int64
	GateSid      uint32
	UclientSid   uint32
}

func (m *PlatformTeamInviteRejectNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.RejectorID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
	w.I64(m.WaitTeamID)
	w.U32(m.GateSid)
	w.U32(m.UclientSid)
}

func (m *PlatformTeamInviteRejectNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.RejectorID = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	m.WaitTeamID = r.I64()
	m.GateSid = r.U32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlatformCancelByGS struct {
	Roleid int64
	Reason int32
	TIDs   []int32
}

func (m *PlatformCancelByGS) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Reason)
	w.CompactUint(uint32(len(m.TIDs)))
	for _, v := range m.TIDs {
		w.I32(v)
	}
}

func (m *PlatformCancelByGS) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Reason = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.TIDs = make([]int32, n)
	for i := range m.TIDs {
		m.TIDs[i] = r.I32()
	}
	return r.Err()
}

type PlatformMoveToCross struct {
	ClusterID    int32
	PlatformType int32
	TID          int32
	LeaderID     int64
	TeamID       int64
	MemberList   []PlatformMemberInfo
}

func (m *PlatformMoveToCross) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I64(m.LeaderID)
	w.I64(m.TeamID)
	encodePlatformMemberList(w, m.MemberList)
}

func (m *PlatformMoveToCross) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.LeaderID = r.I64()
	m.TeamID = r.I64()
	var err error
	m.MemberList, err = decodePlatformMemberList(r)
	if err != nil {
		return err
	}
	return r.Err()
}

type PlatformMoveToCrossRe struct {
	Retcode      int32
	ClusterID    int32
	PlatformType int32
	TID          int32
	LeaderID     int64
	TeamID       int64
	MemberList   []PlatformMemberInfo
}

func (m *PlatformMoveToCrossRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I64(m.LeaderID)
	w.I64(m.TeamID)
	encodePlatformMemberList(w, m.MemberList)
}

func (m *PlatformMoveToCrossRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.LeaderID = r.I64()
	m.TeamID = r.I64()
	var err error
	m.MemberList, err = decodePlatformMemberList(r)
	if err != nil {
		return err
	}
	return r.Err()
}

type PlatformDeQueueNotify struct {
	ClusterID    int32
	PlatformType int32
	TID          int32
	Roleid       int64
	Flag         uint8
}

func (m *PlatformDeQueueNotify) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I64(m.Roleid)
	w.U8(m.Flag)
}

func (m *PlatformDeQueueNotify) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	return r.Err()
}

type PlatformPlayerLogout struct {
	ClusterID    int32
	PlatformType int32
	Roleid       int64
	Flag         uint8
}

func (m *PlatformPlayerLogout) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I64(m.Roleid)
	w.U8(m.Flag)
}

func (m *PlatformPlayerLogout) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	return r.Err()
}

type PlatformPlayerLeave struct {
	Retcode      int32
	ClusterID    int32
	PlatformType int32
	TID          int32
	Roleid       int64
	Flag         uint8
}

func (m *PlatformPlayerLeave) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I64(m.Roleid)
	w.U8(m.Flag)
}

func (m *PlatformPlayerLeave) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	return r.Err()
}

type PlatformTeamDisband struct {
	ClusterID    int32
	PlatformType int32
	TeamID       int64
	Flag         uint8
}

func (m *PlatformTeamDisband) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I64(m.TeamID)
	w.U8(m.Flag)
}

func (m *PlatformTeamDisband) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.TeamID = r.I64()
	m.Flag = r.U8()
	return r.Err()
}

type PlatformTeamChangeLeader struct {
	ClusterID   int32
	PlatformType int32
	TeamID      int64
	OldLeaderID int64
	NewLeaderID int64
	Flag        uint8
}

func (m *PlatformTeamChangeLeader) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
	w.I32(m.PlatformType)
	w.I64(m.TeamID)
	w.I64(m.OldLeaderID)
	w.I64(m.NewLeaderID)
	w.U8(m.Flag)
}

func (m *PlatformTeamChangeLeader) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	m.PlatformType = r.I32()
	m.TeamID = r.I64()
	m.OldLeaderID = r.I64()
	m.NewLeaderID = r.I64()
	m.Flag = r.U8()
	return r.Err()
}

type PlatformTeamCancelRe struct {
	TeamID       int64
	PlatformType int32
	TID          int32
	PoolID       int32
}

func (m *PlatformTeamCancelRe) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I32(m.PlatformType)
	w.I32(m.TID)
	w.I32(m.PoolID)
}

func (m *PlatformTeamCancelRe) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.PlatformType = r.I32()
	m.TID = r.I32()
	m.PoolID = r.I32()
	return r.Err()
}

type GPlatformRandRegisterJudge struct {
	Roleid       int64
	RegID        int32
	PlatformType int32
}

func (m *GPlatformRandRegisterJudge) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.RegID)
	w.I32(m.PlatformType)
}

func (m *GPlatformRandRegisterJudge) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.RegID = r.I32()
	m.PlatformType = r.I32()
	return r.Err()
}

type GPlatformRandRegisterJudgeRe struct {
	Retcode      int32
	Roleid       int64
	RegID        int32
	PlatformType int32
	TIDs         []int32
}

func (m *GPlatformRandRegisterJudgeRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.RegID)
	w.I32(m.PlatformType)
	w.CompactUint(uint32(len(m.TIDs)))
	for _, v := range m.TIDs {
		w.I32(v)
	}
}

func (m *GPlatformRandRegisterJudgeRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.RegID = r.I32()
	m.PlatformType = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.TIDs = make([]int32, n)
	for i := range m.TIDs {
		m.TIDs[i] = r.I32()
	}
	return r.Err()
}

func encodePlatformMemberList(w *gnet.Writer, list []PlatformMemberInfo) {
	w.CompactUint(uint32(len(list)))
	for i := range list {
		list[i].Encode(w)
	}
}

func decodePlatformMemberList(r *gnet.Reader) ([]PlatformMemberInfo, error) {
	n := r.CompactUint()
	if r.Err() != nil {
		return nil, r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return nil, r.Err()
	}
	out := make([]PlatformMemberInfo, n)
	for i := range out {
		if err := out[i].Decode(r); err != nil {
			return nil, err
		}
	}
	return out, nil
}

type PlayerChangeCS struct {
	Roleid       int64
	Flag         uint8
	PlatformType int32
	UclientSid   uint32
}

func (m *PlayerChangeCS) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.U32(m.UclientSid)
}

func (m *PlayerChangeCS) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type PlayerChangeCSRe struct {
	Retcode      int32
	Roleid       int64
	Flag         uint8
	PlatformType int32
	UclientSid   uint32
}

func (m *PlayerChangeCSRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.U32(m.UclientSid)
}

func (m *PlayerChangeCSRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type ChangeCS struct {
	Roleid       int64
	Flag         uint8
	PlatformType int32
	ClusterID    int32
}

func (m *ChangeCS) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.I32(m.ClusterID)
}

func (m *ChangeCS) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.ClusterID = r.I32()
	return r.Err()
}

type ChangeCSRe struct {
	Retcode      int32
	Accountid    []byte
	Roleid       int64
	Flag         uint8
	PlatformType int32
	Random       []byte
	DstClusterID int32
	UclientSid   uint32
}

func (m *ChangeCSRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.Octets(m.Random)
	w.I32(m.DstClusterID)
	w.U32(m.UclientSid)
}

func (m *ChangeCSRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.Random = r.Octets()
	m.DstClusterID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type SendDataAndIdentity struct {
	Accountid     []byte
	Roleid        int64
	Flag          uint8
	PlatformType  int32
	SrcClusterID  int32
	IP            int32
	IcryptKey     []byte
	OcryptKey     []byte
	Accountname   []byte
	Random        []byte
	Data          AccountPlayerData
	DataTimestamp int32
	LoginTime     int32
	AuIsGM        int8
	AuFunc        int32
	AuFuncParm    int32
	Auth          []uint8
	TalkForbid    RoleForbid
	ChannelID     int32
}

func (m *SendDataAndIdentity) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.I32(m.SrcClusterID)
	w.I32(m.IP)
	w.Octets(m.IcryptKey)
	w.Octets(m.OcryptKey)
	w.Octets(m.Accountname)
	w.Octets(m.Random)
	m.Data.Encode(w)
	w.I32(m.DataTimestamp)
	w.I32(m.LoginTime)
	w.I8(m.AuIsGM)
	w.I32(m.AuFunc)
	w.I32(m.AuFuncParm)
	w.CompactUint(uint32(len(m.Auth)))
	for _, b := range m.Auth {
		w.U8(b)
	}
	m.TalkForbid.Encode(w)
	w.I32(m.ChannelID)
}

func (m *SendDataAndIdentity) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.SrcClusterID = r.I32()
	m.IP = r.I32()
	m.IcryptKey = r.Octets()
	m.OcryptKey = r.Octets()
	m.Accountname = r.Octets()
	m.Random = r.Octets()
	if err := m.Data.Decode(r); err != nil {
		return err
	}
	m.DataTimestamp = r.I32()
	m.LoginTime = r.I32()
	m.AuIsGM = r.I8()
	m.AuFunc = r.I32()
	m.AuFuncParm = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Auth = make([]uint8, n)
	for i := range m.Auth {
		m.Auth[i] = r.U8()
	}
	if err := m.TalkForbid.Decode(r); err != nil {
		return err
	}
	m.ChannelID = r.I32()
	return r.Err()
}

type SendDataAndIdentityRe struct {
	Retcode      int32
	Accountid    []byte
	Roleid       int64
	Flag         uint8
	PlatformType int32
	DstClusterID int32
}

func (m *SendDataAndIdentityRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.I32(m.DstClusterID)
}

func (m *SendDataAndIdentityRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.DstClusterID = r.I32()
	return r.Err()
}

type RemoteLoginQuery struct {
	Retcode   int32
	Roleid    int64
	Accountid []byte
	Flag      uint8
}

func (m *RemoteLoginQuery) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.Octets(m.Accountid)
	w.U8(m.Flag)
}

func (m *RemoteLoginQuery) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.Accountid = r.Octets()
	m.Flag = r.U8()
	return r.Err()
}

type RemoteLoginQueryRe struct {
	Retcode   int32
	Roleid    int64
	Accountid []byte
	Flag      uint8
}

func (m *RemoteLoginQueryRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.Octets(m.Accountid)
	w.U8(m.Flag)
}

func (m *RemoteLoginQueryRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.Accountid = r.Octets()
	m.Flag = r.U8()
	return r.Err()
}

type RemoteLogout struct {
	Accountid []byte
}

func (m *RemoteLogout) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
}

func (m *RemoteLogout) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	return r.Err()
}

type KickoutRemoteAccount struct {
	Accountid []byte
	ClusterID int32
}

func (m *KickoutRemoteAccount) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I32(m.ClusterID)
}

func (m *KickoutRemoteAccount) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.ClusterID = r.I32()
	return r.Err()
}

type KickoutRemoteAccountRe struct {
	Retcode   int32
	Accountid []byte
}

func (m *KickoutRemoteAccountRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
}

func (m *KickoutRemoteAccountRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	return r.Err()
}

type SendDataNoIdentity struct {
	Accountid     []byte
	Roleid        int64
	Flag          uint8
	PlatformType  int32
	SrcClusterID  int32
	Data          AccountPlayerData
	DataTimestamp int32
}

func (m *SendDataNoIdentity) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.I32(m.SrcClusterID)
	m.Data.Encode(w)
	w.I32(m.DataTimestamp)
}

func (m *SendDataNoIdentity) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.SrcClusterID = r.I32()
	if err := m.Data.Decode(r); err != nil {
		return err
	}
	m.DataTimestamp = r.I32()
	return r.Err()
}

type SendDataNoIdentityRe struct {
	Retcode      int32
	Accountid    []byte
	Roleid       int64
	Flag         uint8
	PlatformType int32
	DstClusterID int32
}

func (m *SendDataNoIdentityRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.PlatformType)
	w.I32(m.DstClusterID)
}

func (m *SendDataNoIdentityRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.PlatformType = r.I32()
	m.DstClusterID = r.I32()
	return r.Err()
}

type UnFreezeRole struct {
	Accountid []byte
	Roleid    int64
	Flag      uint8
}

func (m *UnFreezeRole) Encode(w *gnet.Writer) {
	w.Octets(m.Accountid)
	w.I64(m.Roleid)
	w.U8(m.Flag)
}

func (m *UnFreezeRole) Decode(r *gnet.Reader) error {
	m.Accountid = r.Octets()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	return r.Err()
}

type CampScoreInfo struct {
	CampID     uint8
	CampScore  uint32
	WoodScore  uint32
	MineScore  uint32
	FruitScore uint32
	Boom       uint32
}

func (m *CampScoreInfo) Encode(w *gnet.Writer) {
	w.U8(m.CampID)
	w.U32(m.CampScore)
	w.U32(m.WoodScore)
	w.U32(m.MineScore)
	w.U32(m.FruitScore)
	w.U32(m.Boom)
}

func (m *CampScoreInfo) Decode(r *gnet.Reader) error {
	m.CampID = r.U8()
	m.CampScore = r.U32()
	m.WoodScore = r.U32()
	m.MineScore = r.U32()
	m.FruitScore = r.U32()
	m.Boom = r.U32()
	return r.Err()
}

type JoinCampToCentral struct {
	Roleid    int64
	ClusterID int32
	CampID    uint8
	Boom      int32
	Op        int32
	LeagueID  int64
}

func (m *JoinCampToCentral) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.ClusterID)
	w.U8(m.CampID)
	w.I32(m.Boom)
	w.I32(m.Op)
	w.I64(m.LeagueID)
}

func (m *JoinCampToCentral) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.ClusterID = r.I32()
	m.CampID = r.U8()
	m.Boom = r.I32()
	m.Op = r.I32()
	m.LeagueID = r.I64()
	return r.Err()
}

type JoinCampToCentralRe struct {
	Roleid             int64
	Retcode            int32
	CampID             uint8
	LimitJoinCampParam int32
	ExtraReward        uint32
	CampScores         []CampScoreInfo
}

func (m *JoinCampToCentralRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Retcode)
	w.U8(m.CampID)
	w.I32(m.LimitJoinCampParam)
	w.U32(m.ExtraReward)
	w.CompactUint(uint32(len(m.CampScores)))
	for i := range m.CampScores {
		m.CampScores[i].Encode(w)
	}
}

func (m *JoinCampToCentralRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Retcode = r.I32()
	m.CampID = r.U8()
	m.LimitJoinCampParam = r.I32()
	m.ExtraReward = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampScores = make([]CampScoreInfo, n)
	for i := range m.CampScores {
		if err := m.CampScores[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type SyncClearDBToSrc struct {
	Retcode int32
}

func (m *SyncClearDBToSrc) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
}

func (m *SyncClearDBToSrc) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type PlayerEnterCamp struct {
	Roleid     int64
	Camp       uint8
	FightValue uint32
	ClusterID  int32
	Accountid  []byte
	Level      uint8
}

func (m *PlayerEnterCamp) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Camp)
	w.U32(m.FightValue)
	w.I32(m.ClusterID)
	w.Octets(m.Accountid)
	w.U8(m.Level)
}

func (m *PlayerEnterCamp) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Camp = r.U8()
	m.FightValue = r.U32()
	m.ClusterID = r.I32()
	m.Accountid = r.Octets()
	m.Level = r.U8()
	return r.Err()
}

type PlayerEnterCampRe struct {
	Retcode    int32
	Roleid     int64
	ClusterID  int32
	UclientSid uint32
}

func (m *PlayerEnterCampRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I32(m.ClusterID)
	w.U32(m.UclientSid)
}

func (m *PlayerEnterCampRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.ClusterID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type SyncCentralCampInfo struct {
	CampInfos []CentralCampInfo
}

func (m *SyncCentralCampInfo) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.CampInfos)))
	for i := range m.CampInfos {
		m.CampInfos[i].Encode(w)
	}
}

func (m *SyncCentralCampInfo) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampInfos = make([]CentralCampInfo, n)
	for i := range m.CampInfos {
		if err := m.CampInfos[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type InitCentralCampInfo struct {
	ClusterID int32
}

func (m *InitCentralCampInfo) Encode(w *gnet.Writer) {
	w.I32(m.ClusterID)
}

func (m *InitCentralCampInfo) Decode(r *gnet.Reader) error {
	m.ClusterID = r.I32()
	return r.Err()
}

type InitCentralCampInfoRe struct {
	CampInfos   []CentralCampInfo
	NeedClearDB uint8
}

func (m *InitCentralCampInfoRe) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.CampInfos)))
	for i := range m.CampInfos {
		m.CampInfos[i].Encode(w)
	}
	w.U8(m.NeedClearDB)
}

func (m *InitCentralCampInfoRe) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampInfos = make([]CentralCampInfo, n)
	for i := range m.CampInfos {
		if err := m.CampInfos[i].Decode(r); err != nil {
			return err
		}
	}
	m.NeedClearDB = r.U8()
	return r.Err()
}

// --- Team / Party Protocols (120, 601..630, 659..662) ---

type TeamMember struct {
	Roleid   int64
	Name     []byte
	Gender   uint8
	Prof     uint8
	Level    uint8
	SkinID   uint16
	Weapon   RoleItem
	LeagueID int64
	LineID   int32
}

func (m *TeamMember) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.U8(m.Gender)
	w.U8(m.Prof)
	w.U8(m.Level)
	w.U16(m.SkinID)
	m.Weapon.Encode(w)
	w.I64(m.LeagueID)
	w.I32(m.LineID)
}

func (m *TeamMember) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Gender = r.U8()
	m.Prof = r.U8()
	m.Level = r.U8()
	m.SkinID = r.U16()
	if err := m.Weapon.Decode(r); err != nil {
		return err
	}
	m.LeagueID = r.I64()
	m.LineID = r.I32()
	return r.Err()
}

type TeamMemberInfo struct {
	Roleid      int64
	CombatState uint8
	WallowLevel uint8
	PkLevel     uint8
	HP          int32
	MP          int32
	MaxHP       int32
	MaxMP       int32
	WorldTid    int32
	PosX        float32
	PosY        float32
	PosZ        float32
}

func (m *TeamMemberInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.CombatState)
	w.U8(m.WallowLevel)
	w.U8(m.PkLevel)
	w.I32(m.HP)
	w.I32(m.MP)
	w.I32(m.MaxHP)
	w.I32(m.MaxMP)
	w.I32(m.WorldTid)
	w.F32(m.PosX)
	w.F32(m.PosY)
	w.F32(m.PosZ)
}

func (m *TeamMemberInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.CombatState = r.U8()
	m.WallowLevel = r.U8()
	m.PkLevel = r.U8()
	m.HP = r.I32()
	m.MP = r.I32()
	m.MaxHP = r.I32()
	m.MaxMP = r.I32()
	m.WorldTid = r.I32()
	m.PosX = r.F32()
	m.PosY = r.F32()
	m.PosZ = r.F32()
	return r.Err()
}

type TeamApply struct {
	ApplyerID  int64
	DestRoleID int64
}

func (m *TeamApply) Encode(w *gnet.Writer) {
	w.I64(m.ApplyerID)
	w.I64(m.DestRoleID)
}

func (m *TeamApply) Decode(r *gnet.Reader) error {
	m.ApplyerID = r.I64()
	m.DestRoleID = r.I64()
	return r.Err()
}

type TeamApplyRe struct {
	Retcode    int32
	ApplyerID  int64
	DestRoleID int64
	UclientSid uint32
}

func (m *TeamApplyRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.ApplyerID)
	w.I64(m.DestRoleID)
	w.U32(m.UclientSid)
}

func (m *TeamApplyRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.ApplyerID = r.I64()
	m.DestRoleID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamInvite struct {
	InviterID int64
	InviteeID int64
}

func (m *TeamInvite) Encode(w *gnet.Writer) {
	w.I64(m.InviterID)
	w.I64(m.InviteeID)
}

func (m *TeamInvite) Decode(r *gnet.Reader) error {
	m.InviterID = r.I64()
	m.InviteeID = r.I64()
	return r.Err()
}

type TeamInviteRe struct {
	Retcode    int32
	InviteeID  int64
	UclientSid uint32
}

func (m *TeamInviteRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.InviteeID)
	w.U32(m.UclientSid)
}

func (m *TeamInviteRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.InviteeID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamApplyRqstReq struct {
	ApplyerID  int64
	Name       []byte
	Prof       uint8
	Level      uint8
	LineID     int32
	UclientSid uint32
}

func (m *TeamApplyRqstReq) Encode(w *gnet.Writer) {
	w.I64(m.ApplyerID)
	w.Octets(m.Name)
	w.U8(m.Prof)
	w.U8(m.Level)
	w.I32(m.LineID)
	w.U32(m.UclientSid)
}

func (m *TeamApplyRqstReq) Decode(r *gnet.Reader) error {
	m.ApplyerID = r.I64()
	m.Name = r.Octets()
	m.Prof = r.U8()
	m.Level = r.U8()
	m.LineID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamApplyRqstRes struct {
	Retcode int32
}

func (m *TeamApplyRqstRes) Encode(w *gnet.Writer) { w.I32(m.Retcode) }
func (m *TeamApplyRqstRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type TeamInviteRqstReq struct {
	InviterID  int64
	Name       []byte
	Prof       uint8
	Level      uint8
	LineID     int32
	UclientSid uint32
}

func (m *TeamInviteRqstReq) Encode(w *gnet.Writer) {
	w.I64(m.InviterID)
	w.Octets(m.Name)
	w.U8(m.Prof)
	w.U8(m.Level)
	w.I32(m.LineID)
	w.U32(m.UclientSid)
}

func (m *TeamInviteRqstReq) Decode(r *gnet.Reader) error {
	m.InviterID = r.I64()
	m.Name = r.Octets()
	m.Prof = r.U8()
	m.Level = r.U8()
	m.LineID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamInviteRqstRes struct {
	Retcode int32
}

func (m *TeamInviteRqstRes) Encode(w *gnet.Writer) { w.I32(m.Retcode) }
func (m *TeamInviteRqstRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type TeamInviteNotifyReq struct {
	TeamID      int64
	InviterID   int64
	InviteeID   int64
	InviteeName []byte
	UclientSid  uint32
}

func (m *TeamInviteNotifyReq) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.InviterID)
	w.I64(m.InviteeID)
	w.Octets(m.InviteeName)
	w.U32(m.UclientSid)
}

func (m *TeamInviteNotifyReq) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.InviterID = r.I64()
	m.InviteeID = r.I64()
	m.InviteeName = r.Octets()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamInviteNotifyRes struct {
	Retcode int32
}

func (m *TeamInviteNotifyRes) Encode(w *gnet.Writer) { w.I32(m.Retcode) }
func (m *TeamInviteNotifyRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type TeamLineNotify struct {
	TeamID     int64
	Roleid     int64
	LineID     int32
	UclientSid uint32
}

func (m *TeamLineNotify) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	w.I32(m.LineID)
	w.U32(m.UclientSid)
}

func (m *TeamLineNotify) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	m.LineID = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamListNotify struct {
	TeamID     int64
	LeaderID   int64
	TeamType   uint8
	Members    []TeamMember
	UclientSid uint32
}

func (m *TeamListNotify) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.LeaderID)
	w.U8(m.TeamType)
	w.CompactUint(uint32(len(m.Members)))
	for i := range m.Members {
		m.Members[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *TeamListNotify) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.LeaderID = r.I64()
	m.TeamType = r.U8()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Members = make([]TeamMember, n)
	for i := range m.Members {
		if err := m.Members[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamJoinMember struct {
	TeamID     int64
	Member     TeamMember
	UclientSid uint32
}

func (m *TeamJoinMember) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	m.Member.Encode(w)
	w.U32(m.UclientSid)
}

func (m *TeamJoinMember) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	if err := m.Member.Decode(r); err != nil {
		return err
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamLeave struct {
	Roleid     int64
	DestRoleID int64
	Reason     int32
	TeamID     int64
	UclientSid uint32
}

func (m *TeamLeave) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.DestRoleID)
	w.I32(m.Reason)
	w.I64(m.TeamID)
	w.U32(m.UclientSid)
}

func (m *TeamLeave) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.DestRoleID = r.I64()
	m.Reason = r.I32()
	m.TeamID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamLeaveRe struct {
	Retcode     int32
	TeamID      int64
	LeaverID    int64
	NewLeaderID int64
	Reason      int32
	UclientSid  uint32
}

func (m *TeamLeaveRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.TeamID)
	w.I64(m.LeaverID)
	w.I64(m.NewLeaderID)
	w.I32(m.Reason)
	w.U32(m.UclientSid)
}

func (m *TeamLeaveRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.TeamID = r.I64()
	m.LeaverID = r.I64()
	m.NewLeaderID = r.I64()
	m.Reason = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamInstanceReset struct {
	Roleid int64
}

func (m *TeamInstanceReset) Encode(w *gnet.Writer) { w.I64(m.Roleid) }
func (m *TeamInstanceReset) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type TeamInstanceResetRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
}

func (m *TeamInstanceResetRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *TeamInstanceResetRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamStatus struct {
	TeamID     int64
	LeaderID   int64
	Roleid     int64
	TeamType   uint8
	Status     uint8
	MemberSize uint8
	Extra      int32
}

func (m *TeamStatus) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.LeaderID)
	w.I64(m.Roleid)
	w.U8(m.TeamType)
	w.U8(m.Status)
	w.U8(m.MemberSize)
	w.I32(m.Extra)
}

func (m *TeamStatus) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.LeaderID = r.I64()
	m.Roleid = r.I64()
	m.TeamType = r.U8()
	m.Status = r.U8()
	m.MemberSize = r.U8()
	m.Extra = r.I32()
	return r.Err()
}

type TeamInstanceInfo struct {
	TeamID     int64
	LineID     int32
	InstanceID uint32
	Oper       uint8
}

func (m *TeamInstanceInfo) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
	w.U8(m.Oper)
}

func (m *TeamInstanceInfo) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	m.Oper = r.U8()
	return r.Err()
}

type GTeamInstanceReset struct {
	TeamID     int64
	Roleid     int64
	LineID     int32
	InstanceID uint32
}

func (m *GTeamInstanceReset) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
}

func (m *GTeamInstanceReset) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	return r.Err()
}

type GTeamInstanceResetRe struct {
	Retcode    int32
	Roleid     int64
	TeamID     int64
	LineID     int32
	InstanceID uint32
}

func (m *GTeamInstanceResetRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I64(m.TeamID)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
}

func (m *GTeamInstanceResetRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.TeamID = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	return r.Err()
}

type TeamAbdicate struct {
	Roleid      int64
	CandidateID int64
	TeamID      int64
	UclientSid  uint32
}

func (m *TeamAbdicate) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.CandidateID)
	w.I64(m.TeamID)
	w.U32(m.UclientSid)
}

func (m *TeamAbdicate) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.CandidateID = r.I64()
	m.TeamID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamAbdicateRe struct {
	Retcode     int32
	TeamID      int64
	OldLeaderID int64
	NewLeaderID int64
	UclientSid  uint32
}

func (m *TeamAbdicateRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.TeamID)
	w.I64(m.OldLeaderID)
	w.I64(m.NewLeaderID)
	w.U32(m.UclientSid)
}

func (m *TeamAbdicateRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.TeamID = r.I64()
	m.OldLeaderID = r.I64()
	m.NewLeaderID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GTeamMemberInfo struct {
	TeamID int64
	Roleid int64
	Info   TeamMemberInfo
}

func (m *GTeamMemberInfo) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	m.Info.Encode(w)
}

func (m *GTeamMemberInfo) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	return m.Info.Decode(r)
}

type TeamMemberInfoNotify struct {
	TeamID     int64
	Infos      []TeamMemberInfo
	UclientSid uint32
}

func (m *TeamMemberInfoNotify) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.CompactUint(uint32(len(m.Infos)))
	for i := range m.Infos {
		m.Infos[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *TeamMemberInfoNotify) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Infos = make([]TeamMemberInfo, n)
	for i := range m.Infos {
		if err := m.Infos[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamMemberNotify struct {
	Roleid     int64
	Prof       uint8
	Level      uint8
	LeagueID   int64
	UclientSid uint32
}

func (m *TeamMemberNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Prof)
	w.U8(m.Level)
	w.I64(m.LeagueID)
	w.U32(m.UclientSid)
}

func (m *TeamMemberNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Prof = r.U8()
	m.Level = r.U8()
	m.LeagueID = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamPickup struct {
	TeamID     int64
	Roleid     int64
	ItemTID    int32
	Count      uint32
	UclientSid uint32
}

func (m *TeamPickup) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	w.I32(m.ItemTID)
	w.U32(m.Count)
	w.U32(m.UclientSid)
}

func (m *TeamPickup) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	m.ItemTID = r.I32()
	m.Count = r.U32()
	m.UclientSid = r.U32()
	return r.Err()
}

type GTeamPickup struct {
	TeamID      int64
	Roleid      int64
	ItemTID     int32
	Count       uint32
	NotifyRoles []int64
}

func (m *GTeamPickup) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	w.I32(m.ItemTID)
	w.U32(m.Count)
	w.CompactUint(uint32(len(m.NotifyRoles)))
	for _, id := range m.NotifyRoles {
		w.I64(id)
	}
}

func (m *GTeamPickup) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	m.ItemTID = r.I32()
	m.Count = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.NotifyRoles = make([]int64, n)
	for i := range m.NotifyRoles {
		m.NotifyRoles[i] = r.I64()
	}
	return r.Err()
}

type TeamMessageNotify struct {
	Channel     uint8
	MessageType uint8
	Data        []byte
	UclientSid  uint32
}

func (m *TeamMessageNotify) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.MessageType)
	w.Octets(m.Data)
	w.U32(m.UclientSid)
}

func (m *TeamMessageNotify) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.MessageType = r.U8()
	m.Data = r.Octets()
	m.UclientSid = r.U32()
	return r.Err()
}

type GTeamNotifyAddVital struct {
	Roleid int64
	Flag   uint8
	Vital  int32
	Cost   int32
}

func (m *GTeamNotifyAddVital) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.Vital)
	w.I32(m.Cost)
}

func (m *GTeamNotifyAddVital) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.Vital = r.I32()
	m.Cost = r.I32()
	return r.Err()
}

type GTeamNotifyResetInstanceTimes struct {
	Roleid int64
	TIDs   []int32
	Cost   int32
}

func (m *GTeamNotifyResetInstanceTimes) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.CompactUint(uint32(len(m.TIDs)))
	for _, tid := range m.TIDs {
		w.I32(tid)
	}
	w.I32(m.Cost)
}

func (m *GTeamNotifyResetInstanceTimes) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.TIDs = make([]int32, n)
	for i := range m.TIDs {
		m.TIDs[i] = r.I32()
	}
	m.Cost = r.I32()
	return r.Err()
}

type TeamNotifyAddVital struct {
	TeamID     int64
	Roleid     int64
	Flag       uint8
	Vital      int32
	Cost       int32
	UclientSid uint32
}

func (m *TeamNotifyAddVital) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	w.U8(m.Flag)
	w.I32(m.Vital)
	w.I32(m.Cost)
	w.U32(m.UclientSid)
}

func (m *TeamNotifyAddVital) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	m.Flag = r.U8()
	m.Vital = r.I32()
	m.Cost = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamNotifyResetInstanceTimes struct {
	TeamID     int64
	Roleid     int64
	TIDs       []int32
	Cost       int32
	UclientSid uint32
}

func (m *TeamNotifyResetInstanceTimes) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I64(m.Roleid)
	w.CompactUint(uint32(len(m.TIDs)))
	for _, tid := range m.TIDs {
		w.I32(tid)
	}
	w.I32(m.Cost)
	w.U32(m.UclientSid)
}

func (m *TeamNotifyResetInstanceTimes) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.Roleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.TIDs = make([]int32, n)
	for i := range m.TIDs {
		m.TIDs[i] = r.I32()
	}
	m.Cost = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type GInstanceTeamInfo struct {
	TeamID     int64
	InstanceID uint32
	Oper       uint8
	TemplID    int32
}

func (m *GInstanceTeamInfo) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.U32(m.InstanceID)
	w.U8(m.Oper)
	w.I32(m.TemplID)
}

func (m *GInstanceTeamInfo) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.InstanceID = r.U32()
	m.Oper = r.U8()
	m.TemplID = r.I32()
	return r.Err()
}

type TeamInstanceNotify struct {
	TeamID     int64
	LineID     int32
	InstanceID uint32
	TemplID    int32
	TaskID     uint32
	UclientSid uint32
}

func (m *TeamInstanceNotify) Encode(w *gnet.Writer) {
	w.I64(m.TeamID)
	w.I32(m.LineID)
	w.U32(m.InstanceID)
	w.I32(m.TemplID)
	w.U32(m.TaskID)
	w.U32(m.UclientSid)
}

func (m *TeamInstanceNotify) Decode(r *gnet.Reader) error {
	m.TeamID = r.I64()
	m.LineID = r.I32()
	m.InstanceID = r.U32()
	m.TemplID = r.I32()
	m.TaskID = r.U32()
	m.UclientSid = r.U32()
	return r.Err()
}

type TeamInstanceEnter struct {
	Roleid     int64
	TeamID     int64
	InstanceID uint32
}

func (m *TeamInstanceEnter) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TeamID)
	w.U32(m.InstanceID)
}

func (m *TeamInstanceEnter) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TeamID = r.I64()
	m.InstanceID = r.U32()
	return r.Err()
}

type TeamInstanceLeave struct {
	Roleid     int64
	TeamID     int64
	InstanceID uint32
}

func (m *TeamInstanceLeave) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TeamID)
	w.U32(m.InstanceID)
}

func (m *TeamInstanceLeave) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TeamID = r.I64()
	m.InstanceID = r.U32()
	return r.Err()
}

type TeamChat struct {
	Channel   uint8
	Emotion   uint8
	SrcVip    uint8
	SrcRoleid int64
	TeamID    int64
	Msg       []byte
	Data      []byte
}

func (m *TeamChat) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	w.U8(m.Emotion)
	w.U8(m.SrcVip)
	w.I64(m.SrcRoleid)
	w.I64(m.TeamID)
	w.Octets(m.Msg)
	w.Octets(m.Data)
}

func (m *TeamChat) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	m.Emotion = r.U8()
	m.SrcVip = r.U8()
	m.SrcRoleid = r.I64()
	m.TeamID = r.I64()
	m.Msg = r.Octets()
	m.Data = r.Octets()
	return r.Err()
}

// --- Stage 5: Social, Friends, Blacklist, Enemies & MessageBoard ---

type BlockPlayerMail struct {
	Roleid       int64
	TargetRoleid int64
	UclientSid   uint32
}

func (m *BlockPlayerMail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.TargetRoleid)
	w.U32(m.UclientSid)
}

func (m *BlockPlayerMail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.TargetRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type BlockPlayerMailRe struct {
	Retcode      int32
	Roleid       int64
	TargetRoleid int64
	UclientSid   uint32
	MailIDs      []uint16
}

func (m *BlockPlayerMailRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I64(m.TargetRoleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.MailIDs)))
	for _, id := range m.MailIDs {
		w.U16(id)
	}
}

func (m *BlockPlayerMailRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.TargetRoleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.MailIDs = make([]uint16, n)
	for i := range m.MailIDs {
		m.MailIDs[i] = r.U16()
	}
	return r.Err()
}

type GetMessage struct {
	Roleid         int64
	OppositeRoleid int64
	UclientSid     uint32
}

func (m *GetMessage) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.OppositeRoleid)
	w.U32(m.UclientSid)
}

func (m *GetMessage) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.OppositeRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetMessageRe struct {
	Retcode        int32
	Roleid         int64
	OppositeRoleid int64
	Messages       []MessageInfo
	UclientSid     uint32
}

func (m *GetMessageRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I64(m.OppositeRoleid)
	w.CompactUint(uint32(len(m.Messages)))
	for i := range m.Messages {
		m.Messages[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetMessageRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.OppositeRoleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Messages = make([]MessageInfo, n)
	for i := range m.Messages {
		if err := m.Messages[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type GetNewMessage struct {
	Roleid         int64
	OppositeRoleid int64
	UclientSid     uint32
}

func (m *GetNewMessage) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.OppositeRoleid)
	w.U32(m.UclientSid)
}

func (m *GetNewMessage) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.OppositeRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetNewMessageRe struct {
	Retcode        int32
	Roleid         int64
	OppositeRoleid int64
	Messages       []MessageInfo
	UclientSid     uint32
}

func (m *GetNewMessageRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.I64(m.OppositeRoleid)
	w.CompactUint(uint32(len(m.Messages)))
	for i := range m.Messages {
		m.Messages[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetNewMessageRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.OppositeRoleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Messages = make([]MessageInfo, n)
	for i := range m.Messages {
		if err := m.Messages[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type NotifyNewMessage struct {
	Roleid         int64
	OppositeRoleid int64
	UclientSid     uint32
}

func (m *NotifyNewMessage) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.OppositeRoleid)
	w.U32(m.UclientSid)
}

func (m *NotifyNewMessage) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.OppositeRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type AddFriend struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
	Name       []byte
}

func (m *AddFriend) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
	w.Octets(m.Name)
}

func (m *AddFriend) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	m.Name = r.Octets()
	return r.Err()
}

type AddFriendRe struct {
	Retcode    int32
	SrcRoleid  int64
	UclientSid uint32
	Friendinfo FriendInfo
}

func (m *AddFriendRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.SrcRoleid)
	w.U32(m.UclientSid)
	m.Friendinfo.Encode(w)
}

func (m *AddFriendRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.SrcRoleid = r.I64()
	m.UclientSid = r.U32()
	if err := m.Friendinfo.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AddFriendResponse struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *AddFriendResponse) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *AddFriendResponse) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetTempFriends struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetTempFriends) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetTempFriends) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DelFriend struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *DelFriend) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *DelFriend) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DelFriendRe struct {
	Retcode    int32
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *DelFriendRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *DelFriendRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetFriends struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetFriends) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetFriends) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetFriendsRe struct {
	Retcode    int32
	Value      []FriendInfo
	UclientSid uint32
}

func (m *GetFriendsRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.CompactUint(uint32(len(m.Value)))
	for i := range m.Value {
		m.Value[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetFriendsRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Value = make([]FriendInfo, n)
	for i := range m.Value {
		if err := m.Value[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type GetTempFriendsRe struct {
	Retcode    int32
	Value      []TempFriendInfo
	UclientSid uint32
}

func (m *GetTempFriendsRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.CompactUint(uint32(len(m.Value)))
	for i := range m.Value {
		m.Value[i].Encode(w)
	}
	w.U32(m.UclientSid)
}

func (m *GetTempFriendsRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Value = make([]TempFriendInfo, n)
	for i := range m.Value {
		if err := m.Value[i].Decode(r); err != nil {
			return err
		}
	}
	m.UclientSid = r.U32()
	return r.Err()
}

type FriendStatus struct {
	Status     int32
	UclientSid uint32
	Roleid     int64
	Name       []byte
	Level      uint8
	Prof       uint8
	Gender     uint8
}

func (m *FriendStatus) Encode(w *gnet.Writer) {
	w.I32(m.Status)
	w.U32(m.UclientSid)
	w.I64(m.Roleid)
	w.Octets(m.Name)
	w.U8(m.Level)
	w.U8(m.Prof)
	w.U8(m.Gender)
}

func (m *FriendStatus) Decode(r *gnet.Reader) error {
	m.Status = r.I32()
	m.UclientSid = r.U32()
	m.Roleid = r.I64()
	m.Name = r.Octets()
	m.Level = r.U8()
	m.Prof = r.U8()
	m.Gender = r.U8()
	return r.Err()
}

type AddToBlackList struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *AddToBlackList) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *AddToBlackList) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type AddToBlackListRe struct {
	Retcode    int32
	UclientSid uint32
	Blackinfo  BlackInfo
}

func (m *AddToBlackListRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U32(m.UclientSid)
	m.Blackinfo.Encode(w)
}

func (m *AddToBlackListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.UclientSid = r.U32()
	if err := m.Blackinfo.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type DelFromBlackList struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *DelFromBlackList) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *DelFromBlackList) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DelFromBlackListRe struct {
	Retcode    int32
	UclientSid uint32
}

func (m *DelFromBlackListRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U32(m.UclientSid)
}

func (m *DelFromBlackListRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type AddEnemy struct {
	SrcRoleid int64
	DstRoleid int64
}

func (m *AddEnemy) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
}

func (m *AddEnemy) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	return r.Err()
}

type DelEnemy struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *DelEnemy) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *DelEnemy) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DelEnemyRe struct {
	Retcode    int32
	UclientSid uint32
}

func (m *DelEnemyRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U32(m.UclientSid)
}

func (m *DelEnemyRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type AddTempFriend struct {
	SrcRoleid int64
	DstRoleid int64
}

func (m *AddTempFriend) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
}

func (m *AddTempFriend) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	return r.Err()
}

type DelTempFriend struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *DelTempFriend) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *DelTempFriend) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type DelTempFriendRe struct {
	Retcode    int32
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *DelTempFriendRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *DelTempFriendRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetExtraInfo struct {
	SrcRoleid  int64
	DstRoleid  int64
	UclientSid uint32
}

func (m *GetExtraInfo) Encode(w *gnet.Writer) {
	w.I64(m.SrcRoleid)
	w.I64(m.DstRoleid)
	w.U32(m.UclientSid)
}

func (m *GetExtraInfo) Decode(r *gnet.Reader) error {
	m.SrcRoleid = r.I64()
	m.DstRoleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetExtraInfoRe struct {
	Retcode    int32
	UclientSid uint32
	Extrainfo  ExtraInfo
}

func (m *GetExtraInfoRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U32(m.UclientSid)
	m.Extrainfo.Encode(w)
}

func (m *GetExtraInfoRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.UclientSid = r.U32()
	if err := m.Extrainfo.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type SyncSocialInfo struct {
	Roleid    int64
	FriendCnt int32
	EnemyCnt  int32
}

func (m *SyncSocialInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.FriendCnt)
	w.I32(m.EnemyCnt)
}

func (m *SyncSocialInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.FriendCnt = r.I32()
	m.EnemyCnt = r.I32()
	return r.Err()
}

// --- Stage 6: Auction House ---

type AuctionOpen struct {
	Roleid     int64
	UclientSid uint32
	Info       AuctionInfo
}

func (m *AuctionOpen) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Info.Encode(w)
}

func (m *AuctionOpen) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	if err := m.Info.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AuctionOpenRe struct {
	Retcode       uint32
	Roleid        int64
	UclientSid    uint32
	AuctionDetail AuctionDetail
}

func (m *AuctionOpenRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.AuctionDetail.Encode(w)
}

func (m *AuctionOpenRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	if err := m.AuctionDetail.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AuctionGetItem struct {
	Roleid     int64
	UclientSid uint32
	Ids        []int64
}

func (m *AuctionGetItem) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.Ids)))
	for _, id := range m.Ids {
		w.I64(id)
	}
}

func (m *AuctionGetItem) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.Ids = make([]int64, n)
	for i := range m.Ids {
		m.Ids[i] = r.I64()
	}
	return r.Err()
}

type AuctionGetItemRe struct {
	Retcode        uint32
	Roleid         int64
	UclientSid     uint32
	AuctionDetails []AuctionDetail
}

func (m *AuctionGetItemRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.AuctionDetails)))
	for i := range m.AuctionDetails {
		m.AuctionDetails[i].Encode(w)
	}
}

func (m *AuctionGetItemRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.AuctionDetails = make([]AuctionDetail, n)
	for i := range m.AuctionDetails {
		if err := m.AuctionDetails[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type AuctionGet struct {
	Roleid     int64
	UclientSid uint32
	AuctionId  int64
}

func (m *AuctionGet) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.AuctionId)
}

func (m *AuctionGet) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AuctionId = r.I64()
	return r.Err()
}

type AuctionGetRe struct {
	Retcode       uint32
	AuctionDetail AuctionDetail
	Roleid        int64
	UclientSid    uint32
}

func (m *AuctionGetRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	m.AuctionDetail.Encode(w)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *AuctionGetRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	if err := m.AuctionDetail.Decode(r); err != nil {
		return err
	}
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type AuctionBid struct {
	Roleid     int64
	UclientSid uint32
	AuctionId  uint32
}

func (m *AuctionBid) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.AuctionId)
}

func (m *AuctionBid) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AuctionId = r.U32()
	return r.Err()
}

type AuctionBidRe struct {
	Retcode    uint16
	Roleid     int64
	UclientSid uint32
	Info       AuctionInfo
}

func (m *AuctionBidRe) Encode(w *gnet.Writer) {
	w.U16(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Info.Encode(w)
}

func (m *AuctionBidRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U16()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	if err := m.Info.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AuctionClose struct {
	Roleid     int64
	AuctionId  uint32
	Reason     uint8
	UclientSid uint32
}

func (m *AuctionClose) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.AuctionId)
	w.U8(m.Reason)
	w.U32(m.UclientSid)
}

func (m *AuctionClose) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.AuctionId = r.U32()
	m.Reason = r.U8()
	m.UclientSid = r.U32()
	return r.Err()
}

type AuctionCloseRe struct {
	Retcode    uint16
	Roleid     int64
	UclientSid uint32
	AuctionId  uint32
	MailId     uint16
}

func (m *AuctionCloseRe) Encode(w *gnet.Writer) {
	w.U16(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.AuctionId)
	w.U16(m.MailId)
}

func (m *AuctionCloseRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U16()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AuctionId = r.U32()
	m.MailId = r.U16()
	return r.Err()
}

type AuctionList struct {
	Roleid     int64
	UclientSid uint32
	Begin      uint32
}

func (m *AuctionList) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.Begin)
}

func (m *AuctionList) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Begin = r.U32()
	return r.Err()
}

type AuctionOpenSelfShop struct {
	Roleid     int64
	UclientSid uint32
}

func (m *AuctionOpenSelfShop) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *AuctionOpenSelfShop) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type AuctionOpenSelfShopRe struct {
	Retcode            uint32
	Roleid             int64
	UclientSid         uint32
	AuctionDetails     []AuctionDetail
	AuctionMails       []Mail
	AuctionBarUnlocked uint8
}

func (m *AuctionOpenSelfShopRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.AuctionDetails)))
	for i := range m.AuctionDetails {
		m.AuctionDetails[i].Encode(w)
	}
	w.CompactUint(uint32(len(m.AuctionMails)))
	for i := range m.AuctionMails {
		m.AuctionMails[i].Encode(w)
	}
	w.U8(m.AuctionBarUnlocked)
}

func (m *AuctionOpenSelfShopRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n1 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n1) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.AuctionDetails = make([]AuctionDetail, n1)
	for i := range m.AuctionDetails {
		if err := m.AuctionDetails[i].Decode(r); err != nil {
			return err
		}
	}
	n2 := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n2) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.AuctionMails = make([]Mail, n2)
	for i := range m.AuctionMails {
		if err := m.AuctionMails[i].Decode(r); err != nil {
			return err
		}
	}
	m.AuctionBarUnlocked = r.U8()
	return r.Err()
}

type GAuctionOpen struct {
	Roleid     int64
	UclientSid uint32
	Info       AuctionInfo
	VipLevel   uint8
	Vdata      VitalRoleData
}

func (m *GAuctionOpen) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	m.Info.Encode(w)
	w.U8(m.VipLevel)
	m.Vdata.Encode(w)
}

func (m *GAuctionOpen) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	if err := m.Info.Decode(r); err != nil {
		return err
	}
	m.VipLevel = r.U8()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type GAuctionBid struct {
	Roleid     int64
	UclientSid uint32
	AuctionId  uint32
	Vdata      VitalRoleData
}

func (m *GAuctionBid) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U32(m.AuctionId)
	m.Vdata.Encode(w)
}

func (m *GAuctionBid) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AuctionId = r.U32()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AuctionReOpen struct {
	Roleid     int64
	UclientSid uint32
	MailId     uint16
	ItemId     uint32
	ItemCount  uint32
	Price      uint32
}

func (m *AuctionReOpen) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailId)
	w.U32(m.ItemId)
	w.U32(m.ItemCount)
	w.U32(m.Price)
}

func (m *AuctionReOpen) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailId = r.U16()
	m.ItemId = r.U32()
	m.ItemCount = r.U32()
	m.Price = r.U32()
	return r.Err()
}

type GAuctionReOpen struct {
	Roleid     int64
	UclientSid uint32
	MailId     uint16
	ItemId     uint32
	ItemCount  uint32
	VipLevel   uint8
	Price      uint32
	EndTime    int64
	Cost       uint32
	Vdata      VitalRoleData
}

func (m *GAuctionReOpen) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailId)
	w.U32(m.ItemId)
	w.U32(m.ItemCount)
	w.U8(m.VipLevel)
	w.U32(m.Price)
	w.I64(m.EndTime)
	w.U32(m.Cost)
	m.Vdata.Encode(w)
}

func (m *GAuctionReOpen) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailId = r.U16()
	m.ItemId = r.U32()
	m.ItemCount = r.U32()
	m.VipLevel = r.U8()
	m.Price = r.U32()
	m.EndTime = r.I64()
	m.Cost = r.U32()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type GetAuctionMailAttach struct {
	Roleid     int64
	UclientSid uint32
	MailId     uint16
}

func (m *GetAuctionMailAttach) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailId)
}

func (m *GetAuctionMailAttach) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailId = r.U16()
	return r.Err()
}

type GetAuctionMailAttachRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	MailId     uint16
	HaveCash   uint8
}

func (m *GetAuctionMailAttachRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailId)
	w.U8(m.HaveCash)
}

func (m *GetAuctionMailAttachRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailId = r.U16()
	m.HaveCash = r.U8()
	return r.Err()
}

type GGetAuctionMailAttach struct {
	Roleid     int64
	UclientSid uint32
	MailId     uint16
	Vdata      VitalRoleData
}

func (m *GGetAuctionMailAttach) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailId)
	m.Vdata.Encode(w)
}

func (m *GGetAuctionMailAttach) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailId = r.U16()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AuctionReOpenRe struct {
	Retcode       uint32
	Roleid        int64
	UclientSid    uint32
	MailId        uint16
	AuctionDetail AuctionDetail
}

func (m *AuctionReOpenRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U16(m.MailId)
	m.AuctionDetail.Encode(w)
}

func (m *AuctionReOpenRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.MailId = r.U16()
	if err := m.AuctionDetail.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type AuctionNotify struct {
	Roleid     int64
	UclientSid uint32
}

func (m *AuctionNotify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *AuctionNotify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type UnlockAuctionBar struct {
	Roleid     int64
	UclientSid uint32
	Bars       uint8
}

func (m *UnlockAuctionBar) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.Bars)
}

func (m *UnlockAuctionBar) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Bars = r.U8()
	return r.Err()
}

type GUnlockAuctionBar struct {
	Roleid     int64
	UclientSid uint32
	Bars       uint8
	Vdata      VitalRoleData
}

func (m *GUnlockAuctionBar) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.Bars)
	m.Vdata.Encode(w)
}

func (m *GUnlockAuctionBar) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Bars = r.U8()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type UnlockAuctionBarRe struct {
	Retcode            uint32
	Roleid             int64
	UclientSid         uint32
	AuctionBarUnlocked uint8
}

func (m *UnlockAuctionBarRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.AuctionBarUnlocked)
}

func (m *UnlockAuctionBarRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.AuctionBarUnlocked = r.U8()
	return r.Err()
}

// --- Marriage / Couple Protocols (871..898) ---

type GetEngagedRequest struct {
	Requestor int64
	Target    int64
}

func (m *GetEngagedRequest) Encode(w *gnet.Writer) {
	w.I64(m.Requestor)
	w.I64(m.Target)
}

func (m *GetEngagedRequest) Decode(r *gnet.Reader) error {
	m.Requestor = r.I64()
	m.Target = r.I64()
	return r.Err()
}

type GetEngagedNotifyReq struct {
	Requestor  int64
	Target     int64
	UclientSid uint32
}

func (m *GetEngagedNotifyReq) Encode(w *gnet.Writer) {
	w.I64(m.Requestor)
	w.I64(m.Target)
	w.U32(m.UclientSid)
}

func (m *GetEngagedNotifyReq) Decode(r *gnet.Reader) error {
	m.Requestor = r.I64()
	m.Target = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetEngagedNotifyRes struct {
	Retcode int32
}

func (m *GetEngagedNotifyRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
}

func (m *GetEngagedNotifyRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type GetEngagedResponse struct {
	Retcode    int32
	Requestor  int64
	Target     int64
	UclientSid uint32
}

func (m *GetEngagedResponse) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Requestor)
	w.I64(m.Target)
	w.U32(m.UclientSid)
}

func (m *GetEngagedResponse) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Requestor = r.I64()
	m.Target = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type MarryInfoNotify struct {
	MarryId      int64
	MarryStatus  int8
	SpouseId     int64
	Roleid       int64
	Intimacy     int32
	WeddingIndex int32
}

func (m *MarryInfoNotify) Encode(w *gnet.Writer) {
	w.I64(m.MarryId)
	w.I8(m.MarryStatus)
	w.I64(m.SpouseId)
	w.I64(m.Roleid)
	w.I32(m.Intimacy)
	w.I32(m.WeddingIndex)
}

func (m *MarryInfoNotify) Decode(r *gnet.Reader) error {
	m.MarryId = r.I64()
	m.MarryStatus = r.I8()
	m.SpouseId = r.I64()
	m.Roleid = r.I64()
	m.Intimacy = r.I32()
	m.WeddingIndex = r.I32()
	return r.Err()
}

type RemoveEngagement struct {
	Roleid     int64
	Flag       int32
	UclientSid uint32
}

func (m *RemoveEngagement) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Flag)
	w.U32(m.UclientSid)
}

func (m *RemoveEngagement) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flag = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type RemoveEngagementRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
}

func (m *RemoveEngagementRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *RemoveEngagementRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type SelectWedding struct {
	Roleid int64
	Index  int32
	Vdata  VitalRoleData
}

func (m *SelectWedding) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Index)
	m.Vdata.Encode(w)
}

func (m *SelectWedding) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Index = r.I32()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type SyncCoupleInfoToClient struct {
	Roleid     int64
	Member     CoupleMember
	UclientSid uint32
	Handle     int32
}

func (m *SyncCoupleInfoToClient) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	m.Member.Encode(w)
	w.U32(m.UclientSid)
	w.I32(m.Handle)
}

func (m *SyncCoupleInfoToClient) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	if err := m.Member.Decode(r); err != nil {
		return err
	}
	m.UclientSid = r.U32()
	m.Handle = r.I32()
	return r.Err()
}

type GetMarriedRequest struct {
	Requestor int64
	Target    int64
}

func (m *GetMarriedRequest) Encode(w *gnet.Writer) {
	w.I64(m.Requestor)
	w.I64(m.Target)
}

func (m *GetMarriedRequest) Decode(r *gnet.Reader) error {
	m.Requestor = r.I64()
	m.Target = r.I64()
	return r.Err()
}

type GetMarriedNotifyReq struct {
	Requestor  int64
	Target     int64
	UclientSid uint32
}

func (m *GetMarriedNotifyReq) Encode(w *gnet.Writer) {
	w.I64(m.Requestor)
	w.I64(m.Target)
	w.U32(m.UclientSid)
}

func (m *GetMarriedNotifyReq) Decode(r *gnet.Reader) error {
	m.Requestor = r.I64()
	m.Target = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetMarriedNotifyRes struct {
	Retcode int32
}

func (m *GetMarriedNotifyRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
}

func (m *GetMarriedNotifyRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type GetMarriedResponse struct {
	Retcode    int32
	Requestor  int64
	Target     int64
	UclientSid uint32
}

func (m *GetMarriedResponse) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Requestor)
	w.I64(m.Target)
	w.U32(m.UclientSid)
}

func (m *GetMarriedResponse) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Requestor = r.I64()
	m.Target = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type Divorce struct {
	Roleid     int64
	Flag       int32
	UclientSid uint32
}

func (m *Divorce) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Flag)
	w.U32(m.UclientSid)
}

func (m *Divorce) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Flag = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type DivorceRe struct {
	Retcode    int32
	Roleid     int64
	UclientSid uint32
}

func (m *DivorceRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *DivorceRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type WeddingInvitation struct {
	Roleid       int64
	UclientSid   uint32
	Receiver     int64
	Title        []byte
	Context      []byte
	Location     int32
	AttachObjPos int32
	AttachObjNum int32
	ReceiverName []byte
	SenderName   []byte
	Time         int64
	Vdata        []byte
	Flag         uint32
}

func (m *WeddingInvitation) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.I64(m.Receiver)
	w.Octets(m.Title)
	w.Octets(m.Context)
	w.I32(m.Location)
	w.I32(m.AttachObjPos)
	w.I32(m.AttachObjNum)
	w.Octets(m.ReceiverName)
	w.Octets(m.SenderName)
	w.I64(m.Time)
	w.Octets(m.Vdata)
	w.U32(m.Flag)
}

func (m *WeddingInvitation) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.Receiver = r.I64()
	m.Title = r.Octets()
	m.Context = r.Octets()
	m.Location = r.I32()
	m.AttachObjPos = r.I32()
	m.AttachObjNum = r.I32()
	m.ReceiverName = r.Octets()
	m.SenderName = r.Octets()
	m.Time = r.I64()
	m.Vdata = r.Octets()
	m.Flag = r.U32()
	return r.Err()
}

type GetWeddingIndex struct {
	Roleid int64
}

func (m *GetWeddingIndex) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *GetWeddingIndex) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type GetWeddingIndexRe struct {
	WeddingIndex int32
	Roleid       int64
}

func (m *GetWeddingIndexRe) Encode(w *gnet.Writer) {
	w.I32(m.WeddingIndex)
	w.I64(m.Roleid)
}

func (m *GetWeddingIndexRe) Decode(r *gnet.Reader) error {
	m.WeddingIndex = r.I32()
	m.Roleid = r.I64()
	return r.Err()
}

type SendCoupleModify struct {
	Roleid      int64
	Intimacy    int32
	IntimacyInc int32
}

func (m *SendCoupleModify) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Intimacy)
	w.I32(m.IntimacyInc)
}

func (m *SendCoupleModify) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Intimacy = r.I32()
	m.IntimacyInc = r.I32()
	return r.Err()
}

type SyncSelectWedding struct {
	Roleid int64
	Cost   int32
}

func (m *SyncSelectWedding) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Cost)
}

func (m *SyncSelectWedding) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Cost = r.I32()
	return r.Err()
}

type SyncWeddingInvitation struct {
	Roleid int64
	Cost   int32
}

func (m *SyncWeddingInvitation) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Cost)
}

func (m *SyncWeddingInvitation) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Cost = r.I32()
	return r.Err()
}

type GetEngageReq struct {
	Requestor int64
	Target    int64
}

func (m *GetEngageReq) Encode(w *gnet.Writer) {
	w.I64(m.Requestor)
	w.I64(m.Target)
}

func (m *GetEngageReq) Decode(r *gnet.Reader) error {
	m.Requestor = r.I64()
	m.Target = r.I64()
	return r.Err()
}

type GetEngageRes struct {
	Retcode int32
}

func (m *GetEngageRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
}

func (m *GetEngageRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type GetMarriedReq struct {
	Requestor  int64
	Target     int64
	UclientSid uint32
}

func (m *GetMarriedReq) Encode(w *gnet.Writer) {
	w.I64(m.Requestor)
	w.I64(m.Target)
	w.U32(m.UclientSid)
}

func (m *GetMarriedReq) Decode(r *gnet.Reader) error {
	m.Requestor = r.I64()
	m.Target = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetMarriedRes struct {
	Retcode int32
}

func (m *GetMarriedRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
}

func (m *GetMarriedRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	return r.Err()
}

type FormMarriageRelation struct {
	MarryId      int64
	MarryStatus  int8
	SpouseId     int64
	Roleid       int64
	WeddingIndex int32
}

func (m *FormMarriageRelation) Encode(w *gnet.Writer) {
	w.I64(m.MarryId)
	w.I8(m.MarryStatus)
	w.I64(m.SpouseId)
	w.I64(m.Roleid)
	w.I32(m.WeddingIndex)
}

func (m *FormMarriageRelation) Decode(r *gnet.Reader) error {
	m.MarryId = r.I64()
	m.MarryStatus = r.I8()
	m.SpouseId = r.I64()
	m.Roleid = r.I64()
	m.WeddingIndex = r.I32()
	return r.Err()
}

type GetCoupleLineInfoReq struct {
	Roleid   int64
	SpouseId int64
}

func (m *GetCoupleLineInfoReq) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I64(m.SpouseId)
}

func (m *GetCoupleLineInfoReq) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.SpouseId = r.I64()
	return r.Err()
}

type GetCoupleLineInfoRes struct {
	Retcode    int32
	LineId     int32
	WorldTid   int32
	X          float32
	Y          float32
	Z          float32
	IsPathMove int8
}

func (m *GetCoupleLineInfoRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I32(m.LineId)
	w.I32(m.WorldTid)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
	w.I8(m.IsPathMove)
}

func (m *GetCoupleLineInfoRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.LineId = r.I32()
	m.WorldTid = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	m.IsPathMove = r.I8()
	return r.Err()
}

type GetCouplePosInfoReq struct {
	Roleid int64
}

func (m *GetCouplePosInfoReq) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *GetCouplePosInfoReq) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type GetCouplePosInfoRes struct {
	Retcode    int32
	WorldTid   int32
	X          float32
	Y          float32
	Z          float32
	IsPathMove int8
}

func (m *GetCouplePosInfoRes) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I32(m.WorldTid)
	w.F32(m.X)
	w.F32(m.Y)
	w.F32(m.Z)
	w.I8(m.IsPathMove)
}

func (m *GetCouplePosInfoRes) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.WorldTid = r.I32()
	m.X = r.F32()
	m.Y = r.F32()
	m.Z = r.F32()
	m.IsPathMove = r.I8()
	return r.Err()
}

// --- RedPacket Protocols (3001..3011) ---

type PlayerSendRedPacket struct {
	SenderId      int64
	PacketContent RedPacketContent
	Vdata         VitalRoleData
}

func (m *PlayerSendRedPacket) Encode(w *gnet.Writer) {
	w.I64(m.SenderId)
	m.PacketContent.Encode(w)
	m.Vdata.Encode(w)
}

func (m *PlayerSendRedPacket) Decode(r *gnet.Reader) error {
	m.SenderId = r.I64()
	if err := m.PacketContent.Decode(r); err != nil {
		return err
	}
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type PlayerSendRedPacketRe struct {
	Retcode    int32
	PacketId   uint32
	PacketType uint32
	SenderId   int64
	SendAmount int32
}

func (m *PlayerSendRedPacketRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.U32(m.PacketId)
	w.U32(m.PacketType)
	w.I64(m.SenderId)
	w.I32(m.SendAmount)
}

func (m *PlayerSendRedPacketRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.PacketId = r.U32()
	m.PacketType = r.U32()
	m.SenderId = r.I64()
	m.SendAmount = r.I32()
	return r.Err()
}

type PlayerReceiveRedPacket struct {
	ReceiverId int64
	PacketId   uint32
	Vdata      VitalRoleData
}

func (m *PlayerReceiveRedPacket) Encode(w *gnet.Writer) {
	w.I64(m.ReceiverId)
	w.U32(m.PacketId)
	m.Vdata.Encode(w)
}

func (m *PlayerReceiveRedPacket) Decode(r *gnet.Reader) error {
	m.ReceiverId = r.I64()
	m.PacketId = r.U32()
	if err := m.Vdata.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type PlayerReceiveRedPacketRe struct {
	Retcode        int32
	ReceiverId     int64
	PacketId       uint32
	ReceivedAmount int32
	PacketStatus   int32
}

func (m *PlayerReceiveRedPacketRe) Encode(w *gnet.Writer) {
	w.I32(m.Retcode)
	w.I64(m.ReceiverId)
	w.U32(m.PacketId)
	w.I32(m.ReceivedAmount)
	w.I32(m.PacketStatus)
}

func (m *PlayerReceiveRedPacketRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.I32()
	m.ReceiverId = r.I64()
	m.PacketId = r.U32()
	m.ReceivedAmount = r.I32()
	m.PacketStatus = r.I32()
	return r.Err()
}

type QueryRedPacketDetail struct {
	Roleid   int64
	PacketId uint32
}

func (m *QueryRedPacketDetail) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.PacketId)
}

func (m *QueryRedPacketDetail) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.PacketId = r.U32()
	return r.Err()
}

type RedPacketDetail struct {
	Id               uint32
	Sender           RedPacketSenderInfo
	TotalNum         int32
	ReceivedNum      int32
	LuckiestReceiver RedPacketReceiverInfo
	ReceiverList     []RedPacketReceiverInfo
}

func (m *RedPacketDetail) Encode(w *gnet.Writer) {
	w.U32(m.Id)
	m.Sender.Encode(w)
	w.I32(m.TotalNum)
	w.I32(m.ReceivedNum)
	m.LuckiestReceiver.Encode(w)
	w.CompactUint(uint32(len(m.ReceiverList)))
	for i := range m.ReceiverList {
		m.ReceiverList[i].Encode(w)
	}
}

func (m *RedPacketDetail) Decode(r *gnet.Reader) error {
	m.Id = r.U32()
	if err := m.Sender.Decode(r); err != nil {
		return err
	}
	m.TotalNum = r.I32()
	m.ReceivedNum = r.I32()
	if err := m.LuckiestReceiver.Decode(r); err != nil {
		return err
	}
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.ReceiverList = make([]RedPacketReceiverInfo, n)
	for i := range m.ReceiverList {
		if err := m.ReceiverList[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type QueryRedPacketDetailRe struct {
	Roleid       int64
	PacketDetail RedPacketDetail
}

func (m *QueryRedPacketDetailRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	m.PacketDetail.Encode(w)
}

func (m *QueryRedPacketDetailRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	if err := m.PacketDetail.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type RefreshRedPacket struct {
	Channel     uint8
	PacketBrief RedPacketBriefEntry
}

func (m *RefreshRedPacket) Encode(w *gnet.Writer) {
	w.U8(m.Channel)
	m.PacketBrief.Encode(w)
}

func (m *RefreshRedPacket) Decode(r *gnet.Reader) error {
	m.Channel = r.U8()
	if err := m.PacketBrief.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

// --- Stage A: Arena, ChaosMaze, and Camp Protocols ---

type SyncArenaData struct {
	Roleid    int64
	ArenaData []byte
}

func (m *SyncArenaData) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.Octets(m.ArenaData)
}

func (m *SyncArenaData) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.ArenaData = r.Octets()
	return r.Err()
}

type GetArenaInfo struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetArenaInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetArenaInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetArenaInfoRe struct {
	Roleid             int64
	ArenaRank          int32
	ArenaStatus        int32
	ArenaDayWin        int32
	ArenaDayTotal      int32
	ArenaWeekWin       int32
	ArenaWeekTotal     int32
	ArenaBestDayWin    int32
	ArenaBestDayTotal  int32
	ArenaBestWeekWin   int32
	ArenaBestWeekTotal int32
	ArenaResetTimes    int32
	UclientSid         uint32
}

func (m *GetArenaInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.ArenaRank)
	w.I32(m.ArenaStatus)
	w.I32(m.ArenaDayWin)
	w.I32(m.ArenaDayTotal)
	w.I32(m.ArenaWeekWin)
	w.I32(m.ArenaWeekTotal)
	w.I32(m.ArenaBestDayWin)
	w.I32(m.ArenaBestDayTotal)
	w.I32(m.ArenaBestWeekWin)
	w.I32(m.ArenaBestWeekTotal)
	w.I32(m.ArenaResetTimes)
	w.U32(m.UclientSid)
}

func (m *GetArenaInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.ArenaRank = r.I32()
	m.ArenaStatus = r.I32()
	m.ArenaDayWin = r.I32()
	m.ArenaDayTotal = r.I32()
	m.ArenaWeekWin = r.I32()
	m.ArenaWeekTotal = r.I32()
	m.ArenaBestDayWin = r.I32()
	m.ArenaBestDayTotal = r.I32()
	m.ArenaBestWeekWin = r.I32()
	m.ArenaBestWeekTotal = r.I32()
	m.ArenaResetTimes = r.I32()
	m.UclientSid = r.U32()
	return r.Err()
}

type ChaosMazeRegister struct {
	LineID             int32
	WorldType          int32
	WorldID            int32
	WorldTID           int32
	WorldPriority      int32
	PlayerCount        int32
	MaxPlayerCount     int32
	LinePlayerCount    int32
	LineMaxPlayerCount int32
}

func (m *ChaosMazeRegister) Encode(w *gnet.Writer) {
	w.I32(m.LineID)
	w.I32(m.WorldType)
	w.I32(m.WorldID)
	w.I32(m.WorldTID)
	w.I32(m.WorldPriority)
	w.I32(m.PlayerCount)
	w.I32(m.MaxPlayerCount)
	w.I32(m.LinePlayerCount)
	w.I32(m.LineMaxPlayerCount)
}

func (m *ChaosMazeRegister) Decode(r *gnet.Reader) error {
	m.LineID = r.I32()
	m.WorldType = r.I32()
	m.WorldID = r.I32()
	m.WorldTID = r.I32()
	m.WorldPriority = r.I32()
	m.PlayerCount = r.I32()
	m.MaxPlayerCount = r.I32()
	m.LinePlayerCount = r.I32()
	m.LineMaxPlayerCount = r.I32()
	return r.Err()
}

type ChaosMazeLeave struct {
	Roleid int64
}

func (m *ChaosMazeLeave) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *ChaosMazeLeave) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type SyncChaosMazeStatus struct {
	Status int32
}

func (m *SyncChaosMazeStatus) Encode(w *gnet.Writer) {
	w.I32(m.Status)
}

func (m *SyncChaosMazeStatus) Decode(r *gnet.Reader) error {
	m.Status = r.I32()
	return r.Err()
}

type ChaosMazeEnterRe struct {
	Roleid  int64
	Retcode int32
}

func (m *ChaosMazeEnterRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.I32(m.Retcode)
}

func (m *ChaosMazeEnterRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.Retcode = r.I32()
	return r.Err()
}

type CampRewardState struct {
	RewardState uint8
}

func (m *CampRewardState) Encode(w *gnet.Writer) {
	w.U8(m.RewardState)
}

func (m *CampRewardState) Decode(r *gnet.Reader) error {
	m.RewardState = r.U8()
	return r.Err()
}

type CampRewards struct {
	RewardLevel  uint8
	RewardsState []CampRewardState
}

func (m *CampRewards) Encode(w *gnet.Writer) {
	w.U8(m.RewardLevel)
	w.CompactUint(uint32(len(m.RewardsState)))
	for i := range m.RewardsState {
		m.RewardsState[i].Encode(w)
	}
}

func (m *CampRewards) Decode(r *gnet.Reader) error {
	m.RewardLevel = r.U8()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.RewardsState = make([]CampRewardState, n)
	for i := range m.RewardsState {
		if err := m.RewardsState[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type CampBoomInfo struct {
	CampID uint8
	Boom   uint32
}

func (m *CampBoomInfo) Encode(w *gnet.Writer) {
	w.U8(m.CampID)
	w.U32(m.Boom)
}

func (m *CampBoomInfo) Decode(r *gnet.Reader) error {
	m.CampID = r.U8()
	m.Boom = r.U32()
	return r.Err()
}

type CampRoleRank struct {
	Rank   uint8
	CampID uint8
	Prof   uint8
	Gender uint8
	Name   []byte
	Score  int32
}

func (m *CampRoleRank) Encode(w *gnet.Writer) {
	w.U8(m.Rank)
	w.U8(m.CampID)
	w.U8(m.Prof)
	w.U8(m.Gender)
	w.Octets(m.Name)
	w.I32(m.Score)
}

func (m *CampRoleRank) Decode(r *gnet.Reader) error {
	m.Rank = r.U8()
	m.CampID = r.U8()
	m.Prof = r.U8()
	m.Gender = r.U8()
	m.Name = r.Octets()
	m.Score = r.I32()
	return r.Err()
}

type CampMyRank struct {
	Rank  uint8
	Score int32
}

func (m *CampMyRank) Encode(w *gnet.Writer) {
	w.U8(m.Rank)
	w.I32(m.Score)
}

func (m *CampMyRank) Decode(r *gnet.Reader) error {
	m.Rank = r.U8()
	m.Score = r.I32()
	return r.Err()
}

type GGetCampInfo struct {
	Roleid       int64
	RewardsState []CampRewardState
}

func (m *GGetCampInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.CompactUint(uint32(len(m.RewardsState)))
	for i := range m.RewardsState {
		m.RewardsState[i].Encode(w)
	}
}

func (m *GGetCampInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.RewardsState = make([]CampRewardState, n)
	for i := range m.RewardsState {
		if err := m.RewardsState[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GetCampInfoRe struct {
	Roleid      int64
	UclientSid  uint32
	CampScores  []CampScoreInfo
	CampRewards CampRewards
	EndWeek     int32
}

func (m *GetCampInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.CampScores)))
	for i := range m.CampScores {
		m.CampScores[i].Encode(w)
	}
	m.CampRewards.Encode(w)
	w.I32(m.EndWeek)
}

func (m *GetCampInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampScores = make([]CampScoreInfo, n)
	for i := range m.CampScores {
		if err := m.CampScores[i].Decode(r); err != nil {
			return err
		}
	}
	if err := m.CampRewards.Decode(r); err != nil {
		return err
	}
	m.EndWeek = r.I32()
	return r.Err()
}

type JoinCamp struct {
	Roleid     int64
	UclientSid uint32
	CampID     uint8
}

func (m *JoinCamp) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.U8(m.CampID)
}

func (m *JoinCamp) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	m.CampID = r.U8()
	return r.Err()
}

type JoinCampRe struct {
	Retcode    uint32
	Roleid     int64
	UclientSid uint32
	CampScores []CampScoreInfo
	Rewards    CampRewards
}

func (m *JoinCampRe) Encode(w *gnet.Writer) {
	w.U32(m.Retcode)
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.CampScores)))
	for i := range m.CampScores {
		m.CampScores[i].Encode(w)
	}
	m.Rewards.Encode(w)
}

func (m *JoinCampRe) Decode(r *gnet.Reader) error {
	m.Retcode = r.U32()
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampScores = make([]CampScoreInfo, n)
	for i := range m.CampScores {
		if err := m.CampScores[i].Decode(r); err != nil {
			return err
		}
	}
	if err := m.Rewards.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type GetAllCampInfo struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetAllCampInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetAllCampInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetAllCampInfoRe struct {
	Roleid        int64
	UclientSid    uint32
	CampBoomInfos []CampBoomInfo
}

func (m *GetAllCampInfoRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.CampBoomInfos)))
	for i := range m.CampBoomInfos {
		m.CampBoomInfos[i].Encode(w)
	}
}

func (m *GetAllCampInfoRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampBoomInfos = make([]CampBoomInfo, n)
	for i := range m.CampBoomInfos {
		if err := m.CampBoomInfos[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type GAddCampRes struct {
	Roleid  int64
	CampID  uint8
	ResType uint8
	ResNum  int32
}

func (m *GAddCampRes) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.CampID)
	w.U8(m.ResType)
	w.I32(m.ResNum)
}

func (m *GAddCampRes) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.CampID = r.U8()
	m.ResType = r.U8()
	m.ResNum = r.I32()
	return r.Err()
}

type GSyncCampInfo struct {
	Roleid int64
}

func (m *GSyncCampInfo) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *GSyncCampInfo) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type GetCampRoleRank struct {
	Roleid     int64
	UclientSid uint32
}

func (m *GetCampRoleRank) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
}

func (m *GetCampRoleRank) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	return r.Err()
}

type GetCampRoleRankRe struct {
	Roleid     int64
	UclientSid uint32
	RoleRanks  []CampRoleRank
	MyRank     CampMyRank
}

func (m *GetCampRoleRankRe) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U32(m.UclientSid)
	w.CompactUint(uint32(len(m.RoleRanks)))
	for i := range m.RoleRanks {
		m.RoleRanks[i].Encode(w)
	}
	m.MyRank.Encode(w)
}

func (m *GetCampRoleRankRe) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.UclientSid = r.U32()
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.RoleRanks = make([]CampRoleRank, n)
	for i := range m.RoleRanks {
		if err := m.RoleRanks[i].Decode(r); err != nil {
			return err
		}
	}
	if err := m.MyRank.Decode(r); err != nil {
		return err
	}
	return r.Err()
}

type GGetAllCampScore struct {
	Reserved int64
}

func (m *GGetAllCampScore) Encode(w *gnet.Writer) {
	w.I64(m.Reserved)
}

func (m *GGetAllCampScore) Decode(r *gnet.Reader) error {
	m.Reserved = r.I64()
	return r.Err()
}

type AllCampScoreSync struct {
	CampScores []CampScoreInfo
}

func (m *AllCampScoreSync) Encode(w *gnet.Writer) {
	w.CompactUint(uint32(len(m.CampScores)))
	for i := range m.CampScores {
		m.CampScores[i].Encode(w)
	}
}

func (m *AllCampScoreSync) Decode(r *gnet.Reader) error {
	n := r.CompactUint()
	if r.Err() != nil {
		return r.Err()
	}
	if int(n) > r.Remaining() {
		r.SetErr(gnet.ErrShort)
		return r.Err()
	}
	m.CampScores = make([]CampScoreInfo, n)
	for i := range m.CampScores {
		if err := m.CampScores[i].Decode(r); err != nil {
			return err
		}
	}
	return r.Err()
}

type CampSync struct {
	Roleid    int64
	CampID    uint8
	NeedClear bool
}

func (m *CampSync) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
	w.U8(m.CampID)
	if m.NeedClear {
		w.U8(1)
	} else {
		w.U8(0)
	}
}

func (m *CampSync) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	m.CampID = r.U8()
	m.NeedClear = r.U8() != 0
	return r.Err()
}

type ClearCampRewardState struct {
	Roleid int64
}

func (m *ClearCampRewardState) Encode(w *gnet.Writer) {
	w.I64(m.Roleid)
}

func (m *ClearCampRewardState) Decode(r *gnet.Reader) error {
	m.Roleid = r.I64()
	return r.Err()
}

type NotifyCampStatus struct {
	Status int32
	LineID int32
	InstID int32
}

func (m *NotifyCampStatus) Encode(w *gnet.Writer) {
	w.I32(m.Status)
	w.I32(m.LineID)
	w.I32(m.InstID)
}

func (m *NotifyCampStatus) Decode(r *gnet.Reader) error {
	m.Status = r.I32()
	m.LineID = r.I32()
	m.InstID = r.I32()
	return r.Err()
}
