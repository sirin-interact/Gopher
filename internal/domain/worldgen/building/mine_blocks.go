package building

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const mineLoot = "minecraft:chests/abandoned_mineshaft"

// miner builds the pieces of a mineshaft. It leaves the wood of others as it is. Its states are read when the piece begins.
type miner struct {
	*pen
	air, planks, log, fence uint16
	fenceWest, fenceEast    uint16 // the fence of a support, turned to its side
	torchSouth, torchNorth  uint16 // a torch that looks away from the support
	rail, railEastWest      uint16
	chain, web              uint16
}

// minePiece is a hall of a mineshaft.
type minePiece struct {
	*hall
	exits [][6]int32 // of the first room
}

func (h *minePiece) place(j *job) {
	k, p := &j.p.known, j.pen(h.hall)
	m := &miner{
		pen: p, air: k.caveAir, chain: k.ironChain, web: k.cobweb, rail: k.rail,
		railEastWest: p.with(k.rail, block.Shape, block.RailEastWest),
		torchSouth:   p.toward(k.wallTorch, geom.South), torchNorth: p.toward(k.wallTorch, geom.North),
	}
	if h.value("MST") == int32(1) {
		m.planks, m.log, m.fence = k.darkOakPlanks, k.darkOakLog, k.darkOakFence
		m.fenceWest, m.fenceEast = p.with(k.darkOakFence, block.West, 1), p.with(k.darkOakFence, block.East, 1)
	} else {
		m.planks, m.log, m.fence = k.oakPlanks, k.oakLog, k.oakFence
		m.fenceWest, m.fenceEast = p.with(k.oakFence, block.West, 1), p.with(k.oakFence, block.East, 1)
	}
	a := j.a
	p.wood = [4]registry.ID{a.Block(m.planks), a.Block(m.log), a.Block(m.fence), a.Block(m.chain)}
	if m.flooded(h.box) {
		return
	}
	switch h.kind {
	case mineRoom:
		m.room(h)
	case mineCorridor:
		m.corridor(h.hall)
	case mineCrossing:
		m.crossing(h.box)
	case mineStairs:
		m.fill(0, 5, 0, 2, 7, 1, m.air)
		m.fill(0, 0, 7, 2, 2, 8, m.air)
		for i := range int32(5) {
			low := 5 - i
			if i < 4 {
				low--
			}
			m.fill(0, low, 2+i, 2, 7-i, 2+i, m.air)
		}
	}
}

func (h *hall) value(name string) any {
	for _, f := range h.more {
		if f.name == name {
			return f.value
		}
	}
	return nil
}

// flooded reports whether a piece would touch water or lava, or lies where no mineshaft may be.
func (m *miner) flooded(b Box) bool {
	a, c := m.a, &m.box
	x0, y0, z0 := max(b.X0-1, c.X0), max(b.Y0-1, c.Y0), max(b.Z0-1, c.Z0)
	x1, y1, z1 := min(b.X1+1, c.X1), min(b.Y1+1, c.Y1), min(b.Z1+1, c.Z1)
	if m.p.noMines[a.Biome((x0+x1)/2, (y0+y1)/2, (z0+z1)/2)] {
		return true
	}
	wet := func(x, y, z int32) bool { return a.Is(a.Get(x, y, z), registry.Liquid) }
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			if wet(x, y0, z) || wet(x, y1, z) {
				return true
			}
		}
		for y := y0; y <= y1; y++ {
			if wet(x, y, z0) || wet(x, y, z1) {
				return true
			}
		}
	}
	for z := z0; z <= z1; z++ {
		for y := y0; y <= y1; y++ {
			if wet(x0, y, z) || wet(x1, y, z) {
				return true
			}
		}
	}
	return false
}

func (m *miner) room(h *minePiece) {
	b := h.box
	m.fill(b.X0, b.Y0+1, b.Z0, b.X1, min(b.Y0+3, b.Y1), b.Z1, m.air)
	for _, e := range h.exits {
		m.fill(e[0], e[4]-2, e[2], e[3], e[4], e[5], m.air)
	}
	y0 := b.Y0 + 4
	wide, tall, deep := float32(b.X1-b.X0+1), float32(b.Y1-y0+1), float32(b.Z1-b.Z0+1)
	mx, mz := float32(b.X0)+wide/2, float32(b.Z0)+deep/2
	for y := y0; y <= b.Y1; y++ {
		dy := float32(y-y0) / tall
		for x := b.X0; x <= b.X1; x++ {
			dx := (float32(x) - mx) / float32(wide*0.5)
			for z := b.Z0; z <= b.Z1; z++ {
				dz := (float32(z) - mz) / float32(deep*0.5)
				if float32(dx*dx)+float32(dy*dy)+float32(dz*dz) <= 1.05 {
					m.put(m.air, x, y, z)
				}
			}
		}
	}
}

