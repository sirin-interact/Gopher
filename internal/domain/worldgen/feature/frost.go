package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

func init() { kinds["freeze_top_layer"] = (*Book).frost }

// frost covers a chunk with snow where it is cold, and turns open water into ice.
type frost struct {
	water, ice, snow State
	white            []State // by state, how the ground looks below snow, or 0 for the same
}

func (b *Book) frost(o *object) (Feature, error) {
	f := &frost{white: make([]State, len(b.Data.States))}
	var err error
	f.water, err = b.Parse("minecraft:water[level=0]")
	o.fail(err)
	f.ice, err = b.Parse("minecraft:ice")
	o.fail(err)
	f.snow, err = b.Parse("minecraft:snow[layers=1]")
	o.fail(err)
	for s := range f.white {
		if b.Value(State(s), "snowy") == "false" {
			f.white[s] = b.With(State(s), "snowy", "true")
		}
	}
	return f, o.end()
}

func (f *frost) Place(a *Area, _ random.Source, x, _, z int32) bool {
	for pz := z; pz < z+16; pz++ {
		for px := x; px < x+16; px++ {
			y := a.Height(Blocking, px, pz)
			if y <= a.Bottom || y >= a.Top {
				continue
			}
			ground := a.Get(px, y-1, pz)
			if ground == f.water && climate.Snows(a.Warm(a.Biome(px, y-1, pz), px, y-1, pz)) {
				a.Set(px, y-1, pz, f.ice)
				continue // nothing lies on fresh ice
			}
			if !a.IsAir(a.Get(px, y, pz)) || !climate.Snows(a.Warm(a.Biome(px, y, pz), px, y, pz)) || !a.survives(f.snow, px, y, pz) {
				continue
			}
			a.Set(px, y, pz, f.snow)
			if w := f.white[ground]; w != 0 {
				a.Set(px, y-1, pz, w)
			}
		}
	}
	return true
}
