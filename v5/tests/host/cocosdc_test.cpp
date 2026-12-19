// Host unit test for firmware/lib/devices/cocosdc.h (Core-1 foreground state machine).
#include <assert.h>
#include <stdint.h>
#include <stdio.h>
#include <string.h>

using byte = uint8_t;
using uint = unsigned int;
#define FORCE_INLINE inline
#define IN_RAM
#define FLOPPY_OVER_VFS 0

#include "cocosdc.h"

static void test_sdc_asm_pre_latch_lsn_read_16bit() {
  cocosdc::ResetAndConfigure();
  volatile byte fdc_track = 0x01;   // LSN bits 23..16
  volatile byte fdc_sector = 0x23;  // LSN bits 15..8
  volatile byte fdc_data = 0x45;    // LSN bits 7..0

  // hdbsdc.rom's sdc.asm writes LSN to $FF49..$FF4B BEFORE writing $43 to $FF40.
  assert(cocosdc::OnLatchWrite(0x43, fdc_track, fdc_sector, fdc_data));
  assert(cocosdc::sdc_cmd_mode);
  assert(cocosdc::sdc_preg[0] == 0x01);
  assert(cocosdc::sdc_preg[1] == 0x23);
  assert(cocosdc::sdc_preg[2] == 0x45);

  // Send Read Sector command ($80, drive 0, 16-bit).
  uint8_t op = cocosdc::WriteReg(0x8, 0x80, fdc_track, fdc_sector, fdc_data);
  assert(op == 1);
  assert(cocosdc::sdc_req_cmd == 0x80);
  assert(cocosdc::sdc_req_preg[0] == 0x01);
  assert(cocosdc::sdc_req_preg[1] == 0x23);
  assert(cocosdc::sdc_req_preg[2] == 0x45);

  byte st = 0;
  cocosdc::ReadReg(0x8, st);
  assert(st == cocosdc::kStatBusy);

  // Simulate Core 0 completing VFS read into sdc_buf.
  for (int i = 0; i < 256; i++) cocosdc::sdc_buf[i] = (byte)(i ^ 0xA5);
  cocosdc::sdc_data_idx = 0;
  cocosdc::sdc_in_read = true;
  cocosdc::sdc_status.store(cocosdc::kStatBusy | cocosdc::kStatReady, std::memory_order_release);

  cocosdc::ReadReg(0x8, st);
  assert((st & cocosdc::kStatReady) != 0);

  // Read 256 bytes via 16-bit LDU ,Y ($FF4A even, $FF4B odd).
  for (int i = 0; i < 256; i += 2) {
    byte hi = 0, lo = 0;
    cocosdc::ReadReg(0xA, hi);
    cocosdc::ReadReg(0xB, lo);
    assert(hi == (byte)(i ^ 0xA5));
    assert(lo == (byte)((i + 1) ^ 0xA5));
  }
  assert(!cocosdc::sdc_in_read);
  cocosdc::ReadReg(0x8, st);
  assert(st == 0x00);

  // Exit command mode ($FF40 = 0).
  assert(!cocosdc::OnLatchWrite(0x00, fdc_track, fdc_sector, fdc_data));
  assert(!cocosdc::sdc_cmd_mode);
}

