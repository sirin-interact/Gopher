// Package worldgen — datapack.go
//
// Clean-room, stdlib-only Minecraft JSON datapack loader.
//
// It reads the three datapack families that drive overworld/other-dimension
// terrain generation:
//
//	data/<ns>/worldgen/noise/<path>.json          -> NoiseParams
//	data/<ns>/worldgen/density_function/<path>.json -> *DensityNode (DAG)
//	data/<ns>/worldgen/noise_settings/<path>.json  -> NoiseSettings
//
// and compiles them straight into the flat-bytecode *DensityProgram /
// *NormalNoise instances consumed by DensityScratch.
//
// Design notes:
//   - Density functions are parsed into a shared DAG. Repeated references to
//     the same density_function id resolve to the *same* *DensityNode pointer,
//     which lets CompileDensity perform common-subexpression elimination for
//     free.
//   - Reference cycles ("a" -> "b" -> "a") are detected with an in-flight set
//     and reported as an error instead of blowing the stack.
//   - Every noise id referenced during a parse is recorded so LoadNoiseSettings
//     can instantiate exactly the *NormalNoise set it needs, in sorted
//     (deterministic) order, from a positional fork of the world seed.
//
// Only Go stdlib + internal/domain packages are imported.
package worldgen

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
)

// ---------------------------------------------------------------------------
// File lookup
// ---------------------------------------------------------------------------

// FileSource is the minimal resource lookup interface used by the datapack
// loader. *registry.Data satisfies it via File(path string) ([]byte, bool).
type FileSource interface {
	File(path string) ([]byte, bool)
}

// MapFiles adapts a plain map[string][]byte to FileSource. Handy for tests and
// for in-memory packs.
type MapFiles map[string][]byte

// File implements FileSource.
func (m MapFiles) File(path string) ([]byte, bool) {
	b, ok := m[path]
	return b, ok
}

// ---------------------------------------------------------------------------
// Resource key helpers
// ---------------------------------------------------------------------------

const (
	defaultNamespace = "minecraft"

	kindNoise          = "noise"
	kindDensity        = "density_function"
	kindNoiseSettings  = "noise_settings"
)

// syntheticOldBlendedNoise is the noise definition registered for the legacy
// "old_blended_noise" density function type. It is not present in any datapack;
// the loader synthesises deterministic parameters for it.
const syntheticOldBlendedNoise = "minecraft:__old_blended"

// normalizeID canonicalises a Minecraft resource id:
//
//	"overworld"          -> "minecraft:overworld"
//	"minecraft:foo/bar"  -> "minecraft:foo/bar"
//
// Surrounding whitespace is trimmed. An empty input yields an empty string.
func normalizeID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return ""
	}
	if i := strings.IndexByte(id, ':'); i >= 0 {
		ns := strings.TrimSpace(id[:i])
		path := strings.TrimSpace(id[i+1:])
		if ns == "" {
			ns = defaultNamespace
		}
		if path == "" {
			return ns + ":"
		}
		return ns + ":" + path
	}
	return defaultNamespace + ":" + id
}

// resourcePath maps a canonical id plus a worldgen kind onto the datapack file
// path, e.g. ("minecraft", "overworld/continents", "density_function") ->
// "data/minecraft/worldgen/density_function/overworld/continents.json".
func resourcePath(ns, path, kind string) string {
	if ns == "" {
		ns = defaultNamespace
	}
	return "data/" + ns + "/worldgen/" + kind + "/" + path + ".json"
}

// splitID splits a canonical id into namespace and path.
func splitID(id string) (string, string) {
	if i := strings.IndexByte(id, ':'); i >= 0 {
		return id[:i], id[i+1:]
	}
	return defaultNamespace, id
}

// ---------------------------------------------------------------------------
// JSON helpers
// ---------------------------------------------------------------------------

func isBlankJSON(b []byte) bool {
	b = bytes.TrimSpace(b)
	return len(b) == 0 || bytes.Equal(b, []byte("null"))
}

