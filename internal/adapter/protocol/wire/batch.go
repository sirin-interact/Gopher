package wire

import "encoding/binary"

// batchMark cannot start a packet, because packet ids are never negative.
const batchMark = "\xff\xff\xff\xff\x0f"

// BeginBatch starts a sequence of packets that travels as one byte slice.
func BeginBatch(b []byte) []byte { return append(b, batchMark...) }

// BeginPart reserves the length of the next packet in a batch and returns its position for EndPart.
func BeginPart(b []byte) ([]byte, int) { return append(b, 0, 0, 0, 0), len(b) }

// EndPart fills in the length of the packet that BeginPart opened. An empty packet disappears.
func EndPart(b []byte, at int) []byte {
	n := len(b) - at - 4
	if n == 0 {
		return b[:at]
	}
	binary.BigEndian.PutUint32(b[at:], uint32(n))
	return b
}

// Packets calls yield for each packet in b, which holds either one packet or a batch.
func Packets(b []byte) func(yield func([]byte) bool) {
	return func(yield func([]byte) bool) {
		if len(b) < len(batchMark) || string(b[:len(batchMark)]) != batchMark {
			if len(b) > 0 {
				yield(b)
			}
			return
		}
		for b = b[len(batchMark):]; len(b) >= 4; {
			n := min(int(binary.BigEndian.Uint32(b)), len(b)-4)
			if !yield(b[4 : 4+n : 4+n]) {
				return
			}
			b = b[4+n:]
		}
	}
}
