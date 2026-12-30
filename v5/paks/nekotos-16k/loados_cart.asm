; loados_cart.asm -- 8 KB ($C000..$DFFF) Cartridge Boot ROM for nekotos-16k.pak
;
; On CoCo 1/2: Color BASIC cold start sees 'D','K' at $C000..$C001 and executes JSR $C002.
; On CoCo 3:   Centipede 32z boot_rom_redirect patches $C000..$C001 to BRA $C002 (0x20, 0x00)
;              and jumps directly to $C000 on instruction #5 after Reset.
;
; Copies the embedded 4 KB LoadOS image from $C100..$D0FF into CoCo RAM $3000..$3FFF
; and jumps to LOADOS_EXEC (resolved from loados.decb at build time).

        ORG     $C000
        FCB     'D','K'         ; $C000..$C001 (patched to BRA $C002 on CoCo 3)

start:
        ORCC    #$50            ; Disable IRQ & FIRQ
        LDS     #$4000          ; Top of 16 KB RAM

        ; Initialize CoCo 3 GIME/MMU to map $3000..$3FFF -> RAM while keeping
        ; $C000..$DFFF as external cartridge ROM (harmless no-ops on CoCo 1/2).
        LDX     #gime_init_tbl
glp:
        LDY     ,X++
        BEQ     copy_loados
        LDA     ,X+
        STA     ,Y
        BRA     glp

copy_loados:
        LDX     #$C100
        LDY     #$3000
clp:
        LDD     ,X++
        STD     ,Y++
        CMPX    #$D100
        BNE     clp

        JMP     LOADOS_EXEC

gime_init_tbl:
        FDB     $FFA0
        FCB     $38
        FDB     $FFA1
        FCB     $39
        FDB     $FFA2
        FCB     $3A
        FDB     $FFA3
        FCB     $3B
        FDB     $FFA4
        FCB     $3C
        FDB     $FFA5
        FCB     $3D
        FDB     $FFA6
        FCB     $3E
        FDB     $FFA7
        FCB     $3F
        FDB     $FFA8
        FCB     $38
        FDB     $FFA9
        FCB     $39
        FDB     $FFAA
        FCB     $3A
        FDB     $FFAB
        FCB     $3B
        FDB     $FFAC
        FCB     $3C
        FDB     $FFAD
        FCB     $3D
        FDB     $FFAE
        FCB     $3E
        FDB     $FFAF
        FCB     $3F
        FDB     $FF91
        FCB     $00
        FDB     $FF92
        FCB     $00
        FDB     $FF93
        FCB     $00
        FDB     $FF90
        FCB     $CC
        FDB     $FFD8
        FCB     $00
        FDB     $FFDE
        FCB     $00
        FDB     $0000

        FILL    $FF, $C100-*
        INCLUDEBIN "loados_flat.bin"
        FILL    $FF, $E000-*
