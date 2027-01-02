package entities

import (
	"cmp"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// curator writes down what it is asked about frames, stands and leads, and may forbid it.
type curator struct {
	Quiet
	said    []string
	forbids bool
	during  func()
}

func (c *curator) note(what string) bool {
	c.said = append(c.said, what)
	if c.during != nil {
		c.during()
	}
	return !c.forbids
}

func (c *curator) Placing(*Player, *entity.Entity, geom.BlockPos, geom.Face, bool, item.Stack) bool {
	return c.note("place")
}
func (c *curator) Unhanging(_, _ *entity.Entity, why Unhanging) bool {
	return c.note("unhang " + string(rune('0'+why)))
}
func (c *curator) Framing(_ *Player, _ *entity.Entity, _ *item.Stack, how FrameDeed) bool {
	return c.note("frame " + string(rune('0'+how)))
}
func (c *curator) Arming(*Player, *entity.Entity, item.Stack, item.Stack, uint8, bool) bool {
	return c.note("arm")
}
func (c *curator) Tying(_, _ *entity.Entity, _ *Player, _ bool) bool { return c.note("tie") }
func (c *curator) Untying(_ *entity.Entity, _ *Player, why Untying, _ bool, _ *bool) bool {
	return c.note("untie " + string(why))
}
func (c *curator) Hurting(_ *entity.Entity, h *Hit) bool {
	what := "hurt"
	if h.Refused {
		what = "hurt unseen"
	}
	return c.note(what)
}
func (c *curator) Dying(*entity.Entity, *Death) bool { return c.note("die") }

func (c *curator) heard(t *testing.T, want ...string) {
	t.Helper()
	equal(t, "questions", len(c.said), len(want))
	for i := range min(len(c.said), len(want)) {
		equal(t, "question", c.said[i], want[i])
	}
	c.said = nil
}

// newGallery is a stone floor with a wall of 6 to 5 blocks in the north.
func newGallery(t *testing.T) (*lab, *curator, *testGround) {
	c, g := &curator{}, &testGround{}
	b := newLab(t, func(e *Env) { e.Listener, e.Ground = c, g })
	g.b = b
	b.blocks.Fill(-16, 63, -16, 16, 63, 16, "stone")
	b.blocks.Fill(-3, 64, -1, 2, 68, -1, "stone")
	return b, c, g
}

func (b *lab) only(class string) *entity.Entity {
	b.t.Helper()
	var found *entity.Entity
	for e := range b.rooms[0].ents.All() {
		if b.Types.Info(e.Type).Is(class) {
			if found != nil {
				b.t.Fatalf("more than one %s", class)
			}
			found = e
		}
	}
	return found
}

func (b *lab) must(class string) *entity.Entity {
	b.t.Helper()
	e := b.only(class)
	if e == nil {
		b.t.Fatalf("no %s", class)
	}
	return e
}

func (b *lab) holdsNow(p *Player, name string, n int32) { p.Inventory.Set(p.Held, b.stack(name, n)) }

func (b *lab) dropped() map[string]int32 {
	all := map[string]int32{}
	for e := range b.rooms[0].ents.All() {
		if it, ok := e.Logic.(*Item); ok {
			all[string(b.data.Items[it.Stack.Item].Key)] += it.Stack.Count
		}
	}
	return all
}

func (b *lab) again(e *entity.Entity) *nbt.Compound {
	b.t.Helper()
	saved := b.Save(e)
	fresh, err := b.Load(saved.Clone())
	if err != nil {
		b.t.Fatal(err)
	}
	if third := b.Save(fresh); !nbt.Equal(saved, third) {
		b.t.Errorf("saved twice it changes:\n%s\n%s", nbt.Format(saved), nbt.Format(third))
	}
	return saved
}

func TestFrames(t *testing.T) {
	b, c, g := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 1.5)
	wall := geom.BlockPos{X: 0, Y: 65, Z: -1}
	b.holdsNow(p, "item_frame", 3)
	if !b.UseOn(p, false, wall, geom.South, [3]float32{}) {
		t.Fatal("no frame on the wall")
	}
	c.heard(t, "place")
	e := b.must("ItemFrame")
	equal(t, "frames left", p.Inventory.Get(p.Held).Count, 2)
	near(t, "x", e.Body.Pos.X, 0.5)
	near(t, "y", e.Body.Pos.Y, 65.5)
	near(t, "z", e.Body.Pos.Z, 0.03125)
	equal(t, "the block clients hear of", e.Body.Hold.Block, geom.BlockPos{X: 0, Y: 65, Z: 0})
	equal(t, "data", b.Data(e), int32(geom.South))
	if b.UseOn(p, false, wall, geom.South, [3]float32{}) {
		t.Error("two frames in one place")
	}
	c.said = nil

	b.holdsNow(p, "iron_sword", 1)
	for range 3 { // quick clicks
		b.Interact(p, e, Touch{})
	}
	equal(t, "what the hand has left", p.Inventory.Get(p.Held).Count, 0)
	equal(t, "turns", b.frameTurned(e), 2)
	c.heard(t, "frame 0", "frame 2", "frame 2")
	equal(t, "comparators looked again", len(g.measured) > 0, true)
	equal(t, "signal", b.Signal(b.level, geom.BlockPos{X: 0, Y: 65, Z: 0}, geom.South), 3)
	equal(t, "signal to another side", b.Signal(b.level, geom.BlockPos{X: 0, Y: 65, Z: 0}, geom.North), -1)
	saved := b.again(e)
	for name, want := range map[string]any{"ItemRotation": int8(2), "Facing": int8(3), "Fixed": int8(0), "ItemDropChance": float32(1), "Invisible": int8(0)} {
		if v, _ := saved.Get(name); v != want {
			t.Errorf("%s is saved as %v", name, v)
		}
	}

	b.Attack(p, e)
	c.heard(t, "hurt", "frame 1")
	equal(t, "swords", b.dropped()["minecraft:iron_sword"], 1)
	equal(t, "item in the frame", b.framed(e).Count, 0)
	c.forbids = true
	b.Attack(p, e)
	equal(t, "protected", alive(e), true)
	c.forbids = false
	b.Attack(p, e)
	c.heard(t, "unhang 0", "unhang 0")
	equal(t, "broken", alive(e), false)
	b.Attack(p, e)
	b.Interact(p, e, Touch{})
	equal(t, "frames", b.dropped()["minecraft:item_frame"], 1)
}

