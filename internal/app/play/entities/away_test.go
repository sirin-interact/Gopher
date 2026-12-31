package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestNobodyLosesPets leaves pets alone that say nothing of being persistent, as plugins, commands and other servers save them.
func TestNobodyLosesPets(t *testing.T) {
	for _, version := range versions {
		t.Run(version, func(t *testing.T) {
			b := newPackLab(t, version, &testSky{})
			b.join("Alice", 140.5, 64, 0.5)
			for i, x := range []struct {
				saved string
				stays bool
			}{
				{`{id:"minecraft:nautilus",Owner:[I;1,2,3,4]}`, true},
				{`{id:"minecraft:nautilus"}`, false},
				{`{id:"minecraft:zombie_nautilus",Owner:[I;1,2,3,4]}`, true},
				{`{id:"minecraft:zombie_horse",Tame:1b}`, true},
				{`{id:"minecraft:zombie_horse",Owner:[I;1,2,3,4],Tame:1b}`, true},
				{`{id:"minecraft:camel_husk"}`, false},
				{`{id:"minecraft:camel_husk",Tame:1b}`, false}, // as every one of them is saved
				{`{id:"minecraft:cat",Owner:[I;1,2,3,4],"Spigot.ticksLived":5000}`, true},
				{`{id:"minecraft:cat","Spigot.ticksLived":5000}`, false},
				{`{id:"minecraft:cod"}`, false},
				{`{id:"minecraft:cod",FromBucket:1b}`, true},
				{`{id:"minecraft:axolotl",FromBucket:1b}`, true},
				{`{id:"minecraft:zombie",CustomName:"Rex"}`, false},
				{`{id:"minecraft:cod",CustomName:"Rex"}`, true},
				{`{id:"minecraft:tadpole",CustomName:"Rex"}`, true},
				{`{id:"minecraft:axolotl",CustomName:"Rex"}`, true},
				{`{id:"minecraft:axolotl"}`, false},
			} {
				v, err := nbt.Parse(x.saved)
				if err != nil {
					t.Fatal(err)
				}
				c := v.(*nbt.Compound)
				if name, _ := c.String("id"); b.Types.ID(key.Full(name)) == registry.None {
					continue
				}
				e, err := b.Load(c.Put("Pos", doubles(geom.Vec3{X: float64(i) - 6.5, Y: 64, Z: 0.5})))
				if err != nil {
					t.Fatal(err)
				}
				if err := b.Enter(e, b.level); err != nil {
					t.Fatal(err)
				}
				b.pass(8)
				if alive(e) != x.stays {
					t.Errorf("%s stays: %t", x.saved, alive(e))
				}
			}
		})
	}
}
