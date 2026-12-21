#pragma once
// coco2_tfr911h.h -- Engine `hamster_coco2` setup & I/O installers for CoCo 2 Disk Extended Color BASIC 1.1 on TFR/911H.
//
// Included by firmware/products/tfr911h/main.cpp after coco2_mb.h, coco2_rom.h, disk11_rom.h, floppy.h, and io_install.h.

static byte IN_RAM coco2_floppy_reader(uint addr) {
  byte data = 0xFFu;
  FloppyImpl::ReadScsFloppy(addr, data);
  return data;
}

static void IN_RAM coco2_floppy_writer(uint addr, byte data) {
  const uint8_t prev_idx = floppy_write_active_idx;
  FloppyImpl::WriteScsFloppy(addr, data);
  if (floppy_write_active_idx != prev_idx) {
    floppy_w256_busy_mask.fetch_or((uint8_t)(1u << prev_idx), std::memory_order_release);
  }
}

FORCE_INLINE bool IN_RAM coco2_floppy_wants_halt() {
  if (FloppyImpl::WantsHalt()) return true;
  if (floppy_in_write &&
      (floppy_w256_busy_mask.load(std::memory_order_acquire) & (1u << floppy_write_active_idx)) != 0) {
    return true;
  }
  return false;
}

static void coco2_poll_rx() {
  while (term_input.NumBuffered() > 0) {
    unsigned char c = term_input.Take();
    if (c != 0) {
      keyboard_injector::queue_char((char)c, /*down_ticks=*/2, /*up_ticks=*/2);
    }
  }
}

struct Coco2Pia {
  static constexpr uint16_t kDefaultBase = 0xFF00;
  static void Install(uint16_t base = kDefaultBase) {
    IoClaim(base, base + 0x3Fu, "coco_pia");
    for (uint16_t i = 0; i < 0x20u; i++) {
      IoSet((uint16_t)(base + i), coco2_pia0_reader, coco2_pia0_writer);
    }
    for (uint16_t i = 0x20u; i < 0x40u; i++) {
      IoSet((uint16_t)(base + i), coco2_pia1_reader, coco2_pia1_writer);
    }
  }
};

struct Coco2FloppyLatch {
  static constexpr uint16_t kDefaultBase = 0xFF40;
  static void Install(uint16_t base = kDefaultBase) {
    IoClaim(base, base, "floppy_latch");
    IoSet(base, coco2_floppy_reader, coco2_floppy_writer);
  }
};

struct Coco2FloppyFdc {
  static constexpr uint16_t kDefaultBase = 0xFF48;
  static void Install(uint16_t base = kDefaultBase) {
    IoClaim(base, base + 3u, "floppy_fdc");
    for (uint16_t i = 0; i < 4u; i++) {
      IoSet((uint16_t)(base + i), coco2_floppy_reader, coco2_floppy_writer);
    }
  }
};

struct Coco2Sam {
  static constexpr uint16_t kDefaultBase = 0xFFC0;
  static void Install(uint16_t base = kDefaultBase) {
    IoClaim(base, base + 0x1Fu, "coco_sam");
    for (uint16_t i = 0; i < 0x20u; i++) {
      IoSet((uint16_t)(base + i), coco2_sam_reader, coco2_sam_writer);
    }
  }
};

struct Coco2Vectors {
  static constexpr uint16_t kDefaultBase = 0xFFF0;
  static void Install(uint16_t base = kDefaultBase) {
    IoClaim(base, base + 0x0Fu, "vectors");
    for (uint16_t i = 0; i < 0x10u; i++) {
      IoSet((uint16_t)(base + i), coco2_vector_reader, coco2_vector_writer);
    }
  }
};

static void Install_Coco2_Basic_IO() {
  IoReset();
  Coco2Pia::Install(PortBase("coco_pia", Coco2Pia::kDefaultBase));
  Coco2FloppyLatch::Install(PortBase("floppy_latch", Coco2FloppyLatch::kDefaultBase));
  Coco2FloppyFdc::Install(PortBase("floppy_fdc", Coco2FloppyFdc::kDefaultBase));
  Coco2Sam::Install(PortBase("coco_sam", Coco2Sam::kDefaultBase));
  Coco2Vectors::Install(PortBase("vectors", Coco2Vectors::kDefaultBase));
  g_timer_60hz_fn = coco2_60hz_tick;
  g_rx_poll_fn = coco2_poll_rx;
  g_term_acia_arrow_keys = true;
  IoFinish();
  // Route unclaimed CoCoSDC Flash Data/Control ($FF42/$FF43) to FloppyImpl (for SDCX presence probe),
  // without colliding with Becker ($FF41-$FF42) when Becker is installed.
  if (!IoIsDriven(0x42)) IoSet(0xFF42u, coco2_floppy_reader, coco2_floppy_writer);
  if (!IoIsDriven(0x43)) IoSet(0xFF43u, coco2_floppy_reader, coco2_floppy_writer);
}