func TestFramesAreOutOfReach(t *testing.T) {
	b, c, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 12.5)
	e := b.frame(t, "item_frame", geom.BlockPos{X: 0, Y: 65}, geom.South)
	b.holdsNow(p, "stone", 5)
	b.Interact(p, e, Touch{})
	b.Attack(p, e)
	p.Mode = Spectator
	b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 1.5}, geom.Rot{})
	b.Interact(p, e, Touch{})
	b.Attack(p, e)
	c.heard(t)
	equal(t, "stones", p.Inventory.Get(p.Held).Count, 5)
}

// frame hangs something up without a player.
func (b *lab) frame(t *testing.T, name string, at geom.BlockPos, side geom.Face) *entity.Entity {
	t.Helper()
	c := nbt.NewCompound().Put("id", "minecraft:"+name).Put("Pos", doubles(middle(at))).Put("block_pos", []int32{at.X, at.Y, at.Z})
	if name == "painting" {
		c.Put("facing", int8(turnsTo(side)))
	} else {
		c.Put("Facing", int8(side))
	}
	e, err := b.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	return e
}

func TestFramesNeedTheirWall(t *testing.T) {
	b, c, _ := newGallery(t)
	at := geom.BlockPos{X: 0, Y: 65}
	e := b.frame(t, "glow_item_frame", at, geom.South)
	b.Show(e, b.hangings.item, b.stack("stone", 1))
	b.pass(210)
	equal(t, "it hangs", alive(e), true)
	c.forbids = true
	b.blocks.Put(0, 65, -1, "air")
	b.pass(110)
	c.heard(t, "unhang 3")
	equal(t, "a plugin keeps it", alive(e), true)
	c.forbids = false
	b.pass(110)
	equal(t, "it fell", alive(e), false)
	drops := b.dropped()
	equal(t, "frames", drops["minecraft:glow_item_frame"], 1)
	equal(t, "stones", drops["minecraft:stone"], 1)

	c.said = nil
	b.blocks.Put(0, 65, -1, "stone")
	e = b.frame(t, "item_frame", at, geom.South)
	fixed := b.frame(t, "item_frame", geom.BlockPos{X: 1, Y: 65}, geom.South)
	fixed.Logic.(*Hanging).Fixed = true
	b.blocks.Fill(0, 65, 0, 1, 65, 0, "stone")
	b.pass(110)
	c.heard(t, "unhang 2")
	equal(t, "grown over", alive(e), false)
	equal(t, "fixed", alive(fixed), true)
	b.Hurt(fixed, b.Damage("minecraft:explosion"), 10)
	equal(t, "still fixed", alive(fixed), true)
	b.Hurt(fixed, b.Damage("minecraft:out_of_world"), 10)
	equal(t, "nothing lasts", alive(fixed), false)
}

func TestFrameUnderAnExplosionLosesBoth(t *testing.T) {
	b, c, _ := newGallery(t)
	e := b.frame(t, "item_frame", geom.BlockPos{X: 0, Y: 65}, geom.South)
	b.Show(e, b.hangings.item, b.stack("stone", 7))
	equal(t, "a frame holds one", b.framed(e).Count, 1)
	b.Hurt(e, b.Damage("minecraft:explosion"), 10)
	c.heard(t, "unhang 1")
	drops := b.dropped()
	equal(t, "frames", drops["minecraft:item_frame"], 1)
	equal(t, "stones", drops["minecraft:stone"], 1)
}