// parseNumberField decodes an optional JSON number, returning def when the
// field is absent or null.
func parseNumberField(raw json.RawMessage, def float64) (float64, error) {
	b := bytes.TrimSpace(raw)
	if isBlankJSON(b) {
		return def, nil
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return def, fmt.Errorf("worldgen: expected JSON number: %w", err)
	}
	return v, nil
}

// parseNumberRequired decodes a mandatory JSON number.
func parseNumberRequired(raw json.RawMessage, what string) (float64, error) {
	b := bytes.TrimSpace(raw)
	if isBlankJSON(b) {
		return 0, fmt.Errorf("worldgen: missing required field %q", what)
	}
	var v float64
	if err := json.Unmarshal(b, &v); err != nil {
		return 0, fmt.Errorf("worldgen: field %q: expected JSON number: %w", what, err)
	}
	return v, nil
}

// parseStringField decodes an optional JSON string.
func parseStringField(raw json.RawMessage) (string, error) {
	b := bytes.TrimSpace(raw)
	if isBlankJSON(b) {
		return "", nil
	}
	var s string
	if err := json.Unmarshal(b, &s); err != nil {
		return "", fmt.Errorf("worldgen: expected JSON string: %w", err)
	}
	return s, nil
}

// ---------------------------------------------------------------------------
// Noise params
// ---------------------------------------------------------------------------

// NoiseParams mirrors data/<ns>/worldgen/noise/<path>.json.
type NoiseParams struct {
	FirstOctave int       `json:"firstOctave"`
	Amplitudes  []float64 `json:"amplitudes"`
}

// ParseNoiseParams decodes a noise definition document.
func ParseNoiseParams(data []byte) (NoiseParams, error) {
	var p NoiseParams
	if len(bytes.TrimSpace(data)) == 0 {
		return p, errors.New("worldgen: empty noise params document")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&p); err != nil {
		return p, fmt.Errorf("worldgen: noise params: %w", err)
	}
	return p, nil
}

// defaultAmplitudes is the vanilla 3D noise amplitude ramp used whenever a
// definition is missing (notably for synthetic noises).
var defaultAmplitudes = []float64{1, 1, 1, 1, 1, 1}

// ---------------------------------------------------------------------------
// Noise settings
// ---------------------------------------------------------------------------

// BlockStateSpec is a blockstate reference with optional property overrides.
type BlockStateSpec struct {
	Name       string            `json:"Name"`
	Properties map[string]string `json:"Properties,omitempty"`
}

// NoiseShape describes the 4x4x4 cell grid used by a noise router.
type NoiseShape struct {
	MinY           int32 `json:"min_y"`
	Height         int32 `json:"height"`
	SizeHorizontal int32 `json:"size_horizontal"` // cell width = size * 4
	SizeVertical   int32 `json:"size_vertical"`   // cell height = size * 4
}

// NoiseRouterJSON keeps every router slot raw so that absent slots can be
// distinguished from present ones.
type NoiseRouterJSON struct {
	Barrier               json.RawMessage `json:"barrier"`
	FluidLevelFloodedness json.RawMessage `json:"fluid_level_floodedness"`
	FluidLevelSpread      json.RawMessage `json:"fluid_level_spread"`
	Lava                  json.RawMessage `json:"lava"`
	Temperature           json.RawMessage `json:"temperature"`
	Vegetation            json.RawMessage `json:"vegetation"`
	Continents            json.RawMessage `json:"continents"`
	Erosion               json.RawMessage `json:"erosion"`
	Depth                 json.RawMessage `json:"depth"`
	Ridges                json.RawMessage `json:"ridges"`
	InitialDensity        json.RawMessage `json:"initial_density_without_jaggedness"`
	FinalDensity          json.RawMessage `json:"final_density"`
	VeinToggle            json.RawMessage `json:"vein_toggle"`
	VeinRidged            json.RawMessage `json:"vein_ridged"`
	VeinGap               json.RawMessage `json:"vein_gap"`
}

