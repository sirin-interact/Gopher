package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/feat"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/loot"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// struckGround takes down what lightning does to the blocks.
type struckGround struct {
	Feeling
	hit   []geom.BlockPos
	fires []int
}

func (*struckGround) Reacts(registry.ID) (inside, under, hit bool)                            { return false, false, false }
func (*struckGround) Douse(*tick.Level, geom.BlockPos, *entity.Entity)                        {}
func (*struckGround) Inside(*tick.Level, *entity.Entity)                                      {}
func (*struckGround) Strike(*tick.Level, geom.BlockPos, geom.Face, geom.Vec3, *entity.Entity) {}
func (g *struckGround) Discharge(_ *tick.Level, at geom.BlockPos, _ *entity.Entity) {
	g.hit = append(g.hit, at)
}
func (g *struckGround) Scorch(_ *tick.Level, _ geom.BlockPos, more int, _ *entity.Entity) int {
	g.fires = append(g.fires, more)
	return more + 1
}

func (b *lab) byClass(class string) (found []*entity.Entity) {
	for e := range b.rooms[0].ents.All() {
		if b.Types.Info(e.Type).Class == class {
			found = append(found, e)
		}
	}
	return found
}

func TestLightningChangesBeings(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			ground := &struckGround{}
			b.SetFeeling(ground)
			bring := func(name string, x float64) *entity.Entity {
				e := b.Spawn(b.level, b.Types.ID(key.MC(name)), geom.Vec3{X: x, Y: 64, Z: 0.5}, Summoned)
				e.Logic.(*Mob).Still = true
				return e
			}
			pig, villager, creeper, cow, far := bring("pig", 0.5), bring("villager", 1.5), bring("creeper", 2.5), bring("cow", -0.5), bring("cow", 12.5)
			mooshroom, turtle := bring("mooshroom", -1.5), bring("turtle", -2.5)
			turtle.Logic.(*Mob).Stays = true
			health := cow.Logic.(*Mob).Health
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			if e := b.Flash(b.level, at, ByWeather, true, nil); e == nil {
				t.Fatal("no lightning")
			}
			b.pass(60)
			if len(b.byClass("LightningBolt")) != 0 {
				t.Fatal("lightning stays")
			}
			if !alive(pig) || cow.Logic.(*Mob).Health != health || creeper.Logic.(*Mob).Nature.(*Creeper).Charge {
				t.Fatal("lightning that is only for show does something")
			}
			if len(ground.fires) != 0 {
				t.Error("it lights fires")
			}
			ground.hit = nil
			bolt := b.Flash(b.level, at, ByWeather, false, nil)
			b.pass(60)
			struck, _ := b.About(bolt).Detail("lightning", "entity_struck").([]loot.Entity)
			hits := func(o *entity.Entity) bool {
				return slices.ContainsFunc(struck, func(x loot.Entity) bool { return x.(loot.Being).Being() == o })
			}
			if !hits(cow) || !hits(villager) || hits(far) {
				t.Errorf("conditions see %d who were struck", len(struck))
			}
			if alive(pig) || len(b.byClass("ZombifiedPiglin")) != 1 {
				t.Error("the pig is still a pig")
			} else if o := b.byClass("ZombifiedPiglin")[0]; o.Logic.(*Mob).Gear[MainHand].Item != b.stack("golden_sword", 1).Item || !o.Logic.(*Mob).Stays {
				t.Error("the piglin has no sword, or may vanish")
			}
			if alive(villager) || len(b.byClass("Witch")) != 1 {
				t.Error("the villager is still a villager")
			}
			if !creeper.Logic.(*Mob).Nature.(*Creeper).Charge {
				t.Error("the creeper is not charged")
			}
			if kind, _ := mooshroom.Extra.String("Type"); kind != "brown" {
				t.Errorf("the mooshroom is %q", kind)
			}
			if !turtle.Logic.(*Mob).Dead() && alive(turtle) {
				t.Error("the turtle lives")
			}
			if x := cow.Logic.(*Mob); x.Health >= health || x.Fire <= 0 {
				t.Errorf("the cow has %v of %v health and burns for %d ticks", x.Health, health, x.Fire)
			}
			if far.Logic.(*Mob).Health != health {
				t.Error("it hurts somebody far away")
			}
			if len(ground.hit) != 1 || ground.hit[0] != (geom.BlockPos{Y: 63}) || len(ground.fires) == 0 || ground.fires[0] != boltFires {
				t.Errorf("it hits %v and lights %v fires", ground.hit, ground.fires)
			}
		})
	}
}

// Whoever sees a bolt hears of it once, with everybody alive who stood by.
func TestBoltIsToldOnce(t *testing.T) {
	b := newPackLab(t, "26.4.1", &testSky{})
	p, _ := b.join("Anna", 0.5, 64, 25.5)
	near, m := b.put("cow", 6.5, 64, 0.5)
	pig, n := b.put("pig", 8.5, 64, 0.5)
	dead, o := b.put("cow", 7.5, 64, 0.5)
	b.put("cow", 0.5, 64, 24.5) // too far away
	m.Still, n.Still, o.Still = true, true, true
	b.Kill(dead)
	var told []feat.Feat
	b.env.Feats = func(by *entity.Entity, f feat.Feat) {
		if by == p.Entity && f.Kind == "minecraft:lightning_strike" {
			told = append(told, f)
			if o.Health > 0 || !alive(dead) {
				t.Error("the dead cow is not there any more")
			}
		}
	}
	b.Flash(b.level, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, ByWeather, false, nil)
	b.until("it is told", 40, func() bool { return len(told) > 0 })
	b.pass(20)
	if len(told) != 1 || slices.Contains(told[0].Victims, dead) || !slices.Contains(told[0].Victims, near) || !slices.Contains(told[0].Victims, pig) {
		t.Errorf("told %+v", told)
	}
}

