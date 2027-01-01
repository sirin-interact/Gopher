package oracle

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"
)

// Chunk is a chunk that the game made.
type Chunk struct {
	X, Z   int32
	Bottom int32
	States []uint16 // by y, z and x from the lowest block, in the numbers of States
	Biomes []uint16 // of cubes of four blocks, by y, z and x
}

// At returns a state by the place inside the chunk and the height in the world.
func (c *Chunk) At(x, y, z int32) uint16 { return c.States[(y-c.Bottom)<<8|z<<4|x] }

// Chunks returns the chunks of one file.
func Chunks(tb testing.TB, name string) []*Chunk {
	tb.Helper()

	var all []*Chunk
	Each(tb, name, func(c *Chunk) { all = append(all, c.Clone()) })
	return all
}

// Clone takes a chunk with states of its own, as Each gives the states of one
// chunk for the next one.
func (c *Chunk) Clone() *Chunk {
	return &Chunk{X: c.X, Z: c.Z, Bottom: c.Bottom, States: slices.Clone(c.States), Biomes: slices.Clone(c.Biomes)}
}

// Each gives every chunk of one file to do, one after the other, in the order
// of the file. A chunk and the slice of its states are used again for the next
// one, so do has to copy what it keeps of it.
func Each(tb testing.TB, name string, do func(c *Chunk)) {
	tb.Helper()

	if err := each(filepath.Join(Dir(tb), name), do); err != nil {
		tb.Fatal(err)
	}
}

// each reads the chunks of one gzipped file the game wrote.
func each(path string, do func(c *Chunk)) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return err
	}
	defer z.Close()
	r := bufio.NewReaderSize(z, 1<<20)
	var head [2]int32 // the lowest section and how many there are
	if err := binary.Read(r, binary.BigEndian, &head); err != nil {
		return err
	}
	var c Chunk
	section := make([]byte, 2*(4096+64)) // the last 64 are biomes
	states := make([]uint16, 4096*int(head[1]))
	for {
		var at [2]int32
		if err := binary.Read(r, binary.BigEndian, &at); err == io.EOF {
			return nil
		} else if err != nil {
			return err
		}
		c.X, c.Z, c.Bottom = at[0], at[1], head[0]*16
		n := 4096 * int(head[1])
		if n > len(states) {
			states = make([]uint16, n)
		}
		c.States, c.Biomes = states[:n], c.Biomes[:0]
		for i := range int(head[1]) {
			if _, err := io.ReadFull(r, section); err != nil {
				return err
			}
			for k := range 4096 {
				c.States[i*4096+k] = binary.BigEndian.Uint16(section[2*k:])
			}
			for k := 4096; k < 4096+64; k++ {
				c.Biomes = append(c.Biomes, binary.BigEndian.Uint16(section[2*k:]))
			}
		}
		do(&c)
	}
}

// ReadChunks returns the chunks of one gzipped file the game wrote.
func ReadChunks(path string) ([]*Chunk, error) {
	var all []*Chunk
	if err := each(path, func(c *Chunk) { all = append(all, c.Clone()) }); err != nil {
		return nil, err
	}
	return all, nil
}

// Palette has the block states of the game by their names, such as minecraft:deepslate[axis=y].
type Palette struct {
	Names []string
	ids   map[string]uint16
	usual map[string]uint16
}

// States reads the block states of a version.
func States(tb testing.TB, version string) *Palette {
	tb.Helper()

	p, err := ReadStates(filepath.Join(Dir(tb), "out", version, "states.txt"))
	if err != nil {
		tb.Fatal(err)
	}
	return p
}

// ReadStates reads the block states by their numbers, one name per line behind
// a number.
func ReadStates(path string) (*Palette, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	lines, err := readLines(file)
	if err != nil {
		return nil, err
	}
	p := &Palette{ids: map[string]uint16{}, usual: map[string]uint16{}}
	for i, line := range lines {
		_, name, _ := strings.Cut(line, " ")
		p.Names = append(p.Names, name)
		p.ids[name] = uint16(i)
		if block, _, some := strings.Cut(name, "["); !some {
			p.usual[block] = uint16(i)
		}
	}
	// the usual state of the few blocks with properties that terrain is made of
	for _, name := range []string{"grass_block[snowy=false]", "podzol[snowy=false]", "mycelium[snowy=false]", "deepslate[axis=y]", "basalt[axis=y]", "water[level=0]", "lava[level=0]"} {
		block, _, _ := strings.Cut(name, "[")
		p.usual["minecraft:"+block] = p.ids["minecraft:"+name]
	}
	return p, nil
}

// State finds a state by the name of the block and its properties.
func (p *Palette) State(name string, properties map[string]string) (uint16, bool) {
	if len(properties) == 0 {
		s, ok := p.usual[name]
		return s, ok
	}
	var parts []string
	for k, v := range properties {
		parts = append(parts, k+"="+v)
	}
	sort.Strings(parts)
	s, ok := p.ids[name+"["+strings.Join(parts, ",")+"]"]
	return s, ok
}
