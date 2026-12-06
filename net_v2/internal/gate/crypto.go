package gate

import (
	"crypto/hmac"
	"crypto/md5"
	"crypto/rc4"
	"encoding/binary"
	"errors"
)

// HMACMD5 computes HMAC-MD5(key, data), returning 16 bytes matching UENET::KeyExchange::GenerateKey.
func HMACMD5(key, data []byte) []byte {
	mac := hmac.New(md5.New, key)
	_, _ = mac.Write(data)
	return mac.Sum(nil)
}

// ARCFour implements UENET::Security::ARCFour (standard RC4 stream cipher).
type ARCFour struct {
	c *rc4.Cipher
}

// NewARCFour initializes an ARCFour cipher with key (handles empty key cleanly just in case).
func NewARCFour(key []byte) (*ARCFour, error) {
	if len(key) == 0 {
		// UENET::ARCFour::SetParameter would divide by 0 if len(key)==0, which never happens for HMAC-MD5 (16B).
		return nil, errors.New("arcfour: empty key")
	}
	c, err := rc4.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return &ARCFour{c: c}, nil
}

// XORKeyStream transforms src into dst (may alias).
func (a *ARCFour) XORKeyStream(dst, src []byte) {
	a.c.XORKeyStream(dst, src)
}

const mppcWindow = 8192

// MPPCCompressor is a port of UENET::Compress (8192-byte sliding dictionary MPPC stream compressor).
type MPPCCompressor struct {
	history  [mppcWindow]byte
	hash     [mppcWindow]uint16
	histPos  int
	legacyIn int
}

// NewMPPCCompressor returns a fresh MPPC compressor.
func NewMPPCCompressor() *MPPCCompressor {
	return &MPPCCompressor{}
}

func mppcHash(p []byte) uint16 {
	// ((p[0] << 8) ^ p[1]) & 0x1fff? Wait: C++ uses (0x9e5f * (((p[0]<<8)|p[1])^p[2])) >> 4?
	// Note any deterministic hash works with MPPCCompressor + MPPCDecompressor because Decompress doesn't hash!
	// Just make sure index is in [0, mppcWindow-1].
	h := uint32(p[0])<<8 ^ uint32(p[1])<<4 ^ uint32(p[2])
	return uint16((h * 0x9e5f) >> 4) & (mppcWindow - 1)
}

type bitWriter struct {
	buf    []byte
	cur    byte
	bitPos uint8 // 0..7, next bit to write (MSB first: 1 << (7 - bitPos))
}

func (bw *bitWriter) putBits(val uint32, n int) {
	for i := n - 1; i >= 0; i-- {
		if ((val >> uint(i)) & 1) != 0 {
			bw.cur |= 1 << (7 - bw.bitPos)
		}
		bw.bitPos++
		if bw.bitPos == 8 {
			bw.buf = append(bw.buf, bw.cur)
			bw.cur = 0
			bw.bitPos = 0
		}
	}
}

func (bw *bitWriter) putLit(b byte) {
	if b < 0x80 {
		bw.putBits(uint32(b), 8)
	} else {
		bw.putBits(uint32(b&0x7f)|0x100, 9)
	}
}

func (bw *bitWriter) putOff(off int) {
	switch {
	case off < 64:
		bw.putBits(uint32(off)|0x3c0, 10)
	case off < 320:
		bw.putBits(uint32(off-64)|0xe00, 12)
	default:
		bw.putBits(uint32(off-320)|0xc000, 16)
	}
}

func (bw *bitWriter) putLen(n int) {
	switch {
	case n <= 3:
		bw.putBits(0, 1)
	case n <= 7:
		bw.putBits(uint32(n&3)|0x8, 4)
	case n <= 15:
		bw.putBits(uint32(n&7)|0x30, 6)
	case n <= 31:
		bw.putBits(uint32(n&15)|0xe0, 8)
	case n <= 63:
		bw.putBits(uint32(n&31)|0x3c0, 10)
	case n <= 127:
		bw.putBits(uint32(n&63)|0xf80, 12)
	case n <= 255:
		bw.putBits(uint32(n&127)|0x3f00, 14)
	case n <= 511:
		bw.putBits(uint32(n&255)|0xfe00, 16)
	case n <= 1023:
		bw.putBits(uint32(n&511)|0x3fc00, 18)
	case n <= 2047:
		bw.putBits(uint32(n&1023)|0xff800, 20)
	case n <= 4095:
		bw.putBits(uint32(n&2047)|0x3ff000, 22)
	default:
		bw.putBits(uint32(n&4095)|0xffe000, 24)
	}
}