// NoiseSettings mirrors data/<ns>/worldgen/noise_settings/<path>.json.
type NoiseSettings struct {
	SeaLevel     int32           `json:"sea_level"`
	DefaultBlock BlockStateSpec  `json:"default_block"`
	DefaultFluid BlockStateSpec  `json:"default_fluid"`
	Noise        NoiseShape      `json:"noise"`
	NoiseRouter  NoiseRouterJSON `json:"noise_router"`
}

// CompiledRouter is a fully instantiated noise router: the raw settings, the
// concrete *NormalNoise instances keyed by canonical noise id, and the
// compiled density programs.
type CompiledRouter struct {
	Settings     NoiseSettings
	Noises       map[string]*NormalNoise
	FinalDensity *DensityProgram
	Temperature  *DensityProgram
	Vegetation   *DensityProgram
	Continents   *DensityProgram
	Erosion      *DensityProgram
	Depth        *DensityProgram
	Ridges       *DensityProgram
}

// ---------------------------------------------------------------------------
// Loader
// ---------------------------------------------------------------------------

// DatapackLoader resolves and caches datapack resources.
type DatapackLoader struct {
	mu           sync.Mutex
	files        FileSource
	noiseCache   map[string]NoiseParams
	densityCache map[string]*DensityNode
	parsing      map[string]bool // in-flight ids, for cycle detection
}

// NewDatapackLoader builds a loader over the given resource source.
func NewDatapackLoader(files FileSource) *DatapackLoader {
	return &DatapackLoader{
		files:        files,
		noiseCache:   make(map[string]NoiseParams),
		densityCache: make(map[string]*DensityNode),
		parsing:      make(map[string]bool),
	}
}

// read resolves a canonical id against a worldgen kind.
func (l *DatapackLoader) read(id, kind string) ([]byte, error) {
	if l.files == nil {
		return nil, fmt.Errorf("worldgen: no file source for %s:%s", kind, id)
	}
	ns, path := splitID(id)
	data, ok := l.files.File(resourcePath(ns, path, kind))
	if !ok || len(bytes.TrimSpace(data)) == 0 {
		return nil, fmt.Errorf("worldgen: missing %s resource %q", kind, id)
	}
	return data, nil
}

// ---------------------------------------------------------------------------
// Noise params loading
// ---------------------------------------------------------------------------

// LoadNoiseParams loads (and caches) a noise definition by canonical id.
func (l *DatapackLoader) LoadNoiseParams(id string) (NoiseParams, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.loadNoiseParamsLocked(id)
}

func (l *DatapackLoader) loadNoiseParamsLocked(id string) (NoiseParams, error) {
	id = normalizeID(id)
	if id == "" || strings.HasSuffix(id, ":") {
		return NoiseParams{}, errors.New("worldgen: empty noise id")
	}
	if p, ok := l.noiseCache[id]; ok {
		return p, nil
	}
	data, err := l.read(id, kindNoise)
	if err != nil {
		if id == syntheticOldBlendedNoise {
			p := NoiseParams{FirstOctave: -8, Amplitudes: append([]float64(nil), defaultAmplitudes...)}
			l.noiseCache[id] = p
			return p, nil
		}
		return NoiseParams{}, err
	}
	p, err := ParseNoiseParams(data)
	if err != nil {
		return p, fmt.Errorf("worldgen: noise %q: %w", id, err)
	}
	l.noiseCache[id] = p
	return p, nil
}

// ---------------------------------------------------------------------------
// Density function parsing
// ---------------------------------------------------------------------------

