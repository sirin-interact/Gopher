package blocks

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// gardener is asked before somebody takes something from a plant or a hive.
type gardener struct {
	Quiet
	heard   []string
	refuses bool
	drops   []item.Stack // instead of the usual ones
}

func (g *gardener) asked(what string, drops *[]item.Stack) bool {
	g.heard = append(g.heard, what)
	if g.drops != nil {
		*drops = g.drops
	}
	return !g.refuses
}

func (g *gardener) Harvesting(_ Player, _ Place, off bool, drops *[]item.Stack) bool {
	return g.asked(fmt.Sprint("harvest ", off), drops)
}

func (g *gardener) Shearing(_ Player, _ Place, tool item.Stack, _ bool, drops *[]item.Stack) bool {
	return g.asked(fmt.Sprint("shear ", tool.Count), drops)
}

func (g *gardener) Potting(_ Player, _ Place, plant item.Stack, in bool) bool {
	return g.asked(fmt.Sprintf("pot %d %v", plant.Count, in), nil)
}

func TestAskedGardener(t *testing.T) {
	g := &gardener{}
	g.works(t, newScene(t, func(e *Env) { e.Listener = g }).floor())
}

func TestPackAskedGardener(t *testing.T) {
	g := &gardener{}
	g.works(t, sceneOf(t, readyVersion(t), "minecraft:overworld", func(e *Env) { e.Listener = g }).floor())
}

func (g *gardener) works(t *testing.T, s *scene) {
	p, at := s.player(), p3(0, 1, 2)
	p.stand(0.5, 1, 0.5, south, 50)
	for _, x := range []struct{ block, held, after, heard string }{
		{"sweet_berry_bush[age=3]", "", "sweet_berry_bush[age=1]", "harvest false"},
		{"cave_vines[berries=true]", "", "cave_vines[age=0,berries=false]", "harvest false"},
		{"pumpkin", "shears", "carved_pumpkin", "shear 1"},
		{"bee_nest[honey_level=5]", "shears", "bee_nest[facing=north,honey_level=0]", "shear 1"},
		{"flower_pot", "poppy", "potted_poppy", "pot 1 true"},
		{"potted_poppy", "", "flower_pot", "pot 1 false"},
	} {
		if _, known := s.b.table.Find(key.MC(nameOf(x.block))); !known {
			t.Logf("the test data has no %s", x.block)
			continue
		}
		s.raw(at, x.block)
		before := s.text(at)
		p.hold("air", 0)
		if x.held != "" {
			p.hold(x.held, 1)
		}
		g.refuses, g.heard = true, nil
		p.click(at, geom.North)
		if s.text(at) != before || !slices.Equal(g.heard, []string{x.heard}) {
			t.Errorf("%s becomes %s after a refusal, heard %q", x.block, s.text(at), g.heard)
		}
		g.refuses = false
		p.click(at, geom.North)
		if name := nameOf(s.text(at)); s.text(at) == before || name != nameOf(x.after) {
			t.Errorf("%s becomes %s, want %s", x.block, s.text(at), x.after)
		}
	}
}

func nameOf(text string) string {
	for i, c := range text {
		if c == '[' {
			return text[:i]
		}
	}
	return text
}
