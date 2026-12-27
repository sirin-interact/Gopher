package world

import (
	"errors"
	"fmt"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Heightmap type ids. Types 0 and 2 exist only while a chunk is generated.
const (
	WorldSurface           = 1
	OceanFloor             = 3
	MotionBlocking         = 4
	MotionBlockingNoLeaves = 5
)

const (
	hasFluid = 1 << 0
	notAir   = 1 << WorldSurface
	ticks    = 1 << 2

	heightTypes = 1<<WorldSurface | 1<<OceanFloor | 1<<MotionBlocking | 1<<MotionBlockingNoLeaves
)

const maxStates = 1 << 16

// States holds what sections, height maps and light need to know about every block state.
type States struct {
	count int
	// traits uses the bit of a heightmap type id for the states that type counts.
	traits [maxStates]uint8
	// light is equal for two states that behave the same for light.
	light     [maxStates]uint16
	biomeSize int
}

// NewStates prepares the tables of one version.
func NewStates(d *registry.Data) (*States, error) {
	if len(d.States) == 0 || len(d.States) > maxStates {
		return nil, fmt.Errorf("world: %d block states, supported are 1 to %d", len(d.States), maxStates)
	}
	if d.States[0].Flags&registry.Air == 0 {
		return nil, errors.New("world: block state 0 is not air")
	}
	if d.BiomeSize != 64 && d.BiomeSize != Volume {
		return nil, fmt.Errorf("world: %d biome entries per section, supported are 64 and %d", d.BiomeSize, Volume)
	}
	type lightClass struct {
		emission, dampening uint8
		shape               uint16
	}
	classes := map[lightClass]uint16{}
	s := &States{count: len(d.States), biomeSize: d.BiomeSize}
	for i := range d.States {
		info := &d.States[i]
		s.traits[i] = traitsOf(d, info)
		c := lightClass{emission: info.Light, dampening: info.Dampening}
		if info.Flags&registry.ShapesLight != 0 {
			c.shape = info.Occlusion
		}
		id, ok := classes[c]
		if !ok {
			id = uint16(len(classes))
			classes[c] = id
		}
		s.light[i] = id
	}
	return s, nil
}

func traitsOf(d *registry.Data, info *registry.StateInfo) (t uint8) {
	class := ""
	if info.Block >= 0 && int(info.Block) < len(d.Blocks) {
		class = d.Blocks[info.Block].Class
	}
	fluid := int(info.Fluid) < len(d.Fluids) && d.Fluids[info.Fluid].Amount > 0
	solid := info.Flags&registry.Solid != 0 && class != "WebBlock" && class != "BambooSaplingBlock"
	if info.Flags&registry.Air == 0 {
		t |= notAir
	}
	if info.Flags&registry.TicksRandomly != 0 {
		t |= ticks
	}
	if fluid {
		t |= hasFluid
	}
	if solid {
		t |= 1 << OceanFloor
	}
	if solid || fluid {
		t |= 1 << MotionBlocking
		if !strings.HasSuffix(class, "LeavesBlock") {
			t |= 1 << MotionBlockingNoLeaves
		}
	}
	return t
}
