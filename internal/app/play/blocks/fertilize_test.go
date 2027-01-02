package blocks

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// ranger is asked before anything grows or burns, and refuses what no names.
type ranger struct {
	Quiet
	heard   []string
	no      string
	changes []Change // of the last bone meal
	fed     pos
	growth  Growth
	fires   []pos
	by      *entity.Entity
}

func (r *ranger) asked(what string) bool {
	r.heard = append(r.heard, what)
	return what != r.no
}

func (r *ranger) Fertilizing(p Player, at Place, changes *[]Change) bool {
	r.changes, r.fed = slices.Clone(*changes), at.Pos
	return r.asked(fmt.Sprint("feed ", p != nil))
}

func (r *ranger) Growing(g *Growth) bool {
	r.growth = *g
	return r.asked("grow")
}

func (r *ranger) Becoming(Place, state, Reason, pos) bool { return r.asked("become") }

func (r *ranger) Igniting(_ Place, why Spark, by *entity.Entity, from pos) bool {
	r.fires, r.by = append(r.fires, from), by
	return r.asked(fmt.Sprint("light ", why))
}

// around returns all blocks near the middle.
func (s *scene) around() (list []state) {
	for x := int32(-10); x <= 10; x++ {
		for y := int32(0); y <= 12; y++ {
			for z := int32(-10); z <= 10; z++ {
				list = append(list, s.l.get(p3(x, y, z)))
			}
		}
	}
	return list
}

// Everything that bone meal does is asked about first, whoever uses it, and nothing happens when that is refused.
func TestListenerHearsOfAllBoneMeal(t *testing.T) {
	at := p3(0, 1, 0)
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, c := range []struct {
			ground string
			blocks []string // from the ground up
			after  string
			drops  string
			most   int // blocks that change
		}{
			{"farmland", []string{"torchflower_crop[age=0]"}, "torchflower_crop[age=1]", "", 1},
			{"farmland", []string{"torchflower_crop[age=1]"}, "torchflower", "", 1},
			{"farmland", []string{"pitcher_crop[age=0,half=lower]"}, "pitcher_crop[age=1,half=lower]", "", 1},
			{"farmland", []string{"pitcher_crop[age=2,half=lower]"}, "pitcher_crop[age=3,half=lower]", "", 2},
			{"dirt", []string{"bamboo_sapling"}, "bamboo", "", 1},
			{"dirt", []string{"bamboo", "bamboo", "bamboo[leaves=small]", "bamboo[leaves=large]"}, "bamboo", "", 5},
			{"dirt", []string{"sunflower[half=lower]", "sunflower[half=upper]"}, "sunflower", "sunflower", 0},
			{"dirt", []string{"pink_petals[flower_amount=4]"}, "pink_petals[flower_amount=4]", "pink_petals", 0},
			{"dirt", []string{"short_grass"}, "tall_grass[half=lower]", "", 2},
			{"dirt", []string{"oak_sapling[stage=0]"}, "oak_sapling[stage=1]", "", 1},
		} {
			if _, err := d.ParseState(c.blocks[0]); err != nil {
				continue
			}
			for who, player := range map[string]bool{"a player": true, "a dispenser": false, "a plugin": false} {
				r := &ranger{}
				s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener = r }).floor()
				s.raw(block.Next(at, geom.Down), c.ground)
				for i, name := range c.blocks {
					s.raw(block.Far(at, geom.Up, int32(i)), name)
				}
				p, box := s.player(), p3(-1, 1, 0)
				p.stand(2.5, 1, 0.5, 0, 0)
				p.hold("bone_meal", 64)
				s.put(box, "dispenser[facing=east]")
				s.stock(box, 0, "bone_meal", 64)
				use := func() {
					switch who {
					case "a player":
						p.click(at, geom.Up)
					case "a plugin":
						s.b.Fertilize(s.l.Level, at)
					default:
						tickDispenser(s.l, box, s.l.get(box))
					}
				}
				left := func() int32 {
					if who == "a dispenser" {
						return s.count(box)
					}
					return p.hands[0].Count
				}
				before := s.around()
				r.heard, r.no = nil, fmt.Sprint("feed ", player)
				had := left()
				for i := 0; i < 50 && len(r.heard) == 0; i++ { // saplings need some luck
					had = left()
					use()
				}
				if !slices.Equal(r.heard, []string{r.no}) {
					t.Errorf("%s feeds %s: the listener hears %q", who, c.blocks[0], r.heard)
				}
				if !slices.Equal(s.around(), before) || len(s.crowd.dropped) != 0 || left() != had {
					t.Errorf("%s feeds %s against a refusal: %s, dropped %v, %d of %d left", who, c.blocks[0], s.text(at), s.crowd.dropped, left(), had)
				}
				r.heard, r.no = nil, ""
				for i := 0; i < 50 && len(r.heard) == 0; i++ {
					use()
				}
				s.expect(at, c.after)
				if !slices.Equal(r.heard, []string{fmt.Sprint("feed ", player)}) || len(r.changes) > c.most || (len(r.changes) == 0) != (c.most == 0) {
					t.Errorf("%s feeds %s: the listener hears %q with %d changes", who, c.blocks[0], r.heard, len(r.changes))
				}
				if n := s.crowd.dropped[c.drops]; c.drops != "" && n != 1 {
					t.Errorf("%s feeds %s: %d pieces drop", who, c.blocks[0], n)
				}
			}
		}
	})
}

