package native

import (
	"bytes"
	"image"
	"image/color"
	"image/jpeg"
	"math"
	"sync"

	"github.com/sirin-interact/gopher/roma/vm"
)

// Images in the form of JPEG are packed and unpacked by Go. The library gives and takes their bytes and rows.

var pictures struct {
	sync.Mutex
	next int64
	all  map[int64]image.Image // nil until the header was read
}

func picture(id int64) image.Image {
	pictures.Lock()
	defer pictures.Unlock()
	return pictures.all[id]
}

func setPicture(id int64, i image.Image) {
	pictures.Lock()
	defer pictures.Unlock()
	pictures.all[id] = i
}

func registerJPEG(m *vm.VM) {
	const r, w = "com/sun/imageio/plugins/jpeg/JPEGImageReader.", "com/sun/imageio/plugins/jpeg/JPEGImageWriter."
	nothing := func(*vm.Thread, vm.Args) uint64 { return 0 }
	begin := func(*vm.Thread, vm.Args) uint64 {
		pictures.Lock()
		defer pictures.Unlock()
		if pictures.all == nil {
			pictures.all = map[int64]image.Image{}
		}
		pictures.next++
		pictures.all[pictures.next] = nil
		return uint64(pictures.next)
	}
	end := func(_ *vm.Thread, a vm.Args) uint64 {
		pictures.Lock()
		defer pictures.Unlock()
		delete(pictures.all, a.Long(0))
		return 0
	}
	m.Register(r+"initJPEGImageReader()J", begin)
	m.Register(w+"initJPEGImageWriter()J", begin)
	m.Register(r+"disposeReader(J)V", end)
	m.Register(w+"disposeWriter(J)V", end)
	for _, n := range []string{r + "setSource(J)V", r + "setOutColorSpace(JI)V", r + "clearNativeReadAbortFlag(J)V", r + "abortRead(J)V", r + "resetLibraryState(J)V", r + "resetReader(J)V",
		w + "setDest(J)V", w + "abortWrite(J)V", w + "resetWriter(J)V",
		w + "writeTables(J[Ljavax/imageio/plugins/jpeg/JPEGQTable;[Ljavax/imageio/plugins/jpeg/JPEGHuffmanTable;[Ljavax/imageio/plugins/jpeg/JPEGHuffmanTable;)V"} {
		m.Register(n, nothing)
	}
	m.Register(w+"writeImage(J[BIII[IIIIII[Ljavax/imageio/plugins/jpeg/JPEGQTable;Z[Ljavax/imageio/plugins/jpeg/JPEGHuffmanTable;[Ljavax/imageio/plugins/jpeg/JPEGHuffmanTable;ZZZI[I[I[I[I[IZI)Z", writeImage)
	m.Register(r+"readImageHeader(JZZ)Z", readHeader)
	m.Register(r+"readImage(IJ[BI[I[IIIIIII[Ljavax/imageio/plugins/jpeg/JPEGQTable;[Ljavax/imageio/plugins/jpeg/JPEGHuffmanTable;[Ljavax/imageio/plugins/jpeg/JPEGHuffmanTable;IIZ)Z", readPixels)
}

// codes of colour spaces in com.sun.imageio.plugins.jpeg.JPEG
const (
	spaceGray = 1
	spaceRGB  = 2
	spaceYCC  = 3
	spaceCMYK = 4
)

func failImage(t *vm.Thread, message string) uint64 {
	t.Throw("javax/imageio/IIOException", message)
	return 0
}

func readHeader(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	this := a.Ref(0)
	buf := t.NewArray(m.Well.Arrays['B'], 64<<10)
	if buf == 0 {
		return 0
	}
	var all []byte
	for {
		n := int32(t.Invoke(m.ClassOf(this).FindMethod("readInputData", "([BII)I"), uint64(this), uint64(buf), 0, 64<<10))
		if t.Failed() {
			return 0
		}
		if n <= 0 {
			break
		}
		all = append(all, m.Bytes(buf)[:n]...)
	}
	i, err := jpeg.Decode(bytes.NewReader(all))
	if err != nil {
		return failImage(t, "Not a JPEG file: "+err.Error())
	}
	setPicture(a.Long(1), i)
	from, to, n := spaceYCC, spaceRGB, 3
	switch i.(type) {
	case *image.Gray:
		from, to, n = spaceGray, spaceGray, 1
	case *image.CMYK:
		from, to, n = spaceCMYK, spaceCMYK, 4
	}
	b := i.Bounds()
	t.Invoke(m.ClassOf(this).FindMethod("setImageData", "(IIIII[B)V"), uint64(this), uint64(b.Dx()), uint64(b.Dy()), uint64(from), uint64(to), uint64(n), 0)
	return 0
}