static void test_commsdc_post_latch_write_16bit() {
  cocosdc::ResetAndConfigure();
  volatile byte fdc_track = 0, fdc_sector = 0, fdc_data = 0;

  // CommSDC.asm writes $43 to $FF40 FIRST, then params to $FF49..$FF4B.
  assert(cocosdc::OnLatchWrite(0x43, fdc_track, fdc_sector, fdc_data));
  assert(cocosdc::WriteReg(0x9, 0x00, fdc_track, fdc_sector, fdc_data) == 0);
  assert(cocosdc::WriteReg(0xA, 0x04, fdc_track, fdc_sector, fdc_data) == 0);
  assert(cocosdc::WriteReg(0xB, 0xEC, fdc_track, fdc_sector, fdc_data) == 0);

  // Send Write Sector command ($A1, drive 1, 16-bit).
  assert(cocosdc::WriteReg(0x8, 0xA1, fdc_track, fdc_sector, fdc_data) == 0);
  byte st = 0;
  cocosdc::ReadReg(0x8, st);
  assert(st == (cocosdc::kStatBusy | cocosdc::kStatReady));
  assert(cocosdc::sdc_req_preg[0] == 0x00);
  assert(cocosdc::sdc_req_preg[1] == 0x04);
  assert(cocosdc::sdc_req_preg[2] == 0xEC);

  // Stream 256 bytes via STU ,Y ($FF4A even, $FF4B odd).
  uint8_t last_op = 0;
  for (int i = 0; i < 256; i += 2) {
    assert(cocosdc::WriteReg(0xA, (byte)(i + 10), fdc_track, fdc_sector, fdc_data) == 0);
    last_op = cocosdc::WriteReg(0xB, (byte)(i + 11), fdc_track, fdc_sector, fdc_data);
    if (i < 254) {
      assert(last_op == 0);
    } else {
      assert(last_op == 2);  // triggers FG2BG_SDC_WRITE on byte 255
    }
  }
  cocosdc::ReadReg(0x8, st);
  assert(st == cocosdc::kStatBusy);
  for (int i = 0; i < 256; i++) {
    assert(cocosdc::sdc_wbuf[i] == (byte)(i + 10));
  }
}

static void test_8bit_tfm_read_and_write() {
  cocosdc::ResetAndConfigure();
  volatile byte fdc_track = 0, fdc_sector = 0, fdc_data = 0;

  assert(cocosdc::OnLatchWrite(0x43, fdc_track, fdc_sector, fdc_data));
  // 8-bit Read Sector ($84 = bit 2 set).
  assert(cocosdc::WriteReg(0x8, 0x84, fdc_track, fdc_sector, fdc_data) == 1);
  assert(cocosdc::sdc_8bit);
  for (int i = 0; i < 256; i++) cocosdc::sdc_buf[i] = (byte)(255 - i);
  cocosdc::sdc_data_idx = 0;
  cocosdc::sdc_in_read = true;
  cocosdc::sdc_status.store(cocosdc::kStatBusy | cocosdc::kStatReady, std::memory_order_release);

  for (int i = 0; i < 256; i++) {
    byte b = 0;
    cocosdc::ReadReg(0xB, b);
    assert(b == (byte)(255 - i));
  }
  assert(!cocosdc::sdc_in_read);

  // 8-bit Write Sector ($A4 = bit 2 set).
  assert(cocosdc::WriteReg(0x8, 0xA4, fdc_track, fdc_sector, fdc_data) == 0);
  assert(cocosdc::sdc_8bit);
  for (int i = 0; i < 256; i++) {
    uint8_t op = cocosdc::WriteReg(0xB, (byte)(i ^ 0x5A), fdc_track, fdc_sector, fdc_data);
    assert(op == (i == 255 ? 2 : 0));
  }
  for (int i = 0; i < 256; i++) {
    assert(cocosdc::sdc_wbuf[i] == (byte)(i ^ 0x5A));
  }
}

static void test_query_size_command() {
  cocosdc::ResetAndConfigure();
  volatile byte fdc_track = 0, fdc_sector = 0, fdc_data = 0;
  assert(cocosdc::OnLatchWrite(0x43, fdc_track, fdc_sector, fdc_data));
  assert(cocosdc::WriteReg(0x9, 'Q', fdc_track, fdc_sector, fdc_data) == 0);
  assert(cocosdc::WriteReg(0x8, 0xC0, fdc_track, fdc_sector, fdc_data) == 1);
  assert(cocosdc::sdc_req_cmd == 0xC0);
  assert(cocosdc::sdc_req_preg[0] == 'Q');
}

int main() {
  test_sdc_asm_pre_latch_lsn_read_16bit();
  test_commsdc_post_latch_write_16bit();
  test_8bit_tfm_read_and_write();
  test_query_size_command();
  printf("cocosdc_test: all assertions passed\n");
  return 0;
}
