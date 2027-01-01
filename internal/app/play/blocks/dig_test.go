package blocks

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// bystander writes down what is seen and heard of somebody who digs, tick by tick.
type bystander struct {
	Audience
	t     *testing.T
	d     *registry.Data
	at    pos
	heard []string
}

func (x *bystander) Nearby(l *tick.Level, from geom.Vec3, radius float64, except entity.ID, m out.Message) {
	switch m := m.(type) {
	case *out.BreakProgress:
		x.heard = append(x.heard, fmt.Sprint("crack ", m.Stage))
	case *out.WorldEvent:
		for _, e := range []struct{ name, short string }{{"PARTICLES_DESTROY_PROGRESS", "crumbs"}, {"PARTICLES_AND_SOUND_DESTROY_PROGRESS", "hit"}} {
			if m.Code.Number != 0 && m.Code == x.d.LevelEvents[e.name] {
				if x.heard = append(x.heard, fmt.Sprint(e.short, " ", m.Data)); m.Pos != x.at || except != 0 || from != x.at.Corner() || radius != 64 {
					x.t.Errorf("%s at %v, without %d, within %v of %v", e.short, m.Pos, except, radius, from)
				}
			}
		}
	}
	x.Audience.Nearby(l, from, radius, except, m)
}

func TestOthersSeeAndHearSomebodyDig(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		s := sceneOf(t, d, "minecraft:overworld").floor()
		p, at := s.player(), p3(0, 1, 2)
		x := &bystander{Audience: s.b.env.Audience, t: t, d: d, at: at}
		s.b.env.Audience = x
		told := d.Version.Protocol >= 777
		do := func(a in.DigAction, f geom.Face) { s.b.Dig(p, &in.Dig{Action: a, Pos: at, Face: f}) }
		expect := func(what string, want ...string) {
			t.Helper()
			if !told {
				want = slices.DeleteFunc(want, func(w string) bool { return !strings.HasPrefix(w, "crack") })
			}
			if !slices.Equal(x.heard, want) {
				t.Errorf("%s:\n%q, not\n%q", what, x.heard, want)
			}
			x.heard = nil
		}
		s.raw(at, "dirt") // 15 ticks with the hand
		do(in.StartDig, geom.North)
		expect("the start", "crack 0")
		s.run(14)
		expect("until the block is done", "crack 1", "crumbs 2", "crack 2", "crumbs 2", "crumbs 2", "crack 3", "hit 2", "crack 4", "crumbs 2", "crumbs 2", "crack 5", "crumbs 2", "crack 6", "hit 2",
			"crumbs 2", "crack 7", "crumbs 2", "crack 8", "crumbs 2", "hit 2", "crack 9", "crumbs 2", "crack 10", "crumbs 2")
		s.run(3)
		if d.Version.Protocol < 779 {
			expect("when the client says nothing", "crumbs 2", "crack 11", "hit 2", "crack 12", "crumbs 2")
		} else {
			expect("when the client says nothing", "crack 11", "crack 12")
		}
		do(in.FinishDig, geom.North)
		expect("the end", "crack -1")
		s.expect(at, "air")

		s.raw(at, "obsidian")
		do(in.StartDig, geom.East)
		s.run(3)
		do(in.ChangeDigDirection, geom.Up)
		s.run(2)
		expect("another side", "crack 0", "crumbs 5", "crumbs 5", "crumbs 5", "hit 1", "crumbs 1")
		do(in.AbortDig, geom.Up)
		do(in.ChangeDigDirection, geom.East)
		s.run(5)
		expect("nobody digs any more", "crack -1")

		s.raw(at, "dirt")
		do(in.StartDig, geom.North)
		s.run(2)
		do(in.FinishDig, geom.North) // much too early
		x.heard = nil
		s.run(11)
		expect("the client has gone on", "crack 3", "crack 4", "crack 5", "crack 6", "crack 7", "crack 8", "crack 9")
		s.run(1)
		expect("the block gives in", "crack 10", "crack -1")
		s.expect(at, "air")
	})
}

// Measured: what counts are the ticks and what the block and the tool are now, not what they were.
func TestDiggingCountsWithTheToolOfNow(t *testing.T) {
	s := newScene(t).floor()
	p, at := s.player(), p3(0, 1, 2)
	x := &bystander{Audience: s.b.env.Audience, t: t, d: s.data, at: at}
	s.b.env.Audience = x
	cracks := func() string {
		x.heard = slices.DeleteFunc(x.heard, func(w string) bool { return !strings.HasPrefix(w, "crack") })
		defer func() { x.heard = nil }()
		if len(x.heard) == 0 {
			return ""
		}
		return x.heard[len(x.heard)-1]
	}
	s.raw(at, "stone")
	p.hold("diamond_pickaxe", 1) // 6 ticks, 150 with the hand
	s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
	s.run(3)
	if got := cracks(); got != "crack 7" {
		t.Errorf("with a pickaxe: %q", got)
	}
	p.hands[0] = item.Stack{}
	s.run(1)
	if got := cracks(); got != "crack 0" {
		t.Errorf("then with the hand: %q", got)
	}
	s.raw(at, "dirt")
	s.run(2)
	if got := cracks(); got != "crack 4" {
		t.Errorf("dirt has come there: %q", got)
	}
	s.raw(at, "air")
	s.run(1)
	if got := cracks(); got != "crack -1" || len(s.b.diggers) != 0 {
		t.Errorf("nothing is there: %q, %d dig", got, len(s.b.diggers))
	}

	s.raw(at, "dirt") // 15 ticks with the hand
	s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
	s.run(5)
	s.b.Dig(p, &in.Dig{Action: in.FinishDig, Pos: at, Face: geom.Up}) // much too early
	s.raw(at, "coarse_dirt")
	if s.run(8); s.name(at) != "coarse_dirt" {
		t.Error("what has come there broke too early")
	}
	s.run(1)
	s.expect(at, "air")
}

// stages writes down how far plugins hear that somebody has dug.
type stages struct {
	Quiet
	heard []int8
}

func (x *stages) Cracking(_ Player, _ Place, stage int8) { x.heard = append(x.heard, stage) }

func TestPluginsHearOnceThatABlockIsDug(t *testing.T) {
	s, x := newScene(t).floor(), &stages{}
	p, at := s.player(), p3(0, 1, 2)
	s.b.env.Listener = x
	s.raw(at, "dirt")
	s.b.Dig(p, &in.Dig{Action: in.StartDig, Pos: at, Face: geom.Up})
	s.run(30) // twice as long as it takes
	s.b.Dig(p, &in.Dig{Action: in.AbortDig, Pos: at, Face: geom.Up})
	if want := []int8{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 0}; !slices.Equal(x.heard, want) {
		t.Errorf("heard of the stages %v, not %v", x.heard, want)
	}
}
