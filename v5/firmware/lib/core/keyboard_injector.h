#ifndef KEYBOARD_INJECTOR_H_
#define KEYBOARD_INJECTOR_H_

#include <string>
#include "console.h"
#include "rtc.h"
#include "cobs_tx.h"
#include "hardware/sync.h"

namespace keyboard_injector {

struct KeystrokeAction {
    uint16_t wait_ticks;  // Number of 20ms ticks to hold this state
    int8_t target_col;    // -1 for no key (all keys up)
    int8_t target_row;
    bool needs_shift;
    bool needs_clear;
    bool needs_ctrl;
    bool needs_alt;
};

// True when driving a CoCo 3 guest (enables CTRL on PB4/PA6, ALT on PB3/PA6, F1 on PB5/PA6, F2 on PB6/PA6).
inline volatile bool coco3_mode = false;

#define MAX_SCRIPT_ACTIONS 256
#define TYPING_DOWN_MS 100  // 0.1s key down (5 ticks @ 20ms = 5 CPS)
#define TYPING_UP_MS   100  // 0.1s key up between keystrokes (5 ticks @ 20ms)
#define TYPING_DOWN_TICKS (TYPING_DOWN_MS / 20)  // 5 ticks
#define TYPING_UP_TICKS   (TYPING_UP_MS / 20)    // 5 ticks
#define PAUSE_TICKS (1000 / 20)  // ~ always 1 second = 50 ticks

// Pre-compiled key_script array (filled by background)
inline KeystrokeAction key_script[MAX_SCRIPT_ACTIONS];
inline size_t script_len = 0;
inline size_t script_pc = 0;
inline uint32_t next_transition_tick = 0;

inline std::string queued_string = "";

// ---- Foreground-visible state ----
// The foreground loop checks 'active' and indexes 'probe_table[active_table_idx][pia0_ff02]'.
// 'active' is set true when injection starts, false when done.
volatile inline bool active = false;

// Double-buffered 256-entry lookup table mapping probe byte ($FF02) -> sense byte ($FF00).
// Pre-calculates the response for all possible 256 probe combinations.
volatile inline uint8_t probe_table[2][256];
volatile inline uint8_t active_table_idx = 0;

// ---- End foreground state ----

inline void update_probe_table_for_action(const KeystrokeAction& act) {
    uint8_t next_idx = 1 - active_table_idx;
    byte col_resp[8] = {0x7F, 0x7F, 0x7F, 0x7F, 0x7F, 0x7F, 0x7F, 0x7F};

    if (act.target_col >= 0) {
        col_resp[act.target_col] &= ~(1 << act.target_row);
        if (act.needs_shift) {
            col_resp[7] &= ~(1 << 6);  // PB7, PA6 = SHIFT
        }
        if (act.needs_clear) {
            col_resp[1] &= ~(1 << 6);  // PB1, PA6 = CLEAR
        }
        if (act.needs_ctrl) {
            col_resp[4] &= ~(1 << 6);  // PB4, PA6 = CoCo 3 CTRL
        }
        if (act.needs_alt) {
            col_resp[3] &= ~(1 << 6);  // PB3, PA6 = CoCo 3 ALT
        }
    }

    // For any probe written to $FF02:
    // Bits that are 0 indicate selected column(s).
    for (int probe = 0; probe < 256; probe++) {
        byte sense = 0x7F;
        for (int col = 0; col < 8; col++) {
            if ((probe & (1 << col)) == 0) {
                sense &= col_resp[col];
            }
        }
        probe_table[next_idx][probe] = sense;
    }

    __dmb();
    active_table_idx = next_idx;
}

// Virtual CoCo 3 key codes (134..151; 128..133 are existing arrow/page keys; 160..254 are 0x80|ascii for Alt+<key>):
enum Coco3VirtualKey : unsigned char {
    VK_COCO3_F1          = 134,  // PB5, PA6
    VK_COCO3_F2          = 135,  // PB6, PA6
    VK_COCO3_SHIFT_F1    = 136,  // Shift+F1 (OS-9 F3)
    VK_COCO3_SHIFT_F2    = 137,  // Shift+F2 (OS-9 F4)
    VK_COCO3_CTRL_F1     = 138,  // Ctrl+F1  (OS-9 F5)
    VK_COCO3_CTRL_F2     = 139,  // Ctrl+F2  (OS-9 F6)
    VK_COCO3_ALT_F1      = 140,  // Alt+F1
    VK_COCO3_ALT_F2      = 141,  // Alt+F2
    VK_COCO3_SHIFT_CLEAR = 142,  // Shift+CLEAR (previous window in Multi-Vue)
    VK_COCO3_CTRL_CLEAR  = 143,  // Ctrl+CLEAR
    VK_COCO3_CTRL_BREAK  = 144,  // Ctrl+BREAK  (ASCII 0x1B ESC in CoCo 3 VTIO)
    VK_COCO3_CTRL_UP     = 145,  // Ctrl+Up
    VK_COCO3_CTRL_DOWN   = 146,  // Ctrl+Down
    VK_COCO3_CTRL_LEFT   = 147,  // Ctrl+Left
    VK_COCO3_CTRL_RIGHT  = 148,  // Ctrl+Right
    VK_COCO3_CAPSLOCK    = 149,  // Shift+0     (CapsLock toggle)
    VK_COCO3_CTRL_0      = 150,  // Ctrl+0
    VK_COCO3_CTRL_L      = 151,  // Ctrl+L      (distinct from 12 = CLEAR)
};

inline void lookup_char(char raw_c, int8_t* col_out, int8_t* row_out,
                        bool* shift_out, bool* clear_out,
                        bool* ctrl_out = nullptr, bool* alt_out = nullptr) {
    *col_out = -1;
    *row_out = -1;
    *shift_out = false;
    *clear_out = false;
    bool dummy_ctrl = false, dummy_alt = false;
    if (!ctrl_out) ctrl_out = &dummy_ctrl;
    if (!alt_out)  alt_out  = &dummy_alt;
    *ctrl_out = false;
    *alt_out  = false;

    unsigned char uc = (unsigned char)raw_c;
    if (uc == 0) return;
    if (uc == '\n') uc = '\r';

    if (coco3_mode) {
        // Alt + printable ASCII (encoded as 0x80 | ascii in 0xA0..0xFE):
        if (uc >= 0xA0u && uc <= 0xFEu) {
            *alt_out = true;
            uc &= 0x7Fu;
        }
        switch (uc) {
            case VK_COCO3_F1:          *col_out = 5; *row_out = 6; return;
            case VK_COCO3_F2:          *col_out = 6; *row_out = 6; return;
            case VK_COCO3_SHIFT_F1:    *col_out = 5; *row_out = 6; *shift_out = true; return;
            case VK_COCO3_SHIFT_F2:    *col_out = 6; *row_out = 6; *shift_out = true; return;
            case VK_COCO3_CTRL_F1:     *col_out = 5; *row_out = 6; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_F2:     *col_out = 6; *row_out = 6; *ctrl_out = true;  return;
            case VK_COCO3_ALT_F1:      *col_out = 5; *row_out = 6; *alt_out = true;   return;
            case VK_COCO3_ALT_F2:      *col_out = 6; *row_out = 6; *alt_out = true;   return;
            case VK_COCO3_SHIFT_CLEAR: *col_out = 1; *row_out = 6; *shift_out = true; return;
            case VK_COCO3_CTRL_CLEAR:  *col_out = 1; *row_out = 6; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_BREAK:  *col_out = 2; *row_out = 6; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_UP:     *col_out = 3; *row_out = 3; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_DOWN:   *col_out = 4; *row_out = 3; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_LEFT:   *col_out = 5; *row_out = 3; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_RIGHT:  *col_out = 6; *row_out = 3; *ctrl_out = true;  return;
            case VK_COCO3_CAPSLOCK:    *col_out = 0; *row_out = 4; *shift_out = true; return;
            case VK_COCO3_CTRL_0:      *col_out = 0; *row_out = 4; *ctrl_out = true;  return;
            case VK_COCO3_CTRL_L:      *col_out = 4; *row_out = 1; *ctrl_out = true;  return;
            // CoCo 3 NitrOS-9 VTIO / BASIC CTRL- & SHIFT-chorded ASCII punctuation:
            case '`':  *col_out = 0; *row_out = 0; *shift_out = true; return; // Shift + @
            case '|':  *col_out = 1; *row_out = 4; *ctrl_out = true;  return; // Ctrl + 1
            case '~':  *col_out = 3; *row_out = 4; *ctrl_out = true;  return; // Ctrl + 3
            case '^':  *col_out = 7; *row_out = 4; *ctrl_out = true;  return; // Ctrl + 7
            case '[':  *col_out = 0; *row_out = 5; *ctrl_out = true;  return; // Ctrl + 8
            case ']':  *col_out = 1; *row_out = 5; *ctrl_out = true;  return; // Ctrl + 9
            case '{':  *col_out = 4; *row_out = 5; *ctrl_out = true;  return; // Ctrl + ,
            case '_':  *col_out = 5; *row_out = 5; *ctrl_out = true;  return; // Ctrl + - (avoids Shift+0 CapsLock!)
            case '}':  *col_out = 6; *row_out = 5; *ctrl_out = true;  return; // Ctrl + .
            case '\\': *col_out = 7; *row_out = 5; *ctrl_out = true;  return; // Ctrl + /
            case 0x1Cu: *col_out = 7; *row_out = 5; *ctrl_out = true; return;
            case 0x1Du: *col_out = 4; *row_out = 4; *ctrl_out = true; return; // Ctrl + 4
            case 0x1Eu: *col_out = 5; *row_out = 4; *ctrl_out = true; return; // Ctrl + 5
            case 0x1Fu: *col_out = 6; *row_out = 4; *ctrl_out = true; return; // Ctrl + 6
            default: break;
        }
        // Ctrl+A..Ctrl+Z (0x01..0x1A, excluding 8=BS/Left, 9=Tab/Right, 12=CLEAR, 13=Enter):
        if (uc >= 1u && uc <= 26u && uc != 8u && uc != 9u && uc != 12u && uc != 13u) {
            unsigned char letter = (unsigned char)('a' + (uc - 1u));
            for (int col = 0; col < 8; ++col) {
                for (int row = 0; row < 7; ++row) {
                    if (console::unshifted_map[col][row] == letter) {
                        *col_out = (int8_t)col;
                        *row_out = (int8_t)row;
                        *ctrl_out = true;
                        return;
                    }
                }
            }
        }
    }

    for (int col = 0; col < 8; ++col)
        for (int row = 0; row < 7; ++row)
            if (console::unshifted_map[col][row] == uc) {
                *col_out = col;
                *row_out = row;
                return;
            }
    for (int col = 0; col < 8; ++col)
        for (int row = 0; row < 7; ++row)
            if (console::shifted_map[col][row] == uc) {
                *col_out = col;
                *row_out = row;
                *shift_out = true;
                return;
            }
}

inline uint16_t g_down_ticks = TYPING_DOWN_TICKS;
inline uint16_t g_up_ticks = TYPING_UP_TICKS;
inline uint16_t g_initial_delay_ticks = 0;

inline void start_if_queued();

inline void set_initial_delay_ms(uint32_t ms) {
    uint32_t ticks = (ms + 19u) / 20u;
    if (ticks > 60000u) ticks = 60000u;
    g_initial_delay_ticks = (uint16_t)ticks;
}

inline void queue_string(const std::string& str, uint16_t down_ticks = TYPING_DOWN_TICKS, uint16_t up_ticks = TYPING_UP_TICKS) {
    queued_string += str;
    g_down_ticks = (down_ticks > 0) ? down_ticks : 1;
    g_up_ticks = (up_ticks > 0) ? up_ticks : 1;
    start_if_queued();
}

inline void queue_char(char c, uint16_t down_ticks = TYPING_DOWN_TICKS, uint16_t up_ticks = TYPING_UP_TICKS) {
    static char last_c = 0;
    if (c == '\n' && last_c == '\r') {
        last_c = c;
        return;
    }
    last_c = c;
    queued_string += c;
    g_down_ticks = (down_ticks > 0) ? down_ticks : 1;
    g_up_ticks = (up_ticks > 0) ? up_ticks : 1;
    start_if_queued();
}

inline void start_if_queued() {
    if (active) return;
    if (queued_string.empty()) return;

    script_len = 0;
    if (g_initial_delay_ticks > 0) {
        key_script[script_len++] = {g_initial_delay_ticks, -1, -1, false, false, false, false};
        g_initial_delay_ticks = 0;
    }
    size_t consumed = 0;
    for (char c : queued_string) {
        if (script_len + 2 > MAX_SCRIPT_ACTIONS) break;
        consumed++;

        if (!coco3_mode && c == '~') {
            key_script[script_len++] = {PAUSE_TICKS, -1, -1, false, false, false, false};
        } else {
            int8_t c_col, c_row;
            bool c_shift, c_clear, c_ctrl, c_alt;
            lookup_char(c, &c_col, &c_row, &c_shift, &c_clear, &c_ctrl, &c_alt);
            key_script[script_len++] = {g_down_ticks, c_col, c_row, c_shift, c_clear, c_ctrl, c_alt};
            key_script[script_len++] = {g_up_ticks, -1, -1, false, false, false, false};
        }
    }

    queued_string.erase(0, consumed);
    script_pc = 0;

    uint32_t current_ticks = (uint32_t)g_sys_time.ticks_20ms;
    if (script_len > 0) {
        next_transition_tick = current_ticks + key_script[0].wait_ticks;
        update_probe_table_for_action(key_script[0]);
        active = true;
    }
}

// Called periodically from background to advance the key_script based on ticks.
inline void tick() {
    if (!active) return;

    uint32_t current_ticks = (uint32_t)g_sys_time.ticks_20ms;
    if ((int32_t)(current_ticks - next_transition_tick) >= 0) {
        script_pc++;
        if (script_pc >= script_len) {
            active = false;
            start_if_queued();
            return;
        }
        update_probe_table_for_action(key_script[script_pc]);
        next_transition_tick = current_ticks + key_script[script_pc].wait_ticks;
    }
}

}  // namespace keyboard_injector

#endif  // KEYBOARD_INJECTOR_H_