func TestArrowsHitFrames(t *testing.T) {
	b, _, _ := newGallery(t)
	e := b.frame(t, "item_frame", geom.BlockPos{X: 0, Y: 65}, geom.South)
	b.Show(e, b.hangings.item, b.stack("stone", 1))
	for range 2 {
		b.Shoot(b.level, Shot{Kind: b.known.arrow, Item: b.stack("arrow", 1), At: geom.Vec3{X: 0.5, Y: 65.5, Z: 4}, Way: geom.Vec3{Z: -1}, Force: 3})
		b.pass(5)
	}
	drops := b.dropped()
	equal(t, "frame", drops["minecraft:item_frame"], 1)
	equal(t, "stone", drops["minecraft:stone"], 1)
}

func TestFramesOnTheFloor(t *testing.T) {
	b, _, _ := newGallery(t)
	p, _ := b.join("Anna", 2.5, 64, 3.5)
	b.holdsNow(p, "item_frame", 9)
	if !b.UseOn(p, false, geom.BlockPos{X: 2, Y: 63, Z: 2}, geom.Up, [3]float32{}) {
		t.Fatal("no frame on the floor")
	}
	e := b.must("ItemFrame")
	near(t, "y", e.Body.Pos.Y, 64.03125)
	box := e.Body.Box()
	near(t, "width", box.Max.X-box.Min.X, 0.75)
	b.Show(e, b.hangings.item, b.env.Items.With(b.stack("filled_map", 1), b.data.ID(components, "minecraft:map_id"), int32(3)))
	box = e.Body.Box()
	near(t, "width with a map", box.Max.X-box.Min.X, 1)
	near(t, "height with a map", box.Max.Y-box.Min.Y, 0.0625)
	// Maps of neighbours touch and do not get into each other's way.
	if !b.UseOn(p, false, geom.BlockPos{X: 1, Y: 63, Z: 2}, geom.Up, [3]float32{}) {
		t.Error("no frame next to a map")
	}
	b.holdsNow(p, "painting", 1)
	if b.UseOn(p, false, geom.BlockPos{X: 0, Y: 63, Z: 2}, geom.Up, [3]float32{}) {
		t.Error("a painting on the floor")
	}
}

func TestPaintingsAreAsLargeAsTheyCan(t *testing.T) {
	b, _, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.holdsNow(p, "painting", 9)
	if !b.UseOn(p, false, geom.BlockPos{X: 0, Y: 65, Z: -1}, geom.South, [3]float32{}) {
		t.Fatal("no painting")
	}
	e := b.must("Painting")
	equal(t, "variant", e.Meta[b.hangings.variant], any(b.data.ID(paintings, "minecraft:pointer")))
	box := e.Body.Box()
	near(t, "left", box.Min.X, -1)
	near(t, "right", box.Max.X, 3)
	near(t, "low", box.Min.Y, 64)
	near(t, "high", box.Max.Y, 68)
	equal(t, "the block clients hear of", e.Body.Hold.Block, geom.BlockPos{X: 0, Y: 65, Z: 0})
	saved := b.again(e)
	if v, _ := saved.String("variant"); v != "minecraft:pointer" {
		t.Errorf("variant %q", v)
	}
	if b.UseOn(p, false, geom.BlockPos{X: 2, Y: 66, Z: -1}, geom.South, [3]float32{}) {
		t.Error("a painting over another one")
	}
	if !b.UseOn(p, false, geom.BlockPos{X: -2, Y: 65, Z: -1}, geom.South, [3]float32{}) {
		t.Error("no room for a small one")
	}
	b.Attack(p, e)
	equal(t, "paintings", b.dropped()["minecraft:painting"], 1)

	p.Inventory.Set(p.Held, b.env.Items.With(b.stack("painting", 1), b.data.ID(components, "minecraft:painting/variant"), "minecraft:earth"))
	if !b.UseOn(p, false, geom.BlockPos{X: 1, Y: 65, Z: -1}, geom.South, [3]float32{}) {
		t.Fatal("no painting of the item's variant")
	}
	found := false
	for e := range b.rooms[0].ents.All() {
		found = found || b.Types.Info(e.Type).Class == "Painting" && e.Meta[b.hangings.variant] == any(b.data.ID(paintings, "minecraft:earth"))
	}
	equal(t, "the painting of the item", found, true)
}

func TestPluginsRehang(t *testing.T) {
	b, _, _ := newGallery(t)
	b.blocks.Put(1, 65, 0, "stone")
	at := geom.BlockPos{X: 0, Y: 65}
	equal(t, "first wall", b.WallFor(b.level, b.Types.ID("minecraft:item_frame"), at), geom.South)
	e := b.frame(t, "item_frame", at, geom.South)
	if !b.Rehang(e, geom.West, registry.None, false) {
		t.Error("it does not turn to another wall")
	}
	if b.Rehang(e, geom.East, registry.None, false) || e.Logic.(*Hanging).Side != geom.West {
		t.Error("it hangs on nothing")
	}
	if !b.Rehang(e, geom.East, registry.None, true) {
		t.Error("force does not help")
	}
	moved := b.Move(e, Place{Level: b.level, Pos: geom.Vec3{X: 2.2, Y: 66.9, Z: 0.4}})
	equal(t, "block", moved.Body.Hold.Block, geom.BlockPos{X: 2, Y: 66, Z: 0})
	if err := b.Rewrite(e, b.Save(e).Put("Fixed", int8(1))); err != nil || !e.Logic.(*Hanging).Fixed || e.Body.Hold.Block.X != 2 {
		t.Errorf("rewritten it is %+v, %v", e.Logic, err)
	}
}

