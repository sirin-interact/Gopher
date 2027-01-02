package command

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/scoreboard"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// Limits for texts whose translations repeat their arguments: the length, and the number of parts, which may be empty.
const (
	maxPlain = 1 << 16
	maxParts = 1 << 15
)

// Lang holds the English messages of one version. The zero value knows none and prints the keys.
type Lang struct{ messages map[string]string }

// ParseLang reads en_us.json. renames is deprecated.json, which newer versions apply on top of it, or nil.
func ParseLang(messages, renames []byte) (*Lang, error) {
	l := &Lang{}
	if err := json.Unmarshal(messages, &l.messages); err != nil {
		return nil, fmt.Errorf("language file: %w", err)
	}
	if renames == nil {
		return l, nil
	}
	var changes struct {
		Removed []string
		Renamed map[string]string
	}
	if err := json.Unmarshal(renames, &changes); err != nil {
		return nil, fmt.Errorf("renamed messages: %w", err)
	}
	for _, k := range changes.Removed {
		delete(l.messages, k)
	}
	moved := map[string]string{}
	for from, to := range changes.Renamed {
		if m, ok := l.messages[from]; ok {
			delete(l.messages, from)
			moved[to] = m
		}
	}
	maps.Copy(l.messages, moved)
	return l, nil
}

// All returns every message with its key.
func (l *Lang) All() map[string]string { return l.messages }

// Has reports whether the version has a message. Commands tell by it what the version can do.
func (l *Lang) Has(key string) bool {
	_, ok := l.messages[key]
	return ok
}

// Plain renders a text without colours, as the console and the log show it.
func (l *Lang) Plain(t text.Text) string {
	if s, ok := t.Value.(string); ok {
		return s
	}
	p := printer{messages: l.messages}
	p.write(t.Value)
	return p.String()
}

// Coded is Plain with section signs for colours and styles.
func (l *Lang) Coded(t text.Text) string {
	p := printer{messages: l.messages, coded: true}
	p.write(t.Value)
	if p.shown != "" {
		p.Builder.WriteString("§r")
	}
	return p.String()
}

type printer struct {
	strings.Builder
	messages map[string]string
	parts    int

	coded         bool
	style         lookOf
	wanted, shown string // codes
}

// lookOf is what a text hands down to its parts.
type lookOf struct {
	colour string
	marks  [len(marks)]bool
}

var marks = [...]struct{ name, code string }{{"obfuscated", "§k"}, {"bold", "§l"}, {"strikethrough", "§m"}, {"underlined", "§n"}, {"italic", "§o"}}

// colours leads from the names to the codes.
var colours = func() map[string]string {
	codes := map[string]string{}
	for i, name := range scoreboard.Colors {
		codes[name] = "§" + strconv.FormatInt(int64(i), 16)
	}
	return codes
}()

func (s lookOf) with(c *nbt.Compound) lookOf {
	if name, ok := c.String("color"); ok {
		if digits, hex := strings.CutPrefix(name, "#"); hex && len(digits) == 6 {
			s.colour = "§x"
			for _, d := range digits {
				s.colour += "§" + string(d)
			}
		} else if code := colours[name]; code != "" {
			s.colour = code
		}
	}
	for i, m := range marks {
		if v, ok := c.Get(m.name); ok {
			if on, whole := nbt.AsInt64(v); whole {
				s.marks[i] = on != 0
			}
		}
	}
	return s
}

func (s lookOf) codes() string {
	codes := s.colour
	for i, on := range s.marks {
		if on {
			codes += marks[i].code
		}
	}
	return codes
}

// WriteString puts the codes of the style in front of a text when they are not in effect yet.
func (p *printer) WriteString(s string) {
	if p.coded && s != "" && p.shown != p.wanted {
		if p.shown != "" {
			p.Builder.WriteString("§r")
		}
		p.Builder.WriteString(p.wanted)
		p.shown = p.wanted
	}
	p.Builder.WriteString(s)
	if p.coded && strings.Contains(s, "§") {
		p.shown = "§"
	}
}

