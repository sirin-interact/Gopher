package entities

import (
	"maps"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// TestBeingsFollowTheTags changes tags while beings live that have learned the old ones.
func TestBeingsFollowTheTags(t *testing.T) {
	everyVersion(t, func(t *testing.T, was *lab) {
		d := was.data.With(nil)
		b := newLabWith(t, d, nil)
		b.place(-4, 63, -4, 4, 63, 4, "stone")
		_, strider := b.put("strider", 0.5, 64, 0.5)
		_, golem := b.put("snow_golem", 2.5, 64, 0.5)
		stone := &d.Blocks[d.ID(blocks, "minecraft:stone")]
		check := func(when string, warm bool) {
			t.Helper()
			b.pass(2)
			equal(t, when+": the strider is cold", strider.Nature.(*Strider).cold, !warm)
			equal(t, when+": snow lies on stone", golem.Nature.(*SnowGolem).land.carries[stone.Default], !warm)
		}
		check("at first", false)

		tags, own := maps.Clone(d.Tags), maps.Clone(d.Tags[blocks])
		for _, name := range [...]key.Key{striderWarmth, "minecraft:cannot_support_snow_layer", "minecraft:snow_layer_cannot_survive_on"} {
			own[name] = []registry.ID{d.ID(blocks, "minecraft:stone")}
		}
		tags[blocks] = own
		d.Renew(&registry.Fresh{Tags: tags, File: d.Files, List: d.Dir})
		b.Renew()
		check("with other tags", true)
	})
}