// densityJSON is the flat decode target for every density function object.
// Only the fields relevant to the active "type" are read.
type densityJSON struct {
	Type string `json:"type"`

	Argument   json.RawMessage `json:"argument"`
	Argument1  json.RawMessage `json:"argument1"`
	Argument2  json.RawMessage `json:"argument2"`
	Input      json.RawMessage `json:"input"`

	Min            json.RawMessage `json:"min"`
	Max            json.RawMessage `json:"max"`
	MinInclusive   json.RawMessage `json:"min_inclusive"`
	MaxExclusive   json.RawMessage `json:"max_exclusive"`
	WhenInRange    json.RawMessage `json:"when_in_range"`
	WhenOutOfRange json.RawMessage `json:"when_out_of_range"`

	FromY     json.RawMessage `json:"from_y"`
	ToY       json.RawMessage `json:"to_y"`
	FromValue json.RawMessage `json:"from_value"`
	ToValue   json.RawMessage `json:"to_value"`

	Noise   json.RawMessage `json:"noise"`
	XZScale json.RawMessage `json:"xz_scale"`
	YScale  json.RawMessage `json:"y_scale"`

	XZFactor              json.RawMessage `json:"xz_factor"`
	YFactor               json.RawMessage `json:"y_factor"`
	SmearScaleMultiplier  json.RawMessage `json:"smear_scale_multiplier"`

	ShiftX json.RawMessage `json:"shift_x"`
	ShiftY json.RawMessage `json:"shift_y"`
	ShiftZ json.RawMessage `json:"shift_z"`

	Spline json.RawMessage `json:"spline"`

	RarityValueMapper json.RawMessage `json:"rarity_value_mapper"`
}

// splinePointJSON is one control point of a spline density function.
type splinePointJSON struct {
	Location   float64         `json:"location"`
	Derivative float64         `json:"derivative"`
	Value      json.RawMessage `json:"value"`
}

// recordNoise is a no-op; LoadNoiseSettings collects noise dependencies by
// walking the parsed DAG roots directly.
func (l *DatapackLoader) recordNoise(id string) {}

// ParseDensityJSON parses any of the three Minecraft density function JSON
// forms: a number, a string reference, or a typed object.
func (l *DatapackLoader) ParseDensityJSON(raw json.RawMessage) (*DensityNode, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.parseDensityJSON(raw)
}

func (l *DatapackLoader) parseDensityJSON(raw json.RawMessage) (*DensityNode, error) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil, errors.New("worldgen: empty or null density function JSON")
	}
	switch b[0] {
	case '{':
		return l.parseDensityObject(b)
	case '"':
		return l.parseDensityRef(b)
	default:
		var v float64
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, fmt.Errorf("worldgen: density function is not a number, string or object: %w", err)
		}
		return DConst(v), nil
	}
}

// parseDensityRef resolves a string reference to a density_function resource,
// caching the resulting node so shared references become shared DAG pointers.
func (l *DatapackLoader) parseDensityRef(raw json.RawMessage) (*DensityNode, error) {
	var id string
	if err := json.Unmarshal(bytes.TrimSpace(raw), &id); err != nil {
		return nil, fmt.Errorf("worldgen: density function reference: %w", err)
	}
	id = normalizeID(id)
	if id == "" {
		return nil, errors.New("worldgen: empty density function reference")
	}
	if n, ok := l.densityCache[id]; ok {
		return n, nil
	}
	if l.parsing[id] {
		return nil, fmt.Errorf("worldgen: cyclic density function reference at %q", id)
	}
	data, err := l.read(id, kindDensity)
	if err != nil {
		return nil, err
	}
	l.parsing[id] = true
	n, perr := l.parseDensityJSON(data)
	delete(l.parsing, id)
	if perr != nil {
		return nil, fmt.Errorf("worldgen: density function %q: %w", id, perr)
	}
	l.densityCache[id] = n
	return n, nil
}