func (p *printer) write(v any) {
	if p.parts++; p.parts > maxParts || p.Len() > maxPlain {
		return
	}
	switch v := v.(type) {
	case string:
		p.WriteString(v)
	case *nbt.List:
		for _, part := range v.Items {
			p.write(part)
		}
	case *nbt.Compound:
		if inner := nbt.Unwrap(v); inner != any(v) {
			p.write(inner)
			return
		}
		if p.coded {
			before, codes := p.style, p.wanted
			p.style = p.style.with(v)
			p.wanted = p.style.codes()
			defer func() { p.style, p.wanted = before, codes }()
		}
		p.writeContent(v)
		if extra, ok := v.Get("extra"); ok {
			p.write(extra)
		}
	case float32:
		p.WriteString(nbt.Decimal(float64(v), 32))
	case float64:
		p.WriteString(nbt.Decimal(v, 64))
	default:
		if n, ok := nbt.AsInt64(v); ok {
			p.WriteString(strconv.FormatInt(n, 10))
		}
	}
}

func (p *printer) writeContent(c *nbt.Compound) {
	if s, ok := c.String("text"); ok {
		p.WriteString(s)
		return
	}
	if inner, ok := c.Get(""); ok { // the wrapper NBT uses for a value in a mixed list
		p.write(inner)
		return
	}
	if k, ok := c.String("translate"); ok {
		pattern, known := p.messages[k]
		if !known {
			if pattern, known = c.String("fallback"); !known {
				pattern = k
			}
		}
		with, _ := c.List("with")
		p.writePattern(pattern, with)
		return
	}
	for _, field := range [...]string{"keybind", "selector"} { // data and scores show nothing until they are looked up
		if s, ok := c.String(field); ok {
			p.WriteString(s)
			return
		}
	}
	p.writePicture(c)
}

// writePicture names what only a client can draw, in the words of its author if there are any.
func (p *printer) writePicture(c *nbt.Compound) {
	if instead, ok := c.Get("fallback"); ok && (c.Has("sprite") || c.Has("player")) {
		p.write(instead)
	} else if sprite, ok := c.String("sprite"); ok {
		sprite = strings.TrimPrefix(sprite, "minecraft:")
		atlas, _ := c.String("atlas")
		if atlas = strings.TrimPrefix(atlas, "minecraft:"); atlas != "" && atlas != "blocks" {
			sprite += "@" + atlas
		}
		p.WriteString("[" + sprite + "]")
	} else if head, ok := c.Get("player"); ok {
		name, _ := head.(string)
		if profile, whole := head.(*nbt.Compound); whole {
			name, _ = profile.String("name")
		}
		if name == "" {
			name = "unknown player"
		}
		p.WriteString("[" + name + " head]")
	}
}

func (p *printer) writePattern(pattern string, with *nbt.List) {
	next := 0
	for {
		plain, rest, found := strings.Cut(pattern, "%")
		p.WriteString(plain)
		if !found {
			return
		}
		digits := len(rest) - len(strings.TrimLeft(rest, "0123456789"))
		switch {
		case strings.HasPrefix(rest, "%"):
			p.WriteByte('%')
			rest = rest[1:]
		case strings.HasPrefix(rest, "s"):
			p.writeArg(with, next)
			next++
			rest = rest[1:]
		case digits > 0 && strings.HasPrefix(rest[digits:], "$s"):
			n, _ := strconv.Atoi(rest[:digits])
			p.writeArg(with, n-1)
			rest = rest[digits+2:]
		default:
			p.WriteByte('%')
		}
		pattern = rest
	}
}

func (p *printer) writeArg(with *nbt.List, i int) {
	if i >= 0 && i < with.Len() {
		p.write(with.Items[i])
	}
}
