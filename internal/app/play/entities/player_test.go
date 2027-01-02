package entities

import (
	"fmt"
	"maps"
	"math"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func equal[T comparable](t testing.TB, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func near(t testing.TB, what string, got, want float64) {
	t.Helper()
	if math.Abs(got-want) > 1e-4 {
		t.Errorf("%s: %v, want %v", what, got, want)
	}
}

func TestJoinTellsTheClient(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	if b.level.Ents.ByID(p.ID) != p.Entity || b.PlayerByID(p.ID) != p || len(b.Players()) != 1 {
		t.Fatal("the player is not in the level")
	}
	b.pass(1)
	health, _ := last[*out.Health](c.got)
	xp, _ := last[*out.Experience](c.got)
	if health == nil || health.Health != 20 || health.Food != 20 || health.Saturation != 5 || xp == nil {
		t.Errorf("health %+v, experience %+v", health, xp)
	}
	n := len(c.got)
	b.pass(5)
	equal(t, "messages without news", len(c.got), n)
	b.Leave(p)
	equal(t, "players", len(b.Players())+len(b.rooms[0].players), 0)
	equal(t, "reason", p.Removed, entity.Quit)
}

func TestPlayerByUUID(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	id := p.UUID
	equal(t, "after joining", b.PlayerByUUID(id), p)
	b.Kill(p.Entity)
	b.pass(deathLasts + 1)
	equal(t, "body in the level", b.level.Ents.ByUUID(id), nil)
	equal(t, "on the death screen", b.PlayerByUUID(id), p)
	b.Leave(p)
	equal(t, "after leaving", b.PlayerByUUID(id), nil)

	q := b.NewPlayer(id, p.Name, &testInventory{s: b.Entities}, Survival)
	equal(t, "before joining again", b.PlayerByUUID(id), nil)
	b.Join(q, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 64, Z: 0.5}})
	b.Leave(p)
	equal(t, "after joining again", b.PlayerByUUID(id), q)
	b.Leave(q)
	equal(t, "after leaving alive", b.PlayerByUUID(id), nil)
}

func TestHitsInARow(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	p.Food = Food{Level: 10}
	generic := b.Damage("minecraft:cactus")
	equal(t, "first hit", b.Hurt(p.Entity, generic, 4), true)
	equal(t, "weaker hit", b.Hurt(p.Entity, generic, 3), false)
	equal(t, "health", p.Health, 16)
	equal(t, "harder hit", b.Hurt(p.Entity, generic, 6), true)
	equal(t, "only the difference counts", p.Health, 14)
	equal(t, "shown hits", count[*out.Hurt](b.audience.watchers), 1)
	equal(t, "own shown hits", count[*out.Hurt](c.got), 1)
	equal(t, "sounds", count[*out.Sound](b.audience.near), 1)
	b.pass(9)
	equal(t, "still weaker", b.Hurt(p.Entity, generic, 6), false)
	b.pass(1)
	equal(t, "after the pause", b.Hurt(p.Entity, generic, 6), true)
	equal(t, "health in the end", p.Health, 8)
	if h, _ := p.Meta[b.known.health].(float32); h != 8 {
		t.Errorf("others see %v", h)
	}
}

func TestArmor(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[Chest], b.stack("iron_chestplate", 1))
	b.pass(1)
	near(t, "armor", p.Value(b.known.armor), 6)
	near(t, "toughness", p.Value(b.known.toughness), 1)
	worn, _ := last[*out.Equipment](b.audience.watchers)
	if worn == nil || len(worn.Slots) != 1 || worn.Slots[0].Slot != Chest {
		t.Fatalf("others see %+v", worn)
	}
	b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 10)
	armor := max(6-10/(2+1.0/4), 6*0.2)
	near(t, "health", float64(p.Health), 20-10*(1-armor/25))
	p.Inventory.Set(inventorySlots[Chest], item.Stack{})
	b.pass(hurtPause)
	near(t, "armor without the chestplate", p.Value(b.known.armor), 0)
	health := p.Health
	b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 2)
	near(t, "damage without armor", float64(health-p.Health), 2)
}

func TestOthersSeeWhatIsShown(t *testing.T) {
	b := newLab(t, func(e *Env) {
		e.Seen = func(st item.Stack) item.Stack { return item.Stack{Item: st.Item, Count: min(st.Count, 1)} }
	})
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(p.Held, b.enchanted("stone"))
	b.pass(1)
	worn, _ := last[*out.Equipment](b.audience.watchers)
	if want := b.stack("stone", 1); worn == nil || len(worn.Slots) != 1 || worn.Slots[0].Item != want {
		t.Fatalf("others see %+v", worn)
	}
	_, traits := p.Traits()
	equal(t, "for newcomers", b.Seen(traits)[0].Item, b.stack("stone", 1))
	before := count[*out.Equipment](b.audience.watchers)
	p.Inventory.Set(p.Held, b.stack("stone", 5))
	b.pass(1)
	equal(t, "what the player holds", p.Gear[MainHand], b.stack("stone", 5))
	equal(t, "messages about what nobody sees", count[*out.Equipment](b.audience.watchers), before)
}

func TestEnchantedArmor(t *testing.T) {
	b := newLab(t, func(e *Env) { e.Spells = testSpells{} })
	p, c := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(inventorySlots[Feet], b.enchanted("leather_boots"))
	b.pass(1)
	b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 10)
	near(t, "health", float64(p.Health), 20-10*(1-10.0/25))
	equal(t, "wear", b.used(), 2)
	items := b.env.Items.(testItems)
	items.most = 3
	b.env.Items, p.pause = items, 0
	b.data.EntityEvents["FEET_BREAK"] = registry.EntityEvent{Number: 52}
	b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 1)
	equal(t, "boots", p.Inventory.Get(inventorySlots[Feet]), item.Stack{})
	if m, _ := last[*out.EntityStatus](c.got); m.Code.Number != 52 {
		t.Errorf("shown as %+v", m)
	}
}

func TestAbsorption(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.SetBase(b.known.maxAbsorption, 4)
	b.SetAbsorption(p.Entity, 10)
	equal(t, "absorption", p.Absorption, 4)
	b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 6)
	equal(t, "health", p.Health, 18)
	equal(t, "absorption that is left", p.Absorption, 0)
}

func TestPlayerJumpIsSeparateFromTheKeys(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Put(0, 63, 0, "stone")
	p, c := b.join("Anna", 0.5, 64, 0.5)
	var jumps int64
	b.env.Count = func(e *entity.Entity, kind, name key.Key, n int64) {
		if e == p.Entity && kind == "minecraft:custom" && name == "minecraft:jump" {
			jumps += n
		}
	}
	p.SetBase(b.known.jumpStrength, 0.6)
	p.Keys = WantsUp
	b.pass(5)
	if p.Jumping || count[*out.EntityVelocity](c.got) != 0 {
		t.Fatal("a key press forced a jump")
	}
	equal(t, "jumps from a key", jumps, 0)
	p.Keys = 0
	p.Jumping = true
	at := p.Body.Pos
	b.pass(1)
	first := (float64(float32(0.6)) - 0.08) * airDrag
	near(t, "speed", p.Body.Vel.Y, first)
	equal(t, "first jump", jumps, 1)
	equal(t, "effort", p.Food.Exhaustion, jumpCost)
	if !p.Jumping || p.Keys != 0 || p.Body.OnGround || p.Body.Pos != at {
		t.Fatal("a jump must work without a key press and leave the position to the client")
	}
	b.pass(1)
	near(t, "next speed", p.Body.Vel.Y, (first-0.08)*airDrag)
	b.pass(jumpPause - 2)
	if !p.Body.OnGround || p.Body.Vel.Y > 0 {
		t.Errorf("still in the air: %+v", p.Body)
	}
	b.pass(1)
	near(t, "jump again", p.Body.Vel.Y, first)
	p.Jumping = false
	b.pass(jumpPause + 1)
	if !p.Body.OnGround || p.Body.Vel.Y > 0 || p.Body.Pos != at {
		t.Error("did not come to rest")
	}
	equal(t, "jumps from the ground", jumps, 2)
	equal(t, "effort of both jumps", p.Food.Exhaustion, 2*jumpCost)
	equal(t, "no velocity override", count[*out.EntityVelocity](c.got), 0)
}

func TestMobJumpRequestLastsOneTurn(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
	b.join("Anna", 0.5, 64, 0.5)
	cow := b.cow(3.5, 64, 3.5)
	m := cow.Logic.(*Mob)
	b.pass(5)
	SetJumping(cow, true)
	if !m.Jumping || !cow.Body.OnGround {
		t.Fatal("the request must precede the jump")
	}
	SetJumping(cow, false)
	if m.Jumping {
		t.Fatal("the flag did not clear")
	}
	b.pass(1)
	if !m.Jumping || cow.Body.OnGround || cow.Body.Vel.Y <= 0 {
		t.Fatal("the controls have not taken the request")
	}
	b.pass(1)
	if m.Jumping {
		t.Fatal("the controls repeated the request")
	}
}

type velocityListener struct {
	Quiet
	seen    []geom.Vec3
	shown   []geom.Vec3
	during  func(*Player)
	replace bool
	cancel  bool
}

func (l *velocityListener) Hurling(p *Player, v geom.Vec3) (geom.Vec3, bool) {
	l.seen, l.shown = append(l.seen, VelocityOf(p.Entity)), append(l.shown, v)
	if l.during != nil {
		l.during(p)
	}
	if l.replace {
		v.Y = 0.17
	}
	return v, !l.cancel
}

func TestPlayerVelocityFollowsTheLastWrite(t *testing.T) {
	l := &velocityListener{}
	b := newLab(t, func(e *Env) { e.Listener = l })
	b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
	p, c := b.join("Sue", 0.5, 64, 0.5)
	b.pass(5)
	near(t, "at rest", VelocityOf(p.Entity).Y, -fallSpeed*airDrag)
	at := p.Body.Pos
	start := geom.Vec3{X: 0.16, Y: 0.35, Z: -0.14}
	b.OfferVelocity(p.Entity, geom.Vec3{Y: 0.19})
	b.OfferVelocity(p.Entity, start)
	equal(t, "before the turn", len(l.seen), 0)
	equal(t, "before listeners", VelocityOf(p.Entity), start)
	equal(t, "before the packet", count[*out.EntityVelocity](c.got), 0)
	b.pass(1)
	equal(t, "one change", len(l.seen), 1)
	if len(l.seen) > 0 {
		equal(t, "heard", l.seen[0], start)
	}
	if v, _ := last[*out.EntityVelocity](c.got); v == nil || v.Vel != start {
		t.Errorf("packet: %+v", v)
	}
	drag := float64(float32(0.6) * legDrag)
	near(t, "horizontal", VelocityOf(p.Entity).X, start.X*drag)
	near(t, "vertical", VelocityOf(p.Entity).Y, (start.Y-fallSpeed)*airDrag)
	b.pass(1)
	near(t, "in air", VelocityOf(p.Entity).Z, start.Z*drag*float64(legDrag))
	b.pass(20)
	equal(t, "still", p.Body.Pos, at)
	equal(t, "landed", p.Body.OnGround, true)
	equal(t, "packets", count[*out.EntityVelocity](c.got), 1)
	near(t, "at rest again", VelocityOf(p.Entity).Y, -fallSpeed*airDrag)
}

