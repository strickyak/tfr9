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
set Config(drive0) [which-file /pak/rw/coco3_basic.dsk "$pak_dir/coco3_basic.dsk"]
if {[string compare $run_mode dos] == 0} {
  autotype -delay 2500 "DOS\r"
} elseif {[string compare $run_mode auto] != 0 && [string compare $run_mode none] != 0 && [string compare $run_mode ""] != 0} {
  autotype -delay 2500 "RUN \"$run_mode\"\r"
}
bye
