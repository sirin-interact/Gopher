package login

import (
	"context"
	"crypto/rand"
	"fmt"
	"net/netip"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	maxName       = 16
	maxProperties = 64
	maxProperty   = 1 << 15
	maxKey        = 384
	maxCookie     = 5120
	challengeSize = 4
	digestSize    = 32

	encryptionOption  = 1
	compressionOption = 2

	keyServerID       = "server" // part of the X25519 key schedule
	transaction       = 1        // a connection asks one question at most
	firstAcknowledged = 778
	firstIncompatible = 754 // older clients know only the older message
)

// stage tells how a message can reach the client.
type stage uint8

const (
	loggingIn stage = iota
	silent          // the client is about to change formats, so nothing may be sent until it says so
	configuring
)

// attempt is one connection between the handshake and the play state.
type attempt struct {
	*Server
	*stream
	door      port.Door
	greet     func(context.Context, *port.Greeting) (heard bool, err error)
	intention intention
	remote    netip.AddrPort
	until     time.Time // others may take their time to decide about the player
	name      string
	stage     stage
}

func (a *attempt) run(ctx context.Context) (*Session, error) {
	if err := a.checkVersion(); err != nil {
		return nil, err
	}
	known, heard, err := a.greeted(ctx)
	if err != nil {
		return nil, err
	}
	r, err := a.expect(a.ids.login.in.hello)
	if err != nil {
		return nil, err
	}
	name := r.String(maxName)
	r.UUID()
	if err := r.Close(); err != nil {
		return nil, invalid("hello: %w", err)
	}
	profile, admitted, err := a.admitted()
	if err != nil {
		return nil, because("admission", err, "multiplayer.disconnect.generic")
	}
	if !admitted && !validName(name, a.AnyName) {
		return nil, &Refusal{Message: command.Translate("multiplayer.disconnect.unverified_username"), Err: fmt.Errorf("invalid name %q", name)}
	}
	a.name = name

	limited, cancel := context.WithDeadline(ctx, a.until)
	defer cancel()
	switch {
	case admitted:
	case !heard:
		profile, err = a.identify(limited)
	case known != nil:
		profile = port.Profile{ID: known.ID, Name: name, Properties: known.Properties}
	default:
		profile, err = a.verify(limited, "")
	}
	if err != nil {
		return nil, err
	}
	a.name = profile.Name
	login := port.LoginAttempt{
		Profile:     profile,
		Remote:      a.remote,
		Host:        a.intention.typed(),
		Transferred: a.intention.next == nextTransfer,
		Online:      a.Online,
	}
	jar := &cookies{attempt: a, ctx: limited}
	login.Cookie = jar.ask
	admission, err := a.door.Admit(limited, login)
	if broken := jar.close(); broken != nil && err == nil {
		err = broken
	}
	if err != nil {
		return nil, because("admission", err, "multiplayer.disconnect.generic")
	}
	if !admission.OK {
		return nil, &Refusal{Message: admission.Reason}
	}
	a.name = admission.Profile.Name
	if raw, ok := a.raw.(interface{ Known() }); ok {
		raw.Known()
	}
	if err := a.raw.SetReadDeadline(time.Now().Add(a.loginTimeout)); err != nil { // the plugins may have taken all of the time
		return nil, fmt.Errorf("login: %w", err)
	}
	if err := a.finish(admission.Profile); err != nil {
		return nil, err
	}
	s := &Session{
		Reader:      a.in,
		Encrypt:     a.encrypt,
		Threshold:   a.threshold,
		Remote:      a.remote,
		Host:        login.Host,
		Transferred: login.Transferred,
		Player:      port.Player{Profile: admission.Profile, Settings: defaultSettings},
		server:      a.Server,
		stream:      a.stream,
	}
	return s, a.configure(ctx, &s.Player, false)
}

// greeted lets others hear the handshake. heard says that they decide who the player is, because neither accounts nor a query of a proxy do.
func (a *attempt) greeted(ctx context.Context) (known *port.Profile, heard bool, err error) {
	if a.greet == nil {
		return nil, false, nil
	}
	ctx, cancel := context.WithDeadline(ctx, a.until)
	defer cancel()
	g := port.Greeting{Host: a.intention.host, Remote: a.remote, Forwarded: a.forwarded()}
	if heard, err = a.greet(ctx, &g); err != nil {
		return nil, false, because("handshake", err, "multiplayer.disconnect.generic")
	}
	if !heard {
		return nil, false, nil
	}
	if g.Refusal.Value != nil {
		return nil, false, &Refusal{Message: g.Refusal}
	}
	a.intention.host, a.remote = g.Host, g.Remote
	return g.Known, g.Forwarded || a.Proxy == nil && !a.Online, nil
}

