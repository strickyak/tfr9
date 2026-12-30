#define BONOBO_HOST_TEST 1
#include "bonobo_port.h"

#include <assert.h>
#include <stdio.h>
#include <vector>

using namespace bonobo_port;

static bool PopEvent(byte& tag, std::vector<byte>& pay) {
  if (g_state.ev_ring.Size() < 2u) return false;
  byte len = 0;
  assert(g_state.ev_ring.Pop(tag));
  assert(g_state.ev_ring.Pop(len));
  pay.resize(len);
  for (uint8_t i = 0; i < len; i++) {
    assert(g_state.ev_ring.Pop(pay[i]));
  }
  return true;
}

int main() {
  g_state.Reset();

  // 1. Probe (cmd 252) on $FF68 and $FF69 alias
  WriteControl(0xFF68, 252);
  assert(ReadControl(0xFF69) == 'b');
  assert(ReadControl(0xFF68) == 0x00);
  byte tag = 0;
  std::vector<byte> pay;
  assert(PopEvent(tag, pay) && tag == kEvTimer && pay.size() == 2 && pay[0] == 0 && pay[1] == 0);

  // 2. Query available (cmd 250) + 16-bit read across $FF6A/$FF6B
  for (byte b : {0x11, 0x22, 0x33, 0x44}) assert(g_state.rx_ring.Push(b));
  WriteControl(0xFF68, 250);
  assert(ReadControl(0xFF68) == 'b');
  assert(ReadData(0xFF6A) == 0x00);
  assert(ReadData(0xFF6B) == 0x04);

  // 3. Stalled read (cmd 6 when only 4 bytes available), then unblocked by Core 0 push
  WriteControl(0xFF68, 6);
  assert(ReadControl(0xFF68) == 0x00);
  assert(g_state.rx_ring.Push(0x55));
  assert(ReadControl(0xFF68) == 0x00);
  assert(g_state.rx_ring.Push(0x66));
  assert(ReadControl(0xFF69) == 'b');
  assert(ReadData(0xFF6A) == 0x11);
  assert(ReadData(0xFF6B) == 0x22);
  assert(ReadData(0xFF6A) == 0x33);
  assert(ReadData(0xFF6B) == 0x44);
  assert(ReadData(0xFF6A) == 0x55);
  assert(ReadData(0xFF6B) == 0x66);

  // 4. Write 4 bytes via $FF6A/$FF6B alias + PUSH (cmd 251)
  WriteControl(0xFF68, 104);
  assert(ReadControl(0xFF68) == 'b');
  WriteData(0xFF6A, 'N');
  WriteData(0xFF6B, 'E');
  WriteData(0xFF6A, 'K');
  WriteData(0xFF6B, 'O');
  WriteControl(0xFF68, 251);
  assert(ReadControl(0xFF68) == 'b');
  assert(PopEvent(tag, pay) && tag == kEvMcpPush && pay == std::vector<byte>({'N', 'E', 'K', 'O'}));

  // 5. Console mirror (cmd 244)
  WriteControl(0xFF68, 102);
  assert(ReadControl(0xFF68) == 'b');
  WriteData(0xFF6A, 1);
  WriteData(0xFF6B, 'A');
  WriteControl(0xFF68, 244);
  assert(ReadControl(0xFF68) == 'b');
  assert(PopEvent(tag, pay) && tag == kEvConsole && pay == std::vector<byte>({1, 'A'}));

  // 6. Postmortem cmd 247 aborts a stalled read immediately, then 164 + 64B + 246 + 245
  WriteControl(0xFF68, 10);  // stalled (rx_ring empty)
  assert(ReadControl(0xFF68) == 0x00);
  WriteControl(0xFF68, 247);  // PM_BEGIN aborts stalled read
  assert(ReadControl(0xFF68) == 'b');
  assert(PopEvent(tag, pay) && tag == kEvTimer);
  assert(PopEvent(tag, pay) && tag == kEvPmBegin && pay.empty());

  WriteControl(0xFF68, 164);  // 100 + 64 bytes
  assert(ReadControl(0xFF68) == 'b');
  for (uint i = 0; i < 64; i++) WriteData((i & 1) ? 0xFF6B : 0xFF6A, (byte)i);
  WriteControl(0xFF68, 246);  // PM_PUSH
  assert(ReadControl(0xFF68) == 'b');
  assert(PopEvent(tag, pay) && tag == kEvPmData && pay.size() == 66);
  assert(pay[0] == 0x00 && pay[1] == 0x00 && pay[2] == 0x00 && pay[65] == 63);

  WriteControl(0xFF68, 245);  // PM_END
  assert(ReadControl(0xFF68) == 'b');
  assert(PopEvent(tag, pay) && tag == kEvPmEnd && pay.empty());

  // 7. HardwareReset drains rx_ring and emits kEvTimer(0) + kEvReset
  assert(g_state.rx_ring.Push(0xAA));
  HardwareReset();
  assert(g_state.rx_ring.Size() == 0);
  assert(PopEvent(tag, pay) && tag == kEvTimer && pay == std::vector<byte>({0, 0}));
  assert(PopEvent(tag, pay) && tag == kEvReset && pay.empty());

  printf("bonobo_port_test: OK\n");
  return 0;
}
