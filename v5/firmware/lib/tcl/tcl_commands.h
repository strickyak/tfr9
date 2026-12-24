#ifndef FIRMWARE_PIO_TCL_COMMANDS_H_
#define FIRMWARE_PIO_TCL_COMMANDS_H_

#include <string.h>

#include "tcl6.7c/tcl.h"
#include "flash-label.h"
#include "littlefs.h"
#include "heuristic_file.h"
#include "egg.h"
#include "cobs_tx.h"
#include "console.h"
#include "miniz/miniz.h"
extern "C" {
#include "tcl6.7c/regexp.h"
}
#include "editor.h"
#include "menu.h"
#include "restart.h"
#include "rtc.h"
#include "vfs_rpc.h"
#include "keyboard_injector.h"
#include "md5.h"
#include "tcl_stream.h"
#include "heap.h"
#include "boot_req.h"

#ifndef BOOT_BOARD_NAME
#define BOOT_BOARD_NAME "unknown"
#endif

static int dummy_traverse_cb(void *data, lfs_block_t block) {
  int* count = (int*)data;
  (*count)++;
  return 0;
}

int centipede_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
                  char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " bootmode|restart|reflash|reformat-flash-filesystem|flash-filesystem-stats|stacksize|type|run-decb|heap-free|heap-info|heap-probe\"", NULL);
    return TCL_ERROR;
  }

  if (strcmp(argv[1], "bootmode") == 0) {
    char buf[16];
    snprintf(buf, sizeof(buf), "%d", (int)boot_mode);
    Tcl_SetResult(interp, buf, TCL_VOLATILE);
    return TCL_OK;
  } else if (strcmp(argv[1], "restart") == 0) {
    rp2350_reset_standard();
  } else if (strcmp(argv[1], "reflash") == 0) {
    rp2350_reset_to_flash_mode();
  } else if (strcmp(argv[1], "stacksize") == 0) {
    char buf[64];
    snprintf(buf, sizeof(buf), "used: %u free: %u", 
             (unsigned)coro_stack_used(rpc::g_vfs_coro), 
             (unsigned)coro_stack_free(rpc::g_vfs_coro));
    Tcl_SetResult(interp, buf, TCL_VOLATILE);
    return TCL_OK;
  } else if (strcmp(argv[1], "type") == 0) {
    if (argc < 3) {
      Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0], " type <string>\"", NULL);
      return TCL_ERROR;
    }
    keyboard_injector::queue_string(argv[2]);
    keyboard_injector::start_if_queued();
    return TCL_OK;
  } else if (strcmp(argv[1], "run-decb") == 0) {
    if (argc != 3) {
      Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0], " run-decb <filename>\"", NULL);
      return TCL_ERROR;
    }
    g_config.SetAll(false);
    g_config.ram_64k = true;
    strncpy(g_config.preload_decb, argv[2], sizeof(g_config.preload_decb) - 1);
    g_config.preload_decb[sizeof(g_config.preload_decb) - 1] = '\0';
    return TCL_BYE;
  } else if (strcmp(argv[1], "reformat-flash-filesystem") == 0) {
    if (argc < 3 || strcmp(argv[2], "-force")!=0) {
      Tcl_SetResult(interp, const_cast<char*>("Add a final word \"-force\" to your command, if you are sure you want to reformat."), TCL_STATIC);
      return TCL_ERROR;
    }

    static char *cd_slash[3] = {const_cast<char*>("cd"), const_cast<char*>("/"), nullptr};
    cd_cmd(clientData, interp, 2, cd_slash);

    lfs_unmount(&lfs_volume);
    lfs_format(&lfs_volume, &lfs);
    int err = lfs_mount(&lfs_volume, &lfs);
    if (err) {
      Tcl_SetResult(interp, const_cast<char*>("error mounting after format"), TCL_STATIC);
      return TCL_ERROR;
    }
  } else if (strcmp(argv[1], "flash-filesystem-stats") == 0) {
    int used_blocks = 0;
    int err = lfs_fs_traverse(&lfs_volume, dummy_traverse_cb, &used_blocks);
    if (err < 0) {
      char errbuf[64];
      snprintf(errbuf, sizeof(errbuf), "lfs_fs_traverse error %d", err);
      Tcl_SetResult(interp, errbuf, TCL_VOLATILE);
      return TCL_ERROR;
    }
    
    struct lfs_fsinfo fsinfo;
    err = lfs_fs_stat(&lfs_volume, &fsinfo);
    if (err < 0) {
      char errbuf[64];
      snprintf(errbuf, sizeof(errbuf), "lfs_fs_stat error %d", err);
      Tcl_SetResult(interp, errbuf, TCL_VOLATILE);
      return TCL_ERROR;
    }
    
    char buf[256];
    snprintf(buf, sizeof(buf), 
             "disk_version: %u\nblock_size: %u\nblock_count: %u\nused_blocks: %d\nname_max: %u\nfile_max: %u\nattr_max: %u",
             fsinfo.disk_version, fsinfo.block_size, fsinfo.block_count, used_blocks,
             fsinfo.name_max, fsinfo.file_max, fsinfo.attr_max);
    Tcl_SetResult(interp, buf, TCL_VOLATILE);
  } else if (strcmp(argv[1], "egg") == 0) {
    // PMODE 3 SAM configuration (6KB mode, offset 0x0800).
    // F2=1, rest Fx=0 -> Offset 0x0800.
    console::poke(0xFFC6, 0); // F0=0
    console::poke(0xFFC8, 0); // F1=0
    console::poke(0xFFCB, 0); // F2=1
    console::poke(0xFFCC, 0); // F3=0
    console::poke(0xFFCE, 0); // F4=0
    console::poke(0xFFD0, 0); // F5=0
    console::poke(0xFFD2, 0); // F6=0

    // V2=1, V1=1, V0=0 -> 6KB VDG mode.
    console::poke(0xFFC5, 0); // V2=1
    console::poke(0xFFC3, 0); // V1=1
    console::poke(0xFFC0, 0); // V0=0

    // PMODE 3 VDG configuration (PIA0 Port B at 0xFF22)
    // INT/EXT=0 (bit 7), GM2..0=110 (bits 6,5,4), CSS=1 (bit 3) -> 0x68
    byte p = console::peek(0xFF22);
    p = (p & 0x07) | 0x80 | 0x68;
    console::poke(0xFF22, p);

    // Poke the egg data
    for (int i = 0; i < 6144; i++) {
        console::poke(0x0800 + i, egg[i]);
    }

    // Hang forever
    while (1) {
        coro_yield(gspoon::g_spoon_coro);
    }
  } else if (strcmp(argv[1], "heap-free") == 0) {
    char tmp[24];
    snprintf(tmp, sizeof tmp, "%u", (unsigned)HeapFreeBytes());
    Tcl_AppendResult(interp, tmp, NULL);
  } else if (strcmp(argv[1], "heap-info") == 0) {
    // free = what heap-free reports; arena = bytes taken from the system so far; free_blocks = number of free
    // chunks (fragmentation); top = free bytes at the top of the heap (can be returned to the system);
    // limit = bytes between the heap's end and the stack limit.
    char tmp[160];
#ifdef HEAP_ON_DEVICE
    struct mallinfo mi = mallinfo();
    snprintf(tmp, sizeof tmp, "free=%u arena=%u inuse=%u free_blocks=%u top=%u limit=%u",
             (unsigned)HeapFreeBytes(), (unsigned)mi.arena, (unsigned)mi.uordblks, (unsigned)mi.ordblks,
             (unsigned)mi.keepcost, (unsigned)(&__StackLimit - (char*)sbrk(0)));
#else
    snprintf(tmp, sizeof tmp, "free=%u", (unsigned)HeapFreeBytes());
#endif
    Tcl_AppendResult(interp, tmp, NULL);
  } else if (strcmp(argv[1], "heap-probe") == 0) {
    // Largest single block malloc can give right now (binary search; each probe is freed at once).
    size_t lo = 0, hi = 128 * 1024;
    while (hi - lo > 256) {
      size_t mid = (lo + hi) / 2;
      void* p = malloc(mid);
      if (p) { free(p); lo = mid; } else { hi = mid; }
    }
    char tmp[40];
    snprintf(tmp, sizeof tmp, "%u", (unsigned)lo);
    Tcl_AppendResult(interp, tmp, NULL);
  } else if (strcmp(argv[1], "debug-call-panic") == 0) {
    panic("debug-call-panic");
  } else if (strcmp(argv[1], "debug-call-abort") == 0) {
    centipede_abort("debug-call-abort");
#ifdef TCL_MEM_DEBUG
  } else if (strcmp(argv[1], "debug-malloc-oom") == 0) {
    // Exhaust heap to test OOM panic handling.
    for (int i = 1; ; i++) {
      char* p = ckalloc(256);
      if (!p) centipede_abort("ckalloc returned NULL");
      cobs_printf("ckalloc #%d => %p\n", i, p);
    }
#endif
  } else {
    Tcl_AppendResult(interp, "bad option \"", argv[1],
                     "\": must be restart, reflash, reformat-flash-filesystem, "
                     "flash-filesystem-stats, heap-free, heap-info, heap-probe, debug-call-panic, debug-call-abort"
#ifdef TCL_MEM_DEBUG
                     ", debug-malloc-oom"
#endif
                     , NULL);
    return TCL_ERROR;
  }
  return TCL_OK;
}

