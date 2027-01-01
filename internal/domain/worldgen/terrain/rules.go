package terrain

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/climate"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/density"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// none is the height of water where there is none.
const none = math.MinInt32

// rule turns ground into another block, or leaves it to the next rule. Like a condition it calls p.only when its answer is another one
// further below in the same ground.
type rule interface {
	at(p *painter) (uint16, bool)
}

// condition holds for some blocks.
type condition interface{ holds(p *painter) bool }

// Rules are those of a kind of terrain for its surface. They do not change, so many goroutines may use them.
type Rules struct {
	w                    *World
	first                rule
	sides                [2]trees // first, made smaller for the ground below and above the preliminary surface
	slots                int      // conditions that are the same for a whole column
	veins                []*vein
	stone, bedrock, dirt uint16
	turf                 [4]uint16 // grass blocks and mycelium, with and without snow
	columns              random.Places
	surface, secondary   *noise.Normal
	biomes               map[string]uint16
	bands                *bands
	badlands             *badlands
	icebergs             *icebergs
}

// isTurf reports whether a block is one of grass or mycelium.
func (r *Rules) isTurf(b uint16) bool {
	return b == r.turf[0] || b == r.turf[1] || b == r.turf[2] || b == r.turf[3]
}

// reader makes rules of JSON.
type reader struct {
	*Rules
	rules      map[string]rule
	conditions map[string]condition
	reading    map[string]bool
}

// Rules returns the rules of the material rule of the world for these biomes, as NewDimension gives them to the ground. An error that
// wraps density.ErrUnsupported says what this package cannot read yet.
func (w *World) Rules(biomes []string) (*Rules, error) { return w.rules(biomes) }

// rules reads the rules of the world. The number of a biome is its place in the list.
func (w *World) rules(biomes []string) (*Rules, error) {
	columns, err := w.root()
	if err != nil {
		return nil, err
	}
	r := &Rules{w: w, columns: columns, biomes: map[string]uint16{}}
	for i, b := range biomes {
		r.biomes[b] = uint16(i)
	}
	for name, to := range map[string]*uint16{"minecraft:stone": &r.stone, "minecraft:bedrock": &r.bedrock, "minecraft:dirt": &r.dirt} {
		if *to, err = w.state(json.RawMessage(`"` + name + `"`)); err != nil {
			return nil, err
		}
	}
	if w.turfOnly {
		for i, name := range [4]string{"grass_block", "mycelium", "grass_block", "mycelium"} {
			snowy := strconv.FormatBool(i > 1)
			if r.turf[i], err = w.state(json.RawMessage(`{"id":"minecraft:` + name + `","properties":{"snowy":"` + snowy + `"}}`)); err != nil {
				return nil, err
			}
		}
	}
	for name, to := range map[string]**noise.Normal{"minecraft:surface": &r.surface, "minecraft:surface_secondary": &r.secondary} {
		if *to, err = w.Builder.Noise(name); err != nil {
			return nil, err
		}
	}
	if r.badlands, err = r.newBadlands(); err != nil {
		return nil, err
	}
	if r.icebergs, err = r.newIcebergs(); err != nil {
		return nil, err
	}
	read := &reader{r, map[string]rule{}, map[string]condition{}, map[string]bool{}}
	if r.first, err = read.rule(w.material); err != nil {
		return nil, err
	}
	r.grow()
	return r, nil
}

// refer reads a file once.
func refer[T any](r *reader, kind string, raw json.RawMessage, known map[string]T, read func(json.RawMessage) (T, error)) (v T, isName bool, err error) {
	var id string
	if json.Unmarshal(raw, &id) != nil {
		return v, false, nil
	}
	if v, ok := known[id]; ok {
		return v, true, nil
	}
	if r.reading[kind+id] {
		return v, true, fmt.Errorf("the %s %s contains itself", kind, id)
	}
	r.reading[kind+id] = true
	defer delete(r.reading, kind+id)
	data, err := r.w.files.JSON(kind, id)
	if err != nil {
		return v, true, err
	}
	if v, err = read(data); err != nil {
		return v, true, fmt.Errorf("%s: %w", id, err)
	}
	known[id] = v
	return v, true, nil
}

func typeOf(raw json.RawMessage) (string, error) {
	var t struct {
		Type string `json:"type"`
	}
	err := json.Unmarshal(raw, &t)
	return strings.TrimPrefix(t.Type, "minecraft:"), err
}