func TestPlayerVelocityCanBeChangedAtTheTurn(t *testing.T) {
	l := &velocityListener{cancel: true}
	b := newLab(t, func(e *Env) { e.Listener = l })
	b.blocks.Put(0, 63, 0, "stone")
	p, c := b.join("Sue", 0.5, 64, 0.5)
	b.pass(4)
	b.OfferVelocity(p.Entity, geom.Vec3{Y: 0.315})
	b.pass(1)
	equal(t, "cancelled", count[*out.EntityVelocity](c.got), 0)
	near(t, "still moving", VelocityOf(p.Entity).Y, (0.315-fallSpeed)*airDrag)
	l.cancel, l.replace = false, true
	b.pass(1)
	equal(t, "asked again", len(l.seen), 2)
	near(t, "changed", VelocityOf(p.Entity).Y, (0.17-fallSpeed)*airDrag)
	if v, _ := last[*out.EntityVelocity](c.got); v == nil || v.Vel.Y != 0.17 {
		t.Errorf("changed packet: %+v", v)
	}
	b.pass(10)
	equal(t, "sent once", count[*out.EntityVelocity](c.got), 1)
	equal(t, "settled", len(l.seen), 2)
	l.replace = false
	b.OfferVelocity(p.Entity, geom.Vec3{})
	equal(t, "stopped", VelocityOf(p.Entity), geom.Vec3{})
	p.SetBase(b.known.gravity, 0.04)
	b.pass(1)
	near(t, "lighter", VelocityOf(p.Entity).Y, -0.04*airDrag)
	p.Meta[b.known.noGravity] = true
	near(t, "before the next turn", VelocityOf(p.Entity).Y, -0.04*airDrag)
	b.pass(1)
	equal(t, "weightless", VelocityOf(p.Entity), geom.Vec3{})
}

func TestPlayerVelocitySetInsideListener(t *testing.T) {
	l := &velocityListener{}
	b := newLab(t, func(e *Env) { e.Listener = l })
	b.blocks.Put(0, 63, 0, "stone")
	p, c := b.join("Sue", 0.5, 64, 0.5)
	b.pass(4)
	set := geom.Vec3{X: 0.125, Y: 0.203, Z: -0.0625}
	l.during = func(p *Player) { b.OfferVelocity(p.Entity, set) }
	for i, want := range []geom.Vec3{set, {Y: 0.17}} {
		l.replace = i != 0
		b.OfferVelocity(p.Entity, geom.Vec3{Y: 0.315})
		b.pass(1)
		if v, _ := last[*out.EntityVelocity](c.got); v == nil || v.Vel != want {
			t.Errorf("packet %d: got %+v, want %+v", i, v, want)
		}
		near(t, "applied", VelocityOf(p.Entity).Y, (want.Y-fallSpeed)*airDrag)
		b.pass(10)
		equal(t, "listener calls", len(l.seen), i+1)
		equal(t, "packets", count[*out.EntityVelocity](c.got), i+1)
	}
}

func TestPlayerVelocityUsesBothHorizontalAxes(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Put(0, 63, 0, "stone")
	p, _ := b.join("Sue", 0.5, 64, 0.5)
	b.pass(4)
	drag := float64(float32(0.6) * legDrag)
	for _, test := range []struct {
		x, z  float64
		moves bool
	}{
		{-0.002119, 0.002119, false},
		{-0.002122, 0.002122, true},
		{0.05, -0.0001, true},
		{0, -0.002999, false},
		{0, -0.003, true},
	} {
		b.OfferVelocity(p.Entity, geom.Vec3{X: test.x, Y: 0.002, Z: test.z})
		b.pass(1)
		v := VelocityOf(p.Entity)
		near(t, "vertical", v.Y, -fallSpeed*airDrag)
		if test.moves {
			near(t, "horizontal x", v.X, test.x*drag)
			near(t, "horizontal z", v.Z, test.z*drag)
		} else if v.X != 0 || v.Z != 0 {
			t.Errorf("push %+v: still moving at %+v", test, v)
		}
	}
}

func TestKnockback(t *testing.T) {
	// As much as a player keeps that slides over the ground for a tick.
	t.Run("26.3", func(t *testing.T) {
		knockback(t, version263, geom.Vec3{X: -0.4 * 0.6 * 0.91, Y: (0.4 - 0.0784/2 - 0.08) * 0.98})
	})
	t.Run("26.4", func(t *testing.T) { knockback(t, version263+1, geom.Vec3{X: -0.4, Y: 0.4 - 0.0784/2}) })
}

// knockback lets a player strike another one, whose client hears of a push.
func knockback(t *testing.T, version int32, push geom.Vec3) {
	b := newLab(t, nil)
	b.data.Version.Data = version
	p, c := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 2.5, 64, 0.5)
	b.amid = true
	b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:player_attack").Type, By: q.Entity}, 1)
	near(t, "speed", p.Body.Vel.X, -0.4)
	equal(t, "next speed", p.Next.Vel, p.Body.Vel)
	b.pass(1)
	v, _ := last[*out.EntityVelocity](c.got)
	if v == nil {
		t.Fatal("no push")
	}
	near(t, "x", v.Vel.X, push.X)
	near(t, "y", v.Vel.Y, push.Y)
	near(t, "z", v.Vel.Z, 0)
	hit, _ := last[*out.Hurt](c.got)
	equal(t, "cause", hit.Cause, int32(q.ID))
	b.rules.off["minecraft:pvp"] = true
	b.pass(hurtPause)
	equal(t, "speed afterwards", p.Body.Vel, geom.Vec3{})
	equal(t, "hit without pvp", b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:player_attack").Type, By: q.Entity}, 1), false)
}

func TestDifficulty(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	cow := b.cow(3, 64, 3)
	cow.Logic = &Living{Attributes: Attributes{data: b.data, kind: b.Types.Info(cow.Type)}, Health: 10}
	by := Source{Type: b.Damage("minecraft:mob_attack").Type, By: cow}
	for _, c := range []struct {
		difficulty uint8
		want       float32
	}{{peaceful, 0}, {easy, 4}, {normal, 6}, {hard, 9}} {
		b.rules.difficulty = c.difficulty
		b.SetHealth(p.Entity, 20)
		p.pause = 0
		equal(t, "hits", b.Hurt(p.Entity, by, 6), c.want > 0)
		near(t, "damage", float64(20-p.Health), float64(c.want))
	}
	p.pause = 0
	b.SetHealth(p.Entity, 20)
	b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 6)
	near(t, "damage by nobody", float64(20-p.Health), 6)
}

func (b *lab) cow(x, y, z float64) *entity.Entity {
	c := nbt.NewCompound().Put("id", "minecraft:cow").Put("Pos", doubles(geom.Vec3{X: x, Y: y, Z: z}))
	e, err := b.Load(c)
	if err != nil {
		b.t.Fatal(err)
	}
	if err := b.Enter(e, b.level); err != nil {
		b.t.Fatal(err)
	}
	return e
}

func TestFalls(t *testing.T) {
	for _, c := range []struct {
		floor string
		depth float64
		want  float32
	}{
		{"stone", 3, 0}, {"stone", 4, 1}, {"stone", 10, 7}, {"stone", 10.99, 7}, {"hay_block", 13, 2}, {"slime_block", 20, 0},
		{"honey_block", 13, 2}, {"white_bed", 10, 2}, {"water", 20, 0}, {"pointed_dripstone", 10, 19}, {"pointed_dripstone[vertical_direction=down]", 10, 7},
	} {
		b := newLab(t, nil)
		b.blocks.Put(0, 63, 0, c.floor)
		p, _ := b.join("Anna", 0.5, 64+c.depth, 0.5)
		p.Body.OnGround = false
		steps := 20.0
		for i := range int(steps) {
			b.Walk(p, geom.Vec3{X: 0.5, Y: 64 + c.depth*(1-float64(i+1)/steps), Z: 0.5}, false)
		}
		if c.floor == "water" {
			b.Walk(p, geom.Vec3{X: 0.5, Y: 63.5, Z: 0.5}, false)
			b.pass(1)
		}
		b.Walk(p, geom.Vec3{X: 0.5, Y: p.Body.Pos.Y, Z: 0.5}, true)
		if got := 20 - p.Health; got != c.want {
			t.Errorf("%v blocks onto %s cost %v health, want %v", c.depth, c.floor, got, c.want)
		}
		equal(t, "fall distance", p.Fallen, 0)
	}
}

func TestFallsThatDoNotHurt(t *testing.T) {
	fall := func(change func(b *lab, p *Player)) float32 {
		b := newLab(t, nil)
		b.blocks.Put(0, 63, 0, "stone")
		p, _ := b.join("Anna", 0.5, 74, 0.5)
		change(b, p)
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, false)
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, true)
		return p.Health
	}
	equal(t, "plain", fall(func(*lab, *Player) {}), 13)
	equal(t, "creative", fall(func(b *lab, p *Player) { b.SetMode(p, Creative) }), 20)
	equal(t, "rule", fall(func(b *lab, p *Player) { b.rules.off["minecraft:fall_damage"] = true }), 20)
	equal(t, "teleport", fall(func(b *lab, p *Player) {
		b.Walk(p, geom.Vec3{X: 0.5, Y: 66, Z: 0.5}, false)
		b.Teleport(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}}, "PLUGIN")
	}), 20)
	equal(t, "jump on the way", fall(func(b *lab, p *Player) {
		b.Walk(p, geom.Vec3{X: 0.5, Y: 65, Z: 0.5}, false)
		b.Walk(p, geom.Vec3{X: 0.5, Y: 65.5, Z: 0.5}, false)
	}), 20)
	allow := func(answer FlightFall) func(*lab, *Player) {
		return func(_ *lab, p *Player) { p.Abilities.MayFly, p.FlightFall = true, answer }
	}
	equal(t, "may fly", fall(allow(FlightFallUnset)), 20)
	equal(t, "may fly, falls are harmless", fall(allow(FlightFallHarmless)), 20)
	equal(t, "may fly, falls hurt", fall(allow(FlightFallHurts)), 13)
	equal(t, "longer legs", fall(func(b *lab, p *Player) { p.SetBase(b.known.safeFall, 6) }), 16)
}

func TestEffort(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	walk := func(d geom.Vec3, ground bool) float32 {
		p.Food.Exhaustion = 0
		b.Walk(p, plus(p.Body.Pos, d), ground)
		return p.Food.Exhaustion
	}
	near(t, "walking", float64(walk(geom.Vec3{X: 5}, true)), 0)
	near(t, "jumping", float64(walk(geom.Vec3{Y: 0.42}, false)), 0.05)
	walk(geom.Vec3{Y: -0.42}, true)
	b.SetSprinting(p, true)
	near(t, "sprinting", float64(walk(geom.Vec3{X: 3, Z: 4}, true)), 0.5)
	near(t, "sprinting jump", float64(walk(geom.Vec3{Y: 0.42}, false)), 0.2)
	near(t, "speed", p.Value(b.known.speed), 0.13)
	b.SetSprinting(p, false)
	near(t, "speed afterwards", p.Value(b.known.speed), 0.1)
	b.SetMode(p, Creative)
	walk(geom.Vec3{Y: -0.42}, true)
	near(t, "creative", float64(walk(geom.Vec3{Y: 0.42}, false)), 0)
}

