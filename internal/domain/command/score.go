package command

import (
	"slices"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

type named struct {
	kind  key.Key
	names func() []string
}

// Objective and Team accept the name of one on the scoreboard, whether or not it exists. The value is a string, and names lists
// those that exist.
func Objective(names func() []string) Type { return named{"minecraft:objective", names} }
func Team(names func() []string) Type      { return named{"minecraft:team", names} }

func (n named) Spec() Spec { return Spec{Type: n.kind} }

func (named) parse(r *Reader, _ Source) (any, *Error) { return r.word(), nil }

func (n named) suggest(c *Completion) { c.Words(n.names()...) }

type criterion struct {
	data  *registry.Data
	names func() []string
}

// Criterion accepts what an objective counts. The value is a scoreboard.Criterion.
func Criterion(d *registry.Data) Type {
	return criterion{d, func() []string { return scoreboard.Names(d) }}
}

func (criterion) Spec() Spec { return Spec{Type: "minecraft:objective_criteria"} }

func (x criterion) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	word := r.while(notSpace)
	c, ok := scoreboard.Known(x.data, word)
	if !ok {
		return nil, r.failAt(start, "argument.criteria.invalid", word)
	}
	return c, nil
}

func (x criterion) suggest(c *Completion) { c.Words(x.names()...) }

// DisplaySlot accepts a place for an objective. The value is the number of a scoreboard.Slot as uint8.
func DisplaySlot() Type {
	var names []string
	for s := range scoreboard.Slots {
		names = append(names, s.String())
	}
	return choice{name: "minecraft:scoreboard_slot", values: names, key: "argument.scoreboardDisplaySlot.invalid"}
}

// NoColor is the word for a team without a colour.
const NoColor = "reset"

// TeamColor accepts a colour. The value is its number as uint8, or len(scoreboard.Colors) for none, which only old versions have.
func TeamColor(old bool) Type {
	names := slices.Clone(scoreboard.Colors[:])
	if old {
		names = append(names, NoColor)
	}
	return choice{name: "minecraft:team_color", values: names, key: "argument.color.invalid"}
}

// Owners are those who have scores: a selector, a name that nobody needs to have, or everybody with a score.
type Owners struct {
	Name string
	Who  *Selector
	All  bool
}

type owners struct {
	data *registry.Data
	many bool
}

// ScoreHolder accepts one owner of scores, ScoreHolders any number of them. The value is Owners.
func ScoreHolder(d *registry.Data) Type  { return owners{d, false} }
func ScoreHolders(d *registry.Data) Type { return owners{d, true} }

func (o owners) Spec() Spec {
	s := Spec{Type: "minecraft:score_holder"}
	if o.many {
		s.Flags = 1
	}
	return s
}

func (o owners) parse(r *Reader, src Source) (any, *Error) {
	if r.peek() == '@' {
		p := selectorReader{Reader: r, data: o.data}
		if failure := p.read(maySelect(src)); failure != nil {
			return nil, failure
		}
		if !o.many && !p.out.Single() {
			return nil, r.fail("argument.entity.toomany")
		}
		return Owners{Who: &p.out}, nil
	}
	name := r.while(notSpace)
	return Owners{Name: name, All: name == "*"}, nil
}

func (o owners) suggest(c *Completion) { suggestSelector(c, o.data) }

type operation struct{}

// Operation accepts what to do with two scores. The value is the sign as a string.
func Operation() Type { return operation{} }

var operations = []string{"=", "+=", "-=", "*=", "/=", "%=", "<", ">", "><"}

func (operation) Spec() Spec { return Spec{Type: "minecraft:operation"} }

func (operation) parse(r *Reader, _ Source) (any, *Error) {
	sign := r.while(notSpace)
	if !slices.Contains(operations, sign) {
		return nil, Fail("arguments.operation.invalid")
	}
	return sign, nil
}

func (operation) suggest(c *Completion) { c.Words(operations...) }

type component struct{}

// Component accepts a text in the form of NBT. The value is a text.Text.
func Component() Type { return component{} }

func (component) Spec() Spec { return Spec{Type: "minecraft:component"} }

func (component) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	v, failure := readTag(r)
	if failure != nil {
		return nil, failure
	}
	if reason := badText(v); reason != "" {
		return nil, r.failAt(start, "argument.component.invalid", reason)
	}
	return text.Text{Value: v}, nil
}

func (component) suggest(*Completion) {}

// contents are the keys of which a text needs one.
var contents = [...]string{"text", "translate", "keybind", "score", "selector", "nbt", "sprite", "player", "object"}

// IsText reports whether clients would understand a value as a text.
func IsText(v any) bool { return badText(v) == "" }

// badText says why clients would not understand a value as a text, or returns nothing.
func badText(v any) string {
	switch v := v.(type) {
	case string:
		return ""
	case *nbt.List:
		if v.Len() == 0 {
			return "List must have contents"
		}
		for _, part := range v.Items {
			if reason := badText(part); reason != "" {
				return reason
			}
		}
		return ""
	case *nbt.Compound:
		if inner := nbt.Unwrap(v); inner != any(v) {
			return badText(inner)
		}
		if !slices.ContainsFunc(contents[:], v.Has) {
			return "No matching codec found"
		}
		if s, ok := v.Get("text"); ok {
			if _, ok = s.(string); !ok {
				return "Not a string"
			}
		}
		if extra, ok := v.List("extra"); ok {
			if reason := badText(extra); reason != "" {
				return reason
			}
		}
		return badStyle(v)
	}
	return "Not a text"
}

func badStyle(c *nbt.Compound) string {
	switch color, ok := c.Get("color"); color := color.(type) {
	case nil:
	case string:
		if !validColor(color) {
			return "Invalid color name: " + color
		}
	default:
		if ok {
			return "Not a string"
		}
	}
	return ""
}

func validColor(s string) bool {
	if len(s) != 7 || s[0] != '#' {
		return slices.Contains(scoreboard.Colors[:], s)
	}
	for _, c := range []byte(s[1:]) {
		if !digit(c) && (c < 'a' || c > 'f') && (c < 'A' || c > 'F') {
			return false
		}
	}
	return true
}

type style struct{}

// Style accepts the look of a text as a compound. The value is a *nbt.Compound.
func Style() Type { return style{} }

func (style) Spec() Spec { return Spec{Type: "minecraft:style"} }

func (style) parse(r *Reader, _ Source) (any, *Error) {
	start := r.pos
	v, failure := readTag(r)
	if failure != nil {
		return nil, failure
	}
	c, ok := v.(*nbt.Compound)
	if !ok {
		return nil, r.failAt(start, "argument.style.invalid", "Not a map: "+nbt.Sorted(v))
	}
	if reason := badStyle(c); reason != "" {
		return nil, r.failAt(start, "argument.style.invalid", reason)
	}
	return c, nil
}

func (style) suggest(*Completion) {}
