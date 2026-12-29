package progress

import (
	"context"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

func TestTickAndLocation(t *testing.T) {
	s := noticing(t, map[string][2]string{"tick": {"tick", ""}, "location": {"location", ""}}, nil)
	list := []*person{s.enter("Alice"), s.enter("Bob")}
	counts, last := map[string]int{}, [2]uint64{}
	for range 40 {
		s.turns(1, list...)
		for i, p := range list {
			for _, name := range s.noticed(p) {
				if counts[name]++; name == "a:location" {
					last[i] = s.now
				}
			}
		}
	}
	if counts["a:tick"] != 80 || counts["a:location"] != 4 || last[0] == last[1] {
		t.Errorf("two players had %v in 40 ticks, the last places in ticks %v", counts, last)
	}
}

func TestInventoryChanged(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"any": {"inventory_changed", ""}, "stone": {"inventory_changed", `{"items":[{"items":"stone"}]}`},
		"full": {"inventory_changed", `{"slots":{"full":{"min":1}}}`}, "pair": {"inventory_changed", `{"items":[{"items":"stone"},{"items":"egg"}]}`},
	}, nil)
	p := s.enter("Alice")
	p.inv.Set(3, s.stack("stone", 1))
	for _, x := range []struct {
		about string
		slot  int
		to    item.Stack
		want  []string
	}{
		{"what somebody brings along", 3, s.stack("stone", 1), []string{"any", "stone"}},
		{"the same again", 3, s.stack("stone", 1), nil},
		{"a full stack", 3, s.stack("stone", 64), []string{"any", "full", "stone"}},
		{"an egg in the other hand", 40, s.stack("egg", 2), []string{"any", "full", "pair"}},
		{"fewer eggs", 40, s.stack("egg", 1), []string{"any", "full", "pair"}},
		{"no stone", 3, item.Stack{}, []string{"any"}},
	} {
		p.inv.Set(x.slot, x.to)
		s.turns(1, p)
		s.expect(p, x.about, x.want...)
		s.turns(1, p)
		s.expect(p, x.about+", a tick later")
	}
	// What changed while nobody cared is no news later.
	open := s.players[p.ID].open
	clear(open)
	p.inv.Set(7, s.stack("stone", 1))
	s.turns(1, p)
	s.noticed(p)
	s.turns(1, p)
	s.expect(p, "a stone of long ago")
	p.inv.Set(8, s.stack("coal", 1))
	s.turns(1, p)
	s.expect(p, "coal, after a stone of long ago", "any", "pair")
}

// What a criterion says about the place and the clothes of a player is compared with where it is and what it wears.
func TestBiomeAndClothes(t *testing.T) {
	wears := func(slot string) [2]string {
		return [2]string{"tick", `{"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"equipment":{"` + slot + `":{"items":"egg"}}}}}`}
	}
	s := noticing(t, map[string][2]string{
		"desert":   {"tick", `{"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"location":{"biomes":"desert"}}}}`},
		"mainhand": wears("mainhand"), "offhand": wears("offhand"), "feet": wears("feet"), "legs": wears("legs"), "chest": wears("chest"), "head": wears("head"),
	}, nil)
	here := land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
	s.level.Blocks = here
	p := s.enter("Alice")
	here.become(s.data.ID("minecraft:worldgen/biome", "minecraft:desert"))
	s.turns(1, p)
	s.expect(p, "in the desert", "desert")
	here.become(s.data.ID("minecraft:worldgen/biome", "minecraft:plains"))
	s.turns(1, p)
	s.expect(p, "in the plains")
	for slot, name := range map[uint8]string{entities.MainHand: "mainhand", entities.OffHand: "offhand", entities.Feet: "feet", entities.Legs: "legs", entities.Chest: "chest", entities.Head: "head"} {
		p.Gear[slot] = s.stack("egg", 1)
		s.turns(1, p)
		s.expect(p, "an egg", name)
		p.Gear[slot] = item.Stack{}
	}
}

func (s *scene) savedEntrance(p *person) []any {
	if l, _ := p.Kept().List("entered_nether_pos"); l.Len() > 0 {
		return l.Items
	}
	return nil
}

