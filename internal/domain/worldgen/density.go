// Package worldgen — density.go
//
// Clean-room, zero-allocation DensityFunction VM:
//
//   - A declarative DAG (DensityNode / SplineNode) that may share sub-trees.
//   - CompileDensity flattens that DAG into two contiguous instruction
//     streams (ops2D / ops3D) plus flat spline tables, deduplicating shared
//     *DensityNode pointers through a map during compilation.
//   - DensityScratch executes a compiled program either at a single point or
//     over a whole vertical column. Every 2D (Y independent) instruction is
//     hoisted out of the Y loop automatically, and every column instruction
//     writes straight into a preallocated flat buffer: 0 allocs/op.
package worldgen

import (
	"errors"
	"fmt"
	"math"
)

// ---------------------------------------------------------------------------
// Opcodes
// ---------------------------------------------------------------------------

// DensityOp identifies a single compiled density instruction.
type DensityOp uint8

const (
	OpConst DensityOp = iota
	OpAdd
	OpMul
	OpMin
	OpMax
	OpAbs
	OpSquare
	OpCube
	OpHalfNeg
	OpQuarterNeg
	OpSqueeze
	OpClamp
	OpYClampedGradient
	OpNoise
	OpShiftedNoise
	OpRangeChoice
	OpSpline
	OpWeirdScaled
	OpShiftB
)

// DShiftB constructs a 2D axis-swapped shift_b node: 4 * noise(z*0.25, x*0.25, 0).
func DShiftB(name string) *DensityNode {
	return &DensityNode{Op: OpShiftB, NoiseName: name, XZScale: 0.25, Force2D: true}
}

// ---------------------------------------------------------------------------
// Declarative AST
// ---------------------------------------------------------------------------

// SplinePoint is one control point of a cubic Hermite spline.
type SplinePoint struct {
	Location   float64
	Derivative float64
	Value      *SplineNode // either a nested spline or a leaf constant/node
}

// SplineNode is a cubic Hermite spline driven by a coordinate density.
type SplineNode struct {
	IsConst    bool
	ConstVal   float64
	Coordinate *DensityNode
	Points     []SplinePoint // sorted ascending by Location
}

// DensityNode is one node of a density function DAG.
type DensityNode struct {
	Op        DensityOp
	ConstVal  float64
	Arg1      *DensityNode
	Arg2      *DensityNode
	Arg3      *DensityNode
	Arg4      *DensityNode
	Arg5      *DensityNode
	NoiseName string
	XZScale   float64
	YScale    float64
	MinVal    float64
	MaxVal    float64
	FromVal   float64
	ToVal     float64
	RarityType uint8
	Spline    *SplineNode
	Force2D   bool
}

// DConst builds a constant leaf.
func DConst(v float64) *DensityNode { return &DensityNode{Op: OpConst, ConstVal: v} }

// DAdd builds a sum node.
func DAdd(a, b *DensityNode) *DensityNode { return &DensityNode{Op: OpAdd, Arg1: a, Arg2: b} }

// DMul builds a product node.
func DMul(a, b *DensityNode) *DensityNode { return &DensityNode{Op: OpMul, Arg1: a, Arg2: b} }

// DMin builds a minimum node.
func DMin(a, b *DensityNode) *DensityNode { return &DensityNode{Op: OpMin, Arg1: a, Arg2: b} }

// DMax builds a maximum node.
func DMax(a, b *DensityNode) *DensityNode { return &DensityNode{Op: OpMax, Arg1: a, Arg2: b} }

// DMap wraps a single-argument mapping opcode.
func DMap(op DensityOp, a *DensityNode) *DensityNode {
	return &DensityNode{Op: op, Arg1: a}
}

// DClamp builds a clamp node.
func DClamp(a *DensityNode, lo, hi float64) *DensityNode {
	return &DensityNode{Op: OpClamp, Arg1: a, MinVal: lo, MaxVal: hi}
}

// DYClampedGradient builds a Y driven linear ramp.
func DYClampedGradient(fromY, toY, fromVal, toVal float64) *DensityNode {
	return &DensityNode{
		Op:      OpYClampedGradient,
		MinVal:  fromY,
		MaxVal:  toY,
		FromVal: fromVal,
		ToVal:   toVal,
	}
}

// DNoise builds a scaled noise sample.
func DNoise(name string, xzScale, yScale float64) *DensityNode {
	return &DensityNode{Op: OpNoise, NoiseName: name, XZScale: xzScale, YScale: yScale}
}

// DShiftedNoise builds a noise sample evaluated at shifted coordinates.
func DShiftedNoise(name string, xzScale, yScale float64, sx, sy, sz *DensityNode) *DensityNode {
	return &DensityNode{
		Op:        OpShiftedNoise,
		NoiseName: name,
		XZScale:   xzScale,
		YScale:    yScale,
		Arg1:      sx,
		Arg2:      sy,
		Arg3:      sz,
	}
}