func TestHunger(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.SetHealth(p.Entity, 10)
	b.pass(10)
	near(t, "quick healing", float64(p.Health), 10+5.0/6)
	near(t, "its cost", float64(p.Food.Exhaustion), 5)
	b.pass(1)
	near(t, "saturation", float64(p.Food.Saturation), 4)
	near(t, "exhaustion", float64(p.Food.Exhaustion), 1)

	p.Food, p.Health = Food{Level: 18}, 10
	b.pass(80)
	near(t, "slow healing", float64(p.Health), 11)
	b.pass(1)
	equal(t, "food after healing", p.Food.Level, 17)
	b.pass(200)
	near(t, "no healing", float64(p.Health), 11)

	for _, x := range []struct {
		difficulty uint8
		from, to   float32
	}{{easy, 11, 10}, {easy, 10, 10}, {normal, 2, 1}, {normal, 1, 1}, {hard, 2, 1}} {
		b.rules.difficulty = x.difficulty
		p.Food = Food{}
		b.SetHealth(p.Entity, x.from)
		b.pass(80)
		equal(t, "health of the starving", p.Health, x.to)
	}
	b.rules.difficulty = peaceful
	p.Food, p.Age = Food{Level: 5}, 0
	b.SetHealth(p.Entity, 5)
	b.pass(20)
	equal(t, "peaceful food", p.Food.Level, 7)
	equal(t, "peaceful health", p.Health, 6)
	if h, _ := last[*out.Health](c.got); h.Health != 6 || h.Food != 7 {
		t.Errorf("the client knows %+v", h)
	}
	b.Feed(p, 6, 50)
	equal(t, "food after a meal", p.Food.Level, 13)
	equal(t, "saturation is limited", p.Food.Saturation, 13)
}

func TestDeathAndRespawn(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-8, 63, -8, 8, 63, 8, "stone")
	p, c := b.join("Anna", 0.5, 64, 0.5)
	id := p.ID
	p.Inventory.Set(3, b.stack("stone", 20))
	p.Inventory.Set(inventorySlots[Chest], b.stack("iron_chestplate", 1))
	b.SetExperience(p, 9, 3)
	b.SetSneaking(p, true)
	b.pass(1)
	b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 500)
	if !p.Dead() || p.Body.Pose != b.known.crouching { // clients let players fall over by themselves
		t.Fatalf("health %v, pose %d", p.Health, p.Body.Pose)
	}
	items, orbs := b.things()
	if len(items) != 2 || items["minecraft:stone"] != 20 || items["minecraft:iron_chestplate"] != 1 {
		t.Errorf("dropped %v", items)
	}
	equal(t, "points in orbs", orbs, 63)
	equal(t, "items that are left", p.Inventory.Get(3).Count+p.Inventory.Get(inventorySlots[Chest]).Count, 0)
	equal(t, "spot", *p.LastDeath, Spot{"minecraft:overworld", geom.BlockPos{Y: 64}})
	chat, _ := last[*out.SystemChat](b.audience.everyone)
	name, _ := chat.Text.Value.(*nbt.Compound).String("translate")
	equal(t, "message", name, "death.attack.cactus")
	status, _ := last[*out.EntityStatus](c.got)
	equal(t, "status", status.Code, b.known.death)
	equal(t, "hit after death", b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 5), false)

	b.pass(deathLasts - 1)
	equal(t, "body", alive(p.Entity), true)
	b.pass(1)
	equal(t, "body after a while", p.Removed, entity.Killed)
	b.pass(3)

	at, ok := b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 64, Z: 5.5}, Rot: geom.Rot{Yaw: 90}})
	if !ok || at.Pos != p.Body.Pos || !alive(p.Entity) || p.ID != id || b.level.Ents.ByID(id) != p.Entity {
		t.Fatalf("respawned %v at %v as %d", ok, p.Body.Pos, p.ID)
	}
	equal(t, "health", p.Health, 20)
	equal(t, "level", p.XP.Level, 0)
	equal(t, "pose", p.Body.Pose, b.known.standing)
	equal(t, "size", p.Body.Size, entity.Size{Width: 0.6, Height: 1.8})
	equal(t, "sneaking", p.Flag(b.known.flags, flagSneaking), false)
	near(t, "armor", p.Value(b.known.armor), 0)
	equal(t, "next body", p.Next, p.Body)
	if _, ok := b.Respawn(p, at); ok {
		t.Error("a living player respawned")
	}
	b.pass(1)
	if h, _ := last[*out.Health](c.got); h.Health != 20 {
		t.Errorf("the client knows %+v", h)
	}
	equal(t, "players in the level", len(b.rooms[0].players), 1)
}

// things sums up what lies around, by item, and the points in orbs.
func (b *lab) things() (items map[key.Key]int32, points int32) {
	items = map[key.Key]int32{}
	for e := range b.rooms[0].ents.All() {
		switch l := e.Logic.(type) {
		case *Item:
			items[b.data.Items[l.Stack.Item].Key] += l.Stack.Count
		case *Orb:
			points += l.Value * l.Count
		}
	}
	return items, points
}

func TestKeepInventory(t *testing.T) {
	b := newLab(t, nil)
	b.rules.off["keep"] = true
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(3, b.stack("stone", 20))
	b.SetExperience(p, 9, 3)
	b.Kill(p.Entity)
	items, points := b.things()
	equal(t, "drops", len(items)+int(points), 0)
	b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{Y: 64}})
	equal(t, "stones", p.Inventory.Get(3).Count, 20)
	equal(t, "level", p.XP.Level, 9)
}

func TestDeathMessages(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 3.5, 64, 0.5)
	name := func(src Source) (string, int) {
		c := b.deathMessage(p.Entity, &p.Living, src).Value.(*nbt.Compound)
		key, _ := c.String("translate")
		with, _ := c.List("with")
		return key, with.Len()
	}
	check := func(src Source, want string, parts int) {
		t.Helper()
		if key, n := name(src); key != want || n != parts {
			t.Errorf("message %s with %d parts, want %s with %d", key, n, want, parts)
		}
	}
	check(b.Damage(Fall), "death.attack.fall", 1)
	check(b.Damage(inLava), "death.attack.lava", 1)
	check(Source{Type: b.Damage("minecraft:player_attack").Type, By: q.Entity}, "death.attack.player_attack", 2)
	b.Hurt(p.Entity, Source{Type: b.Damage("minecraft:player_attack").Type, By: q.Entity}, 1)
	check(b.Damage(inLava), "death.attack.lava.player", 2)
	named := b.stack("stone", 1)
	named.Patch = &item.Patch{Set: []item.Value{{Type: b.data.ID(components, "minecraft:custom_name"), Data: "Rock"}}}
	q.Inventory.Set(0, named)
	b.pass(1)
	check(Source{Type: b.Damage("minecraft:player_attack").Type, By: q.Entity}, "death.attack.player_attack.item", 3)
	q.Inventory.Set(0, item.Stack{})
	b.pass(1)
	check(b.Damage(anything), "death.attack.player_attack", 2) // a plugin ends the life after a fight
	b.Leave(q)
	check(b.Damage(anything), "death.attack.generic", 1)
	b.env.Title = func(e *entity.Entity, name text.Text) text.Text { return text.Plain("[Red]") }
	c := b.deathMessage(p.Entity, &p.Living, b.Damage(Fall)).Value.(*nbt.Compound)
	if with, _ := c.List("with"); !strings.Contains(nbt.Format(with), "[Red]") {
		t.Errorf("the message leaves the team out: %s", nbt.Format(c))
	}
	b.env.Title = func(_ *entity.Entity, name text.Text) text.Text {
		return text.Text{Value: nbt.NewCompound().Put("text", "[Red] ").Put("extra", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("text", name.Value)))}
	}
	if shown := nbt.Format(b.Titled(p.Entity).Value); strings.Count(shown, "click_event") != 1 || strings.Count(shown, "insertion") != 1 {
		t.Errorf("a name with a team says again inside what it does: %s", shown)
	}
}

func TestModes(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	if !b.SetMode(p, Creative) || b.SetMode(p, Creative) || b.SetMode(p, 9) {
		t.Error("wrong answers for creative")
	}
	abilities, _ := last[*out.Abilities](c.got)
	equal(t, "creative abilities", abilities.Flags, uint8(1|4|8))
	near(t, "reach", p.Value(b.known.blockReach), 5)
	if e, _ := last[*out.Event](c.got); e.Code != 3 || e.Value != 1 {
		t.Errorf("event %+v", e)
	}
	equal(t, "hits in creative", b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 5), false)
	equal(t, "hits by the void", b.Hurt(p.Entity, b.Damage(belowWorld), 5), true)
	equal(t, "flying", b.SetFlying(p, true), true)
	b.SetMode(p, Spectator)
	abilities, _ = last[*out.Abilities](c.got)
	equal(t, "spectator abilities", abilities.Flags, uint8(1|2|4))
	equal(t, "invisible", p.Flag(b.known.flags, flagInvisible), true)
	near(t, "reach", p.Value(b.known.blockReach), 4.5)
	b.SetMode(p, Survival)
	abilities, _ = last[*out.Abilities](c.got)
	equal(t, "survival abilities", abilities.Flags, 0)
	equal(t, "previous", p.Previous, Spectator)
	n := len(c.got)
	equal(t, "flying in survival", b.SetFlying(p, true), false)
	equal(t, "the client is corrected", len(c.got), n+1)
}

// reasons writes down why modes change.
type reasons struct {
	Quiet
	heard  []ModeCause
	refuse bool
}

func (r *reasons) ModeChanging(p *Player, to Mode) bool {
	r.heard = append(r.heard, p.ModeWhy)
	return !r.refuse
}

func TestReasonsOfModes(t *testing.T) {
	r := &reasons{}
	b := newLab(t, func(e *Env) { e.Listener = r })
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetMode(p, Creative)
	b.SetModeFor(p, Adventure, ModeByCommand)
	b.SetModeFor(p, Adventure, ModeByKeys)
	r.refuse = true
	equal(t, "refused", b.SetModeFor(p, Spectator, ModeByDeath), false)
	if want := []ModeCause{ModeUnexplained, ModeByCommand, ModeByDeath}; !slices.Equal(r.heard, want) {
		t.Errorf("heard %v instead of %v", r.heard, want)
	}
	if p.ModeWhy != ModeUnexplained || p.Mode != Adventure || p.Previous != Creative {
		t.Errorf("mode %d after %d, because of %d", p.Mode, p.Previous, p.ModeWhy)
	}
}

func TestForcedModeBeforeJoining(t *testing.T) {
	r := &reasons{}
	b := newLab(t, func(e *Env) { e.Listener = r })
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.SetMode(p, Creative)
	b.SetMode(p, Spectator)
	told, listed := len(c.got), len(b.audience.everyone)
	r.refuse, r.heard = true, nil
	equal(t, "refused", b.ForceMode(p, Survival), false)
	r.refuse = false
	equal(t, "forced", b.ForceMode(p, Survival), true)
	equal(t, "forced again", b.ForceMode(p, Survival), false)
	if want := []ModeCause{ModeByDefault, ModeByDefault}; !slices.Equal(r.heard, want) {
		t.Errorf("heard %v instead of %v", r.heard, want)
	}
	if p.Mode != Survival || p.Previous != Creative || p.Abilities.MayFly || p.Abilities.Flying || p.Flag(b.known.flags, flagInvisible) {
		t.Errorf("mode %d after %d with %+v", p.Mode, p.Previous, p.Abilities)
	}
	equal(t, "messages", len(c.got)+len(b.audience.everyone), told+listed)
}

