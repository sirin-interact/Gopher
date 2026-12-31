package oracle

import (
	"bufio"
	"compress/gzip"
	"encoding/binary"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// Chunk is a chunk that the game made.
type Chunk struct {
	X, Z   int32
	Bottom int32
	States []uint16 // by y, z and x from the lowest block, in the numbers of States
}

// At returns a state by the place inside the chunk and the height in the world.
func (c *Chunk) At(x, y, z int32) uint16 { return c.States[(y-c.Bottom)<<8|z<<4|x] }

// Chunks returns the chunks of one file.
func Chunks(tb testing.TB, name string) []*Chunk {
	tb.Helper()

	all, err := ReadChunks(filepath.Join(Dir(tb), name))
	if err != nil {
		tb.Fatal(err)
	}
	return all
}

// ReadChunks returns the chunks of one gzipped file the game wrote.
func ReadChunks(path string) ([]*Chunk, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	z, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	r := bufio.NewReaderSize(z, 1<<20)
	var head [2]int32 // the lowest section and how many there are
	if err := binary.Read(r, binary.BigEndian, &head); err != nil {
		return nil, err
	}
	var all []*Chunk
	for {
		var at [2]int32
		if err := binary.Read(r, binary.BigEndian, &at); err == io.EOF {
			return all, nil
		} else if err != nil {
			return nil, err
		}
		c := &Chunk{X: at[0], Z: at[1], Bottom: head[0] * 16}
		section := make([]byte, 2*(4096+64)) // the last 64 are biomes
		for range head[1] {
			if _, err := io.ReadFull(r, section); err != nil {
				return nil, err
			}
			for i := range 4096 {
				c.States = append(c.States, binary.BigEndian.Uint16(section[2*i:]))
			}
		}
		all = append(all, c)
	}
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
