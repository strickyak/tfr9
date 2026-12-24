package foggynet

import (
	"bufio"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"path"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	tnfsDefaultPort = 16384

	tnfsCmdMount    = 0x00
	tnfsCmdUmount   = 0x01
	tnfsCmdOpenDir  = 0x10
	tnfsCmdReadDir  = 0x11
	tnfsCmdCloseDir = 0x12
	tnfsCmdOpenDirX = 0x17
	tnfsCmdReadDirX = 0x18

	tnfsCmdRead  = 0x21
	tnfsCmdWrite = 0x22
	tnfsCmdClose = 0x23
	tnfsCmdStat  = 0x24
	tnfsCmdLseek = 0x25
	tnfsCmdOpen  = 0x29

	tnfsErrEOF = 0x21
)

// DirItem represents a directory entry on either a local SD folder or a remote TNFS server.
type DirItem struct {
	Name    string
	IsDir   bool
	Size    uint32
	ModTime time.Time
}

// TNFSClient speaks the TNFS protocol (TCP first, falling back to UDP on port 16384) to a remote TNFS host.
type TNFSClient struct {
	mu      sync.Mutex
	host    string
	isTCP   bool
	conn    net.Conn
	r       *bufio.Reader
	sessID  [2]byte
	seq     byte
	mounted bool
}

// DialTNFS connects and mounts "/" on a TNFS server (TCP first, falling back to UDP on port 16384).
// Hostnames prefixed with "_tcp." or "_udp." force that transport.
func DialTNFS(hostSpec string) (*TNFSClient, error) {
	addrStr := strings.TrimSpace(hostSpec)
	addrStr = strings.TrimPrefix(strings.TrimPrefix(addrStr, "tnfs://"), "TNFS://")
	if idx := strings.IndexByte(addrStr, '/'); idx >= 0 {
		addrStr = addrStr[:idx]
	}

	forceTCP := false
	forceUDP := false
	if strings.HasPrefix(addrStr, "_tcp.") {
		forceTCP = true
		addrStr = strings.TrimPrefix(addrStr, "_tcp.")
	} else if strings.HasPrefix(addrStr, "_udp.") {
		forceUDP = true
		addrStr = strings.TrimPrefix(addrStr, "_udp.")
	}
	if !strings.Contains(addrStr, ":") {
		addrStr = fmt.Sprintf("%s:%d", addrStr, tnfsDefaultPort)
	}

	var tcpErr error
	if !forceUDP {
		if c, err := dialTNFSTCP(hostSpec, addrStr); err == nil {
			return c, nil
		} else {
			tcpErr = err
		}
		if forceTCP {
			return nil, tcpErr
		}
	}

	c, udpErr := dialTNFSUDP(hostSpec, addrStr)
	if udpErr != nil && tcpErr != nil {
		return nil, fmt.Errorf("tnfs tcp (%v) and udp (%v) failed", tcpErr, udpErr)
	}
	return c, udpErr
}

func dialTNFSTCP(hostSpec, addrStr string) (*TNFSClient, error) {
	conn, err := net.DialTimeout("tcp", addrStr, 2500*time.Millisecond)
	if err != nil {
		return nil, fmt.Errorf("tnfs tcp dial %q: %w", addrStr, err)
	}
	c := &TNFSClient{
		host:  hostSpec,
		isTCP: true,
		conn:  conn,
		r:     bufio.NewReaderSize(conn, 4096),
	}
	if err := c.mount("/"); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

func dialTNFSUDP(hostSpec, addrStr string) (*TNFSClient, error) {
	raddr, err := net.ResolveUDPAddr("udp", addrStr)
	if err != nil {
		return nil, fmt.Errorf("tnfs resolve %q: %w", addrStr, err)
	}
	conn, err := net.DialUDP("udp", nil, raddr)
	if err != nil {
		return nil, fmt.Errorf("tnfs dial %q: %w", addrStr, err)
	}
	c := &TNFSClient{
		host: hostSpec,
		conn: conn,
	}
	if err := c.mount("/"); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return c, nil
}

func (c *TNFSClient) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn == nil {
		return nil
	}
	if c.mounted {
		_, _ = c.rpcLocked(tnfsCmdUmount, nil)
		c.mounted = false
	}
	err := c.conn.Close()
	c.conn = nil
	return err
}

