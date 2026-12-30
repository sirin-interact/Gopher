package item_test

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func value(t *testing.T, s string) any {
	t.Helper()
	v, err := nbt.Parse(s)
	if err != nil {
		t.Fatal(s, err)
	}
	return v
}

// What the official servers answer to data get after a command gave the name.
func TestSavedTexts(t *testing.T) {
	c := testCatalog(t)
	for in, want := range map[string]string{
		`"x"`: `"x"`, `{text:"x"}`: `"x"`, `["x"]`: `"x"`, `[["x"]]`: `"x"`, `{type:"text",text:"x",foo:1}`: `"x"`, `{text:"x",with:[]}`: `"x"`, `{text:"x",translate:"y"}`: `"x"`,
		`["x","y"]`: `{text:"x",extra:["y"]}`, `[["x"],"y"]`: `{text:"x",extra:["y"]}`, `{text:"x",extra:[{text:"y"}]}`: `{text:"x",extra:["y"]}`,
		`[{text:"x",extra:["a"],color:"red"},"y",["z","w"]]`: `{text:"x",color:"red",extra:[{"":"a"},{"":"y"},{text:"z",extra:["w"]}]}`,
		`{type:"translatable",text:"x",translate:"y"}`:       `{translate:"y"}`, `{translate:"x",text:5}`: `{translate:"x"}`, `{translate:"x",with:[]}`: `{translate:"x"}`,
		`{translate:"a",with:[5,{text:"c"},["p","q"]]}`: `{translate:"a",with:[{"":5},{"":"c"},{text:"p",extra:["q"]}]}`,
		`{text:"x",color:"#ff5555"}`:                    `{text:"x",color:"#FF5555"}`, `{text:"x",color:"#fff"}`: `{text:"x",color:"#000FFF"}`,
		`{text:"x",hover_event:{action:"show_text",value:["a","b"]}}`: `{text:"x",hover_event:{action:"show_text",value:{text:"a",extra:["b"]}}}`,
		`{text:"x",insertion:"a",obfuscated:1,font:"a"}`:              `{text:"x",insertion:"a",obfuscated:1b,font:"minecraft:a"}`,
		`{selector:"@a",foo:1}`:                                       `{selector:"@a",foo:1}`, // kept as it is
	} {
		p, err := c.DecodePatch(nbt.NewCompound().Put("custom_name", value(t, in)))
		if err != nil {
			t.Fatal(in, err)
		}
		if got := p.Set[0].Data; !nbt.Equal(got, value(t, want)) {
			t.Errorf("%s is saved as %s, want %s", in, nbt.Format(got), want)
		}
	}
	for _, bad := range []string{
		`5`, `[]`, `[5,"x"]`, `["x",5]`, `[I;1]`, `{foo:1}`, `{color:"red"}`, `{type:"nothing",text:"x"}`, `{text:5}`, `{text:"x",extra:[]}`, `{text:"x",extra:"y"}`, `{text:"x",extra:[1]}`,
		`[{text:"x",extra:[]},"y"]`, `{text:"x",color:"Red"}`, `{text:"x",color:"#"}`, `{text:"x",color:"#1000000"}`, `{text:"x",bold:"x"}`, `{translate:"x",with:[{a:1}]}`,
	} {
		if v, ok := item.Text(value(t, bad)); ok || item.Foreign(value(t, bad)) {
			t.Errorf("%s is the text %s", bad, nbt.Format(v))
		}
	}
	for _, foreign := range []string{`{selector:"@a"}`, `["x",{score:{name:"a",objective:"b"}}]`, `{translate:"x",with:[{nbt:"a",storage:"b"}]}`, `{text:"x",hover_event:{action:"show_item",id:"stone"}}`} {
		if _, ok := item.Text(value(t, foreign)); ok || !item.Foreign(value(t, foreign)) {
			t.Errorf("%s has a shape", foreign)
		}
	}
}

func TestAlike(t *testing.T) {
	for _, x := range []struct {
		kind string
		a, b string
		want bool
	}{
		{"custom_name", `{text:"x",color:"red"}`, `{text:"x",color:"#FF5555"}`, true}, {"custom_name", `{text:"x",color:"red"}`, `{text:"x",color:"#FF5556"}`, false},
		{"lore", `["a",{text:"x",extra:[{text:"y",color:"white"}]}]`, `["a",{text:"x",extra:[{text:"y",color:"#FFFFFF"}]}]`, true},
		{"custom_name", `{text:"x",bold:0b}`, `"x"`, false}, {"custom_data", `{color:"red"}`, `{color:"#FF5555"}`, false}, {"custom_data", `{a:1}`, `{a:1}`, true}, {"custom_data", `{a:1}`, `{a:1b}`, false},
	} {
		if got := item.Alike(key.MC(x.kind), value(t, x.a), value(t, x.b)); got != x.want {
			t.Errorf("%s: %s and %s alike: %v", x.kind, x.a, x.b, got)
		}
	}
}
