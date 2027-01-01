package random

// WorldGen is a Source over a Legacy or a Xoroshiro generator. The wrapped
// generator is kept concrete so the hot path stays free of dynamic calls.
type WorldGen struct {
	legacy *Legacy
	xoro   *Xoroshiro
	gauss  gaussian
}

// NewWorldGen wraps an existing generator.
func NewWorldGen(of Source) *WorldGen {
	w := &WorldGen{}
	switch g := of.(type) {
	case *Legacy:
		w.legacy = g
	case *Xoroshiro:
		w.xoro = g
	default:
		panic("random: unsupported generator")
	}
	return w
}

// next is the legacy draw in terms of the wrapped generator.
func (w *WorldGen) next(n uint) int32 {
	if w.legacy != nil {
		return w.legacy.next(n)
	}
	return int32(uint64(w.xoro.Long()) >> (64 - n))
}

// SetSeed seeds the wrapped generator but keeps a Gaussian already drawn.
func (w *WorldGen) SetSeed(seed int64) {
	if w.legacy != nil {
		w.legacy.SetSeed(seed)
		return
	}
	w.xoro.SetSeed(seed)
}

func (w *WorldGen) Int() int32      { return w.next(32) }
func (w *WorldGen) Long() int64     { return lcgLong(w) }
func (w *WorldGen) Bool() bool      { return lcgBool(w) }
func (w *WorldGen) Float() float32  { return lcgFloat32(w) }
func (w *WorldGen) Double() float64 { return lcgFloat64(w) }

func (w *WorldGen) IntN(n int32) int32 { return lcgIntN(w, n) }
func (w *WorldGen) Gaussian() float64  { return nextGaussian(w, &w.gauss) }

// Fork returns the child of the wrapped generator.
func (w *WorldGen) Fork() Source {
	if w.legacy != nil {
		return w.legacy.Fork()
	}
	return w.xoro.Fork()
}

// ForkPositional returns the positional generator of the wrapped one.
func (w *WorldGen) ForkPositional() Positional {
	if w.legacy != nil {
		return w.legacy.ForkPositional()
	}
	return w.xoro.ForkPositional()
}

// Consume discards n 32-bit draws.
func (w *WorldGen) Consume(n int) {
	if w.legacy != nil {
		w.legacy.Consume(n)
		return
	}
	w.xoro.Consume(n)
}

// SetDecorationSeed seeds the stream of one decoration.
func (w *WorldGen) SetDecorationSeed(level int64, x, z int32) int64 {
	w.SetSeed(level)
	a := w.Long() | 1
	b := w.Long() | 1
	s := (int64(x)*a + int64(z)*b) ^ level
	w.SetSeed(s)
	return s
}

// SetFeatureSeed seeds the stream of one placement attempt of a feature.
func (w *WorldGen) SetFeatureSeed(decoration int64, index, step int32) {
	w.SetSeed(decoration + int64(index) + int64(10000*step))
}

// SetLargeFeatureSeed seeds the stream of one large feature, per chunk.
func (w *WorldGen) SetLargeFeatureSeed(level int64, cx, cz int32) {
	w.SetSeed(level)
	a := w.Long()
	b := w.Long()
	w.SetSeed(int64(cx)*a ^ int64(cz)*b ^ level)
}

// SetLargeFeatureWithSalt seeds the stream of a large feature with a salt.
func (w *WorldGen) SetLargeFeatureWithSalt(level int64, rx, rz, salt int32) {
	w.SetSeed(int64(rx)*341873128712 + int64(rz)*132897987541 + level + int64(salt))
}

// Slime returns the generator of the slime spawns of one chunk.
func Slime(cx, cz int32, level, salt int64) *Legacy {
	return NewLegacy(level + int64(cx*cx*4987142) + int64(cx*5947611) +
		int64(cz*cz)*4392871 + int64(cz*389711) ^ salt)
}
