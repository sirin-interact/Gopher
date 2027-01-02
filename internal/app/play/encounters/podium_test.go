package encounters

import (
	"math"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/blocks"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// endCount counts the blocks of a plan by name.
func endCount(b *lab, plan []blocks.Change) map[string]int {
	n := map[string]int{}
	for _, c := range plan {
		n[string(b.data.BlockOf(c.State).Key)[len("minecraft:"):]]++
	}
	return n
}

// podiumStands compares the land with the podium that it should have. Crystals may burn on it.
func podiumStands(b *lab, active bool) {
	b.t.Helper()
	for _, c := range b.s.podium(*b.land.fight.portal, active) {
		if got := b.land.stateAt(c.Pos); got != c.State && !(c.State == 0 && b.name(c.Pos.X, c.Pos.Y, c.Pos.Z) == "fire") {
			b.t.Fatalf("open: %t, but at %v is %s instead of %s", active, c.Pos, b.data.BlockOf(got).Key, b.data.BlockOf(c.State).Key)
		}
	}
}

func TestPodiumHasItsBlocks(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		for _, active := range []bool{false, true} {
			plan := b.s.podium(pos(5, 70, -3), active)
			n := endCount(b, plan)
			want := map[string]int{"bedrock": 41, "end_stone": 16, "wall_torch": 4, "air": len(plan) - 61}
			if active {
				want["end_portal"] = 20
				want["air"] -= 20
			}
			for name, count := range want {
				if n[name] != count {
					b.t.Errorf("open: %t, %d of %s instead of %d", active, n[name], name, count)
				}
			}
			for _, c := range plan {
				if slices.Contains(b.s.known.torches[geom.North:], c.State) {
					if away := b.table.Facing(c.State); c.Pos != geom.BlockPos([]geom.BlockPos{geom.North: {X: 5, Y: 72, Z: -4}, geom.South: {X: 5, Y: 72, Z: -2}, geom.West: {X: 4, Y: 72, Z: -3}, geom.East: {X: 6, Y: 72, Z: -3}}[away]) {
						b.t.Errorf("a torch at %v looks %v", c.Pos, away)
					}
				}
			}
		}
	})
}

// TestPodiumLeavesWhatStandsBesideIt draws it into solid ground. The game changes the same 145 blocks in each of its versions.
func TestPodiumLeavesWhatStandsBesideIt(t *testing.T) {
	layers := [...]string{
		"  ***  / ***** /*******/*******/*******/ ***** /  ***  ", "  ***  / ***** /*******/*******/*******/ ***** /  ***  ", "  ***  / ***** /*******/*******/*******/ ***** /  ***  ",
		"       / ***** / ***** / ***** / ***** / ***** /       ", "       /       /  ***  /  ***  /  ***  /       /       ",
	}
	eachVersionIn(t, theEnd, func(b *lab) {
		for _, active := range []bool{false, true} {
			drawn := map[geom.BlockPos]bool{}
			for _, c := range b.s.podium(pos(0, 0, 0), active) {
				drawn[c.Pos] = true
			}
			for i, layer := range layers {
				for z, row := range strings.Split(layer, "/") {
					for x, c := range row {
						if at := pos(int32(x)-podiumReach, int32(i)-1, int32(z)-podiumReach); drawn[at] != (c == '*') {
							b.t.Errorf("open: %t, drawn at %v: %t", active, at, drawn[at])
						}
						delete(drawn, pos(int32(x)-podiumReach, int32(i)-1, int32(z)-podiumReach))
					}
				}
			}
			if len(drawn) > 0 {
				b.t.Errorf("open: %t, drawn elsewhere: %v", active, drawn)
			}
		}
	})
}

// TestCirclesOfTheEnd looks for the gateways and the spikes where a circle with even steps goes through.
func TestCirclesOfTheEnd(t *testing.T) {
	for _, c := range []struct {
		away   float64
		places []geom.BlockPos
	}{{96, gatewayColumns[:]}, {42, endSpikes[:]}} {
		for i, at := range c.places {
			sin, cos := math.Sincos(2 * math.Pi * float64(i) / float64(len(c.places)))
			if x, z := float64(at.X)+.5-c.away*cos, float64(at.Z)+.5-c.away*sin; max(math.Abs(x), math.Abs(z)) > .5+1e-9 {
				t.Errorf("number %d of %d is at %v", i, len(c.places), at)
			}
		}
	}
}

