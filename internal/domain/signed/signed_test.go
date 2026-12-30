package signed

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	mathrand "math/rand/v2"
	"slices"
	"testing"
)

func newKey(t *testing.T) (*rsa.PrivateKey, *Session) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	b, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return key, &Session{ID: [16]byte{1, 2, 3}, Expires: 1000_000, Key: b}
}

func TestChain(t *testing.T) {
	key, session := newKey(t)
	player := [16]byte{9}
	next := int32(0)
	say := func(text string, at int64) *Message {
		m := &Message{Sender: player, Session: session.ID, Index: next, Content: text, Time: at, Salt: 7}
		if err := m.Sign(key); err != nil {
			t.Fatal(err)
		}
		next++
		return &Message{Content: text, Time: at, Salt: 7, Signature: m.Signature} // what arrives
	}
	fresh := func() *Chain {
		next = 0
		c, err := NewChain(player, session)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	expect := func(what string, got, want error) {
		t.Helper()
		if !errors.Is(got, want) {
			t.Errorf("%s: %v, want %v", what, got, want)
		}
	}

	c := fresh()
	first := say("hello", 5000)
	expect("first", c.Check(first, 0), nil)
	if first.Sender != player || first.Session != session.ID || first.Index != 0 {
		t.Errorf("the first message got the place %+v", first)
	}
	expect("not signed", c.Check(&Message{Content: "x", Time: 5000}, 0), ErrMissing)
	expect("in the same second", c.Check(say("again", 5000), 0), nil)
	command := say("a b  c", 6000)
	command.Content = ""
	expect("in a command", c.CheckEnd(command, "msg Bob a b  c", 0), nil)
	if command.Content != "a b  c" || command.Index != 2 {
		t.Errorf("got %+v", command)
	}
	expect("late", c.Check(say("late", 7000), 2000_000), ErrExpired)
	next--
	expect("changed", c.Check(&Message{Content: "changed", Time: 7000, Salt: 7, Signature: say("real", 7000).Signature}, 0), ErrInvalid)
	expect("after a wrong one", c.Check(say("fine", 8000), 0), ErrBroken)

	c = fresh()
	expect("first", c.Check(say("a", 5000), 0), nil)
	expect("from the past", c.Check(say("b", 4999), 0), ErrOrder)
	c = fresh()
	first = say("a", 1)
	say("lost", 2)
	expect("first", c.Check(first, 0), nil)
	expect("with a gap", c.Check(say("c", 3), 0), ErrInvalid)
	c = fresh()
	command = say("not there", 1)
	expect("another command", c.CheckEnd(command, "msg Bob hello", 0), ErrInvalid)

	if _, err := NewChain(player, &Session{Key: []byte("nonsense")}); err == nil {
		t.Error("nonsense is a key")
	}
	small, _ := rsa.GenerateKey(rand.Reader, 1024)
	b, _ := x509.MarshalPKIXPublicKey(&small.PublicKey)
	if _, err := NewChain(player, &Session{Key: b}); err == nil {
		t.Error("a short key is accepted")
	}
}

func TestLate(t *testing.T) {
	const minute = 60_000
	m := &Message{Time: 10 * minute}
	for now, late := range map[int64]bool{0: false, 15 * minute: false, 15*minute + 1: true} {
		if m.Late(now) != late {
			t.Errorf("late at %d: %v", now, !late)
		}
	}
}

func some(n int) (list []*Signature) {
	for range n {
		s := new(Signature)
		rand.Read(s[:])
		list = append(list, s)
	}
	return list
}

func TestWindow(t *testing.T) {
	var w Window
	if list, ok := w.Take(Seen{Sum: 1}); !ok || len(list) != 0 {
		t.Fatal("a client that has seen nothing is wrong")
	}
	if _, ok := w.Take(Seen{Shown: 1 << 19}); ok {
		t.Error("the client has seen what nobody sent")
	}
	w = Window{}
	s := some(30)
	for _, x := range s[:3] {
		w.Add(x)
		w.Add(x)
	}
	if w.Waiting() != 3 || w.Pass(4) || w.Pass(-1) || !w.Pass(1) || w.Waiting() != 2 {
		t.Fatal("wrong count")
	}
	list, ok := w.Take(Seen{Passed: 2, Shown: 5 << 17, Sum: Sum([]*Signature{s[0], s[2]})})
	if !ok || !slices.Equal(list, []*Signature{s[0], s[2]}) {
		t.Fatalf("%v, %d messages", ok, len(list))
	}
	if _, ok := w.Take(Seen{Shown: 7 << 17}); ok {
		t.Error("the client has seen what it had not before")
	}
	if _, ok := w.Take(Seen{Shown: 1 << 19}); ok {
		t.Error("the client has forgotten a message")
	}
	w = Window{}
	for _, x := range s {
		w.Add(x)
	}
	wrong := Sum(s[10:]) + 1
	if wrong == 0 { // which means that the client says nothing
		wrong++
	}
	if _, ok := w.Take(Seen{Passed: 30, Shown: 1<<20 - 1, Sum: wrong}); ok {
		t.Error("a wrong sum was accepted")
	}
	w = Window{}
	for _, x := range s {
		w.Add(x)
	}
	if list, ok := w.Take(Seen{Passed: 30, Shown: 1<<20 - 1, Sum: Sum(s[10:])}); !ok || !slices.Equal(list, s[10:]) {
		t.Error("the last ones are wrong")
	}
}

// TestCache compares with the plain description: the message, what its sender has seen, the newest first, and then the rest.
func TestCache(t *testing.T) {
	r := mathrand.New(mathrand.NewPCG(1, 2))
	var c Cache
	var want []*Signature
	for round := range 400 {
		m := &Message{Signature: some(1)[0]}
		for range r.IntN(Width + 1) {
			if s := some(1)[0]; len(want) > 0 && r.IntN(4) > 0 {
				*s = *want[r.IntN(len(want))] // another object
				if !slices.ContainsFunc(m.Seen, func(o *Signature) bool { return *o == *s }) {
					m.Seen = append(m.Seen, s)
				}
			} else {
				m.Seen = append(m.Seen, s)
			}
		}
		next := []*Signature{m.Signature}
		for _, s := range slices.Backward(m.Seen) {
			next = append(next, s)
		}
		for _, s := range want {
			if !slices.ContainsFunc(next, func(o *Signature) bool { return *o == *s }) {
				next = append(next, s)
			}
		}
		want = next[:min(len(next), 128)]
		c.Push(m)
		for i, s := range want {
			if c.Find(s) != i || *c.At(i) != *s {
				t.Fatalf("round %d: number %d is %d", round, i, c.Find(s))
			}
		}
	}
	if c.Find(some(1)[0]) != -1 || c.At(-1) != nil || c.At(128) != nil {
		t.Error("found something that is not there")
	}
}

func BenchmarkCache(b *testing.B) {
	var c Cache
	s := some(200)
	for i := range 200 - Width {
		c.Push(&Message{Seen: s[i : i+Width], Signature: s[i+Width]})
	}
	m := &Message{Seen: s[200-Width:], Signature: some(1)[0]}
	for b.Loop() {
		for _, x := range m.Seen {
			c.Find(x)
		}
		c.Push(m)
	}
}
