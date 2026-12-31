package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// pickpocket is a listener that does something in the middle of what others do.
type pickpocket struct {
	Quiet
	launching, entering, wearing, framing, learning, changing func()
	taking                                                    func(item.Stack) item.Stack
	loads                                                     bool // without using anything up
}

func does(f func()) {
	if f != nil {
		f()
	}
}

func (x *pickpocket) Launching(*entity.Entity, *entity.Entity) bool { does(x.launching); return true }

func (x *pickpocket) Spawning(*entity.Entity, *tick.Level, Reason) bool {
	does(x.entering)
	return true
}

func (x *pickpocket) Wearing(_ *Player, _ item.Stack, _ uint8, _, points int32) int32 {
	does(x.wearing)
	return points
}

func (x *pickpocket) Framing(*Player, *entity.Entity, *item.Stack, FrameDeed) bool {
	does(x.framing)
	return true
}

func (x *pickpocket) Learning(_ *Player, _ *entity.Entity, points int32) int32 {
	does(x.learning)
	return points
}

func (x *pickpocket) Changing(*entity.Entity, geom.BlockPos, registry.State) bool {
	does(x.changing)
	return true
}

func (x *pickpocket) Taking(_ *Player, _ *entity.Entity, st item.Stack, _ int32) (item.Stack, bool) {
	if x.taking != nil {
		st = x.taking(st)
	}
	return st, true
}

func (x *pickpocket) Loading(_ *entity.Entity, _ item.Stack, _ bool, uses *bool) bool {
	*uses = *uses && !x.loads
	return true
}

// carried counts the items of a kind that a player has.
func (b *lab) carried(p *Player, name string) (n int32) {
	for i := range allSlots {
		if st := p.Inventory.Get(i); b.isItem(st, key.MC(name)) {
			n += st.Count
		}
	}
	return n
}

// TestWhatLeavesTheHandIsNotUsed: a plugin puts the item elsewhere while its player uses it.
func TestWhatLeavesTheHandIsNotUsed(t *testing.T) {
	x := &pickpocket{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	away := func() {
		p.Inventory.Set(20, p.Inventory.Get(p.Held))
		p.Inventory.Set(p.Held, item.Stack{})
	}
	x.launching = away
	b.hold(p, "snowball", 3)
	equal(t, "flies", b.ThrowItem(p, false), false)
	equal(t, "snowballs", [2]int32{b.carried(p, "snowball"), int32(len(b.of("snowball")))}, [2]int32{3, 0})
	x.launching = nil
	b.hold(p, "snowball", 3)
	equal(t, "flies when nobody meddles", b.ThrowItem(p, false), true)
	equal(t, "left", p.Inventory.Get(p.Held).Count, int32(2))
}

func TestFreeArrowsStayFree(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		x := &pickpocket{loads: true}
		b.env.Listener = x
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		for _, free := range []bool{true, false} {
			x.loads = free
			b.hold(p, "crossbow", 1)
			p.Inventory.Set(5, b.stack("arrow", 2))
			b.UseItem(p, false)
			b.pass(26)
			b.Release(p)
			equal(t, "arrows left", p.Inventory.Get(5).Count, map[bool]int32{true: 2, false: 1}[free])
			equal(t, "shoots", b.UseItem(p, false), true)
			arrow := b.of("arrow")[0]
			shot := arrow.Logic.(*Projectile)
			equal(t, "who may pick it up", shot.Pickup, map[bool]Pickup{true: CreativeOnly, false: Anybody}[free])
			equal(t, "it is a plain arrow", item.Same(shot.Item, b.stack("arrow", 1)), true)
			b.exit(arrow, entity.Discarded)
		}
	})
}

func TestChestsThatPluginsTakeAreEmpty(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.tamely("donkey", 1.5, 0.5)
		chest := b.Types.Of(e.Type, "AbstractChestedHorse", "DATA_ID_CHEST")
		for _, looks := range []bool{true, false} { // whether somebody looks into the bag while there is none
			b.offers(p, e, "chest", 1, false)
			b.Bag(e).Set(3, b.stack("diamond", 7))
			b.Paint(e, chest, false)
			if looks {
				equal(t, "bag without a chest", b.Bag(e), Hold(nil))
			}
			b.offers(p, e, "chest", 1, false)
			equal(t, "what is in the next chest", len(b.bagged(e)), 0)
			b.Paint(e, chest, false)
		}
	})
}

func TestSticksThatLeaveTheHandAreNoRods(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		e, _ := b.tamely("pig", 1.5, 0.5)
		b.hold(p, "carrot_on_a_stick", 1)
		b.Interact(p, e, Touch{})
		b.env.Listener = &pickpocket{wearing: func() {
			p.Inventory.Set(20, p.Inventory.Get(p.Held))
			p.Inventory.Set(p.Held, item.Stack{})
		}}
		equal(t, "runs", b.UseItem(p, false), true)
		equal(t, "sticks and rods", [2]int32{b.carried(p, "carrot_on_a_stick"), b.carried(p, "fishing_rod")}, [2]int32{1, 0})
	})
}