int file_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
               char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " filename ?filename...?\"", NULL);
    return TCL_ERROR;
  }

  for (int i = 1; i < argc; i++) {
    auto node = vfs_resolve(argv[i]);
    const char* type = HeuristicFileType(node);
    if (argc == 2) {
      Tcl_AppendResult(interp, (char*)type, NULL);
    } else {
      Tcl_AppendResult(interp, argv[i], ": ", (char*)type, "\n", NULL);
    }
  }

  return TCL_OK;
}

int which_file_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
                   char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " f1 ?f2 ...?\"", (char*)NULL);
    return TCL_ERROR;
  }

  for (int i = 1; i < argc; i++) {
    coro_yield(gspoon::g_spoon_coro);
    const char* filename = argv[i];
    vfs_file_t file;
    int err = vfs_file_open(&file, filename, LFS_O_RDONLY);
    if (err >= 0) {
      vfs_file_close(&file);
      Tcl_SetResult(interp, (char*)filename, TCL_VOLATILE);
      return TCL_OK;
    }
  }

  Tcl_ResetResult(interp);
  Tcl_AppendResult(interp, "none of these files exist:", (char*)NULL);
  for (int i = 1; i < argc; i++) {
    Tcl_AppendResult(interp, " ", argv[i], (char*)NULL);
  }
  return TCL_ERROR;
}

int nice_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
               char* argv[]) {
  if (argc != 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " filename\"", NULL);
    return TCL_ERROR;
  }

  if (IsNiceFilename(argv[1])) {
    Tcl_SetResult(interp, (char*)"1", TCL_STATIC);
  } else {
    Tcl_SetResult(interp, (char*)"0", TCL_STATIC);
  }
  return TCL_OK;
}

int hd_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc != 2) {
    Tcl_AppendResult(interp, "Usage: hd filename", NULL);
    return TCL_ERROR;
  }
  const char* filename = argv[1];
  vfs_file_t file;
  if (vfs_file_open(&file, filename, LFS_O_RDONLY) < 0) {
    Tcl_AppendResult(interp, "hd: ", filename, ": No such file or directory\n", NULL);
    return TCL_ERROR;
  }
  
  unsigned char buf[16];
  uint32_t offset = 0;
  char outbuf[128];
  
  while (true) {
    lfs_ssize_t bytes = vfs_file_read(&file, buf, sizeof(buf));
    if (bytes <= 0) break;
    
    snprintf(outbuf, sizeof(outbuf), "%08lx  ", (unsigned long)offset);
    std::string line = outbuf;
    
    for (int i = 0; i < 16; i++) {
      if (i < bytes) {
        snprintf(outbuf, sizeof(outbuf), "%02x ", buf[i]);
        line += outbuf;
      } else {
        line += "   ";
      }
      if (i == 7) line += " ";
    }
    
    line += " |";
    for (int i = 0; i < bytes; i++) {
      if (buf[i] >= 32 && buf[i] < 127) {
        line += (char)buf[i];
      } else {
        line += ".";
      }
    }
    line += "|\n";
    
    Tcl_AppendResult(interp, line.c_str(), NULL);
    offset += bytes;
  }
  
  vfs_file_close(&file);
  return TCL_OK;
}

int md5sum_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " filename ?filename...?\"", (char*)NULL);
    return TCL_ERROR;
  }

  bool any_error = false;
  bool output_started = false;
  Tcl_ResetResult(interp);

  for (int i = 1; i < argc; i++) {
    coro_yield(gspoon::g_spoon_coro);
    const char* filename = argv[i];
    vfs_file_t file;
    int err = vfs_file_open(&file, filename, LFS_O_RDONLY);
    if (err < 0) {
      if (output_started) Tcl_AppendResult(interp, "\n", (char*)NULL);
      Tcl_AppendResult(interp, "md5sum: ", filename, ": No such file or directory", (char*)NULL);
      output_started = true;
      any_error = true;
      continue;
    }

    MD5_CTX ctx;
    MD5_Init(&ctx);

    uint8_t buf[256];
    bool read_error = false;
    while (true) {
      coro_yield(gspoon::g_spoon_coro);
      lfs_ssize_t bytes = vfs_file_read(&file, buf, sizeof(buf));
      if (bytes < 0) {
        if (output_started) Tcl_AppendResult(interp, "\n", (char*)NULL);
        Tcl_AppendResult(interp, "md5sum: error reading ", filename, (char*)NULL);
        output_started = true;
        any_error = true;
        read_error = true;
        break;
      }
      if (bytes == 0) break;
      MD5_Update(&ctx, buf, (size_t)bytes);
    }
    vfs_file_close(&file);

    if (!read_error) {
      unsigned char digest[16];
      MD5_Final(digest, &ctx);
      char hex[33];
      for (int j = 0; j < 16; j++) {
        snprintf(&hex[j * 2], 3, "%02x", digest[j]);
      }
      if (output_started) Tcl_AppendResult(interp, "\n", (char*)NULL);
      Tcl_AppendResult(interp, hex, "  ", filename, (char*)NULL);
      output_started = true;
    }
  }

  return any_error ? TCL_ERROR : TCL_OK;
}

