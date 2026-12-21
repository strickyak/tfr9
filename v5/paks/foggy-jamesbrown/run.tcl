set ram_opt ""
foreach arg $argv {
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
if {[string compare $board tfr911h] == 0} {
  eval "on tfr911h run nitros9l2 for jamesbrown with becker over usb$ram_opt"
  set Config(drive0) [which-file /pak/rw/tfr911-jamesbrown.dsk "$pak_dir/tfr911-jamesbrown.dsk"]
} else {
  if {[info exists default_host]} { set host $default_host } else { set host coco2 }
  foreach arg $argv {
    if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  }
  eval "on $host run nitros9l2 for jamesbrown with becker over usb$ram_opt"
  set Config(drive0) [which-file /pak/rw/centipede32z-jamesbrown.dsk "$pak_dir/centipede32z-jamesbrown.dsk"]
}
set Config(flat_img) ""
set Config(drive1)   ""
bye
