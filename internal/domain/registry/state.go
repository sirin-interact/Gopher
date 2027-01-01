package registry

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

// ID returns the network id of k, or None. A nil registry has no entries.
func (r *Registry) ID(k key.Key) ID {
	if r != nil {
		if id, ok := r.ByKey[k]; ok {
			return id
		}
	}
	return None
}

// Key returns the name of id, or "" when id is not in the registry.
func (r *Registry) Key(id ID) key.Key {
	if r == nil || id < 0 || int(id) >= len(r.Keys) {
		return ""
	}
	return r.Keys[id]
}

// ClientCount excludes entries appended by plugins that a vanilla client cannot name.
func (r *Registry) ClientCount() int { return len(r.Keys) - len(r.Display) }

// ClientID maps only the server-only suffix. The caller checks the id before writing it.
func (r *Registry) ClientID(id ID) ID {
	if i := int(id) - r.ClientCount(); uint(i) < uint(len(r.Display)) {
		return r.Display[i]
	}
	return id
}

// ClientStateCount excludes the states registered by plugins. It determines the direct palette width.
func (d *Data) ClientStateCount() int { return len(d.States) - len(d.DisplayStates) }

// ClientState keeps section storage, saved chunks and the plugin host in server ids.
func (d *Data) ClientState(s State) State {
	if i := int(s) - d.ClientStateCount(); uint(i) < uint(len(d.DisplayStates)) {
		return State(d.DisplayStates[i])
	}
	return s
}

// Count returns how many states b has.
func (b *Block) Count() State {
	if len(b.Props) == 0 {
		return 1
	}
	return State(b.Props[0].Stride) * State(len(b.Props[0].Values))
}

// Property returns the position of the named property in Props, or -1.
func (b *Block) Property(name string) int {
	for i := range b.Props {
		if b.Props[i].Name == name {
			return i
		}
	}
	return -1
}

// Index returns the value index of property prop in state s.
func (b *Block) Index(s State, prop int) int {
	p := &b.Props[prop]
	return int(uint32(s-b.First) / uint32(p.Stride) % uint32(len(p.Values)))
}

// WithIndex returns s with property prop set to its value number value.
func (b *Block) WithIndex(s State, prop, value int) State {
	return State(int(s) + (value-b.Index(s, prop))*int(b.Props[prop].Stride))
}

// Value returns the value of the named property in state s.
func (b *Block) Value(s State, name string) (string, bool) {
	i := b.Property(name)
	if i < 0 {
		return "", false
	}
	return b.Props[i].Values[b.Index(s, i)], true
}

// With returns s with the named property changed, or false when b has no such property or value.
func (b *Block) With(s State, name, value string) (State, bool) {
	i := b.Property(name)
	if i < 0 {
		return s, false
	}
	v := slices.Index(b.Props[i].Values, value)
	if v < 0 {
		return s, false
	}
	return b.WithIndex(s, i, v), true
}

// BlockOf returns the block of a valid state.
func (d *Data) BlockOf(s State) *Block { return &d.Blocks[d.States[s].Block] }

// ID returns the network id of an entry, or None when the registry or the entry is unknown.
func (d *Data) ID(registry, entry key.Key) ID { return d.Reg[registry].ID(entry) }

// DefaultClock returns the clock that day and night follow in a type of dimension. It is None where time stands still, and in
// versions without a registry of clocks.
func (d *Data) DefaultClock(dimension ID) ID {
	types := d.Reg["minecraft:dimension_type"]
	if types == nil || dimension < 0 || int(dimension) >= len(types.Values) {
		return None
	}
	name, _ := types.Values[dimension].String("default_clock")
	return d.ID("minecraft:world_clock", key.Key(name))
}

// Tagged reports whether an entry carries a tag.
func (d *Data) Tagged(registry, tag key.Key, id ID) bool {
	_, ok := slices.BinarySearch(d.TagsOf(registry)[tag], id)
	return ok
}