// DRangeChoice selects between two branches based on an input range.
func DRangeChoice(input *DensityNode, minInc, maxExc float64, whenIn, whenOut *DensityNode) *DensityNode {
	return &DensityNode{
		Op:     OpRangeChoice,
		Arg1:   input,
		MinVal: minInc,
		MaxVal: maxExc,
		Arg2:   whenIn,
		Arg3:   whenOut,
	}
}

// DCache2D returns a shallow clone of a forced-Y-independent node.
func DCache2D(a *DensityNode) *DensityNode {
	if a == nil {
		return nil
	}
	c := *a
	c.Force2D = true
	return &c
}

// DSpline wraps a compiled spline.
func DSpline(s *SplineNode) *DensityNode { return &DensityNode{Op: OpSpline, Spline: s} }

// DWeirdScaled builds a rarity scaled noise sample.
func DWeirdScaled(input *DensityNode, noiseName string, rarityType uint8) *DensityNode {
	return &DensityNode{Op: OpWeirdScaled, Arg1: input, NoiseName: noiseName, RarityType: rarityType}
}

// ---------------------------------------------------------------------------
// Compiled program
// ---------------------------------------------------------------------------

// densityInst is one flat instruction. Registers are dense int32 indices.
type densityInst struct {
	op       DensityOp
	dst      int32
	a, b, c  int32
	constVal float64
	xzScale  float64
	yScale   float64
	minVal   float64
	maxVal   float64
	fromVal  float64
	toVal    float64
	rarity   uint8
	noise    *NormalNoise
	spl      int32
}

// compiledSpline is a flattened spline: a coordinate register plus a
// contiguous run of points.
type compiledSpline struct {
	coordReg int32
	ptsStart int32
	ptsEnd   int32
}

// compiledSplinePoint is a flattened spline control point.
type compiledSplinePoint struct {
	loc      float64
	deriv    float64
	constVal float64
	reg      int32 // >= 0: scalar register holding the value
	spl      int32 // >= 0: nested spline index
}

// DensityProgram is a compiled, flat density function.
type DensityProgram struct {
	ops2D    []densityInst
	ops3D    []densityInst
	splines  []compiledSpline
	spts     []compiledSplinePoint
	reg2D    []bool
	numRegs  int
	outReg   int
	outIs2D  bool
	noises   []*NormalNoise
}

// NumOps2D reports the number of Y independent instructions.
func (p *DensityProgram) NumOps2D() int {
	if p == nil {
		return 0
	}
	return len(p.ops2D)
}

// NumOps3D reports the number of Y dependent instructions.
func (p *DensityProgram) NumOps3D() int {
	if p == nil {
		return 0
	}
	return len(p.ops3D)
}

// NumRegs reports the number of virtual registers.
func (p *DensityProgram) NumRegs() int {
	if p == nil {
		return 0
	}
	return p.numRegs
}

// ---------------------------------------------------------------------------
// Compilation
// ---------------------------------------------------------------------------

type densityCompiler struct {
	noises   map[string]*NormalNoise
	insts2D  []densityInst
	insts3D  []densityInst
	splines  []compiledSpline
	spts     []compiledSplinePoint
	reg2D    []bool
	memo2D   map[*DensityNode]int32
	memo3D   map[*DensityNode]int32
	is2DMemo map[*DensityNode]bool
	visiting map[*DensityNode]bool
	nilReg   int32
	missing  string
	err      error
}

func (c *densityCompiler) splineIs2D(s *SplineNode) bool {
	if s == nil {
		return true
	}
	if !c.nodeIs2D(s.Coordinate) {
		return false
	}
	for i := range s.Points {
		v := s.Points[i].Value
		if v == nil || v.IsConst {
			continue
		}
		if len(v.Points) == 0 && v.Coordinate == nil {
			continue
		}
		if !c.splineIs2D(v) {
			return false
		}
	}
	return true
}

func (c *densityCompiler) nodeIs2D(n *DensityNode) bool {
	if n == nil {
		return true
	}
	if v, ok := c.is2DMemo[n]; ok {
		return v
	}
	if c.visiting[n] {
		if c.err == nil {
			c.err = errors.New("worldgen: CompileDensity: cyclic density graph")
		}
		return false
	}
	c.visiting[n] = true
	var res bool
	if n.Force2D {
		res = true
	} else {
		switch n.Op {
		case OpConst, OpShiftB:
			res = true
		case OpNoise:
			res = n.YScale == 0
		case OpYClampedGradient, OpWeirdScaled:
			res = false
		case OpShiftedNoise:
			res = n.YScale == 0 && c.nodeIs2D(n.Arg1) && c.nodeIs2D(n.Arg3)
		case OpSpline:
			res = c.splineIs2D(n.Spline)
		case OpRangeChoice:
			res = c.nodeIs2D(n.Arg1) && c.nodeIs2D(n.Arg2) && c.nodeIs2D(n.Arg3)
		default:
			res = c.nodeIs2D(n.Arg1) && c.nodeIs2D(n.Arg2)
		}
	}
	delete(c.visiting, n)
	c.is2DMemo[n] = res
	return res
}

