on tfr911h run hatvan for gep9
set Config(flat_img) "$pak_dir/kernel_6809.decb"
set Config(task1)    "$pak_dir/rbf_6809.decb"
set Config(task2)    "$pak_dir/procfs_6809.decb"
set Config(drive0)   [which-file /pak/rw/hatvan0.dsk "$pak_dir/hatvan0.dsk"]
set Config(drive1)   ""
bye
