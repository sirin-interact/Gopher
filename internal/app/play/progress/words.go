package progress

import (
	"slices"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/item/datafile"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func words(n datafile.Node, c *item.Catalog) text.Text {
	checkText(n, c)
	return text.Text{Value: n.NBT()}
}

// contents are the fields of a text that say what is shown. The first ones are text themselves.
var contents = []string{"nbt", "text", "translate", "keybind", "selector", "score", "sprite", "player"}

var colors = strings.Fields("black dark_blue dark_green dark_aqua dark_red dark_purple gold gray dark_gray blue green aqua red light_purple yellow white")

// checkText finds what would keep clients from reading a text.
func checkText(n datafile.Node, c *item.Catalog) {
	switch {
	case n.IsText():
	case n.IsList() && len(n.List()) > 0:
		for _, x := range n.List() {
			checkText(x, c)
		}
	case n.IsObject() && n.Field(contents...).Present():
		checkContent(n)
		checkStyle(n, c)
		for _, name := range [...]string{"extra", "with"} {
			if v := n.Field(name); v.Present() && !v.IsList() {
				v.Failf("want a list")
			}
		}
		if x := n.Field("extra"); x.Present() {
			checkText(x, c)
		}
		for _, x := range n.Field("with").List() {
			if x.IsObject() || x.IsList() { // numbers and the like are allowed here
				checkText(x, c)
			}
		}
	default:
		n.Failf("want text")
	}
}

func checkContent(n datafile.Node) {
	for _, name := range contents[:5] {
		checkWord(n.Field(name))
	}
	if n.Field("translate").Present() {
		checkWord(n.Field("fallback"))
	}
	if n.Field("nbt").Present() && !n.Field(contents[1:]...).Present() {
		n.Field("entity", "block", "storage").Text()
	}
	if s := n.Field("score"); s.Present() {
		s.Field("name").Text()
		s.Field("objective").Text()
	}
	for _, name := range [...]string{"sprite", "atlas"} {
		if v := n.Field(name); v.Present() {
			properKey(v)
		}
	}
	p := n.Field("player")
	if checkWord(p.Field("name")); !p.IsObject() {
		checkWord(p)
	}
}

func checkWord(n datafile.Node) {
	if n.Present() {
		n.Text()
	}
}

func checkStyle(n datafile.Node, items *item.Catalog) {
	for _, name := range [...]string{"bold", "italic", "underlined", "strikethrough", "obfuscated"} {
		n.Field(name).BoolOr(false)
	}
	checkWord(n.Field("insertion"))
	if f := n.Field("font"); f.Present() {
		properKey(f)
	}
	if c := n.Field("color"); c.Present() && !isColor(c.Text()) {
		c.Failf("unknown color")
	}
	if s := n.Field("shadow_color"); s.Present() && !s.IsNumber() && !isFour(s) {
		s.Failf("want a color")
	}
	if c := n.Field("click_event"); c.Present() {
		checkClick(c, items)
	}
	if h := n.Field("hover_event"); h.Present() {
		checkHover(h, items)
	}
}

func isColor(s string) bool {
	if hex, ok := strings.CutPrefix(s, "#"); ok {
		_, err := strconv.ParseUint(hex, 16, 24)
		return err == nil
	}
	return slices.Contains(colors, s)
}

// isFour reports whether a node is a list of four numbers.
func isFour(n datafile.Node) bool {
	list := n.List()
	return len(list) == 4 && !slices.ContainsFunc(list, func(x datafile.Node) bool { return !x.IsNumber() })
}

func checkClick(n datafile.Node, c *item.Catalog) {
	switch action := n.Field("action"); action.Text() {
	case "open_url":
		if u := n.Field("url"); !text.IsWebAddress(u.Text()) {
			u.Failf("want an address with http or https")
		}
	case "run_command", "suggest_command":
		if x := n.Field("command"); strings.ContainsFunc(x.Text(), func(r rune) bool { return r < ' ' || r == 0x7F || r == '§' }) {
			x.Failf("want one line without section signs")
		}
	case "copy_to_clipboard":
		n.Field("value").Text()
	case "change_page":
		if p := n.Field("page"); p.Int() < 1 {
			p.Failf("want 1 or more")
		}
	case "show_dialog":
		if d := n.Field("dialog"); d.IsObject() {
			properKey(d.Field("type"))
		} else {
			checkEntry(d, c, "minecraft:dialog")
		}
	case "custom":
		properKey(n.Field("id"))
	default:
		action.Failf("unknown action")
	}
}

func checkHover(n datafile.Node, c *item.Catalog) {
	switch action := n.Field("action"); action.Text() {
	case "show_text":
		checkText(n.Field("value"), c)
	case "show_item":
		if n.Stack(c).Count > 99 {
			n.Field("count").Failf("want 99 or less")
		}
	case "show_entity":
		checkEntry(n.Field("id"), c, "minecraft:entity_type")
		if u := n.Field("uuid"); !isFour(u) && !isUUID(u) {
			u.Failf("want a UUID")
		}
		if name := n.Field("name"); name.Present() {
			checkText(name, c)
		}
	default:
		action.Failf("unknown action")
	}
}

func isUUID(n datafile.Node) (ok bool) {
	if n.IsText() {
		_, ok = command.ParseUUID(n.Text())
	}
	return ok
}

// checkEntry wants a name from a registry.
func checkEntry(n datafile.Node, c *item.Catalog, reg key.Key) {
	if c.ID(reg, properKey(n)) == registry.None {
		n.Failf("unknown name")
	}
}
