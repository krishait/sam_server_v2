// gsimage: maps the original gs executable (ET_EXEC, fixed addresses) into
// skillhost so that pure gs functions (property formulas, player template
// math) run from the original machine code. Only functions that touch the
// arguments they are given (no gs runtime state) may be called.
#include "gsimage.h"

#include "gspatch.h"
#include <elf.h>
#include <dlfcn.h>
#include <fcntl.h>
#include <sys/mman.h>
#include <unistd.h>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <map>
#include <string>
#include <vector>

namespace {
std::map<std::string, uintptr_t> g_syms;
bool g_loaded = false;

extern "C" void gsimage_trap() {
  fprintf(stderr, "gsimage: call to an unresolved gs import\n");
  abort();
}
extern "C" void gsimage_trap_named(const char* name) {
  fprintf(stderr, "gsimage: call to the unresolved gs import %s\n", name);
  abort();
}
// A stub per unresolved import, so the abort names it.
void* namedTrap(const char* name) {
  static unsigned char* page = nullptr;
  static size_t used = 4096;
  if (used + 32 > 4096) {
    page = (unsigned char*)mmap(nullptr, 4096, PROT_READ | PROT_WRITE | PROT_EXEC, MAP_PRIVATE | MAP_ANONYMOUS, -1, 0);
    used = 0;
  }
  unsigned char* c = page + used;
  used += 32;
  char* n = strdup(name);
  c[0] = 0x48; c[1] = 0xbf; memcpy(c + 2, &n, 8);                        // movabs $name, %rdi
  void* t = (void*)gsimage_trap_named;
  c[10] = 0x48; c[11] = 0xb8; memcpy(c + 12, &t, 8);                     // movabs $trap, %rax
  c[20] = 0xff; c[21] = 0xe0;                                            // jmp *%rax
  return c;
}

bool readAt(int fd, off_t off, void* buf, size_t n) {
  return pread(fd, buf, n, off) == (ssize_t)n;
}
}  // namespace

