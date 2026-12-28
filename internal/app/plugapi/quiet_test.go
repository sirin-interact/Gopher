package plugapi

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// quietBus has no listener and complains about whoever fires anyway.
type quietBus struct {
	t     *testing.T
	asked atomic.Int64
}

func (b *quietBus) Wants(event.Kind) bool { b.asked.Add(1); return false }
func (b *quietBus) Fire(e event.Event)    { b.t.Errorf("%T was fired without a listener", e) }
func (b *quietBus) FireAsync(_ context.Context, e event.Event) error {
	b.t.Errorf("%T was fired without a listener", e)
	return nil
}

// TestNothingWithoutListeners checks that everything the game reports ends at one question to the bus.
func TestNothingWithoutListeners(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		bus := &quietBus{t: t}
		r.api.bus = bus
		defer func() { r.api.bus = r.host }()
		core, s := r.api.Core(), r.sessions.ByName("Steve")
		p, w, ctx := bodyOf(s), r.screen(c).Window(), context.Background()
		drop, _ := core.WorldDropItem(r.here(4, 1, 4), r.stones(1), false)
		it, _ := r.api.entity(drop)
		var (
			place   = session.Place{Level: r.levels[0]}
			to      = entities.Place{Level: r.levels[0]}
			verdict = port.Admission{OK: true}
			said    = session.Said{}
			reply   port.StatusReply
			words   session.Completion
			message = text.Plain("a")
			line    = "a"
			hit     entities.Hit
			death   entities.Death
			amount  float32
			number  int32
			stack   item.Stack
			spread  inventory.Spread
			crowd   = r.api.Sessions()
			beings  = r.api.Beings()
			windows = r.api.Windows(p)
			lands   = r.api.Lands()
			attempt port.LoginAttempt
			query   port.StatusQuery
			payload in.Payload
			victim  = p.Entity
			shot    entities.BowShot
			rest    *item.Stack
			way     Passage
		)
		for name, report := range map[string]func(){
			"ping":       func() { crowd.Ping(ctx, query, &reply) },
			"prelogin":   func() { _ = crowd.PreLogin(ctx, attempt, &verdict) },
			"chat":       func() { _ = crowd.Chatting(ctx, s, &said) },
			"completion": func() { _ = crowd.Completing(ctx, s, "", &words) },
			"login":      func() { crowd.Login(attempt, &verdict) },
			"join":       func() { crowd.Joined(s, &message) },
			"world":      func() { crowd.Changed(s, r.levels[0]) },
			"kick":       func() { crowd.Kicking(s, &message) },
			"move":       func() { crowd.Moving(s, &place) },
			"teleport":   func() { crowd.Teleporting(s, &place, "PLUGIN") },
			"command":    func() { crowd.Command(s, &line) },
			"hit":        func() { beings.Hurting(p.Entity, &hit) },
			"death":      func() { beings.Dying(p.Entity, &death) },
			"other end":  func() { beings.Dying(it, &death) },
			"healing":    func() { beings.Healing(p.Entity, &amount, "") },
			"fire":       func() { beings.Burning(p.Entity, &number) },
			"food":       func() { beings.FoodChanging(p, &number) },
			"mode":       func() { beings.ModeChanging(p, 0) },
			"toggle":     func() { beings.Toggling(p, entities.Sneak, true) },
			"drop":       func() { beings.Dropping(p, it) },
			"pickup":     func() { beings.Picking(p.Entity, it, 0) },
			"item":       func() { beings.Appearing(it, stack) },
			"portal":     func() { beings.Teleporting(it, &to, "NETHER_PORTAL") },
			"respawn":    func() { beings.Respawning(p, &to) },
			"target":     func() { beings.Targeting(it, &victim, entities.AtPlayer) },
			"bow":        func() { beings.Bending(p.Entity, it, &shot) },
			"splash":     func() { beings.Splashing(it, nil) },
			"meal":       func() { beings.Consuming(p, &stack, false, &rest) },
			"crack":      func() { beings.Cracking(it, p.Entity, &amount) },
			"rolling":    func() { beings.Rolls() },
			"bed":        func() { beings.Resting(p, geom.BlockPos{}, entities.Sleeps) },
			"passage":    func() { r.api.Porting(p, &way, entities.ThroughEnd) },
			"open":       func() { windows.Opening(w, &message) },
			"click":      func() { windows.Clicking(w, inventory.Click{}, 0) },
			"drag":       func() { windows.Dragging(w, &spread) },
			"anvil":      func() { windows.Preparing(w, &stack, &number) },
			"close":      func() { windows.Closed(w, "") },
			"world load": func() { lands.WorldLoaded(r.levels[0]) },
			"chunk load": func() { lands.ChunkLoaded(r.levels[0], geom.ChunkPos{}, true) },
			"unload":     func() { lands.ChunkUnloading(r.levels[0], geom.ChunkPos{}, true) },
			"slot":       func() { r.api.Holding(p, 1) },
			"swap":       func() { r.api.Swapping(p, &stack, &stack) },
			"air":        func() { r.api.Waving(p, false, true) },
			"strike":     func() { r.api.Striking(p, geom.BlockPos{}, geom.Up) },
			"meeting":    func() { r.api.Meeting(p, it, in.Interact{}) },
			"payload":    func() { r.api.Received(p, payload) },
			"button":     func() { r.api.Clicked(p, in.ClickAction{}) },
			"save":       func() { lands.WorldSaving(r.levels[0]) },
		} {
			bus.asked.Store(0)
			report()
			if n := bus.asked.Load(); n != 1 {
				t.Errorf("%s asked the bus %d times", name, n)
			}
			if n := testing.AllocsPerRun(100, report); n != 0 {
				t.Errorf("%s allocates %v times", name, n)
			}
		}
	})
}