func TestChannelingCallsLightning(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			sky := &testSky{raining: true}
			b := newPackLab(t, version, sky)
			spells, err := b.env.Loot.(*loot.Tables).Spells()
			if err != nil {
				t.Fatal(err)
			}
			b.env.Spells = spells
			saved, _ := nbt.Parse(`{id:"minecraft:trident",count:1,components:{"minecraft:enchantments":{"minecraft:channeling":1}}}`)
			weapon, err := b.env.Items.Decode(saved.(*nbt.Compound))
			if err != nil {
				t.Fatal(err)
			}
			p, _ := b.join("Anna", 5.5, 64, 0.5)
			cow := b.Spawn(b.level, b.Types.ID("minecraft:cow"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
			trident := b.Types.New(b.NewID(), b.newUUID(), b.Types.ID("minecraft:trident"))
			trident.Dim, trident.Body.Pos = b.level.Dim.Key, cow.Body.Pos
			src := Source{Type: b.Damage(tridentHit).Type, By: p.Entity, Direct: trident}
			if b.aftermath(cow, src, weapon); len(b.byClass("LightningBolt")) != 0 {
				t.Fatal("lightning without a thunderstorm")
			}
			sky.thunder = true
			b.aftermath(cow, src, weapon)
			bolts := b.byClass("LightningBolt")
			if len(bolts) != 1 || bolts[0].Logic.(*Bolt).By != p.UUID || bolts[0].Body.Pos != cow.Body.Pos {
				t.Fatalf("%d bolts", len(bolts))
			}
			b.pass(60)
			x := &Projectile{Weapon: weapon, Item: weapon, flight: b.flights[trident.Type], shooter: p.ID}
			trident.Logic = x
			b.enter(trident, b.level)
			b.place(9, 64, 9, 9, 64, 9, "lightning_rod")
			b.grounded(b.rooms[0], trident, x, &Impact{Block: geom.BlockPos{X: 9, Y: 64, Z: 9}, At: geom.Vec3{X: 9.5, Y: 65, Z: 9.5}})
			if bolts = b.byClass("LightningBolt"); len(bolts) != 1 || blockAt(bolts[0].Body.Pos) != (geom.BlockPos{X: 9, Y: 64, Z: 9}) {
				t.Errorf("%d bolts at the lightning rod", len(bolts))
			}
		})
	}
}

func TestChargedCreepersLeaveHeads(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			creeper := b.Spawn(b.level, b.Types.ID("minecraft:creeper"), geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, Summoned)
			creeper.Logic.(*Mob).Nature.(*Creeper).Charge = true
			heads := func() (n int32) {
				for _, e := range b.byClass("ItemEntity") {
					if st := e.Logic.(*Item).Stack; st.Item == b.stack("zombie_head", 1).Item {
						n += st.Count
					}
				}
				return n
			}
			for i := range 2 {
				zombie := b.Spawn(b.level, b.Types.ID("minecraft:zombie"), geom.Vec3{X: 3.5, Y: 64, Z: 0.5}, Summoned)
				b.Hurt(zombie, Source{Type: b.Damage("minecraft:explosion").Type, By: creeper, Direct: creeper}, 1000)
				b.pass(2)
				if n := heads(); n != 1 {
					t.Errorf("%d heads after %d zombies", n, i+1)
				}
			}
		})
	}
}

func (*struckGround) Listens(*tick.Level) bool                { return false }
func (*struckGround) Dies(*tick.Level, geom.Vec3, int32) bool { return false }

func TestSkeletonHorsesAreTraps(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{darkness: night})
			b.SetFeeling(&struckGround{})
			for range 3000 {
				if b.Thunder(b.level, geom.BlockPos{X: 0, Y: 64, Z: 0}, false); len(b.byClass("SkeletonHorse")) > 0 {
					break
				}
			}
			horses := b.byClass("SkeletonHorse")
			if len(horses) != 1 {
				t.Fatalf("%d horses", len(horses))
			}
			saved := b.Save(horses[0])
			if on, _ := saved.Bool(savedTrap); !on {
				t.Errorf("it saves %s", nbt.Format(saved))
			}
			b.join("Anna", 20.5, 64, 0.5)
			if b.pass(20); len(b.byClass("Skeleton")) != 0 {
				t.Fatal("it springs although nobody is near")
			}
			b.join("Bert", 8.5, 64, 0.5)
			b.pass(2 * trapEvery)
			riders := 0
			for _, e := range b.byClass("Skeleton") {
				if e.Vehicle != 0 {
					riders++
				}
			}
			if len(b.byClass("SkeletonHorse")) != 1+trapOthers || riders != 1+trapOthers {
				t.Errorf("%d horses and %d riders", len(b.byClass("SkeletonHorse")), riders)
			}
			if b.pass(2 * trapEvery); len(b.byClass("SkeletonHorse")) != 1+trapOthers {
				t.Error("it springs twice")
			}
		})
	}
}
