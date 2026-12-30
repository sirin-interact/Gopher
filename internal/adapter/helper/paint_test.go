package helper

import (
	"errors"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestWrittenFeatures has the game put down features that have no name, which its command takes since 26.3.
func TestWrittenFeatures(t *testing.T) {
	eachEdition(t, func(t *testing.T, e edition) {
		dir, d := t.TempDir(), dimension(t, e.data, "minecraft:overworld")
		h := e.helper(t, nil)
		e.open(t, h, dir)
		saved := e.store(t, dir, nil)
		var images []*world.Image
		e.generate(t, h, d, square(3), 4, func(c *world.Column, _ []*nbt.Compound) { images = append(images, saved.Freeze(c, nil)) })
		must(t, saved.Save(t.Context(), images))
		must(t, saved.Close())

		at := geom.BlockPos{X: 24, Y: 300, Z: 24}
		paint := func(o port.Painting) (*port.Painted, error) {
			o.At, o.Seed = at, 1
			return h.Paint(t.Context(), d, o)
		}
		if p, err := paint(port.Painting{Name: "minecraft:amethyst_geode"}); err != nil || p != nil && len(p.Blocks) == 0 {
			t.Errorf("a feature with a name gives %v %v", p, err)
		}
		if e.version != "26.3" && e.version != "26.4.1" {
			return
		}
		p, err := paint(port.Painting{Written: snbt(t, `{type:"minecraft:simple_block",to_place:{id:"minecraft:stone"}}`)})
		must(t, err)
		if p == nil || len(p.Blocks) != 1 || p.Blocks[0].At != at || e.data.BlockOf(p.Blocks[0].State).Key != "minecraft:stone" {
			t.Errorf("a block became %+v", p)
		}
		for definition, want := range map[string]string{
			"{}": "No key type in MapLike[{}]", `{type:"minecraft:nope"}`: "Unknown registry key in ResourceKey[minecraft:root / minecraft:worldgen/feature_type]: minecraft:nope",
			`{type:"minecraft:simple_block"}`: "No key to_place in MapLike[",
		} {
			var wrong port.ErrWritten
			if _, err := paint(port.Painting{Written: snbt(t, definition)}); !errors.As(err, &wrong) || !strings.HasPrefix(string(wrong), want) {
				t.Errorf("%s: %v", definition, err)
			}
		}
	})
}