func readPixels(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	this, i := a.Ref(0), picture(a.Long(2))
	if i == nil {
		return failImage(t, "no image was read")
	}
	buf, bands := a.Ref(4), m.Ints(a.Ref(6))
	x0, y0, w, h, stepX, stepY := int(a.Int(8)), int(a.Int(9)), int(a.Int(10)), int(a.Int(11)), int(a.Int(12)), int(a.Int(13))
	accept := m.ClassOf(this).FindMethod("acceptPixels", "(IZ)V")
	o := i.Bounds().Min
	for k, y := 0, 0; y < h; k, y = k+1, y+stepY {
		row, at := m.Bytes(buf), 0
		for x := 0; x < w; x += stepX {
			var p [4]byte
			switch i := i.(type) {
			case *image.Gray:
				p[0] = i.GrayAt(o.X+x0+x, o.Y+y0+y).Y
			case *image.YCbCr:
				c := i.YCbCrAt(o.X+x0+x, o.Y+y0+y)
				p[0], p[1], p[2] = color.YCbCrToRGB(c.Y, c.Cb, c.Cr)
			case *image.CMYK:
				c := i.CMYKAt(o.X+x0+x, o.Y+y0+y)
				p = [4]byte{c.C, c.M, c.Y, c.K}
			default:
				r, g, b, _ := i.At(o.X+x0+x, o.Y+y0+y).RGBA()
				p[0], p[1], p[2] = byte(r>>8), byte(g>>8), byte(b>>8)
			}
			for _, b := range bands {
				row[at] = p[b]
				at++
			}
		}
		if t.Invoke(accept, uint64(this), uint64(k), 0); t.Failed() {
			return 0
		}
	}
	return 0
}

func writeImage(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	this, buf := a.Ref(0), a.Ref(3)
	bands, outSpace := int(a.Int(5)), int(a.Int(6))
	_ = outSpace
	width, height, stepX, stepY := int(a.Int(9)), int(a.Int(10)), int(a.Int(11)), int(a.Int(12))
	quality := 75
	if q := a.Ref(13); q != 0 && m.Length(q) > 0 { // tables are the usual ones times a factor
		k := m.Elem(q, 0)
		if f := m.ClassOf(k).FindField("qTable", "[I"); f != nil {
			if first := int(m.Ints(m.Ref(k, f.Offset))[0]); first > 0 {
				if s := first * 100 / 16; s <= 100 {
					quality = (200 - s + 1) / 2
				} else {
					quality = 5000 / s
				}
			}
		}
	}
	grab := m.ClassOf(this).FindMethod("grabPixels", "(I)V")
	var out image.Image
	gray, rgb := image.NewGray(image.Rect(0, 0, width, height)), image.NewRGBA(image.Rect(0, 0, width, height))
	out = rgb
	if bands < 3 {
		out = gray
	}
	for y := range height {
		if t.Invoke(grab, uint64(this), uint64(y*stepY)); t.Failed() {
			return 0
		}
		row := m.Bytes(buf)
		for x := range width {
			if p := row[x*stepX*bands:]; bands < 3 {
				gray.Pix[gray.PixOffset(x, y)] = p[0]
			} else {
				copy(rgb.Pix[rgb.PixOffset(x, y):], []byte{p[0], p[1], p[2], 255})
			}
		}
	}
	var b bytes.Buffer
	if err := jpeg.Encode(&b, out, &jpeg.Options{Quality: min(100, max(1, quality))}); err != nil {
		return failImage(t, err.Error())
	}
	write := m.ClassOf(this).FindMethod("writeOutputData", "([BII)V")
	for l := b.Bytes(); len(l) > 0; {
		n := min(len(l), 64<<10)
		r := t.NewArray(m.Well.Arrays['B'], n)
		if r == 0 {
			return 0
		}
		copy(m.Bytes(r), l)
		if t.Invoke(write, uint64(this), uint64(r), 0, uint64(n)); t.Failed() {
			return 0
		}
		l = l[n:]
	}
	return 0
}

// pixels returns an image as ARGB, through the library, which knows all kinds of them.
func pixels(t *vm.Thread, r vm.Ref) (w, h int, all []int32) {
	w, h = int(int32(t.CallVirtual(r, "getWidth", "()I"))), int(int32(t.CallVirtual(r, "getHeight", "()I")))
	p := vm.Ref(t.CallVirtual(r, "getRGB", "(IIII[III)[I", 0, 0, uint64(w), uint64(h), 0, 0, uint64(w)))
	if p == 0 || t.Failed() {
		return 0, 0, nil
	}
	return w, h, append([]int32(nil), t.VM.Ints(p)...)
}

func setPixels(t *vm.Thread, r vm.Ref, w, h int, all []int32) uint64 {
	p := t.NewArray(t.VM.Well.Arrays['I'], len(all))
	if p == 0 {
		return 0
	}
	copy(t.VM.Ints(p), all)
	t.CallVirtual(r, "setRGB", "(IIII[III)V", 0, 0, uint64(w), uint64(h), uint64(p), 0, uint64(w))
	return 1
}

