********************************************************************
* Boot - Non-blocking Byte-FIFO HydraPort EmuDsk Boot ($FF60, head $44)
*
* Loads OS9Boot via HydraPort ($FF60-$FF63, head $44 = emudsk) using
* non-blocking FIFO Read ($10) and 16-bit LDD streaming from $FF62-$FF63.
* Works identically on CoCo 2, real CoCo 3 (0.895 / 1.79 MHz), and TFR/911H.

 ifndef DEVADDR
DEVADDR             equ       $FF60
 endif

 ifndef DISKNUM
DISKNUM             equ       0
 endif

 ifndef LSN24BIT
LSN24BIT            equ       1
 endif

 ifndef FLOPPY
FLOPPY              equ       0
 endif

HEAD.EMUDSK         equ       $44

                    nam       Boot
                    ttl       Centipede 32z HydraPort EmuDsk Boot
tylg                set       Systm+Objct
atrv                set       ReEnt+rev
rev                 set       0

* Static storage used by boot_common
                    org       0
seglist             rmb       2                   pointer to segment list
blockloc            rmb       2                   pointer to memory requested
blockimg            rmb       2                   duplicate of the above
bootsize            rmb       2                   size in bytes
LSN0Ptr             rmb       2                   In memory LSN0 pointer
size                equ       .

                    ifp1
                    use       defsfile
                    endc

                    mod       eom,name,tylg,atrv,start,size
name                fcs       /Boot/

* boot_common calls HWInit, HWRead, and HWTerm.
                    use       boot_common.asm

HWInit
HWTerm              clrb
                    rts

* HWRead - Read a 256 byte sector via HydraPort head $44 ($FF60-$FF63)
*   Entry: Y = Device Address ($FF60)
*          B,X = 24-bit LSN
*          blockloc,U = 256-byte destination buffer
*   Exit:  X = ptr to data (MUST equal blockloc,u!)
*          Y, U preserved
*          Carry Set = Error, Carry Clear = OK
HWRead              pshs      cc,y
                    orcc      #$50
                    lda       #HEAD.EMUDSK
                    sta       0,y                 claim emudsk ($44)
                    clr       1,y                 reset header cursor & FIFO mode
                    lda       Drive,pcr
                    sta       2,y                 hdr[0] = drive
                    stb       2,y                 hdr[1] = LSN[23:16]
                    stx       2,y                 hdr[2..3] = LSN[15:0] via D0/D1
                    ldb       #$10                non-blocking FIFO Read
                    stb       1,y
wait@               ldb       1,y                 poll status (bit 7 = busy)
                    bmi       wait@
                    bne       err@
                    ldx       blockloc,u          destination buffer
                    ldy       #128                128 x 2 = 256 bytes
rdlp@               ldd       >DEVADDR+2          pop 2 bytes via HYDRA_D0/D1
                    std       ,x++
                    leay      -1,y
                    bne       rdlp@
                    clr       >DEVADDR            free HydraPort
                    puls      cc,y
                    ldx       blockloc,u
                    andcc     #^Carry
                    rts
err@                clr       >DEVADDR
                    puls      cc,y
                    ldx       blockloc,u
                    orcc      #Carry
                    rts

* Pad module to exact $1D0 bytes so KRN lands at $F000 ($EE30 + $1D0 = $F000).
Filler              fill      $39,$1D0-3-2-1-*

Address             fdb       DEVADDR
Drive               fcb       DISKNUM
                    emod

eom                 equ       *
                    end