func TestTravel(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"left": {"changed_dimension", `{"from":"overworld"}`}, "nether": {"changed_dimension", `{"to":"the_nether"}`},
		"end": {"changed_dimension", `{"from":"the_nether","to":"the_end"}`}, "home": {"changed_dimension", `{"to":"overworld"}`},
		"far": {"nether_travel", `{"distance":{"horizontal":{"min":100}}}`}, "start": {"nether_travel", `{"start_position":{"position":{"x":{"min":9,"max":11}}}}`},
		"any": {"changed_dimension", ""}, "way": {"nether_travel", ""},
	}, nil)
	below, last := s.addLevel(1, nether, 1), s.addLevel(2, end, 2)
	p := s.enter("Alice")
	for i, x := range []struct {
		to    *tick.Level
		x     float64
		want  []string
		saved bool
	}{
		{s.level, 10, nil, false}, {s.level, 10, nil, false},
		{below, 1, []string{"any", "left", "nether"}, true}, {below, 100, nil, true}, {s.level, 50, []string{"any", "home", "start", "way"}, false},
		{below, 1, []string{"any", "left", "nether"}, true}, {s.level, -60, []string{"any", "far", "home", "way"}, false},
		{below, 1, []string{"any", "left", "nether"}, true}, {last, 1, []string{"any", "end"}, false}, {below, 1, []string{"any", "nether"}, false}, {s.level, 120, []string{"any", "home"}, false},
		{last, 1, []string{"any", "left"}, false}, {s.level, 1, []string{"any", "home"}, false},
	} {
		s.move(p, x.to, x.x, 64, 0)
		s.turns(1, p)
		s.expect(p, "way "+string(rune('a'+i)), x.want...)
		if saved := s.savedEntrance(p); (saved != nil) != x.saved || x.saved && len(saved) != 3 {
			t.Errorf("way %c: the way into the nether is %v", 'a'+i, saved)
		}
	}

	// Who left the server in the nether comes back from there later.
	for _, x := range []struct {
		saved any
		want  []string
	}{
		{nbt.NewList(nbt.Double, 10.0, 64.0, 0.0), []string{"any", "home", "start", "way"}}, {nbt.NewList(nbt.Double, 10.0, 64.0), []string{"any", "home"}},
		{nbt.NewList(nbt.String, "a", "b", "c"), []string{"any", "home"}}, {"here", []string{"any", "home"}}, {nil, []string{"any", "home"}},
	} {
		p := s.enter("Bob")
		if x.saved != nil {
			p.Kept().Put("entered_nether_pos", x.saved)
		}
		s.move(p, below, 1, 64, 0)
		s.turns(1, p)
		s.expect(p, "joining in the nether")
		s.move(p, s.level, 12, 64, 0)
		s.turns(1, p)
		s.expect(p, "coming home", x.want...)
		if _, ok := p.Kept().Get("entered_nether_pos"); ok {
			t.Errorf("%v is still saved", x.saved)
		}
	}

	// Only who comes from the nether has travelled through it.
	for _, x := range []struct {
		way  []*tick.Level
		want []string
	}{{[]*tick.Level{s.level}, []string{"any", "home"}}, {[]*tick.Level{below, s.level}, []string{"any", "home", "nether", "start", "way"}}} {
		p := s.enter("Carol")
		p.Kept().Put("entered_nether_pos", nbt.NewList(nbt.Double, 10.0, 64.0, 0.0))
		s.move(p, last, 1, 64, 0)
		s.turns(1, p)
		for _, l := range x.way {
			s.move(p, l, 12, 64, 0)
			s.turns(1, p)
		}
		s.expect(p, "from the end", x.want...)
	}
}

func TestLevelsOfPlugins(t *testing.T) {
	for _, strict := range []bool{false, true} {
		s := noticing(t, map[string][2]string{
			"nether": {"changed_dimension", `{"to":"the_nether"}`}, "hell": {"changed_dimension", `{"to":"a:hell"}`}, "mine": {"changed_dimension", `{"to":"a:mine"}`},
			"sky": {"changed_dimension", `{"to":"a:sky"}`}, "travel": {"nether_travel", ""}, "any": {"changed_dimension", ""},
		}, func(e *Env) { e.Strict = strict })
		mine, hell, sky := s.addLevel(1, "a:mine", 0), s.addLevel(2, "a:hell", 1), s.addLevel(3, "a:sky", registry.None)
		if place := s.site(hell).Dimension(); (place == nether) == strict {
			t.Errorf("strict %v: a place of a:hell is in %s", strict, place)
		}
		p := s.enter("Alice")
		s.turns(1, p)
		want := [][]string{nil, {"any", "nether"}, {"any", "travel"}, {"any", "sky"}}
		if strict {
			want = [][]string{{"any", "mine"}, {"any", "hell"}, {"any"}, {"any", "sky"}}
		}
		for i, l := range []*tick.Level{mine, hell, s.level, sky} {
			s.move(p, l, 1, 64, 1)
			s.turns(1, p)
			s.expect(p, string(l.Dim.Key), want[i]...)
		}
	}
}

