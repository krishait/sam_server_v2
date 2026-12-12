function Main(aiObj)
    aiObj.event_phase = 0 -- 0: івент неактивний, 1: івент активний
    aiObj:CreateTimer(1, 10, 0, false, 0) -- Надійний пульс кожні 10 секунд (або тіків, залежно від движка)
end

function Battle(aiObj)
end

function OnDeath(aiObj, idAttacker)
end

function OnReborn(aiObj)
end

function OnStartCombat(aiObj)
    local target = aiObj:TargetFirst()
    -- Більш безпечна перевірка наявності цілі
    if target ~= nil and target > 0 then
        local skill = 637
        local skill_level = 1
        aiObj:CastSkill(target, skill, skill_level)
    end
end

function OnEndCombat(aiObj)
end

function OnPathEnd(aiObj, pathid)
end

function OnKillTarget(aiObj, idWho)
end

function OnGreeting(aiObj, who, faction)
end

function OnScriptEvent(aiObj, who, param1, pararm2)
end

function OnSkillAttacked(aiObj, who, master, skill_id)
end

function OnScriptTimer(aiObj, timerid, remain_count, arg)
    if timerid == 1 then
        local tm = tonumber(os.date("%M")) -- Отримуємо лише хвилини

        -- Фаза 1: Івент активний (01-15 хвилина)
        if tm > 0 and tm <= 15 then
            -- Виконуємо код ТІЛЬКИ якщо ми ще не у фазі активності
            if aiObj.event_phase ~= 1 then 
                for i = 907, 914 do
                    aiObj:ActiveSpawner(i, true)
                end
                aiObj:Say(aiObj:GetString(201, 1), 2)
                aiObj.event_phase = 1
            end

        -- Фаза 2: Івент неактивний (16-00 хвилина)
        else
            -- Виконуємо код ТІЛЬКИ якщо івент щойно закінчився
            if aiObj.event_phase == 1 then 
                for i = 907, 914 do
                    aiObj:ActiveSpawner(i, false)
                end
                aiObj:Say(aiObj:GetString(201, 2), 2)
                aiObj.event_phase = 0
            end
        end
    end
end

function OnMoveToEnd()
end

function InstOnPlayerAccess(aiObj, who, action)
end

function InstOnDeath(aiObj, killer, master, victim)
end

function InstOnSkillGO(aiObj, caster, target, skill_id, skill_level)
end

function OnTriggerQte(aiObj, target)
end

function OnSkillStart(aiObj, skillid)
end

function OnSkillEnd(aiObj, skillid)
end