func TestGatewaysOpenOneByOne(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		if n := endCount(b, b.s.gatewayBlocks(pos(0, 75, 0))); n["bedrock"] != 12 || n["end_gateway"] != 1 || n["air"] != 8 {
			b.t.Errorf("a gateway of %v", n)
		}
		f := b.land.fight
		f.gateways = []int32{4, 0, 7}
		there := gatewayAt(0)
		b.set(there.X, there.Y, there.Z, "end_gateway")
		for i, n := range []int32{7, 4} { // the one between them is there already
			b.news = nil
			b.s.openGateway(b.land)
			at := gatewayAt(n)
			for _, c := range b.s.gatewayBlocks(at) {
				if b.land.stateAt(c.Pos) != c.State {
					b.t.Errorf("gateway %d lacks a block at %v", n, c.Pos)
				}
			}
			if age, ok := b.blocks.EntityData(b.land.Level, at).Int64("Age"); !ok || age != 0 {
				b.t.Errorf("gateway %d is %d ticks old", n, age)
			}
			if seen := b.events(b.s.known.gatewayAppears); len(seen) != 1 || len(f.gateways) != 2-2*i {
				b.t.Errorf("seen %v, left %v", seen, f.gateways)
			}
		}
		if b.s.openGateway(b.land); len(f.gateways) != 0 {
			b.t.Errorf("left %v", f.gateways)
		}
	})
}

func TestPodiumFindsItsPlace(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		column := func(y0, y1 int32, name string) {
			if y1 >= y0 {
				b.fill(0, y0, 0, 0, y1, 0, name)
			}
		}
		for _, c := range []struct {
			what string
			to   int32 // height of the ground
			on   func()
			want int32
		}{
			{"ground", 63, func() {}, 63},
			{"a torch", 63, func() { b.set(0, 64, 0, "torch") }, 63},
			{"a tower", 63, func() { column(64, 90, "stone") }, 90},
			{"nothing at all", -1, func() {}, 1},
			{"an old podium", 63, func() { column(61, 65, "bedrock") }, 62},
			{"an old podium with an egg", 63, func() { column(61, 65, "bedrock"); b.set(0, 66, 0, "dragon_egg") }, 62},
			{"an old podium with a tower", 63, func() { column(61, 65, "bedrock"); column(66, 80, "obsidian") }, 62},
		} {
			column(0, 100, "air")
			column(0, c.to, "end_stone")
			c.on()
			if got := b.s.podiumPlace(b.land); got != pos(0, c.want, 0) {
				b.t.Errorf("on %s: %v instead of %d", c.what, got, c.want)
			}
		}
	})
}

func TestPodiumIsFoundByItsPortal(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		if at, found := b.s.findPodium(b.land); found {
			b.t.Fatalf("a portal at %v", at)
		}
		for _, middle := range []geom.BlockPos{pos(0, 62, 0), pos(-1, 15, 16), pos(70, 200, -70)} {
			f := b.land.fight
			f.portal = &middle
			b.s.raisePodium(b.land, true)
			b.set(-100, middle.Y, 100, "end_portal") // somebody else has some, too
			b.set(middle.X+4, middle.Y+20, middle.Z, "end_portal")
			if at, found := b.s.findPodium(b.land); !found || at != middle {
				b.t.Errorf("found at %v: %t instead of %v", at, found, middle)
			}
			b.s.raisePodium(b.land, false)
			b.set(-100, middle.Y, 100, "air")
			b.set(middle.X+4, middle.Y+20, middle.Z, "air")
			f.portal = nil
		}
	})
}

