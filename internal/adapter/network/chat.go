package network

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/adler32"
	"hash/crc32"
	"io"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
)

const (
	chatSlots  = 16
	maxVarInt  = 5
	zlibHead   = 2
	zlibTail   = 4
	storedHead = 5 // of a deflate block without compression
	chatExtra  = 3*maxVarInt + zlibHead + storedHead + 2*maxVarInt + zlibTail
)

// chatMessage is a chat packet cut open at the index, which is different for every connection.
type chatMessage struct {
	framed []byte
	id     []byte
	rest   []byte // all that follows the index
	packed []byte // rest as deflate blocks
	sum    uint32 // Adler-32 of rest
}

// chatCache keeps the messages of the last ticks, because each of them goes to many players.
type chatCache [chatSlots]atomic.Pointer[chatMessage]

func (c *chatCache) parse(n *Network, framed []byte) (*chatMessage, error) {
	slot := &c[crc32.ChecksumIEEE(framed)%chatSlots]
	if m := slot.Load(); m != nil && bytes.Equal(m.framed, framed) {
		return m, nil
	}
	m, err := cutChat(framed, n.Login.Threshold, n.frames)
	if err != nil {
		return nil, fmt.Errorf("network: chat: %w", err)
	}
	slot.Store(m)
	return m, nil
}

func cutChat(framed []byte, threshold int, frames *frame.Encoder) (*chatMessage, error) {
	m := &chatMessage{framed: bytes.Clone(framed)}
	r := frame.NewReader(bytes.NewReader(m.framed), frame.MaxPacket)
	r.SetCompression(threshold)
	packet, err := r.Next()
	if err != nil {
		return nil, err
	}
	packet = bytes.Clone(packet)
	if _, err := r.Next(); err != io.EOF {
		return nil, errors.New("more than one packet")
	}
	body := wire.NewReader(packet)
	body.VarInt()
	m.id = packet[:len(packet)-body.Remaining()]
	body.VarInt()
	m.rest = body.Rest()
	if err := body.Err(); err != nil {
		return nil, err
	}
	if len(m.rest) == 0 {
		return nil, wire.ErrTruncated
	}
	if threshold < 0 || len(m.id)+maxVarInt+len(m.rest) < threshold {
		return m, nil
	}
	b, err := frames.Append(nil, m.rest, 0)
	if err != nil {
		return nil, err
	}
	head := wire.NewReader(b)
	head.VarInt()
	head.VarInt()
	stream := head.Rest()
	m.packed, m.sum = stream[zlibHead:len(stream)-zlibTail], binary.BigEndian.Uint32(stream[len(stream)-zlibTail:])
	return m, nil
}

// size is the most that append adds.
func (m *chatMessage) size() int { return max(len(m.rest), len(m.packed)) + chatExtra }

// append adds the frame with the given index. The compressed form stores id and index in a block of their own before the shared ones.
func (m *chatMessage) append(dst []byte, index int32, threshold int) []byte {
	var space [2 * maxVarInt]byte
	head := wire.AppendVarInt(append(space[:0], m.id...), index)
	size := len(head) + len(m.rest)
	if threshold < 0 || size < threshold {
		if threshold < 0 {
			dst = wire.AppendVarInt(dst, int32(size))
		} else {
			dst = append(wire.AppendVarInt(dst, int32(size+1)), 0)
		}
		return append(append(dst, head...), m.rest...)
	}
	total := wire.VarIntSize(int32(size)) + zlibHead + storedHead + len(head) + len(m.packed) + zlibTail
	dst = wire.AppendVarInt(dst, int32(total))
	dst = wire.AppendVarInt(dst, int32(size))
	dst = append(dst, 0x78, 0x01, 0)
	dst = binary.LittleEndian.AppendUint16(dst, uint16(len(head)))
	dst = binary.LittleEndian.AppendUint16(dst, ^uint16(len(head)))
	dst = append(append(dst, head...), m.packed...)
	return binary.BigEndian.AppendUint32(dst, joinedSum(adler32.Checksum(head), m.sum, len(m.rest)))
}

// joinedSum is the Adler-32 of two pieces, of which the second has n bytes.
func joinedSum(first, second uint32, n int) uint32 {
	const base = 65521
	low := (first&0xFFFF + second&0xFFFF + base - 1) % base
	high := (first>>16 + second>>16 + uint32(n%base)*((first&0xFFFF+base-1)%base)%base) % base
	return high<<16 | low
}
