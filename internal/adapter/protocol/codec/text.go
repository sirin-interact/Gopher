package codec

import (
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

var errUnchecked = errors.New("content from a client that cannot be checked")

// Text is a chat component: a string, a list of components or a compound.
var Text = Shape{writeText, readText}

func writeText(e *Encoder, v any) {
	if checkText(e, v); !e.strict && e.err == nil {
		e.NBT(v)
	}
}

func readText(d *Decoder) any {
	v := d.NBT()
	if d.untrusted {
		d.fits(Shape{Write: writeText}, v)
	}
	return v
}

func init() {
	// Assigned here because these shapes contain text themselves.
	clickEvents = map[string]Shape{
		"open_url":          Record(Req("url", webAddress)),
		"run_command":       Record(Req("command", chatLine)),
		"suggest_command":   Record(Req("command", chatLine)),
		"show_dialog":       Record(Req("dialog", Shape{Write: checkDialog})),
		"change_page":       Record(Req("page", Between(1, 1<<31-1))),
		"copy_to_clipboard": Record(Req("value", word)),
		"custom":            Record(Req("id", Identifier)),
	}
	hoverEvents = map[string]Shape{
		"show_text":   Record(Req("value", checkedText)),
		"show_item":   {Write: checkShownItem},
		"show_entity": Record(Req("id", ID(entityTypes)), Req("uuid", Shape{Write: checkUUID}), Opt("name", checkedText)),
	}
	styles = map[string]Shape{
		"color": textColor, "shadow_color": {Write: checkShadow}, "insertion": word, "font": Identifier,
		"bold": Bool, "italic": Bool, "underlined": Bool, "strikethrough": Bool, "obfuscated": Bool,
		"click_event": {Write: checkEvent(clickEvents)}, "hover_event": {Write: checkEvent(hoverEvents)}, "extra": {Write: checkTexts},
	}
	contents = []content{
		{"text", String, nil},
		{"translate", String, map[string]Shape{"fallback": String, "with": {Write: checkArguments}}},
		{"keybind", String, nil},
		{"score", Record(Req("name", String), Req("objective", String)), nil},
		{"sprite", Identifier, map[string]Shape{"atlas": Identifier, "object": only("atlas"), "fallback": Text}},
		{"player", profile, map[string]Shape{"hat": Bool, "object": only("player"), "fallback": Text}},
	}
}

// content is one of the things a text can consist of: the field that makes it one, and those that may accompany it.
type content struct {
	field  string
	shape  Shape
	others map[string]Shape
}

var (
	clickEvents, hoverEvents, styles map[string]Shape

	contents []content

	word        = Shape{Write: checkWord}
	textColor   = Shape{Write: checkColor}
	chatLine    = Shape{Write: checkChatLine}
	webAddress  = Shape{Write: checkAddress}
	checkedText = Shape{Write: checkText} // part of a text that is written as a whole
)

// checkText accepts only what every client can parse. From clients it refuses some valid text, such as unresolved selectors,
// and all unknown fields, because clients try to make sense of some of them.
func checkText(e *Encoder, v any) {
	switch v := v.(type) {
	case string:
	case *nbt.List:
		checkTexts(e, v)
	case *nbt.Compound:
		if !e.strict {
			checkForm(e, v)
			return
		}
		i := slices.IndexFunc(contents, func(c content) bool { return v.Has(c.field) })
		if i < 0 {
			e.Fail(errUnchecked)
			return
		}
		for name, x := range v.All() {
			s, ok := contents[i].others[name]
			if name == contents[i].field {
				s, ok = contents[i].shape, true
			} else if !ok {
				s, ok = styles[name]
			}
			if !ok {
				e.Fail(errUnchecked)
				return
			}
			s.Write(e, x)
		}
	default:
		e.want("text", v)
	}
}

// forms are the fields that make a compound a text. All but the last two are strings.
var forms = []string{"text", "translate", "keybind", "selector", "nbt", "sprite", "score", "player"}

// checkForm trusts the server with everything but the form and the style of a text, because its files and plugins may use more than checkText knows.
func checkForm(e *Encoder, c *nbt.Compound) {
	i := slices.IndexFunc(forms, c.Has)
	if i < 0 {
		e.want("text", c)
		return
	}
	if v, _ := c.Get(forms[i]); i < len(forms)-2 {
		if _, ok := v.(string); !ok {
			e.want(forms[i]+" to be a string", v)
		}
	}
	if with, ok := c.Get("with"); ok && forms[i] == "translate" {
		checkArguments(e, with)
	}
	at := len(e.B)
	for name, x := range c.All() {
		if s, ok := styles[name]; ok && e.err == nil {
			s.Write(e, x)
		}
	}
	e.B = e.B[:at] // the text is sent as it is
}

func checkTexts(e *Encoder, v any) {
	at, n := elements(v)
	if n < 1 {
		e.want("a list of texts", v)
	}
	for i := 0; i < n && e.err == nil; i++ {
		checkText(e, at(i))
	}
}

func checkArguments(e *Encoder, v any) {
	at, n := elements(v)
	if n < 0 {
		e.want("a list of arguments", v)
	}
	for i := 0; i < n && e.err == nil; i++ {
		if _, ok := nbt.AsFloat64(at(i)); !ok {
			checkText(e, at(i))
		}
	}
}

func checkEvent(events map[string]Shape) func(*Encoder, any) {
	return func(e *Encoder, v any) {
		c, _ := v.(*nbt.Compound)
		action, _ := c.String("action")
		s, ok := events[action]
		if !ok {
			e.want("a known action", action)
			return
		}
		s.Write(e, c)
	}
}

func checkShownItem(e *Encoder, v any) {
	c, _ := v.(*nbt.Compound)
	id, _ := c.Get("id")
	itemID.Write(e, id)
	if count, ok := c.Get("count"); ok {
		Between(1, 99).Write(e, count)
	}
	components, ok := c.Get("components")
	if e.strict && (ok || id == "air" || id == air) {
		e.Fail(errUnchecked)
		return
	}
	patch, isCompound := components.(*nbt.Compound)
	if ok && !isCompound {
		e.want("components", components)
	}
	e.persistentPatch(patch)
}

// checkUUID also takes text from the server.
func checkUUID(e *Encoder, v any) {
	if s, ok := v.(string); ok && !e.strict {
		if _, ok := command.ParseUUID(s); ok {
			return
		}
	}
	UUID.Write(e, v)
}

// checkDialog also takes a whole dialog from the server.
func checkDialog(e *Encoder, v any) {
	if _, ok := v.(*nbt.Compound); !ok || e.strict {
		ID("minecraft:dialog").Write(e, v)
	}
}

func checkWord(e *Encoder, v any) {
	if _, ok := v.(string); !ok {
		e.want("a string", v)
	}
}

func only(s string) Shape {
	return Shape{Write: func(e *Encoder, v any) {
		if v != s {
			e.want(s, v)
		}
	}}
}

func checkShadow(e *Encoder, v any) {
	if l, ok := v.(*nbt.List); ok && l.Len() != 4 {
		e.want("four parts of a colour", v)
	}
	Color.Write(e, v)
}

var namedColors = map[string]bool{
	"black": true, "dark_blue": true, "dark_green": true, "dark_aqua": true, "dark_red": true, "dark_purple": true, "gold": true, "gray": true,
	"dark_gray": true, "blue": true, "green": true, "aqua": true, "red": true, "light_purple": true, "yellow": true, "white": true,
}

func checkColor(e *Encoder, v any) {
	s, _ := v.(string)
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		if _, err := strconv.ParseUint(hex, 16, 24); err == nil {
			return
		}
	}
	if !namedColors[s] {
		e.want("a colour", v)
	}
}

func checkChatLine(e *Encoder, v any) {
	s, ok := v.(string)
	if !ok || strings.ContainsFunc(s, func(r rune) bool { return r < ' ' || r == 0x7F || r == '§' }) {
		e.want("a chat line", v)
	}
}

func checkAddress(e *Encoder, v any) {
	s, _ := v.(string)
	if !e.strict {
		if !text.IsWebAddress(s) {
			e.want("an address with http or https", v)
		}
		return
	}
	rest, web := strings.CutPrefix(s, "https://")
	if !web {
		rest, web = strings.CutPrefix(s, "http://")
	}
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~:/?&=+,;!$()*@"
	if !web || rest == "" || strings.Trim(rest, safe) != "" || strings.Contains(rest, "//") {
		e.Fail(errUnchecked)
	}
}