func TestPoses(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-4, 63, -4, 12, 63, 4, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	pose := func() uint8 { b.pass(1); return p.Body.Pose }
	equal(t, "standing", pose(), b.known.standing)
	b.SetSneaking(p, true)
	equal(t, "sneaking", pose(), b.known.crouching)
	equal(t, "height", p.Body.Size.Height, 1.5)
	b.blocks.Put(0, 65, 0, "oak_slab")
	b.blocks.Put(0, 66, 0, "stone")
	b.SetSneaking(p, false)
	b.blocks.Put(0, 65, 0, "air")
	b.blocks.Put(0, 65, 0, "air")
	equal(t, "room for all", pose(), b.known.standing)
	b.blocks.Put(0, 65, 0, "stone")
	equal(t, "one block", pose(), b.known.swimming)
	b.blocks.Put(0, 65, 0, "air")
	b.blocks.Fill(-4, 64, -4, 12, 66, 4, "water")
	b.SetSprinting(p, true)
	equal(t, "swimming needs a tick in water", pose(), b.known.swimming)
	b.SetSprinting(p, false)
	equal(t, "standing in water", pose(), b.known.standing)
}

func TestDrowning(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-2, 63, -2, 2, 68, 2, "water")
	p, c := b.join("Anna", 0.5, 64, 0.5)
	p.Food.Level, p.Food.Saturation = 10, 0
	b.pass(319)
	equal(t, "health", p.Health, 20)
	equal(t, "air", p.Meta[b.known.air], any(int32(-19)))
	b.pass(1)
	equal(t, "health without air", p.Health, 18)
	equal(t, "status", count[*out.EntityStatus](c.got), 1)
	b.pass(20)
	equal(t, "health a second later", p.Health, 16)
	b.blocks.Fill(-2, 63, -2, 2, 68, 2, "air")
	b.pass(10)
	equal(t, "air comes back", p.Air, 40-20+20-20+20)
}

func TestHarmfulPlaces(t *testing.T) {
	for _, c := range []struct {
		name  string
		build func(b *lab)
		ticks int
		want  float32
	}{
		{"inside of stone", func(b *lab) { b.blocks.Fill(0, 64, 0, 0, 66, 0, "stone") }, 1, 1},
		{"inside of glass", func(b *lab) { b.blocks.Fill(0, 64, 0, 0, 66, 0, "glass") }, 5, 0},
		{"on magma", func(b *lab) { b.blocks.Put(0, 63, 0, "magma_block") }, 1, 1},
		{"next to a cactus", func(b *lab) { b.blocks.Put(1, 64, 0, "cactus") }, 1, 0},
		{"at a cactus", func(b *lab) { b.blocks.Put(0, 64, 0, "cactus") }, 1, 1},
		{"in lava", func(b *lab) { b.blocks.Put(0, 64, 0, "lava") }, 1, 4},
		{"in fire", func(b *lab) { b.blocks.Put(0, 64, 0, "fire") }, 1, 1},
	} {
		b := newLab(t, nil)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		c.build(b)
		b.pass(c.ticks)
		if got := 20 - p.Health; got != c.want {
			t.Errorf("%s: lost %v health, want %v", c.name, got, c.want)
		}
	}
}

func TestVoid(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, -129, 0.5)
	b.SetMode(p, Creative)
	b.pass(1)
	equal(t, "health", p.Health, 16)
}

func TestBurning(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Food.Level = 10
	b.Ignite(p.Entity, 60)
	b.pass(1)
	equal(t, "in flames", p.Flag(b.known.flags, flagBurning), true)
	equal(t, "health", p.Health, 19)
	b.pass(59)
	equal(t, "health afterwards", p.Health, 17)
	equal(t, "flames", p.Flag(b.known.flags, flagBurning), false)
	b.Ignite(p.Entity, 200)
	b.blocks.Fill(0, 64, 0, 0, 65, 0, "water")
	b.pass(1)
	if p.Fire > 0 {
		t.Error("water does not put out the fire")
	}
}

func TestSavedPlayer(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 12.5, 70, -3.25)
	p.Inventory.Set(4, b.stack("stone", 11))
	p.Inventory.Set(inventorySlots[Head], b.stack("egg", 1))
	p.Inventory.Set(inventorySlots[OffHand], b.stack("egg", 7))
	p.Held = 4
	b.SetExperience(p, 7, 5)
	p.XP.Seed = -5
	p.Food = Food{Level: 13, Saturation: 2.5, Exhaustion: 1.5, timer: 4}
	b.SetMode(p, Creative)
	b.SetMode(p, Adventure)
	p.SetBase(b.known.maxHealth, 30)
	p.Modify(b.known.speed, out.Modifier{Key: "test:fast", Amount: 0.5, Op: addBase}, false)
	b.SetSprinting(p, true)
	p.SetFlag(b.known.flags, flagGliding, true)
	b.SetHealth(p.Entity, 27)
	b.Look(p.Entity, geom.Rot{Yaw: 45, Pitch: -10})
	p.LastDeath = &Spot{"minecraft:the_nether", geom.BlockPos{X: 1, Y: 2, Z: 3}}
	p.Home = &Home{Spot{"minecraft:overworld", geom.BlockPos{X: 9, Y: 8, Z: 7}}, geom.Rot{Yaw: 30}, true}
	p.Tags = []string{"builder"}
	p.data = nbt.NewCompound().Put("warden_spawn_tracker", nbt.NewCompound().Put("warning_level", int32(2)))
	saved := b.SavePlayer(p)

	q := b.NewPlayer(p.UUID, "Anna", &testInventory{s: b.Entities}, Survival)
	at := b.LoadPlayer(q, saved)
	if at.Level != b.level || at.Pos != p.Body.Pos || at.Rot != p.Body.Rot {
		t.Errorf("place %+v", at)
	}
	if again := b.SavePlayer(q); !nbt.Equal(saved, again) {
		t.Errorf("saved\n%s\nbefore joining\n%s", nbt.Format(saved), nbt.Format(again))
	}
	b.Leave(q)
	b.Leave(p)
	b.Join(q, at)
	if again := b.SavePlayer(q); !nbt.Equal(saved, again) {
		t.Errorf("saved\n%s\nthen\n%s", nbt.Format(saved), nbt.Format(again))
	}
	equal(t, "stones", q.Inventory.Get(4), b.stack("stone", 11))
	equal(t, "off hand", q.Inventory.Get(inventorySlots[OffHand]), b.stack("egg", 7))
	equal(t, "health", q.Health, 27)
	equal(t, "gliding", q.Flag(b.known.flags, flagGliding), true)
	near(t, "speed", q.Value(b.known.speed), 0.15)
	equal(t, "modes", [2]Mode{q.Mode, q.Previous}, [2]Mode{Adventure, Creative})
	equal(t, "home", *q.Home, *p.Home)
	worn, _ := saved.Compound("equipment")
	if main, _ := saved.List("Inventory"); main.Len() != 1 || worn.Len() != 2 {
		t.Errorf("%d items and %d worn ones", main.Len(), worn.Len())
	}
}

func TestNewPlayersGetTheSameOffers(t *testing.T) {
	b := newLab(t, nil)
	visit := func(saved *nbt.Compound) (seed int32, left *nbt.Compound) {
		p := b.NewPlayer(b.newUUID(), "Anna", &testInventory{s: b.Entities}, Survival)
		if saved != nil {
			b.LoadPlayer(p, saved)
		}
		return p.XP.Seed, b.SavePlayer(p)
	}
	first, saved := visit(nil)
	second, saved := visit(saved)
	third, _ := visit(saved)
	equal(t, "seed of the first visit", first, int32(0))
	equal(t, "a seed of its own in the second visit", second != 0, true)
	equal(t, "seed of the third visit", third, second)
}

func TestBrokenPlayerFiles(t *testing.T) {
	b := newLab(t, nil)
	for _, c := range []*nbt.Compound{
		nbt.NewCompound(),
		nbt.NewCompound().Put("Pos", nbt.NewList(nbt.Double, math.NaN(), 1.0, 2.0)).Put("Rotation", nbt.NewList(nbt.Float, float32(math.Inf(1)), float32(0))),
		nbt.NewCompound().Put("SelectedItemSlot", int32(-7)).Put("playerGameType", int32(99)).Put("Health", "full").Put("XpLevel", int32(-5)).
			Put("attributes", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "test:unknown"), nbt.NewCompound().Put("id", "max_health").Put("base", math.NaN()))).
			Put("respawn", nbt.NewCompound().Put("dimension", "x").Put("pos", []int32{1})).Put("equipment", nbt.NewCompound().Put("head", nbt.NewCompound().Put("id", "nothing"))),
	} {
		p := b.NewPlayer(b.newUUID(), "Anna", &testInventory{s: b.Entities}, Survival)
		at := b.LoadPlayer(p, c)
		if at.Level != nil {
			t.Errorf("found a level in %s", nbt.Format(c))
		}
		at.Level = b.level
		b.Join(p, at)
		b.pass(3)
		b.SavePlayer(p)
		b.Leave(p)
	}
}

// TestImpossibleNumbersOfPlayers: a client that got them would show nonsense or give up.
func TestImpossibleNumbersOfPlayers(t *testing.T) {
	b := newLab(t, nil)
	p := b.NewPlayer(b.newUUID(), "Anna", &testInventory{s: b.Entities}, Survival)
	usual := *p
	health := p.Attributes.Value(b.known.maxHealth)
	bad := nbt.NewCompound().Put("id", "max_health").Put("base", math.Inf(1)).Put("modifiers", nbt.NewList(nbt.CompoundKind, nbt.NewCompound().Put("id", "a:b").Put("amount", math.Inf(-1)).Put("operation", "add_value")))
	b.LoadPlayer(p, nbt.NewCompound().Put("foodLevel", int32(math.MinInt32)).Put("foodSaturationLevel", math.Inf(1)).
		Put("abilities", nbt.NewCompound().Put("flySpeed", float32(math.Inf(1))).Put("walkSpeed", 1e300)).Put("attributes", nbt.NewList(nbt.CompoundKind, bad)))
	equal(t, "food", p.Food.Level, 0)
	equal(t, "saturation", p.Food.Saturation, usual.Food.Saturation)
	equal(t, "speeds", [2]float32{p.Abilities.FlySpeed, p.Abilities.WalkSpeed}, [2]float32{usual.Abilities.FlySpeed, usual.Abilities.WalkSpeed})
	equal(t, "health", p.Attributes.Value(b.known.maxHealth), health)
}

func TestExperienceLevels(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	for _, c := range []struct{ points, level int32 }{{7, 1}, {160, 10}, {315, 15}, {550, 20}, {1395, 30}, {2920, 40}} {
		p.XP = Experience{}
		b.AddExperience(p, c.points)
		near(t, "level", float64(p.XP.Level)+float64(p.XP.Progress), float64(c.level))
	}
	b.AddExperience(p, -2920+7+4)
	near(t, "level after paying", float64(p.XP.Level)+float64(p.XP.Progress), 1+4.0/9)
	b.AddExperience(p, -100)
	equal(t, "nothing left", p.XP.Level, 0)
	equal(t, "progress", p.XP.Progress, 0)
	p.Age = 200
	b.AddLevels(p, 5)
	b.AddLevels(p, 5)
	equal(t, "sounds", count[*out.Sound](b.audience.near), 1)
	b.AddLevels(p, math.MaxInt32)
	b.AddLevels(p, math.MaxInt32)
	b.AddExperience(p, math.MaxInt32)
	b.AddExperience(p, math.MinInt32)
	b.SetExperience(p, 12, 10)
	equal(t, "points", p.XP.Points(), 10)
}

