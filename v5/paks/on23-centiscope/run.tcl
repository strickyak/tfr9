if {[string compare $board tfr911h] == 0} {
  error "on23-centiscope.pak is for Centipede 32z (on a real CoCo 1, 2, or 3); use on9-turbolab.pak on TFR/911H"
}
if {[info exists default_host]} { set host $default_host } else { set host coco2 }
set Config(trace_reads) 1
set Config(trace_writes) 1
set Config(centiscope_halt) 1
foreach arg $argv {
  if {[string compare $arg coco3] == 0} { set host coco3 }
  if {[string compare $arg coco2] == 0 || [string compare $arg coco1] == 0} { set host coco2 }
  if {[string compare $arg writes] == 0 || [string compare $arg writes-only] == 0} { set Config(trace_reads) 0; set Config(trace_writes) 1 }
  if {[string compare $arg reads] == 0 || [string compare $arg all] == 0} { set Config(trace_reads) 1; set Config(trace_writes) 1 }
  if {[string compare $arg nohalt] == 0} { set Config(centiscope_halt) 0 }
  if {[string compare $arg halt] == 0} { set Config(centiscope_halt) 1 }
}
on $host run centiscope for passive
bye