// AppendState writes a state as "minecraft:oak_log[axis=y]", with every property in order.
func (d *Data) AppendState(dst []byte, s State) []byte {
	b := d.BlockOf(s)
	dst = append(dst, b.Key...)
	for i := range b.Props {
		if i == 0 {
			dst = append(dst, '[')
		} else {
			dst = append(dst, ',')
		}
		dst = append(dst, b.Props[i].Name...)
		dst = append(dst, '=')
		dst = append(dst, b.Props[i].Values[b.Index(s, i)]...)
	}
	if len(b.Props) > 0 {
		dst = append(dst, ']')
	}
	return dst
}

// ParseState reads the form AppendState writes. Properties that are left out keep their default.
func (d *Data) ParseState(text string) (State, error) {
	name, props, bracket := strings.Cut(text, "[")
	id := d.ID("minecraft:block", key.Named(name))
	if id == None {
		return 0, fmt.Errorf("unknown block %q", name)
	}
	b := &d.Blocks[id]
	if !bracket {
		return b.Default, nil
	}
	props, closed := strings.CutSuffix(props, "]")
	if !closed {
		return 0, errors.New("block state properties must end with ]")
	}
	s, seen := b.Default, uint64(0)
	for props != "" {
		var entry string
		entry, props, _ = strings.Cut(props, ",")
		prop, value, _ := strings.Cut(entry, "=")
		prop, value = strings.TrimSpace(prop), strings.TrimSpace(value)
		i := b.Property(prop)
		if i < 0 {
			return 0, fmt.Errorf("block %s has no property %q", b.Key, prop)
		}
		if seen&(1<<i) != 0 {
			return 0, fmt.Errorf("property %q of block %s is set twice", prop, b.Key)
		}
		seen |= 1 << i
		next, ok := b.With(s, prop, value)
		if !ok {
			return 0, fmt.Errorf("property %q of block %s has no value %q", prop, b.Key, value)
		}
		s = next
	}
	return s, nil
}

// Turns holds what a state becomes when a structure is turned clockwise or mirrored, by state.
type Turns struct{ Clockwise, LeftRight, FrontBack []uint16 }

func turned(list []uint16, s State) State {
	if int(s) < len(list) {
		return State(list[s])
	}
	return s
}

func (t *Turns) Turn(s State) State    { return turned(t.Clockwise, s) }
func (t *Turns) MirrorZ(s State) State { return turned(t.LeftRight, s) }
func (t *Turns) MirrorX(s State) State { return turned(t.FrontBack, s) }

// Fresh is what datapacks may change while the server runs.
type Fresh struct {
	Tags    map[key.Key]map[key.Key][]ID
	File    func(path string) ([]byte, bool)
	List    func(prefix string) []string
	Altered []string
}

// With returns a copy that has other tags and files, so that something can be made of them before they count.
func (d *Data) With(f *Fresh) *Data {
	c := &Data{}
	from, to := reflect.ValueOf(d).Elem(), reflect.ValueOf(c).Elem()
	for i := range from.NumField() {
		if to.Field(i).CanSet() {
			to.Field(i).Set(from.Field(i))
		}
	}
	c.fresh.Store(f)
	return c
}

// Renew replaces the tags and files. Whoever has made something of the old ones has to make it anew.
func (d *Data) Renew(f *Fresh) { d.fresh.Store(f) }

// TagsOf returns the tags of a registry as they are now.
func (d *Data) TagsOf(registry key.Key) map[key.Key][]ID {
	if f := d.fresh.Load(); f != nil {
		return f.Tags[registry]
	}
	return d.Tags[registry]
}

// AllTags returns the tags of all registries as they are now.
func (d *Data) AllTags() map[key.Key]map[key.Key][]ID {
	if f := d.fresh.Load(); f != nil {
		return f.Tags
	}
	return d.Tags
}

// File returns a file of the datapacks as it is now.
func (d *Data) File(path string) ([]byte, bool) {
	if f := d.fresh.Load(); f != nil {
		return f.File(path)
	}
	return d.Files(path)
}

// List returns the sorted paths of the files that begin with a prefix.
func (d *Data) List(prefix string) []string {
	if f := d.fresh.Load(); f != nil {
		return f.List(prefix)
	}
	return d.Dir(prefix)
}

// Changed returns the sorted paths of the files that come from datapacks.
func (d *Data) Changed() []string {
	if f := d.fresh.Load(); f != nil {
		return f.Altered
	}
	return d.Altered
}
