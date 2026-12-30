# tfr9 v5 top-level Makefile.  All output goes under build/.
# the coco-shelf (parent of tfr9/); override with  make SHELF=/other/shelf
SHELF ?= $(abspath ../..)
export SHELF

# parallel jobs: getconf works on Linux and macOS
JOBS ?= $(shell getconf _NPROCESSORS_ONLN 2>/dev/null || echo 4)

.PHONY: help all doctor check-sh check-io check-core1 check-heap clean tfr911h centipede32z bonobo24 test-host systest systest-paks tether tether-amd64 tethers gen-ports jamesbrown-dsk jamesbrown-32z-dsk coco2-basic-dsk coco3-basic-dsk coco3-l2-dsk paks flash-fujinet check-fujinet check-rp2350b release amd64-release
help:
	@echo "targets:"
	@echo "  all          build firmware (tfr911h, centipede32z, bonobo24), tether, disks, and paks"
	@echo "  tfr911h      build the TFR/911H firmware -> build/tfr911h.uf2"
	@echo "  centipede32z build the Centipede 32z firmware -> build/centipede32z.uf2"
	@echo "  bonobo24     build the Copico-Bonobo v2.4 firmware -> build/bonobo24.uf2"
	@echo "  tether       build the Go tether for this machine -> build/tether"
	@echo "  tethers      cross-build the 8 tether binaries -> build/tether.*.exe"
	@echo "  jamesbrown-dsk     build build/tfr911-jamesbrown.dsk (incl. CMDS/basic09)"
	@echo "  jamesbrown-32z-dsk build build/centipede32z-jamesbrown.dsk (6809E, CoCo-safe I/O)"
	@echo "  release      stage build/release/ and package build/tfr9-release-*.zip"
	@echo "  amd64-release fast release with only tether.linux-amd64.exe"
	@echo "  flash-fujinet  burn FujiNet firmware + LittleFS onto an ESP32 hat over USB"
	@echo "  check-fujinet  diagnose FujiNet hat pins, bodges, and 921600-baud link"
	@echo "  check-rp2350b  diagnose all 48 RP2350B GPIOs, clocks, shorts & CPU/CoCo bus"
	@echo "  doctor       check toolchain (SHELF=$(SHELF))"
	@echo "  gen-ports    generate build/generated/{ports_gen.h,io-map.md} from firmware/engines/ports.tsv"
	@echo "  systest      hardware system tests (needs a board; skips cleanly without one)"
	@echo "  systest-paks slow end-to-end tests of build/paks/*.pak on every attached board"
	@echo "  test-host    run the no-board host tests (C++ cobs test + go test)"
	@echo "  check-io     I/O handlers must be named IN_RAM functions, not lambdas"
	@echo "  check-core1  report flash calls made from SRAM (core-1) code"
	@echo "  check-heap   verify Core 0 SRAM heap headroom (__HeapLimit - __end__)"
	@echo "  check-sh     lint scripts for bashisms (macOS-friendly sh)"
	@echo "  clean        rm -rf build/"

all: tfr911h centipede32z bonobo24 tether jamesbrown-dsk jamesbrown-32z-dsk coco2-basic-dsk coco3-basic-dsk coco3-l2-dsk paks

doctor:
	@sh scripts/doctor.sh

test-host:
	@sh scripts/gen-ports.sh
	@$(MAKE) -C tests/host test
	@V5=$(CURDIR); . scripts/env.sh; cd host && GOWORK=off go test ./...

systest: tether
	@sh tests/systests/run_all.sh

systest-paks: tether
	@sh tests/systests/paks_test.sh

gen-ports:
	@sh scripts/gen-ports.sh

tether:
	@sh scripts/build-tethers.sh native

tether-amd64:
	@sh scripts/build-tethers.sh amd64

tethers:
	@sh scripts/build-tethers.sh all

jamesbrown-dsk:
	@sh scripts/make-jamesbrown-dsk.sh

jamesbrown-32z-dsk:
	@sh scripts/make-jamesbrown-32z-dsk.sh

coco2-basic-dsk:
	@sh scripts/make-coco2-basic-dsk.sh

coco3-basic-dsk:
	@sh scripts/make-coco3-basic-dsk.sh

coco3-l2-dsk:
	@sh scripts/make-coco3-l2-dsk.sh

paks:
	@sh scripts/make-paks.sh

release: tfr911h centipede32z tethers jamesbrown-dsk jamesbrown-32z-dsk coco2-basic-dsk coco3-basic-dsk coco3-l2-dsk paks gen-ports
	@sh scripts/make-release.sh

amd64-release: tfr911h centipede32z tether-amd64 jamesbrown-dsk jamesbrown-32z-dsk coco2-basic-dsk coco3-basic-dsk coco3-l2-dsk paks gen-ports
	@sh scripts/make-release.sh --amd64

flash-fujinet:
	@sh scripts/flash-fujinet.sh

check-fujinet: tether
	@sh scripts/diagnose_fujinet.sh

check-rp2350b: tether
	@sh scripts/diagnose_rp2350b.sh

check-io:
	@sh scripts/check-no-lambda-io.sh

