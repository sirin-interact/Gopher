package chunks

import (
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// marksKey is the entry of a chunk with the places that its generator has marked, as a list for each section.
const marksKey = "PostProcessing"

func hasMarks(c *world.Column) bool {
	sections, _ := c.Extra.List(marksKey)
	if sections == nil {
		return false
	}
	for _, v := range sections.Items {
		if marks, ok := v.(*nbt.List); ok && marks.Len() > 0 {
			return true
		}
	}
	return false
}

// takeMarks returns the marked places from the bottom up, and the chunk forgets them.
func takeMarks(c *world.Column) (places []geom.BlockPos) {
	sections, _ := c.Extra.List(marksKey)
	if sections == nil {
		return nil
	}
	c.Extra.Delete(marksKey)
	c.Dirty = true
	for i, v := range sections.Items[:min(sections.Len(), int(c.Dim.Sections))] {
		marks, _ := v.(*nbt.List)
		if marks == nil {
			continue
		}
		for _, mark := range marks.Items {
			at, ok := mark.(int16)
			if !ok {
				break
			}
			places = append(places, geom.BlockPos{
				X: c.Pos.X<<4 | int32(at&15), Y: c.Dim.MinY + int32(i)<<4 + int32(at>>4&15), Z: c.Pos.Z<<4 | int32(at>>8&15),
			})
		}
	}
	return places
}

// findRaw queues the chunks that can be settled now that c is there.
func (s *Service) findRaw(lv *level, c *chunk) {
	around(c.pos, 1, func(p geom.ChunkPos, _ int) {
		if n := lv.chunks[p]; n != nil && n.raw && n.near == 9 {
			n.raw = false
			s.raw.push(spot{lv, p})
		}
	})
}

func (s *Service) settleSome(until time.Duration) {
	for s.raw.len() > 0 {
		at := s.raw.pop()
		if c := at.level.chunks[at.pos]; c != nil && c.state == loaded {
			if c.near == 9 {
				s.opt.Settle(at.level.Level, takeMarks(c.column))
			} else {
				c.raw = true
			}
		}
		if s.opt.Clock() >= until {
			return
		}
	}
}
