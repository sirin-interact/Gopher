package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestSoundsOfMeals knows from the official servers what one hears when a being is fed.
func TestSoundsOfMeals(t *testing.T) {
	const steady, random, high = 1, 2, 3 // at pitch 1, around it, and around 1.5
	petLabs(t, testSky{}, func(t *testing.T, b *lab) {
		b.join("Anna", 0.5, 64, 0.5)
		for _, x := range []struct {
			kind, grown, young string // "" for no sound, "baby" for one that small ones of newer versions have for themselves
			volume             float32
			pitch, lilt        int
		}{
			{kind: "cow"}, {kind: "sheep"}, {kind: "chicken"}, {kind: "rabbit"}, {kind: "mooshroom"},
			{kind: "ocelot"}, {kind: "wolf"}, {kind: "panda"}, {kind: "turtle"}, {kind: "bee"},
			{kind: "hoglin"}, {kind: "axolotl"}, {kind: "happy_ghast"},
			{"pig", "pig", "baby", 1, random, high}, {"cat", "cat", "baby", 1, steady, steady}, {"fox", "fox", "fox", 1, steady, steady},
			{"horse", "horse", "baby", 1, random, random}, {"donkey", "donkey", "donkey", 1, random, random}, {"zombie_horse", "zombie_horse", "zombie_horse", 1, random, random}, {"llama", "llama", "llama", 1, random, random},
			{"camel", "camel", "camel", 1, random, random}, {"strider", "strider", "strider", 1, random, random},
			{"parrot", "parrot", "parrot", 1, random, random}, {"armadillo", "armadillo", "armadillo", 1, random, high},
			{"nautilus", "nautilus", "baby", 1, random, high}, {"frog", "frog", "frog", 2, steady, steady},
		} {
			for _, baby := range []bool{false, true} {
				voice, pitch := x.grown, x.pitch
				if baby {
					if voice, pitch = x.young, x.lilt; voice == "baby" {
						if voice = "baby_" + x.kind; b.data.ID(sounds, key.MC("entity."+voice+".eat")) == registry.None {
							voice, pitch = x.grown, x.pitch
						}
					}
				}
				if x.kind == "pig" && b.data.ID(sounds, "minecraft:entity.pig.eat") == registry.None {
					voice = ""
				}
				low, tall := float32(9), float32(0)
				for range 20 {
					e, m := b.put(x.kind, 1.5, 64, 0.5)
					if baby {
						b.SetGrowth(e, -childhood)
					}
					b.quiet()
					b.munches(e, m)
					heard := 0
					for _, o := range b.audience.near {
						if o, ok := o.(*out.Sound); ok {
							heard++
							equal(t, x.kind+" eats", o.Name, key.MC("entity."+voice+".eat"))
							equal(t, x.kind+": volume", o.Volume, x.volume)
							low, tall = min(low, o.Pitch), max(tall, o.Pitch)
						}
					}
					equal(t, x.kind+": sounds", heard, map[bool]int{true: 1}[voice != ""])
					b.exit(e, entity.Discarded)
				}
				want := map[int][2]float32{steady: {1, 1}, random: {0.8, 1.2}, high: {1.3, 1.7}}[pitch]
				if voice != "" && (low < want[0]-0.01 || tall > want[1]+0.01 || pitch != steady && tall-low < 0.1) {
					t.Errorf("%s, baby: %v: the pitch is between %.2f and %.2f", x.kind, baby, low, tall)
				}
			}
		}
	})
}
