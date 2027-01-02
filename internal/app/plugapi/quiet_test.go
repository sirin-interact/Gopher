package plugapi

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/enchant"
	"github.com/sirin-interact/gopher/internal/domain/key"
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
			hints   = out.Suggestions{List: []out.Suggestion{{Text: "a"}}}
			message = text.Plain("a")
			line    = "a"
			hit     entities.Hit
			death   entities.Death
			amount  float32
			number  int32
			count   int

			distance float64
			drench   entities.Drench
			search   Search
			stack    item.Stack
			spread   inventory.Spread
			crowd    = r.api.Sessions()
			beings   = r.api.Beings()
			raids    = r.api.Raids()
			always   = func() bool { return true }
			windows  = r.api.Windows(p)
			lands    = r.api.Lands()
			attempt  port.LoginAttempt
			query    port.StatusQuery
			payload  in.Payload
			victim   = p.Entity
			shot     entities.BowShot
			rest     *item.Stack
			way      Passage
			burst    entities.Burst
			shears   = entities.Shears{Tool: r.stones(1)}
			catch    = entities.Catch{Hook: it}
			color    uint8
			levels   []enchant.Level
			yes      = true
			ticks    = int64(1)
			border   = cmds.Border{Size: 5}
			name     key.Key
			effect   registry.ID
			state    registry.State
			flag     bool
			deal     container.Deal
			feats    = r.api.Feats()
			thrown   entities.Throw
			home     entities.Homing
			repair   container.Repair
			note     *text.Text
			mistake  session.Mistake
			at       = &container.Window{Station: container.Station{At: &geom.BlockPos{}}}
		)
		for name, report := range map[string]func(){
			"ping":       func() { crowd.Ping(ctx, query, &reply) },
			"prelogin":   func() { _ = crowd.PreLogin(ctx, attempt, &verdict) },
			"chat":       func() { _ = crowd.Chatting(ctx, s, &said) },
			"completion": func() { _ = crowd.Completing(ctx, s, "", &words) },
			"login":      func() { crowd.Login(ctx, attempt, &verdict) },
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
			"fire":       func() { beings.Burning(p.Entity, &number, entities.Spark{}) },
			"food":       func() { beings.FoodChanging(p, &number) },
			"mode":       func() { beings.ModeChanging(p, 0) },
			"toggle":     func() { beings.Toggling(p, entities.Sneak, true) },
			"drop":       func() { beings.Dropping(p, it) },
			"pickup":     func() { beings.Picking(p.Entity, it, 0) },
			"item":       func() { beings.Appearing(it, stack) },
			"gateway":    func() { beings.Teleporting(it, &to, "END_GATEWAY") },
			"portal":     func() { r.api.Sending(it, &way, entities.ThroughNether) },
			"respawn":    func() { beings.Respawning(p, &to, false) },
			"target":     func() { beings.Targeting(it, &victim, entities.AtPlayer) },
			"bow":        func() { beings.Bending(p.Entity, it, &shot) },
			"splash":     func() { beings.Splashing(it, nil) },
			"meal":       func() { beings.Consuming(p, &stack, false, &rest) },
			"crack":      func() { beings.Cracking(it, p.Entity, &amount) },
			"rolling":    func() { beings.Rolls() },
			"fishing":    func() { beings.Fishing(p, &catch) },
			"bed":        func() { beings.Resting(p, geom.BlockPos{}, entities.Sleeps, false) },
			"passage":    func() { r.api.Porting(p, &way, entities.ThroughEnd) },
			"open":       func() { windows.Opening(w, &message) },
			"click":      func() { windows.Clicking(w, inventory.Click{}, 0) },
			"drag":       func() { windows.Dragging(w, &spread) },
			"anvil":      func() { windows.Preparing(w, &repair) },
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

			"arrow":    func() { beings.Taking(p, it, stack, 0) },
			"egg":      func() { beings.Bursting(it, p, nil, &burst) },
			"shears":   func() { beings.Shearing(it, &shears) },
			"dye":      func() { beings.Dyeing(it, p, &color) },
			"wool":     func() { beings.Regrowing(it) },
			"love":     func() { beings.Courting(it, p, &number) },
			"birth":    func() { beings.Breeding(it, it, it, p.Entity, stack, &number) },
			"division": func() { beings.Dividing(it, &number) },
			"change":   func() { beings.Transforming(it, nil, "") },
			"wreck":    func() { beings.Wrecking(it, p.Entity) },
			"boat":     func() { beings.Setting(p, it, geom.BlockPos{}, geom.Up, false) },
			"wear":     func() { beings.Wearing(p, stack, 0, 1, 1) },
			"mending":  func() { beings.Mending(p, it, stack, 0, 1, &number) },
			"orb":      func() { beings.Gathering(p, it) },
			"points":   func() { beings.Learning(p, it, 1) },
			"level":    func() { beings.Levelled(p, 1) },
			"effect": func() {
				beings.Afflicting(it, entities.Effect{}, entities.Effect{Ticks: 1}, entities.Affliction{}, true)
			},
			"new cloud":   func() { beings.Lingering(it, it, nil, new(bool)) },
			"cloud":       func() { beings.Clouding(it, nil) },
			"merging":     func() { beings.Merging(it, it) },
			"vanishing":   func() { beings.Vanishing(it) },
			"swimming":    func() { beings.Swimming(p.Entity, true) },
			"gliding":     func() { beings.Toggling(p, entities.Glide, true) },
			"morning":     func() { beings.Rising(p, geom.BlockPos{}) },
			"push":        func() { beings.Shoving(it, nil, entities.ShovedByHit, 1, geom.Vec3{}) },
			"speed":       func() { beings.Hurling(p, geom.Vec3{}) },
			"clothes":     func() { beings.Dresses() },
			"grid":        func() { windows.Making(w, &stack, false) },
			"attack":      func() { beings.Attacking(p, it, true) },
			"reset":       func() { beings.Resetting(p, it, 1) },
			"throw":       func() { beings.Throwing(p, it, &thrown) },
			"ready arrow": func() { beings.Readying(p, stack, stack) },
			"crossbow":    func() { beings.Loading(it, stack, false, &flag) },
			"let go":      func() { beings.Letting(p, stack, 1) },
			"cooldown":    func() { beings.Cooling(p, stack, name, &number) },
			"shield":      func() { beings.Disabling(p, it, &number) },
			"gear":        func() { beings.Exchanging(p, stack, 0, stack) },
			"home":        func() { beings.Homing(p, &home) },
			"dream":       func() { beings.Dreaming(p) },
			"sated":       func() { beings.Sated(p, 1) },
			"effort":      func() { beings.Tiring(p, entities.Sprinting, 1) },
			"restless":    func() { r.api.Restless(p, geom.BlockPos{}, entities.NotNow, true, &note) },
			"decoration":  func() { r.api.Decorated(p, message) },
			"sights":      func() { r.api.tellSights() },
			"keys":        func() { r.api.Pressing(p, 1) },
			"statistic":   func() { r.api.Counting(p, name, name, 0, 1) },
			"mistake":     func() { crowd.Failing(s, geom.Vec3{}, &mistake) },
			"handshake":   func() { crowd.Greeter() },
			"words":       func() { crowd.Suggesting(s, "", &hints) },
			"client tick": func() { crowd.ClientTick(s) },
			"sign":        func() { r.api.Lettering(p, &in.SignText{}) },
			"revoking":    func() { feats.Revoking(p, name, "") },
			"undone":      func() { feats.Undone(p, name) },
			"options":     func() { crowd.Adjusting(s, in.Settings{}) },
			"crafted":     func() { windows.Crafted(w, stack) },
			"choice":      func() { windows.Choosing(w, &name) },
			"beacon":      func() { windows.Tuning(at, &effect, &effect, &flag) },
			"furnace":     func() { windows.Emptying(at, stack, &number) },
			"bundle":      func() { windows.Scrolled(w, 0, 0, 1) },
			"offer":       func() { windows.Selecting(w, 0) },
			"trade":       func() { windows.Trading(w, &deal) },
			"worn anvil":  func() { r.api.Worn(p, w, 0, &state) },
			"place":       func() { feats.Carrying(p, 0, stack, stack) },
			"offers":      func() { windows.Offering(w, stack, 0, nil) },
			"enchantment": func() { windows.Enchanting(w, stack, 0, &number, &levels) },
			"arm":         func() { r.api.Swinging(p, false) },
			"settings":    func() { r.api.Adjusted(p, "", 0) },
			"pack":        func() { r.api.Unpacked(p, in.ResourcePack{}) },
			"weather":     func() { r.api.Raining(r.levels[0], false, true, "") },
			"chunks":      func() { r.api.tellChunks() },
			"loaded":      func() { crowd.Shown(s, false) },
			"jump":        func() { crowd.Jumping(s, &place) },
			"first place": func() { crowd.Settling(s, &place) },

			"entering":    func() { beings.Entered(it, r.levels[0]) },
			"going":       func() { beings.Going(it, r.levels[0], entities.Died) },
			"shedding":    func() { beings.Shedding(it, it) },
			"planning":    func() { beings.Planning(r.levels[0], geom.Vec3{}, 0, "", nil) },
			"fusing":      func() { beings.Fusing(it, it) },
			"lunge":       func() { beings.Lunging(it, &number) },
			"phantom":     func() { beings.Haunting(r.levels[0], geom.Vec3{}, p) },
			"escape":      func() { beings.Escaping(it, entities.FromHarm) },
			"way home":    func() { beings.Homebound(it) },
			"digging":     func() { beings.Digging(it, geom.BlockPos{}) },
			"laying":      func() { beings.Laying(it, geom.BlockPos{}, &count) },
			"witch":       func() { beings.Potioning(it, nil, entities.Drinks, &stack) },
			"puffing":     func() { beings.Puffing(it, 1) },
			"fireball":    func() { beings.Spitting(it, it) },
			"dragon ball": func() { beings.Splitting(it, it, nil) },
			"dragon mist": func() { beings.Flaming(it, it) },
			"search":      func() { r.api.Searching(r.levels[0], geom.BlockPos{}, &search) },
			"rules":       func() { crowd.Binding(nil, line, nil) },
			"clash":       func() { beings.Clashing(it, it) },
			"landing":     func() { beings.Landing(it, geom.BlockPos{}, &distance) },
			"pang":        func() { beings.Aching(it, 0, 0) },
			"scuff":       func() { beings.Scuffing(it, stack, 1) },
			"water":       func() { beings.Drenching(it, &drench) },
			"quote":       func() { windows.Quoting(w, 0, stack) },
			"curse":       func() { beings.Cursing(it, p) },
			"doubling":    func() { beings.Doubling(it, it) },
			"swallowing":  func() { beings.Swallowing(it, p, stack, &stack) },
			"conceiving":  func() { beings.Fertilizing(it, it, nil, stack, &number) },
			"sitting":     func() { beings.Sitting(it, true) },
			"mourning":    func() { beings.Mourning(it, &message) },
			"bobbing":     func() { beings.Bobbing(it, entities.OnWater) },
			"building":    func() { beings.Constructing(it, r.levels[0], nil) },
			"sorting":     func() { beings.Sorting(it, r.levels[0], geom.BlockPos{}, stack, always) },
			"hum":         func() { raids.Resonating(r.levels[0], geom.BlockPos{}, nil) },
			"raider":      func() { raids.Revealing(r.levels[0], geom.BlockPos{}, it) },
			"dragon egg":  func() { raids.Bequeathing(r.levels[0], geom.BlockPos{}, &state, true) },
			"age lock":    func() { beings.Rooting(p, it, stack, false, true) },
			"pose":        func() { beings.Posed(p.Entity, 0) },
			"step":        func() { beings.Moving(it, &to, &to) },
			"breath":      func() { beings.Breathing(p.Entity, &number) },
			"hop":         func() { beings.Hopping(it) },
			"arrows":      func() { beings.Lodging(p.Entity, 0, &number, false) },
			"bump":        func() { beings.Bumping(it, geom.BlockPos{}, geom.Vec3{}) },
			"touch":       func() { beings.Meeting(it, it, &yes, &yes) },
			"ride":        func() { beings.Ticked(it) },
			"ready":       func() { r.api.Readying(it, 0, nil) },
			"exit":        func() { r.api.Exiting(it, Loc{}, geom.Vec3{}, &to) },
			"clock":       func() { r.api.Skipping(r.levels[0], "", true, 0, &ticks) },
			"spawn":       func() { r.api.SpawnMoved(r.levels[0], geom.BlockPos{}, geom.Rot{}) },
			"loot":        func() { r.api.Looting(blocks.Place{}, nil, "", 0, nil) },
			"rule":        func() { r.api.Ruling(nil, r.levels[0], cmds.Rule{}, 1) },
			"difficulty":  func() { r.api.Hardening(nil, r.levels[0], 1) },
			"border":      func() { r.api.Bordering(r.levels[0], cmds.Border{}, &border) },
			"new border":  func() { r.api.Bordered(r.levels[0], 0, 0, 0) },
			"whitelist":   func() { r.api.Guarded(true) },
			"luring":      func() { beings.Luring(p, &number) },
		} {
			bus.asked.Store(0)
			report()
			want := int64(1)
			if name == "join" { // also for those who hear of every entity
				want = 2
			}
			if n := bus.asked.Load(); n != want {
				t.Errorf("%s asked the bus %d times", name, n)
			}
			if n := testing.AllocsPerRun(100, report); n != 0 {
				t.Errorf("%s allocates %v times", name, n)
			}
		}
	})
}

