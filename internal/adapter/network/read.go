package network

import (
	"errors"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/login"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

// play serves the connection until it ends and tells the session about it.
func (l *link) play(session *login.Session, door port.Door) {
	var inbox port.Inbox
	err := l.protected(func() error {
		for {
			next, err := door.Join(l.ctx, l, session.Player)
			if err != nil {
				return because("multiplayer.disconnect.generic", fmt.Errorf("join: %w", err))
			}
			inbox = next
			l.listen()
			if err := l.read(session, inbox); err != nil {
				return err
			}
			if err := l.release(); err != nil {
				return broken(err)
			}
			err = session.Reconfigure(l.ctx, door)
			if l.regain(); err != nil {
				l.explain(l.remote, l.conn, err)
				return err
			}
			l.resume()
		}
	})
	l.end(err)
	why := l.reason()
	if errors.Is(why, errBroken) {
		l.Log.Warnf("%s: %v", session.Player.Profile.Name, why)
	}
	if l.tunnel != nil {
		l.tunnel.Retire()
	}
	if inbox != nil {
		inbox.Closed(told(why, err))
	}
}

// told marks why a connection is over when the client has reset it. The system says so only once, to the reader or to whoever writes.
func told(why, read error) error {
	if known := reasoned(nil); errors.As(why, &known) || !errors.Is(why, reset) && !errors.Is(read, reset) {
		return why
	}
	return fmt.Errorf("%w: %w", port.ErrReset, why)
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

// read passes packets on until the connection ends. It returns nil when the client goes back to the configuration state.
func (l *link) read(session *login.Session, inbox port.Inbox) error {
	limit, kinds := newLimiter(l.PacketRate, l.PacketInterval), newKinds(l.Rules)
	decode := l.Codec.Decode
	moves, accepts := inbox.(moveInbox)
	var move *in.Move
	if fast, ok := l.Codec.(moveDecoder); ok && accepts {
		move = new(in.Move)
		decode = func(packet []byte) (in.Message, error) { return fast.DecodeInto(packet, move) }
	}
	var now time.Duration // when the packets came that are in the buffer
	seen := uint64(math.MaxUint64)
	for {
		packet, err := session.Reader.Next()
		if errors.Is(err, frame.ErrLength) || errors.Is(err, frame.ErrCompression) {
			return broken(err)
		}
		if err != nil {
			return fmt.Errorf("network: %w", err)
		}
		if reads := session.Reader.Reads(); reads != seen {
			now, seen = clock.Now(), reads
		}
		ok, drop := limit.allow(now, len(packet)), l.DropPackets
		if ok {
			ok, drop = kinds.allow(now, packet)
		}
		if !ok {
			if drop {
				continue
			}
			return &ending{l.TooManyPackets, errRate}
		}
		message, err := decode(packet)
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
			session.Player.Settings = m // for the next time it joins
		case in.Reconfigured:
			if !l.leaving() {
				return broken(errUnasked)
			}
		}
		if move != nil && message == move {
			err = moves.PushMove(*move)
		} else {
			err = inbox.Push(message)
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