func TestAttributes(t *testing.T) {
	d := newLab(t, nil)
	p, _ := d.join("Anna", 0.5, 64, 0.5)
	a, id := &p.Attributes, d.known.maxHealth
	a.Modify(id, out.Modifier{Key: "a", Amount: 10, Op: addValue}, false)
	a.Modify(id, out.Modifier{Key: "b", Amount: 0.5, Op: addBase}, false)
	a.Modify(id, out.Modifier{Key: "c", Amount: 0.1, Op: addTotal}, false)
	a.Modify(id, out.Modifier{Key: "d", Amount: 0.1, Op: addTotal}, false)
	near(t, "value", a.Value(id), 30*1.5*1.1*1.1)
	a.Modify(id, out.Modifier{Key: "a", Amount: 0, Op: addValue}, false)
	near(t, "changed", a.Value(id), 20*1.5*1.1*1.1)
	a.Unmodify(id, "b")
	a.Unmodify(id, "none")
	near(t, "removed", a.Value(id), 20*1.1*1.1)
	a.SetBase(id, 1e9)
	near(t, "limit", a.Value(id), 1024)
	a.SetBase(id, math.NaN())
	near(t, "nonsense", a.Value(id), 1)
	a.SetBase(d.known.steadiness, 1)
	news := a.news(false)
	if len(news) != 1 || news[0].ID != id || len(news[0].Modifiers) != 3 {
		t.Errorf("news %+v", news)
	}
	equal(t, "more news", len(a.news(false)), 0)
	equal(t, "everything", len(a.news(true)), 1)
}

func TestAttributeReports(t *testing.T) {
	d := newLab(t, nil)
	p, _ := d.join("Anna", 0.5, 64, 0.5)
	a, id := &p.Attributes, d.known.maxHealth
	var changes int
	var value float64
	a.WatchAttributes(func() {
		changes++
		value = a.Value(id)
	})
	equal(t, "initial", changes, 1)
	a.SetBase(id, 16)
	a.SetBase(id, 16)
	equal(t, "base", changes, 2)
	m := out.Modifier{Key: "a", Amount: 2, Op: addValue}
	a.Modify(id, m, true)
	a.Modify(id, m, true)
	equal(t, "added", changes, 3)
	near(t, "after adding", value, 18)
	m.Amount = 3
	a.Modify(id, m, true)
	equal(t, "replaced", changes, 4)
	a.Unmodify(id, m.Key)
	a.Unmodify(id, m.Key)
	equal(t, "removed", changes, 5)
	a.modify(modifier{Modifier: m, id: id, worn: 1})
	a.strip(0)
	equal(t, "equipment", changes, 7)
	near(t, "after removing", value, 16)
	a.Modify(id, m, false)
	a.unmodifyAll()
	equal(t, "reset", changes, 9)
	for index := range a.data.Attributes {
		extra := registry.ID(index)
		if !a.Has(extra) {
			a.Register(extra)
			a.Register(extra)
			break
		}
	}
	equal(t, "registered once", changes, 10)
	a.WatchAttributes(nil)
	a.SetBase(id, 20)
	equal(t, "detached", changes, 10)
}

func TestWaterEndsFalls(t *testing.T) {
	for _, c := range []struct {
		name  string
		block string
		last  float64 // step into the block
		want  float32
	}{{"water", "water", 1.4, 20}, {"water from above", "water", 3.5, 20}, {"cobweb", "cobweb", 1.4, 20}, {"air", "air", 1.4, 0}} {
		b := newLab(t, nil)
		floor(b)
		b.blocks.Put(0, 64, 0, c.block)
		p, _ := b.join("Anna", 0.5, 64+c.last+28, 0.5)
		for i := range 20 {
			b.Walk(p, geom.Vec3{X: 0.5, Y: 64 + c.last + 1.4*float64(19-i), Z: 0.5}, false)
			b.pass(1)
		}
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, true)
		equal(t, "health after a fall into "+c.name, p.Health, c.want)
	}
}

func TestLaddersEndFalls(t *testing.T) {
	for x, want := range map[float64]float32{0.5: 20, 1.2: 0} {
		b := newLab(t, nil)
		floor(b)
		b.blocks.Fill(0, 64, 0, 0, 66, 0, "ladder")
		p, _ := b.join("Anna", x, 94, 0.5)
		b.Walk(p, geom.Vec3{X: x, Y: 65, Z: 0.5}, false)
		b.Walk(p, geom.Vec3{X: x, Y: 64, Z: 0.5}, true)
		equal(t, "health", p.Health, want)
	}
}

func TestWingsWearOff(t *testing.T) {
	b := newPackLab(t, "1.21.11", &testSky{})
	p, _ := b.join("Anna", 0.5, 100, 0.5)
	wings := b.stack("elytra", 1)
	p.Inventory.Set(inventorySlots[Chest], wings)
	p.wear(b.Entities)
	flies := func() bool {
		p.Body.OnGround, p.Next.OnGround = false, false
		return b.SetGliding(p, true)
	}
	equal(t, "gliding", flies(), true)
	fly := func(way geom.Vec3) {
		b.Walk(p, plus(p.Body.Pos, way), false)
		b.pass(1)
	}
	for range 61 {
		fly(geom.Vec3{X: 0.1})
	}
	equal(t, "wear after three seconds", b.env.Items.Damage(p.Inventory.Get(inventorySlots[Chest])), int32(3))
	b.blocks.Fill(12, 90, -3, 12, 110, 3, "stone")
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 5.5, Y: 100, Z: 0.5}})
	fly(geom.Vec3{X: 1.5, Y: -0.1})
	fly(geom.Vec3{X: 1.5, Y: -0.1})
	fly(geom.Vec3{X: 0.2, Y: -0.1})
	equal(t, "health after a stop in the air", p.Health, float32(20))
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 8.5, Y: 100, Z: 0.5}})
	fly(geom.Vec3{X: 1.5, Y: -0.1})
	fly(geom.Vec3{X: 1.7, Y: -0.1})
	fly(geom.Vec3{Y: -0.1})
	near(t, "health after a crash", float64(p.Health), 20-(1.7*10-3))
	b.pass(1)
	last := b.env.Items.WithDamage(wings, b.env.Items.MaxDamage(wings)-1)
	p.Inventory.Set(inventorySlots[Chest], last)
	b.pass(2)
	equal(t, "gliding with broken wings", p.Flag(b.known.flags, flagGliding), false)
	equal(t, "begins to", flies(), false)
}

func TestGliding(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-100, 63, -4, 100, 63, 4, "stone")
	fly := func(steps int, drop float64) *Player {
		p, _ := b.join("Anna", -90, 64+float64(steps)*drop, 0.5)
		p.Body.OnGround, p.Next.OnGround = false, false
		p.MetaDirt = 0
		equal(t, "gliding without wings", b.SetGliding(p, true), false)
		equal(t, "the client is told", p.MetaDirt, 1<<b.known.flags)
		p.Inventory.Set(inventorySlots[Chest], b.stack("elytra", 1))
		b.pass(1)
		equal(t, "gliding", b.SetGliding(p, true), true)
		for i := range steps {
			b.Walk(p, geom.Vec3{X: -90 + float64(i)*0.5, Y: 64 + float64(steps-i-1)*drop, Z: 0.5}, i == steps-1)
			b.pass(1)
		}
		return p
	}
	p := fly(250, 0.4)
	equal(t, "health after a gentle landing", p.Health, 20)
	equal(t, "gliding on the ground", p.Flag(b.known.flags, flagGliding), false)
	equal(t, "pose", p.Body.Pose, b.known.standing)
	equal(t, "health after a dive", fly(20, 1.5).Health, 0)
}

func TestCatchingFire(t *testing.T) {
	b := newLab(t, nil)
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.pass(1)
	b.blocks.Put(0, 64, 0, "fire")
	n := 0
	for ; p.Fire <= 0 && n < 100; n++ {
		b.SetHealth(p.Entity, 20)
		b.pass(1)
	}
	equal(t, "ticks until it burns", n, playerFirePause)
}

type heatproof struct{ Quiet }

func (heatproof) Burning(*entity.Entity, *int32, Spark) bool { return false }

func TestListenersPreventFire(t *testing.T) {
	b := newLab(t, func(e *Env) { e.Listener = heatproof{} })
	floor(b)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.blocks.Put(0, 64, 0, "fire")
	for range 60 {
		b.SetHealth(p.Entity, 20)
		b.pass(1)
		if p.Fire > 0 {
			t.Fatalf("burns for %d ticks", p.Fire)
		}
	}
}

func TestAfterDeath(t *testing.T) {
	b := newLab(t, nil)
	b.rules.off["keep"] = true
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.SetMode(p, Creative)
	p.data = nbt.NewCompound().Put("active_effects", nbt.NewList(nbt.CompoundKind)).Put("test:plugin", "kept")
	p.Food = Food{Exhaustion: 3}
	b.SetExperience(p, 9, 3)
	p.SetBase(b.known.maxHealth, 10)
	p.Modify(b.known.maxHealth, out.Modifier{Key: "test:more", Amount: 20, Op: addValue}, false)
	b.Kill(p.Entity)
	at := p.Body.Pos
	equal(t, "the dead walk", b.Walk(p, geom.Vec3{X: 9, Y: 64, Z: 9}, true), false)
	equal(t, "place of the dead", p.Body.Pos, at)
	b.Respawn(p, Place{Level: b.level, Pos: geom.Vec3{Y: 64}})
	equal(t, "food", p.Food, fed)
	equal(t, "level", p.XP.Level, 9)
	equal(t, "health", p.Health, 10)
	near(t, "reach", p.Value(b.known.blockReach), 5)
	saved := b.SavePlayer(p)
	if _, ok := saved.Get("active_effects"); ok {
		t.Error("effects outlast death")
	}
	if kept, _ := saved.String("test:plugin"); kept != "kept" {
		t.Error("unknown data is lost")
	}
}

type reviving struct {
	Quiet
	b *lab
	p *Player
}

func (r *reviving) Dying(*entity.Entity, *Death) bool {
	r.b.Respawn(r.p, Place{Level: r.b.level, Pos: geom.Vec3{X: 50, Y: 64, Z: 50}})
	return true
}

func TestRespawnWhileDying(t *testing.T) {
	r := &reviving{}
	b := newLab(t, func(e *Env) { e.Listener = r })
	p, c := b.join("Anna", 0.5, 64, 0.5)
	r.b, r.p = b, p
	p.Inventory.Set(0, b.stack("stone", 5))
	b.Hurt(p.Entity, b.Damage(cactus), 100)
	dropped := 0
	for e := range b.rooms[0].ents.All() {
		if _, ok := e.Logic.(*Item); ok {
			dropped++
			near(t, "x of the drops", e.Body.Pos.X, 0.5)
		}
	}
	equal(t, "drops", dropped, 1)
	equal(t, "pose", p.Body.Pose, b.known.standing)
	equal(t, "death of the living", count[*out.EntityStatus](c.got), 0)
	equal(t, "last death", *p.LastDeath, Spot{"minecraft:overworld", geom.BlockPos{Y: 64}})
}

type sending struct {
	Quiet
	b  *lab
	to Place
}