func (c *densityCompiler) newReg(two bool) int32 {
	c.reg2D = append(c.reg2D, two)
	return int32(len(c.reg2D) - 1)
}

func (c *densityCompiler) emit(two bool, in densityInst) {
	if two {
		c.insts2D = append(c.insts2D, in)
	} else {
		c.insts3D = append(c.insts3D, in)
	}
}

// compileNil yields a shared constant-zero scalar register.
func (c *densityCompiler) compileNil() int32 {
	if c.nilReg >= 0 {
		return c.nilReg
	}
	r := c.newReg(true)
	c.insts2D = append(c.insts2D, densityInst{op: OpConst, dst: r, spl: -1})
	c.nilReg = r
	return r
}

func (c *densityCompiler) compile(n *DensityNode, two bool) int32 {
	if n == nil {
		return c.compileNil()
	}
	m := c.memo3D
	if two {
		m = c.memo2D
	}
	if r, ok := m[n]; ok {
		return r
	}
	r := c.newReg(two)
	if two {
		c.memo2D[n] = r
	} else {
		c.memo3D[n] = r
	}
	c.build(n, two, r)
	return r
}

func (c *densityCompiler) build(n *DensityNode, two bool, dst int32) {
	in := densityInst{
		op:       n.Op,
		dst:      dst,
		a:        -1,
		b:        -1,
		c:        -1,
		xzScale:  n.XZScale,
		yScale:   n.YScale,
		minVal:   n.MinVal,
		maxVal:   n.MaxVal,
		fromVal:  n.FromVal,
		toVal:    n.ToVal,
		rarity:   n.RarityType,
		spl:      -1,
	}

	sub := func(child *DensityNode) int32 {
		if child == nil {
			return c.compileNil()
		}
		return c.compile(child, two || c.nodeIs2D(child))
	}

	switch n.Op {
	case OpConst:
		in.constVal = n.ConstVal

	case OpAdd, OpMul, OpMin, OpMax:
		in.a = sub(n.Arg1)
		in.b = sub(n.Arg2)

	case OpAbs, OpSquare, OpCube, OpHalfNeg, OpQuarterNeg, OpSqueeze, OpClamp:
		in.a = sub(n.Arg1)

	case OpYClampedGradient:
		// leaf: driven purely by y

	case OpNoise, OpShiftB:
		nz, ok := c.noises[n.NoiseName]
		if !ok || nz == nil {
			if c.missing == "" {
				c.missing = n.NoiseName
			}
		}
		in.noise = nz

	case OpShiftedNoise:
		in.a = sub(n.Arg1)
		in.b = sub(n.Arg2)
		in.c = sub(n.Arg3)
		nz, ok := c.noises[n.NoiseName]
		if !ok || nz == nil {
			if c.missing == "" {
				c.missing = n.NoiseName
			}
		}
		in.noise = nz

	case OpRangeChoice:
		in.a = sub(n.Arg1)
		in.b = sub(n.Arg2)
		in.c = sub(n.Arg3)

	case OpSpline:
		in.spl = c.compileSpline(n.Spline, two)

	case OpWeirdScaled:
		in.a = sub(n.Arg1)
		nz, ok := c.noises[n.NoiseName]
		if !ok || nz == nil {
			if c.missing == "" {
				c.missing = n.NoiseName
			}
		}
		in.noise = nz
	default:
		if c.err == nil {
			c.err = fmt.Errorf("worldgen: CompileDensity: unknown op %d", n.Op)
		}
	}

	c.emit(two, in)
}

