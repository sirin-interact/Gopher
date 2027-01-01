package anvil

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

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

// comeBack puts everything into the files of the world.
func (f *fixture) comeBack(order uint64) error {
	for {
		if more, err := f.Return(background, f.dim, order); !more || err != nil {
			return err
		}
	}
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
	f.checkTorn(t, when, false, states...)
}

// checkTorn also allows entities of another one of the states than the blocks, which are in another file.
func (f *fixture) checkTorn(t *testing.T, when string, torn bool, states ...[]int) {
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
		fits := int(beings) == withEntities(int(blocks)) || torn && slices.ContainsFunc(states, func(s []int) bool { return withEntities(s[i]) == int(beings) })
		if !fits || !slices.ContainsFunc(states, func(s []int) bool { return s[i] == int(blocks) }) {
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
		must(t, f.comeBack(0))
		stays("held", before)

		must(t, f.comeBack(1))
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
		must(t, f.comeBack(0))
		f.disk.checkNothingAside(t, "at the end")
		must(t, f.Close())
		fixtureOn(t, f.disk, version, nil).checkNumbers(t, "at the end", now)
	}
}

// numbersLater are saved after the first kill.
var numbersLater = []int{4, 6, 2, 2, 5, 2, 7, 3, 2, 6}

// TestKilledWhileFilesAreHeld starts a new server after every change to the disk, and kills some of these as well, while they put back what
// they have found, or while somebody copies the files again.
func TestKilledWhileFilesAreHeld(t *testing.T) {
	f := newFixture(t, 5141, keepAside)
	f.saveNumbers(t, numbersBefore)
	files, begin := maps.Clone(f.disk.files), len(f.disk.log)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	saved := len(f.disk.log)
	f.Hold(f.dim, false)
	must(t, f.comeBack(0))
	dice := rand.New(rand.NewPCG(3, 4))
	// check starts a server with what is on the disk.
	check := func(when string, files map[string][]byte, torn bool, states ...[]int) {
		t.Helper()
		d := &logDisk{files: maps.Clone(files)}
		next := fixtureOn(t, d, 5141, keepAside)
		next.checkTorn(t, when, torn, states...)
		must(t, next.comeBack(0))
		next.checkTorn(t, when+" and brought back", torn, states...)
		must(t, fixtureOn(t, d, 5141, keepAside).comeBack(0)) // which deletes what belongs to no chunk
		d.checkNothingAside(t, when)
	}
	for n := begin; ; n++ {
		states := [][]int{numbersAside}
		if n < saved {
			states = append(states, numbersBefore)
		}
		when := fmt.Sprintf("killed after change %d of %d", n-begin, len(f.disk.log)-begin)
		check(when, files, false, states...)
		for _, held := range []bool{false, true} {
			second := &logDisk{files: maps.Clone(files)}
			next := fixtureOn(t, second, 5141, keepAside)
			next.Hold(next.dim, held)
			if held {
				next.saveNumbers(t, numbersLater)
			} else {
				must(t, next.comeBack(0))
			}
			middle, last := maps.Clone(files), states
			if held {
				last = append(slices.Clone(states), numbersLater)
			}
			cut := dice.IntN(len(second.log) + 1)
			for _, c := range second.log[:cut] {
				c.apply(middle)
			}
			check(fmt.Sprintf("%s, held %v, and again after %d of %d", when, held, cut, len(second.log)), middle, held, last...) // a chunk that is aside already goes there once more
		}
		if n == len(f.disk.log) || t.Failed() {
			break
		}
		f.disk.log[n].apply(files)
	}
}

// killedAside is the disk after a server was killed that had kept chunks aside.
func killedAside(t *testing.T) *logDisk {
	f := newFixture(t, 5141, keepAside)
	f.saveNumbers(t, numbersBefore)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	return f.disk
}

// halfBack is that disk after the next server was killed, too. One region is in the files of the world, but still aside as well.
func halfBack(t *testing.T, d *logDisk) *logDisk {
	files, begin := maps.Clone(d.files), len(d.log)
	must(t, fixtureOn(t, d, 5141, keepAside).comeBack(0))
	for _, c := range d.log[begin:] {
		if strings.HasPrefix(c.name, "aside") {
			break
		}
		c.apply(files)
	}
	return &logDisk{files: files}
}

