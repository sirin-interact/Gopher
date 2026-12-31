package session

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// rude is a plugin that does something nasty in one of the moments in which it hears of a player.
type rude struct {
	*rig
	at, fired int
	which     string
	deed      func()
}

func (x *rude) hears(what string) {
	if x.at < 0 {
		return
	}
	if x.fired++; x.fired-1 == x.at {
		x.which = what
		x.deed()
	}
}

// rudeEvents, rudeCommands and rudeGame are all the ways on which plugins hear of players.
type rudeEvents struct {
	*events
	x *rude
}

func (e rudeEvents) Suggesting(p *Player, line string, w *out.Suggestions) bool {
	e.x.present(p, "Suggesting")
	e.x.hears("Suggesting")
	return true
}
func (e rudeEvents) Joined(p *Player, m *text.Text) { e.x.hears("Joined") }
func (e rudeEvents) Left(p *Player, m *text.Text)   { e.x.hears("Left") }
func (e rudeEvents) Changed(p *Player, from *tick.Level) {
	e.x.present(p, "Changed")
	e.x.hears("Changed")
}
func (e rudeEvents) Shown(p *Player, late bool) { e.x.present(p, "Shown"); e.x.hears("Shown") }
func (e rudeEvents) Jumping(p *Player, to *Place) (Place, bool) {
	e.x.present(p, "Jumping")
	e.x.hears("Jumping")
	return Place{}, true
}
func (e rudeEvents) Failing(p *Player, to geom.Vec3, m *Mistake) bool {
	e.x.present(p, "Failing")
	e.x.hears("Failing")
	return true
}
func (e rudeEvents) Adjusting(p *Player, next in.Settings) {
	e.x.present(p, "Adjusting")
	e.x.hears("Adjusting")
}
func (e rudeEvents) Kicking(p *Player, m *text.Text) bool {
	e.x.present(p, "Kicking")
	e.x.hears("Kicking")
	return true
}
func (e rudeEvents) Moving(p *Player, to *Place) bool {
	e.x.present(p, "Moving")
	e.x.hears("Moving")
	return true
}
func (e rudeEvents) Follows() bool { return true }
func (e rudeEvents) Teleporting(p *Player, to *Place, cause string) bool {
	e.x.present(p, "Teleporting")
	e.x.hears("Teleporting")
	return true
}
func (e rudeEvents) Command(p *Player, line *string) bool {
	e.x.present(p, "Command")
	e.x.hears("Command")
	return true
}

type rudeCommands struct {
	*commands
	x *rude
}

func (c rudeCommands) Tree(p *Player) *out.Commands {
	c.x.present(p, "Tree")
	c.x.hears("Tree")
	return c.commands.Tree(p)
}
func (c rudeCommands) Run(p *Player, line string) {
	c.x.present(p, "Run")
	c.x.hears("Run")
	c.commands.Run(p, line)
}
func (c rudeCommands) Suggest(p *Player, line string) (int, []out.Suggestion) {
	c.x.present(p, "Suggest")
	c.x.hears("Suggest")
	return c.commands.Suggest(p, line)
}

// rudeGame asks about its players only as long as they are here, as the real one does.
type rudeGame struct {
	*game
	x *rude
}

func (x *rude) present(p *Player, what string) {
	if p.Gone() {
		x.Errorf("event %d %s: %s of somebody who is gone", x.at, x.which, what)
	}
}

func (g rudeGame) knows(e *entity.Entity, what string) {
	if g.x.at >= 0 && g.x.Of(e.ID) == nil {
		g.x.Errorf("event %d %s: %s of somebody who is gone", g.x.at, g.x.which, what)
	}
}

func (g rudeGame) Own(e *entity.Entity, dst []out.Message) []out.Message {
	g.knows(e, "Own")
	g.x.hears("the window closes")
	return g.game.Own(e, dst)
}
func (g rudeGame) Configure(e *entity.Entity, s in.Settings) {
	g.knows(e, "Configure")
	g.x.hears("Configure")
}
func (g rudeGame) Move(e *entity.Entity, to Place) *tick.Level {
	g.knows(e, "Move")
	other := e.Dim != to.Level.Dim.Key
	if there := g.game.Move(e, to); !other {
		return there
	}
	g.x.hears("Move")
	return g.levelOf(e)
}
func (g rudeGame) Look(e *entity.Entity, r geom.Rot) { g.knows(e, "Look"); g.game.Look(e, r) }
func (g rudeGame) Walk(e *entity.Entity, to geom.Vec3, ground bool) bool {
	g.knows(e, "Walk")
	l := g.levelOf(e)
	g.game.Walk(e, to, ground)
	g.x.hears("Walk")
	return g.x.Of(e.ID) != nil && g.levelOf(e) == l && e.Body.Pos == to
}
func (g rudeGame) Step(l *tick.Level, e *entity.Entity, by geom.Vec3) Step {
	g.knows(e, "Step")
	return g.game.Step(l, e, by)
}
func (g rudeGame) Stands(l *tick.Level, e *entity.Entity, depth float64) bool {
	g.knows(e, "Stands")
	return g.game.Stands(l, e, depth)
}
func (g rudeGame) Floats(l *tick.Level, e *entity.Entity) bool {
	g.knows(e, "Floats")
	return g.game.Floats(l, e)
}
func (g rudeGame) Hurries(l *tick.Level, e *entity.Entity) bool {
	g.knows(e, "Hurries")
	return true
}

