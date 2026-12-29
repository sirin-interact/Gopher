package game

import (
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

// Names of what clients number, as block entities save them.
var (
	structureModes = [...]string{"save", "load", "corner", "data"}
	mirrors        = [...]string{"NONE", "LEFT_RIGHT", "FRONT_BACK"}
	turns          = [...]string{"NONE", "CLOCKWISE_90", "CLOCKWISE_180", "COUNTERCLOCKWISE_90"}
	testModes      = [...]string{"start", "log", "fail", "accept"}
)

// editStructure keeps what an operator has set at a structure block, and saves or loads the structure.
func (g *Game) editStructure(p *person, m in.StructureBlock) {
	if !p.hand.Master() || !g.blocks.Reaches(p.hand, m.Pos) {
		return
	}
	mode, l := structureModes[m.Mode], p.session.Level()
	if !g.blocks.Describe(l, m.Pos, "StructureBlock", map[string]string{"mode": mode}, func(c *nbt.Compound) {
		c.Put("name", m.Name).Put("metadata", m.Data).Put("mode", strings.ToUpper(mode)).Put("mirror", mirrors[m.Mirror]).Put("rotation", turns[m.Turn]).
			Put("posX", int32(m.Offset[0])).Put("posY", int32(m.Offset[1])).Put("posZ", int32(m.Offset[2])).
			Put("sizeX", int32(m.Size[0])).Put("sizeY", int32(m.Size[1])).Put("sizeZ", int32(m.Size[2])).
			PutBool("ignoreEntities", !m.Beings).PutBool("strict", m.Strict).PutBool("showair", m.Air).PutBool("showboundingbox", m.Box).
			Put("integrity", min(max(m.Integrity, 0), 1)).Put("seed", m.Seed)
		if !c.Has("author") {
			c.Put("author", p.session.Login())
		}
	}) {
		return
	}
	tell := func(what string) { p.body.Tell(command.Translate("structure_block."+what, m.Name), false) }
	x := g.studio(l, m.Pos)
	switch {
	case x == nil:
		tell("invalid_structure_name")
	case m.Deed == saves && x.mode == "save":
		x.save(true, func(ok bool) { tell(map[bool]string{true: "save_success", false: "save_failure"}[ok]) })
	case m.Deed == loads && x.mode == "load":
		x.load(false, func(how loading) {
			tell(map[loading]string{missing: "load_not_found", prepared: "load_prepare", loaded: "load_success"}[how])
		})
	case m.Deed == measures && x.mode == "save":
		tell(map[bool]string{true: "size_success", false: "size_failure"}[x.measure()])
	}
}

const (
	saves uint8 = iota + 1
	loads
	measures
)

type loading uint8

const (
	missing loading = iota
	prepared
	loaded
)

const (
	cornersWithin = 80 // blocks to the side
	mostOffset    = 48
)

// studio is a structure block with what it is set to.
type studio struct {
	*Game
	l          *tick.Level
	at         geom.BlockPos
	set        *nbt.Compound
	name       key.Key
	mode       string
	from, size geom.BlockPos
}

// studio returns nil when the block has no valid name.
func (g *Game) studio(l *tick.Level, at geom.BlockPos) *studio {
	x := &studio{Game: g, l: l, at: at, set: g.blocks.EntityData(l, at)}
	name, _ := x.set.String("name")
	parsed, ok := command.ParseKey(name)
	if !ok || name == "" {
		return nil
	}
	mode, _ := x.set.String("mode")
	x.name, x.mode = parsed, strings.ToLower(mode)
	number := func(name string, low, high int32) int32 {
		v, _ := x.set.Int32(name)
		return min(max(v, low), high)
	}
	x.from = geom.BlockPos{X: at.X + number("posX", -mostOffset, mostOffset), Y: at.Y + number("posY", -mostOffset, mostOffset), Z: at.Z + number("posZ", -mostOffset, mostOffset)}
	x.size = geom.BlockPos{X: number("sizeX", 0, mostOffset), Y: number("sizeY", 0, mostOffset), Z: number("sizeZ", 0, mostOffset)}
	return x
}

// save keeps the structure in memory, and in a file as well when it is to last.
func (x *studio) save(lasts bool, done func(ok bool)) {
	if x.size.X < 1 || x.size.Y < 1 || x.size.Z < 1 {
		done(false)
		return
	}
	alone, _ := x.set.Bool("ignoreEntities")
	s := x.capture(x.l, x.from, x.size, !alone)
	if !lasts {
		x.templates.keep(x.name, s, true)
		done(true)
		return
	}
	author, _ := x.set.String("author")
	x.templates.write(x.name, s, author, done)
}

// load puts the structure down. Unless it is forced, a structure of another size than the block says only changes the size.
func (x *studio) load(forced bool, done func(loading)) {
	x.templates.Template(x.name, func(s *structure.Structure) {
		if s == nil {
			done(missing)
			return
		}
		if s.Size != x.size && !forced {
			x.blocks.Describe(x.l, x.at, "StructureBlock", nil, func(c *nbt.Compound) {
				c.Put("sizeX", s.Size.X).Put("sizeY", s.Size.Y).Put("sizeZ", s.Size.Z)
			})
			done(prepared)
			return
		}
		alone, _ := x.set.Bool("ignoreEntities")
		how := structure.Order{At: x.from, Integrity: 1, Bodies: !alone}
		mirror, _ := x.set.String("mirror")
		turn, _ := x.set.String("rotation")
		how.Pose = structure.Pose{Mirror: structure.Mirror(max(slices.Index(mirrors[:], mirror), 0)), Turn: structure.Turn(max(slices.Index(turns[:], turn), 0))}
		how.Strict, _ = x.set.Bool("strict")
		if v, ok := x.set.Float64("integrity"); ok {
			how.Integrity = float32(v)
		}
		how.Seed, _ = x.set.Int64("seed")
		x.templates.Lay(x.l, s, how)
		done(loaded)
	})
}

// measure finds the box between the corners with the same name.
func (x *studio) measure() bool {
	name, _ := x.set.String("name")
	corners := x.blocks.Corners(x.l, x.at, cornersWithin, name)
	switch len(corners) {
	case 0:
		return false
	case 1:
		corners = append(corners, x.at)
	}
	low, high := corners[0], corners[0]
	for _, p := range corners {
		low = geom.BlockPos{X: min(low.X, p.X), Y: min(low.Y, p.Y), Z: min(low.Z, p.Z)}
		high = geom.BlockPos{X: max(high.X, p.X), Y: max(high.Y, p.Y), Z: max(high.Z, p.Z)}
	}
	if high.X-low.X < 2 || high.Y-low.Y < 2 || high.Z-low.Z < 2 {
		return false
	}
	return x.blocks.Describe(x.l, x.at, "StructureBlock", nil, func(c *nbt.Compound) {
		c.Put("posX", low.X+1-x.at.X).Put("posY", low.Y+1-x.at.Y).Put("posZ", low.Z+1-x.at.Z).
			Put("sizeX", high.X-low.X-1).Put("sizeY", high.Y-low.Y-1).Put("sizeZ", high.Z-low.Z-1)
	})
}

// workStructure does what a structure block is there for when it gets power.
func (g *Game) workStructure(l *tick.Level, at geom.BlockPos) {
	x := g.studio(l, at)
	if x == nil {
		return
	}
	switch x.mode {
	case "save":
		x.save(false, func(bool) {})
	case "load":
		x.load(true, func(loading) {})
	case "corner":
		g.templates.drop(x.name)
	}
}

func (g *Game) editJigsaw(p *person, m in.Jigsaw) {
	if !p.hand.Master() || !g.blocks.Reaches(p.hand, m.Pos) {
		return
	}
	joint := "aligned"
	if m.Joint == "rollable" {
		joint = m.Joint
	}
	g.blocks.Describe(p.session.Level(), m.Pos, "JigsawBlock", nil, func(c *nbt.Compound) {
		c.Put("name", string(m.Name)).Put("target", string(m.Target)).Put("pool", string(m.Pool)).Put("final_state", m.Final).Put("joint", joint).
			Put("placement_priority", m.Placed).Put("selection_priority", m.Selected)
	})
}

func (g *Game) editTest(p *person, m in.TestBlock) {
	if !p.hand.Master() || !g.blocks.Reaches(p.hand, m.Pos) {
		return
	}
	mode := testModes[m.Mode]
	g.blocks.Describe(p.session.Level(), m.Pos, "TestBlock", map[string]string{"mode": mode}, func(c *nbt.Compound) { c.Put("mode", mode).Put("message", m.Text) })
}
