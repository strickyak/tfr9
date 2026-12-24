#ifndef CENTIPEDE_FIRMWARE_COCOSDC_H_
#define CENTIPEDE_FIRMWARE_COCOSDC_H_

// ============================================================================
// CoCoSDC Hardware Emulation (Tier 1 + Tier 2 Extended API + 8-bit TFM)
//
// Shares the $FF40 (control latch), $FF42..$FF43 (Flash Data/Control presence),
// and $FF48..$FF4B (command/status/params/data) I/O window with WD1773 floppy
// emulation (floppy.h). When Becker is installed at $FF41..$FF42, IoIsDriven
// claims $FF41..$FF42 first so Becker packs are unaffected.
//
// Supported commands (CoCo SDC User Guide Ch. 7):
//   - $80/$81 (+bit1 SS, +bit2 8-bit): Read Logical Sector (256 B)
//   - $A0/$A1 (+bit1 SS, +bit2 8-bit): Write Logical Sector (256 B)
//   - $C0/$C1 'Q': Query Size (24-bit sector count in $FF49..$FF4B)
//   - $C0/$C1 'I': Get Info for Mounted Image (256 B, 32 B FAT record, LSB size)
//   - $C0     'C': Get Current Directory (256 B, 32 B leaf dir record; $90 at root)
//   - $C0     '>': Directory Page (256 B, 16 x 16 B records, MSB size)
//   - $E0/$E1 'M:<path>': Mount image (empty = eject; dir = first .DSK)
//   - $E0/$E1 'N:<path>': Create (630-sector .DSK) and mount image
//   - $E0     'D:<path>': Set Current Directory
//   - $E0     'L:<path/pattern>': Initiate Directory Listing
//   - $E0     'K:<path>': Create New Directory
//   - $E0     'X:<path>': Delete File or Empty Directory
//   - $E0     'R:<old>\0<new>\0': Rename File or Directory
// ============================================================================

#include <atomic>
#include <ctype.h>
#include <stdint.h>
#include <string.h>
#include <string>
#include <vector>

#include "floppy_geom.h"

#ifndef FORCE_INLINE
#define FORCE_INLINE inline __attribute__((always_inline))
#endif
#ifndef IN_RAM
#define IN_RAM __not_in_flash("centipede")
#endif

