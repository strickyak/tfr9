if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set becker_opt " with becker over usb"
foreach arg $argv {
  if {[string compare $arg hat] == 0} { set becker_opt " with becker" }
}
eval "on $host run rsbasic for coco2 with e1$becker_opt with info with rtc"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(disk_rom) "$pak_dir/hdbdw3bckt.rom"
set Config(drive0) [which-file /pak/rw/floppy0.dsk "$pak_dir/floppy0.dsk"]
set Config(drive1) [which-file /pak/rw/floppy1.dsk "$pak_dir/floppy1.dsk"]
bye
