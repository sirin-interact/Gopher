package client

import (
	"fmt"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/tools/bots/layout"
)

const mapSide = 128

// Map is what a client knows of a map.
type Map struct {
	Scale   uint8
	Locked  bool
	Pixels  [mapSide * mapSide]byte
	Marks   []Mark
	Packets int // that have changed it
	Whole   int // of them with all pixels
}

// Mark is a sign on a map. X and Y are half pixels from its middle.
type Mark struct {
	Type key.Key
	X, Y int8
	Turn uint8
	Name string
}

// At returns the colour of a pixel without its shade.
func (m *Map) At(x, y int) uint8 { return m.Pixels[y*mapSide+x] / 4 }

func (b *Bot) onMap(r *layout.Reader) error {
	id := r.VarInt()
	m := b.maps[id]
	if m == nil {
		m = &Map{}
		b.maps[id] = m
	}
	m.Packets++
	m.Scale, m.Locked = r.U8(), r.Bool()
	if r.Bool() {
		types := b.game.data.Reg["minecraft:map_decoration_type"]
		m.Marks = make([]Mark, r.VarInt())
		for i := range m.Marks {
			x := &m.Marks[i]
			x.Type, x.X, x.Y, x.Turn = types.Key(registry.ID(r.VarInt())), int8(r.U8()), int8(r.U8()), r.U8()
			if r.Bool() {
				x.Name = r.Text()
			}
		}
	}
	width := int(r.U8())
	if width == 0 {
		return nil
	}
	height, x, y := int(r.U8()), int(r.U8()), int(r.U8())
	pixels := r.Bytes(mapSide * mapSide)
	if len(pixels) != width*height {
		return fmt.Errorf("%d pixels for %dx%d", len(pixels), width, height)
	}
	if width*height == mapSide*mapSide {
		m.Whole++
	}
	for row := range height {
		copy(m.Pixels[(y+row)*mapSide+x:], pixels[row*width:][:width])
	}
	return nil
}

// Map returns what the client knows of a map.
func (b *Bot) Map(id int32) (Map, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	m := b.maps[id]
	if m == nil {
		return Map{}, false
	}
	return *m, true
}

// Maps returns how many maps the client knows.
func (b *Bot) Maps() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.maps)
}
