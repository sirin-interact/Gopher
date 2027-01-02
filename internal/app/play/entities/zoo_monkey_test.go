package entities

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// hoard is a zoo in a large cage, whose items have numbers so that none gets lost or appears twice unseen.
type hoard struct {
	*zoo
	Quiet
	r     *rand.Rand
	items []tagged // the first one stands for all leads, tied or not
	away  []guest
	deeds []string // since the last count
	depth int
}

// tagged is a stack that may be split up and handed on, but not multiplied.
type tagged struct {
	name  string
	n     int32 // how many there were at the last count
	gone  int32 // how many of them a plugin may have destroyed since
	lasts bool  // nothing in the game uses it up
}

const (
	hoardNumber = "zoo"
	cageSide    = 20
	cageRoof    = 82
	deepestDeed = 3
)

// hoardLasts are the items that no being eats, wears out or needs for anything.
var hoardLasts = strings.Fields("saddle iron_horse_armor diamond_horse_armor white_carpet red_carpet white_harness blue_harness copper_nautilus_armor diamond stone redstone")

var hoardUses = strings.Fields(`
	leather_horse_armor wolf_armor chest lead lead lead shears bucket water_bucket bowl glass_bottle honeycomb name_tag gold_ingot gold_nugget golden_helmet emerald iron_ingot
	iron_helmet iron_sword bone cod salmon wheat carrot golden_carrot golden_apple apple bread beef rotten_flesh bamboo red_dye black_dye stick carrot_on_a_stick
	warped_fungus_on_a_stick amethyst_shard poppy sunflower carved_pumpkin torchflower_seeds slime_ball magma_cream ender_pearl spider_eye dandelion golden_dandelion brush
	oak_planks copper_ingot copper_block honey_block tnt hay_block tropical_fish cookie sweet_berries warped_fungus crimson_fungus cactus seagrass feather egg item_frame
`)

// hoardFits are items that beings of a class wear, carry or want.
var hoardFits = map[string][]string{
	"AbstractHorse": {"saddle", "iron_horse_armor", "diamond_horse_armor"}, "AbstractChestedHorse": {"chest"}, "Llama": {"white_carpet", "red_carpet"}, "AbstractNautilus": {"saddle", "copper_nautilus_armor"},
	"HappyGhast": {"white_harness", "blue_harness"}, "Wolf": {"wolf_armor"}, "Pig": {"saddle"}, "Strider": {"saddle"}, "Allay": {"diamond", "redstone"}, "Fox": {"diamond", "saddle"},
	"Dolphin": {"stone", "diamond"}, "SulfurCube": {"stone", "copper_block"}, "AbstractPiglin": {"gold_ingot", "golden_helmet", "gold_nugget"}, "CopperGolem": {"poppy", "honeycomb"},
	"Zombie": {"iron_sword", "iron_helmet"}, "Villager": {"bread", "carrot"}, "ArmorStand": {"iron_helmet", "diamond"},
}

// hoardArmed are classes that use what they have in their hands and on their bodies.
var hoardArmed = []string{"Zombie", "AbstractSkeleton", "AbstractPiglin", "AbstractIllager", "Fox", "Allay", "Dolphin"}

func newHoard(t *testing.T, version string, seed uint64) *hoard {
	h := &hoard{zoo: newZoo(t, version), r: rand.New(rand.NewPCG(seed, 5)), items: []tagged{{name: "lead", lasts: true}}}
	h.env.Listener = h
	h.addLevel("minecraft:the_nether", 1)
	b := h.blocks
	b.Fill(-cageSide-1, 58, -cageSide-1, cageSide+1, cageRoof, cageSide+1, "stone")
	b.Fill(-cageSide, 64, -cageSide, cageSide, cageRoof-1, cageSide, "air")
	b.Fill(-cageSide+1, 59, -cageSide+1, -cageSide+9, 63, -cageSide+9, "water")
	b.Fill(10, 64, 10, 10, 64, 16, "oak_fence")
	for i := range 4 {
		h.join(fmt.Sprint("Player", i), float64(i*3), 64, 0)
	}
	return h
}

func (h *hoard) answer() bool {
	if h.depth < deepestDeed && h.r.IntN(12) == 0 {
		h.depth++
		h.act()
		h.depth--
	}
	return h.r.IntN(5) > 0
}