func (r *reader) rule(raw json.RawMessage) (rule, error) {
	if v, isName, err := refer(r, "material_rule", raw, r.rules, r.rule); isName || err != nil {
		return v, err
	}
	kind, err := typeOf(raw)
	if err != nil {
		return nil, err
	}
	switch kind {
	case "sequence":
		var o struct{ Sequence []json.RawMessage }
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		var s sequence
		for _, one := range o.Sequence {
			k, err := r.rule(one)
			if err != nil {
				return nil, err
			}
			s = append(s, k)
		}
		return s, nil
	case "condition":
		var o struct {
			If   json.RawMessage `json:"if_true"`
			Then json.RawMessage `json:"then_run"`
		}
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		c, err := r.condition(o.If)
		if err != nil {
			return nil, err
		}
		then, err := r.rule(o.Then)
		return &when{c, then}, err
	case "block":
		var o struct {
			State json.RawMessage `json:"result_state"`
		}
		if err := json.Unmarshal(raw, &o); err != nil {
			return nil, err
		}
		s, err := r.w.state(o.State)
		return block(s), err
	case "bandlands":
		if r.bands == nil {
			if r.bands, err = r.newBands(); err != nil {
				return nil, err
			}
		}
		return r.bands, nil
	case "ore_vein":
		return r.vein(raw)
	}
	return nil, fmt.Errorf("unknown rule %q", kind)
}

type sequence []rule

func (s sequence) at(p *painter) (uint16, bool) {
	for _, r := range s {
		if b, ok := r.at(p); ok {
			return b, true
		}
	}
	return 0, false
}

type when struct {
	c    condition
	then rule
}

func (w *when) at(p *painter) (uint16, bool) {
	if w.c.holds(p) {
		return w.then.at(p)
	}
	return 0, false
}

type block uint16

func (b block) at(*painter) (uint16, bool) { return uint16(b), true }

// vein puts ore into the ground where a function says so.
type vein struct {
	density, gap, richness *density.Function
	filler, ore, raw       uint16
	chance                 float32 // of raw ore instead of ore
	dice                   random.Places
	number                 int // of the vein, for what a painter knows about it
}

