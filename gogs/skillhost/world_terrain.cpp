// world_terrain: wraps original gs Terrain, trace_manager (convexdata.bytes),
// and DetourMan (navmesh.bytes) so libskill's movement queries return grounded,
// collision-checked coordinates matching the C++ gs and Unity client.
#include "world_terrain.h"
#include "gsimage.h"

#include <unistd.h>

#include <cmath>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <map>
#include <string>

namespace {

// gs functions resolved via gsimage_sym
void (*TerrainCtor)(void*);
void (*TerrainDtor)(void*);
bool (*TerrainInit)(void*, void*);
float (*TerrainGetHeightAt)(const void*, float, float);
bool (*TerrainIsLoaded)(const void*);

void (*TraceCtor)(void*);
void (*TraceDtor)(void*);
bool (*TraceLoadConvex)(void*, const char*);
bool (*TraceValid)(const void*);
bool (*TraceAABB)(void*, const Vector3&, const Vector3&, const Vector3&, bool&, float&);

void* (*DtLoadNavMesh)(const char*);
void (*DetourCtor)(void*);
void (*DetourDtor)(void*);
void (*DetourInitial)(void*, void*, void*, void*);
bool (*DetourIsWalkable)(void*, const Vector3&);
static int (*DetourStraightPath)(void*, const Vector3&, const Vector3&, void*);  // the last: DetourPath, a vector of the corners

bool g_inited = false;
bool g_hasDetourSyms = false;
std::string g_collisionFile = "convexdata.bytes";
std::string g_navmeshFile = "navmesh.bytes";
std::map<int, std::string> g_worldDirs;  // mapTid -> dir without trailing '/'
std::map<int, int> g_terrainMirror;       // mapTid -> terrain_mirror tid (heightmap + navmesh)
std::map<int, int> g_convexMirror;        // mapTid -> convex_mirror tid (convexdata)
std::map<int, int> g_worldKeyToTid;       // instance worldKey -> mapTid
std::map<int, int> g_worldKeyToType;      // instance worldKey -> instance type (DYNAMIC_INSTANCE_CONFIG)
std::map<int, int> g_worldKeyToDifficulty;  // instance worldKey -> difficulty

struct WorldMap {
  int tid = 0;
  std::string dir;
  bool hasTerrain = false;
  bool hasTrace = false;
  bool hasNav = false;
  alignas(16) unsigned char terrain[64];
  alignas(16) unsigned char trace[64];
  alignas(16) unsigned char detour[512];
};

std::map<int, WorldMap*> g_maps;  // mapTid -> WorldMap* (nullptr = unavailable)

std::string trim(const std::string& s) {
  size_t a = s.find_first_not_of(" \t\r\n");
  if (a == std::string::npos) return {};
  size_t b = s.find_last_not_of(" \t\r\n");
  return s.substr(a, b - a + 1);
}

std::string stripComment(const std::string& s) {
  size_t p = s.find('#');
  return p == std::string::npos ? s : s.substr(0, p);
}

std::string joinPath(const std::string& base, const std::string& rel) {
  if (rel.empty()) return base;
  if (rel[0] == '/') return rel;
  if (base.empty() || base == ".") return rel;
  std::string out = base;
  if (out.back() != '/') out += '/';
  out += rel;
  return out;
}

std::string stripTrailingSlash(std::string s) {
  while (s.size() > 1 && s.back() == '/') s.pop_back();
  return s;
}

bool validCoord(const Vector3& p) {
  return std::isfinite(p.x) && std::isfinite(p.y) && std::isfinite(p.z) &&
         std::fabs(p.x) <= 1e5f && std::fabs(p.y) <= 1e5f && std::fabs(p.z) <= 1e5f;
}

// gs Terrain::GetHeightAt returns ~1.2345679e8f when (x, z) is outside the heightmap.
bool validHeight(float h) {
  return std::isfinite(h) && std::fabs(h) < 1e5f;
}

std::string resolveMirrorDir(int tid, const std::map<int, int>& mirrors, const std::string& fallback) {
  int cur = tid;
  for (int hop = 0; hop < 4; hop++) {
    auto it = mirrors.find(cur);
    if (it == mirrors.end() || it->second <= 0 || it->second == cur) break;
    cur = it->second;
  }
  auto d = g_worldDirs.find(cur);
  return d == g_worldDirs.end() ? fallback : d->second;
}

bool parseGsConf(const std::string& gsDir) {
  std::string confPath = joinPath(gsDir, "gs.conf");
  std::ifstream f(confPath);
  if (!f.is_open()) {
    fprintf(stderr, "skillhost world: cannot open %s\n", confPath.c_str());
    return false;
  }

  std::string rootPath = "./config/";
  std::string collisionName = "convexdata.bytes";
  std::string navmeshName = "navmesh.bytes";

  struct PendingWorld {
    int tid = 0, tid2 = 0;
    int terrainMirror = 0, convexMirror = 0;
    std::string path;
  };
  std::map<std::string, PendingWorld> worlds;

  std::string line, sec;
  while (std::getline(f, line)) {
    line = trim(stripComment(line));
    if (line.empty()) continue;
    if (line.front() == '[' && line.back() == ']') {
      sec = trim(line.substr(1, line.size() - 2));
      continue;
    }
    size_t eq = line.find('=');
    if (eq == std::string::npos) continue;
    std::string k = trim(line.substr(0, eq));
    std::string v = trim(line.substr(eq + 1));
    if (sec == "WorldConfig") {
      if (k == "root_path" && !v.empty()) rootPath = v;
      else if (k == "collision_data" && !v.empty()) collisionName = v;
      else if (k == "navmesh_data" && !v.empty()) navmeshName = v;
    } else if (sec.rfind("World_", 0) == 0) {
      if (k == "tid") worlds[sec].tid = atoi(v.c_str());
      else if (k == "tid2") worlds[sec].tid2 = atoi(v.c_str());
      else if (k == "path") worlds[sec].path = v;
      else if (k == "terrain_mirror") worlds[sec].terrainMirror = atoi(v.c_str());
      else if (k == "convex_mirror") worlds[sec].convexMirror = atoi(v.c_str());
    }
  }

  g_collisionFile = collisionName;
  g_navmeshFile = navmeshName;
  std::string absRoot = joinPath(gsDir, rootPath);
  g_worldDirs.clear();
  g_terrainMirror.clear();
  g_convexMirror.clear();
  for (const auto& kv : worlds) {
    if (kv.second.tid > 0 && kv.second.tid2 > 0) {  // WorldTemplate::Register: tid..tid2, folders c<tid-100>
      for (int t = kv.second.tid; t <= kv.second.tid2; t++) {
        g_worldDirs[t] = joinPath(absRoot, "c" + std::to_string(t - 100));
        if (kv.second.terrainMirror > 0) g_terrainMirror[t] = kv.second.terrainMirror;
        if (kv.second.convexMirror > 0) g_convexMirror[t] = kv.second.convexMirror;
      }
    } else if (kv.second.tid > 0 && !kv.second.path.empty()) {
      g_worldDirs[kv.second.tid] = stripTrailingSlash(joinPath(absRoot, kv.second.path));
      if (kv.second.terrainMirror > 0) g_terrainMirror[kv.second.tid] = kv.second.terrainMirror;
      if (kv.second.convexMirror > 0) g_convexMirror[kv.second.tid] = kv.second.convexMirror;
    }
  }
  return !g_worldDirs.empty();
}

bool resolveSyms() {
#define R(var, sym)                                                              \
  if (!(*(void**)&(var) = gsimage_sym(sym))) {                                   \
    fprintf(stderr, "skillhost world: gs symbol %s missing\n", sym);             \
    return false;                                                                \
  }
  R(TerrainCtor, "_ZN7TerrainC1Ev");
  R(TerrainDtor, "_ZN7TerrainD1Ev");
  R(TerrainInit, "_ZN7Terrain4InitER14terrain_config");
  R(TerrainGetHeightAt, "_ZNK7Terrain11GetHeightAtEff");
  R(TerrainIsLoaded, "_ZNK7Terrain8IsLoadedEv");

  R(TraceCtor, "_ZN13trace_managerC1Ev");
  R(TraceDtor, "_ZN13trace_managerD1Ev");
  R(TraceLoadConvex, "_ZN13trace_manager18LoadConvexHullDataEPKc");
  R(TraceValid, "_ZNK13trace_manager5ValidEv");
  R(TraceAABB, "_ZN13trace_manager9AABBTraceERK7Vector3S2_S2_RbRf");
#undef R

  *(void**)&DtLoadNavMesh = gsimage_sym("_Z13dtLoadNavMeshPKc");
  *(void**)&DetourCtor = gsimage_sym("_ZN9DetourManC1Ev");
  *(void**)&DetourDtor = gsimage_sym("_ZN9DetourManD1Ev");
  *(void**)&DetourInitial = gsimage_sym("_ZN9DetourMan7InitialEP9dtNavMeshP7TerrainP13trace_manager");
  *(void**)&DetourStraightPath = gsimage_sym("_ZN9DetourMan16FindStraightPathERK7Vector3S2_R10DetourPath");
  *(void**)&DetourIsWalkable = gsimage_sym("_ZN9DetourMan10IsWalkableERK7Vector3");
  g_hasDetourSyms = DtLoadNavMesh && DetourCtor && DetourDtor && DetourInitial && DetourIsWalkable;
  return true;
}

int resolveMapTid(int worldKey) {
  auto it = g_worldKeyToTid.find(worldKey);
  return it == g_worldKeyToTid.end() ? worldKey : it->second;
}

WorldMap* world_get(int worldKey) {
  if (!g_inited) return nullptr;
  int tid = resolveMapTid(worldKey);
  auto cached = g_maps.find(tid);
  if (cached != g_maps.end()) return cached->second;

  auto dirIt = g_worldDirs.find(tid);
  if (dirIt == g_worldDirs.end()) {
    g_maps[tid] = nullptr;
    return nullptr;
  }

  WorldMap* m = new WorldMap();
  m->tid = tid;
  m->dir = dirIt->second;
  memset(m->terrain, 0, sizeof m->terrain);
  memset(m->trace, 0, sizeof m->trace);
  memset(m->detour, 0, sizeof m->detour);

  // Follow gs.conf terrain_mirror (heightmap + navmesh, gs WorldTemplate::LoadTerrain)
  // and convex_mirror (convexdata, gs WorldTemplate::LoadTraceMan).
  std::string terrDir = resolveMirrorDir(tid, g_terrainMirror, m->dir);
  std::string convDir = resolveMirrorDir(tid, g_convexMirror, m->dir);

  // Terrain (heightmap.bytes)
  TerrainCtor(m->terrain);
  unsigned char cfg[512];
  memset(cfg, 0, sizeof cfg);
  strncpy((char*)(cfg + 0x14), terrDir.c_str(), 255);
  TerrainInit(m->terrain, cfg);
  void* heightPtr = nullptr;
  memcpy(&heightPtr, m->terrain, sizeof heightPtr);
  m->hasTerrain = TerrainIsLoaded(m->terrain) && heightPtr != nullptr;

  // Collision (convexdata.bytes)
  TraceCtor(m->trace);
  std::string convexPath = joinPath(convDir, g_collisionFile);
  if (access(convexPath.c_str(), R_OK) == 0) {
    TraceLoadConvex(m->trace, convexPath.c_str());
    m->hasTrace = TraceValid(m->trace);
  }

  // NavMesh (navmesh.bytes)
  if (g_hasDetourSyms) {
    std::string navPath = joinPath(terrDir, g_navmeshFile);
    if (access(navPath.c_str(), R_OK) == 0) {
      void* nav = DtLoadNavMesh(navPath.c_str());
      if (nav) {
        DetourCtor(m->detour);
        DetourInitial(m->detour, nav, m->terrain, m->trace);
        m->hasNav = true;
      }
    }
  }

  g_maps[tid] = m;
  if (terrDir != m->dir || convDir != m->dir) {
    fprintf(stderr, "skillhost: world %d (%s, terr=%s, conv=%s): terrain=%d trace=%d nav=%d\n",
            tid, m->dir.c_str(), terrDir.c_str(), convDir.c_str(),
            m->hasTerrain ? 1 : 0, m->hasTrace ? 1 : 0, m->hasNav ? 1 : 0);
  } else {
    fprintf(stderr, "skillhost: world %d (%s): terrain=%d trace=%d nav=%d\n",
            tid, m->dir.c_str(), m->hasTerrain ? 1 : 0, m->hasTrace ? 1 : 0, m->hasNav ? 1 : 0);
  }
  return m;
}

// Local vertical AABB drop matching gs DetourMan::GetValidPos constants (ext 0.2, 0.9, 0.2).
// trace_manager::AABBTrace adds ext.y to start.y internally (gs 0xad0bee), so pass feet pos.
bool traceFloor(WorldMap* m, const Vector3& pos, float up, float down, float& floorY, bool& startSolid) {
  static const Vector3 ext{0.2f, 0.9f, 0.2f};
  Vector3 start{pos.x, pos.y + up, pos.z};
  Vector3 delta{0.f, -down, 0.f};
  startSolid = false;
  float frac = 0.f;
  if (!TraceAABB(m->trace, start, delta, ext, startSolid, frac)) return false;
  if (startSolid) return true;
  floorY = pos.y - (frac * down - (up + 0.05f));
  return true;
}

}  // namespace

