// The code fixes of gsext (server/gsext, libgsext.so of the C++ lines) for the
// gs image that skillhost and growthhost map. The bytes and the switches are
// those of gsext.c: "name = on|off" in /data/shared_gg_active/gsext.conf (or
// $GSEXT_DIR), then in gsext.conf beside gs, then the environment variable
// GSEXT_PATCHES. Everything is on unless switched off; a fix that is off is
// also taken back when the gs file on disk was patched.
// animus (command 242) and tower_exp are not code of gs: animus.go, tower.go.
#include "gspatch.h"

#include <strings.h>

#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <fstream>
#include <map>
#include <sstream>
#include <string>
#include <vector>

namespace {

const char kActOld[] =
    "83bd60ffffff00757af30f108574ffffff0f2e0524c53f000f93c084c07471f30f108d74fffffff30f100511c53f000f"
    "2ec10f93c084c0745780bd64ffffff0074158b4594f30f2ac0f30f598574fffffff30f2cc0eb1e8b4594f30f2ac0f30f"
    "598574ffffff0f14c00f5ac0e85b80cdfff20f2cc08945ec8b45940345ec894594eb0d8b45940faf8560ffffff894594";
const char kActV1[] =
    "8b8560ffffff85c0743c8b459085c07e123dd00700007d0b489880b820e60f0100750f8b45940faf8560ffffff894594"
    "eb5cf30f2a8560fffffff30f594594f30f114594eb48f30f108574ffffff0f2e05e7c43f0072370f2e05e2c43f00772e"
    "f30f2a4594f30f598574ffffff80bd64ffffff007406f30f2cc0eb0f0f14c00f5ac0e84580cdfff20f2cc00145949090";
const char kActNew[] =
    "8b459031c93dd007000073070fb68820e60f018b8560ffffff85c0741885c975090faf4594894594eb66f30f2ac0f30f"
    "594594eb2bf30f108d74ffffff0f2e0df8c43f00724a0f2e0df3c43f00774185c97414f30f104594f30f59c8f30f58c1"
    "f30f114594eb29f30f2a4594f30f59c180bd64ffffff007406f30f2cc0eb0c0f5ac0e84580cdfff20f2cc00145949090";
const char kDeactOld[] =
    "83bd60ffffff00757af30f108574ffffff0f2e0510c33f000f93c084c07471f30f108d74fffffff30f1005fdc23f000f"
    "2ec10f93c084c0745780bd64ffffff0074158b4594f30f2ac0f30f598574fffffff30f2cc0eb1e8b4594f30f2ac0f30f"
    "598574ffffff0f14c00f5ac0e8477ecdfff20f2cc08945ec8b45940345ec894594eb0d8b45940faf8560ffffff894594";
const char kDeactV1[] =
    "8b8560ffffff85c0743c8b459085c07e123dd00700007d0b489880b820e60f0100750f8b45940faf8560ffffff894594"
    "eb5cf30f2a8560fffffff30f594594f30f114594eb48f30f108574ffffff0f2e05d3c23f0072370f2e05cec23f00772e"
    "f30f2a4594f30f598574ffffff80bd64ffffff007406f30f2cc0eb0f0f14c00f5ac0e8317ecdfff20f2cc00145949090";
const char kDeactNew[] =
    "8b459031c93dd007000073070fb68820e60f018b8560ffffff85c0741885c975090faf4594894594eb66f30f2ac0f30f"
    "594594eb2bf30f108d74ffffff0f2e0de4c23f00724a0f2e0ddfc23f00774185c97414f30f104594f30f59c8f30f58c1"
    "f30f114594eb29f30f2a4594f30f59c180bd64ffffff007406f30f2cc0eb0c0f5ac0e8317ecdfff20f2cc00145949090";

struct Patch {
  const char* feature;
  uintptr_t addr;
  const char *old, *now, *alt;  // alt: an older version of the fix
};
const Patch kPatches[] = {
    // CalcMedalFightValue: medals of quality 7
    {"medal_q7", 0x6accf9, "837ddc06", "837ddc07", nullptr},
    {"medal_q7", 0x6acd94, "837ddc047410", "837ddc037f10", nullptr},
    // GetMonsterConfigID: oracle maze over level 100
    {"maze200", 0x6af4f4, "837de8647f08", "837de8649090", nullptr},
    // C2S 142: up to 2000 mount crests in one command instead of 499
    {"crest2000", 0x577b44, "3df3010000", "3dd0070000", nullptr},
    // the limit of float_scale: 10.001 -> 100
    {"ratio100", 0xb4f774, "19042041", "0000c842", nullptr},
    // ActivateGroup, DeactivateGroup: float properties of titles, medals and mount equipment
    {"title_float", 0x753234, kActOld, kActNew, kActV1},
    {"title_float", 0x753448, kDeactOld, kDeactNew, kDeactV1},
    // Servant::GainExp: no limit by the level of the player
    {"servant_lvl", 0x77c577, "e860f0d3ff38c3", "80fbc790909090", nullptr},
};

std::string bytes(const char* hex) {
  std::string b;
  for (; hex && hex[0] && hex[1]; hex += 2) {
    char x[3] = {hex[0], hex[1], 0};
    b += (char)strtol(x, nullptr, 16);
  }
  return b;
}

bool is(uintptr_t a, const std::string& b) { return !b.empty() && memcmp((const void*)a, b.data(), b.size()) == 0; }

struct Switches {
  std::map<std::string, bool> on;
  bool all = true;
  void set(const std::string& name, bool v) {
    if (name == "all" || name == "none") {
      on.clear();
      all = name == "all" ? v : !v;
      return;
    }
    on[name] = v;
  }
  bool get(const std::string& name) const {
    auto it = on.find(name);
    return it == on.end() ? all : it->second;
  }
};

// 1 on, 0 off, -1 neither
int boolOf(const std::string& v) {
  for (const char* s : {"1", "on", "yes", "true", "enable", "enabled"})
    if (strcasecmp(v.c_str(), s) == 0) return 1;
  for (const char* s : {"0", "off", "no", "false", "disable", "disabled"})
    if (strcasecmp(v.c_str(), s) == 0) return 0;
  return -1;
}

std::string lower(std::string s) {
  for (char& c : s) c = (char)tolower((unsigned char)c);
  return s;
}

void readConf(const std::string& path, Switches* sw) {
  std::ifstream f(path);
  std::string line;
  while (std::getline(f, line)) {
    line = line.substr(0, line.find('#'));
    for (char& c : line)
      if (c == '=' || c == ':') c = ' ';
    std::istringstream in(line);
    std::string k, v;
    if (in >> k >> v && boolOf(v) >= 0) sw->set(lower(k), boolOf(v) == 1);
  }
}

void readEnv(const char* e, Switches* sw) {
  std::string s = e ? e : "";
  for (char& c : s)
    if (c == ',' || c == ';') c = ' ';
  std::istringstream in(s);
  std::string w;
  while (in >> w) {
    bool on = true;
    if (w[0] == '-' || w[0] == '!') { on = false; w = w.substr(1); }
    else if (w[0] == '+') w = w.substr(1);
    size_t q = w.find('=');
    if (q != std::string::npos) {
      int b = boolOf(w.substr(q + 1));
      if (b == 0) on = !on;
      w = w.substr(0, q);
    }
    if (!w.empty()) sw->set(lower(w), on);
  }
}

}  // namespace

