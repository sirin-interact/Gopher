package chart

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

var known = []string{"dimension", "xCenter", "zCenter", "scale", "colors", "trackingPosition", "unlimitedTracking", "locked", "banners", "frames", questKey}

// questKey is where files have what the game itself does not know: a map whose target is still looked for.
const questKey = "gopher:quest"

// Read makes a map of its saved form, which the map keeps.
func Read(id int32, c *nbt.Compound) (*Map, error) {
	m := &Map{ID: id, Tracking: true, extra: c}
	name, _ := c.String("dimension")
	x, hasX := c.Int32("xCenter")
	z, hasZ := c.Int32("zCenter")
	v, _ := c.Get("colors")
	colors, _ := v.([]byte)
	if name == "" || !hasX || !hasZ || len(colors) != len(m.Pixels) {
		return nil, fmt.Errorf("map %d is damaged: dimension %q, %d pixels", id, name, len(colors))
	}
	m.Dim, m.X, m.Z = key.Key(name), x, z
	copy(m.Pixels[:], colors)
	scale, _ := c.Int32("scale")
	m.Scale = uint8(min(max(scale, 0), Coarse))
	if on, ok := c.Bool("trackingPosition"); ok {
		m.Tracking = on
	}
	m.Unlimited, _ = c.Bool("unlimitedTracking")
	m.Locked, _ = c.Bool("locked")
	each(c, "banners", func(b *nbt.Compound, at geom.BlockPos) {
		color, _ := b.String("color")
		if color == "" {
			color = "white"
		}
		text, _ := b.Get("name")
		m.Banners = append(m.Banners, Banner{At: at, Color: color, Name: text, turn: turned(upright), filed: true})
	})
	each(c, "frames", func(f *nbt.Compound, at geom.BlockPos) {
		turn, _ := f.Int32("rotation")
		entity, _ := f.Int32("entity_id")
		m.Frames = append(m.Frames, Frame{At: at, Turn: turn, Entity: entity})
	})
	if q, ok := c.Compound(questKey); ok {
		m.Quest = readQuest(q)
	}
	for _, name := range known {
		m.extra.Delete(name)
	}
	return m, nil
}

func readQuest(c *nbt.Compound) *Quest {
	q := &Quest{}
	if v, _ := c.Get("from"); v != nil {
		if at, ok := v.([]int32); ok && len(at) == 3 {
			q.From = geom.BlockPos{X: at[0], Y: at[1], Z: at[2]}
		}
	}
	q.Destination, _ = c.String("destination")
	q.Decoration, _ = c.String("decoration")
	q.Radius, _ = c.Int32("radius")
	q.Fresh, _ = c.Bool("fresh")
	q.Done, _ = c.Bool("done")
	q.Goal, _ = c.Compound("goal")
	return q
}

func (q *Quest) save() *nbt.Compound {
	c := nbt.NewCompound().Put("from", []int32{q.From.X, q.From.Y, q.From.Z}).Put("destination", q.Destination).Put("decoration", q.Decoration)
	c.Put("radius", q.Radius).PutBool("fresh", q.Fresh).PutBool("done", q.Done)
	if q.Goal != nil {
		c.Put("goal", q.Goal)
	}
	return c
}

func each(c *nbt.Compound, name string, f func(*nbt.Compound, geom.BlockPos)) {
	list, _ := c.List(name)
	if list == nil {
		return
	}
	for _, v := range list.Items {
		one, _ := v.(*nbt.Compound)
		p, _ := one.Get("pos")
		if at, ok := p.([]int32); ok && len(at) == 3 {
			f(one, geom.BlockPos{X: at[0], Y: at[1], Z: at[2]})
		}
	}
}

// Save returns the form of files. It shares nothing that changes with the map.
func (m *Map) Save() *nbt.Compound {
	c := nbt.NewCompound().Put("dimension", string(m.Dim)).Put("xCenter", m.X).Put("zCenter", m.Z).Put("scale", int8(m.Scale))
	c.Put("colors", append([]byte(nil), m.Pixels[:]...))
	c.PutBool("trackingPosition", m.Tracking).PutBool("unlimitedTracking", m.Unlimited).PutBool("locked", m.Locked)
	banners, frames := &nbt.List{}, &nbt.List{}
	for _, b := range m.Banners {
		one := nbt.NewCompound().Put("pos", []int32{b.At.X, b.At.Y, b.At.Z}).Put("color", b.Color)
		if b.Name != nil {
			one.Put("name", b.Name)
		}
		banners.Append(one)
	}
	for _, f := range m.Frames {
		frames.Append(nbt.NewCompound().Put("pos", []int32{f.At.X, f.At.Y, f.At.Z}).Put("rotation", f.Turn).Put("entity_id", f.Entity))
	}
	c.Put("banners", banners).Put("frames", frames)
	if m.Quest != nil {
		c.Put(questKey, m.Quest.save())
	}
	for name, v := range m.extra.All() {
		c.Put(name, v)
	}
	return c
}