bool world_init(const std::string& gsDir) {
  if (g_inited) return true;
  if (!resolveSyms()) return false;
  if (!parseGsConf(gsDir)) {
    fprintf(stderr, "skillhost world: no [World_*] entries loaded from %s/gs.conf\n", gsDir.c_str());
    return false;
  }
  g_inited = true;
  fprintf(stderr, "skillhost world: ready (%zu worlds, detour=%d)\n",
          g_worldDirs.size(), g_hasDetourSyms ? 1 : 0);
  return true;
}

void world_set_map_tid(int worldKey, int mapTid, int instanceType, int difficulty) {
  if (worldKey <= 0 || mapTid <= 0) return;
  g_worldKeyToTid[worldKey] = mapTid;
  g_worldKeyToType[worldKey] = instanceType;
  g_worldKeyToDifficulty[worldKey] = difficulty;
}

static std::map<int, std::vector<unsigned>> g_worldKeyToBossDrops;

void world_set_boss_drops(int worldKey, const std::vector<unsigned>& tables) {
  if (tables.empty()) g_worldKeyToBossDrops.erase(worldKey);
  else g_worldKeyToBossDrops[worldKey] = tables;
}

const std::vector<unsigned>& world_boss_drops(int worldKey) {
  static const std::vector<unsigned> none;
  auto it = g_worldKeyToBossDrops.find(worldKey);
  return it == g_worldKeyToBossDrops.end() ? none : it->second;
}

