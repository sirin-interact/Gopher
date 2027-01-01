package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// The test data lack most of these mobs, so that others take over their kind or their nature.

func TestPluginsProvokeCreakings(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("cow", creaking())
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180}) // away from it
	e, m := b.put("cow", 0.5, 64, 13.5)
	pig, _ := b.put("pig", 20.5, 64, 0.5)
	x := m.Nature.(*Creaking)
	b.pass(45)
	equal(t, "awake by itself", x.awake, false)
	equal(t, "a pig", b.Provoke(pig, p), false)
	x.knows = nil
	equal(t, "wakes", b.Provoke(e, p), true)
	equal(t, "awake", x.awake, true)
	equal(t, "target", m.mind.target, p.ID)
	b.until("it gets closer", 400, func() bool { return flat(e, p.Entity) < 8 })
	equal(t, "awake on its way", x.awake, true)
	equal(t, "sleeps", b.Provoke(e, nil), true)
	equal(t, "target then", m.mind.target, entity.ID(0))
	b.pass(5)
	equal(t, "awake again", x.awake, false)
	x.crumbs = 3
	equal(t, "one that falls apart", b.Provoke(e, p), false)
}

func TestPluginsDisturbWardens(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e, m := b.put("cow", 0.5, 64, 8.5)
	at := geom.Vec3{X: 9.5, Y: 64, Z: 3.5}
	equal(t, "a cow", b.Disturb(e, at), false)
	x := &Warden{calm: 3}
	m.Nature = x
	equal(t, "a warden", b.Disturb(e, at), true)
	equal(t, "minds the place", x.curious && x.wary > 0 && x.place == at, true)
	equal(t, "ticks until it digs itself in", x.calm, int32(wardenCalm))
	m.mind.target = p.ID
	b.Disturb(e, geom.Vec3{})
	equal(t, "the place while it hunts", x.place, at)
}

func TestPluginsGuideDolphins(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("cow", 0.5, 64, 0.5)
	to := geom.BlockPos{X: 100, Y: 50, Z: -20}
	equal(t, "a cow", b.SetTreasure(e, &to), false)
	x := &Dolphin{}
	m.Nature = x
	equal(t, "takes it", b.SetTreasure(e, &to), true)
	equal(t, "one that leads nobody", TreasureOf(e) == nil, true)
	x.treasure = &geom.BlockPos{X: 1}
	equal(t, "where it leads", *TreasureOf(e), geom.BlockPos{X: 1})
	b.SetTreasure(e, &to)
	equal(t, "where a plugin lets it lead", *TreasureOf(e), to)
	b.SetTreasure(e, nil)
	equal(t, "nowhere", TreasureOf(e) == nil, true)
}

func TestPluginsAskSniffers(t *testing.T) {
	b := newMeadow(t, nil)
	b.data.Tags[blocks]["minecraft:sniffer_diggable_block"] = []registry.ID{b.data.ID(blocks, "minecraft:grass_block")}
	e, m := b.put("cow", 0.5, 64, 0.5)
	m.Dull = true
	b.pass(2)
	here := Spot{Dim: e.Dim, Pos: geom.BlockPos{Y: 64}}
	_, found := b.PlaceToDig(e)
	equal(t, "a cow", b.CanDig(e) || found || Explore(e, here, true) || ExploredBy(e) != nil, false)

	m.Nature = &Sniffer{}
	equal(t, "digs", b.CanDig(e), true)
	b.blocks.Put(0, 63, 2, "stone") // below its nose
	equal(t, "digs in stone", b.CanDig(e), false)
	b.blocks.Put(0, 63, 2, "grass_block")
	b.SetGrowth(e, -100)
	equal(t, "digs as a child", b.CanDig(e), false)
	b.SetGrowth(e, 0)
	m.fluids.Water = 1
	equal(t, "digs in water", b.CanDig(e), false)
	m.fluids.Water = 0

	at, ok := b.PlaceToDig(e)
	if !ok || at.Y != 64 || max(at.X, -at.X, at.Z, -at.Z) > snifferSide {
		t.Errorf("a place to dig: %v, %v", at, ok)
	}
	b.data.Tags[blocks]["minecraft:sniffer_diggable_block"] = nil
	_, ok = b.PlaceToDig(e)
	equal(t, "a place where no ground is soft", ok, false)

	for i := range int32(snifferKnows + 1) {
		Explore(e, Spot{Dim: e.Dim, Pos: geom.BlockPos{X: i, Y: 64}}, true)
	}
	list := ExploredBy(e)
	equal(t, "places that it knows", len(list), snifferKnows)
	equal(t, "the oldest", list[0].Pos.X, int32(1))
	Explore(e, list[0], false)
	Explore(e, list[3], true)
	list = ExploredBy(e)
	equal(t, "places without one of them", len(list), snifferKnows-1)
	equal(t, "the oldest then", list[0].Pos.X, int32(2))
	equal(t, "the newest", list[len(list)-1].Pos.X, int32(4))
	e.Extra = b.Save(e) // as if it came from a file
	for _, at := range list {
		Explore(e, at, false)
	}
	equal(t, "a file names places that it has forgotten", farmMemory(b.Save(e), snifferExplored) == nil, true)
}