func (s *sending) Hurting(e *entity.Entity, _ *Hit) bool {
	s.b.Teleport(e, s.to, "PLUGIN")
	return true
}

func TestLevelChangesDuringATick(t *testing.T) {
	s := &sending{}
	b := newLab(t, func(e *Env) { e.Listener = s })
	nether := b.addLevel("minecraft:the_nether", 1)
	s.b, s.to = b, Place{Level: nether, Pos: geom.Vec3{X: 20, Y: 64, Z: 20}}
	b.blocks.Put(0, 64, 0, "cactus")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	e := b.drop("stone", 3, 20, 64, 20)
	b.tickPlayers(&tick.Tick{})
	equal(t, "level", b.Level(p.Entity), nether)
	equal(t, "item of the old level", alive(e), true)
	equal(t, "stones", p.Inventory.Get(0), item.Stack{})
}

func TestStrangeNumbers(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	nan := float32(math.NaN())
	b.SetHealth(p.Entity, nan)
	equal(t, "health", p.Health, 20)
	p.SetBase(b.known.maxAbsorption, 4)
	b.SetAbsorption(p.Entity, nan)
	equal(t, "absorption", p.Absorption, 0)
	p.Inventory.Set(inventorySlots[Feet], b.stack("leather_boots", 1))
	b.pass(1)
	b.Hurt(p.Entity, b.Damage("minecraft:mob_attack"), 1e30)
	equal(t, "dead", p.Dead(), true)
	b.SetExperience(p, 0, 50)
	near(t, "progress", float64(p.XP.Progress), 6.0/7)

	q := b.NewPlayer(b.newUUID(), "Bela", &testInventory{s: b.Entities}, Survival)
	b.LoadPlayer(q, nbt.NewCompound().Put("Health", nan).Put("AbsorptionAmount", nan).Put("foodSaturationLevel", nan).Put("foodExhaustionLevel", nan).
		Put("fall_distance", math.NaN()).Put("XpP", float32(1e30)).Put("XpLevel", int32(-5)))
	equal(t, "loaded health", q.Health, 20)
	equal(t, "loaded absorption", q.Absorption, 0)
	equal(t, "loaded food", q.Food, fed)
	equal(t, "loaded fall", q.Fallen, 0)
	b.Join(q, Place{Level: b.level})
	b.AddExperience(q, 1)
	if x := q.XP; x.Level != 1 || !(x.Progress >= 0 && x.Progress < 1) {
		t.Errorf("experience %+v", x)
	}
}

func TestSavedPlayerEquipment(t *testing.T) {
	b := newLab(t, nil)
	p := b.NewPlayer(b.newUUID(), "Anna", &testInventory{s: b.Entities}, Survival)
	body, saddle := b.stack("stone", 2), b.stack("egg", 1)
	if inventorySlots[BodyArmor] != 41 || inventorySlots[Saddle] != 42 {
		t.Fatalf("player equipment slots %v", inventorySlots)
	}
	p.Inventory.Set(41, body)
	p.Inventory.Set(42, saddle)
	data := b.SavePlayer(p)
	worn, _ := data.Compound("equipment")
	for _, place := range []string{"body", "saddle"} {
		if _, ok := worn.Compound(place); !ok {
			t.Fatalf("missing %s in equipment %s", place, nbt.Format(worn))
		}
	}
	q := b.NewPlayer(p.UUID, "Anna", &testInventory{s: b.Entities}, Survival)
	b.LoadPlayer(q, data)
	equal(t, "body", q.Inventory.Get(41), body)
	equal(t, "saddle", q.Inventory.Get(42), saddle)
	equal(t, "off hand", q.Inventory.Get(40), item.Stack{})
	q.Inventory.Set(42, item.Stack{})
	after, _ := b.SavePlayer(q).Compound("equipment")
	if _, ok := after.Compound("saddle"); ok {
		t.Error("the old saddle came back")
	}
}

func TestSavedPlacesWithoutASlot(t *testing.T) {
	b := newLab(t, nil)
	p := b.NewPlayer(b.newUUID(), "Anna", &testInventory{s: b.Entities}, Survival)
	mainhand := nbt.NewCompound().Put("id", "minecraft:egg").Put("count", int32(1))
	b.LoadPlayer(p, nbt.NewCompound().Put("equipment", nbt.NewCompound().Put("mainhand", mainhand).Put("head", mainhand)))
	worn, _ := b.SavePlayer(p).Compound("equipment")
	if _, ok := worn.Compound("mainhand"); !ok || worn.Len() != 2 {
		t.Errorf("equipment %s", nbt.Format(worn))
	}
}

// keepingInventory writes back what it could not read.
type keepingInventory struct {
	testInventory
	unread []*nbt.Compound
}

func (v *keepingInventory) Read(l *nbt.List) {
	v.testInventory.Read(l)
	for c := range compounds(l) {
		if _, err := v.s.env.Items.Decode(c); err != nil {
			v.unread = append(v.unread, c)
		}
	}
}

func (v *keepingInventory) Write() *nbt.List {
	l := v.testInventory.Write()
	for _, c := range v.unread {
		l.Append(c)
	}
	return l
}

func TestUnreadItemsKeepNothingOut(t *testing.T) {
	b := newLab(t, nil)
	load := func(c *nbt.Compound) *Player {
		p := b.NewPlayer(b.newUUID(), "Anna", &keepingInventory{testInventory: testInventory{s: b.Entities}}, Survival)
		b.LoadPlayer(p, c)
		return p
	}
	strange := nbt.NewCompound().Put("id", "test:crown").Put("count", int32(1))
	p := load(nbt.NewCompound().Put("equipment", nbt.NewCompound().Put("head", strange)))
	p.Inventory.Set(inventorySlots[Head], b.stack("egg", 1))
	for range 3 {
		p = load(b.SavePlayer(p))
	}
	equal(t, "head", p.Inventory.Get(inventorySlots[Head]), b.stack("egg", 1))
	equal(t, "unread items", len(p.Inventory.(*keepingInventory).unread), 1)
}

func TestRemovalIntents(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.commitRemoval(nil, b.level, &tick.Intent{Entity: p.ID, State: registry.State(entity.Discarded)})
	equal(t, "reason", p.Removed, entity.Discarded)
	equal(t, "players of the level", len(b.rooms[0].players), 0)
}

// TestStrikes looks at a player that another one hits: its client has to hear of the whole push at once.
func TestStrikes(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bela", 2.5, 64, 0.5)
	strike := func(ground bool, went float64) geom.Vec3 {
		p.pause, q.swung, c.got = 0, 100, nil
		p.Body.Vel, p.Body.OnGround, p.went.Y = geom.Vec3{}, ground, went
		equal(t, "hits", b.Attack(q, p.Entity), true)
		v, ok := last[*out.EntityVelocity](c.got)
		if !ok {
			t.Fatal("no push")
		}
		return v.Vel
	}
	v := strike(true, 0)
	near(t, "x", v.X, -0.4)
	near(t, "y", v.Y, 0.4-0.0784/2)
	tilt, _ := last[*out.HurtTilt](c.got)
	near(t, "tilt", float64(tilt.Yaw), float64(-p.Body.Rot.Yaw))
	for _, went := range []float64{0.42, 0.2481, 0.0831, -0.0784, -0.5169} { // the official 1.21.11 and 26.4.1 throw nobody up or down who is in the air
		near(t, "y in the air", strike(false, went).Y, went)
	}
	b.SetSprinting(q, true)
	if v := strike(true, 0); v.X > -0.19 || v.Z != 0.5 || count[*out.EntityVelocity](c.got) != 1 {
		t.Errorf("a runner pushes by %v in %d steps", v, count[*out.EntityVelocity](c.got))
	}
}

// TestTilts looks at the camera of a hurt player, which the official server tilts for what throws back, from wherever it comes.
func TestTilts(t *testing.T) {
	b := newMeadow(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	p.Body.Rot.Yaw = 90
	for _, x := range []struct {
		kind  key.Key
		at    *geom.Vec3
		tilts bool
		yaw   float64
	}{
		{"minecraft:player_attack", nil, true, -90}, {"minecraft:player_attack", &geom.Vec3{X: 0.5, Y: 64, Z: 3.5}, true, 0}, {"minecraft:cactus", nil, false, 0},
		{"minecraft:cactus", &geom.Vec3{X: 0.5, Y: 64, Z: 3.5}, false, 0},
	} {
		p.pause, c.got = 0, nil
		src := b.Damage(x.kind)
		src.At = x.at
		b.Hurt(p.Entity, src, 1)
		if tilt, ok := last[*out.HurtTilt](c.got); ok != x.tilts || ok && math.Abs(float64(tilt.Yaw)-x.yaw) > 1e-4 {
			t.Errorf("%+v: got %+v", x, tilt)
		} else if ok {
			equal(t, "what plugins hear", p.HurtFrom, tilt.Yaw)
		}
		equal(t, "hurts", count[*out.Hurt](c.got), 1)
	}
}

func TestLastWords(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	b.Hurt(p.Entity, b.Damage("minecraft:fall"), 100)
	m, ok := last[*out.Dying](c.got)
	told, _ := last[*out.SystemChat](b.audience.everyone)
	if !ok || m.ID != int32(p.ID) || m.Message.Value == nil || !reflect.DeepEqual(m.Message, told.Text) {
		t.Errorf("the screen says %+v, everybody hears %+v", m, told)
	}
}

func TestCombatMessages(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 64, 0.5)
	q, _ := b.join("Bert", 1.5, 64, 0.5)
	hurt := func(by *entity.Entity) {
		t.Helper()
		src := b.Damage("minecraft:generic")
		src.By = by
		p.Health, p.pause = 20, 0
		if !b.Hurt(p.Entity, src, 1) {
			t.Fatal("nothing has happened")
		}
	}
	told := func(what string, begins, ends int, ticks int32) {
		t.Helper()
		last, _ := last[*out.CombatEnds](c.got)
		if count[*out.CombatBegins](c.got) != begins || count[*out.CombatEnds](c.got) != ends || ends > 0 && last.Ticks != ticks {
			t.Errorf("%s: %d beginnings, %d ends and %+v", what, count[*out.CombatBegins](c.got), count[*out.CombatEnds](c.got), last)
		}
	}
	hurt(nil)
	told("an accident", 0, 0, 0)
	b.pass(int(combatCheck - p.Age%combatCheck))
	hurt(q.Entity)
	b.pass(200)
	hurt(q.Entity)
	b.pass(200)
	hurt(nil)
	b.pass(combatPause)
	told("a fight", 1, 0, 0)
	b.pass(combatCheck)
	told("the end of a fight", 1, 1, 400+combatPause+combatCheck)
	hurt(q.Entity)
	b.pass(5)
	b.Kill(p.Entity)
	told("death", 2, 2, 5)
}