func (c *densityCompiler) compileSpline(s *SplineNode, two bool) int32 {
	if s == nil {
		return -1
	}

	var coordReg int32
	if s.Coordinate != nil {
		coordReg = c.compile(s.Coordinate, two || c.nodeIs2D(s.Coordinate))
	} else {
		coordReg = c.compileNil()
	}

	// Ensure points are sorted ascending by Location without mutating caller slice.
	pts := s.Points
	sorted := true
	for i := 1; i < len(pts); i++ {
		if pts[i].Location < pts[i-1].Location {
			sorted = false
			break
		}
	}
	if !sorted {
		cpPts := make([]SplinePoint, len(pts))
		copy(cpPts, pts)
		for i := 1; i < len(cpPts); i++ {
			v := cpPts[i]
			j := i - 1
			for j >= 0 && cpPts[j].Location > v.Location {
				cpPts[j+1] = cpPts[j]
				j--
			}
			cpPts[j+1] = v
		}
		pts = cpPts
	}

	// Compile child splines BEFORE appending parent points to c.spts so parent
	// points occupy one strictly contiguous [start:end] slice in c.spts!
	compiled := make([]compiledSplinePoint, len(pts))
	for i := range pts {
		pt := &pts[i]
		cp := compiledSplinePoint{loc: pt.Location, deriv: pt.Derivative, reg: -1, spl: -1}
		v := pt.Value
		switch {
		case v == nil:
			cp.constVal = 0
		case v.IsConst:
			cp.constVal = v.ConstVal
		case len(v.Points) > 0:
			cp.spl = c.compileSpline(v, two)
		case v.Coordinate != nil:
			cp.reg = c.compile(v.Coordinate, two || c.nodeIs2D(v.Coordinate))
		default:
			cp.constVal = v.ConstVal
		}
		compiled[i] = cp
	}

	start := int32(len(c.spts))
	c.spts = append(c.spts, compiled...)
	c.splines = append(c.splines, compiledSpline{
		coordReg: coordReg,
		ptsStart: start,
		ptsEnd:   int32(len(c.spts)),
	})
	return int32(len(c.splines) - 1)
}

// CompileDensity flattens a density DAG into an executable program.
func CompileDensity(root *DensityNode, noises map[string]*NormalNoise) (*DensityProgram, error) {
	if root == nil {
		return nil, errors.New("worldgen: CompileDensity: nil root")
	}
	c := &densityCompiler{
		noises:   noises,
		memo2D:   map[*DensityNode]int32{},
		memo3D:   map[*DensityNode]int32{},
		is2DMemo: map[*DensityNode]bool{},
		visiting: map[*DensityNode]bool{},
		nilReg:   -1,
	}
	root2D := c.nodeIs2D(root)
	if c.err != nil {
		return nil, c.err
	}
	out := c.compile(root, root2D)
	if c.err != nil {
		return nil, c.err
	}
	if c.missing != "" {
		return nil, fmt.Errorf("worldgen: CompileDensity: missing noise %q", c.missing)
	}
	return &DensityProgram{
		ops2D:   c.insts2D,
		ops3D:   c.insts3D,
		splines: c.splines,
		spts:    c.spts,
		reg2D:   c.reg2D,
		numRegs: len(c.reg2D),
		outReg:  int(out),
		outIs2D: root2D,
	}, nil
}

// ---------------------------------------------------------------------------
// Evaluator
// ---------------------------------------------------------------------------

// DensityScratch is a reusable, allocation free evaluator.
type DensityScratch struct {
	maxCol     int
	colBuf     []float64
	scalarRegs []float64
	tmp        []float64
}

// NewDensityScratch preallocates every buffer a program needs.
func NewDensityScratch(prog *DensityProgram, maxColumnLen int) *DensityScratch {
	if maxColumnLen < 0 {
		maxColumnLen = 0
	}
	s := &DensityScratch{maxCol: maxColumnLen}
	if prog != nil && prog.numRegs > 0 {
		s.scalarRegs = make([]float64, prog.numRegs)
		s.colBuf = make([]float64, prog.numRegs*maxColumnLen)
	}
	s.tmp = make([]float64, maxColumnLen)
	return s
}

func (s *DensityScratch) col(r int32) []float64 {
	off := int(r) * s.maxCol
	return s.colBuf[off : off+s.maxCol]
}

// ---------------------------------------------------------------------------
// Spline evaluation (flat, pointer free)
// ---------------------------------------------------------------------------

func (s *DensityScratch) splinePointValue(p *DensityProgram, i int32) float64 {
	pt := &p.spts[i]
	if pt.spl >= 0 {
		sp := &p.splines[pt.spl]
		return s.splineRange(p, sp.ptsStart, sp.ptsEnd, s.scalarRegs[sp.coordReg])
	}
	if pt.reg >= 0 {
		return s.scalarRegs[pt.reg]
	}
	return pt.constVal
}

