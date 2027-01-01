package density

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/noise"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// node is one density function of one block. at is the value at a block.
type node interface {
	at(x, y, z int32) float32
}

// Function is a density function of a data pack. A Function may be used by many
// goroutines at the same time.
type Function struct {
	node   node
	traits map[node]trait // of the node and all below it
	once   sync.Once
	sides  *sides // what the Blocks of this function keep for each other, or nil
}

// At returns the value of the function at a block.
func (f *Function) At(x, y, z int32) float32 { return f.node.at(x, y, z) }

// IsPositive reports whether the value of one block is above zero. It asks no more than that needs.
func (f *Function) IsPositive(x, y, z int32) bool { return positive(f.node, x, y, z) }

func positive(n node, x, y, z int32) bool {
	switch n := n.(type) {
	case *minN:
		return positive(n.left, x, y, z) && positive(n.right, x, y, z)
	case *maxN:
		return positive(n.left, x, y, z) || positive(n.right, x, y, z)
	case *cache:
		return positive(n.input, x, y, z)
	}
	return n.at(x, y, z) > 0
}

// Config says from which world a density function is read.
type Config struct {
	Seed   int64
	Legacy bool  // an old world, whose noises are drawn one after the other
	Files  Files // the data pack to read
}

// Builder reads the files of a data pack and holds the noises and the functions
// it has already made, so that the same noise or the same reference is shared.
type Builder struct {
	files  Files
	seed   int64
	legacy bool              // an old world
	root   random.Positional // the seed of the world, keyed by name

	mu     sync.Mutex
	noises map[string]*noise.Normal
	nodes  map[string]*Function
}

// NewBuilder prepares the builder of one world.
func NewBuilder(c Config) *Builder {
	b := &Builder{files: c.Files, seed: c.Seed, legacy: c.Legacy, noises: map[string]*noise.Normal{}, nodes: map[string]*Function{}}
	b.root = random.NewXoroshiro(c.Seed).ForkPositional()
	if c.Legacy {
		b.root = random.NewLegacy(c.Seed).ForkPositional()
	}
	return b
}

// Noise returns the noise of a file, the same for the same id every time.
func (b *Builder) Noise(id string) (*noise.Normal, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if n, ok := b.noises[id]; ok {
		return n, nil
	}
	// Only two noises of the nether are still made as the oldest worlds made them.
	nether := b.legacy && (id == "minecraft:nether/temperature" || id == "minecraft:nether/vegetation")
	if nether {
		n, err := b.netherNoise(id)
		if err != nil {
			return nil, err
		}
		b.noises[id] = n
		return n, nil
	}

	data, err := b.files.JSON(kindNoise, id)
	if err != nil {
		return nil, err
	}
	p, err := noise.ParseParams(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	n := noise.NewNormal(b.root.FromHashOf(id), p)
	b.noises[id] = n
	return n, nil
}

// netherNoise draws one of the two nether climates, the vegetation one seed later.
func (b *Builder) netherNoise(id string) (*noise.Normal, error) {
	data, err := b.files.JSON(kindNoise, id)
	if err != nil {
		return nil, err
	}
	p, err := noise.ParseParams(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}
	seed := b.seed
	if id == "minecraft:nether/vegetation" {
		seed++
	}
	return noise.NewNetherClimate(random.NewLegacy(seed), p), nil
}

// Random returns the stream of one name of the world.
func (b *Builder) Random(name string) random.Source { return b.root.FromHashOf(name) }

// Function reads one density function. A string inside it names another file,
// which is read once and shared.
func (b *Builder) Function(json []byte) (*Function, error) {
	n, err := b.parse(json, &parseState{active: map[string]bool{}})
	if err != nil {
		return nil, err
	}
	f := &Function{node: n, traits: map[node]trait{}}
	inspect(n, f.traits)
	for k, t := range f.traits {
		t.grid = keeps(k, t, k == n)
		f.traits[k] = t
	}
	return f, nil
}

// parseState is what one reading of a function keeps: the references that are
// being read now, so that a circle does not fill the stack.
type parseState struct{ active map[string]bool }

// parse reads any density function JSON: a number, a reference, or an object.
func (b *Builder) parse(data json.RawMessage, s *parseState) (node, error) {
	trimmed := strings.TrimLeft(string(data), " \t\r\n")
	switch {
	case trimmed == "":
		return nil, fmt.Errorf("%w: an empty function", ErrUnsupported)
	case trimmed[0] == '{':
		return b.object([]byte(trimmed), s)
	case trimmed[0] == '"':
		var ref string
		if err := json.Unmarshal([]byte(trimmed), &ref); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
		return b.reference(ref, s)
	case trimmed[0] == '-' || (trimmed[0] >= '0' && trimmed[0] <= '9'):
		var v float64
		if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
			return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
		}
		return constant(float32(v)), nil
	default:
		return nil, fmt.Errorf("%w: a function starts with %q", ErrUnsupported, trimmed[:1])
	}
}

