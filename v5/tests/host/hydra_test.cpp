// hydra_test.cpp -- Host unit tests for HydraPort (Christmas Proposal: 4-byte window + hirq + $40 discovery).
// Compiled with ASan/UBSan by `tests/host/Makefile` (no Pico SDK needed).

#define HYDRA_HOST_TEST 1
#include "hydra_port.h"

#include <initializer_list>
#include <stdio.h>
#include <string.h>

static int failures = 0;
#define CHECK(cond, ...) do { \
  if (!(cond)) { printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); failures++; } \
} while (0)

// Mock stateful head ($41) to verify read/write dispatch, claim/free hooks, and fault isolation.
static hydra::byte mock_cs = 0x10;
static hydra::byte mock_d0 = 0x20;
static hydra::byte mock_d1 = 0x30;
static int mock_claims = 0;
static int mock_frees = 0;
static int mock_writes = 0;

static void mock_on_claim(uint8_t) { mock_claims++; }
static void mock_on_free(uint8_t)  { mock_frees++; }
static hydra::byte mock_read_cs(uint8_t)          { return mock_cs; }
static void mock_write_cs(uint8_t, hydra::byte d) { mock_cs = d; mock_writes++; }
static hydra::byte mock_read_d0(uint8_t)          { return mock_d0; }
static void mock_write_d0(uint8_t, hydra::byte d) { mock_d0 = d; mock_writes++; }
static hydra::byte mock_read_d1(uint8_t)          { return mock_d1; }
static void mock_write_d1(uint8_t, hydra::byte d) { mock_d1 = d; mock_writes++; }

static int fault_hook_calls = 0;
static uint8_t last_fault_reason = 0;
static void test_fault_hook(uint8_t reason, hydra::byte, hydra::byte) {
  fault_hook_calls++;
  last_fault_reason = reason;
}

static void SetupHydra() {
  hydra::g_core.ResetAll();
  hydra::g_core.active = true;
  hydra::g_core.hirq_active = true;
  hydra::g_core.on_fault = test_fault_hook;
  fault_hook_calls = 0;
  last_fault_reason = 0;
  mock_cs = 0x10; mock_d0 = 0x20; mock_d1 = 0x30;
  mock_claims = mock_frees = mock_writes = 0;
  hydra::InstallDiscoveryHead();
  hydra::g_core.RegisterHead(
      hydra::kHeadInfo, (hydra::byte)'1', "e1_info v1",
      mock_on_claim, mock_on_free,
      mock_read_cs, mock_write_cs,
      mock_read_d0, mock_write_d0,
      mock_read_d1, mock_write_d1);
  hydra::g_core.RegisterHead(
      hydra::kHeadRtc, (hydra::byte)'2', "e1_rtc v2",
      nullptr, nullptr, nullptr, nullptr, nullptr, nullptr, nullptr, nullptr);
  hydra::g_core.RegisterSysQuery(0x21, (hydra::byte)'1', "sys_board v1");
}

static void TestClaimFreeAndIdempotentFree() {
  SetupHydra();
  // Starts FREE
  CHECK(hydra::bus_read_sw(0) == 0x00, "starts FREE");
  // Freeing when already FREE is idempotent (not an error)
  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x00, "idempotent free while FREE");

  // Claim $41 -> read/write CS, D0, D1 -> Free
  hydra::bus_write_sw(0, 0x41);
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x41, "claimed $41 reads back $41");
  CHECK(mock_claims == 1, "on_claim fired");
  CHECK(hydra::bus_read_cs(0) == 0x10 && hydra::bus_read_d0(0) == 0x20 && hydra::bus_read_d1(0) == 0x30,
        "head reads routed");
  hydra::bus_write_cs(0, 0xAA);
  hydra::bus_write_d0(0, 0xBB);
  hydra::bus_write_d1(0, 0xCC);
  CHECK(hydra::bus_read_cs(0) == 0xAA && hydra::bus_read_d0(0) == 0xBB && hydra::bus_read_d1(0) == 0xCC,
        "head writes routed");

  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x00 && mock_frees == 1, "freed cleanly");
  // Second free is still a no-op
  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_core.fault && mock_frees == 1, "second free is no-op");
}

