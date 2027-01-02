// Package classfile reads Java class files, chapter 4 of the JVM specification.
package classfile

import (
	"encoding/binary"
	"fmt"
	"unsafe"
)

// MaxMajor is the newest version that Parse accepts, Java 25.
const MaxMajor = 69

// ErrVersion is what Parse returns for a class of a newer Java.
type ErrVersion struct {
	Name         string
	Major, Minor uint16
}

func (e *ErrVersion) Error() string {
	return fmt.Sprintf("class file version %d.%d is newer than %d", e.Major, e.Minor, MaxMajor)
}

// File is a class. It keeps the data that Parse got and reads what is seldom needed from there each time.
type File struct {
	Minor, Major    uint16
	Access          uint16
	Name, Super     string // java/lang/Object; only Object and modules have no super class
	Interfaces      []string
	Fields, Methods []Member
	Pool            Pool
	IsRecord        bool

	// Where the contents of attributes begin in the data, 0 for those that are missing.
	source, signature, bootstraps, inner, enclosing, host, nest, permitted, record, annotations, types uint32
	components                                                                                         []Member // of a record
}

// Member is a field, a method or a component of a record.
type Member struct {
	file       *File
	attributes uint32 // where their number is in the data
	code       uint32 // where the content of Code begins, 0 when there is none
	Access     uint16
	name, desc uint16
	Constant   uint16 // index of the ConstantValue, 0 when there is none

	// Annotations of the JDK that matter to the VM. Only classes of the boot loader may use them.
	CallerSensitive, Hidden, ForceInline, Stable bool
}

// Parameter of a method, from MethodParameters.
type Parameter struct {
	Name   string
	Access uint16
}

// Code of a method.
type Code struct {
	MaxStack, MaxLocals uint16
	Bytes               []byte
	Handlers            []Handler
}

// Handler is a row of the exception table. Type 0 catches everything.
type Handler struct{ Start, End, Target, Type uint16 }

// Line begins at PC.
type Line struct{ PC, Line uint16 }

// Bootstrap method with its static arguments, all indices of the pool.
type Bootstrap struct {
	Method uint16
	Args   []uint16
}

// Inner is a row of InnerClasses. Outer and Name may be "".
type Inner struct {
	Class, Outer, Name string
	Access             uint16
}

// Parse reads a class file. It accepts whatever keeps later stages safe and is not a verifier. Nobody may write to data afterwards. Its errors
// are in the words of a real JVM where programs may have seen them, with a zero in place of the name by which the class was asked for.
func Parse(data []byte) (*File, error) {
	r := &reader{b: data}
	f := &File{}
	if r.u4() != 0xcafebabe {
		if len(data) >= 8 { // shorter ones are cut off
			r.fail("Incompatible magic value %d in class file \x00", binary.BigEndian.Uint32(data))
		}
		r.fail("Truncated class file")
	}
	f.Minor, f.Major = r.u2(), r.u2()
	if r.err == nil && (f.Major < 45 || f.Major > 400) {
		return nil, &ErrVersion{"", f.Major, f.Minor}
	}
	newer := f.Major > MaxMajor
	f.Pool = r.pool(data)
	f.Access = r.u2()
	f.Name = r.class(f.Pool, false)
	if newer && r.err == nil {
		return nil, &ErrVersion{f.Name, f.Major, f.Minor}
	}
	f.Super = r.class(f.Pool, true)
	if r.err == nil && f.Super == "" && f.Name != "java/lang/Object" && f.Access&0x8000 == 0 {
		r.fail("no super class")
	}
	f.Interfaces = r.classes(f.Pool)
	f.Fields = f.members(r, false)
	f.Methods = f.members(r, true)
	r.attributes(f.Pool, func(name string, a *reader) {
		at := f.at(a.b)
		switch name {
		case "SourceFile":
			f.source = at
			a.text(f.Pool)
		case "Signature":
			f.signature = at
			a.text(f.Pool)
		case "BootstrapMethods":
			f.bootstraps = at
			for n := a.u2(); n > 0 && a.err == nil; n-- {
				if m := a.u2(); !f.Pool.has(m, 1<<TagMethodHandle) {
					a.fail("bootstrap method %d", m)
				}
				for k := a.u2(); k > 0 && a.err == nil; k-- {
					if i := a.u2(); f.Pool.Tag(i) == 0 {
						a.fail("argument %d of a bootstrap method", i)
					}
				}
			}
		case "InnerClasses":
			f.inner = at
			a.inner(f.Pool)
		case "EnclosingMethod":
			f.enclosing = at
			a.class(f.Pool, false)
			a.u2()
		case "NestHost":
			f.host = at
			a.class(f.Pool, false)
		case "NestMembers":
			f.nest = at
			a.classes(f.Pool)
		case "PermittedSubclasses":
			f.permitted = at
			a.classes(f.Pool)
		case "Record":
			f.IsRecord, f.record = true, at
			for n := a.u2(); n > 0 && a.err == nil; n-- {
				m := Member{file: f, name: a.textAt(f.Pool), desc: a.textAt(f.Pool)}
				m.read(a)
				f.components = append(f.components, m)
			}
		case "RuntimeVisibleAnnotations":
			f.annotations = at
		case "RuntimeVisibleTypeAnnotations":
			f.types = at
		}
	})
	if r.err == nil {
		n := 0
		if f.bootstraps != 0 {
			n = int(binary.BigEndian.Uint16(data[f.bootstraps:]))
		}
		for i := range f.Pool.Len() {
			if e := f.Pool.At(uint16(i)); (e.Tag == TagDynamic || e.Tag == TagInvokeDynamic) && int(e.A) >= n {
				r.fail("constant %d asks for bootstrap method %d of %d", i, e.A, n)
			}
		}
	}
	if r.err == nil && len(r.b) > 0 {
		r.fail("Extra bytes at the end of class file \x00")
	}
	if r.err != nil {
		return nil, r.err
	}
	return f, nil
}