// Nothing is seen of the dead, and to come back to life is no way to travel.
func TestDeath(t *testing.T) {
	s := noticing(t, map[string][2]string{"tick": {"tick", ""}, "travel": {"changed_dimension", ""}, "back": {"nether_travel", ""}, "fell": {"fall_from_height", ""}}, nil)
	below := s.addLevel(1, nether, 1)
	p := s.enter("Alice")
	s.turns(1, p)
	s.move(p, below, 1, 64, 1)
	s.turns(1, p)
	s.expect(p, "alive in the nether", "tick", "travel")
	home := entities.Place{Level: s.level, Pos: geom.Vec3{Y: 70}}
	for _, quick := range []bool{false, true} {
		p.Fallen = 9
		s.turns(1, p)
		s.noticed(p)
		s.beings.Kill(p.Entity)
		if !quick {
			s.turns(2, p)
			s.expect(p, "dead")
		}
		s.Beings(nil).Respawning(p.Player, &home)
		if _, ok := s.beings.Respawn(p.Player, home); !ok {
			t.Fatal("no respawn")
		}
		s.turns(1, p)
		s.expect(p, "alive again", "tick")
		if s.savedEntrance(p) == nil {
			t.Error("a death forgets the way into the nether")
		}
		s.move(p, below, 1, 64, 1)
		s.turns(1, p)
		s.expect(p, "back in the nether", "tick", "travel")
	}
}

func TestEnterBlock(t *testing.T) {
	for name, c := range map[string][2]string{
		"any": {"enter_block", ""}, "water": {"enter_block", `{"block":"water"}`}, "still": {"enter_block", `{"blocks":"water","state":{"level":"0"}}`},
		"source": {"enter_block", `{"state":{"level":"0"}}`},
		"at":     {"enter_block", `{"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"location":{"position":{"y":{"min":70}}}}}}`},
	} {
		s := noticing(t, map[string][2]string{name: c}, nil) // each alone, because one can be the reason to look for another
		p := s.enter("Alice")
		s.blocks.Put(1, 64, 0, "water")
		s.blocks.Put(5, 65, 0, "water[level=3]")
		s.blocks.Put(5, 63, 0, "stone")
		for _, x := range []struct {
			about string
			x, y  float64
			want  []string
		}{
			{"in the air", -3, 64, nil}, {"beside the water", 0.7, 64, nil}, {"a foot in the water", 0.701, 64, []string{"any", "source", "still", "water"}},
			{"on the water", 1.5, 65, nil}, {"on a stone with the head in the water", 5.5, 64, []string{"any", "water"}}, {"above", 5.5, 70, nil},
			{"outside of the world that is loaded", 1000, 64, nil},
		} {
			s.move(p, s.level, x.x, x.y, 0.5)
			s.turns(1, p)
			s.expect(p, x.about, slices.DeleteFunc(x.want, func(want string) bool { return want != name })...)
		}
		s.move(p, s.level, 1.5, 64, 0.5)
		p.Mode = entities.Spectator
		s.turns(1, p)
		s.expect(p, "a spectator")
	}
}

func TestFall(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"fell": {"fall_from_height", ""}, "deep": {"fall_from_height", `{"distance":{"y":{"min":15}}}`}, "high": {"fall_from_height", `{"start_position":{"position":{"y":{"min":80}}}}`},
	}, nil)
	below := s.addLevel(1, nether, 1)
	s.rules["minecraft:fall_damage"] = 0
	s.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
	p := s.enter("Alice")
	type step struct {
		y      float64
		ground bool
	}
	way := func(steps ...step) {
		for _, x := range steps {
			s.beings.Walk(p.Player, geom.Vec3{X: 0.5, Y: x.y, Z: 0.5}, x.ground)
			s.turns(1, p)
		}
	}
	way(step{80, true})
	s.expect(p, "on a tower")
	way(step{79.9, false}, step{75, false}, step{66, false})
	s.expect(p, "in the air")
	way(step{64, true})
	s.expect(p, "from the tower", "deep", "fell", "high")
	way(step{64, true}, step{65.2, false}, step{65, false}, step{64, true})
	s.expect(p, "a jump", "fell")
	way(step{80, true}, step{79, false})
	s.move(p, below, 0.5, 40, 0.5)
	way(step{39, false}, step{38, true})
	s.expect(p, "what began in another level", "fell")
	s.move(p, s.level, 0.5, 80, 0.5)
	s.blocks.Put(0, 64, 0, "water")
	way(step{80, true}, step{75, false}, step{64.5, false})
	s.expect(p, "into the water", "deep", "fell", "high")
	s.blocks.Put(0, 64, 0, "air")
	s.rules["minecraft:fall_damage"] = 1
	way(step{100, true}, step{90, false}, step{64, true})
	if !p.Dead() {
		t.Fatal("the fall was not deadly")
	}
	s.expect(p, "a deadly fall")
}