func (s *DensityScratch) splineRange(p *DensityProgram, start, end int32, c float64) float64 {
	if end <= start {
		return 0
	}
	pts := p.spts
	first := &pts[start]
	if end-start == 1 || math.IsNaN(c) || c <= first.loc {
		return s.splinePointValue(p, start) + first.deriv*(c-first.loc)
	}
	last := &pts[end-1]
	if c >= last.loc {
		return s.splinePointValue(p, end-1) + last.deriv*(c-last.loc)
	}

	lo, hi := int32(start), int32(end-1)
	for lo+1 < hi {
		mid := (lo + hi) >> 1
		if pts[mid].loc <= c {
			lo = mid
		} else {
			hi = mid
		}
	}

	p0 := &pts[lo]
	p1 := &pts[lo+1]
	v0 := s.splinePointValue(p, lo)
	v1 := s.splinePointValue(p, lo+1)

	d := p1.loc - p0.loc
	if d == 0 {
		return v0
	}
	t := (c - p0.loc) / d
	dv := v1 - v0
	lerp := v0 + t*dv
	om := 1 - t
	return lerp + t*om*((p0.deriv*d-dv)*om + (-p1.deriv*d+dv)*t)
}

func (s *DensityScratch) regValCol(p *DensityProgram, reg int32, j int) float64 {
	if p.reg2D[reg] {
		return s.scalarRegs[reg]
	}
	return s.col(reg)[j]
}

func (s *DensityScratch) splinePointValueCol(p *DensityProgram, i int32, j int) float64 {
	pt := &p.spts[i]
	if pt.spl >= 0 {
		sp := &p.splines[pt.spl]
		return s.splineRangeCol(p, sp.ptsStart, sp.ptsEnd, s.regValCol(p, sp.coordReg, j), j)
	}
	if pt.reg >= 0 {
		return s.regValCol(p, pt.reg, j)
	}
	return pt.constVal
}

func (s *DensityScratch) splineRangeCol(p *DensityProgram, start, end int32, c float64, j int) float64 {
	if end <= start {
		return 0
	}
	pts := p.spts
	first := &pts[start]
	if end-start == 1 || math.IsNaN(c) || c <= first.loc {
		return s.splinePointValueCol(p, start, j) + first.deriv*(c-first.loc)
	}
	last := &pts[end-1]
	if c >= last.loc {
		return s.splinePointValueCol(p, end-1, j) + last.deriv*(c-last.loc)
	}

	lo, hi := int32(start), int32(end-1)
	for lo+1 < hi {
		mid := (lo + hi) >> 1
		if pts[mid].loc <= c {
			lo = mid
		} else {
			hi = mid
		}
	}

	p0 := &pts[lo]
	p1 := &pts[lo+1]
	v0 := s.splinePointValueCol(p, lo, j)
	v1 := s.splinePointValueCol(p, lo+1, j)

	d := p1.loc - p0.loc
	if d == 0 {
		return v0
	}
	t := (c - p0.loc) / d
	dv := v1 - v0
	lerp := v0 + t*dv
	om := 1 - t
	return lerp + t*om*((p0.deriv*d-dv)*om + (-p1.deriv*d+dv)*t)
}

func (s *DensityScratch) evalSpline(p *DensityProgram, idx int32) float64 {
	if idx < 0 {
		return 0
	}
	sp := &p.splines[idx]
	return s.splineRange(p, sp.ptsStart, sp.ptsEnd, s.scalarRegs[sp.coordReg])
}

// ---------------------------------------------------------------------------
// Scalar (point) execution
// ---------------------------------------------------------------------------

