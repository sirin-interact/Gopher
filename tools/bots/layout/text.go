package layout

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func text(r *Reader) { r.Text() }

// Text reads a chat component and returns what a player would read, without translations.
func (r *Reader) Text() string {
	v := r.NBT()
	if r.Err() != nil {
		return ""
	}
	if r.trace != nil {
		var b strings.Builder
		message(&b, v)
		r.trace.words[len(r.trace.words)-1] = b.String()
	}
	s, err := appendText(nil, v)
	if err != nil {
		r.Fail(err)
	}
	return string(s)
}

// textContents are the fields that say what a component shows. Exactly one kind must be there.
var textContents = []string{"text", "translate", "keybind", "score", "selector", "nbt", "sprite", "player"}

var textFlags = []string{"bold", "italic", "underlined", "strikethrough", "obfuscated"}

func appendText(b []byte, v any) ([]byte, error) {
	switch v := v.(type) {
	case string:
		return append(b, v...), nil
	case *nbt.List:
		return appendTexts(b, v)
	case *nbt.Compound:
		return appendCompound(b, v)
	}
	return b, fmt.Errorf("%w: %T is not a component", errText, v)
}

// appendArgument adds what a translation puts into its text, which may be a bare number.
func appendArgument(b []byte, v any) ([]byte, error) {
	if c, ok := v.(*nbt.Compound); ok && c.Len() == 1 && c.Has("") {
		v, _ = c.Get("")
	}
	if n, ok := nbt.AsFloat64(v); ok {
		return strconv.AppendFloat(b, n, 'g', -1, 64), nil
	}
	return appendText(b, v)
}

func appendTexts(b []byte, l *nbt.List) ([]byte, error) {
	if l.Len() == 0 {
		return b, fmt.Errorf("%w: empty list of components", errText)
	}
	for _, v := range l.Items {
		// The network cannot mix kinds in one list, so other kinds travel inside a compound with an empty key.
		if c, ok := v.(*nbt.Compound); ok && c.Len() == 1 && c.Has("") {
			v, _ = c.Get("")
		}
		var err error
		if b, err = appendText(b, v); err != nil {
			return b, err
		}
	}
	return b, nil
}

func appendCompound(b []byte, c *nbt.Compound) ([]byte, error) {
	content := ""
	for _, name := range textContents {
		if c.Has(name) {
			content = name
			break
		}
	}
	switch content {
	case "":
		return b, fmt.Errorf("%w: a component without content", errText)
	case "score", "player":
	default:
		s, ok := c.String(content)
		if !ok {
			return b, fmt.Errorf("%w: %s is not a string", errText, content)
		}
		b = append(b, s...)
	}
	for _, name := range textFlags {
		if v, ok := c.Get(name); ok {
			if _, ok := v.(int8); !ok {
				return b, fmt.Errorf("%w: %s is not a boolean", errText, name)
			}
		}
	}
	for _, name := range []string{"click_event", "hover_event"} {
		if v, ok := c.Get(name); ok {
			event, _ := v.(*nbt.Compound)
			if _, ok := event.String("action"); !ok {
				return b, fmt.Errorf("%w: %s without an action", errText, name)
			}
		}
	}
	if with, ok := c.List("with"); ok && content == "translate" {
		for _, v := range with.Items {
			var err error
			if b, err = appendArgument(append(b, ' '), v); err != nil {
				return b, err
			}
		}
	}
	extra, ok := c.Get("extra")
	if !ok {
		return b, nil
	}
	l, ok := extra.(*nbt.List)
	if !ok {
		return b, fmt.Errorf("%w: extra is not a list", errText)
	}
	return appendTexts(b, l)
}
