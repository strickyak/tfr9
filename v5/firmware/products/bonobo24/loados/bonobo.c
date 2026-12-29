#include "loados.h"

#define bCONTROL 0xFF68
#define bSTATUS 0xFF69
#define bDATA 0xFF6A

#define bOKAY 0
#define bNOTYET 1

// Low Level Hardware Interface

static gbool bonobo_busy;

static gbool bSendControlTry(gbyte c) {
  gPoke1(bCONTROL, c);
  for (gword i = 0; i < 2000; i++) {
    if (gPeek1(bCONTROL) == 'b') {
      return gTRUE;
    }
  }
  return gFALSE;
}

void BonoboMirrorConsole(gbyte subtype, gbyte val) {
  if (bonobo_busy) return;
  bonobo_busy = gTRUE;
  if (subtype >= 2) {
    if (bSendControlTry(101)) {
      gPoke1(bDATA, subtype);
      bSendControlTry(244);
    }
  } else {
    if (bSendControlTry(102)) {
      gPoke1(bDATA, subtype);
      gPoke1(bDATA, val);
      bSendControlTry(244);
    }
  }
  bonobo_busy = gFALSE;
}

void bSendControl(gbyte c) {
  gbyte status;
  bonobo_busy = gTRUE;

  gPoke1(bCONTROL, c);

  for (gword i = 0; i < 55555; i++) {
    status = gPeek1(bCONTROL);

    // Good status is 'b' for bonobo.
    if (status == 'b') {
      bonobo_busy = gFALSE;
      return;
    }
  }
  // Keep bonobo_busy = gTRUE so gFatal's PutStr does not recurse into Bonobo.
  gFatal("BONOBO", status);
}

void bSendData(const gbyte* p, gword n) {
  for (gword i = 0; i < n; i++) {
    gPoke1(bDATA, p[i]);
  }
}

void bReceiveData(gbyte* p, gword n) {
  for (gword i = 0; i < n; i++) {
    p[i] = gPeek1(bDATA);
  }
}

// Mid Level Operations

gword bQueryAvailableFromMcp() {
  gword x;
  bSendControl(250);
  bReceiveData((gbyte*)&x, sizeof x);
  return x;
}

void bReadFromMcp(gbyte* p, gword n) {
  gAssert(1 <= n);
  gAssert(n <= 100);
  bSendControl(n);
  bReceiveData(p, n);
}

void bWriteToMcp(const gbyte* p, gword n) {
  gAssert(1 <= n);
  gAssert(n <= 100);

  bSendControl(n + 100);
  bSendData(p, n);
  bSendControl(251);  // Push
}

// High Level Interface

errnum BonoboRecvChunkTry(gbyte* buf, gword n) {
  gbyte cc_value = gIrqSaveAndDisable();
  gAssert(1 <= n);
  gAssert(n <= 100);

  gword available = bQueryAvailableFromMcp();
  if (n > available) {
    gIrqRestore(cc_value);
    return bNOTYET;
  }
  bReadFromMcp(buf, n);
  gIrqRestore(cc_value);
  return bOKAY;
}

void BonoboSend(const gbyte* addr, gword n) {
  gbyte cc_value = gIrqSaveAndDisable();
  gAssert(1 <= n);
  gAssert(n <= 100);
  bWriteToMcp(addr, n);
  gIrqRestore(cc_value);
}

void Bonobo_Init() {
  bSendControl(252);  // Probe for Bonobo Hardware
  PutChar('B');
}
