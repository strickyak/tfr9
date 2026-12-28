// Host test for firmware/lib/devices/ports_config.h: `on ... run ... for ... with ...` digestion,
// repeated `WITH`, `,` rejection, `key = value`, and `turbolab` options.
#include <cstdio>
#include <cstring>
#include <sstream>
#include <string>
#include <vector>
#include "ports_config.h"

static int failures = 0;
#define CHECK(cond, ...) do { if (!(cond)) { printf("FAIL %s:%d: ", __FILE__, __LINE__); printf(__VA_ARGS__); printf("\n"); failures++; } } while (0)

static bool Has(const PortsCheck& c, const char* s) { return strstr(c.msg, s) != nullptr; }

static PortsCheck ParseLine(const char* line, PortSettings& st, const char* board_host = "tfr911h") {
  std::istringstream iss(line);
  std::vector<std::string> toks;
  std::string w;
  while (iss >> w) toks.push_back(w);
  std::vector<const char*> argv;
  for (auto& t : toks) argv.push_back(t.c_str());
  return ParseOnRunCommand((int)argv.size(), argv.data(), board_host, st);
}

static PortsCheck ParseAndValidate(const char* line, const char* board_host = "tfr911h") {
  PortSettings st;
  PortsCheck pc = ParseLine(line, st, board_host);
  if (!pc.ok) return pc;
  IoMap m;
  return PortsValidate(st, m, /*include_host_reserved=*/true, board_host);
}