func (s *DensityScratch) evalScalar(p *DensityProgram, in *densityInst, x, y, z float64) {
	r := s.scalarRegs
	switch in.op {
	case OpConst:
		r[in.dst] = in.constVal

	case OpAdd:
		r[in.dst] = r[in.a] + r[in.b]
	case OpMul:
		r[in.dst] = r[in.a] * r[in.b]
	case OpMin:
		a, b := r[in.a], r[in.b]
		if b < a {
			r[in.dst] = b
		} else {
			r[in.dst] = a
		}
	case OpMax:
		a, b := r[in.a], r[in.b]
		if b > a {
			r[in.dst] = b
		} else {
			r[in.dst] = a
		}

	case OpAbs:
		v := r[in.a]
		if v < 0 {
			v = -v
		}
		r[in.dst] = v
	case OpSquare:
		v := r[in.a]
		r[in.dst] = v * v
	case OpCube:
		v := r[in.a]
		r[in.dst] = v * v * v
	case OpHalfNeg:
		v := r[in.a]
		if v > 0 {
			r[in.dst] = v
		} else {
			r[in.dst] = v * 0.5
		}
	case OpQuarterNeg:
		v := r[in.a]
		if v > 0 {
			r[in.dst] = v
		} else {
			r[in.dst] = v * 0.25
		}
	case OpSqueeze:
		v := r[in.a]
		if v < -1 {
			v = -1
		} else if v > 1 {
			v = 1
		}
		r[in.dst] = v/2.0 - v*v*v/24.0
	case OpClamp:
		v := r[in.a]
		if v < in.minVal {
			v = in.minVal
		} else if v > in.maxVal {
			v = in.maxVal
		}
		r[in.dst] = v

	case OpYClampedGradient:
		t := 0.0
		if d := in.maxVal - in.minVal; d != 0 {
			t = (y - in.minVal) / d
		}
		if t < 0 {
			t = 0
		} else if t > 1 {
			t = 1
		}
		r[in.dst] = in.fromVal + t*(in.toVal-in.fromVal)

	case OpNoise:
		if in.noise != nil {
			r[in.dst] = in.noise.Sample(x*in.xzScale, y*in.yScale, z*in.xzScale)
		} else {
			r[in.dst] = 0
		}

	case OpShiftB:
		if in.noise != nil {
			r[in.dst] = in.noise.Sample(z*0.25, x*0.25, 0) * 4.0
		} else {
			r[in.dst] = 0
		}

	case OpShiftedNoise:
		if in.noise != nil {
			r[in.dst] = in.noise.Sample(
				(x+r[in.a])*in.xzScale,
				(y+r[in.b])*in.yScale,
				(z+r[in.c])*in.xzScale)
		}

	case OpRangeChoice:
		v := r[in.a]
		if v >= in.minVal && v < in.maxVal {
			r[in.dst] = r[in.b]
		} else {
			r[in.dst] = r[in.c]
		}

	case OpSpline:
		r[in.dst] = s.evalSpline(p, in.spl)

	case OpWeirdScaled:
		if in.noise != nil {
			v := r[in.a]
			var rarity float64
			if in.rarity == 2 {
				switch {
				case v < -0.75:
					rarity = 0.5
				case v < -0.5:
					rarity = 0.75
				case v < 0.5:
					rarity = 1.0
				case v < 0.75:
					rarity = 2.0
				default:
					rarity = 3.0
				}
			} else {
				switch {
				case v < -0.5:
					rarity = 0.75
				case v < 0:
					rarity = 1.0
				case v < 0.5:
					rarity = 1.5
				default:
					rarity = 2.0
				}
			}
			r[in.dst] = rarity * math.Abs(in.noise.Sample(x/rarity, y/rarity, z/rarity))
		}
	}
}

func (s *DensityScratch) runScalar(p *DensityProgram, x, y, z float64) {
	for i := range p.ops2D {
		s.evalScalar(p, &p.ops2D[i], x, 0, z)
	}
	for i := range p.ops3D {
		s.evalScalar(p, &p.ops3D[i], x, y, z)
	}
}

// EvalPoint evaluates the whole program at a single coordinate.
func (s *DensityScratch) EvalPoint(prog *DensityProgram, x, y, z float64) float64 {
	if prog == nil || prog.numRegs == 0 {
		return 0
	}
	s.runScalar(prog, x, y, z)
	return s.scalarRegs[prog.outReg]
}

// ---------------------------------------------------------------------------
// Column execution
// ---------------------------------------------------------------------------

func (s *DensityScratch) unCol(dst, src []float64, n int, op DensityOp, minVal, maxVal float64) {
	_ = dst[n-1]
	switch op {
	case OpAbs:
		for i := 0; i < n; i++ {
			v := src[i]
			if v < 0 {
				v = -v
			}
			dst[i] = v
		}
	case OpSquare:
		for i := 0; i < n; i++ {
			v := src[i]
			dst[i] = v * v
		}
	case OpCube:
		for i := 0; i < n; i++ {
			v := src[i]
			dst[i] = v * v * v
		}
	case OpHalfNeg:
		for i := 0; i < n; i++ {
			v := src[i]
			if v > 0 {
				dst[i] = v
			} else {
				dst[i] = v * 0.5
			}
		}
	case OpQuarterNeg:
		for i := 0; i < n; i++ {
			v := src[i]
			if v > 0 {
				dst[i] = v
			} else {
				dst[i] = v * 0.25
			}
		}
	case OpSqueeze:
		for i := 0; i < n; i++ {
			v := src[i]
			if v < -1 {
				v = -1
			} else if v > 1 {
				v = 1
			}
			dst[i] = v/2.0 - v*v*v/24.0
		}
	case OpClamp:
		for i := 0; i < n; i++ {
			v := src[i]
			if v < minVal {
				v = minVal
			} else if v > maxVal {
				v = maxVal
			}
			dst[i] = v
		}
	}
}