func (h *hoard) Hurting(*entity.Entity, *Hit) bool                            { return h.answer() }
func (h *hoard) Healing(*entity.Entity, *float32, Heal) bool                  { return h.answer() }
func (h *hoard) Burning(*entity.Entity, *int32, Spark) bool                   { return h.answer() }
func (h *hoard) Dropping(*Player, *entity.Entity) bool                        { return h.answer() }
func (h *hoard) Teleporting(*entity.Entity, *Place, string) bool              { return h.answer() }
func (h *hoard) Spawning(*entity.Entity, *tick.Level, Reason) bool            { return h.answer() }
func (h *hoard) Changing(*entity.Entity, geom.BlockPos, registry.State) bool  { return h.answer() }
func (h *hoard) Touching(*Player, *entity.Entity, Touch) bool                 { return h.answer() }
func (h *hoard) Launching(_, _ *entity.Entity) bool                           { return h.answer() }
func (h *hoard) Striking(*entity.Entity, *Impact) bool                        { return h.answer() }
func (h *hoard) Boarding(_, _ *entity.Entity) bool                            { return h.answer() }
func (h *hoard) Leaving(_, _ *entity.Entity) bool                             { return h.answer() }
func (h *hoard) Tying(_, _ *entity.Entity, _ *Player, _ bool) bool            { return h.answer() }
func (h *hoard) Unhanging(_, _ *entity.Entity, _ Unhanging) bool              { return h.answer() }
func (h *hoard) Framing(*Player, *entity.Entity, *item.Stack, FrameDeed) bool { return h.answer() }
func (h *hoard) Targeting(*entity.Entity, **entity.Entity, Aim) bool          { return h.answer() }
func (h *hoard) Shearing(*entity.Entity, *Shears) bool                        { return h.answer() }
func (h *hoard) Dyeing(*entity.Entity, *Player, *uint8) bool                  { return h.answer() }
func (h *hoard) Courting(*entity.Entity, *Player, *int32) bool                { return h.answer() }
func (h *hoard) Dividing(*entity.Entity, *int32) bool                         { return h.answer() }
func (h *hoard) Vanishing(*entity.Entity) bool                                { return h.answer() }
func (h *hoard) Merging(_, _ *entity.Entity) bool                             { return h.answer() }
func (h *hoard) Going(*entity.Entity, *tick.Level, Exit)                      { h.answer() }
func (h *hoard) Regrowing(*entity.Entity) bool                                { return h.answer() }
func (h *hoard) Reviving(*entity.Entity, uint8) bool                          { return h.answer() }
func (h *hoard) Transforming(*entity.Entity, []*entity.Entity, string) bool   { return h.answer() }

// often is answer for what is asked many times in every tick.
func (h *hoard) often() bool { return h.r.IntN(400) > 0 || h.answer() }

func (h *hoard) Wants() Frequent                                  { return Moves | Breaths | Bumps | Drives }
func (h *hoard) Posed(*entity.Entity, uint8)                      { h.answer() }
func (h *hoard) Moving(*entity.Entity, *Place, *Place) bool       { return h.often() }
func (h *hoard) Breathing(*entity.Entity, *int32) bool            { return h.often() }
func (h *hoard) Lodging(*entity.Entity, int32, *int32, bool) bool { return h.answer() }
func (h *hoard) Offering(*entity.Entity, *item.Offer, bool) bool  { return h.answer() }
func (h *hoard) Hiring(*entity.Entity, *registry.ID) bool         { return h.answer() }
func (h *hoard) Igniting(*entity.Entity, *int32) bool             { return h.answer() }

func (h *hoard) Loading(_ *entity.Entity, _ item.Stack, _ bool, uses *bool) bool {
	*uses = *uses && h.r.IntN(3) > 0
	return h.answer()
}

func (h *hoard) Shedding(_, dropped *entity.Entity) bool {
	st := dropped.Logic.(*Item).Stack
	if h.answer() {
		return true
	}
	h.destroys(st)
	return false
}

func (h *hoard) Arming(*Player, *entity.Entity, item.Stack, item.Stack, uint8, bool) bool {
	return h.answer()
}

func (h *hoard) Dresses() bool { return true }

func (h *hoard) Dressed(*entity.Entity, []uint8, []item.Stack, []item.Stack) { h.answer() }

func (h *hoard) Breeding(_, _, _, _ *entity.Entity, _ item.Stack, _ *int32) bool { return h.answer() }