int world_instance_type(int worldKey) {
  auto it = g_worldKeyToType.find(worldKey);
  return it == g_worldKeyToType.end() ? 0 : it->second;
}

int world_instance_difficulty(int worldKey) {
  auto it = g_worldKeyToDifficulty.find(worldKey);
  return it == g_worldKeyToDifficulty.end() ? 0 : it->second;
}

int world_map_tid(int worldKey) { return resolveMapTid(worldKey); }

void world_clear_maps() {
  g_worldKeyToTid.clear();
  g_worldKeyToType.clear();
  g_worldKeyToDifficulty.clear();
  g_worldKeyToBossDrops.clear();
}

float world_terrain_height(int worldKey, const Vector3& p) {
  if (!validCoord(p)) return p.y;
  WorldMap* m = world_get(worldKey);
  if (m && m->hasTerrain) {
    float h = TerrainGetHeightAt(m->terrain, p.x, p.z);
    if (validHeight(h)) return h;
  }
  return p.y;
}

bool world_is_walkable(int worldKey, const Vector3& p) {
  if (!validCoord(p)) return false;
  WorldMap* m = world_get(worldKey);
  if (m && m->hasNav) return DetourIsWalkable(m->detour, p);
  return true;
}

std::vector<Vector3> world_walk_path(int worldKey, const Vector3& from, const Vector3& to) {
  union Path {  // DetourPath
    char raw[64];
    std::vector<Vector3> v;
    Path() { memset(raw, 0, sizeof raw); }
    ~Path() { v.~vector(); }
  } path;
  if (!validCoord(from) || !validCoord(to)) return {};
  WorldMap* m = world_get(worldKey);
  if (!m || !m->hasNav || !DetourStraightPath) return {to};
  if (DetourStraightPath(m->detour, from, to, &path) < 0) return {};
  return path.v;
}