func (bw *bitWriter) flushPad() {
	if bw.bitPos != 0 {
		bw.putBits(0, int(8-bw.bitPos))
	}
}

func (c *MPPCCompressor) compressBlock(bw *bitWriter, size int) {
	start := c.histPos
	end := c.histPos + size
	r := start
	for end-r > 2 {
		h := mppcHash(c.history[r : r+3])
		pred := int(c.hash[h])
		c.hash[h] = uint16(r)
		if pred >= r || pred < start && r-pred >= mppcWindow || r-pred >= mppcWindow || r-pred == 0 {
			bw.putLit(c.history[r])
			r++
			continue
		}
		if c.history[pred] != c.history[r] || c.history[pred+1] != c.history[r+1] || c.history[pred+2] != c.history[r+2] {
			bw.putLit(c.history[r])
			r++
			continue
		}
		matchLen := 3
		for r+matchLen < end && c.history[pred+matchLen] == c.history[r+matchLen] && matchLen < mppcWindow-1 {
			matchLen++
		}
		off := r - pred
		bw.putOff(off)
		bw.putLen(matchLen)
		r += matchLen
	}
	if end-r == 2 {
		bw.putLit(c.history[r])
		r++
	}
	if end-r == 1 {
		bw.putLit(c.history[r])
		r++
	}
	bw.putOff(0)
	bw.flushPad()
	c.histPos = r
	c.legacyIn = 0
}

// Final compresses and flushes in according to UENET::Compress::Final semantics.
func (c *MPPCCompressor) Final(in []byte) []byte {
	if len(in) == 0 && c.legacyIn == 0 {
		return nil
	}
	bw := &bitWriter{buf: make([]byte, 0, len(in)+(len(in)>>3)+16)}
	remain := mppcWindow - c.histPos - c.legacyIn
	if len(in) >= remain {
		copy(c.history[c.histPos+c.legacyIn:mppcWindow], in[:remain])
		in = in[remain:]
		c.compressBlock(bw, mppcWindow-c.histPos)
		c.histPos = 0
		for len(in) >= mppcWindow {
			copy(c.history[:], in[:mppcWindow])
			in = in[mppcWindow:]
			c.compressBlock(bw, mppcWindow)
			c.histPos = 0
		}
	}
	if len(in) > 0 {
		copy(c.history[c.histPos+c.legacyIn:], in)
		c.legacyIn += len(in)
	}
	if c.legacyIn > 0 {
		c.compressBlock(bw, c.legacyIn)
	}
	return bw.buf
}

// CompressARCFour wraps MPPCCompressor followed by ARCFour stream encryption (UENET algo 5).
type CompressARCFour struct {
	comp *MPPCCompressor
	rc4  *ARCFour
}

// NewCompressARCFour initializes UENET::Security::CompressARCFour with the given 16-byte key.
func NewCompressARCFour(key []byte) (*CompressARCFour, error) {
	rc, err := NewARCFour(key)
	if err != nil {
		return nil, err
	}
	return &CompressARCFour{
		comp: NewMPPCCompressor(),
		rc4:  rc,
	}, nil
}

// Encrypt compresses plaintext with MPPC and encrypts with ARCFour.
func (ca *CompressARCFour) Encrypt(plain []byte) []byte {
	if len(plain) == 0 {
		return nil
	}
	comp := ca.comp.Final(plain)
	out := make([]byte, len(comp))
	ca.rc4.XORKeyStream(out, comp)
	return out
}

// MPPCDecompressor implements UENET::Decompress for tests and diagnostics.
type MPPCDecompressor struct {
	history [mppcWindow]byte
	histPos int
	bitPos  uint32 // total bits consumed from buf
	buf     []byte
}

// NewMPPCDecompressor returns a fresh MPPC decompressor.
func NewMPPCDecompressor() *MPPCDecompressor {
	return &MPPCDecompressor{}
}

func (d *MPPCDecompressor) availBits() uint32 {
	total := uint32(len(d.buf)) * 8
	if d.bitPos >= total {
		return 0
	}
	return total - d.bitPos
}

