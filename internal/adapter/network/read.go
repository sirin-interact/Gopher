package network

import (
	"errors"
	"fmt"
	"io"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// playState belongs to one goroutine at a time. A reactor can take over
// between joining a world and leaving it for the next configuration.
type playState struct {
	*link
	session *login.Session
	door    port.Door
	inbox   port.Inbox
	limit   *limiter
	kinds   kinds
	decode  func([]byte) (in.Message, error)
	moves   moveInbox
	move    *in.Move
}

var (
	needInput  = errors.New("network: more bytes needed")
	readSocket = errors.New("network: resume socket reads")
)

// play runs at the end of login and again after a terminal receive.
// Only the final owner releases the connection and its place.
func (p *playState) play(result error) {
	handed := false
	defer func() {
		if !handed {
			p.finish()
			p.Network.done(p.conn)
		}
	}()
	err := p.protected(func() error {
		var err error
		handed, err = p.run(result)
		return err
	})
	if !handed && p.protected(func() error { p.report(err); return nil }) == nil {
		p.linger()
	}
}

// run returns true once a shard owns the session. When it comes back,
// result is the last read's outcome, including a configuration switch.
func (p *playState) run(result error) (bool, error) {
	for {
		if p.inbox != nil {
			if result == readSocket {
				result = p.read(true)
			}
			if result != nil {
				return false, result
			}
			if err := p.reconfigure(); err != nil {
				return false, err
			}
		}
		next, err := p.door.Join(p.ctx, p.link, p.session.Player)
		if err != nil {
			return false, because("multiplayer.disconnect.generic", fmt.Errorf("join: %w", err))
		}
		p.begin(next)
		p.listen()
		if p.readers != nil && p.tunnel == nil && p.readers.take(p) {
			return true, nil
		}
		result = p.read(true)
	}
}

func (p *playState) reconfigure() error {
	if err := p.release(); err != nil {
		return broken(err)
	}
	err := p.session.Reconfigure(p.ctx, p.door)
	p.regain()
	if err != nil {
		p.explain(p.remote, p.conn, err)
		return err
	}
	p.resume()
	return nil
}

func (p *playState) report(err error) {
	p.end(err)
	why := p.reason()
	if errors.Is(why, errBroken) {
		p.Log.Warnf("%s: %v", p.session.Player.Profile.Name, why)
	}
	if p.tunnel != nil {
		p.tunnel.Retire()
	}
	if p.inbox != nil {
		p.inbox.Closed(why)
	}
}

func broken(err error) error {
	return because("disconnect.packetError", fmt.Errorf("%w: %w", errBroken, err))
}

func (l *link) reason() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.cause
}

// A link can reuse its decoded movement when the inbox accepts a copy by value.
type moveDecoder interface {
	DecodeInto([]byte, *in.Move) (in.Message, error)
}

type moveInbox interface {
	PushMove(in.Move) error
}

func (p *playState) begin(inbox port.Inbox) {
	p.inbox = inbox
	p.limit, p.kinds = newLimiter(p.PacketRate, p.PacketInterval), newKinds(p.Rules)
	p.decode, p.move = p.Codec.Decode, nil
	p.moves, _ = inbox.(moveInbox)
	if fast, ok := p.Codec.(moveDecoder); ok && p.moves != nil {
		p.move = new(in.Move)
		p.decode = func(packet []byte) (in.Message, error) { return fast.DecodeInto(packet, p.move) }
	}
}

// read returns nil for a switch to configuration and needInput when a
// reactor has delivered only part of a packet. Both paths run the same
// limits, decoding and protocol transitions.
func (p *playState) read(block bool) error {
	l := p.link
	for {
		var packet []byte
		var err error
		if block {
			packet, err = p.session.Reader.Next()
		} else {
			packet, err = p.session.Reader.Buffered()
			if packet == nil && err == nil {
				return needInput
			}
		}
		if errors.Is(err, frame.ErrLength) || errors.Is(err, frame.ErrCompression) {
			return broken(err)
		}
		if err != nil {
			return fmt.Errorf("network: %w", err)
		}
		now := clock.Now()
		ok, drop := p.limit.allow(now, len(packet)), l.DropPackets
		if ok {
			ok, drop = p.kinds.allow(now, packet)
		}
		if !ok {
			if drop {
				continue
			}
			return &ending{l.TooManyPackets, errRate}
		}
		message, err := p.decode(packet)
		if err != nil {
			return broken(err)
		}
		switch m := message.(type) {
		case in.Ignored:
			continue
		case in.KeepAlive:
			// the id is the time of sending, so the session can tell the latency
			if !l.answered(m.ID) {
				return because("disconnect.timeout", errSilent)
			}
		case in.Settings:
			p.session.Player.Settings = m // for the next time it joins
		case in.Reconfigured:
			if !l.leaving() {
				return broken(errUnasked)
			}
		}
		if p.move != nil && message == p.move {
			err = p.moves.PushMove(*p.move)
		} else {
			err = p.inbox.Push(message)
		}
		if err != nil {
			return because("multiplayer.disconnect.generic", err)
		}
		switch message.(type) {
		case in.Ping:
			l.hurry() // the session has injected the answer
		case in.Reconfigured:
			return nil
		}
	}
}

// linger waits for the client to leave. Closing with unread input resets the connection, and then the last message can get lost.
func (l *link) linger() {
	l.mu.Lock()
	wait := l.closeLimit
	if l.flushed {
		wait = l.lingerTime
	}
	l.lingering = true
	waiting := l.phase == closing
	if waiting {
		l.conn.SetReadDeadline(time.Now().Add(wait))
	}
	l.mu.Unlock()
	if waiting {
		io.Copy(io.Discard, l.conn)
	}
}

func (l *link) finish() {
	l.forget()
	l.fail(nil)
}
