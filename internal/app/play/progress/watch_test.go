package progress

import (
	"context"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/container"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/inventory"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

func TestTickAndLocation(t *testing.T) {
	s := noticing(t, map[string][2]string{"tick": {"tick", ""}, "location": {"location", ""}}, nil)
	list, ticks, places := []*person{s.enter("Alice")}, 0, [2][]int{}
	for n := range 60 {
		if n == 7 {
			list = append(list, s.enter("Bob"))
		}
		s.turns(1, list...)
		for i, p := range list {
			for _, name := range s.noticed(p) {
				if name == "a:tick" {
					ticks++
				} else {
					places[i] = append(places[i], n+1)
				}
			}
		}
	}
	if ticks != 60+53 || !slices.Equal(places[0], []int{20, 40, 60}) || !slices.Equal(places[1], []int{27, 47}) { // from when they came
		t.Errorf("%d ticks, and places in %v", ticks, places)
	}
}

// Body armor and saddles are no news, but they are there when something else is.
func TestInventoryChangedBesideTheWindow(t *testing.T) {
	const body, saddle = inventory.Offhand + 1, inventory.Offhand + 2
	if inventory.PlayerSize <= saddle {
		t.Skip("players have no slots for body armor and saddles")
	}
	s := noticing(t, map[string][2]string{
		"any": {"inventory_changed", ""}, "one": {"inventory_changed", `{"slots":{"occupied":1,"empty":42}}`}, "three": {"inventory_changed", `{"slots":{"occupied":3,"empty":40}}`},
		"pair": {"inventory_changed", `{"items":[{"items":"stone"},{"items":"egg"}]}`},
	}, nil)
	p := s.enter("Alice")
	for _, x := range []struct {
		about string
		slot  int
		to    item.Stack
		want  []string
	}{
		{"a stone", 3, s.stack("stone", 1), []string{"any", "one"}}, {"an egg on the body", body, s.stack("egg", 1), nil}, {"and as a saddle", saddle, s.stack("egg", 1), nil},
		{"another stone", 3, s.stack("stone", 2), []string{"any", "pair", "three"}}, {"no egg", body, item.Stack{}, nil},
	} {
		p.inv.Set(x.slot, x.to)
		s.turns(2, p)
		s.expect(p, x.about, x.want...)
	}
}

// A window that opens shows what the player carries, and all of it counts as if it had just come.
func TestOpenedWindowsShowWhatIsCarried(t *testing.T) {
	s := noticing(t, map[string][2]string{"any": {"inventory_changed", ""}, "stone": {"inventory_changed", `{"items":[{"items":"stone"}]}`}}, nil)
	p := s.enter("Alice")
	p.inv.Set(0, s.stack("stone", 1))
	p.inv.Set(20, s.stack("stick", 1))
	look := func(about string, want int) {
		t.Helper()
		if want > 0 && s.Idles(p.Player, s.now) {
			t.Errorf("%s: nobody looks", about)
		}
		s.look(s.players[p.ID], s.now)
		if got := len(s.players[p.ID].pending); got != want {
			t.Errorf("%s: %d are met, want %d", about, got, want)
		}
		s.noticed(p)
	}
	look("two stacks", 3)
	look("nothing", 0)
	open := func(w *container.Window) { p.screen.Open(w, text.Text{}) }
	open(p.screen.CraftingTable(container.Station{}))
	look("a crafting table", 3)
	look("the same", 0)
	open(p.screen.CraftingTable(container.Station{}))
	p.inv.Set(1, s.stack("stick", 1))
	p.inv.Set(20, item.Stack{})
	look("another one, with a stack that moved", 4)
	p.screen.Close(container.ByPlugin)
	look("closed", 0)
	open(p.screen.Lectern(container.Station{}, container.NewLectern(s.env.Items), nil))
	look("a lectern, which shows nothing of it", 0)
}

// Every slot that changes counts, but what is taken out of several slots at once is one change.
func TestSlotsThatChangeTogether(t *testing.T) {
	s := noticing(t, map[string][2]string{"any": {"inventory_changed", ""}}, nil)
	p := s.enter("Alice")
	for _, x := range []struct {
		about  string
		stones [4]int32
		want   int
	}{
		{"three stacks", [4]int32{1, 2, 3}, 3}, {"two of them moved", [4]int32{2, 1, 3}, 2}, {"one gone and one new", [4]int32{0, 1, 3, 1}, 2}, {"all gone", [4]int32{}, 1}, {"nothing", [4]int32{}, 0},
	} {
		for i, n := range x.stones {
			st := item.Stack{}
			if n > 0 {
				st = s.stack("stone", n)
			}
			p.inv.Set(i, st)
		}
		s.look(s.players[p.ID], s.now)
		if got := len(s.players[p.ID].pending); got != x.want {
			t.Errorf("%s: %d changes, want %d", x.about, got, x.want)
		}
		s.noticed(p)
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

// A look at the place of a player is left to the tick goroutine when it meets something, or asks for more than the place and the clothes.
func TestIdleLooksAtPlaces(t *testing.T) {
	person := func(predicate string) string {
		return `{"type":"minecraft:entity_properties","entity":"this","predicate":` + predicate + `}`
	}
	desert, plains := person(`{"location":{"biomes":"desert"}}`), person(`{"location":{"biomes":"plains"}}`)
	for about, x := range map[string]struct {
		player      string
		idles, fits bool
	}{
		"another biome":        {desert, true, false},
		"this biome":           {plains, false, true},
		"another dimension":    {person(`{"location":{"dimension":"the_nether"}}`), true, false},
		"this dimension":       {person(`{"location":{"dimension":"overworld"}}`), false, true},
		"no structure":         {person(`{"location":{"structures":[]}}`), true, false},
		"too low":              {person(`{"location":{"position":{"y":{"min":70}}}}`), true, false},
		"another floor":        {person(`{"stepping_on":{"block":{"blocks":"glass"}}}`), true, false},
		"no boots":             {person(`{"equipment":{"feet":{"items":"leather_boots"}},"stepping_on":{"block":{"blocks":"stone"}}}`), true, false},
		"not in a desert":      {`{"type":"minecraft:inverted","term":` + desert + `}`, false, true},
		"not in the plains":    {`{"type":"minecraft:inverted","term":` + plains + `}`, true, false},
		"one of both":          {`{"type":"minecraft:any_of","terms":[` + desert + `,` + plains + `]}`, false, true},
		"both":                 {`{"type":"minecraft:all_of","terms":[` + plains + `,` + desert + `]}`, true, false},
		"chance":               {`{"type":"minecraft:random_chance","chance":0}`, false, false},
		"chance in the plains": {`{"type":"minecraft:all_of","terms":[` + plains + `,{"type":"minecraft:random_chance","chance":0}]}`, false, false},
		"flags":                {person(`{"flags":{"is_on_fire":true}}`), false, false},
		"many":                 {person(`{"equipment":{"feet":{"items":"egg","count":{"min":9}}}}`), false, false},
	} {
		s := noticing(t, map[string][2]string{"here": {"location", `{"player":` + x.player + `}`}}, nil)
		here := land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
		s.level.Blocks = here
		here.become(s.data.ID("minecraft:worldgen/biome", "minecraft:plains"))
		p := s.enter("Alice")
		s.turns(3, p)
		s.idle = 0
		s.turns(placeEvery, p)
		if (s.idle == placeEvery) != x.idles {
			t.Errorf("%s: %d of %d turns were idle", about, s.idle, placeEvery)
		}
		if x.fits {
			s.expect(p, about, "here")
		} else {
			s.expect(p, about)
		}
	}
}

// Whatever happens to somebody, a turn that a worker has taken is one in which there was nothing to do. The scene compares each of them.
func TestPackIdleAtRandom(t *testing.T) {
	itemtest.EachPack(t, loadPack, func(t *testing.T, d *registry.Data) {
		r, works := rand.New(rand.NewPCG(1, 1)), map[registry.ID]Effect{}
		s := sceneOf(t, d, func(e *Env) {
			e.Effect = func(_ *entities.Player, id registry.ID) (Effect, bool) { x, ok := works[id]; return x, ok }
			e.Ailing = func(*entities.Player) int { return len(works) }
		})
		here := land{s.blocks, s.level.Dim.NewColumn(geom.ChunkPos{})}
		starts, references := nbt.NewCompound(), nbt.NewCompound()
		for i, name := range []string{"minecraft:fortress", "minecraft:end_city", "minecraft:stronghold", "minecraft:trial_chambers"} {
			piece := nbt.NewCompound().Put("id", "minecraft:jigsaw").Put("BB", []int32{int32(4 * i), 60, 0, int32(4*i + 1), 70, 5})
			starts.Put(name, nbt.NewCompound().Put("id", name).Put("Children", nbt.NewList(nbt.CompoundKind, piece)))
			references.Put(name, []int64{0})
		}
		here.column.Extra = nbt.NewCompound().Put("structures", nbt.NewCompound().Put("starts", starts).Put("References", references))
		s.level.Blocks = here
		depths := &tick.Level{Index: 1, Dim: &world.Dimension{Key: "minecraft:the_nether", Sections: 16}, Blocks: here}
		s.beings.AddLevel(depths)
		p, at, dead := s.join("Alice", nil), s.level, 0
		for range 5000 {
			for id, x := range works {
				if x.Ticks == 1 {
					delete(works, id)
				} else if x.Ticks > 0 {
					x.Ticks--
					works[id] = x
				}
			}
			switch r.IntN(40) {
			case 0:
				here.become(registry.ID(r.IntN(len(d.Reg["minecraft:worldgen/biome"].Keys))))
			case 1, 2, 3:
				s.move(p, at, r.Float64()*16, 60+float64(r.IntN(8)), r.Float64()*8)
			case 4:
				at = either(r.IntN(4) == 0, depths, s.level)
				s.move(p, at, 3, 64, 3)
			case 5:
				works[registry.ID(r.IntN(len(d.Reg[effectTypes].Keys)))] = Effect{Ticks: []int32{-1, 5, 50, 650, 1300}[r.IntN(5)], Amplifier: r.Int32N(2)}
			case 6:
				clear(works)
			case 7:
				p.Gear[entities.Feet] = s.stack([]string{"leather_boots", "golden_boots", "stone"}[r.IntN(3)], 1)
			case 8:
				p.inv.Set(r.IntN(inventory.PlayerSize), s.stack("stone", 1))
			case 9:
				s.beings.SetHealth(p.Entity, 0)
			case 10, 11:
				s.beings.SetHealth(p.Entity, 20)
			case 12:
				p.Fallen = float64(r.IntN(3))
			case 13:
				s.blocks.Put(r.Int32N(16), 60+r.Int32N(8), r.Int32N(8), []string{"water", "stone", "air", "powder_snow"}[r.IntN(4)])
			case 14:
				p.Body.OnGround = !p.Body.OnGround
			case 15:
				st := s.players[p.ID]
				st.watch.givers, st.watch.cleared = append(st.watch.givers, nil), r.IntN(2) == 0
			case 16:
				s.noticed(p)
			}
			if s.turns(1, p); p.Dead() {
				dead++
			}
		}
		if s.idle < 3000 || s.idle > 4900 || dead < 500 {
			t.Errorf("%d of 5000 turns were idle, in %d it was dead", s.idle, dead)
		}
	})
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
		s.Beings(nil).Respawning(p.Player, &home, false)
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

// What a player walks through in one tick counts, what it is moved past does not.
func TestEnterBlockOnTheWay(t *testing.T) {
	s := noticing(t, map[string][2]string{"web": {"enter_block", `{"block":"cobweb"}`}}, nil)
	p := s.enter("Alice")
	s.blocks.Put(1, 65, 0, "cobweb")
	s.turns(1, p)
	for _, x := range []struct {
		about string
		walks bool
		to    geom.Vec3
		want  []string
	}{
		{"through it", true, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, []string{"web"}}, {"behind it", true, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, nil},
		{"past it", true, geom.Vec3{X: 2.5, Y: 64, Z: 3.5}, nil}, {"past the other side", true, geom.Vec3{X: -0.5, Y: 64, Z: 3.5}, nil},
		{"round the corner", true, geom.Vec3{X: -0.5, Y: 64, Z: 0.5}, nil}, {"moved past it", false, geom.Vec3{X: 2.5, Y: 64, Z: 0.5}, nil},
		{"back through it", true, geom.Vec3{X: -0.5, Y: 64, Z: 0.5}, []string{"web"}},
	} {
		if x.walks {
			s.beings.Walk(p.Player, x.to, true)
		} else {
			s.move(p, s.level, x.to.X, x.to.Y, x.to.Z)
		}
		s.simulate()
		s.turns(1, p)
		s.expect(p, x.about, x.want...)
	}
}

func TestFall(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"fell": {"fall_from_height", ""}, "deep": {"fall_from_height", `{"distance":{"y":{"min":15}}}`}, "high": {"fall_from_height", `{"start_position":{"position":{"y":{"min":79.9}}}}`},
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
	way(step{80, true}, step{79.8, false}, step{64, true})
	s.expect(p, "it begins after the first tick", "deep", "fell")
	way(step{64, true}, step{65.2, false}, step{65, false}, step{64, true})
	s.expect(p, "a jump", "fell")
	way(step{80, true}, step{79, false})
	s.move(p, below, 0.5, 40, 0.5)
	way(step{39, false}, step{38, true})
	s.expect(p, "what began in another level", "fell")
	s.move(p, s.level, 0.5, 80, 0.5)
	s.blocks.Put(0, 64, 0, "water")
	way(step{80, true}, step{79.95, false}, step{64.5, false})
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
	s.expect(p, "the first tick in lava")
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
	s.expect(p, "the first tick again")
	s.turns(1, p)
	s.expect(p, "in lava again", "lava")
	p.Vehicle, horse.Riders = 0, nil
	s.turns(1, p)
	s.expect(p, "without a horse")
	s.move(p, s.level, 0.5, 66, 0.5)
	s.mount(p.Entity, horse.Entity)
	s.turns(1, p)
	s.expect(p, "on it again")
	s.turns(1, p)
	s.expect(p, "on it for a while", "lava")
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
		e.Ailing = func(*entities.Player) int { return len(works) }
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
		{"with 1200 ticks left", speed, potion(1, 1201), []string{"changed", "fast", "speed"}}, {"which clients hear of", speed, potion(1, 1200), []string{"changed", "fast", "speed"}},
		{"a tick later", speed, potion(1, 1199), nil}, {"for ever", speed, potion(1, -1), []string{"changed", "fast", "speed"}}, {"still for ever", speed, potion(1, -1), nil},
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

// Effects that only last on, and the time after a death, leave nothing to do for the tick goroutine.
func TestIdleWithEffects(t *testing.T) {
	works := map[registry.ID]Effect{}
	s := noticing(t, map[string][2]string{"changed": {"effects_changed", ""}}, func(e *Env) {
		e.Effect = func(_ *entities.Player, id registry.ID) (Effect, bool) { x, ok := works[id]; return x, ok }
		e.Ailing = func(*entities.Player) int { return len(works) }
	})
	p := s.enter("Alice")
	speed, haste, lift := s.data.ID("minecraft:mob_effect", "minecraft:speed"), s.data.ID("minecraft:mob_effect", "minecraft:haste"), s.data.ID("minecraft:mob_effect", "minecraft:levitation")
	passes := func(about string, want int) {
		t.Helper()
		s.idle = 0
		for range 10 {
			for id, x := range works {
				if x.Ticks > 0 {
					x.Ticks--
					works[id] = x
				}
			}
			s.turns(1, p)
		}
		if s.noticed(p); s.idle != want {
			t.Errorf("%s: %d of 10 turns were idle, want %d", about, s.idle, want)
		}
	}
	s.turns(3, p)
	passes("nothing", 10)
	works[speed] = Effect{Ticks: -1}
	s.turns(3, p)
	s.noticed(p)
	passes("speed for ever", 10)
	works[haste] = Effect{Ticks: 500}
	s.turns(3, p)
	s.noticed(p)
	passes("haste for a while, too", 10)
	works[haste] = Effect{Ticks: entities.RemindsEvery + 4}
	s.turns(3, p)
	s.noticed(p)
	passes("haste that clients hear of again", 9)
	works[lift] = Effect{Ticks: 500}
	s.turns(3, p)
	s.noticed(p)
	passes("levitation", 0)
	clear(works)
	s.turns(3, p)
	s.noticed(p)
	s.beings.SetHealth(p.Entity, 0)
	s.turns(1, p)
	passes("after its death", 10)
	s.beings.SetHealth(p.Entity, 20)
	s.turns(3, p)
	passes("alive again", 10)
}

// The source of a change is whoever gave the effect, and nobody when it ends.
func TestGiversOfEffects(t *testing.T) {
	works := map[registry.ID]Effect{}
	s := noticing(t, map[string][2]string{
		"changed": {"effects_changed", ""}, "cow": {"effects_changed", `{"source":{"type":"entity_properties","entity":"this","predicate":{"type":"cow"}}}`}, "self": {"effects_changed", `{"source":{"type":"entity_properties","entity":"this","predicate":{"type":"player"}}}`},
	}, func(e *Env) {
		e.Effect = func(_ *entities.Player, id registry.ID) (Effect, bool) { x, ok := works[id]; return x, ok }
		e.Ailing = func(*entities.Player) int { return len(works) }
	})
	p, cow := s.enter("Alice"), s.spawn("cow", 1, 64, 1)
	speed := s.data.ID("minecraft:mob_effect", "minecraft:speed")
	gives := func(by *entity.Entity, was, ticks int32, next *plugin) {
		if _, ok := s.Beings(next).Afflicting(p.Entity, entities.Effect{ID: speed, Ticks: was}, entities.Effect{ID: speed, Ticks: ticks}, entities.Affliction{By: by}, ticks > was); ok {
			works[speed] = Effect{Ticks: max(was, ticks)}
		}
	}
	for _, x := range []struct {
		about string
		do    func()
		want  []string
	}{
		{"of a cow", func() { gives(cow, 0, 100, &plugin{}) }, []string{"changed", "cow"}}, {"a tick later", func() {}, nil},
		{"a shorter one", func() { gives(cow, 100, 50, &plugin{}) }, nil}, {"its own", func() { gives(p.Entity, 100, 200, &plugin{}) }, []string{"changed", "self"}},
		{"of nobody", func() { gives(nil, 200, 300, &plugin{}) }, []string{"changed"}}, {"a forbidden one", func() { gives(cow, 300, 400, &plugin{refuses: true}) }, nil},
		{"the end", func() { delete(works, speed) }, []string{"changed"}},
		{"of a cow, and gone at once", func() { gives(cow, 0, 100, &plugin{}); delete(works, speed) }, []string{"changed", "cow"}},
		{"of nobody after that", func() { gives(nil, 0, 100, &plugin{}) }, []string{"changed"}}, {"the end of that", func() { delete(works, speed) }, []string{"changed"}},
		{"of a cow in another level", func() {
			gives(cow, 0, 100, &plugin{})
			s.move(p, s.addLevel(1, nether, 1), 0.5, 64, 0.5)
		}, []string{"changed", "cow"}},
	} {
		x.do()
		s.turns(1, p)
		s.expect(p, x.about, x.want...)
	}
}

// Every change within a tick counts, but the end of all effects at once is one change.
func TestEveryChangeOfEffects(t *testing.T) {
	works := map[registry.ID]Effect{}
	s := noticing(t, map[string][2]string{"changed": {"effects_changed", ""}}, func(e *Env) {
		e.Effect = func(_ *entities.Player, id registry.ID) (Effect, bool) { x, ok := works[id]; return x, ok }
	})
	p, hears := s.enter("Alice"), s.Beings(nil)
	speed, haste := s.data.ID("minecraft:mob_effect", "minecraft:speed"), s.data.ID("minecraft:mob_effect", "minecraft:haste")
	gives := func(id registry.ID) {
		hears.Afflicting(p.Entity, entities.Effect{ID: id}, entities.Effect{ID: id, Ticks: 100}, entities.Affliction{}, false)
		works[id] = Effect{Ticks: 100}
	}
	ends := func(id registry.ID, all bool) {
		hears.Afflicting(p.Entity, entities.Effect{ID: id, Ticks: 100}, entities.Effect{ID: id}, entities.Affliction{Clear: all}, true)
		delete(works, id)
	}
	for _, x := range []struct {
		about string
		do    func()
		want  int
	}{
		{"two at once", func() { gives(speed); gives(haste) }, 2}, {"both taken away", func() { ends(speed, true); ends(haste, true) }, 1},
		{"given and gone", func() { gives(speed); ends(speed, false) }, 2}, {"nothing", func() {}, 0},
	} {
		x.do()
		s.look(s.players[p.ID], s.now)
		if got := len(s.players[p.ID].pending); got != x.want {
			t.Errorf("%s: %d changes, want %d", x.about, got, x.want)
		}
		s.noticed(p)
	}
}

// Whatever has exploded counts once, as soon as the player falls from no lower than where it was hit.
func TestFallAfterExplosion(t *testing.T) {
	s := noticing(t, map[string][2]string{
		"any": {"fall_after_explosion", ""}, "cow": {"fall_after_explosion", `{"cause":{"type":"entity_properties","entity":"this","predicate":{"type":"cow"}}}`}, "high": {"fall_after_explosion", `{"start_position":{"position":{"y":{"min":70}}}}`},
	}, nil)
	s.rules["minecraft:fall_damage"] = 0
	p, cow := s.enter("Alice"), s.spawn("cow", 1, 64, 1)
	step := func(about string, y float64, ground bool, want ...string) {
		t.Helper()
		s.beings.Walk(p.Player, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, ground)
		s.turns(1, p)
		s.expect(p, about, want...)
	}
	step("on the ground", 64, true)
	p.Blown = &entities.Blown{At: p.Body.Pos, By: cow}
	step("still there", 64, true)
	step("up", 68, false)
	step("down", 67, false, "any", "cow")
	step("further down", 66, false)
	step("landed", 64, true)
	step("up again", 72, false)
	p.Blown = &entities.Blown{At: p.Body.Pos}
	step("below", 71, false)
	step("still below", 70, false)
	step("landed lower", 64, true)
	step("up a last time", 74, true)
	p.Blown = &entities.Blown{At: p.Body.Pos}
	step("off", 75, false)
	step("by a block", 74.5, false, "any", "high")
	step("landed again", 64, true)
	p.Blown = &entities.Blown{At: geom.Vec3{Y: 90}}
	step("over an edge", 63, false)
	step("landed below", 62, true)
	if p.Blown != nil {
		t.Error("the end of a fall lets an explosion be known")
	}
}

// The official 26.1.2, 26.2 and 26.4.1 do all of this. Since 26.2 an explosion is forgotten with the first fall that begins after
// it, and before 26.2 with a landing at its height or at least four blocks below.
func TestExplosionsAroundFalls(t *testing.T) {
	for _, protocol := range []int32{entities.EveryBlast - 1, entities.EveryBlast} {
		s := noticing(t, map[string][2]string{"any": {"fall_after_explosion", ""}}, func(e *Env) { e.Items.Data.Version.Protocol = protocol })
		s.rules["minecraft:fall_damage"] = 0
		p, wind := s.enter("Alice"), s.spawn("wind_charge", 1, 64, 1)
		walk := func(y float64) { s.beings.Walk(p.Player, geom.Vec3{X: 0.5, Y: y, Z: 0.5}, y == 64) }
		steps := func(heights ...float64) {
			for _, y := range heights {
				walk(y)
				s.turns(1, p)
			}
		}
		blow := func() {
			s.beings.BlownBy(p.Player, wind)
			s.turns(1, p)
		}
		for _, x := range []struct {
			about       string
			do          func()
			before, now bool // whether the next fall counts
		}{
			{"nothing", func() {}, false, false},
			{"one on the ground", blow, true, true},
			{"one in the tick of a landing", func() { steps(70, 67); walk(64); blow() }, true, true},
			{"one before a hop", func() { blow(); steps(64.5, 64) }, false, true},
			{"one in a fall", func() { steps(75, 74); blow() }, true, true},
			{"one in a hop of a single tick", func() { walk(65); walk(64.5); s.beings.BlownBy(p.Player, wind); steps(64) }, true, true},
			{"one in a fall, three blocks above the ground", func() { steps(75, 67); blow(); steps(66, 64) }, true, true},
			{"one in a fall, four blocks above the ground", func() { steps(75, 68); blow(); steps(66, 64) }, false, true},
			{"one before a fall of three blocks", func() { steps(67); blow(); steps(66, 64) }, true, false},
			{"one before a fall of four blocks", func() { steps(68); blow(); steps(66, 64) }, false, false},
			{"one before a fall that ends elsewhere", func() {
				steps(74)
				blow()
				steps(69)
				s.move(p, s.level, 0.5, 80, 0.5)
				s.turns(1, p)
			}, true, false},
		} {
			steps(66, 64)
			p.Blown = nil
			x.do()
			s.expect(p, "before the fall after "+x.about)
			steps(82, 81)
			if protocol < entities.EveryBlast && x.before || protocol >= entities.EveryBlast && x.now {
				s.expect(p, "after "+x.about, "any")
			} else {
				s.expect(p, "after "+x.about)
			}
		}
	}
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
			p.Age++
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
	if s.idle != placeEvery {
		t.Errorf("%d of %d turns were idle", s.idle, placeEvery)
	}
}
