package anvil

import (
	"bytes"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// FuzzLoad has records of any content for the blocks, the beings and the places of interest of a chunk. Whatever can be loaded can be saved and
// comes back the same, and what cannot be loaded can be replaced.
func FuzzLoad(f *testing.F) {
	x := newFixture(f, 5141, nil)
	column := sampleColumn(f, x, village)
	x.saveTaken(f, village, taken(f, true, bedTaken))
	x.save(f, column, snbt(f, `{id:"minecraft:pig",Pos:[81.0d,2.0d,3.0d],Passengers:[{id:"minecraft:cow"}]}`))
	raw := func(folder string) []byte { return nbt.Encode(nil, "", x.tree(f, folder, village)) }
	whole, beings, places := raw(regionDir), raw(entityDir), raw(poiDir)
	f.Add(whole, beings, places)
	f.Add(whole, beings[:len(beings)/2], []byte{10, 0, 0, 0})
	f.Add(whole[:len(whole)/2], beings, []byte{})
	arena, err := sharedArena()
	must(f, err)
	f.Fuzz(func(t *testing.T, blocks, beings, places []byte) {
		x := newFixture(t, 5141, nil)
		for folder, content := range map[string][]byte{regionDir: blocks, entityDir: beings, poiDir: places} {
			x.writeRaw(t, folder, village, None, append(make([]byte, recordHead), content...))
		}
		c, list, err := x.Load(background, x.dim, village)
		if err != nil || c == nil {
			t.Fatalf("a chunk that is there was not found: %v", err)
		}
		if c.Status != world.Full {
			c, list = sampleColumn(t, x, village), nil // as when it is generated anew
		}
		must(t, x.Save(background, []*world.Image{x.Freeze(c, list)}))
		written := x.tree(t, regionDir, village)
		again, beingsAgain, err := x.Load(background, x.dim, village)
		if err != nil || again == nil {
			t.Fatalf("cannot be loaded again: %v", err)
		}
		if len(beingsAgain) != len(list) {
			t.Errorf("%d beings became %d", len(list), len(beingsAgain))
		}
		must(t, x.Save(background, []*world.Image{x.Freeze(again, beingsAgain)}))
		if now := x.tree(t, regionDir, village); !bytes.Equal(nbt.Encode(nil, "", now), nbt.Encode(nil, "", written)) {
			t.Errorf("%.2000s became %.2000s", nbt.Format(written), nbt.Format(now))
		}
		must(t, x.Close())
		c.Release()
		again.Release()
		arena.Reclaim()
	})
}

// FuzzUnpack reads records that say they are something else, or are much larger than they look.
func FuzzUnpack(f *testing.F) {
	content := nbt.Encode(nil, "", nbt.NewCompound().Put("a", make([]byte, 3000)))
	for _, c := range []Compression{Deflate, None, LZ4} {
		f.Add(byte(c), c.compress(nil, content))
	}
	f.Add(byte(LZ4)|external, Deflate.compress(nil, content))
	f.Fuzz(func(t *testing.T, kind byte, payload []byte) {
		var buf, raw []byte
		var err error
		// Deflate makes up to 1032 bytes out of one, and a buffer that doubles takes four times of what it holds.
		if taken := memtest.Taken(func() { raw, err = unpackChunk(kind, payload, &buf) }); taken > 1<<20+20*uint64(max(len(raw), len(buf)))+5000*uint64(len(payload)) {
			t.Errorf("%d bytes for %d out of %d", taken, len(raw), len(payload))
		}
		if err != nil {
			return
		}
		for _, c := range []Compression{Deflate, None, LZ4} {
			var buf []byte
			if again, err := unpackChunk(byte(c), c.compress(nil, raw), &buf); err != nil || !bytes.Equal(again, raw) {
				t.Errorf("compression %d: %v", c, err)
			}
		}
	})
}

// FuzzInterest reads places of interest and writes them in the form of the game.
func FuzzInterest(f *testing.F) {
	x := newFixture(f, 5141, nil)
	f.Add(`{DataVersion:5141,Gopher:1,Sections:{"-4":{Valid:1b,Records:[`+bedTaken+`]}}}`, `{a:5L}`)
	f.Add(`{Sections:{"0":3b,"2":{Records:7},"-4":{Valid:"x",Records:[{pos:[I;81,-60,3],type:"b",free_tickets:9d}]}}}`, `{}`)
	f.Fuzz(func(t *testing.T, places, chunk string) {
		p, _ := nbt.Parse(places)
		c, _ := nbt.Parse(chunk)
		poi, ok := p.(*nbt.Compound)
		about, also := c.(*nbt.Compound)
		if !ok || !also {
			return
		}
		first := readInterest(poi, about, geom.ChunkPos{X: 5})
		written := x.dialect.interest(first)
		if written == nil {
			return
		}
		again := x.dialect.interest(readInterest(written, about, geom.ChunkPos{X: 5}))
		a, _ := written.Compound("Sections")
		b, _ := again.Compound("Sections")
		if nbt.Sorted(a) != nbt.Sorted(b) {
			t.Errorf("%s became %s", nbt.Format(a), nbt.Format(b))
		}
		distrust(poi)
		if distrust(poi) {
			t.Error("trusted again")
		}
	})
}