func (b *lab) stand(t *testing.T, at geom.Vec3, more ...any) (*entity.Entity, *Stand) {
	t.Helper()
	c := nbt.NewCompound().Put("id", "minecraft:armor_stand").Put("Pos", doubles(at))
	for i := 0; i < len(more); i += 2 {
		c.Put(more[i].(string), more[i+1])
	}
	e, err := b.Load(c)
	if err != nil {
		t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		t.Fatal(err)
	}
	return e, e.Logic.(*Stand)
}

// Small stands look out of the top of their box.
func TestEyesOfStands(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		for _, c := range []struct {
			name          string
			small, marker int8
			eyes          float64
		}{{"usual", 0, 0, 1.7775}, {"small", 1, 0, 0.9875}, {"marker", 1, 1, 0}} {
			e := b.load(t, "armor_stand", geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, "Small", c.small, "Marker", c.marker)
			near(t, c.name+" eyes", float64(b.Eyes(e)), c.eyes)
		}
	})
}

func TestPuttingUpAStand(t *testing.T) {
	b, c, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 4.5)
	b.Look(p.Entity, geom.Rot{Yaw: 170})
	named := b.env.Items.With(b.stack("armor_stand", 2), b.data.ID(components, "minecraft:custom_name"), "Bob")
	b.env.Items.With(named, b.data.ID(components, "minecraft:entity_data"), nil)
	p.Inventory.Set(p.Held, named)
	floor := geom.BlockPos{X: 0, Y: 63, Z: 2}
	if b.UseOn(p, false, floor, geom.Down, [3]float32{}) {
		t.Error("a stand below a block")
	}
	if !b.UseOn(p, false, floor, geom.Up, [3]float32{}) {
		t.Fatal("no stand")
	}
	c.heard(t, "place")
	e := b.must("ArmorStand")
	near(t, "yaw", float64(e.Body.Rot.Yaw), 0)
	equal(t, "stands left", p.Inventory.Get(p.Held).Count, 1)
	if name, _ := e.Meta[b.known.customName].(*text.Text); name == nil || name.Value != "Bob" {
		t.Errorf("its name is %v", name)
	}
	if b.UseOn(p, false, floor, geom.Up, [3]float32{}) {
		t.Error("a stand inside of another one")
	}
	c.said = nil
	b.Attack(p, e)
	equal(t, "one hit does not break it", alive(e), true)
	if m, ok := last[*out.EntityStatus](b.audience.watchers); !ok || m.Code.Number != 32 {
		t.Errorf("it does not wobble: %v", m)
	}
	b.pass(2)
	p.swung = 100
	b.Attack(p, e)
	equal(t, "two quick ones do", alive(e), false)
	c.heard(t, "hurt", "hurt", "die")
	equal(t, "stands", b.dropped()["minecraft:armor_stand"], 1)
}

func TestDressingAStand(t *testing.T) {
	b, c, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
	b.holdsNow(p, "iron_chestplate", 1)
	for range 3 {
		b.Interact(p, e, Touch{At: geom.Vec3{Y: 1.2}})
	}
	equal(t, "it wears", b.data.Items[x.Gear[Chest].Item].Key, "minecraft:iron_chestplate")
	equal(t, "back in the hand", p.Inventory.Get(p.Held).Count, 0)
	c.heard(t, "arm", "arm", "arm")
	near(t, "armor", x.Value(b.known.armor), 6)

	b.holdsNow(p, "iron_sword", 1)
	b.Interact(p, e, Touch{})
	equal(t, "a stand without arms", x.Gear[MainHand].Count, 0)
	b.Show(e, b.stands.flags, int8(standArms))
	b.Interact(p, e, Touch{})
	equal(t, "a stand with arms", x.Gear[MainHand].Count, 1)
	c.forbids = true
	b.Interact(p, e, Touch{})
	equal(t, "refused", x.Gear[MainHand].Count, 1)
	c.forbids = false
	c.during = func() { b.holdsNow(p, "stone", 64) }
	b.Interact(p, e, Touch{})
	equal(t, "a plugin has changed the hand", x.Gear[MainHand].Count, 1)
	c.during = nil
	b.holdsNow(p, "air", 0)
	b.Interact(p, e, Touch{At: geom.Vec3{Y: 0.2}})
	equal(t, "boots it does not have, so the sword", p.Inventory.Get(p.Held).Count, 1)

	if err := b.Rewrite(e, b.Save(e).Put("DisabledSlots", int32(1<<3|1<<(3+disabledTake)))); err != nil {
		t.Fatal(err)
	}
	x = e.Logic.(*Stand)
	b.holdsNow(p, "air", 0)
	b.Interact(p, e, Touch{At: geom.Vec3{Y: 1.2}})
	equal(t, "locked", x.Gear[Chest].Count, 1)

	c.said = nil
	b.Hurt(e, b.Damage("minecraft:explosion"), 1)
	c.heard(t, "hurt", "die")
	drops := b.dropped()
	equal(t, "armor", drops["minecraft:iron_chestplate"], 1)
	equal(t, "no stand", drops["minecraft:armor_stand"], 0)
}

