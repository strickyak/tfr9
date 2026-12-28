********************************************************************
* Clock2 - CoCo / Centipede 32z real-time clock driver (HydraPort $42)
*
* Claims HydraPort head $42 (e1_rtc) at $FF60-$FF63, which snapshots
* the 8-byte binary wall-clock time (century, year, month, day,
* weekday, hour, min, sec) and streams it 2 bytes per LDD from $FF62.

                    nam       Clock2
                    ttl       Centipede 32z / HydraPort RTC Driver ($FF60/$42)

                    ifp1
                    use       defsfile
                    endc

tylg                set       Sbrtn+Objct
atrv                set       ReEnt+rev
rev                 set       $00
edition             set       3

HYDRA.SW            equ       $FF60
HYDRA.D0            equ       $FF62
HEAD.RTC            equ       $42

                    mod       eom,name,tylg,atrv,JmpTable,HYDRA.SW

name                fcs       "Clock2"
                    fcb       edition

JmpTable            bra       GetTime             Init
                    nop
                    bra       GetTime             GetTime
                    nop
                    bra       GetTime             SetTime: the PC's clock wins

GetTime             pshs      cc
                    orcc      #$50                mask IRQ/FIRQ while holding HydraPort
                    lda       #HEAD.RTC
                    sta       >HYDRA.SW           claim e1_rtc -> atomic 8-byte snapshot
                    ldx       #HYDRA.D0
                    ldd       ,x                  get century + year (CCYY)
                    suba      #20
                    bmi       yr1                 19xx, OK as is
yr0                 addb      #100                20xx adjustment
                    deca
                    bpl       yr0
yr1                 stb       <D.Year             set year (~YY)
                    ldd       ,x                  get date (MMDD)
                    std       <D.Month
                    ifne      Level-1
                    ldd       ,x                  get weekday + hour (wwhh)
                    sta       <D.Daywk
                    else
                    ldd       ,x
                    endc
                    stb       <D.Hour
                    ldd       ,x                  get time (mmss)
                    std       <D.Min
                    clr       >HYDRA.SW           free HydraPort
                    puls      cc,pc

                    emod
eom                 equ       *
                    end
