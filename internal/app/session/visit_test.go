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
	r.plugin.arriving = func(v *Visitor, at Place) (func(*Place), text.Text) {
		at.Pos.X += 5
		return func(to *Place) { to.Pos = at.Pos }, text.Text{}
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
	first.Over(nil)
	c := r.enter(a)
	if !other.Gone() || c.Gone() || c.Body().Body.Pos.X != 77 {
		t.Errorf("Steve begins at %v", c.Body().Body.Pos)
	}
}

func TestVisitorsSentAway(t *testing.T) {
	r := newRig(t, nil)
	var ends []bool
	r.plugin.departed = func(_ *Visitor, joined bool) { ends = append(ends, joined) }
	r.plugin.arriving = func(*Visitor, Place) (func(*Place), text.Text) { return nil, text.Plain("not today") }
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
	if c := r.enter(a); c.Body().Body.Pos.X != 42 {
		t.Errorf("Steve comes back at %v", c.Body().Body.Pos)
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

// TestVisitorsWithoutPlugins: nobody is left to release somebody whom a plugin has sent back into the configuration.
func TestVisitorsWithoutPlugins(t *testing.T) {
	r := newRig(t, nil)
	a := r.attempt("Steve")
	r.admit(a)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	v, prepare := r.visit(a, true)
	late, _ := r.visit(r.attempt("Alex"), false)
	late.Over(errors.New("gone"))
	held := make(chan error, 1)
	r.plugin.configuring = func(context.Context, *Visitor) error {
		r.Disconnect(text.Plain("the plugins are gone"))
		cancel()
		return nil
	}
	go func() { held <- prepare(ctx) }()
	if err := <-held; !errors.Is(err, context.Canceled) {
		t.Error(err)
	}
	if why := v.(*Visitor).Guest.(*caller).why; plainText(why) != "the plugins are gone" {
		t.Errorf("Steve hears %q", plainText(why))
	}
	if why := late.(*Visitor).Guest.(*caller).why; why.Value != nil {
		t.Error("somebody hears it who has left")
	}
	v.Over(context.Canceled)
	if len(r.visits.all) != 0 {
		t.Error("visits are left over")
	}
}
