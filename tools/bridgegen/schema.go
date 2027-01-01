package main

import (
	"cmp"
	"crypto/sha256"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
)

const maxEvent = ring.WantedBits - 1

type typeRef struct {
	list, opt *typeRef
	name      string
}

type field struct {
	name string
	typ  typeRef
	mut  bool
}

type enum struct {
	name   string
	base   string
	values []string
}

type structure struct {
	name   string
	fields []field
}

type method struct {
	number int
	kind   string // call, note or op
	group  string
	name   string
	params []field
	result *typeRef
	thread string
	pure   bool
	loads  bool
	oneway bool
}

type event struct {
	number int
	name   string
	async  bool
	cancel bool
	fields []field
}

type schema struct {
	version int
	hash    uint64
	enums   []enum
	structs []structure
	methods []method
	events  []event
}

var primitives = map[string]int{
	"bool": 1, "u8": 1, "i8": 1, "u16": 2, "i16": 2, "u32": 4, "i32": 4, "i64": 8, "f32": 4, "f64": 8, "str": 4, "bytes": 4, "uuid": 16,
	"text": 4, "nbt": 4, "item": 12, "state": 4, "pos": 12, "vec": 24, "world": 4, "entity": 4, "player": 4, "inv": 4,
}

type lexeme struct {
	text string
	line int
}

func scan(src string) ([]lexeme, error) {
	var out []lexeme
	for n, line := range strings.Split(src, "\n") {
		line, _, _ = strings.Cut(line, "//")
		for i := 0; i < len(line); {
			c := rune(line[i])
			j := i + 1
			switch {
			case c == ' ' || c == '\t' || c == '\r':
				i++
				continue
			case strings.HasPrefix(line[i:], "->"):
				j = i + 2
			case unicode.IsDigit(c):
				for j < len(line) && unicode.IsDigit(rune(line[j])) {
					j++
				}
			case c < unicode.MaxASCII && unicode.IsLetter(c):
				for j < len(line) && line[j] < unicode.MaxASCII && (unicode.IsLetter(rune(line[j])) || unicode.IsDigit(rune(line[j]))) {
					j++
				}
			case !strings.ContainsRune("{}()<>,;:.", c):
				return nil, fmt.Errorf("line %d: unexpected character %q", n+1, c)
			}
			out = append(out, lexeme{line[i:j], n + 1})
			i = j
		}
	}
	return out, nil
}

type parser struct {
	toks []lexeme
	at   int
	err  error
}

func (p *parser) peek() string {
	if p.err != nil || p.at >= len(p.toks) {
		return ""
	}
	return p.toks[p.at].text
}

func (p *parser) line() int {
	if len(p.toks) == 0 {
		return 1
	}
	return p.toks[min(p.at, len(p.toks)-1)].line
}

func (p *parser) fail(format string, args ...any) {
	if p.err == nil {
		p.err = fmt.Errorf("line %d: %s", p.line(), fmt.Sprintf(format, args...))
	}
}

func (p *parser) next() string {
	t := p.peek()
	if t == "" {
		p.fail("unexpected end of file")
		return ""
	}
	p.at++
	return t
}

func (p *parser) expect(want string) {
	if got := p.peek(); got != want {
		p.fail("expected %q, found %q", want, got)
		return
	}
	p.at++
}

func (p *parser) accept(want string) bool {
	if p.peek() != want {
		return false
	}
	p.at++
	return true
}

func (p *parser) number() int {
	n, err := strconv.Atoi(p.peek())
	if err != nil {
		p.fail("expected a number, found %q", p.peek())
	}
	p.at++
	return n
}

func (p *parser) lower() string {
	if t := p.peek(); t == "" || !unicode.IsLower(rune(t[0])) {
		p.fail("expected a lower-case name, found %q", t)
	}
	return p.next()
}

func (p *parser) upper() string {
	if t := p.peek(); t == "" || !unicode.IsUpper(rune(t[0])) {
		p.fail("expected an upper-case name, found %q", t)
	}
	return p.next()
}

func (p *parser) typ() typeRef {
	name := p.next()
	if name != "list" && name != "opt" {
		return typeRef{name: name}
	}
	p.expect("<")
	inner := p.typ()
	p.expect(">")
	if name == "list" {
		return typeRef{list: &inner}
	}
	return typeRef{opt: &inner}
}