check-core1:
	@V5=$(CURDIR); . scripts/env.sh; \
	sh scripts/check-core1-sram.sh -s build/tfr911h/tfr911h_v4.elf; \
	if [ -f build/centipede32z/centipede32z.elf ]; then \
	  sh scripts/check-core1-sram.sh -s build/centipede32z/centipede32z.elf; \
	fi

check-heap:
	@V5=$(CURDIR); . scripts/env.sh; \
	if [ -f build/tfr911h/tfr911h_v4.elf ]; then \
	  sh scripts/check-heap-headroom.sh build/tfr911h/tfr911h_v4.elf; \
	fi; \
	if [ -f build/centipede32z/centipede32z.elf ]; then \
	  sh scripts/check-heap-headroom.sh build/centipede32z/centipede32z.elf; \
	fi

check-sh:
	@sh scripts/check-sh.sh

# Configure + build with the v5 environment (scripts/env.sh); everything lands in build/.
tfr911h: gen-ports
	@V5=$(CURDIR); . scripts/env.sh; mkdir -p build/logs build/tfr911h; \
	echo "cmake: build/logs/tfr911h-cmake.log, make: build/logs/tfr911h-make.log"; \
	cmake -S firmware/products/tfr911h -B build/tfr911h -Dpicotool_DIR="$$picotool_DIR" >build/logs/tfr911h-cmake.log 2>&1 \
	  || { tail -20 build/logs/tfr911h-cmake.log; exit 1; }; \
	cmake --build build/tfr911h -j $(JOBS) >build/logs/tfr911h-make.log 2>&1 \
	  || { grep -n -E 'error|Error' build/logs/tfr911h-make.log | head -30; exit 1; }; \
	sh scripts/check-flash-size.sh build/tfr911h/tfr911h_v4.elf; \
	sh scripts/check-heap-headroom.sh build/tfr911h/tfr911h_v4.elf; \
	sh scripts/check-core1-sram.sh -s build/tfr911h/tfr911h_v4.elf; \
	cp build/tfr911h/tfr911h_v4.uf2 build/tfr911h.uf2; \
	arm-none-eabi-size build/tfr911h/tfr911h_v4.elf; ls -l build/tfr911h.uf2

centipede32z: gen-ports
	@V5=$(CURDIR); . scripts/env.sh; mkdir -p build/logs build/centipede32z; \
	echo "cmake: build/logs/centipede32z-cmake.log, make: build/logs/centipede32z-make.log"; \
	cmake -S firmware/products/centipede32z -B build/centipede32z -Dpicotool_DIR="$$picotool_DIR" >build/logs/centipede32z-cmake.log 2>&1 \
	  || { tail -20 build/logs/centipede32z-cmake.log; exit 1; }; \
	cmake --build build/centipede32z -j $(JOBS) >build/logs/centipede32z-make.log 2>&1 \
	  || { grep -n -E 'error|Error' build/logs/centipede32z-make.log | head -30; exit 1; }; \
	sh scripts/check-flash-size.sh build/centipede32z/centipede32z.elf; \
	sh scripts/check-heap-headroom.sh build/centipede32z/centipede32z.elf; \
	sh scripts/check-core1-sram.sh -s build/centipede32z/centipede32z.elf; \
	cp build/centipede32z/centipede32z.uf2 build/centipede32z.uf2; \
	arm-none-eabi-size build/centipede32z/centipede32z.elf; ls -l build/centipede32z.uf2

bonobo24:
	@V5=$(CURDIR); . scripts/env.sh; mkdir -p build/logs build/bonobo24/loados; \
	$(CC) -O2 -o build/bonobo24/decb_to_word_pairs firmware/products/bonobo24/decb_to_word_pairs.c; \
	( cd build/bonobo24/loados && \
	  gcc6809 -std=gnu99 -Os -g -fwhole-program -fomit-frame-pointer \
	    -I"$$V5/firmware/products/bonobo24/loados" \
	    -c "$$V5/firmware/products/bonobo24/loados/loados.c" -o loados.o && \
	  lwlink --decb -o loados.decb loados.o --entry=entry \
	    --script="$$V5/firmware/products/bonobo24/loados/loados.script" \
	    --map=loados.map && \
	  grep ^Section: loados.map ); \
	build/bonobo24/decb_to_word_pairs c < build/bonobo24/loados/loados.decb > build/bonobo24/_loados.decb.h; \
	echo "cmake: build/logs/bonobo24-cmake.log, make: build/logs/bonobo24-make.log"; \
	cmake -S firmware/products/bonobo24 -B build/bonobo24 -Dpicotool_DIR="$$picotool_DIR" >build/logs/bonobo24-cmake.log 2>&1 \
	  || { tail -30 build/logs/bonobo24-cmake.log; exit 1; }; \
	cmake --build build/bonobo24 -j $(JOBS) >build/logs/bonobo24-make.log 2>&1 \
	  || { grep -n -E 'error|Error' build/logs/bonobo24-make.log | head -30; exit 1; }; \
	cp build/bonobo24/bonobo24.uf2 build/bonobo24.uf2; \
	arm-none-eabi-size build/bonobo24/bonobo24.elf; ls -l build/bonobo24.uf2

clean:
	rm -rf build
