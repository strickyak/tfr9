if {[string compare $board tfr911h] == 0} { set host tfr911h } else { set host coco2 }
foreach arg $argv {
  if {[string compare $arg coco3] == 0 || [string compare $arg coco2] == 0} { set host $arg }
}
on $host run nitros9l1 for flat65280
set Config(flat_img) "$pak_dir/flat65280.img"
set Config(drive0)   [which-file /pak/rw/flat0.dsk "$pak_dir/flat0.dsk"]
set Config(drive1)   ""
bye
