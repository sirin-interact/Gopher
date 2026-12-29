package client

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"fmt"
	mathrand "math/rand/v2"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const (
	certificateLife = 48 * time.Hour
	mostUnanswered  = 64 // messages after which a client says that it has them
)

// chatKey signs the chat of all bots.
var chatKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 8*signed.Size)
	if err != nil {
		panic("client: chat key: " + err.Error())
	}
	return key
})

// letters is what a client knows about signed chat.
type letters struct {
	strict bool // the server says that all chat is signed
	own    *signed.Session
	next   int32

	seen   []sight // the last ones, the oldest first
	unsaid int32   // how many of them the server has not heard of
	last   *signed.Signature
	known  signed.Cache
	others map[[16]byte]*writer
}

type sight struct {
	signature *signed.Signature // nil when it was not shown
	told      bool
}

type writer struct {
	session *signed.Session
	key     *rsa.PublicKey
	last    *Message
}

// Introduce sends a key for signed chat, as clients with an account do right after joining, or a new one later.
func (b *Bot) Introduce() error {
	if b.options.Account == nil || b.options.Account.Vouch == nil {
		return errors.New("the bot has no account that could vouch for a key")
	}
	return b.act(func() error { b.introduceInPlay(); return nil })
}

// AllSigned reports whether the server has said that all chat has to be signed.
func (b *Bot) AllSigned() (strict bool) {
	b.act(func() error { strict = b.letters.strict; return nil })
	return strict
}

func (b *Bot) introduceInPlay() {
	public, err := x509.MarshalPKIXPublicKey(&chatKey().PublicKey)
	if err != nil {
		panic("client: chat key: " + err.Error())
	}
	s := &signed.Session{Expires: time.Now().Add(certificateLife).UnixMilli(), Key: public, Voucher: []byte{0}}
	rand.Read(s.ID[:])
	if vouch := b.options.Account.Vouch; vouch != nil {
		s.Voucher = vouch(s.Claim(b.uuid))
	}
	b.letters.own, b.letters.next = s, 0
	b.send("chat_session_update", func(w *wire.Writer) {
		w.UUID(s.ID)
		w.I64(s.Expires)
		w.Bytes(s.Key)
		w.Bytes(s.Voucher)
	})
}

// sign makes the next message, and tells which ones the bot has seen before. Without a key it stays unsigned.
func (b *Bot) sign(text string) (*signed.Message, signed.Seen) {
	l := &b.letters
	m := &signed.Message{Sender: b.uuid, Content: text, Time: time.Now().UnixMilli(), Salt: mathrand.Int64()}
	seen := signed.Seen{Passed: l.unsaid}
	l.unsaid = 0
	for i := range l.seen {
		if s := &l.seen[i]; s.signature != nil {
			s.told = true
			m.Seen = append(m.Seen, s.signature)
			seen.Shown |= 1 << (signed.Width - len(l.seen) + i)
		}
	}
	seen.Sum = signed.Sum(m.Seen)
	if l.own != nil {
		m.Session, m.Index = l.own.ID, l.next
		if err := m.Sign(chatKey()); err != nil {
			panic("client: chat signature: " + err.Error())
		}
		l.next++
	}
	return m, seen
}

func writeSeen(w *wire.Writer, s signed.Seen) {
	w.VarInt(s.Passed)
	w.U8(uint8(s.Shown))
	w.U8(uint8(s.Shown >> 8))
	w.U8(uint8(s.Shown >> 16))
	w.I8(s.Sum)
}

// sees notes a signed message like a client does.
func (b *Bot) sees(s *signed.Signature, shown bool) {
	l := &b.letters
	if l.last != nil && *l.last == *s {
		return
	}
	l.last = s
	if !shown {
		s = nil
	}
	l.seen = append(l.seen, sight{signature: s})
	l.seen = l.seen[max(0, len(l.seen)-signed.Width):]
	if l.unsaid++; l.unsaid > mostUnanswered && !b.options.Deaf {
		b.send("chat_ack", func(w *wire.Writer) { w.VarInt(l.unsaid) })
		l.unsaid = 0
	}
}

func (b *Bot) readSession(r *layout.Reader, id [16]byte) error {
	if !r.Bool() {
		delete(b.letters.others, id)
		return nil
	}
	s := &signed.Session{ID: r.UUID(), Expires: r.I64(), Key: slices.Clone(r.Bytes(512)), Voucher: slices.Clone(r.Bytes(4096))}
	if r.Err() != nil {
		return nil
	}
	if a := b.options.Account; a != nil && a.Trust != nil {
		if err := a.Trust(s.Claim(id), s.Voucher); err != nil {
			return fmt.Errorf("the chat key of %x: %w", id, err)
		}
	}
	key, err := x509.ParsePKIXPublicKey(s.Key)
	if err != nil {
		return fmt.Errorf("the chat key of %x: %w", id, err)
	}
	if b.letters.others == nil {
		b.letters.others = map[[16]byte]*writer{}
	}
	b.letters.others[id] = &writer{session: s, key: key.(*rsa.PublicKey)}
	return nil
}

// readSigned reads the parts of a message that are signed, or could be.
func (b *Bot) readSigned(r *layout.Reader, sender [16]byte) (*signed.Message, error) {
	m := &signed.Message{Sender: sender, Index: r.VarInt()}
	if r.Bool() {
		s := signed.Signature(r.Take(signed.Size))
		m.Signature = &s
	}
	m.Content, m.Time, m.Salt = r.String(maxChat), r.I64(), r.I64()
	for range r.VarInt() {
		if i := r.VarInt(); i > 0 {
			s := b.letters.known.At(int(i) - 1)
			if s == nil {
				return nil, fmt.Errorf("%w: no signature has the number %d", errOrder, i-1)
			}
			m.Seen = append(m.Seen, s)
		} else {
			s := signed.Signature(r.Take(signed.Size))
			m.Seen = append(m.Seen, &s)
		}
	}
	return m, r.Err()
}

// check does what a client does before it shows a message.
func (b *Bot) check(m *signed.Message, shown Message) error {
	w := b.letters.others[m.Sender]
	switch {
	case m.Signature == nil && w == nil && !b.letters.strict:
		return nil
	case m.Signature == nil:
		return fmt.Errorf("%w: %q is not signed", errOrder, m.Content)
	case w == nil:
		return fmt.Errorf("%w: %q is signed with an unknown key", errOrder, m.Content)
	}
	m.Session = w.session.ID
	if !m.Verify(w.key) {
		return fmt.Errorf("%w: the signature of %q is wrong", errOrder, m.Content)
	}
	if w.last != nil && m.Index <= w.last.proof.Index && (*m.Signature != *w.last.proof.Signature || shown.Text != w.last.Text) {
		return fmt.Errorf("%w: message %d of %x came after message %d", errOrder, m.Index, m.Sender, w.last.proof.Index)
	}
	shown.proof = m
	w.last = &shown
	b.letters.known.Push(m)
	b.sees(m.Signature, true)
	return nil
}
