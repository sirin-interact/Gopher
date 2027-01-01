package layout

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

var (
	errPath     = errors.New("a path without steps")
	errMetadata = errors.New("invalid entity data")
	errCommands = errors.New("invalid command tree")
	errFlags    = errors.New("unknown flag")
	errLookup   = errors.New("an argument of a registry that clients do not have")
)

var (
	soundSource  = below(11)
	numberFormat = choice(none, compound, text)
	chatType     = seq(holder("chat_type", chatDecoration, chatDecoration), text, opt(text))
	objective    = method(objectiveBody, none, objectiveBody)
	teamBody     = since(mc26_2, seq(text, text, text, below(4), below(4), opt(below(16)), byteBelow(4)), olderTeamBody)
	members      = list(text8)
	team         = method(seq(teamBody, members), none, teamBody, members, members)

	// The color was the position among all formatting codes, of which 21 stands for none.
	olderTeamBody = seq(text, byteBelow(4), below(4), below(4), below(22), text, text)

	objectiveBody  = seq(text, below(2), opt(numberFormat))
	chatDecoration = seq(text8, list(below(3)), compound)
)

// method is choice with a single byte in front.
func method(cases ...field) field {
	return func(r *Reader) { pick(r, int32(r.U8()), cases) }
}

var (
	bossStyle = seq(below(7), below(5))
	bossEvent = choice(seq(text, health, bossStyle, byteBelow(8)), none, health, text, bossStyle, byteBelow(8))
)

func packedSignature(r *Reader) {
	if n := r.VarInt(); n == 0 {
		r.Take(256)
	} else if n < 0 || n > 128 {
		r.Fail(errRange)
	}
}

func bitSet(r *Reader) { r.bitSet(maxChunkData) }

// bitSet reads a set of small numbers, eight to a byte. The last byte is never empty.
func (r *Reader) bitSet(limit int) []byte {
	if r.version.protocol >= mc26_3 {
		b := r.Bytes(limit)
		if len(b) > 0 && b[len(b)-1] == 0 {
			r.Fail(errRange)
		}
		return b
	}
	const word = 8
	b := r.Take(word * r.Len(limit/word))
	if n := len(b); n > 0 && binary.BigEndian.Uint64(b[n-word:]) == 0 {
		r.Fail(errRange)
	}
	set := make([]byte, 0, len(b))
	for i := 0; i < len(b); i += word {
		set = binary.LittleEndian.AppendUint64(set, binary.BigEndian.Uint64(b[i:]))
	}
	return bytes.TrimRight(set, "\x00")
}

var playerChat = seq(natural, uuid, varint, opt(raw(256)), str(256), int64s, int64s, listUpTo(20, packedSignature), opt(text),
	choice(none, none, bitSet), chatType)

var infoActions = [8]field{
	seq(str(16), listUpTo(16, property)),
	opt(uuid, int64s, bytesUpTo(512), bytesUpTo(4096)),
	gameMode,
	boolean,
	varint,
	opt(text),
	varint,
	boolean,
}

func playerInfo(r *Reader) {
	mask := r.U8()
	for range r.Len(1 << 20) {
		uuid(r)
		if r.SkipInfo(mask); r.Err() != nil {
			return
		}
	}
}

// SkipInfo skips the given parts of an entry of player_info_update.
func (r *Reader) SkipInfo(mask uint8) {
	for i, action := range infoActions {
		if mask>>i&1 != 0 {
			action(r)
		}
	}
}

// SkipTeam skips the looks of a team in set_player_team.
func (r *Reader) SkipTeam() { teamBody(r) }

func relatives(r *Reader) {
	if r.I32()&^0x1FF != 0 {
		r.Fail(errFlags)
	}
}

// olderPreviousMode is a game mode or -1 for none.
func olderPreviousMode(r *Reader) {
	if mode := r.I8(); mode < -1 || mode > 3 {
		r.Fail(errRange)
	}
}

func olderAnimation(r *Reader) {
	const unused, last = 1, 5
	if kind := r.U8(); kind == unused || kind > last {
		r.Fail(errRange)
	}
}

