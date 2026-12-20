# os/

Guest operating system recipes, modules, and prebuilt assets:

- `nitros9/` — NitrOS-9 Level 1/2 recipes and imported modules (`cmds/basic09`).
- `jamesbrown-dillera/` — Vendored snapshot of Andrew Diller's `nitros9-l2` tree (`dillera/tfr9`, branch `nitros9-l2-tfr911`, commit `77ad30c`), kept read-only and staged into `build/` by `scripts/make-jamesbrown-dsk.sh`, `scripts/make-jamesbrown-32z-dsk.sh`, `scripts/make-coco3-l2-dsk.sh`, and `scripts/build-jamesbrown-fn-apps.sh`.
- `jamesbrown-32z/` — Motorola 6809E, CoCo-2 / CoCo-3 I/O-safe overrides for `build/centipede32z-jamesbrown.dsk` (`make jamesbrown-32z-dsk`, `./run-centipede32z-jamesbrown.sh`).
- `fujinet/` — FujiNet NitrOS-9 drivers and tools (GPLv3, own `LICENSE`).
- `hatvan/`, `fuzix/`, `turbo9os/`, `rsbasic/` — Hatvan OS, Fuzix, Turbo9OS, and Radio Shack BASIC notes/recipes.