namespace cocosdc {

// Status register bits ($FF48 read in SDC mode)
constexpr byte kStatBusy         = 0x01u;
constexpr byte kStatReady        = 0x02u;
constexpr byte kStatPathInvalid  = 0x04u;
constexpr byte kStatHwErr        = 0x08u;
constexpr byte kStatInvalid      = 0x10u;  // Not found / no image / no listing
constexpr byte kStatInUse        = 0x20u;  // Already mounted / dir not empty
constexpr byte kStatWriteProtect = 0x40u;  // Write protected / already exists
constexpr byte kStatFailed       = 0x80u;

// Foreground (Core 1) state — all in SRAM, no flash accesses.
inline volatile bool sdc_cmd_mode = false;
inline std::atomic<byte> sdc_status{0};
inline volatile byte sdc_preg[3] = {0, 0, 0};
inline volatile byte sdc_req_cmd = 0;
inline volatile byte sdc_req_preg[3] = {0, 0, 0};
inline volatile uint16_t sdc_data_idx = 0;
inline volatile bool sdc_in_read = false;
inline volatile bool sdc_in_write = false;
inline volatile bool sdc_8bit = false;
inline volatile byte sdc_ff42 = 0;
inline volatile byte sdc_ff43 = 0;

inline byte sdc_buf[256];   // Core 0 fills on Read / $C0 block, Core 1 drains via $FF4A/$FF4B
inline byte sdc_wbuf[256];  // Core 1 fills on Write / $E0 cmd, Core 0 processes

using FloppyRemountFn = void (*)(int drv, const char* vfs_path);
inline FloppyRemountFn g_floppy_remount_fn = nullptr;

#if FLOPPY_OVER_VFS
struct SdcDirEntry {
  char name11[11];
  uint8_t attr;
  uint32_t size;
};

inline vfs_file_t sdc_vfs_files[2];
inline bool sdc_vfs_opened[2] = {false, false};
inline bool sdc_vfs_ro[2] = {false, false};
inline uint32_t sdc_vfs_sectors[2] = {0, 0};
inline uint32_t sdc_vfs_file_size[2] = {0, 0};
inline bool sdc_vfs_ds_floppy[2] = {false, false};
inline char sdc_vfs_paths[2][256];

inline std::string sdc_root_path;
inline std::string sdc_cwd = "/";
inline bool sdc_startup_loaded = false;
inline bool sdc_dir_active = false;
inline std::vector<SdcDirEntry> sdc_dir_cache;
inline size_t sdc_dir_cursor = 0;

static inline bool ParseStrict83(const char* name, char out11[11], bool allow_truncate = false) {
  if (!name || !name[0] || strcmp(name, ".") == 0 || strcmp(name, "..") == 0) return false;
  if (name[0] == '.') return false;  // Skip Unix dotfiles
  const char* dot = strchr(name, '.');
  size_t base_len = dot ? (size_t)(dot - name) : strlen(name);
  const char* ext = dot ? (dot + 1) : "";
  size_t ext_len = strlen(ext);
  if (dot && strchr(ext, '.') != nullptr) {
    if (!allow_truncate) return false;
  }
  if (!allow_truncate && (base_len == 0 || base_len > 8 || ext_len > 3)) return false;
  if (base_len == 0) return false;
  for (size_t i = 0; i < base_len; i++) {
    unsigned char c = (unsigned char)name[i];
    if (c <= 0x20 || c >= 0x7F || c == '/' || c == '\\' || c == ':' || c == '*' || c == '?') {
      if (!allow_truncate) return false;
    }
  }
  for (size_t i = 0; i < ext_len; i++) {
    unsigned char c = (unsigned char)ext[i];
    if (c <= 0x20 || c >= 0x7F || c == '/' || c == '\\' || c == ':' || c == '*' || c == '?') {
      if (!allow_truncate) return false;
    }
  }
  memset(out11, ' ', 11);
  for (size_t i = 0; i < base_len && i < 8; i++) out11[i] = (char)toupper((unsigned char)name[i]);
  for (size_t i = 0; i < ext_len && i < 3; i++) out11[8 + i] = (char)toupper((unsigned char)ext[i]);
  return true;
}

static inline bool GlobMatchCI(const char* pat, const char* str) {
  while (*pat && *str) {
    if (*pat == '*') {
      while (*pat == '*') pat++;
      if (!*pat) return true;
      while (*str) {
        if (GlobMatchCI(pat, str)) return true;
        str++;
      }
      return false;
    } else if (*pat == '?' || toupper((unsigned char)*pat) == toupper((unsigned char)*str)) {
      pat++;
      str++;
    } else {
      return false;
    }
  }
  while (*pat == '*') pat++;
  return (*pat == '\0' && *str == '\0');
}

// MS-DOS / CoCoSDC 8.3 wildcard matcher so `*.*` matches directories with no dot (e.g. `GAMES`).
static inline bool MatchSdcWildcard(const char* pat, const char* name) {
  if (!pat || !pat[0] || strcmp(pat, "*") == 0 || strcmp(pat, "*.*") == 0) return true;
  const char* pdot = strchr(pat, '.');
  const char* ndot = strchr(name, '.');
  std::string pbase = pdot ? std::string(pat, (size_t)(pdot - pat)) : std::string(pat);
  std::string pext  = pdot ? std::string(pdot + 1) : std::string("");
  std::string nbase = ndot ? std::string(name, (size_t)(ndot - name)) : std::string(name);
  std::string next  = ndot ? std::string(ndot + 1) : std::string("");
  return GlobMatchCI(pbase.c_str(), nbase.c_str()) && GlobMatchCI(pext.c_str(), next.c_str());
}

static inline bool ResolveSdcPath(const char* raw_arg, std::string& out_rel, std::string& out_vfs) {
  if (sdc_root_path.empty() || !raw_arg) return false;
  std::string combined;
  if (raw_arg[0] == '/') {
    combined = raw_arg;
  } else {
    combined = (sdc_cwd == "/") ? ("/" + std::string(raw_arg)) : (sdc_cwd + "/" + std::string(raw_arg));
  }
  std::vector<std::string> parts;
  size_t i = 0;
  while (i < combined.size()) {
    while (i < combined.size() && combined[i] == '/') i++;
    size_t start = i;
    while (i < combined.size() && combined[i] != '/') i++;
    if (i > start) {
      std::string comp = combined.substr(start, i - start);
      if (comp == ".") continue;
      if (comp == "..") {
        if (!parts.empty()) parts.pop_back();
      } else {
        for (char c : comp) {
          if (c == '\\') return false;
        }
        // CoCoSDC accepts raw 11-byte space-padded FAT 8.3 names with no dot
        // (e.g. SDCX.BIN sends "M:DONKEY  DSK", "M:SINSTAR1DSK", "X:FOO     DSK").
        if (comp.size() == 11 && comp.find('.') == std::string::npos) {
          std::string base = comp.substr(0, 8);
          std::string ext = comp.substr(8, 3);
          while (!base.empty() && base.back() == ' ') base.pop_back();
          while (!ext.empty() && ext.back() == ' ') ext.pop_back();
          if (!base.empty()) {
            comp = ext.empty() ? base : (base + "." + ext);
          }
        } else {
          while (!comp.empty() && comp.back() == ' ') comp.pop_back();
        }
        if (comp.empty()) continue;
        parts.push_back(comp);
      }
    }
  }
  out_rel = "/";
  for (size_t k = 0; k < parts.size(); k++) {
    if (k > 0) out_rel += "/";
    out_rel += parts[k];
  }
  out_vfs = (out_rel == "/") ? sdc_root_path : (sdc_root_path + out_rel);
  return true;
}

static inline std::string LeafNameOf(const char* path) {
  if (!path || !path[0]) return "";
  std::string s(path);
  while (s.size() > 1 && s.back() == '/') s.pop_back();
  size_t slash = s.find_last_of('/');
  return (slash == std::string::npos) ? s : s.substr(slash + 1);
}

inline void CloseDrive(int drv) {
  if (drv < 0 || drv >= 2) return;
  if (sdc_vfs_opened[drv]) {
    vfs_file_close(&sdc_vfs_files[drv]);
    sdc_vfs_opened[drv] = false;
  }
  sdc_vfs_ro[drv] = false;
  sdc_vfs_sectors[drv] = 0;
  sdc_vfs_file_size[drv] = 0;
  sdc_vfs_ds_floppy[drv] = false;
}

inline void SetDrivePath(int drv, const char* vfs_path, bool sync_floppy) {
  if (drv < 0 || drv >= 2) return;
  CloseDrive(drv);
  if (vfs_path && vfs_path[0] != '\0') {
    snprintf(sdc_vfs_paths[drv], sizeof(sdc_vfs_paths[drv]), "%s", vfs_path);
  } else {
    sdc_vfs_paths[drv][0] = '\0';
  }
  if (sync_floppy && g_floppy_remount_fn) {
    g_floppy_remount_fn(drv, sdc_vfs_paths[drv]);
  }
}

inline void LoadStartupCfg(Coro* self_coro) {
  if (sdc_startup_loaded || sdc_root_path.empty()) return;
  sdc_startup_loaded = true;
  if (g_config.sdc_skip_startup) return;
  std::string cfg_path = sdc_root_path + "/startup.cfg";
  vfs_file_t f;
  if (vfs_file_open(&f, cfg_path, LFS_O_RDONLY) < 0) return;
  char buf[512];
  lfs_ssize_t n = vfs_file_read(&f, buf, sizeof(buf) - 1);
  vfs_file_close(&f);
  if (n <= 0) return;
  buf[n] = '\0';

  char* p = buf;
  while (*p) {
    char* line = p;
    while (*p && *p != '\n' && *p != '\r') p++;
    if (*p) { *p++ = '\0'; while (*p == '\n' || *p == '\r') p++; }
    while (*line == ' ' || *line == '\t') line++;
    if (!*line || *line == '#' || *line == ';') continue;
    char* eq = strchr(line, '=');
    if (!eq) continue;
    *eq = '\0';
    char* val = eq + 1;
    while (*val == ' ' || *val == '\t') val++;
    size_t vlen = strlen(val);
    while (vlen > 0 && (val[vlen - 1] == ' ' || val[vlen - 1] == '\t')) val[--vlen] = '\0';
    if (!val[0]) continue;

    std::string rel, vfs;
    if ((line[0] == '0' || line[0] == '1') && line[1] == '\0') {
      int drv = line[0] - '0';
      if (ResolveSdcPath(val, rel, vfs)) {
        SetDrivePath(drv, vfs.c_str(), /*sync_floppy=*/true);
        cobs_printf("[sdc startup.cfg: drv%d=%s]\n", drv, vfs.c_str());
      }
    } else if ((line[0] == 'D' || line[0] == 'd') && line[1] == '\0') {
      if (ResolveSdcPath(val, rel, vfs)) {
        struct vfs_info st;
        if (vfs_stat(vfs, &st) == 0 && st.type == LFS_TYPE_DIR) {
          sdc_cwd = rel;
          cobs_printf("[sdc startup.cfg: cwd=%s]\n", sdc_cwd.c_str());
        }
      }
    }
  }
  (void)self_coro;
}

inline void ResetAndConfigure() {
  for (uint i = 0; i < 2; i++) {
    CloseDrive((int)i);
    sdc_vfs_paths[i][0] = '\0';
  }
  sdc_dir_cache.clear();
  sdc_dir_active = false;
  sdc_dir_cursor = 0;
  sdc_cwd = "/";
  sdc_startup_loaded = false;
  sdc_root_path = g_config.sdc_root;
  while (sdc_root_path.size() > 1 && sdc_root_path.back() == '/') {
    sdc_root_path.pop_back();
  }

  const char* cfg_vhds[2] = {g_config.vhd0, g_config.vhd1};
  for (uint i = 0; i < 2; i++) {
    if (cfg_vhds[i][0] != '\0') {
      snprintf(sdc_vfs_paths[i], sizeof(sdc_vfs_paths[i]), "%s", cfg_vhds[i]);
    }
  }

  // Parse <sdc_root>/startup.cfg now so Drive 0/1 (and synced WD1773 drives) are mounted at boot.
  // Works both inside a coroutine (centipede32z) and on the main stack (tfr911h, where vfs_rpc pumps USB).
  if (!sdc_root_path.empty()) {
    LoadStartupCfg(rpc::g_vfs_coro);
  }

  sdc_cmd_mode = false;
  sdc_in_read = false;
  sdc_in_write = false;
  sdc_8bit = false;
  sdc_data_idx = 0;
  sdc_ff42 = 0;
  sdc_ff43 = 0;
  sdc_preg[0] = sdc_preg[1] = sdc_preg[2] = 0;
  sdc_status.store(0, std::memory_order_relaxed);
}

inline bool EnsureOpened(Coro& self, int drv) {
  if (drv < 0 || drv >= 2) return false;
  if (!sdc_root_path.empty() && !sdc_startup_loaded) {
    LoadStartupCfg(&self);
  }
  if (sdc_vfs_paths[drv][0] == '\0') return false;
  if (sdc_vfs_opened[drv]) return true;

  sdc_vfs_ro[drv] = false;
  int res = vfs_file_open(&sdc_vfs_files[drv], sdc_vfs_paths[drv], LFS_O_RDWR);
  if (res < 0) {
    res = vfs_file_open(&sdc_vfs_files[drv], sdc_vfs_paths[drv], LFS_O_RDONLY);
    if (res < 0) {
      cobs_printf("[sdc open v%d=%d=%s FAIL]", drv, res, sdc_vfs_paths[drv]);
      return false;
    }
    sdc_vfs_ro[drv] = true;
  }
  sdc_vfs_opened[drv] = true;

  lfs_soff_t file_size = vfs_file_seek(&sdc_vfs_files[drv], 0, LFS_SEEK_END, &self);
  if (file_size < 0) file_size = 0;
  sdc_vfs_file_size[drv] = (uint32_t)file_size;
  sdc_vfs_sectors[drv] = (uint32_t)(file_size / 256);

  sdc_vfs_ds_floppy[drv] = false;
  if (file_size > 0 && file_size <= 737280) {
    uint8_t lsn0[19] = {};
    bool has_lsn0 = false;
    if (file_size >= 256 &&
        vfs_file_seek(&sdc_vfs_files[drv], 0, LFS_SEEK_SET, &self) >= 0 &&
        vfs_file_read(&sdc_vfs_files[drv], lsn0, sizeof(lsn0)) == (lfs_ssize_t)sizeof(lsn0)) {
      has_lsn0 = true;
    }
    FloppyGeometry g = FloppyDetectGeometry((int64_t)file_size, lsn0, has_lsn0);
    sdc_vfs_ds_floppy[drv] = (g.sides == 2);
  }
  cobs_printf("[sdc open v%d=%s sz=%ld sec=%lu ro=%d]", drv, sdc_vfs_paths[drv],
              (long)file_size, (unsigned long)sdc_vfs_sectors[drv], sdc_vfs_ro[drv] ? 1 : 0);
  return true;
}

inline uint32_t ComputeLsn(byte cmd, int drv, const volatile byte preg[3]) {
  uint32_t lsn = ((uint32_t)preg[0] << 16) | ((uint32_t)preg[1] << 8) | (uint32_t)preg[2];
  if ((cmd & 0x02u) && sdc_vfs_ds_floppy[drv]) {
    uint32_t trk = lsn / 18u;
    uint32_t sec = lsn % 18u;
    lsn = trk * 36u + sec;
  }
  return lsn;
}

static inline bool HasExtCI(const char* name, const char* ext) {
  size_t nlen = strlen(name);
  size_t elen = strlen(ext);
  if (nlen < elen) return false;
  const char* tail = name + (nlen - elen);
  for (size_t i = 0; i < elen; i++) {
    if (toupper((unsigned char)tail[i]) != toupper((unsigned char)ext[i])) return false;
  }
  return true;
}

inline void BackgroundCmd(Coro& self, byte /*chore_byte*/,
                          volatile byte& fdc_track, volatile byte& fdc_sector, volatile byte& fdc_data) {
  Coro* saved_vfs_coro = rpc::g_vfs_coro;
  rpc::g_vfs_coro = &self;
  if (!sdc_root_path.empty() && !sdc_startup_loaded) {
    LoadStartupCfg(&self);
  }

  byte cmd = sdc_req_cmd;
  int drv = (int)(cmd & 1u);
  byte hi = (byte)(cmd & 0xF0u);

  if (hi == 0xC0u) {
    byte sub = sdc_req_preg[0];
    if (sub == (byte)'Q') {
      if (EnsureOpened(self, drv)) {
        uint32_t n = sdc_vfs_sectors[drv];
        byte b0 = (byte)((n >> 16) & 0xFFu);
        byte b1 = (byte)((n >> 8) & 0xFFu);
        byte b2 = (byte)(n & 0xFFu);
        sdc_preg[0] = b0;
        sdc_preg[1] = b1;
        sdc_preg[2] = b2;
        fdc_track = b0;
        fdc_sector = b1;
        fdc_data = b2;
        sdc_status.store(0x00u, std::memory_order_release);
      } else {
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      }
    } else if (sub == (byte)'I') {
      // Get Info for Mounted Image (PDF p. 27): 32-byte FAT record, LSB-first size at 28..31.
      if (EnsureOpened(self, drv)) {
        memset(sdc_buf, 0, sizeof(sdc_buf));
        std::string leaf = LeafNameOf(sdc_vfs_paths[drv]);
        char name11[11];
        if (!ParseStrict83(leaf.c_str(), name11, /*allow_truncate=*/true)) {
          memset(name11, ' ', 11);
        }
        memcpy(sdc_buf, name11, 11);
        byte attr = 0;
        if (sdc_vfs_ro[drv]) attr |= 0x01u;
        if (HasExtCI(leaf.c_str(), ".SDF")) attr |= 0x04u;
        sdc_buf[11] = attr;
        uint32_t sz = sdc_vfs_file_size[drv];
        sdc_buf[28] = (byte)(sz & 0xFFu);
        sdc_buf[29] = (byte)((sz >> 8) & 0xFFu);
        sdc_buf[30] = (byte)((sz >> 16) & 0xFFu);
        sdc_buf[31] = (byte)((sz >> 24) & 0xFFu);
        sdc_data_idx = 0;
        sdc_in_read = true;
        sdc_status.store((byte)(kStatBusy | kStatReady), std::memory_order_release);
      } else {
        sdc_in_read = false;
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      }
    } else if (sub == (byte)'C') {
      // Get Current Directory (PDF p. 28): 32-byte leaf dir record, or status $90 at root.
      if (sdc_root_path.empty() || sdc_cwd == "/") {
        sdc_in_read = false;
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      } else {
        memset(sdc_buf, 0, sizeof(sdc_buf));
        std::string leaf = LeafNameOf(sdc_cwd.c_str());
        char name11[11];
        if (!ParseStrict83(leaf.c_str(), name11, /*allow_truncate=*/true)) {
          memset(name11, ' ', 11);
        }
        memcpy(sdc_buf, name11, 11);
        sdc_buf[11] = 0x10u;  // Directory attribute
        sdc_data_idx = 0;
        sdc_in_read = true;
        sdc_status.store((byte)(kStatBusy | kStatReady), std::memory_order_release);
      }
    } else if (sub == (byte)'>') {
      // Directory Page (PDF p. 29): 16 x 16-byte records, MSB-first size at 12..15.
      if (!sdc_dir_active) {
        sdc_in_read = false;
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      } else {
        memset(sdc_buf, 0, sizeof(sdc_buf));
        for (size_t i = 0; i < 16 && sdc_dir_cursor < sdc_dir_cache.size(); i++, sdc_dir_cursor++) {
          const SdcDirEntry& e = sdc_dir_cache[sdc_dir_cursor];
          byte* rec = sdc_buf + (i * 16);
          memcpy(rec, e.name11, 11);
          rec[11] = e.attr;
          rec[12] = (byte)((e.size >> 24) & 0xFFu);
          rec[13] = (byte)((e.size >> 16) & 0xFFu);
          rec[14] = (byte)((e.size >> 8) & 0xFFu);
          rec[15] = (byte)(e.size & 0xFFu);
        }
        sdc_data_idx = 0;
        sdc_in_read = true;
        sdc_status.store((byte)(kStatBusy | kStatReady), std::memory_order_release);
      }
    } else {
      sdc_in_read = false;
      sdc_status.store(kStatFailed, std::memory_order_release);
    }
  } else if (hi == 0x80u) {
    // Read Logical Sector (256 bytes).
    uint32_t lsn = ComputeLsn(cmd, drv, sdc_req_preg);
    if (EnsureOpened(self, drv) && lsn < sdc_vfs_sectors[drv]) {
      lfs_soff_t off = (lfs_soff_t)lsn * 256;
      lfs_soff_t sk = vfs_file_seek(&sdc_vfs_files[drv], off, LFS_SEEK_SET, &self);
      lfs_ssize_t n = (sk == off) ? vfs_file_read(&sdc_vfs_files[drv], sdc_buf, 256) : -1;
      if (n == 256) {
        sdc_data_idx = 0;
        sdc_in_read = true;
        sdc_status.store((byte)(kStatBusy | kStatReady), std::memory_order_release);
      } else {
        sdc_in_read = false;
        sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
      }
    } else {
      sdc_in_read = false;
      sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
    }
  } else {
    sdc_in_read = false;
    sdc_status.store(kStatFailed, std::memory_order_release);
  }

  rpc::g_vfs_coro = saved_vfs_coro;
}

inline void BackgroundExtendedWriteCmd(Coro& self, byte cmd) {
  int drv = (int)(cmd & 1u);
  // Guarantee null-termination within the 256-byte command block.
  char cmd_str[257];
  memcpy(cmd_str, sdc_wbuf, 256);
  cmd_str[256] = '\0';

  if (sdc_root_path.empty()) {
    sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
    return;
  }
  if (cmd_str[1] != ':') {
    sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
    return;
  }

  char verb = (char)toupper((unsigned char)cmd_str[0]);
  const char* arg = cmd_str + 2;

  if (verb == 'M') {
    // Mount Image (M:<path>) or Eject (M:) or Mount Directory (first .DSK inside dir)
    if (arg[0] == '\0') {
      SetDrivePath(drv, "", /*sync_floppy=*/true);
      sdc_status.store(0x00u, std::memory_order_release);
      return;
    }
    std::string rel, vfs;
    if (!ResolveSdcPath(arg, rel, vfs)) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    struct vfs_info st;
    if (vfs_stat(vfs, &st) != 0) {
      sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      return;
    }
    if (st.type == LFS_TYPE_DIR) {
      // Multi-disk directory mount: pick alphabetically first .DSK inside directory.
      vfs_dir_t dir;
      if (vfs_dir_open(&dir, vfs) < 0) {
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
        return;
      }
      std::string best;
      struct vfs_info ent;
      while (vfs_dir_read(&dir, &ent) > 0) {
        if (ent.type == LFS_TYPE_REG && HasExtCI(ent.name, ".DSK")) {
          if (best.empty() || strcasecmp(ent.name, best.c_str()) < 0) {
            best = ent.name;
          }
        }
      }
      vfs_dir_close(&dir);
      if (best.empty()) {
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
        return;
      }
      vfs = vfs + "/" + best;
    }
    int other = drv ^ 1;
    if (sdc_vfs_paths[other][0] != '\0' && strcasecmp(sdc_vfs_paths[other], vfs.c_str()) == 0) {
      sdc_status.store((byte)(kStatFailed | kStatInUse), std::memory_order_release);
      return;
    }
    SetDrivePath(drv, vfs.c_str(), /*sync_floppy=*/true);
    if (EnsureOpened(self, drv)) {
      sdc_status.store(0x00u, std::memory_order_release);
    } else {
      SetDrivePath(drv, "", /*sync_floppy=*/true);
      sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
    }
  } else if (verb == 'N') {
    // Mount New Image (N:<path>): create 630-sector .DSK if missing, then mount.
    if (arg[0] == '\0') {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    std::string rel, vfs;
    if (!ResolveSdcPath(arg, rel, vfs)) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    struct vfs_info st;
    if (vfs_stat(vfs, &st) != 0) {
      vfs_file_t nf;
      if (vfs_file_open(&nf, vfs, LFS_O_RDWR | LFS_O_CREAT | LFS_O_TRUNC) < 0) {
        sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
        return;
      }
      // Write 630 * 256 = 161,280 zero bytes (in 4 KB chunks for fast USB throughput).
      // Keep the zero buffer in Flash .rodata (Core 0 only) so it consumes 0 bytes of SRAM.
      static const byte kZeroChunk[4096] = {};
      size_t rem = 630u * 256u;
      bool ok = true;
      while (rem > 0) {
        size_t chunk = rem < sizeof(kZeroChunk) ? rem : sizeof(kZeroChunk);
        if (vfs_file_write(&nf, kZeroChunk, chunk) != (lfs_ssize_t)chunk) {
          ok = false;
          break;
        }
        rem -= chunk;
      }
      vfs_file_close(&nf);
      if (!ok) {
        sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
        return;
      }
    }
    SetDrivePath(drv, vfs.c_str(), /*sync_floppy=*/true);
    if (EnsureOpened(self, drv)) {
      sdc_status.store(0x00u, std::memory_order_release);
    } else {
      SetDrivePath(drv, "", /*sync_floppy=*/true);
      sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
    }
  } else if (verb == 'D') {
    // Set Current Directory (D:<path>)
    std::string rel, vfs;
    if (!ResolveSdcPath(arg[0] ? arg : "/", rel, vfs)) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    struct vfs_info st;
    if (vfs_stat(vfs, &st) != 0 || st.type != LFS_TYPE_DIR) {
      sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      return;
    }
    sdc_cwd = rel;
    sdc_dir_active = false;
    sdc_dir_cache.clear();
    sdc_status.store(0x00u, std::memory_order_release);
  } else if (verb == 'L') {
    // Initiate Directory Listing (L:<path/pattern>)
    std::string s(arg);
    std::string dir_arg, pat_arg;
    size_t slash = s.find_last_of('/');
    if (slash == std::string::npos) {
      dir_arg = "";
      pat_arg = s.empty() ? "*.*" : s;
    } else {
      dir_arg = (slash == 0) ? "/" : s.substr(0, slash);
      pat_arg = s.substr(slash + 1);
      if (pat_arg.empty()) pat_arg = "*.*";
    }
    std::string rel, vfs;
    if (!ResolveSdcPath(dir_arg.c_str(), rel, vfs)) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    vfs_dir_t dir;
    if (vfs_dir_open(&dir, vfs) < 0) {
      sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      return;
    }
    sdc_dir_cache.clear();
    sdc_dir_cursor = 0;
    struct vfs_info ent;
    while (vfs_dir_read(&dir, &ent) > 0) {
      if (sdc_dir_cache.size() >= 512) break;  // SDCX caps at 400 entries per dir
      char name11[11];
      if (!ParseStrict83(ent.name, name11, /*allow_truncate=*/false)) continue;
      if (!MatchSdcWildcard(pat_arg.c_str(), ent.name)) continue;
      SdcDirEntry rec;
      memcpy(rec.name11, name11, 11);
      rec.attr = (ent.type == LFS_TYPE_DIR) ? 0x10u : 0x00u;
      rec.size = (ent.type == LFS_TYPE_DIR) ? 0u : (uint32_t)ent.size;
      sdc_dir_cache.push_back(rec);
    }
    vfs_dir_close(&dir);
    sdc_dir_active = true;
    sdc_status.store(0x00u, std::memory_order_release);
  } else if (verb == 'K') {
    // Create New Directory (K:<path>)
    std::string rel, vfs;
    if (!arg[0] || !ResolveSdcPath(arg, rel, vfs)) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    if (vfs_mkdir(vfs) == 0) {
      sdc_status.store(0x00u, std::memory_order_release);
    } else {
      sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
    }
  } else if (verb == 'X') {
    // Delete File or Empty Directory (X:<path>)
    std::string rel, vfs;
    if (!arg[0] || !ResolveSdcPath(arg, rel, vfs) || rel == "/") {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    if ((sdc_vfs_paths[0][0] && strcasecmp(sdc_vfs_paths[0], vfs.c_str()) == 0) ||
        (sdc_vfs_paths[1][0] && strcasecmp(sdc_vfs_paths[1], vfs.c_str()) == 0)) {
      sdc_status.store((byte)(kStatFailed | kStatInUse), std::memory_order_release);
      return;
    }
    struct vfs_info st;
    if (vfs_stat(vfs, &st) != 0) {
      sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      return;
    }
    if (vfs_remove(vfs) == 0) {
      sdc_status.store(0x00u, std::memory_order_release);
    } else {
      sdc_status.store((byte)(kStatFailed | (st.type == LFS_TYPE_DIR ? kStatInUse : kStatHwErr)),
                       std::memory_order_release);
    }
  } else if (verb == 'R') {
    // Rename File or Directory (R:<old>\0<new>\0)
    size_t old_len = strlen(arg);
    if (old_len == 0 || (2u + old_len + 1u) >= 256u) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    const char* new_arg = arg + old_len + 1;
    if (!new_arg[0]) {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    std::string rel1, vfs1, rel2, vfs2;
    if (!ResolveSdcPath(arg, rel1, vfs1) || !ResolveSdcPath(new_arg, rel2, vfs2) || rel1 == "/" || rel2 == "/") {
      sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
      return;
    }
    if ((sdc_vfs_paths[0][0] && strcasecmp(sdc_vfs_paths[0], vfs1.c_str()) == 0) ||
        (sdc_vfs_paths[1][0] && strcasecmp(sdc_vfs_paths[1], vfs1.c_str()) == 0)) {
      sdc_status.store((byte)(kStatFailed | kStatInUse), std::memory_order_release);
      return;
    }
    if (vfs_rename(vfs1, vfs2) == 0) {
      sdc_status.store(0x00u, std::memory_order_release);
    } else {
      sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
    }
  } else {
    sdc_status.store((byte)(kStatFailed | kStatPathInvalid), std::memory_order_release);
  }
}

inline void BackgroundWrite(Coro& self, byte /*chore_byte*/) {
  Coro* saved_vfs_coro = rpc::g_vfs_coro;
  rpc::g_vfs_coro = &self;
  if (!sdc_root_path.empty() && !sdc_startup_loaded) {
    LoadStartupCfg(&self);
  }

  byte cmd = sdc_req_cmd;
  byte hi = (byte)(cmd & 0xF0u);
  if (hi == 0xE0u) {
    BackgroundExtendedWriteCmd(self, cmd);
    rpc::g_vfs_coro = saved_vfs_coro;
    return;
  }

  int drv = (int)(cmd & 1u);
  uint32_t lsn = ComputeLsn(cmd, drv, sdc_req_preg);

  if (!EnsureOpened(self, drv)) {
    sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
  } else if (sdc_vfs_ro[drv]) {
    sdc_status.store((byte)(kStatFailed | kStatWriteProtect), std::memory_order_release);
  } else if (lsn >= sdc_vfs_sectors[drv]) {
    sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
  } else {
    lfs_soff_t off = (lfs_soff_t)lsn * 256;
    lfs_soff_t sk = vfs_file_seek(&sdc_vfs_files[drv], off, LFS_SEEK_SET, &self);
    lfs_ssize_t n = (sk == off) ? vfs_file_write(&sdc_vfs_files[drv], sdc_wbuf, 256) : -1;
    if (n == 256) {
      sdc_status.store(0x00u, std::memory_order_release);
    } else {
      sdc_status.store((byte)(kStatFailed | kStatHwErr), std::memory_order_release);
    }
  }

  rpc::g_vfs_coro = saved_vfs_coro;
}
#else
inline void ResetAndConfigure() {
  sdc_cmd_mode = false;
  sdc_in_read = false;
  sdc_in_write = false;
  sdc_8bit = false;
  sdc_data_idx = 0;
  sdc_ff42 = 0;
  sdc_ff43 = 0;
  sdc_status.store(0, std::memory_order_relaxed);
}
#endif

// Foreground (Core 1) latch write ($FF40). Returns true if consumed by SDC mode entry ($43).
FORCE_INLINE bool IN_RAM OnLatchWrite(byte val, byte fdc_track, byte fdc_sector, byte fdc_data) {
  if (val == 0x43u) {
    // Snapshot FDC track/sector/data registers because hdbsdc.rom's sdc.asm writes
    // the 24-bit LSN to $FF49..$FF4B BEFORE writing $43 to $FF40!
    sdc_preg[0] = fdc_track;
    sdc_preg[1] = fdc_sector;
    sdc_preg[2] = fdc_data;
    sdc_in_read = false;
    sdc_in_write = false;
    sdc_8bit = false;
    sdc_data_idx = 0;
    sdc_status.store(0x00u, std::memory_order_relaxed);
    sdc_cmd_mode = true;
    return true;
  }
  sdc_cmd_mode = false;
  sdc_in_read = false;
  sdc_in_write = false;
  return false;
}

// Foreground (Core 1) register read ($FF40..$FF4B) while sdc_cmd_mode == true.
FORCE_INLINE void IN_RAM ReadReg(uint reg_lo, byte& dbus) {
  switch (reg_lo) {
    case 0x2u:  // Flash Data ($FF42)
      dbus = sdc_ff42;
      break;
    case 0x3u:  // Flash Control ($FF43)
      dbus = (byte)((sdc_ff42 & 0x60u) | (sdc_ff43 & 0x07u));
      break;
    case 0x8u:  // Status ($FF48)
      dbus = sdc_status.load(std::memory_order_acquire);
      break;
    case 0x9u:  // Param/Response 1 ($FF49)
      dbus = sdc_preg[0];
      break;
    case 0xAu:  // Param/Response 2 or Data A (even byte, $FF4A)
      if (sdc_in_read && !sdc_8bit) {
        dbus = (sdc_data_idx < 256u) ? sdc_buf[sdc_data_idx++] : 0xFFu;
      } else {
        dbus = sdc_preg[1];
      }
      break;
    case 0xBu:  // Param/Response 3 or Data B (odd byte / 8-bit TFM, $FF4B)
      if (sdc_in_read) {
        dbus = (sdc_data_idx < 256u) ? sdc_buf[sdc_data_idx++] : 0xFFu;
        if (sdc_data_idx >= 256u) {
          sdc_in_read = false;
          sdc_status.store(0x00u, std::memory_order_relaxed);
        }
      } else {
        dbus = sdc_preg[2];
      }
      break;
    default:
      dbus = 0xFFu;
      break;
  }
}

// Foreground (Core 1) register write ($FF40..$FF4B) while sdc_cmd_mode == true.
// Returns 0 = no BG chore, 1 = push FG2BG_SDC_CMD, 2 = push FG2BG_SDC_WRITE.
FORCE_INLINE uint8_t IN_RAM WriteReg(uint reg_lo, byte dbus,
                                     volatile byte& fdc_track,
                                     volatile byte& fdc_sector,
                                     volatile byte& fdc_data) {
  switch (reg_lo) {
    case 0x2u:  // Flash Data ($FF42)
      sdc_ff42 = dbus;
      return 0u;
    case 0x3u:  // Flash Control ($FF43)
      sdc_ff43 = dbus;
      return 0u;
    case 0x8u: {  // Command ($FF48)
      sdc_req_cmd = dbus;
      sdc_req_preg[0] = sdc_preg[0];
      sdc_req_preg[1] = sdc_preg[1];
      sdc_req_preg[2] = sdc_preg[2];
      sdc_data_idx = 0;
      sdc_8bit = (dbus & 0x04u) != 0;
      byte hi = (byte)(dbus & 0xF0u);
      if (hi == 0x80u || hi == 0xC0u) {
        sdc_in_read = false;  // Core 0 sets sdc_in_read = true once sdc_buf is filled
        sdc_in_write = false;
        sdc_status.store(kStatBusy, std::memory_order_release);
        return 1u;
      } else if (hi == 0xA0u || hi == 0xE0u) {
        sdc_in_read = false;
        sdc_in_write = true;
        sdc_status.store((byte)(kStatBusy | kStatReady), std::memory_order_release);
        return 0u;
      } else {
        sdc_in_read = false;
        sdc_in_write = false;
        sdc_status.store(kStatFailed, std::memory_order_release);
        return 0u;
      }
    }
    case 0x9u:  // Param 1 ($FF49)
      sdc_preg[0] = dbus;
      fdc_track = dbus;
      return 0u;
    case 0xAu:  // Param 2 or Data A (even byte, $FF4A)
      if (sdc_in_write && !sdc_8bit) {
        if (sdc_data_idx < 256u) sdc_wbuf[sdc_data_idx++] = dbus;
      } else {
        sdc_preg[1] = dbus;
        fdc_sector = dbus;
      }
      return 0u;
    case 0xBu:  // Param 3 or Data B (odd byte / 8-bit TFM, $FF4B)
      if (sdc_in_write) {
        if (sdc_data_idx < 256u) sdc_wbuf[sdc_data_idx++] = dbus;
        if (sdc_data_idx >= 256u) {
          sdc_in_write = false;
          sdc_status.store(kStatBusy, std::memory_order_release);
          return 2u;
        }
      } else {
        sdc_preg[2] = dbus;
        fdc_data = dbus;
      }
      return 0u;
    default:
      return 0u;
  }
}

}  // namespace cocosdc

#endif  // CENTIPEDE_FIRMWARE_COCOSDC_H_