// at is the place of a part of the data, which ends with the capacity of the slice. It is never 0.
func (f *File) at(b []byte) uint32 {
	d := f.Pool.data
	if len(b) == 0 {
		return 0
	}
	return uint32(uintptr(ptr(b)) - uintptr(ptr(d)))
}

// content is an attribute whose content begins at a place. Its length stands before it.
func (f *File) content(at uint32) []byte {
	if at == 0 {
		return nil
	}
	n := binary.BigEndian.Uint32(f.Pool.data[at-4:])
	return f.Pool.data[at:][:n:n]
}

func (f *File) reader(at uint32) *reader { return &reader{b: f.content(at)} }

// SourceFile is the name of the file that was compiled, or "".
func (f *File) SourceFile() string { return f.textOf(f.source) }

// Signature has the generic types, or is "".
func (f *File) Signature() string { return f.textOf(f.signature) }

func (f *File) textOf(at uint32) string {
	if at == 0 {
		return ""
	}
	return f.reader(at).text(f.Pool)
}

// Bootstrap returns a bootstrap method. It is zero when there is none.
func (f *File) Bootstrap(i int) (b Bootstrap) {
	r := f.reader(f.bootstraps)
	for n := int(r.u2()); n > 0; n-- {
		b.Method = r.u2()
		k := int(r.u2())
		if i == 0 {
			b.Args = make([]uint16, k)
			for j := range b.Args {
				b.Args[j] = r.u2()
			}
			return b
		}
		r.take(2 * k)
		i--
	}
	return Bootstrap{}
}

// InnerClasses returns the rows of the attribute.
func (f *File) InnerClasses() []Inner {
	if f.inner == 0 {
		return nil
	}
	return f.reader(f.inner).inner(f.Pool)
}

func (r *reader) inner(p Pool) (l []Inner) {
	for n := r.u2(); n > 0 && r.err == nil; n-- {
		l = append(l, Inner{r.class(p, false), r.class(p, true), r.text(p), r.u2()})
	}
	return l
}

// Enclosing is the class and the method in which this one stands, all "" when it stands in none.
func (f *File) Enclosing() (class, method, desc string) {
	if f.enclosing == 0 {
		return "", "", ""
	}
	r := f.reader(f.enclosing)
	class = r.class(f.Pool, false)
	method, desc = f.Pool.NameAndType(r.u2())
	return class, method, desc
}

// NestHost is "" for a class that is its own host.
func (f *File) NestHost() string {
	if f.host == 0 {
		return ""
	}
	return f.reader(f.host).class(f.Pool, false)
}

// NestMembers are the classes of the nest of a host.
func (f *File) NestMembers() []string { return f.names(f.nest) }

// PermittedSubclasses is nil for a class that is not sealed.
func (f *File) PermittedSubclasses() []string { return f.names(f.permitted) }

func (f *File) names(at uint32) []string {
	if at == 0 {
		return nil
	}
	if l := f.reader(at).classes(f.Pool); l != nil {
		return l
	}
	return []string{}
}

// Record returns the components.
func (f *File) Record() []Member { return f.components }

// Annotations and TypeAnnotations are what is visible at run time, as the reflection of the library reads it: the content of the attributes.
func (f *File) Annotations() []byte     { return f.content(f.annotations) }
func (f *File) TypeAnnotations() []byte { return f.content(f.types) }

func (r *reader) text(p Pool) string {
	i := r.u2()
	if i != 0 && !p.has(i, 1<<TagUtf8) {
		r.fail("constant %d is no text", i)
	}
	return p.Utf8(i)
}

