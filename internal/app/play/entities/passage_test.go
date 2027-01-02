package entities

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestOthersDecideWhereWaysLead(t *testing.T) {
	everyVersion(t, func(t *testing.T, b *lab) {
		b.place(-16, 60, -16, 16, 63, 16, "stone")
		b.place(4, 64, -16, 4, 67, 16, "stone")
		b.join("Anna", 0.5, 64, 8.5)
		door := func(open string) {
			b.place(4, 64, 0, 4, 64, 0, "oak_door[facing=west,half=lower,open="+open+"]")
			b.place(4, 65, 0, 4, 65, 0, "oak_door[facing=west,half=upper,open="+open+"]")
		}
		reaches := func(e *entity.Entity) bool {
			way, ok := b.FindWay(e, geom.Vec3{X: 8.5, Y: 64, Z: 0.5}, 0)
			return ok && way.Reaches
		}
		for _, c := range []struct {
			kind         string
			closed, open bool
		}{{"cow", false, true}, {"villager", true, true}} {
			e, _ := b.put(c.kind, 0.5, 64, 0.5)
			b.pass(2)
			b.Mute(e, 0, true)
			usual := Passage{Closed: c.closed, Open: c.open, Floats: true}
			equal(t, "where a "+c.kind+" goes", b.PassageOf(e), usual)
			for _, x := range []Passage{usual, {Closed: !c.closed, Open: c.open}, {Closed: c.closed, Open: !c.open}} {
				if x != usual {
					b.SetPassage(e, x)
				}
				equal(t, "kept", b.PassageOf(e), x)
				door("false")
				equal(t, c.kind+" through a closed door", reaches(e), x.Closed)
				door("true")
				equal(t, c.kind+" through an open door", reaches(e), x.Open)
			}
			b.exit(e, entity.Discarded)
		}

		b.place(4, 64, -16, 4, 67, 16, "air")
		b.place(2, 61, -16, 6, 63, 16, "water")
		e, _ := b.put("cow", 0.5, 64, 0.5)
		b.pass(2)
		b.Mute(e, 0, true)
		dives := func() bool {
			way, ok := b.FindWay(e, geom.Vec3{X: 4.5, Y: 61, Z: 0.5}, 0)
			return ok && way.Reaches
		}
		equal(t, "one that floats gets to the bottom", dives(), false)
		b.SetPassage(e, Passage{Open: true})
		equal(t, "one that does not float gets to the bottom", dives(), true)
	})
}
