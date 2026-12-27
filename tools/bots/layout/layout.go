// Package layout knows the exact form of every packet that a 26.4.1 server sends. It shares nothing with the codec of the server
// except the primitive types, so that a mistake there cannot hide itself.
package layout

import (
	"encoding/hex"
	"errors"
	"fmt"
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// Protocol is the only version these layouts are for.
const Protocol = 779

type State uint8

const (
	Login State = iota
	Configuration
	Play
	states
)

func (s State) String() string { return [...]string{"login", "configuration", "play"}[s] }

var clientbound = [states][]packet{Login: login(), Configuration: configuration(), Play: play()}

// serverboundIDs finds the packets that clients send.
var serverboundIDs = func() (ids [states]map[string]int32) {
	for s := range states {
		ids[s] = map[string]int32{}
		for i, name := range serverbound[s] {
			ids[s][name] = int32(i)
		}
	}
	return ids
}()

// tables are built once, because every registry they refer to gets a slot.
var tables = struct{ components, consumeEffects, particles, slotDisplays, recipes, arguments, suggestions, stats *bySlot }{
	components(), consumeEffects(), particles(), slotDisplays(), recipes(), arguments(), suggestions(), stats(),
}

// Version combines the layouts with the registries of one version pack. It is safe for concurrent use.
type Version struct {
	data   *registry.Data
	states int32
	traits []uint8
	sizes  []int32

	levelEvents  map[int32]bool
	entityEvents map[int8]bool

	components, consumeEffects, particles, slotDisplays, recipes, arguments, suggestions, stats, serializers []field
}

// Bind fails when the pack has something that no layout covers.
func Bind(d *registry.Data) (*Version, error) {
	if d.Version.Protocol != Protocol {
		return nil, fmt.Errorf("layout: version %s has protocol %d, only %d is known", d.Version.Name, d.Version.Protocol, Protocol)
	}
	v := &Version{data: d, states: int32(len(d.States)), sizes: make([]int32, len(slots)), levelEvents: map[int32]bool{}, entityEvents: map[int8]bool{}}
	problems := []error{v.checkNames()}
	for i, name := range slots {
		if r := d.Reg[name]; r == nil {
			problems = append(problems, fmt.Errorf("no registry %s", name))
		} else if !r.Synced {
			v.sizes[i] = int32(len(r.Keys))
		}
	}
	for _, table := range []struct {
		to   *[]field
		from *bySlot
	}{
		{&v.components, tables.components}, {&v.consumeEffects, tables.consumeEffects}, {&v.particles, tables.particles},
		{&v.slotDisplays, tables.slotDisplays}, {&v.recipes, tables.recipes}, {&v.arguments, tables.arguments},
		{&v.suggestions, tables.suggestions}, {&v.stats, tables.stats},
	} {
		fields, err := table.from.bind(d)
		*table.to = fields
		problems = append(problems, err)
	}
	for _, e := range d.LevelEvents {
		v.levelEvents[e.Number] = true
	}
	for _, e := range d.EntityEvents {
		v.entityEvents[e.Number] = true
	}
	if len(d.LevelEvents) == 0 || len(d.EntityEvents) == 0 {
		problems = append(problems, errors.New("no numbers of the events"))
	}
	if len(v.components) > maxComponents {
		problems = append(problems, fmt.Errorf("%d item components", len(v.components)))
	}
	fields, err := serializers(d)
	v.serializers = fields
	if err := errors.Join(append(problems, err)...); err != nil {
		return nil, fmt.Errorf("layout: version %s: %w", d.Version.Name, err)
	}
	v.traits = make([]uint8, len(d.States))
	for i, s := range d.States {
		if s.Flags&registry.Air == 0 {
			v.traits[i] = s.Heightmaps&sentHeights | 1<<worldSurface
		}
		if d.Fluids[s.Fluid].Amount > 0 {
			v.traits[i] |= hasFluid
		}
	}
	return v, nil
}

func (v *Version) checkNames() error {
	for protocol, names := range PacketNames() {
		if !slices.Equal(v.data.Packets[protocol], names) {
			return fmt.Errorf("the packets of %s differ from the version pack", protocol)
		}
	}
	return nil
}

// PacketNames lists all packets by id, under names such as "play.clientbound" as a version pack does.
func PacketNames() map[string][]string {
	names := map[string][]string{}
	for s := range states {
		names[s.String()+".clientbound"], names[s.String()+".serverbound"] = Names(s), slices.Clone(serverbound[s])
	}
	return names
}

// Names lists the packets of a server by id.
func Names(s State) []string {
	names := make([]string, len(clientbound[s]))
	for i, p := range clientbound[s] {
		names[i] = p.name
	}
	return names
}

// Name returns the name of a packet that Check has accepted.
func Name(s State, id int32) string { return clientbound[s][id].name }

// ID finds a packet that clients send. It panics on a name that does not exist.
func ID(s State, name string) int32 {
	id, ok := serverboundIDs[s][name]
	if !ok {
		panic("layout: no packet " + name)
	}
	return id
}

// Data returns the version pack behind the layouts.
func (v *Version) Data() *registry.Data { return v.data }

// NewReader returns a reader for one connection. Synchronized registries are empty until Learn fills them.
func (v *Version) NewReader() *Reader { return &Reader{version: v, sizes: slices.Clone(v.sizes)} }

// Learn sets the size of a registry that the server has sent.
func (r *Reader) Learn(name key.Key, size int) {
	if i := slices.Index(slots, name); i >= 0 {
		r.sizes[i] = int32(size)
	}
}

// Check reads a packet to its last byte and leaves the reader behind the packet id.
func (r *Reader) Check(s State, packet []byte) (id int32, err error) {
	r.Reset(packet)
	if id = r.VarInt(); r.Err() != nil || id < 0 || int(id) >= len(clientbound[s]) {
		return id, fmt.Errorf("layout: no packet %d in the %s state: %s", id, s, excerpt(packet))
	}
	p := &clientbound[s][id]
	body := packet[len(packet)-r.Remaining():]
	p.fields(r)
	if err := r.Close(); err != nil {
		return id, fmt.Errorf("layout: %s %s: %w: %s", s, p.name, err, excerpt(packet))
	}
	r.Reset(body)
	return id, nil
}

const maxExcerpt = 96

func excerpt(packet []byte) string {
	if len(packet) <= maxExcerpt {
		return hex.EncodeToString(packet)
	}
	return fmt.Sprintf("%x... (%d bytes)", packet[:maxExcerpt], len(packet))
}
