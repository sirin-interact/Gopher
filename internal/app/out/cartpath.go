package out

import "github.com/sirin-interact/gopher/internal/domain/geom"

// CartPath is the way of a minecart since the last one, in a world with the experiment for minecarts. It takes the place of all other
// messages about its position and speed.
type CartPath struct {
	base
	ID    int32
	Steps []CartStep
}

// CartStep is a straight piece of the way.
type CartStep struct {
	Pos, Vel geom.Vec3
	Rot      geom.Rot
	Weight   float32 // its length, which says how much of the time it takes
}
