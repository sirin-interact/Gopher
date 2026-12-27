package anvil

import (
	"bytes"
	"encoding/binary"
	"errors"
	"math/bits"
	"slices"
)

// The stream format of lz4-java: blocks behind a head of magic, token, both lengths and a checksum, then an empty block.
const (
	lz4Magic  = "LZ4Block"
	lz4Head   = len(lz4Magic) + 13
	lz4Block  = 64 << 10
	lz4Stored = 0x10
	lz4Packed = 0x20
	lz4Size   = 6 // log2 of the block size minus 10
	lz4Seed   = 0x9747B28C
)

var errLZ4 = errors.New("malformed lz4 data")

func appendLZ4Head(dst []byte, method byte, packed, size int, sum uint32) []byte {
	dst = append(append(dst, lz4Magic...), method|lz4Size)
	dst = binary.LittleEndian.AppendUint32(dst, uint32(packed))
	dst = binary.LittleEndian.AppendUint32(dst, uint32(size))
	return binary.LittleEndian.AppendUint32(dst, sum)
}

func lz4Sum(b []byte) uint32 { return xxh32(b, lz4Seed) & 0x0FFFFFFF }

func appendLZ4(dst, raw []byte) []byte {
	for len(raw) > 0 {
		block := raw[:min(len(raw), lz4Block)]
		raw = raw[len(block):]
		at := len(dst)
		dst = appendLZ4Head(dst, lz4Packed, 0, len(block), lz4Sum(block))
		dst = packLZ4(dst, block)
		if packed := len(dst) - at - lz4Head; packed < len(block) {
			binary.LittleEndian.PutUint32(dst[at+len(lz4Magic)+1:], uint32(packed))
			continue
		}
		dst = appendLZ4Head(dst[:at], lz4Stored, len(block), len(block), lz4Sum(block))
		dst = append(dst, block...)
	}
	return appendLZ4Head(dst, lz4Stored, 0, 0, 0)
}

func readLZ4(dst, src []byte) ([]byte, error) {
	for {
		if len(src) < lz4Head || !bytes.HasPrefix(src, []byte(lz4Magic)) {
			return dst, errLZ4
		}
		method := src[len(lz4Magic)] & 0xF0
		packed := binary.LittleEndian.Uint32(src[len(lz4Magic)+1:])
		size := binary.LittleEndian.Uint32(src[len(lz4Magic)+5:])
		sum := binary.LittleEndian.Uint32(src[len(lz4Magic)+9:])
		src = src[lz4Head:]
		if size == 0 {
			return dst, nil
		}
		if uint64(packed) > uint64(len(src)) || size > largest || len(dst)+int(size) > largest {
			return dst, errLZ4
		}
		at := len(dst)
		switch {
		case method == lz4Stored && packed == size:
			dst = append(dst, src[:packed]...)
		case method == lz4Packed && uint64(size) <= uint64(packed)*255:
			var err error
			if dst, err = unpackLZ4(dst, src[:packed], int(size)); err != nil {
				return dst, err
			}
		default:
			return dst, errLZ4
		}
		if lz4Sum(dst[at:]) != sum {
			return dst, errLZ4
		}
		src = src[packed:]
	}
}

// unpackLZ4 appends exactly size bytes.
func unpackLZ4(dst, src []byte, size int) ([]byte, error) {
	start := len(dst)
	dst = slices.Grow(dst, size)
	end := start + size
	length := func(n int) (int, bool) {
		if n < 15 {
			return n, true
		}
		for len(src) > 0 && n <= size {
			b := src[0]
			src = src[1:]
			if n += int(b); b != 255 {
				return n, true
			}
		}
		return 0, false
	}
	for len(src) > 0 {
		token := src[0]
		src = src[1:]
		n, ok := length(int(token >> 4))
		if !ok || n > len(src) || n > end-len(dst) {
			return dst, errLZ4
		}
		dst = append(dst, src[:n]...)
		if src = src[n:]; len(src) == 0 {
			break
		}
		if len(src) < 2 {
			return dst, errLZ4
		}
		back := int(binary.LittleEndian.Uint16(src))
		src = src[2:]
		n, ok = length(int(token & 15))
		n += 4
		if !ok || back == 0 || back > len(dst)-start || n > end-len(dst) {
			return dst, errLZ4
		}
		for from := len(dst) - back; n > 0; {
			part := min(n, len(dst)-from) // the match may overlap what it produces
			dst = append(dst, dst[from:from+part]...)
			n -= part
		}
	}
	if len(dst) != end {
		return dst, errLZ4
	}
	return dst, nil
}