// parseDensityObject decodes a typed density function object.
func (l *DatapackLoader) parseDensityObject(b []byte) (*DensityNode, error) {
	var d densityJSON
	if err := json.Unmarshal(b, &d); err != nil {
		return nil, fmt.Errorf("worldgen: density function object: %w", err)
	}
	t := normalizeID(d.Type)
	if t == "" {
		return nil, errors.New("worldgen: density function object without \"type\"")
	}

	// Small helpers bound to this parse.
	arg := func() (*DensityNode, error) { return l.parseDensityJSON(d.Argument) }
	arg1 := func() (*DensityNode, error) { return l.parseDensityJSON(d.Argument1) }
	arg2 := func() (*DensityNode, error) { return l.parseDensityJSON(d.Argument2) }
	noiseID := func() (string, error) {
		s, err := parseStringField(d.Noise)
		if err != nil {
			return "", err
		}
		s = normalizeID(s)
		if s == "" {
			return "", errors.New("missing \"noise\" field")
		}
		l.recordNoise(s)
		return s, nil
	}

	switch strings.TrimPrefix(t, "minecraft:") {
	// --- constants ---------------------------------------------------------
	case "constant":
		v, err := parseNumberRequired(d.Argument, "argument")
		if err != nil {
			return nil, err
		}
		return DConst(v), nil

	case "blend_alpha":
		return DConst(1.0), nil
	case "blend_offset":
		return DConst(0.0), nil
	case "beardifier":
		return DConst(0.0), nil

	// --- binary arithmetic -------------------------------------------------
	case "add":
		a, err := arg1()
		if err != nil {
			return nil, err
		}
		c, err := arg2()
		if err != nil {
			return nil, err
		}
		return DAdd(a, c), nil
	case "mul":
		a, err := arg1()
		if err != nil {
			return nil, err
		}
		c, err := arg2()
		if err != nil {
			return nil, err
		}
		return DMul(a, c), nil
	case "min":
		a, err := arg1()
		if err != nil {
			return nil, err
		}
		c, err := arg2()
		if err != nil {
			return nil, err
		}
		return DMin(a, c), nil
	case "max":
		a, err := arg1()
		if err != nil {
			return nil, err
		}
		c, err := arg2()
		if err != nil {
			return nil, err
		}
		return DMax(a, c), nil

	// --- unary maps --------------------------------------------------------
	case "abs":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DMap(OpAbs, a), nil
	case "square":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DMap(OpSquare, a), nil
	case "cube":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DMap(OpCube, a), nil
	case "half_negative":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DMap(OpHalfNeg, a), nil
	case "quarter_negative":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DMap(OpQuarterNeg, a), nil
	case "squeeze":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DMap(OpSqueeze, a), nil

	// --- clamp / gradient --------------------------------------------------
	case "clamp":
		a, err := l.parseDensityJSON(d.Input)
		if err != nil {
			return nil, err
		}
		lo, err := parseNumberRequired(d.Min, "min")
		if err != nil {
			return nil, err
		}
		hi, err := parseNumberRequired(d.Max, "max")
		if err != nil {
			return nil, err
		}
		return DClamp(a, lo, hi), nil
	case "y_clamped_gradient":
		fromY, err := parseNumberRequired(d.FromY, "from_y")
		if err != nil {
			return nil, err
		}
		toY, err := parseNumberRequired(d.ToY, "to_y")
		if err != nil {
			return nil, err
		}
		fromV, err := parseNumberRequired(d.FromValue, "from_value")
		if err != nil {
			return nil, err
		}
		toV, err := parseNumberRequired(d.ToValue, "to_value")
		if err != nil {
			return nil, err
		}
		return DYClampedGradient(fromY, toY, fromV, toV), nil

	// --- noise -------------------------------------------------------------
	case "noise":
		id, err := noiseID()
		if err != nil {
			return nil, err
		}
		xz, err := parseNumberField(d.XZScale, 1)
		if err != nil {
			return nil, err
		}
		y, err := parseNumberField(d.YScale, 1)
		if err != nil {
			return nil, err
		}
		return DNoise(id, xz, y), nil
	case "shifted_noise":
		id, err := noiseID()
		if err != nil {
			return nil, err
		}
		xz, err := parseNumberField(d.XZScale, 1)
		if err != nil {
			return nil, err
		}
		y, err := parseNumberField(d.YScale, 1)
		if err != nil {
			return nil, err
		}
		sx, err := l.parseDensityJSON(d.ShiftX)
		if err != nil {
			return nil, err
		}
		sy, err := l.parseDensityJSON(d.ShiftY)
		if err != nil {
			return nil, err
		}
		sz, err := l.parseDensityJSON(d.ShiftZ)
		if err != nil {
			return nil, err
		}
		return DShiftedNoise(id, xz, y, sx, sy, sz), nil

	// --- legacy shift_* helpers (4x scaled 0.25-scale noise) --------------
	case "shift_a", "shift_b", "shift":
		rawID := d.Argument
		if isBlankJSON(rawID) {
			rawID = d.Noise
		}
		s, err := parseStringField(rawID)
		if err != nil {
			return nil, err
		}
		id := normalizeID(s)
		if id == "" || strings.HasSuffix(id, ":") {
			return nil, errors.New("missing \"argument\" noise field")
		}
		switch strings.TrimPrefix(t, "minecraft:") {
		case "shift":
			return DMul(DConst(4.0), DNoise(id, 0.25, 0.25)), nil
		case "shift_b":
			return DShiftB(id), nil
		default:
			return DMul(DConst(4.0), DCache2D(DNoise(id, 0.25, 0))), nil
		}

	// --- caching / interpolation (handled by our cell grid + CSE) ---------
	case "flat_cache", "cache_2d":
		a, err := arg()
		if err != nil {
			return nil, err
		}
		return DCache2D(a), nil
	case "cache_once", "interpolated", "blend_density":
		return arg()

	// --- range choice ------------------------------------------------------
	case "range_choice":
		in, err := l.parseDensityJSON(d.Input)
		if err != nil {
			return nil, err
		}
		lo, err := parseNumberRequired(d.MinInclusive, "min_inclusive")
		if err != nil {
			return nil, err
		}
		hi, err := parseNumberRequired(d.MaxExclusive, "max_exclusive")
		if err != nil {
			return nil, err
		}
		wi, err := l.parseDensityJSON(d.WhenInRange)
		if err != nil {
			return nil, err
		}
		wo, err := l.parseDensityJSON(d.WhenOutOfRange)
		if err != nil {
			return nil, err
		}
		return DRangeChoice(in, lo, hi, wi, wo), nil

	// --- weird scaled sampler ---------------------------------------------
	case "weird_scaled_sampler":
		in, err := l.parseDensityJSON(d.Input)
		if err != nil {
			return nil, err
		}
		id, err := noiseID()
		if err != nil {
			return nil, err
		}
		mapper, err := parseStringField(d.RarityValueMapper)
		if err != nil {
			return nil, err
		}
		var rarity uint8
		switch strings.TrimPrefix(normalizeID(mapper), "minecraft:") {
		case "type_2":
			rarity = 2
		default:
			rarity = 1
		}
		return DWeirdScaled(in, id, rarity), nil

	// --- spline ------------------------------------------------------------
	case "spline":
		sn, err := l.parseSplineNode(d.Spline)
		if err != nil {
			return nil, err
		}
		return DSpline(sn), nil

	// --- legacy blended noise ---------------------------------------------
	case "old_blended_noise":
		return l.parseOldBlendedNoise(&d)

	default:
		return nil, fmt.Errorf("worldgen: unsupported density function type %q", d.Type)
	}
}