int head_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  int n = 10;
  int arg_idx = 1;
  if (argc > 1 && argv[1][0] == '-') {
    n = atoi(argv[1] + 1);
    arg_idx = 2;
  }
  if (argc - arg_idx != 1) {
    Tcl_AppendResult(interp, "Usage: head [-N] filename", NULL);
    return TCL_ERROR;
  }
  const char* filename = argv[arg_idx];
  vfs_file_t file;
  if (vfs_file_open(&file, filename, LFS_O_RDONLY) < 0) {
    Tcl_AppendResult(interp, "head: ", filename, ": No such file or directory\n", NULL);
    return TCL_ERROR;
  }
  char buf[64];
  std::string line;
  int count = 0;
  while (count < n) {
    lfs_ssize_t bytes = vfs_file_read(&file, buf, sizeof(buf));
    if (bytes <= 0) break;
    for (lfs_ssize_t i = 0; i < bytes; i++) {
      if (buf[i] == '\n') {
        line += '\n';
        Tcl_AppendResult(interp, line.c_str(), NULL);
        line.clear();
        count++;
        if (count >= n) break;
      } else if (buf[i] != '\r') {
        line += buf[i];
      }
    }
  }
  if (count < n && !line.empty()) {
    Tcl_AppendResult(interp, line.c_str(), "\n", NULL);
  }
  vfs_file_close(&file);
  return TCL_OK;
}

int tail_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  int n = 10;
  int arg_idx = 1;
  if (argc > 1 && argv[1][0] == '-') {
    n = atoi(argv[1] + 1);
    arg_idx = 2;
  }
  if (argc - arg_idx != 1) {
    Tcl_AppendResult(interp, "Usage: tail [-N] filename", NULL);
    return TCL_ERROR;
  }
  const char* filename = argv[arg_idx];
  vfs_file_t file;
  if (vfs_file_open(&file, filename, LFS_O_RDONLY) < 0) {
    Tcl_AppendResult(interp, "tail: ", filename, ": No such file or directory\n", NULL);
    return TCL_ERROR;
  }
  std::vector<std::string> lines;
  char buf[64];
  std::string current_line;
  while (true) {
    lfs_ssize_t bytes = vfs_file_read(&file, buf, sizeof(buf));
    if (bytes <= 0) break;
    for (lfs_ssize_t i = 0; i < bytes; i++) {
      if (buf[i] == '\n') {
        lines.push_back(current_line);
        current_line.clear();
        if ((int)lines.size() > n) {
          lines.erase(lines.begin());
        }
      } else if (buf[i] != '\r') {
        current_line += buf[i];
      }
    }
  }
  if (!current_line.empty()) {
    lines.push_back(current_line);
    if ((int)lines.size() > n) {
      lines.erase(lines.begin());
    }
  }
  for (const auto& l : lines) {
    Tcl_AppendResult(interp, l.c_str(), "\n", NULL);
  }
  vfs_file_close(&file);
  return TCL_OK;
}

int grep_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  bool opt_n = false;
  bool opt_v = false;
  bool opt_l = false;
  bool opt_i = false;
  int arg_idx = 1;
  while (arg_idx < argc && argv[arg_idx][0] == '-') {
    for (int j = 1; argv[arg_idx][j] != '\0'; j++) {
      if (argv[arg_idx][j] == 'n') opt_n = true;
      else if (argv[arg_idx][j] == 'v') opt_v = true;
      else if (argv[arg_idx][j] == 'l') opt_l = true;
      else if (argv[arg_idx][j] == 'i') opt_i = true;
      else {
        Tcl_AppendResult(interp, "grep: invalid option -- '", argv[arg_idx]+j, "'\n", NULL);
        return TCL_ERROR;
      }
    }
    arg_idx++;
  }
  
  if (argc - arg_idx < 2) {
    Tcl_SetResult(interp, (char*)"Usage: grep [-nvli] pattern file...", TCL_STATIC);
    return TCL_ERROR;
  }
  
  const char* raw_pattern = argv[arg_idx++];
  char* pattern = (char*)ckalloc(strlen(raw_pattern) + 1);
  strcpy(pattern, raw_pattern);
  if (opt_i) {
    for (char* p = pattern; *p; p++) {
      if (isupper((unsigned char)*p)) *p = tolower((unsigned char)*p);
    }
  }
  
  regexp* prog = regcomp(pattern);
  ckfree(pattern);
  
  if (!prog) {
    Tcl_SetResult(interp, (char*)"grep: invalid regular expression", TCL_STATIC);
    return TCL_ERROR;
  }
  
  auto check_match = [&](char* l, int len) {
    if (!opt_i) {
      return regexec(prog, l) != 0;
    } else {
      std::string lower_line(l, len);
      for (int k = 0; k < len; k++) {
        lower_line[k] = tolower((unsigned char)lower_line[k]);
      }
      return regexec(prog, const_cast<char*>(lower_line.c_str())) != 0;
    }
  };
  
  bool multiple_files = (argc - arg_idx > 1);
  bool any_error = false;
  
  for (; arg_idx < argc; arg_idx++) {
    const char* filename = argv[arg_idx];
    auto node = vfs_resolve(filename);
    if (!node) {
      Tcl_AppendResult(interp, "grep: ", filename, ": No such file or directory\n", NULL);
      any_error = true;
      continue;
    }
    if (strcmp(HeuristicFileType(node), "text") != 0) {
      continue;
    }
    
    vfs_file_t file;
    int err = vfs_file_open(&file, filename, LFS_O_RDONLY);
    if (err < 0) {
      Tcl_AppendResult(interp, "grep: ", filename, ": No such file or directory\n", NULL);
      any_error = true;
      continue;
    }
    
    std::string line;
    int line_num = 1;
    char buf[64];
    bool last_was_cr = false;
    
    while (true) {
      lfs_ssize_t n = vfs_file_read(&file, buf, sizeof(buf));
      if (n < 0) {
        Tcl_AppendResult(interp, "grep: error reading ", filename, "\n", NULL);
        any_error = true;
        break;
      }
      if (n == 0) {
        if (line.length() > 0) {
          bool matched = check_match(const_cast<char*>(line.c_str()), line.length());
          if (opt_v) matched = !matched;
          if (matched) {
            if (opt_l) {
              Tcl_AppendResult(interp, filename, "\n", NULL);
              break;
            }
            if (multiple_files) {
              Tcl_AppendResult(interp, filename, ":", NULL);
            }
            if (opt_n) {
              char numbuf[32];
              snprintf(numbuf, sizeof(numbuf), "%d:", line_num);
              Tcl_AppendResult(interp, numbuf, NULL);
            }
            Tcl_AppendResult(interp, line.c_str(), "\n", NULL);
          }
        }
        break;
      }
      bool skip_file = false;
      for (lfs_ssize_t i = 0; i < n; i++) {
        char c = buf[i];
        if (c == '\n' && last_was_cr) {
          last_was_cr = false;
          continue;
        }
        if (c == '\r') {
          c = '\n';
          last_was_cr = true;
        } else {
          last_was_cr = false;
        }

        if (c == '\n') {
          bool matched = check_match(const_cast<char*>(line.c_str()), line.length());
          if (opt_v) matched = !matched;
          if (matched) {
            if (opt_l) {
              Tcl_AppendResult(interp, filename, "\n", NULL);
              skip_file = true;
              break;
            }
            if (multiple_files) {
              Tcl_AppendResult(interp, filename, ":", NULL);
            }
            if (opt_n) {
              char numbuf[32];
              snprintf(numbuf, sizeof(numbuf), "%d:", line_num);
              Tcl_AppendResult(interp, numbuf, NULL);
            }
            Tcl_AppendResult(interp, line.c_str(), "\n", NULL);
          }
          line.clear();
          line_num++;
        } else {
          line += c;
        }
      }
      if (skip_file) break;
    }
    vfs_file_close(&file);
  }
  
  ckfree((char*)prog);
  
  return any_error ? TCL_ERROR : TCL_OK;
}