static void setup_coco2_basic() {
  is_an_os9 = false;
  sim_status_reg = 0;
  sim_control_reg = 0;

  // 1. Clear 64 KB CoCo 2 guest RAM and populate 32 KB SRAM ROM window at ram[0x10000..0x17FFF].
  memset(ram, 0, 65536);
  memset(&ram[kCoco2RomSramBase], 0xFF, 32768);
  memcpy(&ram[kCoco2RomSramBase + 0x0000u], kExtBas11RomFlash, sizeof(kExtBas11RomFlash));
  memcpy(&ram[kCoco2RomSramBase + 0x2000u], kBas13RomFlash, sizeof(kBas13RomFlash));
  LoadDiskRom8K(&ram[kCoco2RomSramBase + 0x4000u]);

  // 2. Reset PIA0, PIA1, SAM, keyboard injector, NMI pulse fuse, and VFS floppy controller.
  coco2_mb_reset();
  nmi_fuse = 0;
  gpio_set_dir(NMI, GPIO_IN);
  gpio_set_dir(FIRQ, GPIO_IN);
  floppy_latch = 0;
  floppy_track = 0;
  floppy_sector = 1;
  floppy_data = 0;
  floppy_status.store(0, std::memory_order_relaxed);
  floppy_w256_busy_mask.store(0, std::memory_order_relaxed);
  set_floppy_names();

  // 3. Install CoCo 2 motherboard + Disk 1.1 I/O ports and user enhancements.
  keyboard_injector::coco3_mode = false;
  Install_Coco2_Basic_IO();
  coco2_active = true;

  uint16_t reset_vec = ((uint16_t)coco2_vector_reader(0xFFFEu) << 8) | coco2_vector_reader(0xFFFFu);
  cobs_printf("[coco2: 64KB RAM + ExtBAS 1.1 + ColorBAS 1.3 + DiskBAS 1.1 ready, reset=$%04X]\n",
              (unsigned)reset_vec);
}

// ═══════════════════════════════════════════════════════════════════
// Engine `hamster_coco3`: CoCo 3 Super Extended BASIC 2.1 + Disk 1.1 on TFR/911H
//   - 256 KB guest RAM at ram[0x00000..0x3FFFF] (32 blocks of 8 KB, mask 0x1F)
//   - 32 KB SRAM-cached CoCo 3 ROM in dedicated sram_coco3_rom[]
//   -  8 KB SRAM-cached Disk 1.1 ROM in dedicated sram_disk11_rom[]
// ═══════════════════════════════════════════════════════════════════
// sram_coco3_rom[32 KB] and sram_disk11_rom[8 KB] live in g_engine_sram_overlay (gep9_mmu.h).
inline volatile bool coco3_basic_active = false;

static byte IN_RAM coco3_tfr_vector_reader(uint addr) {
  return sram_coco3_rom[0x7FF0u + (addr & 0x0Fu)];
}

static void IN_RAM coco3_tfr_vector_writer(uint addr, byte d) {
  ram[(g_deep_fe_base | 0x1FF0u) + (addr & 0x0Fu)] = d;
}

static void coco3_60hz_tick() {
  coco2_60hz_tick();
  gime_tick_60hz();
}

static void Install_Coco3_Basic_IO() {
  IoReset();
  Coco2Pia::Install(PortBase("coco_pia", Coco2Pia::kDefaultBase));
  Coco2FloppyLatch::Install(PortBase("floppy_latch", Coco2FloppyLatch::kDefaultBase));
  Coco2FloppyFdc::Install(PortBase("floppy_fdc", Coco2FloppyFdc::kDefaultBase));
  Coco3Gime::Install(PortBase("gime", Coco3Gime::kDefaultBase), 16, /*init0=*/0x0A, /*init1=*/0x00);
  DeepMmu::Install(PortBase("mmu", DeepMmu::kDefaultBase));
  Coco3Palette::Install(PortBase("palette", Coco3Palette::kDefaultBase));
  Coco2Sam::Install(PortBase("coco_sam", Coco2Sam::kDefaultBase));
  uint16_t vec_base = PortBase("vectors", 0xFFF0);
  IoClaim(vec_base, (uint16_t)(vec_base + 15u), "vectors");
  for (uint16_t i = 0; i < 16u; i++) {
    IoSet((uint16_t)(vec_base + i), coco3_tfr_vector_reader, coco3_tfr_vector_writer);
  }
  g_deep_mmu_active = true;
  g_timer_60hz_fn = coco3_60hz_tick;
  g_rx_poll_fn = coco2_poll_rx;
  g_term_acia_arrow_keys = true;
  IoFinish();
  // Route unclaimed CoCoSDC Flash Data/Control ($FF42/$FF43) to FloppyImpl (for SDCX presence probe),
  // without colliding with Becker ($FF41-$FF42) when Becker is installed.
  if (!IoIsDriven(0x42)) IoSet(0xFF42u, coco2_floppy_reader, coco2_floppy_writer);
  if (!IoIsDriven(0x43)) IoSet(0xFF43u, coco2_floppy_reader, coco2_floppy_writer);
}

