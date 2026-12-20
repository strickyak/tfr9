#ifndef V5_LIB_CORE_BOOT_REQ_H_
#define V5_LIB_CORE_BOOT_REQ_H_

// Watchdog-surviving named .pak boot request (doc/pak-design.md §4.1).
// Lives in __uninitialized_ram alongside numeric boot_mode so both
// named .pak boots (tether -pak / boot-pak RPC) and numeric boot_mode
// (/rc/modeN.tcl / keyboard-held CoCo boot) coexist cleanly.

#include <stddef.h>
#include <stdint.h>
#include <string.h>

#include "pico/stdlib.h"

static constexpr uint32_t BOOT_REQ_MAGIC = 0x50414B35u;  // 'PAK5'
static constexpr uint8_t  BOOT_REQ_FLAG_STAY_IN_REPL   = 0x01u;
static constexpr uint8_t  BOOT_REQ_FLAG_BOOTED_VIA_RPC = 0x02u;
static constexpr uint8_t  BOOT_REQ_FLAG_PASSIVE        = 0x04u;  // Skip active gspoon bus driving on Centipede 32z (CoCo 1/2/3 passive trace)

struct BootRequest {
  uint32_t magic;
  uint32_t crc32;
  uint8_t  flags;
  uint8_t  reserved;
  uint16_t argv_len;      // bytes used in argv_buf (NUL-separated entries)
  char     pak_path[128]; // e.g. "/pak/jamesbrown.pak" or "/lfs/paks/foo.pak"
  char     argv_buf[256]; // arg0\0arg1\0...
};

inline BootRequest __uninitialized_ram(g_boot_req);

inline uint32_t boot_req_crc32(const BootRequest* r) {
  const uint8_t* p = reinterpret_cast<const uint8_t*>(r) + offsetof(BootRequest, flags);
  size_t len = sizeof(BootRequest) - offsetof(BootRequest, flags);
  uint32_t crc = 0xFFFFFFFFu;
  for (size_t i = 0; i < len; i++) {
    crc ^= p[i];
    for (int b = 0; b < 8; b++) {
      crc = (crc >> 1) ^ (0xEDB88320u & (-(int32_t)(crc & 1u)));
    }
  }
  return ~crc;
}

inline void boot_req_clear() {
  g_boot_req.magic = 0;
  g_boot_req.crc32 = 0;
}

inline void boot_req_set(uint8_t flags, const char* pak_path,
                         const char* argv_buf, uint16_t argv_len) {
  memset(&g_boot_req, 0, sizeof(g_boot_req));
  g_boot_req.flags = flags;
  if (pak_path) {
    strncpy(g_boot_req.pak_path, pak_path, sizeof(g_boot_req.pak_path) - 1);
    g_boot_req.pak_path[sizeof(g_boot_req.pak_path) - 1] = '\0';
  }
  if (argv_buf && argv_len > 0) {
    if (argv_len > sizeof(g_boot_req.argv_buf)) {
      argv_len = sizeof(g_boot_req.argv_buf);
    }
    memcpy(g_boot_req.argv_buf, argv_buf, argv_len);
    g_boot_req.argv_len = argv_len;
  }
  g_boot_req.crc32 = boot_req_crc32(&g_boot_req);
  g_boot_req.magic = BOOT_REQ_MAGIC;
}

inline bool boot_req_peek(BootRequest* out) {
  if (g_boot_req.magic != BOOT_REQ_MAGIC) {
    return false;
  }
  if (g_boot_req.crc32 != boot_req_crc32(&g_boot_req)) {
    return false;
  }
  if (out) {
    *out = g_boot_req;
    out->pak_path[sizeof(out->pak_path) - 1] = '\0';
    if (out->argv_len > sizeof(out->argv_buf)) {
      out->argv_len = sizeof(out->argv_buf);
    }
  }
  return true;
}

inline bool boot_req_take(BootRequest* out) {
  if (g_boot_req.magic != BOOT_REQ_MAGIC) {
    return false;
  }
  if (g_boot_req.crc32 != boot_req_crc32(&g_boot_req)) {
    g_boot_req.magic = 0;
    return false;
  }
  if (out) {
    *out = g_boot_req;
    out->pak_path[sizeof(out->pak_path) - 1] = '\0';
    if (out->argv_len > sizeof(out->argv_buf)) {
      out->argv_len = sizeof(out->argv_buf);
    }
  }
  g_boot_req.magic = 0;
  return true;
}

#endif  // V5_LIB_CORE_BOOT_REQ_H_
