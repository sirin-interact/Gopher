package network

import (
	"fmt"
	"net"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

const (
	flushGroup = 16       // links whose buffers are in use at the same time
	writePiece = 64 << 10 // a slow client has to take this much within the stall limit
)

// sender holds one group of claimed frames. The encryption workspace stays
// with the writer so a long queue does not need one for every group.
type sender struct {
	links   []*link
	frames  []*buf.Frame
	streams []*crypt.CFB8
	plain   [][]byte
	next    *sender // in the list it is in
	_       [64]byte
}

type inlineSender struct {
	sender
	batch crypt.Batch
}

// Flush ends the tick of the given links. All of them must come from this network. With writers the frames wait for Dispatch,
// because the workers that call this would lose their CPUs to them.
func (n *Network) Flush(worker int, links []port.Link) {
	for len(links) > 0 {
		group := links[:min(len(links), flushGroup)]
		links = links[len(group):]
		if n.Writers == 0 {
			s := &n.senders[worker]
			s.collect(group)
			for len(s.links) != 0 {
				s.write(&s.batch)
			}
			continue
		}
		s := n.mail.spare()
		s.collect(group)
		n.mail.post(s)
	}
}

// Dispatch starts sending what Flush has collected.
func (n *Network) Dispatch() { n.mail.dispatch() }

// mail holds groups of claimed frames. Each group gets one turn before it rejoins the tail.
type mail struct {
	mu          sync.Mutex
	first, last *sender
	waiting     int // number of senders in this list
	empty       *sender
	writers     int // number draining the queue, including those woken by Dispatch
	limit       int // places for each kind of job, zero after stop
	slow        int // slow writes using the pool
	jobs        chan delivery
	running     sync.WaitGroup
}

// A delivery drains the queue, or finishes one link whose socket filled up.
// A slow link always gets its own goroutine so it cannot hold a queue worker.
type delivery struct {
	link  *link
	frame *buf.Frame
	sent  int
}

func (m *mail) start(writers int) {
	m.mu.Lock()
	m.limit = max(1, writers)
	m.mu.Unlock()
}

// launch starts a fixed pool on the first write. Reserve half its capacity
// for draining the tick queue even if all the other jobs are stalled. Counts
// include queued jobs, so sending to jobs never waits. The caller holds mu.
func (m *mail) launch(d delivery) {
	if m.jobs == nil {
		jobs := make(chan delivery, 2*m.limit)
		m.jobs = jobs
		for range cap(jobs) {
			m.running.Go(func() { m.run(jobs) })
		}
	}
	if d.link != nil {
		if m.slow == m.limit {
			// A slow socket must never wait behind another slow socket.
			m.running.Go(func() { d.link.catchUp(d.frame, d.sent) })
			return
		}
		m.slow++
	}
	m.jobs <- d
}

func (m *mail) run(jobs <-chan delivery) {
	var batch *crypt.Batch
	for d := range jobs {
		if d.link == nil {
			if batch == nil {
				batch = new(crypt.Batch)
			}
			m.work(batch)
			continue
		}
		d.link.catchUp(d.frame, d.sent)
		m.mu.Lock()
		m.slow--
		m.mu.Unlock()
	}
}

func (m *mail) stop() {
	m.mu.Lock()
	// The last tick may have ended between Flush and Dispatch.
	if m.first != nil && m.writers == 0 {
		m.writers++
		m.launch(delivery{})
	}
	m.limit = 0
	if m.jobs != nil {
		close(m.jobs)
		m.jobs = nil
	}
	m.mu.Unlock()
	m.running.Wait()
}

func (m *mail) spare() *sender {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.empty
	if s == nil {
		return &sender{}
	}
	m.empty, s.next = s.next, nil
	return s
}

func (m *mail) post(s *sender) {
	m.mu.Lock()
	if m.limit == 0 { // Serve ended while Flush was collecting
		m.mu.Unlock()
		for i, l := range s.links {
			s.frames[i].Release()
			l.settle(net.ErrClosed)
		}
		return
	}
	m.enqueue(s)
	m.mu.Unlock()
}

// enqueue takes a group for its next round or recycles it. The caller holds mu.
func (m *mail) enqueue(s *sender) {
	if len(s.links) == 0 {
		s.next, m.empty = m.empty, s
		return
	}
	if m.last == nil {
		m.first = s
	} else {
		m.last.next = s
	}
	m.last = s
	m.waiting++
}

func (m *mail) dispatch() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.writers < min(m.limit, m.waiting) {
		m.writers++
		m.launch(delivery{})
	}
}

func (m *mail) work(batch *crypt.Batch) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for m.first != nil {
		s := m.first
		if m.first, s.next = s.next, nil; m.first == nil {
			m.last = nil
		}
		m.waiting--
		m.mu.Unlock()
		s.write(batch)
		m.mu.Lock()
		m.enqueue(s)
	}
	m.writers--
}

func (s *sender) collect(links []port.Link) {
	for _, p := range links {
		l := p.(*link)
		if f := l.collect(); f != nil {
			s.add(l, f)
		}
	}
}

func (s *sender) add(l *link, f *buf.Frame) {
	s.links, s.frames = append(s.links, l), append(s.frames, f)
	if l.encrypt != nil {
		s.streams, s.plain = append(s.streams, l.encrypt), append(s.plain, f.B)
	}
}

// Give each link one send. A link that accumulated another tick stays
// claimed, but rejoins the tail with its peers for another batch.
func (s *sender) write(batch *crypt.Batch) {
	batch.Encrypt(s.streams, s.plain, s.plain)
	clear(s.streams)
	clear(s.plain)
	s.streams, s.plain = s.streams[:0], s.plain[:0]
	links, frames := s.links, s.frames
	s.links, s.frames = links[:0], frames[:0]
	for i, l := range links {
		// At most one successor per send, so the unread suffix is safe.
		if next := l.send(frames[i]); next != nil {
			s.add(l, next)
		}
	}
	clear(links[len(s.links):])
	clear(frames[len(s.frames):])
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
	if !l.begun { // the login goes first
		if l.tick == nil {
			return nil
		}
		l.begun = true
		l.ready, l.tick = joined(l.ready, l.tick), nil
	}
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

// settle releases the claim even if another goroutine already closed the link.
// After a successful write it claims what became ready meanwhile.
func (l *link) settle(err error) *buf.Frame {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.busy, l.unsent = false, 0
	if err != nil {
		l.drop(fmt.Errorf("network: %w", err))
		return nil
	}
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
	if err == nil && l.sent < len(f.B) {
		l.mail.mu.Lock()
		if l.mail.limit != 0 {
			l.mail.launch(delivery{l, f, l.sent})
			l.mail.mu.Unlock()
			return nil
		}
		l.mail.mu.Unlock()
		err = net.ErrClosed
	}
	f.Release()
	return l.settle(err)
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
				l.settle(err)
				return
			}
			sent += len(piece)
			l.progress(len(f.B) - sent)
		}
		f.Release()
		l.conn.SetWriteDeadline(time.Time{})
		if f = l.settle(nil); f != nil && l.encrypt != nil {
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