func (m *miner) crossing(b Box) {
	if b.tall() > 3 {
		m.fill(b.X0+1, b.Y0, b.Z0, b.X1-1, b.Y0+2, b.Z1, m.air)
		m.fill(b.X0, b.Y0, b.Z0+1, b.X1, b.Y0+2, b.Z1-1, m.air)
		m.fill(b.X0+1, b.Y1-2, b.Z0, b.X1-1, b.Y1, b.Z1, m.air)
		m.fill(b.X0, b.Y1-2, b.Z0+1, b.X1, b.Y1, b.Z1-1, m.air)
		m.fill(b.X0+1, b.Y0+3, b.Z0+1, b.X1-1, b.Y0+3, b.Z1-1, m.air)
	} else {
		m.fill(b.X0+1, b.Y0, b.Z0, b.X1-1, b.Y1, b.Z1, m.air)
		m.fill(b.X0, b.Y0, b.Z0+1, b.X1, b.Y1, b.Z1-1, m.air)
	}
	for _, c := range [4][2]int32{{b.X0 + 1, b.Z0 + 1}, {b.X0 + 1, b.Z1 - 1}, {b.X1 - 1, b.Z0 + 1}, {b.X1 - 1, b.Z1 - 1}} {
		if !m.a.IsAir(m.get(c[0], b.Y1+1, c[1])) {
			m.fill(c[0], b.Y0, c[1], c[0], b.Y1, c[1], m.planks)
		}
	}
	for x := b.X0; x <= b.X1; x++ {
		for z := b.Z0; z <= b.Z1; z++ {
			m.floor(x, b.Y0-1, z)
		}
	}
}

// floor puts planks where nobody could stand.
func (m *miner) floor(x, y, z int32) {
	if !m.covered(x, y, z) {
		return
	}
	x, y, z = m.where(x, y, z)
	if !m.a.Table.Sturdy(registry.State(m.a.Get(x, y, z)), geom.Up, block.Full) {
		m.a.Set(x, y, z, m.planks)
	}
}

func (m *miner) corridor(h *hall) {
	r := m.r
	sections, _ := h.value("Num").(int32)
	end := sections*5 - 1
	m.fill(0, 0, 0, 2, 1, end, m.air)
	m.loosely(0.8, 0, 2, 0, 2, 2, end, m.air, m.air, false)
	webs := h.has("sc")
	if webs {
		m.loosely(0.6, 0, 0, 0, 2, 1, end, m.web, m.air, true)
	}
	for i := range sections {
		z := 2 + i*5
		m.support(z)
		m.cobweb(0.1, 0, 2, z-1)
		m.cobweb(0.1, 2, 2, z-1)
		m.cobweb(0.1, 0, 2, z+1)
		m.cobweb(0.1, 2, 2, z+1)
		m.cobweb(0.05, 0, 2, z-2)
		m.cobweb(0.05, 2, 2, z-2)
		m.cobweb(0.05, 0, 2, z+2)
		m.cobweb(0.05, 2, 2, z+2)
		if r.IntN(100) == 0 {
			m.cart(2, 0, z-1)
		}
		if r.IntN(100) == 0 {
			m.cart(0, 0, z+1)
		}
		if webs && !h.spent.Load() {
			at := z - 1 + r.IntN(3)
			if x, y, k := m.where(1, 0, at); m.box.has(x, y, k) && m.covered(1, 0, at) {
				h.spent.Store(true)
				m.spawner(x, y, k, "cave_spider")
			}
		}
	}
	for x := range int32(3) {
		for z := int32(0); z <= end; z++ {
			m.floor(x, -1, z)
		}
	}
	m.pillars(2)
	if sections > 1 {
		m.pillars(end - 2)
	}
	if h.has("hr") {
		for z := int32(0); z <= end; z++ {
			if s := m.get(1, -1, z); m.a.IsAir(s) || !m.a.Is(s, registry.SolidRender) {
				continue
			}
			chance := float32(0.9)
			if m.covered(1, 0, z) {
				chance = 0.7
			}
			m.maybe(chance, 1, 0, z, m.rail)
		}
	}
}

