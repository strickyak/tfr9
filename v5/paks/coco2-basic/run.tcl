if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
if {![info exists run_mode]} { set run_mode auto }
on $host run rsbasic for coco2 with e1 with info with rtc
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/coco2_basic.dsk "$pak_dir/coco2_basic.dsk"]
if {[string compare $run_mode dos] == 0} {
  autotype -delay 2500 "DOS\r"
} elseif {[string compare $run_mode auto] != 0 && [string compare $run_mode none] != 0 && [string compare $run_mode ""] != 0} {
  autotype -delay 2500 "RUN \"$run_mode\"\r"
}
bye