// What a listener refuses has not happened in part, and what it hears is all that happens.
func TestListenerHearsOfTallGrassInAMeadow(t *testing.T) {
	r := &ranger{no: "feed false"}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	s.fill(p3(-10, 0, -10), p3(10, 0, 10), "grass_block")
	s.fill(p3(-10, 1, -10), p3(10, 1, 10), "short_grass")
	s.raw(p3(0, 1, 0), "air")
	before, high := s.around(), 0
	for range 20 {
		s.b.Fertilize(s.l.Level, p3(0, 0, 0))
		for i, c := range r.changes {
			if s.l.b.table.Has(c.State, block.Half) {
				high++
			}
			if slices.ContainsFunc(r.changes[i+1:], func(x Change) bool { return x.Pos == c.Pos }) {
				t.Errorf("%v changes twice", c.Pos)
			}
		}
	}
	if high == 0 {
		t.Error("the listener hears of no tall grass")
	}
	if !slices.Equal(s.around(), before) {
		t.Error("something grows against a refusal")
	}
	r.no = ""
	s.b.Fertilize(s.l.Level, p3(0, 0, 0))
	for _, c := range r.changes {
		if s.l.get(c.Pos) != c.State {
			t.Errorf("%s at %v instead of what the listener heard", s.text(c.Pos), c.Pos)
		}
	}
}

func TestListenerHearsOfTreesTwice(t *testing.T) {
	r := &ranger{}
	s := newScene(t, func(e *Env) { e.Listener, e.Flora = r, bush{} }).floor()
	at := p3(0, 1, 0)
	p := s.player()
	p.stand(2.5, 1, 0.5, 0, 0)
	p.hold("bone_meal", 64)
	click, last := func() { p.click(at, geom.Up) }, p3(1, 1, 1)
	square := []pos{at, p3(1, 1, 0), p3(0, 1, 1), last}
	for what, c := range map[string]struct {
		plants []pos
		plant  string
		use    func()
		fed    string // empty without bone meal
		tree   int
	}{
		"a player":         {[]pos{at}, "spruce_sapling[stage=1]", click, "feed true", 2},
		"four saplings":    {square, "spruce_sapling[stage=1]", click, "feed true", 14},
		"the last of four": {square, "spruce_sapling[stage=1]", func() { p.click(last, geom.Up) }, "feed true", 14},
		"a plugin":         {[]pos{at}, "spruce_sapling[stage=1]", func() { s.b.Fertilize(s.l.Level, at) }, "feed false", 2},
		"a mushroom":       {[]pos{at}, "red_mushroom", click, "feed true", 9},
		"a tree by itself": {[]pos{at}, "spruce_sapling[stage=1]", func() { randomSapling(s.l, at, s.l.get(at)) }, "", 2},
	} {
		if _, err := s.data.ParseState(c.plant); err != nil {
			continue
		}
		all := []string{"grow"}
		if c.fed != "" {
			all = append(all, c.fed)
		}
		plant := func() {
			s.fill(p3(-1, 1, -1), p3(2, 12, 2), "air")
			for _, at := range c.plants {
				s.raw(at, c.plant)
			}
			r.heard = nil
		}
		for i, no := range all {
			plant()
			r.no = no
			before, had := s.around(), p.hands[0].Count
			for n := 0; n < 200 && len(r.heard) == 0; n++ {
				had = p.hands[0].Count
				c.use()
			}
			if !slices.Equal(r.heard, all[:i+1]) || !slices.Equal(s.around(), before) || p.hands[0].Count != had {
				t.Errorf("%s: after a refusal of %q the listener has heard %q, %s is there, %d of %d left", what, no, r.heard, s.text(at), p.hands[0].Count, had)
			}
			p.hold("bone_meal", 64)
		}
		plant()
		r.no = ""
		for n := 0; n < 200 && len(r.heard) == 0; n++ {
			c.use()
		}
		g := r.growth
		if !slices.Equal(r.heard, all) || g.Fed != (c.fed != "") || (g.By != nil) != (c.fed == "feed true") {
			t.Errorf("%s: the listener hears %q, with bone meal %v, by a player %v", what, r.heard, g.Fed, g.By != nil)
		}
		if fed := map[bool]pos{true: last, false: at}[what == "the last of four"]; g.Pos != at || c.fed != "" && r.fed != fed {
			t.Errorf("%s: a tree at %v from bone meal on %v", what, g.Pos, r.fed)
		}
		if g.Species != c.tree && (c.tree != 14 || g.Species != 15) {
			t.Errorf("%s: a tree of the species %d", what, g.Species)
		}
		if s.text(at) == c.plant {
			t.Errorf("%s: %s after a tree has grown", what, s.text(at))
		}
		p.hold("bone_meal", 64)
	}
}

