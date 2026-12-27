package pluginhost

import (
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

const (
	// maxMessage bounds one message put together from fragments.
	maxMessage  = 64 << 20
	keepScratch = 1 << 20
)

// message puts fragments together. Those of one message follow each other without anything in between.
type message struct {
	head ring.Header
	body []byte
	open bool // more fragments must follow
}

// whole reports whether rec is a complete message of its own. Otherwise it belongs into add.
func (m *message) whole(rec ring.Record) bool {
	if m.open {
		return false
	}
	if cap(m.body) > keepScratch {
		m.body = nil
	}
	return rec.Flags&ring.More == 0
}

// add copies a fragment. After the last one, done is true and body holds the message until the next record.
func (m *message) add(rec ring.Record) (done bool, err error) {
	if !m.open {
		m.head, m.body = rec.Header, m.body[:0]
	}
	if rec.Kind != m.head.Kind || rec.Method != m.head.Method || rec.ID != m.head.ID {
		return false, errors.New("fragments of two messages are mixed")
	}
	if len(m.body)+len(rec.Payload) > maxMessage {
		return false, fmt.Errorf("message exceeds %d bytes", maxMessage)
	}
	m.body = append(m.body, rec.Payload...)
	m.open = rec.Flags&ring.More != 0
	return !m.open, nil
}
