********************************************************************
* HydraDsk - Non-blocking Byte-FIFO Virtual Disk Driver (HydraPort $FF60, head $44)
*
* Claims HydraPort head $44 (HydraDsk) at $FF60-$FF63, releases HydraPort
* between status polls while Core 0 services USB VFS I/O so 60Hz VSYNC
* and ACIA IRQs remain responsive, and streams 256-byte sectors via
* 128 x 16-bit LDD/STD on HYDRA_D0/HYDRA_D1 ($FF62-$FF63).

HYDRA.SW            equ       $FF60               Switch/Claim (write $44 to claim, 0 to free)
HYDRA.CS            equ       $FF61               Command (W) / Status (R, bit 7 = busy)
HYDRA.D0            equ       $FF62               Data 0/1 (16-bit LDD/STD for header & 256B FIFO)
HEAD.HYDRADSK       equ       $44

 ifndef MaxVhd
MaxVhd              equ       2
 endif

                    nam       HydraDsk
                    ttl       HydraPort Non-blocking FIFO Virtual Disk Driver ($44)

                    ifp1
                    use       defsfile
                    endc

tylg                set       Drivr+Objct
atrv                set       ReEnt+rev
rev                 set       $03

                    mod       eom,name,tylg,atrv,start,size

                    org       0
                    rmb       DRVBEG+(DRVMEM*MaxVhd)
prevdr              rmb       1
residual            rmb       30
size                equ       (.+255)&$FF00

                    fcb       $FF                 driver permissions
name                fcs       /HydraDsk/
                    fcb       1                   edition

INIT                ldd       #$FF00+MaxVhd
                    stb       V.NDRV,u
                    leax      DRVBEG,u
init2               sta       DD.TOT+2,x
                    sta       V.TRAK,x
                    leax      DRVMEM,x
                    decb
                    bne       init2
                    stb       prevdr,u

TERM
GETSTA              clrb
                    rts

start               bra       INIT
                    nop
                    bra       READ
                    nop
                    bra       WRITE
                    nop
                    bra       GETSTA
                    nop
                    lbra      SETSTA
                    bra       TERM
                    nop

READ                clra                          0 = Read
                    bsr       GetSect
                    bne       reterr
                    tstb                          MSB of LSN == 0?
                    bne       noerr
                    leax      ,x                  LSW of LSN == 0?
                    bne       noerr
* Copy LSN0 DD header into RBF drive table
                    ldx       PD.BUF,y
                    leau      DRVBEG,u
                    lda       PD.DRV,y
                    ldb       #DRVMEM
                    mul
                    leau      d,u
                    ldb       #DD.SIZ
copy.1              lda       ,x+
                    sta       ,u+
                    decb
                    bne       copy.1

noerr               clrb
                    rts

WRITE               lda       #$01                1 = Write
                    bsr       GetSect
                    bne       reterr
                    clrb
                    rts

reterr              tfr       a,b
                    coma                          set Carry
                    rts

* GetSect
*   Entry: A = 0 (read) or 1 (write)
*          B,X = 24-bit LSN
*          Y = path descriptor ptr
*          U = device static storage ptr
*   Exit:  A = OS-9 error code (0 = OK; CC.Z reflects A)
*          B, X, Y, U preserved
GetSect             pshs      b,x,y               save LSN (B:X) and PD ptr (Y)
                    pshs      a                   save cmd (0=read, 1=write)
                    lda       PD.DRV,y
                    cmpa      #MaxVhd
                    lbhs      DriveErr
                    sta       prevdr,u
                    pshs      cc
                    orcc      #$50
                    ldb       #HEAD.HYDRADSK
                    stb       >HYDRA.SW           claim HydraDsk ($44)
                    clr       >HYDRA.CS           reset header cursor & FIFO mode
                    sta       >HYDRA.D0           hdr[0] = drive
                    ldb       2,s                 saved B = LSN[23:16]
                    stb       >HYDRA.D0           hdr[1] = LSN[23:16]
                    stx       >HYDRA.D0           hdr[2..3] = LSN[15:0]
                    ldx       PD.BUF,y            X = 256-byte sector buffer
                    lda       1,s                 saved cmd (0=read, 1=write)
                    bne       gs.write

* Non-blocking FIFO Read ($10):
                    lda       #$10
                    sta       >HYDRA.CS
gs.rwait            lda       >HYDRA.CS           bit 7 = busy
                    bpl       gs.rdone
                    clr       >HYDRA.SW           release HydraPort while Core 0 does VFS I/O
                    puls      cc
                    nop
                    pshs      cc
                    orcc      #$50
                    lda       #HEAD.HYDRADSK
                    sta       >HYDRA.SW
                    bra       gs.rwait
gs.rdone            bne       gs.err
                    ldy       #128                128 x 2 = 256 bytes
gs.rloop            ldd       >HYDRA.D0
                    std       ,x++
                    leay      -1,y
                    bne       gs.rloop
                    clr       >HYDRA.SW
                    puls      cc
                    leas      1,s                 discard cmd
                    puls      b,x,y               restore LSN & PD
                    clra                          A = 0, CC.Z = 1
                    rts

* Non-blocking FIFO Write ($11 reset, 256B via D0/D1, $12 commit):
gs.write            lda       #$11
                    sta       >HYDRA.CS
                    ldy       #128
gs.wloop            ldd       ,x++
                    std       >HYDRA.D0
                    leay      -1,y
                    bne       gs.wloop
                    lda       #$12
                    sta       >HYDRA.CS
gs.wwait            lda       >HYDRA.CS
                    bpl       gs.wdone
                    clr       >HYDRA.SW
                    puls      cc
                    nop
                    pshs      cc
                    orcc      #$50
                    lda       #HEAD.HYDRADSK
                    sta       >HYDRA.SW
                    bra       gs.wwait
gs.wdone            bne       gs.err
                    clr       >HYDRA.SW
                    puls      cc
                    leas      1,s                 discard cmd
                    puls      b,x,y
                    clra
                    rts

DriveErr            leas      1,s                 discard cmd
                    puls      b,x,y
                    bra       NotRdy

gs.err              clr       >HYDRA.SW
                    puls      cc
                    leas      1,s                 discard cmd
                    puls      b,x,y               A holds error
FixErr              cmpa      #02
                    beq       NotRdy
                    cmpa      #255
                    beq       NotRdy
                    cmpa      #5
                    beq       WP
                    cmpa      #6
                    beq       CRC
                    cmpa      #12
                    beq       CRC
Seek                lda       #E$Seek
                    rts
NotRdy              lda       #E$NotRdy
                    rts
WP                  lda       #E$WP
                    rts
CRC                 lda       #E$CRC
                    rts

SETSTA              ldx       PD.RGS,y
                    ldb       R$B,x
                    cmpb      #SS.WTrk
                    beq       format
                    cmpb      #SS.Reset
                    beq       format
                    cmpb      #SS.SQD
                    beq       park
                    comb
                    ldb       #E$UnkSvc
                    rts

park                lda       PD.DRV,y
                    cmpa      #MaxVhd
                    bhs       format
                    pshs      cc
                    orcc      #$50
                    ldb       #HEAD.HYDRADSK
                    stb       >HYDRA.SW
                    clr       >HYDRA.CS
                    sta       >HYDRA.D0
                    ldb       #$02
                    stb       >HYDRA.CS
                    clr       >HYDRA.SW
                    puls      cc
                    clr       prevdr,u
format              clrb
                    rts

                    emod
eom                 equ       *
                    end
