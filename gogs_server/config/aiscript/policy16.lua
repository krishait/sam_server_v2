--[[
	创建人：guoshilei
	用途：战场主控
]]--
local lock1a=0   --传送阵关闭状态
local lock1b=0   --传送阵关闭状态
local lock2=0   --红方密道关闭状态
local lock3=0   --蓝方密道关闭状态
local lock4=0   --红方中间战车矿
local lock5=0   --蓝方中间战车矿
local HPskilllevel=1
local off1=0
local off2=0

function Main (aiObj) --战斗外
local tid = aiObj:GetSelfTID()
		if tid == 6887 then ---主控怪
            aiObj:SetSceneData(1,2) -- 将场景参数1设置为2
            aiObj:SetSceneData(2,0) -- 将场景参数2设置为0
            aiObj:SetSceneData(3,0) -- 将场景参数2设置为0
            aiObj:SetSceneData(4,0) -- 将场景参数2设置为0
            aiObj:SetSceneData(5,0) -- 判断玩家等级
            aiObj:CreateTimer(1, 1, 0, false, 0)  ---每秒检查一次,判断场景参数是否满足传送门开启条件,定时器是战斗外也执行的
		elseif tid== 7029 or tid== 7030 then --红蓝方泉水
                aiObj:CreateTimer(2, 1, 0, false, 0)  ---每秒检查一次,判断场景参数是否满足传送门开启条件,定时器是战斗外也执行的
        elseif tid== 6831  then --红蓝方泉水
				aiObj:CastSkill(6831, 1515, 1)
                aiObj:CreateTimer(4, 1, 0, false, 0)	--检测红水晶血量
                aiObj:CreateTimer(3, 5, 0, false, 0)    --5秒后给自己上减伤buff
        elseif tid== 6835  then --红蓝方泉水
                aiObj:CreateTimer(5, 1, 0, false, 0)	--检测蓝水晶血量
                aiObj:CreateTimer(3, 5, 0, false, 0)    --5秒后给自己上减伤buff
				aiObj:CastSkill(6831, 1515, 1)
        elseif tid == 6842 or tid == 6843 then --- 如果是箭塔或者水晶
			aiObj:CastSkill(6831, 1514, 1)
            aiObj:CreateTimer(3, 5, 0, false, 0)    --5秒后给自己上减伤buff

        end
         local tm = tonumber(os.date("%M"))
		 local th = tonumber(os.date("%H"))--获取小时
		 local tw = tonumber(os.date("%w"))--获取星期
		 ---aiObj:Say("时间是"..tm,2)

         if (tw ==6 and th==21 ) or (tw ==0 and th==21 ) then
                 HPskilllevel=2
         end
end
function Battle(aiObj)
 end
