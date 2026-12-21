on tfr911h run fuzix for multicomp09
set Config(flat_img) "$pak_dir/fuzix.bin"
set Config(drive0)   [which-file /pak/rw/disk.img "$pak_dir/disk.img"]
set Config(drive1)   ""
set Config(drive2)   ""
set Config(drive3)   ""
bye