int main() {
  // 1. Every declared (on, run, for) target in ports.tsv parses and validates cleanly.
  for (size_t i = 0; i < kNumTargets; i++) {
    const TargetSpec& t = kTargets[i];
    char cmd[128];
    snprintf(cmd, sizeof cmd, "on %s run %s for %s", t.on_host, t.run_os, t.for_hw);
    PortSettings st;
    PortsCheck p = ParseLine(cmd, st);
    CHECK(p.ok, "parse '%s': %s", cmd, p.msg);
    CHECK(st.Get("engine") && !strcmp(st.Get("engine"), t.engine), "%s implied engine %s", cmd, t.engine);
    IoMap m;
    PortsCheck v = PortsValidate(st, m);
    CHECK(v.ok, "validate '%s': %s", cmd, v.msg);
  }

  // 1b. Retired `tfr9` host name and `,` separator are both cleanly rejected.
  {
    PortsCheck old_h = ParseAndValidate("on tfr9 run turbo9os");
    CHECK(!old_h.ok && Has(old_h, "tfr911h"), "old host tfr9 refused: '%s'", old_h.msg);

    PortsCheck comma = ParseAndValidate("ON coco2 RUN nitros9l2 FOR coco3 WITH e1, becker");
    CHECK(!comma.ok && Has(comma, "repeat 'with'"), "comma separator refused: '%s'", comma.msg);

    PortsCheck wempty1 = ParseAndValidate("ON tfr911h RUN turbo9os WITH");
    CHECK(!wempty1.ok, "trailing WITH refused: '%s'", wempty1.msg);

    PortsCheck wempty2 = ParseAndValidate("ON tfr911h RUN turbo9os WITH WITH becker");
    CHECK(!wempty2.ok, "WITH WITH refused: '%s'", wempty2.msg);
  }

  // 2. Repeated `WITH` grammar: uppercase converted to lowercase, 0x... hex barewords, multi-arg `dw`, flat KV digestion.
  {
    PortSettings st;
    PortsCheck p = ParseLine("ON coco2 RUN nitros9l2 FOR coco3 WITH E2 WITH becker at 0xFF41 WITH dw over bitbang baud 9600 WITH rtc at 0xFFE0", st);
    CHECK(p.ok, "parse full ON/RUN/FOR/WITH: %s", p.msg);
    CHECK(!strcmp(st.Get("on"), "coco2"), "on=coco2");
    CHECK(!strcmp(st.Get("run"), "nitros9l2"), "run=nitros9l2");
    CHECK(!strcmp(st.Get("for"), "coco3"), "for=coco3");
    CHECK(!strcmp(st.Get("engine"), "gerbil_gime"), "engine=gerbil_gime");
    CHECK(!strcmp(st.Get("with"), "e2"), "with=e2");
    CHECK(!strcmp(st.Get("becker"), "on") && !strcmp(st.Get("becker.at"), "0xff41"), "becker.at=0xff41");
    CHECK(!strcmp(st.Get("dw"), "on") && !strcmp(st.Get("dw.over"), "bitbang") && !strcmp(st.Get("dw.baud"), "9600"), "dw transport");
    CHECK(!strcmp(st.Get("rtc"), "on") && !strcmp(st.Get("rtc.at"), "0xffe0"), "rtc.at=0xffe0");

    // Validation catches unknown map `e2` right now, and passes with `E1`.
    IoMap m;
    PortsCheck v2 = PortsValidate(st, m);
    CHECK(!v2.ok && Has(v2, "e2"), "unknown enhancement map e2 caught: '%s'", v2.msg);

    PortsCheck v1 = ParseAndValidate("ON coco2 RUN nitros9l2 FOR coco3 WITH E1 WITH becker at 0xFF41 WITH dw over bitbang baud 9600 WITH rtc at 0xFFE0");
    CHECK(v1.ok, "validates with E1: %s", v1.msg);

    // Same guest on real CoCo 3 implies gerbil_io instead of gerbil_gime!
    PortSettings st3;
    CHECK(ParseLine("ON coco3 RUN nitros9l2 FOR coco3 WITH E1 WITH becker at 0xFF41 WITH dw over bitbang baud 9600 WITH rtc at 0xFFE0", st3).ok, "parse coco3");
    CHECK(!strcmp(st3.Get("engine"), "gerbil_io"), "coco3 implies gerbil_io");
    CHECK(PortsValidate(st3, m).ok, "coco3 validates");
  }

  // 3. `on <host>` standalone + portable `run ...` shorthand (e.g. inside a .pak).
  {
    PortSettings st;
    CHECK(ParseLine("ON COCO3", st).ok && !strcmp(st.Host(), "coco3"), "on coco3 sets host");
    CHECK(ParseLine("RUN nitros9l2 FOR coco3 WITH e1 WITH becker WITH audio", st).ok, "run inherits host coco3");
    CHECK(!strcmp(st.Get("on"), "coco3") && !strcmp(st.Get("engine"), "gerbil_io"), "inherited coco3 -> gerbil_io");
    IoMap m;
    CHECK(PortsValidate(st, m).ok, "run shorthand validates");
  }

  // 4. Omitted `for` works when unique, and lists choices when ambiguous.
  {
    CHECK(ParseAndValidate("on tfr911h run turbo9os").ok, "turbo9os unique for");
    CHECK(ParseAndValidate("on tfr911h run turbolab").ok, "turbolab unique for");
    CHECK(ParseAndValidate("on tfr911h run nitros9l1").ok, "nitros9l1 unique for");
    CHECK(ParseAndValidate("on tfr911h run fuzix").ok, "fuzix on tfr911h unique for");
    CHECK(ParseAndValidate("on coco2 run centiscope", "coco2").ok, "centiscope on coco2 unique for");
    CHECK(ParseAndValidate("on coco3 run centiscope", "coco3").ok, "centiscope on coco3 unique for");
    CHECK(ParseAndValidate("on coco2 run fdc", "coco2").ok, "fdc on coco2 unique for");
    CHECK(ParseAndValidate("on coco3 run fdc", "coco3").ok, "fdc on coco3 unique for");
    PortsCheck amb = ParseAndValidate("on tfr911h run nitros9l2");
    CHECK(!amb.ok && Has(amb, "deep65280") && Has(amb, "jamesbrown") && Has(amb, "coco3"), "ambiguous nitros9l2 lists choices: '%s'", amb.msg);
  }

  // 5. Known conflict: gep9 on tfr911h has embiggen_mmu at 0xff40-47 vs Becker's e1 default 0xff41-42; gep9big is retired.
  {
    PortsCheck bad = ParseAndValidate("on tfr911h run hatvan for gep9 with e1 with becker");
    CHECK(!bad.ok && Has(bad, "becker") && Has(bad, "embiggen_mmu"), "gep9 + becker conflict: '%s'", bad.msg);
    CHECK(ParseAndValidate("on tfr911h run hatvan for gep9 with e1 with becker at 0xff48").ok, "gep9 + becker at 0xff48 ok");
    PortsCheck retired = ParseAndValidate("on tfr911h run hatvan for gep9big");
    CHECK(!retired.ok, "retired gep9big target refused: '%s'", retired.msg);
  }
  CHECK(ParseAndValidate("on tfr911h run hatvan for coco2 with e1 with becker").ok, "hatvan for coco2 has no clash at 0xff41");

  // 6. Motherboard hardware collisions on coco2 and coco3 are caught!
  {
    PortsCheck pia = ParseAndValidate("on coco2 run nitros9l2 for coco3 with becker at 0xff14");
    CHECK(!pia.ok && Has(pia, "coco_pia"), "coco2 PIA collision caught: '%s'", pia.msg);
    PortsCheck sam = ParseAndValidate("on coco2 run nitros9l2 for coco3 with rtc at 0xffc0");
    CHECK(!sam.ok && Has(sam, "coco_sam"), "coco2 SAM collision caught: '%s'", sam.msg);
    PortsCheck gime = ParseAndValidate("on coco3 run nitros9l2 for coco3 with rtc at 0xff90");
    CHECK(!gime.ok && Has(gime, "coco3_gime"), "coco3 real GIME collision caught: '%s'", gime.msg);
    PortsCheck gep = ParseAndValidate("on coco2 run hatvan for gep9");
    CHECK(!gep.ok && Has(gep, "supported on: tfr911h"), "gep9 refused on coco2: '%s'", gep.msg);

    // jamesbrown on coco2 and coco3 uses CoCo-safe e1 addresses (no PIA/SAM/GIME clashes).
    PortSettings jb2, jb3;
    IoMap jbm2, jbm3;
    CHECK(ParseLine("on coco2 run nitros9l2 for jamesbrown", jb2).ok && PortsValidate(jb2, jbm2).ok,
          "jamesbrown validates on coco2");
    CHECK(jbm2.OwnerOf(0xFF41) && !strcmp(jbm2.OwnerOf(0xFF41), "becker"), "coco2 jamesbrown becker 0xff41");
    CHECK(jbm2.OwnerOf(0xFF70) && !strcmp(jbm2.OwnerOf(0xFF70), "audio"), "coco2 jamesbrown audio 0xff70");
    CHECK(jbm2.OwnerOf(0xFF72) && !strcmp(jbm2.OwnerOf(0xFF72), "rtc"), "coco2 jamesbrown rtc 0xff72");
    CHECK(jbm2.OwnerOf(0xFF7C) && !strcmp(jbm2.OwnerOf(0xFF7C), "info"), "coco2 jamesbrown info 0xff7c");
    CHECK(jbm2.OwnerOf(0xFF50) && !strcmp(jbm2.OwnerOf(0xFF50), "emudsk"), "coco2 jamesbrown emudsk 0xff50");
    CHECK(jbm2.OwnerOf(0xFF58) && !strcmp(jbm2.OwnerOf(0xFF58), "acia"), "coco2 jamesbrown acia 0xff58");
    CHECK(ParseLine("on coco3 run nitros9l2 for jamesbrown", jb3).ok && PortsValidate(jb3, jbm3).ok,
          "jamesbrown validates on coco3");
    CHECK(!strcmp(jb3.Get("engine"), "gerbil_io"), "coco3 jamesbrown implies gerbil_io");
  }

  // 7. 0xff7f ($FF7F), core device rules, fixed ports, and invalid options.
  {
    PortsCheck mp1 = ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with becker at 0xff7f");
    CHECK(!mp1.ok && Has(mp1, "Multi-Pak"), "0xff7f refused: '%s'", mp1.msg);
    PortsCheck mp2 = ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with becker at 0xff7e");
    CHECK(!mp2.ok && Has(mp2, "Multi-Pak"), "0xff7e-7f refused: '%s'", mp2.msg);
    PortsCheck ov = ParseAndValidate("on tfr911h run nitros9l2 for deep65280 with emudsk at 0xff90");
    CHECK(!ov.ok && Has(ov, "emudsk") && Has(ov, "gime"), "core onto core: '%s'", ov.msg);
    CHECK(ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with emudsk at 0xff20").ok, "movable core device");
    PortsCheck vec = ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with vectors at 0xffe0");
    CHECK(!vec.ok && Has(vec, "vectors"), "vectors fixed: '%s'", vec.msg);
    PortsCheck coff = ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with emudsk off");
    CHECK(!coff.ok && Has(coff, "cannot be turned off"), "core off: '%s'", coff.msg);
    PortsCheck mc = ParseAndValidate("on tfr911h run fuzix for multicomp09 with acia at 0xff20");
    CHECK(!mc.ok && Has(mc, "cannot be moved"), "multicomp fixed: '%s'", mc.msg);
    PortsCheck unk = ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with gizmo at 0xff48");
    CHECK(!unk.ok && Has(unk, "gizmo"), "unknown device: '%s'", unk.msg);
    PortsCheck bare = ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with becker at 48");
    CHECK(!bare.ok && Has(bare, "not an address"), "bare number: '%s'", bare.msg);
    PortsCheck dwbad = ParseAndValidate("on coco2 run nitros9l2 for coco3 with dw over telepathy");
    CHECK(!dwbad.ok && Has(dwbad, "dw.over"), "bad dw.over: '%s'", dwbad.msg);
    CHECK(ParseAndValidate("on tfr911h run nitros9l2 for jamesbrown with dw baud 57600 polarity dragon tx 16 rx 17").ok, "dw polarity/tx/rx ok");
    PortsCheck dwpol = ParseAndValidate("on tfr911h run nitros9l2 for jamesbrown with dw polarity sideways");
    CHECK(!dwpol.ok && Has(dwpol, "dw.polarity"), "bad dw.polarity: '%s'", dwpol.msg);
    PortsCheck dwtx = ParseAndValidate("on tfr911h run nitros9l2 for jamesbrown with dw tx 13");
    CHECK(!dwtx.ok && Has(dwtx, "dw.tx"), "bad dw.tx: '%s'", dwtx.msg);
    PortsCheck dwrx = ParseAndValidate("on tfr911h run nitros9l2 for jamesbrown with dw rx 12");
    CHECK(!dwrx.ok && Has(dwrx, "dw.rx"), "bad dw.rx: '%s'", dwrx.msg);
    CHECK(ParseAndValidate("on tfr911h run nitros9l1 for flat65280 with becker off").ok, "enhancement off");
    PortSettings fjb_tfr, fjb_c2, fjb_c3;
    IoMap fjb_m1, fjb_m2, fjb_m3;
    CHECK(ParseLine("on tfr911h run nitros9l2 for jamesbrown with becker over usb", fjb_tfr, "tfr911h").ok &&
          PortsValidate(fjb_tfr, fjb_m1, true, "tfr911h").ok &&
          !strcmp(fjb_tfr.Get("becker.over"), "usb") &&
          fjb_m1.OwnerOf(0xFF45) && !strcmp(fjb_m1.OwnerOf(0xFF45), "becker"),
          "foggy-jamesbrown on tfr911h (becker over usb at 0xff45)");
    CHECK(ParseLine("on coco2 run nitros9l2 for jamesbrown with becker over usb", fjb_c2, "coco2").ok &&
          PortsValidate(fjb_c2, fjb_m2, true, "coco2").ok &&
          !strcmp(fjb_c2.Get("becker.over"), "usb") &&
          fjb_m2.OwnerOf(0xFF41) && !strcmp(fjb_m2.OwnerOf(0xFF41), "becker"),
          "foggy-jamesbrown on coco2 (becker over usb at 0xff41)");
    CHECK(ParseLine("on coco3 run nitros9l2 for jamesbrown with becker over usb", fjb_c3, "coco3").ok &&
          PortsValidate(fjb_c3, fjb_m3, true, "coco3").ok &&
          !strcmp(fjb_c3.Get("becker.over"), "usb") &&
          fjb_m3.OwnerOf(0xFF41) && !strcmp(fjb_m3.OwnerOf(0xFF41), "becker"),
          "foggy-jamesbrown on coco3 (becker over usb at 0xff41)");
    PortsCheck bad_bover = ParseAndValidate("on tfr911h run nitros9l2 for jamesbrown with becker over carrier_pigeon");
    CHECK(!bad_bover.ok && Has(bad_bover, "becker.over"), "bad becker.over rejected: '%s'", bad_bover.msg);
  }

  // 8. PortBase follows (on, run, for) and `.at` overrides.
  {
    g_port_settings.Clear();
    CHECK(ParseLine("on tfr911h run hatvan for gep9", g_port_settings).ok, "gep9");
    CHECK(PortBase("console", 0) == 0xFF00, "gep9 console 0xff00");
    CHECK(ParseLine("on tfr911h run hatvan for coco2", g_port_settings).ok, "hatvan coco2");
    CHECK(PortBase("console", 0) == 0xFF60, "coco2 console 0xff60");
    CHECK(PortBase("embiggen_mmu", 0) == 0xFFE0, "coco2 embiggen 0xffe0");
    CHECK(ParseLine("on tfr911h run hatvan for gep9 with console at 0xff50", g_port_settings).ok, "override");
    CHECK(PortBase("console", 0) == 0xFF50, "override wins");
    IoMap mv;
    CHECK(PortsValidate(g_port_settings, mv).ok, "override validates");
    CHECK(PortBase("nonesuch", 0x1234) == 0x1234, "fallback");
    g_port_settings.Clear();
  }

  // 9. TurboLab `ON tfr911h RUN turbolab WITH ...` grammar, options, SI/binary counts, and OS-9 module resolver!
  {
    // Strick's exact prompt example:
    PortSettings st;
    PortsCheck p = ParseLine("ON tfr911h RUN turbolab WITH trigger = r/0xFFE8 WITH trace_count = 10000", st);
    CHECK(p.ok, "parse Strick turbolab command: %s", p.msg);
    CHECK(!strcmp(st.Get("on"), "tfr911h") && !strcmp(st.Get("run"), "turbolab") &&
          !strcmp(st.Get("for"), "turbo9sim") && !strcmp(st.Get("engine"), "hamster_turbolab"),
          "turbolab target keys");
    CHECK(!strcmp(st.Get("trigger"), "r/0xFFE8"), "trigger=r/0xFFE8");
    CHECK(!strcmp(st.Get("trace_count"), "10000"), "trace_count=10000");

    IoMap m;
    CHECK(PortsValidate(st, m).ok, "Strick turbolab command validates");

    turbolab::TurbolabPlan plan;
    CHECK(CompileTurbolabPlan(st, plan).ok, "compile turbolab plan");
    CHECK(plan.has_trigger_wp && plan.trigger_wp.type == 'r' && plan.trigger_wp.addr == 0xFFE8 && plan.trigger_wp.count == 1,
          "trigger_wp r/0xFFE8/1");
    CHECK(plan.trace_count == 10000, "trace_count 10000");
    CHECK(plan.trace_flags == turbolab::kTraceAllNoIdle, "default trace_flags when trigger/trace_count set");

    // Compact `key=value`, case-preserved image path, SI `10k` vs binary `16K`, multiple `WITH watch = ...`, and enhancements!
    PortSettings st2;
    PortsCheck p2 = ParseLine(
        "ON tfr911h RUN turbolab WITH image=/pc/MyDir/Pi.decb WITH trigger=x/0x1019/3 "
        "WITH stop=c/16K WITH trace_count=10k WITH trace=x+w WITH watch=0x1000 WITH watch=w/0x0020/5 WITH rtc", st2);
    CHECK(p2.ok, "parse complex turbolab: %s", p2.msg);
    CHECK(PortsValidate(st2, m).ok, "validate complex turbolab");
    turbolab::TurbolabPlan plan2;
    CHECK(CompileTurbolabPlan(st2, plan2).ok, "compile plan2");
    CHECK(!strcmp(plan2.image, "/pc/MyDir/Pi.decb"), "case-preserved image path: '%s'", plan2.image);
    CHECK(plan2.has_trigger_wp && plan2.trigger_wp.type == 'x' && plan2.trigger_wp.addr == 0x1019 && plan2.trigger_wp.count == 3,
          "trigger x/0x1019/3");
    CHECK(plan2.max_cycles == 16384, "binary 16K == 16384 (got %llu)", (unsigned long long)plan2.max_cycles);
    CHECK(plan2.trace_count == 10000, "decimal 10k == 10000 (got %llu)", (unsigned long long)plan2.trace_count);
    CHECK(plan2.trace_flags == (turbolab::kTraceX | turbolab::kTracePlus | turbolab::kTraceW), "trace x+w");
    CHECK(plan2.num_watches == 2, "2 watchpoints");
    CHECK(plan2.watches[0].type == 0 && plan2.watches[0].addr == 0x1000 && plan2.watches[0].count == 0, "watch.0");
    CHECK(plan2.watches[1].type == 'w' && plan2.watches[1].addr == 0x0020 && plan2.watches[1].count == 5, "watch.1");
    CHECK(!strcmp(st2.Get("rtc"), "on") && m.OwnerOf(0xFF72) && !strcmp(m.OwnerOf(0xFF72), "rtc"), "turbolab + rtc enhancement");

    // Silent watchpoint-only run (no trigger, no trace_count, no trace) keeps trace_flags == 0!
    PortSettings st3;
    CHECK(ParseLine("ON tfr911h RUN turbolab WITH watch = 0x1000 WITH stop = 500ms", st3).ok, "silent watch");
    turbolab::TurbolabPlan plan3;
    CHECK(CompileTurbolabPlan(st3, plan3).ok && plan3.trace_flags == 0 && plan3.max_time_us == 500000, "silent watch plan");

    // Symbolic OS-9 module watchpoint resolution (`@kernel+0x1B`):
    PortSettings st4;
    CHECK(ParseLine("ON tfr911h RUN turbolab WITH stop = @kernel+0x1B", st4).ok, "parse @kernel+0x1B");
    turbolab::TurbolabPlan plan4;
    CHECK(CompileTurbolabPlan(st4, plan4).ok && plan4.has_stop_wp && plan4.stop_wp.symbolic &&
          plan4.stop_wp.type == 'x' && !strcmp(plan4.stop_wp.mod_name, "kernel") && plan4.stop_wp.mod_offset == 0x1B,
          "parsed symbolic @kernel+0x1B");
    uint8_t fake_ram[65536] = {};
    // Build a valid OS-9 module header at $E3B1 named "Kernel" (size $0040, namoff $000D)
    const uint16_t kBase = 0xE3B1;
    fake_ram[kBase + 0] = 0x87; fake_ram[kBase + 1] = 0xCD;
    fake_ram[kBase + 2] = 0x00; fake_ram[kBase + 3] = 0x40;
    fake_ram[kBase + 4] = 0x00; fake_ram[kBase + 5] = 0x0D;
    fake_ram[kBase + 6] = 0xF1; fake_ram[kBase + 7] = 0x81;
    uint8_t parity = 0xFF;
    for (int j = 0; j < 8; j++) parity ^= fake_ram[kBase + j];
    fake_ram[kBase + 8] = parity;
    const char* nm = "Kerne";
    memcpy(&fake_ram[kBase + 0x0D], nm, 5);
    fake_ram[kBase + 0x0D + 5] = 'l' | 0x80;
    char err_buf[96] = {};
    CHECK(turbolab::ResolveModuleWatchpoint(fake_ram, plan4.stop_wp, err_buf, sizeof(err_buf)), "resolve @kernel: %s", err_buf);
    CHECK(!plan4.stop_wp.symbolic && plan4.stop_wp.addr == (uint16_t)(kBase + 0x1B), "resolved to $E3CC");

    // Reject turbolab options on non-turbolab targets, and reject bad option values!
    PortsCheck wrong_tgt = ParseAndValidate("ON tfr911h RUN turbo9os WITH trigger = r/0xFFE8");
    CHECK(!wrong_tgt.ok && Has(wrong_tgt, "run turbolab"), "trigger refused on turbo9os: '%s'", wrong_tgt.msg);
    PortsCheck no_eq = ParseAndValidate("ON tfr911h RUN turbolab WITH trigger r/0xFFE8");
    CHECK(!no_eq.ok && Has(no_eq, "expects '= <value>'"), "missing '=' caught: '%s'", no_eq.msg);
    PortsCheck bad_tr = ParseAndValidate("ON tfr911h RUN turbolab WITH trace = zzz");
    CHECK(!bad_tr.ok && Has(bad_tr, "invalid trace"), "bad trace flag caught: '%s'", bad_tr.msg);
  }

  // 9b. `with ram = 128k | 256k | 512k | 2m` on emulated-MMU targets (`hamster_gime`, `hamster_coco3`, `gerbil_gime`).
  {
    for (const char* sz : {"128k", "256K", "512k", "2M", "2048k"}) {
      char cmd1[128], cmd2[128], cmd3[128];
      snprintf(cmd1, sizeof cmd1, "ON tfr911h RUN nitros9l2 FOR deep65280 WITH ram = %s", sz);
      snprintf(cmd2, sizeof cmd2, "ON tfr911h RUN rsbasic FOR coco3 WITH e1 WITH ram = %s", sz);
      snprintf(cmd3, sizeof cmd3, "ON coco2 RUN rsbasic FOR coco3 WITH e1 WITH ram = %s", sz);
      CHECK(ParseAndValidate(cmd1).ok, "validates '%s'", cmd1);
      CHECK(ParseAndValidate(cmd2).ok, "validates '%s'", cmd2);
      CHECK(ParseAndValidate(cmd3, "coco2").ok, "validates '%s'", cmd3);
    }
    PortSettings st512, st2m, stDef;
    CHECK(ParseLine("ON tfr911h RUN nitros9l2 FOR jamesbrown WITH ram = 512k", st512).ok, "parse 512k");
    CHECK(ResolveEmulatedMmuMask(st512, 0x1Fu, true) == 0x3Fu, "512k -> 0x3F");
    CHECK(ParseLine("ON coco2 RUN nitros9l2 FOR coco3 WITH ram = 2M", st2m, "coco2").ok, "parse 2M");
    CHECK(ResolveEmulatedMmuMask(st2m, 0x3Fu, true) == 0xFFu, "2M -> 0xFF");
    CHECK(ParseLine("ON coco2 RUN rsbasic FOR coco3", stDef, "coco2").ok, "parse default");
    CHECK(ResolveEmulatedMmuMask(stDef, 0x3Fu, true) == 0x3Fu, "tethered default -> 0x3F");
    CHECK(ResolveEmulatedMmuMask(stDef, 0x3Fu, false) == 0x1Fu, "untethered standalone fallback -> 0x1F (256K)");

    // Reject `with ram = ...` on non-MMU targets (turbo9os, coco2 64K, real coco3 gerbil_io, hatvan gep9) and bad sizes.
    PortsCheck bad_t1 = ParseAndValidate("ON tfr911h RUN turbo9os WITH ram = 512k");
    CHECK(!bad_t1.ok && Has(bad_t1, "emulated-MMU"), "ram rejected on turbo9os: '%s'", bad_t1.msg);
    PortsCheck bad_t2 = ParseAndValidate("ON coco3 RUN rsbasic FOR coco3 WITH ram = 512k", "coco3");
    CHECK(!bad_t2.ok && Has(bad_t2, "emulated-MMU"), "ram rejected on real coco3 gerbil_io: '%s'", bad_t2.msg);
    PortsCheck bad_sz = ParseAndValidate("ON tfr911h RUN nitros9l2 FOR deep65280 WITH ram = 640k");
    CHECK(!bad_sz.ok && Has(bad_sz, "invalid ram"), "bad ram=640k rejected: '%s'", bad_sz.msg);
    PortsCheck no_eq = ParseAndValidate("ON tfr911h RUN nitros9l2 FOR deep65280 WITH ram 512k");
    CHECK(!no_eq.ok && Has(no_eq, "expects '= <value>'"), "missing '=' on ram caught: '%s'", no_eq.msg);

    // CoCo 3 EOU (`rsbasic for coco3 with e1 with emudsk with info with rtc with ram = 512k`):
    PortSettings eou_tfr, eou_c2;
    IoMap eou_m1, eou_m2;
    CHECK(ParseLine("on tfr911h run rsbasic for coco3 with e1 with emudsk with info with rtc with ram = 512k", eou_tfr, "tfr911h").ok &&
          PortsValidate(eou_tfr, eou_m1, true, "tfr911h").ok &&
          eou_m1.OwnerOf(0xFF80) && !strcmp(eou_m1.OwnerOf(0xFF80), "emudsk") &&
          eou_m1.OwnerOf(0xFF48) && !strcmp(eou_m1.OwnerOf(0xFF48), "floppy_fdc"),
          "EOU rsbasic/coco3 + emudsk + floppy_fdc validates on tfr911h");
    CHECK(ParseLine("on coco2 run rsbasic for coco3 with e1 with emudsk with info with rtc with ram = 512k", eou_c2, "coco2").ok &&
          PortsValidate(eou_c2, eou_m2, true, "coco2").ok &&
          eou_m2.OwnerOf(0xFF80) && !strcmp(eou_m2.OwnerOf(0xFF80), "emudsk"),
          "EOU rsbasic/coco3 + emudsk validates on coco2");
  }

  // 10. Christmas Proposal: HydraPort (`hydra=ff60..ff7a`) + `hirq=ff60..ff7e`.
  {
    PortSettings hs; IoMap hm;
    CHECK(ParseLine("on coco3 run rsbasic for coco3 with e1 with hydra = ff60 with hirq = ff7e", hs, "coco3").ok &&
          PortsValidate(hs, hm, true, "coco3").ok &&
          hm.OwnerOf(0xFF60) && !strcmp(hm.OwnerOf(0xFF60), "hydra") &&
          hm.OwnerOf(0xFF63) && !strcmp(hm.OwnerOf(0xFF63), "hydra") &&
          hm.OwnerOf(0xFF7E) && !strcmp(hm.OwnerOf(0xFF7E), "hirq"),
          "Christmas Proposal default hydra=ff60 + hirq=ff7e validates on coco3");
    CHECK(ParseAndValidate("on coco3 run rsbasic for coco3 with e1 with hydra = ff7a with hirq = ff7e", "coco3").ok,
          "hydra=ff7a ($FF7A..$FF7D) + hirq=ff7e fits cleanly below $FF7F");
    CHECK(!ParseAndValidate("on coco3 run rsbasic for coco3 with e1 with hydra = ff5f", "coco3").ok,
          "hydra=ff5f rejected (below ff60)");
    CHECK(!ParseAndValidate("on coco3 run rsbasic for coco3 with e1 with hydra = ff7b", "coco3").ok,
          "hydra=ff7b rejected (above ff7a)");
    CHECK(!ParseAndValidate("on coco3 run rsbasic for coco3 with e1 with hirq = ff7f", "coco3").ok,
          "hirq=ff7f rejected (forbidden MPI)");
    CHECK(!ParseAndValidate("on coco3 run rsbasic for coco3 with e1 with hydra = ff7a with hirq = ff7c", "coco3").ok,
          "overlapping hydra=ff7a and hirq=ff7c rejected");
    CHECK(!ParseAndValidate("on coco3 run rsbasic for coco3 with e1 with orchestra90 with hydra = ff7a", "coco3").ok,
          "overlapping orchestra90 ($FF7A-$FF7B) and hydra=ff7a rejected");
  }

  // 11. Address parsing & table limits.
  uint16_t a = 0;
  CHECK(ParsePortAddr("0xFF48", &a) && a == 0xFF48, "0xFF48");
  CHECK(ParsePortAddr("0xff48", &a) && a == 0xFF48, "0xff48");
  CHECK(ParsePortAddr("$ff48", &a) && a == 0xFF48, "$ff48");
  CHECK(!ParsePortAddr("FF48", &a), "bare hex is ambiguous");
  CHECK(!ParsePortAddr("0xFE00", &a), "below I/O page");
  CHECK(!ParsePortAddr("0x10000", &a), "above 16 bits");

  PortSettings st;
  CHECK(st.Set("A", "B") && !strcmp(st.Get("a"), "b") && !strcmp(st.Get("A"), "b"), "lowercase normalization");
  st.Clear();
  for (int i = 0; i < PortSettings::kMax; i++) { char k[16]; snprintf(k, sizeof k, "k%d", i); CHECK(st.Set(k, "1"), "fill %d", i); }
  CHECK(!st.Set("one_more", "1"), "full table");

  if (failures) { printf("ports_config_test: %d FAILURES\n", failures); return 1; }
  printf("ports_config_test: OK\n");
  return 0;
}
