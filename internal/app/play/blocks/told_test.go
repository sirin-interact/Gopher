package blocks

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
)

// witness writes down what plugins hear of a player who changes blocks with an item.
type witness struct {
	Quiet
	s       *scene
	heard   []string
	refuses string
	gives   item.Stack
}

func (x *witness) hear(what, format string, a ...any) bool {
	x.heard = append(x.heard, what+" "+fmt.Sprintf(format, a...))
	return what != x.refuses
}

func (x *witness) text(s state) string {
	return strings.TrimPrefix(string(x.s.data.AppendState(nil, s)), "minecraft:")
}

func (x *witness) Placing(_ Player, at Place, old state, _ []Change, against geom.BlockPos, _ bool) bool {
	if now := x.s.l.get(at.Pos); now != at.State {
		x.s.t.Errorf("%s is not there yet, but %s", x.text(at.State), x.text(now))
	}
	return x.hear("place", "%s for %s at %v against %v", x.text(at.State), x.text(old), at.Pos, against)
}

func (x *witness) Touching(_ *entity.Entity, at Place, to state) bool {
	return x.hear("change", "%s to %s", x.text(at.State), x.text(to))
}

func (x *witness) Filling(_ Player, at Place, clicked geom.BlockPos, _ geom.Face, take, _ bool, left *item.Stack) bool {
	what := map[bool]string{true: "fill", false: "pour"}[take]
	ok := x.hear(what, "%s clicked at %v, leaves %s", x.text(at.State), clicked, strings.TrimPrefix(string(x.s.data.Items[left.Item].Key), "minecraft:"))
	if x.gives.Count > 0 {
		*left = x.gives
	}
	return ok
}

func TestPluginsHearWhatItemsMakeOfBlocks(t *testing.T) {
	at := p3(0, 1, 2)
	for _, c := range []struct {
		item    string
		n       int32
		block   string
		heard   []string
		becomes string
		left    string
	}{
		{"iron_axe", 1, "exposed_copper", []string{"change exposed_copper to copper_block", "place copper_block for exposed_copper at {0 1 2} against {0 1 2}"}, "copper_block", "1 iron_axe"},
		{"flint_and_steel", 1, "candle", []string{"place candle[candles=1,lit=true,waterlogged=false] for candle[candles=1,lit=false,waterlogged=false] at {0 1 2} against {0 1 2}"}, "candle[lit=true]", "1 flint_and_steel"},
		{"fire_charge", 2, "candle", []string{"place candle[candles=1,lit=true,waterlogged=false] for candle[candles=1,lit=false,waterlogged=false] at {0 1 2} against {0 1 2}"}, "candle[lit=true]", "1 fire_charge"},
		{"ender_eye", 2, "end_portal_frame", []string{"change end_portal_frame[eye=false,facing=north] to end_portal_frame[eye=true,facing=north]",
			"place end_portal_frame[eye=true,facing=north] for end_portal_frame[eye=false,facing=north] at {0 1 2} against {0 1 2}"}, "end_portal_frame[eye=true]", "1 ender_eye"},
		{"candle", 2, "cake", []string{"change cake[bites=0] to candle_cake[lit=false]"}, "candle_cake", "1 candle"},
		{"wheat_seeds", 2, "composter", []string{"change composter[level=0] to composter[level=1]"}, "composter[level=1]", "1 wheat_seeds"},
		{"bucket", 1, "water_cauldron[level=3]", []string{"fill water_cauldron[level=3] clicked at {0 1 2}, leaves water_bucket"}, "cauldron", "1 water_bucket"},
		{"lava_bucket", 1, "cauldron", []string{"pour cauldron clicked at {0 1 2}, leaves bucket"}, "lava_cauldron", "1 bucket"},
	} {
		play := func(refuses string) (*scene, *builder, *witness) {
			s := newScene(t).floor()
			p := s.player()
			s.put(at, c.block)
			x := &witness{s: s, refuses: refuses}
			s.b.env.Listener = x
			p.hold(c.item, c.n)
			p.click(at, geom.Up)
			return s, p, x
		}
		s, p, x := play("")
		if !slices.Equal(x.heard, c.heard) {
			t.Errorf("%s on %s: plugins hear\n%s\nnot\n%s", c.item, c.block, strings.Join(x.heard, "\n"), strings.Join(c.heard, "\n"))
		}
		if s.expect(at, c.becomes); p.holds() != c.left {
			t.Errorf("%s on %s leaves %s, not %s", c.item, c.block, p.holds(), c.left)
		}
		for _, line := range c.heard {
			what, _, _ := strings.Cut(line, " ")
			s, p, _ := play(what)
			if s.expect(at, c.block); p.holds() != fmt.Sprint(c.n, " ", c.item) || s.worn != 0 {
				t.Errorf("%s on %s: a refused %q still leaves %s, worn by %d", c.item, c.block, what, p.holds(), s.worn)
			}
		}
	}
}

func TestPluginsHearOfFireOnTheGround(t *testing.T) {
	for _, refuses := range []string{"", "place"} {
		s := newScene(t).floor()
		x := &witness{s: s, refuses: refuses}
		s.b.env.Listener = x
		p := s.player()
		p.hold("flint_and_steel", 1)
		p.click(p3(0, 0, 2), geom.Up)
		if len(x.heard) != 1 || !strings.HasPrefix(x.heard[0], "place fire[") || !strings.HasSuffix(x.heard[0], " for air at {0 1 2} against {0 0 2}") {
			t.Errorf("plugins hear %q", x.heard)
		}
		if want := map[string]string{"": "fire", "place": "air"}[refuses]; s.name(p3(0, 1, 2)) != want {
			t.Errorf("refusing %q leaves %s", refuses, s.name(p3(0, 1, 2)))
		}
	}
}

func TestPluginsChooseWhatABucketBecomes(t *testing.T) {
	s := newScene(t).floor()
	x := &witness{s: s, gives: s.item("stone", 3)}
	s.b.env.Listener = x
	p := s.player()
	p.stand(0.5, 1, 0.5, 0, 90)
	p.hold("water_bucket", 1)
	s.b.Use(p, false)
	if want := []string{"pour air clicked at {0 0 0}, leaves bucket"}; !slices.Equal(x.heard, want) {
		t.Errorf("plugins hear %q, not %q", x.heard, want)
	}
	if s.expect(p3(0, 1, 0), "water"); p.holds() != "3 stone" {
		t.Errorf("the player holds %s", p.holds())
	}
	s.put(p3(0, 1, 2), "lava_cauldron")
	p.hold("bucket", 1)
	if p.click(p3(0, 1, 2), geom.Up); p.holds() != "3 stone" {
		t.Errorf("the player holds %s after the cauldron", p.holds())
	}
}