// parseOldBlendedNoise maps the legacy "old_blended_noise" type onto a
// deterministic 3D noise proxy using xz_factor/y_factor as frequency dividers.
func (l *DatapackLoader) parseOldBlendedNoise(d *densityJSON) (*DensityNode, error) {
	id, err := parseStringField(d.Noise)
	if err != nil {
		return nil, err
	}
	id = normalizeID(id)
	if id == "" || strings.HasSuffix(id, ":") {
		id = syntheticOldBlendedNoise
	}

	xz, err := parseNumberField(d.XZScale, 1)
	if err != nil {
		return nil, err
	}
	y, err := parseNumberField(d.YScale, 1)
	if err != nil {
		return nil, err
	}
	xzFactor, err := parseNumberField(d.XZFactor, 80)
	if err != nil {
		return nil, err
	}
	yFactor, err := parseNumberField(d.YFactor, 160)
	if err != nil {
		return nil, err
	}
	if _, err := parseNumberField(d.SmearScaleMultiplier, 1); err != nil {
		return nil, err
	}
	if xzFactor != 0 {
		xz = xz / xzFactor
	}
	if yFactor != 0 {
		y = y / yFactor
	}
	return DNoise(id, xz, y), nil
}

// ---------------------------------------------------------------------------
// Splines
// ---------------------------------------------------------------------------