static void TestUninstalledValidHeadOptionB() {
  SetupHydra();
  // $55 is valid (64..191) but uninstalled -> Option B: claim succeeds, CS/D0/D1 read $FF, writes ignored
  hydra::bus_write_sw(0, 0x55);
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x55, "uninstalled valid head claim succeeds");
  CHECK(hydra::bus_read_cs(0) == 0xFF, "uninstalled CS reads $FF");
  CHECK(hydra::bus_read_d0(0) == 0xFF, "uninstalled D0 reads $FF");
  CHECK(hydra::bus_read_d1(0) == 0xFF, "uninstalled D1 reads $FF");
  hydra::bus_write_cs(0, 0x12);
  hydra::bus_write_d0(0, 0x34);
  hydra::bus_write_d1(0, 0x56);
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x55, "writes to uninstalled head do not fault");
  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x00, "free after uninstalled head succeeds");
}

static void TestStrictFaultsAndHardwareReset() {
  // 1. Read CS while FREE -> strict Hardware Fault
  SetupHydra();
  hydra::g_core.RaiseIrq(0);
  CHECK(hydra::bus_read_irq(0) == 0x01, "Q0 raised before fault");
  CHECK(hydra::bus_read_cs(0) == 0xFF, "read CS while FREE returns $FF");
  CHECK(hydra::g_core.fault && last_fault_reason == hydra::kFaultReadWhileFree, "read while FREE faults");
  CHECK(hydra::bus_read_sw(0) == 0xFF && hydra::bus_read_d0(0) == 0xFF && hydra::bus_read_d1(0) == 0xFF,
        "all 4 Hydra ports read $FF in fault");
  CHECK(hydra::bus_read_irq(0) == 0x00, "hirq clears and reads $00 in fault");
  // Sticky: writing 0 or valid head cannot clear fault, and device writes are ignored
  int w_before = mock_writes;
  hydra::bus_write_sw(0, 0x00);
  hydra::bus_write_sw(0, 0x41);
  hydra::bus_write_d0(0, 0x99);
  CHECK(hydra::g_core.fault && hydra::bus_read_sw(0) == 0xFF && mock_writes == w_before, "fault is sticky");
  // Hardware RESET# clears fault cleanly
  hydra::g_core.HardwareReset();
  CHECK(!hydra::g_core.fault && hydra::bus_read_sw(0) == 0x00, "HardwareReset clears fault");

  // 2. Write D0 while FREE -> strict Hardware Fault
  SetupHydra();
  hydra::bus_write_d0(0, 0x42);
  CHECK(hydra::g_core.fault && last_fault_reason == hydra::kFaultWriteWhileFree, "write while FREE faults");

  // 3. Out-of-range SW writes (1..63 and 192..255) -> Hardware Fault
  for (int bad : {1, 32, 63, 192, 255}) {
    SetupHydra();
    hydra::bus_write_sw(0, (hydra::byte)bad);
    CHECK(hydra::g_core.fault && last_fault_reason == hydra::kFaultBadSwWrite,
          "out-of-range SW=%d faults", bad);
  }

  // 4. Double-claim (same head OR different head) -> Hardware Fault
  for (int second : {0x41, 0x42}) {
    SetupHydra();
    hydra::bus_write_sw(0, 0x41);
    hydra::bus_write_sw(0, (hydra::byte)second);
    CHECK(hydra::g_core.fault && last_fault_reason == hydra::kFaultDoubleClaim,
          "double-claim 0x%02x faults", second);
  }
}

static void read_info_str(char* buf, size_t cap) {
  size_t i = 0;
  while (i + 1 < cap) {
    hydra::byte c = hydra::bus_read_d1(0);
    buf[i++] = (char)c;
    if (c == 0) break;
  }
  buf[cap - 1] = '\0';
}

