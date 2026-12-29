package command

import (
	"encoding/json"
	"fmt"
	"maps"
	"strconv"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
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

type printer struct {
	strings.Builder
	messages map[string]string
	parts    int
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
		p.writeContent(v)
		if extra, ok := v.Get("extra"); ok {
			p.write(extra)
		}
	case float32:
		p.WriteString(javaFloat(float64(v), 32))
	case float64:
		p.WriteString(javaFloat(v, 64))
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
	for _, field := range [...]string{"keybind", "selector", "nbt"} {
		if s, ok := c.String(field); ok {
			p.WriteString(s)
			return
		}
	}
	if score, ok := c.Compound("score"); ok {
		name, _ := score.String("name")
		p.WriteString(name)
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