func (s *scene) mount(rider, vehicle *entity.Entity) {
	if old := s.level.Ents.ByID(rider.Vehicle); old != nil {
		old.Riders = nil
	}
	rider.Vehicle, vehicle.Riders = vehicle.ID, append(vehicle.Riders, rider.ID)
}

func TestRiding(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"riding": {"started_riding", ""},
		"cow":    {"started_riding", `{"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"vehicle":{"type":"cow","passenger":{"type":"cow"}}}}}`},
	}, nil)
	p, first, second, guest := s.enter("Alice"), s.spawn("cow", 0, 64, 0), s.spawn("cow", 1, 64, 0), s.spawn("cow", 2, 64, 0)
	s.turns(1, p)
	s.expect(p, "on foot")
	s.mount(p.Entity, first)
	s.turns(1, p)
	s.expect(p, "on a cow", "riding")
	s.turns(1, p)
	s.expect(p, "still on it")
	s.mount(guest, first)
	s.turns(1, p)
	s.expect(p, "somebody else gets on", "cow", "riding")
	first.Riders = []entity.ID{p.ID}
	s.turns(1, p)
	s.expect(p, "and off")
	s.mount(p.Entity, second)
	s.turns(1, p)
	s.expect(p, "on another cow", "riding")
	p.Vehicle, second.Riders = 0, nil
	s.turns(1, p)
	s.mount(p.Entity, second)
	s.turns(1, p)
	s.expect(p, "off and on", "riding")
	s.level.Ents.Remove(second.ID, entity.Killed)
	s.turns(1, p)
	s.expect(p, "the cow is gone")
}

type noSlots struct{ world.Slots }

func (noSlots) Reclaim() {}

type engineLog struct{ testing.TB }

func (engineLog) Infof(string, ...any)        {}
func (l engineLog) Warnf(f string, a ...any)  { l.Logf(f, a...) }
func (l engineLog) Errorf(f string, a ...any) { l.TB.Errorf(f, a...) }

type lastTick struct{ e *tick.Engine }

func (lastTick) Name() string     { return "last" }
func (l lastTick) Run(*tick.Tick) { l.e.Stop("done") }

// simulate runs one tick of the engine, in which beings feel where they are.
func (s *scene) simulate() {
	s.t.Helper()
	pool := work.NewPool(1)
	defer pool.Close()
	e := tick.New(tick.Options{
		Clock: tick.Clock{Now: clock.Now, Pause: func() { spin.Pause(1) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: noSlots{},
		Online: func() int { return 0 }, Log: engineLog{s.t},
	})
	e.AddLevel(s.level)
	s.beings.Install(e, 1)
	e.AddEnd(lastTick{e})
	if err := e.Run(context.Background()); err != nil {
		s.t.Fatal(err)
	}
}

func TestRidingThroughLava(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"lava": {"ride_entity_in_lava", ""},
		"far":  {"ride_entity_in_lava", `{"distance":{"horizontal":{"min":5}},"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"vehicle":{"type":"player"}}}}`},
	}, nil)
	p, horse := s.enter("Alice"), s.enter("Bob")
	horse.Invulnerable = true
	s.move(horse, s.level, 0.5, 64, 0.5)
	s.move(p, s.level, 0.5, 66, 0.5)
	s.mount(p.Entity, horse.Entity)
	s.simulate()
	s.turns(1, p)
	s.expect(p, "on dry land")
	s.blocks.Put(0, 64, 0, "lava")
	s.simulate()
	s.turns(1, p)
	s.expect(p, "in lava", "lava")
	p.Body.Pos.X = 6.5
	s.turns(1, p)
	s.expect(p, "through lava", "far", "lava")
	s.blocks.Put(0, 64, 0, "air")
	s.simulate()
	s.turns(1, p)
	s.expect(p, "out of it")
	s.blocks.Put(0, 64, 0, "lava")
	s.simulate()
	s.turns(1, p)
	s.expect(p, "in lava again", "lava")
	p.Vehicle, horse.Riders = 0, nil
	s.turns(1, p)
	s.expect(p, "without a horse")
	s.move(p, s.level, 0.5, 66, 0.5)
	s.mount(p.Entity, horse.Entity)
	s.turns(1, p)
	s.expect(p, "on it again", "lava")
}

