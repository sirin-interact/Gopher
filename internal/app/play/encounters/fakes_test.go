package encounters

import (
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// --- what the rest of the server says ------------------------------------------------------------------------------------

type rules map[key.Key]int32

func (b *lab) Rule(_ *tick.Level, name key.Key) int32 {
	v, ok := b.rules[name]
	if !ok {
		b.t.Errorf("no rule %s", name)
	}
	return v
}

func (b *lab) Difficulty(*tick.Level) uint8 { return b.difficulty }

func (b *lab) active(_ *tick.Level, p geom.ChunkPos) bool { return !b.asleep && !b.inactive[p] }

func (b *lab) hold(_ *tick.Level, _ geom.ChunkPos, radius, active int) func() {
	if active >= radius {
		b.t.Errorf("chunks up to %d cannot run when only those up to %d are loaded", active, radius)
	}
	b.holds++
	given := false
	return func() {
		if given {
			b.t.Error("an arena is given back twice")
		}
		given = true
		b.holds--
	}
}

func (b *lab) warn(format string, args ...any) {
	b.warnings = append(b.warnings, fmt.Sprintf(format, args...))
}

type labLog struct{ b *lab }

func (labLog) Infof(string, ...any)             {}
func (labLog) Warnf(string, ...any)             {}
func (l labLog) Errorf(format string, a ...any) { l.b.t.Errorf(format, a...) }

type sky struct{}

func (sky) Raining(*tick.Level) bool    { return false }
func (sky) Thundering(*tick.Level) bool { return false }
func (sky) Darkness(*tick.Level) uint8  { return 0 }

func (sky) DayTime(l *tick.Level) int64 {
	return map[key.Key]int64{overworld: 6000, theEnd: 14000}[l.Dim.Key]
}

// Clock is the same in every level: each has both clocks.
func (sky) Clock(_ *tick.Level, clock key.Key) int64 {
	return map[key.Key]int64{overworld: 6000, theEnd: 14000}[clock]
}

// blasts is what entities do to blocks, as the real server has it.
type blasts struct{ b *lab }

func (x blasts) Explode(l *tick.Level, b entities.Blast) {
	rule := key.Key("minecraft:mob_explosion_drop_decay")
	if b.Source != nil && x.b.types.Info(b.Source.Type).Class == "EndCrystal" {
		rule = "minecraft:block_explosion_drop_decay"
	}
	x.b.blocks.Explode(l, blocks.Explosion{
		At: b.At, Power: b.Power, Fire: b.Fire, Spares: b.Spares, Source: b.Source, By: b.By, Gust: b.Push, Decay: b.Source != nil && x.b.Rule(l, rule) != 0,
		Works: b.Works, Walls: b.Walls, Harm: b.Harm, Small: b.Small, Large: b.Large, Sound: b.Sound,
	})
}

func (x blasts) Change(l *tick.Level, at geom.BlockPos, to registry.State) bool {
	return x.b.blocks.Set(l, at, to, true)
}

func (x blasts) Form(l *tick.Level, at geom.BlockPos, to registry.State, by *entity.Entity, event key.Key) bool {
	return x.b.blocks.Form(l, at, to, by, event)
}

func (x blasts) Measured(l *tick.Level, at geom.BlockPos) { x.b.blocks.Measured(l, at) }

type others struct{}

func (others) Hatch(*tick.Level, key.Key, geom.Vec3, string) bool { return false }
func (others) Revive(*tick.Level, geom.Vec3, float32, any) bool   { return false }
func (others) Release(blocks.Place, *blocks.Brood) blocks.Birth   { return blocks.NoRoom }
func (others) InPortal(*entity.Entity, blocks.Place)              {}
func (others) Dispense(_ blocks.Place, _ geom.Face, _ string, st item.Stack, _ *registry.Dispense) (item.Stack, bool) {
	return st, false
}

type windows struct{}

func (windows) Open(*entities.Player, blocks.Place, blocks.Window) {}
func (windows) Sleep(*entities.Player, geom.BlockPos)              {}

// --- players -------------------------------------------------------------------------------------------------------------

// client is a player's game, which ends the connection when it hears of a bar that it does not have.
type client struct {
	b    *lab
	name string
	bars map[[16]byte]*out.BossBar
	told int // operations for bars

	blasts []geom.Vec3 // explosions near it
}

func (c *client) Send(m out.Message) {
	if x, ok := m.(*out.Explosion); ok {
		c.blasts = append(c.blasts, x.At)
	}
	x, ok := m.(*out.BossBar)
	if !ok {
		return
	}
	c.told++
	has := c.bars[x.ID]
	switch {
	case (x.Op == barAdd) == (has != nil):
		c.b.t.Errorf("%s gets operation %d for a bar, and has it: %t", c.name, x.Op, has != nil)
	case x.Op == barAdd:
		bar := *x
		c.bars[x.ID] = &bar
	case x.Op == barRemove:
		delete(c.bars, x.ID)
	case x.Op == barProgress:
		has.Value = x.Value
	case x.Op == barTitle:
		has.Title = x.Title
	case x.Op == barStyle:
		has.Color, has.Style = x.Color, x.Style
	case x.Op == barFlags:
		has.Flags = x.Flags
	}
	if !(x.Value >= 0 && x.Value <= 1) {
		c.b.t.Errorf("a bar shows %v", x.Value)
	}
}

func (b *lab) newPlayer(name string) *entities.Player {
	var id entity.UUID
	copy(id[:], name)
	p := b.ents.NewPlayer(id, name, inventory.New(b.goods.Items, inventory.PlayerSize), entities.Survival)
	p.Client = &client{b: b, name: name, bars: map[[16]byte]*out.BossBar{}}
	b.people[name] = p
	return p
}

// join lets a player in who plays in survival mode. After a restart it is found in people.
func (b *lab) join(name string, at geom.Vec3) *entities.Player {
	p := b.newPlayer(name)
	b.ents.Join(p, entities.Place{Level: b.land.Level, Pos: at})
	return p
}

func (b *lab) leave(p *entities.Player) {
	b.ents.Leave(p)
	delete(b.people, p.Name)
}

// carry puts a player somewhere else, also into another land.
func (b *lab) carry(p *entities.Player, to *land, at geom.Vec3) {
	b.ents.Move(p.Entity, entities.Place{Level: to.Level, Pos: at})
}

// bars returns the bars that a player sees.
func (b *lab) bars(p *entities.Player) (list []*out.BossBar) {
	for _, x := range p.Client.(*client).bars {
		list = append(list, x)
	}
	return list
}

// holding puts an item into the main hand of a player.
func (b *lab) holding(p *entities.Player, name string, count int32) {
	b.t.Helper()
	id := b.data.ID(itemTypes, key.MC(name))
	if id == registry.None {
		b.t.Fatalf("no item %s", name)
	}
	p.Inventory.Set(p.Held, item.Stack{Item: id, Count: count})
}

// use lets a player click on a block with what it holds. The player has to be close to it.
func (b *lab) use(p *entities.Player, at geom.BlockPos, side geom.Face) bool {
	m := in.UseOn{Pos: at, Face: side, Cursor: [3]float32{0.5, 0.5, 0.5}}
	return b.blocks.UseOn(b.hands.Of(p), &m) || b.ents.UseOn(p, m.Off, m.Pos, m.Face, m.Cursor)
}

// --- what is sent ---------------------------------------------------------------------------------------------------------

// news is something that was sent to those near a place, or to all.
type news struct {
	at       geom.Vec3
	distance float64
	everyone bool
	message  out.Message
}

type crowd struct{ b *lab }

func (c crowd) Watchers(e *entity.Entity, m out.Message)      { c.Near(nil, e.Body.Pos, 0, nil, m) }
func (c crowd) Everyone(m out.Message)                        { c.tell(news{everyone: true, message: m}) }
func (c crowd) Chunk(*tick.Level, geom.ChunkPos, out.Message) {}
func (c crowd) Hush(*tick.Level, geom.BlockPos)               {}

func (c crowd) Near(_ *tick.Level, at geom.Vec3, distance float64, _ *entity.Entity, m out.Message) {
	c.tell(news{at: at, distance: distance, message: m})
}

func (c crowd) Nearby(_ *tick.Level, at geom.Vec3, radius float64, _ entity.ID, m out.Message) {
	c.tell(news{at: at, distance: radius, message: m})
}

// tell keeps what tests ask for. Messages are only valid during the call.
func (c crowd) tell(n news) {
	switch m := n.message.(type) {
	case *out.WorldEvent:
		x := *m
		n.message = &x
	case *out.Sound:
		x := *m
		n.message = &x
	case *out.EntityStatus:
		x := *m
		n.message = &x
	case *out.EntityVelocity:
		x := *m
		n.message = &x
	default:
		return
	}
	c.b.news = append(c.b.news, n)
}

// events returns where something was to be seen or heard since the test cleared the news.
func (b *lab) events(what registry.LevelEvent) (list []news) {
	for _, n := range b.news {
		if m, ok := n.message.(*out.WorldEvent); ok && m.Code == what {
			list = append(list, n)
		}
	}
	return list
}

// shown counts an event of entities.
func (b *lab) shown(name string) (n int) {
	for _, x := range b.news {
		if m, ok := x.message.(*out.EntityStatus); ok && m.Code == b.data.EntityEvents[name] {
			n++
		}
	}
	return n
}

func (b *lab) sounds(name string) (list []news) {
	for _, n := range b.news {
		if m, ok := n.message.(*out.Sound); ok && m.Name == key.MC(name) {
			list = append(list, n)
		}
	}
	return list
}

// --- listeners ------------------------------------------------------------------------------------------------------------

// recorder stands for the plugins. A call is the name of the method, the entity, and perhaps a word more, such as
// "Spawning pillager RAID".
type recorder struct {
	entities.Quiet
	b      *lab
	calls  []string
	refuse func(call string) bool // nil refuses nothing
	// meddle may change what is asked, such as *entities.Hit, and the world. e may be nil.
	meddle func(call string, e *entity.Entity, about any)
	hears  entities.Frequent
}

func (r *recorder) ask(e *entity.Entity, about any, call string, more ...any) bool {
	if e != nil {
		call += " " + strings.TrimPrefix(string(r.b.types.Info(e.Type).Key), "minecraft:")
	}
	call = strings.TrimSpace(call + " " + fmt.Sprint(more...))
	r.calls = append(r.calls, call)
	if r.meddle != nil {
		r.meddle(call, e, about)
	}
	return r.refuse == nil || !r.refuse(call)
}

// count returns how often something was asked. what is the start of the calls.
func (r *recorder) count(what string) (n int) {
	for _, call := range r.calls {
		if strings.HasPrefix(call, what) {
			n++
		}
	}
	return n
}

// primed is what Priming may change.
type primed struct {
	power *float32
	fire  *bool
}

func (r *recorder) Hurting(e *entity.Entity, h *entities.Hit) bool { return r.ask(e, h, "Hurting") }
func (r *recorder) Dying(e *entity.Entity, d *entities.Death) bool { return r.ask(e, d, "Dying") }
func (r *recorder) Healing(e *entity.Entity, amount *float32, why entities.Heal) bool {
	return r.ask(e, amount, "Healing", why)
}
func (r *recorder) Spawning(e *entity.Entity, _ *tick.Level, why entities.Reason) bool {
	return r.ask(e, nil, "Spawning", why)
}
func (r *recorder) Appearing(e *entity.Entity, st item.Stack) bool { return r.ask(e, st, "Appearing") }
func (r *recorder) Teleporting(e *entity.Entity, to *entities.Place, cause string) bool {
	return r.ask(e, to, "Teleporting", cause)
}
func (r *recorder) Changing(e *entity.Entity, at geom.BlockPos, to registry.State) bool {
	return r.ask(e, at, "Changing")
}
func (r *recorder) Priming(e *entity.Entity, power *float32, fire *bool) bool {
	return r.ask(e, primed{power, fire}, "Priming")
}
func (r *recorder) Setting(_ *entities.Player, e *entity.Entity, at geom.BlockPos, _ geom.Face, _ bool) bool {
	return r.ask(e, at, "Setting")
}
func (r *recorder) Spitting(e, ball *entity.Entity) bool { return r.ask(e, ball, "Spitting") }
func (r *recorder) Splitting(ball, cloud *entity.Entity, near []*entity.Entity) bool {
	return r.ask(ball, cloud, "Splitting", len(near))
}
func (r *recorder) Flaming(e, cloud *entity.Entity) bool { return r.ask(e, cloud, "Flaming") }
func (r *recorder) Constructing(e *entity.Entity, _ *tick.Level, of []geom.BlockPos) bool {
	return r.ask(e, of, "Constructing", len(of))
}
func (r *recorder) Launching(e, by *entity.Entity) bool { return r.ask(e, by, "Launching") }
func (r *recorder) Striking(e *entity.Entity, h *entities.Impact) bool {
	return r.ask(e, h, "Striking")
}
func (r *recorder) Shoving(e, by *entity.Entity, why entities.Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	return push, r.ask(e, by, "Shoving", why)
}
func (r *recorder) Targeting(e *entity.Entity, to **entity.Entity, why entities.Aim) bool {
	return r.ask(e, to, "Targeting", why)
}

// Going leaves out what the test takes away itself.
func (r *recorder) Going(e *entity.Entity, _ *tick.Level, why entities.Exit) {
	if why != entities.Erased {
		r.ask(e, nil, "Going", why)
	}
}

func (r *recorder) Boarding(rider, vehicle *entity.Entity) bool {
	return r.ask(rider, vehicle, "Boarding")
}
func (r *recorder) Consuming(p *entities.Player, st *item.Stack, _ bool, _ **item.Stack) bool {
	return r.ask(p.Entity, st, "Consuming")
}
func (r *recorder) Afflicting(e *entity.Entity, was, now entities.Effect, x entities.Affliction, replace bool) (bool, bool) {
	return replace, r.ask(e, now, "Afflicting", x.Why)
}

// floor is the recorder as the blocks see it. The calls go to the same list.
type floor struct {
	blocks.Quiet
	b *lab
}

func (f floor) Placing(p blocks.Player, at blocks.Place, _ registry.State, _ []blocks.Change, _ geom.BlockPos, _ bool) bool {
	return f.b.ears.ask(p.Body(), at, "Placing")
}

func (f floor) Using(p blocks.Player, at blocks.Place, c *blocks.Click) (useBlock, useItem bool) {
	ok := f.b.ears.ask(p.Body(), c, "Using")
	return ok, ok
}

func (f floor) Exploding(x *blocks.Blast) bool { return f.b.ears.ask(x.Source, x, "Exploding") }

func (f floor) Igniting(at blocks.Place, why blocks.Spark, by *entity.Entity, _ geom.BlockPos) bool {
	return f.b.ears.ask(by, at, "Igniting", why)
}

// only refuses the calls that start with one of these.
func only(what ...string) func(string) bool {
	return func(call string) bool {
		return slices.ContainsFunc(what, func(w string) bool { return strings.HasPrefix(call, w) })
	}
}

func anyMist(*entity.Entity) bool { return true }
