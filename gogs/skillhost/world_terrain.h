#pragma once
#include "abi.h"

#include <string>
#include <vector>

// Loads gs world terrain (heightmap.bytes), convex collision (convexdata.bytes)
// and navmesh (navmesh.bytes) lazily per map tid using the mapped gs image.
bool world_init(const std::string& gsDir);

// Maps an instance world key to its template map tid (for lazy loading).
void world_set_map_tid(int worldKey, int mapTid, int instanceType = 0, int difficulty = 0);
const int kInstMaze = 14;  // World::IsApocalypseInstance: the oracle maze
void world_set_boss_drops(int worldKey, const std::vector<unsigned>& tables);  // type 14: InstanceWorldImpl::SetMOnsterDropTID
const std::vector<unsigned>& world_boss_drops(int worldKey);
int world_instance_type(int worldKey);  // gs World::GetInstanceType; 0 outside instances
int world_instance_difficulty(int worldKey);  // gs World::GetInstanceDifficulty; 0 outside instances
int world_map_tid(int worldKey);  // the key itself when it is not an instance copy

// Clears dynamic worldKey -> mapTid mappings (called when gogs disconnects).
void world_clear_maps();

float world_terrain_height(int worldKey, const Vector3& p);
bool world_is_walkable(int worldKey, const Vector3& p);
bool world_is_start_solid(int worldKey, const Vector3& pos);
bool world_get_valid_pos(int worldKey, Vector3& pos, bool large);
void world_snap_ground(int worldKey, Vector3& pos);
// The corners of the way from one place to another on the navmesh (gs
// DetourMan::FindStraightPath); empty when there is none.
std::vector<Vector3> world_walk_path(int worldKey, const Vector3& from, const Vector3& to);
bool world_get_move_pos(int worldKey, const Vector3& startPos, const Vector3& targetPos, Vector3& out);