func TestSpeciesOfFeatures(t *testing.T) {
	for i, names := range Species {
		for _, name := range names {
			if n := speciesOf(key.MC(string(name))); n != i && i != 16 {
				t.Errorf("%s is the species %d, want %d", name, n, i)
			}
		}
	}
	for name, want := range map[key.Key]int{"minecraft:oak_bees_005": 0, "minecraft:birch_bees_005": 4, "minecraft:fancy_oak_bees_005": 1, "other:tree": 0} {
		if n := speciesOf(name); n != want {
			t.Errorf("%s is the species %d, want %d", name, n, want)
		}
	}
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		for _, f := range Plants(d) {
			if speciesOf(f) == 0 && f != "minecraft:oak" && f != "minecraft:oak_bees_005" {
				t.Errorf("%s has no species", f)
			}
		}
	})
}

// How bamboo looked on Paper 26.4.1 after each step in which it grew, from the ground up: whether it is thick, and its leaves (small, Large, or - for none).
// The same in all of 256 plants.
func TestBambooGetsThick(t *testing.T) {
	for _, from := range []string{"bamboo", "bamboo_sapling"} {
		s, ground := newScene(t).floor(), p3(0, 1, 0)
		s.raw(p3(0, 0, 0), "dirt")
		s.put(ground, from)
		for _, want := range []string{"0- 0s", "0- 0s 0s", "0- 0s 1s 1L", "0- 0- 1s 1L 1L", "1- 1- 1- 1s 1L 1L", "1- 1- 1- 1- 1s 1L 1L"} {
			for before := s.stalk(ground); s.stalk(ground) == before; {
				for top := ground; ; top = block.Next(top, geom.Up) {
					if up := block.Next(top, geom.Up); s.l.air(up) {
						k := s.l.kind(s.l.get(top))
						k.random(s.l, top, s.l.get(top))
						break
					}
				}
			}
			if got := s.stalk(ground); got != want {
				t.Fatalf("from %s: it is %q, want %q", from, got, want)
			}
		}
	}
}

