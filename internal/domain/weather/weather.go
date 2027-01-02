// Package weather knows how warm it is at a place, and so where it snows and where it rains.
package weather

import (
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Where the numbers in this file come from: the class of the game that knows the temperature was given noises of ours, which write down what they
// are asked and answer what we choose. So each number was solved from answers, or found by halving down to two floats beside each other; nothing was
// put in to be confirmed. The ways of rounding were counted: the one here is right for every answer, all others for fewer. 26.4.1, 26.3, 26.2,
// 26.1.2 and 1.21.11 answer alike.

// Freezing is the temperature below which snow falls and water freezes. From it on it rains. Found by halving at 900 places.
const Freezing = 0.15

// Climate is what a biome says about its weather.
type Climate struct {
	Wet    bool // rain or snow falls
	Warmth float32
	Frozen bool // a frozen sea, which has warmer spots
}

// Of reads the climate of a biome. Without values it is a mild place where nothing falls.
func Of(biome *nbt.Compound) Climate {
	if biome == nil {
		return Climate{Warmth: 1}
	}
	var c Climate
	c.Wet, _ = biome.Bool("has_precipitation")
	warmth, _ := biome.Float64("temperature")
	c.Warmth = float32(warmth)
	how, _ := biome.String("temperature_modifier")
	c.Frozen = how == "frozen"
	return c
}

// At returns how warm it is at a place. From 18 blocks above the sea on it gets colder with the height, by 1/800 for a block, here up to 8 blocks
// earlier and there as much later. Some spots of a frozen sea are as warm as 0.2, whatever the biome says. Snow, ice and cauldrons ask for their own
// block. Clients only hear that it rains, and what the biomes and the sea are like.
func (c Climate) At(x, y, z, sea int32) float32 {
	t := c.Warmth
	if c.Frozen && warmSpot(float64(x), float64(z)) {
		t = 0.2
	}
	if y > sea+17 {
		// the place is divided as a float: far out that is another number than in 64 bits
		uneven := float32(float32(heights().at(float64(float32(x)/8), float64(float32(z)/8))) * 8)
		t -= float32((uneven+float32(y)-float32(sea+17))*0.05) / 40
	}
	return t
}

// Snows reports whether it is cold enough for snow and ice at a place.
func (c Climate) Snows(x, y, z, sea int32) bool { return c.Wet && c.At(x, y, z, sea) < Freezing }

// Rains reports whether what falls on a place is rain.
func (c Climate) Rains(x, y, z, sea int32) bool { return c.Wet && c.At(x, y, z, sea) >= Freezing }

// The noises are the same in every world. They are made once, and then only read. Their seeds are the only ones below 2,000,000 that give the
// answers of the game.
var (
	heights = sync.OnceValue(func() *noise { return newNoise(newNumbers(1234)) })
	patches = sync.OnceValue(func() *noise { return newNoise(newNumbers(2345)) })
	frozen  = sync.OnceValue(func() [3]*noise {
		r := newNumbers(3456)
		return [3]*noise{newNoise(r), newNoise(r), newNoise(r)}
	})
)

// warmSpot tells where a frozen sea stays open. Three layers make the wide noise, each twice as wide and twice as strong as the one before.
func warmSpot(x, z float64) bool {
	wide := float32(0)
	for i, n := range frozen() {
		share, scale := float32(float64(int(1)<<i)/7), 0.05/float64(int(1)<<i)
		wide += float32(share * float32(n.at(x*scale, z*scale)))
	}
	return open(wide, float32(patches().at(x*0.2, z*0.2)), float32(patches().at(x*0.09, z*0.09)))
}

// open tells from the answers of the three noises whether a spot is warm: they were halved to 1,024 edges, which all lie on these two limits.
func open(wide, near, far float32) bool {
	return float64(float32(wide*7))+float64(near) < 0.3 && float64(far) < 0.8
}