func (r *reader) class(p Pool, optional bool) string {
	i := r.u2()
	if !p.has(i, 1<<TagClass) && !(optional && i == 0) {
		r.fail("constant %d is no class", i)
	}
	return p.Name(i)
}

func (r *reader) classes(p Pool) []string {
	n := int(r.u2())
	if n == 0 || n > len(r.b)/2 {
		if n > 0 {
			r.fail("%d classes do not fit", n)
		}
		return nil
	}
	s := make([]string, n)
	for i := range s {
		s[i] = r.class(p, false)
	}
	return s
}

// textAt is text, as an index.
func (r *reader) textAt(p Pool) uint16 {
	i := r.u2()
	if !p.has(i, 1<<TagUtf8) {
		r.fail("constant %d is no text", i)
	}
	return i
}

func (f *File) members(r *reader, methods bool) []Member {
	n := int(r.u2())
	if n > len(r.b)/8 {
		r.fail("%d members do not fit", n)
		return nil
	}
	l := make([]Member, n)
	for i := range l {
		m := &l[i]
		m.file, m.Access, m.name, m.desc = f, r.u2(), r.textAt(f.Pool), r.textAt(f.Pool)
		m.read(r)
		if r.err != nil {
			return nil
		}
		name, desc := m.Name(), m.Desc()
		if methods && ArgSlots(desc) < 0 || !methods && TypeLen(desc) != len(desc) || name == "" {
			r.fail("descriptor %q of %q", desc, name)
		}
		if methods && m.Access&0x0500 == 0 && m.code == 0 {
			r.fail("method %s%s has no code", name, desc)
		}
	}
	return l
}

// read checks the attributes of a member and notes what is needed often.
func (m *Member) read(r *reader) {
	p := m.file.Pool
	m.attributes = m.file.at(r.b)
	r.attributes(p, func(name string, a *reader) {
		switch name {
		case "Code":
			m.code = m.file.at(a.b)
			a.code(p)
		case "ConstantValue":
			m.Constant = a.u2()
			if !p.has(m.Constant, 1<<TagInteger|1<<TagFloat|1<<TagLong|1<<TagDouble|1<<TagString) {
				a.fail("constant value %d", m.Constant)
			}
		case "Signature":
			a.text(p)
		case "Exceptions":
			a.classes(p)
		case "MethodParameters":
			for n := a.u1(); n > 0 && a.err == nil; n-- {
				a.text(p)
				a.u2()
			}
		case "RuntimeVisibleAnnotations":
			m.marks(p, a)
		}
	})
}

// Name and Desc are what the class file says.
func (m *Member) Name() string { return m.file.Pool.Utf8(m.name) }
func (m *Member) Desc() string { return m.file.Pool.Utf8(m.desc) }

// find returns the content of an attribute, nil when there is none.
func (m *Member) find(what string) (content []byte) {
	if m.attributes == 0 {
		return nil
	}
	r := &reader{b: m.file.Pool.data[m.attributes:]}
	for n := r.u2(); n > 0 && r.err == nil; n-- {
		name := m.file.Pool.Utf8(r.u2())
		if b := r.take(int(r.u4())); name == what {
			return b
		}
	}
	return nil
}

// Signature has the generic types, or is "".
func (m *Member) Signature() string {
	if b := m.find("Signature"); b != nil {
		return (&reader{b: b}).text(m.file.Pool)
	}
	return ""
}

// Exceptions are those that the method declares.
func (m *Member) Exceptions() []string {
	if b := m.find("Exceptions"); b != nil {
		return (&reader{b: b}).classes(m.file.Pool)
	}
	return nil
}

// Parameters is nil when the class does not name them.
func (m *Member) Parameters() []Parameter {
	b := m.find("MethodParameters")
	if b == nil {
		return nil
	}
	r, l := &reader{b: b}, []Parameter{}
	for n := r.u1(); n > 0 && r.err == nil; n-- {
		l = append(l, Parameter{r.text(m.file.Pool), r.u2()})
	}
	return l
}

// These are the contents of the attributes, nil for those that are missing.
func (m *Member) Annotations() []byte     { return m.find("RuntimeVisibleAnnotations") }
func (m *Member) ParamAnnots() []byte     { return m.find("RuntimeVisibleParameterAnnotations") }
func (m *Member) TypeAnnotations() []byte { return m.find("RuntimeVisibleTypeAnnotations") }
func (m *Member) DefaultValue() []byte    { return m.find("AnnotationDefault") }

// Limits are the number of operands and of locals, when there is code.
func (m *Member) Limits() (stack, locals uint16, ok bool) {
	if m.code == 0 {
		return 0, 0, false
	}
	b := m.file.Pool.data[m.code:]
	return binary.BigEndian.Uint16(b), binary.BigEndian.Uint16(b[2:]), true
}