static void setup_coco3_basic() {
  is_an_os9 = false;
  sim_status_reg = 0;
  sim_control_reg = 0;
  coco3_basic_active = false;

  // 1. Clear 256 KB CoCo 3 RAM and populate dedicated SRAM-cached CoCo 3 + Disk 1.1 ROMs.
  memset(ram, 0, 256 * 1024);
  memcpy(sram_coco3_rom, kCoco3RomFlash, sizeof(kCoco3RomFlash));
  LoadDiskRom8K(sram_disk11_rom);

  // 2. Initialize CoCo 3 MMU & TetherDrum (default 512 KB when tethered, 256 KB standalone, or `with ram = ...`).
  uint8_t mmu_mask = ResolveEmulatedMmuMask(g_port_settings, kDefaultDrumMask, usb_tether_ok());
  drum_init(mmu_mask, /*pin_block0=*/true);

  static const uint8_t kTask0[8] = {0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F};
  static const uint8_t kTask1[8] = {0x38, 0x30, 0x31, 0x32, 0x33, 0x3D, 0x35, 0x3F};
  for (int s = 0; s < 8; s++) {
    deep65280_mmu[0][s] = kTask0[s];
    deep65280_mmu[1][s] = kTask1[s];
    (void)drum_alloc_or_get_phys(kTask0[s], g_deep_mmu_mask);
    (void)drum_alloc_or_get_phys(kTask1[s], g_deep_mmu_mask);
  }
  for (int i = 0; i < 4; i++) {
    uint32_t phys = drum_alloc_or_get_phys((uint8_t)(0x3Cu + i), g_deep_mmu_mask);
    memcpy(&ram[phys], sram_coco3_rom + i * 8192, 8192);
  }
  memcpy(&ram[drum_alloc_or_get_phys(0x3Eu, g_deep_mmu_mask)], sram_disk11_rom, sizeof(sram_disk11_rom));

  // Pre-populate INTIMAGE ($xFEED..$xFEFD) with validity flag = 0 (cold boot) + vectors ($xFFF0..$xFFFF).
  memcpy(&ram[g_deep_fe_base + 0x1EEDu], &sram_coco3_rom[0x4359u], 19);
  ram[g_deep_fe_base + 0x1EEDu] = 0;
  memcpy(&ram[g_deep_fe_base + 0x1FF0u], &sram_coco3_rom[0x7FF0u], 16);

  // 3. Reset PIA0, PIA1, SAM, keyboard injector, NMI pulse fuse, and VFS floppy controller.
  coco2_mb_reset();
  nmi_fuse = 0;
  gpio_set_dir(NMI, GPIO_IN);
  gpio_set_dir(FIRQ, GPIO_IN);
  floppy_latch = 0;
  floppy_track = 0;
  floppy_sector = 1;
  floppy_data = 0;
  floppy_status.store(0, std::memory_order_relaxed);
  floppy_w256_busy_mask.store(0, std::memory_order_relaxed);
  set_floppy_names();

  // 4. Install CoCo 3 GIME/MMU/Palette + PIA/SAM + Disk 1.1 I/O ports.
  keyboard_injector::coco3_mode = true;
  Install_Coco3_Basic_IO();
  coco2_active = true;
  coco3_basic_active = true;

  uint16_t reset_vec = ((uint16_t)coco3_tfr_vector_reader(0xFFFEu) << 8) | coco3_tfr_vector_reader(0xFFFFu);
  cobs_printf("[coco3: %uKB RAM + SuperExtBAS 2.1 + DiskBAS 1.1 ready, reset=$%04X]\n",
              ((unsigned)g_deep_mmu_mask + 1u) * 8u, (unsigned)reset_vec);
}