// packLZ4 appends src, at most 64 KiB, as one block. It looks at one earlier place for each four bytes.
func packLZ4(dst, src []byte) []byte {
	const (
		hashBits = 13
		noMatch  = 12 // a match may not start in the last bytes
		tail     = 5  // which are always literal
	)
	var seen [1 << hashBits]uint16
	anchor := 0
	for at, misses := 1, 0; at < len(src)-noMatch; {
		word := binary.LittleEndian.Uint32(src[at:])
		slot := &seen[word*0x9E3779B1>>(32-hashBits)]
		from := int(*slot)
		*slot = uint16(at)
		if from >= at || binary.LittleEndian.Uint32(src[from:]) != word {
			misses++
			at += 1 + misses>>6
			continue
		}
		misses = 0
		n := 4 + commonPrefix(src[from+4:], src[at+4:len(src)-tail])
		dst = appendSequence(dst, src[anchor:at], at-from, n)
		at += n
		anchor = at
	}
	return appendSequence(dst, src[anchor:], 0, 0)
}

// commonPrefix needs a to be at least as long as b.
func commonPrefix(a, b []byte) (n int) {
	for ; len(b)-n >= 8; n += 8 {
		if x := binary.LittleEndian.Uint64(a[n:]) ^ binary.LittleEndian.Uint64(b[n:]); x != 0 {
			return n + bits.TrailingZeros64(x)/8
		}
	}
	for n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// appendSequence writes literals and a match, or only literals when match is 0.
func appendSequence(dst, literals []byte, back, match int) []byte {
	token := byte(min(len(literals), 15)) << 4
	if match > 0 {
		token |= byte(min(match-4, 15))
	}
	dst = appendLength(append(dst, token), len(literals))
	dst = append(dst, literals...)
	if match == 0 {
		return dst
	}
	dst = binary.LittleEndian.AppendUint16(dst, uint16(back))
	return appendLength(dst, match-4)
}

func appendLength(dst []byte, n int) []byte {
	if n < 15 {
		return dst
	}
	for n -= 15; n >= 255; n -= 255 {
		dst = append(dst, 255)
	}
	return append(dst, byte(n))
}

const (
	prime1 = 0x9E3779B1
	prime2 = 0x85EBCA77
	prime3 = 0xC2B2AE3D
	prime4 = 0x27D4EB2F
	prime5 = 0x165667B1
)

// xxh32 is the 32 bit xxHash.
func xxh32(b []byte, seed uint32) uint32 {
	h := seed + prime5
	size := uint32(len(b))
	if len(b) >= 16 {
		v := [4]uint32{seed + prime1, seed + prime2, seed, seed}
		v[0] += prime2
		v[3] -= prime1
		for ; len(b) >= 16; b = b[16:] {
			for i := range v {
				v[i] = bits.RotateLeft32(v[i]+binary.LittleEndian.Uint32(b[4*i:])*prime2, 13) * prime1
			}
		}
		h = bits.RotateLeft32(v[0], 1) + bits.RotateLeft32(v[1], 7) + bits.RotateLeft32(v[2], 12) + bits.RotateLeft32(v[3], 18)
	}
	h += size
	for ; len(b) >= 4; b = b[4:] {
		h = bits.RotateLeft32(h+binary.LittleEndian.Uint32(b)*prime3, 17) * prime4
	}
	for _, c := range b {
		h = bits.RotateLeft32(h+uint32(c)*prime5, 11) * prime1
	}
	h = (h ^ h>>15) * prime2
	h = (h ^ h>>13) * prime3
	return h ^ h>>16
}
