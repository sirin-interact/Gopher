package chunks_test

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/building"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/chunks"
	"github.com/sirin-interact/gopher/internal/domain/worldgen/oracle"
)

// setsOf returns the names of the sets that have one of the structures, or of all of them.
func setsOf(tb testing.TB, only string) (sets []string) {
	tb.Helper()
	files, _ := filepath.Glob(filepath.Join(oracle.Dir(tb), version, "data", "minecraft", "worldgen", "structure_set", "*.json"))
	for _, f := range files {
		raw, err := os.ReadFile(f)
		if err != nil {
			tb.Fatal(err)
		}
		if only == "" || strings.Contains(string(raw), `"minecraft:`+only+`"`) {
			sets = append(sets, "minecraft:"+strings.TrimSuffix(filepath.Base(f), ".json"))
		}
	}
	if only == "pillager_outpost" {
		sets = append(sets, "minecraft:villages")
	}
	return sets
}

// begun is a structure of the game.
type begun struct {
	x, z int32
	id   string
	tag  *nbt.Compound
}

var starts = map[string]func() []begun{}

func init() {
	for _, d := range []string{"overworld", "nether", "end"} {
		starts[d] = sync.OnceValue(func() (l []begun) {
			files, _ := filepath.Glob(filepath.Join(where, "out", version, "s", d+"-*.txt.gz"))
			for _, name := range files {
				for _, line := range lines(name) {
					var b begun
					if _, err := fmt.Sscan(line, &b.x, &b.z, &b.id); err != nil {
						panic(err)
					}
					tag, err := nbt.Parse(strings.SplitN(line, " ", 4)[3])
					if err != nil {
						panic(err)
					}
					b.tag = tag.(*nbt.Compound)
					l = append(l, b)
				}
			}
			return l
		})
	}
}

// text writes a tag with its keys in order, and nothing for a tag that is not there.
func text(v any) string {
	switch v := nbt.Unwrap(v).(type) {
	case nil:
		return "nothing"
	case *nbt.Compound:
		var l []string
		for k, one := range v.All() {
			l = append(l, k+":"+text(one))
		}
		slices.Sort(l)
		return "{" + strings.Join(l, ",") + "}"
	case *nbt.List:
		var l []string
		for _, one := range v.Items {
			l = append(l, text(one))
		}
		return "[" + strings.Join(l, ",") + "]"
	default:
		return nbt.Format(v)
	}
}

// TestStarts compares the pieces of all structures of one kind that begin in some 200000 chunks. The name of a test is the dimension and the
// kind, so that a single kind can be run while it is written.
func TestStarts(t *testing.T) {
	data(t)
	for _, dimension := range []string{"overworld", "nether", "end"} {
		kinds := map[string][]begun{}
		for _, b := range starts[dimension]() {
			id := strings.TrimPrefix(b.id, "minecraft:")
			kinds[id] = append(kinds[id], b)
		}
		for id, all := range kinds {
			t.Run(dimension+"-"+id, func(t *testing.T) {
				t.Parallel()
				o := options(t, dimension, "bare")
				o.Structures = setsOf(t, id)
				compareStarts(t, o, all)
			})
		}
	}
}

// compareStarts looks at every piece of structures that the game began, as it is saved.
func compareStarts(t *testing.T, o chunks.Options, all []begun) {
	t.Helper()
	if len(all) == 0 {
		t.Fatal("the game has nothing to compare with")
	}
	g, err := chunks.New(o)
	if err != nil {
		if !*strict {
			t.Skip(err)
		}
		t.Fatal(err)
	}
	m, err := g.NewMaker()
	if err != nil {
		t.Fatal(err)
	}
	wrong := 0
	for _, want := range all {
		var got *building.Start
		for _, s := range m.Starts(want.x, want.z) {
			if s.ID == want.id {
				got = s
			}
		}
		if got == nil {
			if wrong++; wrong < 4 {
				t.Errorf("chunk %d %d: nothing begins", want.x, want.z)
			}
			continue
		}
		pieces, _ := want.tag.List("Children")
		for i, one := range pieces.Items {
			w := text(one)
			h := "nothing"
			if i < len(got.Pieces) {
				h = text(got.Pieces[i].Save())
			}
			if h != w {
				if wrong++; wrong < 4 {
					t.Errorf("chunk %d %d, piece %d of %d (we have %d):\nwant %s\n got %s", want.x, want.z, i, pieces.Len(), len(got.Pieces), w, h)
				}
				break
			}
		}
		if len(got.Pieces) > pieces.Len() {
			if wrong++; wrong < 4 {
				t.Errorf("chunk %d %d: %d pieces, want %d", want.x, want.z, len(got.Pieces), pieces.Len())
			}
		}
	}
	count(t, func(r *row) { r.Things += wrong })
	tableRow(t, &differences{chunks: len(all)}, 0, "")
	if wrong > 0 {
		t.Errorf("%d of %d are wrong", wrong, len(all))
	}
}
