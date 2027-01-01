package game

import (
	"fmt"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// count returns how many items of a kind a player carries.
func (c *client) count(name key.Key) (n int32) {
	c.r.Helper()
	p := c.person()
	c.r.do(func() {
		for _, x := range p.screen.Inv.All() {
			if !x.Empty() && x.Item == c.r.items.Item("minecraft:"+name) {
				n += x.Count
			}
		}
	})
	return n
}

func TestBrushesAndHornsOfEveryVersion(t *testing.T) {
	inHaste(t, 4, func(t *testing.T, r *rig, h *host) {
		a, b := r.join("Alice"), r.join("Bob")
		p := a.at()
		at := block.At(p)
		at.Z += 2
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:suspicious_sand{item:{id:\"minecraft:emerald\",count:1}}", at.X, at.Y, at.Z))
		a.settle()
		last := func() string { return r.run(fmt.Sprintf("execute if block %d %d %d minecraft:sand", at.X, at.Y, at.Z)) }
		r.must("give Alice minecraft:brush")
		a.look(0, 40)
		brush := in.UseOn{Pos: at, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0}}
		who := b.person()
		r.until("the land around Bob", func() (there bool) {
			b.push(in.BatchDone{ChunksPerTick: 64})
			r.do(func() { there = who.session.Viewer().Has(at.Chunk()) })
			return there
		})
		a.push(brush)
		a.wait(30)
		a.push(in.Dig{Action: in.ReleaseUse})
		if a.settle(); !has(b, func(m *out.BlockEntityData) bool {
			return m.Pos == at && strings.Contains(nbt.Format(m.Data), "emerald")
		}) {
			t.Error("nobody sees what is inside")
		}
		if s := r.run(fmt.Sprintf("execute if block %d %d %d minecraft:suspicious_sand[dusted=0]", at.X, at.Y, at.Z)); strings.Contains(s, "passed") {
			t.Error("the dust does not move")
		}
		a.wait(80)
		if s := r.run(fmt.Sprintf("execute if block %d %d %d minecraft:suspicious_sand[dusted=0]", at.X, at.Y, at.Z)); !strings.Contains(s, "passed") {
			t.Errorf("the dust does not gather again: %s", s)
		}
		a.push(brush)
		a.wait(105)
		if s := last(); !strings.Contains(s, "passed") {
			t.Errorf("at %v, the sand is still suspicious: %s", p, s)
		}
		if n := r.beings("item"); n != 1 && a.count("emerald") != 1 {
			t.Errorf("%d items came out", n)
		}
		a.push(in.Dig{Action: in.ReleaseUse})
		a.wait(20)
		if s := a.slot(0); !strings.Contains(s, "damage") {
			t.Errorf("the brush does not wear off: %s", s)
		}

		r.must("clear Alice")
		r.must(`give Alice minecraft:goat_horn[instrument="minecraft:ponder_goat_horn"]`)
		horns := func(c *client) (n int) {
			for _, m := range c.read() {
				if s, ok := m.(*out.Sound); ok && s.Name == "minecraft:item.goat_horn.sound.0" && s.Volume == 16 {
					n++
				}
			}
			return n
		}
		a.push(in.Use{})
		if a.settle(); horns(b) != 1 || horns(a) != 0 {
			t.Errorf("%d others and %d players hear the horn", horns(b), horns(a))
		}
		if !has(a, func(m *out.Cooldown) bool { return m.Ticks == 140 }) {
			t.Error("the horn has no pause")
		}
		a.push(in.Dig{Action: in.ReleaseUse}, in.Use{})
		if a.settle(); horns(b) != 1 {
			t.Error("the horn sounds again too soon")
		}
	})
}

// being returns the only entity of a type in the overworld.
func (r *rig) being(name key.Key) (found *entity.Entity) {
	r.Helper()
	r.do(func() {
		for e := range r.main().level.Ents.(*entity.Index).All() {
			if e.Type == r.data.ID("minecraft:entity_type", "minecraft:"+name) {
				found = e
			}
		}
	})
	if found == nil {
		r.Fatalf("there is no %s", name)
	}
	return found
}

func TestSteeringOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		for animal, rod := range map[key.Key]string{"pig": "carrot_on_a_stick", "strider": "warped_fungus_on_a_stick"} {
			r.must(fmt.Sprintf("summon minecraft:%s %.1f %.1f %.1f {PersistenceRequired:1b}", animal, p.X+1, p.Y, p.Z))
			e := r.being(animal)
			touch := in.Interact{Entity: int32(e.ID)}
			gear := func() (st item.Stack) {
				r.do(func() { st = entities.LivingOf(e).Gear[entities.Saddle] })
				return st
			}
			rides := func() (on bool) { who := a.person(); r.do(func() { on = who.body.Vehicle == e.ID }); return on }
			at := func() (v geom.Vec3) { r.do(func() { v = e.Body.Pos }); return v }

			a.fill(nil)
			a.push(touch)
			if a.settle(); rides() {
				t.Errorf("a %s without a saddle is ridden", animal)
			}
			a.fill(map[int]string{0: "saddle"})
			a.push(touch)
			if a.settle(); gear().Empty() || a.slot(0) != "" {
				t.Fatalf("the %s takes no saddle: %+v", animal, gear())
			}
			if a.push(touch); !func() bool { a.settle(); return rides() }() {
				t.Fatalf("nobody can ride the %s", animal)
			}
			from := at()
			step := in.VehicleMove{Pos: geom.Vec3{X: from.X + 0.5, Y: from.Y, Z: from.Z}, Rot: geom.Rot{Yaw: -90}, OnGround: true}
			a.push(step)
			if a.settle(); at().X >= from.X+0.4 {
				t.Errorf("the %s is steered without a rod", animal)
			}
			a.fill(map[int]string{0: rod})
			from = at()
			step.Pos = geom.Vec3{X: from.X + 0.5, Y: from.Y, Z: from.Z}
			a.push(step)
			if a.settle(); at() != step.Pos {
				t.Errorf("the %s is at %v, not at %v", animal, at(), step.Pos)
			}
			a.push(in.Use{})
			a.settle()
			if !strings.Contains(a.slot(0), "damage") {
				t.Errorf("the rod does not wear off: %s", a.slot(0))
			}
			a.push(in.Input{Flags: 32})
			a.settle()
			a.push(in.Input{})
			if a.settle(); rides() {
				t.Error("nobody gets off")
			}
			put := last[*out.Position](a)
			a.push(in.TeleportDone{ID: put.ID, Pos: put.Pos, Rot: put.Rot})
			a.fill(map[int]string{0: "shears"})
			a.push(in.Interact{Entity: int32(e.ID)})
			a.settle()
			if about := r.data.Version.Data; about > 4500 && !gear().Empty() {
				t.Error("shears do not take the saddle off")
			}
			r.must("kill @e[type=!player]")
			r.must("kill @e[type=!player]")
		}
	})
}

func TestBundlesOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		give := func() {
			t.Helper()
			r.must("clear Alice")
			r.must("kill @e[type=item]")
			r.must(`give Alice minecraft:bundle[bundle_contents=[{id:"minecraft:stone",count:2},{id:"minecraft:dirt",count:3},{id:"minecraft:apple",count:1}]]`)
			a.settle()
		}
		give()
		a.push(in.Use{})
		if a.settle(); strings.Contains(a.slot(0), "stone") || !strings.Contains(a.slot(0), "dirt") || r.beings("item") != 1 {
			t.Errorf("after a click it is %s with %d items around", a.slot(0), r.beings("item"))
		}
		a.wait(20)
		if strings.Contains(a.slot(0), "apple") {
			t.Errorf("after a while it is still %s", a.slot(0))
		}
		a.push(in.Dig{Action: in.ReleaseUse})
		give()
		const own, hotbar = 0, 36
		a.push(in.BundleItem{Slot: hotbar, Item: 1}, in.Click{Container: own, Slot: hotbar, Button: 1, Mode: in.Pickup})
		a.settle()
		who, cursor := a.person(), ""
		r.do(func() { cursor = nbt.Format(r.items.Encode(who.screen.Window().Carried)) })
		if !strings.Contains(cursor, "dirt") || strings.Contains(a.slot(0), "dirt") || !strings.Contains(a.slot(0), "stone") {
			t.Errorf("the cursor has %s and the bundle %s", cursor, a.slot(0))
		}
	})
}

// TestPluginsHearOfMilk lets a plugin keep the milk of a cow and a goat, and give something else for it.
func TestPluginsHearOfMilk(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		d := &proud{r, a, at}
		var gives item.Stack
		heard := hear(h, func(x *event.PlayerBucket) {
			if x.Cancelled = gives.Empty(); !x.Cancelled {
				x.Result = gives
			}
		})
		for _, kind := range []string{"cow", "goat"} {
			e := d.calls(kind, "", 1, 1)
			*heard, gives = nil, item.Stack{}
			for _, want := range []string{"minecraft:bucket", "minecraft:bread"} {
				d.hold("bucket")
				d.touch(e)
				var got key.Key
				r.do(func() { got = r.data.Items[a.personHere().body.Inventory.Get(a.personHere().body.Held).Item].Key })
				if got != key.Key(want) {
					t.Errorf("Alice has %s from a %s, want %s", got, kind, want)
				}
				gives = item.Stack{Item: r.items.Item("minecraft:bread"), Count: 1}
			}
			if list := *heard; len(list) != 2 || !list[0].Fill || list[0].P != int32(a.person().body.ID) || list[0].Block != block.At(e.Body.Pos) || r.data.Items[list[0].Bucket.Item].Key != "minecraft:bucket" {
				t.Errorf("the plugins heard %+v", list)
			}
		}
	})
}