int glob_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " pattern ?pattern...?\"", NULL);
    return TCL_ERROR;
  }
  
  Tcl_ResetResult(interp);
  
  for (int i = 1; i < argc; i++) {
    std::vector<std::string> matches = glob(argv[i]);
    for (size_t j = 0; j < matches.size(); j++) {
      Tcl_AppendElement(interp, const_cast<char*>(matches[j].c_str()), 0);
    }
  }
  
  return TCL_OK;
}

int lmap_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  int listArgc, i, v, result;
  char **listArgv;
  int varArgc;
  char **varArgv;
  
  if (argc != 4) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
      " varList list command\"", (char *) NULL);
    return TCL_ERROR;
  }
  
  result = Tcl_SplitList(interp, argv[1], &varArgc, &varArgv);
  if (result != TCL_OK) {
    return result;
  }
  if (varArgc == 0) {
    Tcl_AppendResult(interp, "empty variable list", (char *) NULL);
    ckfree((char *) varArgv);
    return TCL_ERROR;
  }
  
  result = Tcl_SplitList(interp, argv[2], &listArgc, &listArgv);
  if (result != TCL_OK) {
    ckfree((char *) varArgv);
    return result;
  }
  if (listArgc % varArgc != 0) {
    Tcl_AppendResult(interp, "list length is not a multiple of variable list length", (char *) NULL);
    ckfree((char *) varArgv);
    ckfree((char *) listArgv);
    return TCL_ERROR;
  }
  
  std::vector<std::string> results;
  
  for (i = 0; i < listArgc; i += varArgc) {
    for (v = 0; v < varArgc; v++) {
      if (Tcl_SetVar(interp, varArgv[v], listArgv[i + v], 0) == NULL) {
        Tcl_SetResult(interp, (char*)"couldn't set loop variable", TCL_STATIC);
        result = TCL_ERROR;
        goto done;
      }
    }
    
    result = Tcl_Eval(interp, argv[3], 0, (char **) NULL);
    if (result != TCL_OK) {
      if (result == TCL_CONTINUE) {
        result = TCL_OK;
        continue;
      } else if (result == TCL_BREAK) {
        result = TCL_OK;
        break;
      } else if (result == TCL_ERROR) {
        char msg[100];
        sprintf(msg, "\n    (\"lmap\" body line %d)", interp->errorLine);
        Tcl_AddErrorInfo(interp, msg);
        break;
      } else {
        break;
      }
    }
    results.push_back(interp->result ? interp->result : "");
  }
done:
  ckfree((char *) varArgv);
  ckfree((char *) listArgv);
  
  if (result == TCL_OK) {
    Tcl_ResetResult(interp);
    for (size_t j = 0; j < results.size(); j++) {
      Tcl_AppendElement(interp, const_cast<char*>(results[j].c_str()), 0);
    }
  }
  return result;
}


int lzip_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
      " list1 ?list2...?\"", (char *) NULL);
    return TCL_ERROR;
  }
  
  int num_lists = argc - 1;
  std::vector<int> list_lengths(num_lists);
  std::vector<char**> list_elements(num_lists);
  
  int max_length = 0;
  for (int i = 0; i < num_lists; i++) {
    int list_argc;
    char **list_argv;
    int result = Tcl_SplitList(interp, argv[i + 1], &list_argc, &list_argv);
    if (result != TCL_OK) {
      for (int k = 0; k < i; k++) {
        ckfree((char*)list_elements[k]);
      }
      return result;
    }
    list_lengths[i] = list_argc;
    list_elements[i] = list_argv;
    if (list_argc > max_length) {
      max_length = list_argc;
    }
  }
  
  Tcl_ResetResult(interp);
  
  std::vector<char*> sub_argv(num_lists);
  char empty_str[] = "";
  
  for (int i = 0; i < max_length; i++) {
    for (int j = 0; j < num_lists; j++) {
      if (i < list_lengths[j]) {
        sub_argv[j] = list_elements[j][i];
      } else {
        sub_argv[j] = empty_str;
      }
    }
    char *merged = Tcl_Merge(num_lists, sub_argv.data());
    Tcl_AppendElement(interp, merged, 0);
    ckfree(merged);
  }
  
  for (int i = 0; i < num_lists; i++) {
    ckfree((char*)list_elements[i]);
  }
  
  return TCL_OK;
}



// Free proc for result buffers obtained from plain malloc/TryAlloc (see the note at the call site).
static void tcl_free_malloced(char* p) { free(p); }

