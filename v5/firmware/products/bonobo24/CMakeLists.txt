# Copico-Bonobo v2.4 firmware (RP2040 Pico, v5).
# Build with:  make bonobo24   (from v5/; output in build/bonobo24.uf2)
cmake_minimum_required(VERSION 3.13)
set(PROJECT bonobo24)

set(V5_ROOT ${CMAKE_CURRENT_LIST_DIR}/../../..)
set(LIB     ${V5_ROOT}/firmware/lib)

set(PICO_PLATFORM rp2040)
set(PICO_BOARD pico)

include($ENV{PICO_SDK_PATH}/external/pico_sdk_import.cmake)
project(${PROJECT} C CXX ASM)
pico_sdk_init()

add_executable(${PROJECT} bonobo.cpp)

pico_generate_pio_header(${PROJECT} ${CMAKE_CURRENT_LIST_DIR}/vector.pio)
pico_generate_pio_header(${PROJECT} ${CMAKE_CURRENT_LIST_DIR}/spoon.pio)
pico_generate_pio_header(${PROJECT} ${CMAKE_CURRENT_LIST_DIR}/control.pio)
pico_generate_pio_header(${PROJECT} ${CMAKE_CURRENT_LIST_DIR}/status.pio)
pico_generate_pio_header(${PROJECT} ${CMAKE_CURRENT_LIST_DIR}/read.pio)
pico_generate_pio_header(${PROJECT} ${CMAKE_CURRENT_LIST_DIR}/write.pio)

target_sources(${PROJECT} PRIVATE
    bonobo.cpp
    bootdata.h
)

target_include_directories(${PROJECT} PRIVATE
    ${CMAKE_CURRENT_LIST_DIR}
    ${CMAKE_BINARY_DIR}
    ${LIB}/core
)

target_link_libraries(${PROJECT} PRIVATE
    pico_stdlib
    hardware_pio
)

pico_add_extra_outputs(${PROJECT})

pico_enable_stdio_usb(${PROJECT} 1)
pico_enable_stdio_uart(${PROJECT} 0)
