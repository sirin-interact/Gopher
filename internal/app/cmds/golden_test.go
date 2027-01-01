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
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// packet reads the command tree of a version. types are its argument types by number.
type packet struct {
	b     []byte
	types []key.Key
	old   bool // the layout before 26.4
}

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
	_, name, _ := strings.Cut(string(p.types[p.varint()]), ":")
	if name == "string" {
		name = [...]string{"word", "quoted_string", "greedy_string"}[p.varint()]
	}
	if name == "color" {
		name = "team_color" // its name since 26.2
	}
	r := out.Parser{Type: key.MC(name)}
	switch {
	case p.old && name == "time":
		if r.Min = p.number(4, true); *r.Min == math.MinInt32 {
			r.Min = nil
		}
		return r
	case p.old && !slices.Contains(oldProperties, name):
		return r
	}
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
	case "resource", "resource_or_tag", "resource_selector", "resource_key", "resource_or_tag_key":
		r.Registry = key.Key(p.string())
	case "context_float_provider", "context_int_provider", "loot_modifier", "loot_predicate", "loot_table", "slot_source":
		p.varint() // what they may ask, which clients do not use
	}
	return r
}

// oldProperties are the types that had properties before 26.4.
var oldProperties = []string{"integer", "long", "float", "double", "entity", "score_holder", "resource", "resource_or_tag", "resource_selector", "resource_key", "resource_or_tag_key"}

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
		if n.AskServer = true; p.old {
			p.string()
		} else if p.varint() == literal {
			for range p.varint() {
				p.string()
			}
		}
	}
	return n
}

func vanillaTree(t *testing.T, d *registry.Data) *out.Commands {
	b, err := os.ReadFile(filepath.Join(envDir(t, "GOPHER_GOLDEN"), d.Version.Name, "core", "commands_vanilla.json"))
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
	p := &packet{raw, d.Reg["minecraft:command_argument_type"].Keys, d.Version.Protocol < 779}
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

// alike lets nodes look the same that clients treat in the same way: they ask the server for names that only it knows, told to or not.
func alike(tree *out.Commands) {
	for i := range tree.Nodes {
		n := &tree.Nodes[i]
		switch p := &n.Parser; {
		case p.Registry == "minecraft:advancement" || p.Registry == "minecraft:recipe":
			n.AskServer, n.Parser = true, out.Parser{Type: "minecraft:resource_location"}
		case slices.Contains(documents, strings.TrimPrefix(string(p.Type), "minecraft:")):
			n.AskServer, p.Registry = true, ""
		}
	}
}

var documents = []string{"context_float_provider", "context_int_provider", "loot_modifier", "loot_predicate", "loot_table", "slot_source"}

func child(tree *out.Commands, name string) int32 {
	for _, c := range tree.Nodes[tree.Root].Children {
		if tree.Nodes[c].Name == name {
			return c
		}
	}
	return -1
}

func TestTreeLikeVanilla(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		vanilla := vanillaTree(t, g.data)
		// Normalising parsers for comparison must leave the shared tree intact.
		tree := c.Tree(anyone(command.Owner), true)
		ours := &out.Commands{Root: tree.Root, Nodes: slices.Clone(tree.Nodes)}
		if g.data.Version.Protocol < 779 { // could not say whether whole numbers are centred
			for i := range ours.Nodes {
				if p := &ours.Nodes[i].Parser; p.Type == "minecraft:vec2" || p.Type == "minecraft:vec3" {
					p.Flags = 0
				}
			}
		}
		alike(vanilla)
		alike(ours)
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
		if checked < 45 {
			t.Errorf("only %d commands were compared", checked)
		}
	})
}
