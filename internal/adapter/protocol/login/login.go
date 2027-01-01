// Package login takes a new connection from the first byte to the play state.
package login

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	loginTimeout     = 30 * time.Second
	writeTimeout     = 30 * time.Second
	beatInterval     = 15 * time.Second
	legacyWait       = 200 * time.Millisecond
	lingerTime       = time.Second
	compressionLevel = 6
)

// Forwarder reads the identity that a trusted proxy vouches for.
type Forwarder interface {
	// Query is the login query that asks for it. An empty channel means that it is part of the handshake host.
	Query() (channel key.Key, payload []byte)
	// Identify gets the host or the answer to the query, nil when the client did not understand the query.
	Identify(name string, data []byte) (port.Profile, netip.Addr, error)
}

type Options struct {
	Data *registry.Data
	// Packets finds a packet id by state, direction and name, as the version pack spells them.
	Packets func(state, direction, name string) (id int32, ok bool)
	// Custom reports entries that the client's own copy of the game does not contain in this form. It may be nil.
	Custom func(registry, entry key.Key) bool
	// Value finds the NBT of a synchronized entry. Without it Registry.Values is used, which cannot hold entries that are lists.
	Value func(registry, entry key.Key) any

	// Codec knows the messages that others may send while a client is being configured. Without it there are hardly any.
	Codec port.Codec

	Auth   port.Auth // with a Proxy it is for those about whom a Door says that the proxy need not vouch for them
	Online bool      // players have genuine accounts: checked here, or by the proxy when Proxy is set
	Proxy  Forwarder // replaces Auth and encryption

	Transfers func() bool // players may come from other servers by a transfer; nil when they never may
	AnyName   bool        // accept every name that vanilla accepts, not only letters, digits, '_' and '.'
	Threshold int         // smallest packet that is compressed, negative for never
	Brand     string
	Pack      *out.Pack
	// Conduct returns the rules that somebody with this language has to agree to, an empty text for none. It may be nil.
	Conduct func(locale string) string

	// These replace vanilla's messages when they are set.
	OutdatedClient, OutdatedServer text.Text
}

// Server holds everything that connections share. It is safe for concurrent use.
type Server struct {
	Options
	layout  layout
	ids     packetIDs
	shared  translation
	session [16]byte
	rsa     *crypt.RSA
	frames  *frame.Encoder

	// frames that every connection gets; vanilla leaves out the entries that the client has itself
	opening, vanilla, full, pack []byte

	icon *atomic.Pointer[favicon] // the one of the last answer

	loginTimeout, beatInterval, legacyWait, lingerTime time.Duration
}

func New(o Options) (*Server, error) {
	s := &Server{Options: o, icon: new(atomic.Pointer[favicon]), loginTimeout: loginTimeout, beatInterval: beatInterval, legacyWait: legacyWait, lingerTime: lingerTime}
	if o.Auth == nil && o.Proxy == nil {
		return nil, errors.New("login: neither Auth nor Proxy is set")
	}
	var ok bool
	if s.layout, ok = layouts[o.Data.Version.Protocol]; !ok {
		return nil, fmt.Errorf("login: no layout for protocol %d", o.Data.Version.Protocol)
	}
	if s.layout.packs == nil {
		s.layout.packs = []string{o.Data.Version.Name}
	}
	var err error
	if s.frames, err = frame.NewEncoder(compressionLevel); err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	if s.ids, err = s.layout.packets(o.Packets); err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	if o.Codec != nil {
		if s.shared, err = translationOf(o.Packets); err != nil {
			return nil, fmt.Errorf("login: %w", err)
		}
	}
	if !s.layout.acknowledged && o.Online && o.Proxy == nil {
		if s.rsa, err = crypt.NewRSA(); err != nil {
			return nil, fmt.Errorf("login: %w", err)
		}
	}
	if err = s.prepare(); err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	rand.Read(s.session[:])
	return s, nil
}

// Session is a connection that reached the play state. The fields belong to the caller from then on.
type Session struct {
	Reader      *frame.Reader  // already decrypts and decompresses
	Encrypt     *crypt.CFB8    // nil when the connection is not encrypted
	Threshold   int            // negative when compression is off
	Remote      netip.AddrPort // the player's own address, also behind a proxy
	Host        string         // host:port as the player typed it
	Transferred bool
	Player      port.Player

	server *Server
	stream *stream
}

// Refusal is a connection that was closed with a message for the player.
type Refusal struct {
	Player  string // empty when the client did not say its name yet
	Message text.Text
	Err     error // nil when the server simply said no
}

func (r *Refusal) Error() string {
	s := "login: refused: " + plain(r.Message.Value)
	if r.Err != nil {
		s += ": " + r.Err.Error()
	}
	return s
}

func (r *Refusal) Unwrap() error     { return r.Err }
func (r *Refusal) Reason() text.Text { return r.Message }

