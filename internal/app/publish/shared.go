package publish

import (
	"iter"
	"slices"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/platform/buf"
)

// Reading is which messages a client wants in its chat, in the numbers of in.Settings.ChatMode.
type Reading uint8

const (
	ReadsAll Reading = iota
	ReadsSystem
	ReadsNothing
)

// audience says who gets a shared frame.
type audience uint8

const (
	everybody audience = iota
	inLevel
	readers
	knowing  // the player it is about
	chatting // those who do not accept it from the sender get words instead
)

// shared is a frame for many viewers. The workers of the publish phase hand it out, because copying it for everybody would keep the
// tick goroutine busy. A viewer that gets something of its own before takes everything that was shared until then first, so nobody
// sees messages in another order.
type shared struct {
	frame, words *buf.Frame
	to           audience
	level        *level
	about        entity.UUID
	said         *out.PlayerChat // when it is for those who are chatting
}

const mostShared = 4 << 20 // bytes that wait for the publish phase

func (v *Viewer) knows(id entity.UUID) bool { return v.listed && !v.Hides(id) }

func (p *Publisher) share(s shared) {
	if s.frame == nil {
		return
	}
	p.shared = append(p.shared, s)
	p.sharedBytes += len(s.frame.B)
	if p.sharedBytes > mostShared {
		p.unshare()
	}
	for _, v := range p.watched {
		v.catchUp()
	}
}

// unshare forgets the shared frames once everybody has taken them.
func (p *Publisher) unshare() {
	if p.handedOut != p.unsharedBefore+uint64(len(p.shared)) {
		for _, v := range p.viewers {
			v.catchUp()
		}
	}
	for i := range p.shared {
		p.shared[i].release()
	}
	p.unsharedBefore += uint64(len(p.shared))
	clear(p.shared)
	p.shared, p.sharedBytes = p.shared[:0], 0
}

// catchUp queues what was shared since the last call.
func (v *Viewer) catchUp() {
	end := v.p.unsharedBefore + uint64(len(v.p.shared))
	if v.heard == end || v.index < 0 {
		return
	}
	for i := max(v.heard, v.p.unsharedBefore); i < end; i++ {
		switch s := &v.p.shared[i-v.p.unsharedBefore]; {
		case s.to == inLevel && v.level != s.level, s.to == readers && v.reading >= ReadsNothing, s.to == knowing && !v.knows(s.about):
		case s.to == chatting:
			v.hear(s)
		default:
			port.QueueShared(v.link, s.frame)
		}
	}
	v.heard = end
}

func (v *Viewer) hear(s *shared) {
	switch {
	case v.reading >= ReadsSystem:
	case s.about != entity.UUID{} && v.knows(s.about) && (v.accepts == nil || v.accepts(s.said)):
		v.link.QueueChat(s.frame, s.said.Proof)
	case s.words != nil:
		port.QueueShared(v.link, s.words)
	}
}

func (v *Viewer) queueOwn(b []byte) {
	v.catchUp()
	v.link.QueueOwn(b)
}

// Queue sends a frame that the caller releases afterwards.
func (v *Viewer) Queue(f *buf.Frame) {
	v.catchUp()
	port.QueueShared(v.link, f)
}

func (v *Viewer) queueChunk(f *buf.Frame, raw []byte) {
	v.catchUp()
	if l, ok := v.link.(port.ChunkLink); ok {
		l.QueueChunk(f, raw)
	} else {
		port.QueueShared(v.link, f)
	}
}

// SetAccepts makes the client get words instead of the chat messages that accepts refuses. One goroutine at a time calls it, but not
// always that of the tick.
func (v *Viewer) SetAccepts(accepts func(*out.PlayerChat) bool) {
	v.catchUp()
	v.accepts = accepts
}

// CatchUp lets nothing that everybody gets wait any longer, for a link that is about to be closed.
func (v *Viewer) CatchUp() { v.catchUp() }

// SetReading changes which messages the client gets that go to all readers.
func (v *Viewer) SetReading(r Reading) {
	if v.reading != r {
		v.catchUp()
		v.reading = r
	}
}

// SetListed tells that the client has the list of players, from which on it hears about those whom it does not hide.
func (v *Viewer) SetListed() {
	v.catchUp()
	v.listed = true
}

// Readers sends a system message to everybody whose chat is not switched off.
func (p *Publisher) Readers(m out.Message) { p.share(shared{frame: p.Frame(m), to: readers}) }

// Acquainted sends m to everybody who has a player on its list.
func (p *Publisher) Acquainted(id entity.UUID, m out.Message) {
	p.share(shared{frame: p.Frame(m), to: knowing, about: id})
}

// Listed sends a frame, which stays that of the caller, to everybody who has the list of players.
func (p *Publisher) Listed(f *buf.Frame) {
	f.Retain(1)
	p.share(shared{frame: f, to: knowing})
}

// Chat sends a chat message to everybody. Clients refuse it from somebody they do not know, so those get the words. The sender is
// empty when nobody knows it.
func (p *Publisher) Chat(sender entity.UUID, m *out.PlayerChat, words out.Message) {
	p.share(p.spoken(sender, m, words))
}

// ChatTo is Chat for some viewers.
func (p *Publisher) ChatTo(to iter.Seq[*Viewer], sender entity.UUID, m *out.PlayerChat, words out.Message) {
	s := p.spoken(sender, m, words)
	defer s.release()
	if s.frame == nil {
		return
	}
	for v := range to {
		v.catchUp()
		v.hear(&s)
	}
}

func (p *Publisher) spoken(sender entity.UUID, m *out.PlayerChat, words out.Message) shared {
	return shared{frame: p.Frame(m), words: p.Frame(words), to: chatting, about: sender, said: m}
}

func (s *shared) release() {
	for _, f := range [...]*buf.Frame{s.frame, s.words} {
		if f != nil {
			f.Release()
		}
	}
}

// watch keeps links apart whose frames plugins look at before the tick goes on.
func (p *Publisher) watch(v *Viewer) {
	if l, ok := v.link.(interface{ Watched() bool }); ok && l.Watched() {
		p.watched = append(p.watched, v)
	}
}

func (p *Publisher) unwatch(v *Viewer) {
	p.watched = slices.DeleteFunc(p.watched, func(o *Viewer) bool { return o == v })
}
