// base_wrapper: the gs archive interface libskill calls through its vtable
// (SkillInterface::Load / Save / SaveForClient). The virtual methods must stay
// in this exact order: it is the slot order of gs "vtable for raw_wrapper".
#pragma once
#include <cstdint>
#include <cstring>
#include <vector>
#include "abi.h"

// hidden: libtask has its own base_wrapper and raw_wrapper (weak); exported, ours
// would replace its destructors and vtable (double free in ATaskTempl::NotifyClient)
class __attribute__((visibility("hidden"))) base_wrapper {
 public:
  virtual ~base_wrapper() {}
  virtual base_wrapper& operator<<(int v) { return put(&v, 4); }
  virtual base_wrapper& operator<<(unsigned int v) { return put(&v, 4); }
  virtual base_wrapper& operator<<(short v) { return put(&v, 2); }
  virtual base_wrapper& operator<<(unsigned short v) { return put(&v, 2); }
  virtual base_wrapper& operator<<(char v) { return put(&v, 1); }
  virtual base_wrapper& operator<<(unsigned char v) { return put(&v, 1); }
  virtual base_wrapper& operator<<(float v) { return put(&v, 4); }
  virtual base_wrapper& operator<<(const Vector3& v) { return put(&v, 12); }
  virtual base_wrapper& operator<<(const char* s) { return put(s, strlen(s) + 1); }
  virtual base_wrapper& push_back(const void* p, size_t n) { return put(p, n); }
  virtual base_wrapper& operator<<(long v) { return put(&v, 8); }
  virtual base_wrapper& operator<<(unsigned long v) { uint32_t u = (uint32_t)v; return put(&u, 4); }  // gs: push_byte<unsigned int>
  virtual base_wrapper& operator>>(int& v) { return get(&v, 4); }
  virtual base_wrapper& operator>>(unsigned int& v) { return get(&v, 4); }
  virtual base_wrapper& operator>>(short& v) { return get(&v, 2); }
  virtual base_wrapper& operator>>(unsigned short& v) { return get(&v, 2); }
  virtual base_wrapper& operator>>(char& v) { return get(&v, 1); }
  virtual base_wrapper& operator>>(unsigned char& v) { return get(&v, 1); }
  virtual base_wrapper& operator>>(float& v) { return get(&v, 4); }
  virtual base_wrapper& operator>>(Vector3& v) { return get(&v, 12); }
  virtual base_wrapper& get_string(char* s, size_t n) {
    // raw_wrapper::get_string: copies up to the NUL (or n-1 chars), skips the NUL
    size_t i = 0;
    while (off < buf.size() && buf[off] != 0) {
      if (i + 1 < n) s[i++] = (char)buf[off];
      off++;
    }
    if (n) s[i] = 0;
    if (off < buf.size()) off++;
    return *this;
  }
  virtual base_wrapper& pop_back(void* p, size_t n) { return get(p, n); }
  virtual base_wrapper& operator>>(unsigned long& v) {  // gs: pop_byte<unsigned int>
    uint32_t u = 0;
    get(&u, 4);
    v = u;
    return *this;
  }
  virtual base_wrapper& operator>>(long& v) { return get(&v, 8); }
  virtual void* data() { return buf.data(); }
  virtual void* cur_data() { return buf.data() + off; }
  virtual size_t size() { return buf.size(); }
  virtual void clear() { buf.clear(); off = 0; }
  virtual size_t offset() { return off; }
  virtual bool is_eof() { return off >= buf.size(); }
  virtual void shift(int n) { off += n; }

  std::vector<unsigned char> buf;
  size_t off = 0;


 private:
  base_wrapper& put(const void* p, size_t n) {
    buf.insert(buf.end(), (const unsigned char*)p, (const unsigned char*)p + n);
    return *this;
  }
  base_wrapper& get(void* p, size_t n) {
    if (off + n > buf.size()) throw "raw_wrapper::Failed";  // as gs raw_wrapper::Failed
    memcpy(p, buf.data() + off, n);
    off += n;
    return *this;
  }
};