func (p *parser) params() []field {
	var out []field
	p.expect("(")
	for p.err == nil && p.peek() != ")" {
		if len(out) > 0 {
			p.expect(",")
		}
		out = append(out, field{name: p.lower(), typ: p.typ()})
	}
	p.expect(")")
	return out
}

func (p *parser) fields(mut bool) []field {
	var out []field
	p.expect("{")
	for p.err == nil && p.peek() != "}" {
		m := mut && p.accept("mut")
		out = append(out, field{name: p.lower(), typ: p.typ(), mut: m})
		p.expect(";")
	}
	p.expect("}")
	return out
}

func (p *parser) enum() enum {
	e := enum{name: p.upper()}
	p.expect(":")
	e.base = p.next()
	if e.base != "u8" {
		p.fail("enum %s must be based on u8", e.name)
	}
	p.expect("{")
	for p.err == nil {
		e.values = append(e.values, p.lower())
		if !p.accept(",") {
			break
		}
	}
	p.expect("}")
	return e
}

func (p *parser) method(kind string) method {
	m := method{kind: kind, number: p.number(), name: p.lower(), thread: "main", oneway: kind == "note"}
	if kind == "op" {
		p.expect(".")
		m.group, m.name = m.name, p.lower()
	}
	m.params = p.params()
	if kind != "note" && p.accept("->") {
		t := p.typ()
		m.result = &t
	}
	if kind != "op" {
		p.expect(";")
		return m
	}
	m.thread = p.next()
	if !slices.Contains([]string{"main", "sync", "free"}, m.thread) {
		p.fail("unknown thread class %q", m.thread)
	}
	m.pure = p.accept("pure")
	m.loads = p.accept("loads")
	m.oneway = p.accept("oneway")
	if t := p.next(); !slices.Contains([]string{"T0", "T1", "T2", "T3"}, t) {
		p.fail("unknown tier %q", t)
	}
	p.expect(";")
	if m.oneway && m.result != nil {
		p.fail("%s.%s is one-way and cannot return a value", m.group, m.name)
	}
	if m.pure && (m.loads || m.result == nil) {
		p.fail("%s.%s cannot leave everything as it is", m.group, m.name)
	}
	return m
}

func (p *parser) event() event {
	e := event{number: p.number(), name: p.upper()}
	switch t := p.next(); t {
	case "main":
	case "async":
		e.async = true
	default:
		p.fail("unknown thread class %q", t)
	}
	e.cancel = p.accept("cancel")
	if t := p.next(); !slices.Contains([]string{"E0", "E1", "E2", "E3"}, t) {
		p.fail("unknown tier %q", t)
	}
	e.fields = p.fields(true)
	return e
}

func parse(src string) (*schema, error) {
	toks, err := scan(src)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	s := &schema{}
	p.expect("schema")
	s.version = p.number()
	p.expect(";")
	for p.err == nil && p.at < len(p.toks) {
		switch kind := p.next(); kind {
		case "enum":
			s.enums = append(s.enums, p.enum())
		case "struct":
			s.structs = append(s.structs, structure{p.upper(), p.fields(false)})
		case "call", "note", "op":
			s.methods = append(s.methods, p.method(kind))
		case "event":
			s.events = append(s.events, p.event())
		default:
			p.at--
			p.fail("unexpected %q", kind)
		}
	}
	if p.err != nil {
		return nil, p.err
	}
	var canon strings.Builder
	for _, t := range toks {
		canon.WriteString(t.text)
		canon.WriteByte(' ')
	}
	sum := sha256.Sum256([]byte(canon.String()))
	s.hash = binary.LittleEndian.Uint64(sum[:])
	return s, s.check()
}

func (s *schema) findStruct(name string) *structure {
	for i := range s.structs {
		if s.structs[i].name == name {
			return &s.structs[i]
		}
	}
	return nil
}

func (s *schema) isEnum(name string) bool {
	return slices.ContainsFunc(s.enums, func(e enum) bool { return e.name == name })
}

