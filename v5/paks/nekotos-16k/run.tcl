if {[string compare $board tfr911h] == 0} {
  error "nekotos-16k.pak targets Centipede 32z on a CoCo 1, 2 (>=16K), or 3"
}
if {[info exists default_host]} { set host $default_host } else { set host coco2 }
foreach arg $argv {
  if {[string compare $arg coco3] == 0} { set host coco3 }
  if {[string compare $arg coco2] == 0 || [string compare $arg coco1] == 0} { set host coco2 }
}
on $host run nekotos for bonobo
set Config(disk_rom) "$pak_dir/loados-cart.rom"
bye