// loosely fills a box by chance, with other blocks at its sides than inside.
func (m *miner) loosely(chance float32, x0, y0, z0, x1, y1, z1 int32, edge, inside uint16, below bool) {
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				if m.r.Float() > chance || below && !m.covered(x, y, z) {
					continue
				}
				if y == y0 || y == y1 || x == x0 || x == x1 || z == z0 || z == z1 {
					m.put(edge, x, y, z)
				} else {
					m.put(inside, x, y, z)
				}
			}
		}
	}
}

func (m *miner) support(z int32) {
	for x := range int32(3) {
		if m.a.IsAir(m.get(x, 3, z)) {
			return
		}
	}
	m.fill(0, 0, z, 0, 1, z, m.fenceWest)
	m.fill(2, 0, z, 2, 1, z, m.fenceEast)
	if m.r.IntN(4) == 0 {
		m.put(m.planks, 0, 2, z)
		m.put(m.planks, 2, 2, z)
		return
	}
	m.fill(0, 2, z, 2, 2, z, m.planks)
	m.maybe(0.05, 1, 2, z-1, m.torchSouth)
	m.maybe(0.05, 1, 2, z+1, m.torchNorth)
}

func (m *miner) cobweb(chance float32, x, y, z int32) {
	if !m.covered(x, y, z) || m.r.Float() >= chance {
		return
	}
	wx, wy, wz := m.where(x, y, z)
	n := 0
	for f := geom.Down; f <= geom.East; f++ {
		b := block.Next(geom.BlockPos{X: wx, Y: wy, Z: wz}, f)
		if m.box.has(b.X, b.Y, b.Z) && m.a.Table.Sturdy(registry.State(m.a.Get(b.X, b.Y, b.Z)), block.Opposite(f), block.Full) {
			if n++; n >= 2 {
				m.put(m.web, x, y, z)
				return
			}
		}
	}
}

func (m *miner) cart(x, y, z int32) {
	wx, wy, wz := m.where(x, y, z)
	if !m.box.has(wx, wy, wz) || !m.a.IsAir(m.a.Get(wx, wy, wz)) || m.a.IsAir(m.a.Get(wx, wy-1, wz)) {
		return
	}
	s := m.rail
	if !m.r.Bool() {
		s = m.railEastWest
	}
	m.put(s, x, y, z)
	fx, fz := float64(wx)+0.5, float64(wz)+0.5
	m.a.PutBody(fx, fz, nbt.NewCompound().Put("id", "minecraft:chest_minecart").Put("Pos", nbt.NewList(nbt.Double, fx, float64(wy)+0.5, fz)).
		Put("LootTable", mineLoot).Put("LootTableSeed", m.r.Long()))
}

// pillars hold a floor of planks from below, or chains from above.
func (m *miner) pillars(z int32) {
	for _, x := range [2]int32{0, 2} {
		if m.a.Block(m.get(x, -1, z)) == m.a.Block(m.planks) {
			m.pillar(x, -1, z)
		}
	}
}

func (m *miner) pillar(x, y, z int32) {
	a := m.a
	x, y, z = m.where(x, y, z)
	if !m.box.has(x, y, z) {
		return
	}
	column := func(s uint16, from, to int32) {
		for ; from < to; from++ {
			a.Set(x, from, z, s)
		}
	}
	lava := a.Block(m.p.known.lava)
	for i, down, up := int32(1), true, true; down || up; i++ {
		if down {
			s := a.Get(x, y-i, z)
			free := m.p.soft.Has(s) && a.Block(s) != lava
			if !free && a.Table.Sturdy(registry.State(s), geom.Up, block.Full) {
				column(m.log, y-i+1, y)
				return
			}
			down = i <= 20 && free && y-i > a.Bottom+1
		}
		if up {
			s := a.Get(x, y+i, z)
			free := m.p.soft.Has(s)
			if !free && a.Table.Sturdy(registry.State(s), geom.Down, block.Center) && !m.p.falls.Has(s) {
				a.Set(x, y+1, z, m.fence)
				column(m.chain, y+2, y+i)
				return
			}
			up = i <= 50 && free && y+i < a.Top-1
		}
	}
}
