********************************************************************
* HyDsk - Compact HydraPort ($FF60, head $44) RBF Driver for CoCo 3 EOU
*
* Sized <= 234 bytes ($EA) so build_eou_pak() splices it in-place into
* both 68EMU.dsk ($EC slot) and 63EMU.DSK ($EA slot) without shifting OS9Boot.
* Uses non-blocking byte-FIFO commands ($10/$11/$12) on HydraPort head $44
* (HydraDsk at $FF60-$FF63), releasing HydraPort between polls so CoCo 3
* GIME/VSYNC IRQs stay live during USB VFS I/O. Pure MC6809/HD6309 compatible.

HYDRA.BASE          equ       $FF60               0,y=SW  1,y=CS  2,y=D0  3,y=D1
HEAD.HYDRADSK       equ       $44
MaxVhd              equ       2

                    nam       HyDsk
                    ttl       Compact HydraDsk ($44) RBF Driver for EOU

                    ifp1
                    use       defsfile
                    endc

tylg                set       Drivr+Objct
atrv                set       ReEnt+rev
rev                 set       $03

                    mod       eom,name,tylg,atrv,start,size

                    org       0
                    rmb       DRVBEG+(DRVMEM*MaxVhd)
                    rmb       31
size                equ       (.+255)&$FF00

                    fcb       $FF                 driver permissions
name                fcs       /HyDsk/
                    fcb       1                   edition

INIT                ldd       #$FF00+MaxVhd
                    stb       V.NDRV,u
                    leax      DRVBEG,u
init2               sta       DD.TOT+2,x
                    sta       V.TRAK,x
                    leax      DRVMEM,x
                    decb
                    bne       init2
                    bra       TERM

start               bra       INIT
                    nop
                    bra       READ
                    nop
                    bra       WRITE
                    nop
GETSTA              clrb
                    rts
                    nop
                    bra       SETSTA
                    nop
TERM                clrb
done.rts            rts

SETSTA              ldx       PD.RGS,y
                    ldb       R$B,x
                    cmpb      #SS.WTrk
                    beq       GETSTA
                    cmpb      #SS.Reset
                    beq       GETSTA
                    cmpb      #SS.SQD
                    beq       GETSTA
                    comb
                    ldb       #E$UnkSvc
                    rts

READ                clra                          0 = Read
                    bsr       GetSect
                    bcs       done.rts
                    tstb
                    bne       GETSTA
                    leax      ,x
                    bne       GETSTA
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
                    rts                           B=0, C=0 (mul by $26 cleared C)

WRITE               lda       #$01                1 = Write
* Fall through into GetSect!
* Entry: A = 0 (read) or 1 (write), B:X = LSN, Y = PD, U = static
* Exit:  Carry clear + B preserved on success; Carry set + B = OS-9 err on failure.
GetSect             pshs      cc,a,b,x,y          0=CC 1=cmd 2=B 3..4=X 5..6=Y
                    lda       PD.DRV,y
                    cmpa      #MaxVhd
                    bhs       gs.nrdy
                    ldy       #HYDRA.BASE
                    orcc      #$50
                    ldb       #HEAD.HYDRADSK
                    stb       0,y                 claim HydraDsk ($44)
                    clr       1,y                 reset header cursor & FIFO mode
                    sta       2,y                 hdr[0] = drive
                    ldb       2,s                 LSN[23:16]
                    stb       2,y                 hdr[1]
                    stx       2,y                 hdr[2..3] = LSN[15:0]
                    ldx       5,s                 PD ptr
                    ldx       PD.BUF,x            256-byte sector buffer
                    clrb                          256-byte counter
                    tst       1,s                 cmd == 0 (read)?
                    bne       gs.wr

                    lda       #$10                FIFO Read
                    bsr       gs.cmd
                    bne       gs.err
gs.rlp              lda       2,y
                    sta       ,x+
                    decb
                    bne       gs.rlp
gs.ok               clr       0,y
                    puls      cc
                    clra                          clears Carry
                    puls      a,b,x,y,pc

gs.wr               lda       #$11                FIFO Write Reset
                    sta       1,y
gs.wlp              lda       ,x+
                    sta       2,y
                    decb
                    bne       gs.wlp
                    lda       #$12                FIFO Write Commit
                    bsr       gs.cmd
                    beq       gs.ok

gs.err              clr       0,y
                    ldb       #E$CRC
                    cmpa      #5
                    bne       gs.e2
                    ldb       #E$WP
gs.e2               cmpa      #2
                    bne       gs.fail
gs.nrdy             ldb       #E$NotRdy
gs.fail             puls      cc,a                restore CC, drop cmd
                    coma                          sets Carry (preserves B)
                    puls      a,x,y,pc            drop saved B, restore X, Y, return

* Issue command in A to HYDRA_CS (1,y) and wait for bit 7 to clear, releasing
* HydraPort while busy so CoCo 3 GIME/VSYNC IRQs stay live.
* Stack on entry: [0..1]=ret, [2]=saved CC.
gs.cmd              sta       1,y
gs.wait             lda       1,y
                    bpl       gs.wdn
                    clr       0,y                 release HydraPort
                    lda       2,s                 caller's original CC
                    tfr       a,cc                re-enable IRQs briefly
                    orcc      #$50
                    lda       #HEAD.HYDRADSK
                    sta       0,y                 re-claim HydraDsk
                    bra       gs.wait
gs.wdn              rts

                    emod
eom                 equ       *
                    end
