# turbo9os.py -- Single-file MicroPython supervisor for the TFR/911H.
#
# The TFR/911H pairs a physical Hitachi HD63C09E microprocessor with a
# Raspberry Pi RP2350B microcontroller.  The board has no external RAM,
# ROM, UART, or clock crystal for the 6309E.  Instead, every 6309E pin
# connects directly to an RP2350B GPIO pin, and the RP2350B synthesizes
# the entire surrounding computer in software: quadrature E and Q clocks,
# 64 KB of memory, interrupt vectors, a 60 Hz tick timer, and a serial
# console bridged to USB standard input and output.
#
# After reset, an HD63C09E starts in Motorola 6809E compatibility mode.
# This program drives the CPU in plain MicroPython on a single core,
# without RP2350 PIO state machines or Viper pointer tricks, so that
# each phase of the 6809E bus cycle can be read from top to bottom.

import binascii
import gc
import micropython
import select
import sys
from machine import Pin, mem32


# ----------------------------------------------------------------------
# 1. Configuration and Hardware Constants
# ----------------------------------------------------------------------
#
# Turbo9OS is an OS-9 Level 1 ROM image (~11 KB) containing the kernel,
# shell, serial driver, clock driver, and process utilities (mdir, mfree,
# procs, sleep).  Setting INCLUDE_BASIC09 to True appends the Basic09
# language module (~23 KB, matching the C++ firmware's built-in ROM
# image; cold boot takes ~15 s with Basic09 or ~13 s without it).

INCLUDE_BASIC09 = True

# TFR/911H GPIO assignments on the 48-pin RP2350B:
#   GPIO  0..7  : D0..D7   (bidirectional 8-bit data bus)
#   GPIO 20..24 : active-low open-drain CPU control lines
#   GPIO 25     : onboard status LED (active-high push-pull)
#   GPIO 26..28 : CPU status outputs (LIC, AVMA, BS)
#   GPIO 29..30 : E and Q quadrature clock inputs to the CPU
#   GPIO 31     : R/W output from the CPU (1 = read, 0 = write)
#   GPIO 32..47 : A0..A15  (16-bit address bus from the CPU)

G_RESET = 20
G_NMI   = 21
G_IRQ   = 22
G_FIRQ  = 23
G_HALT  = 24
G_LED   = 25
G_LIC   = 26
G_AVMA  = 27
G_BS    = 28
G_E     = 29
G_Q     = 30
G_RW    = 31

OPEN_DRAIN_PINS = (G_RESET, G_NMI, G_IRQ, G_FIRQ, G_HALT)

# RP2350B Single-Cycle I/O (SIO) parallel GPIO port registers.
# Bank 0 covers GPIO 0..31 (data bus D0..D7 in bits 0..7, control pins
# in bits 20..31).  Bank 1 ("HI") covers GPIO 32..47 (address bus
# A0..A15 in bits 0..15).  Reading or writing these 32-bit registers
# transfers the entire address or data bus in one operation.

SIO_IN      = 0xD0000004  # Bank 0 pin levels (read)
SIO_HI_IN   = 0xD0000008  # Bank 1 pin levels (read; bits 0..15 = A0..A15)
SIO_OUT_SET = 0xD0000018  # Bank 0 atomic output-latch set
SIO_OUT_CLR = 0xD0000020  # Bank 0 atomic output-latch clear
SIO_OE_SET  = 0xD0000038  # Bank 0 atomic output-enable set   (drive pin)
SIO_OE_CLR  = 0xD0000040  # Bank 0 atomic output-enable clear (tri-state)

DATA_MASK   = 0xFF

# 6809E 64 KB memory map for Turbo9OS:
#   $0000..$FEFF : RAM (with ROM modules preloaded just below $FF00)
#   $FF00..$FF03 : Turbo9Sim console and 60 Hz timer registers
#   $FF04..$FFEF : unused I/O space
#   $FFF0..$FFFF : 6809 hardware interrupt and reset vectors (read-only)

IO_BASE   = 0xFF00
IO_TX     = 0xFF00  # Write: transmit ASCII byte; Read: last transmitted byte
IO_RX     = 0xFF01  # Read: received ASCII byte (clears IRQ_RX)
IO_STAT   = 0xFF02  # Read: pending flags; Write 1-bits: acknowledge/clear flags
IO_CTRL   = 0xFF03  # Read/Write: interrupt enable mask
VEC_BASE  = 0xFFF0  # Base of 16-byte 6809 vector table ($FFF0..$FFFF)

IRQ_TIMER = 0x01    # Bit 0 of IO_STAT / IO_CTRL: 60 Hz tick timer
IRQ_RX    = 0x02    # Bit 1 of IO_STAT / IO_CTRL: console character ready

BURST        = 128   # Bus cycles executed between timer and console checks
TICK_CYCLES  = 4096  # Bus cycles per timer tick (keeps ISR overhead < 7%)
RESET_CYCLES = 1024  # E/Q cycles (~40 ms) with RESET + HALT held low
HALT_CYCLES  = 128   # E/Q cycles (~5 ms) after RESET release before HALT release

# Fixed OS-9 Level 1 interrupt vectors placed at $FFF0..$FFFD:
# (Reserved, SWI3, SWI2, FIRQ, IRQ, SWI, NMI).  The eighth vector,
# RESET at $FFFE..$FFFF, is computed from the kernel module header.
OS9_VECTORS = (0x0000, 0x0100, 0x0103, 0x010F, 0x010C, 0x0106, 0x0109)


# ----------------------------------------------------------------------
# 2. Global Machine State
# ----------------------------------------------------------------------

gc.collect()
ram        = bytearray(65536)
io_tx      = 0
io_rx      = 0
io_stat    = 0
io_ctrl    = 0
irq_active = False
tick_count = 0
led_state  = 1
prev_cr    = False
stdin_poll = None
pin_e      = None
pin_q      = None
pin_rw     = None
pin_led    = None
pins       = []


# ----------------------------------------------------------------------
# 3. Top-Level Program
# ----------------------------------------------------------------------
#
# Booting the computer proceeds in four steps: configure the 48 RP2350B
# GPIO pins (holding RESET and HALT low), load the Turbo9OS ROM image and
# 6809 vectors into the 64 KB memory array, clock the HD63C09E through a
# hardware reset so it wakes into 6809E mode cleanly, and enter the
# supervisor bus loop immediately without pausing the clocks.

def main():
    init_gpio()
    begin, entry = load_rom()
    gc.collect()
    free_kb = gc.mem_free() // 1024
    print("[tfr911h: ROM $%04X..$FEFF, RESET=$%04X, %dK heap free; booting Turbo9OS (~15s)...]"
          % (begin, entry, free_kb))
    reset_cpu()
    run_machine()


# ----------------------------------------------------------------------
# 4. The Supervisor Loop
# ----------------------------------------------------------------------
#
# Polling the timer and USB serial port on every bus cycle would spend
# more time in host housekeeping than in clocking the CPU.  Instead, the
# supervisor runs a burst of bus cycles and then updates the tick timer
# (blinking the onboard LED as a heartbeat) and polls standard input.
#
# Pressing Ctrl-C (or clicking Stop in Thonny) raises KeyboardInterrupt.
# The cleanup handler tri-states the data bus and asserts HALT and RESET
# so the dynamic-CMOS 6309E rests safely while clocks are stopped.

def run_machine():
    global tick_count, led_state
    tick_count = 0
    led_state = 1
    set_led(1)
    try:
        while True:
            for _ in range(BURST):
                step_cycle()
            tick_timer(BURST)
            poll_console()
    except KeyboardInterrupt:
        release_data()
        release_high(G_IRQ)
        assert_low(G_HALT)
        assert_low(G_RESET)
        set_e(0)
        set_q(0)
        set_led(0)
        print("\n[tfr911h: stopped; CPU held in RESET]")


# ----------------------------------------------------------------------
# 5. One Four-Phase 6809E Bus Cycle and Memory Map
# ----------------------------------------------------------------------
#
# External-clock 6809E / 6309E processors divide each bus cycle into
# four equal quadrature phases of Q and E (50% duty cycle; Q leads E by
# 90 degrees, so each clock is high for two phases and low for two):
#
#         :  Phase 1  :  Phase 2  :  Phase 3  :  Phase 4  :  Phase 1  :
#         :  E=0 Q=0  :  E=0 Q=1  :  E=1 Q=1  :  E=1 Q=0  :  E=0 Q=0  :
#                     .-----------------------.                       .-
#   Q    _____________|                       |_______________________|
#        -.                       .-----------------------.
#   E     |_______________________|                       |_____________
#
#   - Phase 1 (E=0, Q=0): E falls, ending the previous cycle.  Only
#     after E is low do we tri-state D0..D7, satisfying the CPU's read
#     data hold time.  The CPU now drives a new address and R/W level.
#   - Phase 2 (E=0, Q=1): Q rises.  Address A0..A15 and R/W are stable,
#     so we sample them.
#   - Phase 3 (E=1, Q=1): E rises.  On a read cycle (R/W = 1), we look
#     up the addressed byte and drive it onto D0..D7.  On a write cycle
#     (R/W = 0), D0..D7 remain inputs while the CPU drives its data byte.
#   - Phase 4 (E=1, Q=0): Q falls.  On a write cycle, the CPU's data
#     byte is stable on D0..D7, so we sample and store it.  On a read
#     cycle, we keep D0..D7 driven until E falls in the next Phase 1,
#     when the CPU latches the byte.
#
# Because each MicroPython statement takes several microseconds, all
# nanosecond setup and hold times are met without delay loops.
# `@micropython.native` tells MicroPython to emit ARM Thumb-2 machine
# code instead of interpreted bytecode for the hot bus functions, while
# preserving normal Python semantics (~20% faster, ~23 kHz bus clock).

@micropython.native
def step_cycle():
    # Phase 1: E=0, Q=0
    set_e(0)
    release_data()

    # Phase 2: E=0, Q=1
    set_q(1)
    addr = read_addr()
    reading = read_rw()

    # Phase 3: E=1, Q=1
    set_e(1)
    if reading:
        drive_data(bus_read(addr))

    # Phase 4: E=1, Q=0
    set_q(0)
    if not reading:
        bus_write(addr, read_data())


# Below $FF00, reads and writes access the 64 KB RAM array directly.
# From $FFF0 to $FFFF, reads return the hardware vectors preloaded at
# the top of `ram`, while writes are ignored so the vectors act as ROM.
# Addresses $FF00..$FFEF belong to memory-mapped I/O.

@micropython.native
def bus_read(addr):
    if addr < IO_BASE or addr >= VEC_BASE:
        return ram[addr]
    return io_read(addr)


@micropython.native
def bus_write(addr, val):
    if addr < IO_BASE:
        ram[addr] = val
    elif addr < VEC_BASE:
        io_write(addr, val)


# ----------------------------------------------------------------------
# 6. Memory-Mapped Console and 60 Hz Timer ($FF00..$FF03)
# ----------------------------------------------------------------------
#
# Turbo9OS uses a minimal four-register peripheral block at $FF00..$FF03
# shared by its terminal driver (`scvt`) and clock module (`tk`):
#
#   $FF00 IO_TX   : writing sends a character to the host terminal.
#   $FF01 IO_RX   : reading consumes the buffered input byte and clears
#                   the IRQ_RX status bit.
#   $FF02 IO_STAT : bit 0 (IRQ_TIMER) = 60 Hz tick pending;
#                   bit 1 (IRQ_RX)    = input character waiting.
#                   Writing a 1 to either bit clears that pending flag.
#   $FF03 IO_CTRL : interrupt enable mask matching IO_STAT's bits.

def io_read(addr):
    global io_stat
    if addr == IO_TX:
        return io_tx
    if addr == IO_RX:
        # Clear the IRQ_RX pending bit (leaving IRQ_TIMER untouched)
        # because reading the data register consumes the waiting byte.
        io_stat &= ~IRQ_RX
        sync_irq()
        return io_rx
    if addr == IO_STAT:
        return io_stat
    if addr == IO_CTRL:
        return io_ctrl
    return 0


# OS-9 terminates lines with CR + LF (0x0D, 0x0A), while MicroPython's
# USB serial console already expands LF into CR + LF.  Skipping 0x0D (and
# 0x00 NUL padding) avoids double blank lines in Thonny's Shell pane.

def io_write(addr, val):
    global io_tx, io_stat, io_ctrl
    if addr == IO_TX:
        io_tx = val
        # Strip bit 7 to isolate the 7-bit ASCII character (OS-9 often
        # sets the high bit on the final byte of a string).
        ch = val & 0x7F
        if ch != 0 and ch != 0x0D:
            sys.stdout.write(chr(ch))
    elif addr == IO_STAT:
        # Write-1-to-clear: any 1-bit the CPU writes in IRQ_TIMER or
        # IRQ_RX acknowledges and clears that pending flag in io_stat,
        # while 0-bits leave the corresponding flags unchanged.
        io_stat &= ~(val & (IRQ_TIMER | IRQ_RX))
        sync_irq()
    elif addr == IO_CTRL:
        io_ctrl = val
        sync_irq()


