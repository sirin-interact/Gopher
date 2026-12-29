package client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	intentionPacket = 0
	wantLogin       = 2
	maxName         = 16

	encryptionOption  = 1
	compressionOption = 2
)

var errOrder = errors.New("unexpected packet")

// unexpected names a packet that is valid but comes at the wrong time.
func unexpected(packet, why string) error { return fmt.Errorf("%w: %s %s", errOrder, packet, why) }

// login goes from the handshake to the configuration state.
func (b *Bot) login(ctx context.Context) error {
	host, portText, err := net.SplitHostPort(b.options.Host)
	if b.options.Forwarded != "" {
		host = b.options.Forwarded
	}
	if err != nil {
		return fmt.Errorf("server address: %w", err)
	}
	port, err := strconv.ParseUint(portText, 10, 16)
	if err != nil {
		return fmt.Errorf("server address: %w", err)
	}
	if n := len(b.options.Name); n == 0 || n > maxName {
		return fmt.Errorf("the name has %d characters, allowed are 1 to %d", n, maxName)
	}
	b.write("handshake", intentionPacket, func(w *wire.Writer) {
		w.VarInt(b.game.data.Version.Protocol)
		w.String(host)
		w.U16(uint16(port))
		w.VarInt(wantLogin)
	})
	var id [16]byte
	if b.options.Account != nil {
		id = b.options.Account.ID
	}
	b.send("hello", func(w *wire.Writer) {
		w.String(b.options.Name)
		w.UUID(id)
	})
	l := loginState{Bot: b, threshold: -1}
	for b.state == layout.Login {
		if err := b.flush(); err != nil {
			return fmt.Errorf("write: %w", err)
		}
		id, err := b.next()
		if err != nil {
			return err
		}
		if err := l.handle(ctx, b.game.version.Name(layout.Login, id)); err != nil {
			return err
		}
	}
	return nil
}

type loginState struct {
	*Bot
	keys      *keys // agreed on, not used before the server says so
	threshold int   // announced, not used before the server says so
}

func (l *loginState) handle(ctx context.Context, packet string) error {
	r := l.reader
	switch packet {
	case "login_disconnect":
		return &Kicked{plainJSON(r.String(1 << 18))}
	case "custom_query":
		transaction, channel := r.VarInt(), r.Identifier()
		var answer []byte
		if l.options.Answer != nil {
			answer = l.options.Answer(channel, r.Rest())
		}
		l.send("custom_query_answer", func(w *wire.Writer) {
			w.VarInt(transaction)
			w.Bool(answer != nil)
			w.Raw(answer)
		})
	case "cookie_request":
		l.answerCookie(r.Identifier())
	case "hello":
		return l.shareSecret(ctx, r)
	case "login_compression":
		if l.Bot.threshold >= 0 {
			return unexpected(packet, "twice")
		}
		l.compress(int(r.VarInt()))
	case "key":
		return l.exchangeKeys(ctx, r)
	case "setup_compression":
		if l.threshold >= 0 {
			return unexpected(packet, "twice")
		}
		l.threshold = int(r.VarInt())
	case "apply_options":
		return l.apply(r.U8(), "options_applied")
	case "login_finished":
		id, name := r.UUID(), r.String(maxName)
		for range r.VarInt() {
			r.String(64)
			r.String(wire.MaxString)
			if r.Bool() {
				r.String(1024)
			}
		}
		if l.keys != nil {
			return unexpected(packet, "before the agreed encryption was switched on")
		}
		if account := l.options.Account; account != nil && l.online && id != account.ID {
			return fmt.Errorf("logged in as %x instead of %x", id, account.ID)
		}
		if l.options.Forwarded != "" {
			l.options.Name = name
		}
		if !strings.EqualFold(name, l.options.Name) {
			return fmt.Errorf("logged in as %q instead of %q", name, l.options.Name)
		}
		l.uuid = id
		if err := l.apply(l.lastOptions(r), "login_acknowledged"); err != nil {
			return err
		}
		if l.threshold >= 0 && l.Bot.threshold < 0 {
			return unexpected(packet, "without the announced compression")
		}
		l.enterConfiguration()
		l.introduce()
	}
	return nil
}

// lastOptions reads the end of login_finished, which versions before 26.4 do not have.
func (l *loginState) lastOptions(r *layout.Reader) uint8 {
	rest := r.Rest()
	if len(rest) <= len(l.uuid) {
		return 0
	}
	return rest[len(l.uuid)]
}

