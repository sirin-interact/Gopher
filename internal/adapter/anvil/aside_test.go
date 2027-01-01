package anvil

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// Numbers of chunks that lie in two regions, 0 for one that does not exist. The entities of some go, and some are new.
var (
	numbersBefore = []int{1, 1, 1, 1, 1, 1, 1, 0, 0, 0}
	numbersAside  = []int{4, 4, 2, 2, 2, 2, 2, 3, 2, 2}
)

func keepAside(o *Options) {
	o.Aside = "aside"
	o.WorldID = func(key.Key) ([16]byte, error) { return [16]byte{1}, nil }
}

func (f *fixture) saveNumbers(t *testing.T, numbers []int) {
	t.Helper()
	var images []*world.Image
	for i, number := range numbers {
		if number > 0 {
			c, entities := numbered(t, f, i, number)
			images = append(images, f.Freeze(c, entities))
			c.Release()
		}
	}
	must(t, f.Save(background, images))
}

// checkNumbers loads all chunks. Each has to be as in one of the states, with the entities that it had then.
func (f *fixture) checkNumbers(t *testing.T, when string, states ...[]int) {
	t.Helper()
	for i := range states[0] {
		c, entities, err := f.Load(background, f.dim, killedPos(i))
		must(t, err)
		blocks, beings := int32(0), int32(0)
		if c != nil {
			blocks, _ = c.Extra.Int32("number")
			c.Release()
		}
		if len(entities) > 0 {
			beings, _ = entities[0].Int32("number")
		}
		if int(beings) != withEntities(int(blocks)) || !slices.ContainsFunc(states, func(s []int) bool { return s[i] == int(blocks) }) {
			t.Errorf("%s: chunk %d has the number %d and entities of %d, want one of %v", when, i, blocks, beings, states)
		}
	}
	arena, err := sharedArena()
	must(t, err)
	arena.Reclaim()
}

func (d *logDisk) inWorld() map[string][]byte {
	files := maps.Clone(d.files)
	maps.DeleteFunc(files, func(name string, _ []byte) bool { return strings.HasPrefix(name, "aside") })
	return files
}

func (d *logDisk) checkNothingAside(t *testing.T, when string) {
	t.Helper()
	for name := range d.files {
		if strings.HasPrefix(name, "aside") {
			t.Errorf("%s: there still is %s", when, name)
		}
	}
}

func TestHeldFilesStayAsTheyAre(t *testing.T) {
	aside := slices.Clone(numbersAside)
	aside[7] = 2 // needs a file of its own
	for _, version := range versions {
		f := newFixture(t, version, keepAside)
		stays := func(when string, before map[string][]byte) {
			t.Helper()
			if !maps.EqualFunc(f.disk.inWorld(), before, bytes.Equal) {
				t.Errorf("%d, %s: the files of the world have changed", version, when)
			}
		}
		f.saveNumbers(t, numbersBefore)
		before := f.disk.inWorld()
		f.Hold(f.dim, true)
		f.saveNumbers(t, aside)
		f.checkNumbers(t, "held", aside)
		must(t, f.Return(background, f.dim, false))
		stays("held", before)

		must(t, f.Return(background, f.dim, true))
		f.checkNumbers(t, "after a save that was asked for", aside)
		f.disk.checkNothingAside(t, "after a save that was asked for")
		before = f.disk.inWorld()
		f.saveNumbers(t, numbersBefore)
		stays("still held", before)

		f.Hold(f.dim, false)
		f.saveNumbers(t, []int{0, 0, 5})
		now := slices.Clone(numbersBefore)
		now[2], now[7], now[8], now[9] = 5, 2, 2, 2
		f.checkNumbers(t, "not held, but not yet back", now)
		must(t, f.Return(background, f.dim, false))
		f.disk.checkNothingAside(t, "at the end")
		must(t, f.Close())
		fixtureOn(t, f.disk, version, nil).checkNumbers(t, "at the end", now)
	}
}

// TestKilledWhileFilesAreHeld starts a new server after every change to the disk.
func TestKilledWhileFilesAreHeld(t *testing.T) {
	f := newFixture(t, 5141, keepAside)
	f.saveNumbers(t, numbersBefore)
	files, begin := maps.Clone(f.disk.files), len(f.disk.log)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	saved := len(f.disk.log)
	f.Hold(f.dim, false)
	must(t, f.Return(background, f.dim, false))
	for n := begin; ; n++ {
		states := [][]int{numbersAside}
		if n < saved {
			states = append(states, numbersBefore)
		}
		d := &logDisk{files: maps.Clone(files)}
		next := fixtureOn(t, d, 5141, keepAside)
		when := fmt.Sprintf("killed after change %d of %d", n-begin, len(f.disk.log)-begin)
		next.checkNumbers(t, when, states...)
		must(t, next.Return(background, next.dim, false))
		next.checkNumbers(t, when+" and brought back", states...)
		d.checkNothingAside(t, when)
		if n == len(f.disk.log) || t.Failed() {
			break
		}
		f.disk.log[n].apply(files)
	}
}

