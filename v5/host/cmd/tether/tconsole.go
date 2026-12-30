package main

import (
	"github.com/strickyak/tfr9/v5/host/internal/cobs"
	"github.com/strickyak/tfr9/v5/host/internal/foggynet"
	"github.com/strickyak/tfr9/v5/host/internal/lib"

	"bufio"
	"bytes"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"
	"sync"
	"sync/atomic"
)

var COOKED = flag.Bool("cooked", false, "Cooked line terminal mode: read lines from stdin without stty manipulation, exit on EOF")
var COOKED_DRAIN = flag.Duration("cooked-drain", 2*time.Second, "In cooked mode, duration to wait after stdin EOF before exiting (0 = wait indefinitely)")
var READLINE = flag.Bool("readline", false, "Readline terminal mode: cook lines locally in tether with bash-style history and line editing")
var RECONNECT = flag.Bool("reconnect", false, "reconnect if USB drops instead of exiting")
var EXIT = flag.Bool("exit", false, "immediately exit(0) without doing anything")
var OMIT_STDERR = flag.Bool("omit_stderr", false, "send stderr to nowhere")
var NO_KEYBOARD = flag.Bool("n", false, "disable keyboard input")
var CURLY_DEC = flag.Bool("curly_dec", false, "Show nonprintable 7-bit output codes with curly decimal numbers")
var WIRE = flag.String("wire", "/dev/ttyACM0", "serial device, transport URI (exec:/tcp:///unix://), or board label selector (e.g. id=yksi, b=tfr9,v=911h)")
var BAUD = flag.Uint("baud", 115200, "serial device baud rate")
var NONEXCLUSIVE = flag.Bool("nonexclusive", false, "do not set TIOCEXCL exclusive lock when opening serial device")
var DISKS = flag.String("disks", "", "Comma-separated filepaths to disk files, in order of drive number")
var PC_DIR = flag.String("pc", "/tmp/pc", "root directory for virtual /pc filesystem")
var SDC_DIR = flag.String("sdc", "", "root directory for virtual /sdc filesystem (CoCoSDC SD card tree)")
var USB_VERBOSE = flag.Bool("usb_verbose", false, "enable verbose debugging output of bytes over the USB")
var RAM_VERBOSE = flag.Bool("ram_verbose", false, "enable verbose debugging output of ram being written (if the pico is telling us)")
var LINKMAP = flag.String("linkmap", "", ".map file from linker")
var LINKLISTS = flag.String("linklists", "", ".list filenames from lwasm")
var ABSLISTS = flag.String("abslists", "", ".list filenames from lwasm with correct absolute addresses")
var BIND = flag.String("bind", ":8080", "WebServer binds to this address (auto-steps :8080..:8099 when not explicitly set)")
var SESSION = flag.String("session", "", "Session name exposed at /session and shown in the browser UI")
var JUST_LIST_SESSIONS = flag.Bool("just-list-sessions", false, "Just mode: probe localhost:8080..8099 and list active tether sessions (port session b v id name)")
var JUST_SCAN = flag.Bool("just-scan", false, "Just mode: probe candidate serial devices and print each attached board's device and label")
var JUST_DIAGNOSE_RP2350B = flag.Bool("just-diagnose-rp2350b", false, "Just mode: run 48-GPIO electrical, clock, bus, and solder-bridge diagnostic on RP2350B board(s)")
var JUST_DIAGNOSE_FUJINET = flag.Bool("just-diagnose-fujinet", false, "Just mode: run FujiNet hat pin probe, 921600-baud UART scan, status, and JamesBrown compatibility verdict")
var JUST_COLD_INIT_CENTIPEDE32Z = flag.String("just-cold-init-centipede32z", "", "Just mode (Linux, requires explicit -wire): cold-init a BOOTSEL Centipede 32z with this id/name")
var JUST_COLD_INIT_TFR911H = flag.String("just-cold-init-tfr911h", "", "Just mode (Linux, requires explicit -wire): cold-init a BOOTSEL TFR/911H with this id/name")
var JUST_COLD_INIT_FUJINET = flag.String("just-cold-init-fujinet-esp32-devkitc", "", "Just mode (Linux amd64, requires -wire and -esp32wire): flash and configure a raw FujiNet ESP32-DevKitC hat ('ssid:password', or 'none' with -skip-wifi)")
var ESP32_WIRE = flag.String("esp32wire", "", "Serial device connected to the FujiNet ESP32-DevKitC USB-UART (e.g. /dev/ttyUSB0)")
var SKIP_WIFI = flag.Bool("skip-wifi", false, "For -just-cold-init-fujinet-esp32-devkitc: skip WiFi configuration and ping80 (flash + UART link check only)")
var WIPE_WIFI = flag.Bool("wipe-wifi", false, "For -just-cold-init-fujinet-esp32-devkitc: erase NVS and restore clean littlefs.bin after testing so WiFi credentials are not left in flash")
var UF2_PATH = flag.String("uf2", "", "Optional path to .uf2 firmware image for -just-cold-init-centipede32z / -just-cold-init-tfr911h")
var TETHER_LOG_USB = flag.Bool("tether_log_usb", false, "Log USB COBS and RPC traffic")
var JUST_PING = flag.Int("just-ping", -1, "Just mode: connect, send a PicoRPC ping with this uint32 payload, print result, and exit")
var JUST_RESTART = flag.Uint("just-restart", 0, "Just mode: connect and restart the Pico firmware with this boot_mode")
var BOOTMODE = flag.Uint("bootmode", 0, "Restart firmware in this mode and then run tether console as usual")
var PAK = flag.String("pak", "", "Path to a .pak archive (or unpacked pak directory) to mount at /pak and boot")
var TRACE = flag.String("trace", "", "Override bus cycle tracing mode for a .pak: none|mirror|write|writes|all|allplus (0..4)")
var PASSIVE = flag.Bool("passive", false, "Set BOOT_REQ_FLAG_PASSIVE (skip active gspoon console on Centipede 32z; auto-enabled when 'coco3' is passed as a .pak arg)")
var PAK_STATE_DIR = flag.String("pak-state", "", "Persistent directory for writable disk copies staged from immutable .pak files")
var JUST_BOOT_PAK = flag.String("just-boot-pak", "", "Just mode: send boot-pak PicoRPC for this VFS pak path (with remaining args as argv) and exit")
var JUST_BOOTSEL = flag.Bool("just-bootsel", false, "Just mode (requires explicit -wire): reboot Pico into BOOTSEL mode and exit without flashing")
var JUST_REFLASH = flag.String("just-reflash", "", "Just mode: reboot Pico into BOOTSEL and copy this UF2 file to it")
var JUST_REFORMAT = flag.Bool("just-reformat", false, "Just mode: connect and reformat the Pico's LittleFS flash filesystem")
var JUST_INJECT = flag.String("just-inject", "", "Just mode: connect and inject a Tcl command to the Pico's REPL")
var TCL_INPUT = flag.String("tcl_input", "", "Inject Tcl commands before entering interactive console")
var JUST_UPLOAD = flag.String("just-upload", "", "Just mode: upload the Pico's flash from this zip file")
var JUST_SET_LABEL = flag.String("just-set-label", "", "Just mode: write flash label at 0x10FFF000 via PicoRPC (Phase 1 TCL> only; must begin with `p=1,`)")
var JUST_GET_LABEL = flag.Bool("just-get-label", false, "Just mode: get the label from the highest sector of flash memory and print it")
var JUST_GET_RAM = flag.String("just-get-ram", "", "Just mode: get raw ram[] from Pico and save to filename")
var JUST_GET_TEXT = flag.String("just-get-text", "", "Just mode: get text screen from Pico RAM [addr,width,height] and print to stdout")
var JUST_GET_PMODE = flag.String("just-get-pmode", "", "Just mode: get PMODE screen from Pico RAM [M,P,C,filename] and save as PNG")
var JUST_GET_HSCREEN = flag.String("just-get-hscreen", "", "Just mode: get HSCREEN graphics from Pico RAM [mode,filename] and save as PNG")
var JUST_GET_CYCLES = flag.Bool("just-get-cycles", false, "Just mode: get real-time MCU status and last 256 bus cycles")
var JUST_TYPE = flag.String("just-type", "", "Just mode: type keystrokes into running CoCo via keyboard injector")
var CPS = flag.Float64("cps", 5.0, "Speed in characters per second at which just-type should type")

var tmpDirToClean string

var tetherLogUsbSerial uint64

var CENTIPEDE = flag.Bool("centipede", true, "Centipede should set this flag")
var LEVEL = flag.Int("level", 0, "NitrOS9 level, or 0")
var PASS_CTRL_C = flag.Bool("pass_ctrl_c", false, "send ^C (and ^\\, ^Z) to the 6309 instead of to tether; quit tether with ^] instead")
var BOOT = flag.String("boot", "", "Tcl command to run at the TCL> prompt, e.g. l2 (ignored if the 6309 is already running)")
var COCO3 = flag.Bool("coco3", false, "Start with CoCo 3 128K RAM enabled")
var COCO3_CMP = flag.Bool("cmp", false, "Decode CoCo 3 GIME 6-bit palette as NTSC Composite instead of RGB")
var JOY_LEFT = flag.Bool("joy-left", false, "Route web mouse/buttons to CoCo Left joystick port instead of Right")
var COBS_CHECKSUMS = flag.Bool("cobs_checksums", true, "Enable COBS packet checksums")
var FOGGYNET = flag.Bool("foggynet", false, "Enable foggynet simulated FujiNet server over COBS tunnel")
var FOGGYNET_DIR = flag.String("foggynet-dir", "", "State directory for foggynet (default: <pc>/foggynet)")
var FOGGYNET_LOG = flag.Bool("foggynet-log", false, "Log foggynet FujiNet/DriveWire requests")
var DW_DRIVE0 = flag.String("dw0", "", "Pre-mounted DriveWire slot 0 disk image for foggynet")
var DW_DRIVE1 = flag.String("dw1", "", "Pre-mounted DriveWire slot 1 disk image for foggynet")
var DW_DRIVE2 = flag.String("dw2", "", "Pre-mounted DriveWire slot 2 disk image for foggynet")
var DW_DRIVE3 = flag.String("dw3", "", "Pre-mounted DriveWire slot 3 disk image for foggynet")
var DRIVE0 = flag.String("drive0", "", "Override drive 0 disk image for a .pak (also accepted as drive0=<path> or d0=<path> after the .pak)")
var DRIVE1 = flag.String("drive1", "", "Override drive 1 disk image for a .pak (also accepted as drive1=<path> or d1=<path> after the .pak)")
var DRIVE2 = flag.String("drive2", "", "Override drive 2 disk image for a .pak (also accepted as drive2=<path> or d2=<path> after the .pak)")
var DRIVE3 = flag.String("drive3", "", "Override drive 3 disk image for a .pak (also accepted as drive3=<path> or d3=<path> after the .pak)")
var VHD0 = flag.String("vhd0", "", "Override CoCoSDC/VHD 0 image for a .pak (also accepted as vhd0=<path> after the .pak)")
var VHD1 = flag.String("vhd1", "", "Override CoCoSDC/VHD 1 image for a .pak (also accepted as vhd1=<path> after the .pak)")
var RUN_MODE = flag.String("run", "", "Pak autorun mode (auto, none, fuji, lobby, dos, ...; also accepted as run=<mode> after the .pak)")

var (
	foggynetBootConfig bool
	foggynetBootMode   byte
	foggynetConfigDisk string
)

var the_ram Rammer
var person Personality

var LinkMap []*Section
var AbsLists []*ModSrc
var LinkLists []*ModSrc
var LinkSrc *ModSrc
var ReadCycleHistory uint64
var Os9CallsPending = make(map[string]*EventRec)

var Swi2PC uint
var Swi2Cycle uint
var RTI_PC uint
var RTICycle uint
var RTIStack uint
var RTIHistory [12]byte

const (
	C_NOP      = 0
	C_SHUTDOWN = 255

	// Long form codes, 128 to 191.
	// Followed by a 1-byte or 2-byte Size value.
	C_LOGGING = 130 // Ten levels, 130 to 139

	C_PRE_LOAD   = 163 // poke bytes packet, tconsole to tmanager: size, 2-byte addr, data[].
	C_RAM_CONFIG = 164 // Pico tells tconsole.

	C_DUMP_RAM  = 167
	C_DUMP_LINE = 168
	C_DUMP_STOP = 169
	C_DUMP_PHYS = 170

	C_EVENT             = 172
	C_DISK_READ         = 173
	C_DISK_WRITE        = 174
	C_COMPRESSED_CYCLES = 175

	EVENT_RTI  = 176
	EVENT_SWI2 = 177

	C_CORE_DUMP = 189 // 64KB RAM streaming: 1-byte chunk (0..255) + 256 bytes

	// Short form codes, 192 to 255.
	// The packet length does not follow,
	// but is in the low nybble.
	C_REBOOT      = 192 // low nybble is 0.  No payload.
	C_PUTCHAR     = 193 // low nybble is 1.  Payload is "Data"
	C_WRITE_CYCLE = 195 // *** low nybble is 3.  Payload is "AHi ALo Data"
	C_RAM3_WRITE  = 196 // low nybble is 4.  Payload is "AHighest AHi ALo Data"
	C_RAM5_WRITE  = 198 // low nybble is 6.  Payload is "PHighest PHi PLo AHi ALo Data"
	C_CYCLE       = 200 // one machine cycle. low nybble is 8. Payload is "cycle4 kind_fl1 data1 addr2"
	C_READ_CYCLE  = 211 // *** centipede: one read cycle: A A D
	C_FIC_CYCLE   = 227 // 0xE3: First Instruction Cycle: A A D (with source lookup)

	// C_NOKEY = 208  // low nybble is 0.
	// C_KEY = 211  // low nybble is 3.  Payload is { row, col, plane }

	// T_*: From Tether to Pico:
	T_DISK_READ = 173
	T_HELLO     = 178
	// T_COMMAND = 179  // Deleted: T_COMMAND functionality removed; U_COMMANDs are handled locally by Tether
	T_RPC       = 180
	T_PICO_RPC  = 181
	T_WALLTIME  = 182 // Payload: local time as 4-byte big-endian Unix seconds.
	P_FOGGYNET  = 184 // Bidirectional Becker serial tunnel for foggynet.
	// P_TETHER_DRUM = 185 is defined in tether_drum.go.
	T_JOYSTICK = 190 // Payload: [rx, ry, lx, ly, buttons] (0..63 axes, PA0..PA3 button mask).
)

