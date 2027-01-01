package session

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// caller is a connection whose client is being configured.
type caller struct {
	addr netip.AddrPort
	mu   sync.Mutex
	got  []out.Message
	why  text.Text
}

func (c *caller) Remote() netip.AddrPort { return c.addr }
func (c *caller) Close(why text.Text)    { c.mu.Lock(); c.why = why; c.mu.Unlock() }
func (c *caller) Send(m out.Message) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.got = append(c.got, m)
	return nil
}

// visit lets somebody who was admitted pass through the configuration.
func (r *rig) visit(a port.LoginAttempt, again bool) (port.Visit, func(context.Context) error) {
	v := r.Receive(&caller{addr: a.Remote}, again)
	return v, func(ctx context.Context) (err error) {
		r.Helper()
		r.during(func() {
			err = v.Prepare(ctx, port.Player{Profile: a.Profile, Settings: in.Settings{ViewDistance: 10}, Brand: "vanilla"})
		})
		return err
	}
}

func (r *rig) enter(a port.LoginAttempt) *client {
	r.Helper()
	c, err := r.connect(context.Background(), a, in.Settings{ViewDistance: 10})
	if err != nil {
		r.Fatal(err)
	}
	return c
}

func TestVisit(t *testing.T) {
	r := newRig(t, nil)
	a := r.attempt("Steve")
	a.Host, a.Transferred = "play.example", true
	r.store.Save(context.Background(), a.Profile.ID, nbt.NewCompound().Put("health", float32(3)))
	r.admit(a)
	var words []string
	var ends []bool
	r.plugin.heard = func(v *Visitor, m in.Message) { words = append(words, string(m.(in.Payload).Channel)) }
	r.plugin.departed = func(_ *Visitor, joined bool) { ends = append(ends, joined) }
	r.plugin.configuring = func(_ context.Context, v *Visitor) error {
		if v.Again() || v.Attempt().Host != "play.example" || !v.Attempt().Transferred || v.Player().Brand != "vanilla" || !slices.Equal(v.Channels(), []string{"a:b", "c:d"}) {
			t.Errorf("%+v, %+v, %v", v.Attempt(), v.Player(), v.Channels())
		}
		return v.Send(&out.ClearChat{})
	}
	r.plugin.arriving = func(v *Visitor, at Place) (func(*Place), text.Text, error) {
		at.Pos.X += 5
		return func(to *Place) { to.Pos = at.Pos }, text.Text{}, nil
	}
	v, prepare := r.visit(a, false)
	v.Hear(in.Payload{Channel: "minecraft:register", Data: []byte("a:b\x00c:d\x00e:f")})
	v.Hear(in.Payload{Channel: "minecraft:unregister", Data: []byte("e:f")})
	if err := prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	v.Over(nil)
	c := r.enter(a)
	r.step()
	if !slices.Equal(c.Channels(), []string{"a:b", "c:d"}) {
		t.Errorf("in the game Steve listens to %v", c.Channels())
	}
	if at := c.Body().Body.Pos.X; at != 13 || !c.Transferred() {
		t.Errorf("Steve begins at %v, transferred: %v", at, c.Transferred())
	}
	if n := r.store.loads.Load(); n != 1 {
		t.Errorf("the data was read %d times", n)
	}
	if !slices.Equal(ends, []bool{true}) || len(words) != 2 {
		t.Errorf("ends %v, heard %q", ends, words)
	}
	if len(r.doorstep) != 0 || len(r.saves.loans) != 0 {
		t.Error("something is left over")
	}
}