static void TestDiscoveryHead40() {
  SetupHydra();
  // Claim Q0 (acia0) and Q3 -> bitmap 0x09
  CHECK(hydra::g_core.ClaimIrq(0, "acia0"), "claim Q0");
  CHECK(hydra::g_core.ClaimIrq(3, "acia3"), "claim Q3");
  const char* owner = nullptr;
  CHECK(!hydra::g_core.ClaimIrq(0, "dup", &owner) && owner && !strcmp(owner, "acia0"),
        "Q0 collision detected and names owner");
  CHECK(!hydra::g_core.ClaimIrq(8, "oob"), "Q8 out of range rejected");

  // Claim $40 -> initial read of D0 returns claimed Q0..Q7 bitmap (0x09)
  hydra::bus_write_sw(0, hydra::kHeadDiscovery);
  CHECK(hydra::bus_read_d0(0) == 0x09, "initial $40 D0 read returns claimed IRQ bitmap 0x09");

  // Query $40 (self)
  hydra::bus_write_d0(0, 0x40);
  CHECK(hydra::bus_read_d0(0) == '1', "$40 version is '1'");
  char s[64];
  read_info_str(s, sizeof s);
  CHECK(!strcmp(s, "hydra_discovery v1"), "$40 info='%s'", s);

  // Query $41 (e1_info, v1) -> resets D0 & D1 automatically
  hydra::bus_write_d0(0, 0x41);
  CHECK(hydra::bus_read_d0(0) == '1', "$41 version is '1'");
  read_info_str(s, sizeof s);
  CHECK(!strcmp(s, "e1_info v1"), "$41 info='%s'", s);

  // Query $42 (e1_rtc, v2) -> verify non-'1' version byte
  hydra::bus_write_d0(0, 0x42);
  CHECK(hydra::bus_read_d0(0) == '2', "$42 version is '2'");
  read_info_str(s, sizeof s);
  CHECK(!strcmp(s, "e1_rtc v2"), "$42 info='%s'", s);

  // Query absent head $49 -> 0 version, immediate 0 on D1
  hydra::bus_write_d0(0, 0x49);
  CHECK(hydra::bus_read_d0(0) == 0, "absent $49 reads 0");
  CHECK(hydra::bus_read_d1(0) == 0, "absent $49 D1 reads 0");

  // Query sys ID 33 ($21 in 32..63)
  hydra::bus_write_d0(0, 0x21);
  CHECK(hydra::bus_read_d0(0) == '1', "sys $21 reads '1'");
  read_info_str(s, sizeof s);
  CHECK(!strcmp(s, "sys_board v1"), "sys $21 info='%s'", s);

  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_core.fault, "no fault during discovery");
}

static void TestHirqW1C() {
  SetupHydra();
  hydra::g_core.RaiseIrq(0);
  hydra::g_core.RaiseIrq(2);
  hydra::g_core.RaiseIrq(7);
  CHECK(hydra::bus_read_irq(0) == 0x85, "Q0|Q2|Q7 = 0x85");
  // Acknowledge Q2 only (W1C) -> Q0 and Q7 stay set
  hydra::bus_write_irq(0, 0x04);
  CHECK(hydra::bus_read_irq(0) == 0x81, "after W1C Q2, Q0|Q7 = 0x81");
  // Acknowledge Q0 and Q7
  hydra::bus_write_irq(0, 0x81);
  CHECK(hydra::bus_read_irq(0) == 0x00, "all IRQs cleared");
}

static void TestRandomHead60() {
  SetupHydra();
  hydra::RandomReset();
  hydra::InstallRandomHead();
  hydra::RandomPushWord(0x11223344u);
  hydra::RandomPushWord(0x55667788u);

  // Discover $60 via $40
  hydra::bus_write_sw(0, 0x40);
  hydra::bus_write_d0(0, 0x60);
  CHECK(hydra::bus_read_d0(0) == '1', "$60 discovery version is '1'");
  char s[64];
  read_info_str(s, sizeof s);
  CHECK(!strcmp(s, "random v1"), "$60 info='%s'", s);
  hydra::bus_write_sw(0, 0x00);

  // Claim $60 and verify status, ignored writes, ring bytes (D0 & D1), and fallback stream
  hydra::bus_write_sw(0, 0x60);
  CHECK(hydra::bus_read_cs(0) == 0x01, "$60 CS reads 0x01 (Ready / Not Busy / No Error)");
  hydra::bus_write_cs(0, 0xAA);
  hydra::bus_write_d0(0, 0xBB);
  hydra::bus_write_d1(0, 0xCC);
  CHECK(!hydra::g_core.fault, "writes to $60 CS/D0/D1 are ignored without fault");
  CHECK(hydra::bus_read_cs(0) == 0x01, "$60 CS still reads 0x01 after writes");

  // Read the 8 pushed hardware bytes alternating D0 and D1 (as 6809 LDD does)
  CHECK(hydra::bus_read_d0(0) == 0x44, "rand byte 0 == 0x44");
  CHECK(hydra::bus_read_d1(0) == 0x33, "rand byte 1 == 0x33");
  CHECK(hydra::bus_read_d0(0) == 0x22, "rand byte 2 == 0x22");
  CHECK(hydra::bus_read_d1(0) == 0x11, "rand byte 3 == 0x11");
  CHECK(hydra::bus_read_d0(0) == 0x88, "rand byte 4 == 0x88");
  CHECK(hydra::bus_read_d1(0) == 0x77, "rand byte 5 == 0x77");
  CHECK(hydra::bus_read_d0(0) == 0x66, "rand byte 6 == 0x66");
  CHECK(hydra::bus_read_d1(0) == 0x55, "rand byte 7 == 0x55");

  // Ring is now empty -> fallback xorshift produces non-trivial bytes without stalling or faulting
  int distinct = 0;
  hydra::byte prev = hydra::bus_read_d0(0);
  for (int i = 0; i < 32; i++) {
    hydra::byte b = (i & 1) ? hydra::bus_read_d1(0) : hydra::bus_read_d0(0);
    if (b != prev) distinct++;
    prev = b;
  }
  CHECK(distinct >= 20, "fallback random stream produced %d/32 distinct transitions", distinct);
  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_core.fault, "no fault after freeing $60");
}