func newRudeRig(t *testing.T) *rude {
	x := &rude{at: -1}
	x.rig = newRig(t, func(o *Options) {
		g := o.Game.(*game)
		o.Game, o.Commands, o.Events = rudeGame{g, x}, rudeCommands{o.Commands.(*commands), x}, rudeEvents{o.Events.(*events), x}
		o.Settings.IdleTimeout, o.Settings.MovedWrongly = time.Minute, 0.0625
	})
	x.game.nether = x.addLevel("minecraft:the_nether")
	return x
}

var elsewhere = geom.Vec3{X: 30, Y: 64, Z: 30}

// TestRudePlugins has a plugin that gets in the way of whatever a player does, in every moment in which it hears of it.
func TestRudePlugins(t *testing.T) {
	scenes := map[string]struct {
		does  func(x *rude, a *client)
		stays bool // where the plugin has sent it
	}{
		"new settings": {func(x *rude, a *client) { a.push(in.Settings{ViewDistance: 5, SkinParts: hatLayer}) }, true},
		"a step":       {func(x *rude, a *client) { a.moveTo(8, 64, 9) }, true},
		"a jump": {func(x *rude, a *client) {
			a.push(in.Move{Pos: geom.Vec3{X: 8, Y: 65, Z: 8}, HasPos: true, Rot: geom.Rot{Yaw: 60}, HasRot: true})
		}, true},
		"a leap":        {func(x *rude, a *client) { a.moveTo(80, 64, 9) }, true},
		"no way":        {func(x *rude, a *client) { a.moveTo(8, 64, 5000) }, true},
		"through walls": {func(x *rude, a *client) { x.game.step = blocked; a.moveTo(8, 64, 9) }, true},
		"commands": {func(x *rude, a *client) {
			a.push(in.RunCommand{Line: "a"}, in.RunCommand{Line: "b"}, in.Suggest{ID: 1, Line: "/c"})
			x.step()
			x.until("the words", func() bool { return a.Gone() || !a.talk.completing })
		}, true},
		"a teleport": {func(x *rude, a *client) { a.Teleport(Place{Pos: geom.Vec3{X: 20, Y: 64, Z: 20}}, "PLUGIN") }, false},
		"another world": {func(x *rude, a *client) {
			a.Teleport(Place{Level: x.game.nether, Pos: geom.Vec3{X: 20, Y: 64, Z: 20}}, "PLUGIN")
		}, false},
		"another life": {func(x *rude, a *client) {
			a.Respawn(Place{Level: x.game.level, Pos: geom.Vec3{X: 20, Y: 64, Z: 20}}, 0)
		}, false},
		"another skin": {func(x *rude, a *client) { a.SetProfile("Other", nil) }, true},
		"other rights": {func(x *rude, a *client) { a.Promoted() }, true},
		"a kick":       {func(x *rude, a *client) { a.Kick(text.Plain("no")) }, true},
		"goes away":    {func(x *rude, a *client) { a.Reconfigure() }, true},
		"is lost":      {func(x *rude, a *client) { a.Closed(nil) }, true},
		"no sign of the world": {func(x *rude, a *client) {
			a.Teleport(Place{Level: x.game.nether, Pos: geom.Vec3{X: 20, Y: 90, Z: 20}}, "PLUGIN")
			a.walk.floating = true
			x.steps(patience + 5)
		}, false},
		"idles": {func(x *rude, a *client) { x.steps(61 * ticksPerSecond) }, true},
		"floats": {func(x *rude, a *client) {
			for i := range 3 {
				_ = a.Push(in.Move{Pos: geom.Vec3{X: 8, Y: 65 + float64(i), Z: 8}, HasPos: true}) // it may be gone already
				x.step()
			}
			x.steps(longestFloat + 5)
		}, true},
		"spams": {func(x *rude, a *client) {
			for range 15 {
				a.push(in.RunCommand{Line: "a"})
			}
		}, true},
	}
	deeds := map[string]func(x *rude, a, b *client){
		"nothing":     func(x *rude, a, b *client) {},
		"a kick":      func(x *rude, a, b *client) { a.Kick(text.Plain("away")); a.Kick(text.Plain("again")) },
		"a new start": func(x *rude, a, b *client) { a.Reconfigure() },
		"a teleport":  func(x *rude, a, b *client) { a.Teleport(Place{Pos: geom.Vec3{X: 30, Y: 64, Z: 30}}, "PLUGIN") },
		"another world": func(x *rude, a, b *client) {
			a.Teleport(Place{Level: x.game.nether, Pos: geom.Vec3{X: 30, Y: 64, Z: 30}}, "PLUGIN")
		},
		"the end": func(x *rude, a, b *client) { x.Accept(false); x.Disconnect(text.Plain("stop")) },
		"others":  func(x *rude, a, b *client) { b.Kick(text.Plain("away")) },
	}
	for name, scene := range scenes {
		for way, deed := range deeds {
			t.Run(name+" and "+way, func(t *testing.T) {
				for i := 0; ; i++ {
					x := newRudeRig(t)
					a, b := x.ready("A"), x.ready("B")
					first := a.Player
					x.steps(3)
					x.at, x.fired, x.deed = i, 0, func() { deed(x, a, b) }
					scene.does(x, a)
					x.steps(3)
					enough := x.fired <= i
					x.at = -1
					for _, c := range []*client{a, b} {
						x.checks(t, c, fmt.Sprintf("event %d %s", i, x.which))
					}
					if sent := way == "a teleport" || way == "another world"; sent && scene.stays && x.which != "" && !a.gone && a.pos() != elsewhere {
						t.Errorf("event %d %s: a plugin has sent it elsewhere, but it is at %v", i, x.which, a.pos())
					}
					x.Accept(true)
					if !first.Gone() {
						x.Disconnect(text.Plain("over"))
					}
					if !b.Gone() {
						b.end(text.Plain("over"))
					}
					x.passes.mu.Lock()
					clear(x.passes.list)
					x.passes.mu.Unlock()
					x.checkEmpty()
					if enough || t.Failed() || i > 60 {
						break
					}
				}
			})
		}
	}
}