func (h *hoard) Placing(*Player, *entity.Entity, geom.BlockPos, geom.Face, bool, item.Stack) bool {
	return h.answer()
}

func (h *hoard) Shoving(_, _ *entity.Entity, _ Shove, _ float64, push geom.Vec3) (geom.Vec3, bool) {
	return push, h.answer()
}

func (h *hoard) Afflicting(_ *entity.Entity, _, _ Effect, _ Affliction, replace bool) (bool, bool) {
	h.answer()
	return replace, true // an effect that may not end is not kept
}

func (h *hoard) Picking(_, o *entity.Entity, _ int32) bool {
	if h.r.IntN(20) == 0 { // a plugin is faster
		h.removes(o)
	}
	return h.answer()
}

func (h *hoard) Appearing(_ *entity.Entity, st item.Stack) bool {
	if h.answer() {
		return true
	}
	h.destroys(st)
	return false
}

func (h *hoard) Untying(_ *entity.Entity, _ *Player, _ Untying, _ bool, drops *bool) bool {
	if !h.answer() {
		return false
	}
	if *drops && h.r.IntN(4) == 0 {
		*drops = false
		h.items[0].gone++
	}
	return true
}

func (h *hoard) Dying(e *entity.Entity, d *Death) bool {
	ok := h.answer()
	if h.r.IntN(8) == 0 || ok && !alive(e) {
		h.destroys(d.Drops...)
		d.Drops = nil
	}
	return ok
}

// destroys takes down what a plugin may have taken out of the world.
func (h *hoard) destroys(list ...item.Stack) {
	for _, st := range list {
		if st.Count > 0 {
			h.look(h.env.Items.Encode(st), func(number int, n int32) { h.items[number].gone += n })
		}
	}
}

// takes counts what a being has in its hand as gone. On the official server, too, silverfish take it into their blocks, fish into a bucket,
// creepers into their explosion, and a witch has it no more once she drinks.
func (h *hoard) takes(e *entity.Entity) bool {
	if l := LivingOf(e); l != nil {
		h.destroys(l.Gear[MainHand])
	}
	return true
}

func (h *hoard) Hiding(e *entity.Entity, _ geom.BlockPos) bool { return h.answer() && h.takes(e) }

func (h *hoard) Priming(e *entity.Entity, _ *float32, _ *bool) bool { return h.answer() && h.takes(e) }

func (h *hoard) Bucketing(_ *Player, e *entity.Entity, _ item.Stack, _ *item.Stack, _ bool) bool {
	if !h.answer() {
		return false
	}
	if r := h.roomOf(e); h.data.Version.Protocol < bucketsKeepLeads && r != nil && r.leadOf(e) != nil {
		h.items[0].gone++
	}
	return h.takes(e)
}

func (h *hoard) Potioning(e, _ *entity.Entity, how Potioning, _ *item.Stack) bool {
	return h.answer() && (how != Uncorks || h.takes(e))
}

// removes lets an entity vanish with everything it has, unless it goes already.
func (h *hoard) removes(e *entity.Entity) {
	if d := h.departs(e); d != nil && d.why == entity.Unloaded {
		return // it stays in its file
	}
	has := func() map[int]int32 {
		all := map[int]int32{}
		h.look(h.holds(e), func(number int, n int32) { all[number] += n })
		return all
	}
	before := has()
	if r := h.roomOf(e); LivingOf(e) != nil && r != nil && r.leadOf(e) != nil {
		h.items[0].gone++ // its lead goes with it
	}
	if h.Vanish(e); alive(e) {
		return
	}
	for number, n := range has() { // what it has got while it went is gone, too
		h.items[number].gone += max(n-before[number], 0)
	}
	for number, n := range before {
		h.items[number].n -= n
	}
}

// look finds the numbered items and all leads in a saved form. What bodies still list has fallen down already.
func (h *hoard) look(v any, found func(number int, n int32)) {
	switch v := v.(type) {
	case *nbt.List:
		for _, x := range v.Items {
			h.look(x, found)
		}
	case *nbt.Compound:
		parts, _ := v.Compound("components")
		about, _ := parts.Compound("minecraft:custom_data")
		if of, ok := about.Int32(hoardNumber); ok {
			found(int(of), number(v, "count", 1))
		}
		if id, _ := v.String("id"); id == "minecraft:lead" {
			found(0, number(v, "count", 1))
		}
		if _, tied := v.Get(savedLead); tied {
			found(0, 1)
		}
		dead := decimal(v, "Health", 1) == 0
		for name, x := range v.All() {
			if !dead || name != "equipment" && name != savedItems {
				h.look(x, found)
			}
		}
	}
}