# On a 1 MHz 6809, a 60 Hz timer fires once every 16,667 bus cycles (<2%
# ISR overhead).  Because MicroPython clocks the 6309E at ~18 kHz (~300
# cycles per 17 ms), firing a timer interrupt every 17 ms of wall-clock
# time would spend over 80% of all CPU cycles inside OS-9's timer ISR.
# Counting bus cycles instead keeps interrupt overhead small while
# preserving preemptive timeslicing.

def tick_timer(cycles):
    global io_stat, tick_count, led_state
    tick_count += cycles
    if tick_count >= TICK_CYCLES:
        tick_count -= TICK_CYCLES
        # Set the timer-pending bit in io_stat without disturbing IRQ_RX.
        io_stat |= IRQ_TIMER
        sync_irq()
        # Flip led_state between 0 and 1 to blink the onboard heartbeat LED.
        led_state ^= 1
        set_led(led_state)


# Read at most one raw byte from USB standard input when the RX buffer
# is empty.  Waiting until the previous byte has been read provides flow
# control when Thonny sends a whole line at once: remaining characters
# stay in MicroPython's USB buffer until OS-9 reads $FF01.  Because
# Thonny ends submitted lines with LF (0x0A) whereas OS-9 expects CR
# (0x0D), LF is translated to CR (and the LF half of CRLF is skipped).

def poll_console():
    global io_rx, io_stat, prev_cr
    # If IRQ_RX is still set, OS-9 has not read the previous byte yet.
    if io_stat & IRQ_RX:
        return
    events = stdin_poll.poll(0)
    # Test the POLLIN flag in poll()'s event bitmask (ignoring USB hangup
    # flags that would otherwise make read(1) block).
    if not events or not (events[0][1] & select.POLLIN):
        return
    data = sys.stdin.buffer.read(1)
    if not data:
        return
    code = data[0]
    if code == 0x0A:
        if prev_cr:
            prev_cr = False
            return
        code = 0x0D
    else:
        prev_cr = (code == 0x0D)
    io_rx = code
    # Set the RX-ready bit in io_stat without disturbing IRQ_TIMER.
    io_stat |= IRQ_RX
    sync_irq()


# In real hardware, an AND gate pairs each pending flag in IO_STAT with
# its interrupt-enable bit in IO_CTRL, and an OR gate combines them to
# drive the active-low /IRQ pin.  Updating /IRQ whenever io_stat or
# io_ctrl changes releases the pin on the exact bus cycle that
# acknowledges an interrupt, before the CPU executes RTI.

def sync_irq():
    global irq_active
    # Request an IRQ if at least one bit is both pending (1 in io_stat)
    # and enabled (1 in io_ctrl).
    want = (io_stat & io_ctrl) != 0
    if want != irq_active:
        if want:
            assert_low(G_IRQ)
        else:
            release_high(G_IRQ)
        irq_active = want


# ----------------------------------------------------------------------
# 7. Loading the Turbo9OS ROM Image and 6809 Hardware Vectors
# ----------------------------------------------------------------------
#
# Turbo9OS is a contiguous chain of position-independent OS-9 modules
# placed immediately below $FF00.  The first module in the chain is
# `kernel`; every OS-9 module begins with sync bytes $87CD and stores
# its execution entry offset (relative to the module start) at bytes
# +9 and +10.  Adding that offset to the ROM base address gives the
# 6809 RESET vector stored at $FFFE..$FFFF.

def load_rom():
    global io_tx, io_rx, io_stat, io_ctrl, irq_active, prev_cr
    for i in range(65536):
        ram[i] = 0
    io_tx = 0
    io_rx = 0
    io_stat = 0
    io_ctrl = 0
    irq_active = False
    prev_cr = False

    # Pack the selected ROM images contiguously just below IO_BASE ($FF00).
    # Working downward from $FF00 computes `begin` from the decoded image
    # lengths directly (no hardcoded sizes) while holding only one decoded
    # chunk on the heap at a time.
    cursor = IO_BASE
    if INCLUDE_BASIC09:
        cursor = place_rom_below(cursor, BASIC09_B64)
    begin = place_rom_below(cursor, TURBO9OS_B64)

    # Combine two big-endian bytes (high byte shifted up 8 bits, ORed
    # with low byte) to verify the 16-bit OS-9 module sync code ($87CD).
    magic = (ram[begin] << 8) | ram[begin + 1]
    if magic != 0x87CD:
        raise RuntimeError("bad OS-9 module magic: $%04X" % magic)

    for idx, target in enumerate(OS9_VECTORS):
        set_vector(idx, target)

    # Unpack the big-endian 16-bit entry offset at module bytes +9..+10
    # and mask the sum to 16 bits for the 6809 RESET vector.
    entry_offset = (ram[begin + 9] << 8) | ram[begin + 10]
    entry = (begin + entry_offset) & 0xFFFF
    set_vector(7, entry)
    return begin, entry


def place_rom_below(top, b64):
    data = binascii.a2b_base64(b64)
    base = top - len(data)
    if base < 0x0200:
        raise RuntimeError("ROM image too large for 64 KB memory map")
    ram[base:top] = data
    data = None
    gc.collect()
    return base


def set_vector(index, addr):
    slot = VEC_BASE + 2 * index
    # Split the 16-bit address into big-endian high and low bytes,
    # matching the 6809 vector layout at $FFF0..$FFFF.
    ram[slot]     = (addr >> 8) & 0xFF
    ram[slot + 1] = addr & 0xFF


# ----------------------------------------------------------------------
# 8. GPIO Setup, Parallel Bus Primitives, and CPU Reset
# ----------------------------------------------------------------------
#
# Five CPU inputs (RESET, NMI, IRQ, FIRQ, HALT) are active-low open-drain
# lines.  We clear their output latches to 0 once during initialization
# and keep internal pull-ups enabled.  From that point on, asserting a
# line simply enables its output driver (pulling the wire to 0 V), and
# releasing a line disables its output driver (allowing the pull-up to
# return the wire to 3.3 V without ever actively driving high).

def init_gpio():
    global stdin_poll, pin_e, pin_q, pin_rw, pin_led
    pins.clear()

    # Data bus D0..D7 (GPIO 0..7) and unused Bank 0 pins: inputs with pull-ups.
    for g in range(20):
        pins.append(Pin(g, Pin.IN, Pin.PULL_UP))

    # Active-low open-drain control lines (GPIO 20..24): pre-clear output
    # latches to 0, hold RESET and HALT asserted low during setup, and leave
    # NMI, IRQ, and FIRQ released high.
    od_mask = 0
    for g in OPEN_DRAIN_PINS:
        pins.append(Pin(g, Pin.IN, Pin.PULL_UP))
        # Set bit `g` in od_mask so all five open-drain pins can be
        # cleared together in one 32-bit register write.
        od_mask |= (1 << g)
    # Disable output drivers and clear output latches to 0 across both
    # the 8-bit data bus (bits 0..7) and the open-drain control pins.
    mem32[SIO_OE_CLR]  = DATA_MASK | od_mask
    mem32[SIO_OUT_CLR] = DATA_MASK | od_mask
    assert_low(G_RESET)
    assert_low(G_HALT)

    # Push-pull outputs: onboard LED, E clock, and Q clock.
    pin_led = Pin(G_LED, Pin.OUT, value=0)
    pin_e   = Pin(G_E,   Pin.OUT, value=0)
    pin_q   = Pin(G_Q,   Pin.OUT, value=0)
    pins.extend((pin_led, pin_e, pin_q))

    # CPU status lines (LIC, AVMA, BS, R/W) and address bus A0..A15 (GPIO 32..47).
    for g in (G_LIC, G_AVMA, G_BS):
        pins.append(Pin(g, Pin.IN, Pin.PULL_UP))
    pin_rw = Pin(G_RW, Pin.IN, Pin.PULL_UP)
    pins.append(pin_rw)
    for g in range(32, 48):
        pins.append(Pin(g, Pin.IN, Pin.PULL_UP))

    stdin_poll = select.poll()
    stdin_poll.register(sys.stdin, select.POLLIN)


# The HD63C09E is CMOS, not fully static: while clocks are stopped (for
# instance, while editing code in Thonny), internal dynamic nodes lose
# charge, and asserting RESET without clocks does nothing.  Following the
# TFR/911H hardware bring-up sequence, we:
#   1. Hold both RESET and HALT low for RESET_CYCLES (~40 ms) of E/Q
#      clocks without servicing bus writes.
#   2. Release RESET while keeping HALT low for HALT_CYCLES (~5 ms) so
#      the CPU synchronizes RESET de-assertion while halted, never
#      fetching $FFFE during an unserviced idle cycle.
#   3. Begin serviced bus cycles and release HALT so the very next cycle
#      serves the $FFFE..$FFFF reset vector cleanly in 6809E mode.

def reset_cpu():
    release_data()
    for g in (G_NMI, G_IRQ, G_FIRQ):
        release_high(g)
    assert_low(G_RESET)
    assert_low(G_HALT)
    for _ in range(RESET_CYCLES):
        idle_cycle()
    release_high(G_RESET)
    for _ in range(HALT_CYCLES):
        idle_cycle()
    for _ in range(4):
        step_cycle()
    release_high(G_HALT)


def idle_cycle():
    set_e(0)
    set_q(1)
    set_e(1)
    set_q(0)


@micropython.native
def read_addr():
    # Mask off bits 16..31 of Bank 1 to keep GPIO 32..47 (A0..A15).
    return mem32[SIO_HI_IN] & 0xFFFF


@micropython.native
def read_data():
    # Mask off bits 8..31 of Bank 0 to keep GPIO 0..7 (D0..D7).
    return mem32[SIO_IN] & DATA_MASK


@micropython.native
def drive_data(val):
    # Clear all eight D0..D7 output latches to 0, set the 1-bits of the
    # low byte of `val`, and enable all eight output drivers at once.
    mem32[SIO_OUT_CLR] = DATA_MASK
    mem32[SIO_OUT_SET] = val & DATA_MASK
    mem32[SIO_OE_SET]  = DATA_MASK


@micropython.native
def release_data():
    # Clear bits 0..7 of output-enable to tri-state D0..D7 back to inputs.
    mem32[SIO_OE_CLR] = DATA_MASK


# Reading R/W and driving E, Q, and LED via Pin.value() avoids reading
# bit 30 or bit 31 through `mem32[SIO_IN]`: on 32-bit MicroPython, values
# >= 0x40000000 overflow a 31-bit small integer and allocate a heap object
# on every bus cycle, which would trigger garbage-collection pauses that
# freeze E and Q mid-instruction.

@micropython.native
def read_rw():
    return pin_rw.value()


@micropython.native
def set_e(val):
    pin_e.value(val)


@micropython.native
def set_q(val):
    pin_q.value(val)


def assert_low(pin):
    # Write a 1 to bit `pin` of OE_SET to turn on that pin's output
    # driver; because its latch is 0, this pulls the open-drain line low.
    mem32[SIO_OE_SET] = 1 << pin


def release_high(pin):
    # Write a 1 to bit `pin` of OE_CLR to turn off that pin's output
    # driver, letting the pull-up resistor return the line high.
    mem32[SIO_OE_CLR] = 1 << pin


def set_led(val):
    pin_led.value(val)


# ----------------------------------------------------------------------
# 9. Embedded ROM Images (Base64)
# ----------------------------------------------------------------------
#
# TURBO9OS_B64 holds `turbo9os.rom.h` (kernel, init, tk, ioman, scf,
# scvt, term, go, shell, mfree, mdir, procs, sleep).
# BASIC09_B64 holds `basic09.mod.h` (Basic09 language module).