func (c *TNFSClient) mount(mountPoint string) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Payload: version 1.2 (LSB=0x02, MSB=0x01), mountPoint\0, user\0, pass\0
	payload := make([]byte, 0, len(mountPoint)+5)
	payload = append(payload, 0x02, 0x01)
	payload = append(payload, []byte(mountPoint)...)
	payload = append(payload, 0x00, 0x00, 0x00)

	c.sessID = [2]byte{0, 0}
	resp, err := c.rpcLocked(tnfsCmdMount, payload)
	if err != nil {
		return err
	}
	if len(resp) < 5 || resp[4] != 0x00 {
		code := byte(0xFF)
		if len(resp) >= 5 {
			code = resp[4]
		}
		return fmt.Errorf("tnfs mount failed (status 0x%02X)", code)
	}
	c.sessID[0] = resp[0]
	c.sessID[1] = resp[1]
	c.mounted = true
	return nil
}

func (c *TNFSClient) rpcLocked(cmd byte, payload []byte) ([]byte, error) {
	if c.conn == nil {
		return nil, fmt.Errorf("tnfs connection closed")
	}
	seq := c.seq
	c.seq++

	pkt := make([]byte, 4+len(payload))
	pkt[0] = c.sessID[0]
	pkt[1] = c.sessID[1]
	pkt[2] = seq
	pkt[3] = cmd
	copy(pkt[4:], payload)

	if c.isTCP {
		return c.rpcTCPLocked(pkt, seq, cmd)
	}

	var respBuf [2048]byte
	for attempt := 0; attempt < 3; attempt++ {
		if _, err := c.conn.Write(pkt); err != nil {
			return nil, err
		}
		deadline := time.Now().Add(2500 * time.Millisecond)
		for {
			_ = c.conn.SetReadDeadline(deadline)
			n, err := c.conn.Read(respBuf[:])
			if err != nil {
				if ne, ok := err.(net.Error); ok && ne.Timeout() {
					break // retry write
				}
				return nil, err
			}
			if n >= 4 && respBuf[2] == seq && respBuf[3] == cmd {
				out := make([]byte, n)
				copy(out, respBuf[:n])
				return out, nil
			}
		}
	}
	return nil, fmt.Errorf("tnfs timeout on cmd 0x%02X to %s", cmd, c.host)
}

