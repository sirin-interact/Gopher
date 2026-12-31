package building

// Box is a box of blocks, with both corners inside.
type Box struct{ X0, Y0, Z0, X1, Y1, Z1 int32 }

func (b Box) move(x, y, z int32) Box {
	return Box{b.X0 + x, b.Y0 + y, b.Z0 + z, b.X1 + x, b.Y1 + y, b.Z1 + z}
}

// with returns the smallest box that holds both.
func (b Box) with(c Box) Box {
	return Box{min(b.X0, c.X0), min(b.Y0, c.Y0), min(b.Z0, c.Z0), max(b.X1, c.X1), max(b.Y1, c.Y1), max(b.Z1, c.Z1)}
}

func (b Box) meets(c Box) bool {
	return b.X1 >= c.X0 && b.X0 <= c.X1 && b.Z1 >= c.Z0 && b.Z0 <= c.Z1 && b.Y1 >= c.Y0 && b.Y0 <= c.Y1
}

// holds reports whether the other box lies inside.
func (b Box) holds(c Box) bool {
	return b.X0 <= c.X0 && b.Y0 <= c.Y0 && b.Z0 <= c.Z0 && b.X1 >= c.X1 && b.Y1 >= c.Y1 && b.Z1 >= c.Z1
}

func (b Box) has(x, y, z int32) bool {
	return x >= b.X0 && x <= b.X1 && z >= b.Z0 && z <= b.Z1 && y >= b.Y0 && y <= b.Y1
}

func (b Box) tall() int32 { return b.Y1 - b.Y0 + 1 }

// size returns how many places a box has when it is not empty.
func (b Box) size() int {
	x, y, z := max(b.X1-b.X0+1, 0), max(b.Y1-b.Y0+1, 0), max(b.Z1-b.Z0+1, 0)
	return int(x * y * z)
}

// side reports whether a place lies in the box, from the side to the side, whatever its height is.
func (b Box) side(x, z int32) bool { return x >= b.X0 && x <= b.X1 && z >= b.Z0 && z <= b.Z1 }

// index returns the place of x, y and z in a box that holds them, counted by y, then z, then x, or -1.
func (b Box) index(x, y, z int32) int32 {
	if !b.has(x, y, z) {
		return -1
	}
	return (y-b.Y0)*(b.Z1-b.Z0+1)*(b.X1-b.X0+1) + (z-b.Z0)*(b.X1-b.X0+1) + x - b.X0
}

func (b Box) save() []int32 { return []int32{b.X0, b.Y0, b.Z0, b.X1, b.Y1, b.Z1} }

// encase returns the smallest box around all pieces.
func encase(l []Piece) Box {
	b := l[0].Box()
	for _, p := range l[1:] {
		b = b.with(p.Box())
	}
	return b
}
