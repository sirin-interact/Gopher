package network

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

const (
	flushGroup  = crypt.MaxLanes
	encryptStep = 4 << 10  // maximum bytes per lane before refilling
	minStep     = 256      // avoid a new batch for every tiny difference in length
	writePiece  = 64 << 10 // a slow client has to take this much within the stall limit
)

// Flush ends the tick of the given links. With writers, all workers contribute
// to one queue. A call need not have enough encrypted links to fill a batch.
func (n *Network) Flush(worker int, links []port.Link) {
	var q claims
	for _, p := range links {
		l := p.(*link)
		if l.collect() {
			q.push(l)
		}
	}
	if q.first == nil {
		return
	}
	if n.Writers == 0 {
		s := &n.senders[worker]
		for s.fill(&q) {
			q.add(s.write())
		}
		return
	}
	n.mail.mu.Lock()
	n.mail.collected.add(q)
	n.mail.mu.Unlock()
}

// Dispatch starts sending what Flush has collected.
func (n *Network) Dispatch() { n.mail.dispatch(n.Writers) }

// Only a claimed link can be on a list, and only on one at a time.
type claims struct {
	first, last *link
	waiting     int
}

func (q *claims) push(l *link) { q.add(claims{l, l, 1}) }

func (q *claims) add(more claims) {
	if more.first == nil {
		return
	}
	if q.last == nil {
		q.first = more.first
	} else {
		q.last.next = more.first
	}
	q.last = more.last
	q.waiting += more.waiting
}

type mail struct {
	mu        sync.Mutex
	collected claims // the current publish phase, even while an older one is draining
	ready     claims
	empty     *sender
	writers   int    // goroutines, which end when there is nothing left
	deliver   func() // the method, kept because it would be allocated for every goroutine
}

func (m *mail) dispatch(most int) {
	if most == 0 {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.ready.add(m.collected)
	m.collected = claims{}
	for range min(most-m.writers, (m.ready.waiting+flushGroup-1)/flushGroup) {
		m.writers++
		go m.deliver()
	}
}

func (m *mail) work() {
	m.mu.Lock()
	s := m.empty
	if s == nil {
		s = &sender{}
	} else {
		m.empty, s.next = s.next, nil
	}
	for s.fill(&m.ready) {
		m.mu.Unlock()
		next := s.write()
		m.mu.Lock()
		m.ready.add(next)
	}
	s.next, m.empty = m.empty, s
	m.writers--
	m.mu.Unlock()
}

// Each writer has one sender. A lane stays with its stream until the whole
// tick is encrypted into one private output.
type sender struct {
	batch    crypt.Batch
	lanes    [2 * flushGroup]lane // leave room for plain writes in arrival order
	count    int
	streams  [flushGroup]*crypt.CFB8
	dst, src [flushGroup][]byte
	next     *sender
}

type lane struct {
	link         *link
	out          *buf.Frame
	part, offset int
}

// fill replaces finished lanes from the head, across workers and Flush calls.
// On return from write only unfinished encrypted links are left.
func (s *sender) fill(q *claims) bool {
	encrypted := s.count
	for q.first != nil && encrypted < flushGroup && s.count < len(s.lanes) {
		l := q.first
		q.first, l.next = l.next, nil
		if q.first == nil {
			q.last = nil
		}
		q.waiting--
		s.lanes[s.count].link = l
		s.count++
		if l.encrypt != nil {
			encrypted++
		}
	}
	return s.count != 0
}

func (a *lane) source() []byte {
	b := &a.link.sending
	f := b.tail
	if a.part < len(b.parts) {
		f = b.parts[a.part]
	}
	return f.B[a.offset:]
}

// step reads one contiguous piece without flattening the plaintext.
func (a *lane) step(limit int) (dst, src []byte) {
	src = a.source()
	if len(src) > limit {
		src = src[:limit]
		a.offset += limit
	} else {
		a.part++
		a.offset = 0
	}
	start := len(a.out.B)
	a.out.B = a.out.B[:start+len(src)]
	return a.out.B[start:], src
}

// Stop near the end of the shortest piece so a lone long stream does not
// finish in the scalar path while other connections wait for a lane.
func (s *sender) encrypt(active []lane) {
	step := encryptStep
	for i := range active {
		a := &active[i]
		if a.link.encrypt != nil {
			step = min(step, len(a.source()))
		}
	}
	step = (step + minStep - 1) &^ (minStep - 1)
	n := 0
	for i := range active {
		a := &active[i]
		if a.link.encrypt != nil {
			s.streams[n] = a.link.encrypt
			s.dst[n], s.src[n] = a.step(step)
			n++
		}
	}
	s.batch.Encrypt(s.streams[:n], s.dst[:n], s.src[:n])
	clear(s.streams[:n])
	clear(s.dst[:n])
	clear(s.src[:n])
}

// Give each finished link one send. Any successor rejoins the tail, behind
// the links already waiting. Never hold the mail lock during encryption or I/O.
func (s *sender) write() (next claims) {
	active := s.lanes[:0]
	for _, a := range s.lanes[:s.count] {
		if a.out == nil {
			a.out = a.link.startWrite()
			if a.out == nil {
				continue
			}
		}
		active = append(active, a)
	}
	for {
		s.encrypt(active)
		kept := 0
		for i := range active {
			a := &active[i]
			l := a.link
			if l.encrypt != nil {
				if len(a.out.B) < l.sending.size() {
					active[kept] = *a
					kept++
					continue
				}
				l.sending.release()
			}
			if l.send(a.out) {
				next.push(l)
			}
		}
		// Refill after a send or a drop. If we started short of a full
		// batch, another dispatch may now have work for the idle lanes.
		if kept < s.count || kept < flushGroup {
			clear(s.lanes[kept:s.count])
			s.count = kept
			return next
		}
	}
}

// collect ends the tick and reports whether the caller has claimed the link.
func (l *link) collect() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase != open {
		return false
	}
	// Like on Paper the keep-alives decide who is too slow, as long as there is room for what waits.
	if n := l.backlog(); (n > l.maxBacklog || l.overdue != 0) && l.owe(n) > l.maxOverdue && n > l.maxBacklog {
		l.drop(because("disconnect.timeout", errSlow))
		return false
	}
	if l.tick.size() != 0 {
		l.usual = size(l.tick.tail)
	}
	return l.gather()
}