TURBO9OS_B64 = """
h80NTgANwYC6ABQAAGtlcm5l7AGOACAQjgPgT1/tgTE+JvpMTN0gyyDdIssC3UbLcN1EX0zdJp8o
MokBADCMwJ8kNBAwjQxvEI4BAMYppoCnoFom+TUQEI7/ABcMQDGNDN0wjf+aNBCOACzsoePk7YGM
ADYj9TJiMI0A8p9xMI0A6Z88MI0BlJ9AMI0BCJ8+nzgwjQGtn0KfLjCNC3ifOjCNAQSfbjGNDDYX
ByWGwDCNDIgQPwAQJQBk3yqmyByFAScCDHXsTicLMMuGwBA/ACUCraSeIMb454RP1iRQHwJQFwVX
nkkQPzAlM59JEJ9LH0BKxgHtJ4aApy3eKo0hJAUXC1yNGo0mJAUXC1ONH+zIEDDLhgFfEI4AABA/
BSD+X+zIEicHMMuGBRA/hjlf7MgUMMuGAxA/hCURnkuniCYQP4KniCcQP4KniCg5NJTGGCAPNJTG
FiAJO26fADg0lMYUvgBLroWvYzWUMYwZTx+LnkvcQt0u3D7dODPk7wSmDYqApw1upK2fADokBubk
yhDn5BYAlU8fi62fADokBubkyhDn5DtTOZ5RJyemDYVAJyHuBOxEgwAB7UQmFu4OjS8wxCcMpg2F
QCcG7gTsRCfsn1EKSCYQll+XSJ5LJwimDYogpw0qATsxjQA/IICuRDRgzgA/IAfmTFwnAudM7k4m
9c4AP6YLpwwaUDHE7k4nBKFMI/bvDq8uXzXgMYwFGlAW/0ocrxCeRI0jnksnVRpQ5g3Ef+cNxSAn
YMTf5w2NryBBTx+LM+QQnkaNATs0QK5K5oCvSlgkB1auPicMIAjBbiQbrqUnF62ENUAfqCQC50Lm
xMTw58SED6rEp8Q5U8bQIOZPX91LIAI8rxpQnk0n+OwO3U2fSxDuBOYNKzPFAiYw5og2JyFaJxvu
iDcnIxCuiDnsZjRm7mqmiDbmaR8C7GY0Zl/niDbsiBbdLtw83Tg75g3KgOcN5og2HK8QPwY0QOxB
rkQXAC0kBMbdICUQrsTmJ8WAJgltQicFU8bRIBNsQu7kr0QQr0jsJu1B7Ckwq69GNcDOAAAfiYTw
xA80do1PgS8nSBcEAyVE3iY0ZO7EJyrsRDHL5uQXBE4lJ6ZlJwaoRoTwJh2mZicGqEaEDyYTNVTv
Zo0Zr2JPIBLsayYE7GPtazVkM0QRkyglv1M19oYgoYAn/KaCOTRArkSNBTUg7yg5jVYlS6YGNBLs
BDCLNQKNgDUQJTzG56zEJzymB4QPNAIQrsSmJ4QPoeAkKzQw5kImGa7EnGokE+wCwwD/H4lPHwLm
xJ4gED8Tb0I1MK/EXzkxxCb4xs5DOeyEEIOHzSYGMQiNFSQEU8bNOZZ1JgJfOTQQEK4CjQ81kDQw
T6iArGIj+oH/NbDM//80BjQGM2GmgI0sMT8m+G9fpsSBgCYI7EEQgw/jJwNTxug1sK5EEK5GJwru
SKaAjQYxPyb4XzmoxDQC7EHtxE/m5FhJqEHtQV+m5ERWRFaoQehC7UGm5Eio5KfkSEio5KfkSEhI
SKjgKgvMgCGoxKfE6ELnQjmeSRA/MCVsnks0EOwJ7SmmC1/tK8aA5y0Qn0vsiDvtqDvsiD3tqD0w
iBoxqBrGDKaAp6BaJvnGA6aANAQQP4IkAU+noDUEWibvjWQlGzUgEJ9LpoSnQeYjpyOmpO0B5g3E
f+cNED8sOTQEED8GUzUUn0s5U8blOY0mJRIaUOYNxH/nDRA/LBA/LY0UJPY0BOeINuYNygLnDcb/
5wtTNYQ0QJ5L7ogSED8C7uSNAjXAnks0UNxA7YgU7YgW7YgYT1+niDbtiDemQa5EED8AJAUQPwEl
bxCeS++oEoERJwmBwScFU8bqIFwxxO5ir0SmQl8QoyskAuwrwwAAJgAQPwclQoMADKNGJTmuSOxG
NAYnCjCLpoKnoqxIIvieSxCvODE0EK8Epgdf7SinI6sI7SY1Bu0hxoDnpO6IEuxJM8vvKl/G5jXQ
7EHDAP9f7UGeIswB/zQGIApqYeZhaOQkCGnkMB+cICUWpoSk5CbqamHgYeFBRuthSSXi5mFPXDJi
JRGeIB8C5kFPHgKNKx6J7UhPOVPGzznsQcMA/x+JTx8C7Egn7F0nBFPG0jkeiZ4gIFnsQTNENzA0
No0yTTQCKw6mhKrkMT8nHmTkJPangB8gp+SG/yACp4DACCT6auQq9khcJvyqhKeETzJhNbY0BERW
RFZEVjCLNQSGgMQHJwREWib8OexBM0Q3MDQ2jd9DNAIqDqaEpOQxPycaZ+Ql9qeAHyAgAm+AgwAI
IvknB0hcJvxDpISnhG/gNbY0QOxBrkQQrkbuSI0INUDtQRCvRjk0djQmb2hvaR8CjZE0AiANMSEQ
r2Vk5CQIZuQwAaxrJB6mhKTkJukxIR8go2UQo2MkFBCjaSPe7WnsZe1hINbsYe1lQyAC7WkyZTX2
rkSNCu1BJQKvRBCvRjmmhIEvJgIwATGEX6aghH+NKCUSXKY/KwqmoIR/jRck86aiHP45gSwmAqag
gSAn+qaiU8brOYEuJ0OBMCUYgTkjO4FfJzeBQSUMgVojL4FhJQSBeiMnGgE55kIzRDcwNDamoCsN
WicGqICE3yfzGgE1tlom+aiEhF8m8zU2HP45EK5GICAfmIR/gX8nCIE3JQRTxuM5WN5GM8XsoTCr
r8QlA6/IcOagwYAm2jnsSCdDniYQo4QnCDAEnCgl9SA0pgInBUqnAiYrEK6EEJxqJCPmJsHQJQkQ
PzMkBGwCIBVPX+2E7aTsIhcBRh4CHomeIBA/E085EJ5LnkmmIyYEU8biORA/L6YthQEmE6YiJvNv
QZ5LGlDcT+0On08WAimeS6ak5qg27UE0cjEBnkkgAxA/L6YioeQm9+5j5kLnIhA/MTXynkvmQueI
NsYQMYgmpqAnBzQEED+PNQRaJvKmBx8DpggQPynuiBIQPwLeSzFBnkkgEm8iED8vpi2FAScFpqQQ
PzFvIaYiJuqOAEGmQSYNnkmmxBA/MSAioYQnDjGErg4m9qZNigGnTSAQ7A7tLhA/LDHE7gTuQRf/
ZE9f3Us5nkvsQSdajWfgCCdUJTIfAq4HNHDm5CcC62GeIN4iED8RJUfnYubkJwbrYeFiJjvmYhA/
EuxioGHrYTVwnksgHlAfAlDrCOsH4QQiBFPG3zmeIBA/Ex8gUJ5L6wimB+0Hpghf7UGrB+1GOVPG
zzXwwwD/Xx6JOaZBJg5MnkuhhCcCjQVMJvVfOZ5JED8vJAjG4DlTxuA1ojQi5kImEZ5L7AknBRCj
KSbqpi2KAqctGlCmqDYnCEonBVPG6TWi5kLnqDaOAEMgJqxhJiKmDYVAJy/uBOxEJynuDiclNAam
TYVANQYnG+5E40TtRCATMYSuLibUjgBBMYSuLicUrGEm9uwO7S6miDZKJgOniDYQPyxfNaKeSxpQ
pog2JwtKJgOniDYQPywgX+xEJ0iDAAHtRCfwNFCOAEMxhK4OJxI0BqYNhUA1BicI7gSjRCTq40Q1
UO1E7C6vLu0Opg2KQKcNrg4nI6YNhUAnHa4E7ASjRO0EIBOmDYS/pw3MAEMfAuwuJvqvLu0OMYwR
NCAQnkvsJK5ENH8Q7yQQPy3tJK9EXzmeS+xE7Yg37EjtiDlfOaZBnkkQPy8lDp5L7AkQoykmBaZC
pys5U8bgOZ5LpoSnQewJ7UZfOaZBrkSNBiUDEK9GOTQGTScPX0RWRFamhh8CJwRtpCYBQzWGrkQm
CI0QJQ2vhK9EjR4lBadBEK9GOTRAzAEAED8oMMQ1QCUHT1+ni1wm+zk0UE80Al+mhicLHwJPbasn
BstAJPgaATGrNQIkJUyBQCXhT22GJwpMgUAl98bIQyAeNBKNtSUaMYQfEB+JNRLnhl9YSVhJxj9v
pVom+6ekNdAyYzXQpkGuRDR2X0RWRFY0AqaGJxgfAm+kXx8DT23LJgzLQCb4TBA/Kabkb4Zv4DX2
rkTmhK4BTzQBNBSeKuYMnmYQrkQnO21hJ2Jahgk9MIumAyZYGlDmYuEfJQ3GCaaCpwlaJvmcZiLt
7EHthOzhpwLnA+bg5wjsRu0E7EjtBjWBMmQQrkgQrAYnBzAJWib2Xzk0BRpQIAfmCeeASib5hglq
YSbzb4BKJvs1gzJkU8bKORCeZp4q5gwgBTEpWifuprSoIqUjJ/PuJjQkrbgENSQl6Dk0dt4qjRQk
CI0eJQyNDCUIraQ1dq4+boQ19jCMBobBED8AOUlPTUHONEBTDXAmNQxw7MgWJy4wy4bBED8AJSWt
pCUhnySfajOL32zshBCDh80mCxA/LiUG7AIwiyACMAGcbCXnNcA0IBf25CUG7AIwiyAGwecnBjAB
rOQl6zWgIA8SIBASIBESIBISIBMSIBRunwAsbp8ALm6fADRunwA2bp8AMm6fADAA9f4D958F+BOF
+CIP+jEQ+pQR+coS+T0T+Y0W9zWo+Mmp+Ras9Oet9Xqu9m8y+p1//yUC+sME+wkG+1QH+88I/EIK
/NwJ/WYL/YwM/W6v/ZKw/bKx/jCq/lqASW5p9AFNAVMBWQFaAV4BWeyCnIfNADYAHsCA3QD+ABUn
ACMAJQAnACoALwEAAQAAAGluafQBdOtn7y9k5C90ZXLtYm9v9B7Tm4fNAZUADcGBbAAtAAB06wEU
AVsVAAQnARGArkTshN1T7ALdVewE3VeGPJddOcw7Ad1YxjzXXsYG11/XSDCNABGfMjGMyxA/MjQB
hgG3/wM1gU8fi7b/AoUBJgRunwA4hgG3/wIKXSZJ1lhc11jBPC08lldMgTwlMtxVXMEYJShMMI0B
AdZUoYUjHMECJgrWU8QDEIMdACcO3FNcwQ0lA0zGAd1ThgFf3VVPX91Xll6XXRCecydCTzQCIBns
hIMAASYQhgGn5KYEJgKNUYoBpwTsAu2ErqEm46bgJxyeSycEbQ0qGK2fADok+gxcJgoMWyYGDFom
AgxZbp8AbjGNAARunwBxrZ8AOiT6nkvmDcR/5w3siBbdLtw83Tgg2zQwrqGvPCb6NTAxPjk0ARpQ
EJ5znirmDK5EJx9tpCcPwAJYMaVtpCYibaMn/DEirkavpBCuQRCvhCAMMEZtpCcGrKEm+I25NQFf
OTUBU8bKOa5E3FPthNxV7QLcV+0E3FntBtxb7QhfOR8cHx4fHh8fHh8eHyb4sofNBwoADcGA9AAT
AABpb21h7gGeKqYMxgk9NAamDcYJPTQG42LDABjDAP9fED8oJTAwxG+AgwABIvnfZuzhMMufZOPh
MMufc55oED8wJRKfaBA/MTCNBRifOjGMCBA/Mjlun//+fwB7AQUnDgXIqwX8/wB0qgR3swABgK5E
3irmTd5kEK5EJwysRCcPrMQnC6xGJwczSVom6l85U8bROQBfAWkB4QIYAhgCQQJeApQDKAM2A2cD
NgNnA4IDKAPFApoAPQFHAdYCCQIJAh8CPAJyAwsDGQNKAxkDSgNmAwsDsgJ4MIy5IAMwjNbBkCIL
NARY7IUwizUEboRTxtA5xhFv4loq++/oEKZBp2muRIbwED8AJSTvZBCu6BCvJOxP7WzsSzDLhuAQ
PwAlDe/k7mTsSTDLhtAQPwAkDufoETPkED+BMugRUzWE72aeKuYNpg3eZK5EJzGsZCYTrkImDTQC
pkgnAxA/KzUCIOfvbq5EEK4PEKxsJhCuxKzkJgquQq9ibUgnAqdqM0laJsbubhAmAFPeZK5EJw0z
SUom98bMIJnGyyCVrmIQJgAx726u5OwLwwD/XxA/KBAl/37vYm/AgwABIvnsbO5ib8TtQRCuZK7k
7AmtixAl/2DubsYIpuWnxVoq+a5E5gemaaQNrsSkDaFpECb/qmxIJgJqSK7oEO8IMugSXznuSK5E
bUgnDob/oUgQJwBjakgQJgBLnirmDTRErkJvQm9DEJ5krCInLjEpWib3EJ5L5qTnSBCuRO7EHhPs
CTCLNECtDzVArmGuhOwLwwD/XxA/Ka5hrgQ1RK5Eb0RvRW9IEK7E7kYQPwIzpBA/AjOEED8CFwJT
XzmNHyUcNBKmQaaGjQ0lBzUU50GnhTk1kqZBFwF3JQJsIjmeSzCIJk9thicJTIEQJfdTxsg5HP45
jeglDjRSjQs1UiUG5kHnhqdBOTQE5kGNcSUMNQQXAcYlFKakp0E5NYI0BMaCjVsl9jUEFwGwNAXu
IxA/gaaknmgQPzE1hTQE5kHKgI08Jdc1BBcBkSXf3kvmIcUbJwuuI6/IGmwIJgJqCMUkJwuuI6/I
IGwIJgJqCF8gujQExgIgq8aHNATmQSCjNECeaBA/MCVWbCLnIa5EpoCBICf6MB+vROYhgS8nFp5L
xSQnBa6IICADrogaJzKuBOwEMIs0IBA/DzUgJSOmIRA/gO8jJRyuRDCIEeaAM6ggwSAjBsYfpoCn
wFoq+V81wMbXNASmpJ5oED8xNQRDIO6mQYEQJAueSzCIJhz+poYmA1PGyTmN6SQDOaZBjUMQJADJ
OY3bJAM5pkE0BMYFjTElH+UhJxnsRicE40QlBTUEFgCoxvSm5IUCJwbG9SACxstj4DmNqiQDOaZB
NATGAiDNNBCeaBA/LzUQECX/ozkX/44kAzmmQTQGpkKnYTUCjZs1AjQF5qggwQQnB00nBoEOJxU1
hTCoIBCuRMYgpoCnoFom+TJiXzmuI64E7AQwiyDmF/9LJbc0BOZBb4U1BCACpkGNnCWnaiJtJSYC
jRxtIiabFv5lED8rU+aINiYLnkvmhE+mJSbu5yU5NHSN8CUW7yamqCCuI64G7Akwi+bkwIOGAz2t
izQFjRQQrmWmqCCeS6aEoSUmAm8lNQU18jQwEJ5LpqgRJxBvqBHGARA/CJ5JED8vb6gQXzWwrkTm
hK4BTzQBNBSeKuYMnmYQrkQnO21hJ2Jahgk9MIumAyZYGlDmYuEfJQ3GCaaCpwlaJvmcZiLt7EHt
hOzhpwLnA+bg5wjsRu0E7EjtBjWBMmQQrkgQrAYnBzAJWib2Xzk0BRpQIAfmCeeASib5hglqYSbz
b4BKJvs1gzJkU8bKORCeZp4q5gwgBTEpWifuprSoIqUjJ/PuJjQkrbgENSQl6Dk0QK5EjRwlGGxC
EK7E7uSvRBCvSKYm5iftQewpMKuvRjXAhgQQP4QlbzJ2zgAANHCnZuxkJgLvZKZmMGcQjgAJED+J
JT/shBCDh80mNexpED8oJTDGCaaAp8BaJvmmZjDE7mkxVxA/iTAXJQUQPy4kwTREM4TsAhA/KTVE
wecnsiACxs01cKbk5+QQP4/m5DJqEYMAACYBQzlFUlJPUiAjLzowDZ5LpogoJy8ydTCM6THkpoCn
oIENJvjmQmxnwGQk+mpoywok+ssw52meSzDk3kumyCgQP4wyazkQnkumqBEnI6FBJhhvqBGeSRA/
LxAlAIFvqBDGARA/CN5LIBKeSRA/LyTYpkHeS55JED8vJWMwpKaoEScenkkQPy8lVeZM4Swj7ObE
54gR5oTnyBBvqBAeIyDbpsSnqBGmpKfIEI4AABA/Ct5LpsgQJySeSRA/LyUdpqgRJximyBGnqBEn
EG/IEZ5JED8vJQamyBCnqBBvyBA5rsrEh80G0AAN0YA/ApQAAHNj5gF3d3cubml0cm9zOS5vcmcN
NSBTxtc5riOvqDvuJjQgrkQQPw8l6k0rBzCkED8PJOAQr0Q1IMwBABA/KCXY7ygwjL6mgKfAWoEN
JvenwFom++4jJ76uQqaoKKcHrkTsqDYnEjCLpiFEVkRZSVZJED+AJVfvKu5CT1/tqD2nqD80Bq7I
FicTpiGFQCYGpgGFQCcPMmJTxvogMRCvyBYgEh8B5og/JgJsYeyIPSbyEK+IPYYpNAJsYhcBeKZi
MmMlCEomHyUDFgFfjUA0BY0pNYU0ARpQriONa64qjWc1AaYiJwJPOY0khiquI64C5gYrBzQSFwE9
MmPuKicDED+B7ignBswBABA/KU85jgABNHfuIycp7kInJa7IFicg7Kg9EKzIFiYO7cgWJhJvZCAO
rog9Jw4QrIg9JvXtiD1PX+2oPTX3J56uAuakpiU0NqEDJjy+AEswiCZP4YYnMUyBECX3NCDMGwyN
UzUgvgBLpgGn5J5JED8vMKgm5mFP4YYnB0yBECX3b+Sm5K5ipwM1tqaoPxAmAiquJqYCJh00MoYo
pwLuBjRAjRE1QDUypwLsBu8GJQPtqDRfOcYJriPuAjQGroTsCTCLNQY0YK2FNeAXAciNJjQFFwFy
NYWBoSbcNHC+AEumRjQCpoCnwDE/Jvim5CsEhg2nxTXyxgymQibbrqgnNDCuRDGoIMYapoCnoFom
+TUwNBDsqCcQo+EnCO4j7kInAudHrqg0hig0Eo0CNZI0cK4m7gamAjRy7OgQ7Qamb6cCFwFXF/+H
NXLvBqcCJAXB0CcBQzXwFwE9JAE5bCyuRidyNBCOAADuKI1rJQpNJ0yhqCwmP8bTMmI0BI1RUzWE
Fv2QFv2NFv2GFv2DFv5PFv5MIMISFgE7FgCOFgExFv7qFv8nFv4lHxBdJgSNUO4ojSQlw+aoJCcD
FwIzxgE6p8AnBaGoKycErOQl2zJijS7uJq9GIHE0cK4jJyDuKicH7kLmqCjnRx8w7gLtSU+nRTQG
roTsCTCLNQatAzXwNDDs5CcjXSYBSl/uJu5EM8tP5mEmAUw0Bq4oNSA0QKaAp8AxPyb4NUA1sI1r
JAE57EYnFU0nA8wBADQGzP//7S2OAADuKBYB3b4AS6aEriONAq4qJwmuAqEEJgNPpwQ5NBKuAuYE
Jxrh5CcpjdsfmBA/K2wvvgBL5og2puQn40M1kqcEpwOmqC+nDeyoMO0L7Kg47Q9PNZKmqD8mH74A
S0+nL6aEriONtyUOrionBI2vJQamLybhpyzuJjkyYsbcgQIlB6YlxgAQPwhsqD8aATmNxSAEjcFs
LK5GECcAgjQQjgAAIAUfMF0mNDQwHxDuJq5EMIvsRqPkEIMAICMDzAAgNAbsKEyj5B8Dhg2nXzUg
NECmgKfAMT8m+DVANTCmwOYsJhjmqCEnAo04gQomDYYN5qglJgaNPiU0hgqNOCUuxgE6rOQkE+Ys
ECb/mKZfECf/kqGoKxAm/4syYu4mr0YW/uWBYSUGgXoiAoAgOTJiNAWN6DWFNHKuI4ENJnzuAuZI
JiDmLCYs5qgnJydqRyYjxv/nSCAWNHCuKicF7iMW/j818I3xJQWhqC8m943ooagvJ/nuAk+nSIYN
jR6mLCYY5qgmNASmqCUnBoYKjQwlBk9q5Cr3TzJhNfLuAjQwX+dFNAauhOwJMIs1Bq0GNbA0cq4q
JxWBDSe67gJf50U0Bq6E7AkwizUGrQY18uaoJCYBOYEgJNmBDSfVNAKGLo3PNYKN7hf9rxAlASBN
ECcAoeaoLcEEECcAmKGoLSYarC0n4sYBOqzkJAumwCfVoagrJtAzXzAfIMyBEyYZNEAXAQWmqDIR
o+QnCDNfMB+NgCDzMmIgr4ERJhk0QB8wxv8fA6bCp0ERo+Qm94Ygp8QyYiDKgRAmIzRApsShqCsn
FqZBoagrJwSnwCD1hiChxCYDpqgrp8Q1QCCjoagrJhM0QCAJNAKGIBf/JjUCocAm8zVATScLximh
pSctXMExI/esLSMCry3GATqs5CULpqgzF/79MB8W/y3mqCEnAxf+Y6fAF/8IFv8dNJAwjA3AKVg6
r2I1EK3xFv8LIH8gZCAMICAgNiBBORIgWCBWMmKnxBf+2u4mxgE6r0YX/MIyYhb9BjJiMIQQJ/ws
IJQ0BIYNp8QX/ps1BBb8HqaoK6fEjgAA7igX/qysLScUxgE6rGIkC6bAJ+6hqCsm6TNfMB85jR0w
hCcS5qgjJ/XmqCQnBYYNF/5bjgAA7ig5MIQn4DNfMB/mqCQn8uaoIicHjQWGIBf+PKaoMhb+NlPf
oIfNAQcADuGA3AATAR8Dc2N29AEWAB0WADkWAHQWAHYWAJHsQcMAAo4AADGNAIcQPypfOTQg7EHD
AAIwjQDDMYx0ED8qNSAlCbb/A4oCt/8DXzkwyQCf5skAnhoQ4ckAnScMOqaEjSLnyQCeHO45pkSn
RRzvjgAAED8Kb0WeS+aINifPwQQky0M5XMF/IwFfObf/AF85gQYnFK4mgQEmDqbJAJ2gyQCepwIQ
JwACXzlTxvY5XzmuQaYChP2nAqYB5skAnTDJAJ86F/++4ckAnicE58kAnaeEJxyhTSYIrkknFKcI
IBDGA6FLJwbGAqFMJgSmQyAExgGmRScDED8Ib0U5AAIKNjfnh80APAAu8YfRADIANUP//wAcAAAB
AAEBAAAYCBgNGwQBFwMFCAcAAgAuAABQGHRlcu1zY+ZzY3b0+m++h80AMgANEYEaABAAyGfvATCM
F40IjgAAED8KIPhPXxCOAAAQPwMQPwQ5c2hlbOwWaKmHzQYPAA0RgCAAKwMAc2hlbOwWAAAAAAAA
AAAAClNoZWxsDQpUT1M61w47Mns0NsZvFwEvMIzxED8JNRbdBicJFwEmJWsNDCZmEO7hMIzNDRIm
EY1kJV8wjMkQjgAFDRImAo1ZTzDIcBCOAMgQP4skEcHTJzENDyYEDRQmMxA/DiDVEIwAASIKMI3/
mBCOAAQgzA0TJwKNIRcAziS6XSbVILVlb2YNDRImBTCM9Y0KX5YPECYCaRA/BhCOAFCGAhA/jDkX
AtsQJQIRNBDGDjDIFoYvp4BPED+NNRAQJQH8DA8MEBcB9Q8QOQHjqgNg1wG/Q0jEAbZDSNgBi0XY
BNRLSUzMAcHYAcIt2AGq0AGqLdABq9QBrC3UBOVTRVRQ0v+kSb0BLLsAAARVoQL7uwMRpgLujQJp
PD4+vgJ5PD6+Amc8vgJ9Pj6+Afs+vgHyvAH7vgKrowAADSgp/w0hIyY7PD7/b8VaKvs5xg6N9g8D
Dw4xjf90FwCFJVKBDSdOlwyBKCYkMY3+hRCfBDABnwgMDTGMw41/gSgn9YEpJiYKDSbvhg2nHyAE
jSUlIDGMrI1kHxCTCN0GMB8xjf9rjT4lCxCeBBAmAUyBDSahFgEMnwSNDyUMjQsk/DGN/1eNHp8I
ORA/DyQMpoCBLiYKoYAnBDEfMKRPOVMwH8bXOY0wNCCNTyUJ7KStqzUgJPA5T6aENaA1IDQgpoBt
pCv2gSImCKaAgSIm+qaAoaAm7DWgNBCmgIEgJw6BLCcKMI3/HKGAIvw1kDJihiChgCf8MB8c/jk0
MDEiruSmgIFhJQKAIKigSCYPJPGmP4HBJQSNwCUDTzWmMT+moCr8EK9i7KEm1VM1sBf/SE+NHI0Z
jReNPDABHxCTCN0GMskA/xcB5hA/BRb+C0w0AiBXhoQgAoaBED+GOU8gAoYBlxI5hgEgAU+XEzmG
ASABT5cUOYYNoYAm/KGCOTQHhgEgBDQHhgKXEU+NCUyRESP5ZuA1hjQCDRArFiYMbcYnExA/j6bG
ED+C5uSmxScFb8UQP481gldIQVQ/DY3FMIz1F/2dX0M5DBCNuIb/lxCNrDDIFo18ECX9hIYCjbcX
AJEPEBb9DswAASAZzAIN5x4gAoYBxgIgDG3GJsA0Bg0QKxogCm3GJrQ0BsYN5x8QP4IlK+bkp8Wm
5BA/j6ZhKwfm5I1TTSoHhA8QP4IgDoUCJgUQP4QgBcYLED+D52E1hk/GAyCzhg2nHI0HJCU5hg2n
Ho3sJffMAYAgnYYNpx2N3yXqzAKAIJCGDacdhgGN0SXbzAKBIIE0FuyBEIMvMCUiEIMvMiIcNBYX
/ks1FiUTxAPhYSYE5mHmxcqA5+Q1BjJiOTWWxg3nH9YDECb/DRcB1YhLhN8mCjABhgQ9TRAm/vrX
Axb+EDAfFwCUIAMXAIslERf+rY0dJQoX/fqBDSYCMmRfFv6cjXMl+Y33xiYXAWAg5E80AhA/BA0O
JxHWDsECJiOm5CcfED8Ib+Qg6CUaoeQnEm3kJwNdJ9s0BI3Exi0XAS01BF0nAUM1goYR1gOeBBCe
Bt4IOYYEED+EJWYwyF4QjgANED+JNAUQP481BRAlAMemBhCuCyAhhg2nHzRwT54ENEAQPwA1QCXL
ngQ0dhA/ABA/AhA/AjV2gREnTBCfCjCN+zNthBAnAIyhgCcGbYAq/CDw3AiTBNMG3QbcBN0IICWe
BjAFnwaeBO5kF/4zJWfeCMxYIO3DzFAg7cPGLefC3wgwjfrqnwSeBIYRNEAQPwAfMjVAJAs0QBA/
AR8yNUAlNRCuKw0DJgkfINMKwwD/lwMX/zMQPwM0ByUGjgABED8KhhGeBA8EDwUQPwAQPwIQPwI1
98bqQzXwL3BpcGUNNBAwjPXMAQMX/cg1ECVSF/8lJU2mxCYHED+CJUSnxE8QP4+GARA/goYBFv1D
NDY0NDBhxi9cgGQk++eAxjpaiwok++eAizDGDe2EMOQX+uwyZTW2jQzBAiMjH5jGABA/CDlfpoCA
MIEJIgk0AoYKPevgJO+mgiUDXSbmMmIW/ReN4NcVF/wrjdmWFRA/DDn0FFCHzQEoAA0RgAAASAIf
bWZyZeUBCiBBZGRyZXNzICBwYWdlcwotLS0tLS0tLS0gLS0tLS2NClRvdGFsIHBhZ2VzIGZyZWUg
PaAxTRCfCzGMw41qjXO+ACCfAL4AIp8CT1+XBd0G3QjXCp4ApoCNFZwCJfiNHzGMvY1D1gWNX41I
XxA/Bo0AjQCNAEglBwwFDAoMBjk0BtYKJxncCI10hi2NZtwGgwABjWmNU41R1gqNLI0VDAbcBt0I
Dwo1hqakhH+NRaagKvY5NDKGDY06ME2fCxCOAFCGARA/jDWyhv8PBEzAZCT7jQ2GCkrLCiT7jQQf
mAwETScClwQNBCYChvCLMIE6JQKLBzQQngungJ8LNZAPBI0CH5g0AkRERESNAjUChA8gz/lHtYfN
Ab0ADRGAlQB5AiNtZGnyBwogIE1vZHVsZSBkaXJlY3RvcnkgYXSgCkFkZHIgU2l6ZSBUeXAgUmV2
IEF0dHIgVXNlIE1vZHVsZSBuYW1lCi0tLS0gLS0tLSAtLS0gLS0tIC0tLS0gLS0tIC0tLS0tLS0t
LS0tLQ2fBA8GzAww3Q8xjf+MMMgRnwcXAO4wSRA/FDBMFwEFFwDsvgAmnwD8ACjdAjAcEJ4E7KDE
3xCDLUUmMzCN/3EQjgBQhgEQP4yeACBsEK6EJx3sJDGrFwCrFwCV1gjAEtEQIgjQDyL8Ju8gAxcA
oDAEnAIl2BcAlyBDEK6EJzjshI0+7CKNOo1opiaNPo1ipieED4025ieGco1ihneNXoYzjVqGP41W
jUiNRqYCjRzsJDGrjU+NWDAEnAIlvV8QPwYMBgwGjQgKBh+YjQIgIgwGNAJEREREjQQ1AoQPJgQN
Bi4MDwaLMIE5IwiLByAECgaGIDQQngengJ8HNZBZJfOGLiDvpqSEf43ppqAq9jk0MoYNjd4wyBGf
BxCOAFCGARA/jDWyjQaNAIY6jcbmgMBkJPyGOkrLCiT7jbcfmIswILFd78uHzQJ5AA0RgFIA0AsV
cHJvY/MKClVzciAjICBpZCBwdHkgc3RhIG1lbSBwcmkgbW9kDS0tLS0tIC0tLSAtLS0gLS0tIC0t
LSAtLS0tLS2tIGFjdKAgd2FpoCBzbGWgClVzciAjICBpZCBwdHkgIHN0YXRlICAgbWVtIHByaW1h
cnkgbW9kdWxlDS0tLS0tIC0tLSAtLS0gLS0tLS0tLS0gLS0tIC0tLS0tLS0tLS0tLS2tICBhY3Rp
dmUgoCAgd2FpdGluZ6Agc2xlZXBpbmegDwDsgMTfEIMtRSYCDAAwTJ8KGlC+AE2fAb4AT58DvgBR
nwW+AEvsCd0HNEAzyQlThgGeARcBJ4YCngMXASCGA54FFwEZHK9PXzYGNgY1QDGN/zsXAHUXAH0x
jf9cFwBrFwBzMMkJUzAX7AUnWuwHFwC1FwCZ5oQXAHEXAJHmAxcAaaYEMY3/WoEBJwwxjf9cgQIn
BDGN/16NMeYCjU2NbhCuBewkMauNIo1jhjyNY6YBFwDYJQwQriMQriTsJDGrjQmNEhb/oF8QPwam
pIR/jUGmoCr2OTQyhg2NNjBMnwoQjgBQhgEQP4w1sg8Jhv9MwGQk+40PhgpKywok+40GH5iLMCAN
TScClwkNCSYChvCLMDQQngqngJ8KNZAnEAPoAGQACgAB/zQ2MIzwEI4vIDGpAQCjhCT444E0Bh8g
bYQrFhCOLzAQgzAgJgYQji8ghiCNvjUGINiNuDJiNbY0JjCEJybsCQ0AJgUQkwcmFzYGpgvm5BCu
iBI2JqYINgKmhOaIJjYGrg4m2jWmNBa+AGhNJw9fRFZEVqaGHwInBG2kJgFDNZYCLi+HzQBNAA0R
gGQAEwDIc2xlZfACT1+NEY0PjQ2NC40JHwEQPwpfED8GNAbmhMAwJRjBCSIUMAE0BMYKPedhpmLG
Cj3r4Knk7eQ1hga+TQ==
"""