// holds returns the saved form of an entity without its riders, who have their own, and without its lead, which is counted on its own.
func (h *hoard) holds(e *entity.Entity) *nbt.Compound {
	c := h.Save(e)
	c.Delete(passengers)
	c.Delete(savedLead)
	c.Delete("weapon") // arrows only remember what has shot them
	return c
}

// audit counts everything and compares it with the last count.
func (h *hoard) audit(step int) {
	h.t.Helper()
	seen := make([]int32, len(h.items))
	where := map[int][]string{}
	add := func(saved *nbt.Compound, name string) {
		h.look(saved, func(number int, n int32) {
			seen[number] += n
			where[number] = append(where[number], name)
		})
	}
	for _, r := range h.rooms {
		seen[0] += int32(len(r.tied))
		for e := range r.ents.All() {
			if !isPlayer(e) {
				add(h.holds(e), h.name(e.Type))
			}
		}
	}
	for _, p := range h.players {
		add(h.SavePlayer(p), p.Name)
	}
	for _, g := range h.away {
		add(g.file, g.Name+", who is away")
	}
	bad := false
	for number := range h.items {
		x, n := &h.items[number], seen[number]
		if n > x.n {
			h.t.Errorf("step %d: %d of %s number %d, there were only %d: %v", step, n, x.name, number, x.n, where[number])
			bad = true
		} else if x.lasts && n < x.n-x.gone {
			h.t.Errorf("step %d: %d of %s number %d are left of %d, a plugin took %d: %v", step, n, x.name, number, x.n, x.gone, where[number])
			bad = true
		}
		x.n, x.gone = n, 0
	}
	if bad {
		h.t.Logf("what happened: %s", strings.Join(h.deeds, "; "))
	}
	h.deeds = h.deeds[:0]
}

func (h *hoard) did(format string, a ...any) {
	h.deeds = append(h.deeds, strings.Repeat("> ", h.depth)+fmt.Sprintf(format, a...))
}

// issue makes a new stack with a number, or none when the version does not have the item.
func (h *hoard) issue(name string, n int32) item.Stack {
	id := h.data.ID(itemTypes, key.MC(name))
	if id == registry.None {
		return item.Stack{}
	}
	n = min(n, h.env.Items.StackSize(item.Stack{Item: id, Count: 1}))
	about := nbt.NewCompound().Put(hoardNumber, int32(len(h.items)))
	st, err := h.env.Items.Decode(nbt.NewCompound().Put("id", "minecraft:"+name).Put("count", n).Put("components", nbt.NewCompound().Put("minecraft:custom_data", about)))
	if err != nil {
		h.t.Fatal(err)
	}
	h.items = append(h.items, tagged{name: name, n: n, lasts: slices.Contains(hoardLasts, name)})
	if name == "lead" {
		h.items[0].n += n
	}
	return st
}

func (h *hoard) any(names []string) string { return names[h.r.IntN(len(names))] }

// something is a new stack of what could be of use for a type.
func (h *hoard) something(kind registry.ID) item.Stack {
	name, info := h.any(hoardUses), &h.data.Entities[kind]
	if h.r.IntN(2) == 0 {
		for _, class := range info.Classes {
			if fits := hoardFits[class]; fits != nil && h.r.IntN(3) > 0 {
				return h.issue(h.any(fits), 1+h.r.Int32N(3))
			}
		}
	}
	if h.r.IntN(3) == 0 {
		name = h.any(hoardLasts)
	} else if k := h.kinds[kind]; k != nil && len(k.food) > 0 && h.r.IntN(3) == 0 {
		name = strings.TrimPrefix(string(h.data.Items[k.food[h.r.IntN(len(k.food))]].Key), "minecraft:")
	}
	return h.issue(name, 1+h.r.Int32N(3))
}

func (h *hoard) anywhere() Place {
	side := float64(cageSide - 1)
	return Place{Level: h.rooms[h.r.IntN(len(h.rooms))].Level, Pos: geom.Vec3{X: (h.r.Float64()*2 - 1) * side, Y: 64, Z: (h.r.Float64()*2 - 1) * side}, Rot: geom.Rot{Yaw: h.r.Float32() * 360}}
}