var debris = list(particle, float, float, varint)

var (
	step         = seq(vector, varint)
	startsAtOnce = since(mc26_4, boolean, none)
)

// path is where an entity is or, in steps, how it gets there.
func path(r *Reader) {
	switch r.VarInt() {
	case 0:
		vector(r)
	case 1:
		n := r.Len(1 << 10)
		if n == 0 {
			r.Fail(errPath)
		}
		for range n {
			step(r)
		}
		startsAtOnce(r)
	default:
		r.Fail(errRange)
	}
}

func delta(r *Reader) {
	steps := r.VarInt() >> 1
	if steps < 0 {
		r.Fail(errRange)
	}
	if steps == 0 {
		r.Take(6)
		return
	}
	startsAtOnce(r)
	for i := int32(0); i < steps && r.Err() == nil; i++ {
		varint(r)
		r.Take(6)
	}
}

// Delta reads a movement behind the entity id, summed up over its steps.
func (r *Reader) Delta() (x, y, z int64) {
	steps := int32(0)
	if r.version.protocol >= mc26_3 {
		if steps = r.VarInt() >> 1; steps > 0 {
			startsAtOnce(r)
		}
	}
	for i := int32(0); i == 0 || i < steps; i++ {
		if steps > 0 {
			r.VarInt()
		}
		x, y, z = x+int64(r.I16()), y+int64(r.I16()), z+int64(r.I16())
	}
	return x, y, z
}

// Path reads where an entity goes, behind its id in entity_position_sync.
func (r *Reader) Path() (x, y, z float64) {
	if r.version.protocol < mc26_3 || r.VarInt() == 0 {
		return r.F64(), r.F64(), r.F64()
	}
	for range r.VarInt() {
		x, y, z = r.F64(), r.F64(), r.F64()
		r.VarInt()
	}
	return x, y, z
}

func levelEvent(r *Reader) {
	if !r.version.levelEvents[r.I32()] {
		r.Fail(errEvent)
	}
}

func entityEvent(r *Reader) {
	if !r.version.entityEvents[r.I8()] {
		r.Fail(errEvent)
	}
}

func cell(r *Reader) {
	v := r.VarLong()
	r.note("")
	r.state(int32(v >> 12))
}

func equipment(r *Reader) {
	var seen uint8
	for {
		s := r.U8()
		if s&0x7F > 7 || seen>>(s&0x7F)&1 != 0 {
			r.Fail(errRange)
			return
		}
		seen |= 1 << (s & 0x7F)
		item(r)
		if s&0x80 == 0 || r.Err() != nil {
			return
		}
	}
}

func stopSound(r *Reader) {
	flags := r.U8()
	if flags > 3 {
		r.Fail(errFlags)
	}
	if flags&1 != 0 {
		soundSource(r)
	}
	if flags&2 != 0 {
		identifier(r)
	}
}

func mapPatch(r *Reader) {
	width := int(r.U8())
	if width == 0 {
		return
	}
	height := int(r.U8())
	x, y := int(r.U8()), int(r.U8())
	if len(r.Bytes(1<<14)) != width*height || x+width > 128 || y+height > 128 {
		r.Fail(errRange)
	}
}

var (
	cost  = seq(id("item"), varint, list(componentValue))
	offer = seq(cost, someItem, opt(cost), boolean, times(4, int32s), float, int32s)
)

var (
	treePosition = times(2, float)
	advancement  = seq(identifier, nameless)
	nameless     = seq(opt(identifier), opt(display), list(list(text8)), boolean, since(mc26_3, treePosition, none))
	display      = seq(text, text, template, below(3), displayFlags, since(mc26_3, none, treePosition))
)

// SkipAdvancement passes what comes behind the name of an advancement.
func (r *Reader) SkipAdvancement() { nameless(r) }

func displayFlags(r *Reader) {
	flags := r.I32()
	if flags&^7 != 0 {
		r.Fail(errFlags)
	}
	if flags&1 != 0 {
		identifier(r)
	}
}