// Lost is a connection that broke, or that the server gave up, after the client had said its name.
type Lost struct {
	Player string
	Err    error
}

func (l *Lost) Error() string { return "login: " + l.Err.Error() }
func (l *Lost) Unwrap() error { return l.Err }

func refuse(key string) error { return &Refusal{Message: command.Translate(key)} }

type reasoned interface{ Reason() text.Text }

// because gives err a message for the player, unless it already has one or is a timeout.
func because(doing string, err error, key string) error {
	err = fmt.Errorf("%s: %w", doing, err)
	if known := reasoned(nil); errors.As(err, &known) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &Refusal{Message: command.Translate(key), Err: err}
}

// doorman is a door that opens only for some ids.
type doorman interface{ Opens(id string) bool }

// Accept serves a new connection. After a status request, or when the door stays shut, the session is nil without an error.
// The caller always closes raw.
func (s *Server) Accept(ctx context.Context, raw net.Conn, remote netip.AddrPort, door port.Door) (*Session, error) {
	remote = netip.AddrPortFrom(remote.Addr().Unmap(), remote.Port())
	session, err := s.accept(ctx, raw, remote, door)
	return session, ended(ctx, err)
}

// ended blames ctx for the end of a login when it is over.
func ended(ctx context.Context, err error) error {
	if err == nil || ctx.Err() == nil {
		return err
	}
	if refusal := (*Refusal)(nil); errors.As(err, &refusal) && refusal.Player != "" {
		return &Lost{refusal.Player, context.Cause(ctx)}
	}
	if lost := (*Lost)(nil); errors.As(err, &lost) {
		return &Lost{lost.Player, context.Cause(ctx)}
	}
	return fmt.Errorf("login: %w", context.Cause(ctx))
}

func (s *Server) accept(ctx context.Context, raw net.Conn, remote netip.AddrPort, door port.Door) (*Session, error) {
	until := time.Now().Add(s.loginTimeout * 59 / 60) // the client hangs up a little later and would not see why
	if err := raw.SetReadDeadline(until); err != nil {
		return nil, fmt.Errorf("login: %w", err)
	}
	c := newStream(raw, s.frames)
	defer c.leash(ctx, s.lingerTime)()
	if done, err := s.legacyPing(ctx, c, until, remote, door); done || err != nil {
		return nil, err
	}
	greet := door.Greeter()
	h, err := s.readIntention(c, greet != nil)
	if err != nil {
		return nil, fmt.Errorf("login: handshake: %w", err)
	}
	if d, ok := door.(doorman); ok && !d.Opens(h.id()) {
		c.linger(s.lingerTime)
		return nil, nil
	}
	if h.next == nextStatus {
		return nil, s.status(ctx, c, h, remote, door)
	}
	a := &attempt{Server: s, stream: c, door: door, greet: greet, intention: h, remote: remote, until: until}
	session, err := a.run(ctx)
	if err != nil {
		return nil, a.fail(err)
	}
	return session, nil
}

// Reconfigure repeats the configuration once the client has left the play state. Nobody else may use the connection meanwhile.
func (s *Session) Reconfigure(ctx context.Context, door port.Door) error {
	defer s.stream.leash(ctx, s.server.lingerTime)()
	s.Reader.SetLimit(frame.MaxEarly)
	a := &attempt{Server: s.server, stream: s.stream, door: door, remote: s.Remote, name: s.Player.Profile.Name, stage: configuring}
	err := a.configure(ctx, &s.Player, true)
	if err == nil {
		return nil
	}
	return ended(ctx, a.fail(err))
}

// fail tells the client why the connection ends, if it can still understand it.
func (a *attempt) fail(err error) error {
	var known reasoned
	var bad *malformed
	refusal := &Refusal{Player: a.name, Err: err}
	switch {
	case errors.As(err, &known):
		if refusal.Message = known.Reason(); refusal.Message.Value == nil {
			refusal.Message = command.Translate("multiplayer.disconnect.generic")
		}
	case errors.As(err, &bad):
		refusal.Message = command.Translate("disconnect.packetError")
	case errors.Is(err, os.ErrDeadlineExceeded), errors.Is(err, context.DeadlineExceeded):
		refusal.Message = command.Translate("multiplayer.disconnect.slow_login")
	case a.name != "":
		return &Lost{a.name, err}
	default:
		return fmt.Errorf("login: %w", err)
	}
	if r, ok := err.(*Refusal); ok {
		refusal.Err = r.Err
	}
	switch a.stage {
	case loggingIn:
		w := a.begin(loginDisconnect)
		w.String(string(appendJSON(nil, refusal.Message.Value)))
		a.end()
	case configuring:
		w := a.begin(a.ids.config.out.disconnect)
		w.NBT(refusal.Message.Value)
		a.end()
	case silent:
		return refusal
	}
	if err := a.flush(); err == nil {
		a.linger(a.lingerTime)
	} else if refusal.Err == nil {
		refusal.Err = err
	}
	return refusal
}