bool world_is_start_solid(int worldKey, const Vector3& pos) {
  if (!validCoord(pos)) return false;
  WorldMap* m = world_get(worldKey);
  if (!m) return false;
  if (m->hasTerrain) {
    float ht = TerrainGetHeightAt(m->terrain, pos.x, pos.z);
    if (validHeight(ht) && ht > pos.y + 0.0001f) return true;
  }
  if (m->hasTrace) {
    static const Vector3 ext{0.2f, 0.9f, 0.2f};
    bool ss = false;
    float frac = 0.f;
    TraceAABB(m->trace, pos, {0.f, -0.08f, 0.f}, ext, ss, frac);
    if (ss) return true;
    ss = false;
    TraceAABB(m->trace, pos, {0.f, 0.5f, 0.f}, ext, ss, frac);
    if (ss) return true;
  }
  return false;
}

bool world_get_valid_pos(int worldKey, Vector3& pos, bool large) {
  if (!validCoord(pos)) return false;
  WorldMap* m = world_get(worldKey);
  if (!m) return true;

  float up = large ? 50.0f : 1.0f;
  float down = large ? 50.5f : 1.5f;
  float hTerrain = m->hasTerrain ? TerrainGetHeightAt(m->terrain, pos.x, pos.z) : 0.f;
  bool haveH = m->hasTerrain && validHeight(hTerrain);
  bool snappedAbove = false;
  if (m->hasTrace && (!haveH || pos.y > hTerrain + 0.5f)) {
    float floorY = pos.y;
    bool startSolid = false;
    if (traceFloor(m, pos, 1.0f, 3.0f, floorY, startSolid)) {
      if (startSolid) return false;
      if (!haveH || floorY >= hTerrain) {
        pos.y = floorY;
        snappedAbove = true;
      }
    }
  }
  if (!snappedAbove) {
    if (haveH) pos.y = hTerrain + 0.05f;
    if (m->hasTrace) {
      float floorY = pos.y;
      bool startSolid = false;
      if (traceFloor(m, pos, up, down, floorY, startSolid)) {
        if (startSolid) return false;
        if (!haveH || floorY >= pos.y) pos.y = floorY;
      }
    }
  }
  if (haveH && pos.y < hTerrain + 0.001f) pos.y = hTerrain + 0.05f;
  if (world_is_start_solid(worldKey, pos)) return false;
  if (m->hasNav) return DetourIsWalkable(m->detour, pos);
  return true;
}

