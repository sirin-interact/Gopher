package codec

import (
	"bytes"
	"encoding/hex"
	"reflect"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// readParser is the inverse of commandForm.argument for every type except pattern.
func readParser(t *testing.T, c *Codec, r *wire.Reader) out.Parser {
	t.Helper()
	p := out.Parser{Type: c.data.Reg[argumentTypes].Keys[r.VarInt()]}
	older := c.data.Version.Protocol < 779
	if name, ok := strings.CutPrefix(string(p.Type), "brigadier:"); ok {
		if name == "string" {
			name = [...]string{"word", "quoted_string", "greedy_string"}[r.VarInt()]
		}
		p.Type = key.MC(name)
	}
	number := func(read func() float64) {
		flags := r.U8()
		if flags&1 != 0 {
			p.Min = ptr(read())
		}
		if flags&2 != 0 {
			p.Max = ptr(read())
		}
	}
	switch p.Type {
	case "minecraft:color":
		p.Type = "minecraft:team_color"
	case "minecraft:time":
		if older {
			p.Min = ptr(float64(r.I32()))
		} else {
			number(func() float64 { return float64(r.I32()) })
		}
	case "minecraft:integer":
		number(func() float64 { return float64(r.I32()) })
	case "minecraft:long":
		number(func() float64 { return float64(r.I64()) })
	case "minecraft:float":
		number(func() float64 { return float64(r.F32()) })
	case "minecraft:double":
		number(r.F64)
	case "minecraft:entity", "minecraft:score_holder":
		p.Flags = r.U8()
	case "minecraft:resource", "minecraft:resource_or_tag", "minecraft:resource_selector", "minecraft:resource_key", "minecraft:resource_or_tag_key":
		p.Registry = key.Key(r.Identifier())
	case "minecraft:vec2", "minecraft:vec3":
		if !older {
			p.Flags = r.U8()
		}
	case "minecraft:context_float_provider", "minecraft:context_int_provider", "minecraft:loot_modifier",
		"minecraft:loot_predicate", "minecraft:loot_table", "minecraft:slot_source":
		if !older {
			p.Registry = c.data.Reg[contextKeySets].Keys[r.VarInt()]
		}
	}
	return p
}

func TestGoldenArgumentTypes(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		tree, _ := NewTable().out.at(r.protocol)
		seen := map[key.Key]bool{}
		for _, v := range vectors(t, r, "core/argument_types.json") {
			if v.Name == "pattern" {
				continue
			}
			in := wire.NewReader(unhex(t, v.Hex))
			n := out.CommandNode{Kind: nodeArgument, Name: "x", Redirect: -1, Parser: readParser(t, c, in)}
			if err := in.Close(); err != nil {
				t.Fatal(v.Name, err)
			}
			seen[n.Parser.Type] = true
			b, err := encoded(c, func(e *Encoder) {
				tree[reflect.TypeFor[*out.Commands]()].write(e, &out.Commands{Nodes: []out.CommandNode{n}})
			})
			if want := "010200" + "0178" + v.Hex + "00"; err != nil || hex.EncodeToString(b) != want {
				t.Errorf("%s: got %x, %v, want %s", v.Name, b, err, want)
			}
		}
		untested := map[string]int{"brigadier:string": -2, "pattern": 1}
		types := len(c.data.Reg[argumentTypes].Keys)
		for name, n := range untested {
			if _, ok := c.lookup(argumentTypes, name); ok {
				types -= n
			}
		}
		if len(seen) != types {
			t.Errorf("%d of %d argument types tested", len(seen), types)
		}
	})
}

func TestGoldenCommandTrees(t *testing.T) {
	eachRelease(t, func(t *testing.T, r release, c *Codec) {
		nodes := 0
		for _, file := range []string{"core/commands.json", "core/commands_vanilla.json"} {
			for _, v := range vectors(t, r, file) {
				raw := unhex(t, v.Hex)
				if c.out[reflect.TypeFor[*out.Commands]()].ids[0] != wire.NewReader(raw).VarInt() {
					continue // the same packet in the configuration state
				}
				for _, name := range []string{"available_sounds", "summonable_entities", "post_effects"} {
					raw = bytes.ReplaceAll(raw, provider(name), provider("ask_server"))
				}
				m := readCommands(t, c, raw)
				if b, err := c.Append(nil, m); err != nil || !bytes.Equal(b, raw) {
					t.Errorf("%s: %d nodes, %v, differ", v.Name, len(m.Nodes), err)
				}
				nodes += len(m.Nodes)
			}
		}
		if nodes < 1000 {
			t.Errorf("only %d nodes tested", nodes)
		}
	})
}

func provider(name string) []byte {
	var w wire.Writer
	w.String("minecraft:" + name)
	return w.B
}

// readCommands also replaces suggestions that the client makes itself in raw, because this server never asks for them.
func readCommands(t *testing.T, c *Codec, raw []byte) *out.Commands {
	t.Helper()
	r := wire.NewReader(raw)
	r.VarInt()
	m := &out.Commands{Nodes: make([]out.CommandNode, r.VarInt())}
	for i := range m.Nodes {
		node := &m.Nodes[i]
		flags := r.U8()
		node.Kind, node.Executable, node.Restricted, node.Redirect = flags&3, flags&4 != 0, flags&32 != 0, -1
		for range r.VarInt() {
			node.Children = append(node.Children, r.VarInt())
		}
		if flags&8 != 0 {
			node.Redirect = r.VarInt()
		}
		if node.Kind != 0 {
			node.Name = r.String(32767)
		}
		if node.Kind == 2 {
			node.Parser = readParser(t, c, r)
		}
		if flags&16 == 0 {
			continue
		}
		if c.data.Version.Protocol < 779 {
			node.AskServer = true
			r.String(32767)
			continue
		}
		switch provider := r.VarInt(); provider {
		case 0:
			node.AskServer = true
		case 4:
			for range r.VarInt() {
				node.Literals = append(node.Literals, r.String(32767))
			}
		default:
			node.AskServer = true
			raw[len(raw)-r.Remaining()-1] = 0
		}
	}
	m.Root = r.VarInt()
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	return m
}
