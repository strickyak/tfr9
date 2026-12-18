if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
set ram_opt ""
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
  if {[string compare $arg 128k] == 0 || [string compare $arg 256k] == 0 || [string compare $arg 512k] == 0 || [string compare $arg 2m] == 0} { set ram_opt " with ram = $arg" }
}
eval "on $host run nitros9l2 for deep65280$ram_opt"
set Config(flat_img) "$pak_dir/deep65280.img"
set Config(drive0)   [which-file /pak/rw/deep0.dsk "$pak_dir/deep0.dsk"]
set Config(drive1)   ""
bye