// somebody returns an entity that ok accepts, or nil.
func (h *hoard) somebody(ok func(e *entity.Entity) bool) *entity.Entity {
	var list []*entity.Entity
	for _, r := range h.rooms {
		for e := range r.ents.All() {
			if ok(e) {
				list = append(list, e)
			}
		}
	}
	if len(list) == 0 {
		return nil
	}
	return list[h.r.IntN(len(list))]
}

func isMob(e *entity.Entity) bool {
	_, ok := e.Logic.(*Mob)
	return ok
}

func isThing(e *entity.Entity) bool {
	_, ok := e.Logic.(*Item)
	return ok
}

// change gives a mob another saved form.
func (h *hoard) change(e *entity.Entity, saved *nbt.Compound) {
	if err := h.Rewrite(e, saved); err != nil {
		h.t.Error(err)
	}
}

// act does one thing that a player, a plugin or the server may do at any time.
func (h *hoard) act() {
	r := h.r
	e := h.somebody(isMob)
	if e == nil {
		h.settle()
		return
	}
	name := h.name(e.Type)
	p := h.players[r.IntN(len(h.players))]
	up := alive(p.Entity) && !p.Dead()
	switch n := r.IntN(44); {
	case n < 12 && up: // a click
		o := h.somebody(func(o *entity.Entity) bool { return !isPlayer(o) && !isThing(o) && (isMob(o) || r.IntN(6) == 0) })
		if h.Move(p.Entity, Place{Level: h.Level(o), Pos: plus(o.Body.Pos, geom.Vec3{X: 0.7})}); p.Vehicle != 0 && r.IntN(2) == 0 {
			h.Dismount(p.Entity)
		}
		for try := 0; try < 5 && p.Inventory.Get(p.Held).Count <= 0; try++ {
			h.Select(p, r.IntN(hotbarSlots))
		}
		if p.Inventory.Get(p.Held).Count <= 0 && r.IntN(3) > 0 {
			p.Inventory.Set(p.Held, h.something(o.Type))
		}
		h.did("%s clicks with %s on %s", p.Name, h.called(p.Inventory.Get(p.Held)), h.name(o.Type))
		h.Interact(p, o, Touch{Off: r.IntN(8) == 0, Sneaks: r.IntN(3) == 0, At: geom.Vec3{Y: r.Float64() * 2}})
	case n < 14:
		at := h.anywhere()
		if r.IntN(2) == 0 {
			at = Place{Level: h.Level(e), Pos: e.Body.Pos}
		}
		st := h.something(e.Type)
		h.did("%s falls down near %s", h.called(st), name)
		if st.Count > 0 {
			h.DropItem(at.Level, at.Pos, geom.Vec3{}, st, r.Int32N(10))
		}
	case n < 16 && up:
		st := p.Inventory.Get(p.Held)
		p.Inventory.Set(p.Held, item.Stack{})
		h.did("%s throws %s", p.Name, h.called(st))
		h.Throw(p, st)
	case n < 19 && up:
		h.Move(p.Entity, Place{Level: h.Level(e), Pos: plus(e.Body.Pos, geom.Vec3{X: 1})})
		h.did("%s hits %s", p.Name, name)
		h.Attack(p, e)
	case n < 21:
		cause := []key.Key{Fall, onFire, playerAttack, "minecraft:mob_attack", "minecraft:magic"}[r.IntN(5)]
		h.did("%s hurts %s", cause, name)
		h.Hurt(e, h.Damage(cause), r.Float32()*12)
	case n < 22:
		h.did("%s is killed", name)
		h.Kill(e)
	case n == 22 && r.IntN(3) == 0:
		h.did("%s is removed", name)
		h.removes(e)
	case n < 25:
		h.did("%s is teleported", name)
		h.Teleport(e, h.anywhere(), "PLUGIN")
	case n < 26:
		h.did("%s is written anew", name)
		h.change(e, h.Save(e))
	case n < 29 && !LivingOf(e).Dead():
		h.did("%s belongs to %s", name, p.Name)
		c := h.Save(e).PutBool("Tame", true).Put("Owner", uuidInts(p.UUID)).Put("Age", int32(0)).PutBool("PersistenceRequired", true)
		if worn, _ := c.Compound("equipment"); worn.Len() == 0 && slices.ContainsFunc(hoardArmed, h.data.Entities[e.Type].Is) {
			if st := h.something(e.Type); st.Count > 0 {
				c.Put("equipment", nbt.NewCompound().Put("mainhand", h.env.Items.Encode(st.WithCount(1)))).Put("drop_chances", nbt.NewCompound().Put("mainhand", alwaysDropped))
				h.destroys(st.WithCount(st.Count - 1))
			}
		}
		h.fill(e, c)
		h.change(e, c)
	case n < 30:
		h.did("%s is about to turn", name)
		c := h.Save(e)
		for _, k := range []string{"DrownedConversionTime", "StrayConversionTime", "FrostbiteConversionTime", "ConversionTime"} {
			c.Put(k, int32(1))
		}
		h.change(e, c.Put("TimeInOverworld", int32(299)))
	case n < 32 && h.depth == 0:
		h.reload(e)
	case n < 33:
		o := h.somebody(isMob)
		h.did("%s rides %s", name, h.name(o.Type))
		h.Mount(e, o)
	case n < 34 && up:
		if h.Level(e) != h.Level(p.Entity) {
			h.Move(p.Entity, Place{Level: h.Level(e), Pos: e.Body.Pos})
		}
		h.did("%s gets onto %s", p.Name, name)
		h.Mount(p.Entity, e)
	case n < 35:
		h.did("%s gets off", name)
		h.Dismount(e)
	case n < 36 && !LivingOf(e).Dead() && name != "camel_husk": // whose files do not say how old they are
		h.did("%s is of another age", name)
		h.SetGrowth(e, r.Int32N(100)-50)
		h.Breed(e)
	case n < 37:
		h.did("%s shears %s", p.Name, name)
		h.Shear(e, &Shears{By: p})
	case n < 39:
		was, depth := h.leads(), h.depth
		h.depth = deepestDeed // what others do meanwhile would be counted here, too
		if o := h.somebody(func(o *entity.Entity) bool { return o.Dim == e.Dim && LivingOf(o) != nil }); r.IntN(2) == 0 && o != nil {
			h.did("a plugin ties %s to %s", name, h.name(o.Type))
			h.Lead(e, o)
		} else {
			h.did("a plugin unties %s", name)
			h.Lead(e, nil)
		}
		h.items[0].n, h.depth = h.items[0].n+h.leads()-was, depth
	case n < 41 && h.depth == 0 && len(h.players) > 1:
		h.did("%s leaves", p.Name)
		h.depth = deepestDeed // what it throws once its file is written would be there twice
		h.away, h.depth = append(h.away, h.leaves(p)), 0
	case n < 43 && !LivingOf(e).Dead():
		h.dispense(e)
	case up:
		h.did("%s uses a fence", p.Name)
		h.Move(p.Entity, Place{Level: h.Level(p.Entity), Pos: geom.Vec3{X: 11.5, Y: 64, Z: 13.5}})
		h.Tie(p, geom.BlockPos{X: 10, Y: 64, Z: 10 + r.Int32N(7)}, false)
	}
}

