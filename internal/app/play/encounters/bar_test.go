package encounters

import (
	"fmt"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/play/entities"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// TestBarsReachThoseWhoAreNear lets players come and go in every way. The clients of the lab object to whatever they cannot follow.
func TestBarsReachThoseWhoAreNear(t *testing.T) {
	const gain, keep = 30, 40
	eachVersion(t, func(b *lab) {
		r := rand.New(rand.NewPCG(1, 2))
		x := &bar{color: 5, style: 2, flags: 1}
		middle := at(3, 70, -4)
		spot := func() geom.Vec3 { return at(r.Float64()*120-60, 64, r.Float64()*120-60) }
		expected := map[string]bool{}
		shown, taken := 0, 0
		for i := range 600 {
			who := fmt.Sprint("Player", r.IntN(6))
			switch p := b.people[who]; {
			case p == nil:
				b.join(who, spot())
			case p.Dead():
				b.ents.Respawn(p, entities.Place{Level: b.land.Level, Pos: spot()})
			case r.IntN(8) == 0:
				b.leave(p)
				delete(expected, who)
			case r.IntN(8) == 0:
				b.hit(nil, p.Entity, 1000)
			case r.IntN(8) == 0:
				b.carry(p, b.in(nether), spot())
			default:
				b.carry(p, b.land, spot())
			}
			value := []float32{r.Float32(), r.Float32(), float32(math.NaN()), -1, 7}[r.IntN(5)]
			x.show(b.s, b.land, middle, gain, keep, text.Plain(fmt.Sprint("Title ", i/7)), value)
			for name, p := range b.people {
				away := apart(p.Body.Pos, middle)
				want := !p.Dead() && b.ents.Level(p.Entity) == b.land.Level && (away < gain || expected[name] && away < keep)
				if want != expected[name] {
					shown++
				}
				expected[name] = want
				list := b.bars(p)
				if (len(list) == 1) != want || len(list) > 1 {
					b.t.Fatalf("%s is %.1f away and has %d bars", name, away, len(list))
				}
				if want && (list[0].Title != x.title || list[0].Value != x.value || list[0].Color != 5 || list[0].Style != 2 || list[0].Flags != 1) {
					b.t.Fatalf("%s sees %+v instead of %+v", name, list[0], x)
				}
			}
			if len(x.viewers) > len(b.people) {
				b.t.Fatalf("%d viewers, but only %d players", len(x.viewers), len(b.people))
			}
			if r.IntN(40) == 0 {
				x.hide(b.s)
				x.hide(b.s)
				clear(expected)
				taken++
			}
			b.pass(1)
		}
		if shown < 100 || taken < 5 {
			b.t.Errorf("only %d changes and %d times without a bar", shown, taken)
		}
		x.hide(b.s)
	})
}

func TestBarsAreQuietWithoutNews(t *testing.T) {
	eachVersion(t, func(b *lab) {
		p := b.join("Anna", at(0.5, 64, 0.5))
		x := &bar{}
		for range 20 {
			x.show(b.s, b.land, p.Body.Pos, 10, 10, command.Translate("entity.minecraft.wither"), 0.5)
			b.pass(1)
		}
		if told := p.Client.(*client).told; told != 1 {
			b.t.Errorf("%d messages for a bar that stays the same", told)
		}
		x.hide(b.s)
	})
}