// shareSecret is the exchange before 26.4, after which both sides encrypt at once.
func (l *loginState) shareSecret(ctx context.Context, r *layout.Reader) error {
	if l.encrypt != nil {
		return unexpected("hello", "twice")
	}
	serverID, public, challenge, authenticate := r.String(20), r.Bytes(384), r.Bytes(128), r.Bool()
	keys, secret, proof, err := newSecret(serverID, public, challenge)
	if err != nil {
		return err
	}
	if authenticate {
		if err := l.authenticate(ctx, keys); err != nil {
			return err
		}
	}
	l.send("key", func(w *wire.Writer) {
		w.Bytes(secret)
		w.Bytes(proof)
	})
	if err := l.flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	l.encrypted(keys)
	return nil
}

func (l *loginState) authenticate(ctx context.Context, k *keys) error {
	if l.options.Account == nil {
		return errors.New("the server wants an account, the bot has none")
	}
	if err := l.options.Account.Join(ctx, k.serverID); err != nil {
		return fmt.Errorf("session service: %w", err)
	}
	l.online = true
	return nil
}

func (l *loginState) encrypted(k *keys) {
	l.encrypt = k.encrypt
	l.in.SetDecrypter(k.decrypt)
}

func (l *loginState) compress(threshold int) {
	l.Bot.threshold = threshold
	l.in.SetCompression(threshold)
}

func (l *loginState) exchangeKeys(ctx context.Context, r *layout.Reader) error {
	if l.keys != nil || l.encrypt != nil {
		return unexpected("key", "twice")
	}
	offer := keyOffer{protocol: l.game.data.Version.Protocol, salt: r.I64(), serverID: r.String(20), key: r.Bytes(384), authenticate: r.Bool()}
	keys, answer, err := offer.accept(l.options.Name)
	if err != nil {
		return err
	}
	if offer.authenticate {
		if err := l.authenticate(ctx, keys); err != nil {
			return err
		}
	}
	l.keys = keys
	l.send("key", func(w *wire.Writer) {
		w.Bytes(answer.key)
		w.Raw(answer.digest)
	})
	return nil
}

// apply switches the announced options on. The answer still travels in the old format.
func (l *loginState) apply(options uint8, answer string) error {
	encrypt, compress := options&encryptionOption != 0, options&compressionOption != 0
	if encrypt && l.keys == nil {
		return errors.New("the server switches encryption on without keys")
	}
	if compress && (l.threshold < 0 || l.Bot.threshold >= 0) {
		return errors.New("the server switches compression on without a new threshold")
	}
	l.send(answer, nil)
	if err := l.flush(); err != nil {
		return fmt.Errorf("write: %w", err)
	}
	if encrypt {
		l.encrypted(l.keys)
		l.keys = nil
	}
	if compress {
		l.compress(l.threshold)
	}
	return nil
}

// introduce sends what a client tells about itself without being asked.
func (b *Bot) introduce() {
	b.send("custom_payload", func(w *wire.Writer) {
		w.String("minecraft:brand")
		w.String("vanilla")
	})
	if b.game.habits.listsMods {
		b.send("custom_payload", func(w *wire.Writer) {
			w.String("minecraft:mod_list")
			w.VarInt(0)
		})
	}
	if len(b.options.Channels) > 0 {
		b.send("custom_payload", func(w *wire.Writer) {
			w.String("minecraft:register")
			w.Raw([]byte(strings.Join(b.options.Channels, "\x00")))
		})
	}
	b.send("client_information", func(w *wire.Writer) {
		const (
			fullChat     = 0
			allSkinParts = 0x7F
			rightHand    = 1
			allParticles = 0
		)
		w.String("en_us")
		w.I8(b.options.View)
		w.VarInt(fullChat)
		w.Bool(true)
		w.U8(allSkinParts)
		w.VarInt(rightHand)
		w.Bool(false)
		w.Bool(true)
		w.VarInt(allParticles)
	})
}

func (b *Bot) answerCookie(key string) {
	value, ok := b.cookies[key]
	b.send("cookie_response", func(w *wire.Writer) {
		w.String(key)
		w.Bool(ok)
		if ok {
			w.Bytes(value)
		}
	})
}

// plainJSON shows the text of a component in the JSON form that only the login state uses.
func plainJSON(s string) string {
	var v any
	if json.Unmarshal([]byte(s), &v) != nil {
		return s
	}
	switch v := v.(type) {
	case string:
		return v
	case map[string]any:
		for _, name := range []string{"text", "translate"} {
			if t, ok := v[name].(string); ok && t != "" {
				return t
			}
		}
	}
	return s
}