func (s *schema) checkType(t typeRef) error {
	if inner := cmp.Or(t.list, t.opt); inner != nil {
		if inner.name == "" {
			return errors.New("list and opt cannot contain each other or themselves")
		}
		t = *inner
	}
	if primitives[t.name] == 0 && s.findStruct(t.name) == nil && !s.isEnum(t.name) {
		return fmt.Errorf("undefined type %s", t.name)
	}
	return nil
}

func (s *schema) checkFields(owner string, fields []field) error {
	seen := map[string]bool{}
	for _, f := range fields {
		if seen[f.name] {
			return fmt.Errorf("%s: duplicate field %s", owner, f.name)
		}
		seen[f.name] = true
		if err := s.checkType(f.typ); err != nil {
			return fmt.Errorf("%s.%s: %w", owner, f.name, err)
		}
	}
	return nil
}

func (s *schema) check() error {
	names := map[string]bool{}
	claim := func(space, name string) error {
		if names[space+" "+name] {
			return fmt.Errorf("duplicate %s %s", space, name)
		}
		names[space+" "+name] = true
		return nil
	}
	for _, e := range s.enums {
		if err := claim("type", e.name); err != nil {
			return err
		}
	}
	for _, st := range s.structs {
		if err := claim("type", st.name); err != nil {
			return err
		}
		if len(st.fields) == 0 {
			return fmt.Errorf("struct %s is empty", st.name)
		}
		if err := s.checkFields(st.name, st.fields); err != nil {
			return err
		}
		if err := s.checkCycle(st.name, nil); err != nil {
			return err
		}
	}
	for _, m := range s.methods {
		for _, err := range []error{claim("method", strconv.Itoa(m.number)), claim("method", m.full()), s.checkFields(m.full(), m.params)} {
			if err != nil {
				return err
			}
		}
		if m.number == 0 || m.number > 0xffff {
			return fmt.Errorf("%s: number %d is out of range", m.full(), m.number)
		}
		if m.result != nil {
			if err := s.checkType(*m.result); err != nil {
				return fmt.Errorf("%s: %w", m.full(), err)
			}
		}
	}
	for _, e := range s.events {
		for _, err := range []error{claim("event", strconv.Itoa(e.number)), claim("type", e.name), s.checkFields(e.name, e.fields)} {
			if err != nil {
				return err
			}
		}
		if e.number == 0 || e.number > maxEvent {
			return fmt.Errorf("event %s: number %d is out of range", e.name, e.number)
		}
		if n := len(e.mutable()); n > 31 {
			return fmt.Errorf("event %s: %d changeable fields, at most 31 fit the answer", e.name, n)
		}
	}
	return nil
}

func (s *schema) checkCycle(name string, path []string) error {
	if slices.Contains(path, name) {
		return fmt.Errorf("struct %s contains itself", name)
	}
	st := s.findStruct(name)
	if st == nil {
		return nil
	}
	for _, f := range st.fields {
		if err := s.checkCycle(leaf(f.typ), append(path, name)); err != nil {
			return err
		}
	}
	return nil
}

func leaf(t typeRef) string {
	switch {
	case t.list != nil:
		return leaf(*t.list)
	case t.opt != nil:
		return leaf(*t.opt)
	}
	return t.name
}

// size returns the fewest bytes a value can take on the wire.
func (s *schema) size(t typeRef) int {
	switch {
	case t.list != nil:
		return 4
	case t.opt != nil:
		return 1
	case s.isEnum(t.name):
		return 1
	case primitives[t.name] != 0:
		return primitives[t.name]
	}
	n := 0
	for _, f := range s.findStruct(t.name).fields {
		n += s.size(f.typ)
	}
	return n
}

func (m method) full() string {
	if m.group == "" {
		return m.name
	}
	return m.group + "." + m.name
}

func (e event) mutable() []field {
	return slices.DeleteFunc(slices.Clone(e.fields), func(f field) bool { return !f.mut })
}

// eventStructs returns the structs that events use, directly or not.
func (s *schema) eventStructs() map[string]bool {
	used := map[string]bool{}
	var visit func(fields []field)
	visit = func(fields []field) {
		for _, f := range fields {
			if st := s.findStruct(leaf(f.typ)); st != nil && !used[st.name] {
				used[st.name] = true
				visit(st.fields)
			}
		}
	}
	for _, e := range s.events {
		visit(e.fields)
	}
	return used
}