void gspatch_apply(const char* gs) {
  Switches sw;
  const char* dir = getenv("GSEXT_DIR");
  readConf(std::string(dir && dir[0] ? dir : "/data/shared_gg_active") + "/gsext.conf", &sw);
  std::string beside = gs;
  size_t cut = beside.rfind('/');
  beside = cut == std::string::npos ? "." : beside.substr(0, cut);
  readConf(beside + "/gsext.conf", &sw);
  readEnv(getenv("GSEXT_PATCHES"), &sw);

  std::vector<std::string> features;
  for (auto& p : kPatches)
    if (features.empty() || features.back() != p.feature) features.push_back(p.feature);
  std::string line;
  for (auto& f : features) {
    bool known = true, on = sw.get(f);
    for (auto& p : kPatches)
      if (f == p.feature && !is(p.addr, bytes(p.old)) && !is(p.addr, bytes(p.now)) && !is(p.addr, bytes(p.alt))) known = false;
    line += " " + f + (known ? on ? "=on" : "=off" : "=unknown gs");
    if (!known) continue;
    for (auto& p : kPatches)
      if (f == p.feature) {
        std::string b = bytes(on ? p.now : p.old);
        memcpy((void*)p.addr, b.data(), b.size());
      }
  }
  fprintf(stderr, "gspatch:%s\n", line.c_str());
}