// Bytecode is the code alone, nil when there is none.
func (m *Member) Bytecode() []byte {
	if m.code == 0 {
		return nil
	}
	b := m.file.Pool.data[m.code+4:]
	n := binary.BigEndian.Uint32(b)
	return b[4:][:n:n]
}

// Code reads the code, nil when there is none.
func (m *Member) Code() *Code {
	if m.code == 0 {
		return nil
	}
	return m.file.reader(m.code).code(m.file.Pool)
}

// inCode calls f with each attribute of the code until it returns false.
func (m *Member) inCode(f func(name string, a *reader) bool) {
	if m.code == 0 {
		return
	}
	r := m.file.reader(m.code)
	r.take(4)
	r.take(int(r.u4()))
	r.take(8 * int(r.u2()))
	for n := r.u2(); n > 0 && r.err == nil; n-- {
		name := m.file.Pool.Utf8(r.u2())
		if a := (&reader{b: r.take(int(r.u4()))}); !f(name, a) {
			return
		}
	}
}

// Line is the line of the source at a place in the bytecode, or 0 when the class does not say it.
func (m *Member) Line(pc int) int {
	line, best := 0, -1
	m.inCode(func(name string, a *reader) bool {
		if name == "LineNumberTable" {
			for k := a.u2(); k > 0 && a.err == nil; k-- {
				if from, l := int(a.u2()), int(a.u2()); from <= pc && from > best && a.err == nil {
					line, best = l, from
				}
			}
		}
		return true
	})
	return line
}

// Lines returns the whole table, in the order of the file.
func (m *Member) Lines() (l []Line) {
	m.inCode(func(name string, a *reader) bool {
		if name == "LineNumberTable" {
			for k := a.u2(); k > 0 && a.err == nil; k-- {
				l = append(l, Line{a.u2(), a.u2()})
			}
		}
		return true
	})
	return l
}

// Local returns the name of a local in the source at a place in the bytecode, or "" when the class does not say it.
func (m *Member) Local(pc, slot int) (local string) {
	m.inCode(func(name string, a *reader) bool {
		if name != "LocalVariableTable" {
			return true
		}
		for k := a.u2(); k > 0 && a.err == nil; k-- {
			start, length, name := int(a.u2()), int(a.u2()), a.u2()
			a.u2() // the type
			if n := int(a.u2()); n == slot && start <= pc && pc < start+length && a.err == nil {
				local = m.file.Pool.Utf8(name)
				return false
			}
		}
		return true
	})
	return local
}

// marks looks for annotations without members at the beginning, which is how the JDK marks methods for the VM.
func (m *Member) marks(p Pool, a *reader) {
	r := &reader{b: a.b}
	for n := r.u2(); n > 0; n-- {
		switch p.Utf8(r.u2()) {
		case "Ljdk/internal/reflect/CallerSensitive;":
			m.CallerSensitive = true
		case "Ljdk/internal/vm/annotation/Hidden;", "Ljava/lang/invoke/LambdaForm$Hidden;":
			m.Hidden = true
		case "Ljdk/internal/vm/annotation/ForceInline;":
			m.ForceInline = true
		case "Ljdk/internal/vm/annotation/Stable;":
			m.Stable = true
		}
		if r.u2() != 0 {
			return
		}
	}
}

func (r *reader) attributes(p Pool, f func(name string, a *reader)) {
	for n := r.u2(); n > 0 && r.err == nil; n-- {
		name := r.text(p)
		a := &reader{b: r.take(int(r.u4()))}
		if r.err != nil {
			return
		}
		if f(name, a); a.err != nil {
			r.fail("attribute %s: %w", name, a.err)
		}
	}
}

func (r *reader) code(p Pool) *Code {
	c := &Code{MaxStack: r.u2(), MaxLocals: r.u2()}
	n := r.u4()
	if n == 0 || n > 0xffff {
		r.fail("code of %d bytes", n)
		return nil
	}
	c.Bytes = r.take(int(n))
	k := int(r.u2())
	if k > 0 && k <= len(r.b)/8 {
		c.Handlers = make([]Handler, 0, k)
	}
	for ; k > 0 && r.err == nil; k-- {
		h := Handler{r.u2(), r.u2(), r.u2(), r.u2()}
		if h.Start >= h.End || uint32(h.End) > n || uint32(h.Target) >= n || h.Type != 0 && !p.has(h.Type, 1<<TagClass) {
			r.fail("exception handler from %d to %d at %d", h.Start, h.End, h.Target)
		}
		c.Handlers = append(c.Handlers, h)
	}
	r.attributes(p, func(string, *reader) {})
	return c
}

func ptr(b []byte) unsafe.Pointer { return unsafe.Pointer(unsafe.SliceData(b)) }