// TestVisitorKickedAsHeJoins: plugins hear once that he leaves, from the game and not from the configuration.
func TestVisitorKickedAsHeJoins(t *testing.T) {
	r := newRig(t, nil)
	var ends []bool
	left := 0
	r.plugin.departed = func(_ *Visitor, joined bool) { ends = append(ends, joined) }
	r.plugin.joined = func(p *Player, _ *text.Text) { p.Kick(text.Plain("not today")) }
	r.plugin.left = func(*Player, *text.Text) { left++ }
	a := r.attempt("Steve")
	r.admit(a)
	v, prepare := r.visit(a, false)
	if err := prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	v.Over(nil)
	if _, err := r.connect(context.Background(), a, in.Settings{}); !errors.Is(err, errGone) {
		t.Errorf("the connection hears %v", err)
	}
	r.step()
	if left != 1 || !slices.Equal(ends, []bool{true}) {
		t.Errorf("left %d times, the visit ends %v", left, ends)
	}
	r.checkEmpty()
}

// TestNewerDataOfVisitors: what somebody has played on another connection meanwhile must not get lost.
func TestNewerDataOfVisitors(t *testing.T) {
	r := newRig(t, nil)
	a, b := r.attempt("Steve"), r.attempt("Steve")
	r.admit(a)
	r.admit(b)
	first, prepare := r.visit(a, false)
	if err := prepare(context.Background()); err != nil {
		t.Fatal(err)
	}
	other := r.enter(b)
	other.Body().Body.Pos.X = 77
	other.Kick(text.Plain("bye"))
	first.Over(nil)
	if c := r.enter(a); c.Gone() || c.Body().Body.Pos.X != 77 {
		t.Errorf("Steve begins at %v", c.Body().Body.Pos)
	}
}

// TestWhoIsReadyFirstStays: of two connections with one name that are being configured at the same time, the slower one is refused.
func TestWhoIsReadyFirstStays(t *testing.T) {
	for _, prepared := range []bool{false, true} { // the slower one, before the other is in the game
		r := newRig(t, nil)
		asked := 0
		r.plugin.kicking = func(*Player, *text.Text) bool { asked++; return true }
		var ends []bool
		r.plugin.departed = func(_ *Visitor, joined bool) { ends = append(ends, joined) }
		a, b := r.attempt("Steve"), r.attempt("Steve")
		r.admit(a)
		r.admit(b)
		slow, prepare := r.visit(b, false)
		if prepared {
			if err := prepare(context.Background()); err != nil {
				t.Fatal(err)
			}
			slow.Over(nil)
		}
		quick := r.enter(a)
		var err error
		if prepared {
			_, err = r.connect(context.Background(), b, in.Settings{})
		} else {
			err = prepare(context.Background())
			slow.Over(err)
		}
		r.step()
		if reasonOf(err) != sameName || quick.Gone() || r.Online() != 1 || asked != 0 || !slices.Equal(ends, []bool{false}) {
			t.Errorf("prepared %v: the slower one hears %v, the other is gone: %v, %d online, %d questions, ends %v", prepared, err, quick.Gone(), r.Online(), asked, ends)
		}
		quick.Closed(nil)
		r.step()
		if len(r.saves.loans) != 0 {
			t.Error("data is still lent")
		}
		r.checkEmpty()
	}
}

