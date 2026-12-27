package cmds

import (
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// argumentTypes are the types of 26.4.1 by number.
var argumentTypes = strings.Fields(`angle block_pos block_predicate block_state bool column_pos component context_float_provider
	context_int_provider dialog dimension double entity entity_anchor feature float float_range function game_profile gamemode greedy_string
	heightmap hex_color int_range integer item_predicate item_slot item_slots item_stack long loot_modifier loot_predicate loot_table message
	nbt_compound_tag nbt_path nbt_tag objective objective_criteria operation particle pattern quoted_string resource resource_location
	resource_or_tag resource_selector rotation score_holder scoreboard_slot slot_source style swing_animation swizzle team team_color
	template_mirror template_rotation time uuid vec2 vec3 word`)

type packet struct{ b []byte }

func (p *packet) u8() uint8 { v := p.b[0]; p.b = p.b[1:]; return v }

func (p *packet) varint() int {
	v, n := binary.Uvarint(p.b)
	p.b = p.b[n:]
	return int(v)
}

func (p *packet) string() string {
	n := p.varint()
	s := string(p.b[:n])
	p.b = p.b[n:]
	return s
}

func (p *packet) number(size int, whole bool) *float64 {
	var bits uint64
	for range size {
		bits = bits<<8 | uint64(p.u8())
	}
	v := math.Float64frombits(bits)
	switch {
	case whole && size == 4:
		v = float64(int32(bits))
	case whole:
		v = float64(int64(bits))
	case size == 4:
		v = float64(math.Float32frombits(uint32(bits)))
	}
	return &v
}

func (p *packet) parser() out.Parser {
	name := argumentTypes[p.varint()]
	r := out.Parser{Type: key.MC(name)}
	switch name {
	case "integer", "time", "long", "float", "double":
		size := map[string]int{"integer": 4, "time": 4, "long": 8, "float": 4, "double": 8}[name]
		whole := name != "float" && name != "double"
		flags := p.u8()
		if flags&1 != 0 {
			r.Min = p.number(size, whole)
		}
		if flags&2 != 0 {
			r.Max = p.number(size, whole)
		}
	case "entity", "score_holder", "vec2", "vec3":
		r.Flags = p.u8()
	case "resource", "resource_or_tag", "resource_selector":
		r.Registry = key.Key(p.string())
	case "context_float_provider", "context_int_provider", "loot_modifier", "loot_predicate", "loot_table", "slot_source":
		p.varint()
	}
	return r
}

func (p *packet) node() out.CommandNode {
	flags := p.u8()
	n := out.CommandNode{Kind: flags & 3, Executable: flags&4 != 0, Restricted: flags&32 != 0, Redirect: -1}
	for range p.varint() {
		n.Children = append(n.Children, int32(p.varint()))
	}
	if flags&8 != 0 {
		n.Redirect = int32(p.varint())
	}
	if n.Kind > 0 {
		n.Name = p.string()
	}
	if n.Kind == 2 {
		n.Parser = p.parser()
	}
	if flags&16 != 0 {
		const literal = 4
		if n.AskServer = true; p.varint() == literal {
			for range p.varint() {
				p.string()
			}
		}
	}
	return n
}

func vanillaTree(t *testing.T) *out.Commands {
	dir := os.Getenv("GOPHER_GOLDEN")
	if dir == "" {
		t.Skip("GOPHER_GOLDEN is not set")
	}
	b, err := os.ReadFile(filepath.Join(dir, "26.4.1", "core", "commands_vanilla.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc struct{ Vectors []struct{ Hex string } }
	if err := json.Unmarshal(b, &doc); err != nil {
		t.Fatal(err)
	}
	raw, err := hex.DecodeString(doc.Vectors[0].Hex)
	if err != nil {
		t.Fatal(err)
	}
	p := &packet{raw}
	p.varint()
	tree := &out.Commands{Nodes: make([]out.CommandNode, p.varint())}
	for i := range tree.Nodes {
		tree.Nodes[i] = p.node()
	}
	tree.Root = int32(p.varint())
	if len(p.b) > 0 {
		t.Fatalf("%d bytes left", len(p.b))
	}
	return tree
}

// describe writes everything below a node, one line each.
func describe(tree *out.Commands, i int32, path string, lines []string) []string {
	n := &tree.Nodes[i]
	bound := func(v *float64) string {
		if v == nil {
			return "-"
		}
		return fmt.Sprint(float32(*v))
	}
	line := fmt.Sprintf("%s: kind %d, runs %v, restricted %v, asks %v, %s %s..%s flags %d %s", path, n.Kind, n.Executable, n.Restricted, n.AskServer,
		n.Parser.Type, bound(n.Parser.Min), bound(n.Parser.Max), n.Parser.Flags, n.Parser.Registry)
	if n.Redirect >= 0 {
		line += " to " + tree.Nodes[n.Redirect].Name
	}
	lines = append(lines, line)
	for _, c := range n.Children {
		lines = describe(tree, c, path+"/"+tree.Nodes[c].Name, lines)
	}
	return lines
}

func child(tree *out.Commands, name string) int32 {
	for _, c := range tree.Nodes[tree.Root].Children {
		if tree.Nodes[c].Name == name {
			return c
		}
	}
	return -1
}

func TestTreeLikeVanilla(t *testing.T) {
	vanilla := vanillaTree(t)
	ours := New(newGame().env()).Tree(anyone(command.Owner), true)
	checked := 0
	for _, i := range ours.Nodes[0].Children {
		name, builtin := strings.CutPrefix(ours.Nodes[i].Name, vanillaSpace)
		if !builtin {
			continue
		}
		want := describe(vanilla, child(vanilla, name), name, nil)
		got := describe(ours, i, name, nil)
		slices.Sort(got)
		slices.Sort(want)
		if name == "gamerule" {
			want = slices.DeleteFunc(want, func(l string) bool { return !slices.Contains(got, l) })
		}
		if !slices.Equal(got, want) {
			t.Errorf("%s\n got %s\nwant %s", name, strings.Join(got, "\n     "), strings.Join(want, "\n     "))
		}
		checked++
	}
	if checked < 42 {
		t.Errorf("only %d commands were compared", checked)
	}
}