func blocked(_ *entity.Entity, by geom.Vec3) Step { return Step{Loaded: true, Blocked: true} }

func (x *rude) checks(t *testing.T, c *client, when string) {
	t.Helper()
	p, in := c.Player, 0
	for _, l := range x.tick.Levels {
		n, want := 0, 0
		for _, o := range x.PlayersIn(l) {
			if o == p {
				n++
			}
		}
		if l.Ents.ByID(p.body.ID) != nil {
			in++
		}
		if l == p.level && !p.gone {
			want = 1
		}
		if n != want {
			t.Errorf("%s: %s is %d times on the list of %s, gone %v", when, p.Login(), n, l.Dim.Key, p.gone)
		}
	}
	if p.gone != (in == 0) || in > 1 || p.gone == slices.Contains(x.Players(), p) || p.gone != (x.Of(p.body.ID) == nil) {
		t.Errorf("%s: %s is in %d worlds, gone %v", when, p.Login(), in, p.gone)
	}
	if !p.gone && x.game.levelOf(p.body) != p.level {
		t.Errorf("%s: %s is in %s, but its client sees %s", when, p.Login(), p.body.Dim, p.level.Dim.Key)
	}
	if _, closed := c.link.Closed(); p.gone && p.returns == closed && !p.lost {
		t.Errorf("%s: %s is gone and comes again %v, but its link is closed: %v", when, p.Login(), p.returns, closed)
	}
}

// TestKickedWhileItsHandlersGo: the wait for the handlers of a connection serves the threads of plugins, which may send the player away as well.
func TestKickedWhileItsHandlersGo(t *testing.T) {
	r := newRig(t, nil)
	c := r.ready("A")
	c.Player.link = &steadyLink{Link: c.link, gone: make(chan struct{})}
	r.loop.wait = func(<-chan struct{}) { c.Kick(text.Plain("by a thread")) }
	asked, left := 0, 0
	r.plugin.kicking = func(p *Player, _ *text.Text) bool {
		if asked++; p.Gone() {
			t.Error("plugins hear that somebody is kicked who is gone")
		}
		return true
	}
	r.plugin.left = func(*Player, *text.Text) { left++ }
	c.Kick(text.Plain("by the server"))
	if asked != 1 || left != 1 {
		t.Errorf("plugins hear of %d kicks and %d departures", asked, left)
	}
}