// reference reads the file a string names, once.
func (b *Builder) reference(id string, s *parseState) (node, error) {
	b.mu.Lock()
	cached, ok := b.nodes[id]
	b.mu.Unlock()
	if ok {
		return cached.node, nil
	}
	if s.active[id] {
		return nil, fmt.Errorf("%w: %q", ErrCircle, id)
	}

	data, err := b.files.JSON(kindFunc, id)
	if err != nil {
		return nil, err
	}
	s.active[id] = true
	n, err := b.parse(data, s)
	delete(s.active, id)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", id, err)
	}

	f := &Function{node: n}
	b.mu.Lock()
	b.nodes[id] = f
	b.mu.Unlock()
	return n, nil
}

// object reads a function written as {"type": ...}.
func (b *Builder) object(data []byte, s *parseState) (node, error) {
	f := fields{}
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrUnsupported, err)
	}
	kind, err := text(f, "type")
	if err != nil {
		return nil, err
	}
	delete(f, "type") // the type is not a field of its own
	return b.node(stripNamespace(kind), f, s)
}

// fields holds the fields of one function object, by name.
type fields map[string]json.RawMessage

// node reads the fields of one type of function.
func (b *Builder) node(name string, f fields, s *parseState) (node, error) {
	switch name {
	case "constant":
		v, err := number(f, "value")
		if err != nil {
			return nil, err
		}
		return constant(float32(v)), known(f, "value")
	case "add", "sub", "mul", "div", "min", "max":
		left, err := b.sub(f, "left", s)
		if err != nil {
			return nil, err
		}
		right, err := b.sub(f, "right", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "left", "right"); err != nil {
			return nil, err
		}
		bin := binary{left: left, right: right}
		switch name {
		case "add":
			return &add{bin}, nil
		case "sub":
			return &sub{bin}, nil
		case "mul":
			return &mul{bin}, nil
		case "min":
			return &minN{bin}, nil
		case "max":
			return &maxN{bin}, nil
		}
		// dividing by a number is multiplying by its reciprocal
		if k, ok := constValue(right); ok {
			return &mul{binary{left: left, right: constant(float32(1) / k)}}, nil
		}
		return &div{bin}, nil
	case "abs", "square", "cube", "negate", "reciprocal", "sqrt", "log", "sign":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input"); err != nil {
			return nil, err
		}
		u := unary{input: in}
		switch name {
		case "abs":
			return &absN{u}, nil
		case "square":
			return &square{u}, nil
		case "cube":
			return &cube{u}, nil
		case "negate":
			return &negate{u}, nil
		case "reciprocal":
			return &reciprocal{u}, nil
		case "sqrt":
			return &sqrt{u}, nil
		case "log":
			return &log{u}, nil
		default:
			return &sign{u}, nil
		}
	case "half_negative":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input"); err != nil {
			return nil, err
		}
		return &halved{unary{in}, 0.5}, nil
	case "quarter_negative":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input"); err != nil {
			return nil, err
		}
		return &halved{unary{in}, 0.25}, nil
	case "squeeze":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input"); err != nil {
			return nil, err
		}
		return &squeeze{unary{in}}, nil
	case "clamp":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		low, err := number(f, "min")
		if err != nil {
			return nil, err
		}
		high, err := number(f, "max")
		if err != nil {
			return nil, err
		}
		if err := known(f, "input", "min", "max"); err != nil {
			return nil, err
		}
		return &clampN{unary{in}, float32(low), float32(high)}, nil
	case "lerp":
		alpha, err := b.sub(f, "alpha", s)
		if err != nil {
			return nil, err
		}
		first, err := b.sub(f, "first", s)
		if err != nil {
			return nil, err
		}
		second, err := b.sub(f, "second", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "alpha", "first", "second"); err != nil {
			return nil, err
		}
		// a weight of exactly one takes the second, a weight of exactly none the first
		if t, ok := constValue(alpha); ok {
			if t == 1 {
				return second, nil
			}
			if t == 0 {
				return first, nil
			}
			alpha = constant(t)
		}
		return &lerp{alpha: alpha, first: first, second: second}, nil
	case "range_choice":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		low, err := number(f, "min_inclusive")
		if err != nil {
			return nil, err
		}
		high, err := number(f, "max_exclusive")
		if err != nil {
			return nil, err
		}
		inRange, err := b.sub(f, "when_in_range", s)
		if err != nil {
			return nil, err
		}
		outRange, err := b.sub(f, "when_out_of_range", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input", "min_inclusive", "max_exclusive", "when_in_range", "when_out_of_range"); err != nil {
			return nil, err
		}
		return &rangeChoice{in, inRange, outRange, float32(low), float32(high)}, nil
	case "interval_select":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		raw, ok := f["thresholds"]
		if !ok {
			return nil, fmt.Errorf("%w: without thresholds", ErrUnsupported)
		}
		var thresholds []float64
		if err := json.Unmarshal(raw, &thresholds); err != nil {
			return nil, fmt.Errorf("%w: the thresholds are not numbers: %v", ErrUnsupported, err)
		}
		raw, ok = f["functions"]
		if !ok {
			return nil, fmt.Errorf("%w: without functions", ErrUnsupported)
		}
		var list []json.RawMessage
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("%w: the functions are not functions: %v", ErrUnsupported, err)
		}
		if len(list) != len(thresholds)+1 {
			return nil, fmt.Errorf("%w: %d thresholds and %d functions", ErrUnsupported, len(thresholds), len(list))
		}
		n := intervalSelect{input: in, thresholds: make([]float32, len(thresholds)), functions: make([]node, len(list))}
		for i, t := range thresholds {
			n.thresholds[i] = float32(t)
		}
		for i, data := range list {
			one, err := b.parse(data, s)
			if err != nil {
				return nil, fmt.Errorf("function %d: %w", i, err)
			}
			n.functions[i] = one
		}
		if err := known(f, "input", "thresholds", "functions"); err != nil {
			return nil, err
		}
		return &n, nil
	case "cache":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input"); err != nil {
			return nil, err
		}
		return &cache{in}, nil
	case "blend_density":
		in, err := b.sub(f, "input", s)
		if err != nil {
			return nil, err
		}
		if err := known(f, "input"); err != nil {
			return nil, err
		}
		return &blendDensity{in}, nil
	case "blend_alpha":
		return blendAlpha{}, known(f)
	case "blend_offset":
		return blendOffset{}, known(f)
	case "beardifier":
		return beardifier{}, known(f)
	case "noise":
		return b.noiseNode(f, s)
	case "shift_a", "shift_b":
		return b.shiftNode(name, f, s)
	case "old_blended_noise":
		return b.blendedNode(f, s)
	case "gradient":
		return b.gradientNode(f, s)
	case "slice":
		return b.sliceNode(f, s)
	case "distance_to_point":
		return b.distanceNode(f, s)
	case "find_top_surface":
		return b.topSurfaceNode(f, s)
	case "upscale":
		return b.upscaleNode(f, s)
	case "spline":
		return b.splineNode(f, s)
	case "end_outer_islands":
		return b.islandsNode(f, s)
	}
	return nil, fmt.Errorf("%w: the type %q", ErrUnsupported, name)
}