// TestChunksAsideOfAnotherWorld: somebody has restored a backup, gone back to Paper for a while, or begun a new world after the server was killed.
func TestChunksAsideOfAnotherWorld(t *testing.T) {
	check := func(when string, f *fixture, want []int) {
		t.Helper()
		f.checkNumbers(t, when, want)
		must(t, f.comeBack(0))
		f.checkNumbers(t, when, want)
		f.disk.checkNothingAside(t, when)
	}
	d := killedAside(t)
	fixtureOn(t, d, 5141, nil).saveNumbers(t, []int{0, 0, 0, 0, 0, 9})
	check("one region has changed", fixtureOn(t, d, 5141, keepAside), []int{4, 4, 2, 2, 1, 9, 1, 0, 2, 2})

	another := func(o *Options) {
		keepAside(o)
		o.WorldID = func(key.Key) ([16]byte, error) { return [16]byte{2}, nil }
	}
	check("another world", fixtureOn(t, killedAside(t), 5141, another), numbersBefore)
	fresh := killedAside(t)
	maps.DeleteFunc(fresh.files, func(name string, _ []byte) bool { return !strings.HasPrefix(name, "aside") })
	check("a new world", fixtureOn(t, fresh, 5141, another), make([]int, len(numbersBefore)))

	for _, half := range []bool{false, true} {
		killed := func() (d *logDisk, before map[string][]byte) {
			d = killedAside(t)
			if before = d.inWorld(); half {
				d = halfBack(t, d)
			}
			return d, before
		}
		for _, copied := range []string{"minecraft", "aside"} {
			d, before := killed()
			maps.Copy(d.files, before)
			d.moved = map[string]uint64{copied: 1}
			check(fmt.Sprintf("half back %v, then %s from a copy", half, copied), fixtureOn(t, d, 5141, keepAside), numbersBefore)
		}
		d, _ := killed()
		other := fixtureOn(t, d, 5141, nil)
		change, played := make([]int, len(numbersBefore)), make([]int, len(numbersBefore))
		for i := range played {
			c, _, err := other.Load(background, other.dim, killedPos(i))
			must(t, err)
			if c != nil {
				n, _ := c.Extra.Int32("number")
				played[i] = int(n)
				c.Release()
			}
			if i == 0 || i == 5 { // one chunk of each region
				change[i], played[i] = 11, 11
			}
		}
		time.Sleep(time.Second) // or the tables may have the same places and times again
		other.saveNumbers(t, change)
		check(fmt.Sprintf("half back %v, then played on another server", half), fixtureOn(t, d, 5141, keepAside), played)
	}
}

// TestNobodyReadsBeforeItIsClear: an older state of a chunk would be taken for the last one, and saved.
func TestNobodyReadsBeforeItIsClear(t *testing.T) {
	d := killedAside(t)
	f := fixtureOn(t, d, 5141, keepAside)
	d.blind = errors.New("too many open files")
	c, entities := numbered(t, f, 0, 9)
	defer c.Release()
	_, _, loading := f.Load(background, f.dim, killedPos(0))
	later := f.Freeze(c, entities)
	saving := f.Save(background, []*world.Image{later})
	_, back := f.Return(background, f.dim, 0)
	for _, err := range []error{loading, saving, back} {
		if !errors.Is(err, d.blind) {
			t.Errorf("got %v", err)
		}
	}
	d.blind = nil
	must(t, f.Save(background, []*world.Image{later}))
	want := slices.Clone(numbersAside)
	want[0] = 9
	f.checkNumbers(t, "afterwards", want)
}

// TestClosedWorldWaitsAside: the disk is full when a world is closed, and something else gets its name.
func TestClosedWorldWaitsAside(t *testing.T) {
	f := newFixture(t, 5141, keepAside)
	id := byte(1)
	f.aside.worldID = func(key.Key) ([16]byte, error) { return [16]byte{id}, nil }
	f.saveNumbers(t, numbersBefore)
	files := maps.Clone(f.disk.files)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	kept := maps.Clone(f.disk.files)
	f.Hold(f.dim, false)
	f.disk.fail = 1
	if err := f.comeBack(1); !errors.Is(err, errFull) {
		t.Error(err)
	}
	f.Abandon(f.dim)
	f.disk.fail = 0
	must(t, f.Sync(background, f.dim))
	f.checkNumbers(t, "the same world again", numbersAside)
	must(t, f.comeBack(0))
	f.disk.checkNothingAside(t, "the same world again")

	must(t, f.Sync(background, f.dim))
	f.Abandon(f.dim)
	f.aside.looked.Delete(f.dim.Key)
	clear(f.disk.files)
	maps.Copy(f.disk.files, kept)
	maps.Copy(f.disk.files, files)
	id = 2
	f.checkNumbers(t, "another world", numbersBefore)
}

