if {[info exists default_host]} { set host $default_host } elseif {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
if {![info exists run_mode]} { set run_mode auto }
set ram_opt ""
set becker_opt " with becker over usb"
set use_hat 0
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg hat] == 0} {
    set becker_opt " with becker"
    set use_hat 1
  }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
eval "on $host run rsbasic for coco3 with e1$becker_opt with info with rtc$ram_opt"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(disk_rom) "$pak_dir/hdbdw3bc3t.rom"
set Config(drive0) [which-file /pak/rw/floppy0.dsk "$pak_dir/floppy0.dsk"]
set Config(drive1) [which-file /pak/rw/floppy1.dsk "$pak_dir/floppy1.dsk"]
if {[string compare $run_mode fuji] == 0 || [string compare $run_mode lobby] == 0} {
  set Config(cold_boot) 1
  if {$use_hat} {
    set Config(becker_init) $run_mode
  }
}
if {[string compare $run_mode dos] == 0} {
  autotype -delay 2500 "DOS\r"
}
bye
