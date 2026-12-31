package entities

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	hauntFolder = "/worldgen/structure/"
	hauntMargin = 12 // blocks around a structure that shapes the land

	fortress       = "minecraft:fortress"
	fortressGround = "minecraft:nether_bricks" // on it the beings of a fortress appear between its pieces, too
)

// haunt is what appears by itself in a structure in place of the beings of the biome.
type haunt struct {
	habitat
	parts, whole uint64 // categories that it decides on inside of its pieces, and everywhere between them, one bit each
	margin       int32
}

type hauntFile struct {
	Adaptation string `json:"terrain_adaptation"`
	Overrides  map[string]struct {
		Box    string `json:"bounding_box"`
		Spawns []spawnEntry
	} `json:"spawn_overrides"`
}

// readHaunts leaves out the structures of datapacks that it does not understand.
func (s *Entities) readHaunts() {
	if s.data.Files == nil || s.data.Dir == nil {
		return
	}
	s.haunts = map[string]*haunt{}
	for _, path := range s.data.List("data/") {
		space, name, ok := strings.Cut(strings.TrimPrefix(path, "data/"), hauntFolder)
		name, isFile := strings.CutSuffix(name, ".json")
		b, found := s.data.File(path)
		if !ok || !isFile || !found {
			continue
		}
		var f hauntFile
		if err := json.Unmarshal(b, &f); err != nil {
			s.warn(fmt.Errorf("nobody appears by itself in a structure: %s: %w", path, err))
			continue
		}
		if len(f.Overrides) > 0 {
			s.haunts[space+":"+name] = s.hauntOf(&f)
		}
	}
}

func (s *Entities) hauntOf(f *hauntFile) *haunt {
	h, groups := &haunt{}, map[string][]spawnEntry{}
	if f.Adaptation != "" && f.Adaptation != "none" {
		h.margin = hauntMargin
	}
	for name, o := range f.Overrides {
		groups[name] = o.Spawns
		if i := slices.IndexFunc(s.data.Categories, func(c registry.Category) bool { return c.Name == name }); i < 0 {
			continue
		} else if o.Box == "full" {
			h.whole |= 1 << i
		} else {
			h.parts |= 1 << i
		}
	}
	h.habitat = s.habitatOf(groups)
	return h
}

// haunted returns what appears at a place by itself: beings of the structure there, or else those of the biome.
func (s *Entities) haunted(r *room, biome *habitat, group uint8, at geom.BlockPos) *habitat {
	c := r.Blocks.Column(at.Chunk())
	if c == nil {
		return biome
	}
	saved, _ := c.Extra.Compound("structures")
	near, _ := saved.Compound("References")
	for name, v := range near.All() {
		h := s.haunts[name]
		if h == nil || (h.parts|h.whole)>>group&1 == 0 {
			continue
		}
		below, _ := r.Blocks.Get(geom.BlockPos{X: at.X, Y: at.Y - 1, Z: at.Z})
		whole := h.whole>>group&1 != 0 || name == fortress && s.data.BlockOf(below).Key == fortressGround
		starts, _ := v.([]int64)
		for _, start := range starts {
			if h.covers(r, name, geom.ChunkPos{X: int32(start), Z: int32(start >> 32)}, whole, at) {
				return &h.habitat
			}
		}
	}
	return biome
}

// covers reports whether a place is in a piece of the structure that starts in a chunk, or anywhere within its whole box.
func (h *haunt) covers(r *room, name string, start geom.ChunkPos, whole bool, at geom.BlockPos) bool {
	c := r.Blocks.Column(start)
	if c == nil {
		return false
	}
	saved, _ := c.Extra.Compound("structures")
	starts, _ := saved.Compound("starts")
	begun, _ := starts.Compound(name)
	pieces, _ := begun.List("Children")
	var all [6]int32
	for i := range pieces.Len() {
		piece, _ := pieces.Items[i].(*nbt.Compound)
		v, _ := piece.Get("BB")
		box, _ := v.([]int32)
		if len(box) != 6 {
			continue
		}
		if inPiece(at, box, 0) {
			return true
		}
		if all == [6]int32{} {
			copy(all[:], box)
		}
		for j := range 3 {
			all[j], all[j+3] = min(all[j], box[j]), max(all[j+3], box[j+3])
		}
	}
	return whole && pieces.Len() > 0 && inPiece(at, all[:], h.margin)
}

// inPiece reports whether a block is in a box of the first and last blocks that belong to it.
func inPiece(at geom.BlockPos, box []int32, margin int32) bool {
	return at.X >= box[0]-margin && at.X <= box[3]+margin && at.Y >= box[1]-margin && at.Y <= box[4]+margin && at.Z >= box[2]-margin && at.Z <= box[5]+margin
}

// within reports whether a block is in a piece of one of some structures.
func (s *Entities) within(l *tick.Level, at geom.BlockPos, some []registry.ID) bool {
	c := l.Blocks.Column(at.Chunk())
	if c == nil {
		return false
	}
	saved, _ := c.Extra.Compound("structures")
	near, _ := saved.Compound("References")
	for name, v := range near.All() {
		if !slices.Contains(some, s.data.ID(structures, key.Full(name))) {
			continue
		}
		starts, _ := v.([]int64)
		for _, start := range starts {
			if (&haunt{}).covers(s.rooms[l.Index], name, geom.ChunkPos{X: int32(start), Z: int32(start >> 32)}, false, at) {
				return true
			}
		}
	}
	return false
}
