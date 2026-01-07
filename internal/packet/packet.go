package packet

import (
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"hash/fnv"
	"io"
	mrand "math/rand"
	"time"
)

//
// =======================================================
// Random payload
// =======================================================
//

func FillRandom(b []byte) {
	if _, err := io.ReadFull(rand.Reader, b); err == nil {
		return
	}
	for i := range b {
		b[i] = byte(mrand.Intn(256))
	}
}

//
// =======================================================
// Header (signature + seq + crc)
// =======================================================
//

const HeaderVer uint8 = 1
const flagHasTimestamp uint8 = 1

func HeaderLen(includeTS bool) int {
	if includeTS {
		return 40
	}
	return 32
}

func BuildHeader(dst []byte, magic4 [4]byte, includeTS bool, targetID uint32, workerID uint16, seq uint64, payload []byte) {
	flags := uint8(0)
	if includeTS {
		flags |= flagHasTimestamp
	}
	crc := crc32.ChecksumIEEE(payload)

	copy(dst[0:4], magic4[:])
	dst[4] = HeaderVer
	dst[5] = flags
	binary.LittleEndian.PutUint16(dst[6:8], uint16(len(dst)))

	binary.LittleEndian.PutUint32(dst[8:12], targetID)
	binary.LittleEndian.PutUint16(dst[12:14], workerID)
	binary.LittleEndian.PutUint16(dst[14:16], 0)

	binary.LittleEndian.PutUint64(dst[16:24], seq)

	off := 24
	if includeTS {
		binary.LittleEndian.PutUint64(dst[off:off+8], uint64(time.Now().UnixNano()))
		off += 8
	}
	binary.LittleEndian.PutUint32(dst[off:off+4], uint32(len(payload)))
	off += 4
	binary.LittleEndian.PutUint32(dst[off:off+4], crc)
}

type ParsedHeader struct {
	TargetID    uint32
	WorkerID    uint16
	Seq         uint64
	HasTS       bool
	TimestampNs uint64
	PayloadLen  uint32
	CRC32       uint32
	HeaderSize  int
}

func ParseHeader(buf []byte, magic4 [4]byte) (ParsedHeader, error) {
	var h ParsedHeader
	if len(buf) < 32 {
		return h, errors.New("buffer too small for header")
	}
	if buf[0] != magic4[0] || buf[1] != magic4[1] || buf[2] != magic4[2] || buf[3] != magic4[3] {
		return h, errors.New("bad magic")
	}
	if buf[4] != HeaderVer {
		return h, fmt.Errorf("unsupported header version %d", buf[4])
	}
	flags := buf[5]
	h.HasTS = (flags & flagHasTimestamp) != 0

	hLen := int(binary.LittleEndian.Uint16(buf[6:8]))
	if hLen != 32 && hLen != 40 {
		return h, fmt.Errorf("unexpected header_len %d", hLen)
	}
	if len(buf) < hLen {
		return h, errors.New("buffer smaller than header_len")
	}

	h.HeaderSize = hLen
	h.TargetID = binary.LittleEndian.Uint32(buf[8:12])
	h.WorkerID = binary.LittleEndian.Uint16(buf[12:14])
	h.Seq = binary.LittleEndian.Uint64(buf[16:24])

	off := 24
	if h.HasTS {
		h.TimestampNs = binary.LittleEndian.Uint64(buf[off : off+8])
		off += 8
	}
	h.PayloadLen = binary.LittleEndian.Uint32(buf[off : off+4])
	off += 4
	h.CRC32 = binary.LittleEndian.Uint32(buf[off : off+4])
	return h, nil
}

func MagicTo4(s string) ([4]byte, error) {
	var m [4]byte
	if len(s) != 4 {
		return m, fmt.Errorf("magic must be exactly 4 chars, got %q", s)
	}
	copy(m[:], []byte(s))
	return m, nil
}

func TargetIDFromName(name string) uint32 {
	h := fnv.New32a()
	_, _ = h.Write([]byte(name))
	return h.Sum32()
}
