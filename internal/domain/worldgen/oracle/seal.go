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
// structures, and the hashes of the chunks the game made there, area by area. An area is one sample of the game: its chunks in
// the order in which they were decorated, which matters, because the features of a chunk see what the chunks before it did.
type Seal struct {
	Dimension  string
	Seed       int64
	Structures bool
	Areas      [][]Sealed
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

// WriteSeals writes the seals as gzipped plain text: a line "seal DIMENSION SEED STRUCTURES", then for every area a line
// "area" and a line "X Z HASH" per chunk with the numbers in hexadecimal, so that a change in a file can be read.
func WriteSeals(w io.Writer, l []Seal) error {
	z := gzip.NewWriter(w)
	out := bufio.NewWriterSize(z, 1<<20)
	for _, s := range l {
		fmt.Fprintf(out, "seal %s %d %t\n", s.Dimension, s.Seed, s.Structures)
		for _, area := range s.Areas {
			fmt.Fprintln(out, "area")
			for _, c := range area {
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
		area []Sealed
		seen bool // an area has begun, so that a chunk without one is an error
		line int
	)
	blank := func() {
		if seen {
			l[len(l)-1].Areas = append(l[len(l)-1].Areas, area)
			area, seen = nil, false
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
			if len(f) != 3 {
				return nil, fmt.Errorf("seal.go: line %d: a seal takes a dimension, a seed and whether there are structures, got %q", line, text)
			}
			seed, err := strconv.ParseInt(f[1], 10, 64)
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the seed %q: %w", line, f[1], err)
			}
			structures, err := strconv.ParseBool(f[2])
			if err != nil {
				return nil, fmt.Errorf("seal.go: line %d: the structures %q: %w", line, f[2], err)
			}
			l = append(l, Seal{Dimension: f[0], Seed: seed, Structures: structures})
			seen = false
		case "area":
			blank()
			if len(l) == 0 {
				return nil, fmt.Errorf("seal.go: line %d: an area before any seal", line)
			}
			if rest != "" {
				return nil, fmt.Errorf("seal.go: line %d: an area takes nothing, got %q", line, rest)
			}
			area, seen = []Sealed{}, true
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
			area = append(area, Sealed{X: int32(x), Z: int32(z), Hash: h})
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
			if len(area) == 0 {
				return nil, fmt.Errorf("seal.go: the seal %d of %s has an empty area %d", i, s.Dimension, a)
			}
		}
	}
	return l, nil
}