var statSlot = slot("stat_type")

// statRegistries names the registry that the entries of a kind of statistic come from.
var statRegistries = map[string]field{
	"mined": id("block"), "crafted": id("item"), "used": id("item"), "broken": id("item"), "picked_up": id("item"), "dropped": id("item"),
	"killed": id("entity_type"), "killed_by": id("entity_type"), "custom": id("custom_stat"),
}

func stat(r *Reader) { r.version.stats[r.id(statSlot)](r) }

var particleSlot = slot("particle_type")

func particle(r *Reader) { r.version.particles[r.id(particleSlot)](r) }

func particles() *bySlot {
	return &bySlot{registry: "particle_type", other: none, cases: map[string]field{
		"block":                 state,
		"block_marker":          state,
		"falling_dust":          state,
		"dust_pillar":           state,
		"block_crumble":         state,
		"geyser":                int32s,
		"geyser_plume":          int32s,
		"geyser_base":           seq(int32s, float),
		"geyser_poof":           seq(int32s, float),
		"dragon_breath":         float,
		"dust":                  seq(int32s, float),
		"dust_color_transition": seq(int32s, int32s, float),
		"effect":                seq(int32s, float),
		"instant_effect":        seq(int32s, float),
		"entity_effect":         int32s,
		"tinted_leaves":         int32s,
		"flash":                 int32s,
		"sculk_charge":          float,
		"item":                  template,
		"vibration":             seq(positionSource, varint),
		"trail":                 seq(vector, int32s, varint),
		"current_down":          since(mc26_4, float, none),
		"bubble_column_up":      since(mc26_4, float, none),
		"shriek":                varint,
	}}
}

var positionSource = choice(pos, seq(entityID, float))

var slotDisplaySlot = slot("slot_display")

func slotDisplay(r *Reader) { r.version.slotDisplays[r.id(slotDisplaySlot)](r) }

func slotDisplays() *bySlot {
	return &bySlot{registry: "slot_display", cases: map[string]field{
		"empty":               none,
		"any_fuel":            none,
		"with_any_potion":     slotDisplay,
		"only_with_component": seq(slotDisplay, id("data_component_type")),
		"item":                id("item"),
		"item_stack":          template,
		"tag":                 since(mc26_3, set("item"), identifier),
		"dyed":                seq(slotDisplay, slotDisplay),
		"smithing_trim":       seq(slotDisplay, slotDisplay, trimPattern),
		"with_remainder":      seq(slotDisplay, slotDisplay),
		"composite":           list(slotDisplay),
	}}
}

var recipeSlot = slot("recipe_display")

func recipe(r *Reader) { r.version.recipes[r.id(recipeSlot)](r) }

func recipes() *bySlot {
	return &bySlot{registry: "recipe_display", cases: map[string]field{
		"crafting_shapeless": seq(list(slotDisplay), slotDisplay, slotDisplay),
		"crafting_shaped":    seq(varint, varint, list(slotDisplay), slotDisplay, slotDisplay),
		"furnace":            seq(times(4, slotDisplay), varint, float),
		"stonecutter":        times(3, slotDisplay),
		"smithing":           times(5, slotDisplay),
	}}
}

var recipeEntry = seq(varint, recipe, natural, id("recipe_book_category"), opt(list(set("item"))))

// endOfMetadata is the index after the last field.
const endOfMetadata = 0xFF

func metadata(r *Reader) {
	for {
		from := r.words()
		if r.U8() == endOfMetadata || r.Err() != nil {
			return
		}
		pick(r, r.VarInt(), r.version.serializers)
		r.join(from)
	}
}

// Metadata checks a packet body that follows an entity id: every field must belong to the type and appear once.
func (r *Reader) Metadata(t registry.ID) error {
	fields := r.version.data.Entities[t].Fields
	var seen [4]uint64
	for {
		index := r.U8()
		if index == endOfMetadata || r.Err() != nil {
			return r.Err()
		}
		if seen[index/64]>>(index%64)&1 != 0 {
			return fmt.Errorf("%w: field %d twice", errMetadata, index)
		}
		seen[index/64] |= 1 << (index % 64)
		serializer := r.VarInt()
		if !hasField(fields, index, serializer) {
			return fmt.Errorf("%w: %s has no field %d of type %d", errMetadata, r.version.data.Entities[t].Key, index, serializer)
		}
		r.version.serializers[serializer](r)
	}
}