// TestChunksAsideOfAnotherWorld: somebody has restored a backup, gone back to Paper for a while, or begun a new world after the server was killed.
func TestChunksAsideOfAnotherWorld(t *testing.T) {
	killed := func() *logDisk {
		f := newFixture(t, 5141, keepAside)
		f.saveNumbers(t, numbersBefore)
		f.Hold(f.dim, true)
		f.saveNumbers(t, numbersAside)
		return f.disk
	}
	check := func(when string, f *fixture, want []int) {
		t.Helper()
		f.checkNumbers(t, when, want)
		must(t, f.Return(background, f.dim, false))
		f.checkNumbers(t, when, want)
		f.disk.checkNothingAside(t, when)
	}
	d := killed()
	fixtureOn(t, d, 5141, nil).saveNumbers(t, []int{0, 0, 0, 0, 0, 9})
	check("one region has changed", fixtureOn(t, d, 5141, keepAside), []int{4, 4, 2, 2, 1, 9, 1, 0, 2, 2})

	check("another world", fixtureOn(t, killed(), 5141, func(o *Options) {
		keepAside(o)
		o.WorldID = func(key.Key) ([16]byte, error) { return [16]byte{2}, nil }
	}), numbersBefore)
}

func TestDiskFailsWhileChunksComeBack(t *testing.T) {
	for fail := 1; !t.Failed(); fail++ {
		f := newFixture(t, 5141, keepAside)
		f.saveNumbers(t, numbersBefore)
		f.Hold(f.dim, true)
		f.saveNumbers(t, numbersAside)
		f.Hold(f.dim, false)
		f.disk.fail = fail
		err := f.Return(background, f.dim, false)
		f.disk.fail = 0
		when := fmt.Sprintf("failure %d", fail)
		f.checkNumbers(t, when, numbersAside)
		if err == nil {
			break
		}
		if !errors.Is(err, errFull) {
			t.Errorf("%s: %v", when, err)
		}
		must(t, f.Return(background, f.dim, false))
		f.checkNumbers(t, "after "+when, numbersAside)
		next := fixtureOn(t, f.disk, 5141, keepAside) // which deletes what could not be deleted
		must(t, next.Return(background, next.dim, false))
		next.checkNumbers(t, "a server after "+when, numbersAside)
		f.disk.checkNothingAside(t, "a server after "+when)
	}
}

func TestPlacesOfHeldChunks(t *testing.T) {
	const old = `{DataVersion:5141,Sections:{"-4":{Valid:1b,Records:[` + bedTaken + `]}}}`
	for _, c := range []struct {
		name  string
		taken *nbt.Compound
		after string
	}{
		{"nobody knows", nil, `{DataVersion:5141,Sections:{"-4":{Valid:0b,Records:[` + bedTaken + `]}}}`},
		{"none", taken(t, true, ""), ""},
		{"some", taken(t, true, bellTaken), `{DataVersion:5141,Gopher:1,Sections:{"-4":{Valid:0b,Records:[` + bellTaken + `]}}}`},
	} {
		f := newFixture(t, 5141, keepAside)
		f.write(t, poiDir, village, snbt(t, old))
		f.Hold(f.dim, true)
		f.saveTaken(t, village, c.taken)
		f.checkInterest(t, c.name+", held", old)
		f.Hold(f.dim, false)
		must(t, f.Return(background, f.dim, false))
		f.checkInterest(t, c.name, c.after)
	}
}

func TestFilesAsideGoFromTheDisk(t *testing.T) {
	dir := t.TempDir()
	f := fixtureOn(t, osDisk{}, 5141, func(o *Options) {
		o.Folder = func(key.Key) string { return filepath.Join(dir, "world") }
		o.Aside = filepath.Join(dir, "aside")
	})
	f.saveNumbers(t, numbersBefore)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	names, err := filepath.Glob(filepath.Join(dir, "aside", "minecraft+overworld", "*", "r.*.mca"))
	if err != nil || len(names) < 4 {
		t.Errorf("aside is %v, %v", names, err)
	}
	f.Hold(f.dim, false)
	must(t, f.Return(background, f.dim, false))
	f.checkNumbers(t, "back", numbersAside)
	if _, err := os.Stat(filepath.Join(dir, "aside", "minecraft+overworld")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the folder is still there, %v", err)
	}
	must(t, f.Close())
}