// parseSplineNode decodes a spline object, or a plain density function used as
// a spline value.
func (l *DatapackLoader) parseSplineNode(raw json.RawMessage) (*SplineNode, error) {
	b := bytes.TrimSpace(raw)
	if len(b) == 0 || bytes.Equal(b, []byte("null")) {
		return nil, errors.New("worldgen: empty or null spline value")
	}
	switch b[0] {
	case '{':
		var probe struct {
			Type       string            `json:"type"`
			Coordinate json.RawMessage   `json:"coordinate"`
			Points     []splinePointJSON `json:"points"`
		}
		if err := json.Unmarshal(b, &probe); err != nil {
			return nil, fmt.Errorf("worldgen: spline object: %w", err)
		}
		normType := strings.TrimPrefix(normalizeID(probe.Type), "minecraft:")
		if normType == "spline" || strings.TrimSpace(probe.Type) == "" {
			return l.buildSplineNode(probe.Coordinate, probe.Points)
		}
		n, err := l.parseDensityJSON(b)
		if err != nil {
			return nil, err
		}
		return &SplineNode{Coordinate: n}, nil

	case '"':
		n, err := l.parseDensityJSON(b)
		if err != nil {
			return nil, err
		}
		return &SplineNode{Coordinate: n}, nil

	default:
		var v float64
		if err := json.Unmarshal(b, &v); err != nil {
			return nil, fmt.Errorf("worldgen: spline value is not a number, string or object: %w", err)
		}
		return &SplineNode{IsConst: true, ConstVal: v}, nil
	}
}

// buildSplineNode assembles a SplineNode from its coordinate and control points.
func (l *DatapackLoader) buildSplineNode(coord json.RawMessage, points []splinePointJSON) (*SplineNode, error) {
	sn := &SplineNode{}
	if !isBlankJSON(coord) {
		n, err := l.parseDensityJSON(coord)
		if err != nil {
			return nil, fmt.Errorf("worldgen: spline coordinate: %w", err)
		}
		sn.Coordinate = n
	}
	if len(points) > 0 {
		sn.Points = make([]SplinePoint, len(points))
		for i := range points {
			v, err := l.parseSplineNode(points[i].Value)
			if err != nil {
				return nil, fmt.Errorf("worldgen: spline point %d: %w", i, err)
			}
			sn.Points[i] = SplinePoint{
				Location:   points[i].Location,
				Derivative: points[i].Derivative,
				Value:      v,
			}
		}
	}
	return sn, nil
}

// ---------------------------------------------------------------------------
// Noise settings loading
// ---------------------------------------------------------------------------