// dispense lets a dispenser use something on a being.
func (h *hoard) dispense(e *entity.Entity) {
	st, how := h.something(e.Type), "equip"
	if h.isItem(st, "minecraft:chest") {
		how = "equip_chest"
	} else if h.isItem(st, "minecraft:shears") {
		how = "shear"
	}
	if st.Count <= 0 {
		return
	}
	h.did("a dispenser uses %s on %s", h.called(st), h.name(e.Type))
	at := Place{Level: h.Level(e), Pos: e.Body.Pos}
	if left, ok := h.Dispense(how, Dispenser{Level: at.Level, At: beside(blockAt(at.Pos), geom.North), Way: geom.South, Item: st}); ok {
		st = left
	}
	h.DropItem(at.Level, at.Pos, geom.Vec3{}, st, 0)
}

func (h *hoard) called(st item.Stack) string {
	if st.Count <= 0 {
		return "nothing"
	}
	s := string(h.data.Items[st.Item].Key)
	h.look(h.env.Items.Encode(st), func(number int, n int32) {
		if number > 0 {
			s = fmt.Sprintf("%d %s number %d", n, h.items[number].name, number)
		}
	})
	return s
}

func (h *hoard) leads() (n int32) {
	for _, r := range h.rooms {
		n += int32(len(r.tied))
	}
	return n
}