void world_snap_ground(int worldKey, Vector3& pos) {
  if (!validCoord(pos)) return;
  WorldMap* m = world_get(worldKey);
  if (!m) return;

  float hTerrain = m->hasTerrain ? TerrainGetHeightAt(m->terrain, pos.x, pos.z) : 0.f;
  bool haveH = m->hasTerrain && validHeight(hTerrain);
  if (m->hasTrace) {
    float floorY = pos.y;
    bool startSolid = false;
    if (traceFloor(m, pos, 1.0f, 1.5f, floorY, startSolid) && !startSolid &&
        (!haveH || floorY >= hTerrain - 0.05f)) {
      pos.y = (haveH && hTerrain > floorY) ? (hTerrain + 0.05f) : floorY;
      return;
    }
    floorY = pos.y;
    startSolid = false;
    if (traceFloor(m, pos, 2.0f, 3.5f, floorY, startSolid) && !startSolid &&
        (!haveH || floorY >= hTerrain - 0.05f)) {
      pos.y = (haveH && hTerrain > floorY) ? (hTerrain + 0.05f) : floorY;
      return;
    }
  }
  if (haveH && pos.y < hTerrain + 0.001f) {
    pos.y = hTerrain + 0.05f;
  }
}

bool world_get_move_pos(int worldKey, const Vector3& startPos, const Vector3& targetPos, Vector3& out) {
  if (!validCoord(startPos) || !validCoord(targetPos)) return false;
  Vector3 dir{targetPos.x - startPos.x, targetPos.y - startPos.y, targetPos.z - startPos.z};
  float sq = dir.x * dir.x + dir.y * dir.y + dir.z * dir.z;
  if (sq <= 1e-6f) return false;

  WorldMap* m = world_get(worldKey);
  if (!m || (!m->hasTerrain && !m->hasTrace)) {
    out = targetPos;
    return true;
  }

  float dist = std::sqrt(sq);
  dir.x /= dist;
  dir.y /= dist;
  dir.z /= dist;

  float step = 0.5f;
  if (dist < 0.7f) step = 0.1f;
  else if (dist < 1.2f) step = 0.2f;
  int steps = (int)(dist / step + 0.5f) + 1;
  if (steps <= 1) return false;

  static const Vector3 ext{0.2f, 0.9f, 0.2f};
  Vector3 cur = startPos;
  std::vector<Vector3> good;
  good.reserve((size_t)steps);
  int i = 0;
  for (; i < steps; ++i) {
    Vector3 delta{dir.x * step, dir.y * step, dir.z * step};
    Vector3 next{cur.x + delta.x, cur.y + delta.y, cur.z + delta.z};
    if (m->hasTerrain) {
      float hNext = TerrainGetHeightAt(m->terrain, next.x, next.z);
      float hCur = TerrainGetHeightAt(m->terrain, cur.x, cur.z);
      if (validHeight(hNext) && validHeight(hCur)) {
        float dx = next.x - cur.x;
        float dy = hNext - hCur;
        float dz = next.z - cur.z;
        float hlen2 = dx * dx + dz * dz;
        float tlen = std::sqrt(hlen2 + dy * dy);
        bool onTerrain = !m->hasTrace || cur.y <= hCur + 0.5f;
        if (onTerrain && dy > 0.f && tlen > 1e-6f && hlen2 > 0.f && (std::sqrt(hlen2) / tlen) < 0.707f) break;
        if (next.y < hNext) {
          if (hNext > next.y + 0.6f * step) break;
          delta.y += hNext - next.y;
          next.y = hNext;
        }
      }
    }
    if (m->hasTrace) {
      bool startSolid = false;
      float frac = 0.f;
      if (TraceAABB(m->trace, cur, delta, ext, startSolid, frac)) {
        if (startSolid) break;
        Vector3 upStart{cur.x, cur.y + 0.6f * step, cur.z};
        if (TraceAABB(m->trace, upStart, delta, ext, startSolid, frac)) break;
        Vector3 afterUp{upStart.x + delta.x, upStart.y + delta.y, upStart.z + delta.z};
        Vector3 downDelta{0.f, -0.6f * step, 0.f};
        if (TraceAABB(m->trace, afterUp, downDelta, ext, startSolid, frac)) {
          if (startSolid) break;
          float lift = 0.6f * step * (1.0f - frac);
          delta.y += lift;
          next.y += lift;
        }
      }
    }
    good.push_back(cur);
    cur = next;
  }
  if (i <= 1 || good.empty()) return false;

  // Match gs PlayerImpl::GetKnockBackPos (0x4864b1..0x486504): validate the
  // landing spot against StartSolid and DetourMan walkability, stepping back
  // along good positions if the furthest step lands inside geometry.
  for (size_t k = good.size(); k-- > 0;) {
    Vector3 cand = good[k];
    float h = m->hasTerrain ? TerrainGetHeightAt(m->terrain, cand.x, cand.z) : 0.f;
    bool haveH = m->hasTerrain && validHeight(h);
    if (!haveH || cand.y > h + 0.2f) {
      Vector3 v = cand;
      if (!world_get_valid_pos(worldKey, v, true)) {
        v = cand;
        world_snap_ground(worldKey, v);
      }
      cand = v;
    } else {
      world_snap_ground(worldKey, cand);
    }
    if (!world_is_start_solid(worldKey, cand) && (!m->hasNav || DetourIsWalkable(m->detour, cand))) {
      out = cand;
      return true;
    }
  }
  return false;
}
