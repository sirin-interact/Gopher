package command

import (
	"math"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestJavaNumbers(t *testing.T) {
	for v, want := range map[float64]string{
		0: "0.0", 1: "1.0", -2.5: "-2.5", 0.001: "0.001", 0.0001: "1.0E-4", 9999999: "9999999.0", 1e7: "1.0E7", 5.9999968e7: "5.9999968E7", -1.25e-10: "-1.25E-10",
		math.Inf(1): "Infinity", math.Inf(-1): "-Infinity",
	} {
		equal(t, "number", nbt.Decimal(v, 64), want)
	}
	equal(t, "no number", nbt.Decimal(math.NaN(), 64), "NaN")
	equal(t, "single precision", plainArg(float32(0.1)), "0.1")
	equal(t, "double precision", plainArg(float64(float32(0.1))), "0.10000000149011612")
}

func TestPlain(t *testing.T) {
	l, err := ParseLang([]byte(`{"old.name":"%s made %s","swap":"%2$s before %1$s","percent":"100%% %d of %s","gone":"x","same":"text"}`),
		[]byte(`{"removed":["gone"],"renamed":{"old.name":"new.name","never":"there"}}`))
	if err != nil {
		t.Fatal(err)
	}
	for snbt, want := range map[string]string{
		`"plain"`: "plain", `{text:"a",extra:["b","c"]}`: "abc", `{text:"a",extra:[{text:"b",extra:[{text:"c"}]}]}`: "abc",
		`{translate:"new.name",with:["A","B"]}`: "A made B", `{translate:"new.name",with:["A"]}`: "A made ", `{translate:"new.name"}`: " made ",
		`{translate:"swap",with:[{text:"1"},{translate:"same"}]}`: "text before 1", `{translate:"percent",with:[5]}`: "100% %d of 5",
		`{translate:"old.name"}`: "old.name", `{translate:"gone"}`: "gone", `{translate:"none",fallback:"%s!",with:["a"]}`: "a!",
		`{translate:"new.name",with:[1.5d,2L]}`: "1.5 made 2", `{text:"",extra:[{"":"x"},{"":3}]}`: "x3",
		`{player:"Bob"}`: "[Bob head]", `{player:{name:"Bob"}}`: "[Bob head]", `{player:{}}`: "[unknown player head]",
		`{player:"Bob",sprite:"block/stone"}`: "[block/stone]", `{sprite:"item/apple",atlas:"minecraft:items"}`: "[item/apple@items]",
		`{player:"Bob",fallback:{text:"a face"}}`: "a face", `{fallback:"alone"}`: "",
		`{keybind:"key.jump"}`: "key.jump", `{selector:"@a"}`: "@a", `{nbt:"Items",entity:"@s"}`: "", `{score:{name:"Bob",objective:"x"}}`: "", `{}`: "",
		`{translate:"%5$s%99999999999999999999$s%",fallback:"%5$s%99999999999999999999$s%",with:["a"]}`: "%",
	} {
		equal(t, snbt, l.Plain(text.Text{Value: tag(t, snbt)}), want)
	}
	for _, broken := range [][2]string{{"", "{}"}, {"[]", "{}"}, {"{}", "x"}} {
		if _, err := ParseLang([]byte(broken[0]), []byte(broken[1])); err == nil {
			t.Errorf("no error for %q", broken)
		}
	}
}

// A few bytes can stand for a text without end, or for endless work without any text.
func TestPlainIsLimited(t *testing.T) {
	long := strings.Repeat("x", 1000)
	for _, leaf := range []string{long, ""} {
		v := literal(leaf)
		for range 200 {
			v = nbt.NewCompound().Put("translate", "none").Put("fallback", "%1$s%1$s").Put("with", nbt.NewList(nbt.CompoundKind, v))
		}
		if n := len(new(Lang).Plain(text.Text{Value: v})); n > maxPlain+len(long) {
			t.Errorf("%d bytes", n)
		}
	}
}

func TestTranslate(t *testing.T) {
	equal(t, "strings", nbt.Format(Translate("k", "a", 5, true).Value), `{translate:"k",with:["a","5","true"]}`)
	equal(t, "mixed", nbt.Format(Translate("k", "a", Translate("b")).Value), `{translate:"k",with:[{text:"a"},{translate:"b"}]}`)
	parts := Join(text.Plain("a"), text.Text{Value: nbt.NewList(nbt.String, "b", "c")})
	equal(t, "joined", new(Lang).Plain(parts), "abc")
	equal(t, "join of strings", nbt.Format(Join(text.Plain("a")).Value), `{text:"",extra:[{text:"a"}]}`)
	equal(t, "description", DescriptionKey("block", "mod:big/lamp"), "block.mod.big.lamp")
	if long := strings.Repeat("%", 10); new(Lang).Plain(Translate(long)) != strings.Repeat("%", 5) {
		t.Error("escaped percent signs")
	}
}

func TestCoded(t *testing.T) {
	l := &Lang{messages: map[string]string{"greet": "Hi %s!"}}
	red := func(value string) *nbt.Compound { return nbt.NewCompound().Put("text", value).Put("color", "red") }
	for want, v := range map[string]any{
		"plain":                      "plain",
		"§cred§r":                    red("red"),
		"§e§lHi §r§c§lAlex§r§e§l!§r": nbt.NewCompound().Put("translate", "greet").Put("color", "yellow").Put("bold", int8(1)).Put("with", nbt.NewList(nbt.CompoundKind, red("Alex"))),
		"§x§1§2§a§b§c§dhex§r":        nbt.NewCompound().Put("text", "hex").Put("color", "#12abcd"),
		"§cone§rtwo":                 nbt.NewCompound().Put("text", "").Put("extra", nbt.NewList(nbt.CompoundKind, red("one"), nbt.NewCompound().Put("text", "two"))),
	} {
		if got := l.Coded(text.Text{Value: v}); got != want {
			t.Errorf("got %q, want %q", got, want)
		}
	}
}