// The same with bone meal, which lets it grow by one block or by two. Then the third block from above keeps what it was before.
func TestBambooGetsThickByBoneMeal(t *testing.T) {
	type step struct{ to, heard string }
	known := map[string][]step{ // what Paper 26.4.1 made of it, and the order in which plugins heard of the blocks
		"0-":             {{"0- 0s", "1"}, {"0- 0s 0s", "1 2"}},
		"0- 0s":          {{"0- 0s 0s", "2"}, {"0- 0s 1s 1L", "2 3 1 0"}},
		"0- 0s 0s":       {{"0- 0s 1s 1L", "3 1 0"}, {"0- 0- 0s 1L 1L", "3 1 0 4 2"}},
		"0- 0s 1s 1L":    {{"0- 0- 1s 1L 1L", "4 2 1"}, {"1- 0- 1- 1s 1L 1L", "4 2 1 5 3"}},
		"0- 0- 0s 1L 1L": {{"1- 1- 0- 1s 1L 1L", "5 3 2"}, {"1- 1- 0- 1- 1s 1L 1L", "5 3 2 6 4"}},
		"0- 0- 1s 1L 1L": {{"1- 1- 1- 1s 1L 1L", "5 3 2"}, {"1- 1- 1- 1- 1s 1L 1L", "5 3 2 6 4"}},
	}
	seen := map[string]bool{}
	for range 60 {
		r := &ranger{}
		s, ground := newScene(t, func(e *Env) { e.Listener = r }).floor(), p3(0, 1, 0)
		s.b.rand = rand.New(rand.NewPCG(uint64(len(seen)), rand.Uint64()))
		s.raw(p3(0, 0, 0), "dirt")
		s.put(ground, "bamboo")
		for at := "0-"; known[at] != nil; at = s.stalk(ground) {
			s.b.Fertilize(s.l.Level, ground)
			var heard []string
			for _, c := range r.changes {
				heard = append(heard, fmt.Sprint(c.Pos.Y-ground.Y))
			}
			now := step{s.stalk(ground), strings.Join(heard, " ")}
			if !slices.Contains(known[at], now) {
				t.Fatalf("%q becomes %q", at, now)
			}
			seen[at+">"+now.to] = true
		}
	}
	if len(seen) != 2*len(known) {
		t.Errorf("only %d steps seen: %v", len(seen), seen)
	}
}

func (s *scene) stalk(at pos) string {
	var parts []string
	for ; s.name(at) == "bamboo"; at = block.Next(at, geom.Up) {
		is := s.l.get(at)
		parts = append(parts, fmt.Sprint(s.b.table.Get(is, block.Age), string("-sL"[s.b.table.Get(is, block.Leaves)])))
	}
	return strings.Join(parts, " ")
}

// Bamboo that bone meal lets grow has the leaves of bamboo that grew by itself. How thick it is differs, see above.
func TestBambooKeepsItsLeaves(t *testing.T) {
	r := &ranger{}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	at := p3(0, 1, 0)
	s.raw(p3(0, 0, 0), "dirt")
	for range 200 {
		s.fill(at, p3(0, 20, 0), "air")
		s.put(at, "bamboo_sapling")
		for s.name(at) != "bamboo" || s.l.column(at, s.l.get(at), geom.Up, 20) < 5 {
			s.b.Fertilize(s.l.Level, at)
		}
		top := s.l.column(at, s.l.get(at), geom.Up, 20)
		for y := range top + 1 {
			want := "bamboo[leaves=none]"
			if y >= top-1 {
				want = "bamboo[leaves=large]"
			} else if y == top-2 {
				want = "bamboo[leaves=small]"
			}
			s.expect(block.Far(at, geom.Up, y), want)
		}
		if t.Failed() {
			return
		}
	}
	r.no, r.heard = "become", nil
	s.fill(at, p3(0, 20, 0), "air")
	for y, text := range []string{"bamboo", "bamboo", "bamboo[leaves=small]", "bamboo[leaves=large]"} {
		s.raw(p3(0, 1+int32(y), 0), text)
	}
	before := s.around()
	for range 50 {
		randomBamboo(s.l, p3(0, 4, 0), s.l.get(p3(0, 4, 0)))
	}
	if len(r.heard) == 0 || !slices.Equal(s.around(), before) {
		t.Errorf("bamboo changes against %d refusals", len(r.heard))
	}
}

func TestListenerHearsOfFireFromExplosions(t *testing.T) {
	r := &ranger{no: fmt.Sprint("light ", ByExplosion)}
	s := newScene(t, func(e *Env) { e.Listener = r }).floor()
	fires := func() (n int) {
		for _, st := range s.around() {
			if s.b.kinds[s.b.table.Block(st)].is(fire) {
				n++
			}
		}
		return n
	}
	ball := s.crowd.add("cow", geom.Vec3{X: 0.5, Y: 2.5, Z: 0.5})
	blow := func() {
		s.fill(p3(-10, -5, -10), p3(10, 1, 10), "stone")
		s.fill(p3(-3, 1, -3), p3(3, 1, 3), "dirt")
		r.fires = nil
		s.b.Explode(s.l.Level, Explosion{At: geom.Vec3{X: 0.5, Y: 2.5, Z: 0.5}, Power: 3, Fire: true, Source: ball})
	}
	if blow(); len(r.fires) == 0 || r.fires[0] != p3(0, 2, 0) || r.by != ball || fires() != 0 {
		t.Errorf("%d fires against refusals from %v by %v", fires(), r.fires, r.by)
	}
	r.no = ""
	if blow(); fires() == 0 || fires() != len(r.fires) {
		t.Errorf("%d fires, the listener hears of %d", fires(), len(r.fires))
	}
}

