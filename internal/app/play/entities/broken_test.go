package entities

import (
	"math"
	"math/rand/v2"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// TestBrokenFiles loads entities with every kind of nonsense in them and lets them live for a while.
func TestBrokenFiles(t *testing.T) { newMeadow(t, nil).surviveBrokenFiles(2000) }

func (b *lab) surviveBrokenFiles(rounds int) {
	r := rand.New(rand.NewPCG(6, 6))
	p, _ := b.join("Anna", 3.5, 64, 0.5)
	numbers := []any{
		int8(-1), int8(1), int16(math.MinInt16), int32(math.MinInt32), int32(math.MaxInt32), int32(0), int32(-1), int32(3), int64(math.MaxInt64), int64(math.MinInt64),
		math.NaN(), math.Inf(1), math.Inf(-1), 1e300, -1e300, float32(math.Inf(1)), 0.5, "", "minecraft:stone", "x:y", []int32{1, 2, 3, 4}, []int32{}, nbt.NewCompound(), nbt.NewList(nbt.CompoundKind),
	}
	keys := []string{
		"Age", "InLove", "Health", "Fire", "Air", "fall_distance", "DeathTime", "AbsorptionAmount", "IsBaby", "NoGravity", "Size", "Fuse", "ExplosionRadius", "ignited", "powered", "carriedBlockState",
		"EggLayTime", "Color", "Sheared", "VillagerData", "Xp", "Offers", "RestocksToday", "damage", "life", "shake", "PierceLevel", "pickup", "inGround", "crit", "Item", "item", "weapon", "Owner",
		"Fuel", "PushX", "PushZ", "FlippedRotation", "Items", "attributes", "equipment", "Passengers", "Motion", "Rotation", "OnGround", "CustomName", "Tags", "DeathLootTable", "drop_chances", "Value", "Count", "PickupDelay",
	}
	names := []string{"minecraft:max_health", "minecraft:movement_speed", "minecraft:follow_range", "minecraft:gravity", "minecraft:step_height", "minecraft:jump_strength", "minecraft:attack_damage", "minecraft:attack_knockback", "minecraft:knockback_resistance", "minecraft:tempt_range"}
	var build func(depth int) *nbt.Compound
	build = func(depth int) *nbt.Compound {
		info := &b.data.Entities[r.IntN(len(b.data.Entities))]
		c := nbt.NewCompound().Put("id", string(info.Key)).Put("Pos", doubles(geom.Vec3{X: r.Float64()*8 - 4, Y: 64 + r.Float64()*2, Z: r.Float64()*8 - 4}))
		for range r.IntN(9) {
			c.Put(keys[r.IntN(len(keys))], numbers[r.IntN(len(numbers))])
		}
		if r.IntN(3) == 0 {
			list := nbt.NewList(nbt.CompoundKind)
			for range 1 + r.IntN(4) {
				list.Append(nbt.NewCompound().Put("id", names[r.IntN(len(names))]).Put("base", numbers[r.IntN(len(numbers))]))
			}
			c.Put("attributes", list)
		}
		if r.IntN(3) == 0 {
			offer := nbt.NewCompound().Put("buy", nbt.NewCompound().Put("id", "minecraft:wheat").Put("count", int32(1))).Put("sell", nbt.NewCompound().Put("id", "minecraft:emerald").Put("count", int32(1)))
			for _, k := range []string{"uses", "maxUses", "xp", "demand", "specialPrice", "priceMultiplier"} {
				offer.Put(k, numbers[r.IntN(len(numbers))])
			}
			c.Put("Offers", nbt.NewCompound().Put("Recipes", nbt.NewList(nbt.CompoundKind, offer)))
		}
		if depth < 3 && r.IntN(4) == 0 {
			c.Put("Passengers", nbt.NewList(nbt.CompoundKind, build(depth+1)))
		}
		return c
	}
	for n := range rounds {
		saved := build(0)
		begun := time.Now()
		func() {
			defer func() {
				if v := recover(); v != nil {
					b.t.Errorf("%d: %v with %s", n, v, nbt.Format(saved))
					panic(v)
				}
			}()
			e, err := b.Load(saved.Clone())
			if err != nil {
				return
			}
			if err := b.Enter(e, b.level); err != nil {
				b.t.Fatal(err)
			}
			b.SetHealth(p.Entity, 20)
			b.hold(p, []string{"wheat", "bucket", "shears", "stone"}[n%4], 3)
			b.Interact(p, e, Touch{})
			b.pass(10)
			if alive(e) {
				b.Attack(p, e)
			}
			b.pass(3)
			if !alive(e) {
				return
			}
			if q := e.Body.Pos; math.IsNaN(q.X + q.Y + q.Z + e.Body.Vel.X + e.Body.Vel.Y + e.Body.Vel.Z) {
				b.t.Errorf("%d: is at %v with %s", n, e.Body, nbt.Format(saved))
			}
			again, err := b.Load(b.Save(e))
			if err != nil {
				b.t.Errorf("%d: %v after it was saved, from %s", n, err, nbt.Format(saved))
			} else if again.Type != e.Type {
				b.t.Errorf("%d: another type", n)
			}
		}()
		if took := time.Since(begun); took > 10*time.Second {
			b.t.Errorf("%d: %v with %s", n, took, nbt.Format(saved))
		}
		for _, e := range b.all() {
			if !isPlayer(e) {
				b.exit(e, entity.Discarded)
			}
		}
	}
	b.check(rounds)
}

func (b *lab) all() (list []*entity.Entity) {
	for e := range b.level.Ents.(*entity.Index).All() {
		list = append(list, e)
	}
	return list
}