// owe counts a backlog of n bytes if it is a large one, and returns the size of all of these.
func (l *link) owe(n int) int {
	if n <= l.maxBacklog {
		n = 0
	}
	more := n - l.overdue
	l.overdue = n
	return int(l.Network.overdue.Add(int64(more)))
}

func (l *link) gather() bool {
	if !l.begun { // the login goes first
		if l.tick.size() == 0 {
			return false
		}
		l.begun = true
		l.takeTick()
		l.takeSide()
	} else {
		l.takeSide()
		l.takeTick()
	}
	return l.claim()
}

// claim transfers ready to the sole writer. Even drop must leave sending alone.
func (l *link) claim() bool {
	if l.busy || l.ready.size() == 0 {
		return false
	}
	if l.tunnel != nil {
		f := l.ready.tail
		l.ready.tail = nil
		l.hand(f)
		return false
	}
	l.sending, l.ready = l.ready, l.sending
	l.busy, l.unsent = true, l.sending.size()
	return true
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

// settle releases the claim even if another goroutine already closed the link.
// After a successful write it claims what became ready meanwhile.
func (l *link) settle(err error) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.busy, l.unsent = false, 0
	if err != nil {
		l.drop(fmt.Errorf("network: %w", err))
		return false
	}
	if l.claim() {
		return true
	}
	if l.phase == closing {
		l.finishWriting()
	}
	return false
}

// startWrite takes the output buffer only when a writer is available. A link
// dropped between Flush and Dispatch no longer needs any work.
func (l *link) startWrite() *buf.Frame {
	l.mu.Lock()
	if l.phase == closed {
		l.sending.release()
		l.busy, l.unsent = false, 0
		l.mu.Unlock()
		return nil
	}
	l.mu.Unlock()
	if l.encrypt == nil {
		f := l.sending.tail
		l.sending.tail = nil
		return f
	}
	return buf.Get(l.sending.size())
}

// prepare is the single-stream path for urgent writes and slow clients.
func (l *link) prepare() *buf.Frame {
	a := lane{link: l, out: l.startWrite()}
	if a.out == nil || l.encrypt == nil {
		return a.out
	}
	for len(a.out.B) < l.sending.size() {
		l.encrypt.XORKeyStream(a.step(encryptStep))
	}
	l.sending.release()
	return a.out
}

// write sends a claim and everything that becomes ready meanwhile.
func (l *link) write() {
	for {
		if f := l.prepare(); f == nil || !l.send(f) {
			return
		}
	}
}

// send hands a wire buffer to the system without waiting. What does not fit is left to a goroutine.
func (l *link) send(f *buf.Frame) bool {
	l.output = f.B
	err := l.raw.Write(l.attempt)
	if err == nil {
		err = l.fault
	}
	l.output = nil
	if err == nil && l.sent < len(f.B) {
		l.progress(len(f.B) - l.sent)
		go l.catchUp(f, l.sent)
		return false
	}
	f.Release()
	return l.settle(err)
}

// catchUp waits for a slow client until nothing is ready any more.
func (l *link) catchUp(f *buf.Frame, sent int) {
	for f != nil {
		for sent < len(f.B) {
			piece := f.B[sent:min(sent+writePiece, len(f.B))]
			if !l.writeDeadline(time.Now().Add(l.stallLimit)) {
				f.Release()
				l.settle(nil)
				return
			}
			// after a timeout nobody knows how much was sent, so there is no second try
			if _, err := l.conn.Write(piece); err != nil {
				if errors.Is(err, os.ErrDeadlineExceeded) {
					err = because("disconnect.timeout", fmt.Errorf("%w: %w", errSlow, err))
				}
				f.Release()
				l.settle(err)
				return
			}
			sent += len(piece)
			l.progress(len(f.B) - sent)
		}
		f.Release()
		l.writeDeadline(time.Time{})
		if !l.settle(nil) {
			return
		}
		f, sent = l.prepare(), 0
	}
}

// Do not undo the deadline that drop set to wake a blocked write.
func (l *link) writeDeadline(until time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == closed {
		return false
	}
	l.conn.SetWriteDeadline(until)
	return true
}

func (l *link) progress(unsent int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.unsent = unsent
}
