package foggynet

import (
	"crypto/md5"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	maxHostSlots   = 8
	hostSlotSize   = 32
	maxDeviceSlots = 4 // CoCo DriveWire MAX_DWDISK_DEVICES = 4
	deviceSlotSize = 38
	maxAppKeyLen   = 64

	diskModeRead    = 0x01
	diskModeWrite   = 0x02
	diskModeMounted = 0x40
	invalidHostSlot = 0xFF
)

type deviceSlotState struct {
	HostSlot byte   `json:"host_slot"`
	Mode     byte   `json:"mode"`
	Filename string `json:"filename"`
}

type persistedConfig struct {
	SSID        string                           `json:"ssid"`
	Password    string                           `json:"password"`
	HostSlots   [maxHostSlots]string             `json:"host_slots"`
	DeviceSlots [maxDeviceSlots]deviceSlotState  `json:"device_slots"`
}

type mountedDisk interface {
	ReadSector(lsn uint32) ([256]byte, byte)
	WriteSector(lsn uint32, sec [256]byte) byte
	Close()
}

type localDiskFile struct {
	f          *os.File
	writable   bool
	dataOffset int64
}

// detectDiskDataOffset detects optional .jvc (1..5 byte header) or .vdk ("dk" + le16 header size)
// prefixes so raw 256-byte sector reads/writes align cleanly on CoCo/Dragon disk images.
func detectDiskDataOffset(name string, size int64, hdr []byte) int64 {
	lower := strings.ToLower(name)
	if len(hdr) >= 12 && hdr[0] == 'd' && hdr[1] == 'k' {
		vdkHdr := int64(binary.LittleEndian.Uint16(hdr[2:4]))
		if vdkHdr >= 12 && vdkHdr < size {
			return vdkHdr
		}
	}
	if strings.HasSuffix(lower, ".jvc") {
		rem := size % 256
		if rem >= 1 && rem <= 5 && size > rem {
			return rem
		}
	}
	return 0
}

func newLocalDiskFile(f *os.File, writable bool) *localDiskFile {
	var dataOffset int64
	if fi, err := f.Stat(); err == nil {
		var hdr [16]byte
		n, _ := f.ReadAt(hdr[:], 0)
		dataOffset = detectDiskDataOffset(f.Name(), fi.Size(), hdr[:n])
	}
	return &localDiskFile{f: f, writable: writable, dataOffset: dataOffset}
}

func (d *localDiskFile) ReadSector(lsn uint32) ([256]byte, byte) {
	var sec [256]byte
	off := d.dataOffset + int64(lsn)*256
	fi, err := d.f.Stat()
	if err != nil {
		return sec, 0xF4
	}
	if off >= fi.Size() {
		return sec, 211 // DriveWire EOF
	}
	n, err := d.f.ReadAt(sec[:], off)
	if err != nil && n == 0 {
		return sec, 0xF4
	}
	return sec, 0x00
}

func (d *localDiskFile) WriteSector(lsn uint32, sec [256]byte) byte {
	if !d.writable {
		return 0xF5
	}
	off := d.dataOffset + int64(lsn)*256
	if _, err := d.f.WriteAt(sec[:], off); err != nil {
		return 0xF5
	}
	return 0x00
}

func (d *localDiskFile) Close() {
	if d.f != nil {
		_ = d.f.Close()
		d.f = nil
	}
}

func (s *Server) loadOrInitConfig() {
	_ = os.MkdirAll(s.sdDir(), 0755)
	_ = os.MkdirAll(s.appKeyDir(), 0755)

	// Default configuration: SSID "simulated" (no password),
	// Slot 0 = SD, Slot 1 = tnfs.fujinet.online, Slot 2 = apps.irata.online
	s.cfg.SSID = "simulated"
	s.cfg.Password = ""
	s.cfg.HostSlots[0] = "SD"
	s.cfg.HostSlots[1] = "tnfs.fujinet.online"
	s.cfg.HostSlots[2] = "apps.irata.online"
	for i := 0; i < maxDeviceSlots; i++ {
		s.cfg.DeviceSlots[i] = deviceSlotState{
			HostSlot: invalidHostSlot,
			Mode:     0,
			Filename: "",
		}
	}

	raw, err := os.ReadFile(s.configPath())
	if err == nil {
		var loaded persistedConfig
		if json.Unmarshal(raw, &loaded) == nil {
			if loaded.SSID != "" {
				s.cfg.SSID = loaded.SSID
			}
			s.cfg.Password = loaded.Password
			s.cfg.HostSlots = loaded.HostSlots
			s.cfg.DeviceSlots = loaded.DeviceSlots
		}
	}
}

func (s *Server) mountInitialDisks(paths [maxDeviceSlots]string) {
	for i, p := range paths {
		if p == "" {
			continue
		}
		writable := true
		f, err := os.OpenFile(p, os.O_RDWR, 0)
		if err != nil {
			writable = false
			f, err = os.Open(p)
			if err != nil {
				s.logf("initial disk slot %d (%s): %v", i, p, err)
				continue
			}
		}
		if s.disks[i] != nil {
			s.disks[i].Close()
		}
		s.disks[i] = newLocalDiskFile(f, writable)
		if i == 0 {
			s.bootDiskActive = false
		}
		mode := byte(diskModeRead | diskModeMounted)
		if writable {
			mode = byte(diskModeWrite | diskModeMounted)
		}
		s.cfg.DeviceSlots[i] = deviceSlotState{
			HostSlot: 0,
			Mode:     mode,
			Filename: filepath.Base(p),
		}
		s.logf("pre-mounted DriveWire slot %d -> %s (rw=%v)", i, p, writable)
	}
}