// TestWaitsForWhoIsKept: a plugin keeps somebody whose name comes in again. Then the next one has to wait until he goes.
func TestWaitsForWhoIsKept(t *testing.T) {
	r := newRig(t, nil)
	first := r.ready("Steve")
	var asked []string
	r.plugin.kicking = func(_ *Player, why *text.Text) bool { asked = append(asked, plainText(*why)); return false }
	type answer struct {
		ok  bool
		err error
	}
	knock := func(ctx context.Context) (port.LoginAttempt, chan answer) {
		a, came, before := r.attempt("Steve"), make(chan answer, 1), len(asked)
		go func() {
			v, err := r.Admit(ctx, a)
			came <- answer{v.OK, err}
		}()
		r.until("the question", func() bool { return len(asked) > before })
		return a, came
	}
	ctx, giveUp := context.WithCancel(context.Background())
	lost, gaveUp := knock(ctx)
	a, came := knock(context.Background())
	for range 5 {
		time.Sleep(time.Millisecond)
		r.step()
	}
	if len(gaveUp)+len(came) != 0 || first.Gone() {
		t.Fatalf("somebody does not wait, or the first one is gone: %v", first.Gone())
	}
	giveUp()
	if x := <-gaveUp; x.ok || !errors.Is(x.err, context.Canceled) {
		t.Errorf("who gives up hears %+v", x)
	}
	if _, err := r.connect(context.Background(), lost, in.Settings{}); err == nil {
		t.Error("who has given up comes in")
	}
	first.Body().Body.Pos.X = 77
	first.Closed(nil)
	r.until("the next one", func() bool { return len(came) > 0 })
	if x := <-came; !x.ok || x.err != nil {
		t.Fatalf("the next one hears %+v", x)
	}
	next := r.enter(a)
	if !first.Gone() || next.pos().X != 77 || r.Online() != 1 || !slices.Equal(asked, []string{sameName, sameName}) {
		t.Errorf("the next one is at %v, %d online, plugins were asked about %q", next.pos(), r.Online(), asked)
	}
	next.Closed(nil)
	r.step()
	r.checkEmpty()
}

func TestVisitorsSentAway(t *testing.T) {
	r := newRig(t, nil)
	var ends []bool
	r.plugin.departed = func(_ *Visitor, joined bool) { ends = append(ends, joined) }
	r.plugin.arriving = func(*Visitor, Place) (func(*Place), text.Text, error) { return nil, text.Plain("not today"), nil }
	a := r.attempt("Steve")
	if _, prepare := r.visit(a, false); prepare(context.Background()) == nil {
		t.Error("nobody has let Steve in")
	}
	r.admit(a)
	v, prepare := r.visit(a, false)
	err := prepare(context.Background())
	var why interface{ Reason() text.Text }
	if !errors.As(err, &why) || plainText(why.Reason()) != "not today" || !r.log.has("Steve[/10.0.0.1:1] was not let in: not today") {
		t.Error(err)
	}
	v.Over(err)
	r.step()
	if len(ends) != 1 || ends[0] || len(r.saves.loans) != 0 {
		t.Errorf("ends %v", ends)
	}
	if _, err := r.connect(context.Background(), a, in.Settings{}); err == nil {
		t.Error("Steve joins all the same")
	}
}

// TestHeldVisitor: who comes back from the game stays until a plugin lets him go on.
func TestHeldVisitor(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.given.host = "play.example"
	c.Body().Body.Pos.X = 42
	c.push(in.Payload{Channel: "minecraft:register", Data: []byte("a:b\x00c:d")}, in.Payload{Channel: "minecraft:unregister", Data: []byte("a:b")})
	r.step()
	c.Reconfigure()
	r.step()
	a := port.LoginAttempt{Profile: c.Profile(), Remote: c.link.Addr}
	var held *Visitor
	r.plugin.configuring = func(_ context.Context, v *Visitor) error { held = v; return nil }
	v, prepare := r.visit(a, true)
	short, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if err := prepare(short); !errors.Is(err, context.DeadlineExceeded) {
		t.Error(err)
	}
	held.Release()
	held.Release()
	if err := prepare(context.Background()); err != nil || held.Attempt().Host != "play.example" {
		t.Error(err, held.Attempt())
	}
	v.Over(nil)
	if c := r.enter(a); c.Body().Body.Pos.X != 42 || !slices.Equal(c.Channels(), []string{"c:d"}) {
		t.Errorf("Steve comes back at %v and listens to %v", c.Body().Body.Pos, c.Channels())
	}
}