bool gsimage_load(const char* path, std::string* err, bool (*libs)(std::string* err)) {
  if (g_loaded) return true;
  int fd = open(path, O_RDONLY);
  if (fd < 0) { *err = std::string("open ") + path; return false; }
  Elf64_Ehdr eh;
  if (!readAt(fd, 0, &eh, sizeof eh) || memcmp(eh.e_ident, ELFMAG, SELFMAG) != 0 || eh.e_type != ET_EXEC) {
    *err = "not an ET_EXEC ELF"; close(fd); return false;
  }
  std::vector<Elf64_Phdr> ph(eh.e_phnum);
  readAt(fd, eh.e_phoff, ph.data(), sizeof(Elf64_Phdr) * ph.size());
  long pg = sysconf(_SC_PAGESIZE);
  for (auto& p : ph) {
    if (p.p_type != PT_LOAD) continue;
    uintptr_t start = p.p_vaddr & ~(uintptr_t)(pg - 1);
    uintptr_t end = (p.p_vaddr + p.p_memsz + pg - 1) & ~(uintptr_t)(pg - 1);
    void* m = mmap((void*)start, end - start, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_FIXED_NOREPLACE, -1, 0);
    if (m != (void*)start) { *err = "address range of gs is taken"; close(fd); return false; }
    if (!readAt(fd, p.p_offset, (void*)p.p_vaddr, p.p_filesz)) { *err = "read segment"; close(fd); return false; }
  }
  // sections: symbols and relocations
  std::vector<Elf64_Shdr> sh(eh.e_shnum);
  readAt(fd, eh.e_shoff, sh.data(), sizeof(Elf64_Shdr) * sh.size());
  auto load = [&](const Elf64_Shdr& s) {
    std::vector<char> b(s.sh_size);
    readAt(fd, s.sh_offset, b.data(), b.size());
    return b;
  };
  std::vector<char> dynsym, dynstr;
  for (auto& s : sh) {
    if (s.sh_type == SHT_SYMTAB || s.sh_type == SHT_DYNSYM) {
      std::vector<char> sym = load(s), str = load(sh[s.sh_link]);
      if (s.sh_type == SHT_DYNSYM) { dynsym = sym; dynstr = str; }
      for (size_t i = 0; i + sizeof(Elf64_Sym) <= sym.size(); i += sizeof(Elf64_Sym)) {
        auto* e = (Elf64_Sym*)&sym[i];
        if (e->st_value && e->st_name && e->st_shndx != SHN_UNDEF) g_syms[&str[e->st_name]] = e->st_value;
      }
    }
  }
  // With libs two passes: what libc and libstdc++ give is bound first, since the
  // constructors of the libraries already call gs functions.
  int unresolved = 0;
  for (int pass = libs ? 0 : 1; pass < 2; pass++) {
  if (pass == 0)
    for (auto& p : ph)
      if (p.p_type == PT_LOAD && (p.p_flags & PF_X))
        mprotect((void*)(p.p_vaddr & ~(uintptr_t)(pg - 1)), p.p_memsz + (p.p_vaddr & (pg - 1)), PROT_READ | PROT_WRITE | PROT_EXEC);
  if (pass == 1 && libs && !libs(err)) { close(fd); return false; }
  for (auto& s : sh) {
    if (s.sh_type != SHT_RELA) continue;
    std::vector<char> r = load(s);
    for (size_t i = 0; i + sizeof(Elf64_Rela) <= r.size(); i += sizeof(Elf64_Rela)) {
      auto* e = (Elf64_Rela*)&r[i];
      unsigned type = ELF64_R_TYPE(e->r_info), si = ELF64_R_SYM(e->r_info);
      if (type != R_X86_64_JUMP_SLOT && type != R_X86_64_GLOB_DAT && type != R_X86_64_COPY) continue;
      auto* ds = (Elf64_Sym*)&dynsym[si * sizeof(Elf64_Sym)];
      const char* name = &dynstr[ds->st_name];
      if (type == R_X86_64_COPY && pass == 1 && libs) continue;  // done in the first pass
      if (type == R_X86_64_COPY) {  // data the loader copies from a library into the executable
        void* src = dlsym(RTLD_DEFAULT, name);
        if (!src) { unresolved++; fprintf(stderr, "gsimage: no data %s\n", name); continue; }
        memcpy((void*)e->r_offset, src, ds->st_size);
        if (strcmp(name, "_ZNSs4_Rep20_S_empty_rep_storageE") == 0) {
          // Two empty string reps now exist (gs copy and the one libstdc++ uses).
          // A huge refcount on both keeps either side from freeing the other's.
          ((int*)e->r_offset)[4] = 1 << 29;
          ((int*)src)[4] = 1 << 29;
        }
        continue;
      }
      void* a = dlsym(RTLD_DEFAULT, name);
      if (!a && pass == 0) continue;
      if (!a) { unresolved++; a = type == R_X86_64_JUMP_SLOT ? namedTrap(name) : nullptr; }
      *(uintptr_t*)e->r_offset = (uintptr_t)a + e->r_addend;
    }
  }
  }
  gspatch_apply(path);
  for (auto& p : ph) {
    if (p.p_type != PT_LOAD || !(p.p_flags & PF_X)) continue;
    uintptr_t start = p.p_vaddr & ~(uintptr_t)(pg - 1);
    uintptr_t end = (p.p_vaddr + p.p_memsz + pg - 1) & ~(uintptr_t)(pg - 1);
    mprotect((void*)start, end - start, PROT_READ | PROT_EXEC);
  }
  close(fd);
  g_loaded = true;
  fprintf(stderr, "gsimage: %s mapped, %zu symbols, %d imports unresolved\n", path, g_syms.size(), unresolved);
  return true;
}

void* gsimage_sym(const char* mangled) {
  auto it = g_syms.find(mangled);
  return it == g_syms.end() ? nullptr : (void*)it->second;
}

const std::map<std::string, uintptr_t>& gsimage_all_syms() { return g_syms; }