func (s *Server) saveConfig() {
	_ = os.MkdirAll(s.stateDir, 0755)
	if raw, err := json.MarshalIndent(&s.cfg, "", "  "); err == nil {
		_ = os.WriteFile(s.configPath(), raw, 0644)
	}
}

func detectOutboundIPv4() [4]byte {
	conn, err := net.Dial("udp4", "8.8.8.8:53")
	if err == nil {
		defer conn.Close()
		if ua, ok := conn.LocalAddr().(*net.UDPAddr); ok {
			if ip4 := ua.IP.To4(); ip4 != nil {
				return [4]byte{ip4[0], ip4[1], ip4[2], ip4[3]}
			}
		}
	}
	return [4]byte{10, 0, 2, 15}
}

func (s *Server) buildAdapterConfigExtended() [249]byte {
	// Matches AdapterConfig (140B) + Extended string fields (109B = 249B total) in fujiDevice.h:
	// 0..32:    ssid[33]
	// 33..96:   hostname[64]
	// 97..100:  localIP[4]
	// 101..104: gateway[4]
	// 105..108: netmask[4]
	// 109..112: dnsIP[4]
	// 113..118: macAddress[6]
	// 119..124: bssid[6]
	// 125..139: fn_version[15]
	// Extended:
	// 140..155: sLocalIP[16]
	// 156..171: sGateway[16]
	// 172..187: sNetmask[16]
	// 188..203: sDnsIP[16]
	// 204..221: sMacAddress[18]
	// 222..239: sBssid[18]
	// 240..254? (140 + 64 + 36 = 240; pad safely to 249)
	var buf [249]byte
	ssid := s.cfg.SSID
	if ssid == "" {
		ssid = "simulated"
	}
	copyCString(buf[0:33], ssid)
	copyCString(buf[33:97], "foggynet")

	ip := detectOutboundIPv4()
	gw := [4]byte{ip[0], ip[1], ip[2], 1}
	mask := [4]byte{255, 255, 255, 0}
	dns := gw
	mac := [6]byte{0x02, 0xF0, 0x66, 0x79, 0x00, 0x01}
	bssid := [6]byte{0x02, 0x51, 0x4D, 0x55, 0x4C, 0x00}

	copy(buf[97:101], ip[:])
	copy(buf[101:105], gw[:])
	copy(buf[105:109], mask[:])
	copy(buf[109:113], dns[:])
	copy(buf[113:119], mac[:])
	copy(buf[119:125], bssid[:])
	copyCString(buf[125:140], "foggynet 1.0")

	copyCString(buf[140:156], fmt.Sprintf("%d.%d.%d.%d", ip[0], ip[1], ip[2], ip[3]))
	copyCString(buf[156:172], fmt.Sprintf("%d.%d.%d.%d", gw[0], gw[1], gw[2], gw[3]))
	copyCString(buf[172:188], "255.255.255.0")
	copyCString(buf[188:204], fmt.Sprintf("%d.%d.%d.%d", dns[0], dns[1], dns[2], dns[3]))
	copyCString(buf[204:222], "02:F0:66:79:00:01")
	copyCString(buf[222:240], "02:51:4D:55:4C:00")
	return buf
}

func copyCString(dst []byte, s string) {
	for i := range dst {
		dst[i] = 0
	}
	if len(dst) == 0 {
		return
	}
	n := len(s)
	if n >= len(dst) {
		n = len(dst) - 1
	}
	copy(dst[:n], s[:n])
}

func trimZeroString(b []byte) string {
	if idx := indexByteZero(b); idx >= 0 {
		b = b[:idx]
	}
	return string(b)
}

func isLocalSDHost(name string) bool {
	trimmed := strings.TrimSpace(name)
	return strings.EqualFold(trimmed, "SD") || strings.EqualFold(trimmed, "LOCAL")
}

func (s *Server) safeLocalSDPath(rel string) (string, error) {
	base := filepath.Clean(s.sdDir())
	cleaned := filepath.Clean(filepath.Join(base, filepath.FromSlash("/"+rel)))
	if cleaned != base && !strings.HasPrefix(cleaned, base+string(filepath.Separator)) {
		return "", fmt.Errorf("path escapes SD root")
	}
	return cleaned, nil
}

func (s *Server) mountHostSlot(slot int) error {
	if slot < 0 || slot >= maxHostSlots {
		return fmt.Errorf("invalid host slot %d", slot)
	}
	hname := strings.TrimSpace(s.cfg.HostSlots[slot])
	if hname == "" {
		return fmt.Errorf("host slot %d is empty", slot)
	}
	if isLocalSDHost(hname) {
		_ = os.MkdirAll(s.sdDir(), 0755)
		s.hostMounted[slot] = true
		return nil
	}
	if s.tnfsClients[slot] != nil {
		s.hostMounted[slot] = true
		return nil
	}
	s.logf("FUJI MountHost[%d]: connecting TNFS %q", slot, hname)
	cli, err := DialTNFS(hname)
	if err != nil {
		s.logf("FUJI MountHost[%d] error: %v", slot, err)
		return err
	}
	s.tnfsClients[slot] = cli
	s.hostMounted[slot] = true
	return nil
}

