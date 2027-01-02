package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func (b *lab) load(t *testing.T, id string, at geom.Vec3, more ...any) *entity.Entity {
	t.Helper()
	c := nbt.NewCompound().Put("id", "minecraft:"+id).Put("Pos", doubles(at))
	for i := 0; i < len(more); i += 2 {
		c.Put(more[i].(string), more[i+1])
	}
	e, err := b.Load(c)
	if err == nil {
		err = b.Enter(e, b.level)
	}
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestBuckets(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 1.5)
			at := geom.Vec3{X: 0.5, Y: 64, Z: 0.5}
			for _, fish := range []struct {
				id     string
				more   []any
				bucket string
			}{
				{"axolotl", []any{"Variant", int32(4), "Age", int32(-500), "CustomName", "Lotte"}, "water_bucket"},
				{"tropical_fish", []any{"Variant", int32(0x05010401), "Health", float32(2)}, "water_bucket"},
				{"salmon", []any{"type", "large"}, "water_bucket"},
				{"tadpole", nil, "water_bucket"},
				{"cod", nil, "water_bucket"},
				{"sulfur_cube", []any{"equipment", nbt.NewCompound().Put("body", nbt.NewCompound().Put("id", "minecraft:stone").Put("count", int32(1)))}, "bucket"},
			} {
				if fish.id == "sulfur_cube" && b.Types.ID("minecraft:sulfur_cube") < 0 {
					continue
				}
				e := b.load(t, fish.id, at, fish.more...)
				before := b.Save(e)
				b.hold(p, "bucket", 1)
				if fish.bucket == "bucket" {
					b.hold(p, "water_bucket", 1)
				}
				equal(t, fish.id+" in the wrong bucket", b.Interact(p, e, Touch{}), false)
				b.hold(p, fish.bucket, 1)
				equal(t, "catches "+fish.id, b.Interact(p, e, Touch{}), true)
				equal(t, "is gone", alive(e), false)
				full := p.Inventory.Get(p.Held)
				equal(t, "bucket", string(b.data.Items[full.Item].Key), "minecraft:"+fish.id+"_bucket")
				equal(t, "hatches on a block", b.UseOn(p, false, geom.BlockPos{Y: 63}, geom.Up, [3]float32{}), false)
				out := b.Hatch(b.level, nil, full, at, FromBucket)
				if out == nil {
					t.Fatalf("no %s comes out", fish.id)
				}
				after := b.Save(out)
				for _, name := range []string{"Variant", "Age", "CustomName", "Health", "type", "equipment"} {
					was, _ := before.Get(name)
					if now, _ := after.Get(name); was != nil && !nbt.Equal(was, now) {
						t.Errorf("%s of %s was %v and is %v", name, fish.id, was, now)
					}
				}
				if poured, _ := after.Bool("FromBucket"); !poured {
					t.Errorf("%s does not know that it was in a bucket", fish.id)
				}
				b.exit(out, entity.Discarded)
			}
		})
	}
}

// TestEggsOfRelatives: the llama of a trader and a zombie villager take what the component of their relatives says.
func TestEggsOfRelatives(t *testing.T) {
	for _, version := range ends {
		b := newPackLab(t, version, &testSky{})
		for _, x := range []struct{ kind, part, look string }{{"trader_llama", "minecraft:llama/variant", "gray"}, {"zombie_villager", "minecraft:villager/variant", "minecraft:desert"}} {
			egg := b.env.Items.With(b.stack(x.kind+"_spawn_egg", 1), b.data.ID(components, key.Key(x.part)), x.look)
			e := b.Hatch(b.level, nil, egg, geom.Vec3{X: 0.5, Y: 64, Z: 0.5}, FromBucket)
			if e == nil {
				t.Fatalf("no %s comes out", x.kind)
			}
			equal(t, version+" "+x.kind, b.About(e).Component(key.Key(x.part)), any(x.look))
			b.exit(e, entity.Discarded)
		}
	}
}

func TestEggsSayMore(t *testing.T) {
	for _, version := range ends {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			p, _ := b.join("Anna", 0.5, 64, 1.5)
			b.Look(p.Entity, geom.Rot{Pitch: 60})
			b.hold(p, "cow_spawn_egg", 1)
			equal(t, "on dry land", b.UseItem(p, false), false)
			b.blocks.Fill(-1, 63, -3, 1, 63, 5, "water")
			egg := b.env.Items.With(b.stack("cow_spawn_egg", 1), b.data.ID(components, "minecraft:entity_data"), nbt.NewCompound().
				Put("id", "minecraft:pig").Put("Health", float32(3)).PutBool("NoAI", true).
				Put("Pos", doubles(geom.Vec3{X: 1000, Y: 70, Z: 1000})).Put("Motion", doubles(geom.Vec3{Y: 3})))
			egg = b.env.Items.With(egg, b.data.ID(components, "minecraft:custom_name"), "Piggy")
			egg = b.env.Items.With(egg, b.data.ID(components, "minecraft:pig/variant"), "minecraft:cold")
			p.Inventory.Set(p.Held, egg)
			equal(t, "on water", b.UseItem(p, false), true)
			pig := b.must("Pig")
			c := b.Save(pig)
			for name, want := range map[string]any{"CustomName": "Piggy", "variant": "minecraft:cold", "Health": float32(3), "NoAI": int8(1)} {
				if got, _ := c.Get(name); !nbt.Equal(got, want) {
					t.Errorf("%s is %v, want %v", name, got, want)
				}
			}
			equal(t, "eggs that are left", p.Inventory.Get(p.Held).Count, 0)
			if at := pig.Body.Pos; between(at, p.Body.Pos) > 25 || pig.Body.Vel != (geom.Vec3{}) {
				t.Errorf("the egg brings it to %v with the speed %v", at, pig.Body.Vel)
			}
		})
	}
}
