package entities

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

func TestVillagersLookLikeTheirBiome(t *testing.T) {
	styles := map[string][]string{
		"desert": {"desert", "badlands", "eroded_badlands", "wooded_badlands"}, "jungle": {"jungle", "bamboo_jungle", "sparse_jungle"},
		"savanna": {"savanna", "savanna_plateau", "windswept_savanna"}, "swamp": {"swamp", "mangrove_swamp"},
		"snow": {
			"deep_frozen_ocean", "frozen_ocean", "frozen_peaks", "frozen_river", "grove", "ice_caves", "ice_spikes", "jagged_peaks", "snowy_beach", "snowy_plains", "snowy_slopes", "snowy_taiga",
		},
		"taiga": {"taiga", "old_growth_pine_taiga", "old_growth_spruce_taiga", "windswept_forest", "windswept_gravelly_hills", "windswept_hills"},
	}
	n := 0
	for _, list := range styles {
		n += len(list)
	}
	equal(t, "biomes with clothes of their own", len(clothes), n)
	inEveryPack(t, testSky{}, func(t *testing.T, b *lab) {
		look := func(biome registry.ID, why Reason) string {
			var x Villager
			x.settleIn(b.Entities, biome, why)
			return string(b.data.Reg[villagerTypes].Key(x.Type))
		}
		for id, biome := range b.data.Reg[biomes].Keys {
			want := "plains"
			for style, list := range styles {
				if slices.ContainsFunc(list, func(name string) bool { return key.MC(name) == biome }) {
					want = style
				}
			}
			equal(t, string(biome), look(registry.ID(id), Naturally), "minecraft:"+want)
		}
		want := map[bool]string{true: "minecraft:desert", false: "minecraft:plains"}[b.data.Version.Name != "1.21.11"]
		equal(t, "out of an egg in a desert", look(b.data.ID(biomes, "minecraft:desert"), Hatched), want)
	})
}

func TestVoicesOfBabies(t *testing.T) {
	inUndeadLabs(t, "zombie", func(t *testing.T, b *lab) {
		for name, middle := range map[string]float32{"zombie": 1.5, "husk": 1.5, "zombie_villager": 2} {
			e, _ := b.put(name, 0.5, 64, 0.5)
			b.SetGrowth(e, forever)
			for range 20 {
				b.audience.near = nil
				b.call(e, "ambient")
				if s := b.soundsOf("entity." + name + ".ambient"); len(s) != 1 || s[0].Pitch < middle-0.2 || s[0].Pitch > middle+0.2 {
					t.Fatalf("%s: %+v", name, s)
				}
			}
		}
	})
}