// TestVisitorsLeaveWithTheServer: the plugin that would let somebody go on may be gone together with its host.
func TestVisitorsLeaveWithTheServer(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("Steve")
	c.Reconfigure()
	r.step()
	outside := &caller{addr: c.link.Addr}
	v := r.Receive(outside, true)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- v.Prepare(ctx, port.Player{Profile: c.Profile()}) }()
	r.Accept(false)
	r.Disconnect(text.Plain("plugins start again"))
	outside.mu.Lock()
	why := plainText(outside.why)
	outside.mu.Unlock()
	if why != "plugins start again" {
		t.Errorf("the visitor was told %q", why)
	}
	cancel()
	err := <-done
	v.Over(err)
	if len(r.visitors) != 0 {
		t.Error("the visitor is still known")
	}
}

// TestFloodOfAVisitor: plugins hear of everything that somebody sends, in order, but no tick has to wait for all of it.
func TestFloodOfAVisitor(t *testing.T) {
	r := newRig(t, nil)
	a := r.attempt("Steve")
	r.admit(a)
	heard, most, gone := 0, 0, false
	r.plugin.heard = func(_ *Visitor, m in.Message) {
		if n := int(m.(in.Payload).Data[0]) | int(m.(in.Payload).Data[1])<<8; n != heard || gone {
			t.Fatalf("message %d after %d, gone: %v", n, heard, gone)
		}
		heard++
	}
	r.plugin.departed = func(*Visitor, bool) { gone = true }
	v := r.Receive(&caller{addr: a.Remote}, false)
	const flood = 4000
	for i := range flood {
		v.Hear(in.Payload{Channel: "a:b", Data: []byte{byte(i), byte(i >> 8)}})
	}
	v.Over(errors.New("connection lost"))
	for range flood {
		before := heard
		r.step()
		most = max(most, heard-before)
	}
	if heard != flood || !gone || most > 100 {
		t.Errorf("heard %d, at most %d in one tick, gone: %v", heard, most, gone)
	}
}

// TestSlowClientsOnTheDoorstep: clients that never go on must not keep everybody else outside.
func TestSlowClientsOnTheDoorstep(t *testing.T) {
	r := newRig(t, nil)
	for i := range doorstepSize + 1 {
		a := r.attempt(string(rune('a'+i%26)) + string(rune('a'+i/26)))
		r.admit(a)
		v, prepare := r.visit(a, false)
		if err := prepare(context.Background()); err != nil {
			t.Fatal(err)
		}
		v.Over(nil)
	}
	r.saves.mu.Lock()
	defer r.saves.mu.Unlock()
	if len(r.saves.loans) > doorstepSize {
		t.Error("the data of too many waits in memory")
	}
}

// TestVisitorTwiceAtOnce: plugins must hear at once that the second of two connections is refused while the first one joins.
func TestVisitorTwiceAtOnce(t *testing.T) {
	r := newRig(t, nil)
	var ends []bool
	r.plugin.departed = func(_ *Visitor, joined bool) { ends = append(ends, joined) }
	a, b := r.attempt("Steve"), r.attempt("Steve")
	r.admit(a)
	r.admit(b)
	for _, x := range []port.LoginAttempt{a, b} {
		v, prepare := r.visit(x, false)
		if err := prepare(context.Background()); err != nil {
			t.Fatal(err)
		}
		v.Over(nil)
	}
	if _, err := r.passes.use(a.Profile.ID, a.Remote); err != nil { // the first one is on his way into the world
		t.Fatal(err)
	}
	if _, err := r.connect(context.Background(), b, in.Settings{}); err == nil {
		t.Error("Steve joins twice")
	}
	r.step()
	if !slices.Equal(ends, []bool{false}) {
		t.Errorf("ends %v", ends)
	}
}

