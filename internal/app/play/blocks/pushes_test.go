package blocks

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// frail lets a hit on a being change the blocks around it, as a plugin may.
type frail struct {
	*crowd
	told []string
}

func (f *frail) Blow(e *entity.Entity, damage key.Key, amount float32, by, direct *entity.Entity, from *geom.Vec3) bool {
	if unfeeling(e) {
		return true
	}
	f.told = append(f.told, fmt.Sprint(e.ID, damage, amount))
	at, s := e.Body.Pos.Block(), f.scene
	s.l.world.Set(p3(at.X, at.Y+1, at.Z), s.state([]string{"stone", "air"}[len(f.told)%2]))
	return len(f.told)%5 != 0
}

// pushPlainly is what hurtNear does to beings without limbs, with a look of its own for each.
func (l *level) pushPlainly(x *explosion) map[entity.ID]geom.Vec3 {
	reach, pushed := float64(x.power)*2, map[entity.ID]geom.Vec3{}
	low, high := x.at.Minus(geom.Vec3{X: reach + 1, Y: reach + 1, Z: reach + 1}).Block(), x.at.Plus(geom.Vec3{X: reach + 1, Y: reach + 1, Z: reach + 1}).Block()
	var near []being
	l.Ents.InBox(geom.AABB{Min: low.Corner(), Max: high.Corner()}, func(e being) bool {
		near = append(near, e)
		return true
	})
	for _, e := range near {
		who, at := l.b.env.Beings.Describe(e), e.Body.Pos
		share := at.Minus(x.at)
		far := math.Sqrt(squared(share.X, share.Y, share.Z)) / reach
		if far > 1 {
			continue
		}
		dx, dy, dz := at.X-x.at.X, float64(who.Eyes)+at.Y-x.at.Y, at.Z-x.at.Z
		if _, tnt := e.Logic.(*Primed); tnt {
			dy = at.Y - x.at.Y
		}
		n, force := math.Sqrt(squared(dx, dy, dz)), (1-far)*l.exposure(x.at, e.Body.Box())
		if n == 0 || (x.gust == 0 || x.harm != "") && !l.blow(x, e, force) {
			continue
		}
		if x.gust != 0 {
			force *= float64(x.gust)
		}
		pushed[e.ID] = geom.Vec3{X: dx / n * force, Y: dy / n * force, Z: dz / n * force}.Times(1 - who.Firm)
	}
	return pushed
}

func TestPiledBeingsArePushedLikeSingleOnes(t *testing.T) {
	pushes, piled := 0, 0
	for seed := range uint64(60) {
		blast := func(plainly bool) (map[entity.ID]geom.Vec3, []string) {
			f := &frail{}
			s := newScene(t, func(e *Env) { f.crowd = e.Beings.(*crowd); e.Beings = f })
			r := dice(seed)
			s.rough(r)
			x := &explosion{at: geom.Vec3{X: 0.5, Y: 20.06, Z: 0.5}, power: 2 + r.Float32()*4}
			switch seed % 4 {
			case 1:
				x.gust = 1.5
			case 2:
				x.gust, x.harm = -1, "minecraft:wind_charge"
			}
			s.fill(p3(-2, 19, -2), p3(2, 21, 2), "air")
			var places [4]geom.Vec3
			for i := range places {
				places[i] = geom.Vec3{X: r.Float64()*8 - 4, Y: 18 + r.Float64()*5, Z: r.Float64()*8 - 4}
			}
			var last geom.Vec3
			for range 60 {
				at := places[r.IntN(len(places))]
				if at == last {
					piled++
				}
				switch last = at; r.IntN(8) {
				case 0:
					s.crowd.add("cow", at)
				case 1:
					s.crowd.add("item", at).Logic = &lying{item.Stack{Item: 1, Count: 1}}
				case 2:
					s.crowd.Spawn(nil, s.b.known.falling, at, geom.Vec3{}, &Falling{})
				default:
					s.crowd.Spawn(nil, s.b.known.primed, at, geom.Vec3{}, &Primed{})
				}
			}
			if plainly {
				return s.l.pushPlainly(x), f.told
			}
			return s.l.hurtNear(x), f.told
		}
		got, told := blast(false)
		want, wanted := blast(true)
		if !slices.Equal(told, wanted) {
			t.Fatalf("seed %d: hurt %v, want %v", seed, told, wanted)
		}
		for id := range entity.ID(61) {
			if g, w := fmt.Sprint(got[id]), fmt.Sprint(want[id]); g != w {
				t.Errorf("seed %d: %d is pushed by %v, want %v", seed, id, g, w)
			}
		}
		pushes += len(got)
	}
	if pushes < 1000 || piled < 1000 {
		t.Errorf("only %d pushes and %d in one place", pushes, piled)
	}
}