func (c *TNFSClient) rpcTCPLocked(pkt []byte, seq, cmd byte) ([]byte, error) {
	_ = c.conn.SetDeadline(time.Now().Add(5 * time.Second))
	for total := 0; total < len(pkt); {
		n, err := c.conn.Write(pkt[total:])
		total += n
		if err != nil {
			return nil, err
		}
	}

	var hdr [5]byte
	if _, err := io.ReadFull(c.r, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[2] != seq || hdr[3] != cmd {
		return nil, fmt.Errorf("tnfs tcp mismatch: got seq=%d cmd=0x%02X, want seq=%d cmd=0x%02X", hdr[2], hdr[3], seq, cmd)
	}
	status := hdr[4]
	if status != 0x00 {
		if cmd == tnfsCmdMount && c.r.Buffered() >= 2 {
			_, _ = io.CopyN(io.Discard, c.r, 2)
		} else if status == 0x07 { // EAGAIN backoff
			var backoff [2]byte
			_, _ = io.ReadFull(c.r, backoff[:])
		}
		return hdr[:], nil
	}

	body, err := readTNFSTCPBody(c.r, cmd)
	if err != nil {
		return nil, err
	}
	out := make([]byte, 5+len(body))
	copy(out[:5], hdr[:])
	copy(out[5:], body)
	return out, nil
}

func readTNFSTCPBody(r *bufio.Reader, cmd byte) ([]byte, error) {
	switch cmd {
	case tnfsCmdMount:
		var buf [4]byte
		_, err := io.ReadFull(r, buf[:])
		return buf[:], err
	case tnfsCmdUmount, tnfsCmdCloseDir, tnfsCmdClose:
		return nil, nil
	case tnfsCmdOpenDir, tnfsCmdOpen:
		b, err := r.ReadByte()
		if err != nil {
			return nil, err
		}
		return []byte{b}, nil
	case tnfsCmdReadDir:
		s, err := r.ReadBytes(0)
		if err != nil {
			return nil, err
		}
		return s, nil
	case tnfsCmdOpenDirX:
		var buf [3]byte
		_, err := io.ReadFull(r, buf[:])
		return buf[:], err
	case tnfsCmdReadDirX:
		var h4 [4]byte
		if _, err := io.ReadFull(r, h4[:]); err != nil {
			return nil, err
		}
		out := make([]byte, 0, 128)
		out = append(out, h4[:]...)
		count := int(h4[0])
		for i := 0; i < count; i++ {
			var fixed [13]byte
			if _, err := io.ReadFull(r, fixed[:]); err != nil {
				return nil, err
			}
			name, err := r.ReadBytes(0)
			if err != nil {
				return nil, err
			}
			out = append(out, fixed[:]...)
			out = append(out, name...)
		}
		return out, nil
	case tnfsCmdStat:
		var fixed [22]byte
		if _, err := io.ReadFull(r, fixed[:]); err != nil {
			return nil, err
		}
		if _, err := r.ReadBytes(0); err != nil {
			return nil, err
		}
		if _, err := r.ReadBytes(0); err != nil {
			return nil, err
		}
		return fixed[:], nil
	case tnfsCmdLseek:
		var buf [4]byte
		_, err := io.ReadFull(r, buf[:])
		return buf[:], err
	case tnfsCmdRead:
		var szBuf [2]byte
		if _, err := io.ReadFull(r, szBuf[:]); err != nil {
			return nil, err
		}
		n := int(binary.LittleEndian.Uint16(szBuf[:]))
		out := make([]byte, 2+n)
		copy(out[:2], szBuf[:])
		if _, err := io.ReadFull(r, out[2:]); err != nil {
			return nil, err
		}
		return out, nil
	case tnfsCmdWrite:
		var buf [2]byte
		_, err := io.ReadFull(r, buf[:])
		return buf[:], err
	default:
		return nil, fmt.Errorf("unexpected tnfs tcp cmd 0x%02X", cmd)
	}
}

func cleanTNFSPath(p string) string {
	if p == "" {
		return "/"
	}
	cleaned := path.Clean("/" + strings.TrimSpace(p))
	if cleaned == "" {
		return "/"
	}
	return cleaned
}

// ListDir returns sorted directory entries (directories first, then files) from the TNFS host.
func (c *TNFSClient) ListDir(dirPath string, pattern string) ([]DirItem, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	cleanDir := cleanTNFSPath(dirPath)
	if items, err := c.listDirXLocked(cleanDir, pattern); err == nil {
		return items, nil
	}
	return c.listDirBasicLocked(cleanDir, pattern)
}

func (c *TNFSClient) listDirXLocked(cleanDir string, pattern string) ([]DirItem, error) {
	// OPENDIRX (0x17): diropt:1, sortopt:1, maxresults_le16:2, wildcard\0, path\0
	var req []byte
	req = append(req, 0x00, 0x00, 0x00, 0x00)
	req = append(req, []byte(pattern)...)
	req = append(req, 0x00)
	req = append(req, []byte(cleanDir)...)
	req = append(req, 0x00)

	resp, err := c.rpcLocked(tnfsCmdOpenDirX, req)
	if err != nil {
		return nil, err
	}
	if len(resp) < 6 || resp[4] != 0x00 {
		return nil, fmt.Errorf("tnfs opendirx unsupported or failed")
	}
	dh := resp[5]
	defer func() {
		_, _ = c.rpcLocked(tnfsCmdCloseDir, []byte{dh})
	}()

	var items []DirItem
	for {
		rresp, err := c.rpcLocked(tnfsCmdReadDirX, []byte{dh, 0})
		if err != nil {
			return nil, err
		}
		if len(rresp) < 5 {
			return nil, fmt.Errorf("tnfs short readdirx")
		}
		if rresp[4] == tnfsErrEOF {
			break
		}
		if rresp[4] != 0x00 {
			return nil, fmt.Errorf("tnfs readdirx error 0x%02X", rresp[4])
		}
		if len(rresp) < 9 {
			break
		}
		count := int(rresp[5])
		dirstat := rresp[6]
		pos := 9 // skip count(1), status(1), dirpos(2)
		for i := 0; i < count && pos+13 < len(rresp); i++ {
			flags := rresp[pos]
			sz := binary.LittleEndian.Uint32(rresp[pos+1 : pos+5])
			mtime := binary.LittleEndian.Uint32(rresp[pos+5 : pos+9])
			pos += 13 // flags(1) + size(4) + mtime(4) + ctime(4)
			nul := pos
			for nul < len(rresp) && rresp[nul] != 0 {
				nul++
			}
			name := string(rresp[pos:nul])
			pos = nul + 1
			if name == "" || name == "." || name == ".." {
				continue
			}
			items = append(items, DirItem{
				Name:    name,
				IsDir:   (flags & 0x01) != 0,
				Size:    sz,
				ModTime: time.Unix(int64(mtime), 0),
			})
		}
		if (dirstat & 0x01) != 0 { // TNFS_DIRSTATUS_EOF
			break
		}
	}
	return items, nil
}

func (c *TNFSClient) listDirBasicLocked(cleanDir string, pattern string) ([]DirItem, error) {
	req := append([]byte(cleanDir), 0x00)
	resp, err := c.rpcLocked(tnfsCmdOpenDir, req)
	if err != nil {
		return nil, err
	}
	if len(resp) < 6 || resp[4] != 0x00 {
		return nil, fmt.Errorf("tnfs opendir failed")
	}
	dh := resp[5]
	defer func() {
		_, _ = c.rpcLocked(tnfsCmdCloseDir, []byte{dh})
	}()

	var items []DirItem
	for {
		rresp, err := c.rpcLocked(tnfsCmdReadDir, []byte{dh})
		if err != nil {
			return nil, err
		}
		if len(rresp) < 5 {
			break
		}
		if rresp[4] == tnfsErrEOF {
			break
		}
		if rresp[4] != 0x00 {
			return nil, fmt.Errorf("tnfs readdir status 0x%02X", rresp[4])
		}
		rawName := rresp[5:]
		if nul := indexByteZero(rawName); nul >= 0 {
			rawName = rawName[:nul]
		}
		name := string(rawName)
		if name == "" || name == "." || name == ".." || strings.HasPrefix(name, ".") {
			continue
		}
		fullPath := path.Join(cleanDir, name)
		isDir, sz, mtime, _ := c.statLocked(fullPath)
		if !isDir && pattern != "" {
			if matched, _ := path.Match(strings.ToLower(pattern), strings.ToLower(name)); !matched {
				continue
			}
		}
		items = append(items, DirItem{
			Name:    name,
			IsDir:   isDir,
			Size:    sz,
			ModTime: mtime,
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

func (c *TNFSClient) statLocked(fullPath string) (isDir bool, size uint32, mtime time.Time, err error) {
	req := append([]byte(cleanTNFSPath(fullPath)), 0x00)
	resp, err := c.rpcLocked(tnfsCmdStat, req)
	if err != nil {
		return false, 0, time.Time{}, err
	}
	if len(resp) < 23 || resp[4] != 0x00 {
		code := byte(0xFF)
		if len(resp) >= 5 {
			code = resp[4]
		}
		return false, 0, time.Time{}, fmt.Errorf("tnfs stat error 0x%02X", code)
	}
	mode := binary.LittleEndian.Uint16(resp[5:7])
	size = binary.LittleEndian.Uint32(resp[11:15])
	mt := binary.LittleEndian.Uint32(resp[19:23])
	isDir = (mode & 0170000) == 0040000
	return isDir, size, time.Unix(int64(mt), 0), nil
}

// TNFSFile wraps an open remote disk image over TNFS with a small sector cache.
type TNFSFile struct {
	client     *TNFSClient
	fd         byte
	writable   bool
	size       uint32
	dataOffset uint64
	cache      map[uint32][256]byte
}

func (c *TNFSClient) OpenFile(filePath string, writable bool) (*TNFSFile, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	clean := cleanTNFSPath(filePath)
	_, sz, _, statErr := c.statLocked(clean)

	flags := uint16(0x0001) // O_RDONLY
	if writable {
		flags = 0x0003 // O_RDWR
	}
	req := make([]byte, 4+len(clean)+1)
	binary.LittleEndian.PutUint16(req[0:2], flags)
	binary.LittleEndian.PutUint16(req[2:4], 0)
	copy(req[4:], clean)
	req[4+len(clean)] = 0

	resp, err := c.rpcLocked(tnfsCmdOpen, req)
	if err != nil {
		return nil, err
	}
	if len(resp) < 6 || resp[4] != 0x00 {
		code := byte(0xFF)
		if len(resp) >= 5 {
			code = resp[4]
		}
		return nil, fmt.Errorf("tnfs open %q failed (status 0x%02X)", clean, code)
	}
	if statErr != nil {
		sz = 0xFFFFFFFF
	}
	fd := resp[5]
	var dataOffset uint64
	lower := strings.ToLower(clean)
	if sz != 0xFFFFFFFF && (strings.HasSuffix(lower, ".jvc") || strings.HasSuffix(lower, ".vdk")) {
		var hdr []byte
		if strings.HasSuffix(lower, ".vdk") {
			var readReq [3]byte
			readReq[0] = fd
			binary.LittleEndian.PutUint16(readReq[1:3], 16)
			if rresp, rerr := c.rpcLocked(tnfsCmdRead, readReq[:]); rerr == nil && len(rresp) >= 7 && rresp[4] == 0x00 {
				got := int(binary.LittleEndian.Uint16(rresp[5:7]))
				if 7+got <= len(rresp) {
					hdr = rresp[7 : 7+got]
				}
			}
		}
		dataOffset = uint64(detectDiskDataOffset(clean, int64(sz), hdr))
	}
	return &TNFSFile{
		client:     c,
		fd:         fd,
		writable:   writable,
		size:       sz,
		dataOffset: dataOffset,
		cache:      make(map[uint32][256]byte),
	}, nil
}

// ReadAllFile downloads a complete file from the TNFS server (up to 4 MiB).
func (c *TNFSClient) ReadAllFile(filePath string) ([]byte, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	clean := cleanTNFSPath(filePath)
	req := make([]byte, 4+len(clean)+1)
	binary.LittleEndian.PutUint16(req[0:2], 0x0001) // O_RDONLY
	copy(req[4:], clean)
	resp, err := c.rpcLocked(tnfsCmdOpen, req)
	if err != nil {
		return nil, err
	}
	if len(resp) < 6 || resp[4] != 0x00 {
		return nil, fmt.Errorf("tnfs open %q failed", clean)
	}
	fd := resp[5]
	defer func() { _, _ = c.rpcLocked(tnfsCmdClose, []byte{fd}) }()

	var out []byte
	const maxCopyBytes = 4 * 1024 * 1024
	for len(out) < maxCopyBytes {
		var readReq [3]byte
		readReq[0] = fd
		binary.LittleEndian.PutUint16(readReq[1:3], 512)
		rresp, rerr := c.rpcLocked(tnfsCmdRead, readReq[:])
		if rerr != nil {
			return nil, rerr
		}
		if len(rresp) < 5 {
			break
		}
		if rresp[4] == tnfsErrEOF {
			break
		}
		if rresp[4] != 0x00 || len(rresp) < 7 {
			return nil, fmt.Errorf("tnfs read %q failed (status 0x%02X)", clean, rresp[4])
		}
		got := int(binary.LittleEndian.Uint16(rresp[5:7]))
		if got == 0 {
			break
		}
		if 7+got > len(rresp) {
			got = len(rresp) - 7
		}
		out = append(out, rresp[7:7+got]...)
	}
	return out, nil
}

// WriteAllFile uploads a complete file to the TNFS server (creating/truncating it).
func (c *TNFSClient) WriteAllFile(filePath string, data []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()

	clean := cleanTNFSPath(filePath)
	req := make([]byte, 4+len(clean)+1)
	// O_WRONLY (0x0002) | O_CREAT (0x0100) | O_TRUNC (0x0200)
	binary.LittleEndian.PutUint16(req[0:2], 0x0302)
	binary.LittleEndian.PutUint16(req[2:4], 0644)
	copy(req[4:], clean)
	resp, err := c.rpcLocked(tnfsCmdOpen, req)
	if err != nil {
		return err
	}
	if len(resp) < 6 || resp[4] != 0x00 {
		return fmt.Errorf("tnfs create %q failed", clean)
	}
	fd := resp[5]
	defer func() { _, _ = c.rpcLocked(tnfsCmdClose, []byte{fd}) }()

	for off := 0; off < len(data); off += 512 {
		end := off + 512
		if end > len(data) {
			end = len(data)
		}
		chunk := data[off:end]
		wreq := make([]byte, 3+len(chunk))
		wreq[0] = fd
		binary.LittleEndian.PutUint16(wreq[1:3], uint16(len(chunk)))
		copy(wreq[3:], chunk)
		wresp, werr := c.rpcLocked(tnfsCmdWrite, wreq)
		if werr != nil || len(wresp) < 5 || wresp[4] != 0x00 {
			return fmt.Errorf("tnfs write %q failed", clean)
		}
	}
	return nil
}

func (f *TNFSFile) ReadSector(lsn uint32) ([256]byte, byte) {
	var zero [256]byte
	f.client.mu.Lock()
	defer f.client.mu.Unlock()

	if sec, ok := f.cache[lsn]; ok {
		return sec, 0x00
	}
	off := f.dataOffset + uint64(lsn)*256
	if f.size != 0xFFFFFFFF && off >= uint64(f.size) {
		return zero, 211 // DriveWire EOF
	}

	var seekReq [6]byte
	seekReq[0] = f.fd
	seekReq[1] = 0 // SEEK_SET
	binary.LittleEndian.PutUint32(seekReq[2:6], uint32(off))
	sresp, err := f.client.rpcLocked(tnfsCmdLseek, seekReq[:])
	if err != nil || len(sresp) < 5 || sresp[4] != 0x00 {
		return zero, 0xF4
	}

	var readReq [3]byte
	readReq[0] = f.fd
	binary.LittleEndian.PutUint16(readReq[1:3], 256)
	rresp, err := f.client.rpcLocked(tnfsCmdRead, readReq[:])
	if err != nil || len(rresp) < 5 {
		return zero, 0xF4
	}
	if rresp[4] == tnfsErrEOF {
		return zero, 211
	}
	if rresp[4] != 0x00 || len(rresp) < 7 {
		return zero, 0xF4
	}
	got := int(binary.LittleEndian.Uint16(rresp[5:7]))
	if 7+got > len(rresp) {
		got = len(rresp) - 7
	}
	var sec [256]byte
	copy(sec[:], rresp[7:7+got])
	if len(f.cache) >= 256 {
		clear(f.cache)
	}
	f.cache[lsn] = sec
	return sec, 0x00
}

func (f *TNFSFile) WriteSector(lsn uint32, sec [256]byte) byte {
	if !f.writable {
		return 0xF5
	}
	f.client.mu.Lock()
	defer f.client.mu.Unlock()

	off := f.dataOffset + uint64(lsn)*256
	var seekReq [6]byte
	seekReq[0] = f.fd
	seekReq[1] = 0 // SEEK_SET
	binary.LittleEndian.PutUint32(seekReq[2:6], uint32(off))
	sresp, err := f.client.rpcLocked(tnfsCmdLseek, seekReq[:])
	if err != nil || len(sresp) < 5 || sresp[4] != 0x00 {
		return 0xF5
	}

	writeReq := make([]byte, 3+256)
	writeReq[0] = f.fd
	binary.LittleEndian.PutUint16(writeReq[1:3], 256)
	copy(writeReq[3:], sec[:])
	wresp, err := f.client.rpcLocked(tnfsCmdWrite, writeReq)
	if err != nil || len(wresp) < 5 || wresp[4] != 0x00 {
		return 0xF5
	}
	f.cache[lsn] = sec
	if f.size != 0xFFFFFFFF && uint32(off+256) > f.size {
		f.size = uint32(off + 256)
	}
	return 0x00
}

func (f *TNFSFile) Close() {
	f.client.mu.Lock()
	defer f.client.mu.Unlock()
	if f.client.conn != nil {
		_, _ = f.client.rpcLocked(tnfsCmdClose, []byte{f.fd})
	}
}

func indexByteZero(b []byte) int {
	for i, v := range b {
		if v == 0 {
			return i
		}
	}
	return -1
}
