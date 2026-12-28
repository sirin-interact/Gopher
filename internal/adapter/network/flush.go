package network

import (
	"fmt"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

const (
	flushGroup = 16       // links whose buffers are in use at the same time
	writePiece = 64 << 10 // a slow client has to take this much within the stall limit
)

// sender is what one worker needs for a flush.
type sender struct {
	batch   crypt.Batch
	links   []*link
	frames  []*buf.Frame
	streams []*crypt.CFB8
	plain   [][]byte
	_       [64]byte
}

// Flush ends the tick of the given links. All of them must come from this network.
func (n *Network) Flush(worker int, links []port.Link) {
	s := &n.senders[worker]
	for len(links) > 0 {
		group := links[:min(len(links), flushGroup)]
		links = links[len(group):]
		s.flush(group)
	}
}

func (s *sender) flush(links []port.Link) {
	for _, p := range links {
		l := p.(*link)
		f := l.collect()
		if f == nil {
			continue
		}
		s.links, s.frames = append(s.links, l), append(s.frames, f)
		if l.encrypt != nil {
			s.streams, s.plain = append(s.streams, l.encrypt), append(s.plain, f.B)
		}
	}
	s.batch.Encrypt(s.streams, s.plain)
	for i, l := range s.links {
		l.write(l.send(s.frames[i]))
	}
	clear(s.links)
	clear(s.frames)
	clear(s.streams)
	clear(s.plain)
	s.links, s.frames, s.streams, s.plain = s.links[:0], s.frames[:0], s.streams[:0], s.plain[:0]
}

// collect ends the tick and returns what the caller has to encrypt and send, if anything.
func (l *link) collect() *buf.Frame {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.backlog() > l.maxBacklog {
		l.drop(because("disconnect.timeout", errSlow))
	}
	if l.phase != open {
		return nil
	}
	if l.tick != nil {
		l.usual = len(l.tick.B)
	}
	return l.gather()
}

func (l *link) gather() *buf.Frame {
	l.ready = joined(joined(l.ready, l.side), l.tick)
	l.side, l.tick = nil, nil
	return l.claim()
}

// claim makes the link busy on behalf of the caller, unless somebody else is at work or there is nothing to do.
func (l *link) claim() *buf.Frame {
	if l.busy || l.ready == nil {
		return nil
	}
	f := l.ready
	l.ready = nil
	if l.tunnel != nil {
		l.hand(f)
		return nil
	}
	l.busy, l.unsent = true, len(f.B)
	return f
}

// hand gives a frame to the tunnel. That never waits, so the link stays locked and nobody can get in between.
func (l *link) hand(f *buf.Frame) {
	err := l.tunnel.Queue(f.B)
	f.Release()
	if err != nil {
		l.drop(fmt.Errorf("network: %w", err))
	} else if l.phase == closing {
		l.finishWriting()
	}
}

// finishWriting follows the last message.
func (l *link) finishWriting() {
	l.flushed = true
	l.conn.CloseWrite()
	if l.lingering {
		l.conn.SetReadDeadline(time.Now().Add(l.lingerTime))
	}
}

// settle ends a write and claims what became ready meanwhile.
func (l *link) settle() *buf.Frame {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.busy, l.unsent = false, 0
	if f := l.claim(); f != nil {
		return f
	}
	if l.phase == closing {
		l.finishWriting()
	}
	return nil
}

// write sends a claimed frame and everything that becomes ready meanwhile.
func (l *link) write(f *buf.Frame) {
	for f != nil {
		if l.encrypt != nil {
			l.encrypt.XORKeyStream(f.B, f.B)
		}
		f = l.send(f)
	}
}

// send hands an encrypted frame to the system without waiting. What does not fit is left to a goroutine.
func (l *link) send(f *buf.Frame) *buf.Frame {
	l.output = f.B
	err := l.raw.Write(l.attempt)
	if err == nil {
		err = l.fault
	}
	l.output = nil
	if err != nil {
		f.Release()
		l.fail(fmt.Errorf("network: %w", err))
		return nil
	}
	if l.sent < len(f.B) {
		go l.catchUp(f, l.sent)
		return nil
	}
	f.Release()
	return l.settle()
}

// catchUp waits for a slow client until nothing is ready any more.
func (l *link) catchUp(f *buf.Frame, sent int) {
	for f != nil {
		for sent < len(f.B) {
			piece := f.B[sent:min(sent+writePiece, len(f.B))]
			l.conn.SetWriteDeadline(time.Now().Add(l.stallLimit))
			// after a timeout nobody knows how much was sent, so there is no second try
			if _, err := l.conn.Write(piece); err != nil {
				f.Release()
				l.fail(fmt.Errorf("network: %w", err))
				return
			}
			sent += len(piece)
			l.progress(len(f.B) - sent)
		}
		f.Release()
		l.conn.SetWriteDeadline(time.Time{})
		if f = l.settle(); f != nil && l.encrypt != nil {
			l.encrypt.XORKeyStream(f.B, f.B)
		}
		sent = 0
	}
}

func (l *link) progress(unsent int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unsent = unsent
}