func TestStandsKeepTheirPose(t *testing.T) {
	b, _, _ := newGallery(t)
	floats := func(v ...any) *nbt.List { return nbt.NewList(nbt.Float, v...) }
	pose := nbt.NewCompound().Put("Head", floats(float32(12.5), float32(0), float32(-30.25))).Put("LeftLeg", floats(float32(1), float32(2), float32(3)))
	e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 70, Z: 1.5}, "Small", int8(1), "Marker", int8(1), "NoBasePlate", int8(1), "ShowArms", int8(1), "Invisible", int8(1), "DisabledSlots", int32(63),
		"Pose", pose, "Health", float32(20), "equipment", nbt.NewCompound().Put("head", nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1))), "Unknown", "kept")
	b.pass(10)
	near(t, "a marker hovers", e.Body.Pos.Y, 70)
	equal(t, "size", e.Body.Size, entity.Size{})
	saved := b.again(e)
	got, _ := saved.Compound("Pose")
	if !nbt.Equal(got, pose) {
		t.Errorf("the pose is now %s", nbt.Format(got))
	}
	if v, _ := saved.String("Unknown"); v != "kept" {
		t.Error("an unknown key is lost")
	}
	b.Show(e, b.stands.flags, int8(0))
	b.Show(e, b.stands.poses[1], [3]float32{1, 2, 3})
	e.Replace(b.stands.poses[1], [3]float32{1, 2, 3})
	equal(t, "size of a usual one", e.Body.Size, entity.Size{Width: 0.5, Height: 1.975})
	b.pass(60)
	near(t, "it fell", e.Body.Pos.Y, 64)
	near(t, "health", float64(x.Health), 20)
	saved = b.again(e)
	if got, _ := saved.Compound("Pose"); got.Len() != 3 {
		t.Errorf("the pose is now %s", nbt.Format(got))
	}
}

// Lists of files and commands may have numbers of several kinds.
func TestMixedNumbers(t *testing.T) {
	b, _, _ := newGallery(t)
	mixed := func(v ...any) *nbt.List {
		l := &nbt.List{}
		for _, x := range v {
			l.Append(nbt.NewCompound().Put("", x))
		}
		return l
	}
	e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 70, Z: 1.5}, "Rotation", mixed(int8(90), float32(0.5)), "Motion", mixed(int8(0), 0.25, int8(0)),
		"Pose", nbt.NewCompound().Put("Head", mixed(int8(10), float32(0.5), int8(0))))
	equal(t, "turn", e.Body.Rot, geom.Rot{Yaw: 90, Pitch: 0.5})
	equal(t, "speed", e.Body.Vel, geom.Vec3{Y: 0.25})
	pose, _ := b.Save(e).Compound("Pose")
	if got, _ := pose.Get("Head"); !nbt.Equal(got, nbt.NewList(nbt.Float, float32(10), float32(0.5), float32(0))) {
		t.Errorf("the head is turned by %s", nbt.Format(got))
	}
	d := nbt.NewCompound().Put("translation", mixed(int8(0), float32(0.5), 0.25)).Put("scale", mixed(int8(1), float32(0.5), int8(1))).
		Put("left_rotation", mixed(int8(0), int8(0), int8(0), float32(1))).Put("right_rotation", nbt.NewList(nbt.Float, float32(0), float32(0), float32(0), float32(1)))
	if p, ok := readPose(d); !ok || p.scale != [3]float32{1, 0.5, 1} || p.move != [3]float32{0, 0.5, 0.25} {
		t.Errorf("a display is posed as %v, %v", p, ok)
	}
}

func TestStandJumpsAfterRest(t *testing.T) {
	b, _, _ := newGallery(t)
	e, stand := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
	b.pass(10)
	stand.Jumping = true
	b.pass(1)
	if e.Body.Pos.Y <= 64 || e.Body.Vel.Y <= 0 {
		t.Errorf("the stand stayed at %v with speed %v", e.Body.Pos, e.Body.Vel)
	}
	stand.Jumping = false
	b.pass(20)
	if !e.Body.OnGround || e.Body.Pos.Y != 64 {
		t.Errorf("the stand is still at %v", e.Body.Pos)
	}
}

func TestStandsThatRestCostNothing(t *testing.T) {
	b, _, _ := newGallery(t)
	e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
	b.pass(10)
	w := &b.workers[0]
	w.enter(b.Entities, b.rooms[0])
	equal(t, "intents", len(e.Logic.(actor).act(w, e, nil)), 0)
	b.blocks.Put(0, 63, 1, "air")
	b.pass(2)
	if e.Body.Pos.Y >= 64 {
		t.Error("it hovers over a hole")
	}
	b.SetVelocity(e, geom.Vec3{X: 0.4, Y: 0.6})
	b.pass(1)
	if e.Body.Vel == (geom.Vec3{}) {
		t.Error("nobody can push it")
	}
}