// LoadNoiseSettings loads a noise_settings document, instantiates every noise
// it references from the given world seed, and compiles the requested density
// programs.
func (l *DatapackLoader) LoadNoiseSettings(id string, seed int64) (*CompiledRouter, error) {
	id = normalizeID(id)
	if id == "" {
		return nil, errors.New("worldgen: empty noise settings id")
	}
	data, err := l.read(id, kindNoiseSettings)
	if err != nil {
		return nil, err
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	var settings NoiseSettings
	if err := json.Unmarshal(data, &settings); err != nil {
		return nil, fmt.Errorf("worldgen: noise settings %q: %w", id, err)
	}

	final, err := l.parseOptionalDensity(settings.NoiseRouter.FinalDensity, "final_density")
	if err != nil {
		return nil, err
	}
	if final == nil {
		return nil, fmt.Errorf("worldgen: noise settings %q: missing final_density", id)
	}

	raws := []json.RawMessage{
		settings.NoiseRouter.Temperature,
		settings.NoiseRouter.Vegetation,
		settings.NoiseRouter.Continents,
		settings.NoiseRouter.Erosion,
		settings.NoiseRouter.Depth,
		settings.NoiseRouter.Ridges,
	}
	var temperature, vegetation, continents, erosion, depth, ridges *DensityNode
	dst := []**DensityNode{&temperature, &vegetation, &continents, &erosion, &depth, &ridges}
	for i := range raws {
		n, err := l.parseOptionalDensity(raws[i], "")
		if err != nil {
			return nil, err
		}
		*dst[i] = n
	}

	// Collect exact noise IDs referenced by these roots (avoids stale/cross-load pollution).
	noiseSet := make(map[string]struct{})
	visited := make(map[*DensityNode]bool)
	var collectNode func(*DensityNode)
	var collectSpline func(*SplineNode)
	collectSpline = func(sn *SplineNode) {
		if sn == nil {
			return
		}
		collectNode(sn.Coordinate)
		for i := range sn.Points {
			collectSpline(sn.Points[i].Value)
		}
	}
	collectNode = func(n *DensityNode) {
		if n == nil || visited[n] {
			return
		}
		visited[n] = true
		switch n.Op {
		case OpNoise, OpShiftedNoise, OpWeirdScaled, OpShiftB:
			if n.NoiseName != "" {
				noiseSet[n.NoiseName] = struct{}{}
			}
		}
		collectNode(n.Arg1)
		collectNode(n.Arg2)
		collectNode(n.Arg3)
		collectSpline(n.Spline)
	}
	for _, root := range []*DensityNode{final, temperature, vegetation, continents, erosion, depth, ridges} {
		collectNode(root)
	}

	// Deterministic noise instantiation: sorted ids, positional fork.
	ids := make([]string, 0, len(noiseSet))
	for k := range noiseSet {
		ids = append(ids, k)
	}
	sort.Strings(ids)

	seedRng := NewXoroshiro(seed)
	pos := seedRng.ForkPositional()
	noises := make(map[string]*NormalNoise, len(ids))
	for _, nid := range ids {
		params, err := l.loadNoiseParamsLocked(nid)
		if err != nil {
			return nil, err
		}
		r := pos.FromHashOf(nid)
		noises[nid] = NewNormalNoise(&r, params.FirstOctave, params.Amplitudes)
	}

	compile := func(root *DensityNode) (*DensityProgram, error) {
		if root == nil {
			return nil, nil
		}
		p, err := CompileDensity(root, noises)
		if err != nil {
			return nil, fmt.Errorf("worldgen: compile density for %q: %w", id, err)
		}
		return p, nil
	}

	finalProg, err := compile(final)
	if err != nil {
		return nil, err
	}
	tempProg, err := compile(temperature)
	if err != nil {
		return nil, err
	}
	vegProg, err := compile(vegetation)
	if err != nil {
		return nil, err
	}
	contProg, err := compile(continents)
	if err != nil {
		return nil, err
	}
	eroProg, err := compile(erosion)
	if err != nil {
		return nil, err
	}
	depProg, err := compile(depth)
	if err != nil {
		return nil, err
	}
	ridProg, err := compile(ridges)
	if err != nil {
		return nil, err
	}

	return &CompiledRouter{
		Settings:     settings,
		Noises:       noises,
		FinalDensity: finalProg,
		Temperature:  tempProg,
		Vegetation:   vegProg,
		Continents:   contProg,
		Erosion:      eroProg,
		Depth:        depProg,
		Ridges:       ridProg,
	}, nil
}

// parseOptionalDensity parses a router slot, returning (nil, nil) for absent
// or null entries.
func (l *DatapackLoader) parseOptionalDensity(raw json.RawMessage, what string) (*DensityNode, error) {
	if isBlankJSON(raw) {
		return nil, nil
	}
	n, err := l.parseDensityJSON(raw)
	if err != nil {
		if what != "" {
			return nil, fmt.Errorf("worldgen: %s: %w", what, err)
		}
		return nil, err
	}
	return n, nil
}
