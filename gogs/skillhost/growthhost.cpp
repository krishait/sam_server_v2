// growthhost: the player code of the original gs (progression systems, fight
// value, vitality) in a process of its own. See ../docs/GOGS.md.
#include "gsimage.h"
#include <array>
#include <dlfcn.h>
#include <elf.h>
#include <fcntl.h>
#include <link.h>
#include <signal.h>
#include <sys/mman.h>
#include <sys/time.h>
#include <time.h>
#include <ucontext.h>
#include <unistd.h>
#include <cstdarg>
#include <cstdint>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <memory>
#include <set>
#include <string>
#include <vector>

namespace {
// "symbol+0x12" for an address of the gs image, else module+offset.
std::string where(uintptr_t a) {
  static std::map<uintptr_t, const char*>* byAddr = nullptr;
  if (!byAddr) {
    byAddr = new std::map<uintptr_t, const char*>();
    for (auto& kv : gsimage_all_syms()) (*byAddr)[kv.second] = kv.first.c_str();
  }
  char buf[64];
  Dl_info di;
  bool lib = dladdr((void*)a, &di) && di.dli_fbase;
  if (!lib && !byAddr->empty() && a < byAddr->rbegin()->first) {
    auto it = byAddr->upper_bound(a);
    if (it != byAddr->begin()) {
      --it;
      snprintf(buf, sizeof buf, "+0x%lx", (unsigned long)(a - it->first));
      return std::string(it->second) + buf;
    }
  }
  if (lib && di.dli_sname) {
    snprintf(buf, sizeof buf, "+0x%lx", (unsigned long)(a - (uintptr_t)di.dli_saddr));
    return std::string(di.dli_sname) + buf;
  }
  snprintf(buf, sizeof buf, "+0x%lx", (unsigned long)(a - (lib ? (uintptr_t)di.dli_fbase : 0)));
  return std::string(lib ? di.dli_fname : "") + buf;
}

// The frame pointer chain: gs is built with frame pointers.
void printStack(uintptr_t pc, uintptr_t bp, uintptr_t sp) {
  fprintf(stderr, "  at %s\n", where(pc).c_str());
  if (pc < 0x1000) fprintf(stderr, "  from %s\n", where(*(uintptr_t*)sp).c_str());
  for (int i = 0; i < 24 && bp > 0x10000 && !(bp & 7); i++) {
    uintptr_t* f = (uintptr_t*)bp;
    if (f[0] <= bp) break;
    fprintf(stderr, "  by %s\n", where(f[1]).c_str());
    bp = f[0];
  }
}

void onCrash(int sig, siginfo_t* si, void* uc) {
  auto* c = (ucontext_t*)uc;
  fprintf(stderr, "growthhost: signal %d, address %p\n", sig, si->si_addr);
  printStack(c->uc_mcontext.gregs[REG_RIP], c->uc_mcontext.gregs[REG_RBP], c->uc_mcontext.gregs[REG_RSP]);
  _exit(128 + sig);
}

std::string g_dir = ".";
bool g_verbose = false;

// ---- libskill.so and libtask.so take what they need from the gs image

// The names a library imports, or those it defines.
bool symbolsOf(const std::string& path, bool imports, std::set<std::string>* out) {
  int fd = open(path.c_str(), O_RDONLY);
  if (fd < 0) return false;
  off_t n = lseek(fd, 0, SEEK_END);
  void* m = mmap(nullptr, n, PROT_READ, MAP_PRIVATE, fd, 0);
  close(fd);
  if (m == MAP_FAILED) return false;
  auto* b = (const char*)m;
  auto* eh = (const Elf64_Ehdr*)b;
  auto* sh = (const Elf64_Shdr*)(b + eh->e_shoff);
  for (int i = 0; i < eh->e_shnum; i++) {
    if (sh[i].sh_type != SHT_DYNSYM) continue;
    auto* sym = (const Elf64_Sym*)(b + sh[i].sh_offset);
    const char* str = b + sh[sh[i].sh_link].sh_offset;
    for (size_t k = 1; k < sh[i].sh_size / sizeof(Elf64_Sym); k++)
      if ((sym[k].st_shndx == SHN_UNDEF) == imports) out->insert(str + sym[k].st_name);
  }
  munmap(m, n);
  return true;
}

// A shared object in memory whose only content is absolute symbols (name ->
// address in the gs image), so that the dynamic loader binds the libraries.
bool exportSymbols(const std::map<std::string, uintptr_t>& syms, std::string* err) {
  std::string str(1, '\0');
  std::vector<Elf64_Sym> sym(1);
  memset(&sym[0], 0, sizeof sym[0]);
  auto hash = [](const char* s) {
    uint32_t h = 0, g;
    for (; *s; s++) { h = (h << 4) + (unsigned char)*s; if ((g = h & 0xf0000000)) h ^= g >> 24; h &= ~g; }
    return h;
  };
  const uint32_t nb = 257;
  std::vector<uint32_t> bucket(nb, 0), chain(1, 0);
  for (auto& kv : syms) {
    Elf64_Sym s;
    memset(&s, 0, sizeof s);
    s.st_name = str.size();
    s.st_info = ELF64_ST_INFO(STB_GLOBAL, STT_NOTYPE);
    s.st_shndx = SHN_ABS;
    s.st_value = kv.second;
    str += kv.first;
    str += '\0';
    uint32_t h = hash(kv.first.c_str()) % nb;
    chain.push_back(bucket[h]);
    bucket[h] = sym.size();
    sym.push_back(s);
  }
  size_t soname = str.size();
  str += "libgsimage.so";
  str += '\0';
  std::vector<uint32_t> ht = {nb, (uint32_t)sym.size()};
  ht.insert(ht.end(), bucket.begin(), bucket.end());
  ht.insert(ht.end(), chain.begin(), chain.end());
  size_t oPh = sizeof(Elf64_Ehdr), oDyn = oPh + 2 * sizeof(Elf64_Phdr), nDyn = 7;
  size_t oSym = oDyn + nDyn * sizeof(Elf64_Dyn), oHash = oSym + sym.size() * sizeof(Elf64_Sym);
  size_t oStr = oHash + ht.size() * 4, total = oStr + str.size();
  std::vector<char> f(total, 0);
  Elf64_Ehdr eh;
  memset(&eh, 0, sizeof eh);
  memcpy(eh.e_ident, ELFMAG, SELFMAG);
  eh.e_ident[EI_CLASS] = ELFCLASS64; eh.e_ident[EI_DATA] = ELFDATA2LSB; eh.e_ident[EI_VERSION] = EV_CURRENT;
  eh.e_type = ET_DYN; eh.e_machine = EM_X86_64; eh.e_version = EV_CURRENT;
  eh.e_phoff = oPh; eh.e_ehsize = sizeof eh; eh.e_phentsize = sizeof(Elf64_Phdr); eh.e_phnum = 2;
  Elf64_Phdr ph[2];
  memset(ph, 0, sizeof ph);
  ph[0].p_type = PT_LOAD; ph[0].p_flags = PF_R | PF_W; ph[0].p_filesz = ph[0].p_memsz = total; ph[0].p_align = 4096;
  ph[1].p_type = PT_DYNAMIC; ph[1].p_flags = PF_R | PF_W; ph[1].p_offset = ph[1].p_vaddr = ph[1].p_paddr = oDyn;
  ph[1].p_filesz = ph[1].p_memsz = nDyn * sizeof(Elf64_Dyn); ph[1].p_align = 8;
  Elf64_Dyn dyn[7];
  memset(dyn, 0, sizeof dyn);
  dyn[0].d_tag = DT_SONAME; dyn[0].d_un.d_val = soname;
  dyn[1].d_tag = DT_HASH;   dyn[1].d_un.d_ptr = oHash;
  dyn[2].d_tag = DT_SYMTAB; dyn[2].d_un.d_ptr = oSym;
  dyn[3].d_tag = DT_SYMENT; dyn[3].d_un.d_val = sizeof(Elf64_Sym);
  dyn[4].d_tag = DT_STRTAB; dyn[4].d_un.d_ptr = oStr;
  dyn[5].d_tag = DT_STRSZ;  dyn[5].d_un.d_val = str.size();
  memcpy(&f[0], &eh, sizeof eh);
  memcpy(&f[oPh], ph, sizeof ph);
  memcpy(&f[oDyn], dyn, sizeof dyn);
  memcpy(&f[oSym], sym.data(), sym.size() * sizeof(Elf64_Sym));
  memcpy(&f[oHash], ht.data(), ht.size() * 4);
  memcpy(&f[oStr], str.data(), str.size());
  int fd = memfd_create("gsimage", MFD_CLOEXEC);
  if (fd < 0 || write(fd, f.data(), f.size()) != (ssize_t)f.size()) { *err = "memfd"; return false; }
  std::string p = "/proc/self/fd/" + std::to_string(fd);
  if (!dlopen(p.c_str(), RTLD_NOW | RTLD_GLOBAL)) { *err = dlerror(); return false; }
  return true;
}

bool loadLibs(std::string* err) {
  std::set<std::string> want;
  std::string libs[2] = {g_dir + "/libtask.so", g_dir + "/libskill.so"};
  for (auto& l : libs)
    if (!symbolsOf(l, true, &want)) { *err = "no " + l; return false; }
  std::map<std::string, uintptr_t> syms;
  for (auto& n : want)
    if (void* a = gsimage_sym(n.c_str()))
      if (!dlsym(RTLD_DEFAULT, n.c_str())) syms[n] = (uintptr_t)a;
  if (!exportSymbols(syms, err)) return false;
  // the libraries want each other too (order as in gs: libtask, libskill)
  for (auto& l : libs)
    if (!dlopen(l.c_str(), RTLD_LAZY | RTLD_GLOBAL)) { *err = dlerror(); return false; }
  fprintf(stderr, "growthhost: %zu gs symbols given to libskill and libtask\n", syms.size());
  return true;
}

// ---- gs functions by name
template <class F> F sym(const char* n) {
  void* a = gsimage_sym(n);
  if (!a) { fprintf(stderr, "growthhost: gs symbol %s missing\n", n); exit(1); }
  return (F)a;
}
std::string mangled(const std::string& cls, const std::string& fn) {
  return "_ZN" + std::to_string(cls.size()) + cls + std::to_string(fn.size()) + fn;
}
template <class T> T& at(void* p, size_t off) { return *(T*)((char*)p + off); }
template <class R, class... A> R vcall(void* obj, size_t slot, A... a) {
  return (*(R(**)(void*, A...))(*(char**)obj + slot))(obj, a...);
}

// Code pages within reach of a 5 byte jmp from fn.
unsigned char* nearCode(uintptr_t fn, size_t n) {
  struct Page { unsigned char* p; size_t used; };
  static std::vector<Page> pages;
  for (auto& g : pages)
    if (g.used + n <= 65536 && llabs((long long)((uintptr_t)g.p - fn)) < 0x70000000) {
      unsigned char* c = g.p + g.used;
      g.used += n;
      return c;
    }
  for (long long d = 0x400000; d < 0x60000000; d += 0x400000)
    for (long long at : {(long long)fn + d, (long long)fn - d}) {
      if (at < 0x100000) continue;
      void* want = (void*)(at & ~0xffffLL);
      void* m = mmap(want, 65536, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS | MAP_FIXED_NOREPLACE, -1, 0);
      if (m == want) {
        pages.push_back({(unsigned char*)m, n});
        return (unsigned char*)m;
      }
      if (m != MAP_FAILED) munmap(m, 65536);
    }
  fprintf(stderr, "growthhost: no memory near %p\n", (void*)fn);
  abort();
}

// A jmp of 5 bytes at the entry of a function (many are shorter than a jmp to
// any address) to code nearby that goes on to target.
void hook(uintptr_t fn, const void* target) {
  unsigned char* s = nearCode(fn, 16);
  s[0] = 0x49; s[1] = 0xbb;  // movabs $target, %r11
  memcpy(s + 2, &target, 8);
  s[10] = 0x41; s[11] = 0xff; s[12] = 0xe3;  // jmp *%r11
  uintptr_t pg = fn & ~(uintptr_t)4095;
  mprotect((void*)pg, 8192, PROT_READ | PROT_WRITE | PROT_EXEC);
  int32_t rel = (int32_t)((intptr_t)s - (intptr_t)(fn + 5));
  *(unsigned char*)fn = 0xe9;
  memcpy((void*)(fn + 1), &rel, 4);
}
void hook(const char* name, const void* target) { hook((uintptr_t)sym<void*>(name), target); }

// A stub per silenced function: logs its name (-v) and returns 0.
extern "C" void growth_silent(const char* name) { if (g_verbose) fprintf(stderr, "growthhost: %s skipped\n", name); }
extern "C" int growth_task(const char* name, uint32_t a, uint32_t b, uint32_t c);
void silence(uintptr_t fn, const char* name) {
  static unsigned char* page = nullptr;
  static size_t used = 4096;
  if (used + 48 > 4096) {
    page = (unsigned char*)mmap(nullptr, 4096, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    used = 0;
  }
  unsigned char* c = page + used;
  used += 48;
  void* t = (void*)growth_silent;
  const unsigned char code[] = {0x48, 0xbf, 0, 0, 0, 0, 0, 0, 0, 0,        // movabs $name, %rdi
                                0x48, 0xb8, 0, 0, 0, 0, 0, 0, 0, 0,        // movabs $fn, %rax
                                0x48, 0x83, 0xec, 0x08, 0xff, 0xd0,        // sub $8, %rsp; call *%rax
                                0x48, 0x83, 0xc4, 0x08, 0x31, 0xc0, 0x31, 0xd2,  // add $8, %rsp; xor %eax, %eax; xor %edx, %edx
                                0x0f, 0x57, 0xc0, 0xc3};                   // xorps %xmm0, %xmm0; ret
  memcpy(c, code, sizeof code);
  memcpy(c + 2, &name, 8);
  memcpy(c + 12, &t, 8);
  hook(fn, c);
}

// The entry of a libtask OnTaskXxx: growth_task(name, a, b, c).
void hookTask(const std::string& name) {
  void* fn = dlsym(RTLD_DEFAULT, name.c_str());
  if (!fn) return;
  static unsigned char* page = nullptr;
  static size_t used = 4096;
  if (used + 32 > 4096) {
    page = (unsigned char*)mmap(nullptr, 4096, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    used = 0;
  }
  unsigned char* c = page + used;
  used += 32;
  const char* n = strdup(name.c_str());
  void* t = (void*)growth_task;
  c[0] = 0x48; c[1] = 0xbf; memcpy(c + 2, &n, 8);    // movabs $name, %rdi
  c[10] = 0x48; c[11] = 0xb8; memcpy(c + 12, &t, 8);  // movabs $fn, %rax
  c[20] = 0xff; c[21] = 0xe0;                         // jmp *%rax
  hook((uintptr_t)fn, c);
}

// ---- packets to the client
struct Packet { std::vector<unsigned char> data; int to = 0; };  // to: 0 the player, 1 those around, 2 both, 9 ctrl (onCommon), 10 ctrl (onProtocol)
std::vector<Packet> g_out;
bool g_collect = false;

void collect(const void* p, size_t n, int to) {
  if (g_collect && n >= 2) g_out.push_back({std::vector<unsigned char>((const unsigned char*)p, (const unsigned char*)p + n), to});
}
bool onSendClient(int, int64_t, int, const void* p, size_t n) { collect(p, n, 0); return true; }
// AutoBroadcastCSMsg and its team variants: except is the player left out (0 or -1: nobody)
int toWhom(int64_t except) { return except > 0 ? 1 : 2; }
void onBroadcast(void*, void*, const void* p, size_t n, int64_t except, int) { collect(p, n, toWhom(except)); }
void onBroadcastTeam(void*, void*, const void* p, size_t n, int64_t, int64_t except, int) {}
void onBroadcastNoTeam(void*, void*, const void* p, size_t n, int64_t, int64_t except, int) { collect(p, n, toWhom(except)); }
void onBroadcastNear(void*, void*, const void* p, size_t n, const void*, float) { collect(p, n, 2); }
bool onMultiSend(int, const void*, const void*, const void* p, size_t n, int64_t) {
  return true;
}
// GMSV::SendCommonCommand: {i32 command, i64 a, b, i32 c, d, data} for ctrl
// LineClientManager::DispatchProtocol: {u32 type, the message} for ctrl
bool onProtocol(void*, int, void* proto) {
  if (!g_collect) return true;
  uint32_t type = (uint32_t)vcall<int>(proto, 0x28);
  alignas(16) char os[128] = {};
  sym<void (*)(void*)>("_ZN5UENET12OctetsStreamC1Ev")(os);
  vcall<void*>(proto, 0, (void*)os);
  void* oct = sym<void* (*)(void*)>("_ZN5UENET12OctetsStreamcvRNS_6OctetsEEv")(os);
  auto* b = sym<const unsigned char* (*)(void*)>("_ZN5UENET6Octets5beginEv")(oct);
  size_t n = sym<size_t (*)(void*)>("_ZNK5UENET6Octets4sizeEv")(oct);
  Packet k;
  k.to = 10;
  k.data.assign((unsigned char*)&type, (unsigned char*)&type + 4);
  k.data.insert(k.data.end(), b, b + n);
  g_out.push_back(std::move(k));
  sym<void (*)(void*)>("_ZN5UENET12OctetsStreamD1Ev")(os);
  return true;
}

void* g_player = nullptr;  // Game::FindPlayer finds only the player of the call
void* findPlayer(int64_t id, int* line) {
  if (line) *line = 0;
  return g_player && at<int64_t>(g_player, 0x40) == id ? g_player : nullptr;
}

bool onCommon(int cmd, int64_t a, int64_t b, int c, int d, const void* p, size_t n) {
  if (!g_collect) return true;
  Packet k;
  k.to = 9;
  auto put = [&](const void* v, size_t len) { k.data.insert(k.data.end(), (const unsigned char*)v, (const unsigned char*)v + len); };
  put(&cmd, 4); put(&a, 8); put(&b, 8); put(&c, 4); put(&d, 4);
  if (p) put(p, n);
  g_out.push_back(std::move(k));
  return true;
}
// GMSV::SendAcceptChargeAwardRequest: the award for a top-up is given by the
// database, gogs asks it (charge_award.go)
struct AwardObj { int tid, count, location; };
struct ChargeAward { int tid, mask; int64_t money; int bindCash; std::vector<AwardObj> objs; };
std::vector<ChargeAward> g_charge;
bool onChargeAward(void*, int tid, int mask, int64_t money, int bindCash, const std::vector<AwardObj>& objs) {
  if (g_collect) g_charge.push_back({tid, mask, money, bindCash, objs});
  return true;
}
// Log::Log(level, fmt, ...)
struct LogLine { int level; std::string text; };
std::vector<LogLine> g_logs;
void onLog(int level, const char* fmt, ...) {
  if (!g_verbose && !g_collect) return;
  char buf[2048];
  va_list ap;
  va_start(ap, fmt);
  vsnprintf(buf, sizeof buf, fmt, ap);
  va_end(ap);
  if (g_verbose) fprintf(stderr, "gs log %d: %s\n", level, buf);
  if (g_collect && g_logs.size() < 1000) g_logs.push_back({level, buf});
}

// ---- what the quests must hear: OnTaskXxx(TaskInterface*, a, b, c) of libtask
struct TaskEvent { std::string name; uint32_t a, b, c; };
std::vector<TaskEvent> g_tasks;
// Always true: OnTaskForceAward tells whether the player has the quest, gogs asks before (wipeoutWeek).
extern "C" int growth_task(const char* name, uint32_t a, uint32_t b, uint32_t c) {
  if (g_verbose) fprintf(stderr, "growthhost: %s %u %u %u\n", name, a, b, c);
  if (g_collect) g_tasks.push_back({name, a, b, c});
  return 1;
}
// gs ASSERT_FAIL prints and returns 0, and the ASSERT macro then writes to that
// address (a crash on purpose). Here a scratch int (below 2 GB: it returns int*
// through an int) takes the write and the work goes on.
int* g_scratch = nullptr;
int* onAssert(const char* what, const char* file, int line) {
  fprintf(stderr, "growthhost: gs assert %s (%s:%d)\n", what ? what : "?", file ? file : "?", line);
  if (g_verbose) { void* bp = __builtin_frame_address(0); printStack((uintptr_t)__builtin_return_address(0), *(uintptr_t*)bp, 0); }
  return g_scratch;
}

// HomeWorldManager::CalcLivableLv: gs takes the table of its home world manager,
// which is not here. HOME_LIVABLE_LEVEL_CONFIG: 10 x {name, from, ...}.
int onLivableLv(float v) {
  auto* c = sym<const char* (*)(void*, int)>("_ZN11itemdataman18get_first_data_ptrE9DATA_TYPE")(sym<void* (*)()>("_ZN4Game10GetDataManEv")(), 0x68);
  int lvl = 0;
  for (int k = 0; c && k < 10; k++) {
    int from;
    memcpy(&from, c + 20 * k + 0xc, 4);
    if (from < 0) break;
    if (v >= (float)from) lvl = k;
  }
  return lvl;
}

// The gs timer thread does not run: seconds are the system time, ticks 50 ms.
int64_t sysTime(void*) { return time(nullptr); }
void sysTimeval(void*, struct timeval* tv) { gettimeofday(tv, nullptr); }
int64_t sysTick(void*) {
  struct timespec ts;
  clock_gettime(CLOCK_MONOTONIC, &ts);
  return ts.tv_sec * 20 + ts.tv_nsec / 50000000;
}
int noTimer() { return -1; }
void* g_noRegions = nullptr;  // an empty UERegionSet for every world
void* regionSet(void*) { return g_noRegions; }

// What the top lists of the server give the player of the request (gogs
// top_title.go). While he is loaded he gets the titles he was saved with: the
// heartbeat compares them with those he has now.
struct Tops {
  int64_t gen = 0;       // when the titles were worked out, 0: no top lists yet
  bool fresh = false;    // new since the chat skins were looked at
  bool loading = false;
  std::vector<int> now, saved;
  std::map<int, int> ranks;  // table -> place
} g_tops;
struct TitleInfo { int id; int64_t time; uint8_t viewed; };
bool topTitles(int64_t, std::map<int, TitleInfo>& m, int64_t& gen) {
  for (int id : g_tops.loading || !g_tops.gen ? g_tops.saved : g_tops.now) m.insert({id, TitleInfo{id, 1, 0}});
  gen = g_tops.loading && g_tops.gen ? 1 : g_tops.gen;
  return true;
}
int64_t topGen() { return g_tops.gen; }
void topRanks(int64_t, const std::vector<int>& tables, std::map<int, int>& ranks) {
  for (int t : tables) {
    auto it = g_tops.ranks.find(t);
    ranks.insert({t, it == g_tops.ranks.end() ? -1 : it->second});
  }
}

std::map<int, int64_t> g_mapOwners;
int64_t mapOwnerLeague(int mapTid) {
  auto it = g_mapOwners.find(mapTid);
  return it == g_mapOwners.end() ? 0 : it->second;
}

// Functions silenced only for some requests (the activity awards take most of
// the time of a load, and most commands do not touch them).
struct Switch { uintptr_t fn; unsigned char code[13], skip[13]; };
std::vector<Switch> g_awardFns;
bool g_awardsOn = true;
void awards(bool on) {
  if (g_awardFns.empty())
    for (const char* n : {"_ZN19PlayerActivityAward4LoadEP10PlayerImplPKvmRKN3GDB15act_record_listE",
                          "_ZN19PlayerActivityAward19OnFightValueRefreshEP10PlayerImpl"}) {
      Switch w;
      w.fn = (uintptr_t)sym<void*>(n);
      memcpy(w.code, (void*)w.fn, sizeof w.code);
      silence(w.fn, n);
      memcpy(w.skip, (void*)w.fn, sizeof w.skip);
      memcpy((void*)w.fn, w.code, sizeof w.code);
      g_awardFns.push_back(w);
    }
  if (on == g_awardsOn) return;
  g_awardsOn = on;
  for (auto& w : g_awardFns) memcpy((void*)w.fn, on ? w.code : w.skip, sizeof w.code);
}

// ---- start of gs without its world, network and database

void* dataMan() { return sym<void*>("_ZN4Game8_datamanE"); }

bool initGs() {
  g_scratch = (int*)mmap(nullptr, 4096, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_32BIT, -1, 0);
  // global constructors of gs, last first
  uintptr_t* ctors = sym<uintptr_t*>("__CTOR_LIST__");
  uintptr_t* end = sym<uintptr_t*>("__CTOR_END__");
  for (uintptr_t* p = end - 1; p > ctors; p--)
    if (*p && *p != (uintptr_t)-1) ((void (*)())*p)();
  hook("ASSERT_FAIL", (void*)onAssert);
  hook("_ZN16HomeWorldManager13CalcLivableLvEf", (void*)onLivableLv);
  hook("_ZN3Log3LogEiPKcz", (void*)onLog);
  // nothing leaves this process: GMSV (net, ctrl) and the database calls of GDB
  auto passed = [](const std::string& n) {  // these go to ctrl through onProtocol
    for (const char* f : {"SendUseGiftCardRequest", "SendBindSpreaderRequest", "SendBindPartner", "SendBindError", "BroadChatMsg"})
      if (n.find(f) != std::string::npos) return true;
    return false;
  };
  for (auto& kv : gsimage_all_syms()) {
    const std::string& n = kv.first;
    if (n.compare(0, 8, "_ZN4GMSV") == 0 && !passed(n) && n.find("CheckCompile") == std::string::npos && n[8] > '0' && n[8] <= '9' &&
        n.find("C1E") == std::string::npos && n.find("C2E") == std::string::npos && n.find("D1E") == std::string::npos &&
        n.find("D2E") == std::string::npos && n.find("D0E") == std::string::npos && kv.second < 0xad0000)
      silence(kv.second, n.c_str());
  }
  hook("_ZN5UENET17LineClientManager16DispatchProtocolEiPKNS_8ProtocolE", (void*)onProtocol);
  hook("_ZN5UENET17LineClientManager16DispatchProtocolEiRKNS_8ProtocolE", (void*)onProtocol);
  hook("_ZN4Game10FindPlayerElRi", (void*)findPlayer);
  hook("_ZN4GMSV14SendClientDataEiliPKvm", (void*)onSendClient);
  hook("_ZN4GMSV19MultiSendClientDataEiPKSt4pairIliES3_PKvml", (void*)onMultiSend);
  hook("_ZN4GMSV19MultiSendClientDataEiPKSt4pairIliES3_PKvm", (void*)onMultiSend);
  hook("_ZN4GMSV17SendCommonCommandEilliiPKvm", (void*)onCommon);
  hook("_ZN4Game11GetTopTitleElRSt3mapIi12title_info_tSt4lessIiESaISt4pairIKiS1_EEERl", (void*)topTitles);
  hook("_ZN4Game18GetTopTitleGenTimeEv", (void*)topGen);
  hook("_ZN4GMSV14GetTopListRankElRKSt6vectorIiSaIiEERSt3mapIiiSt4lessIiESaISt4pairIKiiEEE", (void*)topRanks);
  hook("_ZN4Game17GetMapOwnerLeagueEi", (void*)mapOwnerLeague);
  hook("_ZN4GMSV28SendAcceptChargeAwardRequestE15ObjectInterfaceiiliRKSt6vectorINS_18charge_award_obj_tESaIS2_EE", (void*)onChargeAward);

  // no map here: gogs shows the player around and enters the region itself
  hook("_Z18AutoBroadcastCSMsgP5WorldP5SlicePKvmli", (void*)onBroadcast);
  hook("_Z18AutoBroadcastCSMsgP5WorldP5SlicePKvmlli", (void*)onBroadcastNoTeam);
  hook("_Z32AutoBroadcastCSMsgExceptTeammateP5WorldP5SlicePKvmlli", (void*)onBroadcastNoTeam);
  hook("_Z26AutoBroadcastCSMsgTeammateP5WorldP5SlicePKvmlli", (void*)onBroadcastTeam);
  hook("_Z18AutoBroadcastCSMsgP5WorldP5SlicePKvmRK7Vector3f", (void*)onBroadcastNear);
  for (const char* n : {"_ZN16PlayerDispatcher12enter_regionEv", "_ZN9PhaseCtrl10InitializeEP10PlayerImpl",
                        "_ZN17PlayerEventRegion10OnEnterMapEP10ActiveImpl", "_ZN14ServantManager16OnPlayerEnterMapEP10PlayerImpl",
                        "_ZN13TaskInterface21GS_OnPlayerEnterWorldEv", "_ZN13TaskInterface16GS_AfterLoadDataEv",
                        "_ZN10PlayerImpl12PlayerLogoutEi"}) silence((uintptr_t)sym<void*>(n), n);
  g_noRegions = calloc(1, 256);
  sym<void (*)(void*)>("_ZN11UERegionSetC1Ev")(g_noRegions);
  hook("_ZN11UERegionMan14GetUERegionSetEv", (void*)regionSet);
  std::set<std::string> fns;
  if (symbolsOf(g_dir + "/libtask.so", false, &fns))
    for (auto& n : fns)
      if (n.compare(0, 2, "_Z") == 0 && n.find("OnTask") < 5 && n.find("P13TaskInterface") != std::string::npos) hookTask(n);
  hook("_ZN6UEBASE5Timer13GetSystemTimeEv", (void*)sysTime);
  hook("_ZN6UEBASE5Timer13GetSystemTimeER7timeval", (void*)sysTimeval);
  hook("_ZN6UEBASE5Timer7GetTickEv", (void*)sysTick);
  hook("_ZN6UEBASE5Timer8AddTimerEiiiPFviPviES1_", (void*)noTimer);

  if (chdir(g_dir.c_str()) != 0) { fprintf(stderr, "growthhost: no folder %s\n", g_dir.c_str()); return false; }
  sym<void* (*)(const char*)>("_ZN8UECOMMON4Conf11GetInstanceEPKc")("gs.conf");
  sym<void* (*)(int, int)>("_Z21CommonDataSpaceCreateii")(0, 3);  // values net shares with gs: all empty
  sym<void (*)()>("_Z12InitAllAddonv")();
  auto step = [](const char* what, bool ok) {
    if (!ok) fprintf(stderr, "growthhost: %s failed\n", what);
    else if (g_verbose) fprintf(stderr, "growthhost: %s ok\n", what);
    return ok;
  };
  void* dm = dataMan();
  const char* base = getenv("GAMEDATA_BASE");
  std::string db = base ? base : "config/data_base.bytes";
  if (!step("tab_manager", sym<bool (*)()>("_ZN11tab_manager4LoadEv")())) return false;
  if (!step(db.c_str(), sym<int (*)(void*, const char*)>("_ZN11itemdataman9load_dataEPKc")(dm, db.c_str()) == 0)) return false;
  step("activity tables", sym<bool (*)(int, int)>("_ZN13UpdateManager14ActivityUpdateE13TMPL_MGR_ENUMi")(0, 0));
  if (!step("PlayerTemplate", sym<bool (*)(const char*, void*)>("_ZN14PlayerTemplate4LoadEPKcP11itemdataman")("gs.conf", dm))) return false;
  void* edm = sym<void* (*)(void*)>("_ZN11itemdataman17GetElementDataManEv")(dm);
  step("tasks", sym<bool (*)(const char*, void*)>("_Z14InitTaskSystemPKcP14elementdataman")("config/tasks.bytes", edm));
  if (!step("ItemManager", sym<bool (*)(void*)>("_ZN11ItemManager15InitFromDataManER11itemdataman")(dm))) return false;
  step("MergeManager", sym<bool (*)(void*, void*)>("_ZN12MergeManager11InitManagerER11itemdataman")(
                           sym<void* (*)()>("_ZN12MergeManager11GetInstanceEv")(), dm));
  step("object templates", sym<bool (*)()>("_ZN4Game15InitObjTemplateEv")());
  // the X::GetInstance()->Load(itemdataman&) calls of Game::Init, in its order
  for (const char* m : {"SubobjectTemplateManager", "ProfDropTableManager", "ServantTemplateManager", "LuckyDrawManager",
                        "VitalTemplateManager", "ResurrectTemplateManager", "PvpladderTemplateManager", "MountTemplateManager",
                        "WingTemplateManager", "LeagueActivityTemplateManager", "GemTemplateManager", "CompensateExpTemplateManager",
                        "CampTemplateManager", "ChatSkinTemplateManager", "AwakeLuckyTemplateManager", "TowerTemplateManager",
                        "SacrificeTemplateManager", "StoreTemplateManager", "LeagueTemplateManager", "FactorDropTemplateManager",
                        "StandardPropTemplateMgr", "RedPacketTemplateManager", "PlayerReturnTmplMgr", "MilitaryRankManager",
                        "ApocalypseMazeManager", "SoulLatticeCommonTmplMgr", "SoulLatticeTmplMgr", "SoulLatticeColorTmplMgr"}) {
    void* inst = sym<void* (*)()>((mangled(m, "GetInstance") + "Ev").c_str())();
    bool ok = sym<bool (*)(void*, void*)>((mangled(m, "Load") + "ER11itemdataman").c_str())(inst, dm);
    if (g_verbose) step(m, ok);
  }
  sym<bool (*)(void*, void*)>("_ZN14lbase_template4LoadER11itemdataman")(sym<void* (*)()>("_ZN14lbase_template8InstanceEv")(), dm);
  auto skInit = (bool (*)())dlsym(RTLD_DEFAULT, "_ZN7UESKILL14SkillInterface4InitEv");
  if (!step("skills", skInit && skInit())) return false;
  sym<bool (*)(void*, void*)>("_ZN25SwitchProfTemplateManager4LoadER11itemdataman")(
      sym<void* (*)()>("_ZN25SwitchProfTemplateManager11GetInstanceEv")(), dm);
  step("double exp", sym<bool (*)()>("_ZN15PlayerDoubleExp4LoadEv")());
  step("instance list", sym<bool (*)()>("_ZN4Game11InitTIDListEv")());
  sym<void (*)(void*)>("_ZN23InstanceTemplateManager4InitEv")(sym<void* (*)()>("_ZN23InstanceTemplateManager11GetInstanceEv")());
  return true;
}

// ---- one player, made from the role gogs sends

const size_t kWorldSize = 904, kWorldTemplateSize = 1072, kWorldImplSize = 600;
const size_t kPlayerSize = 1440, kImplSize = 19544, kCtrlSize = 144, kDispSize = 256;
const size_t kRoleResSize = 1736, kRoleInfoOff = 16;             // UENET::GetRoleRes {int retcode; GameRoleInfo value}
const size_t kBaseInfoSize = 368, kVecDataSize = 1088, kMakerSize = 2672;

void* newZero(size_t n) { void* p = aligned_alloc(64, (n + 63) / 64 * 64); memset(p, 0, n); return p; }

struct Wire {  // UENET::GetRoleRes used as the holder of a GameRoleInfo
  void* res;
  Wire() : res(newZero(kRoleResSize)) { sym<void (*)(void*, int)>("_ZN5UENET10GetRoleResC1Ei")(res, 0); }
  ~Wire() { sym<void (*)(void*)>("_ZN5UENET10GetRoleResD1Ev")(res); free(res); }
  void* info() { return (char*)res + kRoleInfoOff; }
  bool parse(const void* p, size_t n) {
    alignas(16) char oct[16], os[32];
    sym<void (*)(void*, const void*, size_t)>("_ZN5UENET6OctetsC1EPKvm")(oct, p, n);
    sym<void (*)(void*, const void*)>("_ZN5UENET12OctetsStreamC1ERKNS_6OctetsE")(os, oct);
    bool ok = true;
    try {
      sym<const void* (*)(void*, const void*)>("_ZN5UENET12GameRoleInfo11deserializeERKNS_12OctetsStreamE")(info(), os);
    } catch (...) { ok = false; }
    sym<void (*)(void*)>("_ZN5UENET12OctetsStreamD1Ev")(os);
    sym<void (*)(void*)>("_ZN5UENET6OctetsD1Ev")(oct);
    return ok;
  }
  std::vector<unsigned char> bytes() {
    alignas(16) char os[32];
    sym<void (*)(void*)>("_ZN5UENET12OctetsStreamC1Ev")(os);
    sym<void* (*)(const void*, void*)>("_ZNK5UENET12GameRoleInfo9serializeERNS_12OctetsStreamE")(info(), os);
    auto* b = sym<const unsigned char* (*)(void*)>("_ZN5UENET6Octets5beginEv")(os);
    size_t n = sym<size_t (*)(const void*)>("_ZNK5UENET6Octets4sizeEv")(os);
    std::vector<unsigned char> r(b, b + n);
    sym<void (*)(void*)>("_ZN5UENET12OctetsStreamD1Ev")(os);
    return r;
  }
};

struct userlogin_t {
  void* player; void* plane; int64_t rid; const void* auth; size_t authSize; int ip; int originTid; float pos[3];
};

struct Gamer {
  float pos[3] = {};
  void *world = nullptr, *wt = nullptr, *player = nullptr, *imp = nullptr, *ctrl = nullptr, *disp = nullptr;
  Wire in;
  alignas(16) char base[kBaseInfoSize] = {}, vec[kVecDataSize] = {};

  bool load(const void* p, size_t n, int worldTid) {
    if (!in.parse(p, n)) { fprintf(stderr, "growthhost: the role does not parse\n"); return false; }
    if (!sym<bool (*)(void*, void*, void*, int)>("_ZN3GDB9Role2InfoEPN5UENET12GameRoleInfoERNS_9base_infoERNS_7vecdataEi")(
            in.info(), base, vec, at<int>(in.info(), 8))) return false;
    wt = newZero(kWorldTemplateSize);
    sym<void (*)(void*)>("_ZN13WorldTemplateC1Ev")(wt);
    world = newZero(kWorldSize);
    sym<void (*)(void*)>("_ZN5WorldC1Ev")(world);
    at<int>(world, 0x70) = worldTid;
    at<int>(world, 0x74) = 2;  // normal world
    at<int>(world, 0x78) = 0;
    at<void*>(world, 0xe0) = wt;
    at<void*>(world, 0x118) = world;  // WorldRegion
    player = newZero(kPlayerSize);
    sym<void (*)(void*)>("_ZN6PlayerC1Ev")(player);
    void* obj = (char*)player + 8;
    at<int>(player, 0x38) = 1;  // XID type: player
    at<int64_t>(player, 0x40) = at<int64_t>(base, 0);
    memcpy((char*)player + 0x60, pos, sizeof pos);
    at<int>(player, 0x364) = 1;  // gate id
    at<int>(player, 0x368) = 1;  // client sid
    imp = newZero(kImplSize);
    sym<void (*)(void*)>("_ZN10PlayerImplC1Ev")(imp);
    ctrl = newZero(kCtrlSize);
    sym<void (*)(void*)>("_ZN16PlayerControllerC1Ev")(ctrl);
    disp = newZero(kDispSize);
    sym<void (*)(void*)>("_ZN16PlayerDispatcherC1Ev")(disp);
    vcall<void>(imp, 0x30, world, obj);
    vcall<void>(ctrl, 0x30, imp);
    vcall<void>(disp, 0x30, imp);
    at<void*>(imp, 0x20) = disp;
    at<void*>(imp, 0x18) = ctrl;
    at<void*>(player, 0x30) = imp;
    userlogin_t ul;
    memset(&ul, 0, sizeof ul);
    ul.player = player; ul.plane = world; ul.rid = at<int64_t>(base, 0); ul.auth = ""; 
    // Load gives or takes the title of a couple and tells nobody (runCall 23
    // does it with the packet): it sees "engaged", then the real state is back
    int8_t& married = at<int8_t>(base, 0x148);
    int8_t status = married;
    married = 1;
    g_tops.loading = true;
    sym<void (*)(void*, void*, void*, void*)>("_ZN10PlayerImpl4LoadEPKN3GDB9base_infoEPKNS0_7vecdataERK11userlogin_t")(imp, base, vec, &ul);
    g_tops.loading = false;
    married = at<int8_t>(player, 0x348) = status;
    at<int>(player, 0x36c) = 2;
    vcall<void>(imp, 0x8c0, &ul);  // PostLogin
    return true;
  }
  ~Gamer() {
    if (disp) { sym<void (*)(void*)>("_ZN16PlayerDispatcherD1Ev")(disp); free(disp); }
    if (ctrl) { sym<void (*)(void*)>("_ZN16PlayerControllerD1Ev")(ctrl); free(ctrl); }
    if (imp) {
      at<void*>(imp, 0x18) = at<void*>(imp, 0x20) = nullptr;
      sym<void (*)(void*)>("_ZN10PlayerImplD1Ev")(imp);
      free(imp);
    }
    if (player) { sym<void (*)(void*)>("_ZN6PlayerD1Ev")(player); free(player); }
    if (world) { at<void*>(world, 0xe0) = nullptr; sym<void (*)(void*)>("_ZN5WorldD1Ev")(world); free(world); }
    if (wt) { sym<void (*)(void*)>("_ZN13WorldTemplateD1Ev")(wt); free(wt); }
    sym<void (*)(void*)>("_ZN3GDB22ReleaseAllocatedMemoryERNS_7vecdataE")(vec);
  }
  void enter() {
    sym<void (*)(void*)>("_ZN10PlayerImpl16PlayerEnterWorldEv")(imp);
    at<int>(player, 0x36c) = 3;  // in the world
  }

  std::vector<unsigned char> save() {
    void* rd = newZero(kBaseInfoSize + kVecDataSize);
    void* mk = newZero(kMakerSize);
    sym<void (*)(void*, void*, void*)>("_ZN10PlayerImpl13db_data_makerC1EPS_RN3GDB9role_dataE")(mk, imp, rd);
    Wire out;  // a new one: Info2Role appends to the data there is
    sym<void (*)(void*, void*, void*)>("_ZN3GDB9Info2RoleEPN5UENET12GameRoleInfoERKNS_9base_infoERKNS_7vecdataE")(
        out.info(), rd, (char*)rd + kBaseInfoSize);
    auto r = out.bytes();
    sym<void (*)(void*)>("_ZN10PlayerImpl13db_data_makerD1Ev")(mk);
    free(mk);
    free(rd);
    return r;
  }
};

// ---- requests of gogs on stdin, answers on stdout (little endian)
//
// request:  u32 size, u32 seq, u8 op (1), body
//   i64 role, i32 world tid, f32 x, y, z, u32 flags, with kTops {i64 gen, u8
//   level of the server, u8 fresh, u16 n, n x i32 titles of the top lists now,
//   u16 n, n x i32 those saved, u16 n, n x {i32 table, i32 place}}, u32 n,
//   GameRoleInfo as in the database protocol, u16 steps, each {u8 kind, u32 n,
//   data}
//   kind 0: a client command as it came, with its u16 id; 1: a call, see runCall
// answer:   u32 size, u32 seq, u8 ok, i32 result of the last call,
//   u32 n, role before the steps, u32 n, role after,
//   u32 n, active_prop after (kPropSize bytes, or none without kWantProps),
//   u16 packets, each {u8 to, u32 n, data}, u16 log lines, each {i32 level, u32 n, text},
//   u16 quest events, each {u32 n, mangled name of the libtask function, u32 a, b, c},
//   u16 steps, each {i32 result},
//   u8 1 and {i32 activity, i32 mask, i64 money, i32 bind cash, u16 n, n x {i32
//   item, i32 count, i32 bag}} when the database has to give a top-up award

enum { kDead = 1, kCombat = 2, kAwards = 4, kEntryPackets = 8, kWantProps = 16, kLive = 32, kKeep = 64, kFirst = 128, kTops = 256, kMapOwners = 512, kName = 1024 };
const int kToPortrait = 12;       // Packet::to
const int kToServantSkills = 14;  // Packet::to: u16 count, count x {u16 id, u8 lvl} (gogs growth_role.go)
const int kChallengeAward = 241;  // S2C pvpladder_challenge_award
const size_t kLastUpdateOff = 0x25ac;  // PlayerImpl: when the role was saved last
const size_t kCombatOff = 264, kPropOff = 328, kPropSize = 4832;
const size_t kVitalOff = 0x28b8, kFightOff = 0x2c18, kPKOff = 0x25bc, kTaskOff = 0x3348, kAwardOff = 0x3130, kLadderOff = 0x2da8, kHomeVisitOff = 0x3380, kChatSkinOff = 0x2ba8;  // PlayerImpl: PlayerVital, PlayerFightValue, PlayerPK, TaskInterface, PlayerActivityAward, PlayerPVPLadder, PlayerHomeVisit, PlayerChatSkin

struct In {
  const unsigned char *p, *e;
  bool bad = false;
  const unsigned char* raw(size_t n) {
    if ((size_t)(e - p) < n) { bad = true; return nullptr; }
    const unsigned char* r = p;
    p += n;
    return r;
  }
  template <class T> T get() {
    T v{};
    if (auto* r = raw(sizeof v)) memcpy(&v, r, sizeof v);
    return v;
  }
};
struct OutBuf {
  std::vector<unsigned char> b;
  template <class T> OutBuf& put(T v) {
    b.insert(b.end(), (unsigned char*)&v, (unsigned char*)&v + sizeof v);
    return *this;
  }
  OutBuf& blob(const void* p, size_t n) {
    put<uint32_t>(n);
    b.insert(b.end(), (const unsigned char*)p, (const unsigned char*)p + n);
    return *this;
  }
};

// Players whose last command left something only in memory (the result of a wing
// quench waits for its confirmation), kept with kKeep: a request with kLive
// goes on with them.
std::map<int64_t, std::unique_ptr<Gamer>> g_live;

// PlayerImpl::OnHeartbeat, the parts of the progression systems.
void beat(void* imp) {
  int now = (int)time(nullptr);
  auto part = [&](const char* fn, size_t off) { sym<void (*)(void*, void*, int)>(fn)((char*)imp + off, imp, now); };
  sym<void (*)(void*, long)>("_ZN10PlayerImpl11DailyUpdateEl")(imp, now);
  part("_ZN11PlayerVital11OnHeartbeatEP10PlayerImpli", kVitalOff);
  part("_ZN11PlayerMount11OnHeartbeatEP10PlayerImpl", 0x2e08);
  part("_ZN10PlayerWing11OnHeartbeatEP10PlayerImpl", 0x2e50);
  part("_ZN15PlayerSacrifice11OnHeartbeatEP10PlayerImpl", 0x44c0);
  part("_ZN14PlayerExchange11OnHeartbeatEP10PlayerImpl", 0x2ea0);
  part("_ZN15PlayerEquipSkin11OnHeartbeatEP10PlayerImpl", 0x2898);
  part("_ZN20PlayerBloodPerfusion11OnHeartbeatEP10PlayerImpli", 0x3388);
  if (!g_tops.fresh) at<int64_t>(imp, kChatSkinOff + 0x30) = g_tops.gen;  // PlayerChatSkin::OnTopList is done
  part("_ZN14PlayerChatSkin11OnHeartbeatEP10PlayerImpli", kChatSkinOff);
  sym<void (*)(void*)>("_ZN11PlayerTitle11OnHeartbeatEv")(sym<void* (*)(void*)>("_ZN10PlayerImpl9TitleCtrlEv")(imp));
  part("_ZN17PlayerReturnHonor11OnHeartbeatEP10PlayerImpl", 0x3410);
}

// Calls that are no client commands: {u8 which, arguments}.
//   1 {i32 seconds since the last one}: the heartbeat (new day, vitality over
//     time, PK value, what expires)
//   2 {i32 n, i32 reason}: take vitality (InstancePlayerImpl::PlayerEnterWorld)
//   4 {i32 PK value of the victim}: killed a player (PlayerPK::OnKillPlayer)
//   5 {u8 n, name, i64 a, b, c}: a function of TaskInterface
//   6 {i32 cash}: spent cash or bind cash in gogs (PlayerActivityAward::OnCostCash)
//   7 {i32 activity, i32 index, i32 time}: bought an activity on the site
//     (player_pay_activity_notify)
//   8 {i32 mode, i32 floor, i32 secs}: a floor of the endless illusion passed
//   9 {}: a try of its hard mode used
//   10 {i32 pack}: 1 when the general growth pack is active for good
//   11 {i32 all}: the packets another player looking at this one gets (messages
//     0x20, 0x86, 0x8f, 0xca of PlayerImpl::MessageHandler); all 0: only the
//     fight values
//   12 {i32 param, i64 guild, u8 rank, u8 guild level}: LeagueSync of ctrl
//     (PlayerImpl::UpdateLeagueInfo)
//   13 {i32 result}: the answer of ctrl to gain_league_skill_item
//   15 {}: the skills of the player by button (portrait); {u8 1}: only those
//      of the row he chose (robot.go)
//   16 {i32 rank, u8 won, i32 seconds left, i32 best rank}: the reward of the
//      ranked arena (PlayerPVPLadder::AcceptChallengeAward)
//   17 {}: a try of it used, 18 {}: may the player go there (0 or the error),
//   19 {}: pvpladder_challenge_data
//   20 {i32 chaos war, i32 instance, i32 item, i32 n, i32 item 2, i32 n 2}: the
//      award of the chaos war (ChaosWarPlayerImpl::DoChaosWarAward); the result
//      is how many of the first item the limit of the day let through
//   21 {i32 chaos war}: how many are left for today
//   22 {i32 instance, i32 section, u8 n, n x {i32 kind, i32 item, i32 n}}: a
//      section of the blood arena passed (BloodPlayerImpl::DoBloodAward): what
//      it gives the first time of the day, kind 0 items, 1 money; 1 when given
//   23 {i32 status}: married or not (the title of a couple)
//   24 {i32 vitality, i32 n}: a rest on a piece of furniture at home, once a day,
//      with n of the item 2523 in the bags (PlayerImpl::InteractionAddVital)
//   25 {i32 n, n x {i32 item, i32 n}}: what the visitors left for the owner of a
//      home (HomeWorldManager::OwnerGetAllGift)
//   26 {}: a gift gathered in a home (PlayerHomeVisit, counted for the day)
void lookAt(Gamer& g, bool all) {
  struct Buf {
    alignas(16) char w[256] = {};
    Buf() { sym<void (*)(void*, size_t)>("_ZN11raw_wrapperC1Em")(w, 0x400); }
    ~Buf() { sym<void (*)(void*)>("_ZN11raw_wrapperD1Ev")(w); }
    const void* data() { return sym<const void* (*)(void*)>("_ZN11raw_wrapper4dataEv")(w); }
    size_t size() { return sym<size_t (*)(void*)>("_ZN11raw_wrapper4sizeEv")(w); }
  };
  void* disp = vcall<void*>(g.imp, 0x7b8);  // Runner
  int64_t role = at<int64_t>(g.player, 0x40);
  auto send = [&](size_t slot, Buf& b) { vcall<void>(disp, slot, 1, 1, role, b.data(), b.size()); };
  if (all) {
    static const int kSlots[10] = {0, 1, 2, 3, 4, 5, 6, 7, 8, 9};
    Buf equip, prop, base;
    sym<void (*)(void*, void*, const int*, size_t)>("_ZN9Inventory17DetailSavePartialER12base_wrapperPKim")(
        sym<void* (*)(void*)>("_ZN10PlayerImpl17GetEquipInventoryEv")(g.imp), equip.w, kSlots, 10);
    send(0x4e0, equip);
    vcall<void>(disp, 0x198, prop.w);  // GetPlayerProperty
    send(0x9a8, prop);
    send(0x9b0, base);
  }
  Buf fight;
  sym<void (*)(void*, void*)>("_ZN16PlayerFightValue16GetAllFightValueER11raw_wrapper")((char*)g.imp + kFightOff, fight.w);
  send(0x9b8, fight);
}

// script_GetPortraitSkillInfo and ServantManager's luck skill, for the copy of
// a player in the ranked arena: 5 x {u8 level, u8 n, n x u16 skill}, u16 luck
// skill, u8 level.
void emitServantSkills(Gamer& g) {
  void* sm = sym<void* (*)(void*)>("_ZN10PlayerImpl10ServantManEv")(g.imp);
  if (!sm) return;
  std::map<uint16_t, uint8_t> sk;
  auto put = [&](int id, int lvl) {
    if (id <= 0 || id > 0xffff || lvl <= 0 || lvl > 0xff) return;
    uint8_t& cur = sk[(uint16_t)id];
    if ((uint8_t)lvl > cur) cur = (uint8_t)lvl;
  };
  put(sym<int (*)(void*)>("_ZN14ServantManager17GetCurLuckSkillIDEv")(sm),
      sym<int (*)(void*)>("_ZN14ServantManager20GetCurLuckSkillLevelEv")(sm));
  const auto& m1 = *(const std::map<uint16_t, uint8_t>*)((const char*)sm + 0x60);
  for (const auto& kv : m1) put(kv.first, kv.second);
  // m2 (sm + 0x90, ActivePassiveLuckySkill) is omitted: passive servant stats
  // are already applied in growthhost (growExtra) and must not be double-counted.
  // ServantManager::OnEnterWorld: a summoned servant in full equipment gives
  // its assist skill (SERVANT_CONFIG assist_skill_id), a passive of triggers
  // that works with the parameters of the servant (Servant::Param 1..6). gs has
  // not worked them out for the others (CalcParams), they hold garbage there.
  std::map<int, std::array<int, 6>> params;
  int slots = sym<int (*)(void*)>("_ZNK14ServantManager20GetSummonLocationNumEv")(sm);
  for (int i = 0; i < slots; i++) {
    if (sym<bool (*)(void*, unsigned char)>("_ZNK14ServantManager11IsSlotEmptyEh")(sm, i)) continue;
    void* servant = sym<void* (*)(void*, unsigned char)>("_ZN14ServantManager16GetSummonServantEh")(sm, i);
    if (!servant || !sym<bool (*)(void*)>("_ZNK7Servant18IsServantEquipFullEv")(servant)) continue;
    put(at<int>(sym<void* (*)(void*)>("_ZNK7Servant11GetTemplateEv")(servant), 0x78), 1);
    auto& v = params[at<int>(servant, 4)];
    for (int k = 0; k < 6; k++) v[k] = sym<int (*)(void*, int)>("_ZNK7Servant5ParamEi")(servant, k + 1);
  }
  OutBuf o;
  o.put<uint16_t>((uint16_t)sk.size());
  for (const auto& kv : sk) o.put<uint16_t>(kv.first).put<uint8_t>(kv.second);
  o.put<uint16_t>((uint16_t)params.size());  // u16 n, n x {i32 servant, 6 x i32}
  for (const auto& kv : params) {
    o.put<int32_t>(kv.first);
    for (int v : kv.second) o.put<int32_t>(v);
  }
  g_out.push_back({o.b, kToServantSkills});
}

void portrait(Gamer& g, bool own) {
  int branch = at<uint8_t>(g.imp, kPropOff + 2), prof = at<uint8_t>(g.imp, kPropOff + 1);
  if (branch < 1 || branch > 2) branch = 1;
  if (prof < 1 || prof > 6) prof = 1;
  const int* set = sym<const int* (*)(unsigned char, unsigned char)>("_ZN14PlayerTemplate15GetProfSkillSetEhh")(prof, branch);
  auto level = [&](int skill) { return sym<int (*)(void*, unsigned short)>("_ZN10ActiveImpl13GetSkillLevelEt")(g.imp, skill); };
  const unsigned char* pick = (const unsigned char*)g.imp + 0x2800 + 0x2c;  // PlayerBranchSketch
  OutBuf o;
  auto button = [&](int lv, const std::vector<int>& l) {
    o.put<uint8_t>(lv).put<uint8_t>(l.size());
    for (int s : l) o.put<uint16_t>(s);
  };
  for (int k = 0; k < 4; k++) {
    int b = pick[k] <= 5 ? pick[k] : 0;
    std::vector<int> l;
    for (int row : {b, 0}) {
      for (int i = 0; i < 5 && set[k * 30 + row * 5 + i + 3] > 0; i++) l.push_back(set[k * 30 + row * 5 + i + 3]);
      if (!b || own) break;
    }
    button(level(set[k * 30 + b * 5 + 3]), l);
  }
  button(level(set[0]), {set[0], set[1], set[2]});
  void* sm = sym<void* (*)(void*)>("_ZN10PlayerImpl10ServantManEv")(g.imp);
  o.put<uint16_t>(sym<int (*)(void*)>("_ZN14ServantManager17GetCurLuckSkillIDEv")(sm));
  o.put<uint8_t>(sym<int (*)(void*)>("_ZN14ServantManager20GetCurLuckSkillLevelEv")(sm));
  g_out.push_back({o.b, kToPortrait});
}

int32_t runCall(Gamer& g, In in) {
  void* vital = (char*)g.imp + kVitalOff;
  uint8_t which = in.get<uint8_t>();
  void* pk = (char*)g.imp + kPKOff;
  if (which == 15) {
    portrait(g, in.e > in.p && in.get<uint8_t>() == 1);
    return 0;
  }
  if (which >= 16 && which <= 19) {
    void* ladder = (char*)g.imp + kLadderOff;
    if (which == 18) return sym<int (*)(void*, void*)>("_ZN15PlayerPVPLadder12CanChallengeEP10PlayerImpl")(ladder, g.imp);
    if (which == 17 || which == 19) {
      sym<void (*)(void*, void*)>(which == 17 ? "_ZN15PlayerPVPLadder15DoChallengeCostEP10PlayerImpl"
                                              : "_ZN15PlayerPVPLadder23SendClientChallengeDataEP10PlayerImpl")(ladder, g.imp);
      return 0;
    }
    int rank = in.get<int32_t>();
    bool win = in.get<uint8_t>() != 0;
    int left = in.get<int32_t>(), best = in.get<int32_t>();
    if (in.bad) return -1;
    sym<void (*)(void*, void*, int, bool, int, int)>("_ZN15PlayerPVPLadder20AcceptChallengeAwardEP10PlayerImplibii")(ladder, g.imp, rank, win, left, best);
    if (!win)  // gs sends what is on its stack as the crystals of a lost fight
      for (Packet& p : g_out)
        if (p.data.size() == 19 && at<uint16_t>(p.data.data(), 0) == kChallengeAward) memset(&p.data[11], 0, 4);
    return 0;
  }
  if (which == 20 || which == 21) {
    void* sacrifice = sym<void* (*)(void*)>("_ZN10PlayerImpl9SacrificeEv")(g.imp);
    int war = in.get<int32_t>();
    if (which == 21) return in.bad ? -1 : sym<int (*)(void*, int)>("_ZN15PlayerSacrifice24GetRemainChaosWarItemNumEi")(sacrifice, war);
    int inst = in.get<int32_t>(), item = in.get<int32_t>(), n = in.get<int32_t>(), item2 = in.get<int32_t>(), n2 = in.get<int32_t>();
    if (in.bad) return -1;
    struct { int type; long param, x; } why{0x17, inst, 0};  // change_reason
    auto give = [&](int tid, int num) {
      sym<int (*)(void*, int, int, bool, int, int, const void*, int, int*, int*)>("_ZN10PlayerImpl11DeliverItemEiibiiRK13change_reasoniPiS3_")(
          g.imp, tid, num, true, 0, 0x1b, &why, 0, nullptr, nullptr);
    };
    int got = 0;
    if (item > 0 && n > 0) {
      got = sym<int (*)(void*, void*, int, int)>("_ZN15PlayerSacrifice15IncChaosWarItemEP10PlayerImplii")(sacrifice, g.imp, war, n);
      if (got > 0) give(item, got);
    }
    if (item2 > 0 && n2 > 0) give(item2, n2);
    return got;
  }
  if (which == 23) {  // marry_info_notify: the title of a married couple, with the packet for the client
    int status = in.get<int32_t>();
    if (in.bad) return -1;
    at<int8_t>(sym<void* (*)(void*)>("_ZNK10PlayerImpl9GetParentEv")(g.imp), 0x348) = (int8_t)status;
    sym<void (*)(void*)>("_ZN10PlayerImpl17UpdateCoupleTitleEv")(g.imp);
    return 0;
  }
  if (which == 24) {
    int add = in.get<int32_t>(), needs = in.get<int32_t>();
    if (in.bad) return -1;
    sym<void (*)(void*, int, int)>("_ZN10PlayerImpl19InteractionAddVitalEii")(g.imp, add, needs);
    return 0;
  }
  if (which == 25) {
    int n = in.get<int32_t>();
    struct { int type; long param, x; } why{0x1e, 0, 0};  // change_reason
    for (; n > 0 && !in.bad; n--) {
      int tid = in.get<int32_t>(), num = in.get<int32_t>();
      if (in.bad || tid <= 0 || num <= 0) continue;
      sym<int (*)(void*, int, int, bool, int, int, const void*, int, int*, int*)>("_ZN10PlayerImpl11DeliverItemEiibiiRK13change_reasoniPiS3_")(
          g.imp, tid, num, true, 0, 0x22, &why, 0, nullptr, nullptr);
    }
    return in.bad ? -1 : 0;
  }
  if (which == 26) {
    sym<void (*)(void*)>("_ZN15PlayerHomeVisit24IncGatherIndoorMineCountEv")((char*)g.imp + kHomeVisitOff);
    return 0;
  }
  if (which == 22) {
    int inst = in.get<int32_t>(), section = in.get<int32_t>(), n = in.get<uint8_t>();
    struct Award { int kind, item, num; };
    std::vector<Award> l;
    for (; n > 0 && !in.bad; n--) {
      Award w;
      w.kind = in.get<int32_t>(), w.item = in.get<int32_t>(), w.num = in.get<int32_t>();
      l.push_back(w);
    }
    if (in.bad || section < 1 || section > 62) return -1;
    void* blood = sym<void* (*)(void*)>("_ZN10PlayerImpl9BloodInfoEv")(g.imp);
    long bit = 1L << (section - 1);
    if (sym<long (*)(void*)>("_ZN11PlayerBlood12GetPassTodayEv")(blood) & bit) return 0;
    struct Reason { int type; long param, x; };  // change_reason
    for (const Award& w : l) {
      if (w.num <= 0) continue;
      if (w.kind == 0 && w.item > 0) {
        Reason why{0x1c, inst, section};
        sym<int (*)(void*, int, int, bool, int, int, const void*, int, int*, int*)>("_ZN10PlayerImpl11DeliverItemEiibiiRK13change_reasoniPiS3_")(
            g.imp, w.item, w.num, true, 0, 0x20, &why, 0, nullptr, nullptr);
      } else if (w.kind == 1) {
        Reason why{0x2b, inst, section};
        sym<void (*)(void*, long, const void*)>("_ZN10PlayerImpl11__GainMoneyElRK13change_reason")(g.imp, w.num, &why);
        long money = sym<long (*)(void*)>("_ZN10PlayerImpl10__GetMoneyEv")(g.imp);
        sym<bool (*)(void*, long, long, int)>("_ZN16PlayerDispatcher13deliver_moneyElli")(vcall<void*>(g.imp, 0x7b8), w.num, money, 0x2b);
      }
    }
    sym<void (*)(void*, long)>("_ZN11PlayerBlood7SetPassEl")(blood, bit);
    sym<void (*)(void*, void*)>("_ZN11PlayerBlood14SendClientDataEP10PlayerImpl")(blood, g.imp);
    return 1;
  }
  if (which == 1) {
    int secs = in.get<int32_t>();
    beat(g.imp);
    // PlayerPK::Heartbeat takes 6 points each second
    if (!in.bad && secs > 0 && at<int>(pk, 0) > 0)
      sym<void (*)(void*, void*, int)>("_ZN8PlayerPK11ChangePointEP10PlayerImpli")(pk, g.imp, -std::min((long)at<int>(pk, 0), secs * 6L));
    return 0;
  }
  if (which == 5) {
    uint8_t len = in.get<uint8_t>();
    const unsigned char* s = in.raw(len);
    int64_t a = in.get<int64_t>(), b = in.get<int64_t>(), c = in.get<int64_t>();
    if (in.bad) return -1;
    std::string name((const char*)s, len);
    if (name.compare(0, 18, "_ZN13TaskInterface") != 0 && name.compare(0, 19, "_ZNK13TaskInterface") != 0) return -1;
    void* fn = gsimage_sym(name.c_str());
    if (!fn) return -1;
    int r = ((int (*)(void*, int64_t, int64_t, int64_t))fn)((char*)g.imp + kTaskOff, a, b, c);
    size_t p = name.rfind("13TaskInterface") + 15;
    size_t skip = strtoul(name.c_str() + p, nullptr, 10);
    std::string fnName = name.substr(p + std::to_string(skip).size(), skip);
    return fnName.compare(0, 3, "Has") == 0 || fnName.compare(0, 2, "Is") == 0 || fnName.compare(0, 5, "Check") == 0 ? (r & 0xff) != 0 : r;
  }
  if (which == 9) {
    sym<void (*)(void*, void*)>("_ZN11PlayerTower17DecChallengeTimesEP10PlayerImpl")(sym<void* (*)(void*)>("_ZN10PlayerImpl5TowerEv")(g.imp), g.imp);
    return 0;
  }
  int n = in.get<int32_t>();
  if (which == 14) {  // a message of ctrl: {i32 type, the message}, as the net thread of gs takes it
    size_t len = in.e - in.p;
    void* p = in.bad ? nullptr : sym<void* (*)(unsigned)>("_ZN5UENET8Protocol6CreateEj")(n);
    if (!p) return -1;
    alignas(16) char oct[32] = {}, os[128] = {};
    sym<void (*)(void*, const void*, size_t)>("_ZN5UENET6OctetsC1EPKvm")(oct, in.p, len);
    sym<void (*)(void*, void*)>("_ZN5UENET12OctetsStreamC1ERKNS_6OctetsE")(os, oct);
    vcall<void*>(p, 0x08, (void*)os);
    g_player = g.player;
    auto& active = at<char>(g.player, 8 + 0x46);  // Object::IsActived
    char was = active;
    active = 1;
    vcall<void>(p, 0x38, (void*)nullptr, 0);
    active = was;
    g_player = nullptr;
    vcall<void>(p, 0x30);
    sym<void (*)(void*)>("_ZN5UENET12OctetsStreamD1Ev")(os);
    sym<void (*)(void*)>("_ZN5UENET6OctetsD1Ev")(oct);
    return 0;
  }
  if (which == 8) {
    int layer = in.get<int32_t>(), secs = in.get<int32_t>();
    if (in.bad) return -1;
    sym<void (*)(void*, void*, int, int, int)>("_ZN11PlayerTower7AddTimeEP10PlayerImpliii")(sym<void* (*)(void*)>("_ZN10PlayerImpl5TowerEv")(g.imp), g.imp, n, layer, secs);
    return 0;
  }
  if (which == 10 && !in.bad) {
    void* gg = sym<void* (*)(void*)>("_ZN10PlayerImpl13GeneralGrowthEv")(g.imp);
    return (sym<int (*)(void*, int)>("_ZN19PlayerGeneralGrowth16IsActivedForeverEi")(gg, n) & 0xff) != 0;
  }
  if (which == 11 && !in.bad) {
    lookAt(g, n != 0);
    return 0;
  }
  if (which == 12) {
    int64_t league = in.get<int64_t>();
    uint8_t rank = in.get<uint8_t>(), level = in.get<uint8_t>();
    if (in.bad) return -1;
    vcall<void>(g.imp, 0x828, league, (int)rank, (int)level, n, 1, 0);
    return 0;
  }
  if (which == 13 && !in.bad) {
    sym<void (*)(void*, int)>("_ZN10PlayerImpl31HandleC2GGainLeagueSkillItemResEi")(g.imp, n);
    return 0;
  }
  if (which == 4 && !in.bad) {
    sym<void (*)(void*, void*, int)>("_ZN8PlayerPK12OnKillPlayerEP10PlayerImpli")(pk, g.imp, n);
    return 0;
  }
  void* award = (char*)g.imp + kAwardOff;
  if (which == 6 && !in.bad) {
    sym<void (*)(void*, void*, int)>("_ZN19PlayerActivityAward10OnCostCashEP10PlayerImpli")(award, g.imp, n);
    return 0;
  }
  int reason = in.get<int32_t>();
  if (which == 7) {
    int when = in.get<int32_t>();
    if (in.bad) return -1;
    sym<void (*)(void*, void*, int, int, int, bool)>("_ZN19PlayerActivityAward18RefreshPayActivityEP10PlayerImpliiib")(award, g.imp, n, reason, when, false);
    return 0;
  }
  if (in.bad) return -1;
  auto send = sym<void (*)(void*, void*, int, int)>("_ZN11PlayerVital13SendVitalInfoEP10PlayerImplii");
  switch (which) {
    case 2:
      sym<void (*)(void*, void*, int)>("_ZN11PlayerVital3DecEP10PlayerImpli")(vital, g.imp, n);
      send(vital, g.imp, -n, reason);
      return 0;
  }
  return -1;
}

// PlayerFightValue::Heartbeat: tell the client when the value was worked out anew.
void notifyFight(Gamer& g) {
  char* f = (char*)g.imp + kFightOff;
  if (at<bool>(f, 0xf8)) sym<int (*)(void*, void*)>("_ZN16PlayerFightValue6NotifyEP10PlayerImpl")(f, g.imp);
}

void clearOut() { g_out.clear(); g_logs.clear(); g_tasks.clear(); g_charge.clear(); }

void readTops(In& in) {
  g_tops.gen = in.get<int64_t>();
  *sym<int*>("_ZN4Game13_server_stageE") = in.get<uint8_t>();
  g_tops.fresh = in.get<uint8_t>() != 0;
  for (auto* l : {&g_tops.now, &g_tops.saved}) {
    l->clear();
    for (int n = in.get<uint16_t>(); n > 0 && !in.bad; n--) l->push_back(in.get<int32_t>());
  }
  g_tops.ranks.clear();
  for (int n = in.get<uint16_t>(); n > 0 && !in.bad; n--) {
    int table = in.get<int32_t>();
    g_tops.ranks[table] = in.get<int32_t>();
  }
}

void run(uint32_t seq, In in, OutBuf& o) {
  int64_t rid = in.get<int64_t>();
  int world = in.get<int32_t>();
  float pos[3];
  for (float& f : pos) f = in.get<float>();
  uint32_t flags = in.get<uint32_t>();
  g_tops = Tops();
  if (flags & kTops) readTops(in);
  g_mapOwners.clear();
  if (flags & kMapOwners) {
    for (int n = in.get<uint16_t>(); n > 0 && !in.bad; n--) {
      int mapTid = in.get<int32_t>();
      g_mapOwners[mapTid] = in.get<int64_t>();
    }
  }
  size_t nameLen = flags & kName ? in.get<uint8_t>() : 0;
  const unsigned char* name = in.raw(nameLen);
  uint32_t n = in.get<uint32_t>();
  const unsigned char* role = in.raw(n);
  uint16_t steps = in.get<uint16_t>();
  o.put<uint32_t>(seq);
  clearOut();
  g_collect = false;
  awards((flags & kAwards) != 0);
  std::unique_ptr<Gamer> g;
  auto it = g_live.find(rid);
  if (it != g_live.end()) {
    if (flags & kLive) g = std::move(it->second);
    g_live.erase(it);
  }
  if (in.bad) { o.put<uint8_t>(0); return; }
  if (!g) {
    g.reset(new Gamer());
    memcpy(g->pos, pos, sizeof pos);
    g_collect = (flags & kEntryPackets) != 0;
    if (!g->load(role, n, world)) { o.put<uint8_t>(0); return; }
    // the time away counts once, when the player comes (CalcCompensateExp, PlayerReturn)
    if (!(flags & kFirst)) at<int>(g->imp, kLastUpdateOff) = (int)time(nullptr) + 60;
    g->enter();
  }
  // the messages for everybody name the player
  if (nameLen) sym<void (*)(void*, const void*, size_t)>("_ZN10PlayerImpl13SetPlayerNameEPKvm")(g->imp, name, nameLen);
  g_collect = false;
  auto before = g->save();
  g_collect = true;
  at<bool>(g->imp, kCombatOff) = (flags & kCombat) != 0;
  int32_t result = 0;
  std::vector<int32_t> results;
  for (int i = 0; i < steps; i++) {
    uint8_t kind = in.get<uint8_t>();
    uint32_t len = in.get<uint32_t>();
    const unsigned char* d = in.raw(len);
    if (in.bad) break;
    if (kind == 0 && len >= 2) {
      uint16_t id;
      memcpy(&id, d, 2);
      // switch_prof wants an open world; gogs has looked at that
      if (id == 197) at<int>(g->world, 0x74) = 1;
      result = sym<int (*)(void*, int, const void*, size_t)>("_ZN10PlayerImpl14CommandHandlerEiPKvm")(g->imp, id, d, len);
      if (id == 197) at<int>(g->world, 0x74) = 2;
    } else if (kind == 1) {
      result = runCall(*g, In{d, d + len});
    }
    results.push_back(result);
  }
  notifyFight(*g);
  emitServantSkills(*g);
  g_collect = false;
  auto after = g->save();
  o.put<uint8_t>(1).put<int32_t>(result);
  o.blob(before.data(), before.size()).blob(after.data(), after.size());
  o.blob((char*)g->imp + kPropOff, flags & kWantProps ? kPropSize : 0);
  o.put<uint16_t>(g_out.size());
  for (auto& p : g_out) o.put<uint8_t>(p.to).blob(p.data.data(), p.data.size());
  o.put<uint16_t>(g_logs.size());
  for (auto& l : g_logs) o.put<int32_t>(l.level).blob(l.text.data(), l.text.size());
  o.put<uint16_t>(g_tasks.size());
  for (auto& t : g_tasks) o.blob(t.name.data(), t.name.size()).put(t.a).put(t.b).put(t.c);
  o.put<uint16_t>(results.size());
  for (int32_t r : results) o.put(r);
  o.put<uint8_t>(g_charge.size() ? 1 : 0);
  if (g_charge.size()) {
    auto& c = g_charge[0];
    o.put<int32_t>(c.tid).put<int32_t>(c.mask).put<int64_t>(c.money).put<int32_t>(c.bindCash).put<uint16_t>(c.objs.size());
    for (auto& x : c.objs) o.put<int32_t>(x.tid).put<int32_t>(x.count).put<int32_t>(x.location);
  }
  clearOut();
  if (flags & kKeep) {
    if (g_live.size() >= 100) g_live.clear();
    g_live[rid] = std::move(g);
  }
}

bool readAll(int fd, void* p, size_t n) {
  for (size_t k = 0; k < n;) {
    ssize_t r = read(fd, (char*)p + k, n - k);
    if (r <= 0) return false;
    k += r;
  }
  return true;
}

int serve(int out) {
  std::vector<unsigned char> buf;
  for (;;) {
    uint32_t n;
    if (!readAll(0, &n, 4)) return 0;  // gogs is gone
    if (n < 5 || n > (64u << 20)) return 1;
    buf.resize(n);
    if (!readAll(0, buf.data(), n)) return 0;
    In in{buf.data(), buf.data() + n};
    uint32_t seq = in.get<uint32_t>();
    uint8_t op = in.get<uint8_t>();
    OutBuf o;
    if (op == 1) run(seq, in, o);
    else o.put<uint32_t>(seq).put<uint8_t>(0);
    uint32_t len = o.b.size();
    o.b.insert(o.b.begin(), (unsigned char*)&len, (unsigned char*)&len + 4);
    for (size_t k = 0; k < o.b.size();) {
      ssize_t w = write(out, o.b.data() + k, o.b.size() - k);
      if (w <= 0) return 0;
      k += w;
    }
  }
}
}  // namespace

int main(int argc, char** argv) {
  std::string gs, test;
  for (int i = 1; i < argc; i++) {
    std::string a = argv[i];
    if (a == "-v") g_verbose = true;
    else if (a == "-dir" && i + 1 < argc) g_dir = argv[++i];
    else if (a == "-gs" && i + 1 < argc) gs = argv[++i];
    else if (a == "-test" && i + 1 < argc) test = argv[++i];
  }
  setenv("TZ", ":/etc/localtime", 0);  // unset, glibc looks at the file again on every mktime
  static char alt[1 << 16];
  stack_t ss = {alt, 0, sizeof alt};
  sigaltstack(&ss, nullptr);
  struct sigaction sa;
  memset(&sa, 0, sizeof sa);
  sa.sa_sigaction = onCrash;
  sa.sa_flags = SA_SIGINFO | SA_ONSTACK | SA_RESETHAND;
  for (int sig : {SIGSEGV, SIGBUS, SIGFPE, SIGILL, SIGABRT}) sigaction(sig, &sa, nullptr);
  // gs prints to stdout: the answers go to a copy of it, the prints to /dev/null
  int out = dup(1), null = open("/dev/null", O_WRONLY);
  dup2(g_verbose ? 2 : null, 1);
  if (gs.empty()) gs = g_dir + "/gs";
  std::string err;
  if (!gsimage_load(gs.c_str(), &err, loadLibs)) { fprintf(stderr, "growthhost: %s\n", err.c_str()); return 1; }
  if (!initGs()) return 1;
  fprintf(stderr, "growthhost: ready\n");
  if (test.empty()) _exit(serve(out));
  if (!test.empty()) {
    FILE* f = fopen(test.c_str(), "rb");
    std::vector<unsigned char> b(1 << 20);
    b.resize(f ? fread(b.data(), 1, b.size(), f) : 0);
    Gamer* g = new Gamer();
    g_collect = true;
    if (!g->load(b.data(), b.size(), 6)) return 1;
    fprintf(stderr, "loaded, %zu packets\n", g_out.size());
    g->enter();
    fprintf(stderr, "entered, %zu packets\n", g_out.size());
    for (auto& p : g_out) fprintf(stderr, " %d(%zu)", *(unsigned short*)p.data.data(), p.data.size());
    auto o = g->save();
    fprintf(stderr, "\nsaved %zu of %zu\n", o.size(), b.size());
    f = fopen((test + ".out").c_str(), "wb");
    fwrite(o.data(), 1, o.size(), f);
    fclose(f);
    delete g;
    int loops = getenv("LOOPS") ? atoi(getenv("LOOPS")) : 0;
    struct timespec a, z;
    clock_gettime(CLOCK_MONOTONIC, &a);
    for (int i = 0; i < loops; i++) {
      g_out.clear();
      Gamer h;
      h.load(b.data(), b.size(), 6);
      h.enter();
      h.save();
    }
    clock_gettime(CLOCK_MONOTONIC, &z);
    if (loops) fprintf(stderr, "%.3f ms per player\n", ((z.tv_sec - a.tv_sec) * 1e3 + (z.tv_nsec - a.tv_nsec) / 1e6) / loops);
    FILE* st = fopen("/proc/self/status", "r");
    char line[256];
    while (st && fgets(line, sizeof line, st)) if (!strncmp(line, "VmRSS", 5) || !strncmp(line, "RssAnon", 7)) fputs(line, stderr);
  }
  fflush(nullptr);
  _exit(0);
}