function OnScriptTimer(aiObj, timerid, remain_count, arg)
---当计时器到时后如何操作。
        local lock6=0
    if timerid == 1 then --定时1到时判断场景参数
        if aiObj:GetSceneData(1)==0 and lock1a==0  then --场景参数1=-2时开启红色传送门控制器
                aiObj:ActiveSpawner(374,true)
                --说红色传送门开启的台词
                aiObj:Say("$dialog1726",1,0)
                lock1a=1
                lock4=1
            elseif aiObj:GetSceneData(1)==4 and lock1b==0 then
                aiObj:ActiveSpawner(375,true)
                --说蓝色传送门开启的台词
                aiObj:Say("$dialog1727",1,0)
                lock1b=1
                lock4 =1
            elseif aiObj:GetSceneData(1)>0 and aiObj:GetSceneData(1)<4 then
                lock1a=0
                lock1b=0
                aiObj:ActiveSpawner(374,false)
                aiObj:ActiveSpawner(375,false)
        end
        if lock4==1 and lock5==0 then
                aiObj:ActiveSpawner(436,true)
                aiObj:Say("开启控制器436",0)
                aiObj:ActiveSpawner(437,true)
                lock5=1
        end
        if  aiObj:GetSceneData(4)>0 and lock2==0 then --场景参数4>0时(有蓝方箭塔死亡) 开启红方密道
                aiObj:ActiveSpawner(403,false) --关闭阻挡墙
                --说红色密道开启的台词
                aiObj:Say("$dialog1728",1,0)
                lock2=1
        end
        if  aiObj:GetSceneData(3)>0 and lock3==0 then --场景参数3>0时(有红方箭塔死亡) 开启蓝方密道
                aiObj:ActiveSpawner(404,false) --关闭阻挡墙
                --说红色密道开启的台词
                aiObj:Say("$dialog1729",1,0)
                lock3=1
        end
    end
    if timerid == 2 then
        if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己释放主动诅咒,但是对敌对阵营玩家生效
                        local target = aiObj:GetSelfID()
                        local skill = 890
                        local skill_level =HPskilllevel
                        aiObj:CastSkill(target, skill, skill_level)
        end
    end
    if timerid == 3 and lock6==0 then
        if aiObj:GetSelfID() ~= ffffffffffffffff then  --- 对自己释放主动诅咒,但是对敌对阵营玩家生效
                        local target = aiObj:GetSelfID()
                        local skill = 893
                        local averagelevel=aiObj:GetSceneData(5)
                                if  averagelevel>=0 and averagelevel<=10 then
                                        averagelevel=averagelevel
                                else averagelevel=0
                                end
                        local skilllevel= {
                                                    {average= 0, level= 33},
                                                    {average= 1, level= 33},
                                                    {average= 2, level= 33},
                                                    {average= 3, level= 60},
                                                    {average= 4, level= 71},
                                                    {average= 5, level= 77},
                                                    {average= 6, level= 84},
                                                    {average= 7, level= 91},
                                                    {average= 8, level= 94},
                                                    {average= 9, level= 96},
                                                    {average= 10, level= 96}
                                          }
                        aiObj:CastSkill(target, skill, skilllevel[averagelevel].level)
        end
        lock6=1
    end
       if timerid == 4 then
                   local leftHPR,maxhpR = aiObj:GetSelfHP()  --红方水晶血量通报
                   local boss_hprate = leftHPR/maxhpR
                        if boss_hprate <= 0.75 and boss_hprate >0.5 and off1 == 0 then
                                aiObj:Say("$dialog2231",1,0)
                                off1 = 1
                        end
                        if boss_hprate <= 0.5 and boss_hprate >0.25 and off1 == 1 then
                                aiObj:Say("$dialog2232",1,0)
                                off1 = 0
                        end
                        if boss_hprate <= 0.25 and off1 == 0 then
                                aiObj:Say("$dialog2233",1,0)
                                off1 = 1
                        end
        end
        if timerid == 5 then
                   local leftHPL,maxhpL = aiObj:GetSelfHP()  --蓝方水晶血量通报
                   local bossL_hprate = leftHPL/maxhpL
                        if bossL_hprate <= 0.75 and bossL_hprate>0.5 and off2 == 0 then
                                aiObj:Say("$dialog2234",1,0)
                                off2 = 1
                        end
                        if bossL_hprate <= 0.5  and bossL_hprate>0.25 and off2 == 1 then
                                aiObj:Say("$dialog2235",1,0)
                                off2 = 0
                        end
                        if bossL_hprate <= 0.25 and off2 == 0 then
                                aiObj:Say("$dialog2236",1,0)
                                off2 = 1
                        end
        end


end

--*****************************************************************************************
function OnSkillAttacked(aiObj, who, master, skill_id)
--[[当其它对象用某技能id攻击aiObj时调用
who-攻击者，master－若被宠物攻击，其主人id
]]--
end

function OnTriggerQte(aiObj, target)				---当触发QTE时调用
end

--*****************************************************************************************
---------副本专用事件函数，
function InstOnPlayerAccess(aiObj, who, action)
--[[当玩家进入或退出副本时调用
who是玩家id, action为玩家行为,1表示进入,2表示离开, num为还在副本中的玩家人数,该函数只作用于玩家,对宠物不起作用
]]--
                aiObj:Say("有玩家进入或离开!",0,true)
        if action==1 then
                local A,X1,Y1,Z1,C,D,E,F,G,H = aiObj:QueryObject(who)
                local s5=math.floor(E/10)
                aiObj:SetSceneData(5,s5)
                aiObj:Say("玩家平均等级"..s5.."!",0,true)
        end
end

function InstOnDeath(aiObj, killer, master, victim, skill_id, skill_level)
--[[当副本内玩家或怪物死亡时调用
killer是杀人者id, master是当杀人者为宠物时,其主人的id, victim为被杀者的id,
skill_id, skill_level为杀人者最后一击使用的技能和等级(持续掉血技能死亡如何处理?)
]]--
end

function OnMoveToEnd(aiObj)						---当moveto结束后调用
end

function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level)
--[[当副本内怪物使用技能时调用,仅限首领级怪物
caster为释放者id,target为其目标id,skill_id为使用的技能id,skill_level为使用技能的等级
]]--
end
--*****************************************************************************************

function OnSkillStart(aiObj, skillid)                           ---当自身技能开始时调用

end

function OnSkillEnd(aiObj, skillid)                             ---当自身技能结束调用

end
function OnStartCombat(aiObj)
end					--当战斗开始时调用，此调用早于Battle开始执行
