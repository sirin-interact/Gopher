package native

import (
	"math"

	"github.com/sirin-interact/gopher/roma/vm"
)

// registerDesktop has what images in memory need. The library draws with loops in C where there are some for the two surfaces, and with its
// own general ones otherwise, which change both to ARGB and rest on few loops for that. Here are only those.
func registerDesktop(m *vm.VM) {
	nothing := func(*vm.Thread, vm.Args) uint64 { return 0 }
	m.Register("sun/awt/image/BufImgSurfaceData.initRaster(Ljava/lang/Object;IIIIIILjava/awt/image/IndexColorModel;)V", nothing)
	m.Register("sun/java2d/SurfaceData.isOpaqueGray(Ljava/awt/image/IndexColorModel;)Z", func(t *vm.Thread, a vm.Args) uint64 {
		r := a.Ref(0)
		if r == 0 {
			return 0
		}
		rgb := t.VM.Ref(r, t.VM.ClassOf(r).FindField("rgb", "[I").Offset)
		for _, v := range t.VM.Ints(rgb) {
			if b := uint32(v) & 0xff; uint32(v) != 0xff000000|b<<16|b<<8|b {
				return 0
			}
		}
		return 1
	})
	const loops = "sun/java2d/loops/"
	m.Register(loops+"GraphicsPrimitiveMgr.registerNativeLoops()V", registerLoops)
	m.Register(loops+"MaskBlit.MaskBlit(Lsun/java2d/SurfaceData;Lsun/java2d/SurfaceData;Ljava/awt/Composite;Lsun/java2d/pipe/Region;IIIIII[BII)V", maskBlit)
	m.Register(loops+"TransformHelper.Transform(Lsun/java2d/loops/MaskBlit;Lsun/java2d/SurfaceData;Lsun/java2d/SurfaceData;Ljava/awt/Composite;Lsun/java2d/pipe/Region;Ljava/awt/geom/AffineTransform;IIIIIIIII[III)V", transform)
	registerSpans(m)
	registerJPEG(m)
	registerFilters(m)
}

// registerLoops tells the library about our loops.
func registerLoops(t *vm.Thread, _ vm.Args) uint64 {
	m := t.VM
	const p = "sun/java2d/loops/"
	load := func(n string) *vm.Class {
		c := t.LoadClass(m.Boot, p+n)
		if c == nil || !t.Init(c) {
			return nil
		}
		return c
	}
	surfaces, composites, base, manager := load("SurfaceType"), load("CompositeType"), load("GraphicsPrimitive"), load("GraphicsPrimitiveMgr")
	if surfaces == nil || composites == nil || base == nil || manager == nil {
		return 0
	}
	constant := func(c *vm.Class, n string) uint64 {
		return uint64(m.Ref(vm.Ref(c.Statics), c.FindField(n, "L"+c.Name+";").Offset))
	}
	l := [...][4]string{{"MaskBlit", "IntArgb", "AnyAlpha", "IntArgb"}, {"TransformHelper", "IntArgb", "SrcNoEa", "IntArgbPre"}}
	all := t.NewArray(m.ArrayOf(base), len(l))
	if all == 0 {
		return 0
	}
	for i, x := range l {
		c := load(x[0])
		if c == nil {
			return 0
		}
		r := t.Construct(c, "(JLsun/java2d/loops/SurfaceType;Lsun/java2d/loops/CompositeType;Lsun/java2d/loops/SurfaceType;)V", 1, 0, constant(surfaces, x[1]), constant(composites, x[2]), constant(surfaces, x[3]))
		if r == 0 {
			return 0
		}
		m.SetElem(all, i, r)
	}
	t.Call(manager, "register", "([Lsun/java2d/loops/GraphicsPrimitive;)V", uint64(all))
	return 0
}

// surface has the pixels of an image, one int for each.
type surface struct {
	pixels        []int32
	first, stride int
}

func surfaceOf(t *vm.Thread, r vm.Ref) *surface {
	m := t.VM
	field := func(r vm.Ref, name, desc string) uint32 {
		if f := m.ClassOf(r).FindField(name, desc); f != nil {
			return f.Offset
		}
		return 0
	}
	at := field(r, "bufImg", "Ljava/awt/image/BufferedImage;")
	if at == 0 {
		return nil
	}
	image := m.Ref(r, at)
	raster := m.Ref(image, field(image, "raster", "Ljava/awt/image/WritableRaster;"))
	data := field(raster, "data", "[I")
	if data == 0 {
		return nil
	}
	offsets := m.Ints(m.Ref(raster, field(raster, "dataOffsets", "[I")))
	return &surface{m.Ints(m.Ref(raster, data)), int(offsets[0]), int(m.Int(raster, field(raster, "scanlineStride", "I")))}
}