func hasField(fields []registry.MetaField, index uint8, serializer int32) bool {
	for i := range fields {
		if fields[i].Index == index && int32(fields[i].Serializer) == serializer {
			return true
		}
	}
	return false
}

var metadataValues = map[string]field{
	"byte":                             byte8,
	"int":                              varint,
	"long":                             varlong,
	"float":                            float,
	"string":                           text8,
	"component":                        text,
	"optional_component":               opt(text),
	"item_stack":                       item,
	"boolean":                          boolean,
	"rotations":                        times(3, float),
	"block_pos":                        pos,
	"optional_block_pos":               opt(pos),
	"direction":                        below(6),
	"optional_living_entity_reference": opt(uuid),
	"block_state":                      state,
	"optional_block_state":             state,
	"particle":                         particle,
	"particles":                        list(particle),
	"villager_data":                    seq(id("villager_type"), id("villager_profession"), varint),
	"optional_unsigned_int":            natural,
	"pose":                             below(18),
	"cat_variant":                      id("cat_variant"),
	"cat_sound_variant":                id("cat_sound_variant"),
	"cow_variant":                      id("cow_variant"),
	"cow_sound_variant":                id("cow_sound_variant"),
	"wolf_variant":                     id("wolf_variant"),
	"wolf_sound_variant":               id("wolf_sound_variant"),
	"frog_variant":                     id("frog_variant"),
	"pig_variant":                      id("pig_variant"),
	"pig_sound_variant":                id("pig_sound_variant"),
	"chicken_variant":                  id("chicken_variant"),
	"chicken_sound_variant":            id("chicken_sound_variant"),
	"zombie_nautilus_variant":          id("zombie_nautilus_variant"),
	"optional_global_pos":              opt(identifier, pos),
	"painting_variant":                 painting,
	"sniffer_state":                    below(7),
	"armadillo_state":                  below(4),
	"copper_golem_state":               below(5),
	"weathering_copper_state":          below(4),
	"vector3":                          times(3, float),
	"quaternion":                       times(4, float),
	"resolvable_profile":               profile,
	"humanoid_arm":                     below(2),
	"dye_color":                        dye,
}

const (
	nodeRoot = iota
	nodeLiteral
	nodeArgument

	nodeKind        = 3
	nodeRedirect    = 8
	nodeSuggestions = 16
	nodeFlags       = 63
)

var (
	argumentSlot   = slot("command_argument_type")
	suggestionSlot = slot("command_suggestion_type")
)

func arguments() *bySlot {
	bounds := func(number field) field {
		return func(r *Reader) {
			flags := r.U8()
			if flags > 3 {
				r.Fail(errFlags)
			}
			for i := range 2 {
				if flags>>i&1 != 0 {
					number(r)
				}
			}
		}
	}
	of := func(registry string) field { return since(mc26_4, id(registry), none) }
	return &bySlot{registry: "command_argument_type", other: none, cases: map[string]field{
		"brigadier:double":       bounds(double),
		"brigadier:float":        bounds(float),
		"brigadier:integer":      bounds(int32s),
		"brigadier:long":         bounds(int64s),
		"brigadier:string":       below(3),
		"double":                 bounds(double),
		"float":                  bounds(float),
		"integer":                bounds(int32s),
		"long":                   bounds(int64s),
		"time":                   since(mc26_4, bounds(int32s), int32s),
		"entity":                 byteBelow(4),
		"score_holder":           boolean,
		"vec2":                   since(mc26_4, boolean, none),
		"vec3":                   since(mc26_4, boolean, none),
		"pattern":                seq(text8, opt(text)),
		"resource":               since(mc26_4, identifier, lookup),
		"resource_key":           identifier,
		"resource_or_tag":        since(mc26_4, identifier, lookup),
		"resource_or_tag_key":    identifier,
		"resource_selector":      since(mc26_4, identifier, lookup),
		"context_float_provider": of("context_key_set"),
		"context_int_provider":   of("context_key_set"),
		"loot_modifier":          of("context_key_set"),
		"loot_predicate":         of("context_key_set"),
		"loot_table":             of("context_key_set"),
		"slot_source":            of("context_key_set"),
	}}
}