int minizip_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 3) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " subcommand zipname ?args...?\"", (char *) NULL);
    return TCL_ERROR;
  }
  
  const char* subcmd = argv[1];
  const char* zipname = argv[2];
  
  vfs_file_t file;
  int err = vfs_file_open(&file, zipname, LFS_O_RDONLY);
  if (err < 0) {
    Tcl_AppendResult(interp, "zip: cannot open ", zipname, (char *) NULL);
    return TCL_ERROR;
  }
  
  struct vfs_info info;
  if (vfs_stat(zipname, &info) < 0) {
    vfs_file_close(&file);
    Tcl_AppendResult(interp, "zip: cannot stat ", zipname, (char *) NULL);
    return TCL_ERROR;
  }
  
  mz_zip_archive zip;
  mz_zip_zero_struct(&zip);
  zip.m_pRead = littlefs_zip_read_func;
  zip.m_pIO_opaque = file.node.get();
  
  if (!mz_zip_reader_init(&zip, info.size, 0)) {
    vfs_file_close(&file);
    Tcl_AppendResult(interp, "zip: failed to read zip archive", (char *) NULL);
    return TCL_ERROR;
  }
  
  int return_code = TCL_OK;
  
  if (strcmp(subcmd, "names") == 0) {
    Tcl_ResetResult(interp);
    mz_uint num_files = mz_zip_reader_get_num_files(&zip);
    for (mz_uint i = 0; i < num_files; i++) {
      mz_zip_archive_file_stat file_stat;
      if (!mz_zip_reader_file_stat(&zip, i, &file_stat)) continue;
      Tcl_AppendElement(interp, file_stat.m_filename, 0);
    }
  } else if (strcmp(subcmd, "get") == 0) {
    if (argc != 4) {
      Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                       " get zipname membername\"", (char *) NULL);
      return_code = TCL_ERROR;
    } else {
      const char* membername = argv[3];
      // The result of `zip get` is a Tcl string, so the member must fit in memory (once, not three times
      // as in v4).  Big members: stream them with cat/md5/source on  name.zip!/member  instead.
      int idx = mz_zip_reader_locate_file(&zip, membername, nullptr, 0);
      mz_zip_archive_file_stat st;
      if (idx < 0 || !mz_zip_reader_file_stat(&zip, idx, &st)) {
        Tcl_AppendResult(interp, "zip: failed to extract member ", membername, (char *) NULL);
        return_code = TCL_ERROR;
      } else {
        // Allocate and CHECK (never trust a free-memory estimate); on this platform malloc returns NULL.
        char* buf = (char*)TryAlloc((size_t)st.m_uncomp_size + 1);
        if (!buf) {
          char msg[96];
          snprintf(msg, sizeof msg, " (%u bytes) is too big for memory; use cat/md5/source on name.zip!/member",
                   (unsigned)st.m_uncomp_size);
          Tcl_AppendResult(interp, "zip: member ", membername, msg, (char *) NULL);
          return_code = TCL_ERROR;
        } else if (!mz_zip_reader_extract_to_mem(&zip, idx, buf, (size_t)st.m_uncomp_size, 0)) {
          free(buf);
          Tcl_AppendResult(interp, "zip: failed to extract member ", membername, (char *) NULL);
          return_code = TCL_ERROR;
        } else {
          buf[st.m_uncomp_size] = '\0';
          // NOT (Tcl_FreeProc*)free: Tcl treats exactly that value as TCL_DYNAMIC ("ckfree it"), and under
          // TCL_MEM_DEBUG ckfree would read a debug header our malloc buffer does not have (heap corruption).
          Tcl_SetResult(interp, buf, tcl_free_malloced);
        }
      }
    }
  } else {
    Tcl_AppendResult(interp, "bad option \"", subcmd, "\": must be names or get", (char *) NULL);
    return_code = TCL_ERROR;
  }
  
  mz_zip_reader_end(&zip);
  vfs_file_close(&file);
  
  return return_code;
}

int puts_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc != 2 && argc != 3) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " s ?fd?\"", NULL);
    return TCL_ERROR;
  }
  
  const char* s = argv[1];
  const char* fd = (argc == 3) ? argv[2] : "tty";
  
  bool out_tether = false;
  bool out_coco = false;
  
  if (strcmp(fd, "tether") == 0) {
    out_tether = true;
  } else if (strcmp(fd, "coco") == 0) {
    out_coco = true;
  } else if (strcmp(fd, "tty") == 0) {
    out_tether = true;
    out_coco = true;
  } else {
    Tcl_AppendResult(interp, "bad fd: must be tether, coco, or tty", NULL);
    return TCL_ERROR;
  }
  
  for (const char* p = s; *p; p++) {
    if (out_tether) cobs_putchar(*p);
    if (out_coco) console::emit_char(*p);
  }
  if (out_tether) cobs_putchar('\n');
  if (out_coco) console::emit_char('\n');
  
  return TCL_OK;
}

static int k_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
                 char** argv) {
  if (argc > 1) {
    Tcl_SetResult(interp, (char*)argv[1], TCL_VOLATILE);
  } else {
    Tcl_SetResult(interp, (char*)"", TCL_STATIC);
  }
  return TCL_OK;
}

static int iota_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
                    char** argv) {
  if (argc != 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0], " n\"", (char*)NULL);
    return TCL_ERROR;
  }
  
  int n = atoi(argv[1]);
  if (n < 1) {
    return TCL_OK;
  }
  
  for (int i = 0; i < n; i++) {
    char buf[32];
    snprintf(buf, sizeof(buf), "%d", i);
    Tcl_AppendElement(interp, buf, 0);
  }
  
  return TCL_OK;
}

static long source_read_chunk(void* ctx, char* buf, size_t n) {
  return (long)vfs_file_read((vfs_file_t*)ctx, buf, (lfs_size_t)n);
}

static int source_cmd(ClientData clientData, Tcl_Interp* interp, int argc,
                      char** argv) {
  if (argc != 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0], " fileName\"", (char*)NULL);
    return TCL_ERROR;
  }
  
  const char* filename = argv[1];
  
  struct vfs_info info;
  if (vfs_stat(filename, &info) < 0) {
    Tcl_AppendResult(interp, "couldn't read file \"", filename, "\": no such file or directory", (char*)NULL);
    return TCL_ERROR;
  }
  
  vfs_file_t file;
  int err = vfs_file_open(&file, filename, LFS_O_RDONLY);
  if (err < 0) {
    Tcl_AppendResult(interp, "couldn't read file \"", filename, "\": no such file or directory", (char*)NULL);
    return TCL_ERROR;
  }
  
  // Spec S38: evaluate one command at a time instead of slurping the whole file into a ckalloc buffer
  // (see tcl_stream.h; tested on the host against Tcl_Eval of the whole text).  The file stays open while
  // its commands run; it is closed on every exit path, including `bye`.
  int result = TclEvalStream(interp, source_read_chunk, &file);
  vfs_file_close(&file);
  
  if (result == TCL_OK) {
    Tcl_SetResult(interp, (char*)"", TCL_STATIC);
  }
  
  return result;
}

static inline bool is_space(char c) {
    return c == ' ' || c == '\t' || c == '\n' || c == '\r';
}
static inline void trim_string(std::string &s) {
    auto start = s.begin();
    while (start != s.end() && is_space(*start)) start++;
    s.erase(s.begin(), start);
    auto end = s.rbegin();
    while (end != s.rend() && is_space(*end)) end++;
    s.erase(end.base(), s.end());
}

static const size_t kMultifileMaxBytes = 16 * 1024;   // policy limit; see multifile_cmd

