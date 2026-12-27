package nbt

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Format renders v as stringified NBT.
func Format(v any) string { return string(appendSNBT(nil, v)) }

func appendSNBT(b []byte, v any) []byte {
	switch v := v.(type) {
	case int8:
		return append(strconv.AppendInt(b, int64(v), 10), 'b')
	case int16:
		return append(strconv.AppendInt(b, int64(v), 10), 's')
	case int32:
		return strconv.AppendInt(b, int64(v), 10)
	case int64:
		return append(strconv.AppendInt(b, v, 10), 'L')
	case float32:
		return append(strconv.AppendFloat(b, float64(v), 'g', -1, 32), 'f')
	case float64:
		return append(strconv.AppendFloat(b, v, 'g', -1, 64), 'd')
	case string:
		return appendQuoted(b, v)
	case []byte:
		b = append(b, "[B;"...)
		for i, x := range v {
			b = append(strconv.AppendInt(comma(b, i), int64(int8(x)), 10), 'B')
		}
		return append(b, ']')
	case []int32:
		b = append(b, "[I;"...)
		for i, x := range v {
			b = strconv.AppendInt(comma(b, i), int64(x), 10)
		}
		return append(b, ']')
	case []int64:
		b = append(b, "[L;"...)
		for i, x := range v {
			b = append(strconv.AppendInt(comma(b, i), x, 10), 'L')
		}
		return append(b, ']')
	case *List:
		b = append(b, '[')
		for i, x := range v.Items {
			b = appendSNBT(comma(b, i), x)
		}
		return append(b, ']')
	case *Compound:
		b = append(b, '{')
		i := 0
		for k, x := range v.All() {
			b = comma(b, i)
			if isBareKey(k) {
				b = append(b, k...)
			} else {
				b = appendQuoted(b, k)
			}
			b = appendSNBT(append(b, ':'), x)
			i++
		}
		return append(b, '}')
	case Raw:
		return appendSNBT(b, NewReader(v.Data).Value(v.Kind))
	}
	panic("nbt: unsupported value type")
}

func comma(b []byte, i int) []byte {
	if i > 0 {
		return append(b, ',')
	}
	return b
}

func isBareKey(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !isWord(s[i]) {
			return false
		}
	}
	return true
}

func isWord(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c == '-' || c == '.' || c == '+'
}

func appendQuoted(b []byte, s string) []byte {
	b = append(b, '"')
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case '"', '\\':
			b = append(b, '\\', c)
		case '\n':
			b = append(b, `\n`...)
		case '\r':
			b = append(b, `\r`...)
		case '\t':
			b = append(b, `\t`...)
		default:
			if c < 0x20 {
				b = fmt.Appendf(b, `\x%02x`, c)
			} else {
				b = append(b, c)
			}
		}
	}
	return append(b, '"')
}

type SyntaxError struct {
	Pos int
	Msg string
}

func (e *SyntaxError) Error() string { return fmt.Sprintf("snbt: %s at %d", e.Msg, e.Pos) }

// Parse reads one stringified NBT value that spans the whole input.
func Parse(s string) (any, error) {
	v, n, err := ParsePrefix(s)
	if err != nil {
		return nil, err
	}
	p := parser{s: s, i: n}
	if p.space(); p.i != len(s) {
		return nil, p.errorf("trailing data")
	}
	return v, nil
}

// ParsePrefix reads one value from the start of s and returns the number of bytes consumed.
func ParsePrefix(s string) (any, int, error) {
	p := parser{s: s}
	v, err := p.value(0)
	return v, p.i, err
}

type parser struct {
	s string
	i int
}

func (p *parser) errorf(format string, args ...any) error {
	return &SyntaxError{p.i, fmt.Sprintf(format, args...)}
}

func (p *parser) space() {
	for p.i < len(p.s) && (p.s[p.i] == ' ' || p.s[p.i] >= '\t' && p.s[p.i] <= '\r') {
		p.i++
	}
}

func (p *parser) peek() byte {
	p.space()
	if p.i < len(p.s) {
		return p.s[p.i]
	}
	return 0
}

func (p *parser) value(depth int) (any, error) {
	if depth > MaxDepth {
		return nil, p.errorf("nesting too deep")
	}
	switch c := p.peek(); {
	case c == '{':
		return p.compound(depth)
	case c == '[':
		if p.i+2 < len(p.s) && p.s[p.i+2] == ';' && strings.IndexByte("BIL", p.s[p.i+1]) >= 0 {
			return p.array()
		}
		return p.list(depth)
	case c == '"' || c == '\'':
		return p.quoted()
	case isWord(c):
		return scalar(p.word()), nil
	}
	return nil, p.errorf("expected a value")
}

func (p *parser) word() string {
	start := p.i
	for p.i < len(p.s) && isWord(p.s[p.i]) {
		p.i++
	}
	return p.s[start:p.i]
}

func (p *parser) compound(depth int) (any, error) {
	p.i++
	c := NewCompound()
	for {
		ch := p.peek()
		if ch == '}' {
			p.i++
			return c, nil
		}
		var key string
		switch {
		case ch == '"' || ch == '\'':
			k, err := p.quoted()
			if err != nil {
				return nil, err
			}
			key = k
		case isWord(ch):
			key = p.word()
		default:
			return nil, p.errorf("expected a key")
		}
		if p.peek() != ':' {
			return nil, p.errorf("expected ':'")
		}
		p.i++
		v, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}
		c.Put(key, v)
		if err := p.separator('}'); err != nil {
			return nil, err
		}
	}
}

