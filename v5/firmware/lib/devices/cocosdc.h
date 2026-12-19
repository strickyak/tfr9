#ifndef CENTIPEDE_FIRMWARE_COCOSDC_H_
#define CENTIPEDE_FIRMWARE_COCOSDC_H_

// ============================================================================
// CoCoSDC Hardware Emulation (Tier 1 + 8-bit TFM)
//
// Shares the $FF40 (control latch) and $FF48..$FF4B (command/status/params/data)
// I/O window with WD1773 floppy emulation (floppy.h), leaving $FF41..$FF42 free
// for Becker / DriveWire / FujiNet.
//
// See doc/hardware-emulation.md §4 and doc/hdbdos-issues.md for protocol details:
//   - Write $43 to $FF40 enters SDC Command Mode (snapshotting floppy_track/sector/data
//     because hdbsdc.rom's sdc.asm writes $FF49..$FF4B BEFORE writing $43 to $FF40!).
//   - Write any value != $43 (typically $00) to $FF40 returns to WD1773 FDC mode.
//   - $FF48 W/R: Command / Status (bit 0 BUSY, bit 1 READY, bit 4 INVALID/NOIMG,
//                bit 6 WRITE_PROTECT, bit 7 FAILED).
//   - $FF49..$FF4B: 24-bit LSN or extended subcommand ('Q') / response bytes;
//                   $FF4A (DATREGA, even) and $FF4B (DATREGB, odd, or 8-bit TFM).
//   - Backing images: g_config.vhd0 (SDC drive 0) and g_config.vhd1 (SDC drive 1).
// ============================================================================

#include <atomic>
#include <stdint.h>
#include <string.h>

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
constexpr byte kStatHwErr        = 0x08u;
constexpr byte kStatInvalid      = 0x10u;
constexpr byte kStatWriteProtect = 0x40u;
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

inline byte sdc_buf[256];   // Core 0 fills on Read Sector, Core 1 drains via $FF4A/$FF4B
inline byte sdc_wbuf[256];  // Core 1 fills via $FF4A/$FF4B, Core 0 flushes on Write Sector

#if FLOPPY_OVER_VFS
inline vfs_file_t sdc_vfs_files[2];
inline bool sdc_vfs_opened[2] = {false, false};
inline bool sdc_vfs_ro[2] = {false, false};
inline uint32_t sdc_vfs_sectors[2] = {0, 0};
inline bool sdc_vfs_ds_floppy[2] = {false, false};
inline char sdc_vfs_paths[2][136];

inline void ResetAndConfigure() {
  const char* cfg_vhds[2] = {g_config.vhd0, g_config.vhd1};
  for (uint i = 0; i < 2; i++) {
    if (sdc_vfs_opened[i]) {
      vfs_file_close(&sdc_vfs_files[i]);
      sdc_vfs_opened[i] = false;
    }
    sdc_vfs_ro[i] = false;
    sdc_vfs_sectors[i] = 0;
    sdc_vfs_ds_floppy[i] = false;
    if (cfg_vhds[i][0] != '\0') {
      snprintf(sdc_vfs_paths[i], sizeof(sdc_vfs_paths[i]), "%s", cfg_vhds[i]);
    } else {
      sdc_vfs_paths[i][0] = '\0';
    }
  }
  sdc_cmd_mode = false;
  sdc_in_read = false;
  sdc_in_write = false;
  sdc_8bit = false;
  sdc_data_idx = 0;
  sdc_preg[0] = sdc_preg[1] = sdc_preg[2] = 0;
  sdc_status.store(0, std::memory_order_relaxed);
}

inline bool EnsureOpened(Coro& self, int drv) {
  if (drv < 0 || drv >= 2) return false;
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
    // Bit 1: single-sided LSN remap onto a double-sided floppy image (18 spt -> 36 spt).
    uint32_t trk = lsn / 18u;
    uint32_t sec = lsn % 18u;
    lsn = trk * 36u + sec;
  }
  return lsn;
}

inline void BackgroundCmd(Coro& self, byte /*chore_byte*/,
                          volatile byte& fdc_track, volatile byte& fdc_sector, volatile byte& fdc_data) {
  Coro* saved_vfs_coro = rpc::g_vfs_coro;
  rpc::g_vfs_coro = &self;

  byte cmd = sdc_req_cmd;
  int drv = (int)(cmd & 1u);
  byte hi = (byte)(cmd & 0xF0u);

  if (hi == 0xC0u) {
    // Extended command (no incoming data block).
    if (sdc_req_preg[0] == (byte)'Q') {
      if (EnsureOpened(self, drv)) {
        uint32_t n = sdc_vfs_sectors[drv];
        byte b0 = (byte)((n >> 16) & 0xFFu);
        byte b1 = (byte)((n >> 8) & 0xFFu);
        byte b2 = (byte)(n & 0xFFu);
        sdc_preg[0] = b0;
        sdc_preg[1] = b1;
        sdc_preg[2] = b2;
        // Mirror into FDC registers so callers reading after `clr $FF40` also see the response.
        fdc_track = b0;
        fdc_sector = b1;
        fdc_data = b2;
        sdc_status.store(0x00u, std::memory_order_release);
      } else {
        sdc_status.store((byte)(kStatFailed | kStatInvalid), std::memory_order_release);
      }
    } else {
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

inline void BackgroundWrite(Coro& self, byte /*chore_byte*/) {
  Coro* saved_vfs_coro = rpc::g_vfs_coro;
  rpc::g_vfs_coro = &self;

  byte cmd = sdc_req_cmd;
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

// Foreground (Core 1) register read ($FF48..$FF4B) while sdc_cmd_mode == true.
FORCE_INLINE void IN_RAM ReadReg(uint reg_lo, byte& dbus) {
  switch (reg_lo) {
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

// Foreground (Core 1) register write ($FF48..$FF4B) while sdc_cmd_mode == true.
// Returns 0 = no BG chore, 1 = push FG2BG_SDC_CMD, 2 = push FG2BG_SDC_WRITE.
FORCE_INLINE uint8_t IN_RAM WriteReg(uint reg_lo, byte dbus,
                                     volatile byte& fdc_track,
                                     volatile byte& fdc_sector,
                                     volatile byte& fdc_data) {
  switch (reg_lo) {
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
      } else if (hi == 0xA0u) {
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