static void TestLed25Head61() {
  SetupHydra();
  hydra::InstallLed25Head();
  CHECK(!hydra::g_led25_owned, "LED25 not owned before first claim");
  CHECK(hydra::g_led25_state == 0, "LED25 initially off");

  // Discovery of $61 must NOT claim ownership of LED25
  hydra::bus_write_sw(0, 0x40);
  hydra::bus_write_d0(0, 0x61);
  CHECK(hydra::bus_read_d0(0) == '1', "$61 discovery version is '1'");
  char s[64];
  read_info_str(s, sizeof s);
  CHECK(!strcmp(s, "led25 v1"), "$61 info='%s'", s);
  hydra::bus_write_sw(0, 0x00);
  CHECK(!hydra::g_led25_owned, "discovering $61 does not take LED25 ownership");

  // Claiming $61 transfers ownership; bit 0 of D0 or D1 controls LED
  hydra::bus_write_sw(0, 0x61);
  CHECK(hydra::g_led25_owned, "claiming $61 transfers LED25 ownership");
  CHECK(hydra::bus_read_cs(0) == 0x01, "$61 CS reads 0x01");
  CHECK(hydra::bus_read_d0(0) == 0x00 && hydra::bus_read_d1(0) == 0x00, "$61 D0/D1 initially 0");

  hydra::bus_write_d0(0, 0xFF);  // bit 0 = 1 -> ON
  CHECK(hydra::g_led25_state == 1 && hydra::bus_read_d0(0) == 1 && hydra::bus_read_d1(0) == 1,
        "$61 D0 write 0xFF turns LED on");
  hydra::bus_write_d1(0, 0xFE);  // bit 0 = 0 -> OFF
  CHECK(hydra::g_led25_state == 0 && hydra::bus_read_d0(0) == 0 && hydra::bus_read_d1(0) == 0,
        "$61 D1 write 0xFE turns LED off");
  hydra::bus_write_d1(0, 0x01);  // bit 0 = 1 -> ON
  hydra::bus_write_cs(0, 0x00);  // CS writes ignored
  CHECK(hydra::g_led25_state == 1 && !hydra::g_core.fault, "CS write ignored, LED remains on");

  // Ownership and state persist after Free
  hydra::bus_write_sw(0, 0x00);
  CHECK(hydra::g_led25_owned && hydra::g_led25_state == 1, "LED25 ownership & state persist after Free");

  // Hardware reset returns ownership to default IRQ/HALT and clears state
  hydra::g_core.HardwareReset();
  CHECK(!hydra::g_led25_owned && hydra::g_led25_state == 0, "HardwareReset releases LED25 ownership");
}

int main() {
  TestClaimFreeAndIdempotentFree();
  TestUninstalledValidHeadOptionB();
  TestStrictFaultsAndHardwareReset();
  TestDiscoveryHead40();
  TestHirqW1C();
  TestRandomHead60();
  TestLed25Head61();
  if (failures) { printf("hydra_test: %d FAILURES\n", failures); return 1; }
  printf("hydra_test: OK\n");
  return 0;
}