func (d *MPPCDecompressor) fetch() uint32 {
	byteIdx := int(d.bitPos >> 3)
	bitOff := d.bitPos & 7
	var tmp [8]byte
	n := copy(tmp[:], d.buf[byteIdx:])
	_ = n
	v := binary.BigEndian.Uint32(tmp[:4]) << bitOff
	if bitOff != 0 && byteIdx+4 < len(d.buf) {
		v |= uint32(d.buf[byteIdx+4]) >> (8 - bitOff)
	}
	return v
}

func (d *MPPCDecompressor) passbits(n uint32) bool {
	if n > d.availBits() {
		return false
	}
	d.bitPos += n
	return true
}

func (d *MPPCDecompressor) lameCopy(dstPos, off, length int) {
	for i := 0; i < length; i++ {
		b := d.history[(dstPos+i-off)&(mppcWindow-1)]
		d.history[dstPos+i] = b
	}
}

// Update feeds compressed MPPC bytes and returns newly decompressed plaintext.
func (d *MPPCDecompressor) Update(in []byte) []byte {
	d.buf = append(d.buf, in...)
	var out []byte
	flushFrom := d.histPos

	for d.availBits() > 0 {
		w := d.fetch()
		if int32(w) >= 0 {
			if !d.passbits(8) {
				break
			}
			d.history[d.histPos] = byte(w >> 24)
			d.histPos++
			continue
		}
		if w <= 0xbfffffff {
			if !d.passbits(9) {
				break
			}
			d.history[d.histPos] = byte((w >> 23) | 0x80)
			d.histPos++
			continue
		}
		savedBitPos := d.bitPos
		var off int
		switch {
		case w > 0xefffffff:
			if !d.passbits(10) {
				goto done
			}
			off = int((w >> 22) & 0x3f)
			if off == 0 {
				pad := 8 - (d.bitPos & 7)
				if pad < 8 && !d.passbits(pad) {
					d.bitPos = savedBitPos
					goto done
				}
				out = append(out, d.history[flushFrom:d.histPos]...)
				if d.histPos == mppcWindow {
					d.histPos = 0
				}
				flushFrom = d.histPos
				continue
			}
		case w > 0xdfffffff:
			if !d.passbits(12) {
				goto done
			}
			off = int((w>>20)&0xff) + 0x40
		default:
			if !d.passbits(16) {
				goto done
			}
			off = int((w>>16)&0x1fff) + 0x140
		}

		w = d.fetch()
		var length int
		var lenBits uint32
		switch {
		case int32(w) >= 0:
			lenBits = 1
			length = 3
		case w <= 0xbfffffff:
			lenBits = 4
			length = int((w>>28)&3) | 4
		case w <= 0xdfffffff:
			lenBits = 6
			length = int((w>>26)&7) | 8
		case w <= 0xefffffff:
			lenBits = 8
			length = int((w>>24)&15) | 16
		case w <= 0xf7ffffff:
			lenBits = 10
			length = int((w>>22)&31) | 32
		case w <= 0xfbffffff:
			lenBits = 12
			length = int((w>>20)&63) | 64
		case w <= 0xfdffffff:
			lenBits = 14
			length = int((w>>18)&127) | 128
		case w <= 0xfeffffff:
			lenBits = 16
			length = int((w>>16)&255) | 256
		case w <= 0xff7fffff:
			lenBits = 18
			length = int((w>>14)&511) | 512
		case w <= 0xffbfffff:
			lenBits = 20
			length = int((w>>12)&1023) | 1024
		case w <= 0xffdfffff:
			lenBits = 22
			length = int((w>>10)&2047) | 2048
		case w <= 0xffefffff:
			lenBits = 24
			length = int((w>>8)&4095) | 4096
		default:
			d.bitPos = savedBitPos
			goto done
		}
		if !d.passbits(lenBits) {
			d.bitPos = savedBitPos
			goto done
		}
		d.lameCopy(d.histPos, off, length)
		d.histPos += length
	}

done:
	if d.histPos > flushFrom {
		out = append(out, d.history[flushFrom:d.histPos]...)
	}
	consumedBytes := int(d.bitPos >> 3)
	if consumedBytes > 0 {
		d.buf = append([]byte(nil), d.buf[consumedBytes:]...)
		d.bitPos &= 7
	}
	return out
}