int multifile_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 5) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " subcommand left right filename ?args...?\"", (char *) NULL);
    return TCL_ERROR;
  }
  
  const char* subcmd = argv[1];
  const char* left = argv[2];
  const char* right = argv[3];
  const char* filename = argv[4];
  
  std::string left_str = left;
  std::string right_str = right;
  
  vfs_file_t file;
  int err = vfs_file_open(&file, filename, LFS_O_RDONLY);
  if (err < 0) {
    Tcl_AppendResult(interp, "multifile: cannot open ", filename, (char *) NULL);
    return TCL_ERROR;
  }
  
  struct vfs_info info;
  if (vfs_stat(filename, &info) < 0) {
    vfs_file_close(&file);
    Tcl_AppendResult(interp, "multifile: cannot stat ", filename, (char *) NULL);
    return TCL_ERROR;
  }
  
  // multifile is for small text documents.  The std::string/std::vector below panic (with a message) if memory
  // runs out, so refuse anything beyond a fixed policy limit instead of relying on a free-memory estimate.
  if (info.size > kMultifileMaxBytes) {
    vfs_file_close(&file);
    Tcl_AppendResult(interp, "multifile: ", filename, " is too big (limit 16384 bytes)", (char *) NULL);
    return TCL_ERROR;
  }
  std::string content(info.size, '\0');
  lfs_ssize_t read_res = vfs_file_read(&file, &content[0], info.size);
  vfs_file_close(&file);
  
  if (read_res < 0) {
    Tcl_AppendResult(interp, "multifile: failed to read ", filename, (char *) NULL);
    return TCL_ERROR;
  }
  
  std::vector<std::string> lines;
  size_t start = 0;
  while (start < content.size()) {
    size_t end = content.find('\n', start);
    if (end == std::string::npos) end = content.size();
    std::string line = content.substr(start, end - start);
    if (!line.empty() && line.back() == '\r') line.pop_back();
    lines.push_back(line);
    start = end + 1;
  }
  
  std::string current_header = "";
  
  if (strcmp(subcmd, "names") == 0) {
    Tcl_ResetResult(interp);
    std::vector<std::string> seen_headers;
    bool empty_has_body = false;
    
    for (std::string line : lines) {
      trim_string(line);
      if (line.empty() || line[0] == '#') continue;
      
      if (line.length() >= left_str.length() + right_str.length() && 
          line.compare(0, left_str.length(), left_str) == 0 &&
          line.compare(line.length() - right_str.length(), right_str.length(), right_str) == 0) {
        std::string header = line.substr(left_str.length(), line.length() - left_str.length() - right_str.length());
        trim_string(header);
        current_header = header;
        bool seen = false;
        for (const auto& h : seen_headers) if (h == header) seen = true;
        if (!seen) seen_headers.push_back(header);
      } else {
        if (current_header.empty()) {
          empty_has_body = true;
        }
      }
    }
    
    if (empty_has_body) {
      Tcl_AppendElement(interp, (char*)"", 0);
    }
    for (const auto& h : seen_headers) {
      Tcl_AppendElement(interp, (char*)h.c_str(), 0);
    }
    
  } else if (strcmp(subcmd, "get") == 0) {
    if (argc != 6) {
      Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                       " get left right filename header\"", (char *) NULL);
      return TCL_ERROR;
    }
    
    const char* target_header = argv[5];
    std::string result_body;
    
    for (std::string line : lines) {
      std::string orig_line = line;
      std::string trimmed = line;
      trim_string(trimmed);
      
      if (trimmed.empty() || trimmed[0] == '#') continue;
      
      if (trimmed.length() >= left_str.length() + right_str.length() && 
          trimmed.compare(0, left_str.length(), left_str) == 0 &&
          trimmed.compare(trimmed.length() - right_str.length(), right_str.length(), right_str) == 0) {
        std::string header = trimmed.substr(left_str.length(), trimmed.length() - left_str.length() - right_str.length());
        trim_string(header);
        current_header = header;
      } else {
        if (current_header == target_header) {
          if (!result_body.empty()) result_body += "\n";
          result_body += orig_line;
        }
      }
    }
    
    Tcl_SetResult(interp, (char*)result_body.c_str(), TCL_VOLATILE);
    
  } else {
    Tcl_AppendResult(interp, "bad option \"", argv[1],
                     "\": must be names or get", (char *) NULL);
    return TCL_ERROR;
  }
  
  return TCL_OK;
}

extern void get_system_time(uint32_t *out_sec, uint32_t *out_ms);

int clock_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " subcommand ?arg ...?\"", (char *) NULL);
    return TCL_ERROR;
  }

  if (strcmp(argv[1], "seconds") == 0) {
    if (argc != 2) {
      Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                       " seconds\"", (char *) NULL);
      return TCL_ERROR;
    }
    uint32_t secs, ms;
    get_system_time(&secs, &ms);
    char buf[64];
    snprintf(buf, sizeof(buf), "%u %u", (unsigned int)secs, (unsigned int)ms);
    Tcl_SetResult(interp, buf, TCL_VOLATILE);
  } else {
    Tcl_AppendResult(interp, "bad option \"", argv[1],
                     "\": must be seconds", (char *) NULL);
    return TCL_ERROR;
  }
  return TCL_OK;
}

int bye_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc > 1) {
    Tcl_SetResult(interp, argv[1], TCL_VOLATILE);
  }
  // TCL_BYE signals "Exit The REPL" to BackgroundSpoonFeeder
  return TCL_BYE;
}

int sleep_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc != 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"sleep seconds\"", (char *) NULL);
    return TCL_ERROR;
  }
  
  double seconds;
  if (Tcl_GetDouble(interp, argv[1], &seconds) != TCL_OK) {
    return TCL_ERROR;
  }
  
  gspoon::SleepMillis(gspoon::g_spoon_coro, (uint64_t)(seconds * 1000.0));
  
  return TCL_OK;
}

// Resolve a .pak file or unpacked directory relative to CWD (or absolute path).
static bool resolve_pak_path(const char* name, std::string* out_filepath, std::string* out_dir) {
  if (!name || !name[0]) return false;
  std::string cand = vfs_normalize_path(name);
  struct vfs_info st;
  if (vfs_stat(cand, &st) != 0) return false;
  std::string dir = (st.type == LFS_TYPE_DIR) ? cand : (cand + "!");
  struct vfs_info run_st;
  if (vfs_stat(dir + "/run.tcl", &run_st) != 0) return false;
  *out_filepath = cand;
  *out_dir = dir;
  return true;
}

// Per-launch drive overrides captured from `launch <pak> drive0=... vhd0=...` argv tokens
// and applied after `run.tcl` inside `sync_tcl_config_paths()` at `bye`.
struct PakDriveOverrides {
  char drive0[128];
  char drive1[128];
  char drive2[128];
  char drive3[128];
  char vhd0[128];
  char vhd1[128];
  char sdc_root[128];
  char run_mode[64];
  int8_t cold_boot;  // -1 = unset, 0 = warm, 1 = cold on launch, 2 = cold on launch + every RESET#
  int8_t trace_mode; // -1 = unset, 0..4 = TraceMode
};
static PakDriveOverrides g_pak_drive_overrides = {};