// TestPodiumDropsWhatIsInItsPlace also looks whether the podium takes its own blocks for those of others.
func TestPodiumDropsWhatIsInItsPlace(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		portal := pos(0, 63, 0)
		b.land.fight.portal = &portal
		b.set(2, 64, 1, "chest")
		b.blocks.SetEntityData(b.land.Level, pos(2, 64, 1), must(nbt.Parse(`{Items:[{Slot:0b,id:"minecraft:diamond",count:7}]}`)).(*nbt.Compound))
		b.set(0, 64, 0, "gold_block")
		b.set(1, 64, 0, "water")
		b.s.raisePodium(b.land, true)
		podiumStands(b, true)
		if b.lying("diamond") != 7 || b.lying("chest") != 1 || b.lying("gold_block") != 1 {
			b.t.Errorf("on the ground: %d diamonds, %d chests, %d blocks of gold", b.lying("diamond"), b.lying("chest"), b.lying("gold_block"))
		}
		b.s.raisePodium(b.land, false)
		podiumStands(b, false)
		b.s.raisePodium(b.land, true)
		podiumStands(b, true)
		if lie, broken := len(b.all("item")), len(b.events(b.s.known.blockBreaks)); lie != 9 || broken != 12 { // two torches when it closes, and four of them and the pillar when it opens again
			b.t.Errorf("%d things on the ground, and %d blocks were seen to break", lie, broken)
		}
		b.pass(5)
	})
}

func TestEggLiesOnTop(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		top := int32(256)
		for _, c := range []struct {
			on   string
			y    int32 // where the egg comes to lie
			lies string
		}{{"air", 66, ""}, {"torch", 66, "torch"}, {"end_stone_brick_slab", 67, ""}, {"white_carpet", 66, "white_carpet"}, {"stone", 67, ""}, {"dragon_egg", 66, ""}} {
			portal := pos(0, 62, 0)
			b.land.fight.portal = &portal
			b.s.raisePodium(b.land, true)
			b.fill(0, 66, 0, 0, 70, 0, "air")
			b.set(0, 66, 0, c.on)
			lay := b.lying(c.lies)
			b.s.layEgg(b.land, true)
			if b.pass(5); b.name(0, c.y, 0) != "dragon_egg" || b.name(0, c.y+1, 0) != "air" || c.lies != "" && b.lying(c.lies) != lay+1 {
				b.t.Errorf("on %s: at %d is %s", c.on, c.y, b.name(0, c.y, 0))
			}
		}
		b.fill(0, 66, 0, 0, top-1, 0, "stone")
		b.s.layEgg(b.land, true)
		if n := b.name(0, top-1, 0); n != "stone" || b.land.stateAt(pos(0, top, 0)) != registry.State(0) {
			b.t.Errorf("at the top of the world is %s", n)
		}
	})
}

// TestEveryDragonLeavesAnEgg has the setting of owners who want more than one.
func TestEveryDragonLeavesAnEgg(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		_, dragon := endBegins(b)
		for i, every := range []bool{false, false, true, true} {
			b.s.env.Eggs = func(*tick.Level) bool { return every }
			if i > 0 {
				f := b.land.fight
				f.killed = false
				b.until("the next dragon", fightAgain+1, func() bool { return len(b.all("ender_dragon")) == 1 })
				dragon = endDragon(b)
			}
			endKill(b, dragon)
			b.pass(1)
			if want := []int{1, 1, 2, 3}[i]; endEggs(b) != want {
				b.t.Errorf("%d eggs after dragon %d", endEggs(b), i+1)
			}
		}
	})
}

// TestOthersDecideAboutEggs has listeners who forbid the egg of the first dragon, let the second one leave one, and the third one gold.
func TestOthersDecideAboutEggs(t *testing.T) {
	eachVersionIn(t, theEnd, func(b *lab) {
		_, dragon := endBegins(b)
		gold := b.state("gold_block")
		for i, c := range []*crier{{refuse: true}, {refuse: true}, {refuse: true, legacy: gold}} {
			b.s.herald = c
			if i > 0 {
				b.land.fight.killed = false
				b.until("the next dragon", fightAgain+1, func() bool { return len(b.all("ender_dragon")) == 1 })
				dragon = endDragon(b)
			}
			endKill(b, dragon)
			b.pass(1)
			if want := []string{"bequeathing true", "bequeathing false", "bequeathing false"}[i]; !slices.Equal(c.calls, []string{want}) {
				b.t.Errorf("dragon %d: asked %q, not %s", i+1, c.calls, want)
			}
			if want := []int{0, 1, 1}[i]; endEggs(b) != want {
				b.t.Errorf("%d eggs after dragon %d", endEggs(b), i+1)
			}
		}
		if n := b.name(0, b.land.fight.portal.Y+podiumHeight+1, 0); n != "gold_block" {
			b.t.Errorf("the third dragon leaves %s", n)
		}
	})
}
