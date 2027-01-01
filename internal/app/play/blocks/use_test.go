package blocks

import (
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// A swing is sent where the official servers send one, and only there.
func TestArmsMoveAtSomeBlocks(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		if d.Version.Name == "test" {
			return
		}
		at := p3(0, 1, 2)
		nether := map[string]bool{"bed in the nether": true, "anchor in the nether": true, "home": false}
		for name, swings := range nether {
			s := sceneOf(t, d, "minecraft:the_nether").floor()
			p := s.player()
			s.raw(p3(0, 1, 1), "white_bed[part=foot,facing=south]")
			s.raw(at, "white_bed[part=head,facing=south]")
			if name != "bed in the nether" {
				s.raw(at, "respawn_anchor[charges=1]")
			}
			if name == "home" {
				p.click(at, geom.North)
			}
			p.seen = nil
			p.click(at, geom.North)
			if p.swings() != swings {
				t.Errorf("%s: %v, want %v", name, !swings, swings)
			}
		}
		for _, c := range []struct {
			block, item string
			swings      bool
		}{
			{"white_bed[part=head,facing=south]", "", true}, {"respawn_anchor[charges=1]", "", true}, {"oak_sign", "", true}, {"oak_sign", "ink_sac", true}, {"oak_sign", "honeycomb", false}, {"waxed", "", true},
			{"campfire[lit=true]", "beef", true}, {"wheat", "bone_meal", d.Version.Protocol >= 775}, {"stone", "bone_meal", false}, {"chest", "", false}, {"oak_door[half=lower]", "", false},
		} {
			s := sceneOf(t, d, "minecraft:overworld").floor()
			p := s.player()
			s.raw(p3(0, 1, 1), "white_bed[part=foot,facing=south]")
			if c.block == "wheat" {
				s.raw(p3(0, 0, 2), "farmland")
			}
			if c.block == "waxed" {
				s.put(at, "oak_sign")
				s.l.signAt(at).waxed = true
			} else {
				s.raw(at, c.block)
			}
			if c.item != "" {
				p.hold(c.item, 2)
			}
			p.seen = nil
			p.click(at, geom.North)
			if swings := p.swings(); swings != c.swings {
				t.Errorf("%q on %s: %v, want %v", c.item, c.block, swings, c.swings)
			}
		}
	})
}

func (b *builder) swings() bool {
	return slices.ContainsFunc(b.seen, func(m out.Message) bool { _, ok := m.(*out.Animation); return ok })
}