func TestPauseAfterAChangeOfWeapon(t *testing.T) {
	b := newMeadow(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Inventory.Set(1, b.stack("iron_sword", 1))
	b.pass(30)
	b.Select(p, 1)
	b.pass(3)
	equal(t, "ticks", p.swung, 3)
}

// What looks at a player learns of a turn when the tick is over.
func TestFacedIsTheYawOfTheLastTick(t *testing.T) {
	b := newLab(t, nil)
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	p.Body.Rot.Yaw = 90
	b.pass(1)
	p.Body.Rot.Yaw = 180
	equal(t, "yaw before the tick", p.Faced(), 90)
	b.pass(1)
	equal(t, "yaw after the tick", p.Faced(), 180)
}

// pressedGround counts the steps on its blocks.
type pressedGround struct {
	struckGround
	steps []geom.BlockPos
}

func (*pressedGround) Reacts(registry.ID) (inside, under, hit bool) { return false, true, false }
func (g *pressedGround) Step(_ *tick.Level, at geom.BlockPos, _ *entity.Entity) {
	g.steps = append(g.steps, at)
}

// TestStandingPlayersPressBlocks in every tick: magma goes on burning them, and a shrieker calls again.
func TestStandingPlayersPressBlocks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		ground := &pressedGround{}
		b.SetFeeling(ground)
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		b.pass(2)
		for _, c := range []struct {
			what string
			does func()
			want int
		}{
			{"stands", func() {}, 5},
			{"is in the air", func() { edit(p.Entity, func(b *entity.Body) { b.OnGround = false }) }, 0},
			{"is a spectator", func() { edit(p.Entity, func(b *entity.Body) { b.OnGround = true }); b.SetMode(p, Spectator) }, 0},
		} {
			c.does()
			ground.steps = nil
			b.pass(5)
			equal(t, "steps of one that "+c.what, len(ground.steps), c.want)
			if c.want > 0 {
				equal(t, "block", ground.steps[0], geom.BlockPos{Y: 63})
			}
		}
	})
}

// heavyGround counts the steps of everybody.
type heavyGround struct {
	pressedGround
	by map[entity.ID]int
}

func (g *heavyGround) Step(_ *tick.Level, _ geom.BlockPos, e *entity.Entity) { g.by[e.ID]++ }

// TestStandingBeingsPressBlocks in every tick as well, which cracks the eggs of turtles. What a player rows or nothing holds does not.
func TestStandingBeingsPressBlocks(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			ground := &heavyGround{by: map[entity.ID]int{}}
			b.SetFeeling(ground)
			want := map[string]int{"cow": 52, "mannequin": 52, "armor_stand": 52, "minecart": 52, "oak_boat": 52, "item": 52, "experience_orb": 52, "arrow": 0, "end_crystal": 0, "rowed": 0}
			if b.data.Version.Protocol < itemsTread {
				want["item"] = 52 / restingGap
			}
			laid := map[string]*entity.Entity{}
			for i, name := range slices.Sorted(maps.Keys(want)) {
				x := float64(i*3) - 14.5
				if name == "rowed" {
					p, _ := b.join("Anna", x, 64, 2.5)
					laid[name] = b.lay(t, "oak_boat", x, 64, 0.5)
					b.Interact(p, laid[name], Touch{})
					continue
				}
				laid[name] = b.lay(t, name, x, 64, 0.5)
				if m, ok := laid[name].Logic.(*Mob); ok {
					m.SetBase(b.known.speed, 0)
				}
			}
			b.pass(100)
			clear(ground.by)
			b.pass(52)
			for name, n := range want {
				equal(t, "steps of "+name, ground.by[laid[name].ID], n)
			}
		})
	}
}

// TestStandingBeingsStayInBlocks that do something in every tick, such as wither roses, also while they rest.
func TestStandingBeingsStayInBlocks(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		ground := &pressing{}
		b.SetFeeling(ground)
		b.place(0, 64, 0, 0, 64, 0, "wither_rose")
		_, m := b.put("cow", 0.5, 64, 0.5)
		m.SetBase(b.known.speed, 0)
		b.pass(2)
		ground.at = nil
		b.pass(200)
		equal(t, "ticks in the rose", len(ground.at), 200)
	})
}

// TestFullAirIsNotTold: clients begin with as much.
func TestFullAirIsNotTold(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		cow, m := b.put("cow", 4.5, 64, 0.5)
		b.pass(3)
		for what, e := range map[string]*entity.Entity{"a player": p.Entity, "a cow": cow} {
			equal(t, what+" with full air", told(e, b.known.air), false)
		}
		p.Air, m.Air = 100, 100
		b.pass(1)
		for what, e := range map[string]*entity.Entity{"a player": p.Entity, "a cow": cow} {
			equal(t, what+" that breathes in", told(e, b.known.air), true)
		}
		p.Air, m.Air = fullAir, fullAir
		b.pass(1)
		equal(t, "a cow with full air again", cow.Meta[b.known.air], any(int32(fullAir)))
	})
}

// TestWarningsAreAlwaysSaved, also of somebody whom no shrieker has warned.
func TestWarningsAreAlwaysSaved(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		p, _ := b.join("Anna", 0.5, 64, 0.5)
		c, ok := b.SavePlayer(p).Compound(savedDread)
		equal(t, "is there", ok, true)
		equal(t, "warnings", number(c, "warning_level", -1), 0)
	})
}

// The official 1.21.11 and 26.4.1 end flights in these blocks and in no others.
func TestLaddersEndFlights(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for _, x := range []struct {
		at, below string
		glides    bool
	}{
		{"air", "air", true}, {"ladder[facing=north]", "air", false}, {"air", "ladder[facing=north]", true}, {"scaffolding", "air", false}, {"vine[north=true]", "air", true}, {"twisting_vines_plant", "air", true},
		{"cave_vines_plant", "air", true}, {"cobweb", "air", true}, {"oak_trapdoor[open=true,facing=north]", "ladder[facing=north]", false}, {"oak_trapdoor[open=true,facing=north]", "ladder[facing=south]", true},
	} {
		p, _ := b.join("Anna", 0.5, 74.5, 0.5)
		p.Body.OnGround, p.Next.OnGround = false, false
		p.Inventory.Set(inventorySlots[Chest], b.stack("elytra", 1))
		b.pass(1)
		equal(t, "gliding", b.SetGliding(p, true), true)
		b.blocks.Fill(0, 74, 0, 0, 74, 0, x.at)
		b.blocks.Fill(0, 73, 0, 0, 73, 0, x.below)
		b.pass(1)
		equal(t, fmt.Sprintf("glides on in %s above %s", x.at, x.below), p.Flag(b.known.flags, flagGliding), x.glides)
		b.blocks.Fill(0, 73, 0, 0, 74, 0, "air")
		b.Leave(p)
	}
}

// The official 1.21.11 and 26.4.1 know no critical hits by those who climb, or fall through cobwebs and snow.
func TestCritsWhileSinking(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 2.5)
	b.Look(p.Entity, geom.Rot{Yaw: 180})
	b.hold(p, "netherite_sword", 1)
	for name, x := range map[string]struct {
		at, above string
		crit      bool
	}{
		"air": {"air", "air", true}, "grass": {"short_grass", "short_grass", true}, "bush": {"sweet_berry_bush", "air", false}, "ladder": {"ladder", "ladder", false},
		"feet on a ladder": {"ladder", "air", false}, "head at a ladder": {"air", "ladder", true}, "vine": {"vine[north=true]", "vine[north=true]", false}, "cobweb": {"cobweb", "cobweb", false},
		"snow": {"powder_snow", "powder_snow", false}, "trapdoor": {"oak_trapdoor[open=true]", "oak_trapdoor[open=true]", true},
	} {
		b.blocks.Fill(0, 64, 2, 0, 66, 2, "air")
		b.Walk(p, geom.Vec3{X: 0.5, Y: 64.9, Z: 2.5}, false)
		b.blocks.Fill(0, 64, 2, 0, 64, 2, x.at)
		b.blocks.Fill(0, 65, 2, 0, 66, 2, x.above)
		for _, y := range []float64{64.75, 64.6, 64.45} {
			b.Walk(p, geom.Vec3{X: 0.5, Y: y, Z: 2.5}, false)
			b.pass(1)
		}
		e, m := b.put("cow", 0.5, 64, 0.5)
		m.Still, p.swung = true, 100
		m.SetBase(b.known.maxHealth, 100)
		m.Health = 100
		b.Attack(p, e)
		equal(t, name, 100-m.Health, map[bool]float32{true: 12, false: 8}[x.crit])
		b.exit(e, entity.Discarded)
		b.SetHealth(p.Entity, 20)
	}
}

// The official 1.21.11 and 26.4.1 measure a fall from where the feet leave a ladder.
func TestFallsFromTheEndOfLadders(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	for name, lost := range map[string]float32{"ladder": 2, "vine[north=true]": 2, "air": 8} {
		b.blocks.Fill(0, 69, 2, 0, 72, 2, name)
		e, m := b.put("husk", 0.5, 75, 2.5)
		m.SetBase(b.known.speed, 0)
		m.SetBase(b.known.maxHealth, 100)
		m.Health = 100
		b.until("it lands", 90, func() bool { return e.Body.OnGround })
		b.pass(1)
		equal(t, name, 100-m.Health, lost)
		b.exit(e, entity.Discarded)
	}
}

// TestPlayersShareNoRow lets so many entities appear between two players that the second one would get the row of the first.
func TestPlayersShareNoRow(t *testing.T) {
	b := newLab(t, nil)
	row := func(p *Player) entity.ID { return p.ID % port.PlayerRows }
	first, _ := b.join("First", 0, 64, 0)
	second, _ := b.join("Second", 0, 64, 0)
	equal(t, "the id of the second", second.ID, first.ID+1)
	b.last = first.ID + port.PlayerRows - 1
	third, _ := b.join("Third", 0, 64, 0)
	equal(t, "the id of the third", third.ID, first.ID+port.PlayerRows+2)
	b.Leave(first)
	b.last = first.ID + 2*port.PlayerRows - 1
	again, _ := b.join("First", 0, 64, 0)
	equal(t, "the row of who came back", row(again), row(first))
}

// TestMorePlayersThanRows wants everybody in, also when somebody has to share.
func TestMorePlayersThanRows(t *testing.T) {
	b := newLab(t, nil)
	rows := map[entity.ID]bool{}
	for range port.PlayerRows {
		b.last += 7 // other entities
		p := b.NewPlayer(b.newUUID(), "Guest", nil, Survival)
		b.players = append(b.players, p)
		rows[p.ID%port.PlayerRows] = true
	}
	equal(t, "rows in use", len(rows), port.PlayerRows)
	last := b.last
	equal(t, "the id of one more", b.NewPlayer(b.newUUID(), "Guest", nil, Survival).ID, last+1)
}