func TestPluginsServeWitches(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("zombie", witchSpecies())
	p, _ := b.join("Anna", 8.5, 64, 8.5)
	b.SetMode(p, Creative)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	pig, _ := b.put("pig", 0.5, 64, 12.5)
	potion := b.stack("potion", 3)
	sips := func(what string, want int32) {
		t.Helper()
		if n, ok := Sips(e); !ok || n != want {
			t.Errorf("%s: %d, %v, want %d", what, n, ok, want)
		}
	}
	_, drinks := Sips(pig)
	equal(t, "a pig", drinks || SetSips(pig, 3) || b.Serve(pig, potion), false)
	sips("at first", 0)
	equal(t, "takes ticks", SetSips(e, 7), true)
	sips("while she has nothing", 0)

	equal(t, "drinks", b.Serve(e, potion), true)
	sips("from now on", witchGulp)
	equal(t, "holds", m.Gear[MainHand], b.stack("potion", 1))
	equal(t, "is slower", m.modified(b.known.speed, witchDrinking), true)
	b.pass(5)
	sips("after a while", witchGulp-5)
	SetSips(e, 2)
	b.pass(3)
	sips("in the end", 0)
	equal(t, "holds then", m.Gear[MainHand], item.Stack{})
	equal(t, "is slower then", m.modified(b.known.speed, witchDrinking), false)

	b.Serve(e, potion)
	equal(t, "stops", b.Serve(e, item.Stack{}), true)
	sips("when she has stopped", 0)
	equal(t, "holds after that", m.Gear[MainHand], item.Stack{})
}

func TestPluginsShowSheepToEvokers(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	sheep, _ := b.put("sheep", 5.5, 64, 0.5)
	pig, _ := b.put("pig", 0.5, 64, 5.5)
	equal(t, "a zombie", b.SetWool(e, sheep), false)
	x := &Caster{}
	m.Nature = x
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	next := func() entity.ID { return evokerSheep(&thought{w: w, e: e, m: m, b: &e.Body}, x) }
	equal(t, "chooses a white one", next(), entity.ID(0))
	equal(t, "takes a pig", b.SetWool(e, pig), false)
	equal(t, "takes a sheep", b.SetWool(e, sheep), true)
	equal(t, "has it", b.WoolOf(e), sheep)
	equal(t, "chooses it", next(), sheep.ID)

	x.spell, x.about = &evokerDyes, pig.ID
	b.SetWool(e, sheep)
	equal(t, "its spell is about", x.about, sheep.ID)
	again := &Caster{}
	again.takesOver(b.Entities, x)
	equal(t, "goes on with something else changed", again.spell == &evokerDyes && again.wool == sheep.ID && again.about == sheep.ID, true)
	evokerRests(b.Entities, e, m, nil)
	equal(t, "has one after its spell", b.WoolOf(e) == nil, true)
	x.spell, x.about, x.wool = &evokerDyes, sheep.ID, sheep.ID
	b.SetWool(e, nil)
	equal(t, "its spell is about nobody", x.about, entity.ID(0))

	// The next spell may begin before it has put its arms down.
	fangs := func() {
		x.Ticks = 0
		evokerRaisesArms(b.Entities, e, m, &deed{other: pig.ID, n: float32(evokerFangs.code)})
		equal(t, "casts", x.spell, &evokerFangs)
	}
	x.wool = sheep.ID
	fangs()
	equal(t, "has one that it has dyed", b.WoolOf(e) == nil, true)
	b.SetWool(e, sheep)
	fangs()
	equal(t, "has one for later", b.WoolOf(e), sheep)
}

