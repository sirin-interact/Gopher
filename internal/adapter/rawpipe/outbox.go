package rawpipe

import (
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
)

const (
	maxQueued  = 32 << 20
	recordHead = 5
)

var errSlow = errors.New("rawpipe: too much data queued")

type recordKind uint8

const (
	wholeFrames recordKind = iota // as they are
	plainPacket                   // still needs a frame
	setThreshold
	startCipher
	closeWrite
	closeSocket

	// never written, they tell the reading side how far the plugins are
	packetPassed
	bytesPassed
	inputEnd
	trailEnd
)

// outbox is what the client still has to get. One goroutine frames, encrypts and writes it.
type outbox struct {
	c       *Conn
	mu      sync.Mutex
	changed sync.Cond
	queue   []byte // records: kind, length, content
	unsent  int
	failure error
	leaving bool
	cipher  *crypt.CFB8
}

func (o *outbox) init(c *Conn) {
	o.c = c
	o.changed.L = &o.mu
}

func (o *outbox) add(kind recordKind, body []byte) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.failure != nil {
		return
	}
	if len(o.queue)+o.unsent+len(body) > maxQueued {
		o.failure = errSlow
		o.changed.Signal()
		return
	}
	o.queue = append(o.queue, byte(kind))
	o.queue = binary.LittleEndian.AppendUint32(o.queue, uint32(len(body)))
	o.queue = append(o.queue, body...)
	o.changed.Signal()
}

func (o *outbox) setCipher(cipher *crypt.CFB8) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.cipher = cipher
}

func (o *outbox) err() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.failure
}

func (o *outbox) pending() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.queue) + o.unsent
}

func (o *outbox) fail(err error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.failure == nil {
		o.failure = err
	}
	o.queue = nil
	o.changed.Signal()
}

// hurry limits the time for what is left.
func (o *outbox) hurry() {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.leaving = true
	o.c.tcp.SetWriteDeadline(time.Now().Add(closeLimit))
}

// take waits for records and exchanges them for an empty buffer.
func (o *outbox) take(empty []byte) ([]byte, *crypt.CFB8, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.unsent = 0
	for len(o.queue) == 0 && o.failure == nil {
		o.changed.Wait()
	}
	if o.failure != nil {
		return nil, nil, o.failure
	}
	full := o.queue
	o.queue, o.unsent = empty, len(full)
	if !o.leaving {
		o.c.tcp.SetWriteDeadline(time.Now().Add(stallLimit))
	}
	return full, o.cipher, nil
}

func (o *outbox) run() {
	w := writer{c: o.c, threshold: -1}
	var used []byte
	for {
		records, cipher, err := o.take(used)
		if err == nil {
			w.cipher = cipher
			err = w.write(records)
		}
		if err != nil {
			o.c.finished(err)
			return
		}
		if used = records[:0]; cap(used) > keepBuffer {
			used = nil
		}
	}
}

// writer turns records into what goes over the wire.
type writer struct {
	c         *Conn
	threshold int
	cipher    *crypt.CFB8
	secret    bool
	b         []byte
	clear     int // where the part of b begins that is not encrypted yet
}

func (w *writer) write(records []byte) error {
	w.b, w.clear = w.b[:0], 0
	for len(records) > 0 {
		kind, size := recordKind(records[0]), binary.LittleEndian.Uint32(records[1:])
		body := records[recordHead : recordHead+size]
		records = records[recordHead+size:]
		switch kind {
		case wholeFrames:
			w.b = append(w.b, body...)
		case plainPacket:
			framed, err := w.c.hub.frames.Append(w.b, body, w.threshold)
			if err != nil {
				return fmt.Errorf("rawpipe: %w", err)
			}
			w.b = framed
		case setThreshold:
			w.threshold = int(int32(binary.LittleEndian.Uint32(body)))
		case startCipher:
			w.secret, w.clear = true, len(w.b)
		case closeWrite:
			if err := w.flush(); err != nil {
				return err
			}
			w.c.tcp.CloseWrite()
		case closeSocket:
			if err := w.flush(); err != nil {
				return err
			}
			return net.ErrClosed
		}
	}
	return w.flush()
}

func (w *writer) flush() error {
	if len(w.b) == 0 {
		return nil
	}
	if w.secret {
		w.cipher.XORKeyStream(w.b[w.clear:], w.b[w.clear:])
	}
	_, err := w.c.tcp.Write(w.b)
	if w.b, w.clear = w.b[:0], 0; cap(w.b) > keepBuffer {
		w.b = nil
	}
	if err != nil {
		return fmt.Errorf("rawpipe: %w", err)
	}
	return nil
}
