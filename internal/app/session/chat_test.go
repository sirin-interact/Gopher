package session

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// notary vouches for every key whose voucher is "good".
type notary struct {
	missing atomic.Bool
	wait    chan struct{} // nil to answer at once
}

func (n *notary) Ready() bool { return !n.missing.Load() }

func (n *notary) Vouches(ctx context.Context, _, signature []byte) error {
	if n.wait != nil {
		select {
		case <-n.wait:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	switch string(signature) {
	case "good":
		return nil
	case "unknown":
		return errors.New("no network")
	}
	return port.ErrForged
}

func secured(strict bool) (*notary, func(*Options)) {
	n := &notary{}
	return n, func(o *Options) {
		o.Notary, o.Settings.Online, o.Settings.Secure, o.Settings.ChatLines = n, true, strict, -1
	}
}

var chatKey = sync.OnceValue(func() *rsa.PrivateKey {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		panic(err)
	}
	return key
})

// writer signs like a client that has seen some messages.
type writer struct {
	*client
	session *signed.Session
	next    int32
	seen    []*signed.Signature
	unsaid  int32
	clock   int64
}

func (c *client) introduce(voucher string) *writer {
	c.Helper()
	b, err := x509.MarshalPKIXPublicKey(&chatKey().PublicKey)
	if err != nil {
		c.Fatal(err)
	}
	w := &writer{client: c, clock: time.Now().UnixMilli(), session: &signed.Session{Expires: time.Now().Add(time.Hour).UnixMilli(), Key: b, Voucher: []byte(voucher)}}
	rand.Read(w.session.ID[:])
	c.push(in.ChatSession{Session: *w.session})
	return w
}

func (w *writer) sign(line string) (*signed.Message, signed.Seen) {
	w.Helper()
	w.clock++
	m := &signed.Message{Sender: w.Player.profile.ID, Session: w.session.ID, Index: w.next, Content: line, Time: w.clock, Salt: 1, Seen: w.seen}
	if err := m.Sign(chatKey()); err != nil {
		w.Fatal(err)
	}
	w.next++
	s := signed.Seen{Passed: w.unsaid, Sum: signed.Sum(w.seen)}
	for i := range w.seen {
		s.Shown |= 1 << (signed.Width - 1 - i)
	}
	w.unsaid = 0
	return m, s
}

func (w *writer) say(line string) {
	m, seen := w.sign(line)
	w.push(in.Chat{Text: line, Time: m.Time, Salt: m.Salt, Signature: m.Signature, Seen: seen})
}

func (w *writer) order(line, message string) {
	m, seen := w.sign(message)
	w.push(in.RunCommand{Line: line + " " + message, Signed: &in.Signed{Time: m.Time, Salt: m.Salt, Signatures: []*signed.Signature{m.Signature}, Seen: seen}})
}

// lines waits for n lines of chat, and shows how each of them came.
func (c *client) lines(n int) (list []string) {
	c.Helper()
	c.until(fmt.Sprintf("%d lines for %s", n, c.Login()), func() bool {
		for _, m := range c.read() {
			switch m := m.(type) {
			case *out.PlayerChat:
				line := "chat "
				if m.Proof != nil {
					line = "signed " + m.Proof.Content + " "
				}
				if m.Type == registry.None {
					line += "raw "
				}
				if m.Shown != nil {
					line += plainText(*m.Shown)
				} else {
					line += m.Content
				}
				list = append(list, line)
			case *out.DisguisedChat:
				list = append(list, "disguised "+plainText(m.Text))
			case *out.SystemChat:
				if line := plainText(m.Text); !strings.HasPrefix(line, "multiplayer.player.") {
					list = append(list, "system "+line)
				}
			}
		}
		return len(list) >= n
	})
	return list
}

func (c *client) expect(want ...string) {
	c.Helper()
	if got := c.lines(len(want)); !slices.Equal(got, want) {
		c.Errorf("%s got %q, want %q", c.Login(), got, want)
	}
}

func (w *writer) known() {
	w.Helper()
	w.until("the key of "+w.Login(), func() bool { return w.Player.proof.session != nil })
}

func TestSignedChat(t *testing.T) {
	for _, strict := range []bool{false, true} {
		t.Run(fmt.Sprint("strict ", strict), func(t *testing.T) {
			_, options := secured(strict)
			r := newRig(t, options)
			a, b := r.ready("A"), r.ready("B")
			if login := pick[*out.Login](a.got)[0]; login.SecureChat != strict || r.Status(t.Context(), port.StatusQuery{}).EnforcesSecure != strict {
				t.Errorf("the client is told %v", login.SecureChat)
			}
			w := a.introduce("good")
			w.known()
			info := pick[*out.PlayerInfo](b.read())
			if len(info) != 1 || info[0].Mask != tabSession || info[0].Entries[0].Session.ID != w.session.ID {
				t.Fatalf("others hear %+v", info)
			}
			a.read()
			w.say("hello")
			b.expect("signed hello hello")
			a.expect("signed hello hello")
			a.Speak("by a plugin")
			b.expect("disguised by a plugin")

			c := r.ready("C") // who comes later knows the key from the list
			found := false
			for _, m := range pick[*out.PlayerInfo](c.got) {
				for _, e := range m.Entries {
					found = found || e.ID == a.Player.profile.ID && e.Session != nil && e.Session.ID == w.session.ID
				}
			}
			if !found {
				t.Error("somebody new does not know the key")
			}

			r.plugin.chatting = func(_ context.Context, _ *Player, s *Said) error {
				switch s.Content.Value {
				case "change":
					s.Content = text.Plain("changed")
				case "format":
					line := text.Plain("[A] format")
					s.Line = &line
				case "secret":
					s.Cancelled = true
				}
				if s.Proof == nil {
					t.Error("the plugin gets no signature")
				}
				return nil
			}
			w.say("change")
			w.say("secret")
			w.say("format")
			w.say("again")
			b.lines(4 - 1)
			c.expect("signed change changed", "signed format raw [A] format", "signed again again")
		})
	}
}

func TestSeenMessages(t *testing.T) {
	_, options := secured(true)
	r := newRig(t, options)
	a, b := r.ready("A").introduce("good"), r.ready("B").introduce("good")
	a.known()
	b.known()
	for i := range 30 {
		a.say(fmt.Sprint(i))
		for _, w := range []*writer{a, b} {
			for _, m := range pick[*out.PlayerChat](w.waitChat()) {
				w.seen, w.unsaid = append(slices.Clip(w.seen), m.Proof.Signature), w.unsaid+1
				w.seen = w.seen[max(0, len(w.seen)-signed.Width):]
			}
		}
	}
	b.push(in.ChatSeen{Passed: 25})
	b.unsaid -= 25
	b.say("yes")
	list := pick[*out.PlayerChat](a.waitChat())
	if len(list) != 1 || list[0].Proof == nil || len(list[0].Proof.Seen) != signed.Width {
		t.Fatalf("got %+v", list)
	}
	b.push(in.ChatSeen{Passed: 25})
	r.steps(2)
	if why, closed := b.link.Closed(); !closed || plainText(why) != "multiplayer.disconnect.chat_validation_failed" {
		t.Errorf("somebody who has seen too much: %v", why)
	}
}

func (w *writer) waitChat() (list []out.Message) {
	w.until("chat", func() bool {
		list = w.read()
		return len(pick[*out.PlayerChat](list)) > 0
	})
	return list
}

func TestUnsignedChat(t *testing.T) {
	n, options := secured(true)
	r := newRig(t, options)
	a, b := r.ready("A"), r.ready("B")
	a.push(in.Chat{Text: "early"}) // a client needs a moment to fetch its key
	b.expect("disguised early")
	a.lines(1)
	a.Player.proof.since -= keyTime
	a.push(in.Chat{Text: "late"})
	a.expect("system chat.disabled.missingProfileKey")
	a.Speak("by a plugin")
	b.expect("disguised by a plugin")
	a.lines(1)

	w := a.introduce("good")
	w.known()
	w.next++
	w.say("a gap")
	w.say("then")
	a.expect("system chat.disabled.invalid_signature", "system chat.disabled.chain_broken")
	w = a.introduce("good")
	w.say("new key")
	b.expect("signed new key new key")
	a.lines(1)

	x := b.introduce("unknown")
	r.steps(2)
	x.say("still heard")
	a.expect("disguised still heard")
	r.ready("C").introduce("bad")
	r.until("a wrong key", func() bool {
		return r.log.has("C lost connection: multiplayer.disconnect.invalid_public_key_signature")
	})

	n.missing.Store(true)
	d := r.ready("D")
	if d.Player.proof.asked {
		t.Error("nobody can check anything, but chat has to be signed")
	}
	d.push(in.Chat{Text: "hi"})
	d.expect("chat hi")
	a.expect("disguised hi") // because its client accepts nothing else
}

// TestMarkInTheLog tells owners which lines nobody can prove.
func TestMarkInTheLog(t *testing.T) {
	for _, strict := range []bool{false, true} {
		_, options := secured(strict)
		r := newRig(t, options)
		r.plugin.chatting = func(_ context.Context, _ *Player, s *Said) error {
			switch s.Content.Value {
			case "change":
				s.Content = text.Plain("changed")
			case "format":
				s.Line = &text.Text{Value: "[A] format"}
			}
			return nil
		}
		a, b := r.ready("A"), r.ready("B")
		logs := func(want string) {
			t.Helper()
			a.lines(1)
			b.lines(1)
			r.log.mu.Lock()
			defer r.log.mu.Unlock()
			if !slices.Contains(r.log.lines, want) {
				t.Errorf("strict %v: no %q in %q", strict, want, r.log.lines)
			}
			r.log.lines = nil
		}
		a.push(in.Chat{Text: "early"})
		logs("[Not Secure] <A> early")
		a.push(in.Chat{Text: "format"})
		logs("[Not Secure] [A] format")
		w := a.introduce("good")
		w.known()
		w.say("hello")
		logs("<A> hello")
		w.say("change")
		logs("<A> changed")
		w.say("format")
		logs("[A] format")
		a.Speak("by a plugin")
		logs("[Not Secure] <A> by a plugin")

		const late = "A has signed a message more than 5 minutes ago"
		w = a.introduce("good")
		w.clock -= (5*time.Minute - 20*time.Second).Milliseconds()
		w.say("slow")
		logs("<A> slow")
		w = a.introduce("good")
		w.clock -= (5*time.Minute + time.Second).Milliseconds()
		w.say("late")
		b.expect("signed late late")
		a.lines(1)
		if !r.log.has("[Not Secure] <A> late") || !r.log.has(late) {
			t.Errorf("strict %v: a late message is logged as %q", strict, r.log.lines)
		}
	}
}

// TestWrongSignatures are refused, but not when a proxy may be the reason for them and nobody has to sign.
func TestWrongSignatures(t *testing.T) {
	for _, c := range []struct{ strict, direct bool }{{true, false}, {true, true}, {false, true}, {false, false}} {
		t.Run(fmt.Sprintf("%+v", c), func(t *testing.T) {
			_, options := secured(c.strict)
			r := newRig(t, func(o *Options) { options(o); o.Settings.Direct = c.direct })
			a, b := r.ready("A"), r.ready("B")
			w := a.introduce("good")
			w.known()
			w.next++
			w.say("a gap")
			w.say("then")
			if !c.strict && !c.direct {
				b.expect("disguised a gap", "disguised then")
				if r.log.has("cannot chat") || !r.log.has("[Not Secure] <A> then") {
					t.Errorf("log %q", r.log.lines)
				}
				return
			}
			w.order("me", "in a command")
			a.expect("system chat.disabled.invalid_signature", "system chat.disabled.chain_broken", "system chat.disabled.chain_broken")
			w = a.introduce("good")
			w.session.Expires = 1
			w.push(in.ChatSession{Session: *w.session})
			w.say("too old")
			a.expect("system chat.disabled.expiredProfileKey")
			if !r.log.has("A cannot chat: chat.disabled.expiredProfileKey") || !r.log.has("A cannot chat: chat.disabled.chain_broken") {
				t.Errorf("log %q", r.log.lines)
			}
			if list := b.read(); len(pick[*out.PlayerChat](list))+len(pick[*out.DisguisedChat](list)) != 0 || len(r.commands.lines) != 0 {
				t.Errorf("others hear %v, commands %q", list, r.commands.lines)
			}
		})
	}
}

// TestSpeechWithinCommands is not signed by clients, so nobody may ask for that.
func TestSpeechWithinCommands(t *testing.T) {
	_, options := secured(true)
	r := newRig(t, func(o *Options) { options(o); o.Settings.CommandLines = -1 })
	a, b := r.ready("A"), r.ready("B")
	r.commands.run = func(p *Player, line string) {
		if proof, ok := p.Vouched("hi"); ok {
			r.Chat(&out.PlayerChat{Sender: p.profile.ID, Content: line, Proof: proof}, r.Players())
		}
	}
	a.introduce("good").known()
	for _, line := range []string{"execute run say hi", "function a:b", "return run me hi", "sayings hi"} {
		a.push(in.RunCommand{Line: line})
		b.expect("disguised " + line)
		a.lines(1)
	}
	for _, line := range []string{"say hi", "me hi", "msg B hi", "tell B hi", "w B hi", "teammsg hi", "tm hi", "minecraft:say hi"} {
		a.push(in.RunCommand{Line: line})
		a.expect("system chat.disabled.invalid_command_signature")
	}
	if n := r.log.count("A has sent a command without the signature that it needs"); n != 8 {
		t.Errorf("%d lines in the log", n)
	}
}

// TestSlowKey holds back what a player says until its key is checked, and keeps the order.
func TestSlowKey(t *testing.T) {
	n, options := secured(true)
	n.wait = make(chan struct{})
	r := newRig(t, options)
	a, b := r.ready("A"), r.ready("B")
	r.commands.run = func(p *Player, line string) {
		if _, message, ok := strings.Cut(line, "me "); ok {
			if proof, ok := p.Vouched(message); ok {
				r.Chat(&out.PlayerChat{Sender: p.profile.ID, Content: message, Proof: proof}, r.Players())
			}
		}
	}
	w := a.introduce("good")
	w.order("me", "1")
	w.order("me", "2 2")
	w.push(in.RunCommand{Line: "home"})
	w.say("3")
	r.steps(3)
	if len(b.read()) != 0 || len(r.commands.lines) != 0 {
		t.Fatal("something overtakes the key")
	}
	close(n.wait)
	b.expect("signed 1 1", "signed 2 2 2 2", "signed 3 3")
	if !slices.Equal(r.commands.lines, []string{"A: me 1", "A: me 2 2", "A: home"}) {
		t.Errorf("commands: %q", r.commands.lines)
	}
	a.lines(3)

	r.plugin.command = func(_ *Player, line *string) bool { *line = strings.Replace(*line, "bad", "good", 1); return true }
	w.order("me", "bad")
	b.expect("disguised good")
	a.lines(1)
	r.plugin.command = nil
	a.push(in.RunCommand{Line: "me unsigned"})
	a.expect("system chat.disabled.invalid_command_signature")
	a.Order("me by a plugin")
	b.expect("disguised by a plugin")
	a.lines(1)
	w.order("me", "x")
	w.next++
	w.order("me", "wrong")
	b.expect("signed x x")
	a.expect("signed x x", "system chat.disabled.invalid_signature")
}

// TestLostMessages is about clients that do not get what the server sends, because a plugin holds it back.
func TestLostMessages(t *testing.T) {
	_, options := secured(false)
	r := newRig(t, options)
	a, b := r.ready("A").introduce("good"), r.ready("B").introduce("good")
	a.known()
	b.known()
	b.push(in.ChatSeen{Passed: 3})
	b.say("hello")
	a.expect("signed hello hello")
	a.say("hello")
	b.expect("disguised hello", "disguised hello")

	c := r.ready("C") // and this one never answers
	m := &out.PlayerChat{Sender: a.Player.profile.ID, Proof: &signed.Message{Session: a.session.ID, Content: "x", Signature: new(signed.Signature)}}
	for i := range mostWaiting + 1 {
		next := *m.Proof
		next.Index, next.Signature = int32(i+1), &signed.Signature{byte(i), byte(i >> 8)}
		r.Chat(&out.PlayerChat{Sender: m.Sender, Proof: &next}, []*Player{c.Player})
	}
	list := c.read()
	if n := len(pick[*out.PlayerChat](list)); n != mostWaiting || len(pick[*out.DisguisedChat](list)) != 1 || c.Gone() {
		t.Errorf("%d messages, gone: %v", n, c.Gone())
	}
}

// TestDeafReader has a client that never says what it has seen, although all chat is signed.
func TestDeafReader(t *testing.T) {
	_, options := secured(true)
	r := newRig(t, options)
	a, b := r.ready("A").introduce("good"), r.ready("B")
	a.known()
	for i := range int32(mostWaiting + 1) {
		m := &signed.Message{Session: a.session.ID, Index: i, Content: "x", Signature: &signed.Signature{byte(i), byte(i >> 8)}}
		r.Chat(&out.PlayerChat{Sender: a.Player.profile.ID, Proof: m}, []*Player{b.Player})
	}
	r.until("the end of B", b.Gone)
	if why, _ := b.link.Closed(); plainText(why) != "multiplayer.disconnect.too_many_pending_chats" {
		t.Errorf("B left with %v", why)
	}
}

// TestDeafReaderMayStay when a plugin wants that, and can go on with everything else.
func TestDeafReaderMayStay(t *testing.T) {
	_, options := secured(true)
	r := newRig(t, options)
	a, b := r.ready("A").introduce("good"), r.ready("B")
	a.known()
	asked, next := 0, int32(0)
	r.plugin.kicking = func(*Player, *text.Text) bool { asked++; return false }
	hears := func(n, proven, plain int) {
		t.Helper()
		for range n {
			m := &signed.Message{Session: a.session.ID, Index: next, Content: "x", Signature: &signed.Signature{byte(next), byte(next >> 8)}}
			r.Chat(&out.PlayerChat{Sender: a.Player.profile.ID, Proof: m}, []*Player{b.Player})
			next++
		}
		list := b.read()
		if x, y := len(pick[*out.PlayerChat](list)), len(pick[*out.DisguisedChat](list)); x != proven || y != plain {
			t.Errorf("B gets %d signed messages and %d others, want %d and %d", x, y, proven, plain)
		}
	}
	hears(mostWaiting+2, mostWaiting+1, 1)
	b.push(in.RunCommand{Line: "home"})
	r.steps(3)
	b.push(in.RunCommand{Line: "spawn"})
	r.step()
	hears(1, 0, 1)
	r.steps(3)
	if asked != 1 || b.Gone() || !slices.Equal(r.commands.lines, []string{"B: home", "B: spawn"}) {
		t.Errorf("asked %d times, gone %v, commands %q", asked, b.Gone(), r.commands.lines)
	}
	b.push(in.ChatSeen{Passed: mostWaiting + 1})
	r.step()
	hears(1, 1, 0)
	if asked != 1 {
		t.Errorf("asked %d times after the answer", asked)
	}
}

// TestOrderOfSignedMessages sends messages to somebody out of order, whose client would trust nothing any more.
func TestOrderOfSignedMessages(t *testing.T) {
	_, options := secured(false)
	r := newRig(t, options)
	a, b := r.ready("A").introduce("good"), r.ready("B")
	a.known()
	a.say("one")
	a.say("two")
	first, second := b.lines(2), pick[*out.PlayerChat](b.got)
	if len(first) != 2 {
		t.Fatal(first)
	}
	one, two := second[0].Proof.Signature[:], second[1].Proof.Signature[:]
	quote := func(proof []byte, line string) {
		m := &out.PlayerChat{Type: registry.None}
		m.Shown = &text.Text{Value: line}
		b.Quote(proof, m)
	}
	quote(one, "one")
	quote(two, "two")
	quote(two, "2")
	quote(nil, "nobody")
	b.expect("disguised one", "signed two raw two", "disguised 2", "disguised nobody")
	c := r.ready("C")
	m := &out.PlayerChat{Type: registry.None, Shown: &text.Text{Value: "[A] two"}}
	c.Quote(two, m)
	c.expect("signed two raw [A] two")
}

func TestManySigners(t *testing.T) {
	_, options := secured(true)
	r := newRig(t, options)
	var list []*writer
	for i := range 8 {
		list = append(list, r.ready(fmt.Sprint("P", i)).introduce("good"))
	}
	for _, w := range list {
		w.known()
	}
	for i := range 5 {
		for _, w := range list {
			w.say(fmt.Sprint(i))
		}
	}
	for _, w := range list {
		next := map[[16]byte]int32{}
		count := 0
		r.until("all messages", func() bool {
			for _, m := range pick[*out.PlayerChat](w.read()) {
				if m.Proof == nil || m.Proof.Index != next[m.Sender] {
					t.Fatalf("%s got %+v", w.Login(), m)
				}
				next[m.Sender]++
				count++
			}
			return count == 40
		})
	}
}

func TestNamesInChat(t *testing.T) {
	teams := false
	here := func(p *Player) {
		if p.gone {
			t.Error("asked about somebody who has left")
		}
	}
	r := newRig(t, func(o *Options) {
		o.NameOf = func(p *Player) text.Text { here(p); return text.Plain("[Red] " + p.profile.Name) }
		o.TeamNames = func(p *Player) bool { here(p); return teams }
	})
	a, b := r.ready("A"), r.ready("B")
	for _, c := range []struct {
		teams, leaves bool
		want          string
	}{{false, false, "A"}, {true, false, "[Red] A"}, {true, true, "[Red] A"}} {
		teams = c.teams
		a.Speak("hi")
		if c.leaves {
			a.Kick(text.Plain("enough"))
		}
		var names []string
		b.until("a line", func() bool {
			for _, m := range b.read() {
				switch m := m.(type) {
				case *out.PlayerChat:
					names = append(names, plainText(m.Name))
				case *out.DisguisedChat:
					names = append(names, plainText(m.Name))
				}
			}
			return len(names) > 0
		})
		if !slices.Equal(names, []string{c.want}) {
			t.Errorf("%+v: chat calls the player %q", c, names)
		}
		r.log.mu.Lock()
		if !slices.Contains(r.log.lines, "[Not Secure] <"+c.want+"> hi") {
			t.Errorf("%+v: log %q", c, r.log.lines)
		}
		r.log.lines = nil
		r.log.mu.Unlock()
	}
}
