package codec

import (
	"errors"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

var errUnchecked = errors.New("content from a client that cannot be checked")

// Text is a chat component: a string, a list of components or a compound.
var Text = Shape{writeText, readText}

func writeText(e *Encoder, v any) {
	switch v.(type) {
	case string, *nbt.Compound, *nbt.List:
	default:
		e.want("text", v)
		return
	}
	if e.strict {
		checkText(e, v)
		return
	}
	e.NBT(v)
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
		"show_dialog":       Record(Req("dialog", ID("minecraft:dialog"))),
		"change_page":       Record(Req("page", Between(1, 1<<31-1))),
		"copy_to_clipboard": Record(Req("value", String)),
		"custom":            Record(Req("id", Identifier)),
	}
	hoverEvents = map[string]Shape{
		"show_text":   Record(Req("value", Text)),
		"show_item":   Shape{Write: checkShownItem},
		"show_entity": Record(Req("id", ID(entityTypes)), Req("uuid", UUID), Opt("name", Text)),
	}
	styles = map[string]Shape{
		"color": textColor, "shadow_color": Color, "insertion": String, "font": Identifier,
		"bold": Bool, "italic": Bool, "underlined": Bool, "strikethrough": Bool, "obfuscated": Bool,
		"click_event": {Write: checkEvent(clickEvents)}, "hover_event": {Write: checkEvent(hoverEvents)},
	}
	contents = []struct {
		field string
		shape Shape
	}{
		{"text", String},
		{"translate", String},
		{"keybind", String},
		{"score", Record(Req("name", String), Req("objective", String))},
		{"sprite", Identifier},
		{"player", profile},
	}
}

var (
	clickEvents, hoverEvents, styles map[string]Shape

	contents []struct {
		field string
		shape Shape
	}

	textColor  = Shape{Write: checkColor}
	chatLine   = Shape{Write: checkChatLine}
	webAddress = Shape{Write: checkAddress}
)

// checkText accepts what every client can parse. It refuses some valid text, such as unresolved selectors.
func checkText(e *Encoder, v any) {
	switch v := v.(type) {
	case string:
	case *nbt.List:
		checkTexts(e, v)
	case *nbt.Compound:
		found := false
		for _, c := range contents {
			if x, ok := v.Get(c.field); ok {
				c.shape.Write(e, x)
				found = true
				break
			}
		}
		if !found {
			e.Fail(errUnchecked)
		}
		if with, ok := v.Get("with"); ok {
			checkArguments(e, with)
		}
		if extra, ok := v.Get("extra"); ok {
			checkTexts(e, extra)
		}
		for name, x := range v.All() {
			if s, ok := styles[name]; ok {
				s.Write(e, x)
			}
		}
	default:
		e.want("text", v)
	}
}

func checkTexts(e *Encoder, v any) {
	at, n := elements(v)
	if n < 1 {
		e.want("a list of texts", v)
	}
	for i := range n {
		checkText(e, at(i))
	}
}

func checkArguments(e *Encoder, v any) {
	at, n := elements(v)
	if n < 0 {
		e.want("a list of arguments", v)
	}
	for i := range n {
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
	if count, ok := c.Int32("count"); ok && (count < 1 || count > 99) || c.Has("components") {
		e.Fail(errUnchecked)
	}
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
	rest, web := strings.CutPrefix(s, "https://")
	if !web {
		rest, web = strings.CutPrefix(s, "http://")
	}
	const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-._~:/?&=+,;!$()*@"
	if !web || rest == "" || strings.Trim(rest, safe) != "" || strings.Contains(rest, "//") {
		e.Fail(errUnchecked)
	}
}
