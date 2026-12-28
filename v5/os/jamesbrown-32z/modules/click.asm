********************************************************************
* click - turn keyclicks on or off: click on | click off
*
* Sets bit 0 of the e1_audio control register via HydraPort head $43 ($FF60/$FF61).

                    nam       click
                    ttl       Keyclicks on or off (HydraPort $43)

                    ifp1
                    use       defsfile
                    endc

tylg                set       Prgrm+Objct
atrv                set       ReEnt+rev
rev                 set       $00

                    mod       eom,name,tylg,atrv,start,size

HYDRA.SW            equ       $FF60
HYDRA.CS            equ       $FF61
HEAD.AUDIO          equ       $43

                    org       0
                    rmb       256                 stack
size                equ       .

name                fcs       /click/
                    fcb       3                   edition

usage               fcc       "Usage: click on|off"
                    fcb       C$CR
usagelen            equ       *-usage

start               lda       ,x+                 skip spaces
                    cmpa      #C$SPAC
                    beq       start
                    anda      #$DF                upper case
                    cmpa      #'O
                    bne       showuse
                    lda       ,x                  "oN" or "oFf"?
                    anda      #$DF
                    cmpa      #'N
                    beq       on
                    cmpa      #'F
                    bne       showuse
                    pshs      cc
                    orcc      #$50
                    lda       #HEAD.AUDIO
                    sta       >HYDRA.SW
                    lda       >HYDRA.CS
                    anda      #$FE
                    bra       set
on                  pshs      cc
                    orcc      #$50
                    lda       #HEAD.AUDIO
                    sta       >HYDRA.SW
                    lda       >HYDRA.CS
                    ora       #$01
set                 sta       >HYDRA.CS
                    clr       >HYDRA.SW
                    puls      cc
                    clrb
                    bra       exit
showuse             leax      usage,pcr
                    ldy       #usagelen
                    lda       #2                  standard error
                    os9       I$WritLn
                    clrb
exit                os9       F$Exit

                    emod
eom                 equ       *
                    end
