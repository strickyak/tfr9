#ifndef V5_LIB_CORE_CONFIG_H_
#define V5_LIB_CORE_CONFIG_H_

struct Config {
    volatile bool    become_coco3;
    volatile bool    fuzix;
    volatile bool    ram_64k;
    volatile bool    rom_disk11;
    volatile bool    floppy_fd;
    volatile bool    floppy_pc;
    volatile bool    trace_writes;
    volatile bool    trace_reads;
    volatile bool    centiscope_halt;
    volatile uint8_t cold_boot;   // 0=warm (preserve RAM), 1=cold on launch ($FEED+$0071->0), 2=cold on launch + every RESET#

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

    void SetAll(bool b) {
        this->become_coco3 = false;
        this->fuzix = false;
        this->ram_64k = b;
        this->rom_disk11 = b;
        this->floppy_fd = b;
        this->floppy_pc = b;
        this->trace_writes = b;
        this->trace_reads = b;
        this->centiscope_halt = true;
        this->cold_boot = 1;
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