// admitted returns a player for whom a plugin vouches. Nobody asks him for an account.
func (a *attempt) admitted() (p port.Profile, ok bool, err error) {
	if a.cover == nil {
		return p, false, nil
	}
	b := a.cover.Admitted()
	if len(b) == 0 {
		return p, false, nil
	}
	r := wire.NewReader(b)
	p.ID, p.Name = r.UUID(), r.String(maxName)
	for range r.Count(maxProperties, 3) {
		q := out.Property{Name: r.String(maxProperty), Value: r.String(maxProperty)}
		if r.Bool() {
			q.Signature = r.String(maxProperty)
		}
		p.Properties = append(p.Properties, q)
	}
	addr := string(r.Rest())
	if err := r.Close(); err != nil {
		return p, false, fmt.Errorf("profile of a plugin: %w", err)
	}
	if addr != "" {
		known, err := netip.ParseAddr(addr)
		if err != nil {
			return p, false, fmt.Errorf("profile of a plugin: %w", err)
		}
		a.remote = netip.AddrPortFrom(known.Unmap(), a.remote.Port())
	}
	return p, true, nil
}

func (a *attempt) checkVersion() error {
	version := a.Data.Version
	if a.intention.next == nextTransfer && (a.Transfers == nil || !a.Transfers()) {
		return refuse("multiplayer.disconnect.transfers_disabled")
	}
	if a.intention.protocol == version.Protocol {
		return nil
	}
	message := a.OutdatedServer
	if a.intention.protocol < version.Protocol {
		message = a.OutdatedClient
	}
	if message.Value == nil {
		key := "multiplayer.disconnect.incompatible"
		if a.intention.protocol < firstIncompatible {
			key = "multiplayer.disconnect.outdated_client"
		}
		message = command.Translate(key, version.Name)
	}
	return &Refusal{Message: message, Err: fmt.Errorf("client has protocol %d, not %d", a.intention.protocol, version.Protocol)}
}

func validName(name string, anyName bool) bool {
	for _, c := range []byte(name) {
		letter := c|0x20 >= 'a' && c|0x20 <= 'z'
		if c <= ' ' || c >= 0x7F || !anyName && !letter && (c < '0' || c > '9') && c != '_' && c != '.' {
			return false
		}
	}
	return name != ""
}

// expect reads the next packet and fails when it is another one.
func (a *attempt) expect(want int32) (*wire.Reader, error) {
	id, r, err := a.next()
	if err != nil {
		return nil, err
	}
	if in := &a.ids.login.in; id != want && (id == in.query || id == in.cookie) {
		return nil, refuse("multiplayer.disconnect.unexpected_query_response")
	}
	if id != want {
		return nil, invalid("login packet %#x instead of %#x", id, want)
	}
	return r, nil
}

func (a *attempt) expectEmpty(want int32) error {
	r, err := a.expect(want)
	if err != nil {
		return err
	}
	if err := r.Close(); err != nil {
		return invalid("login packet %#x: %w", want, err)
	}
	return nil
}

func (a *attempt) identify(ctx context.Context) (port.Profile, error) {
	switch {
	case a.Proxy != nil:
		return a.vouched()
	case !a.Online:
		return a.verify(ctx, "")
	case a.layout.acknowledged:
		return a.authenticateX25519(ctx)
	}
	return a.authenticateRSA(ctx)
}

func (a *attempt) verify(ctx context.Context, serverID string) (port.Profile, error) {
	profile, err := a.Auth.Verify(ctx, a.name, serverID, a.remote.Addr())
	if err != nil {
		return profile, because("authentication", err, "multiplayer.disconnect.authservers_down")
	}
	return profile, nil
}

// authenticateX25519 encrypts only after the client has confirmed it.
func (a *attempt) authenticateX25519(ctx context.Context) (port.Profile, error) {
	exchange, err := crypt.NewX25519(a.Data.Version.Protocol, keyServerID, true)
	if err != nil {
		return port.Profile{}, err
	}
	w := a.begin(a.ids.login.out.key)
	w.I64(exchange.Salt)
	w.String(exchange.ServerID)
	w.Bytes(exchange.PublicKey())
	w.Bool(exchange.Authenticate)
	a.end()
	r, err := a.expect(a.ids.login.in.key)
	if err != nil {
		return port.Profile{}, err
	}
	clientKey, digest := r.Bytes(maxKey), r.Take(digestSize)
	if err := r.Close(); err != nil {
		return port.Profile{}, invalid("key: %w", err)
	}
	keys, err := exchange.Finish(a.name, clientKey, digest)
	if err != nil {
		return port.Profile{}, invalid("key: %w", err)
	}
	profile, err := a.verify(ctx, keys.ServerID)
	if err != nil {
		return profile, err
	}
	a.begin(a.ids.login.out.options).U8(encryptionOption)
	a.end()
	a.stage = silent
	if err := a.expectEmpty(a.ids.login.in.options); err != nil {
		return profile, err
	}
	a.secure(keys)
	a.stage = loggingIn
	return profile, nil
}

