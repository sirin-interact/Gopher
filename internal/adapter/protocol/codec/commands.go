package codec

import (
	"fmt"
	"math"

	"github.com/sirin-interact/gopher/internal/app/out"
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

func commands(e *Encoder, m *out.Commands) {
	e.VarInt(int32(len(m.Nodes)))
	for i := range m.Nodes {
		if e.command(&m.Nodes[i]); e.err != nil {
			e.err = fmt.Errorf("command node %d %q: %w", i, m.Nodes[i].Name, e.err)
			return
		}
	}
	e.VarInt(m.Root)
}

func (e *Encoder) command(n *out.CommandNode) {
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
	e.argument(&n.Parser)
	switch {
	case !suggests:
	case n.AskServer:
		e.Named(suggestionTypes, "ask_server")
	default:
		e.Named(suggestionTypes, "literal")
		e.VarInt(int32(len(n.Literals)))
		for _, s := range n.Literals {
			e.String(s)
		}
	}
}

func (e *Encoder) argument(p *out.Parser) {
	e.Named(argumentTypes, string(p.Type))
	switch p.Type {
	case "minecraft:integer", "minecraft:time":
		bounds(e, p, func(v float64) { e.I32(int32(clamp(v, math.MinInt32, math.MaxInt32))) })
	case "minecraft:long":
		bounds(e, p, func(v float64) { e.I64(clamp(v, math.MinInt64, math.MaxInt64)) })
	case "minecraft:float":
		bounds(e, p, func(v float64) { e.F32(float32(v)) })
	case "minecraft:double":
		bounds(e, p, e.F64)
	case "minecraft:entity":
		e.U8(p.Flags)
	case "minecraft:score_holder", "minecraft:vec2", "minecraft:vec3":
		e.Bool(p.Flags != 0)
	case "minecraft:resource", "minecraft:resource_or_tag", "minecraft:resource_selector":
		e.Key(p.Registry)
	case "minecraft:context_float_provider", "minecraft:context_int_provider", "minecraft:loot_modifier",
		"minecraft:loot_predicate", "minecraft:loot_table", "minecraft:slot_source":
		e.Named(contextKeySets, string(p.Registry))
	case "minecraft:pattern":
		e.want("an argument type with a layout", p.Type)
	}
}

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
