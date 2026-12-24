#ifndef V5_LIB_CORE_CONFIG_H_
#define V5_LIB_CORE_CONFIG_H_

#include <stdint.h>
#include <string.h>

// Bus cycle tracing mode streamed over USB from Core 1 -> Core 0 -> tether.
// Tcl & CLI names: trace { none=0, mirror=1, write(s)=2, all=3, [future: allplus=4] }.
enum TraceMode : uint8_t {
    TRACE_NONE               = 0,  // none: stream no bus cycles
    TRACE_MIRROR_SCREEN      = 1,  // mirror: video/MMU/SAM/palette regs + active framebuffer writes (zero HALT#)
    TRACE_WRITES             = 2,  // write(s): stream all CPU write cycles
    TRACE_READS_WRITES       = 3,  // all: reads & writes (may omit known idle cycles from LIC/FIC or heuristics)
    TRACE_READS_WRITES_IDLES = 4,  // allplus (future): reads, writes & every idle cycle for exact routine timing
};

static inline bool TraceModeEqNoCase(const char* a, const char* b) {
    if (!a || !b) return false;
    while (*a && *b) {
        char ca = *a++;
        char cb = *b++;
        if (ca >= 'A' && ca <= 'Z') ca = (char)(ca - 'A' + 'a');
        if (cb >= 'A' && cb <= 'Z') cb = (char)(cb - 'A' + 'a');
        if (ca != cb) return false;
    }
    return *a == '\0' && *b == '\0';
}

static inline bool ParseTraceMode(const char* s, TraceMode* out) {
    if (!s || !s[0] || !out) return false;
    if (strcmp(s, "0") == 0 || TraceModeEqNoCase(s, "none")) {
        *out = TRACE_NONE;
        return true;
    }
    if (strcmp(s, "1") == 0 || TraceModeEqNoCase(s, "mirror") || TraceModeEqNoCase(s, "mirror_screen")) {
        *out = TRACE_MIRROR_SCREEN;
        return true;
    }
    if (strcmp(s, "2") == 0 || TraceModeEqNoCase(s, "write") || TraceModeEqNoCase(s, "writes")) {
        *out = TRACE_WRITES;
        return true;
    }
    if (strcmp(s, "3") == 0 || TraceModeEqNoCase(s, "all") || TraceModeEqNoCase(s, "reads_writes")) {
        *out = TRACE_READS_WRITES;
        return true;
    }
    if (strcmp(s, "4") == 0 || TraceModeEqNoCase(s, "allplus") || TraceModeEqNoCase(s, "reads_writes_idles")) {
        *out = TRACE_READS_WRITES_IDLES;
        return true;
    }
    return false;
}

static inline const char* TraceModeName(TraceMode m) {
    switch (m) {
        case TRACE_NONE:               return "none";
        case TRACE_MIRROR_SCREEN:      return "mirror";
        case TRACE_WRITES:             return "writes";
        case TRACE_READS_WRITES:       return "all";
        case TRACE_READS_WRITES_IDLES: return "allplus";
        default:                       return "none";
    }
}

struct Config {
    volatile bool      become_coco3;
    volatile bool      fuzix;
    volatile bool      ram_64k;
    volatile bool      rom_disk11;
    volatile bool      floppy_fd;
    volatile bool      floppy_pc;
    volatile TraceMode trace;
    volatile bool      centiscope_halt;
    volatile uint8_t   cold_boot;   // 0=warm (preserve RAM), 1=cold on launch ($FEED+$0071->0), 2=cold on launch + every RESET#
    volatile bool      sdc_skip_startup;

    char             flat_img[128];
    char             drive0[128];
    char             drive1[128];
    char             drive2[128];
    char             drive3[128];
    char             vhd0[128];
    char             vhd1[128];
    char             sdc_root[128];
    char             task1[128];
    char             task2[128];
    char             preload_decb[128];
    char             disk_rom[128];
    char             becker_init[16];

    void SetAll(bool b) {
        this->become_coco3 = false;
        this->fuzix = false;
        this->ram_64k = b;
        this->rom_disk11 = b;
        this->floppy_fd = b;
        this->floppy_pc = b;
        this->trace = b ? TRACE_READS_WRITES : TRACE_NONE;
        this->centiscope_halt = true;
        this->cold_boot = 1;
        this->sdc_skip_startup = false;
        this->flat_img[0] = 0;
        this->drive0[0] = 0;
        this->drive1[0] = 0;
        this->drive2[0] = 0;
        this->drive3[0] = 0;
        this->vhd0[0] = 0;
        this->vhd1[0] = 0;
        this->sdc_root[0] = 0;
        this->task1[0] = 0;
        this->task2[0] = 0;
        this->preload_decb[0] = 0;
        this->disk_rom[0] = 0;
        this->becker_init[0] = 0;
    }

    void SetStandard() {
        this->SetAll(false);
        this->ram_64k = true;
        this->rom_disk11 = true;
        this->floppy_fd = true;
    }
};

inline Config g_config;

#endif  // V5_LIB_CORE_CONFIG_H_
