package feature

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/worldgen/random"
)

// plants is what the forests of the Nether gave as the fields of their plants up to 26.2.
const plants = `{"type":"nether_forest_vegetation","spread_width":8,"spread_height":4,"state_provider":{"type":"weighted","entries":[
	{"data":{"id":"crimson_roots"},"weight":1},{"data":{"id":"crimson_fungus"},"weight":1}]}}`

// coded are the features of the Nether that were code up to 26.2, with what has to be at the place for them to begin: the block above and the one below.
var coded = []struct{ form, above, below string }{
	{`{"type":"glowstone_blob"}`, "netherrack", ""},
	{`{"type":"glowstone_blob"}`, "basalt", ""},
	{`{"type":"glowstone_blob"}`, "blackstone", ""},
	{`{"type":"basalt_columns","height":{"type":"uniform","min_inclusive":5,"max_inclusive":10},"reach":2}`, "", "netherrack"},
	{`{"type":"basalt_pillar"}`, "stone", ""},
	{plants, "", "crimson_nylium"},
	{`{"type":"twisting_vines","spread_width":8,"spread_height":4,"max_height":8}`, "", "warped_nylium"},
	{`{"type":"weeping_vines"}`, "netherrack", ""},
}

// codedPlace makes ground up to 50, and a layer of a block above or below 8 70 8 that is as wide as all that these features look at.
func codedPlace(t *testing.T, f *Facts, above, below string) *Area {
	a := flatArea(f, 50)
	for name, y := range map[string]int32{above: 71, below: 69} {
		for x := int32(-8); name != "" && x < 24; x++ {
			for z := int32(-8); z < 24; z++ {
				a.Set(x, y, z, parse(t, f, "minecraft:"+name))
			}
		}
	}
	return a
}

func TestCodedBegin(t *testing.T) {
	f, book := realFacts(t), testBook(t)
	for _, c := range coded {
		p, err := book.Feature(json.RawMessage(c.form))
		if err != nil {
			t.Errorf("%s: %v", c.form, err)
			continue
		}
		if !p.Place(codedPlace(t, f, c.above, c.below), random.NewXoroshiro(3), 8, 70, 8) {
			t.Errorf("%s places nothing between %q and %q", c.form, c.above, c.below)
		}
		a, r := codedPlace(t, f, c.above, c.below), random.NewXoroshiro(4)
		if n := testing.AllocsPerRun(5, func() { p.Place(a, r, 8, 70, 8) }); n != 0 {
			t.Errorf("%s takes memory %v times", c.form, n)
		}
		// Without that, or where there is no room, no number is drawn.
		for why, a := range map[string]*Area{"in the air": codedPlace(t, f, "", ""), "in rock": flatArea(f, 80)} {
			r, fresh := random.NewXoroshiro(3), random.NewXoroshiro(3)
			if p.Place(a, r, 8, 70, 8) || r.Long() != fresh.Long() {
				t.Errorf("%s begins %s", c.form, why)
			}
		}
	}
}

// TestCodedFields says no to fields that nobody has measured.
func TestCodedFields(t *testing.T) {
	book := testBook(t)
	for _, form := range []string{
		`{"type":"twisting_vines","spread_width":8,"spread_height":4,"max_height":9}`, `{"type":"twisting_vines","spread_width":7,"spread_height":4,"max_height":8}`,
		`{"type":"nether_forest_vegetation","spread_width":8,"spread_height":3,"state_provider":{"id":"crimson_roots"}}`,
	} {
		if _, err := book.Feature(json.RawMessage(form)); !errors.Is(err, ErrUnsupported) {
			t.Errorf("%s: %v", form, err)
		}
	}
	if _, err := book.Feature(json.RawMessage(`{"type":"weeping_vines","more":1}`)); err == nil {
		t.Error("a field too many is taken")
	}
}

// TestCodedVines looks at each vine: a row of plants without a gap from what it holds on to, with one tip at its end.
func TestCodedVines(t *testing.T) {
	f, book := realFacts(t), testBook(t)
	for _, c := range []struct {
		name, above, below string
		more               string
		step, first, most  int32
	}{
		{"twisting_vines", "", "netherrack", `,"spread_width":8,"spread_height":4,"max_height":8`, 1, 70, 16},
		{"weeping_vines", "nether_wart_block", "", "", -1, 70, 17},
	} {
		p, err := book.Feature(json.RawMessage(`{"type":"` + c.name + `"` + c.more + `}`))
		if err != nil {
			t.Fatal(err)
		}
		body, vines, longest := parse(t, f, "minecraft:"+c.name+"_plant"), 0, int32(0)
		for seed := range int64(20) {
			a := codedPlace(t, f, c.above, c.below)
			p.Place(a, random.NewXoroshiro(seed), 8, 70, 8)
			for x := int32(0); x < 17; x++ {
				for z := int32(0); z < 17; z++ {
					y, n := c.first, int32(1)
					for ; a.Get(x, y, z) == body; y += c.step {
						n++
					}
					tip := a.Get(x, y, z)
					if n == 1 && a.Block(tip) != a.Block(parse(t, f, "minecraft:"+c.name)) {
						continue
					}
					if age := f.Value(tip, "age"); age < "17" || age > "25" || len(age) != 2 || n > c.most {
						t.Fatalf("a vine of %d blocks ends with %v", n, f.Data.States[tip])
					}
					vines++
					longest = max(longest, n)
				}
			}
		}
		if vines < 200 || longest <= 9 {
			t.Errorf("%d of %s, the longest has %d blocks", vines, c.name, longest)
		}
	}
}

func TestCodedPillar(t *testing.T) {
	f, book := realFacts(t), testBook(t)
	p, err := book.Feature(json.RawMessage(`{"type":"basalt_pillar"}`))
	if err != nil {
		t.Fatal(err)
	}
	basalt, a := parse(t, f, "minecraft:basalt[axis=y]"), codedPlace(t, f, "stone", "")
	p.Place(a, random.NewXoroshiro(5), 8, 70, 8)
	for y := int32(50); y <= 70; y++ {
		if a.Get(8, y, 8) != basalt {
			t.Errorf("no basalt at %d", y)
		}
	}
	for d := int32(-3); d <= 3; d++ { // no luck is needed on the two lines through the middle
		if a.Get(8+d, 49, 8) != basalt || a.Get(8, 49, 8+d) != basalt {
			t.Errorf("no heap %d from the middle", d)
		}
	}
}
