--[[
    World Bosses Strategy Policy 9100
    Ancient Spirits (23112..23119) and World Lords (23872, 23908..23911)
    Broadcasts spawn, near-death, and defeat announcements to World Chat on Channel 1.
]]--

local BOSS_SPAWN_TALK = {
    [23112] = 3621, -- Дух-жнец
    [23113] = 3624, -- Дух-всадник
    [23114] = 3627, -- Лесной дух
    [23115] = 3630, -- Каменный дух
    [23116] = 3633, -- Морозный дух
    [23117] = 3636, -- Дух возрождения
    [23118] = 3639, -- Дух славы
    [23119] = 3657, -- Дух магии
    [23909] = 3642, -- Пылкий копатель
    [23910] = 3645, -- Ледяной всадник
    [23911] = 3648, -- Выветренное ядро
    [23908] = 3651, -- Королева ночи
    [23872] = 3654, -- Ядро священного света
}

local BOSS_NEAR_DEATH_TALK = {
    [23112] = 3622,
    [23113] = 3625,
    [23114] = 3628,
    [23115] = 3631,
    [23116] = 3634,
    [23117] = 3637,
    [23118] = 3640,
    [23119] = 3658,
    [23909] = 3643,
    [23910] = 3646,
    [23911] = 3649,
    [23908] = 3652,
    [23872] = 3655,
}

local BOSS_DEATH_TALK = {
    [23112] = 3623,
    [23113] = 3626,
    [23114] = 3629,
    [23115] = 3632,
    [23116] = 3635,
    [23117] = 3638,
    [23118] = 3641,
    [23119] = 3659,
    [23909] = 3644,
    [23910] = 3647,
    [23911] = 3650,
    [23908] = 3653,
    [23872] = 3656,
}

local shouted_near_death = false

function Main(aiObj)
    shouted_near_death = false
    local sid = aiObj:ServerID()
    if sid == 1 or sid == 0 then
        local tid = aiObj:GetSelfTID()
        local talk_id = BOSS_SPAWN_TALK[tid]
        if talk_id then
            aiObj:Say("@" .. talk_id, 1, 0)
        end
    end
end

function OnReborn(aiObj)
    shouted_near_death = false
    local sid = aiObj:ServerID()
    if sid == 1 or sid == 0 then
        local tid = aiObj:GetSelfTID()
        local talk_id = BOSS_SPAWN_TALK[tid]
        if talk_id then
            aiObj:Say("@" .. talk_id, 1, 0)
        end
    end
end

function Battle(aiObj)
    shouted_near_death = false
    -- Check HP periodically every 2 seconds for near-death announcement
    aiObj:CreateTimer(99, 2, 0, true, 0)
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
    if timerid == 99 and not shouted_near_death then
        local sid = aiObj:ServerID()
        if sid == 1 or sid == 0 then
            local hp, maxhp = aiObj:GetSelfHP()
            if maxhp and maxhp > 0 and (hp / maxhp) <= 0.25 then
                shouted_near_death = true
                local tid = aiObj:GetSelfTID()
                local nd_id = BOSS_NEAR_DEATH_TALK[tid]
                if nd_id then
                    aiObj:Say("@" .. nd_id, 1, 0)
                end
            end
        end
    end
end

function OnDeath(aiObj, idAttacker)
    shouted_near_death = false
    local sid = aiObj:ServerID()
    if sid == 1 or sid == 0 then
        local tid = aiObj:GetSelfTID()
        local death_id = BOSS_DEATH_TALK[tid]
        if death_id then
            aiObj:Say("@" .. death_id, 1, 0)
        end
    end
end

function OnStartCombat(aiObj)
end

function OnEndCombat(aiObj)
end