// fill puts something into the bag or the chest in the saved form of a being that has one.
func (h *hoard) fill(e *entity.Entity, c *nbt.Compound) {
	info := &h.data.Entities[e.Type]
	where, n := "Inventory", 1
	if info.Is("AbstractChestedHorse") {
		where, n = "Items", 3
		c.PutBool("ChestedHorse", true).Put("Strength", int32(5))
	} else if !info.Is("Allay") && !info.Is("Piglin") {
		return
	}
	if list, _ := c.List(where); list.Len() > 0 {
		return
	}
	list := nbt.NewList(nbt.CompoundKind)
	for slot := range n {
		if st := h.something(e.Type); st.Count > 0 {
			saved := h.env.Items.Encode(st)
			if n > 1 {
				saved.Put("Slot", int8(3+slot))
			}
			list.Append(saved)
		}
	}
	c.Put(where, list)
}

// reload saves the chunk of an entity, lets go of it and brings it back.
func (h *hoard) reload(e *entity.Entity) {
	l, at := h.Level(e), entity.ChunkAt(e.Body.Pos)
	if slices.ContainsFunc(l.Ents.InChunk(at), Fleeting) {
		return // those do not come back
	}
	h.did("the chunk of %s is gone for a while", h.name(e.Type))
	list := h.UnloadChunk(l, at)
	for _, saved := range list {
		again, err := h.Load(saved)
		if err == nil {
			err = h.Enter(again, l)
		}
		if err != nil {
			h.t.Errorf("%s does not come back: %v", nbt.Format(saved), err)
		}
	}
}

// settle lets one more mob appear, or an armor stand.
func (h *hoard) settle() {
	minds, at := h.minds(), h.anywhere()
	if h.r.IntN(2) == 0 { // those that want something appear more often
		minds = slices.DeleteFunc(slices.Clone(minds), func(kind registry.ID) bool {
			return !slices.ContainsFunc(h.data.Entities[kind].Classes, func(class string) bool { return hoardFits[class] != nil })
		})
	}
	if kind := minds[h.r.IntN(len(minds))]; h.swimmer(kind) {
		at.Pos.X, at.Pos.Z = -cageSide+5, -cageSide+5
		at.Pos.Y = 60
		h.did("%s appears", h.name(kind))
		h.Spawn(at.Level, kind, at.Pos, Summoned)
	} else if h.r.IntN(15) > 0 {
		h.did("%s appears", h.name(kind))
		h.Spawn(at.Level, kind, at.Pos, Summoned)
	} else if e, err := h.Load(nbt.NewCompound().Put("id", "armor_stand").Put("Pos", doubles(at.Pos)).PutBool("ShowArms", true)); err == nil {
		h.Enter(e, at.Level)
	}
}

// tidy keeps the cage as full as it should be, and everybody in it.
func (h *hoard) tidy() {
	mobs, things := 0, 0
	for _, r := range h.rooms {
		var list []*entity.Entity
		for e := range r.ents.All() {
			list = append(list, e)
		}
		slices.SortFunc(list, func(a, b *entity.Entity) int { return int(a.ID - b.ID) })
		for _, e := range list {
			if p := e.Body.Pos; max(p.X, -p.X, p.Z, -p.Z) > cageSide+0.9 || p.Y < 58 || p.Y > cageRoof {
				at := h.anywhere()
				at.Level = r.Level
				h.Move(e, at)
			}
			if m, ok := e.Logic.(*Mob); ok {
				m.Stays = true
				e.Extra.PutBool("CanPickUpLoot", true)
				if mobs++; mobs > 90 {
					h.removes(e)
				}
			}
			if isThing(e) {
				if things++; things > 80 {
					h.removes(e)
				}
			}
		}
	}
	for range min(max(60-mobs, 0), 5) {
		h.settle()
	}
	if len(h.away) > 0 && h.r.IntN(10) == 0 {
		h.did("%s returns", h.away[0].Name)
		h.returns(h.away[0])
		h.away = h.away[1:]
	}
	for _, p := range slices.Clone(h.players) {
		if p.Dead() {
			h.Respawn(p, h.anywhere())
		}
		h.SetHealth(p.Entity, 20)
	}
}

