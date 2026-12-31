package anvil

import (
	"bytes"
	"errors"
	"fmt"
	"maps"
	"math/rand/v2"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

const (
	bedTaken  = `{pos:[I;81,-60,3],type:"minecraft:home",free_tickets:0}`
	bellTaken = `{pos:[I;82,-60,4],type:"minecraft:meeting",free_tickets:30}`
	loomTaken = `{pos:[I;95,70,15],type:"minecraft:shepherd",free_tickets:0}`
	bedFree   = `{pos:[I;84,-60,3],type:"minecraft:home",free_tickets:1}`
)

var village = geom.ChunkPos{X: 5}

func taken(tb testing.TB, exact bool, records string) *nbt.Compound {
	tb.Helper()
	return snbt(tb, fmt.Sprintf(`{Exact:%v,Records:[%s]}`, exact, records))
}

func (f *fixture) saveTaken(tb testing.TB, p geom.ChunkPos, v *nbt.Compound) {
	tb.Helper()
	c := f.dim.NewColumn(p)
	if c.Extra = nbt.NewCompound(); v != nil {
		c.Extra.Put(world.InterestKey, v)
	}
	f.save(tb, c)
}

// checkTaken loads the village. A want of nil is for a chunk of which nobody knows anything.
func (f *fixture) checkTaken(tb testing.TB, when string, want *nbt.Compound) *world.Column {
	tb.Helper()
	c, _ := f.load(tb, village)
	got, known := c.Extra.Compound(world.InterestKey)
	if known != (want != nil) || known && !nbt.Equal(got, want) {
		tb.Errorf("%s: the taken places are %s, want %s", when, nbt.Format(got), nbt.Format(want))
	}
	return c
}

func (f *fixture) checkInterest(tb testing.TB, when, want string) {
	tb.Helper()
	got := f.tree(tb, poiDir, village)
	if want == "" {
		if got != nil {
			tb.Errorf("%s: there still is %s", when, nbt.Format(got))
		}
		return
	}
	if tree := snbt(tb, want); got == nil || !nbt.Equal(got, tree) {
		tb.Errorf("%s: the record is %s, want %s", when, nbt.Format(got), nbt.Format(tree))
	}
}

func TestTakenPlacesOnDisk(t *testing.T) {
	for _, version := range versions {
		record := func(mark, records string) string {
			return fmt.Sprintf(`{DataVersion:%d,%sSections:{%s}}`, version, mark, records)
		}
		old := record("", `"-4":{Valid:1b,Records:[`+bedTaken+`]}`)
		both := `"-4":{Valid:0b,Records:[` + bedTaken + `,` + bellTaken + `]},"4":{Valid:0b,Records:[` + loomTaken + `]}`
		for _, c := range []struct {
			name, before string
			taken        *nbt.Compound
			after        string
		}{
			{"nobody knows", old, nil, record("", `"-4":{Valid:0b,Records:[`+bedTaken+`]}`)},
			{"nobody knows what Gopher wrote", record("Gopher:1,", both), nil, record("", both)},
			{"nobody knows and nothing is there", "", nil, ""},
			{"none", old, taken(t, true, ""), ""},
			{"none and nothing is there", "", taken(t, true, ""), ""},
			{"some", old, taken(t, true, bedTaken+","+loomTaken+","+bellTaken), record("Gopher:1,", both)},
			{"some and nothing is there", "", taken(t, true, bedTaken+","+loomTaken+","+bellTaken), record("Gopher:1,", both)},
			{"doubts", old, taken(t, false, bedTaken+","+bellTaken+","+loomTaken), record("", both)},
			{"without a number", "", taken(t, true, `{pos:[I;81,-60,3],type:"minecraft:home"}`), record("Gopher:1,", `"-4":{Valid:0b,Records:[`+bedTaken+`]}`)},
		} {
			name := fmt.Sprintf("%d, %s", version, c.name)
			f := newFixture(t, version, nil)
			neighbour := geom.ChunkPos{X: 6}
			if c.before != "" {
				f.write(t, poiDir, village, snbt(t, c.before))
				f.write(t, poiDir, neighbour, snbt(t, old))
			}
			f.saveTaken(t, village, c.taken)
			f.checkInterest(t, name, c.after)
			if _, made := f.disk.files[filepath.Join(string(f.dim.Key), poiDir, "r.0.0.mca")]; made != (c.before+c.after != "") {
				t.Errorf("%s: a file for points of interest: %v", name, made)
			}
			if c.before != "" && !nbt.Equal(f.tree(t, poiDir, neighbour), snbt(t, old)) {
				t.Errorf("%s: another chunk was changed", name)
			}
			if f.tree(t, regionDir, village).Has(world.InterestKey) {
				t.Errorf("%s: the taken places are among the blocks", name)
			}
		}
	}
}

func TestTakenPlacesOnTheWay(t *testing.T) {
	const version = 5141
	vanilla := `{DataVersion:5141,Sections:{"-4":{Valid:1b,Records:[{pos:[I;81,-60,3],type:"minecraft:home"},` + bedFree + `]},"4":{Valid:1b,Records:[` + loomTaken + `]}}}`
	all := `{pos:[I;81,-60,3],type:"minecraft:home"},` + bedFree + "," + loomTaken
	ours := `{DataVersion:5141,Gopher:1,Sections:{"-4":{Valid:0b,Records:[` + bedTaken + `]},"4":{Valid:0b,Records:[` + loomTaken + `]}}}`
	t.Run("vanilla to Gopher, to vanilla and back", func(t *testing.T) {
		f := newFixture(t, version, nil)
		f.saveTaken(t, village, nil)
		f.write(t, poiDir, village, snbt(t, vanilla))
		c := f.checkTaken(t, "from vanilla", taken(t, true, all))
		c.Extra.Put(world.InterestKey, taken(t, true, bedTaken+","+loomTaken)) // as the store of places packs it
		f.save(t, c)
		f.checkInterest(t, "to vanilla", ours)
		f.checkTaken(t, "still with Gopher", taken(t, true, bedTaken+","+loomTaken))
		f.write(t, poiDir, village, snbt(t, vanilla)) // it finds the free bed and drops the mark
		f.checkTaken(t, "back", taken(t, true, all))
	})
	t.Run("one section is valid", func(t *testing.T) {
		f := newFixture(t, version, nil)
		f.saveTaken(t, village, nil)
		f.write(t, poiDir, village, snbt(t, `{DataVersion:5141,Sections:{"-4":{Valid:0b,Records:[`+bedTaken+`]},"4":{Valid:1b,Records:[]}}}`))
		f.checkTaken(t, "half valid", taken(t, true, bedTaken))
	})
	t.Run("older Gopher", func(t *testing.T) {
		f := newFixture(t, version, nil)
		f.write(t, poiDir, village, snbt(t, vanilla))
		f.saveTaken(t, village, nil) // all that it did
		c := f.checkTaken(t, "after an older Gopher", taken(t, false, all))
		f.save(t, c)
		c = f.checkTaken(t, "nobody has confirmed", taken(t, false, bedTaken+","+bedFree+","+loomTaken))
		c.Extra.Put(world.InterestKey, taken(t, true, bedTaken))
		f.save(t, c)
		f.checkTaken(t, "confirmed", taken(t, true, bedTaken))
	})
	t.Run("without a record", func(t *testing.T) {
		f := newFixture(t, version, nil)
		f.saveTaken(t, village, nil)
		f.save(t, f.checkTaken(t, "without a file", nil))
		f.write(t, poiDir, geom.ChunkPos{X: 6}, snbt(t, vanilla))
		f.save(t, f.checkTaken(t, "without a record", nil))
		f.checkInterest(t, "saved", "")
	})
	t.Run("older data version", func(t *testing.T) {
		f := newFixture(t, version, func(o *Options) { o.Upgrader = entityUpgrader{} })
		f.saveTaken(t, village, nil)
		blocks := f.tree(t, regionDir, village)
		f.write(t, regionDir, village, blocks.Put("DataVersion", int32(4000)))
		f.write(t, poiDir, village, snbt(t, vanilla).Put("DataVersion", int32(4000)))
		c := f.checkTaken(t, "upgraded", taken(t, true, all))
		if !c.Extra.Has("upgraded") {
			t.Error("the chunk was not upgraded")
		}
		c.Extra.Put(world.InterestKey, taken(t, true, bedTaken+","+loomTaken))
		f.save(t, c)
		f.checkInterest(t, "saved", ours)
	})
}

func TestCrashNeverLeavesOutdatedTickets(t *testing.T) {
	const newer = 5
	vanilla := `{DataVersion:5141,Sections:{"-4":{Valid:1b,Records:[` + bedTaken + `]}}}`
	for _, c := range []struct {
		name         string
		before, then *nbt.Compound
	}{
		{"changed", taken(t, true, bedTaken), taken(t, true, bellTaken+","+loomTaken)},
		{"all free", taken(t, true, bedTaken), taken(t, true, "")},
		{"first", taken(t, true, ""), taken(t, true, bedTaken)},
		{"from vanilla", nil, taken(t, true, bellTaken)},
		{"from vanilla, all free", nil, taken(t, true, "")},
	} {
		for _, durable := range []bool{false, true} {
			name := fmt.Sprintf("%s, durable %v", c.name, durable)
			f := newFixture(t, 5141, func(o *Options) { o.Durable = durable })
			f.saveTaken(t, village, c.before)
			if c.before == nil {
				f.write(t, poiDir, village, snbt(t, vanilla))
			}
			old := f.tree(t, poiDir, village)
			files, start := maps.Clone(f.disk.files), len(f.disk.log)
			column := f.dim.NewColumn(village)
			column.Set(0, 0, 0, newer)
			column.Extra = nbt.NewCompound().Put(world.InterestKey, c.then)
			f.save(t, column)
			next := f.tree(t, poiDir, village)
			if nbt.Equal(old, next) {
				t.Fatalf("%s: nothing changed", name)
			}
			both := false
			for i, change := range f.disk.log[start:] {
				change.apply(files)
				after := fixtureOn(t, &logDisk{files: maps.Clone(files)}, 5141, nil)
				column, _ := after.load(t, village)
				got := after.tree(t, poiDir, village)
				isOld, isNew := nbt.Equal(got, old), nbt.Equal(got, next)
				if !isOld && !isNew {
					t.Errorf("%s: after write %d the record is %s", name, i, nbt.Format(got))
				}
				if column.Get(0, 0, 0) == newer && !isNew {
					t.Errorf("%s: after write %d the blocks are newer than the tickets", name, i)
				}
				both = both || column.Get(0, 0, 0) != newer && isNew
			}
			if !both {
				t.Errorf("%s: the tickets were not written first", name)
			}
		}
	}
}

func TestDamagedPointsOfInterest(t *testing.T) {
	good := `{DataVersion:5141,Gopher:1,Sections:{"-4":{Valid:0b,Records:[` + bedTaken + `]}}}`
	whole := nbt.Encode(nil, "", snbt(t, good))
	packed := func(raw []byte) []byte { return Deflate.compress(make([]byte, recordHead), raw) }
	for name, data := range map[string][]byte{
		"noise":       bytes.Repeat([]byte("garbage"), 50),
		"nothing":     make([]byte, recordHead),
		"cut stream":  packed(whole)[:40],
		"cut content": packed(whole[:len(whole)/2]),
		"a list":      packed([]byte{byte(nbt.ListKind), 0, 0, 0, 0, 0, 0, 0}),
	} {
		f := newFixture(t, 5141, nil)
		f.save(t, sampleColumn(t, f, village), snbt(t, `{id:"minecraft:pig"}`))
		f.writeRaw(t, poiDir, village, Deflate, data)
		c, entities := f.load(t, village)
		if c.Status != world.Full || len(entities) != 1 || c.Extra.Has(world.InterestKey) {
			t.Fatalf("%s: status %v, %d entities, other data %s", name, c.Status, len(entities), nbt.Format(c.Extra))
		}
		compareColumns(t, name, sampleColumn(t, f, village), c)
		f.save(t, c)
		c.Extra.Put(world.InterestKey, taken(t, true, bedTaken))
		f.save(t, c)
		f.checkInterest(t, name+", saved with tickets", good)
		f.writeRaw(t, poiDir, village, Deflate, data)
		f.saveTaken(t, village, taken(t, true, ""))
		if r, done, err := f.files.use(f.region(f.dim.Key, poiDir, village), false); err != nil || r.has(indexOf(village)) {
			t.Errorf("%s: the damage outlived a chunk without tickets: %v", name, err)
		} else {
			done()
		}
	}
	for text, want := range map[string]*nbt.Compound{
		`{}`:                                  taken(t, false, ""),
		`{Sections:3}`:                        taken(t, false, ""),
		`{Sections:[{Valid:1b}],Gopher:"no"}`: taken(t, false, ""),
		`{Sections:{"0":3b,"1":{Valid:1b},"2":{Records:7},"3":{Records:[1,2]},"-4":{Valid:"x",Records:[` + bedTaken + `]}}}`: taken(t, true, bedTaken),
		`{Sections:{"-4":{Records:[{},{pos:[I;81,-60]},{pos:[81,-60,3],type:"a"},{pos:[I;81,-60,3]},{pos:[I;81,-60,3],type:4},{pos:[I;1,-60,3],type:"minecraft:home"},` +
			loomTaken + `]}}}`: taken(t, false, loomTaken),
	} {
		f := newFixture(t, 5141, nil)
		f.saveTaken(t, village, nil)
		f.write(t, poiDir, village, snbt(t, text))
		f.checkTaken(t, text, want)
	}
}

func TestTakenPlacesAreFrozen(t *testing.T) {
	f := newFixture(t, 5141, nil)
	c := f.dim.NewColumn(village)
	now := taken(t, true, bedTaken+","+loomTaken)
	c.Extra = nbt.NewCompound().Put(world.InterestKey, now)
	im := f.Freeze(c, nil)
	var wg sync.WaitGroup
	wg.Go(func() { must(t, f.Save(background, []*world.Image{im})) })
	records, _ := now.List("Records")
	records.Items[0].(*nbt.Compound).Put("free_tickets", int32(1))
	records.Items = records.Items[:1]
	now.PutBool("Exact", false)
	c.Extra.Delete(world.InterestKey)
	wg.Wait()
	want := taken(t, true, bedTaken+","+loomTaken)
	f.checkTaken(t, "saved", want)
	f.checkInterest(t, "saved", `{DataVersion:5141,Gopher:1,Sections:{"-4":{Valid:0b,Records:[`+bedTaken+`]},"4":{Valid:0b,Records:[`+loomTaken+`]}}}`)

	c.Extra.Put(world.InterestKey, taken(t, true, bellTaken))
	newer := f.Freeze(c, nil)
	f.checkTaken(t, "not saved yet", taken(t, true, bellTaken))
	c.Extra.Put(world.InterestKey, taken(t, true, ""))
	newest := f.Freeze(c, nil)
	f.checkTaken(t, "all free, not saved yet", taken(t, true, ""))
	must(t, f.Save(background, []*world.Image{newest}))
	must(t, f.Save(background, []*world.Image{newer}))
	f.checkInterest(t, "an older image came later", "")
}

// TestBackToAnOlderGopher has the first versions, which know nothing about the records and leave them and all marks as they are.
func TestBackToAnOlderGopher(t *testing.T) {
	f := newFixture(t, 5141, nil)
	c := f.dim.NewColumn(village)
	c.Extra = nbt.NewCompound().Put("LastUpdate", int64(700)).Put(world.InterestKey, taken(t, true, bedTaken))
	f.save(t, c)
	f.checkTaken(t, "still with this one", taken(t, true, bedTaken))
	f.write(t, regionDir, village, f.tree(t, regionDir, village).Put("LastUpdate", int64(900)))
	c = f.checkTaken(t, "saved by an older one", taken(t, false, bedTaken))
	f.save(t, c)
	f.checkTaken(t, "nobody has confirmed", taken(t, false, bedTaken))
	c.Extra.Put(world.InterestKey, taken(t, true, bedTaken))
	f.save(t, c)
	f.checkTaken(t, "confirmed", taken(t, true, bedTaken))
	c.Extra.Put(world.InterestKey, taken(t, true, ""))
	f.save(t, c)
	if f.tree(t, regionDir, village).Has(keyCounted) {
		t.Error("a chunk without taken places has the mark")
	}
}

func TestSamePlacesAreWrittenOnce(t *testing.T) {
	f := newFixture(t, 5141, func(o *Options) { o.Durable = true })
	c := f.dim.NewColumn(village)
	writes := func() (n int) {
		for _, x := range f.disk.log {
			if strings.Contains(x.name, poiDir) {
				n++
			}
		}
		return n
	}
	for i, records := range []string{bedTaken, bellTaken, bedTaken} {
		c.Extra = nbt.NewCompound().Put(world.InterestKey, taken(t, true, records))
		f.save(t, c)
		before := writes()
		for range 3 {
			f.save(t, c)
		}
		if n := writes() - before; n != 0 || before <= i {
			t.Errorf("%d writes before and %d after the first save of %s", before, n, records)
		}
		f.checkTaken(t, "saved again", taken(t, true, records))
	}
}

// saveInterestBefore is how records were saved when each was compressed before anybody looked whether the file has the same.
func (s *Store) saveInterestBefore(tb testing.TB, k regionKey, images []*world.Image) {
	tb.Helper()
	b := new(buffers)
	r, done, err := s.files.use(k, true)
	must(tb, err)
	defer done()
	var records []record
	for _, im := range images {
		c, i := s.pack(im, b), indexOf(im.Pos)
		var interest []byte
		if c.places != nil {
			interest = s.record(c.places, b)
		}
		if interest == nil && !r.has(i) {
			continue
		}
		raw, err := s.read(k, im.Pos, b)
		must(tb, err)
		if c.known {
			if c.places == nil || !bytes.Equal(raw, c.places) {
				records = append(records, record{index: i, kind: byte(s.compress), data: interest})
			}
			continue
		}
		if _, poi, err := nbt.Decode(raw); err == nil && distrust(poi) {
			records = append(records, record{index: i, kind: byte(s.compress), data: s.record(nbt.Encode(nil, "", poi), b)})
		}
	}
	must(tb, r.put(records))
}

// TestPlacesOnDiskAreTheSameAsBefore saves chunks of a region with places that come, stay, change and go.
func TestPlacesOnDiskAreTheSameAsBefore(t *testing.T) {
	for _, how := range []Compression{Deflate, LZ4, None} {
		now := newFixture(t, 5141, func(o *Options) { o.Compression = how })
		before := newFixture(t, 5141, func(o *Options) { o.Compression = how })
		rng := rand.New(rand.NewPCG(uint64(how), 1))
		var columns []*world.Column
		for x := range int32(12) {
			c := now.dim.NewColumn(geom.ChunkPos{X: x, Z: x * 5 % 7})
			c.Extra = nbt.NewCompound()
			columns = append(columns, c)
		}
		written := 0
		for round := range 400 {
			var images, same []*world.Image
			for _, i := range rng.Perm(len(columns))[:1+rng.IntN(4)] {
				c := columns[i]
				switch n := rng.IntN(8); {
				case n == 0:
					c.Extra.Delete(world.InterestKey)
				case n == 1:
					c.Extra.Put(world.InterestKey, taken(t, true, ""))
				case n < 5:
					var list []string
					for range 1 + rng.IntN(40) {
						list = append(list, fmt.Sprintf(`{pos:[I;%d,%d,%d],type:"minecraft:home",free_tickets:%d}`,
							c.Pos.X<<4+rng.Int32N(16), rng.Int32N(200)-60, c.Pos.Z<<4+rng.Int32N(16), rng.IntN(2)))
					}
					c.Extra.Put(world.InterestKey, taken(t, rng.IntN(2) == 0, strings.Join(list, ",")))
				}
				images, same = append(images, now.Freeze(c, nil)), append(same, before.Freeze(c, nil))
			}
			must(t, now.saveRegion(now.region(now.dim.Key, regionDir, images[0].Pos), images))
			k := before.region(before.dim.Key, poiDir, images[0].Pos)
			before.saveInterestBefore(t, k, same)
			name := (&region{dir: k.dir, x: k.x, z: k.z}).name()
			got, want := bytes.Clone(now.disk.files[name]), bytes.Clone(before.disk.files[name])
			if written += len(want); len(want) > 0 {
				clear(want[sector : tables*sector]) // when each chunk was saved
			}
			if len(got) > 0 {
				clear(got[sector : tables*sector])
			}
			if !bytes.Equal(got, want) {
				t.Fatalf("compression %d, round %d: the file has %d bytes, before it had %d, or others", how, round, len(got), len(want))
			}
		}
		if written == 0 {
			t.Error("nothing was written")
		}
	}
}

// busyDisk does not open some files.
type busyDisk struct {
	*logDisk
	busy string
}

var errBusy = errors.New("too many open files")

func (d *busyDisk) open(name string, create bool) (file, int64, error) {
	if d.busy != "" && strings.Contains(name, d.busy) {
		return nil, 0, errBusy
	}
	return d.logDisk.open(name, create)
}

// TestPlacesOnABusyDisk must not take a file that does not open for a moment for one without records, or the next save would delete them.
func TestPlacesOnABusyDisk(t *testing.T) {
	f := newFixture(t, 5141, nil)
	f.saveTaken(t, village, taken(t, true, bedTaken))
	d := &busyDisk{f.disk, poiDir}
	f = fixtureOn(t, d, 5141, nil)
	if c, _, err := f.Load(background, f.dim, village); c != nil || !errors.Is(err, errBusy) {
		t.Errorf("the chunk is loaded: %v, error: %v", c != nil, err)
	}
	d.busy = ""
	f.checkTaken(t, "a moment later", taken(t, true, bedTaken))
}