func (s *Server) unmountHostSlot(slot int) error {
	if slot < 0 || slot >= maxHostSlots {
		return fmt.Errorf("invalid host slot %d", slot)
	}
	for ds := 0; ds < maxDeviceSlots; ds++ {
		if int(s.cfg.DeviceSlots[ds].HostSlot) == slot && s.disks[ds] != nil {
			s.disks[ds].Close()
			s.disks[ds] = nil
		}
	}
	if s.tnfsClients[slot] != nil {
		_ = s.tnfsClients[slot].Close()
		s.tnfsClients[slot] = nil
	}
	s.hostMounted[slot] = false
	return nil
}

// insertBootDevice mounts the FujiNet boot disk into DriveWire slot 0 without
// overwriting s.cfg.DeviceSlots[0].
//   mode 0 (CONFIG): local read-only autorun.dsk (ConfigDiskPath)
//   mode 2 (Lobby):  tnfs://tnfs.fujinet.online/COCO/lobby.dsk (falls back to autorun.dsk on error)
func (s *Server) insertBootDevice(mode byte) error {
	if s.disks[0] != nil {
		s.disks[0].Close()
		s.disks[0] = nil
	}
	if mode == 2 {
		s.logf("FUJI insertBootDevice: mounting Lobby tnfs://tnfs.fujinet.online/COCO/lobby.dsk")
		cli, err := DialTNFS("tnfs.fujinet.online")
		if err == nil {
			tf, openErr := cli.OpenFile("/COCO/lobby.dsk", false)
			if openErr == nil {
				s.disks[0] = &ownedTNFSFile{TNFSFile: tf, cli: cli}
				s.bootDiskActive = true
				s.logf("FUJI insertBootDevice: Lobby mounted on Drive 0")
				return nil
			}
			_ = cli.Close()
			err = openErr
		}
		s.logf("FUJI insertBootDevice: Lobby TNFS failed (%v), falling back to autorun.dsk", err)
		if s.configDiskPath == "" {
			return err
		}
	}
	if s.configDiskPath == "" {
		return fmt.Errorf("no config disk (autorun.dsk) configured")
	}
	f, err := os.Open(s.configDiskPath)
	if err != nil {
		return err
	}
	s.disks[0] = newLocalDiskFile(f, false)
	s.bootDiskActive = true
	s.logf("FUJI insertBootDevice: mounted %s read-only on Drive 0 (mode=%d)", s.configDiskPath, mode)
	return nil
}

type ownedTNFSFile struct {
	*TNFSFile
	cli *TNFSClient
}

func (o *ownedTNFSFile) Close() {
	if o.TNFSFile != nil {
		o.TNFSFile.Close()
	}
	if o.cli != nil {
		_ = o.cli.Close()
		o.cli = nil
	}
}

func (s *Server) copyFileBetweenHosts(srcSlot, dstSlot int, srcPath, dstPath string) error {
	if srcSlot < 0 || srcSlot >= maxHostSlots || dstSlot < 0 || dstSlot >= maxHostSlots {
		return fmt.Errorf("invalid host slot")
	}
	if err := s.mountHostSlot(srcSlot); err != nil {
		return err
	}
	if err := s.mountHostSlot(dstSlot); err != nil {
		return err
	}

	// Read source bytes (local SD or TNFS).
	var data []byte
	srcHost := s.cfg.HostSlots[srcSlot]
	if isLocalSDHost(srcHost) {
		lp, err := s.safeLocalSDPath(srcPath)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(lp)
		if err != nil {
			return err
		}
		data = b
	} else {
		cli := s.tnfsClients[srcSlot]
		if cli == nil {
			return fmt.Errorf("source tnfs client nil")
		}
		b, err := cli.ReadAllFile(srcPath)
		if err != nil {
			return err
		}
		data = b
	}

	// Write destination bytes (local SD or TNFS).
	dstHost := s.cfg.HostSlots[dstSlot]
	if isLocalSDHost(dstHost) {
		lp, err := s.safeLocalSDPath(dstPath)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(lp), 0755); err != nil {
			return err
		}
		return os.WriteFile(lp, data, 0644)
	}
	cli := s.tnfsClients[dstSlot]
	if cli == nil {
		return fmt.Errorf("dest tnfs client nil")
	}
	return cli.WriteAllFile(dstPath, data)
}

func (s *Server) mountDeviceSlot(ds int, mode byte) error {
	if ds < 0 || ds >= maxDeviceSlots {
		return fmt.Errorf("invalid device slot %d", ds)
	}
	hs := int(s.cfg.DeviceSlots[ds].HostSlot)
	fname := strings.TrimSpace(s.cfg.DeviceSlots[ds].Filename)
	if hs < 0 || hs >= maxHostSlots || fname == "" {
		return fmt.Errorf("device slot %d unconfigured", ds)
	}
	if err := s.mountHostSlot(hs); err != nil {
		return err
	}
	if s.disks[ds] != nil {
		s.disks[ds].Close()
		s.disks[ds] = nil
	}
	if mode == 0 {
		mode = s.cfg.DeviceSlots[ds].Mode & (diskModeRead | diskModeWrite)
		if mode == 0 {
			mode = diskModeRead
		}
	}
	writable := (mode & diskModeWrite) != 0
	hname := s.cfg.HostSlots[hs]
	if isLocalSDHost(hname) {
		localPath, err := s.safeLocalSDPath(fname)
		if err != nil {
			return err
		}
		flags := os.O_RDONLY
		if writable {
			flags = os.O_RDWR
		}
		f, err := os.OpenFile(localPath, flags, 0644)
		if err != nil {
			return err
		}
		s.disks[ds] = newLocalDiskFile(f, writable)
	} else {
		cli := s.tnfsClients[hs]
		if cli == nil {
			return fmt.Errorf("tnfs client nil on host slot %d", hs)
		}
		tf, err := cli.OpenFile(fname, writable)
		if err != nil {
			return err
		}
		s.disks[ds] = tf
	}
	if ds == 0 {
		s.bootDiskActive = false
	}
	s.cfg.DeviceSlots[ds].Mode = mode & (diskModeRead | diskModeWrite)
	s.saveConfig()
	s.logf("FUJI MountImage slot=%d host=%d (%s) file=%q rw=%v", ds, hs, hname, fname, writable)
	return nil
}

