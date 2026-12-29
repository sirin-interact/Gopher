package entities

import (
	"math"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// trait is one value of a display or an interaction, which clients see and files keep. read returns nil for what makes no sense.
type trait struct {
	class, field string // of the metadata
	key          string
	read         func(s *Entities, v any) any
	write        func(s *Entities, v any) any
}

const (
	textDisplay  = "Display$TextDisplay"
	itemDisplay  = "Display$ItemDisplay"
	blockDisplay = "Display$BlockDisplay"
)

func same(_ *Entities, v any) any { return v }

// real reads a number that clients can draw.
func real(_ *Entities, v any) any {
	if x, ok := nbt.AsFloat64(v); ok && !math.IsNaN(x) && math.Abs(x) <= math.MaxFloat32 {
		return float32(x)
	}
	return nil
}

func choice(names ...string) (read, write func(*Entities, any) any) {
	return amongBytes(names...), func(_ *Entities, v any) any {
		i, _ := v.(int8)
		return names[min(max(int(i), 0), len(names)-1)]
	}
}

var (
	readBillboard, writeBillboard = choice("fixed", "vertical", "horizontal", "center")
	readStance, writeStance       = choice("none", "thirdperson_lefthand", "thirdperson_righthand", "firstperson_lefthand", "firstperson_righthand", "head", "gui", "ground", "fixed", "on_shelf")
)

var traits = []trait{
	{"Display", "DATA_TRANSFORMATION_INTERPOLATION_DURATION_ID", "interpolation_duration", asInt, same},
	{"Display", "DATA_POS_ROT_INTERPOLATION_DURATION_ID", "teleport_duration", asInt, same},
	{"Display", "DATA_BILLBOARD_RENDER_CONSTRAINTS_ID", "billboard", readBillboard, writeBillboard},
	{"Display", "DATA_BRIGHTNESS_OVERRIDE_ID", "brightness", readBrightness, writeBrightness},
	{"Display", "DATA_VIEW_RANGE_ID", "view_range", real, same},
	{"Display", "DATA_SHADOW_RADIUS_ID", "shadow_radius", real, same},
	{"Display", "DATA_SHADOW_STRENGTH_ID", "shadow_strength", real, same},
	{"Display", "DATA_WIDTH_ID", "width", real, same},
	{"Display", "DATA_HEIGHT_ID", "height", real, same},
	{"Display", "DATA_GLOW_COLOR_OVERRIDE_ID", "glow_color_override", asInt, same},
	{textDisplay, "DATA_TEXT_ID", "text", func(_ *Entities, v any) any { return text.Text{Value: v} }, func(_ *Entities, v any) any { t, _ := v.(text.Text); return t.Value }},
	{textDisplay, "DATA_LINE_WIDTH_ID", "line_width", asInt, same},
	{textDisplay, "DATA_BACKGROUND_COLOR_ID", "background", asInt, same},
	{textDisplay, "DATA_TEXT_OPACITY_ID", "text_opacity", asByte, same},
	{itemDisplay, "DATA_ITEM_STACK_ID", "item", stack, func(s *Entities, v any) any {
		if st, _ := v.(item.Stack); !st.Empty() {
			return s.env.Items.Encode(st)
		}
		return nil
	}},
	{itemDisplay, "DATA_ITEM_DISPLAY_ID", "item_display", readStance, writeStance},
	{blockDisplay, "DATA_BLOCK_STATE_ID", "block_state", func(s *Entities, v any) any { return s.readState(v) }, func(s *Entities, v any) any { state, _ := v.(registry.State); return s.writeState(state) }},
	{"Interaction", "DATA_WIDTH_ID", "width", real, same},
	{"Interaction", "DATA_HEIGHT_ID", "height", real, same},
	{"Interaction", "DATA_RESPONSE_ID", "response", asFlag, func(_ *Entities, v any) any { return switched(v == true) }},
}

func readBrightness(_ *Entities, v any) any {
	c, ok := v.(*nbt.Compound)
	if !ok {
		return nil
	}
	return number(c, "block", 0)&15<<4 | number(c, "sky", 0)&15<<20
}

func writeBrightness(_ *Entities, v any) any {
	n, _ := v.(int32)
	if n < 0 {
		return nil
	}
	return nbt.NewCompound().Put("block", n>>4&15).Put("sky", n>>20&15)
}

// Bits of the style of a text display.
const (
	styleShadow = 1 << iota
	styleClear
	stylePlain
	styleLeft
	styleRight
)

var styleBits = []struct {
	key string
	bit int8
}{{"shadow", styleShadow}, {"see_through", styleClear}, {"default_background", stylePlain}}

// shows reports whether a type is a display or an interaction.
func (s *Entities) shows(kind registry.ID) bool {
	info := s.Types.Info(kind)
	return info.Class == "Interaction" || info.Is("Display")
}

func (s *Entities) loadDisplay(e *entity.Entity, c *nbt.Compound) {
	for i := range traits {
		x := &traits[i]
		if slot := s.Types.Of(e.Type, x.class, x.field); slot != entity.NoSlot {
			if v, ok := c.Get(x.key); ok {
				if v = x.read(s, v); v != nil {
					e.Replace(slot, v)
				}
			}
		}
	}
	if slot := s.Types.Of(e.Type, "Interaction", "DATA_WIDTH_ID"); slot != entity.NoSlot {
		size := entity.Size{Width: 1, Height: 1}
		if v, ok := e.Meta[slot].(float32); ok {
			size.Width = min(max(v, 0), widestTarget)
		}
		if v, ok := e.Meta[s.Types.Of(e.Type, "Interaction", "DATA_HEIGHT_ID")].(float32); ok {
			size.Height = min(max(v, 0), widestTarget)
		}
		edit(e, func(b *entity.Body) { b.Size = size })
		return
	}
	if slot := s.Types.Of(e.Type, textDisplay, "DATA_STYLE_FLAGS_ID"); slot != entity.NoSlot {
		style := int8(0)
		for _, x := range styleBits {
			if on, _ := c.Bool(x.key); on {
				style |= x.bit
			}
		}
		switch side, _ := c.String("alignment"); side {
		case "left":
			style |= styleLeft
		case "right":
			style |= styleRight
		}
		if style != 0 {
			e.Replace(slot, style)
		}
	}
	if v, ok := c.Get("start_interpolation"); ok {
		e.Replace(s.Types.Of(e.Type, "Display", "DATA_TRANSFORMATION_INTERPOLATION_START_DELTA_TICKS_ID"), asInt(s, v))
	}
	if v, ok := c.Get("transformation"); ok {
		if p, ok := readPose(v); ok {
			for i, field := range poseFields {
				e.Replace(s.Types.Of(e.Type, "Display", field), p.part(i))
			}
		}
	}
}

const widestTarget = 64 // blocks, larger ones would be near everything

// saveDisplay writes what differs from a new display. What the file has besides stays.
func (s *Entities) saveDisplay(e *entity.Entity, c *nbt.Compound) {
	for i := range traits {
		x := &traits[i]
		slot := s.Types.Of(e.Type, x.class, x.field)
		if slot == entity.NoSlot || e.Meta[slot] == nil {
			continue
		}
		if v := x.write(s, e.Meta[slot]); v != nil {
			c.Put(x.key, v)
		} else {
			c.Delete(x.key)
		}
	}
	if slot := s.Types.Of(e.Type, textDisplay, "DATA_STYLE_FLAGS_ID"); slot != entity.NoSlot {
		if style, ok := e.Meta[slot].(int8); ok {
			for _, x := range styleBits {
				c.PutBool(x.key, style&x.bit != 0)
			}
			side := "center"
			if style&styleLeft != 0 {
				side = "left"
			} else if style&styleRight != 0 {
				side = "right"
			}
			c.Put("alignment", side)
		}
	}
	if s.Types.Of(e.Type, "Display", poseFields[0]) == entity.NoSlot {
		return
	}
	p, changed := newPose(), false
	for i, field := range poseFields {
		if v := e.Meta[s.Types.Of(e.Type, "Display", field)]; v != nil {
			p.set(i, v)
			changed = true
		}
	}
	if changed {
		c.Put("transformation", p.save())
	}
}

// pose is how a display is moved, turned, stretched and turned again.
type pose struct {
	move, scale [3]float32
	left, right [4]float32
}

var (
	poseFields = [...]string{"DATA_TRANSLATION_ID", "DATA_SCALE_ID", "DATA_LEFT_ROTATION_ID", "DATA_RIGHT_ROTATION_ID"}
	poseKeys   = [...]string{"translation", "scale", "left_rotation", "right_rotation"}
)

func newPose() pose {
	return pose{scale: [3]float32{1, 1, 1}, left: [4]float32{3: 1}, right: [4]float32{3: 1}}
}

func (p *pose) part(i int) any { return [...]any{p.move, p.scale, p.left, p.right}[i] }

func (p *pose) set(i int, v any) {
	switch v := v.(type) {
	case [3]float32:
		*[...]*[3]float32{&p.move, &p.scale}[i] = v
	case [4]float32:
		*[...]*[4]float32{&p.left, &p.right}[i-2] = v
	}
}

func (p *pose) save() *nbt.Compound {
	c := nbt.NewCompound()
	for i, key := range poseKeys {
		var list []float32
		switch v := p.part(i).(type) {
		case [3]float32:
			list = v[:]
		case [4]float32:
			list = v[:]
		}
		l := nbt.NewList(nbt.Float)
		for _, x := range list {
			l.Append(x)
		}
		c.Put(key, l)
	}
	return c
}

// readPose reads the four parts, all of which have to be there, or a matrix row by row.
func readPose(v any) (p pose, ok bool) {
	c, ok := v.(*nbt.Compound)
	if !ok {
		m, ok := reals(v, 16)
		if !ok {
			return p, false
		}
		return posed(m)
	}
	move, _ := c.Get("translation")
	scale, _ := c.Get("scale")
	a, okA := reals(move, 3)
	b, okB := reals(scale, 3)
	left, okL := turn(c, "left_rotation")
	right, okR := turn(c, "right_rotation")
	if !okA || !okB || !okL || !okR {
		return p, false
	}
	return pose{[3]float32{float32(a[0]), float32(a[1]), float32(a[2])}, [3]float32{float32(b[0]), float32(b[1]), float32(b[2])}, left, right}, true
}

func reals(v any, n int) (list []float64, ok bool) {
	l, _ := v.(*nbt.List)
	if l.Len() != n {
		return nil, false
	}
	for _, x := range l.Items {
		f, ok := nbt.AsFloat64(x)
		if !ok || math.IsNaN(f) || math.Abs(f) > math.MaxFloat32 {
			return nil, false
		}
		list = append(list, f)
	}
	return list, true
}

// turn reads a rotation, written as a quaternion or as an angle around an axis.
func turn(c *nbt.Compound, name string) (q [4]float32, ok bool) {
	v, _ := c.Get(name)
	list, ok := reals(v, 4)
	if around, isCompound := v.(*nbt.Compound); isCompound {
		axis, _ := around.Get("axis")
		angle, known := around.Float64("angle")
		if list, ok = reals(axis, 3); !ok || !known || math.IsNaN(angle) || math.IsInf(angle, 0) {
			return q, false
		}
		sin, cos := math.Sincos(angle / 2)
		list = []float64{list[0] * sin, list[1] * sin, list[2] * sin, cos}
	}
	if !ok {
		return q, false
	}
	long := math.Sqrt(list[0]*list[0] + list[1]*list[1] + list[2]*list[2] + list[3]*list[3])
	if long == 0 {
		return [4]float32{3: 1}, true
	}
	for i := range q {
		q[i] = float32(list[i] / long)
	}
	return q, true
}

type matrix [3][3]float64 // rows

func (m *matrix) column(i int) [3]float64 { return [3]float64{m[0][i], m[1][i], m[2][i]} }

func (m *matrix) times(o *matrix) (p matrix) {
	for i := range p {
		for j := range p[i] {
			p[i][j] = m[i][0]*o[0][j] + m[i][1]*o[1][j] + m[i][2]*o[2][j]
		}
	}
	return p
}

func (m *matrix) turned() matrix {
	return matrix{m.column(0), m.column(1), m.column(2)}
}

const (
	flatter    = 1e-6 // what floats cannot tell from nothing
	jacobiMost = 16
)

// posed takes a matrix apart into a rotation, a scale and another rotation before it.
func posed(m []float64) (p pose, ok bool) {
	unit := m[15]
	if unit == 0 {
		unit = 1
	}
	var a matrix
	for i := range a {
		for j := range a[i] {
			a[i][j] = m[4*i+j] / unit
		}
		p.move[i] = float32(m[4*i+3] / unit)
	}
	first := a.axes()
	left := a.times(&first)
	var columns [3][3]float64
	for i := range columns {
		columns[i] = left.column(i)
		long := math.Sqrt(columns[i][0]*columns[i][0] + columns[i][1]*columns[i][1] + columns[i][2]*columns[i][2])
		if long <= flatter {
			columns[i], long = [3]float64{}, 0
		}
		for j := range columns[i] {
			if long > 0 {
				columns[i][j] /= long
			}
		}
		p.scale[i] = float32(long)
	}
	for i := range columns {
		if columns[i] == [3]float64{} {
			columns[i] = upright(columns[(i+1)%3], columns[(i+2)%3], i)
		}
	}
	if x := cross(columns[1], columns[2]); x[0]*columns[0][0]+x[1]*columns[0][1]+x[2]*columns[0][2] < 0 {
		p.scale[0] = -p.scale[0]
		for j := range columns[0] {
			columns[0][j] = -columns[0][j]
		}
	}
	turn := matrix(columns)
	turn = turn.turned()
	p.left, first = turn.quaternion(), first.turned()
	p.right = first.quaternion()
	return p, !slices.ContainsFunc(append(p.left[:], append(p.right[:], append(p.scale[:], p.move[:]...)...)...), func(v float32) bool {
		return math.IsNaN(float64(v)) || math.IsInf(float64(v), 0)
	})
}

// axes returns a rotation whose columns are the directions that m only stretches and turns, found by turning in one plane after the other.
func (m *matrix) axes() matrix {
	t := m.turned()
	a, axes := t.times(m), matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
	size := a[0][0] + a[1][1] + a[2][2]
	if max(math.Abs(a[0][1]), math.Abs(a[0][2]), math.Abs(a[1][2])) <= flatter*size {
		return axes // only noise
	}
	for range jacobiMost {
		for _, plane := range [...][2]int{{0, 1}, {0, 2}, {1, 2}} {
			p, q := plane[0], plane[1]
			sin, cos := math.Sincos(0.5 * math.Atan2(2*a[p][q], a[q][q]-a[p][p]))
			spin := matrix{{1, 0, 0}, {0, 1, 0}, {0, 0, 1}}
			spin[p][p], spin[q][q], spin[p][q], spin[q][p] = cos, cos, sin, -sin
			back := spin.turned()
			a = back.times(&a)
			a = a.times(&spin)
			axes = axes.times(&spin)
		}
	}
	return axes
}

func cross(a, b [3]float64) [3]float64 {
	return [3]float64{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}

// upright returns a direction at right angles to two others, which may be missing.
func upright(a, b [3]float64, i int) (c [3]float64) {
	none := [3]float64{}
	switch {
	case a != none && b != none:
		return cross(a, b)
	case a == none && b == none:
		c[i] = 1
		return c
	case a == none:
		a = b
	}
	any := [3]float64{1, 0, 0}
	if math.Abs(a[0]) >= 0.5 {
		any = [3]float64{0, 1, 0}
	}
	c = cross(a, any)
	long := math.Sqrt(c[0]*c[0] + c[1]*c[1] + c[2]*c[2])
	return [3]float64{c[0] / long, c[1] / long, c[2] / long}
}

// quaternion returns the rotation that a matrix describes.
func (m *matrix) quaternion() [4]float32 {
	q := [4]float64{
		math.Sqrt(max(0, 1+m[0][0]-m[1][1]-m[2][2])) / 2, math.Sqrt(max(0, 1-m[0][0]+m[1][1]-m[2][2])) / 2,
		math.Sqrt(max(0, 1-m[0][0]-m[1][1]+m[2][2])) / 2, math.Sqrt(max(0, 1+m[0][0]+m[1][1]+m[2][2])) / 2,
	}
	most := 0
	for i := range q {
		if q[i] > q[most] {
			most = i
		}
	}
	by := 1 / (4 * q[most])
	x, y, z := m[2][1]-m[1][2], m[0][2]-m[2][0], m[1][0]-m[0][1]
	xy, xz, yz := m[0][1]+m[1][0], m[0][2]+m[2][0], m[1][2]+m[2][1]
	switch most {
	case 0:
		q[1], q[2], q[3] = xy*by, xz*by, x*by
	case 1:
		q[0], q[2], q[3] = xy*by, yz*by, y*by
	case 2:
		q[0], q[1], q[3] = xz*by, yz*by, z*by
	default:
		q[0], q[1], q[2] = x*by, y*by, z*by
	}
	return [4]float32{float32(q[0]), float32(q[1]), float32(q[2]), float32(q[3])}
}