func (p *parser) separator(end byte) error {
	switch p.peek() {
	case ',':
		p.i++
	case end:
	default:
		return p.errorf("expected ',' or '%c'", end)
	}
	return nil
}

func (p *parser) list(depth int) (any, error) {
	p.i++
	l := &List{}
	mixed := false
	for p.peek() != ']' {
		v, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}
		k, _ := KindOf(v)
		if len(l.Items) == 0 {
			l.Kind = k
		}
		mixed = mixed || k != l.Kind
		l.Items = append(l.Items, v)
		if err := p.separator(']'); err != nil {
			return nil, err
		}
	}
	p.i++
	if mixed {
		for i, v := range l.Items {
			if _, ok := v.(*Compound); !ok {
				l.Items[i] = NewCompound().Put("", v)
			}
		}
		l.Kind = CompoundKind
	}
	return l, nil
}

func (p *parser) array() (any, error) {
	kind := p.s[p.i+1]
	p.i += 3
	bits := map[byte]int{'B': 8, 'I': 32, 'L': 64}[kind]
	vals := []int64{}
	for p.peek() != ']' {
		if !isWord(p.peek()) {
			return nil, p.errorf("expected a number")
		}
		at := p.i
		n, ok := AsInt64(scalar(p.word()))
		if !ok || bits < 64 && (n < -1<<(bits-1) || n >= 1<<bits) {
			p.i = at
			return nil, p.errorf("invalid array element")
		}
		vals = append(vals, n)
		if err := p.separator(']'); err != nil {
			return nil, err
		}
	}
	p.i++
	switch kind {
	case 'B':
		out := make([]byte, len(vals))
		for i, v := range vals {
			out[i] = byte(v)
		}
		return out, nil
	case 'I':
		out := make([]int32, len(vals))
		for i, v := range vals {
			out[i] = int32(v)
		}
		return out, nil
	}
	return vals, nil
}

func (p *parser) quoted() (string, error) {
	quote := p.s[p.i]
	p.i++
	var b []byte
	for p.i < len(p.s) {
		c := p.s[p.i]
		p.i++
		switch c {
		case quote:
			return string(b), nil
		case '\\':
			var err error
			if b, err = p.escape(b); err != nil {
				return "", err
			}
		default:
			b = append(b, c)
		}
	}
	return "", p.errorf("unterminated string")
}

func (p *parser) escape(b []byte) ([]byte, error) {
	if p.i >= len(p.s) {
		return nil, p.errorf("unterminated string")
	}
	c := p.s[p.i]
	p.i++
	digits := 0
	switch c {
	case '\\', '"', '\'':
		return append(b, c), nil
	case 'n':
		return append(b, '\n'), nil
	case 'r':
		return append(b, '\r'), nil
	case 't':
		return append(b, '\t'), nil
	case 'b':
		return append(b, '\b'), nil
	case 'f':
		return append(b, '\f'), nil
	case 's':
		return append(b, ' '), nil
	case 'x':
		digits = 2
	case 'u':
		digits = 4
	case 'U':
		digits = 8
	default:
		return nil, p.errorf("unknown escape")
	}
	if p.i+digits > len(p.s) {
		return nil, p.errorf("incomplete escape")
	}
	r, err := strconv.ParseUint(p.s[p.i:p.i+digits], 16, 32)
	if err != nil || r > utf8.MaxRune {
		return nil, p.errorf("invalid escape")
	}
	p.i += digits
	if r >= 0xD800 && r < 0xE000 {
		return appendUnit3(b, rune(r)), nil
	}
	return utf8.AppendRune(b, rune(r)), nil
}

// scalar interprets an unquoted word. Anything that is not a number or boolean stays a string.
func scalar(w string) any {
	switch strings.ToLower(w) {
	case "true":
		return int8(1)
	case "false":
		return int8(0)
	}
	if c := w[0]; c != '-' && c != '+' && c != '.' && (c < '0' || c > '9') {
		return w
	}
	body, suffix := w, byte(0)
	if c := w[len(w)-1] | 0x20; len(w) > 1 && strings.IndexByte("bslfd", c) >= 0 && !isHex(w) {
		body, suffix = w[:len(w)-1], c
	}
	num := strings.ReplaceAll(body, "_", "")
	if suffix != 'f' && suffix != 'd' {
		if n, err := strconv.ParseInt(num, integerBase(num), 64); err == nil {
			switch {
			case suffix == 'b' && n == int64(int8(n)):
				return int8(n)
			case suffix == 's' && n == int64(int16(n)):
				return int16(n)
			case suffix == 'l':
				return n
			case suffix == 0 && n == int64(int32(n)):
				return int32(n)
			}
			return w
		}
	}
	if suffix == 0 || suffix == 'f' || suffix == 'd' {
		if strings.ContainsAny(num, "xXpPiInN") {
			return w
		}
		if suffix == 0 && !strings.ContainsAny(num, ".eE") {
			return w
		}
		bits := 64
		if suffix == 'f' {
			bits = 32
		}
		if f, err := strconv.ParseFloat(num, bits); err == nil && !math.IsInf(f, 0) {
			if suffix == 'f' {
				return float32(f)
			}
			return f
		}
	}
	return w
}

func isHex(w string) bool {
	w = strings.TrimLeft(w, "+-")
	return len(w) > 2 && w[0] == '0' && w[1]|0x20 == 'x'
}

func integerBase(s string) int {
	t := strings.TrimLeft(s, "+-")
	if len(t) > 2 && t[0] == '0' && (t[1]|0x20 == 'x' || t[1]|0x20 == 'b') {
		return 0
	}
	return 10
}