// registerFilters has the filters of java.awt.image that are only in C.
func registerFilters(m *vm.VM) {
	const c = "sun/awt/image/ImagingLib."
	m.Register(c+"init()Z", func(*vm.Thread, vm.Args) uint64 { return 1 })
	no := func(*vm.Thread, vm.Args) uint64 { return 0 }
	m.Register(c+"transformRaster(Ljava/awt/image/Raster;Ljava/awt/image/Raster;[DI)I", no)
	m.Register(c+"convolveRaster(Ljava/awt/image/Raster;Ljava/awt/image/Raster;Ljava/awt/image/Kernel;I)I", no)
	m.Register(c+"lookupByteBI(Ljava/awt/image/BufferedImage;Ljava/awt/image/BufferedImage;[[B)I", no) // the library does this itself then
	m.Register(c+"lookupByteRaster(Ljava/awt/image/Raster;Ljava/awt/image/Raster;[[B)I", no)
	channels := func(v int32) (c [4]float64) {
		for i := range c {
			c[i] = float64(uint32(v) >> (8 * i) & 0xff)
		}
		return c
	}
	value := func(c [4]float64) int32 {
		v := uint32(0)
		for i, x := range c {
			v |= uint32(min(255, max(0, x+0.5))) << (8 * i)
		}
		return int32(v)
	}
	m.Register(c+"transformBI(Ljava/awt/image/BufferedImage;Ljava/awt/image/BufferedImage;[DI)I", func(t *vm.Thread, a vm.Args) uint64 {
		v := m.Longs(a.Ref(2))
		var f [6]float64
		for i := range f {
			f[i] = math.Float64frombits(uint64(v[i]))
		}
		kind := a.Int(3)
		sw, sh, from := pixels(t, a.Ref(0))
		w, h, to := pixels(t, a.Ref(1))
		d := f[0]*f[3] - f[1]*f[2]
		if from == nil || to == nil || d == 0 {
			return 0
		}
		at := func(x, y int) [4]float64 { return channels(from[min(max(y, 0), sh-1)*sw+min(max(x, 0), sw-1)]) }
		for y := range h {
			for x := range w {
				px, py := float64(x)+0.5-f[4], float64(y)+0.5-f[5]
				u, v := (f[3]*px-f[2]*py)/d, (f[0]*py-f[1]*px)/d
				if u < 0 || v < 0 || u >= float64(sw) || v >= float64(sh) {
					to[y*w+x] = 0
					continue
				}
				if kind == 1 {
					to[y*w+x] = from[int(v)*sw+int(u)]
					continue
				}
				u, v = u-0.5, v-0.5
				x0, y0 := int(math.Floor(u)), int(math.Floor(v))
				var p [4]float64
				for j := -1; j <= 2; j++ {
					for k := -1; k <= 2; k++ {
						dx, dy := float64(x0+k)-u, float64(y0+j)-v
						f := max(0, 1-math.Abs(dx)) * max(0, 1-math.Abs(dy))
						if kind == 3 {
							f = cubic(dx) * cubic(dy)
						}
						if f != 0 {
							for i, c := range at(x0+k, y0+j) {
								p[i] += f * c
							}
						}
					}
				}
				to[y*w+x] = value(p)
			}
		}
		return setPixels(t, a.Ref(1), w, h, to)
	})
	m.Register(c+"convolveBI(Ljava/awt/image/BufferedImage;Ljava/awt/image/BufferedImage;Ljava/awt/image/Kernel;I)I", func(t *vm.Thread, a vm.Args) uint64 {
		k := a.Ref(2)
		kw, kh := int(int32(t.CallVirtual(k, "getWidth", "()I"))), int(int32(t.CallVirtual(k, "getHeight", "()I")))
		ox, oy := int(int32(t.CallVirtual(k, "getXOrigin", "()I"))), int(int32(t.CallVirtual(k, "getYOrigin", "()I")))
		data := vm.Ref(t.CallVirtual(k, "getKernelData", "([F)[F", 0))
		if data == 0 {
			return 0
		}
		factors := make([]float64, kw*kh)
		for i := range factors { // the kernel lies the other way round over the image
			factors[i] = float64(math.Float32frombits(uint32(m.Ints(data)[len(factors)-1-i])))
		}
		ox, oy = kw-1-ox, kh-1-oy
		keep := a.Int(3) == 1
		w, h, from := pixels(t, a.Ref(0))
		if from == nil {
			return 0
		}
		to := make([]int32, len(from))
		for y := range h {
			for x := range w {
				if x < ox || y < oy || x+kw-ox > w || y+kh-oy > h {
					if keep {
						to[y*w+x] = from[y*w+x]
					}
					continue
				}
				var p [4]float64
				for j := range kh {
					for i := range kw {
						for n, c := range channels(from[(y-oy+j)*w+x-ox+i]) {
							p[n] += factors[j*kw+i] * c
						}
					}
				}
				to[y*w+x] = value(p)
			}
		}
		return setPixels(t, a.Ref(1), w, h, to)
	})
}