func (s *surface) row(x, y, w int) []int32 { return s.pixels[s.first+y*s.stride+x:][:w] }

// eachSpan calls f for the parts of a rectangle that are inside of a Region.
func eachSpan(t *vm.Thread, clip vm.Ref, x, y, w, h int, f func(x, y, w, h int)) {
	if clip == 0 {
		f(x, y, w, h)
		return
	}
	m := t.VM
	c := m.ClassOf(clip)
	get := func(n string) int { return int(m.Int(clip, c.FindField(n, "I").Offset)) }
	part := func(x0, y0, x1, y1 int) {
		x0, y0, x1, y1 = max(x0, x), max(y0, y), min(x1, x+w), min(y1, y+h)
		if x0 < x1 && y0 < y1 {
			f(x0, y0, x1-x0, y1-y0)
		}
	}
	bands := m.Ref(clip, c.FindField("bands", "[I").Offset)
	if bands == 0 {
		part(get("lox"), get("loy"), get("hix"), get("hiy"))
		return
	}
	// y from, y to, number of spans, and then x from and to for each
	for b, i, end := m.Ints(bands), 0, get("endIndex"); i+3 <= end; {
		n := int(b[i+2])
		for k := range n {
			part(int(b[i+3+2*k]), int(b[i]), int(b[i+4+2*k]), int(b[i+1]))
		}
		i += 3 + 2*n
	}
}

// mul and div calculate with parts of 255.
func mul(a, b uint32) uint32 { return (a*b + 127) / 255 }

func div(a, b uint32) uint32 {
	if b == 0 {
		return 0
	}
	return min(255, (a*255+b/2)/b)
}

// factors are the rules of java.awt.AlphaComposite: how much of the source and of the destination stays, for their alphas.
var factors = [13]func(s, d uint32) (uint32, uint32){
	1:  func(s, d uint32) (uint32, uint32) { return 0, 0 },
	2:  func(s, d uint32) (uint32, uint32) { return 255, 0 },
	3:  func(s, d uint32) (uint32, uint32) { return 255, 255 - s },
	4:  func(s, d uint32) (uint32, uint32) { return 255 - d, 255 },
	5:  func(s, d uint32) (uint32, uint32) { return d, 0 },
	6:  func(s, d uint32) (uint32, uint32) { return 0, s },
	7:  func(s, d uint32) (uint32, uint32) { return 255 - d, 0 },
	8:  func(s, d uint32) (uint32, uint32) { return 0, 255 - s },
	9:  func(s, d uint32) (uint32, uint32) { return 0, 255 },
	10: func(s, d uint32) (uint32, uint32) { return d, 255 - s },
	11: func(s, d uint32) (uint32, uint32) { return 255 - d, s },
	12: func(s, d uint32) (uint32, uint32) { return 255 - d, 255 - s },
}

// blend puts a pixel over another one. extra is the alpha of the composite, cover how much of the pixel the shape covers.
func blend(rule int, extra, cover, src, dst uint32) uint32 {
	sa, da := mul(extra, src>>24), dst>>24
	fs, fd := factors[rule](sa, da)
	if cover != 255 {
		fs, fd = mul(cover, fs), 255-cover+mul(cover, fd)
	}
	sa, da = mul(fs, sa), mul(fd, da)
	a := sa + da
	if a == 0 {
		return 0
	}
	r := a << 24
	for shift := 0; shift < 24; shift += 8 {
		c := uint32(0)
		if s := src >> shift & 0xff; sa == 255 {
			c = s
		} else {
			c = mul(sa, s)
		}
		if d := dst >> shift & 0xff; da == 255 {
			c += d
		} else {
			c += mul(da, d)
		}
		if a < 255 {
			c = div(c, a)
		}
		r |= min(c, 255) << shift
	}
	return r
}

func maskBlit(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	from, to := surfaceOf(t, a.Ref(1)), surfaceOf(t, a.Ref(2))
	if from == nil || to == nil {
		t.Throw("java/lang/InternalError", "a surface without ints")
		return 0
	}
	rule, extra := 3, uint32(255)
	if c := a.Ref(3); c != 0 {
		k := m.ClassOf(c)
		if f := k.FindField("rule", "I"); f != nil {
			rule = int(m.Int(c, f.Offset))
			extra = uint32(math.Float32frombits(uint32(m.Int(c, k.FindField("extraAlpha", "F").Offset)))*255 + 0.5)
		}
	}
	sx, sy, dx, dy, w, h := int(a.Int(5)), int(a.Int(6)), int(a.Int(7)), int(a.Int(8)), int(a.Int(9)), int(a.Int(10))
	var mask []byte
	off, scan := int(a.Int(12)), int(a.Int(13))
	if r := a.Ref(11); r != 0 {
		mask = m.Bytes(r)
	}
	eachSpan(t, a.Ref(4), dx, dy, w, h, func(x, y, w, h int) {
		for k := range h {
			s, d := from.row(sx+x-dx, sy+y-dy+k, w), to.row(x, y+k, w)
			for i := range d {
				cover := uint32(255)
				if mask != nil {
					if cover = uint32(mask[off+(y-dy+k)*scan+x-dx+i]); cover == 0 {
						continue
					}
				}
				d[i] = int32(blend(rule, extra, cover, uint32(s[i]), uint32(d[i])))
			}
		}
	})
	return 0
}