// lookup reads the name of a registry that the client looks up while it reads the tree.
func lookup(r *Reader) {
	name := key.Key(r.Identifier())
	if own := r.version.data.Reg[name]; r.Err() == nil && (own == nil || !own.Synced && own.Values != nil) {
		r.Fail(errLookup)
	}
}

func suggestions() *bySlot {
	return &bySlot{registry: "command_suggestion_type", other: none, cases: map[string]field{"literal": list(text8)}}
}

func suggestion(r *Reader) { r.version.suggestions[r.id(suggestionSlot)](r) }

// olderSuggestion is a name that clients have built in.
func olderSuggestion(r *Reader) {
	switch string(r.chars(wire.MaxString)) {
	case "minecraft:ask_server", "minecraft:available_sounds", "minecraft:summonable_entities":
	case "minecraft:post_effects":
		if r.version.protocol < mc26_3 {
			r.Fail(errCommands)
		}
	default:
		r.Fail(errCommands)
	}
}

var suggestedBy = since(mc26_4, suggestion, olderSuggestion)

type node struct {
	kind     uint8
	redirect int32
	children []int32
	visited  uint8
}

// commands reads a tree and follows it as the game does: no loops through children, no links to nowhere.
func commands(r *Reader) {
	nodes := make([]node, r.Count(1<<20, 2))
	for i := range nodes {
		n := &nodes[i]
		flags := r.U8()
		n.kind, n.redirect = flags&nodeKind, -1
		n.children = make([]int32, r.Count(len(nodes), 1))
		for i := range n.children {
			n.children[i] = r.node(len(nodes))
		}
		if flags&nodeRedirect != 0 {
			n.redirect = r.node(len(nodes))
		}
		switch {
		case flags&^nodeFlags != 0 || n.kind > nodeArgument || n.kind != nodeArgument && flags&nodeSuggestions != 0:
			r.Fail(errCommands)
		case n.kind != nodeRoot:
			text8(r)
		}
		if n.kind == nodeArgument && r.Err() == nil {
			r.version.arguments[r.id(argumentSlot)](r)
			if flags&nodeSuggestions != 0 {
				suggestedBy(r)
			}
		}
		if r.Err() != nil {
			return
		}
	}
	root := r.node(len(nodes))
	if r.Err() == nil && (nodes[root].kind != nodeRoot || !acyclic(nodes, root)) {
		r.Fail(errCommands)
	}
}

func (r *Reader) node(count int) int32 {
	i := r.VarInt()
	if i < 0 || int(i) >= count {
		r.Fail(errCommands)
		return 0
	}
	return i
}

func acyclic(nodes []node, i int32) bool {
	const (
		open = 1 + iota
		done
	)
	n := &nodes[i]
	if n.visited == open {
		return false
	}
	if n.visited == done {
		return true
	}
	n.visited = open
	for _, c := range n.children {
		if nodes[c].kind == nodeRoot || !acyclic(nodes, c) {
			return false
		}
	}
	n.visited = done
	return true
}

func stats() *bySlot { return &bySlot{registry: "stat_type", cases: statRegistries} }

func serializers(d *registry.Data) ([]field, error) {
	names := d.Enums["EntityDataSerializer"]
	if len(names) == 0 {
		return nil, errors.New("no names of the entity data types")
	}
	fields := make([]field, len(names))
	for i, name := range names {
		f, ok := metadataValues[name]
		if !ok {
			return nil, fmt.Errorf("no layout of the entity data type %s", name)
		}
		fields[i] = f
	}
	return fields, nil
}
