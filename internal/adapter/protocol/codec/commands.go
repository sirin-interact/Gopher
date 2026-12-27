package codec

import (
	"cmp"
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	argumentTypes   = "minecraft:command_argument_type"
	suggestionTypes = "minecraft:command_suggestion_type"
	contextKeySets  = "minecraft:context_key_set"
)

const (
	nodeExecutable = 1 << (iota + 2)
	nodeRedirect
	nodeSuggestions
	nodeRestricted

	nodeArgument = 2
)

// commandForm writes the two parts of an argument that depend on the version.
type commandForm struct {
	argument   func(*Encoder, *out.Parser)
	suggestion func(*Encoder, *out.CommandNode)
}

func commands(form commandForm) func(*Encoder, *out.Commands) {
	return func(e *Encoder, m *out.Commands) {
		e.VarInt(int32(len(m.Nodes)))
		for i := range m.Nodes {
			if e.command(&m.Nodes[i], form); e.err != nil {
				e.err = fmt.Errorf("command node %d %q: %w", i, m.Nodes[i].Name, e.err)
				return
			}
		}
		e.VarInt(m.Root)
	}
}

func (e *Encoder) command(n *out.CommandNode, form commandForm) {
	flags := n.Kind & 3
	suggests := n.Kind == nodeArgument && (n.AskServer || len(n.Literals) > 0)
	if n.Executable {
		flags |= nodeExecutable
	}
	if n.Redirect >= 0 {
		flags |= nodeRedirect
	}
	if suggests {
		flags |= nodeSuggestions
	}
	if n.Restricted {
		flags |= nodeRestricted
	}
	e.U8(flags)
	e.VarInts(n.Children)
	if n.Redirect >= 0 {
		e.VarInt(n.Redirect)
	}
	if n.Kind == 0 {
		return
	}
	e.String(n.Name)
	if n.Kind != nodeArgument {
		return
	}
	if form.argument(e, &n.Parser); suggests {
		form.suggestion(e, n)
	}
}

func (e *Encoder) suggestion(n *out.CommandNode) {
	if n.AskServer {
		e.Named(suggestionTypes, "ask_server")
		return
	}
	e.Named(suggestionTypes, "literal")
	e.VarInt(int32(len(n.Literals)))
	for _, s := range n.Literals {
		e.String(s)
	}
}

func (e *Encoder) argument(p *out.Parser) {
	e.Named(argumentTypes, string(p.Type))
	switch p.Type {
	case "minecraft:time":
		e.wholeBounds(p)
	case "minecraft:vec2", "minecraft:vec3":
		e.Bool(p.Flags != 0)
	case "minecraft:context_float_provider", "minecraft:context_int_provider", "minecraft:loot_modifier",
		"minecraft:loot_predicate", "minecraft:loot_table", "minecraft:slot_source":
		e.Named(contextKeySets, string(p.Registry))
	case "minecraft:pattern":
		e.want("an argument type with a layout", p.Type)
	default:
		e.properties(p)
	}
}

// Kinds of brigadier:string.
const (
	oneWord = iota
	quotable
	restOfLine
)

// brigadier writes arguments as versions before 26.4 do, some under another name.
func brigadier(teamColor string) func(*Encoder, *out.Parser) {
	names := map[key.Key]string{
		"minecraft:bool":          "brigadier:bool",
		"minecraft:integer":       "brigadier:integer",
		"minecraft:long":          "brigadier:long",
		"minecraft:float":         "brigadier:float",
		"minecraft:double":        "brigadier:double",
		"minecraft:word":          "brigadier:string",
		"minecraft:quoted_string": "brigadier:string",
		"minecraft:greedy_string": "brigadier:string",
		"minecraft:team_color":    teamColor,
	}
	return func(e *Encoder, p *out.Parser) {
		e.Named(argumentTypes, cmp.Or(names[p.Type], string(p.Type)))
		switch p.Type {
		case "minecraft:word":
			e.VarInt(oneWord)
		case "minecraft:quoted_string":
			e.VarInt(quotable)
		case "minecraft:greedy_string":
			e.VarInt(restOfLine)
		case "minecraft:time":
			least := math.Inf(-1)
			if p.Min != nil {
				least = *p.Min
			}
			e.whole(least)
		default:
			e.properties(p)
		}
	}
}

// askServer stands for every kind of suggestion before 26.4.
func askServer(e *Encoder, _ *out.CommandNode) { e.Key("minecraft:ask_server") }

// properties writes what follows the argument types that never changed.
func (e *Encoder) properties(p *out.Parser) {
	switch p.Type {
	case "minecraft:integer":
		e.wholeBounds(p)
	case "minecraft:long":
		bounds(e, p, func(v float64) { e.I64(clamp(v, math.MinInt64, math.MaxInt64)) })
	case "minecraft:float":
		bounds(e, p, func(v float64) { e.F32(float32(v)) })
	case "minecraft:double":
		bounds(e, p, e.F64)
	case "minecraft:entity":
		e.U8(p.Flags)
	case "minecraft:score_holder":
		e.Bool(p.Flags != 0)
	case "minecraft:resource", "minecraft:resource_or_tag", "minecraft:resource_selector",
		"minecraft:resource_key", "minecraft:resource_or_tag_key": // the last two are gone in 26.4
		e.Key(p.Registry)
	}
}

func (e *Encoder) whole(v float64) { e.I32(int32(clamp(v, math.MinInt32, math.MaxInt32))) }

func (e *Encoder) wholeBounds(p *out.Parser) { bounds(e, p, e.whole) }

func bounds(e *Encoder, p *out.Parser, write func(float64)) {
	e.U8(uint8(flag(p.Min != nil) | flag(p.Max != nil)<<1))
	if p.Min != nil {
		write(*p.Min)
	}
	if p.Max != nil {
		write(*p.Max)
	}
}

func clamp(v float64, lo, hi int64) int64 {
	switch {
	case v <= float64(lo):
		return lo
	case v >= float64(hi):
		return hi
	}
	return int64(v)
}