BASIC09_B64 = """
h81aKQAbEYBMB3UgAADdHHElFzGQO3RP6AAAQmFzaWMwuRYHDCAgICAgICAgICAgIEJBU0lDMDkK
ICAgICA2ODA5IFZFUlNJT04gMDEuMDEuMDAKQ09QWVJJR0hUIDE5ODAgQlkgTU9UT1JPTEEgSU5D
LgogIEFORCBNSUNST1dBUkUgU1lTVEVNUyBDT1JQLgogICBSRVBST0RVQ0VEIFVOREVSIExJQ0VO
U0UKICAgICAgIFRPIFRBTkRZIENPUlAuCiAgICBBTEwgUklHSFRTIFJFU0VSVkVELoo0Fub4BDCM
COyFMIuvZDWWDlcRWwdcB1IXnA05DTMNVRqBEcsYkA/VDuoPcg93AHICAQFQQVJBzQIBVFlQxQMB
REnNBAFEQVTBBQFTVE/QBgFCWcUHAVRST84IAVRST0bGCQFQQVVTxQoBREXHCwFSQcQMAVJFVFVS
zg0BTEXUDwFQT0vFEAFJxhEBRUxTxRIBRU5EScYTAUZP0hQBTkVY1BUBV0hJTMUWAUVORFdISUzF
FwFSRVBFQdQYAVVOVEnMGQFMT0/QGgFFTkRMT0/QGwFFWElUScYcAUVOREVYSdQdAU/OHgFFUlJP
0h8BR09UzyEBR09TVcIjAVJVziQBS0lMzCUBSU5QVdQmAVBSSU7UJwFDSMQoAUNI2CkBQ1JFQVTF
KgFPUEXOKwFTRUXLLAFSRUHELQFXUklUxS4BR0XULwFQVdQwAUNMT1PFMQFSRVNUT1LFMgFERUxF
VMUzAUNIQUnONAFTSEVMzDUBQkFTxTcBUkXNOQFFTsRAA0JZVMVBA0lOVEVHRdJCA1JFQcxDA0JP
T0xFQc5EA1NUUklOx0UDVEhFzkYDVM9HA1NURdBIA0TPSQNVU0lOxz0DUFJPQ0VEVVLFkgRBRETS
lARTSVrFlgRQT9OXBEVS0pgETU/EmgRSTsScBFNVQlNU0psEUMmfBFNJzqAEQ0/ToQRUQc6iBEFT
zqMEQUPTpARBVM6lBEVY0KgETE/HqQRMT0cxsJ0EU0fOpgRBQtOqBFNRUtSqBFNR0qwESU7UrgRG
SdiwBEZMT0HUsgRT0bQEUEVFy7UETE5P1LYEVkHMtwRMRc64BEFTw7kETEFOxLoETE/SuwRMWE/S
vARUUlXFvQRGQUxTxb4ERU/GvwRUUklNpMAETUlEpMEETEVGVKTCBFJJR0hUpMMEQ0hSpMQEU1RS
pMYEREFURaTHBFRBws0FTk/U0AVBTsTRBU/S0gVYT9L3A1VQREFUxfgDRVhFw/kDREnSQAAAAP1J
AP1NAP1QAP1SAP1VAP1YAP1aAP1dAP1hAP1lAP1nAP1pAP1uQAAAAP1tAP1wY/1xAv10Af14Ig/Y
Af19Yv2BAf2IAv2NAf2RYv2UAv2aY/2fAP2lAP2mIA9pIA9mIA9dIA9aIA+hAP2tAP2wAP20AP24
AP26AP28AP3BAP3EAP3HAP3KAP3OAP3QAP3SAP3WAP3cAP3hAP3lIA9eIA9bIA+RIA+JAP3oIA8e
IA8bQAAAIA+GQCBcIA4SEP3YEP3bEP3hEP3kEP3qIA9QYP3yYP3zAP32AP33IA96QCwAQDoAQCgA
QCkAQFsAQF0AQDsgQDo9QD0AQCMAIBXoIA6CIA5/IA58IA55IA52IA5zIQ5wIg5tIw5qIA5jIQ5g
Ig5dIw5aJg6SJw6gJA5uJA6rJw69Ef2sgAAAEf2sgAAAEP2sEP2uEv2wEv2tEf2vEP25Ev2uEf3m
Ef3jEf2xEf2zEf21Ef23Ef25Ef27Ef29Ef3QEf3NEf25Ef27Ef3JEf3GEf3OEf3LEf3NEf3KEf3M
Ef3JEf3NEf3KEf3LEf3OEf3REf3TEf3VEv3XEv3aEv3cEP3fEP3iEf3mEf3oE/3sEv3vEv3zEf34
Ef37Ef34EP37Ef3/gAAAgAAAgAAAgAAAgAAAEf3yUS0AUS0ACv3uCf3wCf3xSz4ASz4ASz4ASzwA
SzwASzwASzw+Szw+Szw+Szw+Sz0ASz0ASz0ASz0ASz49Sz49Sz49Szw9Szw9Szw9TCsATCsATCsA
TC0ATC0ATSoATSoATS8ATS8ATl4ATioqIA0sIQ0pIg0mIw0jIA0cIQ0ZIg0WIw0TAAICA3SkAseN
AA4CB+FCWcUCt0RJ0g8FRURJ1A7/xQZdTElT1AcbUlXOB+5LSUzMBj5TQVbFBAxMT0HEA3RSRU5B
TcUEiVBBQ8sCTE1FzQNTQ0jEA1JDSNgAAgIDG6QJrI0ADgIJtUNPTtQCXURJ0gl50QnxTElT1Aqe
UFJJTtQLEFNUQVTFCpBUUk/OCopUUk9GxgqDREXHCn5SQcQKeUxF1AlZU1RF0AsLQlJFQcsACAIP
d8wPdOwSesQSd+QOsqsOr60OrI0Ow6AABAIQG9MQG8MRo9ISVdEOUmVhZPlXaGF0vyBmcmXlUHJv
Z3Jh7VBST0NFRFVSxQ0KICBOYW1lICAgICAgUHJvYy1TaXplICBEYXRhLVNpeuVSZXdyaXRlPzog
DkJSRUFLOqBv60S6RbpCuqZjH4vXNQg0QwY0OzRAM8kBAE9f7cMRo+Qi+TUGM4TdAEyX2d2A3YKL
At1G3URMHwTdBDQQHwFPp4BcJvsfEN0I3UofMJMA3QLGAdcuhgMQP49MgRAl+IYCED+Cl74wjJ8Q
PwkwjfgvNBCeADCIGzGN+DGGfqeA7KHj5O2B7KQm8jJijR81IDCN+RqfnuakwQ0nWjCMETQgjR0X
Bz4kNxcCaiAynSQANSCNCZ4E7ITdLxcFVjCMQjVAjSU0QA803ADTApMIkwrdDDNi30bfRDLp/wJu
2P4Q3rc1Bt23FgUe3Lc0BhDft+xir2IfBTCN98qNJDCN97uNHo25MI3+po0WMI3++TGN/cQPhI0N
JMeNAiDDMI3+kxYJnTQwDzUXCaKNupa9JwUQP48PvRcCRSQOwdMmKMxiee2kzGUN7SKuYoaAjRUm
DRcBvycRMAOGII0IJwnshDJkboudHgRDNbAXAXQmHzCk3AjTCkyTADQGFw4rJRkQo+ElFhA/ByUF
gwAB3QIXBHfcAo13FgkuMmJDOTCkFwQMMI3+KhcJGRCeBCBANDCGIG0GJwKGLRcKGIYgnC8mAoYq
FwoN7AQwixcJ7cwRAo0uzBwLjSnsC8MAQBCTDCUFhj8XCe2NrjUwDTUmBK6hJrzcDI0XMI39wBcI
xxYDoDQExhAXCfk1BK5i7IU0NjQGMYwsji8ANQYwiQEAo6Qk+OOhNAbspB8QJw4QgzAAJ+MXCZ+O
LwEg3hcJlzJiNbYnEAPoAGQACgABAAAXAJMzpF9cpqCBDSb5Tx8CMI34h4YBXxA/AyVwNAIQPwSh
5Cb5MmFdJmI5hoEgAoaEMKQQP4YlVDmNaBcFOSVSNBCuhG0GJkqNTCcDUzWQjXcn+TQgFwUfJQSs
YiYsrmIXD+81EBCeSqaAp6Aq+hCfq67x7AQxi+aIGJamp4gYTxcPUNNe3V4WDy3GLBcIDxb+A8Yr
IPbmoMEsJwbBICcCMT85jSMmDhCeLycF7CQxqzkxjfy+OcYrIAjGIDQEjcc1BMHTJ8kgxJ0eAjCk
hgEQP4Ql7pe9jVuNaCbajeon1jQgFwSSJQgQruQxPxcDshCu5BcEERcPWjUQFwd51jUmu40wJbeW
DIECJa+NNScMEJ6A3GDdXBcLAyDinoA0MKaAgQ0m+p+An4KNMjUwn4CfgiCplr2egBCOAQAQP4sQ
noA5jYQwjfwypoCooITfJgVtHyr0TzkXAS3eRiAknSECEK6kbSYQJgMIpqgXRhAlAwDsLTGr7D1Y
SUwQkwwQIgPxEK7DJtrMBgcXAeIQnkbfRhYA6TQgFw65D9mNwAzZnmIxhNwA0wIfA+wdJ3I0QDQG
MAHshDYGb4BvgKaAKvw1BoMAASbpEJ5eIA3spJ5iMIvsARCvAe2hFxAJJO41QJ5i7B0xhDNeNEZP
7gEnHTQQHyCTYiAE7cQzhK7EJvjtxDUQpoSnoO74Au+hMAPmgIGgJgLnoF0q9TVGgwABJsaeL+wC
NAYxIx8gky/tAuzkowLt5NMM3QzcCqPh3QrTCN1KxiLnBsaA54gXMz3M///txKdCxgeohVoq+6cI
EK4CMT0QPxdjwGPAY8AQrgKGAhA/iobAp4gXECUBPTUgrqMQJv8RFgDOjRimpIENJg+eRq6Y/uwE
MIsXBtQXBugwpDneRt9EF/3vJyDBKiYhngTshCcEHxAwAu3DJvTfRKakgQ0nAjEhEJ+CORf9/CYO
EJ+CF/3TFwKgJAsW/bYXApgl+BCfgq/DEJ6CF/2qJgUX/dcm6U9fIMANDBAnAnWGgJeEjYMgBI2Z
MKSfXI1VEJ5G30YgODQgEK60EJ8v7CnTL91e7C/TL91g7C3TL91ibSYmGDCMCRf7ZxcDshb7Vw2E
Kwiu9BcNCxf+EzUgrqMmxI0CIOc0BIYCED+Plr4QP4I1hBf9McENJ06fgswCCzRWhgIQP4/s5BA/
gyQ5wdomOOzkrmIQP4QlLzCN+hgQjgAKlr4QP4xPMOMQjgACED+LNQaIWYTfJqjMAgKOAAAzhBA/
jiUDNeY5jZoW/M80BoYBl33cgN2CNYYX/PwmEzQgF/zQruSmoKeAKvqGDaeENSAXAbYQJfyqroSf
L6YGJw6ED4ECJnsgDJ0eAJ0hAKaIF0YlbY3yEJ5K5qTBPSdiEJ9eEJ9cnqufYJ9K3Aw0Jo3aNSbd
DBCfSp4vpogXRiVBMukBAtwA0wIfAt1G3UTOAADfMd+zDLQPNtxKngw0FjCMFhf6Sp5KjQkX/2Ge
L40FIAydJASdJAI1Ft1KnwwW+iTGMxb8Fo0gXxA/Bhf8SScTFwDzJQ7eRk9fNhZMlzWNFw81OVPG
KzkQnoKGKqeklzUX/fwPLw8w3kbfRCA+roTmBicVwSImBuaIF1grCzRAM4QQPwI1QCAeDTUmH67E
FwDrEK6E3AqjIt0K7CLTDN0M3EqjIt1KzP//7dSuwya+ngQfEuyBEIP//yf47aEm9BCjpCb3OY1v
JQE5NFAfEMH+J1+eDIwA/yVYMIjk3krG/1xvxcEYJvlcMB8nRWzIGKagp8Uq8lyfDE/tyBXtSe1P
7/Q0BMMAA+1C7U3TCt0KzIfN7cTMABntRMwAge1GzAAW7Us1BDDLxgOngO2Bn0o10MYgFvsVNGCe
BBCu5O6BJxXsRDPLpqCowITfJu1PbV8q8zAeNcZDIPmN2yUBOTRw5mHB/ifLMKRPED8AJAiuYk8Q
PwElBK9i7/Q18DQw3AjTCh8CroQQr/TsAo0cNDaeBCAOEKNiJQkQo2QiBKPk7R7sgSbuMmY1sDR2
zgAAHxCjZDQW42QnMKaENAIgCKakp4QzQR8hHxDjZRCjaSUC42EfAhCjYybmNQKnhDAhr2IzQR8w
4+Qm0DJkNfY0dpY2gTknPQ2gJnoMoJY1Ji/cs4MAASJMKw0X/XIwjfdgFwMcFwIPMI33YDGN9ogX
+Hkk85Y1JggX+Gkg6p0kDIECJtaN94YDkb4nAxA/j0yBECX0FvgQF/oOJg0wpBcGziQJOY0GXyAC
xgFP3bMINEMGNCAMF/0XCDQENMwAAd2zMmIPoDX2EJ4ZraQ0dhCcRicq1n2egN6CNFTfgBf874Y9
FwK05qTLAcEGJAUwpBcC4RcBmDVU132fgN+CNfYXAXJtiBcrHp5eD3QNNSYWMYQXCumNFB4SnGAl
75xcJgUQnGAl5k85nSEGNHAX/KCeL22IFyt6ruQfIKPkK280FsMAKBCTDBAk/joNhCsnhiCcXCIJ
JwUQnFwjAoYqFwI5nGAkER8Qk16ego27hiCngJ+CFwEkNSYQnGAkMd5KFwikFwCP31wwy59gn0ox
xA2EKw4wpBcFByYHMI3xhBcA9Bf8LBcJUhcBC41LCoMXAN018J4vbYgXKgJDORCegBcEao1QnkoX
BNYnLJ9en1wxhJ6rn2CfSo0Yni+miBdviBdNJhMwjBAX9sieXo0GFva3nSEEnSQINHbeRjc2EJ8K
nwzdSjc2EJ9gn17dXN9G30RPNfY0dt5G3FyeXhCeYDY23EqeDBCeCjY2IOEQnjEwjfVajQ8XAUmu
I41EMIwIEK4nJu8W+4ljYWxsZWQgYvkX+IgnHhf9MiUZroQQnjEQricnD6wjJvdopENmpDCN9Vkg
FkM5jc0wjfUSFwEDni80EDCIGY0ENZCNuRcBKxcBB40HIK+NrRcBHzQ23IKTgCMNHwKegIYCED+M
JAKNAjW2ED8PORCeXBCcYCQ85qTBOiYKMSEXATEXALjmpA2EKxGNTtZ0NASNJzUCl3QfmBcAlOag
KwiNOY0WjUggAxcBvxCcYCXsEJ9cFgCcMmIg9qfiKxqEAycWgQEmBAx0IA5aKgFfgQMnBgp0KgIP
dKbgOTCN8QddKgLAKoYDPTCLpoQ5je0wAYRgJwaBYCYUMSKmHzQC7IQwizUChBiBECdpIC2BICYE
7IRui40GjQCmgCY4ln2BQSUWhgqNLg99DYQrDJZ0iwNIiwbGEI1KTzmNAo02NEaN2yQN3oKGIKFf
JwURk4AmCDXGhg00Rt6Cp8DcgpOATSYEDH3fgjXGhi6N6a6h3GIwizADNBCmhIR/jdltgCr2NZCd
KgLGA55ENCQxPyACNCTsJO2D7CLtg+yk7YMxhDUEIB7mpE8gDjCN7kkgBDCN7j2NhuyhNCAQnkQx
Ou0hxgKNvzWgjQ6moIH/JwiNhoEiJvQg8IYiFv97hiSN+cYUjaAxIjkwje6HF/9Qpj+L+yDlMI3u
Bhf/Qxb/cDCN7Z4xIY3yMSY5MI3umxf/LKakgTonAgx0OSiqMIz7IAQwje5UF/8X5qBaJ+ymoI2p
IPcD76UB7f8C7gIE76SA76cApqA0AoY6jY8wjOMwAqbkpIShgCb2TScRqOSn5OyEMIsX/xGGK23k
Jt01gjRA3kRvwm/CMT/mpCotF/5gH4mmoMWAJvHKgDYGxRgm6cR/NgbFBCYG7KHtQiDbMT8Qr0Lm
oBcGtSDPEJ9cMcRPX+2jNAaXv5ex7MHFCCclxAfRvyITJg7BBiYGDbEnBiAHDbEnAxcAj9e/yoDt
o4YBl7Eg1Q+xxQMnKcUEJiXFECYENxCvo+2jxAONa4G+JgWOVP+vo45LgCACr6NaJvvXvyCmxRAm
BDcQNBA0BoGJJQSBjCOU7KFdKwYnEq6hIOk0Bm9hxRAm7cQH178g067BJw02EO2jIMk1IOagF/2i
7OEnD8UEJvEx5B6JF/2TMqQg7RCeXDXAruQ0EI5OAK9ijk3/r6M5F/T8F/lcEK6EbSYmRzQQFwSc
F/ypEJ5ejUiWNYECJgMXA+4wjfHwMY3xbRfzByTqDTUm5jCM4zQQnoBohGSEFwF3ECXy6BcERKaE
gQ0nExCegCAcQzkwP2iEZ4QXAQQXAMwQn1wXAIswpBcF2hYAro0GJO45nR4KDQwnZQ+gjfWeSqaE
gTomR09fp+IQnlwXA/4QnGAkCewBEKMhIwJs5BCeXuwBFwPlbeAmByQFEJxcJBwQn1wQnGAkFJ5K
7AEQoyEmCzQgFwV+HyCj4SACT18QnlwXA1ieXI0NJgIxhE85xiAX/BRDOaaEgTomAqYDgT05jgAA
EJ5eEJxcJAowARcFRBCcYCXxEJ9cn7VPOY0ujRucXiIHNDAX+6I1MNxgNAYQn2AX+is1Bt1gTzk0
FJ6C5oTBDSYCNZQyZRbx76aggSAn+oEqJgkQn4KeXhCeYDkwP40NJQqeXBCcXCQDHhJPOW/i7ISB
KyYNEJ5gwSomETACn4I1goEtJgls5BCeXiDrMAGmhIEwJQSBOSMFzAABIASNIyUbn4IQnlxt4CcN
EJ5eNAbctaPhJAJPXxcEnE85EJ5cY+A5EJ5GjQ2moIECJwVP7KQmAUM5nSoAXyACxgEycefkpqRv
YYEqJgSnYTEh5qDBICf6H5gQn4IXATbvYhArAgdt5CcJFwEp72QQKwH6gQ0nCKaggQ0QJgHu3kbv
baaip8IQnIIi999G30TsYjPLM0HvZhCeXBCva29qFgC3F/XiEJ9cF/rBEJ6AMSVoamdqDTUmY9yC
o2KeRhcA6CVNhoGnam3kJ0XcguNko2KTgBCDAOYiN56CHhLsYhf30h8go2IfAu5mNBamwKeggf8m
+DE/7OGj5DUQF/e1EJ+C7GQxi+xiJgIxIW1hJqRtaio/EK5o7OQmC65tn0afRDJvFv2qF/ooEK9r
beQnIzCkFwOAFwFZEJ9cEJ6AF/2lEJ9cEK5oFwNrEJxcJhRtYScQEK5oFwNcEK9oEJxgECX/Pxf1
IW1qJg8wjB0X+sgQnkYX+0sX+cwQrmsQn1yubZ9Gn0Qybxb912Nhbid0IGZpbmS6zv//gQ0nCDNB
pqDhPyb0bz9jPzk0BiAQNDCmgIH/JxChoCf2NTAxIRCs5CPrQzWGNTBPNYbMAGSOAAo0FjCkEJ61
poSBKiYIEI4AADABpoSBICf4NCCBDScYF/41JXTtYqaAgQ0nCxf+KCVn7WQrY6aEgQ0mXY107OEQ
nl4XAqYQn1zs5BcA3m/iEJxcJU2NIYwAAC9GDTUmBGzkjRQyZa5iFwDiEJ5e3LUXAnkQn1xPORCe
XK5jT18XAK0QnGAkEW1iJwKvIRcCVh8Q42UfASrlOTJmIAIybxbvKzCMBRf4ySC6UkFOR0WHMmQX
8aNPORf9JBf9EI0DFvw/3Erdqx8gNBCj4TGENHYwqzQQEJ6r3Eqj5CcDF/YF3Kvu5KPhIwUQrmSN
Htyrk0oQrmQxqxCvZKPhNAbTYN1g3UrcDKPk3Qw19p0eBjQ2Maszy8QDJw2moqfCWiD3rqPsozYW
EKxkJvU1thCeXjQGIAMXAbAQnGAkD6akgTom8uzkEKMhIus1hkM1hjR2F/VmroSfL+wJ0y/dXuwP
0y8fAt1g3UrsAqMPNAbcANMCo+QfA91mNQaNlOwNow+DAAPdaNNmwwAD3WLsAqMNwwAD3WQQnl6N
SZ5i7B0nGzQGM4QwA+aAKvyGAsGkJgKGBKfENQaDAAEu5Z5m3Ggwi5/an2bTDN0MD2gPaTX25qAq
AsAqTzCNARrmi1RUVFQXALIQnGAl5zkZFxVGNEkuUD0hVh4cGg+mP4uTpz8xITEhOWo/aj9qPzns
pNNeHwHsHu2haj05pqCBhSYDMSk5X40gMSc5pqCBTyYCMSQ5MSU5pqCB/yb6OeakTzGrOeY/xASG
YDQGhoWnP55i7B3upCANNQaDAAEnKzADbYAq/BGjASbwNAamhITgoWIm5KaEhBgm3qaEhASoYybW
HxCTYu2hMmIyYjldKgLAKjCMZDrmhMQPMI3/UOaFboU0QOag4cAi/DVAJwiN3RCcYCXtQzXWHyE6
/zRWM4z3IO0+P/80VjOM+CDjNFYzjPIg3COFhoeIiYqLjPLz9PX29/j5/zRWM4zpIMNPX43cJQWD
AAEk9zkAAAAAAAAAAAAAAAAAAAAAACIAAGQAIgAAACIAIgAAIpIikiIAAAAAAAAAAAAAAAAAAAAA
AAAAd3cAIpJ3dwAAAAAAAIAAIiIAABEAAAAAAAAAAAAAIqKioqKiIiIiIiIiIiIRIjNVIgAAAAAA
AACwAAAAALAAAAAAAAAAALAAAACwALAAsACwALAAAAAAAAAAAAAAAAAAAAAAALAAAAAAAAAAAACw
AAAAALDAALDAALDA0ACwwNAAsMAAsMAAsMAAsACwALAAAOLi4uLi4uLiNBbm+AQwjAjshTCLr2Q1
lgLcB2wIZghEB/kBagAhA/rZCjy++tkKPrz65Ao8vfrkCj28+uEKPr364Qo9vvpSCDq9+vEFKqr6
OAEoqvo+Atz60wq++tYKvPrdCb365wWr+uoFrfrsBar67gWv+vAF3vpMDLr6Twzb+lAM3fpRDLv6
VAuj+iYBv/o3AaGkAAyK+ksMrPpNDKj6TgypzokMriOQBqIAkQak+j8CjQO6ASYBFgEmAXUCygOs
A6wDrALKA6wDrAOsA8IDugGDAYwBoQOsAaUBxgHQAd8DrAHbA6wB3wHjAd8B7gPbAikDugIpA7oC
VgPbApcCygPbA9sDNAM0AyQC+wMIAxIDEgNzA30D2wPbA9sDgQOBA5kDmQLKlgs0Ap6nhg1ohGSE
oYAm+J6njTncuZOnNASer5+rEJ6nhj0XBhsXAvwXBhWGIJ6Ap4Bq5Cr6zF4N7R+egI0ONQaNB55G
n0SdGwadGwIQjgEAli4QP4w5nRsENRCN+RcBXRcDExCfp56rn6+ND5ajFwXPgT4n9YE/JoYgyxcE
65akgQEmDdajT1hJMI3+/uyLbouBAhAmArk0EJ6rMB+fqzWQFwLtgd0QJgKfjeuGUxcFjxcC3YFN
JhIXAt0mCBcC2CYDFwLTFwQgjSwXAv4n4oFMJh2NIdakJxXBAyYcgUQmDY0TgU8mCRcCroFQJguN
BoFRJ70goRYEcIYYIGYXBUCNSBcCxif2hlUXBTQgShcCVRcCvBYCTI1NgUUmCxcFIBcCUyRHFv9T
hiYgN40qIEYXAooXAiGWo4FGJhGNCpajgUcmw40CIL+NvxYCGYYnIBIXAmmNAo0AFgJFjQmBSCcT
hh8W/puN4iCdjewgTI32gUUmtI1oFv8C3Ks0JhcD6YEeJgkyZI0ygR8nKzk1Jt2rjdOeqzAfNBCB
HycMgSEnCIYhIL6NN4Y6bPSNChcCGyfzNZAXAYMXAcYWAXoQn6eeSp+vn6sPuw+8OY3wDKAXAWWN
GQ+glqOBPxAm/iEWBF8XAVY0EBcB1MYj5/GBTSbZjevcqzQmFwNvzAAFkaQnBNekIAMXAaQ1Jt2r
1qTBBScDFwJyFwMnFwGwJ9Q0AhYDABCfqRcBiCYJEJ+pjR+NrY2HEJ6pgZAmDBcDLBf/eo0MhkuN
Zo1XFwF6J/U5FwF0J/ogVBCfqRcBVScJgUknCRCeqSALgUkmFhcA9iARjTsXBBSBDRAnAL2BXCf4
jTEXAUIn6jkQn6kXASQnshCeqSCzEJ+pFwEXJ+UgxI0FDLwWAQYXAQkmWhcBJBYDkY3zFgCyLAEt
AvcD+AT5gAAXAqeBVCY9jdeN343llqOBTCZuhkqN1m/ijV0wjNehgSL8JhDmH+rk5+SNTIHnJ+mm
4Ca5hg8gDhcA0SZEja4XAK8n9IYcFvz5jWwgKxcDeTEhgDAnIoEBECYA2I0dhjYXAx4gE56rFwNf
TxcDE2yEpqCBDSb1MT8XAi+erZ+rlqM5lqQn+4YMILyGGyC4FwIZje8MvBcAz5ajgVInBoHdJuiG
UxcC2oY5nkRfFwF1jW4XARkk+TkXAw8XAx0l94Y6jSUXAkknBuyEEC4CqoYQILqNAo2sFgHRho6N
5I33ICtPjQSNAiARFgKWjemNkyB2jYWBVCYGjauWoxoEOY3WF/9/Fv9ylqOBUScElqOBSzmN+Sf7
hh0gHV+NRBf/XI00jRaBTSfy1qTBBifWwQQmvBYBA4YSFvwJgc0nEYHqJs+mpBcClCQQgS4nDIbO
xgeNDhf/JhYBUjE/F/x7FgF9nkTtg59EOcyFADQG3KGN8DUGjewX/wQX/v5fgU0nEoGJJi+NPY0r
jcwX/vbMiQAg2Y0vXDQEFwDnF/9wJgvm4MEDJe2GKhb7mY1+F/7KNQQgzQ+8nkTrgRcBxOyBn0QW
AbYNvCcuD7yGDhYBtNajT8FOJyFdKgaNW4UIJhieROyBgU0nSo3jXSb1gTkmAxf7559EQzmEBx+J
nkQgBKaBjXrhASX4IhvBBicXXSbvpoGBTSYGn0SNUiCzgTknVY1bIM+Wo+2Dn0Q5lqOBTif5hiUW
+w6dGxIX+56WozQCjSrm5I3wMIwcNBCEAycqgQInNiI75mLBkidEwZQnQMG+JzEgG43ENQIXARcW
/guWo4FNJ7WGIiC6MmI1AhYBA43tTxf+JRb7UY31F/6FIPKN9yD3jdmN1IFUJ+YW/aeNzlwXANwW
/kWGCiCH3KvdrRcBGBCfuRcA5xAmAJGmpBcBGiQbMI35eYaAFwHLJ9nmhDOMNG7FpqQXAQElJTE/
jTAmEcyPBZejjVmmgFoq+YYGl6Q5zI4CbYQm68yNATABIOTsAd2jIHsxP40FzJECINUXALcwpBCe
RI0JHhIlCKaAgQI5nSoAhhYgHI3VIAKNUqaggQ0nDoEiJvShoCfwMT+G/yA+hikW+fqGMSD5np4X
AUMnCJ+h7ITdoyAmDaAr6Z5iFwEwJgcNoCbeFwCTzIUAjeUfEJNi3aGNB40DlqM5H5g0Fp6rp4Cf
q9yrk0rB/yQDTzWWhg0X+fGdGwaNKzQgxgLXpV+NPSUcMSFcpqCNJiT5gSQmB1yGBJelIAIxP4aA
qj+nP9emNaCmoIEgJ/qBCif2MT85jQwkJYEwJSGBOSMbIBaEf4FBJRWBWiMPgV8nDYFhJQmBeiMD
GgE5HP45nmLsHcMAAe0d1qZPwwADEJ+pjUY0IJalX+2h56CeqaaAp6Aq+jGENZA0RtwMo+QkBYYg
FvkM3QzcZqPk3Wbe2tzao+Td2h8C3GaT2tNojSTcaOPh3WgwxDXANEaNy6Pk3WgzhDAjn2LcZI0I
4+HdZDDENcA0FjDLNBDFAycNpsCnoFog9TcW7aGvoRGj5CX1b+E1loYgNHLuHeYfr2ERgwAAJyAz
XxCuYzCFpoCooCcMoeQnCDAfpoAq/CDfbR8q6hCvYzXyNBbm+AQwjAjshTCLr2Q1lgbbCx8BGQGJ
B4oCAwGsAgcDrQcLB6IHogeiBwsHogeiB6ID1wPVBCcEswTOBOUE9wWPBd4F7AYEBgsGHwYjBicG
RAQuBJ0ETwFNBE8BTQaiB4oG6AcLB4oHigdJB0kHZQboBwsHcwdzB30HmgeKB4oHigeiB6IBRwFH
BwsA3AFNAU0BQAGcAZwgIAYAQ0AoJQBDQ0NDQ0NDBQBDQ0MARQAlAEUABQAhIUcnJyIiImBgYYeK
iYmBhQCAgeDg4ODgawUAbGxsbQAAbQAAbgAAAG4AAABtAABtAAANAAAGAAYABgBEROykDdkmEjQG
MT/cYN2rzAADFwloNQYgAjEiFwNoJBLthB8gk14wAu6E7YQwxCb4IASGS41BMI3+6+agKgXMA9Ug
ClhP7IsQgwPVJRYNxyYSDMc0Bh8gk16DAAHeL+3IFTUGboueL4YBp4gX5qBPMas5EJ5ghjA0Np4v
hgGniBeWhCsg7GSTXjJ7MOSNGIYgp4CGAjDkEI4ABRA/ijJl5uQX9y01to0CH5g0AkRERESNBDUC
hA+LMIE5IwKLB6eAOeakjQUmAjEhOcE/JwLBPjkXCBDWzycEhkyNmzEkhkCXztzBNAZPX93BjUTc
zJNgJzHDAAMQkwwQJAK5NDAXCR7cwTOk7aFvoJ5g7IGTYu2hbEKczCX0HzA1MJNm7QGGJaeENQbd
wTmGgCAChmCXztxgNBbdzI1Q5qDBSyf4wUwnBjE/xgEgBBcAl180JK5j3MztY5/Mk8xYSeNjEJPa
JRUWAlHugW3kJwmmxJfRFwi23dYXAKqsYyXq3MztYzUk5qDBUSewNZYXB1nWzycYhkwX/uMxI+ak
wU0mCjEhjTbmoMFLJ/g53MzDAAoQk9oQJAICnszc0u2BM4RvgDEj5qTBTSYOMSGNDe2BbMTmoMFL
J/SfzDnmoE/BjScCpqDmoDmmoIGFJxuAQJfRgQQmDuakwU8mCDEhjdwxISAfFwgmIBoxPxcG3DEj
1s/BICcFhhgW/mLsAd3Snmbsi93WOeaAJ1Q0BFhYWNfQVFQwhcsENFCW0YEEJQLLAk8QkwwQIgFy
FwfZruQzIswAAe3B7IPtwY1KamQm9pbRgQQjBdzS7cRD3NYlAu3EjTMfIDVQk2btQTJhIBDX0JbR
gQQiBNzWIALc0u1BltGa0JrOp8Q0EDDEFwb5nszvgZ/MNZA0BuYiPSYlpmHmIj1NJh3nIqbk5iM9
TSYT6yIlD+cipmHmIz2rIiUE7SI1hoZJF/2nNYbeyiYIHyCTXt3IIAYfIJNe7cQXBCQXBQzmoMFL
J/QQn8rcyO2hFv3NMT+NLjEhFwQIFwTwl9EXBOuR0ScagQIiEycEhsggAobL1tHBAiIFFwY8IAMX
AKUW/ZWmpIEOECYD1zEhFwPSpj2BhSQI3NKTYu0+hoWLbac9OY0AjXIxITnmoMEeJxQxP43x7KE0
BjEhjQ81BoMAASbzOeagF/1YJxHspI0O7AIkAxCvAu2kbD8xIzmeZjQGIAnshIR/EKPkJxswHJza
JPHcDIMABCUT3Qzs5IqA7YRPX+0Cn9qmhEk1hoYglzYX/LsXBsgW9AwXA0YXBC6BAicHJbeGRxb8
pIbIFgWIFwF8piOBOicFhhAWAWo0IDEkjYgfIJNe7fE5zBACFwGM7gEQrwExIhf8vh8gk17txDnM
EAEXAXUxIR8gk17tmAEWAY0XBMUXBGWBYCYKltGBAScQgQInDIZGF/xCzP//3dIgDNbQJvCLgKek
7AHtIZ5EMBmfRJbRp4Tc0pNi7QFPX+0FMSSNOY0a7QOmpIFHJgSNEO0FMSEQr4OGE6eCn0QxIznc
wTQG7SGeRKaEMI0FmOaGT9PB3cExI40EnkQ1hhcCbxcDV6HEJ9iBAiUIECb/I4bIIAKGyxYErDE/
zBMLFwDJ7CIQowQnB4ZGF/uvIC/TYh4BrgEeAe0ipgOEAqch7AbtJOwI7SYnAmwh7gEfIJNewwAB
7cQzQx8wk17tKDErFwCrMAefRDkzPzRAjU41Bu2khhUgP8wVA41vrgHshJNe7aQxIx8gk17thBYA
gIYXF/uZIEuNJYYXMT/GA41L7AGTXu0hMSQgZYYZIOOGGSDojQmGG40pMSMW+2oXAbEXApmBAycF
hkcX+xExITnMGwONFzOkMSMX/p3vg4YcIAWeRBCvg6eCn0Q5NAKeRCACMAOcRiQKpoSBHCf0oeQn
DDJjhkUX+tUxpRb7GjWCnkQgD6aEgRwmDx8gk17tmAEwA5xGJe0gAjADn0Q5MT8XAxiWzycZgaAn
IoFgJQqW0CYGltGBBCcUhkwX+pAgDYagp4Tcxe0BwwAC3cUxI+agwU0mDhf9KxcB8uagwUsn9DEh
OY1LMT/BkCYFFwCbMSEX/Q8XAdaBBSUFhk0X+k6moIFLJ+s5jSjBSSYEjXvmoMFLJ/rBUSf2F/qF
JyYxPxcAvxcBp4EFJeWGRxf6HyDe5qDBVCYNF/1f5qDBSyf6wVEn9jkxIRf8uRcBgIEBJwMX/VEx
IY0ypqCBSiYCMSI5jR6NfRcBZYFCIzIW/TaNEBf8jxcBViAljQbBSyf6IB0xIRb8n40CIBSNVhcB
PoEEJ80W/Q/moME6ECf8rRb598GWJAUXATIgOMHyECT5mcCWMI34xjrmhBAn+YzEHycGM4xbWK3F
5oTE4CcQT1lJWUlZSYEHJgUXAnIgBRcA2DEh5qQruzmNA1wgAsbIFwDcgQIlDScEjUcgBR+YFwI3
hgE5jQNcIALGyxcAwIECJw0lBI0rIAUfmBcCG4YCOSAcIMkgwiDhINogMCAYIEIgPiBJIEwgdiBy
IFUgSRb5CYZDFvkJjR00Ao0ZoeAnDobLJAFMFwHghgIgBo0HgQImAmykOY1ngQIjBI3UhgI5jQCN
WoEEJwSNx4YEORf/bSDwF/9jIOuGA40TJgTGAyAIhgSNCSavxgLrpOekOd5EocAmB6HAJgPfRF85
jQCNHoEDJwSNi4YDOU0mAUzeRIEFJgbc1O3DhgWnwt9EOd5EpsCBBSYCM0LfRDnBhRAl+GnBiSVC
wI0QJQCVM4wDWG7FIBAgECAUIBggCiAeICUgGiAhMT8xI4YBILIxJoYCIKzmoMH/JvqGBCCiF/rz
ja6GAY2ZMSE5FwCSjTOBYCcLgYAnB4YSF/gWIB3GhRcAl+akwYUmEtbPwWAmDIEFJAiLgKek7AHt
ITEjltEW/1uWzyYcxmCX0NfPhmCa0aeEhAeBBCYFzAAg7QEXAOuWzzmNOsaJjVEX/0WBBScFzv//
IALuXjRAjcA1QBGD//8nF+ZC19bc0pNiM0MQo8EnJwrWJveGFCAChkIW95PsIdNi3dKe0qaEhOCX
z6aEhBiX0KaEhAeX0Tk0BOak4OAmDpbQJzTM///d1IYFl9E5WFhY0dAnBYZBF/dWhsiX2Bf+zoEC
JQ0nB4ZHF/dEIASW2I0nDNjACCbmltGBBSYa7AHTZh8D1tAnCFRUywTsxSAC7ELTZt3UltE5NBSe
DIwAEBAj+kqeYKeAn6tfjQg1lNxg3avGAU+dGxQASQBcAGAAagBmAHIAcgB2NHAxjOvmhMTgwWAn
CsFAJwbBgCYiMSjmhMQYJwTsJiAU5oTEB8EEJQoiBOwiIAbsJCAC7KStqzXwpoSEBzEBjVY0BtzB
7aTj4d3BOY0tIPGNKdNmHwHshCDnjRYg4zEB3MPtpMMABN3DOY0PIPKNAiDu7AHTZh8C7CI5zAAE
jQ+uZOwB7SIfIJNm7QHsIjmdHggBAgUBIDQQMIz25oZPNZABAgMHCAk3OD4//8wAFt3BX93D3cWX
x93I3cqeL6eIF+2IFRCeXiAlNCAX9dg1ENbZJhqmhDOMyKHAJREm+jQQHyCj4TGE3krfqxf+/55g
b4QQnGAl0p5mIBymhCoYhH+nhBCuAu6k7ITtpGo/hkoX9dQxxCbvMByc2iTe3GaT2tMM3QyeRCAX
nR4GEK4BhkUX9bOmhIETJgIwBzADn0ScRiXo3mYQnmDcZNNojdqeL9zI7YgT3MHtiBHTxd3F7Qvm
iBhPwwAZ7QnTYJNe7Q/TaMMAA+0NgwAD02TtAtMv3UqTCN0K3C/jDd1i3C/jD91m3mIgWjDEF/3B
ls+BYCUqgaAmCOwB08HtASA9gYAmGtbQJgqW0YEEJAQwQSAG7EHTZh8B7ITTxe2EltGBBSYZ1tAn
BlRUywQgAsYCT+NBnmYxi+yk7IvtpDNDpsAq/BGTSiWhOTQW5vgEMIwI7IUwi69kNZYJyACvCSYH
uwGCCCgIMggDCAMIAwgDCAMDkwCMCBoIJAOkCA4IEgPKAXQC5wOGAYIBkgGZAqYBpQGcAZIBdAGc
AXQBkgGcAZID4wepCAoBkggKA6oIRgmsBJ8GCAcuBzsEOQRCBHAFegaTBsgGzwb7BwgHIQdRB28H
7gfxB/wH/AFdAXIBcggACAoBcQFxAwsDGgMpAwsDQghBnRsMU1RPUCBFbmNvdW50ZXJlZAr/pogX
hQEnBMYzIBwfQIMBABCTgCQExjkgDtwMowslBhCDAQAkBcYgFgbi3QwfIKMLHgMQ70XtR69DzAAB
3UKnQafIE+/IFI0s7IgTJwLTXt057AsxyzQg7IgRMctPXyAC7aEQrOQl+TJini/cXuOIFR8BID+f
L98x7A3TL91i7A/TL91m3WDsCdMv3V7syBTdRt1EOZ9cljQnFyoJhH+XNBcCY5Y0RiQJMYQXBqsP
dI0IjSCcYCXdIA2dGxbmhBcEnycDFwShFwa63jEQ7kXuRzkwAuaAKgLLQFhP3g7sy27LnRZtIicK
MAPmhME7JuEwAeyE014fATkwATmdFm0iJ/AwAzkxjG/mgOal3jFupeyEMcsgF+yEMcvsBKbLKg0g
K+yEMcvspMMAAe2k7AIwBuzLEKOkLLowAznshDHL7ATsyzQC46TtpG3gKuDsAjAG7MsQo6QvmjAD
ORCeRl+NUCA+EJ5GX41I7ATDAATeMabLRCQsIHarxAhRlZvg6BCeRl+NLDE6zAGA7SFPX+0jpyUX
CzTsIe3E7CPtQqYlp0TGAo0MMAYXD7IQL/9EMAM57IXTMR8DMTqGAubE7aTsQe0i7EPtJDkQnkZf
jePf0sYEjd2mRJfRFwru3tLsIe3E7CPtQqYlp0QE0SS0xgKNwDAGFw9mECz++DADOdY0xQEn+Z0b
HOaAwYInI41sjRLmH8FHJgKNChf+1zGN/1wW/ubsgdMxNAadFuwh7fE5jViNCuYfwUcm340CINvs
gdMxNAadFiBMnRaBBCUENEDePjRCMAGdFjUCSDOMAm7GIBQgISAuIA4gTSBq7ITTMTQGMAOdFuYi
5/E57ITTMTQGMAOdFuwh7fE57ITTMTQGMAOdFjVA7CHtxOwj7UKmJadEOeyE02YfA+zE0zE0BuxC
NAYwA50WNUZdJgFKlz4QriEQn0imoKfAgf8nB1om9Qo+KvFPOTVGEKMjIwLsIxCuIR4jnR4GnRbs
ITQGnRbmIufxORcCcpYul38wjfzxFwFtFuiGFwJhnRsY7IQwAxCeMe6oFBGTSiIFxjUWA++vw++o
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
Ah4BRFYeAUZWChQm9DmNBiUBOZ0kBjQQpiIqBKYoKwxPX+0n7SmnKzEmNZCmIasnKAcq7FPGMjWQ
pyfmK+glxAHnpKYrhP6nK+YlxP7nJT2n4m/ib+KmK+YkPeNh7WEkAmzkpirmJT3jYe1hJAJs5K7k
r2Fv5KYr5iM942HtYSQCbOSmKuYkPeNh7WEkAmzkpinmJT3jYe1hJAJs5OZiruSvYW/kpivmIj3j
Ye1hJAJs5KYq5iM942HtYSQCbOSmKeYkPeNh7WEkAmzkpijmJT3jYe1hJAJs5OZiruSvYW/k5yum
KuYiPeNh7WEkAmzkpinmIz3jYe1hJAJs5KYo5iQ942HtYSQCbOTmYq7kr2Fv5OcqpinmIj3jYe1h
JAJs5KYo5iM942HtYSQCbOSmKOYiPePkKwxoK2kqaWJZSWonKRntKKZi5irDAAEkE2wpJhFsKCYN
ZihsJygHMmMW/tHE/uqk7SoxJjJjXzWQjQYlATmdJAZTxi1tIif1NBBtKBAn/pumJ6AhECn+pacn
hiHmJegrxAHtpGQiZiNmJGYl7CiuKkRWHgFGVm8rIAIeAaMkHgEkA4MAAaMiJy8rKRoBaqQndGkr
aSppKWkoHgFYSR4BWUkk1x4B4yQeASQDwwAB4yInBirXHP4g1TCEJs/mpFrAEC0XwAgtCOekpivG
gCApywjnpMyAAK4qICDLCC0K56SuKaYrxoAgEssH56SuKOwqGgFZSR4BWUkeARz+aqQq8h4BTSAE
rirsKCsOHgFZSR4BWUlqJxAp/dIeAcMAAR4BJAzDAAEkB0ZsJxAp/c/tKB8QxP7qIe0qbCcQKf2/
MSZfNZA0EOwnJ/WuISYPMSbMAYDtIW8jbyRvJTWQ7SGvJ+wpriPtI68ppivmJacl5ys1EBcEOBf9
YRYE6uyB0zEfA+bETzE67SGGA6ekOeYo5CIgCuYo6iIgBOYo6CIxJu0hOWMiOTQwriEQricQn0im
oKGAJgSB/yb2TGwfoR81sI3jJU4gUI3dI0ggSo3XJ0IgRI3RJjwgPo3LJDYgOI3FIjAgMuwnoyEt
KCAq7CejIS8gICLsJ6MhJhggGuwnoyEnECAS7CejISwIIArsJ6MhLwTG/yABX08xJu0hhgOnpDnm
KOEiJ+sg7eYo4SIm4yDljSIt3SDfjRwv1yDZjRYm0SDTjRAnyyDNjQosxSDHjQQuvyDBNCAc8KYo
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
"""


if __name__ == "__main__":
    main()
