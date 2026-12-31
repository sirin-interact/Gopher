package places

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item/itemtest"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestPackKinds has a chunk with every state of a version, once as it arrives and once built block by block.
func TestPackKinds(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		l := newLand(t, d, 0)
		kinds := make([]registry.ID, len(d.States))
		for i := range kinds {
			kinds[i] = registry.None
		}
		all := 0
		for kind, states := range d.Interests {
			all += len(states)
			if len(states) == 0 {
				t.Errorf("%s has no blocks", l.book.names.Key(registry.ID(kind)))
			}
			for _, s := range states {
				kinds[s] = registry.ID(kind)
			}
		}
		equal(t, "states of places", all, 496)
		check := func(p geom.ChunkPos) {
			t.Helper()
			c := l.world.Column(p)
			equal(t, "places", len(l.chunks[p].places), all)
			for s, want := range kinds {
				if got, _ := l.At(spot(c, 1+s/world.Volume, s%world.Volume)); got.Kind != want {
					t.Errorf("%s is %d, want %d", d.AppendState(nil, registry.State(s)), got.Kind, want)
				}
			}
		}
		full := l.world.Dim.NewColumn(geom.ChunkPos{X: 1})
		for i := range (len(kinds) + world.Volume - 1) / world.Volume {
			var cells [world.Volume]uint16
			for n := range cells {
				if s := i*world.Volume + n; s < len(kinds) {
					cells[n] = uint16(s)
				}
			}
			if err := full.Fill(i+1, &cells); err != nil {
				t.Fatal(err)
			}
		}
		l.come(full)
		check(full.Pos)
		empty := l.come(l.world.Dim.NewColumn(geom.ChunkPos{X: 2}))
		for s := range kinds {
			l.world.Set(spot(empty, 1+s/world.Volume, s%world.Volume), registry.State(s))
		}
		l.Follow()
		check(empty.Pos)
	})
}

func TestPackSeats(t *testing.T) {
	eachVersion(t, func(t *testing.T, d *registry.Data) {
		b := NewBook(d)
		var table struct {
			Name       []string `json:"name"`
			MaxTickets []uint8  `json:"max_tickets"`
		}
		itemtest.Table(t, d, "poi_type", &table)
		equal(t, "kinds", len(table.Name), len(d.Interests))
		for i, name := range table.Name {
			kind := d.ID(interests, key.MC(name))
			if kind == registry.None {
				t.Fatalf("no kind %s", name)
			}
			equal(t, "seats of "+name, b.Seats(kind), table.MaxTickets[i])
		}
		known := make([]key.Key, 0, len(seats))
		for name := range seats {
			known = append(known, name)
		}
		equal(t, "kinds of a village", b.Set("#minecraft:village"), b.Set(known...))
		equal(t, "beds that nobody can take", len(b.barred), 0)
		_, limited := d.TagsOf("minecraft:block")[restful]
		equal(t, "has a tag of beds", limited, d.Version.Name >= "26.3")
	})
}
