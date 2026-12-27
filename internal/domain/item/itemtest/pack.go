// Package itemtest builds version data for tests, by hand or from the version packs of this machine.
package itemtest

import (
	"encoding/binary"
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Versions are the versions this server supports.
var Versions = []string{"1.21.11", "26.1.2", "26.2", "26.3", "26.4.1"}

// Pack is a version pack with the paths of its data files.
type Pack struct {
	*registry.Data
	Paths []string

	tables map[string]table
	names  []string
}

type table struct {
	rows    int
	columns map[string]column
}

type column struct {
	kind   byte
	starts []uint32
	data   []byte
	n      int
}

// EachPack runs f for every version, or skips the test when GOPHER_PACK_DIR is not set.
func EachPack(t *testing.T, f func(t *testing.T, p *Pack)) {
	dir := os.Getenv("GOPHER_PACK_DIR")
	if dir == "" {
		t.Skip("GOPHER_PACK_DIR is not set")
	}
	for _, v := range Versions {
		t.Run(v, func(t *testing.T) {
			p, err := readPack(filepath.Join(dir, v))
			if err != nil {
				t.Fatal(err)
			}
			f(t, p)
		})
	}
}

func readPack(path string) (*Pack, error) {
	b, err := os.ReadFile(path + ".gvp")
	if err != nil {
		return nil, err
	}
	p := &Pack{Data: &registry.Data{Reg: map[key.Key]*registry.Registry{}, Enums: map[string][]string{}}}
	p.parse(b)
	p.registries()
	p.items()
	p.rules()
	files, err := readBundle(path + ".gvpd")
	if err != nil {
		return nil, err
	}
	if t := p.tables["document"]; t.rows > 0 {
		paths, docs := p.Strings("document", "path"), p.Strings("document", "json")
		for i := range paths {
			files[paths[i]] = []byte(docs[i])
		}
	}
	for name := range files {
		p.Paths = append(p.Paths, name)
	}
	slices.Sort(p.Paths)
	p.Files = func(name string) ([]byte, bool) {
		doc, ok := files[name]
		return doc, ok
	}
	p.Tags, err = resolveTags(p.Data, files)
	return p, err
}

func (p *Pack) parse(b []byte) {
	u32 := func(at int) int { return int(binary.LittleEndian.Uint32(b[at:])) }
	at := u32(8)
	n := u32(at)
	text := at + 4 + 4*(n+1)
	p.names = make([]string, n)
	for i := range p.names {
		p.names[i] = string(b[text+u32(at+4+4*i) : text+u32(at+8+4*i)])
	}
	at = u32(12)
	name := func() string {
		s := string(b[at+1 : at+1+int(b[at])])
		at += 1 + int(b[at])
		return s
	}
	p.tables = map[string]table{}
	tables := u32(at)
	at += 4
	for range tables {
		id := name()
		t := table{rows: u32(at), columns: map[string]column{}}
		columns := u32(at + 4)
		at += 8
		for range columns {
			id := name()
			c := column{kind: b[at], n: u32(at + 17)}
			starts, data := int(binary.LittleEndian.Uint64(b[at+1:])), int(binary.LittleEndian.Uint64(b[at+9:]))
			at += 21
			if c.kind&0x80 != 0 {
				for i := range t.rows + 1 {
					c.starts = append(c.starts, uint32(u32(starts+4*i)))
				}
			}
			c.data = b[data:]
			t.columns[id] = c
		}
		p.tables[id] = t
	}
}

func (c column) number(i int) float64 {
	le := binary.LittleEndian
	switch c.kind & 0x7F {
	case 1:
		return float64(c.data[i])
	case 2:
		return float64(le.Uint16(c.data[2*i:]))
	case 3, 8:
		return float64(le.Uint32(c.data[4*i:]))
	case 4:
		return float64(int32(le.Uint32(c.data[4*i:])))
	case 5:
		return float64(int64(le.Uint64(c.data[8*i:])))
	case 6:
		return float64(math.Float32frombits(le.Uint32(c.data[4*i:])))
	}
	return math.Float64frombits(le.Uint64(c.data[8*i:]))
}

// Numbers returns a column of the pack.
func (p *Pack) Numbers(table, name string) []float64 {
	t := p.tables[table]
	out := make([]float64, t.rows)
	for i := range out {
		out[i] = t.columns[name].number(i)
	}
	return out
}

func (p *Pack) Strings(table, name string) []string {
	out := make([]string, p.tables[table].rows)
	for i, n := range p.Numbers(table, name) {
		out[i] = p.names[int(n)]
	}
	return out
}

func (p *Pack) lists(table, name string) [][]float64 {
	c := p.tables[table].columns[name]
	out := make([][]float64, p.tables[table].rows)
	for i := range out {
		for k := c.starts[i]; k < c.starts[i+1]; k++ {
			out[i] = append(out[i], c.number(int(k)))
		}
	}
	return out
}

func (p *Pack) bytes(table, name string) [][]byte {
	c := p.tables[table].columns[name]
	out := make([][]byte, p.tables[table].rows)
	for i := range out {
		out[i] = c.data[c.starts[i]:c.starts[i+1]]
	}
	return out
}

func full(name string) string {
	if name == "" || strings.Contains(name, ":") {
		return name
	}
	return "minecraft:" + name
}

func addRegistry(d *registry.Data, name string, entries []string) *registry.Registry {
	r := &registry.Registry{Name: key.Key(name), ByKey: map[key.Key]registry.ID{}}
	for i, e := range entries {
		r.Keys = append(r.Keys, key.Key(full(e)))
		r.ByKey[r.Keys[i]] = registry.ID(i)
	}
	d.Reg[r.Name] = r
	return r
}

func (p *Pack) registries() {
	names, entries := p.Strings("registry", "name"), p.lists("registry", "entries")
	for i, name := range names {
		keys := make([]string, len(entries[i]))
		for k, n := range entries[i] {
			keys[k] = p.names[int(n)]
		}
		addRegistry(p.Data, full(name), keys)
	}
	owners, documents := p.Strings("registry_data", "registry"), p.bytes("registry_data", "nbt")
	for i, owner := range owners {
		r := p.Reg[key.Key(full(owner))]
		v, _, err := nbt.DecodeNetwork(documents[i])
		if err != nil {
			panic(fmt.Sprintf("registry_data row %d: %v", i, err))
		}
		c, _ := v.(*nbt.Compound)
		r.Values = append(r.Values, c)
	}
	values := p.lists("enum", "values")
	for i, name := range p.Strings("enum", "name") {
		for _, n := range values[i] {
			p.Enums[name] = append(p.Enums[name], p.names[int(n)])
		}
	}
	keys := p.Strings("meta", "key")
	for i, v := range p.Strings("meta", "value") {
		var n int32
		fmt.Sscan(v, &n)
		switch keys[i] {
		case "id":
			p.Version.Name = v
		case "protocol":
			p.Version.Protocol = n
		case "data_version":
			p.Version.Data = n
		}
	}
}

func (p *Pack) items() {
	types, wire := p.Numbers("component_value", "type"), p.bytes("component_value", "wire")
	names, remainders := p.Strings("item", "name"), p.Numbers("item", "craft_remainder")
	blocks, components, dyes := p.Numbers("item", "block"), p.lists("item", "components"), p.Numbers("item", "dye")
	for i, name := range names {
		it := registry.Item{Key: key.Key(full(name)), Block: registry.ID(blocks[i]) - 1, Remainder: registry.ID(remainders[i]) - 1, Dye: registry.ID(dyes[i]) - 1}
		for _, row := range components[i] {
			it.Components = append(it.Components, registry.Component{Type: registry.ID(types[int(row)]), Wire: wire[int(row)]})
		}
		p.Items = append(p.Items, it)
	}
	propertyNames, propertyValues := p.Strings("property", "name"), p.lists("property", "values")
	names, items := p.Strings("block", "name"), p.Numbers("block", "item")
	first, count, standard := p.Numbers("block", "first_state"), p.Numbers("block", "state_count"), p.Numbers("block", "default_state")
	classes, loot, properties := p.lists("block", "classes"), p.Strings("block", "loot_table"), p.lists("block", "properties")
	extra := p.Strings("block", "extra")
	for i, name := range names {
		b := registry.Block{
			Key: key.Key(full(name)), Class: p.names[int(classes[i][0])], First: registry.State(first[i]),
			Default: registry.State(standard[i]), Item: registry.ID(items[i]), Loot: key.Key(full(loot[i])),
		}
		if extra[i] != "" {
			if err := json.Unmarshal([]byte(extra[i]), &b.Extra); err != nil {
				panic(fmt.Sprintf("block %s: %v", name, err))
			}
		}
		stride := int32(count[i])
		for _, row := range properties[i] {
			prop := registry.Property{Name: propertyNames[int(row)]}
			for _, n := range propertyValues[int(row)] {
				prop.Values = append(prop.Values, p.names[int(n)])
			}
			stride /= int32(len(prop.Values))
			prop.Stride = stride
			b.Props = append(b.Props, prop)
		}
		p.Blocks = append(p.Blocks, b)
		for range int(count[i]) {
			p.States = append(p.States, registry.StateInfo{Block: registry.ID(i)})
		}
	}
}

func (p *Pack) rules() {
	items, ticks, fastTicks := p.Numbers("fuel", "item"), p.Numbers("fuel", "ticks"), p.Numbers("fuel", "ticks_fast")
	speed, fastSpeed := p.Numbers("fuel", "speed"), p.Numbers("fuel", "speed_fast")
	for i := range items {
		p.Fuels = append(p.Fuels, registry.Fuel{
			Item: registry.ID(items[i]), Ticks: int32(ticks[i]), FastTicks: int32(fastTicks[i]), Speed: float32(speed[i]), FastSpeed: float32(fastSpeed[i]),
		})
	}
	uses, speed := p.Numbers("brewing_fuel", "uses"), p.Numbers("brewing_fuel", "speed")
	for i, id := range p.Numbers("brewing_fuel", "item") {
		p.BrewingFuels = append(p.BrewingFuels, registry.BrewingFuel{Item: registry.ID(id), Uses: int32(uses[i]), Speed: float32(speed[i])})
	}
	potion, reagent := p.Numbers("brewing", "potion"), p.Numbers("brewing", "reagent")
	output, result := p.Numbers("brewing", "result_container"), p.Numbers("brewing", "result_potion")
	for i, id := range p.Numbers("brewing", "container") {
		p.Brewing = append(p.Brewing, registry.Brewing{
			Container: registry.ID(id), Reagent: registry.ID(reagent[i]), Result: registry.ID(output[i]),
			Potion: registry.ID(potion[i]) - 1, ResultPotion: registry.ID(result[i]) - 1,
		})
	}
	slices.SortFunc(p.Fuels, func(a, b registry.Fuel) int { return int(a.Item - b.Item) })
	slices.SortFunc(p.BrewingFuels, func(a, b registry.BrewingFuel) int { return int(a.Item - b.Item) })
}

func readBundle(path string) (map[string][]byte, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	u32 := func(at int) int { return int(binary.LittleEndian.Uint32(b[at:])) }
	n := u32(8)
	names := 12 + 8*(n+1)
	bodies := names + u32(12+8*n)
	files := make(map[string][]byte, n)
	for i := range n {
		at := 12 + 8*i
		files[string(b[names+u32(at):names+u32(at+8)])] = b[bodies+u32(at+4) : bodies+u32(at+12)]
	}
	return files, nil
}