static inline bool capture_pak_drive_override(const char* arg) {
  if (!arg) return false;
  if (strcmp(arg, "cold") == 0) {
    g_pak_drive_overrides.cold_boot = 2;
    return true;
  }
  if (strcmp(arg, "warm") == 0) {
    g_pak_drive_overrides.cold_boot = 0;
    return true;
  }
  const char* eq = strchr(arg, '=');
  if (!eq || eq == arg) return false;
  size_t klen = (size_t)(eq - arg);
  const char* val = eq + 1;
  if (klen == 3 && !strncasecmp(arg, "run", 3)) {
    if (val[0] == '\0' || !strcasecmp(val, "none")) {
      strcpy(g_pak_drive_overrides.run_mode, "none");
    } else if (!strcasecmp(val, "auto")) {
      strcpy(g_pak_drive_overrides.run_mode, "auto");
    } else if (!strcasecmp(val, "fuji")) {
      strcpy(g_pak_drive_overrides.run_mode, "fuji");
    } else if (!strcasecmp(val, "lobby")) {
      strcpy(g_pak_drive_overrides.run_mode, "lobby");
    } else if (!strcasecmp(val, "dos")) {
      strcpy(g_pak_drive_overrides.run_mode, "dos");
    } else if (!strcasecmp(val, "sdcx")) {
      strcpy(g_pak_drive_overrides.run_mode, "sdcx");
    } else {
      strncpy(g_pak_drive_overrides.run_mode, val, sizeof(g_pak_drive_overrides.run_mode) - 1);
      g_pak_drive_overrides.run_mode[sizeof(g_pak_drive_overrides.run_mode) - 1] = '\0';
    }
    return true;
  }
  if (val[0] == '\0') return false;
  if (klen == 5 && !strncmp(arg, "trace", 5)) {
    TraceMode tm = TRACE_NONE;
    if (ParseTraceMode(val, &tm)) {
      g_pak_drive_overrides.trace_mode = (int8_t)tm;
      return true;
    }
    return false;
  }
  char* dst = nullptr;
  size_t cap = 0;
  if ((klen == 6 && !strncmp(arg, "drive0", 6)) || (klen == 2 && !strncmp(arg, "d0", 2))) {
    dst = g_pak_drive_overrides.drive0; cap = sizeof(g_pak_drive_overrides.drive0);
  } else if ((klen == 6 && !strncmp(arg, "drive1", 6)) || (klen == 2 && !strncmp(arg, "d1", 2))) {
    dst = g_pak_drive_overrides.drive1; cap = sizeof(g_pak_drive_overrides.drive1);
  } else if ((klen == 6 && !strncmp(arg, "drive2", 6)) || (klen == 2 && !strncmp(arg, "d2", 2))) {
    dst = g_pak_drive_overrides.drive2; cap = sizeof(g_pak_drive_overrides.drive2);
  } else if ((klen == 6 && !strncmp(arg, "drive3", 6)) || (klen == 2 && !strncmp(arg, "d3", 2))) {
    dst = g_pak_drive_overrides.drive3; cap = sizeof(g_pak_drive_overrides.drive3);
  } else if (klen == 4 && !strncmp(arg, "vhd0", 4)) {
    dst = g_pak_drive_overrides.vhd0; cap = sizeof(g_pak_drive_overrides.vhd0);
  } else if (klen == 4 && !strncmp(arg, "vhd1", 4)) {
    dst = g_pak_drive_overrides.vhd1; cap = sizeof(g_pak_drive_overrides.vhd1);
  } else if ((klen == 3 && !strncmp(arg, "sdc", 3)) || (klen == 8 && !strncmp(arg, "sdc_root", 8))) {
    dst = g_pak_drive_overrides.sdc_root; cap = sizeof(g_pak_drive_overrides.sdc_root);
  } else {
    return false;
  }
  strncpy(dst, val, cap - 1);
  dst[cap - 1] = '\0';
  return true;
}

static inline void apply_pak_drive_overrides(Tcl_Interp* interp) {
  auto apply_one = [&](const char* key, const char* ov, char* dst, size_t cap) {
    if (ov[0] == '\0') return;
    strncpy(dst, ov, cap - 1);
    dst[cap - 1] = '\0';
    if (interp) {
      Tcl_SetVar2(interp, (char*)"Config", (char*)key, (char*)dst, TCL_GLOBAL_ONLY);
    }
  };
  apply_one("drive0", g_pak_drive_overrides.drive0, g_config.drive0, sizeof(g_config.drive0));
  apply_one("drive1", g_pak_drive_overrides.drive1, g_config.drive1, sizeof(g_config.drive1));
  apply_one("drive2", g_pak_drive_overrides.drive2, g_config.drive2, sizeof(g_config.drive2));
  apply_one("drive3", g_pak_drive_overrides.drive3, g_config.drive3, sizeof(g_config.drive3));
  apply_one("vhd0",     g_pak_drive_overrides.vhd0,     g_config.vhd0,     sizeof(g_config.vhd0));
  apply_one("vhd1",     g_pak_drive_overrides.vhd1,     g_config.vhd1,     sizeof(g_config.vhd1));
  apply_one("sdc_root", g_pak_drive_overrides.sdc_root, g_config.sdc_root, sizeof(g_config.sdc_root));
  if (g_pak_drive_overrides.cold_boot >= 0) {
    g_config.cold_boot = (uint8_t)g_pak_drive_overrides.cold_boot;
    if (interp) {
      char cb_buf[4];
      snprintf(cb_buf, sizeof(cb_buf), "%u", (unsigned)g_config.cold_boot);
      Tcl_SetVar2(interp, (char*)"Config", (char*)"cold_boot", cb_buf, TCL_GLOBAL_ONLY);
    }
  }
  if (g_pak_drive_overrides.trace_mode >= 0) {
    g_config.trace = (TraceMode)g_pak_drive_overrides.trace_mode;
    if (interp) {
      Tcl_SetVar2(interp, (char*)"Config", (char*)"trace",
                  (char*)TraceModeName(g_config.trace), TCL_GLOBAL_ONLY);
    }
  }
}

using DetectedHostFn = const char* (*)();
inline DetectedHostFn g_detected_host_fn = nullptr;
inline volatile uint16_t g_boot_detected_reset_pc = 0;

static inline const char* get_default_host_name() {
  if (g_detected_host_fn) return g_detected_host_fn();
  if (strcmp(BOOT_BOARD_NAME, "tfr911h") == 0) return "tfr911h";
  return "coco2";
}

static inline void update_tcl_host_vars(Tcl_Interp* interp) {
  if (!interp) return;
  Tcl_SetVar(interp, (char*)"board", const_cast<char*>(BOOT_BOARD_NAME), TCL_GLOBAL_ONLY);
  Tcl_SetVar(interp, (char*)"default_host", const_cast<char*>(get_default_host_name()), TCL_GLOBAL_ONLY);
  char pc_buf[8];
  snprintf(pc_buf, sizeof(pc_buf), "%04x", (unsigned)g_boot_detected_reset_pc);
  Tcl_SetVar(interp, (char*)"detected_reset_pc", pc_buf, TCL_GLOBAL_ONLY);
}

