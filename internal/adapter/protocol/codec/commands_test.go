package codec

import (
	"bytes"
	"encoding/hex"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// readParser is the inverse of Encoder.argument for every type except pattern.
func readParser(t *testing.T, c *Codec, r *wire.Reader) out.Parser {
	t.Helper()
	p := out.Parser{Type: c.data.Reg[argumentTypes].Keys[r.VarInt()]}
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
	case "minecraft:integer", "minecraft:time":
		number(func() float64 { return float64(r.I32()) })
	case "minecraft:long":
		number(func() float64 { return float64(r.I64()) })
	case "minecraft:float":
		number(func() float64 { return float64(r.F32()) })
	case "minecraft:double":
		number(r.F64)
	case "minecraft:entity", "minecraft:score_holder", "minecraft:vec2", "minecraft:vec3":
		p.Flags = r.U8()
	case "minecraft:resource", "minecraft:resource_or_tag", "minecraft:resource_selector":
		p.Registry = key.Key(r.Identifier())
	case "minecraft:context_float_provider", "minecraft:context_int_provider", "minecraft:loot_modifier",
		"minecraft:loot_predicate", "minecraft:loot_table", "minecraft:slot_source":
		p.Registry = c.data.Reg[contextKeySets].Keys[r.VarInt()]
	}
	return p
}

func TestGoldenArgumentTypes(t *testing.T) {
	c := full(t)
	seen := map[key.Key]bool{}
	for _, v := range vectors(t, "core/argument_types.json") {
		if v.Name == "pattern" {
			continue
		}
		r := wire.NewReader(unhex(t, v.Hex))
		p := readParser(t, c, r)
		if err := r.Close(); err != nil {
			t.Fatal(v.Name, err)
		}
		seen[p.Type] = true
		if b, err := encoded(c, func(e *Encoder) { e.argument(&p) }); err != nil || hex.EncodeToString(b) != v.Hex {
			t.Errorf("%s: got %x, %v, want %s", v.Name, b, err, v.Hex)
		}
	}
	if types := len(c.data.Reg[argumentTypes].Keys); len(seen) != types-1 {
		t.Errorf("%d of %d argument types tested", len(seen), types)
	}
}

func TestGoldenCommandTrees(t *testing.T) {
	c := full(t)
	nodes := 0
	for _, file := range []string{"core/commands.json", "core/commands_vanilla.json"} {
		for _, v := range vectors(t, file) {
			raw := unhex(t, v.Hex)
			r := wire.NewReader(raw)
			if r.VarInt() != 17 {
				continue
			}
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
				if flags&16 != 0 {
					switch provider := r.VarInt(); provider {
					case 0:
						node.AskServer = true
					case 4:
						for range r.VarInt() {
							node.Literals = append(node.Literals, r.String(32767))
						}
					default: // completed by the client itself, which this server never asks for
						node.AskServer = true
						raw[len(raw)-r.Remaining()-1] = 0
					}
				}
			}
			m.Root = r.VarInt()
			if err := r.Close(); err != nil {
				t.Fatal(v.Name, err)
			}
			if b, err := c.Append(nil, m); err != nil || !bytes.Equal(b, raw) {
				t.Errorf("%s: %d nodes, %v, differ", v.Name, len(m.Nodes), err)
			}
			nodes += len(m.Nodes)
		}
	}
	if nodes < 1000 {
		t.Errorf("only %d nodes tested", nodes)
	}
}