// TestOrdersEnd: somebody asks for a save while players walk on, so that more and more goes aside.
func TestOrdersEnd(t *testing.T) {
	f := newFixture(t, 5141, keepAside)
	f.saveNumbers(t, numbersBefore)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	for order := uint64(1); order < 3; order++ {
		for calls := 0; ; calls++ {
			more, err := f.Return(background, f.dim, order)
			must(t, err)
			if f.saveNumbers(t, numbersLater); !more {
				break
			}
			if calls > 2 {
				t.Fatal("the order never ends")
			}
		}
	}
	want := slices.Clone(numbersLater)
	f.checkNumbers(t, "held", want)
	again := fixtureOn(t, &logDisk{files: f.disk.inWorld()}, 5141, nil)
	again.checkNumbers(t, "in the files of the world", numbersAside, numbersLater)
}

// TestOnlyTheLastOrderCounts: two saves are under way, and after the last one somebody copies the files.
func TestOnlyTheLastOrderCounts(t *testing.T) {
	f := newFixture(t, 5141, keepAside)
	f.saveNumbers(t, numbersBefore)
	f.Hold(f.dim, true)
	f.saveNumbers(t, numbersAside)
	if more, err := f.Return(background, f.dim, 1); !more || err != nil {
		t.Errorf("%v, %v", more, err)
	}
	must(t, f.comeBack(2))
	before := f.disk.inWorld()
	f.saveNumbers(t, numbersLater)
	must(t, f.comeBack(1))
	if !maps.EqualFunc(f.disk.inWorld(), before, bytes.Equal) {
		t.Error("the files have changed")
	}
	f.checkNumbers(t, "held", numbersLater)
}

// TestDiskFailsWhileChunksComeBack also goes on after the failure as if nothing had happened, and kills that server as well.
func TestDiskFailsWhileChunksComeBack(t *testing.T) {
	for fail := 1; !t.Failed(); fail++ {
		for _, held := range []bool{false, true} {
			f := newFixture(t, 5141, keepAside)
			f.saveNumbers(t, numbersBefore)
			f.Hold(f.dim, true)
			f.saveNumbers(t, numbersAside)
			f.disk.fail = fail
			err := f.comeBack(1)
			f.disk.fail = 0
			when := fmt.Sprintf("failure %d, held %v", fail, held)
			f.checkNumbers(t, when, numbersAside)
			if err != nil && !errors.Is(err, errFull) {
				t.Errorf("%s: %v", when, err)
			}
			want := numbersAside
			if f.Hold(f.dim, held); held {
				want = numbersLater
				f.saveNumbers(t, want)
			}
			again := fixtureOn(t, &logDisk{files: maps.Clone(f.disk.files)}, 5141, keepAside)
			again.checkNumbers(t, "killed after "+when, want)
			must(t, f.comeBack(2))
			f.checkNumbers(t, "after "+when, want)
			next := fixtureOn(t, f.disk, 5141, keepAside) // which deletes what could not be deleted
			must(t, next.comeBack(0))
			next.checkNumbers(t, "a server after "+when, want)
			f.disk.checkNothingAside(t, "a server after "+when)
			if err == nil && held {
				return
			}
		}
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
		must(t, f.comeBack(0))
		f.checkInterest(t, c.name, c.after)
	}
}

// TestFilesAsideOnADisk has a server that was killed, and a copy of its folder, on a real disk.
func TestFilesAsideOnADisk(t *testing.T) {
	for _, copied := range []bool{false, true} {
		dir, want := t.TempDir(), numbersAside
		open := func() *fixture {
			return fixtureOn(t, osDisk{}, 5141, func(o *Options) {
				keepAside(o)
				o.Folder = func(key.Key) string { return filepath.Join(dir, "world") }
				o.Aside = filepath.Join(dir, "aside")
			})
		}
		f := open()
		f.saveNumbers(t, numbersBefore)
		f.Hold(f.dim, true)
		f.saveNumbers(t, numbersAside)
		names, err := filepath.Glob(filepath.Join(dir, "aside", "minecraft+overworld", "*", "r.*.mca"))
		if err != nil || len(names) < 4 {
			t.Errorf("aside is %v, %v", names, err)
		}
		must(t, f.Close())
		if copied {
			to := t.TempDir()
			must(t, os.CopyFS(to, os.DirFS(dir)))
			dir, want = to, numbersBefore
		}
		next := open()
		next.checkNumbers(t, fmt.Sprintf("copied %v", copied), want)
		must(t, next.comeBack(0))
		next.checkNumbers(t, fmt.Sprintf("copied %v, and back", copied), want)
		if _, err := os.Stat(filepath.Join(dir, "aside", "minecraft+overworld")); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("copied %v: the folder is still there, %v", copied, err)
		}
		must(t, next.Close())
	}
}