// number returns a field as a float64, which the caller takes as a float32 where
// it is used as a value.
func number(f fields, name string) (float64, error) {
	v, present, err := optNumber(f, name)
	switch {
	case err != nil:
		return 0, err
	case !present:
		return 0, fmt.Errorf("%w: without a %q", ErrUnsupported, name)
	}
	return v, nil
}

// optNumber returns a field that may be left out, and whether it is there.
func optNumber(f fields, name string) (float64, bool, error) {
	raw, ok := f[name]
	if !ok {
		return 0, false, nil
	}
	var v float64
	if err := json.Unmarshal(raw, &v); err != nil {
		return 0, true, fmt.Errorf("%w: the %q is not a number: %v", ErrUnsupported, name, err)
	}
	return v, true, nil
}

// terrain returns a new stream of the terrain of the world.
func (b *Builder) terrain() random.Source {
	if b.legacy {
		return random.NewLegacy(b.seed)
	}
	return random.NewXoroshiro(b.seed).ForkPositional().FromHashOf("minecraft:terrain")
}

// subOpt returns a field that is a density function, or nil when it is not there.
func (b *Builder) subOpt(f fields, name string, s *parseState) (node, error) {
	raw, ok := f[name]
	if !ok {
		return nil, nil
	}
	n, err := b.parse(raw, s)
	if err != nil {
		return nil, fmt.Errorf("the %q: %w", name, err)
	}
	return n, nil
}

// text returns a field that is a string.
func text(f fields, name string) (string, error) {
	raw, ok := f[name]
	if !ok {
		return "", fmt.Errorf("%w: without a %q", ErrUnsupported, name)
	}
	var v string
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", fmt.Errorf("%w: the %q is not a string: %v", ErrUnsupported, name, err)
	}
	return v, nil
}

// sub returns a field that is a density function.
func (b *Builder) sub(f fields, name string, s *parseState) (node, error) {
	raw, ok := f[name]
	if !ok {
		return nil, fmt.Errorf("%w: without a %q", ErrUnsupported, name)
	}
	n, err := b.parse(raw, s)
	if err != nil {
		return nil, fmt.Errorf("the %q: %w", name, err)
	}
	return n, nil
}

// known says that a function object holds no field it does not know.
func known(f fields, allowed ...string) error {
	for name := range f {
		found := false
		for _, a := range allowed {
			if name == a {
				found = true
				break
			}
		}
		if !found {
			return fmt.Errorf("%w: the field %q", ErrUnsupported, name)
		}
	}
	return nil
}

// stripNamespace drops a "minecraft:" prefix of a type.
func stripNamespace(t string) string {
	i := strings.Index(t, ":")
	if i < 0 {
		return t
	}
	if t[:i] != "minecraft" {
		return t
	}
	return t[i+1:]
}