func (r *reader) vein(raw json.RawMessage) (rule, error) {
	var o struct {
		Density, Richness json.RawMessage
		Gap               json.RawMessage `json:"filler_gap"`
		Filler            json.RawMessage `json:"filler_block"`
		Ore               json.RawMessage `json:"ore_block"`
		Raw               json.RawMessage `json:"raw_ore_block"`
		Chance            float32         `json:"raw_ore_chance"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	dice, err := r.w.positional("minecraft:ore")
	if err != nil {
		return nil, err
	}
	v := &vein{chance: o.Chance, dice: dice}
	var errs [6]error
	v.number = len(r.veins)
	r.veins = append(r.veins, v)
	v.density, errs[0] = r.w.Builder.Function(o.Density)
	v.gap, errs[1] = r.w.Builder.Function(o.Gap)
	v.richness, errs[2] = r.w.Builder.Function(o.Richness)
	v.filler, errs[3] = r.w.state(o.Filler)
	v.ore, errs[4] = r.w.state(o.Ore)
	v.raw, errs[5] = r.w.state(o.Raw)
	return v, errors.Join(errs[:]...)
}

func (v *vein) at(p *painter) (uint16, bool) {
	d, low := p.veins[v.number].at(p)
	p.only(low)
	if d <= 0 {
		return 0, false
	}
	r := &p.dice
	*r = v.dice.Place(p.x, p.y, p.z)
	if r.Float() > d {
		return 0, false
	}
	if r.Float() < v.richness.At(p.x, p.y, p.z) && v.gap.At(p.x, p.y, p.z) < 0 {
		if r.Float() < v.chance {
			return v.raw, true
		}
		return v.ore, true
	}
	return v.filler, true
}

func (r *reader) condition(raw json.RawMessage) (condition, error) {
	if v, isName, err := refer(r, "material_condition", raw, r.conditions, r.condition); isName || err != nil {
		return v, err
	}
	kind, err := typeOf(raw)
	if err != nil {
		return nil, err
	}
	var o struct {
		Invert     json.RawMessage
		Biomes     json.RawMessage `json:"biome_is"`
		Offset     int32
		AddDepth   bool    `json:"add_surface_depth"`
		AddStone   bool    `json:"add_stone_depth"`
		Range      float64 `json:"secondary_depth_range"`
		Surface    string  `json:"surface_type"`
		Multiplier int32   `json:"surface_depth_multiplier"`
		Anchor     json.RawMessage
		Noise      string
		Low        float64         `json:"min_threshold"`
		High       float64         `json:"max_threshold"`
		Deep       bool            `json:"is_3d"`
		Name       string          `json:"random_name"`
		TrueBelow  json.RawMessage `json:"true_at_and_below"`
		FalseAbove json.RawMessage `json:"false_at_and_above"`
	}
	if err := json.Unmarshal(raw, &o); err != nil {
		return nil, err
	}
	switch kind {
	case "not":
		c, err := r.condition(o.Invert)
		return &not{c}, err
	case "biome":
		var names []string
		var one string
		if json.Unmarshal(o.Biomes, &one) == nil {
			names = []string{one}
		} else if err := json.Unmarshal(o.Biomes, &names); err != nil {
			return nil, err
		}
		in := &inBiome{make([]bool, len(r.biomes))}
		for _, n := range names {
			id, ok := r.Rules.biomes[n]
			if !ok {
				return nil, fmt.Errorf("unknown biome %q", n)
			}
			in.of[id] = true
		}
		return in, nil
	case "hole":
		return bare{}, nil
	case "steep":
		return steep{}, nil
	case "above_preliminary_surface":
		return aboveSurface{}, nil
	case "temperature": // only files before 26.3 have it, for the ice on the water of frozen oceans
		return cold{}, nil
	case "stone_depth":
		return &stoneDepth{o.Surface == "ceiling", o.AddDepth, 1 + o.Offset, o.Range}, nil
	case "water":
		return &water{o.AddStone, o.Offset, o.Multiplier}, nil
	case "y_above":
		at, err := r.w.anchor(o.Anchor)
		return &above{o.AddStone, at, o.Multiplier}, err
	case "noise_threshold":
		n, err := r.w.Builder.Noise(o.Noise)
		if o.Deep {
			return &threshold{n, o.Low, o.High}, err
		}
		r.slots++
		return &columnThreshold{threshold{n, o.Low, o.High}, r.slots - 1}, err
	case "vertical_gradient":
		yes, err := r.w.anchor(o.TrueBelow)
		if err != nil {
			return nil, err
		}
		no, err := r.w.anchor(o.FalseAbove)
		if err != nil {
			return nil, err
		}
		dice, err := r.w.positional(o.Name)
		if err != nil {
			return nil, err
		}
		return &fading{yes, no, dice}, nil
	}
	return nil, fmt.Errorf("unknown condition %q", kind)
}

type not struct{ c condition }

func (n *not) holds(p *painter) bool { return !n.c.holds(p) }

type inBiome struct{ of []bool }

func (b *inBiome) holds(p *painter) bool { return b.of[p.biome()] }

type (
	bare         struct{}
	steep        struct{}
	aboveSurface struct{}
	cold         struct{}
)

func (bare) holds(p *painter) bool         { return p.depth <= 0 }
func (steep) holds(p *painter) bool        { return p.steep }
func (aboveSurface) holds(p *painter) bool { return p.over(p.y, p.level) }

func (cold) holds(p *painter) bool {
	p.only(p.y)
	warmth, ok := p.icebergs.warmth[p.biome()] // nobody else asks
	return ok && climate.Snows(climate.Warmth(warmth, true, p.x, p.y, p.z, p.w.SeaLevel))
}

// stoneDepth holds near the floor or the ceiling.
type stoneDepth struct {
	ceiling, addDepth bool
	most              int32
	secondary         float64
}

func (c *stoneDepth) holds(p *painter) bool {
	most := c.most
	if c.addDepth {
		most += p.depth
	}
	if c.secondary != 0 {
		more := (float64(p.secondary) + 1) / 2 * c.secondary
		if p.w.unsure(more, c.secondary*nearNoise) {
			more = (p.Rules.secondary.Precise(float64(p.x), 0, float64(p.z)) + 1) / 2 * c.secondary
		}
		most += int32(more)
	}
	if c.ceiling {
		if p.below > most {
			p.only(p.y - p.below + most + 1)
		}
		return p.below <= most
	}
	if p.above <= most {
		p.only(p.y - most + p.above)
	}
	return p.above <= most
}

// water holds where there is none or it is not deep.
type water struct {
	addStone           bool
	offset, multiplier int32
}

func (c *water) holds(p *painter) bool {
	if p.water == none {
		return true
	}
	least := p.water + c.offset + p.depth*c.multiplier
	if c.addStone { // which is the same for the whole ground
		return p.y+p.above >= least
	}
	return p.over(p.y, least)
}

type above struct {
	addStone       bool
	at, multiplier int32
}

func (c *above) holds(p *painter) bool {
	least := c.at + p.depth*c.multiplier
	if c.addStone {
		return p.y+p.above >= least
	}
	return p.over(p.y, least)
}

type threshold struct {
	n         *noise.Normal
	low, high float64
}

func (c *threshold) holds(p *painter) bool {
	p.only(p.y)
	return c.has(p.w, float64(p.x), float64(p.y), float64(p.z))
}

func (c *threshold) has(w *World, x, y, z float64) bool {
	v := float64(c.n.Get(x, y, z))
	if w.near > 0 && (math.Abs(v-c.low) < nearNoise || math.Abs(v-c.high) < nearNoise) {
		v = c.n.Precise(x, y, z)
	}
	return v >= c.low && v <= c.high
}

// columnThreshold asks its noise once for a column.
type columnThreshold struct {
	threshold
	slot int
}

func (c *columnThreshold) holds(p *painter) bool {
	k := &p.slots[c.slot]
	if *k == 0 {
		*k = 1
		if c.has(p.w, float64(p.x), 0, float64(p.z)) {
			*k = 2
		}
	}
	return *k == 2
}

// fading holds below a height, not above another, and by chance between them.
type fading struct {
	yes, no int32
	dice    random.Places
}

func (c *fading) holds(p *painter) bool {
	switch {
	case p.y <= c.yes:
		return true
	case p.y >= c.no:
		p.only(c.no)
		return false
	}
	p.only(p.y)
	p.dice = c.dice.Place(p.x, p.y, p.z)
	return float64(p.dice.Float()) < 1-float64(p.y-c.yes)/float64(c.no-c.yes)
}
