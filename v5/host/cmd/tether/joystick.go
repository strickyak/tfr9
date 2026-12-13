package main

import (
	"sync"
	"time"
)

const (
	// CoCo joystick button bits (active-high before firmware inverted drive onto PIA0 PA0..PA3):
	CoCoJoyRightBtn1 byte = 0x01 // PIA0 PA0 (Right port Button 1 / Web Left-click)
	CoCoJoyLeftBtn1  byte = 0x02 // PIA0 PA1 (Left port Button 1)
	CoCoJoyRightBtn2 byte = 0x04 // PIA0 PA2 (Right port Button 2 / Web Right-click)
	CoCoJoyLeftBtn2  byte = 0x08 // PIA0 PA3 (Left port Button 2)

	// Default minimum button hold/release duration so NitrOS-9 Multi-Vue / GShell
	// (default PTRSAM=3 -> 50 ms polling interval) reliably sees fast clicks & double-clicks.
	DefaultJoyMinButtonHold = 65 * time.Millisecond
)

func clampJoy6(v int) byte {
	if v <= 0 {
		return 0
	}
	if v >= 63 {
		return 63
	}
	return byte(v)
}

// CanvasToJoystickAxes maps a 640x500 web canvas coordinate (where y=0..399 is the video screen
// and y=400..499 is the status strip) to 6-bit CoCo analog joystick coordinates (0..63).
//
// In GIME native modes (NitrOS-9 Level 2 / EOU / GShell / HSCREEN), the inverse of JoyDrv's
// low-res scaling (`X = rawX * 10` with `63 -> 634`, `Y = int(rawY * 3.15625)` doubled 2x on canvas)
// aligns the browser pointer tip-to-tip with Multi-Vue's graphics cursor across (0,0)..(639,399).
func CanvasToJoystickAxes(canvasX, canvasY int, gimeNative bool) (joyX, joyY byte, inScreen bool) {
	inScreen = canvasX >= 0 && canvasX < 640 && canvasY >= 0 && canvasY < 400
	if gimeNative {
		jx := clampJoy6((canvasX + 5) / 10)
		jy := clampJoy6((canvasY*16 + 50) / 101)
		return jx, jy, inScreen
	}
	// CoCo 2 / VDG 256x192 bitmap is drawn at (32, 4) and 2x pixel-doubled to x=[64..575], y=[8..391].
	jx := clampJoy6(((canvasX - 64) * 64) / 512)
	jy := clampJoy6(((canvasY - 8) * 64) / 384)
	return jx, jy, inScreen
}

// DomButtonsToCoCo maps browser MouseEvent button state to CoCo joystick button bits.
func DomButtonsToCoCo(ev InputEvent, prevButtons byte, leftPort bool) (byte, bool) {
	b1 := CoCoJoyRightBtn1
	b2 := CoCoJoyRightBtn2
	if leftPort {
		b1 = CoCoJoyLeftBtn1
		b2 = CoCoJoyLeftBtn2
	}

	if ev.HasButtons {
		var out byte
		if (ev.Buttons & 1) != 0 {
			out |= b1
		}
		if (ev.Buttons & 2) != 0 {
			out |= b2
		}
		return out, true
	}

	switch ev.Type {
	case "mousedown":
		bit := b1
		if ev.Button == 2 || ev.Key == "mouse_right" {
			bit = b2
		}
		return prevButtons | bit, true
	case "mouseup":
		bit := b1
		if ev.Button == 2 || ev.Key == "mouse_right" {
			bit = b2
		}
		return prevButtons &^ bit, true
	default:
		return prevButtons, false
	}
}

// WebJoystickTracker translates WebSocket mouse events into deduplicated T_JOYSTICK packets
// with minimum press/release pulse width enforcement for reliable 60 Hz / PTRSAM=3 sampling.
type WebJoystickTracker struct {
	mu            sync.Mutex
	joyX          byte
	joyY          byte
	sentPkt       [5]byte
	sentValid     bool
	curButtons    byte
	wantButtons   byte
	btnQueue      []byte
	lastBtnChange time.Time
	minHold       time.Duration
	leftPort      func() bool
	isGimeNative  func() bool
	sendFn        func(rx, ry, lx, ly, buttons byte)
	wakeCh        chan struct{}
}