// SessionPhase tracks the operational phase of the system:
// - "T Phase": TCL is running before the 6809 CPU is really launched
// - "U Phase": User is using the 6809 CPU to run user programs (basic, forth, NitrOS-9, Fuzix, etc.)
type SessionPhase string

const (
	T_Phase SessionPhase = "T Phase"
	U_Phase SessionPhase = "U Phase"
)

var CurrentPhase SessionPhase = T_Phase

func GetSessionPhase() SessionPhase {
	return CurrentPhase
}

func SetSessionPhase(phase SessionPhase) {
	CurrentPhase = phase
}

// UCommandHandler handles a user command invoked with ~command...
type UCommandHandler func(args string)

var UCommands = make(map[string]UCommandHandler)

func RegisterUCommand(name string, handler UCommandHandler) {
	UCommands[name] = handler
}

var currentChannelToPico chan []byte

func GetChannelToPico() chan []byte {
	return currentChannelToPico
}

// ExecuteUCommand is the stub/dispatcher for U_COMMANDs invoked with ~command...
// In either T Phase or U Phase, if a command is not defined, it prints:
// \r*** U_COMMAND not defined: [%s]\r
func ExecuteUCommand(cmd string) {
	trimmed := strings.TrimSpace(cmd)
	if trimmed != "" {
		parts := strings.SplitN(trimmed, " ", 2)
		verb := parts[0]
		args := ""
		if len(parts) > 1 {
			args = strings.TrimSpace(parts[1])
		}
		if handler, ok := UCommands[verb]; ok {
			handler(args)
			return
		}
	}
	fmt.Printf("\r*** U_COMMAND not defined: [%s]\r\n", cmd)
}

var uCmdChan = make(chan string, 10)
var uCmdMu sync.Mutex

var CommandStrings = map[byte]string{
	C_LOGGING + 0: "C_LOGGING_0",
	C_LOGGING + 1: "C_LOGGING_1",
	C_LOGGING + 2: "C_LOGGING_2",
	C_LOGGING + 3: "C_LOGGING_3",
	C_LOGGING + 4: "C_LOGGING_4",
	C_LOGGING + 5: "C_LOGGING_5",
	C_LOGGING + 6: "C_LOGGING_6",
	C_LOGGING + 7: "C_LOGGING_7",
	C_LOGGING + 8: "C_LOGGING_8",
	C_LOGGING + 9: "C_LOGGING_9",
	C_PUTCHAR:     "C_PUTCHAR",
	C_PRE_LOAD:    "C_PRE_LOAD",
	C_RAM_CONFIG:  "C_RAM_CONFIG",
	C_DUMP_RAM:    "C_DUMP_RAM",
	C_DUMP_LINE:   "C_DUMP_LINE",
	C_DUMP_STOP:   "C_DUMP_STOP",
	C_DUMP_PHYS:   "C_DUMP_PHYS",
	C_WRITE_CYCLE: "C_WRITE_CYCLE",
	C_RAM3_WRITE:  "C_RAM3_WRITE",
	C_RAM5_WRITE:  "C_RAM5_WRITE",
	C_READ_CYCLE:  "C_READ_CYCLE",
	C_FIC_CYCLE:   "C_FIC_CYCLE",

	C_CYCLE:    "C_CYCLE",
	C_EVENT:    "C_EVENT",
	EVENT_RTI:  "EVENT_RTI",
	EVENT_SWI2: "EVENT_SWI2",

	C_TURBOLAB_START: "C_TURBOLAB_START",
	C_TRACE_CYCLES:   "C_TRACE_CYCLES",
	C_FAULT:          "C_FAULT",
	C_CORE_DUMP:       "C_CORE_DUMP",
	P_FOGGYNET:        "P_FOGGYNET",
	P_TETHER_DRUM:     "P_TETHER_DRUM",
	T_JOYSTICK:        "T_JOYSTICK",
	P_BONOBO_MCP:      "P_BONOBO_MCP",
	C_BONOBO_RESET:    "C_BONOBO_RESET",
	C_BONOBO_CONSOLE:  "C_BONOBO_CONSOLE",
	C_BONOBO_PM_BEGIN: "C_BONOBO_PM_BEGIN",
	C_BONOBO_PM_DATA:  "C_BONOBO_PM_DATA",
	C_BONOBO_PM_END:   "C_BONOBO_PM_END",
}

var Swi2Num byte
var Swi2WriteHistory [12]byte
var Swi2WriteFuse uint
var Swi2WriteReg = [12]string{
	"CC", "A",
	"B", "DP",
	"X.hi", "X.lo",
	"Y.hi", "Y.lo",
	"U.hi", "U.lo",
	"PC.hi", "PC.lo",

	//"PC.lo", "PC.hi",
	//"U.lo", "U.hi",
	//"Y.lo", "Y.hi",
	//"X.lo", "X.hi",
	//"DP", "A",
	//"B", "CC",
}

var NormalKeys = "@ABCDEFG" + "HIJKLMNO" + "PQRSTUVW" + "XYZ^\n\b\t " + "01234567" + "89:;,-./" + "\r\014\003"
var ShiftedKeys = "@abcdefg" + "hijklmno" + "pqrstuvw" + "xyz^\n\b\t " + "\177!\"#$%&'" + "()*+<=>?" + "\r\014\003"

var LastSerialNumber uint

func MintSerial() uint {
	LastSerialNumber++
	return LastSerialNumber
}

// CpuFlags are the five extra bits on bus G1 to G5
// when the counter is in State 2.  G0 is R/W but
// we don't need to show that, because it's already
// been printed on the trace line.
var LookupCpuFlags [64]string

func init() {
	for i := 0; i < 64; i++ {
		s := ""
		if (i & 0x01) != 0 {
			// don't show the R/W bit.
		}
		if (i & 0x02) != 0 {
			s += "V" // AVMA -> V
		}
		if (i & 0x04) != 0 {
			s += "L" // LIC -> L
		}
		if (i & 0x08) != 0 {
			s += "A" // BA -> A
		}
		if (i & 0x10) != 0 {
			s += "S" // BS -> S
		}
		if (i & 0x20) != 0 {
			s += "Y" // BUSY -> Y
		}
		LookupCpuFlags[i] = s
	}
}

// plane: 0=no key 1=normal 2=shifted
func LookupCocoKey(ascii byte) (row, col, plane byte) {
	lenNK, lenSK := len(NormalKeys), len(ShiftedKeys)
	var ch byte
	for r := 0; r < 7; r++ {
		for c := 0; c < 8; c++ {
			i := r*8 + c
			if i < lenNK {
				ch = NormalKeys[i]
				if ch == ascii {
					row = (byte(1) << r)
					col = (byte(1) << c)
					return row, col, 1
				}
			}
			if i < lenSK {
				ch = ShiftedKeys[i]
				if ch == ascii {
					row = (byte(1) << r)
					col = (byte(1) << c)
					return row, col, 2
				}
			}
		}
	}
	return 0, 0, 0
}

func logGetByte(x byte, why string) {
	if *USB_VERBOSE {
		out := ""
		if why == "cmd" {
			out = ">>>>>"
		}
		if 32 <= x && x <= 126 {
			log.Printf("GetByte %s .... %02x = '%c' %s", why, x, x, out)
		} else if x == 13 {
			log.Printf("GetByte %s ---- %02x ------------------- %s", why, x, out)
		} else if x == 10 {
			log.Printf("GetByte %s ==== %02x =================== %s", why, x, out)
		} else if x == 0 {
			log.Printf("GetByte %s .... %02x 0000000000000000000 %s", why, x, out)
		} else {
			s, _ := CommandStrings[x]
			log.Printf("GetByte %s ---- %02x     (%d. %q)", why, x, x, s)
		}
	}
}

func WriteBytes(channelToPico chan []byte, vec ...byte) {
	if *TETHER_LOG_USB {
		ser := atomic.AddUint64(&tetherLogUsbSerial, 1)
		log.Printf("_%d COBS OUT: len=%d %x", ser, len(vec), vec)
	}
	if *USB_VERBOSE {
		Logf("WriteBytes: [%d.] { % 3x }", len(vec), vec)
	}
	channelToPico <- vec
}

var cr bool

type EventRec struct {
	Number    byte
	PC        uint
	Cycle     uint
	Os9Num    byte
	Datas     []byte
	Addrs     []uint
	Call      string
	SerialNum uint
}

func TryRun(inkey chan byte, person Personality) {
	defer func() {
		r := recover()
		if r != nil {
			fmt.Printf("[recover: %q]\n", r)
		}
	}()
	Run(inkey, person)
}