// TestSpellsCutShort lets other data end a spell before it works, and raise the arms of an evoker again later.
func TestSpellsCutShort(t *testing.T) {
	b := newMeadow(t, nil)
	e, m := b.put("zombie", 0.5, 64, 0.5)
	x := &Caster{spell: &evokerDyes, warm: 5}
	m.Nature = x
	evokerRests(b.Entities, e, m, nil)
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	x.Ticks, m.deeds = 20, nil
	for range 10 {
		evokerActs(&thought{w: w, e: e, m: m, b: &e.Body})
	}
	equal(t, "deeds without a spell", len(m.deeds), 0)
}

func TestPluginsKeepSlimesWhereTheyAre(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 8.5, 64, 0.5)
	b.SetMode(p, Creative)
	e, m := b.put("slime", 0.5, 64, 0.5)
	m.Nature.(*Slime).become(b.Entities, e, 2)
	pig, _ := b.put("pig", 0.5, 64, 30.5)
	_, hops := Roams(pig)
	equal(t, "a pig", hops || SetRoams(pig, false), false)
	is := func(what string, want bool) {
		t.Helper()
		if on, ok := Roams(e); on != want || !ok {
			t.Errorf("%s: %v, %v, want %v", what, on, ok, want)
		}
	}
	is("at first", true)
	equal(t, "its file names what is usual", b.Save(e).Has(savedHomely), false)
	equal(t, "takes it", SetRoams(e, false), true)
	if err := b.Rewrite(e, b.Save(e)); err != nil {
		t.Fatal(err)
	}
	is("with something else changed", false)
	b.pass(400)
	equal(t, "stays", [2]float64{e.Body.Pos.X, e.Body.Pos.Z}, [2]float64{0.5, 0.5})
	equal(t, "turns", e.Body.Rot.Yaw, float32(0))
	b.SetMode(p, Survival)
	b.until("it is after somebody", 600, func() bool { return flat(e, p.Entity) < 4 })
	b.SetMode(p, Creative)
	b.pass(20)
	SetRoams(e, true)
	at := e.Body.Pos
	b.until("it hops around", 400, func() bool { return between(at, e.Body.Pos) > 1 })
}

func TestPluginsFeedSulfurCubes(t *testing.T) {
	b := newMeadow(t, nil)
	b.teach("slime", newSulfurCube(&sulfurTraits{bounces: registry.None, slides: registry.None, drags: registry.None}))
	e, m := b.put("slime", 0.5, 64, 0.5)
	pig, _ := b.put("pig", 0.5, 64, 12.5)
	x, stone := m.Nature.(*SulfurCube), b.stack("stone", 5)
	equal(t, "a pig", b.Swallow(pig, stone), false)
	equal(t, "swallows", b.Swallow(e, stone), true)
	equal(t, "has", m.Gear[BodyArmor], b.stack("stone", 1))
	equal(t, "swallows the same", b.Swallow(e, stone), false)
	equal(t, "swallows something else", b.Swallow(e, b.stack("bread", 1)), true)
	equal(t, "drops the first one", b.dropped()["minecraft:stone"], int32(1))
	x.Fuse = 20
	equal(t, "swallows while it is lit", b.Swallow(e, stone), false)
	x.Fuse = -1
	equal(t, "lets go", b.Swallow(e, item.Stack{}), true)
	equal(t, "drops the second one", b.dropped()["minecraft:bread"], int32(1))
	equal(t, "has nothing", m.Gear[BodyArmor].Empty(), true)
	equal(t, "lets go twice", b.Swallow(e, item.Stack{}), false)
	b.SetGrowth(e, -100)
	equal(t, "a small one", b.Swallow(e, stone), false)
	SetRoams(e, false)
	roams, _ := Roams(e)
	equal(t, "hops around", roams, false)
}
