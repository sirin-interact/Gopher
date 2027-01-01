// Package signed holds what players sign, so that others can check who said something.
package signed

import (
	"crypto"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/binary"
	"errors"
	"strings"
)

const (
	Size  = 256 // of a signature
	Width = 20  // how many messages a client names as the last it has seen
)

type Signature [Size]byte

// Session is the key with which a player signs until it leaves or has another one. The account service vouches for the key.
type Session struct {
	ID      [16]byte
	Expires int64  // Unix time in milliseconds
	Key     []byte // DER
	Voucher []byte // the signature of the account service
}

// Claim is what the account service has signed: that the key belongs to the player.
func (s *Session) Claim(player [16]byte) []byte {
	return append(binary.BigEndian.AppendUint64(player[:len(player):len(player)], uint64(s.Expires)), s.Key...)
}

func (s *Session) Expired(now int64) bool { return s.Expires < now }

// Message is something said and the proof who said it. The first message of a session has the index 0.
type Message struct {
	Sender, Session [16]byte
	Index           int32
	Content         string
	Time, Salt      int64 // Time is in milliseconds, of which only the full seconds are signed
	Seen            []*Signature
	Signature       *Signature
}

const mostDelay = 5 * 60 * 1000 // milliseconds

// Late reports whether a message comes so long after it was signed that it proves little, for example because a clock is wrong.
func (m *Message) Late(now int64) bool { return now-m.Time > mostDelay }

func (m *Message) digest() (sum [sha256.Size]byte) {
	const version = 1
	seconds := m.Time / 1000
	if m.Time%1000 < 0 {
		seconds--
	}
	// Reuse a small buffer for the header and the UTF-8 bytes of long
	// commands. The signatures are already in the form the hash needs.
	var block [512]byte
	b := binary.BigEndian.AppendUint32(block[:0], version)
	b = append(append(b, m.Sender[:]...), m.Session[:]...)
	b = binary.BigEndian.AppendUint32(b, uint32(m.Index))
	b = binary.BigEndian.AppendUint64(b, uint64(m.Salt))
	b = binary.BigEndian.AppendUint64(b, uint64(seconds))
	b = binary.BigEndian.AppendUint32(b, uint32(len(m.Content)))
	h := sha256.New()
	body := m.Content
	for len(body) > len(block)-len(b) {
		n := copy(block[len(b):], body)
		h.Write(block[:])
		b, body = block[:0], body[n:]
	}
	h.Write(append(b, body...))
	h.Write(binary.BigEndian.AppendUint32(block[:0], uint32(len(m.Seen))))
	for _, s := range m.Seen {
		h.Write(s[:])
	}
	h.Sum(sum[:0])
	return sum
}

// Sign needs a key of 2048 bits.
func (m *Message) Sign(key *rsa.PrivateKey) error {
	sum := m.digest()
	b, err := rsa.SignPKCS1v15(nil, key, crypto.SHA256, sum[:])
	if err != nil {
		return err
	}
	if len(b) != Size {
		return errKey
	}
	m.Signature = (*Signature)(b)
	return nil
}

func (m *Message) Verify(key *rsa.PublicKey) bool {
	sum := m.digest()
	return m.Signature != nil && rsa.VerifyPKCS1v15(key, crypto.SHA256, sum[:], m.Signature[:]) == nil
}

var errKey = errors.New("the key does not have 2048 bits of RSA")

// These say why nobody can be sure who said something.
var (
	ErrMissing = errors.New("not signed")
	ErrExpired = errors.New("the key has expired")
	ErrBroken  = errors.New("an earlier message was wrong")
	ErrOrder   = errors.New("older than the message before")
	ErrInvalid = errors.New("wrong signature")
)

// Chain checks that the messages of a session follow each other without a gap. After a wrong one nothing is right any more.
type Chain struct {
	player  [16]byte
	session *Session
	key     *rsa.PublicKey
	next    int32
	latest  int64
	broken  bool
}

func NewChain(player [16]byte, s *Session) (*Chain, error) {
	parsed, err := x509.ParsePKIXPublicKey(s.Key)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*rsa.PublicKey)
	if !ok || key.Size() != Size {
		return nil, errKey
	}
	return &Chain{player: player, session: s, key: key}, nil
}

// Check fills in the place of the next message.
func (c *Chain) Check(m *Message, now int64) error { return c.check(m, now, m.Verify) }

// mostWords is how far into a command its message may begin.
const mostWords = 32

// CheckEnd finds out which end of a command was signed, since only the last argument can be a message.
func (c *Chain) CheckEnd(m *Message, command string, now int64) error {
	return c.check(m, now, func(key *rsa.PublicKey) bool {
		for range mostWords {
			_, rest, more := strings.Cut(command, " ")
			if !more {
				return false
			}
			command, m.Content = rest, rest
			if m.Verify(key) {
				return true
			}
		}
		return false
	})
}

func (c *Chain) check(m *Message, now int64, verify func(*rsa.PublicKey) bool) error {
	switch {
	case m.Signature == nil:
		return ErrMissing
	case c.session.Expired(now):
		return ErrExpired
	case c.broken:
		return ErrBroken
	}
	if m.Time < c.latest {
		c.broken = true
		return ErrOrder
	}
	m.Sender, m.Session, m.Index = c.player, c.session.ID, c.next
	if !verify(c.key) {
		c.broken = true
		return ErrInvalid
	}
	c.next, c.latest = c.next+1, m.Time
	return nil
}

// Break makes every message wrong that is still to come.
func (c *Chain) Break() { c.broken = true }
