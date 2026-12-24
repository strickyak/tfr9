if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
if {![info exists run_mode]} { set run_mode auto }
set becker_opt " with becker over usb"
set use_hat 0
foreach arg $argv {
  if {[string compare $arg hat] == 0} {
    set becker_opt " with becker"
    set use_hat 1
  }
}
eval "on $host run rsbasic for coco2 with e1$becker_opt with info with rtc"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(disk_rom) "$pak_dir/hdbdw3bckt.rom"
set Config(drive0) [which-file /pak/rw/floppy0.dsk "$pak_dir/floppy0.dsk"]
set Config(drive1) [which-file /pak/rw/floppy1.dsk "$pak_dir/floppy1.dsk"]
if {$use_hat} {
  if {[string compare $run_mode fuji] == 0} {
    set Config(becker_init) fuji
  } elseif {[string compare $run_mode lobby] == 0} {
    set Config(becker_init) lobby
  }
}
if {[string compare $run_mode dos] == 0} {
  autotype -delay 2500 "DOS\r"
}
bye
