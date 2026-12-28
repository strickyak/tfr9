********************************************************************
* HydraDsk - HydraPort ($FF60, head $44) Virtual Disk Descriptor Template

                    ifp1
                    use       os9.d
                    endc

type                set       Devic+Objct
                    mod       rend,rnam,type,ReEnt+1,fmnam,drvnam
                    fcb       $FF                 all access modes
                    fcb       $07,$FF,$60         HydraPort base address

                    fcb       optl                number of options

optns               equ       *
                    fcb       DT.RBF              RBF device
                    fcb       DNum                drive number
                    fcb       $00                 step rate
                    fcb       $80                 type=nonstd,coco
                    fcb       $01                 double density
                    fdb       $71c6               tracks
                    fcb       $01                 one side
                    fcb       $01                 no verify
                    fdb       $0012               sectors/track
                    fdb       $0012               "", track 0
                    fcb       $03                 interleave
                    fcb       $20                 min allocation
optl                equ       *-optns

                    ifne      DD
rnam                fcs       /DD/
                    else
rnam                fcb       'H,'0+DNum+$80
                    endc
fmnam               fcs       /RBF/
drvnam              fcs       /HydraDsk/

                    emod
rend                equ       *
                    end
