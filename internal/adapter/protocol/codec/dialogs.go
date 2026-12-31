package codec

import (
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

const (
	widest   = 1024
	tallest  = 512
	mostIcon = 256
)

// dialogs, bodies, inputs and dialogActions hold the shape of every kind by its type. Dialogs are sent as they are written,
// and a client that cannot read one ends the connection, so the server is as strict with them.
var dialogs, bodies, inputs, dialogActions map[string]Shape

func makeDialogs() {
	width := Opt("width", Between(1, widest))
	button := Record(Req("label", checkedText), Opt("tooltip", checkedText), width, Opt("action", kindOf(&dialogActions)))
	columns, narrow, exit := Opt("columns", Between(1, 1<<31-1)), Opt("button_width", Between(1, widest)), Opt("exit_action", button)
	message := Record(Req("contents", checkedText), width)
	icon := func(name string) Field { return Opt(name, Between(1, mostIcon)) }
	bodies = kinds(map[string]Shape{
		"plain_message": message,
		"item": Record(Req("item", dialogItem), Opt("description", Shape{Write: func(e *Encoder, v any) {
			if c, ok := v.(*nbt.Compound); ok && c.Has("contents") {
				message.Write(e, v)
			} else {
				checkText(e, v)
			}
		}}), Opt("show_decorations", Bool), Opt("show_tooltip", Bool), icon("width"), icon("height")),
	})
	label, shown := Req("label", checkedText), Opt("label_visible", Bool)
	inputs = kinds(map[string]Shape{
		"text": Record(label, shown, width, Opt("initial", String), Opt("max_length", Between(1, 1<<31-1)),
			Opt("multiline", Record(Opt("max_lines", Between(1, 1<<31-1)), Opt("height", Between(1, tallest))))).and(checkInitialText),
		"boolean":       Record(label, Opt("initial", Bool), Opt("on_true", String), Opt("on_false", String)),
		"single_option": Record(label, shown, width, Req("options", some(dialogOption))).and(checkOptions),
		"number_range":  Record(label, Opt("label_format", String), width, Req("start", Float), Req("end", Float), Opt("step", Float), Opt("initial", Float)).and(checkRange),
	})
	for name, s := range inputs {
		inputs[name] = Record(Req("key", Shape{Write: checkVariable})).and(s.Write)
	}
	dialogActions = kinds(map[string]Shape{
		"dynamic/run_command": Record(Req("template", Shape{Write: checkTemplate})),
		"dynamic/custom":      Record(Req("id", Identifier), Opt("additions", Compound)),
	})
	for name, s := range clickEvents {
		dialogActions["minecraft:"+name] = s
	}
	dialogs = kinds(map[string]Shape{
		"notice":       Record(Opt("action", button)),
		"confirmation": Record(Req("yes", button), Req("no", button)),
		"multi_action": Record(Req("actions", some(button)), exit, columns),
		"server_links": Record(exit, columns, narrow),
		"dialog_list":  Record(Req("dialogs", Shape{Write: checkDialogs}), exit, columns, narrow),
	})
	common := Record(Req("title", checkedText), Opt("external_title", checkedText), Opt("body", Compact(kindOf(&bodies))), Opt("inputs", List(kindOf(&inputs), 0)),
		Opt("can_close_with_escape", Bool), Opt("pause", Bool), Opt("after_action", Names("close", "none", "wait_for_response")))
	for name, s := range dialogs {
		dialogs[name] = common.and(checkPause).and(s.Write)
	}
}

func kinds(m map[string]Shape) map[string]Shape {
	named := make(map[string]Shape, len(m))
	for name, s := range m {
		named["minecraft:"+name] = s
	}
	return named
}

// kindOf checks a compound by what its type says.
func kindOf(kinds *map[string]Shape) Shape {
	return Shape{Write: func(e *Encoder, v any) {
		c, _ := v.(*nbt.Compound)
		name, _ := c.String("type")
		s, ok := (*kinds)[string(key.Named(name))]
		if !ok {
			e.want("a known type", name)
			return
		}
		s.Write(e, c)
	}}
}

// and checks a value a second time.
func (s Shape) and(check func(*Encoder, any)) Shape {
	return Shape{Write: func(e *Encoder, v any) {
		if s.Write(e, v); e.err == nil {
			check(e, v)
		}
	}}
}

// some is a list that is not empty.
func some(elem Shape) Shape {
	list := List(elem, 0)
	return Shape{Write: func(e *Encoder, v any) {
		if n := item.Length(v); n == 0 {
			e.want("a list that is not empty", v)
		}
		list.Write(e, v)
	}}
}

const (
	itemsByName = 775 // the first protocol in which dialogs name an item without a stack
	mixedLists  = 777 // the first one in which a list has names beside whole dialogs
)

// dialogItem is a stack, or the name of an item.
var dialogItem = Shape{Write: func(e *Encoder, v any) {
	id := v
	if c, ok := v.(*nbt.Compound); ok {
		id, _ = c.Get("id")
		checkShownItem(e, v)
	} else if itemID.Write(e, v); e.codec.data.Version.Protocol < itemsByName {
		e.want("a stack", v)
	}
	if name, _ := id.(string); string(key.Named(name)) == air {
		e.want("an item", id)
	}
}}

// checkDialogs takes a tag, a name, a dialog, or a list of the latter two.
func checkDialogs(e *Encoder, v any) {
	if s, ok := v.(string); ok && strings.HasPrefix(s, "#") {
		e.Tag("minecraft:dialog", key.Key(string(key.Named(s[1:]))))
		return
	}
	if n := item.Length(v); n > 1 && e.codec.data.Version.Protocol < mixedLists {
		_, whole := item.Element(v, 0).(*nbt.Compound)
		for i := range n {
			if _, ok := item.Element(v, i).(*nbt.Compound); ok != whole {
				e.want("only names or only whole dialogs", v)
				return
			}
		}
	}
	Compact(Shape{Write: checkDialog}).Write(e, v)
}

// checkDialog also takes a whole dialog from the server.
func checkDialog(e *Encoder, v any) {
	if _, ok := v.(*nbt.Compound); !ok || e.strict {
		ID("minecraft:dialog").Write(e, v)
		return
	}
	at := len(e.B)
	kindOf(&dialogs).Write(e, v)
	e.B = e.B[:at]
}

func checkPause(e *Encoder, v any) {
	c := v.(*nbt.Compound)
	after, _ := c.String("after_action")
	if pause, ok := c.Get("pause"); after == "none" {
		if n, _ := number(pause); !ok || n != 0 {
			e.want("another after_action, because this one never ends the pause", after)
		}
	}
}

func checkVariable(e *Encoder, v any) {
	if s, ok := v.(string); !ok || strings.ContainsFunc(s, func(r rune) bool {
		return r != '_' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z')
	}) {
		e.want("a key of letters, digits and underscores", v)
	}
}

// checkTemplate wants a command with at least one variable such as $(name).
func checkTemplate(e *Encoder, v any) {
	rest, _ := v.(string)
	for n := 0; ; n++ {
		_, after, found := strings.Cut(rest, "$(")
		if !found {
			if n == 0 {
				e.want("a template with a variable", v)
			}
			return
		}
		name, last, closed := strings.Cut(after, ")")
		if !closed {
			e.want("a template with closed variables", v)
			return
		}
		checkVariable(e, name)
		rest = last
	}
}

func checkInitialText(e *Encoder, v any) {
	const usual = 32
	c := v.(*nbt.Compound)
	most, ok := c.Int64("max_length")
	if !ok {
		most = usual
	}
	if initial, _ := c.String("initial"); int64(text.Units(initial)) > most {
		e.want("a shorter text at the start", initial)
	}
}

// dialogOption is a value, or one with a text for it.
var dialogOption = Shape{Write: func(e *Encoder, v any) {
	if _, ok := v.(string); !ok {
		Record(Req("id", String), Opt("display", checkedText), Opt("initial", Bool)).Write(e, v)
	}
}}

func checkOptions(e *Encoder, v any) {
	options, _ := v.(*nbt.Compound).Get("options")
	n := item.Length(options)
	chosen := 0
	for i := range n {
		if c, ok := item.Element(options, i).(*nbt.Compound); ok {
			if initial, _ := c.Get("initial"); initial != nil {
				if b, _ := number(initial); b != 0 {
					chosen++
				}
			}
		}
	}
	if chosen > 1 {
		e.want("one option at the start", options)
	}
}

func checkRange(e *Encoder, v any) {
	c := v.(*nbt.Compound)
	from, _ := c.Float64("start")
	to, _ := c.Float64("end")
	if step, ok := c.Float64("step"); ok && step <= 0 {
		e.want("a step above zero", step)
	}
	if initial, ok := c.Float64("initial"); ok && (initial < min(from, to) || initial > max(from, to)) {
		e.want("a start within the range", initial)
	}
}
