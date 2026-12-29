package cmds

import (
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func shown(t text.Text) []any {
	parts, _ := t.Value.(*nbt.Compound).List("extra")
	return parts.Items
}

func TestShow(t *testing.T) {
	for data, want := range map[string]string{
		`{}`: `{}`, `{a:1}`: `{a: 1}`, `{a:[1,"b",{c:[]}]}`: `{a: [1, "b", {c: []}]}`, `{"a b":"c\"d\\"}`: `{"a b": "c\"d\\"}`, `{"":1}`: `{"": 1}`, `{a.b:1,c-d:2}`: `{a.b: 1, c-d: 2}`,
		`{a:1b,b:2s,c:3L,d:4f,e:5d,f:0.0001,g:1e10,h:-1.5f}`: `{a: 1b, b: 2s, c: 3L, d: 4.0f, e: 5.0d, f: 1.0E-4d, g: 1.0E10d, h: -1.5f}`,
		`{a:[B;1b,-2b],b:[I;1,2],c:[L;3L],d:[I;]}`:           `{a: [B; 1b, -2b], b: [I; 1, 2], c: [L; 3L], d: [I; ]}`,
	} {
		equal(t, data, lang.Plain(show(compound(data))), want)
		equal(t, data+" in a failure", excerpt(&Source{}, compound(data)), strings.NewReplacer(": ", ":", ", ", ",", "; ", ";").Replace(want))
	}
	equal(t, "for nobody", excerpt(&Source{mute: true}, int8(1))+excerpt(&Source{forked: true}, int8(1)), "")

	var got []string
	for _, p := range shown(show(compound(`{a:"b",c:[1s]}`))) {
		s, _ := p.(*nbt.Compound).String("text")
		color, _ := p.(*nbt.Compound).String("color")
		got = append(got, color+" "+s)
	}
	same(t, "colours", got, " {", "aqua a", " : \"", "green b", " \", ", "aqua c", " : [", "gold 1", "red s", " ]}")
}

// However large the data is, a client can read what is shown of it.
func TestShowLimits(t *testing.T) {
	deep := any("x")
	for range command.Deepest {
		deep = nbt.NewList(nbt.ListKind, deep)
	}
	many := &nbt.List{Kind: nbt.Int}
	empty := &nbt.List{Kind: nbt.CompoundKind}
	for range 100_000 {
		many.Items, empty.Items = append(many.Items, int32(1)), append(empty.Items, nbt.NewCompound())
	}
	for name, v := range map[string]any{
		"depth": deep, "numbers": many, "empty": empty, "array": make([]int64, 1<<20), "text": strings.Repeat("\U0001F600", 1<<14), "quotes": strings.Repeat(`"`, 1<<16-1),
		"key": nbt.NewCompound().Put(strings.Repeat("é", 1<<15-1), int8(1)), "broken": strings.Repeat("\x80", 1<<16-1),
	} {
		view := show(v)
		plain, parts := lang.Plain(view), shown(view)
		if !strings.Contains(plain, "...") {
			t.Errorf("%s: nothing tells that there is more", name)
		}
		if len(plain) > shownBytes+100 || len(parts) > shownParts+1 {
			t.Errorf("%s: %d bytes in %d parts", name, len(plain), len(parts))
		}
		if !command.Storable(view.Value) {
			t.Errorf("%s: a part is too long", name)
		}
		if name != "broken" && strings.ToValidUTF8(plain, "") != plain {
			t.Errorf("%s: half a character", name)
		}
	}
	exact := strings.Repeat("x", shownBytes-2)
	equal(t, "a text that just fits", lang.Plain(show(exact)), `"`+exact+`"`)
}