func TestNobodyRestsOnWhatAPistonMoves(t *testing.T) {
	b, _, _ := newGallery(t)
	b.blocks.Fill(-2, 63, -2, 2, 63, 2, "moving_piston")
	top := 1.0
	b.rooms[0].ents.Moving = func(dst []geom.AABB, p geom.BlockPos) []geom.AABB {
		x, y, z := float64(p.X), float64(p.Y), float64(p.Z)
		return append(dst, geom.AABB{Min: geom.Vec3{X: x, Y: y, Z: z}, Max: geom.Vec3{X: x + 1, Y: y + top, Z: z + 1}})
	}
	stand, _ := b.stand(t, geom.Vec3{X: -1.5, Y: 64, Z: 0.5})
	cow, _ := b.put("cow", 0.5, 64, 0.5)
	b.pass(4)
	for _, e := range []*entity.Entity{stand, cow} {
		equal(t, "height on a block on its way", e.Body.Pos.Y, 64)
	}
	top = 0.5
	b.pass(2)
	for _, e := range []*entity.Entity{stand, cow} {
		equal(t, string(b.Types.Info(e.Type).Key)+" follows the block", e.Body.Pos.Y < 64, true)
	}
}

func TestStandsRestOnTrapdoors(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		for i, x := range []string{"oak_trapdoor[half=bottom,open=false]", "copper_trapdoor[half=bottom,open=false]"} {
			b.blocks.Put(int32(2*i), 64, 0, x)
			_, stand := b.stand(t, geom.Vec3{X: float64(2*i) + 0.5, Y: 66, Z: 0.5})
			b.pass(60)
			equal(t, "rests on "+x, stand.rest.now, true)
		}
	})
}

func TestInvisibleStandsAreHardToHit(t *testing.T) {
	b, c, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	e, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5}, "Invisible", int8(1))
	for range 3 {
		p.swung = 100
		b.Attack(p, e)
	}
	c.heard(t, "hurt unseen", "hurt unseen", "hurt unseen")
	equal(t, "it stands", alive(e), true)
	b.SetMode(p, Creative)
	marker, _ := b.stand(t, geom.Vec3{X: 1.5, Y: 64, Z: 1.5}, "Marker", int8(1))
	c.said = nil
	b.Attack(p, marker)
	c.heard(t)
	b.Kill(marker)
	equal(t, "commands reach it", alive(marker), false)
}

func TestExplosionsSpareProtectedStands(t *testing.T) {
	b, c, _ := newGallery(t)
	blast := b.Damage("minecraft:explosion")
	hidden, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5}, "Invisible", int8(1))
	equal(t, "an invisible one flies", b.Blow(hidden, blast, 1), false)
	stand, _ := b.stand(t, geom.Vec3{X: 2.5, Y: 64, Z: 1.5})
	c.forbids = true
	equal(t, "a protected one flies", b.Blow(stand, blast, 1), false)
	equal(t, "it still stands", alive(stand), true)
}

func TestStandsBurn(t *testing.T) {
	b, _, _ := newGallery(t)
	e, x := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
	b.Hurt(e, b.Damage("minecraft:in_fire"), 1)
	equal(t, "it burns", x.Fire > 0, true)
	b.pass(50)
	equal(t, "scorched", x.Health < 20 && alive(e), true)
	b.Hurt(e, b.Damage("minecraft:in_fire"), 1)
	b.pass(60)
	equal(t, "gone", alive(e), false)
	equal(t, "nothing left", len(b.dropped()), 0)
}

func TestPistonsPushFramesOff(t *testing.T) {
	b, c, _ := newGallery(t)
	e := b.frame(t, "item_frame", geom.BlockPos{X: 0, Y: 65}, geom.South)
	stand, _ := b.stand(t, geom.Vec3{X: 0.5, Y: 64, Z: 1.5})
	equal(t, "frames", b.Dislodge(e), true)
	equal(t, "stands", b.Dislodge(stand), false)
	c.heard(t, "unhang 3")
	equal(t, "left", b.dropped()["minecraft:item_frame"], 1)
}

// Measured: neither pistons nor the lids of shulker boxes move these.
func TestSomeStayWhenPushed(t *testing.T) {
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		equal(t, "a player stays", b.Dislodge(p.Entity), false)
		p.Mode = Spectator
		equal(t, "a spectator stays", b.Dislodge(p.Entity), true)
		for kind, stays := range map[string]bool{"area_effect_cloud": true, "interaction": true, "ominous_item_spawner": true, "end_crystal": false, "minecart": false, "pig": false} {
			e := b.load(t, kind, geom.Vec3{X: 4.5, Y: 64, Z: 0.5})
			equal(t, kind+" stays", b.Dislodge(e), stays)
			equal(t, kind+" is there", alive(e), true)
			b.exit(e, entity.Discarded)
		}
	})
}

