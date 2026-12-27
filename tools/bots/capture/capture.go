// Package capture stores the packets of a connection in a file, for programs that look at them later.
package capture

import (
	"bufio"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
)

// A capture starts with the magic number and the protocol. Every packet follows as a byte for state and direction, its length and
// its bytes, id included. All numbers are big endian.
const (
	magic       = 0x47435031 // "GCP1"
	clientbound = 0x80
	maxPacket   = 1 << 23
)

// States are the possible values of Packet.State.
var States = [...]string{"handshake", "status", "login", "configuration", "play"}

type Packet struct {
	State       string
	Clientbound bool
	Data        []byte
}

// Writer is safe for concurrent use.
type Writer struct {
	mu   sync.Mutex
	file *os.File
	out  *bufio.Writer
	err  error
}

// Create starts a capture of a connection with the given protocol.
func Create(path string, protocol int32) (*Writer, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("capture: %w", err)
	}
	w := &Writer{file: f, out: bufio.NewWriter(f)}
	var head [8]byte
	binary.BigEndian.PutUint32(head[:], magic)
	binary.BigEndian.PutUint32(head[4:], uint32(protocol))
	_, w.err = w.out.Write(head[:])
	return w, nil
}

// Record adds a packet. An error shows up in Close.
func (w *Writer) Record(state string, toClient bool, packet []byte) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.err != nil {
		return
	}
	i := slices.Index(States[:], state)
	if i < 0 {
		w.err = fmt.Errorf("no state %q", state)
		return
	}
	head := [5]byte{byte(i)}
	if toClient {
		head[0] |= clientbound
	}
	binary.BigEndian.PutUint32(head[1:], uint32(len(packet)))
	if _, w.err = w.out.Write(head[:]); w.err == nil {
		_, w.err = w.out.Write(packet)
	}
}

func (w *Writer) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if err := errors.Join(w.err, w.out.Flush(), w.file.Close()); err != nil {
		return fmt.Errorf("capture: %w", err)
	}
	return nil
}

// Read returns the protocol and all packets of a capture.
func Read(path string) (protocol int32, packets []Packet, err error) {
	f, err := os.Open(path)
	if err != nil {
		return 0, nil, fmt.Errorf("capture: %w", err)
	}
	defer f.Close()
	in := bufio.NewReader(f)
	var start [8]byte
	if _, err := io.ReadFull(in, start[:]); err != nil || binary.BigEndian.Uint32(start[:]) != magic {
		return 0, nil, fmt.Errorf("capture: %s is not a capture", path)
	}
	protocol = int32(binary.BigEndian.Uint32(start[4:]))
	for {
		var head [5]byte
		if _, err := io.ReadFull(in, head[:]); err == io.EOF {
			return protocol, packets, nil
		} else if err != nil {
			return 0, nil, fmt.Errorf("capture: %s: %w", path, err)
		}
		state, size := int(head[0]&^clientbound), binary.BigEndian.Uint32(head[1:])
		if state >= len(States) || size > maxPacket {
			return 0, nil, fmt.Errorf("capture: %s: damaged after %d packets", path, len(packets))
		}
		p := Packet{States[state], head[0]&clientbound != 0, make([]byte, size)}
		if _, err := io.ReadFull(in, p.Data); err != nil {
			return 0, nil, fmt.Errorf("capture: %s: %w", path, err)
		}
		packets = append(packets, p)
	}
}
