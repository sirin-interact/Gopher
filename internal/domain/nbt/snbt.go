package nbt

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"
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
		return append(append(b, Decimal(float64(v), 32)...), 'f')
	case float64:
		return append(append(b, Decimal(v, 64)...), 'd')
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

// EmptyKey is the message for a key without a name. Its place is the end of the value.
const EmptyKey = "empty key"

func (e *SyntaxError) Error() string { return fmt.Sprintf("snbt: %s at %d", e.Msg, e.Pos) }

// Parse reads one stringified NBT value that spans the whole input.
func Parse(s string) (any, error) {
	p := parser{s: s, unnamed: true}
	v, err := p.value(0)
	if err != nil {
		return nil, err
	}
	if p.space(); p.i != len(s) {
		return nil, p.errorf("trailing data")
	}
	return v, nil
}

// ParsePrefix reads one value from the start of a line that somebody typed and returns the number of bytes consumed.
func ParsePrefix(s string) (any, int, error) {
	p := parser{s: s}
	v, err := p.value(0)
	return v, p.i, err
}

type parser struct {
	s       string
	i       int
	unnamed bool // keys may be empty, as they are around the elements of mixed lists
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
		start := p.i
		w := p.word()
		if p.i < len(p.s) && p.s[p.i] == '(' {
			return p.operation(w, depth)
		}
		v, ok := scalar(w)
		if !ok {
			p.i = start
			return nil, p.errorf("invalid number")
		}
		return v, nil
	}
	return nil, p.errorf("expected a value")
}

// operation reads what is in the brackets behind a name and turns it into another value.
func (p *parser) operation(name string, depth int) (any, error) {
	p.i++
	arg, err := p.value(depth + 1)
	if err != nil {
		return nil, err
	}
	if p.peek() != ')' {
		return nil, p.errorf("expected ')'")
	}
	switch name {
	case "bool":
		if n, ok := AsFloat64(arg); ok {
			p.i++
			if n == 0 {
				return int8(0), nil
			}
			return int8(1), nil
		}
	case "uuid":
		if id, ok := readUUID(arg); ok {
			p.i++
			return id, nil
		}
	}
	return nil, p.errorf("invalid operation")
}

func readUUID(v any) ([]int32, bool) {
	s, _ := v.(string)
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != 16 || len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return nil, false
	}
	id := make([]int32, 4)
	for i := range id {
		id[i] = int32(binary.BigEndian.Uint32(b[4*i:]))
	}
	return id, true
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
		if key == "" && !p.unnamed {
			return nil, p.errorf(EmptyKey)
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
		v, _ := scalar(p.word())
		n, ok := AsInt64(v)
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
		if high, ok := unit3(b[max(len(b)-3, 0):]); ok { // two halves are one character, as they are in a file
			if whole := utf16.DecodeRune(high, rune(r)); whole != utf8.RuneError {
				return utf8.AppendRune(b[:len(b)-3], whole), nil
			}
		}
		return appendUnit3(b, rune(r)), nil
	}
	return utf8.AppendRune(b, rune(r)), nil
}

// scalar interprets an unquoted word. ok is false when it starts like a number and is none.
func scalar(w string) (v any, ok bool) {
	switch strings.ToLower(w) {
	case "true":
		return int8(1), true
	case "false":
		return int8(0), true
	}
	if c := w[0]; c != '-' && c != '+' && c != '.' && !isDigit(c) {
		return w, true
	}
	if v, ok = integer(w); !ok {
		v, ok = fraction(w)
	}
	return v, ok
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

// integer reads a whole number. The letter of its type may have a u or an s in front, for the range it has to be in.
func integer(w string) (any, bool) {
	digits, base, kind := w, 10, byte('i')
	negative := w[0] == '-'
	if negative || w[0] == '+' {
		digits = w[1:]
	}
	if len(digits) > 2 && digits[0] == '0' {
		switch digits[1] | 0x20 {
		case 'x':
			base, digits = 16, digits[2:]
		case 'b':
			base, digits = 2, digits[2:]
		}
	}
	unsigned := base != 10
	if n := len(digits) - 1; n > 0 && strings.IndexByte("bsil", digits[n]|0x20) >= 0 {
		if sign := digits[n-1] | 0x20; sign == 'u' || sign == 's' {
			kind, unsigned, digits = digits[n]|0x20, sign == 'u', digits[:n-1]
		} else if base != 16 || digits[n]|0x20 != 'b' { // which is a digit there
			kind, digits = digits[n]|0x20, digits[:n]
		}
	}
	if len(digits) == 0 || digits[0] == '_' || digits[len(digits)-1] == '_' || base == 10 && len(digits) > 1 && digits[0] == '0' {
		return nil, false
	}
	size, err := strconv.ParseUint(strings.ReplaceAll(digits, "_", ""), base, 64)
	if err != nil || unsigned && negative {
		return nil, false
	}
	fits := func(bits int) bool {
		switch {
		case unsigned:
			return size <= math.MaxUint64>>(64-bits)
		case negative:
			return size <= 1<<(bits-1)
		}
		return size < 1<<(bits-1)
	}
	n := int64(size)
	if negative {
		n = -n
	}
	switch kind {
	case 'b':
		return int8(n), fits(8)
	case 's':
		return int16(n), fits(16)
	case 'l':
		return n, fits(64)
	}
	return int32(n), fits(32)
}

func fraction(w string) (any, bool) {
	digits, suffix := w, w[len(w)-1]|0x20
	if suffix == 'f' || suffix == 'd' {
		digits = w[:len(w)-1]
	} else if !strings.ContainsAny(w, ".eE") {
		return nil, false
	}
	for i := range len(digits) {
		switch c := digits[i]; {
		case c == '_' && (i == 0 || i == len(digits)-1 || !isDigit(digits[i-1]) && digits[i-1] != '_' || !isDigit(digits[i+1]) && digits[i+1] != '_'):
			return nil, false
		case !isDigit(c) && !strings.ContainsRune("+-._eE", rune(c)):
			return nil, false
		}
	}
	bits := 64
	if suffix == 'f' {
		bits = 32
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(digits, "_", ""), bits)
	if suffix == 'f' {
		return float32(v), err == nil
	}
	return v, err == nil
}

// Decimal writes a number the way Java prints it, because players compare it with vanilla.
func Decimal(v float64, bits int) string {
	switch {
	case math.IsInf(v, 0):
		return strings.TrimPrefix(strconv.FormatFloat(v, 'g', -1, bits)[:1], "+") + "Infinity"
	case v != 0 && (math.Abs(v) < 1e-3 || math.Abs(v) >= 1e7):
		mantissa, exponent, _ := strings.Cut(strconv.FormatFloat(v, 'e', -1, bits), "e")
		n, _ := strconv.Atoi(exponent)
		return withPoint(mantissa) + "E" + strconv.Itoa(n)
	}
	return withPoint(strconv.FormatFloat(v, 'f', -1, bits))
}

func withPoint(s string) string {
	if strings.Contains(s, ".") || s == "NaN" {
		return s
	}
	return s + ".0"
}