func TestDispensersPutUpStands(t *testing.T) {
	b, _, _ := newGallery(t)
	if _, ok := b.Dispense("place_armor_stand", Dispenser{Level: b.level, At: geom.BlockPos{X: 0, Y: 64, Z: 5}, Way: geom.South, Item: b.stack("armor_stand", 3)}); !ok {
		t.Fatal("nothing happens")
	}
	e := b.must("ArmorStand")
	near(t, "z", e.Body.Pos.Z, 6.5)
	boots := Dispenser{Level: b.level, At: geom.BlockPos{X: 0, Y: 64, Z: 5}, Way: geom.South, Item: b.stack("iron_boots", 1)}
	if _, ok := b.Dispense("equip", boots); !ok || e.Logic.(*Stand).Gear[Feet].Count != 1 {
		t.Error("it gets no boots")
	}
	if _, ok := b.Dispense("equip", boots); ok {
		t.Error("it gets boots twice")
	}
}

func TestLeads(t *testing.T) {
	b, c, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 2.5, Y: 64, Z: 3.5}, ByPlugin)
	cow.Logic.(*Mob).Dull = true
	b.holdsNow(p, "lead", 2)
	for range 2 {
		b.Interact(p, cow, Touch{})
	}
	c.heard(t, "tie", "untie PLAYER_UNLEASH")
	b.Interact(p, cow, Touch{})
	equal(t, "holder", b.HolderOf(cow), p.Entity)
	equal(t, "leads left", p.Inventory.Get(p.Held).Count, 0)
	if m, ok := last[*out.Leash](b.audience.watchers); !ok || m.Holder != int32(p.ID) || m.ID != int32(cow.ID) {
		t.Errorf("clients see %v", m)
	}
	equal(t, "for new viewers", b.LeadOf(cow).Holder, int32(p.ID))

	b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 11.5}, geom.Rot{})
	b.rooms[0].ents.Moved(p.Entity)
	from := cow.Body.Pos.Z
	b.pass(20)
	if cow.Body.Pos.Z < from+1 {
		t.Errorf("the lead does not pull, it is at %v", cow.Body.Pos)
	}

	c.said = nil
	b.setPlace(p.Entity, geom.Vec3{X: 1.5, Y: 64, Z: 4.5}, geom.Rot{})
	b.rooms[0].ents.Moved(p.Entity)
	fence := geom.BlockPos{X: 3, Y: 64, Z: 3}
	b.blocks.Put(3, 64, 3, "oak_fence")
	if !b.Tie(p, fence, false) {
		t.Fatal("it does not go on the fence")
	}
	c.heard(t, "place", "tie")
	knot := b.must("LeashFenceKnotEntity")
	equal(t, "holder", b.HolderOf(cow), knot)
	near(t, "height of the knot", knot.Body.Pos.Y, 64.375)
	saved := b.Save(cow)
	if v, _ := saved.Get("leash"); len(v.([]int32)) != 3 {
		t.Errorf("saved as %v", v)
	}
	equal(t, "knots are not saved", len(b.SaveChunk(b.level, geom.ChunkPos{})), 2)
	b.pass(250)
	equal(t, "it stays", alive(knot), true)

	b.Interact(p, knot, Touch{})
	equal(t, "back to the player", b.HolderOf(cow), p.Entity)
	equal(t, "no knot any more", alive(knot), false)
	b.Tie(p, fence, false)
	c.said = nil
	b.blocks.Put(3, 64, 3, "air")
	b.pass(110)
	c.heard(t, "unhang 3", "untie HOLDER_GONE")
	equal(t, "leads", b.dropped()["minecraft:lead"]+p.Inventory.Get(p.Held).Count, 2) // some roll to the player
	equal(t, "free", b.HolderOf(cow) == nil, true)
}

func TestNewDataMovesLeads(t *testing.T) {
	b, _, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 2.5, Y: 64, Z: 3.5}, ByPlugin)
	pig := b.Spawn(b.level, b.Types.ID("minecraft:pig"), geom.Vec3{X: 2.5, Y: 64, Z: 5.5}, ByPlugin)
	lead := func(o *entity.Entity) *nbt.Compound {
		return b.Save(cow).Put("leash", nbt.NewCompound().Put("UUID", uuidInts(o.UUID)))
	}
	without := func() *nbt.Compound { c := b.Save(cow); c.Delete("leash"); return c }
	for _, x := range []struct {
		data   func() *nbt.Compound
		holder *entity.Entity
	}{{func() *nbt.Compound { return lead(pig) }, pig}, {func() *nbt.Compound { return lead(p.Entity) }, p.Entity}, {func() *nbt.Compound { return b.Save(cow).Put("Air", int16(20)) }, p.Entity}, {without, nil}} {
		if err := b.Rewrite(cow, x.data()); err != nil {
			t.Fatal(err)
		}
		b.pass(1)
		equal(t, "holder", b.HolderOf(cow), x.holder)
	}
	equal(t, "leads", b.dropped()["minecraft:lead"], 0)
}