func main() {
	for _, arg := range os.Args[1:] {
		if arg == "--exit" || arg == "-exit" || arg == "--exit=true" || arg == "-exit=true" || arg == "--exit=1" || arg == "-exit=1" {
			os.Exit(0)
		}
	}
	if pakPath, wantsHelp := detectPakHelpRequest(os.Args[1:]); wantsHelp {
		text, err := ReadPakHelp(pakPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tether: %v\n", err)
			os.Exit(1)
		}
		fmt.Print(text)
		if len(text) > 0 && text[len(text)-1] != '\n' {
			fmt.Println()
		}
		os.Exit(0)
	}

	log.SetFlags(0)
	flag.Parse()

	if *EXIT {
		os.Exit(0)
	}
	cobs.UseChecksums = *COBS_CHECKSUMS
	InstallLimitedLogWriter()

	if *JUST_DECODE_PM != "" {
		RunDecodePostmortem(*JUST_DECODE_PM, *LINKMAP, *GAME_MAP)
		return
	}

	if *JUST_LIST_SESSIONS {
		RunJustListSessions()
		return
	}
	if *JUST_SCAN {
		RunJustScan()
		return
	}
	if *JUST_COLD_INIT_CENTIPEDE32Z != "" || *JUST_COLD_INIT_TFR911H != "" {
		explicitWire := false
		flag.Visit(func(f *flag.Flag) {
			if f.Name == "wire" {
				explicitWire = true
			}
		})
		if *JUST_COLD_INIT_CENTIPEDE32Z != "" {
			RunJustColdInitCentipede32z(*JUST_COLD_INIT_CENTIPEDE32Z, explicitWire)
		} else {
			RunJustColdInitTfr911h(*JUST_COLD_INIT_TFR911H, explicitWire)
		}
		return
	}

	// Resolve --wire=<label selector> (e.g. --wire=id=yksi, --wire=b=tfr9,v=911h)
	// before any board-contacting command runs.
	ResolveWireFlag()

	if *JUST_UPLOAD != "" {
		tmp, err := os.MkdirTemp("", "just-upload-*")
		if err != nil {
			log.Fatalf("FAILED TO CREATE TEMP DIR: %v", err)
		}
		tmpDirToClean = tmp
		if strings.Contains(*JUST_UPLOAD, "=") {
			var injectCmds []string
			pairs := strings.Split(*JUST_UPLOAD, ",")
			for i, pair := range pairs {
				parts := strings.SplitN(pair, "=", 2)
				if len(parts) != 2 {
					log.Fatalf("INVALID JUST_UPLOAD SYNTAX (expected target=source): %q", pair)
				}
				target := parts[0]
				source := parts[1]
				
				in, err := os.Open(source)
				if err != nil {
					log.Fatalf("FAILED TO OPEN SOURCE FILE %q: %v", source, err)
				}
				
				tmpName := fmt.Sprintf("tmp%d", i)
				outPath := filepath.Join(tmp, tmpName)
				out, err := os.Create(outPath)
				if err != nil {
					log.Fatalf("FAILED TO CREATE TEMP FILE %q: %v", outPath, err)
				}
				
				_, err = io.Copy(out, in)
				if err != nil {
					log.Fatalf("FAILED TO COPY FILE %q: %v", source, err)
				}
				in.Close()
				out.Close()
				
				injectCmds = append(injectCmds, fmt.Sprintf("cp /pc/%s %s", tmpName, target))
			}
			*PC_DIR = tmp
			*JUST_INJECT = strings.Join(injectCmds, " ; ")
		} else {
			in, err := os.Open(*JUST_UPLOAD)
			if err != nil {
				log.Fatalf("FAILED TO OPEN UPDATE ZIP: %v", err)
			}
			outPath := filepath.Join(tmp, "update.zip")
			out, err := os.Create(outPath)
			if err != nil {
				log.Fatalf("FAILED TO CREATE TEMP ZIP: %v", err)
			}
			_, err = io.Copy(out, in)
			if err != nil {
				log.Fatalf("FAILED TO COPY ZIP: %v", err)
			}
			in.Close()
			out.Close()

			*PC_DIR = tmp
			cmd := "rsync-a /pc/update.zip! /"
			*JUST_INJECT = cmd
		}
	}

	// Just-ping mode: connect, ping, exit.
	if *JUST_PING >= 0 {
		RunJustPing(uint32(*JUST_PING))
		return
	}
	// Just-restart mode: connect and restart the Pico.
	var doJustRestart bool
	var doBootMode bool
	var explicitBind bool
	explicitFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) {
		explicitFlags[f.Name] = true
		if f.Name == "just-restart" {
			doJustRestart = true
		}
		if f.Name == "bootmode" {
			doBootMode = true
		}
		if f.Name == "bind" {
			explicitBind = true
		}
	})
	pakArgv := flag.Args()
	if *PAK == "" && *JUST_BOOT_PAK == "" && len(pakArgv) > 0 &&
		strings.HasSuffix(strings.ToLower(pakArgv[0]), ".pak") {
		*PAK = pakArgv[0]
		pakArgv = pakArgv[1:]
	}
	if *PAK != "" {
		pm, err := MountPak(*PAK, *PAK_STATE_DIR)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tether: %v\n", err)
			os.Exit(1)
		}
		defer CleanupPak()
		driveFlags := map[string]string{
			"drive0": *DRIVE0,
			"drive1": *DRIVE1,
			"drive2": *DRIVE2,
			"drive3": *DRIVE3,
			"vhd0":   *VHD0,
			"vhd1":   *VHD1,
		}
		pakArgv, err = pm.ApplyDriveOverrides(driveFlags, pakArgv, explicitFlags)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tether: %v\n", err)
			os.Exit(1)
		}
		if *TRACE != "" {
			tm, err := ParseTraceMode(*TRACE)
			if err != nil {
				fmt.Fprintf(os.Stderr, "tether: %v\n", err)
				os.Exit(1)
			}
			pakArgv = append(pakArgv, "trace="+tm.String())
		}
		runMode, _, normArgv := extractPakRunMode(pakArgv, *RUN_MODE, explicitFlags["run"])
		pakArgv = normArgv
		hasHat := pakArgvHasToken(pakArgv, "hat")
		ApplyPakManifestDefaults(pm.Manifest, explicitFlags)
		pakArgv = ApplyNekotosOverrides(pakArgv, explicitFlags)
		if hasHat && !explicitFlags["foggynet"] {
			*FOGGYNET = false
		}
		foggynetBootConfig = false
		foggynetBootMode = 0
		foggynetConfigDisk = ""
		if *FOGGYNET {
			switch strings.ToLower(runMode) {
			case "fuji":
				foggynetBootConfig = true
				foggynetBootMode = 0
				foggynetConfigDisk = ResolvePakDiskPath("autorun.dsk")
				if !explicitFlags["dw0"] {
					*DW_DRIVE0 = ""
				}
			case "lobby":
				foggynetBootConfig = true
				foggynetBootMode = 2
				foggynetConfigDisk = ResolvePakDiskPath("autorun.dsk")
				if !explicitFlags["dw0"] {
					*DW_DRIVE0 = ""
				}
			}
		}
		hooks, err := pm.ParsePakHooks(pakArgv)
		if err != nil {
			fmt.Fprintf(os.Stderr, "tether: %v\n", err)
			os.Exit(1)
		}
		pm.ApplyPreBootHooks(hooks)
		bootFlags := 0
		if pm.Manifest.PassiveBoot || *PASSIVE || pakArgvRequestsCoco3Host(pakArgv) {
			bootFlags |= 0x04 // BOOT_REQ_FLAG_PASSIVE: skip active gspoon bus driving (CoCo 1/2/3 safe)
		}
		RunBootPak(pm.VfsPath, pakArgv, bootFlags, false)
		pm.StartPostBootHooks(hooks)
		// Do not return, continue to normal console (serving /pak)
	}
	if *JUST_BOOT_PAK != "" {
		RunBootPak(*JUST_BOOT_PAK, flag.Args(), 0, true)
		return
	}
	if *JUST_DIAGNOSE_RP2350B {
		RunJustDiagnoseRP2350B(explicitFlags["wire"])
		return
	}
	if *JUST_DIAGNOSE_FUJINET {
		RunJustDiagnoseFujinet(explicitFlags["wire"])
		return
	}
	if explicitFlags["just-cold-init-fujinet-esp32-devkitc"] || *JUST_COLD_INIT_FUJINET != "" {
		RunJustColdInitFujinetEsp32Devkitc(*JUST_COLD_INIT_FUJINET, explicitFlags["wire"], *ESP32_WIRE, *SKIP_WIFI, *WIPE_WIFI)
		return
	}
	if doJustRestart {
		RunJustRestart(uint32(*JUST_RESTART), true)
		return
	}
	if doBootMode {
		RunJustRestart(uint32(*BOOTMODE), false)
		// Do not return, continue to normal console
	}
	if *JUST_SET_LABEL != "" {
		RunJustSetLabel(*JUST_SET_LABEL)
		return
	}
	// Just-bootsel mode: connect, reboot into BOOTSEL, and exit without flashing.
	if *JUST_BOOTSEL {
		RunJustBootsel(explicitFlags["wire"])
		return
	}
	// Just-reflash mode: connect, reboot into BOOTSEL, copy UF2 file.
	if *JUST_REFLASH != "" {
		RunJustReflash(*JUST_REFLASH)
		return
	}
	// Just-reformat mode: connect and reformat LittleFS.
	if *JUST_REFORMAT {
		RunJustAction("reformat")
		return
	}
	if *JUST_GET_LABEL {
		RunJustGetLabel()
		return
	}
	if *JUST_GET_RAM != "" {
		RunJustGetRam(*JUST_GET_RAM)
		return
	}
	// Just-get-text mode: connect, fetch ram via get-ram, decode 6-bit VDG to ASCII, print lines to stdout.
	justGetTextSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "just-get-text" {
			justGetTextSet = true
		}
	})
	if *JUST_GET_TEXT != "" || justGetTextSet {
		RunJustGetText(*JUST_GET_TEXT)
		return
	}
	justGetPmodeSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "just-get-pmode" {
			justGetPmodeSet = true
		}
	})
	if *JUST_GET_PMODE != "" || justGetPmodeSet {
		RunJustGetPmode(*JUST_GET_PMODE)
		return
	}
	justGetHscreenSet := false
	flag.Visit(func(f *flag.Flag) {
		if f.Name == "just-get-hscreen" {
			justGetHscreenSet = true
		}
	})
	if *JUST_GET_HSCREEN != "" || justGetHscreenSet {
		RunJustGetHscreen(*JUST_GET_HSCREEN)
		return
	}
	if *JUST_GET_CYCLES {
		RunJustGetCycles()
		return
	}

	if *MCP != "" && !explicitFlags["n"] {
		*NO_KEYBOARD = true
	}
	// The /pc directory is never created by tether (it is verified on every RPC; spec 11.13).
	if *MCP == "" {
		if fi, err := os.Stat(*PC_DIR); err != nil || !fi.IsDir() {
			fmt.Fprintf(os.Stderr, "tether: WARNING: %s does not exist, so /pc is disabled (mkdir it, or use -pc)\n", *PC_DIR)
		}
	}

	if *COOKED && *READLINE {
		Fatalf("cannot specify both -cooked and -readline")
	}

	if runtime.GOOS != "windows" && *JUST_INJECT == "" && *JUST_TYPE == "" && !*NO_KEYBOARD {
		if !*COOKED {
			SaveSttyState()
			SetSttyCbreak()
		} else if *PASS_CTRL_C && isStdinTTY() {
			SaveSttyState()
			SetSttyCookedPassCtrlC()
		}
	}
	defer func() { Shutdown(recover()) }()

	switch *LEVEL {
	case 0:
		if *COCO3 {
			c3 := new(Coco3Ram)
			c3.gimeRomMode = (*BOOTMODE & 1024) == 0
			c3.mmu256K = true
			c3.mmuMask = 0x3F // Default 512K TetherDrum until get-video-state reports exact mask
			io := c3.IoPhys()
			task0 := [8]byte{0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F}
			task1 := [8]byte{0x38, 0x30, 0x31, 0x32, 0x33, 0x3D, 0x35, 0x3F}
			for s := uint(0); s < 8; s++ {
				c3.trackRam[io+0xA0+s] = task0[s]
				c3.trackRam[io+0xA8+s] = task1[s]
			}
			the_ram = c3
		} else {
			the_ram = new(Coco1Ram)
		}
		person = new(Plain)

	case 1:
		the_ram = new(Coco1Ram)
		person = new(Os9Level1)

	case 2:
		the_ram = new(Coco3Ram)
		person = new(Os9Level2)

	default:
		Panicf("Bad NitrOS9 Level: %d", *LEVEL)
		panic(0)
	}

	inkey := make(chan byte, 1024)
	if !*NO_KEYBOARD {
		if *COOKED {
			go CookedInkeyRoutine(inkey)
		} else if *READLINE {
			go ReadlineInkeyRoutine(inkey)
		} else {
			go InkeyRoutine(inkey)
		}
	}

	sigChan := make(chan os.Signal, 2)
	signal.Notify(sigChan, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		sig := <-sigChan
		if sig == syscall.SIGINT {
			if *COOKED && *PASS_CTRL_C && !*NO_KEYBOARD && !turbolabActive.Load() {
				CloseActiveWire()
				RestoreSttyState()
				fmt.Printf("\r\n[tether: quit with ^]]\r\n")
				os.Exit(0)
			}
			fmt.Printf("\n[SIGINT]\n")
			if turbolabActive.Load() {
				if ch := GetChannelToPico(); ch != nil {
					select {
					case ch <- []byte{T_SIGINT}:
					default:
					}
					select {
					case <-turbolabDoneChan:
						return
					case <-sigChan:
					case <-time.After(2500 * time.Millisecond):
					}
				}
				if gTurbolab != nil && gTurbolab.Speed != nil {
					gTurbolab.Speed.PrintReport()
				}
			}
			CloseActiveWire()
			RestoreSttyState()
			fmt.Fprintf(os.Stderr, "Interrupted by SIGINT (^C); tether exiting.\n")
			os.Exit(130)
		} else if sig == syscall.SIGTERM {
			if gTurbolab != nil && gTurbolab.Speed != nil {
				gTurbolab.Speed.PrintReport()
			}
			CloseActiveWire()
			RestoreSttyState()
			fmt.Printf("\n[SIGTERM]\n")
			fmt.Fprintf(os.Stderr, "Terminated by SIGTERM; tether exiting.\n")
			os.Exit(143)
		} else {
			RestoreSttyState()
			fmt.Fprintf(os.Stderr, "Terminated by signal %v; tether exiting.\n", sig)
			os.Exit(1)
		}
	}()

	if *ABSLISTS != "" {
		for _, filename := range strings.Split(*ABSLISTS, ",") {
			if filename == "" {
				continue
			}
			lf := LoadFile(filename)
			AbsLists = append(AbsLists, lf)
			log.Printf("LOADED ABS LIST_FILENAME %q (%d)", filename, len(lf.Src))

			if false {
				for k, v := range lf.Src {
					log.Printf("ITEM_LOADED ABS %04x :: %q :: %q", k, v, filename)
				}
			}
		}
	}

	if true || *LINKMAP != "" {
		LinkMap = ReadMap(*LINKMAP)

		for _, filename := range strings.Split(*LINKLISTS, ",") {
			if filename == "" {
				continue
			}
			lf := LoadFile(filename)
			LinkLists = append(LinkLists, lf)
			log.Printf("LOADED LIST_FILENAME %q (%d)", filename, len(lf.Src))

			for k, v := range lf.Src {
				log.Printf("ITEM_LOADED %04x :: %q :: %q", k, v, filename)
			}
		}
		LinkSrc = ComputeLinkSrc(LinkMap, LinkLists, AbsLists)
		log.Printf("ComputeLinkSrc returns %d items", len(LinkSrc.Src))

		if false {
			var keys []uint
			for k := range LinkSrc.Src {
				keys = append(keys, k)
			}
			slices.Sort(keys)

			for _, k := range keys {
				v := LinkSrc.Src[k]
				log.Printf("ComputeLinkSrc %04x -> %s", k, v)
			}
		}
	}

	if *BIND != "" && (explicitBind || (*JUST_INJECT == "" && *JUST_TYPE == "")) {
		joyTracker := NewWebJoystickTracker(
			DefaultJoyMinButtonHold,
			func() bool { return JOY_LEFT != nil && *JOY_LEFT },
			func() bool { return IsGimeGraphics() || IsGimeText() },
			SendJoystickPacketToPico,
		)
		ready := make(chan struct{})
		go WebServer(&WebConsoleConfig{
			Bind:         *BIND,
			ExplicitBind: explicitBind,
			Session:      *SESSION,
			Ready:        ready,
			Key: func(flags uint, s string) {
				ch := KeystrokeValue(flags, s)
				if ch >= 1 {
					inkey <- ch
				}
			},
			Mouse: joyTracker.HandleMouseEvent,
		})
		select {
		case <-ready:
		case <-time.After(500 * time.Millisecond):
		}
	}
	OpenDisks(*DISKS)
	for {
		TryRun(inkey, person)
		time.Sleep(1 * time.Second)
	}
}