func (s *DensityScratch) binCol(dst, a, b []float64, n int, op DensityOp) {
	_ = dst[n-1]
	switch op {
	case OpAdd:
		for i := 0; i < n; i++ {
			dst[i] = a[i] + b[i]
		}
	case OpMul:
		for i := 0; i < n; i++ {
			dst[i] = a[i] * b[i]
		}
	case OpMin:
		for i := 0; i < n; i++ {
			av, bv := a[i], b[i]
			if bv < av {
				dst[i] = bv
			} else {
				dst[i] = av
			}
		}
	case OpMax:
		for i := 0; i < n; i++ {
			av, bv := a[i], b[i]
			if bv > av {
				dst[i] = bv
			} else {
				dst[i] = av
			}
		}
	}
}

func (s *DensityScratch) runColumn(p *DensityProgram, x, z float64, ys []float64, out []float64) {
	n := len(ys)
	if n > s.maxCol {
		n = s.maxCol
	}
	if n > len(out) {
		n = len(out)
	}
	if n <= 0 {
		return
	}

	tmp := s.tmp[:n]
	r := s.scalarRegs

	for i := range p.ops3D {
		in := &p.ops3D[i]
		dst := s.col(in.dst)

		switch in.op {
		case OpConst:
			v := in.constVal
			for j := 0; j < n; j++ {
				dst[j] = v
			}

		case OpAdd, OpMul, OpMin, OpMax:
			a2 := p.reg2D[in.a]
			b2 := p.reg2D[in.b]
			switch {
			case a2 && !b2:
				v := r[in.a]
				src := s.col(in.b)
				switch in.op {
				case OpAdd:
					for j := 0; j < n; j++ {
						dst[j] = v + src[j]
					}
				case OpMul:
					for j := 0; j < n; j++ {
						dst[j] = v * src[j]
					}
				case OpMin:
					for j := 0; j < n; j++ {
						bv := src[j]
						if bv < v {
							dst[j] = bv
						} else {
							dst[j] = v
						}
					}
				case OpMax:
					for j := 0; j < n; j++ {
						bv := src[j]
						if bv > v {
							dst[j] = bv
						} else {
							dst[j] = v
						}
					}
				}
			case b2 && !a2:
				v := r[in.b]
				src := s.col(in.a)
				switch in.op {
				case OpAdd:
					for j := 0; j < n; j++ {
						dst[j] = src[j] + v
					}
				case OpMul:
					for j := 0; j < n; j++ {
						dst[j] = src[j] * v
					}
				case OpMin:
					for j := 0; j < n; j++ {
						av := src[j]
						if av < v {
							dst[j] = av
						} else {
							dst[j] = v
						}
					}
				case OpMax:
					for j := 0; j < n; j++ {
						av := src[j]
						if av > v {
							dst[j] = av
						} else {
							dst[j] = v
						}
					}
				}
			default:
				s.binCol(dst, s.col(in.a), s.col(in.b), n, in.op)
			}

		case OpAbs, OpSquare, OpCube, OpHalfNeg, OpQuarterNeg, OpSqueeze, OpClamp:
			s.unCol(dst, s.col(in.a), n, in.op, in.minVal, in.maxVal)

		case OpYClampedGradient:
			d := in.maxVal - in.minVal
			lo := in.minVal
			fv, tv := in.fromVal, in.toVal
			dv := tv - fv
			_ = dst[n-1]
			for j := 0; j < n; j++ {
				t := 0.0
				if d != 0 {
					t = (ys[j] - lo) / d
				}
				if t < 0 {
					t = 0
				} else if t > 1 {
					t = 1
				}
				dst[j] = fv + t*dv
			}

		case OpNoise:
			if in.noise != nil {
				ysc := in.yScale
				for j := 0; j < n; j++ {
					tmp[j] = ys[j] * ysc
				}
				in.noise.SampleColumn(x*in.xzScale, z*in.xzScale, tmp, dst[:n])
			}

		case OpShiftedNoise:
			if in.noise != nil {
				a2, b2, c2 := p.reg2D[in.a], p.reg2D[in.b], p.reg2D[in.c]
				if a2 && c2 {
					xo := (x + r[in.a]) * in.xzScale
					zo := (z + r[in.c]) * in.xzScale
					ysc := in.yScale
					if b2 {
						sy := r[in.b] * ysc
						for j := 0; j < n; j++ {
							tmp[j] = ys[j]*ysc + sy
						}
					} else {
						bCol := s.col(in.b)
						for j := 0; j < n; j++ {
							tmp[j] = (ys[j] + bCol[j]) * ysc
						}
					}
					in.noise.SampleColumn(xo, zo, tmp[:n], dst[:n])
				} else {
					_ = dst[n-1]
					for j := 0; j < n; j++ {
						sx := s.regValCol(p, in.a, j)
						sy := s.regValCol(p, in.b, j)
						sz := s.regValCol(p, in.c, j)
						dst[j] = in.noise.Sample((x+sx)*in.xzScale, (ys[j]+sy)*in.yScale, (z+sz)*in.xzScale)
					}
				}
			}

		case OpRangeChoice:
			lo, hi := in.minVal, in.maxVal
			a2, b2, c2 := p.reg2D[in.a], p.reg2D[in.b], p.reg2D[in.c]
			if a2 {
				v := r[in.a]
				if v >= lo && v < hi {
					if b2 {
						res := r[in.b]
						for j := 0; j < n; j++ {
							dst[j] = res
						}
					} else {
						copy(dst[:n], s.col(in.b)[:n])
					}
				} else {
					if c2 {
						res := r[in.c]
						for j := 0; j < n; j++ {
							dst[j] = res
						}
					} else {
						copy(dst[:n], s.col(in.c)[:n])
					}
				}
			} else {
				src := s.col(in.a)
				_ = dst[n-1]
				switch {
				case b2 && c2:
					vb, vc := r[in.b], r[in.c]
					for j := 0; j < n; j++ {
						if src[j] >= lo && src[j] < hi {
							dst[j] = vb
						} else {
							dst[j] = vc
						}
					}
				case b2 && !c2:
					vb, outCol := r[in.b], s.col(in.c)
					for j := 0; j < n; j++ {
						if src[j] >= lo && src[j] < hi {
							dst[j] = vb
						} else {
							dst[j] = outCol[j]
						}
					}
				case !b2 && c2:
					inCol, vc := s.col(in.b), r[in.c]
					for j := 0; j < n; j++ {
						if src[j] >= lo && src[j] < hi {
							dst[j] = inCol[j]
						} else {
							dst[j] = vc
						}
					}
				default:
					inCol, outCol := s.col(in.b), s.col(in.c)
					for j := 0; j < n; j++ {
						if src[j] >= lo && src[j] < hi {
							dst[j] = inCol[j]
						} else {
							dst[j] = outCol[j]
						}
					}
				}
			}

		case OpSpline:
			if in.spl >= 0 {
				sp := &p.splines[in.spl]
				start, end := sp.ptsStart, sp.ptsEnd
				_ = dst[n-1]
				for j := 0; j < n; j++ {
					dst[j] = s.splineRangeCol(p, start, end, s.regValCol(p, sp.coordReg, j), j)
				}
			}

		case OpWeirdScaled:
			if in.noise != nil {
				_ = dst[n-1]
				if p.reg2D[in.a] {
					rarity := weirdRarity(r[in.a], in.rarity)
					invR := 1.0 / rarity
					for j := 0; j < n; j++ {
						dst[j] = rarity * math.Abs(in.noise.Sample(x*invR, ys[j]*invR, z*invR))
					}
				} else {
					src := s.col(in.a)
					for j := 0; j < n; j++ {
						rarity := weirdRarity(src[j], in.rarity)
						invR := 1.0 / rarity
						dst[j] = rarity * math.Abs(in.noise.Sample(x*invR, ys[j]*invR, z*invR))
					}
				}
			}
		}
	}

	copy(out[:n], s.col(int32(p.outReg))[:n])
}

