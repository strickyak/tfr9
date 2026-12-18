if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
on $host run rsbasic for coco2 with e1 with info with rtc
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(drive0) [which-file /pak/rw/coco2_basic.dsk "$pak_dir/coco2_basic.dsk"]
bye
