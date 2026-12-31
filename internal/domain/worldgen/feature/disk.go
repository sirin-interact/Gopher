package feature

import "github.com/sirin-interact/gopher/internal/domain/worldgen/random"

func init() { kinds["disk"] = (*Book).disk }

// disk replaces what it may in a flat round of ground. In 140 disks of the game every block inside of the radius changed, and none outside.
type disk struct {
	of     provider
	target predicate
	radius ints
	half   int32
}

func (b *Book) disk(o *object) (Feature, error) {
	d := &disk{of: b.providerOf(o, "state_provider"), target: b.predicateOf(o, "target", nil), radius: o.ints("radius"), half: o.integer("half_height")}
	return d, o.end()
}

func (d *disk) Place(a *Area, r random.Source, x, y, z int32) bool {
	radius, some := d.radius.draw(r), false
	for dz := -radius; dz <= radius; dz++ {
		for dx := -radius; dx <= radius; dx++ {
			if dx*dx+dz*dz > radius*radius {
				continue
			}
			for py := y + d.half; py >= y-d.half; py-- {
				if !d.target.test(a, x+dx, py, z+dz) {
					continue
				}
				if s, ok := d.of.at(a, r, x+dx, py, z+dz); ok {
					a.Set(x+dx, py, z+dz, s)
					some = true
				}
			}
		}
	}
	return some
}