func CookedInkeyRoutine(inkey chan byte) {
	defer func() {
		r := recover()
		if r != nil {
			Logf("CookedInkeyRoutine: recovers panic: %v", r)
		}
	}()

	// Allow serial link a moment to initialize
	time.Sleep(300 * time.Millisecond)

	ttyCooked := isStdinTTY()
	reader := bufio.NewReader(os.Stdin)
	var lineBuf []byte
	for {
		b, err := reader.ReadByte()
		if err != nil {
			if err != io.EOF {
				Logf("CookedInkeyRoutine: stdin read error: %v", err)
			}
			if len(lineBuf) == 0 {
				break
			}
			b = '\n' // flush trailing unterminated line before EOF
		}

		if *PASS_CTRL_C && b == 0x1D { // ^] quits tether if delivered as a byte
			RestoreSttyState()
			CloseActiveWire()
			fmt.Printf("\r\n[tether: quit with ^]]\r\n")
			os.Exit(0)
		}

		if b == 3 { // ^C (flushed immediately via VEOL in cooked -pass_ctrl_c mode)
			lineBuf = lineBuf[:0]
			if ttyCooked {
				os.Stdout.Write([]byte{'\r', '\n'})
				lineEchoSuppressor.Expect([]byte("^C\r\n"), 2*time.Second)
			} else {
				lineEchoSuppressor.Clear()
			}
			inkey <- 3
			time.Sleep(200 * time.Millisecond)
			if err == io.EOF {
				break
			}
			continue
		}

		if b != '\n' && b != '\r' {
			lineBuf = append(lineBuf, b)
			continue
		}
		if b == '\r' {
			if next, perr := reader.Peek(1); perr == nil && len(next) == 1 && next[0] == '\n' {
				_, _ = reader.ReadByte()
			}
		}

		line := string(lineBuf)
		lineBuf = lineBuf[:0]

		if line == "^C" || line == "^c" {
			if ttyCooked {
				lineEchoSuppressor.Expect([]byte("^C\r\n"), 2*time.Second)
			} else {
				lineEchoSuppressor.Clear()
			}
			inkey <- 3 // Control-C
			time.Sleep(200 * time.Millisecond)
			if err == io.EOF {
				break
			}
			continue
		}
		if strings.HasPrefix(line, "~") {
			if strings.HasPrefix(line, "~~") {
				lit := line[1:]
				if ttyCooked {
					expected := append([]byte(lit), '\r', '\n')
					lineEchoSuppressor.Expect(expected, 2*time.Second)
				}
				for _, ch := range []byte(lit) {
					inkey <- ch
					time.Sleep(5 * time.Millisecond)
				}
				inkey <- 13
				time.Sleep(200 * time.Millisecond)
				if err == io.EOF {
					break
				}
				continue
			}
			uCmdChan <- line[1:]
			time.Sleep(50 * time.Millisecond)
			if err == io.EOF {
				break
			}
			continue
		}
		if ttyCooked {
			expected := append([]byte(line), '\r', '\n')
			lineEchoSuppressor.Expect(expected, 2*time.Second)
		}
		for _, ch := range []byte(line) {
			inkey <- ch
			time.Sleep(5 * time.Millisecond)
		}
		inkey <- 13 // Carriage Return (Enter)
		time.Sleep(200 * time.Millisecond)
		if err == io.EOF {
			break
		}
	}
	// EOF reached. Wait briefly for output from Pico to arrive and be printed, then exit cleanly.
	if *COOKED_DRAIN > 0 {
		time.Sleep(*COOKED_DRAIN)
		CloseActiveWire()
		RestoreSttyState()
		os.Exit(0)
	}
	select {}
}

func InkeyRoutine(inkey chan byte) {
	defer func() {
		r := recover()
		if r != nil {
			Logf("InkeyRoutine: recovers panic: %v", r)
		}
	}()

	var lineBuf []byte
	var caretBuf []byte
	atStartOfLine := true
	readingCmd := false

	// ANSI escape sequence parser state
	escBuf := []byte{}
	escActive := false
	escTimer := time.NewTimer(0)
	if !escTimer.Stop() {
		<-escTimer.C
	}

	sendKey := func(ch byte) {
		if ch == 10 {
			// Linux terminal sends LF for Enter; firmware expects CR
			ch = 13
		}
		if ch == 127 {
			// Change DEL to BS
			ch = 8
			if *USB_VERBOSE {
				Logf("Inkey: Changing DEL to BS")
			}
		}
		if *USB_VERBOSE {
			Logf("Inkey: $%02x = %d.", ch, ch)
		}
		inkey <- ch
	}

	// Single persistent goroutine to read stdin bytes
	rawCh := make(chan byte, 16)
	go func() {
		for {
			bb := make([]byte, 1)
			_, err := os.Stdin.Read(bb)
			if err != nil {
				// Stdin closed or EOF; terminate reader goroutine cleanly
				return
			}
			rawCh <- bb[0]
		}
	}()

	for {
		// Wait for a byte, with ESC timeout if in escape sequence
		var ch byte
		if escActive {
			select {
			case ch = <-rawCh:
				// Got a byte while in escape sequence
			case <-escTimer.C:
				// ESC timed out — send bare ESC and reset
				escActive = false
				sendKey(27)
				escBuf = nil
				continue
			}
		} else {
			ch = <-rawCh
		}

		// Process escape sequences
		if escActive {
			escBuf = append(escBuf, ch)
			s := string(escBuf)

			// Check if this is a complete sequence
			done := false
			var mapped byte

			if len(escBuf) == 1 {
				if ch == '[' || ch == 'O' {
					// Continue collecting
				} else {
					// Unknown after ESC — send ESC + this char
					sendKey(27)
					escActive = false
					escBuf = nil
					// Fall through to process ch normally below
					goto normalKey
				}
			} else {
				// Multi-byte sequence: check for terminal letter or ~
				if (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') || ch == '~' {
					done = true
					switch s {
					case "[A", "OA":
						mapped = 128 // Up
					case "[B", "OB":
						mapped = 129 // Down
					case "[C", "OC":
						mapped = 131 // Cursor Right (non-destructive)
					case "[D", "OD":
						mapped = 130 // Cursor Left (non-destructive)
					case "[1;2A": // Shift-Up
						mapped = 132 // Page Up
					case "[1;2B": // Shift-Down
						mapped = 133 // Page Down
					case "[1;2C": // Shift-Right
						mapped = 131 // Cursor Right (same as plain)
					case "[1;2D": // Shift-Left
						mapped = 130 // Cursor Left (same as plain)
					case "[5~": // Page Up
						mapped = 132
					case "[6~": // Page Down
						mapped = 133
					default:
						mapped = 0 // Unknown sequence, discard
					}
				} else if len(escBuf) > 8 {
					// Too long, discard
					done = true
					mapped = 0
				}
				// Otherwise keep collecting (e.g. "[1;2" not yet complete)
			}

			if done {
				escActive = false
				escBuf = nil
				if mapped != 0 {
					sendKey(mapped)
				}
			}
			continue
		}

		if len(caretBuf) > 0 {
			if len(caretBuf) == 1 && (ch == 'C' || ch == 'c') {
				caretBuf = append(caretBuf, ch)
				os.Stdout.Write([]byte{ch})
				continue
			}
			if len(caretBuf) == 2 && (ch == '\r' || ch == '\n') {
				os.Stdout.Write([]byte{'\r', '\n'})
				caretBuf = nil
				atStartOfLine = true
				sendKey(3) // Control-C
				continue
			}
			if ch == 8 || ch == 127 {
				caretBuf = caretBuf[:len(caretBuf)-1]
				os.Stdout.Write([]byte{8, ' ', 8})
				atStartOfLine = (len(caretBuf) == 0)
				continue
			}
			for range caretBuf {
				os.Stdout.Write([]byte{8, ' ', 8})
			}
			for _, b := range caretBuf {
				sendKey(b)
			}
			caretBuf = nil
			atStartOfLine = false
		}

		if ch == 27 && !readingCmd {
			// Start escape sequence collection
			escActive = true
			escBuf = nil
			escTimer.Reset(100 * time.Millisecond)
			continue
		}

	normalKey:
		if readingCmd {
			if len(lineBuf) == 0 && ch == '~' {
				readingCmd = false
				atStartOfLine = false
				os.Stdout.Write([]byte{8, ' ', 8})
				// Fall through to send the ~ over USB
			} else {
				if ch == '\r' || ch == '\n' {
					uCmdChan <- string(lineBuf)
					readingCmd = false
					atStartOfLine = true
					os.Stdout.Write([]byte{'\r', '\n'})
				} else if ch == 3 {
					readingCmd = false
					atStartOfLine = true
					os.Stdout.Write([]byte("^C\r\n"))
				} else if ch == 24 {
					readingCmd = false
					atStartOfLine = true
					os.Stdout.Write([]byte("^X\r\n"))
				} else if ch == 8 || ch == 127 {
					if len(lineBuf) > 0 {
						lineBuf = lineBuf[:len(lineBuf)-1]
						os.Stdout.Write([]byte{8, ' ', 8})
					}
				} else if ch >= 32 && ch <= 126 {
					lineBuf = append(lineBuf, ch)
					os.Stdout.Write([]byte{ch})
				}
				continue
			}
		}

		if atStartOfLine && ch == '~' {
			readingCmd = true
			lineBuf = []byte{}
			os.Stdout.Write([]byte{'~'})
			continue
		}
		if atStartOfLine && ch == '^' {
			caretBuf = []byte{'^'}
			os.Stdout.Write([]byte{'^'})
			continue
		}
		atStartOfLine = (ch == '\r' || ch == '\n')

		if *PASS_CTRL_C && ch == 0x1D { // ^] quits, since ^C goes to the 6309.
			if runtime.GOOS != "windows" {
				RestoreSttyState()
			}
			CloseActiveWire()
			fmt.Printf("\r\n[tether: quit with ^]]\r\n")
			os.Exit(0)
		}

		sendKey(ch)
	}
}

func TryInkey(inkey chan byte) (byte, bool) {
	select {
	case x := <-inkey:
		return x, true
	default:
		return 0, false
	}
}

var shutdownOnce sync.Once

func Shutdown(r any) {
	shutdownOnce.Do(func() {
		defer func() {
			if r2 := recover(); r2 != nil {
				fmt.Fprintf(os.Stderr, "*** RECOVERED SECONDARY PANIC DURING SHUTDOWN: %v\n", r2)
			}
			RestoreSttyState()
			os.Exit(13)
		}()

		if r != nil {
			fmt.Printf("***\n*** CAUGHT ERROR: %v\n***\n", r)
			fmt.Fprintf(os.Stderr, "***\n*** CAUGHT ERROR: %v\n***\n", r)
		}

		CloseActiveWire()
		RestoreSttyState()

		if r != nil {
			if the_ram != nil {
				func() {
					defer func() { _ = recover() }()
					the_ram.Dump()
				}()
			}
			fmt.Printf("*** SHUTDOWN\n")
			fmt.Fprintf(os.Stderr, "*** SHUTDOWN\n")
			debug.PrintStack()
			os.Exit(13)
		}
		os.Exit(0)
	})
}

var (
	activeWireMu     sync.Mutex
	activeWireCloser io.Closer
)

func setActiveWireCloser(c io.Closer) {
	activeWireMu.Lock()
	activeWireCloser = c
	activeWireMu.Unlock()
}

func CloseActiveWire() {
	activeWireMu.Lock()
	c := activeWireCloser
	activeWireCloser = nil
	activeWireMu.Unlock()
	if c != nil {
		_ = c.Close()
	}
}

type ActiveSerial struct {
	Options OpenSerialOptions
	In      chan []byte
	Out     chan byte
}

func NewActiveSerial(options OpenSerialOptions) *ActiveSerial {
	uc := &ActiveSerial{
		Options: options,
		In:      make(chan []byte, 1024),
		Out:     make(chan byte, 1024),
	}
	go uc.loop()
	return uc
}

