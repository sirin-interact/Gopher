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
	"github.com/sirin-interact/gopher/internal/domain/signed"
)

const (
	chatSlots  = 16
	maxVarInt  = 5
	zlibHead   = 2
	zlibTail   = 4
	storedHead = 5 // of a deflate block without compression
	chatExtra  = 3*maxVarInt + zlibHead + storedHead + 2*maxVarInt + zlibTail
	mostSeen   = signed.Width*(1+signed.Size) + 1
)

// chatMessage is a chat packet cut open where it is different for every connection: at the index, and at the signatures that its
// sender has seen.
type chatMessage struct {
	framed []byte
	id     []byte
	proof  []byte // what follows the index of a signed message, up to what the sender has seen
	rest   []byte // all that follows
	packed []byte // rest as deflate blocks
	sum    uint32 // Adler-32 of rest
}

// chatCache keeps the messages of the last ticks, because each of them goes to many players.
type chatCache [chatSlots]atomic.Pointer[chatMessage]

func (c *chatCache) parse(n *Network, framed []byte, proof *signed.Message) (*chatMessage, error) {
	slot := &c[crc32.ChecksumIEEE(framed)%chatSlots]
	if m := slot.Load(); m != nil && bytes.Equal(m.framed, framed) {
		return m, nil
	}
	m, err := cutChat(framed, proof, n.Login.Threshold, n.frames)
	if err != nil {
		return nil, fmt.Errorf("network: chat: %w", err)
	}
	slot.Store(m)
	return m, nil
}

func cutChat(framed []byte, proof *signed.Message, threshold int, frames *frame.Encoder) (*chatMessage, error) {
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
	if proof != nil {
		m.proof = body.Take(proofSize(proof))
		for range body.Count(signed.Width, 1+signed.Size) {
			body.Take(1 + signed.Size)
		}
	}
	m.rest = body.Rest()
	if err := body.Err(); err != nil {
		return nil, err
	}
	if len(m.rest) == 0 {
		return nil, wire.ErrTruncated
	}
	if threshold < 0 || len(m.id)+maxVarInt+len(m.proof)+signed.Width*2+1+len(m.rest) < threshold {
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

// proofSize is how long the sender, the index, the signature, the content and the times are.
func proofSize(m *signed.Message) int {
	return len(m.Sender) + wire.VarIntSize(m.Index) + 1 + signed.Size + wire.VarIntSize(int32(len(m.Content))) + len(m.Content) + 8 + 8
}

// size is the most that append adds.
func (m *chatMessage) size() int {
	return max(len(m.rest), len(m.packed)) + len(m.proof) + mostSeen + chatExtra
}

// append adds the frame with the given index and what the sender has seen. The compressed form stores all that is not shared in a
// block of its own.
func (m *chatMessage) append(dst []byte, index int32, seen []byte, threshold int) []byte {
	var space [1024]byte
	head := append(append(wire.AppendVarInt(append(space[:0], m.id...), index), m.proof...), seen...)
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

// appendSeen writes the list of what the sender of a signed message has seen, with numbers for what the client remembers.
func appendSeen(dst []byte, m *signed.Message, known *signed.Cache) []byte {
	dst = wire.AppendVarInt(dst, int32(len(m.Seen)))
	for _, s := range m.Seen {
		i := known.Find(s)
		if dst = wire.AppendVarInt(dst, int32(i+1)); i < 0 {
			dst = append(dst, s[:]...)
		}
	}
	return dst
}

// joinedSum is the Adler-32 of two pieces, of which the second has n bytes.
func joinedSum(first, second uint32, n int) uint32 {
	const base = 65521
	low := (first&0xFFFF + second&0xFFFF + base - 1) % base
	high := (first>>16 + second>>16 + uint32(n%base)*((first&0xFFFF+base-1)%base)%base) % base
	return high<<16 | low
}