// TestHurtPlayersStop compares with what the official server tells a player that something has hurt, however it runs.
func TestHurtPlayersStop(t *testing.T) {
	rest := geom.Vec3{Y: -0.0784}
	for _, data := range []int32{version263, version263 + 1} {
		b := newLab(t, nil)
		b.data.Version.Data = data
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
		p, c := b.join("Anna", 0.5, 64, 0.5)
		b.pass(3)
		for _, x := range []struct {
			name, kind, in string
			fall           float64
			push, want     geom.Vec3
			silent, light  bool
		}{
			{name: "on the ground", kind: "cactus", want: rest},
			{name: "under slow falling", kind: "cactus", light: true, want: geom.Vec3{Y: -0.0098}},
			{name: "fire", kind: "on_fire", want: rest},
			{name: "without air", kind: "drown", silent: true},
			{name: "in a fall", kind: "starve", fall: -0.4475, want: geom.Vec3{Y: -0.4475}},
			{name: "in water", kind: "cactus", in: "water", want: geom.Vec3{Y: -0.005}},
			{name: "in lava", kind: "lava", in: "lava", want: geom.Vec3{Y: -0.02}},
			{name: "from TNT in water", kind: "explosion", in: "water", push: geom.Vec3{X: -0.5, Y: 0.405}, want: map[bool]geom.Vec3{true: {X: -0.4, Y: 0.315}, false: {X: -0.5, Y: 0.4}}[data == version263]},
			{name: "from TNT", kind: "explosion", push: geom.Vec3{X: -0.5915, Y: 0.461}, want: map[bool]geom.Vec3{true: {X: -0.323, Y: 0.2965}, false: {X: -0.5915, Y: 0.3826}}[data == version263]},
		} {
			if x.in != "" {
				b.place(0, 64, 0, 0, 65, 0, x.in)
				b.pass(1)
			}
			if x.light {
				b.AddEffect(p.Entity, Effect{ID: b.effect("slow_falling"), Ticks: 5}, ByOrder, nil)
			}
			p.pause, c.got = 0, nil
			if x.fall != 0 {
				edit(p.Entity, func(b *entity.Body) { b.OnGround = false })
				p.went.Y = x.fall
			}
			b.amid = true
			if x.push == (geom.Vec3{}) {
				b.Hurt(p.Entity, b.Damage(key.MC(x.kind)), 0.5)
			} else {
				b.Blow(p.Entity, b.Damage(key.MC(x.kind)), 0.5)
				edit(p.Entity, func(b *entity.Body) { b.Vel = plus(b.Vel, x.push) })
			}
			b.pass(3)
			equal(t, x.name+", speeds told", count[*out.EntityVelocity](c.got), map[bool]int{false: 1}[x.silent])
			if m, ok := last[*out.EntityVelocity](c.got); ok && minus(m.Vel, x.want).Squared() > 1e-7 {
				t.Errorf("%s, version %d: told %v, want %v", x.name, data, m.Vel, x.want)
			}
			edit(p.Entity, func(b *entity.Body) { b.OnGround, b.Vel = true, geom.Vec3{} })
			p.sway = sway{}
			b.place(0, 64, 0, 0, 65, 0, "air")
			b.pass(12)
		}
	}
}

// TestPluginsDecideHowTheHurtMove asks them as Paper does: once for each hit, again in each tick while they refuse, and in the next
// one about what hurts a player in its own turn.
func TestPluginsDecideHowTheHurtMove(t *testing.T) {
	l := &velocityListener{}
	b := newLab(t, func(e *Env) { e.Listener = l })
	b.data.Version.Data = version263 + 1
	b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
	p, c := b.join("Sue", 0.5, 64, 0.5)
	b.pass(3)
	rest, thrown := geom.Vec3{Y: -0.0784}, geom.Vec3{X: -0.4, Y: 0.3608}
	hit := func(kind key.Key, by *entity.Entity) {
		b.pass(hurtPause)
		p.Health, p.sway, l.seen, l.shown, c.got = 20, sway{}, nil, nil, nil
		b.Hurt(p.Entity, Source{Type: b.Damage(kind).Type, By: by}, 0.5)
	}
	same := func(name string, got, want geom.Vec3) {
		t.Helper()
		if minus(got, want).Squared() > 1e-7 {
			t.Errorf("%s: got %v, want %v", name, got, want)
		}
	}
	told := func() geom.Vec3 {
		t.Helper()
		equal(t, "speeds told", count[*out.EntityVelocity](c.got), 1)
		if v, ok := last[*out.EntityVelocity](c.got); ok {
			return v.Vel
		}
		return geom.Vec3{}
	}
	q, _ := b.join("Bela", 2.5, 64, 0.5)

	hit("minecraft:cactus", nil)
	equal(t, "asked at once", len(l.shown), 0)
	b.pass(3)
	equal(t, "asked", len(l.shown), 1)
	same("harmed", told(), rest)

	hit(mobAttack, q.Entity)
	same("its speed before that", VelocityOf(p.Entity), thrown)
	b.pass(3)
	equal(t, "asked", len(l.shown), 1)
	same("heard", l.seen[0], thrown)
	same("thrown", told(), thrown)

	l.cancel = true
	hit(mobAttack, q.Entity)
	b.pass(3)
	equal(t, "asked until they agree", len(l.shown), 3)
	same("a tick later", l.shown[1], geom.Vec3{X: -0.4 * 0.6 * 0.91, Y: (0.3608 - 0.08) * 0.98})
	equal(t, "told", count[*out.EntityVelocity](c.got), 0)
	l.cancel = false
	b.pass(3)
	equal(t, "asked once more", len(l.shown), 4)
	same("told in the end", told(), l.shown[3])

	l.cancel = true
	hit("minecraft:cactus", nil)
	b.pass(3)
	equal(t, "asked until they agree", len(l.shown), 3)
	l.cancel = false
	b.pass(3)
	same("told in the end", told(), rest)

	l.replace = true
	hit("minecraft:cactus", nil)
	b.pass(1)
	same("their own speed", told(), geom.Vec3{Y: 0.17})
	near(t, "it rises", VelocityOf(p.Entity).Y, (0.17-fallSpeed)*airDrag)
	l.replace = false
	b.pass(hurtPause)

	p.Health, p.Fire, l.shown, c.got = 20, 50, nil, nil
	b.until("it burns", 50, func() bool { return p.Health < 20 })
	equal(t, "asked in its own turn", len(l.shown), 0)
	p.Fire = 0
	b.pass(1)
	equal(t, "asked", len(l.shown), 1)
	same("burnt", told(), rest)
}

// TestStrikesAreForgotten: Paper asks about the speed before the strike of another player, tells the client of the one after it at once, and
// goes on with the old one, so that the next strike throws no farther.
func TestStrikesAreForgotten(t *testing.T) {
	for _, data := range []int32{version263, version263 + 1} {
		l := &velocityListener{}
		b := newLab(t, func(e *Env) { e.Listener = l })
		b.data.Version.Data = data
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
		p, c := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 2.5, 64, 0.5)
		b.pass(3)
		strike := func() {
			p.pause, q.swung, l.seen, l.shown, c.got = 0, 100, nil, nil, nil
			equal(t, "hits", b.Attack(q, p.Entity), true)
		}
		for range 3 {
			strike()
			if equal(t, "asked", len(l.shown), 1); len(l.shown) != 1 {
				return
			}
			near(t, "before", l.shown[0].Y, -0.0784)
			near(t, "its speed meanwhile", l.seen[0].X, -0.4)
			v, _ := last[*out.EntityVelocity](c.got)
			near(t, "x", v.Vel.X, -0.4)
			near(t, "y", v.Vel.Y, 0.3608)
			equal(t, "sways", p.sway, sway{})
			near(t, "right afterwards", b.SpeedOf(p.Entity).Y, -0.0784)
			b.pass(2)
			equal(t, "asked again", len(l.shown), 1)
			near(t, "afterwards", VelocityOf(p.Entity).Y, -0.0784)
			near(t, "aside", VelocityOf(p.Entity).X, 0)
		}
		l.cancel = true
		strike()
		l.cancel = false
		b.pass(1)
		if equal(t, "asked after a refusal", len(l.shown), 2); len(l.shown) == 2 {
			near(t, "thrown after all", l.shown[1].X, -0.4)
		}
	}
}

// TestHurtRidersAndFliers: what Paper tells them, whom nothing pushes up to 26.3 but from the side.
func TestHurtRidersAndFliers(t *testing.T) {
	for data, want := range map[int32][3]geom.Vec3{version263: {{Y: -0.0784}, {X: -0.4, Y: -0.0784}, {}}, version263 + 1: {}} {
		b := newLab(t, nil)
		b.data.Version.Data = data
		b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
		p, c := b.join("Anna", 0.5, 64, 0.5)
		q, _ := b.join("Bela", 2.5, 64, 0.5)
		pig, _ := b.put("pig", 0.5, 64, 0.5)
		pig.Logic.(*Mob).Dull = true
		b.pass(3)
		b.Mount(p.Entity, pig)
		edit(p.Entity, func(b *entity.Body) { b.OnGround = false })
		for i, x := range []struct {
			kind key.Key
			by   *entity.Entity
			fly  bool
		}{{"minecraft:cactus", nil, false}, {mobAttack, q.Entity, false}, {"minecraft:cactus", nil, true}} {
			if x.fly {
				b.Dismount(p.Entity)
				p.Abilities.Flying = true
			}
			b.pass(hurtPause)
			c.got = nil
			b.Hurt(p.Entity, Source{Type: b.Damage(x.kind).Type, By: x.by}, 0.5)
			b.pass(2)
			equal(t, "speeds told", count[*out.EntityVelocity](c.got), 1)
			if v, ok := last[*out.EntityVelocity](c.got); ok && minus(v.Vel, want[i]).Squared() > 1e-7 {
				t.Errorf("version %d, hit %d: told %v, want %v", data, i, v.Vel, want[i])
			}
		}
	}
}

// TestRescuedPlayersFallNoLonger: a plugin sends somebody elsewhere who is hurt in a fall.
func TestRescuedPlayersFallNoLonger(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
	p, c := b.join("Anna", 0.5, 90, 0.5)
	b.pass(3)
	edit(p.Entity, func(b *entity.Body) { b.OnGround = false })
	p.went.Y = -2
	b.Hurt(p.Entity, b.Damage("minecraft:cactus"), 1)
	b.Move(p.Entity, Place{Level: b.level, Pos: geom.Vec3{X: 0.5, Y: 66, Z: 0.5}})
	b.Brake(p.Entity, false, false, false)
	c.got = nil
	b.pass(1)
	if m, ok := last[*out.EntityVelocity](c.got); !ok || m.Vel != (geom.Vec3{}) {
		t.Errorf("told %+v", m)
	}
}

// TestDataNameTheSpeed of a player whose client moves it: that which it has for the server.
func TestDataNameTheSpeed(t *testing.T) {
	b := newLab(t, nil)
	b.blocks.Fill(-3, 63, -3, 3, 63, 3, "stone")
	p, _ := b.join("Anna", 0.5, 64, 0.5)
	b.pass(3)
	at := func(name string, want float64) {
		t.Helper()
		v, _ := vector(b.SavePlayer(p), "Motion")
		near(t, name, v.Y, want)
		near(t, name+", for plugins", b.SpeedOf(p.Entity).Y, want)
	}
	at("on the ground", -0.0784)
	edit(p.Entity, func(b *entity.Body) { b.OnGround = false })
	p.pace.Y = -0.4475
	at("in a fall", -0.4475)
	b.place(0, 64, 0, 0, 65, 0, "water")
	b.pass(1)
	at("in water", -0.005)
}

// TestGlidersKeepFlying when something pushes them: half of their speed stays, as with the official server.
func TestGlidersKeepFlying(t *testing.T) {
	b := newLab(t, nil)
	p, c := b.join("Anna", 0.5, 90, 0.5)
	p.Entity.SetFlag(b.known.flags, flagGliding, true)
	edit(p.Entity, func(b *entity.Body) { b.OnGround = false })
	p.pace, c.got = geom.Vec3{X: -0.8, Y: -0.16}, nil
	src := b.Damage(playerAttack)
	src.At = &geom.Vec3{X: 0.5, Y: 90, Z: 3.5}
	b.Hurt(p.Entity, src, 1)
	b.pass(1)
	if m, ok := last[*out.EntityVelocity](c.got); !ok || minus(m.Vel, geom.Vec3{X: -0.4, Y: -0.16, Z: -0.4}).Squared() > 1e-7 {
		t.Errorf("told %+v", m)
	}
}
