package game

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// Names of what clients number, as block entities save them.
var (
	structureModes = [...]string{"save", "load", "corner", "data"}
	mirrors        = [...]string{"NONE", "LEFT_RIGHT", "FRONT_BACK"}
	turns          = [...]string{"NONE", "CLOCKWISE_90", "CLOCKWISE_180", "COUNTERCLOCKWISE_90"}
	testModes      = [...]string{"start", "log", "fail", "accept"}
)

// editStructure keeps what an operator has set at a structure block. Saving and loading are still missing.
func (g *Game) editStructure(p *person, m in.StructureBlock) {
	if !p.hand.Master() || !g.blocks.Reaches(p.hand, m.Pos) {
		return
	}
	mode := structureModes[m.Mode]
	done := g.blocks.Describe(p.session.Level(), m.Pos, "StructureBlock", map[string]string{"mode": mode}, func(c *nbt.Compound) {
		c.Put("name", m.Name).Put("metadata", m.Data).Put("mode", strings.ToUpper(mode)).Put("mirror", mirrors[m.Mirror]).Put("rotation", turns[m.Turn]).
			Put("posX", int32(m.Offset[0])).Put("posY", int32(m.Offset[1])).Put("posZ", int32(m.Offset[2])).
			Put("sizeX", int32(m.Size[0])).Put("sizeY", int32(m.Size[1])).Put("sizeZ", int32(m.Size[2])).
			PutBool("ignoreEntities", !m.Beings).PutBool("strict", m.Strict).PutBool("showair", m.Air).PutBool("showboundingbox", m.Box).
			Put("integrity", min(max(m.Integrity, 0), 1)).Put("seed", m.Seed)
		if !c.Has("author") {
			c.Put("author", p.session.Login())
		}
	})
	switch {
	case !done:
	case m.Name == "":
		p.body.Tell(command.Translate("structure_block.invalid_structure_name", m.Name), false)
	case m.Deed > 0:
		what := [...]string{1: "save_failure", 2: "load_not_found", 3: "size_failure"}[m.Deed]
		p.body.Tell(command.Translate("structure_block."+what, m.Name), false)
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
