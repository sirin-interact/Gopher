package cmds

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func idList(ids []entity.UUID) *nbt.List {
	list := nbt.NewList(nbt.IntArray)
	for _, id := range ids {
		list.Append(id.Ints())
	}
	return list
}

// barOps notes who hears what about bars.
type barOps struct{ said []string }

func (d *barOps) Show(p Player, m out.Message) {
	d.said = append(d.said, fmt.Sprint(p.Login(), " ", m.(*out.BossBar).Op))
}

func (d *barOps) ShowAll(to []Player, m out.Message) {
	for _, p := range to {
		d.Show(p, m)
	}
}

// Whatever plugins and commands do, a bar has the viewers that a plain search of the lists comes to, and tells who comes and goes.
func TestViewersOfBars(t *testing.T) {
	g, c := stageGame()
	shown := &barOps{}
	c.env.Display = shown
	var ids []entity.UUID
	for i := range 12 {
		p := g.join(fmt.Sprint("p", i), 0, 0, 0, 0)
		if ids = append(ids, p.body.UUID); i >= 9 {
			g.online = g.online[:9] // the last ones are away
		}
	}
	r := rand.New(rand.NewPCG(7, 8))
	some := func(most int) (list []entity.UUID) {
		for range r.IntN(most + 1) {
			list = append(list, ids[r.IntN(len(ids))])
		}
		return list
	}
	c.ChangeBar("a:b", nbt.NewCompound().PutBool(barFresh, true))
	b := c.barNamed("a:b")
	var viewers []entity.UUID
	for round := range 5000 {
		shown.said = nil
		change, next := nbt.NewCompound(), slices.Clone(viewers)
		if r.IntN(4) == 0 {
			next = some(12)
			change.Put("Players", idList(next))
		}
		if left := some(3); r.IntN(2) == 0 {
			next = slices.DeleteFunc(next, func(id entity.UUID) bool { return slices.Contains(left, id) })
			change.Put(barGo, idList(left))
		}
		if come := some(3); r.IntN(2) == 0 {
			for _, id := range come {
				if !slices.Contains(next, id) {
					next = append(next, id)
				}
			}
			change.Put(barCome, idList(come))
		}
		if r.IntN(3) == 0 {
			change.Put(barFilled, r.Float64())
		}
		var want []string
		for _, op := range []int{barProgress, barAdd, barRemove} {
			for _, p := range g.online {
				was, is := slices.Contains(viewers, p.Body().UUID), slices.Contains(next, p.Body().UUID)
				if op == barProgress && was && change.Has(barFilled) || op == barAdd && is && !was || op == barRemove && was && !is {
					want = append(want, fmt.Sprint(p.Login(), " ", op))
				}
			}
		}
		c.ChangeBar("a:b", change)
		if viewers = next; !slices.Equal(b.viewers.list, next) {
			t.Fatalf("round %d: %d viewers, want %d after %s", round, len(b.viewers.list), len(next), nbt.Format(change))
		}
		same(t, nbt.Format(change), shown.said, want...)
	}
}