// carpets lets pale moss carpets sprout in a row, like the patch of the terrain.
type carpets struct{ carpet state }

func (carpets) Flower(*tick.Level, geom.BlockPos, *rand.Rand) (registry.State, bool) { return 0, false }

func (carpets) Knows(key.Key) bool { return true }

func (c carpets) Grow(_ *tick.Level, _ key.Key, at geom.BlockPos, _ *rand.Rand) (list []Change, ok bool) {
	for x := int32(-3); x <= 3; x++ {
		list = append(list, Change{block.Add(at, x, 0, 0), c.carpet})
	}
	return list, true
}

// carpetWatch notes what comes with the blocks that are placed and fed.
type carpetWatch struct {
	tailor
	fed []Change
}

func (x *carpetWatch) Fertilizing(_ Player, _ Place, changes *[]Change) bool {
	x.fed = slices.Clone(*changes)
	return true
}

// A moss carpet rolls the dice for the walls it climbs before the listener is asked, who hears of its upper part exactly when one comes.
func TestListenersHearOfClimbingMoss(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		carpet, err := d.ParseState("minecraft:pale_moss_carpet")
		if err != nil {
			t.Skip("no pale moss")
		}
		x := &carpetWatch{}
		s := sceneOf(t, d, "minecraft:overworld", func(e *Env) { e.Listener, e.Flora = x, carpets{carpet} }).floor()
		clean := func() {
			s.fill(p3(-4, 1, 0), p3(4, 3, 0), "air")
			s.fill(p3(-4, 1, -1), p3(4, 2, -1), "stone")
		}
		upper := func(p pos) state { return s.l.get(block.Next(p, geom.Up)) }
		p := s.player()
		p.stand(0.5, 1, 3.5, 180, 40)
		at, met := p3(0, 1, 0), map[bool]int{}
		for range 64 {
			clean()
			p.hold("pale_moss_carpet", 1)
			p.click(p3(0, 0, 0), geom.Up)
			climbs := upper(at) != block.Air
			met[climbs]++
			switch {
			case !climbs:
				s.expect(at, "pale_moss_carpet[bottom=true,north=low]")
			default:
				s.expect(at, "pale_moss_carpet[bottom=true,north=tall]")
				s.expect(block.Next(at, geom.Up), "pale_moss_carpet[bottom=false,north=low,south=none]")
			}
			if heard := len(x.more) == 1 && x.more[0] == (Change{block.Next(at, geom.Up), block.Air}); heard != climbs || !climbs && x.more != nil {
				t.Fatalf("a carpet climbs: %t, and the listener hears of %v", climbs, x.more)
			}
		}
		if met[true] == 0 || met[false] == 0 {
			t.Errorf("of 64 carpets %d climb", met[true])
		}

		met = map[bool]int{}
		for range 16 {
			clean()
			s.put(p3(0, 0, 0), "pale_moss_block")
			before := s.around()
			p.hold("bone_meal", 1)
			p.click(p3(0, 0, 0), geom.Up)
			changed := 0
			for i, now := range s.around() {
				if now != before[i] {
					changed++
				}
			}
			for _, c := range x.fed {
				if s.l.isMossCarpet(c.State) {
					met[upper(c.Pos) != block.Air]++
				}
				if s.l.get(c.Pos) != c.State {
					t.Errorf("the part at %v is %s, not %s", c.Pos, s.text(c.Pos), d.AppendState(nil, c.State))
				}
			}
			if changed != len(x.fed) || changed < 7 {
				t.Errorf("%d blocks change, and the listener hears of %d", changed, len(x.fed))
			}
		}
		if met[true] == 0 || met[false] == 0 {
			t.Errorf("of the carpets that sprout %d climb and %d do not", met[true], met[false])
		}
	})
}
