#pragma once
#include "abi.h"

// Loads SUBOBJ_CONFIG templates from the gs itemdataman (call after items_init).
// Also populates libskill's SubobjectTemplateManager remote process map so
// SkillFactory::SetReplacePID works during SkillInterface::Init().
bool subobj_init();

// Advances delayed spawns and active SubObjects every 50ms tick.
void subobj_tick();

// Returns the ActiveImpl embedded in a live SubObject, or nullptr.
ActiveImpl* subobj_find(int64_t id);

// Destroys SubObjects owned by ownerId that have disappear_with_master set,
// and drops pending delayed spawns for ownerId.
void subobj_on_owner_remove(int64_t ownerId);

// Deletes all live SubObjects and pending delayed spawns without emitting S2C.
void subobj_clear();
