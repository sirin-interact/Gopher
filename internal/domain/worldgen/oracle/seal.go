package oracle

import (
	"bufio"
	"compress/gzip"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Seal is a fingerprint of the chunks of the game over one world: which dimension, with which seed, with or without the
// structures, and the hashes of the chunks the game made there, area by area.
type Seal struct {
	Dimension  string
	Seed       int64
	Structures bool
	Bare       bool // nothing grows, so that only the ground and the structures are there
	Areas      []Area
}

// Area is one sample of the game: its chunks in the order in which they were decorated, which matters, because the features of a chunk see what the
// chunks before it did. Its name may be empty. Biomes and Things are hashes over all of its chunks, or 0 where nobody has compared them with the game.
type Area struct {
	Name           string
	Biomes, Things uint64
	Chunks         []Sealed
}

// Sealed is one chunk of the game: where it is, and the hash of the states it has.
type Sealed struct {
	X, Z int32
	Hash uint64
}

// The start and the step of the FNV-1a hash of 64 bits.
const (
	fnvOffset = 14695981039346656037
	fnvPrime  = 1099511628211
)

// Mix adds the hash of a part to that of everything before it, which begins with 0. It never returns 0.
func Mix(all, part uint64) uint64 { return max((all^part)*fnvPrime, 1) }

// Hash is the FNV-1a hash of 64 bits over the states, two bytes of each, the low byte first. It runs once per chunk over every
// state of it, so it is a plain loop over the slice and takes nothing of its own.
func Hash(states []uint16) uint64 {
	h := uint64(fnvOffset)
	for _, s := range states {
		h = (h ^ uint64(s&0xff)) * fnvPrime
		h = (h ^ uint64(s>>8)) * fnvPrime
	}
	return h
}

// WriteSeals writes the seals as gzipped plain text: a line "seal DIMENSION SEED STRUCTURES", with "bare" behind it if nothing grows, then for every area
// a line "area NAME", the lines "biomes HASH" and "things HASH" if they are known, and a line "X Z HASH" per chunk with the numbers in hexadecimal, so
// that a change in a file can be read.
func WriteSeals(w io.Writer, l []Seal) error {
	z := gzip.NewWriter(w)
	out := bufio.NewWriterSize(z, 1<<20)
	for _, s := range l {
		fmt.Fprintf(out, "seal %s %d %t", s.Dimension, s.Seed, s.Structures)
		if s.Bare {
			fmt.Fprint(out, " bare")
		}
		fmt.Fprintln(out)
		for _, area := range s.Areas {
			fmt.Fprintln(out, strings.TrimSpace("area "+area.Name))
			if area.Biomes != 0 {
				fmt.Fprintf(out, "biomes %x\n", area.Biomes)
			}
			if area.Things != 0 {
				fmt.Fprintf(out, "things %x\n", area.Things)
			}
			for _, c := range area.Chunks {
				fmt.Fprintf(out, "%d %d %x\n", c.X, c.Z, c.Hash)
			}
		}
	}
	if err := out.Flush(); err != nil {
		return err
	}
	return z.Close()
}

// ReadSeals reads what WriteSeals wrote. Every error names the line it was found on.
func ReadSeals(r io.Reader) ([]Seal, error) {
	z, err := gzip.NewReader(r)
	if err != nil {
		return nil, err
	}
	defer z.Close()
	in := bufio.NewScanner(z)
	in.Buffer(nil, 16<<20)
	var (
		l    []Seal
		area Area
		seen bool // an area has begun, so that a chunk without one is an error
		line int
	)
	blank := func() {
		if seen {
			l[len(l)-1].Areas = append(l[len(l)-1].Areas, area)
			area, seen = Area{}, false
		}
	}
	for in.Scan() {
		line++
		text := strings.TrimRight(in.Text(), " \t\r")
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		what, rest, _ := strings.Cut(text, " ")
		rest = strings.TrimLeft(rest, " \t")
		switch what {
		case "seal":
			blank()
			f := strings.Fields(rest)
			if len(f) != 3 && (len(f) != 4 || f[3] != "bare") {
				return nil, fmt.Errorf("seal.go: line %d: a seal takes a dimension, a seed, whether there are structures and maybe the word bare, got %q", line, text)
			}
			seed, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the seed %q: %w", line, f[1], err)
			}
			structures, err := strconv.ParseBool(f[2])
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the structures %q: %w", line, f[2], err)
			}
			l = append(l, Seal{Dimension: f[0], Seed: seed, Structures: structures, Bare: len(f) == 4})
			seen = false
		case "area":
			blank()
			if len(l) == 0 {
				return nil, fmt.Errorf("seal.go: line %d: an area before any seal", line)
			}
			area, seen = Area{Name: rest}, true
		case "biomes", "things":
			if !seen || len(area.Chunks) > 0 {
				return nil, fmt.Errorf("seal.go: line %d: %q does not come right after its area", line, text)
			}
			h, err := strconv.ParseUint(rest, 16, 64)
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the hash %q: %w", line, rest, err)
			}
			if what == "biomes" {
				area.Biomes = h
			} else {
				area.Things = h
			}
		default:
			if !seen {
				return nil, fmt.Errorf("seal.go: line %d: %q is not a seal, an area or a chunk", line, what)
			}
			f := strings.Fields(text)
			if len(f) != 3 {
				return nil, fmt.Errorf("seal.go: line %d: a chunk is a place and a hash, got %q", line, text)
			}
			x, err := strconv.ParseInt(f[0], 10, 32)
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the x %q: %w", line, f[0], err)
			}
			z, err := strconv.ParseInt(f[1], 10, 32)
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the z %q: %w", line, f[1], err)
			}
			h, err := strconv.ParseUint(f[2], 16, 64)
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the hash %q: %w", line, f[2], err)
			}
			area.Chunks = append(area.Chunks, Sealed{X: int32(x), Z: int32(z), Hash: h})
		}
	}
	if err := in.Err(); err != nil {
		return nil, err
	}
	blank()
	for i, s := range l {
		if len(s.Areas) == 0 {
			return nil, fmt.Errorf("seal.go: the seal %d of %s has no area", i, s.Dimension)
		}
		for a, area := range s.Areas {
			if len(area.Chunks) == 0 {
				return nil, fmt.Errorf("seal.go: the seal %d of %s has an empty area %d", i, s.Dimension, a)
			}
		}
	}
	return l, nil
}