func TestFrequentSubscriptionsAreIndependent(t *testing.T) {
	bus := &fake.Plugins{}
	b := New(Options{Bus: bus}).Beings()
	e := &entity.Entity{ID: 42}
	bus.On(event.KindArrowBodyCount, func(ev event.Event) {
		x := ev.(*event.ArrowBodyCount)
		if x.ID != 42 || x.Was != 2 || x.Now != 0 || !x.Anew {
			t.Errorf("arrows: %+v", x)
		}
		x.Cancelled = true
	})
	var n int32
	if b.Wants() != 0 || !b.Breathing(e, &n) || b.Lodging(e, 2, &n, true) {
		t.Fatal("only the arrow count should be cancelled")
	}
	bus.On(event.KindVehicleBlockCollision, func(event.Event) {})
	if got := b.Wants(); got != entities.BlockBumps {
		t.Fatalf("block collision subscriptions: %b", got)
	}
	bus.On(event.KindVehicleEntityCollision, func(event.Event) {})
	bus.On(event.KindEntityAirChange, func(ev event.Event) {
		x := ev.(*event.EntityAirChange)
		if x.Cancelled {
			t.Error("reused a cancelled answer")
		}
		if x.Now == 1 {
			x.Cancelled = true
			return
		}
		inner := int32(1)
		if b.Breathing(e, &inner) || x.Now != 2 {
			t.Fatal("the nested breath disturbed the outer one")
		}
		x.Now = 3
	})
	if got := b.Wants(); got != entities.Bumps|entities.Breaths {
		t.Fatalf("subscriptions after registration: %b", got)
	}
	joining := &entity.Entity{ID: 43, Logic: &entities.Player{}}
	if !b.Breathing(joining, &n) || !b.Lodging(joining, 2, &n, true) || joining.Seen {
		t.Fatal("a player became known to plugins before joining")
	}
	for range 2 {
		n = 2
		if !b.Breathing(e, &n) || n != 3 {
			t.Fatalf("breath: %d", n)
		}
	}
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
		ids := []int32{c.id}
		speed := int32(r.data.ID("minecraft:attribute", "minecraft:movement_speed"))
		r.api.bus = emptyHandlers{}
		defer func() { r.api.bus = r.host }()
		blocks := [2]registry.State{0, r.state("minecraft:stone")}
		// The first change of a section of one state needs more memory for it.
		for i := range 40 {
			_, _ = core.BlockSet(0, geom.BlockPos{X: int32(i % 3), Y: 3}, blocks[i%2], false)
		}
		turn := 0
		place := session.Place{Level: r.levels[0], Pos: geom.Vec3{X: 9}}
		here := entities.Place{Level: r.levels[0]}
		var count int32
		var takes, pushes bool
		crowd, beings, hit := r.api.Sessions(), r.api.Beings(), entities.Hit{Source: r.entities.Damage("minecraft:cactus"), Amount: 1}
		for name, x := range map[string]struct {
			most float64
			op   func()
		}{
			"block.get":               {0, func() { _, _ = core.BlockGet(0, geom.BlockPos{Y: -1}) }},
			"block.section":           {0, func() { _, _ = core.BlockSection(0, 0, 0, 0) }},
			"block.light":             {0, func() { _, _ = core.BlockLight(0, 0, 0, 0) }},
			"block.biomes":            {0, func() { _, _ = core.BlockBiomes(0, 0, 0, 0) }},
			"block.set":               {0, func() { turn++; _, _ = core.BlockSet(0, geom.BlockPos{Y: 3}, blocks[turn%2], false) }},
			"world.loaded":            {0, func() { _, _ = core.WorldLoaded(0, 1, 1) }},
			"entity.info":             {0, func() { _, _ = core.EntityInfo(cow) }},
			"entity.loc":              {0, func() { _, _ = core.EntityLoc(c.id) }},
			"entity.getNumber":        {0, func() { _, _ = core.EntityGetNumber(c.id, uint16(NumHealth)) }},
			"server.playerNumbers":    {1, func() { _, _ = core.ServerPlayerNumbers(ids) }},
			"server.playerPlaces":     {1, func() { _, _ = core.ServerPlayerPlaces(ids) }},
			"server.playerAttributes": {1, func() { _, _ = core.ServerPlayerAttributes(ids, speed) }},
			"entity.setFlags":         {0, func() { _ = core.EntitySetFlags(cow, 1<<FlagSilent, 0) }},
			"entity.velocity":         {0, func() { _ = core.EntityVelocity(cow, geom.Vec3{}) }},
			"player.invItem":          {0, func() { _, _ = core.PlayerInvItem(c.id, 0) }},
			"player.invAll":           {1, func() { _, _ = core.PlayerInvAll(c.id) }},
			"player.invChanges":       {0, func() { _, _ = core.PlayerInvChanges(c.id, 0) }},
			"inv.slot":                {0, func() { _, _ = core.InvSlot(shop, 0) }},
			"inv.slots":               {1, func() { _, _ = core.InvSlots(shop) }},
			"inv.writeBack":           {0, func() { row, _ := core.InvSlot(shop, 0); _, _ = core.InvWriteBack(shop, 0, row.Revision, item.Stack{}) }},
			"inv.get":                 {0, func() { _, _ = core.InvGet(shop, 0) }},
			"inv.set":                 {0, func() { _ = core.InvSet(shop, 0, item.Stack{}) }},
			"inv.all":                 {1, func() { _, _ = core.InvAll(shop) }},
			"world.players":           {1, func() { _, _ = core.WorldPlayers(0) }},
			"world.counts":            {0, func() { _, _ = core.WorldCounts(0) }},
			"gone":                    {0, func() { _, _ = core.EntityLoc(4711) }},
			"a move":                  {0, func() { crowd.Moving(s, &place) }},
			"a hit":                   {0, func() { beings.Hurting(s.Body(), &hit) }},
			"a step":                  {0, func() { beings.Moving(s.Body(), &here, &here) }},
			"a client tick":           {0, func() { crowd.ClientTick(s) }},
			"a breath":                {0, func() { beings.Breathing(s.Body(), &count) }},
			"an arrow":                {0, func() { beings.Lodging(s.Body(), 0, &count, false) }},
			"a hop":                   {0, func() { beings.Hopping(s.Body()) }},
			"a vehicle move":          {0, func() { beings.Rolled(s.Body(), s.Body().Body) }},
			"a vehicle tick":          {0, func() { beings.Ticked(s.Body()) }},
			"a block collision":       {0, func() { beings.Bumping(s.Body(), geom.BlockPos{}, geom.Vec3{}) }},
			"an entity collision":     {0, func() { beings.Meeting(s.Body(), s.Body(), &takes, &pushes) }},
		} {
			n := testing.AllocsPerRun(200, x.op)
			for try := 0; n > x.most && try < 3; try++ { // it also counts what other goroutines allocate meanwhile
				n = testing.AllocsPerRun(200, x.op)
			}
			if n > x.most {
				t.Errorf("%s allocates %v times, at most %v", name, n, x.most)
			}
		}
	})
}