func weirdRarity(v float64, kind uint8) float64 {
	if kind == 2 {
		switch {
		case v < -0.75:
			return 0.5
		case v < -0.5:
			return 0.75
		case v < 0.5:
			return 1.0
		case v < 0.75:
			return 2.0
		default:
			return 3.0
		}
	}
	switch {
	case v < -0.5:
		return 0.75
	case v < 0:
		return 1.0
	case v < 0.5:
		return 1.5
	default:
		return 2.0
	}
}

// EvalColumn evaluates the program over a vertical column of Y values.
func (s *DensityScratch) EvalColumn(prog *DensityProgram, x, z float64, ys []float64, out []float64) {
	if prog == nil || prog.numRegs == 0 {
		return
	}
	if len(s.scalarRegs) < prog.numRegs {
		s.scalarRegs = make([]float64, prog.numRegs)
		s.colBuf = make([]float64, prog.numRegs*s.maxCol)
	}

	for i := range prog.ops2D {
		s.evalScalar(prog, &prog.ops2D[i], x, 0, z)
	}

	n := len(ys)
	if len(out) < n {
		n = len(out)
	}
	if n == 0 {
		return
	}

	if prog.outIs2D {
		v := s.scalarRegs[prog.outReg]
		for i := 0; i < n; i++ {
			out[i] = v
		}
		return
	}

	if s.maxCol <= 0 {
		for i := 0; i < n; i++ {
			out[i] = s.EvalPoint(prog, x, ys[i], z)
		}
		return
	}
	for off := 0; off < n; off += s.maxCol {
		end := off + s.maxCol
		if end > n {
			end = n
		}
		s.runColumn(prog, x, z, ys[off:end], out[off:end])
	}
}
