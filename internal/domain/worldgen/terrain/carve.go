package terrain

import (
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/angle"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// carverIntn is the r.Intn of the reference.
func carverIntn(r *random.Legacy, n uint32) int { return int(r.IntN(int32(n))) }

// The kinds of carver the game knows.
const (
	caveKind uint8 = iota
	canyonKind
)

// carverNumber is a number of a carver file: a plain number or a uniform or
// trapezoid distribution of it.
type carverNumber struct {
	kind uint8
	f    float32 // plain
	lo   float32 // uniform: lo + lfloat(r)*(hi-lo)
	hi   float32
	flat float32 // trapezoid: min + a*long + b*side
	long float32
	side float32
}

func (n carverNumber) draw(r *random.Legacy) float32 {
	switch n.kind {
	case 0:
		return n.f
	case 1:
		return float32(r.Float()*(n.hi-n.lo)) + n.lo
	case 2:
		a := r.Float()
		return n.lo + float32(a*n.long) + float32(r.Float()*n.side)
	}
	return 0
}

// UnmarshalJSON reads a plain number or a uniform or trapezoid distribution.
func (n *carverNumber) UnmarshalJSON(data []byte) error {
	var v float64
	if err := json.Unmarshal(data, &v); err == nil {
		n.kind, n.f = 0, float32(v)
		return nil
	}
	var o struct {
		Type         string   `json:"type"`
		MinInclusive *float64 `json:"min_inclusive"`
		MaxExclusive *float64 `json:"max_exclusive"`
		Min          *float64 `json:"min"`
		Max          *float64 `json:"max"`
		Plateau      *float64 `json:"plateau"`
	}
	if err := json.Unmarshal(data, &o); err != nil {
		return fmt.Errorf("the number %s", data)
	}
	switch o.Type {
	case "minecraft:uniform":
		if o.MinInclusive == nil || o.MaxExclusive == nil {
			return fmt.Errorf("the uniform %s misses a bound", data)
		}
		n.kind = 1
		n.lo, n.hi = float32(*o.MinInclusive), float32(*o.MaxExclusive)
	case "minecraft:trapezoid":
		if o.Min == nil || o.Max == nil || o.Plateau == nil {
			return fmt.Errorf("the trapezoid %s misses a bound", data)
		}
		n.kind = 2
		lo, hi, flat := float32(*o.Min), float32(*o.Max), float32(*o.Plateau)
		all := hi - lo
		side := (all - flat) / 2
		n.lo, n.long, n.side = lo, all-side, side
	case "":
		return fmt.Errorf("the number %s holds no type", data)
	default:
		return fmt.Errorf("the number %s is of an unknown type", data)
	}
	return nil
}

// Carver is one carver of a data pack, read once. The position of the carver
// in the list of its chunk and the world seed go into the seed of every stream
// it draws from.
type Carver struct {
	kind   uint8
	chance float32
	angles angle.Way
	digs   func(state uint16) bool // the blocks that can be dug, or nil for all but bedrock. All carvers of the game that meet have the same.

	yLo, yHi int32 // the heights the start of a carver is drawn between

	countLo, countHi int // the caves of one chunk

	hm, vm, floorN, roomVM, thickN carverNumber
	weirdBias                      bool
	startVM                        float64 // start_vertical_radius_multiplier, 1 when absent

	// the shape of a canyon
	smoothness      uint32
	yscale          float32
	defaultFactor   float32
	centerFactor    float32
	distN, hrfN     carverNumber
	canyonThickN    carverNumber
	canyonRotationN carverNumber
}

type rawShape struct {
	YScale                 *float64      `json:"y_scale"`
	Thickness              *carverNumber `json:"thickness"`
	DistanceFactor         *carverNumber `json:"distance_factor"`
	HorizontalRadiusFactor *carverNumber `json:"horizontal_radius_factor"`
	WidthSmoothness        *float64      `json:"width_smoothness"`
	VerticalRadiusDefault  *float64      `json:"vertical_radius_default_factor"`
	VerticalRadiusCenter   *float64      `json:"vertical_radius_center_factor"`
}

type rawCarver struct {
	Type  string `json:"type"`
	Digs  string `json:"replaceable"`
	Count *struct {
		MinInclusive *float64 `json:"min_inclusive"`
		MaxInclusive *float64 `json:"max_inclusive"`
	} `json:"count"`
	Y *struct {
		MinInclusive json.RawMessage `json:"min_inclusive"`
		MaxInclusive json.RawMessage `json:"max_inclusive"`
	} `json:"y"`
	Probability                *float64      `json:"probability"`
	HorizontalRadiusMultiplier *carverNumber `json:"horizontal_radius_multiplier"`
	VerticalRadiusMultiplier   *carverNumber `json:"vertical_radius_multiplier"`
	FloorLevel                 *carverNumber `json:"floor_level"`
	RoomVerticalRadius         *carverNumber `json:"room_vertical_radius_multiplier"`
	WeirdThicknessBias         *bool         `json:"weird_thickness_bias"`
	Thickness                  *carverNumber `json:"thickness"`
	StartVerticalRadius        *float64      `json:"start_vertical_radius_multiplier"`
	VerticalRotation           *carverNumber `json:"vertical_rotation"`
	Shape                      *rawShape     `json:"shape"`
	Leaves                     string        `json:"leaves"` // of older versions only, the air in the caves of the nether
}

// carverHeight reads a height, which may be a plain number or a height that
// counts from the lowest or the highest block.
func (w *World) carverHeight(raw json.RawMessage) (int32, error) {
	var v float64
	if err := json.Unmarshal(raw, &v); err == nil {
		return int32(v), nil
	}
	return w.anchor(raw)
}

// Carver returns the carver of a data pack, read from its file. A file with an
// unknown type or without a field the kind needs is an error.
func (w *World) Carver(id string) (*Carver, error) {
	data, err := w.files.JSON("carver", id)
	if err != nil {
		return nil, err
	}
	var raw rawCarver
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	c := Carver{angles: w.angles}
	switch strings.TrimPrefix(raw.Type, "minecraft:") {
	case "cave":
		c.kind = caveKind
	case "canyon":
		c.kind = canyonKind
	default:
		return nil, fmt.Errorf("%s: a carver of the unknown type %q", id, raw.Type)
	}
	if raw.Leaves != "" {
		if w.hollow, err = w.state(json.RawMessage(strconv.Quote(raw.Leaves))); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
	}
	missing := func(name string) error { return fmt.Errorf("%s: the carver has no %s", id, name) }
	if raw.Probability == nil {
		return nil, missing("probability")
	}
	c.chance = float32(*raw.Probability)
	if w.near > 0 { // the versions before 26.3 dig blocks with a tag only
		if raw.Digs == "" {
			return nil, missing("replaceable")
		}
		tags, ok := w.palette.(Tagged)
		if !ok {
			return nil, fmt.Errorf("%s: nobody knows the tag %s", id, raw.Digs)
		}
		if c.digs, err = tags.Tagged(raw.Digs); err != nil {
			return nil, fmt.Errorf("%s: %w", id, err)
		}
	}
	if raw.Y == nil || raw.Y.MinInclusive == nil || raw.Y.MaxInclusive == nil {
		return nil, missing("y")
	}
	if c.yLo, err = w.carverHeight(raw.Y.MinInclusive); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if c.yHi, err = w.carverHeight(raw.Y.MaxInclusive); err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	if c.kind == caveKind {
		if raw.Count == nil || raw.HorizontalRadiusMultiplier == nil || raw.VerticalRadiusMultiplier == nil || raw.FloorLevel == nil || raw.RoomVerticalRadius == nil || raw.Thickness == nil {
			return nil, missing("a field of the cave")
		}
		c.countLo, c.countHi = int(*raw.Count.MinInclusive), int(*raw.Count.MaxInclusive)
		c.hm, c.vm, c.floorN, c.roomVM, c.thickN = *raw.HorizontalRadiusMultiplier, *raw.VerticalRadiusMultiplier, *raw.FloorLevel, *raw.RoomVerticalRadius, *raw.Thickness
		c.weirdBias = raw.WeirdThicknessBias != nil && *raw.WeirdThicknessBias
		c.startVM = 1
		if raw.StartVerticalRadius != nil {
			c.startVM = *raw.StartVerticalRadius
		}
	}
	if c.kind == canyonKind {
		s := raw.Shape
		if s == nil || s.YScale == nil || s.Thickness == nil || s.DistanceFactor == nil || s.HorizontalRadiusFactor == nil || s.WidthSmoothness == nil || s.VerticalRadiusDefault == nil || s.VerticalRadiusCenter == nil || raw.VerticalRotation == nil {
			return nil, missing("a field of the shape")
		}
		c.smoothness = uint32(*s.WidthSmoothness)
		c.yscale, c.defaultFactor, c.centerFactor = float32(*s.YScale), float32(*s.VerticalRadiusDefault), float32(*s.VerticalRadiusCenter)
		c.distN, c.hrfN, c.canyonThickN = *s.DistanceFactor, *s.HorizontalRadiusFactor, *s.Thickness
		c.canyonRotationN = *raw.VerticalRotation
	}
	return &c, nil
}

// mask is one bit per block of a chunk by y<<8|z<<4|x from World.Bottom.
type mask struct {
	bits []uint64
}

func (m *mask) has(i int) bool { return m.bits[i>>6]&(1<<(i&63)) != 0 }
func (m *mask) set(i int)      { m.bits[i>>6] |= 1 << (i & 63) }
func (m *mask) clear() {
	for j := range m.bits {
		m.bits[j] = 0
	}
}

// hole is where the carvers of all chunks around leave nothing in one chunk.
type hole struct {
	cx, cz int32
	bottom int32
	top    int32
	mask   *mask
	width  []float32 // the widths of a canyon by y-bottom
	tall   []float64 // how far the heights of an ellipse are from its middle
	canyon bool      // or a cave
	floor  float64   // of a cave, below which it is not dug
	now    *spade    // digs at once, or nil when all is dug in the end
	span   *span     // not nil when nothing is dug and only the chunks are wanted that would have something of it
}

// span is a rectangle of chunks.
type span struct{ x0, x1, z0, z1 int32 }

func (s *span) has(x, z int32) bool { return x >= s.x0 && x <= s.x1 && z >= s.z0 && z <= s.z1 }

// add makes the rectangle larger for what an ellipse digs, or a little more.
func (s *span) add(x, z, hr float64) {
	chunk := func(v float64) int32 { return int32(math.Floor(v / 16)) }
	s.x0, s.x1 = min(s.x0, chunk(x-hr-1)), max(s.x1, chunk(x+hr+1))
	s.z0, s.z1 = min(s.z0, chunk(z-hr-1)), max(s.z1, chunk(z+hr+1))
}

// ellipse digs one ellipse around a point into the mask.
func (h *hole) ellipse(x, y, z, hr, vr float64) {
	if h.span != nil {
		h.span.add(x, z, hr)
		return
	}
	mx, mz := float64(h.cx*16+8), float64(h.cz*16+8)
	far := 16 + hr*2
	if math.Abs(x-mx) > far || math.Abs(z-mz) > far {
		return
	}
	fl := func(v float64) int { return int(math.Floor(v)) }
	x0, x1 := max(fl(x-hr)-int(h.cx*16)-1, 0), min(fl(x+hr)-int(h.cx*16), 15)
	y0, y1 := max(fl(y-vr)-1, int(h.bottom)+1), min(fl(y+vr)+1, int(h.top)-1-7)
	z0, z1 := max(fl(z-hr)-int(h.cz*16)-1, 0), min(fl(z+hr)-int(h.cz*16), 15)
	if y1 <= y0 {
		return
	}
	// how far each height is from the middle, from the lowest that is dug
	tall, width := h.tall[:y1-y0], h.width[y0-int(h.bottom):][:y1-y0]
	for j := range tall {
		tall[j] = (float64(y0+1+j) - 0.5 - y) / vr
	}
	lowest := (y0 + 1 - int(h.bottom)) << 2 // of the words of the mask, which has 4 for a height
	for k := z0; k <= z1; k++ {
		dz := (float64(int(h.cz)*16+k) + 0.5 - z) / hr
		for i := x0; i <= x1; i++ {
			dx := (float64(int(h.cx)*16+i) + 0.5 - x) / hr
			flat := float64(dx*dx) + float64(dz*dz)
			if flat >= 1 {
				continue
			}
			word, bit := lowest|k>>2, uint64(1)<<(k&3<<4|i)
			if h.now == nil {
				for j, dy := range tall {
					if h.canyon {
						if float64(flat*float64(width[j]))+float64(dy*dy)/6 >= 1 {
							continue
						}
					} else if dy <= h.floor || float64(dx*dx)+float64(dy*dy)+float64(dz*dz) >= 1 {
						continue
					}
					h.mask.bits[word+j<<2] |= bit
				}
				continue
			}
			h.now.grass = false
			for j := len(tall) - 1; j >= 0; j-- { // from above
				dy := tall[j]
				if h.canyon {
					if float64(flat*float64(width[j]))+float64(dy*dy)/6 >= 1 {
						continue
					}
				} else if dy <= h.floor || float64(dx*dx)+float64(dy*dy)+float64(dz*dz) >= 1 {
					continue
				}
				if w := &h.mask.bits[word+j<<2]; *w&bit == 0 {
					*w |= bit
					h.now.dig(y0+1-int(h.bottom)+j, k<<4|i)
				}
			}
		}
	}
}

// reach says whether a tunnel can still come back to the chunk.
func (h *hole) reach(x, z float64, step, count int, thick float32) bool {
	if h.span != nil {
		return true // some other chunk
	}
	dx, dz := x-float64(h.cx*16+8), z-float64(h.cz*16+8)
	left, far := float64(count-step), float64(thick+2+16)
	return dx*dx+dz*dz-left*left <= far*far
}

// bore is a room, a tunnel with its branches or a canyon, before it is dug.
type bore struct {
	of                       *Carver
	seed                     int64
	x, y, z, hm, vm, ys      float64 // a room is one ellipse of the radii hm and vm
	floor, thick, yaw, pitch float32
	count                    int32
	room                     bool
	span                     span // no other chunk has anything of it
}

// dig takes the bore out of the chunk of the hole.
func (b *bore) dig(h *hole) {
	h.canyon, h.floor = b.of.kind == canyonKind, float64(b.floor)
	if h.now != nil {
		h.now.digs = b.of.digs
	}
	switch {
	case b.room:
		h.ellipse(b.x, b.y, b.z, b.hm, b.vm)
	case h.canyon:
		b.of.canyon(h, b.seed, b.x, b.y, b.z, b.thick, b.yaw, b.pitch, int(b.count), b.ys)
	default:
		b.of.tunnel(h, b.seed, b.x, b.y, b.z, b.hm, b.vm, b.thick, b.yaw, b.pitch, 0, int(b.count), b.ys)
	}
}

// digger digs the carvers into the chunks of one goroutine. It holds the mask
// and the scratch of a hole, so digging one more chunk takes no new memory.
type digger struct {
	w      *World
	mask   *mask
	hole   hole
	keys   [][2]int64 // of the carvers by their number
	source random.Legacy

	// The 289 chunks around it ask for what begins in a chunk, and only some of them have anything of it. So a digger remembers the bores of
	// the chunks that it met last.
	begins [beginsWide * beginsWide]beginning
	bores  []bore // one after the other, and from the front again after the last
	made   int    // how many there were since the start
}

// beginning are the bores that begin in a chunk.
type beginning struct {
	x, z         int32
	first        int // counted since the start
	count, asked int32
}

const (
	beginsWide = 64
	boresKept  = 4096
	// A bore that is followed to its end, to see where it goes, costs as much as this many chunks that only follow it until it cannot come
	// back to them. So that is done for chunks that are asked for again and again.
	askedOften = 8
)

// caveReach is how many chunks away a cave may begin.
const caveReach = 8

// newDigger returns a digger of the world.
func (w *World) newDigger() *digger {
	m := &mask{bits: make([]uint64, (int(w.Top-w.Bottom)<<8+63)/64)}
	return &digger{
		w:     w,
		mask:  m,
		hole:  hole{bottom: w.Bottom, top: w.Top, mask: m, width: make([]float32, w.Top-w.Bottom), tall: make([]float64, w.Top-w.Bottom)},
		bores: make([]bore, boresKept),
	}
}

// dig finds what the carvers of all chunks around take out of the chunk at cx, cz.
// carvers returns the carvers of the chunk at cx, cz, always the same ones.
func (d *digger) dig(cx, cz int32, carvers func(cx, cz int32) []*Carver) *mask {
	m := d.mask
	m.clear()
	h := &d.hole
	h.cx, h.cz = cx, cz
	for x := cx - caveReach; x <= cx+caveReach; x++ {
		for z := cz - caveReach; z <= cz+caveReach; z++ {
			b := &d.begins[x&(beginsWide-1)*beginsWide+z&(beginsWide-1)]
			if b.asked == 0 || b.x != x || b.z != z || d.made-b.first > len(d.bores) {
				d.begin(b, x, z, carvers(x, z))
			}
			b.asked++
			for i := b.first; i < b.first+int(b.count); i++ {
				one := &d.bores[i%len(d.bores)]
				if b.asked == askedOften {
					one.follow(h)
				}
				if one.span.has(cx, cz) {
					one.dig(h)
				}
			}
			b.asked = min(b.asked, askedOften)
		}
	}
	return m
}

// follow finds out which chunks have something of a bore.
func (b *bore) follow(h *hole) {
	b.span = span{math.MaxInt32, math.MinInt32, math.MaxInt32, math.MinInt32}
	h.span = &b.span
	b.dig(h)
	h.span = nil
}

// begin finds the bores that begin in a chunk.
func (d *digger) begin(b *beginning, x, z int32, carvers []*Carver) {
	*b = beginning{x: x, z: z, first: d.made}
	for n, c := range carvers {
		for len(d.keys) <= n { // the same two numbers for all chunks
			r := random.NewLegacy(d.w.Seed + int64(len(d.keys)))
			d.keys = append(d.keys, [2]int64{r.Long(), r.Long()})
		}
		r := &d.source
		r.SetSeed(int64(x)*d.keys[n][0] ^ int64(z)*d.keys[n][1] ^ (d.w.Seed + int64(n)))
		if r.Float() <= c.chance {
			c.start(d, r, x, z)
		}
	}
	b.count = int32(d.made - b.first)
}

// keep remembers a bore that may go anywhere.
func (d *digger) keep(b bore) {
	b.span = span{math.MinInt32, math.MaxInt32, math.MinInt32, math.MaxInt32}
	d.bores[d.made%len(d.bores)] = b
	d.made++
}

// start finds the bores of the carver in the chunk at cx, cz with the stream r.
func (c *Carver) start(d *digger, r *random.Legacy, cx, cz int32) {
	const long = 112
	if c.kind == canyonKind {
		b := bore{of: c, ys: float64(c.yscale)}
		b.x = float64(cx*16 + int32(carverIntn(r, 16)))
		b.y = float64(int(c.height(r)))
		b.z = float64(cz*16 + int32(carverIntn(r, 16)))
		b.yaw = float32(r.Float() * float32(math.Pi*2))
		b.pitch = c.canyonRotationN.draw(r)
		b.thick = c.canyonThickN.draw(r)
		b.count = int32(float32(long * c.distN.draw(r)))
		b.seed = r.Long()
		d.keep(b)
		return
	}
	n := int(c.count(r))
	for range n {
		b := bore{of: c}
		b.x = float64(cx*16 + int32(carverIntn(r, 16)))
		b.y = float64(int(c.height(r)))
		b.z = float64(cz*16 + int32(carverIntn(r, 16)))
		b.hm = float64(c.hm.draw(r))
		b.vm = float64(c.vm.draw(r))
		b.floor = c.floorN.draw(r)
		tunnels := 1
		if carverIntn(r, 4) == 0 {
			ys := float64(c.roomVM.draw(r))
			f := 1 + float32(r.Float()*6)
			j := 1.5 + float64(float32(c.angles.Sin(math.Pi/2)*f))
			room := b
			room.room, room.x, room.hm, room.vm = true, b.x+1, j, j*ys
			d.keep(room)
			tunnels += carverIntn(r, 4)
		}
		for range tunnels {
			b.yaw = float32(r.Float() * float32(math.Pi*2))
			b.pitch = (r.Float() - 0.5) / 4
			b.thick = c.thickN.draw(r)
			if c.weirdBias && carverIntn(r, 10) == 0 {
				a := r.Float()
				b.thick *= float32(float32(a*r.Float())*3) + 1
			}
			b.count = int32(long - carverIntn(r, uint32(long/4)))
			b.ys = c.startVM
			b.seed = r.Long()
			d.keep(b)
		}
	}
}

// count is the number of caves of one chunk.
func (c *Carver) count(r *random.Legacy) uint32 {
	return uint32(c.countLo + carverIntn(r, uint32(carverIntn(r, uint32(carverIntn(r, uint32(c.countHi-c.countLo+1))+1))+1)))
}

// height is where a carver starts, between its yLo and yHi.
func (c *Carver) height(r *random.Legacy) int32 {
	return c.yLo + int32(carverIntn(r, uint32(c.yHi-c.yLo+1)))
}

// tunnel digs one tunnel from the stream seeded with seed.
func (c *Carver) tunnel(h *hole, seed int64, x, y, z, hm, vm float64, thick, yaw, pitch float32, from, count int, ys float64) {
	var rng random.Legacy
	rng.SetSeed(seed)
	r := &rng
	branch := carverIntn(r, uint32(count/2)) + count/4
	steep := carverIntn(r, 6) == 0
	var dyaw, dpitch float32
	for i := from; i < count; i++ {
		d := 1.5 + float64(float32(c.angles.Sin(float64(float32(float32(math.Pi)*float32(i))/float32(count)))*thick))
		e := d * ys
		co := c.angles.Cos(float64(pitch))
		x += float64(float32(c.angles.Cos(float64(yaw)) * co))
		y += float64(c.angles.Sin(float64(pitch)))
		z += float64(float32(c.angles.Sin(float64(yaw)) * co))
		if steep {
			pitch *= 0.92
		} else {
			pitch *= 0.7
		}
		pitch += float32(dpitch * 0.1)
		yaw += float32(dyaw * 0.1)
		dpitch *= 0.9
		dyaw *= 0.75
		a, b := r.Float(), r.Float()
		dpitch += float32(float32((a-b)*r.Float()) * 2)
		a, b = r.Float(), r.Float()
		dyaw += float32(float32((a-b)*r.Float()) * 4)
		if i == branch && thick > 1 {
			next := r.Long()
			thin := float32(r.Float()*0.5) + 0.5
			c.tunnel(h, next, x, y, z, hm, vm, thin, yaw-float32(math.Pi/2), pitch/3, i, count, 1)
			next = r.Long()
			thin = float32(r.Float()*0.5) + 0.5
			c.tunnel(h, next, x, y, z, hm, vm, thin, yaw+float32(math.Pi/2), pitch/3, i, count, 1)
			return
		}
		if carverIntn(r, 4) == 0 {
			continue
		}
		if !h.reach(x, z, i, count, thick) {
			return
		}
		h.ellipse(x, y, z, d*hm, e*vm)
	}
}

// canyon digs one canyon from the stream seeded with seed.
func (c *Carver) canyon(h *hole, seed int64, x, y, z float64, thick, yaw, pitch float32, count int, ys float64) {
	var rng random.Legacy
	rng.SetSeed(seed)
	r := &rng
	width := h.width
	f := float32(1)
	for i := range width {
		if i == 0 || carverIntn(r, c.smoothness) == 0 {
			a := r.Float()
			f = 1 + float32(a*r.Float())
		}
		width[i] = f * f
	}
	var dyaw, dpitch float32
	for i := 0; i < count; i++ {
		d := 1.5 + float64(float32(c.angles.Sin(float64(float32(float32(i)*float32(math.Pi))/float32(count)))*thick))
		e := d * ys
		d *= float64(c.hrfN.draw(r))
		near := 1 - float32(float32(math.Abs(float64(0.5-float32(i)/float32(count))))*2)
		e = float64(c.defaultFactor+float32(c.centerFactor*near)) * e * float64(float32(r.Float()*0.25)+0.75)
		co := c.angles.Cos(float64(pitch))
		x += float64(float32(c.angles.Cos(float64(yaw)) * co))
		y += float64(c.angles.Sin(float64(pitch)))
		z += float64(float32(c.angles.Sin(float64(yaw)) * co))
		pitch *= 0.7
		pitch += float32(dpitch * 0.05)
		yaw += float32(dyaw * 0.05)
		dpitch *= 0.8
		dyaw *= 0.5
		a, b := r.Float(), r.Float()
		dpitch += float32(float32((a-b)*r.Float()) * 2)
		a, b = r.Float(), r.Float()
		dyaw += float32(float32((a-b)*r.Float()) * 4)
		if carverIntn(r, 4) == 0 {
			continue
		}
		if !h.reach(x, z, i, count, thick) {
			return
		}
		h.ellipse(x, y, z, d, e)
	}
}
