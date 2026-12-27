package config

import (
	"regexp"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// markup is the way a file writes styled messages.
type markup uint8

const (
	miniMessage markup = iota
	section            // colour codes with a section sign
	ampersand          // the same with '&', and "\n" for a new line
)

const maxMarkupDepth = 8

// parse also returns the tags that it knows but cannot show.
func (m markup) parse(source string) (text.Text, []string) {
	b := &builder{}
	switch m {
	case ampersand:
		source = strings.ReplaceAll(ampersandCodes.ReplaceAllString(source, "§$1"), `\n`, "\n")
		b.codes(source)
	case section:
		b.codes(source)
	default:
		b.tags(source, 0)
	}
	return text.Text{Value: b.component()}, b.lost
}

type style struct {
	tag    string // the name that opened it, for the closing tag
	colour string
	flag   string // bold, italic ...
	on     bool
}

type builder struct {
	styles []style
	parts  []*nbt.Compound
	buffer strings.Builder
	lost   []string
}

func (b *builder) add(content *nbt.Compound) {
	for _, s := range b.styles {
		if s.colour != "" {
			content.Put("color", s.colour)
		} else {
			content.PutBool(s.flag, s.on)
		}
	}
	b.parts = append(b.parts, content)
}

func (b *builder) flush() {
	if b.buffer.Len() > 0 {
		b.add(nbt.NewCompound().Put("text", b.buffer.String()))
		b.buffer.Reset()
	}
}

func (b *builder) component() any {
	b.flush()
	switch {
	case len(b.parts) == 0:
		return ""
	case len(b.parts) > 1:
		extra := nbt.NewList(nbt.CompoundKind)
		for _, p := range b.parts {
			extra.Append(p)
		}
		return nbt.NewCompound().Put("text", "").Put("extra", extra)
	}
	if plain, ok := b.parts[0].String("text"); ok && b.parts[0].Len() == 1 {
		return plain
	}
	return b.parts[0]
}

var colours = []string{
	"black", "dark_blue", "dark_green", "dark_aqua", "dark_red", "dark_purple", "gold", "gray",
	"dark_gray", "blue", "green", "aqua", "red", "light_purple", "yellow", "white",
}

var (
	ampersandCodes = regexp.MustCompile(`&([0-9a-fk-orxA-FK-ORX])`)
	hexCodes       = regexp.MustCompile(`^§[xX]((?:§[0-9a-fA-F]){6})`)
	hexColour      = regexp.MustCompile(`^#[0-9a-f]{6}$`)
	decorationKeys = map[byte]string{'k': "obfuscated", 'l': "bold", 'm': "strikethrough", 'n': "underlined", 'o': "italic"}
)

// codes reads the old format, in which a colour also ends all decorations.
func (b *builder) codes(source string) {
	const sign = "§"
	for {
		plain, rest, found := strings.Cut(source, sign)
		b.buffer.WriteString(plain)
		if !found {
			return
		}
		if hex := hexCodes.FindStringSubmatch(sign + rest); hex != nil {
			b.flush()
			b.styles = []style{{colour: "#" + strings.ToLower(strings.ReplaceAll(hex[1], sign, ""))}}
			source = rest[len(hex[0])-len(sign):]
			continue
		}
		if rest == "" {
			b.buffer.WriteString(sign)
			return
		}
		code := strings.ToLower(rest[:1])[0]
		switch colour := strings.IndexByte("0123456789abcdef", code); {
		case colour >= 0:
			b.flush()
			b.styles = []style{{colour: colours[colour]}}
		case decorationKeys[code] != "":
			b.flush()
			b.styles = append(b.styles, style{flag: decorationKeys[code], on: true})
		case code == 'r':
			b.flush()
			b.styles = nil
		default:
			b.buffer.WriteString(sign)
			source = rest
			continue
		}
		source = rest[1:]
	}
}

var (
	colourNames = map[string]string{"grey": "gray", "dark_grey": "dark_gray"}
	decorations = map[string]string{
		"bold": "bold", "b": "bold", "italic": "italic", "i": "italic", "em": "italic", "underlined": "underlined", "u": "underlined",
		"strikethrough": "strikethrough", "st": "strikethrough", "obfuscated": "obfuscated", "obf": "obfuscated",
	}
	plainTags = []string{
		"click", "hover", "insert", "insertion", "font", "gradient", "rainbow", "transition", "pride", "selector", "sel", "score",
		"nbt", "data", "shadow", "sprite", "head",
	}
)

// tags reads MiniMessage. Unknown tags stay in the text, as they do on Paper.
func (b *builder) tags(source string, depth int) {
	for source != "" {
		i := strings.IndexAny(source, `<\`)
		if i < 0 {
			break
		}
		b.buffer.WriteString(source[:i])
		source = source[i:]
		if source[0] == '\\' {
			if len(source) > 1 && (source[1] == '<' || source[1] == '\\') {
				source = source[1:]
			}
			b.buffer.WriteByte(source[0])
			source = source[1:]
			continue
		}
		args, length := splitTag(source)
		if length == 0 || !b.tag(args, depth) {
			b.buffer.WriteByte('<')
			source = source[1:]
			continue
		}
		source = source[length:]
	}
	b.buffer.WriteString(source)
}

// splitTag returns the parts of the tag at the start of source and its length, or 0 when there is none.
func splitTag(source string) (args []string, length int) {
	var arg strings.Builder
	quote := byte(0)
	for i := 1; i < len(source); i++ {
		switch c := source[i]; {
		case c == '\\' && quote != 0 && i+1 < len(source) && (source[i+1] == quote || source[i+1] == '\\'):
			i++
			arg.WriteByte(source[i])
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				arg.WriteByte(c)
			}
		case (c == '\'' || c == '"') && arg.Len() == 0 && len(args) > 0:
			quote = c
		case c == ':':
			args = append(args, arg.String())
			arg.Reset()
		case c == '>':
			return append(args, arg.String()), i + 1
		case c == '<':
			return nil, 0
		default:
			arg.WriteByte(c)
		}
	}
	return nil, 0
}

func (b *builder) tag(args []string, depth int) bool {
	name := strings.ToLower(strings.TrimSuffix(args[0], "/"))
	args = args[1:]
	if closing, ok := strings.CutPrefix(name, "/"); ok {
		return b.closeTag(closing)
	}
	switch name {
	case "reset":
		b.flush()
		b.styles = nil
		return true
	case "newline", "br":
		b.buffer.WriteByte('\n')
		return true
	case "key":
		if len(args) != 1 {
			return false
		}
		b.flush()
		b.add(nbt.NewCompound().Put("keybind", args[0]))
		return true
	case "lang", "tr", "translate":
		return b.translation(args, false, depth)
	case "lang_or", "tr_or", "translate_or":
		return b.translation(args, true, depth)
	}
	return b.open(name, args)
}

func (b *builder) open(name string, args []string) bool {
	s := style{tag: name}
	colour := name
	if slices.Contains([]string{"color", "colour", "c"}, name) && len(args) == 1 {
		colour = strings.ToLower(args[0])
	}
	if known := colourNames[colour]; known != "" {
		colour = known
	}
	positive, negated := strings.CutPrefix(name, "!")
	switch {
	case slices.Contains(colours, colour), hexColour.MatchString(colour):
		s.colour = colour
	case decorations[positive] != "":
		s.flag, s.on = decorations[positive], !negated && !(len(args) == 1 && args[0] == "false")
	case slices.Contains(plainTags, name):
		if !slices.Contains(b.lost, "<"+name+">") {
			b.lost = append(b.lost, "<"+name+">")
		}
		return true
	default:
		return false
	}
	b.flush()
	b.styles = append(b.styles, s)
	return true
}

// closeTag ends a style together with everything that was opened inside it.
func (b *builder) closeTag(name string) bool {
	for i := range slices.Backward(b.styles) {
		if b.styles[i].tag == name {
			b.flush()
			b.styles = b.styles[:i]
			return true
		}
	}
	return slices.Contains(plainTags, name)
}

func (b *builder) translation(args []string, fallback bool, depth int) bool {
	fixed := 1
	if fallback {
		fixed = 2
	}
	if len(args) < fixed || args[0] == "" || depth == maxMarkupDepth {
		return false
	}
	c := nbt.NewCompound().Put("translate", args[0])
	if fallback {
		c.Put("fallback", args[1])
	}
	if len(args) > fixed {
		with := nbt.NewList(nbt.CompoundKind)
		for _, arg := range args[fixed:] {
			inner := &builder{}
			inner.tags(arg, depth+1)
			b.lost = append(b.lost, inner.lost...)
			part := inner.component()
			if plain, ok := part.(string); ok {
				part = nbt.NewCompound().Put("text", plain)
			}
			with.Append(part)
		}
		c.Put("with", with)
	}
	b.flush()
	b.add(c)
	return true
}
