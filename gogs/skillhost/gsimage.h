#pragma once
#include <cstdint>
#include <string>

// Maps the gs executable at its fixed addresses and fills its GOT.
// libs: called once the gs symbols are known and before the imports are bound
// (growthhost loads libskill.so and libtask.so there).
bool gsimage_load(const char* path, std::string* err, bool (*libs)(std::string* err) = nullptr);
// Address of a gs symbol by its mangled name (nullptr when missing).
void* gsimage_sym(const char* mangled);
// All gs symbols (mangled name -> address).
#include <map>
const std::map<std::string, uintptr_t>& gsimage_all_syms();
