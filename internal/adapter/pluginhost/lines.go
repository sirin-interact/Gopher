package pluginhost

import (
	"encoding/binary"
	"sync"
	"time"
)

const (
	mostUnread = 8 << 20 // bytes of the log that the host has not read yet
	lastWords  = 5 * time.Second
)

// Order is what the host says about the log of the server.
type Order struct {
	Verdict bool   // about one line
	Number  uint64 // of the line
	Keep    bool

	Listening bool // without a verdict: whether the plugins want to see every line before it is written
}

// letters collects lines for the standard input of the host. Their form is the length of the rest, the number, the level, the
// lengths of thread and name, then thread, name and text.
type letters struct {
	mu      sync.Mutex
	pending []byte
	last    bool
	wake    chan struct{}
}

func (l *letters) add(number uint64, level uint8, thread, name, text string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.last || len(l.pending) >= mostUnread {
		return false
	}
	thread, name = thread[:min(len(thread), 1<<10)], name[:min(len(name), 1<<10)]
	b := binary.BigEndian.AppendUint32(l.pending, uint32(8+1+2+2+len(thread)+len(name)+len(text)))
	b = append(binary.BigEndian.AppendUint64(b, number), level)
	b = binary.BigEndian.AppendUint16(b, uint16(len(thread)))
	b = binary.BigEndian.AppendUint16(b, uint16(len(name)))
	l.pending = append(append(append(b, thread...), name...), text...)
	l.signal()
	return true
}

func (l *letters) signal() {
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// finish makes deliver end the input of the host after what is waiting.
func (l *letters) finish() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.last = true
	l.signal()
}

func (s *session) deliver() {
	var batch []byte
	for {
		select {
		case <-s.letters.wake:
		case <-s.child.Done():
			return
		}
		s.letters.mu.Lock()
		batch, s.letters.pending = s.letters.pending, batch[:0]
		last := s.letters.last
		s.letters.mu.Unlock()
		if len(batch) > 0 {
			if _, err := s.child.Write(batch); err != nil {
				return
			}
		}
		if last {
			if err := s.child.CloseInput(); err != nil {
				s.log.Warn("the plugin host was not asked to end", "error", err)
			}
			return
		}
	}
}

// Tell shows the plugins a line of the log and never waits. It returns false when nobody will answer. Any goroutine may call it.
func (h *Host) Tell(number uint64, level uint8, thread, name, text string) bool {
	s := h.current.Load()
	return s != nil && s.err() == nil && s.letters.add(number, level, thread, name, text)
}

// farewell says that nobody answers any more, after the last answers have come.
func (h *Host) farewell(s *session) {
	<-s.ended
	select {
	case <-s.child.Done():
	case <-time.After(lastWords):
	}
	h.o.Orders(Order{})
}