// TestVisitorsOfAClosedServer: the plugins may end before the visitors are sent away, and players should not read of their trouble.
func TestVisitorsOfAClosedServer(t *testing.T) {
	for _, during := range []string{"Configuring", "Arriving"} {
		t.Run(during, func(t *testing.T) {
			r := newRig(t, nil)
			r.Change(func(s *Settings) { s.Closed = text.Plain("closed for today") })
			a := r.attempt("Steve")
			r.admit(a)
			fail := func() error {
				return errors.Join(r.loop.Ask(context.Background(), func() { r.Accept(false) }), errors.New("the plugins are gone"))
			}
			if during == "Arriving" {
				r.plugin.arriving = func(*Visitor, Place) (func(*Place), text.Text, error) { return nil, text.Text{}, fail() }
			} else {
				r.plugin.configuring = func(context.Context, *Visitor) error { return fail() }
			}
			_, prepare := r.visit(a, false)
			var why interface{ Reason() text.Text }
			if err := prepare(context.Background()); !errors.As(err, &why) || plainText(why.Reason()) != "closed for today" {
				t.Error(err)
			}
		})
	}
}

// TestVisitorsWaitForTheirLand: whoever comes back enters when the land around him is there, and somebody new goes to the spawn at once.
func TestVisitorsWaitForTheirLand(t *testing.T) {
	r := newRig(t, nil)
	r.game.land = []func(){}
	a := r.attempt("Steve")
	r.admit(a)
	if _, prepare := r.visit(a, false); prepare(context.Background()) != nil || len(r.game.land) > 0 {
		t.Error("somebody new waits for land")
	}
	if err := r.store.Save(t.Context(), a.Profile.ID, nbt.NewCompound().Put("x", 1600.0)); err != nil {
		t.Fatal(err)
	}
	b := r.attempt("Steve")
	r.admit(b)
	v, prepare := r.visit(b, false)
	asked := func(times int, then func()) { // once somebody has asked for land so often
		var look func()
		look = func() {
			if len(r.game.land) >= times {
				then()
				return
			}
			time.AfterFunc(time.Millisecond, func() { r.loop.Post(look) })
		}
		r.loop.Post(look)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	asked(1, cancel)
	if err := prepare(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("without land the player goes on: %v", err)
	}
	asked(2, func() { r.game.land[1]() })
	if err := prepare(context.Background()); err != nil {
		t.Error(err)
	}
	v.Over(errors.New("gone"))
}

// TestNewerDataOfThoseWhoWait: a plugin takes something out of the inventory of somebody who is about to come in.
func TestNewerDataOfThoseWhoWait(t *testing.T) {
	left := time.Duration(0)
	r := newRig(t, func(o *Options) { o.Left = func() time.Duration { return left } })
	r.passage.cost = time.Millisecond // so that nobody comes in for now
	a := r.attempt("Steve")
	r.PutSaved(a.Profile.ID, nbt.NewCompound().Put("x", 11.0))
	for _, visits := range []bool{false, true} {
		r.admit(a)
		if visits {
			v, prepare := r.visit(a, false)
			if err := prepare(context.Background()); err != nil {
				t.Fatal(err)
			}
			v.Over(nil)
		}
		joined := make(chan error, 1)
		go func() {
			_, err := r.Join(context.Background(), &nobody{remote: a.Remote}, port.Player{Profile: a.Profile})
			joined <- err
		}()
		waitFor(t, "the join", func() bool { r.loop.pump(); return len(r.passage.in) == 1 })
		x := map[bool]float64{false: 22, true: 33}[visits]
		if !r.Keep(a.Profile.ID, nbt.NewCompound().Put("x", x)) {
			t.Fatal("Steve is here already")
		}
		left = time.Second
		waitFor(t, "Steve", func() bool { r.loop.pump(); return len(joined) == 1 })
		if err := <-joined; err != nil {
			t.Fatal(err)
		}
		steve := r.ByName("Steve")
		if at := steve.Body().Body.Pos.X; at != x {
			t.Errorf("visited %t: Steve comes in with old data, at %v", visits, at)
		}
		left = 0
		steve.Kick(text.Plain("bye"))
		r.loop.pump()
		r.passage.cost = time.Millisecond
	}
	if n := len(r.saves.loans); n != 0 {
		t.Errorf("%d loans are left", n)
	}
}
