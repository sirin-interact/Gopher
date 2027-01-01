package building

import (
	"encoding/json"
	"fmt"
	"math"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// spread scatters structures: one chunk in each square of so many chunks.
type spread struct {
	seed                int64
	spacing, separation int32
	salt                int32
	triangle            bool // two draws, so that the middle of the square is likelier
	frequency           float32
	method              string // how the frequency is drawn
	exclusion           *exclusion
	offset              [3]int32 // of the place that is told to who looks for it
}

// exclusion keeps structures away from those of another set.
type exclusion struct {
	set    string
	chunks int32
	other  placement
}

// placement decides in which chunks structures of a set may begin.
type placement interface{ begins(x, z int32) bool }

func floorDiv(a, b int32) int32 {
	q := a / b
	if a%b < 0 {
		q--
	}
	return q
}

// chunk returns the only chunk that comes into question in the square of a chunk.
func (s *spread) chunk(x, z int32) (int32, int32) {
	rx, rz := floorDiv(x, s.spacing), floorDiv(z, s.spacing)
	r := random.NewWorldGen(random.NewLegacy(0))
	r.SetLargeFeatureWithSalt(s.seed, rx, rz, s.salt)
	draw := func() int32 {
		n := s.spacing - s.separation
		if s.triangle {
			return (r.IntN(n) + r.IntN(n)) / 2
		}
		return r.IntN(n)
	}
	dx := draw()
	return rx*s.spacing + dx, rz*s.spacing + draw()
}

func (s *spread) begins(x, z int32) bool {
	if cx, cz := s.chunk(x, z); cx != x || cz != z {
		return false
	}
	return s.often(x, z) && (s.exclusion == nil || !s.exclusion.near(x, z))
}

func (s *spread) often(x, z int32) bool {
	if s.frequency >= 1 {
		return true
	}
	if s.frequency <= 0 { // none of the sets that the worlds of tem_lab.py switch off this way begins anywhere
		return false
	}
	r := random.NewWorldGen(random.NewLegacy(0))
	switch s.method {
	case "legacy_type_1":
		r.SetSeed(int64(x>>4^z>>4<<4) ^ s.seed)
		r.Int()
		return r.IntN(int32(1/s.frequency)) == 0
	case "legacy_type_2":
		r.SetLargeFeatureWithSalt(s.seed, x, z, 10387320)
		return r.Float() < s.frequency
	case "legacy_type_3":
		r.SetLargeFeatureSeed(s.seed, x, z)
		return r.Double() < float64(s.frequency)
	}
	r.SetLargeFeatureWithSalt(s.seed, s.salt, x, z)
	return r.Float() < s.frequency
}

func (e *exclusion) near(x, z int32) bool {
	for i := x - e.chunks; i <= x+e.chunks; i++ {
		for k := z - e.chunks; k <= z+e.chunks; k++ {
			if e.other.begins(i, k) {
				return true
			}
		}
	}
	return false
}

// rings puts a fixed number of structures around the middle of the world, for strongholds. Measured in worlds with tight rings: 583 of 583
// places without preferred biomes and 192 of 192 with them (mine_ring3.py and mine_ring5.py), by no other reading that was tried.
type rings struct {
	seed                    int64
	distance, spread, count int32
	preferred               []bool // by biome

	squares func() func(x, z, wide int32, out []uint16) // the biomes of the land
	all     []ringPlace                                 // from the middle outwards
	near    map[[2]int32][]int32                        // by squares of 16 chunks, those that may lie in one
}

// ringPlace is one of the places. A biome that is preferred moves it up to seven chunks away. To find that takes longer than making a chunk, and most of them are never come near to.
// So it is found when somebody asks for a chunk or a way that it may have to do with.
type ringPlace struct {
	from [2]int32 // the chunk before
	dice random.Source
	once sync.Once
	at   [2]int32 // the chunk in the end
}

// least returns how far from a block the middle of the chunk is at least, squared, before anybody has looked at the biomes.
func (h *ringPlace) least(x, z int32) int64 {
	far := func(chunk, from int32) int64 {
		d := int64(chunk)<<4 + 8 - int64(from)
		return max(max(d, -d)-ringMoves*16, 0)
	}
	dx, dz := far(h.from[0], x), far(h.from[1], z)
	return dx*dx + dz*dz
}

const (
	ringReach = 112 >> 2 // cells in each direction that are looked at
	ringWide  = 2*ringReach + 1
	ringMoves = 7 // chunks
)

func (r *rings) begins(x, z int32) bool {
	for _, i := range r.near[[2]int32{x >> 4, z >> 4}] {
		if r.place(i) == [2]int32{x, z} {
			return true
		}
	}
	return false
}

// place returns the chunk of one of them.
func (r *rings) place(i int32) [2]int32 {
	h := &r.all[i]
	h.once.Do(func() {
		h.at = h.from
		if x, z, ok := r.prefer(h.from[0]<<4+8, h.from[1]<<4+8, h.dice); ok {
			h.at = [2]int32{x >> 4, z >> 4}
		}
	})
	return h.at
}

// measure finds the chunks around which the structures lie.
func (r *rings) measure(land Land) {
	r.all, r.near, r.squares = make([]ringPlace, max(r.count, 0)), map[[2]int32][]int32{}, land.Squares
	d := random.NewLegacy(r.seed)
	angle := d.Double() * math.Pi * 2
	on, inRing, wide := int32(0), int32(0), r.spread
	for i := range r.count {
		far := float64(4*r.distance+r.distance*on*6) + float64((d.Double()-0.5)*(float64(r.distance)*2.5))
		x, z := int32(math.Floor(random.Cosine(angle)*far+0.5)), int32(math.Floor(random.Sine(angle)*far+0.5))
		r.put(i, x, z, d.Fork())
		angle += math.Pi * 2 / float64(wide)
		if inRing++; inRing == wide {
			on++
			inRing = 0
			wide += 2 * wide / (on + 1)
			wide = min(wide, r.count-i)
			angle += d.Double() * math.Pi * 2
		}
	}
}

// put says around which chunk one lies.
func (r *rings) put(i, x, z int32, dice random.Source) {
	r.all[i].from, r.all[i].dice = [2]int32{x, z}, dice
	for a := (x - ringMoves) >> 4; a <= (x+ringMoves)>>4; a++ {
		for b := (z - ringMoves) >> 4; b <= (z+ringMoves)>>4; b++ {
			r.near[[2]int32{a, b}] = append(r.near[[2]int32{a, b}], i)
		}
	}
}

// prefer looks for a biome within 112 blocks, each found one taking the place of the last with a chance that gets smaller.
func (r *rings) prefer(x, z int32, d random.Source) (fx, fz int32, ok bool) {
	square := make([]uint16, ringWide*ringWide)
	x, z = x>>2-ringReach, z>>2-ringReach
	r.squares()(x, z, ringWide, square)
	found := int32(0)
	for i, b := range square {
		if !r.preferred[b] {
			continue
		}
		if !ok || d.IntN(found+1) == 0 {
			fx, fz, ok = (x+int32(i)%ringWide)<<2, (z+int32(i)/ringWide)<<2, true
		}
		found++
	}
	return fx, fz, ok
}

// placement reads one.
func (p *Planner) placement(raw json.RawMessage) (placement, error) {
	var f struct {
		Type       string
		Spacing    int32
		Separation int32
		Salt       int32
		SpreadType string   `json:"spread_type"`
		Frequency  *float32 `json:"frequency"`
		Method     string   `json:"frequency_reduction_method"`
		Offset     [3]int32 `json:"locate_offset"`
		Distance   int32
		Spread     int32
		Count      int32
		Preferred  json.RawMessage `json:"preferred_biomes"`
		Exclusion  *struct {
			Chunks int32  `json:"chunk_count"`
			Set    string `json:"other_set"`
		} `json:"exclusion_zone"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		return nil, err
	}
	switch f.Type {
	case "minecraft:random_spread":
		if f.Spacing <= f.Separation {
			return nil, fmt.Errorf("a spacing of %d with a separation of %d", f.Spacing, f.Separation)
		}
		s := &spread{seed: p.seed, spacing: f.Spacing, separation: f.Separation, salt: f.Salt, triangle: f.SpreadType == "triangular", frequency: 1, method: f.Method, offset: f.Offset}
		if f.Frequency != nil {
			s.frequency = *f.Frequency
		}
		if f.Exclusion != nil {
			s.exclusion = &exclusion{set: f.Exclusion.Set, chunks: f.Exclusion.Chunks}
		}
		return s, nil
	case "minecraft:concentric_rings":
		of, err := p.biomes(f.Preferred)
		return &rings{seed: p.seed, distance: f.Distance, spread: f.Spread, count: f.Count, preferred: of}, err
	}
	return nil, fmt.Errorf("%w: the placement %q", ErrUnsupported, f.Type)
}
