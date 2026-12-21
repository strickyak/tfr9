if {[string compare $board tfr911h] == 0} {
  error "on23-fdc.pak is for Centipede 32z on a real CoCo 3 (or CoCo 1/2); use coco3-basic.pak on TFR/911H"
}
if {[info exists default_host]} { set host $default_host } else { set host coco3 }
set Config(floppy_pc) 1
set Config(floppy_fd) 0
set Config(trace_writes) 0
set Config(drive0) [which-file /pak/rw/coco3_basic.dsk "$pak_dir/coco3_basic.dsk"]
foreach arg $argv {
  if {[string compare $arg coco2] == 0 || [string compare $arg coco1] == 0} { set host coco2 }
  if {[string compare $arg coco3] == 0} { set host coco3 }
  if {[string compare $arg trace] == 0} { set Config(trace_writes) 1 }
  if {[string compare $arg notrace] == 0} { set Config(trace_writes) 0 }
}
on $host run fdc for passive
bye