// emptyHandlers is a plugin that listens to everything and does nothing.
type emptyHandlers struct{}

func (emptyHandlers) Wants(event.Kind) bool                        { return true }
func (emptyHandlers) Fire(event.Event)                             {}
func (emptyHandlers) FireAsync(context.Context, event.Event) error { return nil }

// TestOpsAllocateOnlyTheirAnswer runs what plugins call most.
func TestOpsAllocateOnlyTheirAnswer(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core, s := r.api.Core(), r.sessions.ByName("Steve")
		cow := r.spawnCow(r.here(3, 1, 3))
		shop, _ := core.InvCreate(27, noMenu, text.Plain(""))
		r.api.bus = emptyHandlers{}
		defer func() { r.api.bus = r.host }()
		blocks := [2]registry.State{0, r.state("minecraft:stone")}
		// The first change of a section of one state needs more memory for it.
		for i := range 40 {
			_, _ = core.BlockSet(0, geom.BlockPos{X: int32(i % 3), Y: 3}, blocks[i%2], false)
		}
		turn := 0
		place := session.Place{Level: r.levels[0], Pos: geom.Vec3{X: 9}}
		crowd, beings, hit := r.api.Sessions(), r.api.Beings(), entities.Hit{Source: r.entities.Damage("minecraft:cactus"), Amount: 1}
		for name, x := range map[string]struct {
			most float64
			op   func()
		}{
			"block.get":        {0, func() { _, _ = core.BlockGet(0, geom.BlockPos{Y: -1}) }},
			"block.section":    {0, func() { _, _ = core.BlockSection(0, 0, 0, 0) }},
			"block.light":      {0, func() { _, _ = core.BlockLight(0, 0, 0, 0) }},
			"block.biomes":     {0, func() { _, _ = core.BlockBiomes(0, 0, 0, 0) }},
			"block.set":        {0, func() { turn++; _, _ = core.BlockSet(0, geom.BlockPos{Y: 3}, blocks[turn%2], false) }},
			"world.loaded":     {0, func() { _, _ = core.WorldLoaded(0, 1, 1) }},
			"entity.info":      {0, func() { _, _ = core.EntityInfo(cow) }},
			"entity.loc":       {0, func() { _, _ = core.EntityLoc(c.id) }},
			"entity.getNumber": {0, func() { _, _ = core.EntityGetNumber(c.id, uint16(NumHealth)) }},
			"entity.setFlags":  {0, func() { _ = core.EntitySetFlags(cow, 1<<FlagSilent, 0) }},
			"entity.velocity":  {0, func() { _ = core.EntityVelocity(cow, geom.Vec3{}) }},
			"player.invItem":   {0, func() { _, _ = core.PlayerInvItem(c.id, 0) }},
			"player.invAll":    {1, func() { _, _ = core.PlayerInvAll(c.id) }},
			"inv.get":          {0, func() { _, _ = core.InvGet(shop, 0) }},
			"inv.set":          {0, func() { _ = core.InvSet(shop, 0, item.Stack{}) }},
			"inv.all":          {1, func() { _, _ = core.InvAll(shop) }},
			"world.players":    {1, func() { _, _ = core.WorldPlayers(0) }},
			"gone":             {0, func() { _, _ = core.EntityLoc(4711) }},
			"a move":           {0, func() { crowd.Moving(s, &place) }},
			"a hit":            {0, func() { beings.Hurting(s.Body(), &hit) }},
		} {
			if n := testing.AllocsPerRun(200, x.op); n > x.most {
				t.Errorf("%s allocates %v times, at most %v", name, n, x.most)
			}
		}
	})
}
