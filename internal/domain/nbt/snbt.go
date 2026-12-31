package nbt

import (
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// Format renders v as stringified NBT.
func Format(v any) string { return string(appendSNBT(nil, v, false)) }

// Sorted is Format with the keys in their order, as the game puts data into texts.
func Sorted(v any) string { return string(appendSNBT(nil, v, true)) }

func appendSNBT(b []byte, v any, sorted bool) []byte {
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
			b = appendSNBT(comma(b, i), x, sorted)
		}
		return append(b, ']')
	case *Compound:
		b = append(b, '{')
		order := make([]int, v.Len())
		for i := range order {
			order[i] = i
		}
		if sorted {
			slices.SortFunc(order, func(x, y int) int {
				a, _ := v.At(x)
				b, _ := v.At(y)
				return strings.Compare(a, b)
			})
		}
		for i, at := range order {
			k, x := v.At(at)
			b = comma(b, i)
			if isBareKey(k) {
				b = append(b, k...)
			} else {
				b = appendQuoted(b, k)
			}
			b = appendSNBT(append(b, ':'), x, sorted)
		}
		return append(b, '}')
	case Raw:
		return appendSNBT(b, NewReader(v.Data).Value(v.Kind), sorted)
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

// appendQuoted uses the kind of quotation mark that is not the first one in the text.
func appendQuoted(b []byte, s string) []byte {
	quote := byte('"')
	if i := strings.IndexAny(s, `"'`); i >= 0 && s[i] == '"' {
		quote = '\''
	}
	b = append(b, quote)
	for i := 0; i < len(s); i++ {
		switch c := s[i]; c {
		case quote, '\\':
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
	return append(b, quote)
}

// SyntaxError is the first thing that was missing at the furthest place that could be read.
type SyntaxError struct {
	Pos  int
	Key  string // of the message that clients show, with Args. "" when they have none
	Args []any
}

func (e *SyntaxError) Error() string {
	what := strings.ReplaceAll(strings.TrimPrefix(e.Key, "snbt.parser."), "_", " ")
	switch e.Key {
	case "":
		what = "nesting too deep"
	case trailing:
		what = "trailing data"
	case literal:
		what = "expected"
	}
	for _, a := range e.Args {
		what += fmt.Sprintf(" %v", a)
	}
	return fmt.Sprintf("snbt: %s at %d", what, e.Pos)
}

const (
	literal  = "argument.literal.incorrect"
	trailing = "command.expected.separator"
	noWord   = "snbt.parser.expected_unquoted_string"
	noText   = "snbt.parser.invalid_string_contents"
	noNumber = "snbt.parser.number_parse_failure"
)

// Parse reads one stringified NBT value that spans the whole input.
func Parse(s string) (any, error) {
	p := parser{s: s, unnamed: true}
	v, err := p.value(0)
	if err != nil {
		return nil, err
	}
	if p.space(); p.i != len(s) {
		return nil, p.fail(trailing)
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
	unnamed bool   // keys may be empty, as they are around the elements of mixed lists
	open    string // what could go on behind the value that was read last
}

func (p *parser) fail(key string, args ...any) error { return &SyntaxError{p.i, key, args} }

// expect skips a byte. Without it, the last value could have gone on, too, which is told first.
func (p *parser) expect(c byte) error {
	if p.peek() == c {
		p.i++
		return nil
	}
	if p.open == "." && p.i > 0 && strings.IndexByte("bBsSlLfFdD", p.peek()) >= 0 && p.i+1 < len(p.s) {
		p.i++ // blanks may be in front of the letter of a number
	} else if p.open != "" {
		return p.fail(literal, p.open)
	}
	p.space()
	return p.fail(literal, string(c))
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

func (p *parser) value(depth int) (v any, err error) {
	if depth > MaxDepth {
		return nil, p.fail("")
	}
	p.open = ""
	switch c := p.peek(); {
	case c == '{':
		v, err = p.compound(depth)
		p.open = ""
		return v, err
	case c == '[':
		if p.i+2 < len(p.s) && p.s[p.i+2] == ';' && strings.IndexByte("BIL", p.s[p.i+1]) >= 0 {
			v, err = p.array()
		} else {
			v, err = p.list(depth)
		}
		p.open = ""
		return v, err
	case c == '"' || c == '\'':
		return p.quoted()
	case startsNumber(c):
		return p.number()
	case isWord(c):
		w := p.word()
		if p.i < len(p.s) && p.s[p.i] == '(' {
			v, err = p.operation(w, depth)
			p.open = ""
			return v, err
		}
		p.open = "("
		return plain(w), nil
	}
	return nil, p.fail(noWord)
}

func startsNumber(c byte) bool { return c == '-' || c == '+' || c == '.' || isDigit(c) }

// operation reads what is in the brackets behind a name and turns it into another value.
func (p *parser) operation(name string, depth int) (any, error) {
	p.i++
	var args []any
	for p.peek() != ')' {
		arg, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}
		args = append(args, arg)
		if err := p.separator(')'); err != nil {
			return nil, err
		}
	}
	p.i++
	switch {
	case name == "bool" && len(args) == 1:
		n, ok := AsFloat64(args[0])
		if !ok {
			return nil, p.fail("snbt.parser.expected_number_or_boolean")
		}
		if n == 0 {
			return int8(0), nil
		}
		return int8(1), nil
	case name == "uuid" && len(args) == 1:
		id, ok := readUUID(args[0])
		if !ok {
			return nil, p.fail("snbt.parser.expected_string_uuid")
		}
		return id, nil
	}
	return nil, p.fail("snbt.parser.no_such_operation", fmt.Sprintf("%s/%d", name, len(args)))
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
			return nil, p.fail(literal, `"`)
		}
		p.open = ""
		if err := p.expect(':'); err != nil {
			return nil, err
		}
		v, err := p.value(depth + 1)
		if err != nil {
			return nil, err
		}
		if key == "" && !p.unnamed {
			if p.open != "" {
				p.space()
				return nil, p.fail(literal, p.open)
			}
			return nil, p.fail("snbt.parser.empty_key")
		}
		c.Put(key, v)
		if err := p.separator('}'); err != nil {
			return nil, err
		}
	}
}

// separator skips a comma unless it is the end.
func (p *parser) separator(end byte) error {
	if p.peek() == end {
		return nil
	}
	return p.expect(',')
}

func (p *parser) list(depth int) (any, error) {
	p.i++
	l := &List{}
	mixed := false
	for p.peek() != ']' {
		if at := p.i; len(l.Items) == 0 && (at == len(p.s) || strings.IndexByte(",:;(){}", p.s[at]) >= 0 && p.s[at] != '{') {
			return nil, p.fail(literal, "B")
		}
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

// array reads whole numbers of one kind. What they are worth is only looked at behind all of them.
func (p *parser) array() (any, error) {
	kind := p.s[p.i+1]
	p.i += 3
	bits := map[byte]int{'B': 8, 'I': 32, 'L': 64}[kind]
	vals := []int64{}
	var wrong *SyntaxError
	refuse := func(key string, args ...any) {
		if wrong == nil {
			wrong = &SyntaxError{Key: key, Args: args}
		}
	}
	for p.peek() != ']' {
		if c := p.peek(); !isDigit(c) && c != '-' && c != '+' {
			return nil, p.fail(literal, "+")
		}
		n := digits(p.s[p.i:])
		if n.end == 0 {
			if _, err := p.number(); err != nil {
				return nil, err
			}
			return nil, p.fail(literal, "u|U")
		}
		p.i += n.end
		size := n.bits()
		if size == 0 {
			size = bits
		}
		if size > bits {
			refuse("snbt.parser.invalid_array_element_type")
		}
		v, ok := n.value(size)
		if !ok {
			refuse(noNumber, n.complaint(size))
		}
		vals = append(vals, v)
		if p.open = "u|U"; n.kind != 0 {
			p.open = ""
		}
		if err := p.separator(']'); err != nil {
			return nil, err
		}
	}
	p.i++
	if wrong != nil {
		wrong.Pos = p.i
		return nil, wrong
	}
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
	return "", p.fail(noText)
}

func (p *parser) escape(b []byte) ([]byte, error) {
	if p.i >= len(p.s) {
		return nil, p.fail(literal, "b")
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
	case 'N': // nobody here knows the names of characters
		if end := strings.IndexByte(p.s[p.i:], '}'); end > 0 && p.s[p.i] == '{' {
			p.i += end + 1
			return nil, p.fail("snbt.parser.invalid_character_name")
		}
		return nil, p.fail(literal, "{")
	default:
		p.i--
		return nil, p.fail(literal, "b")
	}
	if p.i+digits > len(p.s) {
		return nil, p.fail("snbt.parser.expected_hex_escape", digits)
	}
	word := p.s[p.i : p.i+digits]
	r, err := strconv.ParseUint(word, 16, 32)
	if err != nil {
		return nil, p.fail("snbt.parser.expected_hex_escape", digits)
	}
	p.i += digits
	if r > utf8.MaxRune {
		return nil, p.fail("snbt.parser.invalid_codepoint", fmt.Sprintf("U+%08X", r))
	}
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

func plain(w string) any {
	switch strings.ToLower(w) {
	case "true":
		return int8(1)
	case "false":
		return int8(0)
	}
	return w
}

// run is how many digits s begins with. A _ may stand between two of them.
func run(s string) (n int) {
	for i := 0; i < len(s) && (isDigit(s[i]) || s[i] == '_' && i > 0); i++ {
		if s[i] != '_' {
			n = i + 1
		}
	}
	return n
}

// decimal is how long the number with a point, an exponent or one of the letters f and d is that s begins with, or 0.
func decimal(s string) int {
	at := 0
	if s[0] == '-' || s[0] == '+' {
		at = 1
	}
	whole := run(s[at:])
	at += whole
	found := at < len(s) && s[at] == '.'
	if found {
		part := run(s[at+1:])
		at += 1 + part
		whole += part
	}
	if whole == 0 {
		return 0
	}
	if at < len(s) && s[at]|0x20 == 'e' {
		from := at + 1
		if from < len(s) && (s[from] == '-' || s[from] == '+') {
			from++
		}
		if n := run(s[from:]); n > 0 {
			at, found = from+n, true
		}
	}
	if at < len(s) && (s[at]|0x20 == 'f' || s[at]|0x20 == 'd') {
		return at + 1
	}
	if !found {
		return 0
	}
	return at
}

// kindOf is how many letters for the kind of a whole number s begins with.
func kindOf(s string) int {
	kind := func(i int) bool { return i < len(s) && strings.IndexByte("bBsSiIlL", s[i]) >= 0 }
	switch {
	case kind(1) && strings.IndexByte("uUsS", s[0]) >= 0:
		return 2
	case kind(0):
		return 1
	}
	return 0
}

// number reads as much of a word as is one.
func (p *parser) number() (any, error) {
	rest := p.s[p.i:]
	if w := rest[:decimal(rest)]; w != "" {
		if v, ok := fraction(w); ok {
			p.i += len(w)
			if p.open = ""; isDigit(w[len(w)-1]) && !strings.ContainsAny(w, "eE") {
				p.open = "e|E"
			}
			return v, nil
		}
	}
	n := digits(rest)
	switch size := n.bits(); {
	case n.end == 0 && len(n.prefix) > 1: // 0x and nothing
		p.i += len(n.prefix)
		return nil, p.fail("snbt.parser.expected_hex_numeral")
	case n.end == 0:
		p.i += len(n.prefix)
		return nil, p.fail("snbt.parser.expected_decimal_numeral")
	case n.odd:
		p.word()
		return nil, p.fail(literal, "(")
	case n.kind == 0:
		v, ok := n.value(32)
		p.i += n.end
		if p.open = "."; n.base != 10 {
			p.open = "u|U"
		}
		if !ok || n.zero {
			return nil, p.fail(literal, p.open)
		}
		return int32(v), nil
	default:
		v, ok := n.value(size)
		p.i += n.end
		if p.open = ""; !ok || n.zero {
			return nil, p.fail(noNumber, n.complaint(size))
		}
		switch size {
		case 8:
			return int8(v), nil
		case 16:
			return int16(v), nil
		case 32:
			return int32(v), nil
		}
		return v, nil
	}
}

// whole is a whole number. The letter of its kind may have a u or an s in front, for the range it has to be in.
type whole struct {
	prefix    string // sign and base
	digits    string // without _
	base, end int
	kind      byte // b, s, i, l, or 0
	negative  bool
	unsigned  bool
	odd       bool // a _ at the end
	zero      bool // in front of other digits
}

func digits(s string) whole {
	n, at := whole{base: 10}, 0
	if s[0] == '-' || s[0] == '+' {
		n.negative, at = s[0] == '-', 1
	}
	from, fits := at, isDigit
	if len(s) > at+1 && s[at] == '0' {
		switch s[at+1] | 0x20 {
		case 'x':
			n.base, from, fits = 16, at+2, func(c byte) bool { return isDigit(c) || c|0x20 >= 'a' && c|0x20 <= 'f' }
		case 'b':
			if len(s) > at+2 && (s[at+2] == '0' || s[at+2] == '1') {
				n.base, from, fits = 2, at+2, func(c byte) bool { return c == '0' || c == '1' }
			}
		}
	}
	n.prefix = s[:from]
	end := from
	for end < len(s) && (fits(s[end]) || s[end] == '_' && end > from) {
		end++
	}
	if end == from {
		return n
	}
	n.digits, n.odd = strings.ReplaceAll(s[from:end], "_", ""), s[end-1] == '_'
	n.zero, n.unsigned = n.base == 10 && len(n.digits) > 1 && n.digits[0] == '0', n.base != 10
	if letters := strings.ToLower(s[end : end+kindOf(s[end:])]); letters != "" {
		if n.kind = letters[len(letters)-1]; len(letters) == 2 {
			n.unsigned = letters[0] == 'u'
		}
		end += len(letters)
	}
	n.end = end
	return n
}

// bits is how long the kind of the number is, or 0 when it does not say.
func (n *whole) bits() int { return map[byte]int{'b': 8, 's': 16, 'i': 32, 'l': 64}[n.kind] }

func (n *whole) value(bits int) (v int64, ok bool) {
	size, err := strconv.ParseUint(n.digits, n.base, 64)
	if v = int64(size); n.negative {
		v = -v
	}
	switch {
	case err != nil || n.unsigned && n.negative:
		return v, false
	case n.unsigned:
		return v, size <= math.MaxUint64>>(64-bits)
	case n.negative:
		return v, size <= 1<<(bits-1)
	}
	return v, size < 1<<(bits-1)
}

// complaint is what Java says about a number that is too large.
func (n *whole) complaint(bits int) string {
	written := n.digits
	if n.negative {
		written = "-" + written
	}
	switch {
	case n.unsigned && n.negative:
		return written
	case n.unsigned:
		return "out of range: " + written
	case bits < 32:
		return fmt.Sprintf(`Value out of range. Value:"%s" Radix:%d`, written, n.base)
	case n.base != 10:
		return fmt.Sprintf(`For input string: "%s" under radix %d`, written, n.base)
	}
	return fmt.Sprintf(`For input string: "%s"`, written)
}

func isDigit(c byte) bool { return c >= '0' && c <= '9' }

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