func (s *Server) listHostDirectory(hs int, dirPath string, pattern string) ([]DirItem, error) {
	if err := s.mountHostSlot(hs); err != nil {
		return nil, err
	}
	hname := s.cfg.HostSlots[hs]
	if isLocalSDHost(hname) {
		localDir, err := s.safeLocalSDPath(dirPath)
		if err != nil {
			return nil, err
		}
		entries, err := os.ReadDir(localDir)
		if err != nil {
			return nil, err
		}
		var items []DirItem
		for _, e := range entries {
			name := e.Name()
			if strings.HasPrefix(name, ".") {
				continue
			}
			isDir := e.IsDir()
			if !isDir && pattern != "" {
				if matched, _ := path.Match(strings.ToLower(pattern), strings.ToLower(name)); !matched {
					continue
				}
			}
			var sz uint32
			var mt time.Time
			if fi, infoErr := e.Info(); infoErr == nil {
				sz = uint32(fi.Size())
				mt = fi.ModTime()
			}
			items = append(items, DirItem{
				Name:    name,
				IsDir:   isDir,
				Size:    sz,
				ModTime: mt,
			})
		}
		sort.Slice(items, func(i, j int) bool {
			if items[i].IsDir != items[j].IsDir {
				return items[i].IsDir
			}
			return strings.ToLower(items[i].Name) < strings.ToLower(items[j].Name)
		})
		return items, nil
	}
	return s.tnfsClients[hs].ListDir(dirPath, pattern)
}

func formatCoCoDirEntry(item DirItem, maxlen int, addtl byte) []byte {
	if maxlen <= 0 {
		return nil
	}
	out := make([]byte, maxlen)
	pos := 0

	// Optional 13-byte CoCo additional direntry details header (drivewireFuji.cpp:71-98) when bit 7 is set.
	if (addtl & 0x80) != 0 && maxlen > 14 {
		mt := item.ModTime
		if mt.IsZero() {
			mt = time.Now()
		}
		yr := mt.Year() - 2000
		if yr < 0 {
			yr = 0
		}
		out[0] = byte(yr)
		out[1] = byte(mt.Month())
		out[2] = byte(mt.Day())
		out[3] = byte(mt.Hour())
		out[4] = byte(mt.Minute())
		out[5] = byte(mt.Second())
		binary.BigEndian.PutUint32(out[6:10], item.Size)
		if item.IsDir {
			out[10] = 0x01
		}
		avail := maxlen - 13
		if item.IsDir {
			avail--
		}
		if len(item.Name) >= avail {
			out[11] = 0x02 // DET_FF_TRUNC
		}
		out[12] = 0 // mediatype
		pos = 13
	}

	rem := maxlen - pos
	name := item.Name
	if item.IsDir {
		if len(name)+2 > rem {
			if rem >= 3 {
				name = name[:rem-2]
			} else {
				name = ""
			}
		}
		name += "/"
	} else if len(name)+1 > rem {
		if rem >= 2 {
			name = name[:rem-1]
		} else {
			name = ""
		}
	}
	copy(out[pos:], name)
	return out
}