func (uc *ActiveSerial) loop() {
	var wasOpen bool
	for {
		serialPort, err := OpenSerial(uc.Options)
		if err != nil {
			if !wasOpen && strings.HasPrefix(uc.Options.PortName, "exec:") {
				RestoreSttyState()
				fmt.Fprintf(os.Stderr, "tether: failed to start %s: %v\n", uc.Options.PortName, err)
				os.Exit(1)
			}
			if !wasOpen && !*RECONNECT && isSerialBusy(err) {
				RestoreSttyState()
				fmt.Fprintf(os.Stderr, "tether: serial device %s is busy (already open; pass --nonexclusive to override): %v\n", uc.Options.PortName, err)
				os.Exit(1)
			}
			if !isSerialBusy(err) && strings.HasPrefix(uc.Options.PortName, "/dev/ttyACM") {
				if matches, _ := filepath.Glob("/dev/ttyACM*"); len(matches) > 0 {
					for _, m := range matches {
						if m != uc.Options.PortName {
							log.Printf("ActiveSerial: switching port %s -> %s", uc.Options.PortName, m)
							uc.Options.PortName = m
							break
						}
					}
				}
			}
			if wasOpen {
				log.Printf("UsbClosed")
				wasOpen = false
				if !*RECONNECT {
					fmt.Printf("\n[USB Disconnected: '%s']\n", uc.Options.PortName)
					fmt.Fprintf(os.Stderr, "USB Disconnected: %s: %v\n", uc.Options.PortName, err)
					RestoreSttyState()
					os.Exit(0)
				}
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}

		if !wasOpen {
			log.Printf("UsbOpen")
			wasOpen = true
		}
		setActiveWireCloser(serialPort)

		done := make(chan struct{})

		// Reader goroutine
		go func() {
			buf := make([]byte, 1024)
			for {
				n, err := serialPort.Read(buf)
				if err != nil {
					close(done)
					return
				}
				for i := 0; i < n; i++ {
					uc.Out <- buf[i]
				}
			}
		}()

		// Writer
		// 1. send a raw 0 COBS mark to abort any partial packet in progress
		serialPort.Write([]byte{0x00})

		// 2. Send a T_HELLO packet { 178, 129, 0 } and a terminating raw 0 COBS mark
		helloEncoded := cobs.Encode([]byte{T_HELLO, 129, 0})
		helloEncoded = append(helloEncoded, 0x00)
		serialPort.Write(helloEncoded)

	WRITER:
		for {
			select {
			case <-done:
				// Connection lost from reader's perspective
				break WRITER
			case packet := <-uc.In:
				encoded := cobs.Encode(packet)
				encoded = append(encoded, 0x00)
				_, err := serialPort.Write(encoded)
				if err != nil {
					// Write failed, connection lost
					break WRITER
				}
			}
		}

		setActiveWireCloser(nil)
		serialPort.Close()
		if wasOpen && !*RECONNECT {
			for i := 0; i < 50 && len(uc.Out) > 0; i++ {
				time.Sleep(5 * time.Millisecond)
			}
			time.Sleep(20 * time.Millisecond)
			fmt.Printf("\n[USB Disconnected: '%s']\n", uc.Options.PortName)
			fmt.Fprintf(os.Stderr, "USB Disconnected: %s\n", uc.Options.PortName)
			RestoreSttyState()
			os.Exit(0)
		}
	}
}

var serialNumCounter uint

func MintSerialNum() uint {
	serialNumCounter++
	return serialNumCounter
}

var Cycle uint
var LastWriteCycleTime time.Time

func CheckUpgradeToCoco3Ram(_addr uint, _data byte) {
	if the_ram == nil {
		return
	}
	if _, isCoco3 := the_ram.(*Coco3Ram); !isCoco3 {
		if (_addr == 0xFF90 && (_data&0x40) != 0) || (0xFFA0 <= _addr && _addr <= 0xFFAF) {
			log.Printf("Detected CoCo 3 MMU active (write to $%04X = $%02X): switching RAM to Coco3Ram (512K)", _addr, _data)
			newRam := new(Coco3Ram)
			newRam.gimeRomMode = (*LEVEL == 0 && (*BOOTMODE&1024) == 0)
			newRam.mmu256K = true
			newRam.mmuMask = 0x3F
			oldRam := the_ram.GetTrackRam()
			if len(oldRam) >= 0x10000 {
				copy(newRam.trackRam[0x70000:0x80000], oldRam[:0x10000])
				copy(newRam.trackRam[0x30000:0x40000], oldRam[:0x10000])
				copy(newRam.trackRam[0x10000:0x20000], oldRam[:0x10000])
				copy(newRam.trackRam[0x00000:0x10000], oldRam[:0x10000])
			}
			io := newRam.IoPhys()
			task0 := [8]byte{0x38, 0x39, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F}
			task1 := [8]byte{0x38, 0x30, 0x31, 0x32, 0x33, 0x3D, 0x35, 0x3F}
			for s := uint(0); s < 8; s++ {
				if newRam.trackRam[io+0xA0+s] == 0 {
					newRam.trackRam[io+0xA0+s] = task0[s]
				}
				if newRam.trackRam[io+0xA8+s] == 0 {
					newRam.trackRam[io+0xA8+s] = task1[s]
				}
			}
			the_ram = newRam
		}
	}
}

func syncRamChunks(ch chan []byte, physStart int, totalBytes int) int {
	const chunkSize = 1024
	synced := 0
	for off := 0; off < totalBytes; off += chunkSize {
		reqLen := chunkSize
		if off+reqLen > totalBytes {
			reqLen = totalBytes - off
		}
		data, err := fetchRamRange(ch, physStart+off, reqLen)
		if err != nil || len(data) == 0 {
			break
		}
		if the_ram != nil {
			raw := the_ram.GetTrackRam()
			if raw != nil && physStart+off+len(data) <= len(raw) {
				copy(raw[physStart+off:], data)
			}
		}
		synced += len(data)
	}
	return synced
}

var (
	boardLabelMu         sync.RWMutex
	boardLabelFetchMu    sync.Mutex
	cachedBoardLabel     string
	boardLabelQueried    bool
	serialRuntimeStarted atomic.Bool
)

func setBoardLabel(label string) {
	label = strings.TrimRight(label, "\x00\r\n ")
	boardLabelMu.Lock()
	cachedBoardLabel = label
	boardLabelQueried = true
	boardLabelMu.Unlock()
}

func resetBoardLabelState() {
	boardLabelMu.Lock()
	cachedBoardLabel = ""
	boardLabelQueried = false
	boardLabelMu.Unlock()
}

func getBoardLabel() string {
	boardLabelMu.RLock()
	defer boardLabelMu.RUnlock()
	return cachedBoardLabel
}

func isBoardLabelQueried() bool {
	boardLabelMu.RLock()
	defer boardLabelMu.RUnlock()
	return boardLabelQueried
}

// validLabelOrSessionValue trims outer whitespace and verifies s conforms to
// regexp `[!-~]+` (1+ printable non-space ASCII bytes 33..126) and is not ".".
func validLabelOrSessionValue(s string) (string, bool) {
	s = strings.TrimSpace(s)
	if len(s) == 0 || s == "." {
		return ".", false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '!' || s[i] > '~' {
			return ".", false
		}
	}
	return s, true
}

func dotOrValidToken(s string) string {
	tok, _ := validLabelOrSessionValue(s)
	return tok
}

type LabelFields struct {
	Board   string
	Version string
	ID      string
	Name    string
}

func parseLabelFields(label string) LabelFields {
	var f LabelFields
	label = strings.TrimSpace(label)
	if !strings.HasPrefix(label, "p=1,") {
		return f
	}
	for _, seg := range strings.Split(label, ",") {
		if v, ok := strings.CutPrefix(seg, "b="); ok {
			if tok, valid := validLabelOrSessionValue(v); valid {
				f.Board = tok
			}
		} else if v, ok := strings.CutPrefix(seg, "v="); ok {
			if tok, valid := validLabelOrSessionValue(v); valid {
				f.Version = tok
			}
		} else if v, ok := strings.CutPrefix(seg, "id="); ok {
			if tok, valid := validLabelOrSessionValue(v); valid {
				f.ID = tok
			}
		} else if v, ok := strings.CutPrefix(seg, "name="); ok {
			if tok, valid := validLabelOrSessionValue(v); valid {
				f.Name = tok
			}
		}
	}
	return f
}

func SyncBoardLabelFromPico(ch chan []byte, timeout time.Duration) {
	if ch == nil || (WIRE != nil && strings.HasPrefix(*WIRE, "exec:")) {
		return
	}
	if isBoardLabelQueried() {
		return
	}
	boardLabelFetchMu.Lock()
	defer boardLabelFetchMu.Unlock()
	if isBoardLabelQueried() {
		return
	}
	resp, err := PicoRpcCall(ch, "get-label", nil, timeout)
	if err == nil && resp.Status == 0 {
		setBoardLabel(string(resp.Data))
	}
}

// passiveHostRam is true when the Pico is running a passive cartridge engine
// (gerbil_io / gerbil_fdc on a real CoCo 3) whose guest DRAM lives on the CoCo
// motherboard rather than in Pico ram[]. In that mode, tether receives video
// updates via filtered FG2BG_WRITE cycles and must NOT overwrite the_ram from
// Pico get-guest-ram / get-ram.
var passiveHostRam atomic.Bool

// refreshVideoStateFromPico queries get-video-state via PicoRPC and updates
// SamBits + CoCo 3 GIME/MMU/Palette/PIA1 state in the_ram.
// Returns (ok, flags) where flags bit 0x20 = coco_running and bit 0x40 = passiveHostRam.
func refreshVideoStateFromPico(ch chan []byte, verbose bool) (bool, byte) {
	vsResp, vsErr := PicoRpcCall(ch, "get-video-state", nil, 1500*time.Millisecond)
	if vsErr != nil || vsResp.Status != 0 || len(vsResp.Data) < 54 {
		return false, 0
	}
	flags := vsResp.Data[0]
	passiveHostRam.Store((flags & 0x40) != 0)
	p1b := vsResp.Data[1]
	crb := vsResp.Data[2]
	sam := uint(vsResp.Data[3]) | (uint(vsResp.Data[4]) << 8)
	SamBits = sam

	if (flags&0x09) != 0 {
		if _, isCoco3 := the_ram.(*Coco3Ram); !isCoco3 {
			the_ram = new(Coco3Ram)
		}
	}

	if c3, ok := the_ram.(*Coco3Ram); ok {
		c3.gimeRomMode = (flags & 0x01) != 0
		c3.mmu256K = (flags & 0x10) != 0
		if vsResp.Data[5] != 0 {
			c3.mmuMask = vsResp.Data[5]
		}
		c3.pia1Crb = crb
		c3.pia1CrbValid = true
		io := c3.IoPhys()
		c3.trackRam[io+0x22] = p1b
		c3.trackRam[io+0x23] = crb
		if (flags & 0x09) != 0 {
			copy(c3.trackRam[io+0x90:io+0xA0], vsResp.Data[6:22])
			copy(c3.trackRam[io+0xA0:io+0xB0], vsResp.Data[22:38])
			copy(c3.trackRam[io+0xB0:io+0xC0], vsResp.Data[38:54])
		}
		if verbose {
			log.Printf("SyncInitialRamFromPico: video-state flags=$%02x SAM=$%04x P1B=$%02x INIT0=$%02x VMODE=$%02x VRES=$%02x VOFF=$%02x%02x",
				flags, sam, p1b, c3.trackRam[io+0x90], c3.trackRam[io+0x98], c3.trackRam[io+0x99], c3.trackRam[io+0x9D], c3.trackRam[io+0x9E])
		}
	} else if c1, ok := the_ram.(*Coco1Ram); ok {
		c1.pia1Crb = crb
		c1.pia1CrbValid = true
		c1.trackRam[0xFF22] = p1b
		c1.trackRam[0xFF23] = crb
		if verbose {
			log.Printf("SyncInitialRamFromPico: video-state flags=$%02x SAM=$%04x P1B=$%02x", flags, sam, p1b)
		}
	}
	return true, flags
}

func SyncInitialRamFromPico(ch chan []byte) {
	if the_ram == nil || ch == nil || strings.HasPrefix(*WIRE, "exec:") {
		return
	}
	// Give the USB connection 150ms to settle
	time.Sleep(150 * time.Millisecond)
	if the_ram == nil {
		return
	}
	SyncBoardLabelFromPico(ch, 1200*time.Millisecond)

	// Query live GIME/MMU/Palette/SAM/PIA1 state first so CoCo 3 MMU mappings and video registers
	// are known even when tether attaches after CoCo 3 BASIC has already cold-booted.
	// When booting a .pak, wait briefly for Phase 2 (coco_running = flags & 0x20) so we read
	// the launched engine's real flags (including passiveHostRam) rather than Phase 1 defaults.
	ok, flags := refreshVideoStateFromPico(ch, activePak == nil)
	if ok && (flags&0x20) == 0 && activePak != nil {
		for i := 0; i < 20; i++ {
			time.Sleep(150 * time.Millisecond)
			ok, flags = refreshVideoStateFromPico(ch, false)
			if !ok || (flags&0x20) != 0 {
				break
			}
		}
		if ok {
			refreshVideoStateFromPico(ch, true)
		}
	}
	if ok && (flags&0x20) == 0 {
		return
	}
	if passiveHostRam.Load() {
		log.Printf("SyncInitialRamFromPico: passive host RAM (real CoCo 3); using streamed video writes")
		return
	}

	if c3, ok := the_ram.(*Coco3Ram); ok && (c3.gimeRomMode || *COCO3) && (*BOOTMODE&1024) == 0 && *LEVEL == 0 {
		// Sync all resident CoCo 3 guest RAM blocks (128K / 256K / 512K / 2M; skips non-resident drum blocks
		// in 1 RPC per 8 KB block and preserves the 256-byte IoPhys shadow page).
		n := syncCoco3GuestRam(ch, c3)
		log.Printf("SyncInitialRamFromPico: synced %d bytes of CoCo 3 %dK guest RAM", n, c3.RamSize()/1024)
		return
	}

	raw := the_ram.GetTrackRam()
	if raw == nil {
		return
	}
	basePhys := int(the_ram.Physical(0))
	if basePhys >= len(raw) {
		return
	}
	maxRam := 32 * 1024
	if SamModeTY() != 0 && len(raw) >= 0xFE00 && basePhys == 0 {
		maxRam = 0xFE00
	}
	if basePhys+maxRam > len(raw) {
		maxRam = len(raw) - basePhys
	}
	n := syncRamChunks(ch, basePhys, maxRam)
	log.Printf("SyncInitialRamFromPico: synced %d bytes from live Pico RAM", n)
}

func RunSelect(inkey chan byte, fromUSB <-chan byte, channelToPico chan []byte, channelFromPico chan byte, person Personality) {
	defer func() { Shutdown(recover()) }()
	passiveHostRam.Store(false)
	currentChannelToPico = channelToPico
	defer func() { currentChannelToPico = nil }()

	// Start foggynet simulated FujiNet server wired to P_FOGGYNET COBS packets.
	var foggyRxWriter *io.PipeWriter
	if *FOGGYNET {
		stateDir := *FOGGYNET_DIR
		if stateDir == "" {
			if activePak != nil && !activePak.TempRw && activePak.RwDir != "" {
				stateDir = filepath.Join(activePak.RwDir, "foggynet")
			}
			if stateDir == "" && *PC_DIR != "" {
				if fi, err := os.Stat(*PC_DIR); err == nil && fi.IsDir() {
					stateDir = filepath.Join(*PC_DIR, "foggynet")
				}
			}
			if stateDir == "" {
				stateDir = filepath.Join(os.TempDir(), "tfr9-foggynet")
			}
		}
		rxR, rxW := io.Pipe()
		txR, txW := io.Pipe()
		foggyRxWriter = rxW
		var logger func(string, ...any)
		if *FOGGYNET_LOG {
			logger = func(format string, args ...any) {
				log.Printf("[foggynet] "+format, args...)
			}
		}
		srv := foggynet.NewServer(rxR, txW, foggynet.Options{
			StateDir:       stateDir,
			Logger:         logger,
			BootConfig:     foggynetBootConfig,
			BootMode:       foggynetBootMode,
			ConfigDiskPath: foggynetConfigDisk,
			InitialDisks: [4]string{
				*DW_DRIVE0,
				*DW_DRIVE1,
				*DW_DRIVE2,
				*DW_DRIVE3,
			},
		})
		defer func() {
			_ = rxW.Close()
			_ = txW.Close()
			srv.Close()
		}()
		go func() {
			_ = srv.Serve()
		}()
		go func() {
			buf := make([]byte, 512)
			for {
				n, err := txR.Read(buf)
				if n > 0 {
					pkt := make([]byte, 1+n)
					pkt[0] = P_FOGGYNET
					copy(pkt[1:], buf[:n])
					WriteBytes(channelToPico, pkt...)
				}
				if err != nil {
					return
				}
			}
		}()
	}

	var bonoboBridge *BonoboBridge
	if *MCP != "" {
		if the_ram == nil {
			the_ram = new(Coco1Ram)
		}
		SamBits = 0
		bonoboBridge = StartBonoboBridge(*MCP, *BONOBO_PM_DIR, channelToPico, the_ram)
		defer bonoboBridge.Close()
	}

	if *MCP == "" {
		if *CENTIPEDE {
			go SyncInitialRamFromPico(channelToPico)
		} else if *JUST_INJECT == "" && *JUST_TYPE == "" && !strings.HasPrefix(*WIRE, "exec:") {
			go func() {
				time.Sleep(150 * time.Millisecond)
				SyncBoardLabelFromPico(channelToPico, 1200*time.Millisecond)
			}()
		}
	}

	loadArgs := flag.Args()
	if *CENTIPEDE || *PAK != "" {
		loadArgs = nil // Centipede does not load over USB; -pak uses positional args as pak argv
	}

	var previousPutChar byte
	var utf8Seq []byte // a UTF-8 character, arriving a byte at a time
	var utf8Need int   // the bytes it still needs
	var remember int64
	var timer_sum int64
	var timer_count int64
	pending := make(map[string]*EventRec)

	// COBS Decoder
	cobsChan := make(chan []byte, 100)
	go func() {
		var currentPacket []byte
		for b := range fromUSB {
			if b == 0 {
				if len(currentPacket) > 0 {
					decoded, err := cobs.Decode(currentPacket)
					if err == nil {
						if *TETHER_LOG_USB {
							ser := atomic.AddUint64(&tetherLogUsbSerial, 1)
							log.Printf("_%d COBS IN: len=%d %x", ser, len(decoded), decoded)
						}
						cobsChan <- decoded
					} else {
						log.Printf("COBS decode err: %v", err)
					}
					currentPacket = nil
				}
			} else {
				currentPacket = append(currentPacket, b)
			}
		}
	}()

	ResetDecompressCycles()
	var prevWriteCounterLSB byte
	var prevPushFailLSB byte
	var numWritesInPrevPacket int
	prevWriteCounterValid := false
	compressStreamSynced := false

	// gap := 1 // was for C_KEY, C_NOKEY
	for {
		select {
		case cmd := <-uCmdChan:
			go func(c string) {
				uCmdMu.Lock()
				defer uCmdMu.Unlock()
				ExecuteUCommand(c)
			}(cmd)

		case inchar := <-inkey: // SELECT CASE user typed a character
			if inchar >= 128 {
				// Wrap virtual / Alt-chorded key codes >= 128 in C_PUTCHAR so they never collide with COBS opcodes (170..255).
				WriteBytes(channelToPico, C_PUTCHAR, inchar)
			} else if inchar >= 1 {
				WriteBytes(channelToPico, inchar)
			}

		case pkt := <-cobsChan: // SELECT CASE Pico sent a COBS packet over the USB.
			if len(pkt) == 0 {
				continue
			}
			cmd := pkt[0]
			logGetByte(cmd, "cmd")

			pktPos := 1
			getByte := func(reason string) byte {
				if pktPos < len(pkt) {
					b := pkt[pktPos]
					logGetByte(b, reason)
					pktPos++
					return b
				}
				logGetByte(0, "EOF")
				return 0
			}

			bogus := 0

			var ch byte // Used by default and C_PUTCHAR

			ReadCycleFunction := func(_addr uint, _data byte, is_fic bool) {
				CurrentPhase = U_Phase
				Cycle++

				if _data == 0 && the_ram != nil {
					_data = the_ram.Peek1(_addr)
				}

				var aline string
				var disasm string

				if is_fic {
					if person != nil {
						modName, modOffset := person.MemoryModuleOf(_addr)
						if modName != "" {
							asmLine := AsmSourceLine(modName, modOffset)
							if asmLine != "" {
								aline = Format(":%q+%04x %s", modName, modOffset, asmLine)
							}
						}
					}
					if aline == "" && LinkSrc != nil {
						if lsrc, ok := LinkSrc.Src[_addr]; ok {
							aline = lsrc
						}
					}

					if the_ram != nil {
						var insMem [8]byte
						for i := 0; i < 8; i++ {
							insMem[i] = the_ram.Peek1((_addr + uint(i)) & 0xFFFF)
						}
						if _data != 0 && insMem[0] == 0 {
							insMem[0] = _data
						}
						if d, _, _, _, ok := lib.Decode(insMem[:]); ok {
							disasm = d
						}
					}
				}

				aline = strings.ReplaceAll(aline, "{;*;;}", "")  // seeing empty stuff is not useful.
				aline = strings.ReplaceAll(aline, "(     ", "(") // seeing empty stuff is not useful.
				aline = strings.ReplaceAll(aline, "(   ", "(")   // seeing empty stuff is not useful.
				aline = strings.ReplaceAll(aline, "(  ", "(")    // seeing empty stuff is not useful.
				aline = strings.ReplaceAll(aline, "( ", "(")     // seeing empty stuff is not useful.

				var cline string
				if is_fic {
					if disasm != "" && aline != "" {
						cline = Format("cy-F %04x   -> %02x  #%d  %s ; %s", _addr, _data, Cycle, disasm, aline)
					} else if disasm != "" {
						cline = Format("cy-F %04x   -> %02x  #%d  %s", _addr, _data, Cycle, disasm)
					} else if aline != "" {
						cline = Format("cy-F %04x   -> %02x  #%d  %s", _addr, _data, Cycle, aline)
					} else {
						cline = Format("cy-F %04x   -> %02x  #%d", _addr, _data, Cycle)
					}
				} else {
					cline = Format("cy-r %04x   -> %02x  #%d", _addr, _data, Cycle)
				}
				Logf("%s", cline)

				ReadCycleHistory = (ReadCycleHistory << 8) | uint64(_data)

				switch {
				case ReadCycleHistory == 0x20FE20FE20FE20FE:
					{
						Logf("INFINITE LOOP")

						log.Panic("INFINITE LOOP")
					}
				case *LEVEL > 0 && (ReadCycleHistory & 0xFFFF00) == 0x103F00:
					{
						Logf("GOT SWI2(%02x)", _data)
						Swi2WriteFuse = 12
						Swi2PC = _addr - 2
						Swi2Cycle = Cycle
						Swi2Num = _data
					}
				case *LEVEL > 0 && is_fic && _data == 0x3B: // RTI
					{
						RTI_PC = _addr
						RTICycle = Cycle
					}
				case RTI_PC != 0 && (ReadCycleHistory & 0xFF00) == 0x3B00:
					{
						// intermediate step
					}
				case RTI_PC != 0 && (ReadCycleHistory & 0xFF0000) == 0x3B0000:
					{
						RTIStack = _addr
						RTIHistory[0] = _data
					}
				case RTIStack != 0:
					{
						i := _addr - RTIStack
						// Logf("R::: (%x) i=%d. addr %x S %x | % 3x", RTICycle, i, _addr, RTIStack, RTIHistory)
						if i >= 12 {
							key := Format("%04x_%04x", _addr-12, ((uint(RTIHistory[10]) << 8) | uint(RTIHistory[11]) - 3))
							rec, _ := Os9CallsPending[key]
							snum := 0
							call := "?"
							if rec != nil {
								snum = int(rec.SerialNum)
								call = rec.Call
								delete(Os9CallsPending, key)
							}
							status := "OKAY"
							if (RTIHistory[0] & 1) != 0 {
								status = Format("ERROR($%x=%d.)", RTIHistory[2], RTIHistory[2])
							}
							Logf("RTI: %s (%x) PC %x S %x :: %s :: % 3x <== _%d_ %v", key, RTICycle, RTI_PC, RTIStack, status, RTIHistory, snum, call)
							RTI_PC = 0
							RTICycle = 0
							RTIStack = 0
						} else {
							RTIHistory[i] = _data
						}
					}
				default:
					{
						RTI_PC = 0
						RTICycle = 0
						RTIStack = 0
					}
				}
			}

			WriteCycleFunction := func(_addr uint, _data byte) {
				CurrentPhase = U_Phase
				Cycle++
				LastWriteCycleTime = time.Now()

				if bonoboBridge != nil {
					bonoboBridge.EnableHardwareMirror()
				}
				CheckUpgradeToCoco3Ram(_addr, _data)
				the_ram.Poke1(_addr, _data)
				if !*RAM_VERBOSE && (LinkSrc == nil || len(LinkSrc.Src) == 0) && len(LinkLists) == 0 && len(AbsLists) == 0 && Swi2WriteFuse == 0 {
					return
				}
				gloss := "   "
				switch _data >> 5 {
				case 0:
					gloss = Format("'%c'#", 64+(31&_data))
				case 1:
					gloss = Format("'%c'#", 32+(31&_data))
				case 2:
					gloss = Format("'%c'", 64+(31&_data))
				case 3:
					gloss = Format("'%c'", 32+(31&_data))
				}
				explain := false
				if Swi2WriteFuse > 0 {
					Swi2WriteFuse--
					Swi2WriteHistory[Swi2WriteFuse] = _data
					gloss += "        =" + Swi2WriteReg[Swi2WriteFuse]

					if Swi2WriteFuse == 0 {
						explain = true
					}
				}
				cline := Format("cy-w %04x <- %02x    #%d  %s", _addr, _data, Cycle, gloss)
				Logf("%s", cline)
				if explain {
					ExplainOs9Call(_addr, _data, Swi2Num)
				}
			}

			switch cmd {

			case C_NOP:
				// NO OP.
				Logf("C_NOP")

			case T_RPC:
				pack := pkt[1:]
				HandleRpc(pack, channelToPico)

			case T_PICO_RPC:
				pack := pkt[1:]
				HandlePicoRpcResponse(pack)

			case P_FOGGYNET:
				if foggyRxWriter != nil && len(pkt) > 1 {
					data := append([]byte(nil), pkt[1:]...)
					_, _ = foggyRxWriter.Write(data)
				}

			case P_BONOBO_MCP:
				if bonoboBridge != nil && len(pkt) > 1 {
					bonoboBridge.HandleFromPico(pkt[1:])
				}

			case C_BONOBO_RESET:
				if bonoboBridge != nil {
					bonoboBridge.HandleReset()
				}

			case C_BONOBO_CONSOLE:
				if bonoboBridge != nil && len(pkt) > 1 {
					bonoboBridge.HandleConsole(pkt[1:])
				}

			case C_BONOBO_PM_BEGIN:
				if bonoboBridge != nil {
					bonoboBridge.HandlePmBegin()
				}

			case C_BONOBO_PM_DATA:
				if bonoboBridge != nil && len(pkt) > 1 {
					bonoboBridge.HandlePmData(pkt[1:])
				}

			case C_BONOBO_PM_END:
				if bonoboBridge != nil {
					bonoboBridge.HandlePmEnd()
				}

			case P_TETHER_DRUM:
				HandleTetherDrum(pkt, channelToPico)

			case C_RAM_CONFIG:
				pack := pkt[1:]
				if len(pack) >= 1 {
					log.Printf("C_RAM_CONFIG: $%x", pack[0])
					switch pack[0] {
					case '1':
						the_ram = new(Coco1Ram)
						person = new(Os9Level1)

					case '2':
						the_ram = new(Coco3Ram)
						person = new(Os9Level2)

					default:
						Panicf("C_RAM_CONFIG size %d unknown value: % 3x", len(pack), pack)
						panic(0)
					}
					if len(pack) >= 2 {
						switch pack[0] {
						case '3':
							// TODO -- straighten this out
							person = new(Plain)
						case '8':
							// TODO -- straighten this out
							person = new(Plain)
						}
					}
				} else {
					Panicf("C_RAM_CONFIG unknown size %d: % 3x", len(pack), pack)
					panic(0)
				}

			case C_CYCLE:
				CurrentPhase = U_Phase
				if bonoboBridge != nil {
					bonoboBridge.EnableHardwareMirror()
				}
				// TFR911 uncompressed cycle format with FIC marking.
				pack := pkt[1:]
				HandleCCycle(pack, person, channelToPico)

			case C_COMPRESSED_CYCLES: // 175
				if len(pkt) < 4 {
					continue
				}
				resetStream := (pkt[1] & 0x80) != 0
				numCycles := int(pkt[1] & 0x7F)
				writeCounterLSB := pkt[2]
				pushFailLSB := pkt[3]
				if resetStream {
					ResetDecompressCycles()
					prevWriteCounterValid = false
					prevPushFailLSB = pushFailLSB
					compressStreamSynced = true
				} else if !compressStreamSynced && writeCounterLSB == 0 && !prevWriteCounterValid {
					ResetDecompressCycles()
					compressStreamSynced = true
				}
				if !compressStreamSynced {
					// Discard stale pre-sync packets buffered before T_HELLO reset the compressor.
					continue
				}
				if prevWriteCounterValid {
					expected := byte(prevWriteCounterLSB + byte(numWritesInPrevPacket))
					if writeCounterLSB != expected {
						log.Printf("WARNING: write counter gap detected! got %d, expected %d (prev %d + %d writes)",
							writeCounterLSB, expected, prevWriteCounterLSB, numWritesInPrevPacket)
					}
				}
				if pushFailLSB != prevPushFailLSB {
					dropped := int(pushFailLSB - prevPushFailLSB)
					log.Printf("[mirror dropped %d bytes]", dropped)
					prevPushFailLSB = pushFailLSB
				}

				// Count writes in this packet for next gap check
				numWritesInPacket := 0
				pack := pkt[4:]
				cycles := DecompressCycles(pack, numCycles)
				for _, cy := range cycles {
					direction, addr, data := (cy>>24)&0xFF, (cy>>8)&0xFFFF, cy&0xFF
					switch direction {
					case 1: // read cycle (FG2BG_READ)
						ReadCycleFunction(uint(addr), byte(data), false)
					case 3: // write cycle (FG2BG_WRITE)
						numWritesInPacket++
						WriteCycleFunction(uint(addr), byte(data))
					case 5: // FIC read cycle (FG0BG_FIC)
						ReadCycleFunction(uint(addr), byte(data), true)
					default:
						Panicf("Bad direction in DecompressCycles: %x %x %x", direction, addr, data)
						panic(0)
					}
				}
				prevWriteCounterLSB = writeCounterLSB
				numWritesInPrevPacket = numWritesInPacket
				prevWriteCounterValid = true

			case C_READ_CYCLE: // centipede: A A D
				pack := pkt[1:]
				if len(pack) == 3 {
					if *CENTIPEDE {
						_addr := (uint(pack[0]) << 8) + uint(pack[1])
						_data := pack[2]

						ReadCycleFunction(_addr, _data, false)
					}
				}

			case C_FIC_CYCLE: // TFR911: First Instruction Cycle: A A D
				pack := pkt[1:]
				if len(pack) == 3 {
					_addr := (uint(pack[0]) << 8) + uint(pack[1])
					_data := pack[2]

					ReadCycleFunction(_addr, _data, true)
				}

			case C_LOGGING,
				C_LOGGING + 1,
				C_LOGGING + 2,
				C_LOGGING + 3,
				C_LOGGING + 4,
				C_LOGGING + 5,
				C_LOGGING + 6,
				C_LOGGING + 7,
				C_LOGGING + 8,
				C_LOGGING + 9:
				pack := pkt[1:]
				Logf("LOG[%d]: %q", cmd-C_LOGGING, pack)

			case C_DISK_WRITE:
				//Logf("C_DISK_WRITE[%d]: ...", 111)
				pack := pkt[1:]
				//Logf("C_DISK_WRITE[%d]: %q ...", 222, pack)
				EmulateDiskWrite(pack, channelToPico)
				//Logf("C_DISK_WRITE[%d]: %q", 333, pack)

			case C_DISK_READ:
				pack := pkt[1:]
				EmulateDiskRead(pack, channelToPico)

			case C_EVENT:
				CurrentPhase = U_Phase
				pack := pkt[1:]
				OnEvent(pack, pending, person)

			case C_RAM3_WRITE:
				Panicf("%v", "C_RAM3_WRITE not imp")
				panic(0)

			case C_RAM5_WRITE:
				pack := pkt[1:]
				AssertEQ(len(pack), 6)

				ptop := pack[0]
				phi := pack[1]
				plo := pack[2]
				phys := (uint(ptop) << 16) | (uint(phi) << 8) | uint(plo)

				hi := pack[3]
				lo := pack[4]
				addr := (uint(hi) << 8) | uint(lo)

				data := pack[5]

				if *RAM_VERBOSE {
					mapped := the_ram.Physical(addr)
					Logf("  =PRAM= %04x <m %06x =d %06x >p %06x gets %02x (was %02x)", addr, mapped, phys-mapped, phys, data, the_ram.Peek1(addr))
					if mapped != phys {
						log.Printf("@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@ W5")
						debug.PrintStack()
						log.Printf("@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@ W5")
						AssertEQ(mapped, phys)
					}
				}

				if bonoboBridge != nil {
					bonoboBridge.EnableHardwareMirror()
				}
				CheckUpgradeToCoco3Ram(addr, data)
				the_ram.Poke1(addr, data)

				if (addr & 0xFF00) == 0xFF00 {
					HandleIOPoke(addr, data)
				}

			case C_WRITE_CYCLE:
				pack := pkt[1:]
				AssertEQ(len(pack), 3)

				hi := pack[0]
				lo := pack[1]
				addr := (uint(hi) << 8) | uint(lo)

				data := pack[2]
				//fmt.Printf("W %04x %02x\n", addr, data)
				// fmt.Printf("^");

				if *CENTIPEDE {
					_data := pack[2]
					_addr := (uint(pack[0]) << 8) + uint(pack[1])
					WriteCycleFunction(_addr, _data)
				} else {
					if bonoboBridge != nil {
						bonoboBridge.EnableHardwareMirror()
					}
					if *RAM_VERBOSE {
						Logf("  =RAM= %04x %%%06x gets %02x (was %02x)", addr, the_ram.Physical(addr), data, the_ram.Peek1(addr))
					}
					CheckUpgradeToCoco3Ram(addr, data)
					the_ram.Poke1(addr, data)

					if (addr & 0xFF00) == 0xFF00 {
						HandleIOPoke(addr, data)
					}
				}

			case C_DUMP_RAM, C_DUMP_PHYS:
				Logf("{{{ %s", CommandStrings[cmd])
			DUMPING:
				for {
					what := getByte("C_DUMP_START")
					switch what {
					case C_DUMP_LINE:
						a := getByte("a")
						b := getByte("b")
						c := getByte("c")
						var d [16]byte
						for j := uint(0); j < 16; j++ {
							d[j] = getByte("d")
						}

						/*
							if cmd == C_DUMP_PHYS {
								for j := uint(0); j < 16; j++ {
									longaddr := (uint(a)<<16 | uint(b)<<8 | uint(c)) + j
									longaddr %= the_ram.RamSize()
									if d[j] != the_ram.GetTrackRam()[longaddr] {
										Logf("--- WRONG PHYS %06x ( %02x vs %02x ) ---", longaddr, d[j], the_ram.GetTrackRam()[longaddr])
									}
								}
							}
						*/

						var buf bytes.Buffer
						fmt.Fprintf(&buf, ":%06x: ", (uint(a)<<16 | uint(b)<<8 | uint(c)))
						for j := 0; j < 16; j++ {
							fmt.Fprintf(&buf, "%02x ", d[j])
							if j == 7 {
								buf.WriteByte(' ')
							}
						}
						buf.WriteByte('|')
						for j := 0; j < 16; j++ {
							r := d[j]
							if r > 127 {
								r = '#'
							} else {
								r = r & 63
								if r < 32 {
									r += 64
								}
								if r == 64 {
									r = '.'
								}
							}
							buf.WriteByte(r)
						}
						buf.WriteByte('|')
						Logf("%s", buf.String())
						break

					case C_DUMP_STOP:
						break DUMPING
					default:
						Logf("FUNNY CHAR DURING DUMP: %d.", what)
						bogus++
						if bogus > 10 {
							bogus = 0
							break DUMPING
						}
					}
				}
				Logf("}}} %s", CommandStrings[cmd])

			default:
				if 1 <= cmd && cmd <= 127 {
					ch = cmd
				} else {
					if true {
						log.Printf("Unexpected cmd byte: $%02x == %d.", cmd, cmd)
						fmt.Printf("[x%02x]", cmd)
					} else {
						log.Printf("@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@ X")
						debug.PrintStack()
						log.Printf("@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@@ Y")
						Panicf("cmd == %d", cmd)
						panic(0)
						Panicf("%v", cmd)
						panic(0)
					}
				}
				fallthrough

			case C_PUTCHAR:
				var chs []byte
				if cmd == C_PUTCHAR {
					for pktPos < len(pkt) {
						chs = append(chs, getByte("C_PUTCHAR"))
					}
				} else {
					chs = append(chs, ch)
				} // otherwise use the ch from default case.

				for _, ch = range chs {
					if lineEchoSuppressor.ShouldDrop(ch) {
						previousPutChar = ch
						continue
					}
					// UTF-8 goes to the terminal as it is.  Any other byte
					// of 128 or more is shown as its Latin-1 character.
					if !*CURLY_DEC {
						if utf8Need > 0 {
							if ch&0xC0 == 0x80 {
								utf8Seq = append(utf8Seq, ch)
								utf8Need--
								if utf8Need == 0 {
									os.Stdout.Write(utf8Seq)
									utf8Seq = utf8Seq[:0]
								}
								previousPutChar = ch
								continue
							}
							for _, b := range utf8Seq {
								fmt.Printf("%c", b)
							}
							utf8Seq = utf8Seq[:0]
							utf8Need = 0
						}
						if n := utf8Length(ch); n > 1 {
							utf8Seq = append(utf8Seq, ch)
							utf8Need = n - 1
							previousPutChar = ch
							continue
						}
					}
					switch {
					case 32 <= ch && ch <= 126:
						fmt.Printf("%c", ch)
						cr = false
						if ch == '{' && previousPutChar == '^' {
							remember = time.Now().UnixMicro()
						}
						if ch == '@' {
							timer_sum, timer_count = 0, 0
						}
						if ch == '}' && previousPutChar == '^' {
							now := time.Now().UnixMicro()
							micros := now - remember
							fmt.Printf("[%.6f : ", float64(micros)/1000000.0)
							timer_sum += micros
							timer_count++
							fmt.Printf("%d :  %.6f]", timer_count, float64(timer_sum)/1000000.0/float64(timer_count))
						}
						if loadArgs != nil {
							if LookForPreSync(ch) {
								// Will send over wire
								PreUploadArgs(loadArgs, channelToPico)
								loadArgs = nil // now LOAD is empty, so we don't load again.
							}
						}

					case ch == 7 || ch == 8 || ch == 9: // BEL, BS, TAB
						fmt.Printf("%c", ch)
						cr = false

					case ch == 10 || ch == 13:
						fmt.Printf("%c", ch)

					default:
						if *CURLY_DEC {
							fmt.Printf("{%d}", ch) // Use curly decimal to make it printable.
						} else {
							fmt.Printf("%c", ch) // control sequences allowed.
						}
						cr = false
					} // end inner switch on ch range
					previousPutChar = ch
				}

			case C_TURBOLAB_START:
				HandleTurbolabStart(pkt)

			case C_TRACE_CYCLES:
				HandleTurbolabTraceCycles(pkt)

			case C_FAULT:
				HandleTurbolabFault(pkt)

			case C_CORE_DUMP:
				if len(pkt) >= 258 {
					chunk := uint(pkt[1])
					if the_ram == nil {
						the_ram = new(Coco1Ram)
					}
					for i := uint(0); i < 256; i++ {
						the_ram.Poke1(chunk*256+i, pkt[2+i])
					}
					Logf("Received C_CORE_DUMP chunk %d/256", chunk)
					HandleTurbolabCoreChunk(chunk, the_ram)
				}

			case C_SHUTDOWN:
				exitStatus := byte(0)
				if len(pkt) > 1 {
					exitStatus = pkt[1]
				}
				if gTurbolab != nil && gTurbolab.Speed != nil {
					gTurbolab.Speed.PrintReport()
				}
				NotifyTurbolabDone()
				switch exitStatus {
				case 0:
					fmt.Printf("\n[tether: target shutdown OK (0)]\n")
					Logf("Received C_SHUTDOWN status 0; exiting cleanly")
					RestoreSttyState()
					os.Exit(0)
				case 1:
					fmt.Printf("\n[tether: target shutdown ERROR (1)]\n")
					Logf("Received C_SHUTDOWN status 1; exiting with code 1")
					RestoreSttyState()
					os.Exit(1)
				case 255:
					fmt.Printf("\n*** TARGET 6309 PANIC (status 255) ***\n")
					Logf("Received C_SHUTDOWN status 255 (PANIC)")
					Dump6309PanicState(the_ram)
					RestoreSttyState()
					os.Exit(255)
				default:
					fmt.Printf("\n[tether: target shutdown code %d]\n", exitStatus)
					Logf("Received C_SHUTDOWN status %d; exiting", exitStatus)
					RestoreSttyState()
					os.Exit(int(exitStatus))
				}

			} // end switch cmd
		} // end select
	} // end for ever
} // RunSelect

// SendWallTime tells the Pico the local wall-clock time, so the 6309 can
// have a real-time clock (the Pico has no battery-backed clock of its own).
func SendWallTime(channelToPico chan []byte) {
	now := time.Now()
	_, offset := now.Zone()
	t := uint32(now.Unix() + int64(offset))
	WriteBytes(channelToPico, T_WALLTIME, byte(t>>24), byte(t>>16), byte(t>>8), byte(t))
}

func Run(inkey chan byte, person Personality) {
	serialRuntimeStarted.Store(true)
	CurrentPhase = T_Phase
	const SERIAL_BUFFER_SIZE = 1024

	// Set up options for Serial Port.
	serialOptions := OpenSerialOptions{
		PortName:        *WIRE,
		BaudRate:        *BAUD,
		DataBits:        8,
		StopBits:        1,
		MinimumReadSize: 1,
		NonExclusive:    *NONEXCLUSIVE,
	}
	activeSerial := NewActiveSerial(serialOptions)
	channelToPico := activeSerial.In
	channelFromPico := activeSerial.Out
	var fromUSB <-chan byte = channelFromPico

	if *JUST_INJECT != "" {
		go func() {
			log.Printf("STARTING JUST-INJECT: %q", *JUST_INJECT)
			resp, err := PicoRpcCall(channelToPico, "inject", []byte(*JUST_INJECT), 60*time.Second)
			if err != nil {
				if tmpDirToClean != "" { os.RemoveAll(tmpDirToClean) }
				log.Fatalf("JUST-INJECT FAILED: %v", err)
			}
			resStr := string(resp.Data)
			if resStr == "" {
				resStr = resp.Message
			}
			if resp.Status != 0 && resp.Status != 9 {
				if tmpDirToClean != "" { os.RemoveAll(tmpDirToClean) }
				log.Printf("JUST-INJECT ERROR: STATUS=%d RESULT=%q", resp.Status, resStr)
				os.Exit(1)
			} else {
				if tmpDirToClean != "" { os.RemoveAll(tmpDirToClean) }
				if resp.Status == 9 {
					log.Printf("JUST-INJECT SUCCESS (TCL_BYE)")
				} else {
					log.Printf("JUST-INJECT SUCCESS")
				}
				if len(resStr) > 0 {
					fmt.Printf("%s\n", resStr)
				}
				os.Exit(0)
			}
		}()
	}

	if *TCL_INPUT != "" {
		go func() {
			log.Printf("STARTING TCL_INPUT: %q", *TCL_INPUT)
			resp, err := PicoRpcCall(channelToPico, "inject", []byte(*TCL_INPUT), 60*time.Second)
			if err != nil {
				log.Printf("TCL_INPUT FAILED: %v", err)
				return
			}
			resStr := string(resp.Data)
			if resStr == "" {
				resStr = resp.Message
			}
			if resp.Status != 0 && resp.Status != 9 {
				log.Printf("TCL_INPUT ERROR: STATUS=%d RESULT=%q", resp.Status, resStr)
			} else {
				if resp.Status == 9 {
					log.Printf("TCL_INPUT: received TCL_BYE (9) — launching interactive console")
				} else {
					log.Printf("TCL_INPUT SUCCESS")
				}
				if len(resStr) > 0 {
					fmt.Printf("%s\n", resStr)
				}
			}
		}()
	}

	if *JUST_TYPE != "" {
		go func() {
			cps := *CPS
			downTicks, upTicks := CpsToTicks(cps)

			log.Printf("STARTING JUST-TYPE (%.1f cps, %d down / %d up ticks): %q", cps, downTicks, upTicks, *JUST_TYPE)
			unescaped := strings.ReplaceAll(*JUST_TYPE, `\r`, "\r")
			unescaped = strings.ReplaceAll(unescaped, `\n`, "\n")
			unescaped = strings.ReplaceAll(unescaped, `\t`, "\t")
			req := RpcRequest{
				Method: "type",
				Data:   []byte(unescaped),
				Length: downTicks,
				Flags:  upTicks,
			}
			resp, err := PicoRpcCallReq(channelToPico, req, 60*time.Second)
			if err != nil {
				log.Fatalf("JUST-TYPE FAILED: %v", err)
			}
			if resp.Status != 0 {
				log.Fatalf("JUST-TYPE ERROR: status=%d message=%s", resp.Status, resp.Message)
			}
			log.Printf("JUST-TYPE OK")
			os.Exit(0)
		}()
	}

	if *MCP == "" {
		SendWallTime(channelToPico)

		if *BOOT != "" {
			go func() {
				resp, err := PicoRpcCall(channelToPico, "inject", []byte(*BOOT), 24*time.Hour)
				if err != nil {
					log.Printf("-boot %q: %v", *BOOT, err)
				} else {
					log.Printf("-boot %q: status=%d result=%q", *BOOT, resp.Status, string(resp.Data))
				}
			}()
		}

		if *CENTIPEDE && *PAK == "" {
			// Will load into tether's the_ram
			PreUploadArgs(flag.Args(), channelToPico)
		}
	}

	go TextDaemon()

	// RunSelect blocks forever (or until shutdown/panic)
	RunSelect(inkey, fromUSB, channelToPico, channelFromPico, person)
}

func HandleWrite(regs *Regs) {
	/*
		if regs.y == 256 {
			return // It's a BLOCK operation
		}

		for i := uint(0); i < regs.y; i++ {
			ch := the_ram.LPeek1(regs.x + i)
			if ch == 10 || ch == 13 {
				ShowChar('\n')
			} else {
				ShowChar(127 & ch)
			}
		}
	*/
}

// utf8Length is the length of the UTF-8 character that starts with b,
// or 0 if b cannot start one of two bytes or more.
func utf8Length(b byte) int {
	switch {
	case 0xC2 <= b && b <= 0xDF:
		return 2
	case 0xE0 <= b && b <= 0xEF:
		return 3
	case 0xF0 <= b && b <= 0xF4:
		return 4
	}
	return 0
}

func ShowChar(b byte) {
	os.Stdout.Write([]byte{b})
}

func HandleWritLn(regs *Regs) {
	/*
	   switch vg.Task() {
	   case 0: // Level 2, Kernel
	   case 1: // Level 2, User
	   case -1: // Level 1
	   }

	   	for i := uint(0); i < regs.y; i++ {
	   		ch := the_ram.LPeek1(regs.x + i)
	   		if ch == 0 {
	   			break
	   		}
	   		if ch == 10 || ch == 13 {
	   			ShowChar('\n')
	   		} else {
	   			ShowChar(127 & ch)
	   		}
	   		if 128 <= ch {
	   			break
	   		}
	   	}
	*/
}

type VgaGime struct {
	compat, mmu, fexx            bool
	gime_irq, gime_firq, ext_scs bool
	task                         int
	rom_mode                     int // 0,1: 16k int, 16k ext. 2: 32k int. 3: 32k ext.
}

var vg = new(VgaGime)

func (o *VgaGime) Task() int {
	if o.mmu {
		return o.task
	}
	return -1
}

func HandleIOPoke(longAddr uint, data byte) {
	a := longAddr - the_ram.IoPhys()
	switch a {
	case 0x90:
		vg.compat = (data & 0x80) != 0
		vg.mmu = (data & 0x40) != 0
		vg.gime_irq = (data & 0x20) != 0
		vg.gime_firq = (data & 0x10) != 0
		vg.fexx = (data & 0x08) != 0
		vg.ext_scs = (data & 0x04) != 0
		vg.rom_mode = int(data & 0x03)
	case 0x91:
	}
}

func GetPacket(fromUSB <-chan byte, cmd byte) []byte {
	AssertGE(cmd, 0x80)
	sz := uint(cmd) & 0x0F // low nybble
	if 0x80 <= cmd && cmd <= 0xC0 {
		sz = GetSize(fromUSB)
	}
	pack := make([]byte, sz)
	for i := uint(0); i < sz; i++ {
		pack[i] = <-fromUSB
	}
	if *USB_VERBOSE {
		if sz > 64 {
			Logf("GetPacket (sz=%d.)  % 3x ...", sz, pack[:64])
		} else {
			Logf("GetPacket (sz=%d.)  % 3x", sz, pack)
		}
	}
	return pack
}
func GetSize(fromUSB <-chan byte) uint {
	a := <-(fromUSB)
	if a < 128+64 {
		z := uint(a & 63)
		if *USB_VERBOSE {
			Logf("GetSize.............. [%x] => $%x = %d.", a, z, z)
		}
		return z
	}

	b := <-(fromUSB)
	z := 64*uint(a&63) + uint(b&63)
	if *USB_VERBOSE {
		Logf("GetSize.............. [%x %x] => $%x = %d.", a, b, z, z)
	}
	return z
}
func PutSize(channelToPico chan []byte, sz uint) {
	AssertLT(sz, 4096)
	if sz < 64 {
		WriteBytes(channelToPico, byte(128+sz))
	} else {
		WriteBytes(channelToPico, byte(192+(sz>>6)), byte(128+(sz&63))) // div 64, mod 64
	}
}

var CycleKindStr = []string{
	"?", "@", "@@", "&", "r", "w", "-", "??",
}

const (
	CY_UNUSED0 = iota
	CY_SEEN_OP
	CY_UNSEEN_OP
	CY_MORE
	CY_READ
	CY_WRITE
	CY_IDLE
	CY_FIC // first instruction cycle (TFR911's HD63C09EP LIC pin)
)

var LogLimit = flag.Uint64("logmax", 1<<30, "maximum bytes to log to stderr")

type LimitedLogWriter struct {
	Limit   uint64
	Current uint64
}

type IgnoreWriter struct {}

func (w IgnoreWriter) Write(bb []byte) (int, error) {return len(bb), nil}

func InstallLimitedLogWriter() {
    if *OMIT_STDERR {
        log.SetOutput(&IgnoreWriter{})
    } else if *LogLimit > 0 {
		llw := &LimitedLogWriter{
			Limit: *LogLimit,
		}
		log.SetOutput(llw)
	}
}

func (llw *LimitedLogWriter) Write(bb []byte) (int, error) {
	llw.Current += uint64(len(bb))
	if llw.Current > llw.Limit {
		fmt.Fprintf(os.Stderr, "\n*** FATAL: LimitedLogWriter exceeded its limit of %d bytes (use --logmax=B to change the limit to B bytes)\n", llw.Limit)
		os.Exit(13)
	}
	return os.Stderr.Write(bb)
}

var syncWindow [4]byte

func LookForPreSync(ch byte) bool {
	return false
	//XX// copy(syncWindow[0:3], syncWindow[1:4])
	//XX// syncWindow[3] = ch
	//XX// Logf("LookForPreSync: %q vs %q", syncWindow[:], ".:,;")
	//XX// return string(syncWindow[:]) == ".:,;"
}

func ExplainOs9Call(_addr uint, _data byte, os9num byte) {
    /*
	defer func() {
		r := recover()
		if r != nil {
			Logf("\nCAUGHT PANIC during ExplainOs9Call a=%x d=%x os9=%x: %v", _addr, _data, os9num, r)
		}
	}()

	Logf("\nExplainOs9Call: a=%x d=%x num=%x", _addr, _data, os9num)
	rec := &EventRec{
		SerialNum: MintSerial(),
		Os9Num:    Swi2Num,
		Datas:     make([]byte, 14),
	}

	for i, h := range Swi2WriteHistory {
		rec.Datas[11-i+2] = h
	}

	call, _ := Os9ApiCallOf[os9num]
	callString, regs := person.FormatCall(os9num, call, rec)
	rec.Call = callString

	key := Format("%04x_%04x", _addr, Swi2PC)
	Logf("\n%s === OS9_CALL _%d_ %s %#v", key, rec.SerialNum, callString, regs)
	Logf("\n%s === EventRec %#v", key, rec)
	Logf("\n")

	Os9CallsPending[key] = rec

	registered := person.RegisteredMemoryModules()
	if registered == nil {
		if RecentScannedMemoryModules != nil {
			for i, m := range RecentScannedMemoryModules {
				Logf("Scanned [% 2x] %04x-%04x  %04x %q   %q", i, m.Addy, m.Addy+m.Size, m.Size, m.Name, m.FullName)
			}
		}
	} else {
		for i, m := range person.RegisteredMemoryModules() {
			Logf("Registered [% 2x] %04x-%04x  %04x %q   %q", i, m.Addy, m.Addy+m.Size, m.Size, m.Name, m.FullName)
		}
	}
    */
}
