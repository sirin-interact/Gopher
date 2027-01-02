package loot

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

// What a command names or writes out may only ask for what is given, by the names in the contexts of loot tables, or for
// anything when that is nil. With it, that is the only mistake reported, because files with others are used as far as they go.

// written returns what a command names in a folder of the datapacks or writes out, and who reads it.
func (t *Tables) written(v any, folder string, given []string) (p parser, n datafile.Node, err error) {
	p = t.parser
	if p.given = given; given != nil {
		p.lacks = new(error)
	}
	switch name := v.(type) {
	case key.Key:
		n, err = p.file(folder, name)
		return p, n, err
	case string: // the name of a file or a tag
	default:
		p.form = t.lines
	}
	return p, datafile.Of(v), nil
}

// Read returns the table that a command names or writes out.
func (t *Tables) Read(v any, given ...string) (*Table, error) {
	if name, ok := v.(key.Key); ok && given == nil {
		return t.Table(name)
	}
	p, n, err := t.written(v, "loot_table", given)
	if err != nil {
		return nil, err
	}
	if !n.IsObject() {
		return nil, errors.New("want an object")
	}
	table := p.table(n)
	return table, p.mistake(n)
}

// Several reads tables that a file names or writes out, or a tag of them. Each is a key.Key or a *Table.
func (t *Tables) Several(n datafile.Node) (list []any) {
	if n.IsText() && strings.HasPrefix(n.Text(), "#") {
		for _, name := range t.tagged(n, "loot_table", n.Key()[1:]) {
			list = append(list, key.Key(name))
		}
		return list
	}
	for _, x := range n.List() {
		if x.IsObject() {
			p := t.parser
			list = append(list, p.table(x))
			continue
		}
		if strings.HasPrefix(x.Text(), "#") {
			x.Failf("a tag has to be alone")
		}
		list = append(list, x.Key())
	}
	return list
}

// Predicate returns the condition that a command names or writes out.
func (t *Tables) Predicate(v any, given ...string) (func(*Context) bool, error) {
	if name, ok := v.(key.Key); ok {
		v = string(name)
	}
	p, n, _ := t.written(v, "predicate", given)
	holds := p.condition(n)
	return holds, p.mistake(n)
}

// BlockTest reports whether the block at a place is one of those that a component names.
type BlockTest func(World, geom.BlockPos) bool

// Blocks returns the test of a component such as can_break, which is one condition or a list of which any may fit.
func (t *Tables) Blocks(v any) (BlockTest, error) {
	n, p := datafile.Of(v), t.parser
	var tests []BlockTest
	for _, one := range n.List() {
		tests = append(tests, p.blockTest(one))
	}
	return func(w World, at geom.BlockPos) bool {
		return slices.ContainsFunc(tests, func(test BlockTest) bool { return test(w, at) })
	}, n.Err()
}

// Key returns the condition about an item that opens a lock.
func (t *Tables) Key(v any) (func(item.Stack) bool, error) {
	n := datafile.Of(v)
	fits := t.Item(n)
	return fits, n.Err()
}

// Number returns a number that a command writes out, or names in a folder of the datapacks, whole and as a fraction. They give 0
// and the reason when it cannot be worked out.
func (t *Tables) Number(v any, folder string, given ...string) (whole func(*Context) (int32, error), real func(*Context) (float32, error), err error) {
	p, n, err := t.written(v, folder, given)
	if err != nil {
		return nil, nil, err
	}
	read := p.fraction
	if folder == intFolder {
		read = p.whole
	}
	value := read(n)
	return func(x *Context) (int32, error) { return try(x, value.whole) }, func(x *Context) (float32, error) { return try(x, value.real) }, p.mistake(n)
}

// Modifier returns what changes stacks, which a command names or writes out.
func (t *Tables) Modifier(v any, given ...string) (func(*Context, item.Stack) item.Stack, error) {
	p, n, err := t.written(v, "item_modifier", given)
	if err != nil {
		return nil, err
	}
	apply := p.modifiers(n)
	if apply == nil {
		apply = unchanged
	}
	return apply, p.mistake(n)
}

// Slots returns the source of slots that a command names or writes out.
func (t *Tables) Slots(v any, given ...string) (Slots, error) {
	p, n, err := t.written(v, "slot_source", given)
	if err != nil {
		return nil, err
	}
	from := p.slotSource(n)
	return from, p.mistake(n)
}

// entityParameters are the names that contexts have for the entities a document asks about.
var entityParameters = map[string]string{
	"this": "this_entity", "attacker": "attacking_entity", "direct_attacker": "direct_attacking_entity", "attacking_player": "last_damage_player",
	"target_entity": "target_entity", "interacting_entity": "interacting_entity",
}

const noCommandTables = 779 // first protocol in which a table of the type command is as any other

// tableValues are the values that places have, by the type of the loot tables for them, with a mark for those that are always there.
// Other tables may ask for anything.
var tableValues = map[string]string{
	"advancement_entity": "!origin !this_entity", "advancement_reward": "!origin !this_entity", "chest": "!origin this_entity", "equipment": "!origin !this_entity",
	"gift": "!origin !this_entity", "selector": "!origin !this_entity", "command": "!origin this_entity", "barter": "!this_entity", "empty": "",
	"archaeology": "!origin !this_entity !tool", "fishing": "!origin this_entity !tool", "shearing": "!origin !this_entity !tool", "vault": "!origin this_entity tool",
	"advancement_location": "!origin !this_entity !tool !block_state block_entity", "block": "!origin this_entity !tool !block_state block_entity explosion_radius",
	"block_use": "!origin !this_entity !block_state", "block_interact": "!origin interacting_entity tool !block_state block_entity",
	"entity":          "!origin !this_entity attacking_entity direct_attacking_entity !damage_source last_damage_player",
	"entity_interact": "!target_entity interacting_entity !tool",
}