// TestNothingIsLostOrDoubled counts all items while players, plugins and restarts get in the way of whatever mobs do.
func TestNothingIsLostOrDoubled(t *testing.T) {
	const steps = 600
	for i, v := range versions {
		t.Run(v, func(t *testing.T) {
			h := newHoard(t, v, uint64(i))
			for step := range steps {
				if step%100 == 99 {
					h.depth = deepestDeed // nobody gets in the way while everything is loaded again
					h.restarts(fmt.Sprint("step ", step))
					h.depth = 0
				}
				h.tidy()
				for range 4 {
					h.act()
				}
				h.now += 3
				h.pass(3)
				h.audit(step)
				if h.check(step); t.Failed() {
					break
				}
			}
		})
	}
}

// lateGift puts something into the hand of whoever leaves the world.
type lateGift struct {
	*hoard
	st item.Stack
}

func (x lateGift) Going(e *entity.Entity, _ *tick.Level, _ Exit) {
	x.wear(e, LivingOf(e), MainHand, x.st)
}

func TestWhatOneGetsAsItGoes(t *testing.T) {
	h := newHoard(t, "26.4.1", 1)
	h.depth = deepestDeed
	e, m := h.put("dolphin", 5.5, 64, 5.5)
	h.equip(e, m, MainHand, h.issue("stone", 2))
	h.audit(0)
	h.env.Listener = lateGift{h, h.issue("redstone", 3)}
	h.removes(e)
	equal(t, "gone", alive(e), false)
	h.audit(1)
}

// TestWhatGoesWithItsOwner has beings that hold something leave in ways in which nothing falls down, as on the official server.
func TestWhatGoesWithItsOwner(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		h := newHoard(t, v, 1)
		h.depth = deepestDeed
		p := h.players[0]
		for step, x := range []struct {
			name  string
			at    geom.Vec3
			leave func(e *entity.Entity, m *Mob)
		}{
			{"pufferfish", geom.Vec3{X: -15, Y: 60, Z: -15}, func(e *entity.Entity, _ *Mob) {
				h.Move(p.Entity, Place{Level: h.level, Pos: e.Body.Pos})
				p.Inventory.Set(p.Held, h.stack("water_bucket", 1))
				h.Interact(p, e, Touch{})
			}},
			{"silverfish", geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, func(e *entity.Entity, m *Mob) {
				silverfishMerges(h.Entities, e, m, &deed{at: geom.Vec3{X: 5.5, Y: 63.5, Z: 5.5}})
			}},
			{"creeper", geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, func(e *entity.Entity, _ *Mob) { h.BlowUp(e) }},
			{"witch", geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, func(e *entity.Entity, m *Mob) {
				witchDrinks(h.Entities, e, m, &deed{name: "minecraft:healing"})
			}},
		} {
			e, m := h.put(x.name, x.at.X, x.at.Y, x.at.Z)
			h.equip(e, m, MainHand, h.issue("redstone", 3))
			h.audit(2 * step)
			for try := 0; try < 100 && alive(e) && h.isItem(m.Gear[MainHand], "minecraft:redstone"); try++ {
				x.leave(e, m)
			}
			if alive(e) && h.isItem(m.Gear[MainHand], "minecraft:redstone") {
				t.Errorf("a %s keeps its redstone", x.name)
			}
			h.audit(2*step + 1)
			if n := h.items[len(h.items)-1].n; n != 0 {
				t.Errorf("%d redstone of a %s are still there", n, x.name)
			}
			if alive(e) {
				h.removes(e)
			}
		}
	})
}

// TestLeadsOfTheCaught has a fish on a lead go into a bucket. Before 26.2 the lead goes with it.
func TestLeadsOfTheCaught(t *testing.T) {
	inEveryVersion(t, func(t *testing.T, v string) {
		h := newHoard(t, v, 1)
		h.depth = deepestDeed
		p, at := h.players[0], geom.Vec3{X: -15, Y: 60, Z: -15}
		h.Move(p.Entity, Place{Level: h.level, Pos: at})
		e, _ := h.put("pufferfish", at.X, at.Y, at.Z)
		for try := 0; try < 100 && h.leads() == 0; try++ {
			h.Lead(e, p.Entity)
		}
		h.items[0].n += h.leads()
		equal(t, "on a lead", h.items[0].n, 1)
		h.audit(0)
		p.Inventory.Set(p.Held, h.stack("water_bucket", 1))
		for try := 0; try < 100 && alive(e); try++ {
			h.Interact(p, e, Touch{})
		}
		equal(t, "caught", alive(e), false)
		h.audit(1)
	})
}
