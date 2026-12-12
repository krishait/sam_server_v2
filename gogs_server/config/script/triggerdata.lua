TriggerGroup = {}
--584
TriggerGroup[1] = {
        name = "测试1-自身血量小于50%时，逃跑",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {2,1,0,0},
        CondParam = {{12,.5,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {10,0,0,0,0,0,0}, Target = {5, 0}},[2] = {Param = {0,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[2] = {
        name = "测试2-被技能攻击，自消失",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {5,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {18,0,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {18,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[3] = {
        name = "测试创建触发器",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {5,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {10,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[4] = {
        name = "测试血量80%以下召唤",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {12,.8,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,17,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[5] = {
        name = "进入战斗，激活控制器1、2、3，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,1,0,-5,88.4,-48.7,0}, Target = {0, 0}},[2] = {Param = {16,2,0,-5,88.4,-53.3,0}, Target = {0, 0}},[3] = {Param = {16,3,0,3.9,88.4,-49.5,0}, Target = {0, 0}},[4] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[6] = {
        name = "进入战斗，激活控制器4、5、7，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,4,0,3.9,88.4,-79.9,0}, Target = {0, 0}},[2] = {Param = {16,5,0,3.9,88.4,-87.2,0}, Target = {0, 0}},[3] = {Param = {16,7,0,0,0,0,0}, Target = {0, 0}},[4] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[7] = {
        name = "死亡召唤３个天使",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,18,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,19,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[8] = {
        name = "定时器1到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[9] = {
        name = "定时器1到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[10] = {
        name = "进入战斗，创建定时器1,激活控制器6",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,6,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[11] = {
        name = "定时器1到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[12] = {
        name = "进入战斗，激活控制器8、9、10、11，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,8,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,9,0,0,0,0,0}, Target = {0, 0}},[3] = {Param = {16,10,0,0,0,0,0}, Target = {0, 0}},[4] = {Param = {16,11,0,0,0,0,0}, Target = {0, 0}},[5] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[13] = {
        name = "定时器1到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[14] = {
        name = "进入战斗，激活控制器12、13，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,12,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,13,0,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[15] = {
        name = "定时器1到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[16] = {
        name = "进入战斗，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[17] = {
        name = "定时器1到时，使用技能1，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,9,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,13,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[18] = {
        name = "定时器2到时，使用技能1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,9,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[19] = {
        name = "血量低于60%后，创建定时器3，使用技能2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.6,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,3,5,1,0,0,0}, Target = {0, 0}},[2] = {Param = {1,10,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[20] = {
        name = "定时器3到时，使用技能3，创建定时器4",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,4,20,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[21] = {
        name = "定时器4到时，使用技能3，召唤透明怪光柱",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[22] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[23] = {
        name = "定时器1到时，使用技能13，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,13,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[24] = {
        name = "定时器2到时，使用技能13",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,13,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[25] = {
        name = "出生后，使用技能14，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,4.5,1,0,0,0}, Target = {0, 0}},[2] = {Param = {1,14,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[26] = {
        name = "进入战斗开始掉落金币",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {39,4847,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[27] = {
        name = "定时器2到时，激活控制器6、14、15、16",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,6,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,14,0,0,0,0,0}, Target = {0, 0}},[3] = {Param = {16,15,0,0,0,0,0}, Target = {0, 0}},[4] = {Param = {16,16,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[28] = {
        name = "进入战斗后，创建定时器1，创建定时器2，创建定时器4，创建定时器6",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,13,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,17,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,4,7,1,0,0,0}, Target = {0, 0}},[4] = {Param = {8,6,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[29] = {
        name = "定时器1到时，使用技能头槌",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[30] = {
        name = "定时器2到时，使用技能龙车光环,创建定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,0,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,3,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[31] = {
        name = "定时器3到时，移动（龙车开始）",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {10,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[32] = {
        name = "定时器4到时，使用技能龙卷，创建定时器5",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,5,16,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[33] = {
        name = "定时器5到时，使用技能龙卷",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[34] = {
        name = "定时器6到时，使用技能沙痰",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,6,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {2, 0}},}
}
TriggerGroup[35] = {
        name = "当血量降至60%后，倒地，停止触发器29、30、31、32、33、34，创建定时器7",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.6,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {6,29,0,0,0,0,0}, Target = {0, 0}},[3] = {Param = {6,30,0,0,0,0,0}, Target = {0, 0}},[4] = {Param = {6,31,0,0,0,0,0}, Target = {0, 0}},[5] = {Param = {6,32,0,0,0,0,0}, Target = {0, 0}},[6] = {Param = {6,33,0,0,0,0,0}, Target = {0, 0}},[7] = {Param = {6,34,0,0,0,0,0}, Target = {0, 0}},[8] = {Param = {8,7,16,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[36] = {
        name = "定时器7到时，使用技能龙卷，创建定时器8",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,7,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,8,6,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[37] = {
        name = "定时器8到时，创建定时器9，创建定时器10，创建定时器11,创建定时器14",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,8,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,9,3,3,0,0,0}, Target = {0, 0}},[2] = {Param = {8,10,28,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,11,15,1,0,0,0}, Target = {0, 0}},[4] = {Param = {8,14,39,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[38] = {
        name = "定时器9到时，使用技能沙痰",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,9,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[39] = {
        name = "定时器10到时，创建定时器9",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,10,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,9,3,3,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[40] = {
        name = "定时器11到时，创建定时器12，创建定时器13",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,11,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {0,12,3,3,0,0,0}, Target = {0, 0}},[2] = {Param = {8,13,28,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[41] = {
        name = "定时器12到时，使用技能头槌",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,12,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[42] = {
        name = "定时器13到时，创建定时器12",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,13,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,12,3,3,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[43] = {
        name = "定时器14到时，使用技能龙车光环",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,14,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,11,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[44] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[45] = {
        name = "定时器1到时，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[46] = {
        name = "定时器2到时，使用技能扇形攻击，创建定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,39,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,6,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[47] = {
        name = "定时器3到时，使用技能扇形攻击",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,39,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[48] = {
        name = "进入战斗后，创建定时器1，场景参数1增加10",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},[2] = {Param = {24,1,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[49] = {
        name = "定时器1到时，使用技能扇形攻击，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,39,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[50] = {
        name = "定时器2到时，使用技能扇形攻击",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,39,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[51] = {
        name = "血量低于50%后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[52] = {
        name = "定时器1到时,使用技能钻地,创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,31,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,7,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[53] = {
        name = "定时器2到时,改变场景参数2增加10,切换路径231,创建定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {24,2,10,0,0,0,0}, Target = {0, 0}},[2] = {Param = {20,231,0,1,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[54] = {
        name = "定时器3到时,自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[55] = {
        name = "场景参数4",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[56] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[57] = {
        name = "定时器1到时，使用83号技能冲锋",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,83,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[58] = {
        name = "怪物出生创建定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[59] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[60] = {
        name = "定时器1到时，变身",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {41,166,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[61] = {
        name = "出生时，建立定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[62] = {
        name = "定时器1到时，使用技能199，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,199,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[63] = {
        name = "定时器2到时，使用技能199",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,199,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[64] = {
        name = "场景参",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {0,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[65] = {
        name = "测试触发器寒冰之棺",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,1,2,4},
        CondParam = {{11,1,5,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,213,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[66] = {
        name = "test",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {16,.6,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {18,5011,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[67] = {
        name = "新的触发器1020",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {0,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[68] = {
        name = "炼狱岛透明怪定时召唤BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,30,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[69] = {
        name = "炼狱岛透明怪定时召唤BUFF2",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,674,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[70] = {
        name = "进入战斗注册定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,10,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[71] = {
        name = "定时器1到时出发战斗时掉落物品",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {39,4847,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[72] = {
        name = "出生时注册定时器1心跳5次数1，定时器99心跳10",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,99,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[73] = {
        name = "定时器到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,939,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[74] = {
        name = "定时器1到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,940,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[75] = {
        name = "定时器到时 释放技能675",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,676,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[76] = {
        name = "进入战斗释放注册定时器2心跳17，定时器3心跳13，定时器4心跳9",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,17,100,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,13,100,0,0,0}, Target = {0, 0}},[3] = {Param = {8,4,9,100,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[77] = {
        name = "定时器2到时释放技能675",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,675,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[78] = {
        name = "定时器2到时释放技能676",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,676,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[79] = {
        name = "测试用策略触发器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,1,-2,3},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[80] = {
        name = "测试用策略触发器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {32,9,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[81] = {
        name = "出生创建2秒定时器-15级副本",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[82] = {
        name = "定时器到时判断场景参数2>=0-15级副本",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{23,2,1,-1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {32,9,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[83] = {
        name = "定时器到时判断场景参数大于0",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{23,2,1,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {32,9,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[84] = {
        name = "定时器到时判断场景参数大于1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{23,2,1,1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {32,9,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[85] = {
        name = "进入战斗释放技能637",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,637,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[86] = {
        name = "进入战斗后，创建1号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[87] = {
        name = "定时器1到时，使用扫尾245，创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,245,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[88] = {
        name = "定时器2到时，使用扫尾245",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,245,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[89] = {
        name = "进入战斗后，创建1号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[90] = {
        name = "定时器1到时，使用技能314，创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,314,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[91] = {
        name = "定时器2到时，使用技能314",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,314,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[92] = {
        name = "进入战斗后，创建1号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[93] = {
        name = "定时器1到时，使用技能313，创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,313,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,15,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[94] = {
        name = "定时器2到时，使用技能313",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,313,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[95] = {
        name = "进入战斗后，创建1号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[96] = {
        name = "定时器1到时，使用技能309，创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,309,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[97] = {
        name = "定时器2到时，使用技能309",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,309,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[98] = {
        name = "进入战斗后，创建1、2、3、4号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,15,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,20,0,0,0,0}, Target = {0, 0}},[4] = {Param = {8,4,25,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[99] = {
        name = "定时器1到时，使用技能236",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,236,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[100] = {
        name = "定时器2到时，使用技能237",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,237,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[101] = {
        name = "定时器3到时，使用技能236",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,236,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[102] = {
        name = "定时器4到时，使用技能235",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,235,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[103] = {
        name = "出生后，使用技能238",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,238,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[104] = {
        name = "战斗开始后，创建1、2、3、4号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,25,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,30,0,0,0,0}, Target = {0, 0}},[4] = {Param = {8,4,35,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[105] = {
        name = "定时器1到时，使用技能207",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,207,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[106] = {
        name = "定时器2到时，召唤796",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,796,0,0,0,0,1}, Target = {0, 0}},}
}
TriggerGroup[107] = {
        name = "定时器3到时，使用技能207",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,207,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[108] = {
        name = "定时器4到时，使用技能215",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,215,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[109] = {
        name = "出生后，开启113号控制器",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,113,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[110] = {
        name = "场景参数1大于3且小于9时，开启114号控制器",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 1,
        Event = {23,1,2,3},
        CondParam = {{23,1,-1,9}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,114,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[111] = {
        name = "场景参数1大于8且小于15时，开启115号控制器",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 1,
        Event = {23,1,2,6},
        CondParam = {{23,1,-1,15}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,116,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[112] = {
        name = "场景参数1大于14时，开启116号控制器",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {23,1,1,14},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,116,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[113] = {
        name = "出生后，使用技能212",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,212,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[114] = {
        name = "定时器1到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,949,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[115] = {
        name = "定时器1到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,950,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[116] = {
        name = "定时器1到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,951,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[117] = {
        name = "定时器2到时释放技能715",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,715,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[118] = {
        name = "定时器3到时释放技能716",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,716,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[119] = {
        name = "定时器4到时召唤怪物包5292（暂废）",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5292,0,0,0,0,10}, Target = {6, 0}},}
}
TriggerGroup[120] = {
        name = "定时器3到时释放技能717",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,717,1,1,0,0,0}, Target = {2, 0}},}
}
TriggerGroup[121] = {
        name = "定时器4到时召唤怪物包5293（暂废）",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5293,0,0,0,0,10}, Target = {0, 0}},}
}
TriggerGroup[122] = {
        name = "定时器3到时释放技能718",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,718,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[123] = {
        name = "定时器4到时召唤怪物包5294（暂废）",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5294,0,0,0,0,10}, Target = {0, 0}},}
}
TriggerGroup[124] = {
        name = "定时器2到时释放技能723",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,723,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[125] = {
        name = "定时器3到时释放技能724",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,724,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[126] = {
        name = "定时器4到时召唤怪物包5295",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5295,0,0,0,0,10}, Target = {0, 0}},}
}
TriggerGroup[127] = {
        name = "定时器2到时释放技能725",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,725,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[128] = {
        name = "定时器3到时释放技能（726）288",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,726,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[129] = {
        name = "定时器4到时召唤怪物包5296,5297",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5296,0,0,0,0,10}, Target = {0, 0}},[2] = {Param = {17,5297,0,0,0,0,10}, Target = {0, 0}},}
}
TriggerGroup[130] = {
        name = "出生注册定时器1用于释放技能自爆727",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[131] = {
        name = "定时器1到时释放技能自爆727",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,727,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[132] = {
        name = "定时器1到时释放技能aoe730",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,730,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[133] = {
        name = "定时器1到时释放技能炸弹自爆775",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,775,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,4,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[134] = {
        name = "定时器2到时释放技能728",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,728,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[135] = {
        name = "定时器3到时释放技能729",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,729,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[136] = {
        name = "定时器4到时召唤怪物包5298",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5298,0,0,0,0,10}, Target = {0, 0}},}
}
TriggerGroup[137] = {
        name = "定时器1到时喊话952",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,952,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[138] = {
        name = "定时器1到时喊话953",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,953,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[139] = {
        name = "进入战斗创建定时器2，3，4，5",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,21,100,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,17,100,0,0,0}, Target = {0, 0}},[3] = {Param = {8,4,13,100,0,0,0}, Target = {0, 0}},[4] = {Param = {8,5,9,100,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[140] = {
        name = "定时器2到时释放技能719",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,719,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[141] = {
        name = "定时器3到时释放技能720",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,720,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[142] = {
        name = "定时器4到时释放技能721",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,721,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[143] = {
        name = "定时器5到时释放技能722",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,722,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[144] = {
        name = "场景参数1等于1时改变阵营为9",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,1,0,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {32,9,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[145] = {
        name = "血量小于90%自爆",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.9,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,762,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[146] = {
        name = "出生创建无限循5秒间隔环定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[147] = {
        name = "定时器到时-锁敌",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {47,0,30,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[148] = {
        name = "定时器到时释放自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[149] = {
        name = "出生创建15秒循环定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,15,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[150] = {
        name = "定时器1到时释放技能774",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,774,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[151] = {
        name = "出生时，创建定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[152] = {
        name = "定时器1到时，使用魔化技能407",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,407,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[153] = {
        name = "进入战斗创建定时器1心跳5秒",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[154] = {
        name = "定时器1到时释放技能冲锋785",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,785,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[155] = {
        name = "检测血量百分比为60%时变身模板5554（释放技能786）",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.6,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,786,1,1,0,0,0}, Target = {6, 0}},[2] = {Param = {8,1,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[156] = {
        name = "定时器1到时释放技能割裂787",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,787,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[157] = {
        name = "场景参数99等于2自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,99,0,2},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[158] = {
        name = "进入战斗创建定时器1心跳3用于逃跑注册定时器2心跳22定时器3心跳25用于自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,7,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,22,1,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,25,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[159] = {
        name = "定时器到时逃跑",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {10,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[160] = {
        name = "血量低于50%时释放技能788无敌",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,788,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[161] = {
        name = "定时器1到时释放技能789无敌反伤",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,789,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[162] = {
        name = "血量低于70%时释放技能207召唤火球",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.7,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,207,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[163] = {
        name = "血量低于20%时释放技能791召唤毒水，注册定时器1心跳4次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,791,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,4,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[164] = {
        name = "出生时释放光环技能792并召唤怪物包5881花精灵",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,792,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {17,5881,0,0,0,0,5}, Target = {0, 0}},}
}
TriggerGroup[165] = {
        name = "血量低于50%释放技能794治疗",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,794,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[166] = {
        name = "出生时释放光环技能795",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,795,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[167] = {
        name = "定时器1到时释放技能796加攻减速",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,796,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[168] = {
        name = "血量到50%时释放技能797创建定时器1用于自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,797,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[169] = {
        name = "定时器1到时自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[170] = {
        name = "定时器1到时释放技能798",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,798,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[171] = {
        name = "定时器1到时释放技能799拉近玩家",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,799,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[172] = {
        name = "定时器1到时释放技能800直线眩晕",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,800,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[173] = {
        name = "定时器1到时释放技能801冲锋",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,801,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[174] = {
        name = "定时器1到时释放技能802召唤毒水",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,802,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[175] = {
        name = "定时器1到时召唤怪物包松鼠5877",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5877,0,0,0,0,3}, Target = {0, 0}},}
}
TriggerGroup[176] = {
        name = "定时器1到时召唤怪物包5876松果",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5876,0,0,0,0,3}, Target = {0, 0}},}
}
TriggerGroup[177] = {
        name = "血量降低至50%时召唤怪物包5878并修正强壮系数为1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5878,0,0,0,0,2}, Target = {0, 0}},[2] = {Param = {44,1,3600,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[178] = {
        name = "血量降低至50%时召唤怪物包5879并自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5879,0,0,0,0,2}, Target = {0, 0}},}
}
TriggerGroup[179] = {
        name = "血量降低至50%时召唤怪物包5880并自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5880,0,0,0,0,2}, Target = {0, 0}},}
}
TriggerGroup[180] = {
        name = "定时器1到时召唤怪物包5882",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5882,0,0,0,0,3}, Target = {0, 0}},}
}
TriggerGroup[181] = {
        name = "进入战斗注册定时器1心跳10次数2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,2,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[182] = {
        name = "定时器1到时召唤怪物包5883和5884",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5883,0,0,0,0,3}, Target = {0, 0}},[2] = {Param = {17,5884,0,0,0,0,3}, Target = {0, 0}},}
}
TriggerGroup[183] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[184] = {
        name = "定时器1到时，使用技能806，创建定时器2，喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,806,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[185] = {
        name = "定时器2到时，重置仇恨列表，使用技能806",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,806,1,1,0,0,0}, Target = {2, 0}},}
}
TriggerGroup[186] = {
        name = "被攻击时逃跑，创建定时器1心跳2，用于逃跑",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {10,0,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[187] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[188] = {
        name = "定时器1到时，使用技能811，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,811,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[189] = {
        name = "定时器2到时，使用技能811",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,811,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[190] = {
        name = "出生时召唤矿物包5011注册定时1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {18,5011,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[191] = {
        name = "出生注册定时器1心跳5次数无限",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[192] = {
        name = "定时器1到时释放技能786",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,786,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[193] = {
        name = "进入战斗创建定时器1心跳10次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[194] = {
        name = "进入战斗创建定时器1心跳5次数5",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,5,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[195] = {
        name = "进入战斗创建定时器2心跳5次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[196] = {
        name = "进入战斗创建定时器3心跳10次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,3,10,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[197] = {
        name = "进入战斗创建定时器4心跳15次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,4,15,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[198] = {
        name = "进入战斗创建定时器5心跳20次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,5,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[199] = {
        name = "进入战斗创建定时器6心跳25次数1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,6,25,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[200] = {
        name = "进入战斗创建定时器1心跳15次数2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,15,2,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[201] = {
        name = "定时器2到时调整强壮系数为0.9",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {44,.9,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[202] = {
        name = "定时器3到时调整强壮系数为0.8",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {44,.8,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[203] = {
        name = "定时器4到时调整强壮系数为0.6",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {44,.6,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[204] = {
        name = "定时器5到时调整强壮系数为0.5",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {44,.5,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[205] = {
        name = "定时器6到时调整强壮系数为0.3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,6,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {44,.3,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[206] = {
        name = "脱离战斗调整强壮系数为1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {4,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {44,1,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[207] = {
        name = "血量低于50%时喊话1642",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1642,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[208] = {
        name = "怪物死亡时喊话1649",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1649,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1001,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[209] = {
        name = "血量低于50%时喊话1643",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1643,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[210] = {
        name = "怪物死亡时喊话1650并新建定时器8用于刷新奥妮",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1650,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1002,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[211] = {
        name = "血量低于50%时喊话1644",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1644,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[212] = {
        name = "怪物死亡时喊话1651",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1651,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1003,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[213] = {
        name = "血量低于50%时喊话1645",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1645,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[214] = {
        name = "怪物死亡时喊话1652",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1652,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1005,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[215] = {
        name = "血量低于50%时喊话1646",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1646,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[216] = {
        name = "怪物死亡时喊话1653",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1653,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1006,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[217] = {
        name = "血量低于50%时喊话1647",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1647,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[218] = {
        name = "怪物死亡时喊话1654",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1654,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1007,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[219] = {
        name = "血量低于50%时喊话1648",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1648,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[220] = {
        name = "怪物死亡时喊话1655",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1655,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1004,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[221] = {
        name = "怪物出生释放技能189自杀，注册定时器1心跳3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,99,0,0,0}, Target = {0, 0}},[2] = {Param = {1,189,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[222] = {
        name = "定时器1到时释放技能189自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,189,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[223] = {
        name = "场景参数101大于等于15时，改变阵营",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,101,0,15},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {32,9,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[224] = {
        name = "进入战斗后，自杀",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[225] = {
        name = "进入战斗，使用技能827，创建1号定时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,827,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[226] = {
        name = "定时器1到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[227] = {
        name = "进入战斗后，使用技能849，创建1号定时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,849,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,1,4.5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[228] = {
        name = "定时器1到时，变身",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {41,6364,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[229] = {
        name = "进入战斗，使用技能850，创建1号定时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,850,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,1,4.5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[230] = {
        name = "定时器1到时，变身",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {41,6366,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[231] = {
        name = "战斗外，创建定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[232] = {
        name = "定时器1到时，使用技能851",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,851,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[233] = {
        name = "进入战斗后，关闭触发器231、232",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,231,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {6,232,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[234] = {
        name = "脱战后，开启触发器231、232",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {4,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {7,231,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {7,232,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[235] = {
        name = "出生时，将场景参数102设置为0",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {50,102,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[236] = {
        name = "血量降至75%时召唤怪物包6433",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.75,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6433,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[237] = {
        name = "血量降至50%时召唤怪物包6433",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6433,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,3,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[238] = {
        name = "进入战斗创建定时器1心跳30",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,30,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[239] = {
        name = "定时器1到时释放技能852提升防御",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,852,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[240] = {
        name = "场景参数4大于等于6时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,4,2,6},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[241] = {
        name = "场景参数5大于等于4时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,5,2,4},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[242] = {
        name = "进入战斗后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[243] = {
        name = "定时器1到时，释放技能857",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,857,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[244] = {
        name = "血量低于90%后，使用技能858，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.9,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,858,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[245] = {
        name = "定时器1到时，变身，变大",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {41,6604,0,0,0,0,0}, Target = {6, 0}},[2] = {Param = {44,2,99999,0,0,0,0}, Target = {6, 0}},[3] = {Param = {8,2,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[246] = {
        name = "使用技能867，创建1号定时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,867,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[247] = {
        name = "定时器1到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[248] = {
        name = "出生后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,6,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[249] = {
        name = "定时器1到时，使用技能264",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,264,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[250] = {
        name = "出生后创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[251] = {
        name = "定时器1到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[252] = {
        name = "boss出生创建定时器1用于喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[253] = {
        name = "boss进入战斗释放技能170并创建定时器2用于释放技能174",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,170,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[254] = {
        name = "定时器2到时释放技能174注册定时3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,174,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[255] = {
        name = "定时器3到时释放技能265注册定时4",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,265,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,4,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[256] = {
        name = "定时器4到时释放技能266注册定时5",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,266,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,5,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[257] = {
        name = "定时器5到时释放170注册定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,170,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[258] = {
        name = "定时器1到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1775,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[259] = {
        name = "boss血量低于50%时喊话1776",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1776,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[260] = {
        name = "boss死亡时喊话1777",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1777,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1009,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[261] = {
        name = "出生就自杀",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[262] = {
        name = "出生创建定时器",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,6,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[263] = {
        name = "定时器到时按路径移动",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {20,4785,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[264] = {
        name = "进入战斗后，创建定时器1，创建定时器2",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,30,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[265] = {
        name = "定时器1到时，使用冲锋技能869",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,869,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[266] = {
        name = "定时器2到时，使用回血技能870",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,870,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[267] = {
        name = "进入战斗后，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[268] = {
        name = "定时器1到时，使用击飞技能871",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,871,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[269] = {
        name = "进入战斗后，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[270] = {
        name = "定时器1到时，使用召唤技能872，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,872,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,20,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[271] = {
        name = "定时器2到时，使用召唤技能872",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,872,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[272] = {
        name = "出生后，创建定时器1，定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,31,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[273] = {
        name = "定时器1到时，召唤6851，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6851,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,30,2,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[274] = {
        name = "定时器2到时，召唤6851",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6851,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[275] = {
        name = "场景参数1大于0时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,1,0,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[276] = {
        name = "场景参数2大于0时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,2,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[277] = {
        name = "场景参数3大于0时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,3,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[278] = {
        name = "场景参数4大于0时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,4,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[279] = {
        name = "场景参数5大于0时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,5,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[280] = {
        name = "场景参数6大于0时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,6,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[281] = {
        name = "场景参数10等于1时，激活控制器368、369",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,10,0,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,368,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,369,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[282] = {
        name = "场景参数10等于3时，激活控制器370、371、372",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,10,0,3},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,370,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,371,0,0,0,0,0}, Target = {0, 0}},[3] = {Param = {16,372,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[283] = {
        name = "场景参数10等于6时，激活控制器373",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,10,0,6},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,373,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[284] = {
        name = "怪物进入战斗注册定时1心跳10定时器2心跳3注册定时器3心跳13",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,3,3,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,13,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[285] = {
        name = "定时1到时释放技能873开传送门",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,873,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {24,1,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[286] = {
        name = "定时2到时逃跑",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {10,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[287] = {
        name = "定时器3到时自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[288] = {
        name = "定时器2到时释放技能873",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,873,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[289] = {
        name = "定时器3到时自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[290] = {
        name = "怪物进入战斗注册定时1心跳10定时器2心跳3注册定时器3心跳23",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,3,3,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[291] = {
        name = "定时器1到时释放技能877",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,877,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {24,1,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[292] = {
        name = "进入战斗后，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[293] = {
        name = "定时器1到时，使用召唤技能878，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,878,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,20,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[294] = {
        name = "定时器2到时，使用召唤技能878",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,878,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[295] = {
        name = "出生后，创建定时器1，定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,31,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[296] = {
        name = "定时器1到时，召唤6923，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6923,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,30,2,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[297] = {
        name = "定时器2到时，召唤6923",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6923,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[298] = {
        name = "进入战斗后，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[299] = {
        name = "定时器1到时，使用召唤技能879，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,879,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,20,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[300] = {
        name = "定时器2到时，使用召唤技能879",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,879,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[301] = {
        name = "出生后，创建定时器1，定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,31,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[302] = {
        name = "定时器1到时，召唤6977，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6977,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,30,2,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[303] = {
        name = "定时器2到时，召唤6977",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6977,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[304] = {
        name = "进入战斗后，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[305] = {
        name = "定时器1到时，使用召唤技能880，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,880,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,20,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[306] = {
        name = "定时器2到时，使用召唤技能880",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,880,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[307] = {
        name = "出生后，创建定时器1，定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,30,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[308] = {
        name = "定时器1到时，召唤6979，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6979,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,30,2,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[309] = {
        name = "定时器2到时，召唤6979",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,6979,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[310] = {
        name = "定时器99到时检测仇恨列表数量1-10",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,1,2,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,3,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[311] = {
        name = "定时器99到时检测仇恨列表数量10-20",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,2,3,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,4,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[312] = {
        name = "定时器99到时检测仇恨列表数量20-30",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,20,30,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,3,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[313] = {
        name = "定时器99到时检测仇恨列表数量30-40",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,30,40,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,4,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[314] = {
        name = "定时器99到时检测仇恨列表数量40-50",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,40,50,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,5,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[315] = {
        name = "定时器99到时检测仇恨列表数量50-60",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,50,60,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,6,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[316] = {
        name = "定时器99到时检测仇恨列表数量60-70",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,60,70,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,7,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[317] = {
        name = "定时器99到时检测仇恨列表数量70-80",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,70,80,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,8,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[318] = {
        name = "定时器99到时检测仇恨列表数量80-90",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,80,90,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,9,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[319] = {
        name = "定时器99到时检测仇恨列表数量90-100",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,90,100,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,10,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[320] = {
        name = "定时器99到时检测仇恨列表数量100-110",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,100,110,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,11,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[321] = {
        name = "定时器99到时检测仇恨列表数量110-120",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,110,120,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,12,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[322] = {
        name = "定时器99到时检测仇恨列表数量120-130",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,120,130,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,13,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[323] = {
        name = "定时器99到时检测仇恨列表数量130-140",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,130,140,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,14,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[324] = {
        name = "定时器99到时检测仇恨列表数量140-150",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,140,150,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,15,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[325] = {
        name = "定时器99到时检测仇恨列表数量150-160",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,150,160,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,16,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[326] = {
        name = "定时器99到时检测仇恨列表数量160-170",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,160,170,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,17,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[327] = {
        name = "定时器99到时检测仇恨列表数量170-180",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,170,180,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,18,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[328] = {
        name = "定时器99到时检测仇恨列表数量180-190",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,180,190,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,19,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[329] = {
        name = "定时器99到时检测仇恨列表数量190-9999",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,99,0,0},
        CondParam = {{25,190,9999,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,889,20,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[330] = {
        name = "出生时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,1798,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[331] = {
        name = "定时器2到时：释放魔化熊跳跃",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,895,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[332] = {
        name = "出生后，创建1号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[333] = {
        name = "定时器1到时，使用技能623",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,623,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[334] = {
        name = "进入战斗，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[335] = {
        name = "定时器1到时，释放技能624，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,624,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,4,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[336] = {
        name = "定时器2到时，释放技能624",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,624,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[337] = {
        name = "进入战斗，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[338] = {
        name = "定时器1到时，释放技能630，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,630,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,4,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[339] = {
        name = "定时器2到时，释放技能630",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,630,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[340] = {
        name = "进入战斗，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[341] = {
        name = "定时器1到时，释放技能631，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,631,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,7,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[342] = {
        name = "定时器2到时，释放技能631",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,631,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[343] = {
        name = "出生释放技能660，创建定时器1心跳10",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,660,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[344] = {
        name = "定时器1到时释放技能660",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,660,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[345] = {
        name = "进入战斗释放技能，662创建定时器1心跳8",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,662,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[346] = {
        name = "定时器1释放技能662",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,662,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[347] = {
        name = "进入战斗释放技能663，创建定时器1心跳8",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,663,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[348] = {
        name = "定时器1到时释放技能663",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,663,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[349] = {
        name = "进入战斗释放技能661，创建定时器1心跳8",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,661,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,8,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[350] = {
        name = "定时器1到时释放技能661",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,661,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[351] = {
        name = "出生后，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[352] = {
        name = "定时器1到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[353] = {
        name = "定时器3到时，使用技能896",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,896,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[354] = {
        name = "定时器1到时释放技能165落石",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,165,2,0,0,0,1}, Target = {0, 0}},}
}
TriggerGroup[355] = {
        name = "定时器1到时释放技能166",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,166,2,0,0,0,1}, Target = {0, 0}},}
}
TriggerGroup[356] = {
        name = "出生释放技能898",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,898,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[357] = {
        name = "出生创建定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,60,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,25,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,99,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[358] = {
        name = "定时器1到时-释放吞噬",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,973,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {49,2528,0,60,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[359] = {
        name = "定时器2到时-召唤清毒",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {18,7854,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {49,2531,0,60,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[360] = {
        name = "定时器1到时-释放骨镰",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,976,1,0,0,0,0}, Target = {2, 0}},}
}
TriggerGroup[361] = {
        name = "出生创建定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,60,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,600,1,0,0,0}, Target = {0, 0}},[4] = {Param = {8,99,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[362] = {
        name = "定时器2到时-召唤NPC",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8014,2,-77,-.8,168,0}, Target = {0, 0}},[2] = {Param = {17,7858,2,-72,-.81,161,0}, Target = {0, 0}},[3] = {Param = {17,7858,2,-62,-7.6,156,0}, Target = {0, 0}},[4] = {Param = {17,7858,2,-51,-1,162,0}, Target = {0, 0}},[5] = {Param = {17,7858,2,-48,-1,173,0}, Target = {0, 0}},[6] = {Param = {17,7858,2,-59,-.8,182,0}, Target = {0, 0}},[7] = {Param = {49,2533,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[363] = {
        name = "定时器3到时-开启狂暴AOE",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,4,3,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[364] = {
        name = "定时器4到时-狂暴AOE",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,977,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[365] = {
        name = "进入战斗后，创建定时器1，定时器2，定时器3",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,27,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,9,0,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,13,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[366] = {
        name = "定时器1到时，使用技能290眩晕箭",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,290,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[367] = {
        name = "定时器2到时，使用技能292后跳",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,292,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[368] = {
        name = "定时器3到时，使用技能289散射",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,289,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[369] = {
        name = "进入战斗后，创建定时器1、2",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,9,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[370] = {
        name = "定时器1到时，使用技能675",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,675,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[371] = {
        name = "定时器2到时，使用技能717",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,717,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[372] = {
        name = "进入战斗后，创建定时器1、2",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,9,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[373] = {
        name = "定时器1到时，使用技能255",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,255,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[374] = {
        name = "定时器2到时，使用技能254",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,254,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[375] = {
        name = "出生修改场景参数201",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {50,201,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[376] = {
        name = "出生释放技能1007",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1007,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[377] = {
        name = "进入战斗创建触发器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,99,5,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,60,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[378] = {
        name = "进入战斗后，使用技能1020，创建1号定时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1020,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[379] = {
        name = "1号定时器到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1,818,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[380] = {
        name = "进入战斗后，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[381] = {
        name = "定时器1到时，使用技能1035",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1035,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[382] = {
        name = "定时器2到时，自消失",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[383] = {
        name = "场景参数1为1时，创建定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {23,1,0,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {23,1,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[384] = {
        name = "定时器1到时，使用技能1038，创建定时器2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1038,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,2,15,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[385] = {
        name = "定时器2到时，变身，创建定时器3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {41,8091,0,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,3,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[386] = {
        name = "定时器3到时，使用技能",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1039,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[387] = {
        name = "大圣小怪出生释放技能",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1046,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[388] = {
        name = "魔灵主动技能_大圣归来_召唤小怪释放技能",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1027,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[389] = {
        name = "场景参数1为1时，使用技能1043隐身",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,1,0,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1043,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[390] = {
        name = "场景参数1为1时，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,1,0,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[391] = {
        name = "定时器1到时，使用技能1044隐身",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1044,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[392] = {
        name = "出生时，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[393] = {
        name = "定时器1到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,819,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[394] = {
        name = "定时器4到时召唤怪物包8134",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8134,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[395] = {
        name = "自爆植物进入战斗,开启计时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[396] = {
        name = "计时器1到时，释放自爆技能",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1045,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[397] = {
        name = "计时器2到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,189,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[398] = {
        name = "出生注册定时器1心跳2不限次",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[399] = {
        name = "定时器1到时释放技能1047",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1047,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[400] = {
        name = "定时器1到时，喊话提示",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2535,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[401] = {
        name = "进入战斗后，使用技能1122，创建定时器1",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1122,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,5,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[402] = {
        name = "定时器1到时，使用技能1122",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1122,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[403] = {
        name = "进入战斗时，使用技能1184，创建1号定时器",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1184,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[404] = {
        name = "定时器1到时，自杀",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,818,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[405] = {
        name = "创建定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,0,0,0,0}, Target = {0, 0}},[2] = {Param = {47,0,50,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[406] = {
        name = "定时器到时重新锁敌",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {47,0,50,0,0,0,0}, Target = {0, 0}},[2] = {Param = {48,0,0,0,0,0,0}, Target = {0, 0}},[3] = {Param = {0,0,0,0,0,0,0}, Target = {2, 0}},}
}
TriggerGroup[407] = {
        name = "定时器1到时喊话2572",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2572,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[408] = {
        name = "定时器2到时释放1265（深呼吸）并创建3号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1265,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,16,1,0,0,0}, Target = {0, 0}},[3] = {Param = {9,4,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[409] = {
        name = "定时器3到时释放1268（三连发）并创建4号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,3}},
        Operation = {[1] = {Param = {1,1268,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,4,18,1,0,0,0}, Target = {0, 0}},[3] = {Param = {9,2,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[410] = {
        name = "进入战斗创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[411] = {
        name = "定时器4到时释放1267并重新创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1267,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,1,0,0,0}, Target = {0, 0}},[3] = {Param = {9,3,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[412] = {
        name = "定时器4到时释放1267（甩尾）并创建2号定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1267,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,1,0,0,0}, Target = {0, 0}},[3] = {Param = {9,3,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[413] = {
        name = "定时器1到时释放灼烧光环",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1272,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[414] = {
        name = "检测奥妮死亡改变全局变量",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {50,1010,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {16,568,1,0,0,0,0}, Target = {0, 0}},[3] = {Param = {49,2590,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[415] = {
        name = "定时器8到时开启奥妮控制器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,8,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {16,568,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[416] = {
        name = "真理女神白BUFF（1107）",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1107,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[417] = {
        name = "真理女神黑BUFF（1116）",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1116,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[418] = {
        name = "哈坎进战后开始心跳",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[419] = {
        name = "哈坎心跳到时群攻",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1327,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[420] = {
        name = "西格心跳到时群攻",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1342,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[421] = {
        name = "血石魔进战后心跳检测",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,20,0,0,0,0}, Target = {0, 0}},[2] = {Param = {1,1344,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[422] = {
        name = "血石魔心跳到时释放群攻",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1344,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[423] = {
        name = "黑熊BOSS血量降至75%时召唤怪物包8887",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.75,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8887,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[424] = {
        name = "黑熊BOSS血量降至50%时召唤怪物包8887",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8887,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,3,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[425] = {
        name = "雪熊BOSS血量降至75%时召唤怪物包8892",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.75,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8892,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[426] = {
        name = "雪熊BOSS血量降至50%时召唤怪物包8892",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8892,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,3,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[427] = {
        name = "魔化熊BOSS血量降至75%时召唤怪物包8893",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.75,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8893,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,2,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[428] = {
        name = "魔化熊BOSS血量降至50%时召唤怪物包8893",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,8893,0,0,0,0,1}, Target = {0, 0}},[2] = {Param = {23,111,3,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[429] = {
        name = "进入战斗创建定时器1心跳30",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,30,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[430] = {
        name = "定时器1到时释放技能852提升防御",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,852,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[431] = {
        name = "定时器1到时释放技能852提升防御",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,852,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[432] = {
        name = "出生释放技能",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1379,1,0,0,0,0}, Target = {6, 0}},[2] = {Param = {8,1,14,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[433] = {
        name = "计时器到时再次释放技能",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1379,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[434] = {
        name = "哈坎判断血量少于90%喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {12,.9,0,0},
        CondParam = {{0,0,0,0}, {11,2,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2682,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[435] = {
        name = "西格判断血量低于90%喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {12,.9,0,0},
        CondParam = {{0,0,0,0}, {11,2,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2683,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[436] = {
        name = "西格判断血量低于50%",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2684,2,999,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[437] = {
        name = "哈坎判断血量低于50%",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2685,2,999,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[438] = {
        name = "西格判断血量低于10%",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2688,2,999,0,0,0}, Target = {6, 0}},[2] = {Param = {49,2690,0,999,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[439] = {
        name = "哈坎判断血量低于10%",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2689,2,999,0,0,0}, Target = {6, 0}},[2] = {Param = {49,2691,0,999,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[440] = {
        name = "血石魔出生喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2680,2,999,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[441] = {
        name = "黄金树精出生喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2681,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[442] = {
        name = "战斗外，创建定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[443] = {
        name = "定时器1到时，使用技能1383",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1383,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[444] = {
        name = "进入战斗后，关闭触发器442、443",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,442,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {6,443,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[445] = {
        name = "脱战后，开启触发器442、443",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {4,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {7,442,0,0,0,0,0}, Target = {0, 0}},[2] = {Param = {7,443,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[446] = {
        name = "阵营战50级红方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1373,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[447] = {
        name = "阵营战50级蓝方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1376,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[448] = {
        name = "雪神连续释放技能",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1379,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[449] = {
        name = "西格50级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1377,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[450] = {
        name = "哈坎50级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,1}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1378,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[451] = {
        name = "阵营战60级红方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,20}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1373,20,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[452] = {
        name = "阵营战70级红方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,33}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1373,33,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[453] = {
        name = "阵营战80级红方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,43}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1373,43,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[454] = {
        name = "阵营战90级红方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,50}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1373,50,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[455] = {
        name = "阵营战60级蓝方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,20}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1376,20,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[456] = {
        name = "阵营战70级蓝方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,33}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1376,33,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[457] = {
        name = "阵营战80级蓝方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,43}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1376,43,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[458] = {
        name = "阵营战90级蓝方箭塔释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,50}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1376,50,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[459] = {
        name = "西格60级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,20}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1377,20,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[460] = {
        name = "西格70级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,33}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1377,33,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[461] = {
        name = "西格80级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,43}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1377,43,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[462] = {
        name = "西格90级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,50}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1377,50,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[463] = {
        name = "哈坎60级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,20}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1378,20,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[464] = {
        name = "哈坎70级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,33}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1378,33,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[465] = {
        name = "哈坎80级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,43}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1378,43,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[466] = {
        name = "哈坎90级释放BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {3,0,0,0},
        CondParam = {{23,1300,0,50}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1378,50,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[467] = {
        name = "血泉怪持续释放加血",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[468] = {
        name = "血泉怪释放加血",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,890,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[469] = {
        name = "西格计时喊话",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,20,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[470] = {
        name = "哈坎计时喊话",
        is_active = 0,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,20,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[471] = {
        name = "出生时注册定时器1心跳5次数1，定时器99心跳10",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,99,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[472] = {
        name = "定时器1到时喊话2921",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2921,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[473] = {
        name = "进入战斗创建定时器2,3,4,5",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,21,100,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,17,100,0,0,0}, Target = {0, 0}},[3] = {Param = {8,4,13,100,0,0,0}, Target = {0, 0}},[4] = {Param = {8,5,9,100,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[474] = {
        name = "定时器2到时，释放技能743",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,743,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[475] = {
        name = "定时器3到时，释放技能742",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,742,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[476] = {
        name = "定时器4到时，释放技能741",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,741,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[477] = {
        name = "定时器5到时，召唤怪物包5299",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {17,5299,13,-16,16,-118,10}, Target = {0, 0}},}
}
TriggerGroup[478] = {
        name = "血量低于50%喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2922,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[479] = {
        name = "怪物死亡喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,2923,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1008,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[480] = {
        name = "出生开始计时",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,6,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[481] = {
        name = "计时器到时后释放技能",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1420,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[482] = {
        name = "出生定时器1心跳5次数1，定时器99心跳10",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,99,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[483] = {
        name = "定时器1到时喊话3077",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3077,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[484] = {
        name = "进入战斗创建定时器2,3,4",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,2,23,100,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,17,100,0,0,0}, Target = {0, 0}},[3] = {Param = {8,3,9,100,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[485] = {
        name = "定时器2到时，释放技能841",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,841,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[486] = {
        name = "定时器3到时，释放技能839",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,839,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[487] = {
        name = "定时器4到时，释放技能837",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,837,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[488] = {
        name = "进入战斗后，喊话3082，释放技能1485",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {3,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3082,0,50,1,0,0}, Target = {0, 0}},[2] = {Param = {1,1485,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[489] = {
        name = "血量小于80%，喊话3084",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.8,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3084,0,50,1,0,0}, Target = {0, 0}},}
}
TriggerGroup[490] = {
        name = "血量小于50%，喊话3083",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3083,0,50,1,0,0}, Target = {0, 0}},}
}
TriggerGroup[491] = {
        name = "出生，喊话，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,15,0,0,0,0}, Target = {0, 0}},[2] = {Param = {49,3085,0,50,1,0,0}, Target = {0, 0}},}
}
TriggerGroup[492] = {
        name = "定时器1到时，喊话3085",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3085,0,50,1,0,0}, Target = {0, 0}},}
}
TriggerGroup[493] = {
        name = "出生，喊话3086，关闭控制器721",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3086,1,50,1,0,0}, Target = {0, 0}},[2] = {Param = {16,721,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[494] = {
        name = "进入战斗，喊话3087，释放技能1488，创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3087,0,50,1,0,0}, Target = {0, 0}},[2] = {Param = {1,1488,1,1,0,0,0}, Target = {0, 0}},[3] = {Param = {8,1,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[495] = {
        name = "定时器1到时，释放技能1488，喊话3087",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3087,0,50,1,0,0}, Target = {0, 0}},[2] = {Param = {1,1488,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[496] = {
        name = "血量小于50%，喊话3088",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3088,0,50,1,0,0}, Target = {0, 0}},}
}
TriggerGroup[497] = {
        name = "定时器2到时，喊话3088",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,2,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3088,0,50,1,0,0}, Target = {0, 0}},}
}
TriggerGroup[498] = {
        name = "出生开始计时",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[499] = {
        name = "红方小兵出生喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3094,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[500] = {
        name = "红方小兵倒计时",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,0,0,0,0}, Target = {6, 0}},[2] = {Param = {1,1511,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[501] = {
        name = "蓝方小兵出生喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3096,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[502] = {
        name = "红方小兵战斗喊话",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{3,0,0,0}, {16,.2,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3095,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[503] = {
        name = "蓝方小兵战斗喊话",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{3,0,0,0}, {16,.2,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3097,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[504] = {
        name = "跨服阵营战工匠计时01",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[505] = {
        name = "跨服阵营战工匠计时1到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3098,1,99,1,0,0}, Target = {6, 0}},[2] = {Param = {8,2,10,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[506] = {
        name = "跨服阵营战工匠计时2到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3099,1,99,1,0,0}, Target = {6, 0}},[2] = {Param = {8,1,10,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[507] = {
        name = "跨服阵营战医师计时1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,1,0,0,0}, Target = {6, 0}},[2] = {Param = {49,3100,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[508] = {
        name = "跨服阵营战医师计时2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3101,1,99,1,0,0}, Target = {6, 0}},[2] = {Param = {8,2,10,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[509] = {
        name = "跨服阵营战医师计时2到时开启计时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3100,1,99,1,0,0}, Target = {6, 0}},[2] = {Param = {8,1,10,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[510] = {
        name = "展示法师出生倒计时",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[511] = {
        name = "科罗尔巡逻计时1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,8,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[512] = {
        name = "科罗尔巡逻计时1喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3102,1,99,1,0,0}, Target = {6, 0}},[2] = {Param = {8,2,8,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[513] = {
        name = "科罗尔巡逻计时2喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3103,1,99,1,0,0}, Target = {6, 0}},[2] = {Param = {8,1,8,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[514] = {
        name = "科罗尔施法计时循环",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,8,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[515] = {
        name = "科罗尔施法计时循环喊话",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3104,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[516] = {
        name = "笼子循环计时",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[517] = {
        name = "笼子倒计时施放技能",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1496,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[518] = {
        name = "失散的梅丽判计时判断BUFF",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[519] = {
        name = "失散的梅丽判计时判断BUFF",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 1,
        Event = {18,880,1,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1498,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,2,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[520] = {
        name = "农场主出生计时器01",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,6,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[521] = {
        name = "农场主计时器到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3105,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[522] = {
        name = "梅丽施放完技能自消失",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[523] = {
        name = "巡林者巡逻喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3106,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[524] = {
        name = "巡林者站立喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3107,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[525] = {
        name = "奇面猴计时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,10,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[526] = {
        name = "奇面猴计时喊话1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{16,.2,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3116,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[527] = {
        name = "奇面猴计时喊话2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{16,.2,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3117,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[528] = {
        name = "奇面猴计时喊话3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 1,
        Event = {11,1,0,0},
        CondParam = {{16,.2,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3118,1,99,1,0,0}, Target = {6, 0}},}
}
TriggerGroup[529] = {
        name = "奇面猴出生加BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1506,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[530] = {
        name = "红蓝小兵结束后自消失",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 1,
        Event = {23,2000,0,1},
        CondParam = {{11,1,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {21,0,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[531] = {
        name = "红方将军出生给自己BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1507,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[532] = {
        name = "蓝方将军出生给自己BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1508,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[533] = {
        name = "红方箭塔出生给自己BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1509,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[534] = {
        name = "蓝方箭塔出生给自己BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1510,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[535] = {
        name = "红方士兵出生给自己BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1511,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[536] = {
        name = "蓝方士兵出生给自己BUFF",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1512,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[537] = {
        name = "蓝方小兵倒计时",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,2,0,0,0,0}, Target = {6, 0}},[2] = {Param = {1,1512,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[538] = {
        name = "大世界甲虫坐骑怪跳过召唤",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,1,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,236,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[539] = {
        name = "大世界熊坐骑怪跳过召唤1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,1,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,423,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[540] = {
        name = "大世界熊坐骑怪跳过召唤2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,1,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,425,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[541] = {
        name = "大世界熊坐骑怪跳过召唤3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,1,1},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,427,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[542] = {
        name = "特殊坐骑死亡设置场景111为1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {23,111,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[543] = {
        name = "熊坐骑跳过50%召唤1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,0,3},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,424,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[544] = {
        name = "熊坐骑跳过50%召唤2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,0,3},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,426,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[545] = {
        name = "熊坐骑跳过50%召唤3",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,0,3},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,428,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[546] = {
        name = "甲虫坐骑50%血停止237",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {23,111,0,3},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {6,237,0,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[547] = {
        name = "出生创建定时器1",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[548] = {
        name = "定时器1到时执行自杀",
        is_active = 1,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1523,1,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[549] = {
        name = "出生创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,15,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[550] = {
        name = "定时器1到时释放技能1524回血",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1524,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[551] = {
        name = "进战斗创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[552] = {
        name = "定时器1到时释放技能1529",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1529,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[553] = {
        name = "定时器2到时释放技能1530",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1530,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,3,5,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[554] = {
        name = "定时器3到时释放技能1531",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1531,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,4,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[555] = {
        name = "定时器4到时释放技能1532",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1532,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,4,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[556] = {
        name = "进战斗创定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[557] = {
        name = "定时器1到时释放1533",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1533,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,6,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[558] = {
        name = "定时器2到时释放1534",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1534,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,2,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[559] = {
        name = "出生注册定时器1心跳15",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,15,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[560] = {
        name = "定时器1到时释放技能1544",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1544,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[561] = {
        name = "boss出生创建定时器1用于喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,99,10,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[562] = {
        name = "定时器到时喊话",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3502,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[563] = {
        name = "进入战斗释放技能1585，注册定时器2心跳20",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1585,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[564] = {
        name = "定时器2到时释放技能1584，注册定时器3心跳20",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1584,1,0,0,0,0}, Target = {2, 0}},[2] = {Param = {8,3,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[565] = {
        name = "定时器3到时释放技能1586，注册定时器4心跳20",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,3,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1585,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,4,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[566] = {
        name = "定时器4到时释放技能1587，注册定时器5心跳20",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,4,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1587,1,0,0,0,0}, Target = {2, 0}},[2] = {Param = {8,5,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[567] = {
        name = "定时器5到时释放技能1584，注册定时器2心跳20",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1584,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,20,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[568] = {
        name = "boss血量降至50%喊话3503",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3503,2,999,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[569] = {
        name = "boss死亡喊话3504",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {2,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {49,3504,2,999,0,0,0}, Target = {0, 0}},[2] = {Param = {50,1011,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[570] = {
        name = "银背猴检测血量",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {12,.5,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {41,12135,0,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[571] = {
        name = "噩梦旅团高级祭祀创建计时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,5,1,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[572] = {
        name = "噩梦旅团高级祭祀召唤恶魔",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1590,1,0,0,0,0}, Target = {6, 0}},}
}
TriggerGroup[573] = {
        name = "噩梦旅团高级法师创建定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[574] = {
        name = "噩梦旅团高级法师释放喷火",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1591,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,10,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[575] = {
        name = "噩梦旅团高级法师释放喷火2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1591,1,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,10,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[576] = {
        name = "食魔鬼创建定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,3,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[577] = {
        name = "食魔鬼释放技能1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1589,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[578] = {
        name = "食魔鬼释放技能2",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1589,1,0,0,0,0}, Target = {0, 0}},[2] = {Param = {8,1,8,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[579] = {
        name = "定时器1到时释放技能等级2自爆775",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,775,2,1,0,0,0}, Target = {0, 0}},[2] = {Param = {8,2,4,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[580] = {
        name = "85地狱本桑德鲁分身伤害减免释放",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1699,1,1,0,0,0}, Target = {6, 0}},[2] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[581] = {
        name = "85地狱本桑德鲁分身释放子物体",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,1,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1675,2,1,0,0,0}, Target = {2, 0}},[2] = {Param = {8,2,4,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[582] = {
        name = "85地狱本桑德鲁分身释放子物体定时器",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {11,2,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {8,1,1,1,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[583] = {
        name = "出生创建定时器1",
        is_active = 1,
        is_attack_valid = 1,
        CondLogic = 0,
        Event = {3,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {1,1344,1,0,0,0,0}, Target = {0, 0}},}
}
TriggerGroup[584] = {
        name = "定时器1到时检测场景参数",
        is_active = 0,
        is_attack_valid = 0,
        CondLogic = 0,
        Event = {1,0,0,0},
        CondParam = {{0,0,0,0}, {0,0,0,0}, {0,0,0,0}},
        Operation = {[1] = {Param = {0,0,0,0,0,0,0}, Target = {0, 0}},}
}
