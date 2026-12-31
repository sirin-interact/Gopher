package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/klauspost/compress/gzip"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// packAlone packs with a writer that nobody has used.
func packAlone(tb testing.TB, root *nbt.Compound) []byte {
	tb.Helper()
	var b bytes.Buffer
	w := gzip.NewWriter(&b)
	_, err := w.Write(nbt.Encode(nil, "", root))
	must(tb, errors.Join(err, w.Close()))
	return b.Bytes()
}

func randomTree(rng *rand.Rand) *nbt.Compound {
	c := nbt.NewCompound()
	for i := range rng.IntN(60) {
		name := fmt.Sprintf("entry_%d", i)
		switch rng.IntN(5) {
		case 0:
			noise := make([]byte, rng.IntN(1<<rng.IntN(18)))
			for j := range noise {
				noise[j] = byte(rng.Uint32())
			}
			c.Put(name, noise)
		case 1:
			c.Put(name, make([]int64, rng.IntN(1<<rng.IntN(15))))
		case 2:
			c.Put(name, bytes.Repeat([]byte("minecraft:stone "), rng.IntN(5000)))
		case 3:
			c.Put(name, rng.Float64())
		default:
			c.Put(name, fmt.Sprintf("minecraft:thing_%d", rng.IntN(100)))
		}
	}
	return c
}

// TestPackedFilesDependOnNothingBefore packs one file after the other, which use the same writers.
func TestPackedFilesDependOnNothingBefore(t *testing.T) {
	var all sync.WaitGroup
	for worker := range uint64(4) {
		all.Go(func() {
			rng := rand.New(rand.NewPCG(worker, 7))
			for i := range 150 {
				root := randomTree(rng)
				got, err := PackNBT(root)
				if err != nil || !bytes.Equal(got, packAlone(t, root)) {
					t.Errorf("file %d of %d: other bytes than those of a new writer, %v", i, worker, err)
					return
				}
				if back, err := parseNBT(got); err != nil || !nbt.Equal(back, root) {
					t.Errorf("file %d of %d does not come back: %v", i, worker, err)
				}
			}
		})
	}
	all.Wait()
}

func randomNames(rng *rand.Rand, now time.Time) *NameCache {
	c := &NameCache{limit: 1000, now: func() time.Time { return now }}
	for range rng.IntN(20) {
		name := []string{"Alice", "bob_", `<"&\>`, "\u2028é漢", "a\xffb", "\x00\t", ""}[rng.IntN(7)]
		c.entries = append(c.entries, cachedName{[16]byte{byte(rng.IntN(8)), 15: 1}, name, now.Add(time.Duration(rng.IntN(5)-2) * time.Hour)})
	}
	return c
}

func TestNameIsThatOfAll(t *testing.T) {
	if name, ok := (*NameCache)(nil).Name([16]byte{}); ok {
		t.Errorf("a cache that is not there knows %q", name)
	}
	rng := rand.New(rand.NewPCG(1, 2))
	for range 2000 {
		c := randomNames(rng, time.Now())
		for i := range byte(9) {
			id := [16]byte{i, 15: 1}
			want, known := c.All()[id]
			if got, ok := c.Name(id); got != want || ok != known {
				t.Fatalf("player %d is %q, %v and %q, %v in %v", i, got, ok, want, known, c.entries)
			}
		}
	}
}

// TestNameCacheLooksAsBefore compares the file with one of which every key and value was encoded alone.
func TestNameCacheLooksAsBefore(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	name := filepath.Join(t.TempDir(), "usercache.json")
	for range 12 {
		c := randomNames(rng, time.Now().In(time.FixedZone("", rng.IntN(48)*1800-43200)))
		c.name = name
		rows := make([]object, len(c.entries))
		for i, e := range c.entries {
			rows[i] = object{{"name", e.name}, {"uuid", entity.UUID(e.id).String()}, {"expiresOn", e.expires.Format(dateFormat)}}
		}
		want, err := json.Marshal(rows)
		must(t, err)
		must(t, c.write())
		if got, err := os.ReadFile(name); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("the file is %s, %v, before it was %s", got, err, want)
		}
	}
}
