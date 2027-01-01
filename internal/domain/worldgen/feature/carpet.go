package feature

import (
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// Measured with src/measure/pale_coin1.py to pale_coin12.py of the oracle, 64,000 coins of ten seeds in the overworld and 6,912 in the nether and
// the end, all the same. Not measured: whether structures throw coins of the same stream.

// sideCoins is the name of the stream of the coins that moss throws for its sides, of which only the hashes are known: they were computed from
// the coins. A chunk has one such stream for all its features and steps, which begins at its lowest corner at the height 0.
var sideCoins = random.Hidden{High: 0x801bc97bf768dab0, Low: 0x48c569aa46fb5065, Code: 1838972122}

// coin throws the next coin of the chunk in the middle.
func (a *Area) coin() bool {
	if !a.thrown {
		a.coins, a.thrown = sideCoins.Place(a.Seed, a.Oldest, a.X*16, 0, a.Z*16), true
	}
	return a.coins.Bool()
}

// mossCarpet is pale moss, which climbs up at the sides that are solid, and sometimes as high as two blocks.
type mossCarpet struct {
	block        registry.ID
	lower, upper [3][3][3][3]State // by side, from the north on: 0 for none, 1 for low, 2 for tall
	gives        *Set
}

func (b *Book) mossCarpet() *mossCarpet {
	s, err := b.Parse("minecraft:pale_moss_carpet")
	if err != nil {
		return nil // versions without it
	}
	m := &mossCarpet{block: b.Block(s), gives: b.givesWay()}
	heights := [3]string{"none", "low", "tall"}
	for n := range 3 {
		for e := range 3 {
			for so := range 3 {
				for w := range 3 {
					s := b.With(b.With(b.With(b.With(s, "north", heights[n]), "east", heights[e]), "south", heights[so]), "west", heights[w])
					m.lower[n][e][so][w], m.upper[n][e][so][w] = b.With(s, "bottom", "true"), b.With(s, "bottom", "false")
				}
			}
		}
	}
	return m
}

// put lets moss climb at each side where something holds it. Where it could be two blocks high, a coin decides. No number is drawn for the
// other sides, nor for any when something is above the moss.
func (m *mossCarpet) put(a *Area, x, y, z int32) {
	var low, up [4]int
	some := false
	above := m.gives.Has(a.Get(x, y+1, z))
	for i, side := range block.Sides {
		if !a.holds(x, y, z, side, block.Full) {
			continue
		}
		low[i] = 1
		if above && a.holds(x, y+1, z, side, block.Full) && a.coin() {
			low[i], up[i], some = 2, 1, true
		}
	}
	a.Set(x, y, z, m.lower[low[0]][low[1]][low[2]][low[3]])
	if some {
		a.Set(x, y+1, z, m.upper[up[0]][up[1]][up[2]][up[3]])
	}
}