// authenticateRSA encrypts everything after the client's key.
func (a *attempt) authenticateRSA(ctx context.Context) (port.Profile, error) {
	challenge := make([]byte, challengeSize)
	rand.Read(challenge)
	w := a.begin(a.ids.login.out.key)
	w.String("")
	w.Bytes(a.rsa.PublicKey())
	w.Bytes(challenge)
	w.Bool(true)
	a.end()
	r, err := a.expect(a.ids.login.in.key)
	if err != nil {
		return port.Profile{}, err
	}
	secret, answer := r.Bytes(maxKey), r.Bytes(maxKey)
	if err := r.Close(); err != nil {
		return port.Profile{}, invalid("key: %w", err)
	}
	keys, err := a.rsa.Finish("", challenge, secret, answer)
	if err != nil {
		return port.Profile{}, invalid("key: %w", err)
	}
	a.secure(keys)
	return a.verify(ctx, keys.ServerID)
}

func (a *attempt) vouched() (port.Profile, error) {
	channel, payload := a.Proxy.Query()
	data := []byte(a.intention.host)
	if channel != "" {
		var err error
		if data, err = a.query(string(channel), payload); err != nil {
			return port.Profile{}, err
		}
	}
	profile, addr, err := a.Proxy.Identify(a.name, data)
	if err != nil {
		return profile, because("proxy", err, "multiplayer.disconnect.unverified_username")
	}
	if !validName(profile.Name, true) || len(profile.Name) > maxName {
		return profile, invalid("proxy sent the name %q", profile.Name)
	}
	a.remote = netip.AddrPortFrom(addr, a.remote.Port())
	return profile, nil
}

// query returns nil when the client does not understand the question.
func (a *attempt) query(channel string, payload []byte) ([]byte, error) {
	w := a.begin(a.ids.login.out.query)
	w.VarInt(transaction)
	w.String(channel)
	w.Raw(payload)
	a.end()
	r, err := a.expect(a.ids.login.in.query)
	if err != nil {
		return nil, err
	}
	same, understood := r.VarInt() == transaction, r.Bool()
	data := r.Rest()
	if err := r.Close(); err != nil {
		return nil, invalid("query answer: %w", err)
	}
	if !same {
		return nil, refuse("multiplayer.disconnect.unexpected_query_response")
	}
	if !understood {
		return nil, nil
	}
	return data, nil
}

// wouldAcknowledge finds clients that change formats only after an exchange that this version does not know. Nobody can tell when
// that is over, so what goes to them stays uncompressed.
func (a *attempt) wouldAcknowledge() bool {
	return a.cover != nil && !a.layout.acknowledged && a.cover.Speaks() >= firstAcknowledged
}

// cookies asks for what a client keeps, one thing after the other, while the goroutine of the attempt waits in Admit.
type cookies struct {
	*attempt
	ctx  context.Context
	mu   sync.Mutex
	over bool
	err  error // after which the connection is of no use
}

func (c *cookies) ask(name key.Key) (data []byte, err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	switch {
	case c.err != nil:
		return nil, c.err
	case c.over:
		return nil, port.ErrOver
	}
	stop := context.AfterFunc(c.ctx, func() { _ = c.raw.SetReadDeadline(time.Now()) }) // somebody waits for the lock then
	defer stop()
	w := c.begin(c.ids.login.out.cookie)
	w.String(string(name))
	c.end()
	r, err := c.expect(c.ids.login.in.cookie)
	if err != nil {
		c.err = err
		return nil, err
	}
	same := r.String(wire.MaxString) == string(name)
	if r.Bool() {
		data = append([]byte{}, r.Bytes(maxCookie)...)
	}
	if err := r.Close(); err != nil {
		c.err = invalid("cookie: %w", err)
	} else if !same {
		c.err = refuse("multiplayer.disconnect.unexpected_query_response")
	}
	return data, c.err
}

// close waits for an answer that is on its way.
func (c *cookies) close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.over = true
	return c.err
}

func (a *attempt) finish(profile port.Profile) error {
	compress := a.Threshold >= 0
	if compress {
		plain := a.wouldAcknowledge()
		if !plain {
			a.begin(a.ids.login.out.compression).VarInt(int32(a.Threshold))
			a.end()
		}
		if !a.layout.acknowledged {
			a.compress(a.Threshold, plain)
		}
	}
	w := a.begin(a.ids.login.out.finished)
	w.UUID(profile.ID)
	w.String(profile.Name)
	writeProperties(w, profile.Properties)
	if a.layout.sessionID {
		w.UUID(a.session)
	}
	if a.layout.acknowledged {
		if compress {
			w.U8(compressionOption)
		} else {
			w.U8(0)
		}
	}
	a.end()
	a.stage = silent
	if err := a.expectEmpty(a.ids.login.in.acknowledged); err != nil {
		return err
	}
	if compress && a.layout.acknowledged {
		a.compress(a.Threshold, false)
	}
	a.stage = configuring
	return nil
}

func writeProperties(w *wire.Writer, properties []out.Property) {
	w.VarInt(int32(len(properties)))
	for _, p := range properties {
		w.String(p.Name)
		w.String(p.Value)
		w.Bool(p.Signature != "")
		if p.Signature != "" {
			w.String(p.Signature)
		}
	}
}