func TestLeadsBreak(t *testing.T) {
	b, c, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 2.5, Y: 64, Z: 3.5}, ByPlugin)
	b.Lead(cow, p.Entity)
	b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 60.5}, geom.Rot{})
	b.rooms[0].ents.Moved(p.Entity)
	b.pass(1)
	c.heard(t, "untie DISTANCE")
	equal(t, "leads", b.dropped()["minecraft:lead"], 1)

	b.Lead(cow, p.Entity)
	b.Kill(cow)
	b.pass(30)
	equal(t, "leads", b.dropped()["minecraft:lead"], 2)
	equal(t, "ties", len(b.rooms[0].tied), 0)
	zombie := b.Spawn(b.level, b.Types.ID("minecraft:zombie"), geom.Vec3{X: 2.5, Y: 64, Z: 3.5}, ByPlugin)
	equal(t, "zombies, which a plugin may tie", b.Lead(zombie, p.Entity), true)
}

func TestAnimalsWalkOnALead(t *testing.T) {
	b, _, _ := newGallery(t)
	p, _ := b.join("Anna", 0.5, 64, 3.5)
	for _, kind := range []key.Key{"minecraft:cow", "minecraft:horse"} {
		e := b.Spawn(b.level, b.Types.ID(kind), geom.Vec3{X: 2.5, Y: 64, Z: 3.5}, ByPlugin)
		b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 3.5}, geom.Rot{})
		b.Lead(e, p.Entity)
		for i := range 100 {
			b.setPlace(p.Entity, geom.Vec3{X: 0.5, Y: 64, Z: 3.5 + 0.1*float64(i)}, geom.Rot{})
			b.rooms[0].ents.Moved(p.Entity)
			b.pass(1)
		}
		b.pass(40)
		far := math.Sqrt(between(e.Body.Pos, p.Body.Pos))
		if most := map[key.Key]float64{"minecraft:cow": 3.5, "minecraft:horse": 7}[kind]; far > most || b.HolderOf(e) != p.Entity {
			t.Errorf("%s is %.1f blocks away", kind, far)
		}
		near(t, "height", e.Body.Pos.Y, 64)
		b.Kill(e)
		b.pass(25)
	}
}

func TestLeadsComeBackWithTheWorld(t *testing.T) {
	b, _, _ := newGallery(t)
	b.blocks.Put(3, 64, 3, "oak_fence")
	load := func(leash any) *entity.Entity {
		e, err := b.Load(nbt.NewCompound().Put("id", "minecraft:pig").Put("Pos", doubles(geom.Vec3{X: 2.5, Y: 64, Z: 2.5})).Put("leash", leash))
		if err != nil {
			t.Fatal(err)
		}
		if err := b.Enter(e, b.level); err != nil {
			t.Fatal(err)
		}
		return e
	}
	pig := load([]int32{3, 64, 3})
	other := load(nbt.NewCompound().Put("UUID", uuidInts(pig.UUID)))
	lost := load([]int32{9, 64, 9})
	b.pass(1)
	equal(t, "on the fence", b.HolderOf(pig), b.must("LeashFenceKnotEntity"))
	equal(t, "on the first one", b.HolderOf(other), pig)
	b.pass(105)
	equal(t, "leads", b.dropped()["minecraft:lead"], 1)
	if _, ok := b.Save(lost).Get("leash"); ok {
		t.Error("the lost lead is saved")
	}
	b.UnloadChunk(b.level, geom.ChunkPos{})
	b.pass(1)
	equal(t, "ties", len(b.rooms[0].tied), 0)
	equal(t, "unloading drops nothing", len(b.dropped()) <= 1, true)
}

var _ Ground = (*testGround)(nil)

// BenchmarkStanding compares 5,000 armor stands and frames with as many beings that do nothing at all.
func BenchmarkStanding(bench *testing.B) {
	for name, kinds := range map[string][2]string{"stands and frames": {"armor_stand", "item_frame"}, "others": {"horse", "horse"}} {
		bench.Run(name, func(bench *testing.B) {
			b := newLab(bench, nil)
			b.blocks.Fill(-64, 63, -64, 64, 63, 64, "stone")
			for i := range 5000 {
				x, z := int32(i%100)-50, int32(i/100)-25
				c := nbt.NewCompound().Put("id", "minecraft:"+kinds[i%2]).Put("Pos", doubles(geom.Vec3{X: float64(x) + 0.5, Y: 64, Z: float64(z) + 0.5})).
					Put("Facing", int8(1)).Put("block_pos", []int32{x, 64, z})
				e, err := b.Load(c)
				if err != nil {
					bench.Fatal(err)
				}
				if err := b.Enter(e, b.level); err != nil {
					bench.Fatal(err)
				}
			}
			b.pass(20)
			m := motion{b.Entities}
			tk := &tick.Tick{}
			var intents []tick.Intent
			for bench.Loop() {
				regions := m.Regions(tk, nil)
				slices.SortFunc(regions, func(a, b tick.RegionKey) int { return cmp.Or(cmp.Compare(a.Z, b.Z), cmp.Compare(a.X, b.X)) })
				for _, k := range slices.Compact(regions) {
					var chunks []geom.ChunkPos
					for j := range int32(16) {
						chunks = append(chunks, geom.ChunkPos{X: k.X<<2 + j&3, Z: k.Z<<2 + j>>2})
					}
					intents = m.Compute(tk, 0, k, chunks, intents[:0])
				}
			}
			if len(intents) > 0 {
				bench.Errorf("%d intents of what only stands there", len(intents))
			}
		})
	}
}