func (s *Server) handleFujiPacket(cmd byte) error {
	if cmd != 0x00 && cmd != 0x01 && cmd != 0x02 {
		s.logf("FUJI cmd=0x%02X", cmd)
	}
	switch cmd {
	case 0x00: // FUJI_DEVICE_READY
		return s.writeBytes([]byte{0x01})

	case 0x02: // FUJI_SEND_ERROR
		return s.writeBytes([]byte{s.fujiLastErr})

	case 0x01: // FUJI_SEND_RESPONSE
		return s.writeBytes(s.fujiLastResp)

	case 0xFF: // FUJI_RESET
		s.logf("FUJI Reset")
		s.dirOpen = false
		s.dirItems = nil
		s.dirPos = 0
		s.akOpen = false
		if s.bootConfig && (s.configDiskPath != "" || s.bootMode == 2) {
			_ = s.insertBootDevice(s.bootMode)
		}
		s.fujiLastErr = ndevStatusSuccess
		s.fujiLastResp = nil
		return nil

	case 0x53: // FUJI_STATUS ('S')
		s.fujiLastResp = []byte{0, 0, 0, 0}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xEA: // FUJI_GET_WIFI_ENABLED
		s.fujiLastResp = []byte{1}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xFA: // FUJI_GET_WIFISTATUS (3 = WL_CONNECTED)
		s.fujiLastResp = []byte{3}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xFE: // FUJI_GET_SSID -> 97B SSIDConfig (ssid[33] + password[64])
		var buf [97]byte
		copyCString(buf[0:33], s.cfg.SSID)
		copyCString(buf[33:97], s.cfg.Password)
		s.fujiLastResp = buf[:]
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xFB: // FUJI_SET_SSID + 97B SSIDConfig
		raw, err := s.readExact(97)
		if err != nil {
			return err
		}
		newSSID := strings.TrimSpace(trimZeroString(raw[0:33]))
		if newSSID == "" {
			newSSID = "simulated"
		}
		s.cfg.SSID = newSSID
		s.cfg.Password = trimZeroString(raw[33:97])
		s.saveConfig()
		s.logf("FUJI SetSSID -> %q (simulated WiFi connected)", s.cfg.SSID)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xFD: // FUJI_SCAN_NETWORKS -> 1B count
		s.fujiLastResp = []byte{1}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xFC: // FUJI_GET_SCAN_RESULT + 1B index -> 34B SSIDInfo (ssid[33], rssi int8)
		idxBuf, err := s.readExact(1)
		if err != nil {
			return err
		}
		var info [34]byte
		if idxBuf[0] == 0 {
			ssid := s.cfg.SSID
			if ssid == "" {
				ssid = "simulated"
			}
			copyCString(info[0:33], ssid)
			info[33] = 0xD6 // -42 dBm
			s.fujiLastResp = info[:]
			s.fujiLastErr = ndevStatusSuccess
		} else {
			s.fujiLastResp = info[:]
			s.fujiLastErr = ndevStatusGeneralErr
		}
		return nil

	case 0xE8: // FUJI_GET_ADAPTERCONFIG -> 140B
		ext := s.buildAdapterConfigExtended()
		s.fujiLastResp = append([]byte(nil), ext[:140]...)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xC4: // FUJI_GET_ADAPTERCONFIG_EXTENDED -> 249B
		ext := s.buildAdapterConfigExtended()
		s.fujiLastResp = append([]byte(nil), ext[:]...)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF4: // FUJI_READ_HOST_SLOTS -> 8 * 32 = 256B
		buf := make([]byte, maxHostSlots*hostSlotSize)
		for i := 0; i < maxHostSlots; i++ {
			copyCString(buf[i*hostSlotSize:(i+1)*hostSlotSize], s.cfg.HostSlots[i])
		}
		s.fujiLastResp = buf
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF3: // FUJI_WRITE_HOST_SLOTS + 256B
		raw, err := s.readExact(maxHostSlots * hostSlotSize)
		if err != nil {
			return err
		}
		for i := 0; i < maxHostSlots; i++ {
			s.cfg.HostSlots[i] = trimZeroString(raw[i*hostSlotSize : (i+1)*hostSlotSize])
		}
		s.saveConfig()
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF2: // FUJI_READ_DEVICE_SLOTS -> 4 * 38 = 152B (hostSlot, mode, basename[36])
		buf := make([]byte, maxDeviceSlots*deviceSlotSize)
		for i := 0; i < maxDeviceSlots; i++ {
			off := i * deviceSlotSize
			ds := s.cfg.DeviceSlots[i]
			buf[off+0] = ds.HostSlot
			mode := ds.Mode & (diskModeRead | diskModeWrite)
			if s.disks[i] != nil && !(i == 0 && s.bootDiskActive) {
				mode |= diskModeMounted
			}
			buf[off+1] = mode
			if ds.Filename != "" {
				base := path.Base(strings.ReplaceAll(ds.Filename, "\\", "/"))
				copyCString(buf[off+2:off+deviceSlotSize], base)
			}
		}
		s.fujiLastResp = buf
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF1: // FUJI_WRITE_DEVICE_SLOTS + 152B
		raw, err := s.readExact(maxDeviceSlots * deviceSlotSize)
		if err != nil {
			return err
		}
		for i := 0; i < maxDeviceSlots; i++ {
			off := i * deviceSlotSize
			s.cfg.DeviceSlots[i].HostSlot = raw[off+0]
			s.cfg.DeviceSlots[i].Mode = raw[off+1] & (diskModeRead | diskModeWrite)
			fname := trimZeroString(raw[off+2 : off+deviceSlotSize])
			if fname == "" || s.cfg.DeviceSlots[i].HostSlot == invalidHostSlot {
				s.cfg.DeviceSlots[i].Filename = ""
			} else if path.Base(s.cfg.DeviceSlots[i].Filename) != fname {
				s.cfg.DeviceSlots[i].Filename = fname
			}
		}
		s.saveConfig()
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xE2: // FUJI_SET_DEVICE_FULLPATH + ds:1 + hs:1 + mode:1 + path[256]
		hdr, err := s.readExact(3)
		if err != nil {
			return err
		}
		rawPath, err := s.readExact(256)
		if err != nil {
			return err
		}
		ds, hs, mode := int(hdr[0]), hdr[1], hdr[2]
		if ds >= maxDeviceSlots || hs >= maxHostSlots {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		fname := trimZeroString(rawPath)
		if fname == "" {
			s.cfg.DeviceSlots[ds] = deviceSlotState{HostSlot: invalidHostSlot}
		} else {
			s.cfg.DeviceSlots[ds] = deviceSlotState{
				HostSlot: hs,
				Mode:     mode & (diskModeRead | diskModeWrite),
				Filename: fname,
			}
		}
		s.saveConfig()
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xDA: // FUJI_GET_DEVICE_FULLPATH + ds:1 -> 256B
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		buf := make([]byte, 256)
		ds := int(arg[0])
		if ds >= maxDeviceSlots {
			s.fujiLastResp = buf
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		copyCString(buf, s.cfg.DeviceSlots[ds].Filename)
		s.fujiLastResp = buf
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xA0, 0xA1, 0xA2, 0xA3: // FUJI_GET_DEVICE1..4_FULLPATH
		buf := make([]byte, 256)
		ds := int(cmd - 0xA0)
		copyCString(buf, s.cfg.DeviceSlots[ds].Filename)
		s.fujiLastResp = buf
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF9: // FUJI_MOUNT_HOST + hs:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		if err := s.mountHostSlot(int(arg[0])); err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
		} else {
			s.fujiLastErr = ndevStatusSuccess
		}
		return nil

	case 0xE6: // FUJI_UNMOUNT_HOST + hs:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		if err := s.unmountHostSlot(int(arg[0])); err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
		} else {
			s.fujiLastErr = ndevStatusSuccess
		}
		return nil

	case 0xF8: // FUJI_MOUNT_IMAGE + ds:1 + mode:1
		args, err := s.readExact(2)
		if err != nil {
			return err
		}
		if err := s.mountDeviceSlot(int(args[0]), args[1]); err != nil {
			s.logf("FUJI MountImage error: %v", err)
			s.fujiLastErr = ndevStatusGeneralErr
		} else {
			s.fujiLastErr = ndevStatusSuccess
		}
		return nil

	case 0xE9: // FUJI_UNMOUNT_IMAGE + ds:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		ds := int(arg[0])
		if ds >= maxDeviceSlots {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		if s.disks[ds] != nil {
			s.disks[ds].Close()
			s.disks[ds] = nil
		}
		if ds == 0 {
			s.bootDiskActive = false
		}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD9: // FUJI_CONFIG_BOOT + enable:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		enable := arg[0] != 0
		s.bootConfig = enable
		if !enable && s.cfg.DeviceSlots[0].HostSlot == invalidHostSlot {
			if s.disks[0] != nil {
				s.disks[0].Close()
				s.disks[0] = nil
			}
			s.bootDiskActive = false
		}
		s.logf("FUJI ConfigBoot enable=%v", enable)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD6: // FUJI_SET_BOOT_MODE + mode:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		s.bootMode = arg[0]
		s.bootConfig = true
		s.logf("FUJI SetBootMode mode=%d", s.bootMode)
		if err := s.insertBootDevice(s.bootMode); err != nil {
			s.logf("FUJI SetBootMode error: %v", err)
			s.fujiLastErr = ndevStatusGeneralErr
		} else {
			s.fujiLastErr = ndevStatusSuccess
		}
		return nil

	case 0xD7: // FUJI_MOUNT_ALL
		mountedSlot0 := false
		for ds := 0; ds < maxDeviceSlots; ds++ {
			if s.cfg.DeviceSlots[ds].HostSlot < maxHostSlots && s.cfg.DeviceSlots[ds].Filename != "" {
				if err := s.mountDeviceSlot(ds, s.cfg.DeviceSlots[ds].Mode); err != nil {
					s.fujiLastErr = ndevStatusGeneralErr
					return nil
				}
				if ds == 0 {
					mountedSlot0 = true
				}
			}
		}
		if !mountedSlot0 && s.bootDiskActive {
			if s.disks[0] != nil {
				s.disks[0].Close()
				s.disks[0] = nil
			}
			s.bootDiskActive = false
		}
		s.bootConfig = false
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xE7: // FUJI_NEW_DISK + numDisks:1 + hostSlot:1 + deviceSlot:1 + filename[256] (259B)
		raw, err := s.readExact(259)
		if err != nil {
			return err
		}
		numDisks := int(raw[0])
		if numDisks < 1 {
			numDisks = 1
		}
		hs := int(raw[1])
		ds := int(raw[2])
		fname := strings.TrimSpace(trimZeroString(raw[3:259]))
		if hs >= maxHostSlots || ds >= maxDeviceSlots || fname == "" {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		if err := s.mountHostSlot(hs); err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		hname := s.cfg.HostSlots[hs]
		if !isLocalSDHost(hname) {
			s.logf("FUJI NewDisk unsupported on remote host %q", hname)
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		localPath, err := s.safeLocalSDPath(fname)
		if err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(localPath), 0755); err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		f, err := os.OpenFile(localPath, os.O_CREATE|os.O_TRUNC|os.O_RDWR, 0644)
		if err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		// Match drivewireDisk::write_blank: numDisks * 315 * 512 bytes filled with 0xFF
		blankBlock := make([]byte, 512)
		for i := range blankBlock {
			blankBlock[i] = 0xFF
		}
		writeOK := true
		for i := 0; i < numDisks*315; i++ {
			if _, werr := f.Write(blankBlock); werr != nil {
				writeOK = false
				break
			}
		}
		_ = f.Close()
		if !writeOK {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		s.cfg.DeviceSlots[ds] = deviceSlotState{
			HostSlot: byte(hs),
			Mode:     diskModeRead | diskModeWrite,
			Filename: fname,
		}
		s.saveConfig()
		if err := s.mountDeviceSlot(ds, diskModeRead|diskModeWrite); err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		s.logf("FUJI NewDisk created %q (%d*161280B) on slot %d", fname, numDisks, ds)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD8: // FUJI_COPY_FILE + src_slot:1 + dst_slot:1 + copy_spec[256] ("src|dst")
		hdr, err := s.readExact(2)
		if err != nil {
			return err
		}
		rawSpec, err := s.readExact(256)
		if err != nil {
			return err
		}
		spec := trimZeroString(rawSpec)
		bar := strings.IndexByte(spec, '|')
		if bar <= 0 || bar >= len(spec)-1 {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		srcPath := spec[:bar]
		dstPath := spec[bar+1:]
		if err := s.copyFileBetweenHosts(int(hdr[0]), int(hdr[1]), srcPath, dstPath); err != nil {
			s.logf("FUJI CopyFile %d:%q -> %d:%q failed: %v", hdr[0], srcPath, hdr[1], dstPath, err)
			s.fujiLastErr = ndevStatusGeneralErr
		} else {
			s.logf("FUJI CopyFile %d:%q -> %d:%q OK", hdr[0], srcPath, hdr[1], dstPath)
			s.fujiLastErr = ndevStatusSuccess
		}
		return nil

	case 0xD1: // FUJI_GET_DEVICE_ENABLE_STATUS + dev_id:1 -> 1B (0/1)
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		if s.deviceEnabled[arg[0]] {
			s.fujiLastResp = []byte{1}
		} else {
			s.fujiLastResp = []byte{0}
		}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD4: // FUJI_DISABLE_DEVICE + dev_id:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		s.deviceEnabled[arg[0]] = false
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD5: // FUJI_ENABLE_DEVICE + dev_id:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		s.deviceEnabled[arg[0]] = true
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD0: // FUJI_BASE64_ENCODE_INPUT + len_be16:2 + data[len]
		lb, err := s.readExact(2)
		if err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(lb))
		if n == 0 {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		data, err := s.readExact(n)
		if err != nil {
			return err
		}
		s.base64Buf = append(s.base64Buf, data...)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xCF: // FUJI_BASE64_ENCODE_COMPUTE
		enc := base64.StdEncoding.EncodeToString(s.base64Buf)
		s.base64Buf = []byte(enc)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xCE, 0xCA: // FUJI_BASE64_ENCODE_LENGTH / FUJI_BASE64_DECODE_LENGTH -> be32
		var out [4]byte
		binary.BigEndian.PutUint32(out[:], uint32(len(s.base64Buf)))
		s.fujiLastResp = out[:]
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xCD, 0xC9: // FUJI_BASE64_ENCODE_OUTPUT / FUJI_BASE64_DECODE_OUTPUT -> data
		s.fujiLastResp = append([]byte(nil), s.base64Buf...)
		s.base64Buf = nil
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xCC: // FUJI_BASE64_DECODE_INPUT + len_be16:2 + data[len]
		lb, err := s.readExact(2)
		if err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(lb))
		if n == 0 {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		data, err := s.readExact(n)
		if err != nil {
			return err
		}
		s.base64Buf = append(s.base64Buf, data...)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xCB: // FUJI_BASE64_DECODE_COMPUTE
		dec, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(s.base64Buf)))
		if err != nil {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		s.base64Buf = dec
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xC8: // FUJI_HASH_INPUT + len_be16:2 + data[len]
		lb, err := s.readExact(2)
		if err != nil {
			return err
		}
		n := int(binary.BigEndian.Uint16(lb))
		if n == 0 {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		data, err := s.readExact(n)
		if err != nil {
			return err
		}
		s.hashData = append(s.hashData, data...)
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xC7, 0xC3: // FUJI_HASH_COMPUTE (clear) / FUJI_HASH_COMPUTE_NO_CLEAR + algo:1
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		switch arg[0] {
		case 0: // MD5
			sum := md5.Sum(s.hashData)
			s.hashOutput = sum[:]
		case 1: // SHA1
			sum := sha1.Sum(s.hashData)
			s.hashOutput = sum[:]
		case 2: // SHA256
			sum := sha256.Sum256(s.hashData)
			s.hashOutput = sum[:]
		case 3: // SHA512
			sum := sha512.Sum512(s.hashData)
			s.hashOutput = sum[:]
		default:
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		if cmd == 0xC7 {
			s.hashData = nil
		}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xC6: // FUJI_HASH_LENGTH + mode:1 (0=bin, 1=hex) -> 1B
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		n := len(s.hashOutput)
		if arg[0] == 1 {
			n *= 2
		}
		s.fujiLastResp = []byte{byte(n)}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xC5: // FUJI_HASH_OUTPUT + mode:1 (0=bin, 1=hex) -> digest
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		if arg[0] == 1 {
			s.fujiLastResp = []byte(hex.EncodeToString(s.hashOutput))
		} else {
			s.fujiLastResp = append([]byte(nil), s.hashOutput...)
		}
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xC2: // FUJI_HASH_CLEAR
		s.hashData = nil
		s.hashOutput = nil
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF7: // FUJI_OPEN_DIRECTORY + hs:1 + dirpath_and_opt_pattern[256]
		hsBuf, err := s.readExact(1)
		if err != nil {
			return err
		}
		rawPath, err := s.readExact(256)
		if err != nil {
			return err
		}
		nul := indexByteZero(rawPath)
		var dirPath, pattern string
		if nul < 0 {
			dirPath = string(rawPath)
		} else {
			dirPath = string(rawPath[:nul])
			if nul < len(rawPath)-3 {
				pattern = trimZeroString(rawPath[nul+1:])
			}
		}
		if dirPath == "" {
			dirPath = "/"
		}
		items, listErr := s.listHostDirectory(int(hsBuf[0]), dirPath, pattern)
		if listErr != nil {
			s.logf("FUJI OpenDir hs=%d path=%q error: %v", hsBuf[0], dirPath, listErr)
			s.dirOpen = false
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		s.dirOpen = true
		s.dirItems = items
		s.dirPos = 0
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF6: // FUJI_READ_DIR_ENTRY + maxlen:1 + addtl:1
		args, err := s.readExact(2)
		if err != nil {
			return err
		}
		maxlen := int(args[0])
		addtl := args[1]
		if !s.dirOpen || maxlen <= 0 {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		if s.dirPos >= len(s.dirItems) {
			eof := make([]byte, maxlen)
			if maxlen >= 2 {
				eof[0] = 0x7F
				eof[1] = 0x7F
			}
			s.fujiLastResp = eof
			s.fujiLastErr = ndevStatusSuccess
			return nil
		}
		entry := formatCoCoDirEntry(s.dirItems[s.dirPos], maxlen, addtl)
		s.dirPos++
		s.fujiLastResp = entry
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xF5: // FUJI_CLOSE_DIRECTORY
		s.dirOpen = false
		s.dirItems = nil
		s.dirPos = 0
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xE5: // FUJI_GET_DIRECTORY_POSITION -> be16
		if !s.dirOpen {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		var pos [2]byte
		binary.BigEndian.PutUint16(pos[:], uint16(s.dirPos))
		s.fujiLastResp = pos[:]
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xE4: // FUJI_SET_DIRECTORY_POSITION + pos_be16:2
		raw, err := s.readExact(2)
		if err != nil {
			return err
		}
		pos := int(binary.BigEndian.Uint16(raw))
		if !s.dirOpen || pos < 0 || pos > len(s.dirItems) {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		s.dirPos = pos
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xDC: // FUJI_OPEN_APPKEY + 6B [creator_be16, app_id, key_id, mode, reserved]
		raw, err := s.readExact(6)
		if err != nil {
			return err
		}
		s.akCreator = binary.BigEndian.Uint16(raw[0:2])
		s.akApp = raw[2]
		s.akKey = raw[3]
		s.akMode = raw[4]
		s.akOpen = true
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xDD: // FUJI_READ_APPKEY -> 66B [len_be16, data[64]]
		var resp [2 + maxAppKeyLen]byte
		if !s.akOpen {
			s.fujiLastResp = resp[:]
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		data, err := os.ReadFile(s.appKeyFile(s.akCreator, s.akApp, s.akKey))
		s.akOpen = false
		if err != nil {
			// Missing appkey returns length 0 cleanly (matches fujinet-host.c).
			s.fujiLastResp = resp[:]
			s.fujiLastErr = ndevStatusSuccess
			return nil
		}
		if len(data) > maxAppKeyLen {
			data = data[:maxAppKeyLen]
		}
		binary.BigEndian.PutUint16(resp[0:2], uint16(len(data)))
		copy(resp[2:], data)
		s.fujiLastResp = resp[:]
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xDE: // FUJI_WRITE_APPKEY + keylen_be16:2 + data[64]
		lenBuf, err := s.readExact(2)
		if err != nil {
			return err
		}
		rawData, err := s.readExact(maxAppKeyLen)
		if err != nil {
			return err
		}
		if !s.akOpen {
			s.fujiLastErr = ndevStatusGeneralErr
			return nil
		}
		keyLen := int(binary.BigEndian.Uint16(lenBuf))
		if keyLen > maxAppKeyLen {
			keyLen = maxAppKeyLen
		}
		_ = os.MkdirAll(s.appKeyDir(), 0755)
		writeErr := os.WriteFile(s.appKeyFile(s.akCreator, s.akApp, s.akKey), rawData[:keyLen], 0644)
		s.akOpen = false
		if writeErr != nil {
			s.fujiLastErr = ndevStatusGeneralErr
		} else {
			s.fujiLastErr = ndevStatusSuccess
		}
		return nil

	case 0xDB: // FUJI_CLOSE_APPKEY
		s.akOpen = false
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xD3: // FUJI_RANDOM_NUMBER -> 4B
		var rnd [4]byte
		_, _ = rand.Read(rnd[:])
		s.fujiLastResp = rnd[:]
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xBB: // FUJI_GENERATE_GUID -> 37B UUIDv4 string
		var b [16]byte
		_, _ = rand.Read(b[:])
		b[6] = (b[6] & 0x0F) | 0x40
		b[8] = (b[8] & 0x3F) | 0x80
		uuid := fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
			b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
		out := append([]byte(uuid), 0)
		s.fujiLastResp = out
		s.fujiLastErr = ndevStatusSuccess
		return nil

	case 0xE0: // FUJI_GET_HOST_PREFIX + hs:1 -> 256B
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		buf := make([]byte, 256)
		if int(arg[0]) < maxHostSlots {
			copyCString(buf, s.hostPrefix[arg[0]])
			s.fujiLastErr = ndevStatusSuccess
		} else {
			s.fujiLastErr = ndevStatusGeneralErr
		}
		s.fujiLastResp = buf
		return nil

	case 0xE1: // FUJI_SET_HOST_PREFIX + hs:1 + prefix[256]
		arg, err := s.readExact(1)
		if err != nil {
			return err
		}
		raw, err := s.readExact(256)
		if err != nil {
			return err
		}
		if int(arg[0]) < maxHostSlots {
			s.hostPrefix[arg[0]] = trimZeroString(raw)
			s.fujiLastErr = ndevStatusSuccess
		} else {
			s.fujiLastErr = ndevStatusGeneralErr
		}
		return nil

	default:
		s.logf("FUJI unhandled cmd 0x%02X", cmd)
		s.fujiLastErr = ndevStatusGeneralErr
		return nil
	}
}