// transform draws an image through a transformation into one with alpha in its colours, and says for each row where something is.
func transform(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	from, to := surfaceOf(t, a.Ref(2)), surfaceOf(t, a.Ref(3))
	if from == nil || to == nil {
		t.Throw("java/lang/InternalError", "a surface without ints")
		return 0
	}
	it := a.Ref(6)
	k := m.ClassOf(it)
	get := func(n string) float64 { return math.Float64frombits(uint64(m.Long(it, k.FindField(n, "D").Offset))) }
	m00, m10, m01, m11, m02, m12 := get("m00"), get("m10"), get("m01"), get("m11"), get("m02"), get("m12")
	kind := a.Int(7)
	sx, sy, w, h := int(a.Int(8)), int(a.Int(9)), int(a.Int(10)-a.Int(8)), int(a.Int(11)-a.Int(9))
	dx1, dy1, dx2, dy2 := int(a.Int(12)), int(a.Int(13)), int(a.Int(14)), int(a.Int(15))
	offX, offY := float64(a.Int(17))+0.5, float64(a.Int(18))+0.5
	// premultiplied
	pixel := func(x, y int) [4]float64 {
		v := uint32(from.row(sx+min(max(x, 0), w-1), sy+min(max(y, 0), h-1), 1)[0])
		al := v >> 24
		p := [4]float64{float64(al)}
		for i, s := range [3]int{16, 8, 0} {
			p[i+1] = float64(mul(al, v>>s&0xff))
		}
		return p
	}
	var edges []int32
	if r := a.Ref(16); r != 0 {
		edges = m.Ints(r)
		edges[0], edges[1] = int32(dy1), int32(dy2)
	}
	for y := dy1; y < dy2; y++ {
		row := to.row(dx1, y, dx2-dx1)
		first, last := dx2, dx1
		for x := dx1; x < dx2; x++ {
			px, py := float64(x)+offX, float64(y)+offY
			u, v := m00*px+m01*py+m02, m10*px+m11*py+m12
			if u < 0 || v < 0 || u >= float64(w) || v >= float64(h) {
				continue
			}
			first, last = min(first, x), x+1
			var p [4]float64
			switch kind {
			case 2, 3:
				u, v = u-0.5, v-0.5
				x0, y0 := int(math.Floor(u)), int(math.Floor(v))
				fx, fy := math.Floor((u-float64(x0))*256)/256, math.Floor((v-float64(y0))*256)/256
				if kind == 2 {
					c00, c10, c01, c11 := pixel(x0, y0), pixel(x0+1, y0), pixel(x0, y0+1), pixel(x0+1, y0+1)
					for i := range p {
						top, low := c00[i]+(c10[i]-c00[i])*fx, c01[i]+(c11[i]-c01[i])*fx
						p[i] = math.Floor(top + (low-top)*fy + 0.5)
					}
				} else {
					for j := -1; j <= 2; j++ {
						for k := -1; k <= 2; k++ {
							f := cubic(float64(k)-fx) * cubic(float64(j)-fy)
							for i, c := range pixel(x0+k, y0+j) {
								p[i] += f * c
							}
						}
					}
					p[0] = min(255, max(0, math.Floor(p[0]+0.5)))
					for i := 1; i < 4; i++ {
						p[i] = min(p[0], max(0, math.Floor(p[i]+0.5)))
					}
				}
			default:
				p = pixel(int(u), int(v))
			}
			row[x-dx1] = int32(uint32(p[0])<<24 | uint32(p[1])<<16 | uint32(p[2])<<8 | uint32(p[3]))
		}
		if edges != nil {
			edges[2+2*(y-dy1)], edges[3+2*(y-dy1)] = int32(min(first, last)), int32(last)
		}
	}
	return 0
}

// cubic is how much a pixel at a distance counts.
func cubic(x float64) float64 {
	if x = math.Abs(x); x < 1 {
		return (1.5*x-2.5)*x*x + 1
	} else if x < 2 {
		return ((-0.5*x+2.5)*x-4)*x + 2
	}
	return 0
}
