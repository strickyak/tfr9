if {[string compare $board tfr911h] == 0} {
  error "on23-centiscope.pak is for Centipede 32z (on a real CoCo 1, 2, or 3); use on9-turbolab.pak on TFR/911H"
}
if {[info exists default_host]} { set host $default_host } else { set host coco2 }
set Config(trace) all
set Config(centiscope_halt) 1
foreach arg $argv {
  if {[string compare $arg coco3] == 0} { set host coco3 }
  if {[string compare $arg coco2] == 0 || [string compare $arg coco1] == 0} { set host coco2 }
  if {[string compare $arg none] == 0} { set Config(trace) none }
  if {[string compare $arg mirror] == 0} { set Config(trace) mirror }
  if {[string compare $arg write] == 0 || [string compare $arg writes] == 0 || [string compare $arg writes-only] == 0} { set Config(trace) writes }
  if {[string compare $arg reads] == 0 || [string compare $arg all] == 0} { set Config(trace) all }
  if {[string compare $arg allplus] == 0} { set Config(trace) allplus }
  if {[string compare $arg nohalt] == 0} { set Config(centiscope_halt) 0 }
  if {[string compare $arg halt] == 0} { set Config(centiscope_halt) 1 }
}
on $host run centiscope for passive
bye