func NewWebJoystickTracker(
	minHold time.Duration,
	leftPort func() bool,
	isGimeNative func() bool,
	sendFn func(rx, ry, lx, ly, buttons byte),
) *WebJoystickTracker {
	t := &WebJoystickTracker{
		joyX:         32,
		joyY:         32,
		minHold:      minHold,
		leftPort:     leftPort,
		isGimeNative: isGimeNative,
		sendFn:       sendFn,
		wakeCh:       make(chan struct{}, 1),
	}
	go t.buttonWorker()
	return t
}

func (t *WebJoystickTracker) emitLocked(force bool) {
	rx, ry := t.joyX, t.joyY
	lx, ly := byte(32), byte(32)
	if t.leftPort != nil && t.leftPort() {
		lx, ly = t.joyX, t.joyY
		rx, ry = 32, 32
	}
	pkt := [5]byte{rx, ry, lx, ly, t.curButtons}
	if !force && t.sentValid && pkt == t.sentPkt {
		return
	}
	t.sentPkt = pkt
	t.sentValid = true
	if t.sendFn != nil {
		t.sendFn(rx, ry, lx, ly, t.curButtons)
	}
}

func (t *WebJoystickTracker) wakeWorker() {
	select {
	case t.wakeCh <- struct{}{}:
	default:
	}
}

func (t *WebJoystickTracker) buttonWorker() {
	for range t.wakeCh {
		for {
			t.mu.Lock()
			if len(t.btnQueue) == 0 {
				t.mu.Unlock()
				break
			}
			wait := time.Until(t.lastBtnChange.Add(t.minHold))
			if wait <= 0 {
				next := t.btnQueue[0]
				t.btnQueue = t.btnQueue[1:]
				t.curButtons = next
				t.lastBtnChange = time.Now()
				t.emitLocked(true)
				t.mu.Unlock()
				continue
			}
			t.mu.Unlock()
			time.Sleep(wait)
		}
	}
}

func (t *WebJoystickTracker) HandleMouseEvent(ev InputEvent) {
	t.mu.Lock()
	defer t.mu.Unlock()

	left := t.leftPort != nil && t.leftPort()
	gime := t.isGimeNative != nil && t.isGimeNative()
	jx, jy, inScreen := CanvasToJoystickAxes(ev.X, ev.Y, gime)

	newBtns, hasBtns := DomButtonsToCoCo(ev, t.wantButtons, left)

	// Ignore passive mouse movement inside the bottom status strip (y >= 400) when no button is active,
	// so moving the cursor below the CoCo screen doesn't pull the guest pointer to the bottom edge.
	posChanged := false
	if inScreen || ev.Type == "mousedown" || t.wantButtons != 0 || (hasBtns && newBtns != 0) {
		if jx != t.joyX || jy != t.joyY || !t.sentValid {
			t.joyX = jx
			t.joyY = jy
			posChanged = true
		}
	}

	btnSentNow := false
	if hasBtns && newBtns != t.wantButtons {
		t.wantButtons = newBtns
		tail := t.curButtons
		if len(t.btnQueue) > 0 {
			tail = t.btnQueue[len(t.btnQueue)-1]
		}
		if newBtns != tail {
			now := time.Now()
			if len(t.btnQueue) == 0 && (t.lastBtnChange.IsZero() || now.Sub(t.lastBtnChange) >= t.minHold) {
				t.curButtons = newBtns
				t.lastBtnChange = now
				t.emitLocked(true)
				btnSentNow = true
			} else {
				if len(t.btnQueue) < 8 {
					t.btnQueue = append(t.btnQueue, newBtns)
				} else {
					t.btnQueue[len(t.btnQueue)-1] = newBtns
				}
				t.wakeWorker()
			}
		}
	}

	if posChanged && !btnSentNow {
		t.emitLocked(true)
	}
}

func SendJoystickPacketToPico(rx, ry, lx, ly, buttons byte) {
	ch := GetChannelToPico()
	if ch == nil {
		return
	}
	WriteBytes(ch, T_JOYSTICK, rx&0x3F, ry&0x3F, lx&0x3F, ly&0x3F, buttons&0x0F)
}