func TestEffects(t *testing.T) {
	works := map[registry.ID]Effect{}
	potion := func(amplifier, ticks int32) Effect { return Effect{Amplifier: amplifier, Ticks: ticks} }
	s := noticing(t, map[string][2]string{
		"changed": {"effects_changed", ""}, "speed": {"effects_changed", `{"effects":{"speed":{}}}`}, "fast": {"effects_changed", `{"effects":{"speed":{"amplifier":{"min":1}}}}`},
		"beacon": {"effects_changed", `{"effects":{"speed":{"ambient":true}}}`},
		"up":     {"levitation", `{"distance":{"y":{"min":5}}}`}, "long": {"levitation", `{"duration":{"min":3}}`},
	}, func(e *Env) {
		e.Effect = func(_ *entities.Player, id registry.ID) (Effect, bool) { x, ok := works[id]; return x, ok }
		e.Ailing = func(*entities.Player) bool { return len(works) > 0 }
	})
	p := s.enter("Alice")
	speed, lift := s.data.ID("minecraft:mob_effect", "minecraft:speed"), s.data.ID("minecraft:mob_effect", "minecraft:levitation")
	for _, x := range []struct {
		about string
		id    registry.ID
		to    Effect
		want  []string
	}{
		{"speed", speed, potion(0, 100), []string{"changed", "speed"}}, {"a tick less", speed, potion(0, 99), nil},
		{"drunk again", speed, potion(0, 200), []string{"changed", "speed"}}, {"a stronger one", speed, potion(1, 50), []string{"changed", "fast", "speed"}},
		{"for ever", speed, potion(1, -1), []string{"changed", "fast", "speed"}}, {"still for ever", speed, potion(1, -1), nil},
		{"the same from a beacon", speed, Effect{Amplifier: 1, Ticks: -1, Ambient: true}, []string{"beacon", "changed", "fast", "speed"}},
		{"back again", speed, potion(1, -1), []string{"changed", "fast", "speed"}},
		{"levitation", lift, potion(0, 9), []string{"changed", "fast", "speed"}},
	} {
		works[x.id] = x.to
		s.turns(1, p)
		s.expect(p, x.about, x.want...)
	}
	s.turns(1, p)
	s.move(p, s.level, 0.5, 68, 0.5)
	s.turns(1, p)
	s.expect(p, "four blocks up in two ticks")
	s.move(p, s.level, 0.5, 69, 0.5)
	s.turns(1, p)
	s.expect(p, "five blocks up in three ticks", "long", "up")
	delete(works, lift)
	s.turns(1, p)
	s.expect(p, "the end of it", "changed", "fast", "speed")
	works[lift] = potion(0, 9)
	s.turns(1, p)
	s.noticed(p)
	s.turns(1, p)
	s.expect(p, "a new flight")
	delete(works, speed)
	s.turns(1, p)
	s.expect(p, "without speed", "changed")
}

// Players who stand around cost memory only for the look at the place, once in a while.
func TestLookIsCheap(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"stone": {"inventory_changed", `{"items":[{"items":"stone"}]}`}, "egg": {"location", `{"player":{"type":"minecraft:entity_properties","entity":"this","predicate":{"equipment":{"mainhand":{"items":"egg"}}}}}`},
		"water": {"enter_block", `{"block":"water"}`}, "web": {"enter_block", `{"block":"cobweb"}`},
	}, nil)
	p := s.enter("Alice")
	s.blocks.Fill(0, 64, 0, 0, 65, 0, "cobweb")
	p.inv.Set(3, s.stack("egg", 1))
	s.turns(20, p)
	tick := func() {
		for range placeEvery {
			s.now++
			if s.Begin(s.now); !s.Idles(p.Player, s.now) {
				s.Turn(p.Player, s.now)
			}
		}
	}
	if n := testing.AllocsPerRun(100, tick); n > 5 {
		t.Errorf("%v allocations in %d ticks", n, placeEvery)
	}
	s.expect(p, "standing around", "web")
	s.turns(1, p)
	s.idle = 0
	s.turns(placeEvery, p)
	if s.idle != placeEvery-1 {
		t.Errorf("%d of %d turns were idle", s.idle, placeEvery)
	}
}
