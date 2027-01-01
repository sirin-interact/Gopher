package feature

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["bamboo"] = (*Book).bamboo }

// bamboo is a stem with leaves at its top, sometimes in a round patch of podzol. 788 stems and 676 patches told how high and how wide.
// In 1.21.11 the ten blocks of #dirt become podzol, and 22 other kinds of ground do not (519 stems, src/measure/old_bam.py of the oracle).
type bamboo struct {
	chance float32 // of podzol
	stem   State
	top    [3]State // from the highest block down
	podzol State
	soil   *Set
}

func (b *Book) bamboo(o *object) (Feature, error) {
	f := &bamboo{chance: float32(o.number("probability")), soil: b.group("beneath_bamboo_podzol_replaceable", "#dirt")}
	for name, to := range map[string]*State{
		"minecraft:bamboo[age=1,leaves=none,stage=0]":  &f.stem,
		"minecraft:bamboo[age=1,leaves=large,stage=1]": &f.top[0],
		"minecraft:bamboo[age=1,leaves=large,stage=0]": &f.top[1],
		"minecraft:bamboo[age=1,leaves=small,stage=0]": &f.top[2],
		"minecraft:podzol[snowy=false]":                &f.podzol,
	} {
		s, err := b.Parse(name)
		o.fail(err)
		*to = s
	}
	return f, o.end()
}

func (f *bamboo) Place(a *Area, r random.Source, x, y, z int32) bool {
	if !a.IsAir(a.Get(x, y, z)) {
		return false
	}
	if !a.survives(f.stem, x, y, z) {
		return true
	}
	height := r.IntN(12) + 5
	if r.Float() < f.chance {
		wide := r.IntN(4) + 1
		for dx := -wide; dx <= wide; dx++ {
			for dz := -wide; dz <= wide; dz++ {
				if dx*dx+dz*dz > wide*wide {
					continue
				}
				if h := a.Height(Surface, x+dx, z+dz) - 1; f.soil.Has(a.Get(x+dx, h, z+dz)) {
					a.Set(x+dx, h, z+dz, f.podzol)
				}
			}
		}
	}
	top := y
	for ; top < y+height && a.IsAir(a.Get(x, top, z)); top++ {
		a.Set(x, top, z, f.stem)
	}
	if top-y >= 3 {
		for i, s := range f.top {
			a.Set(x, top-int32(i), z, s)
		}
	}
	return true
}