// rareTableValues are those of the types that no table of the game has. Only 26.4 is known to check them all.
var rareTableValues = map[string]string{
	"villager_trade": "!origin !this_entity !additional_cost_component_allowed", "hit_block": "!origin !this_entity !block_state !enchantment_level",
	"enchanted_damage": "!origin !this_entity attacking_entity direct_attacking_entity !damage_source !enchantment_level", "enchanted_item": "!tool !enchantment_level",
	"enchanted_entity": "!origin !this_entity !enchantment_level", "enchanted_location": "!origin !this_entity !enchantment_level !enchantment_active",
	"command_compute_default": "!origin this_entity", "command_modifier": "!origin this_entity", "command_predicate": "!origin this_entity",
	"command_compute_entity": "!origin this_entity !target_entity", "command_compute_position": "!origin this_entity !block_state block_entity",
	"command_slot_source": "!origin this_entity !container", "container_process": "!origin !block_state !block_entity !container",
}

func (t *Tables) valuesOf(kind string) (values string, known bool) {
	if values, known = tableValues[kind]; t.items.Data.Version.Protocol < noCommandTables {
		return values, known
	}
	if kind == "command" {
		return "", false
	}
	return cmp.Or(values, rareTableValues[kind]), known || rareTableValues[kind] != ""
}

// Values returns what a table may ask for, with an exclamation mark in front of what has to be there. known is false when it may ask
// for anything.
func (t *Tables) Values(name key.Key) (values []string, known bool) {
	table, err := t.Table(name)
	if err != nil {
		return nil, false
	}
	all, known := t.valuesOf(table.kind)
	return strings.Fields(all), known
}

func kindOf(table datafile.Node) string {
	if of := table.Field("type"); of.Present() {
		return bare(of.Name())
	}
	return ""
}

// check warns of a table that asks for what its kind does not have. It is used all the same.
func (t *Tables) check(name key.Key, n datafile.Node) {
	given, known := t.valuesOf(kindOf(n))
	if t.Warn == nil || !known {
		return
	}
	p := t.parser
	p.given, p.lacks, p.picky = strings.Fields(strings.ReplaceAll(given, "!", "")), new(error), true
	if p.table(n); *p.lacks != nil {
		t.Warn(fmt.Errorf("loot table %s: %w", name, *p.lacks))
	}
}

// need notes a mistake when nothing with a name is given.
func (p *parser) need(n datafile.Node, name string) {
	if p.given != nil && !slices.Contains(p.given, name) {
		p.lack(n, "there is no "+name+" here")
	}
}

func (p *parser) lack(n datafile.Node, what string) {
	alone := n.Apart()
	n.Failf("%s", what)
	if alone.Failf("%s", what); *p.lacks == nil {
		*p.lacks = alone.Err()
	}
}

// hopeless reports whether a condition can never hold, because it is about something that is not given.
func (p *parser) hopeless(n datafile.Node) bool {
	never := p.fate(n) == doomed
	if never && p.picky {
		p.lack(n, "this never holds here")
	}
	return never
}

func (p *parser) mistake(n datafile.Node) error {
	if p.lacks != nil {
		return *p.lacks
	}
	return n.Err()
}

// entity reads which entity something is about. A condition uses entityOf instead, for it fails when there is none.
func (p *parser) entity(n datafile.Node) func(*Context) Entity {
	if name, ok := entityParameters[n.Text()]; ok {
		p.need(n, name)
	}
	return entityOf(n)
}

// under reads what counts only while a condition holds. When that never happens, because the condition is about something that is
// not given, the rest may ask for anything.
func (p *parser) under(condition datafile.Node, read func()) {
	given := p.given
	if p.hopeless(condition) {
		p.given = nil
	}
	read()
	p.given = given
}

// fate is what is known about a condition before anybody asks. One about something that is not given can never hold.
type fate int8

const (
	doomed fate = iota - 1
	open
	certain
)

func (p *parser) fate(n datafile.Node) (f fate) {
	if p.given == nil {
		return open
	}
	if n.IsText() {
		q := *p // these files count where the condition itself is read
		q.include("predicate", n, func(p *parser, doc datafile.Node) { f = p.fate(doc) })
		return f
	}
	if n.IsList() && p.picky { // as in files up to 26.2
		f = certain
		for _, term := range p.several(n, "predicate") {
			f = min(f, p.fate(term))
		}
		return f
	}
	if !n.IsObject() {
		return open
	}
	name := ""
	switch p.kind(n, "condition") {
	case "minecraft:all_of":
		f = certain
		for _, term := range p.several(n.Field("terms"), "predicate") {
			f = min(f, p.fate(term))
		}
		return f
	case "minecraft:any_of":
		f = doomed
		for _, term := range p.several(n.Field("terms"), "predicate") {
			f = max(f, p.fate(term))
		}
		return f
	case "minecraft:inverted":
		return -p.fate(n.Field("term"))
	case "minecraft:killed_by_player":
		name = "last_damage_player"
	case "minecraft:match_tool":
		name = "tool"
	case "minecraft:match_block", "minecraft:block_state_property":
		name = "block_state"
	case "minecraft:location_check":
		name = "origin"
	case "minecraft:damage_source_properties":
		name = "damage_source"
	case "minecraft:enchantment_active_check":
		name = "enchantment_active"
	case "minecraft:entity_properties", "minecraft:entity_scores":
		name = entityParameters[n.Field("entity").Text()]
	}
	if name != "" && !slices.Contains(p.given, name) {
		return doomed
	}
	return open
}
