if {[info exists default_host]} { set host $default_host } elseif {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
if {![info exists run_mode]} { set run_mode auto }
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
eval "on $host run rsbasic for coco3 with e1 with info with rtc$ram_opt"
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(disk_rom) "$pak_dir/hdbsdc.rom"
if {[string compare $run_mode none] == 0 || [string compare $run_mode ""] == 0} {
  set Config(sdc_skip_startup) 1
}
if {[string compare [file /sdc] directory] == 0} {
  set Config(sdc_root) "/sdc"
  set Config(vhd0)     ""
  set Config(vhd1)     ""
} else {
  set Config(vhd0)   [which-file /pak/rw/hdb_sdc0.vhd "$pak_dir/hdb_sdc0.vhd"]
  set Config(vhd1)   [which-file /pak/rw/hdb_sdc1.vhd "$pak_dir/hdb_sdc1.vhd"]
}
set Config(drive0) [which-file /pak/rw/floppy0.dsk  "$pak_dir/floppy0.dsk"]
set Config(drive1) [which-file /pak/rw/floppy1.dsk  "$pak_dir/floppy1.dsk"]
if {[string compare $run_mode dos] == 0} {
  autotype -delay 2500 "DOS\r"
}
bye