// TestArrowsAreTakenOnce: a plugin makes more of an arrow than there is room for.
func TestArrowsAreTakenOnce(t *testing.T) {
	b := newMeadow(t, nil)
	b.env.Listener = &pickpocket{taking: func(st item.Stack) item.Stack { st.Count = 10; return st }}
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for i := range mainSlots {
		p.Inventory.Set(i, b.stack("stone", 64))
	}
	p.Inventory.Set(5, b.stack("arrow", 60))
	arrow := b.Shoot(b.level, Shot{Kind: b.Types.ID("minecraft:arrow"), Item: b.stack("arrow", 1), At: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, Way: geom.Vec3{Y: -1}, Pickup: Anybody})
	shot := arrow.Logic.(*Projectile)
	shot.stuck, shot.shake = true, 0
	b.collect(p, arrow, shot)
	equal(t, "arrows in a full inventory", b.carried(p, "arrow"), int32(60))
	p.Inventory.Set(6, item.Stack{})
	b.collect(p, arrow, shot)
	equal(t, "arrows", b.carried(p, "arrow"), int32(70))
	equal(t, "it is gone", alive(arrow), false)
}

// TestFramesGiveWhatTheyHold: a plugin hands out what is in a frame and puts something else there.
func TestFramesGiveWhatTheyHold(t *testing.T) {
	x := &pickpocket{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Fill(2, 64, 0, 2, 64, 0, "stone")
	e := b.frame(t, "item_frame", geom.BlockPos{X: 2, Y: 64, Z: 1}, geom.South)
	h := e.Logic.(*Hanging)
	b.setFramed(e, h, b.stack("snowball", 1))
	x.framing = func() { b.setFramed(e, h, b.stack("stone", 1)) }
	b.Hurt(e, Source{Type: b.Damage("minecraft:player_attack").Type, By: p.Entity, Direct: p.Entity}, 1)
	b.pass(2)
	equal(t, "snowballs that fall", b.dropped()["minecraft:snowball"], int32(0))
	equal(t, "the frame has", b.isItem(b.framed(e), "minecraft:stone"), true)
}

// TestOrbsAreNotMergedWhileTheyAreTaken: a plugin spawns experience as soon as somebody gets some.
func TestOrbsAreNotMergedWhileTheyAreTaken(t *testing.T) {
	x := &pickpocket{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	b.rooms[b.level.Index].set.MergeOrbs = 3
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.Award(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, 7)
	e := b.of("experience_orb")[0]
	x.learning = func() { x.learning = nil; b.Award(b.level, e.Body.Pos, 1) }
	p.orbPause = 0
	b.takeOrb(p, e, e.Logic.(*Orb))
	left := int32(0)
	for _, o := range b.of("experience_orb") {
		left += o.Logic.(*Orb).Value * o.Logic.(*Orb).Count
	}
	equal(t, "points on the ground", left, int32(1))
}

// TestEndermenPutTheirBlockDownOnce: a plugin kills the enderman while it puts its block down.
func TestEndermenPutTheirBlockDownOnce(t *testing.T) {
	x := &pickpocket{}
	b := newMeadow(t, func(e *Env) { e.Listener = x })
	e, m := b.put("enderman", 0.5, 64, 0.5)
	stone, _ := b.blocks.Get(geom.BlockPos{X: 0, Y: 63, Z: 0})
	m.Nature.(*Enderman).Carries = stone
	seen := registry.State(1)
	x.changing = func() { seen = m.Nature.(*Enderman).Carries }
	putsBlock(b.Entities, e, m, &deed{at: middle(geom.BlockPos{X: 3, Y: 64, Z: 0})})
	equal(t, "what it holds while the block is put down", seen, registry.State(0))
	now, _ := b.blocks.Get(geom.BlockPos{X: 3, Y: 64, Z: 0})
	equal(t, "the block", now, stone)
}

// TestVehiclesOfReturningPlayersAreFiled: the file of a player that has a vehicle must be written anew as soon as a chunk has it.
func TestVehiclesOfReturningPlayersAreFiled(t *testing.T) {
	b := newMeadow(t, nil)
	boat := nbt.NewCompound().Put("id", "minecraft:oak_boat").Put("UUID", []int32{1, 2, 3, 4}).Put("Pos", doubles(geom.Vec3{X: 0.5, Y: 64, Z: 0.5}))
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Kept().Put(rootVehicle, nbt.NewCompound().Put(attached, []int32{1, 2, 3, 4}).Put("Entity", boat))
	b.remount(b.roomOf(p.Entity), p)
	e := b.level.Ents.ByID(p.Vehicle)
	equal(t, "Anna sits in her boat", e != nil, true)
	b.Dismount(p.Entity)
	b.stale = nil
	b.File(b.level, entity.ChunkAt(e.Body.Pos), []*entity.Entity{e})
	equal(t, "files that have it no longer", len(b.stale) == 1 && b.stale[0] == lot{by: p}, true)
}