int launch_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  if (argc < 2) {
    Tcl_AppendResult(interp, "wrong # args: should be \"", argv[0],
                     " pak ?arg ...?\"", (char*)NULL);
    return TCL_ERROR;
  }

  std::string pak_filepath, pak_dir;
  if (!resolve_pak_path(argv[1], &pak_filepath, &pak_dir)) {
    Tcl_AppendResult(interp, argv[0], ": cannot find pak \"", argv[1],
                     "\" (or missing run.tcl)", (char*)NULL);
    return TCL_ERROR;
  }

  memset(&g_pak_drive_overrides, 0, sizeof(g_pak_drive_overrides));
  strcpy(g_pak_drive_overrides.run_mode, "auto");
  g_pak_drive_overrides.cold_boot = -1;
  g_pak_drive_overrides.trace_mode = -1;
  std::vector<char*> filtered_argv;
  for (int i = 2; i < argc; i++) {
    if (strcmp(argv[i], "trace") == 0 && i + 1 < argc) {
      TraceMode tm = TRACE_NONE;
      if (ParseTraceMode(argv[i + 1], &tm)) {
        g_pak_drive_overrides.trace_mode = (int8_t)tm;
        i++;
        continue;
      }
    }
    if (!capture_pak_drive_override(argv[i])) {
      filtered_argv.push_back(argv[i]);
    }
  }

  int pak_argc = (int)filtered_argv.size();
  char argc_buf[16];
  snprintf(argc_buf, sizeof(argc_buf), "%d", pak_argc);

  Tcl_SetVar(interp, (char*)"pak_filepath", const_cast<char*>(pak_filepath.c_str()), TCL_GLOBAL_ONLY);
  Tcl_SetVar(interp, (char*)"pak_dir", const_cast<char*>(pak_dir.c_str()), TCL_GLOBAL_ONLY);
  Tcl_SetVar(interp, (char*)"run_mode", g_pak_drive_overrides.run_mode, TCL_GLOBAL_ONLY);
  update_tcl_host_vars(interp);
  Tcl_SetVar(interp, (char*)"argc", argc_buf, TCL_GLOBAL_ONLY);
  if (pak_argc > 0) {
    char* merged = Tcl_Merge(pak_argc, filtered_argv.data());
    Tcl_SetVar(interp, (char*)"argv", merged, TCL_GLOBAL_ONLY);
    ckfree(merged);
  } else {
    Tcl_SetVar(interp, (char*)"argv", (char*)"", TCL_GLOBAL_ONLY);
  }

  std::string run_tcl = pak_dir + "/run.tcl";
  char* src_argv[2] = {const_cast<char*>("source"), const_cast<char*>(run_tcl.c_str())};
  return source_cmd(clientData, interp, 2, src_argv);
}

// autotype [-delay MS] [-cps N] [-file VFS_PATH | text]
// Queues keystrokes into keyboard_injector (with optional startup delay) so
// CoCo BASIC / DECB targets automatically type commands after bye launches Core 1.
int autotype_cmd(ClientData clientData, Tcl_Interp* interp, int argc, char* argv[]) {
  uint32_t delay_ms = 0;
  double cps = 5.0;
  const char* file_path = nullptr;
  int i = 1;
  while (i < argc && argv[i][0] == '-') {
    if (strcmp(argv[i], "-delay") == 0 && i + 1 < argc) {
      int d = atoi(argv[i + 1]);
      if (d > 0) delay_ms = (uint32_t)d;
      i += 2;
    } else if (strcmp(argv[i], "-cps") == 0 && i + 1 < argc) {
      double v = atof(argv[i + 1]);
      if (v > 0.1) cps = v;
      i += 2;
    } else if (strcmp(argv[i], "-file") == 0 && i + 1 < argc) {
      file_path = argv[i + 1];
      i += 2;
    } else if (strcmp(argv[i], "--") == 0) {
      i++;
      break;
    } else {
      Tcl_AppendResult(interp, "autotype: unknown option \"", argv[i], "\"", (char*)NULL);
      return TCL_ERROR;
    }
  }

  std::string text;
  if (file_path) {
    vfs_file_t f;
    if (vfs_file_open(&f, file_path, LFS_O_RDONLY) < 0) {
      Tcl_AppendResult(interp, "autotype: cannot open ", file_path, (char*)NULL);
      return TCL_ERROR;
    }
    char buf[128];
    while (text.size() < 512) {
      lfs_ssize_t n = vfs_file_read(&f, buf, sizeof(buf));
      if (n <= 0) break;
      text.append(buf, (size_t)n);
    }
    vfs_file_close(&f);
  } else if (i < argc) {
    text = argv[i];
  } else {
    Tcl_AppendResult(interp, "wrong # args: should be \"autotype ?-delay ms? ?-cps n? ?-file path | text?\"", (char*)NULL);
    return TCL_ERROR;
  }

  // Convert \r / \n escape sequences if passed literally as two chars from Tcl
  uint16_t half_ticks = (uint16_t)(1000.0 / (2.0 * cps * 20.0));
  if (half_ticks < 1) half_ticks = 1;
  if (delay_ms > 0) {
    keyboard_injector::set_initial_delay_ms(delay_ms);
  }
  keyboard_injector::queue_string(text, half_ticks, half_ticks);
  return TCL_OK;
}

inline int boot_pak_from_request(Tcl_Interp* interp, const BootRequest& req) {
  std::vector<std::string> args;
  args.push_back("launch");
  args.push_back(req.pak_path);
  uint16_t pos = 0;
  while (pos < req.argv_len) {
    uint16_t start = pos;
    while (pos < req.argv_len && req.argv_buf[pos] != '\0') pos++;
    if (pos > start) {
      args.emplace_back(req.argv_buf + start, pos - start);
    }
    pos++;  // skip NUL
  }
  std::vector<char*> c_argv;
  c_argv.reserve(args.size());
  for (auto& s : args) c_argv.push_back(const_cast<char*>(s.c_str()));
  return launch_cmd(NULL, interp, (int)c_argv.size(), c_argv.data());
}

void register_tcl_commands(Tcl_Interp* interp) {
  // Spec S49: a script that eats the heap gets a Tcl error ("out of memory") at its next command,
  // instead of ckalloc panicking and the board rebooting.
  Tcl_LowMemoryHook = []() -> int { return HeapIsLow() ? 1 : 0; };
  // Register commands from littlefs.h
  Tcl_CreateCommand(interp, (char*)"menu", menu_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"clock", clock_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"ls", ls_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"find", find_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"mkdir", mkdir_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"rmdir", rmdir_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"echo", echo_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"cp", cp_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"rsync-a", rsync_a_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"mv", mv_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"rm", rm_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"cat", cat_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"wc", wc_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"cd", cd_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"pwd", pwd_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"df", df_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"du", du_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"fs", fs_cmd, NULL, NULL);

  // Register commands from tcl_commands.h
  Tcl_CreateCommand(interp, (char*)"file", file_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"which-file", which_file_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"nice", nice_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"grep", grep_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"puts", puts_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"glob", glob_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"lmap", lmap_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"lzip", lzip_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"zip", minizip_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"multifile", multifile_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"k", k_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"iota", iota_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"source", source_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"edit", editor_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"head", head_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"tail", tail_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"hd", hd_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"md5", md5sum_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"centipede", centipede_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"bye", bye_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"sleep", sleep_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"launch", launch_cmd, NULL, NULL);
  Tcl_CreateCommand(interp, (char*)"autotype", autotype_cmd, NULL, NULL);

  // Global board & detected host identifiers for .pak run.tcl and /rc/modeN.tcl scripts
  update_tcl_host_vars(interp);

  // Populate global Tcl array 'Label'
  FlashLabel::PopulateTclArray(interp);
}

#endif  // FIRMWARE_PIO_TCL_COMMANDS_H_
