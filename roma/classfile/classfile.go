// Package classfile reads Java class files, chapter 4 of the JVM specification.
package classfile

import "fmt"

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

// File is a class. Slices of bytes in it are parts of the data that Parse got.
type File struct {
	Minor, Major    uint16
	Access          uint16
	Name, Super     string // java/lang/Object; only Object and modules have no super class
	Interfaces      []string
	Fields, Methods []Member
	Pool            Pool

	SourceFile, Signature                          string
	Bootstraps                                     []Bootstrap
	InnerClasses                                   []Inner
	EnclosingClass, EnclosingMethod, EnclosingDesc string
	NestHost                                       string
	NestMembers, PermittedSubclasses               []string
	IsRecord                                       bool
	Record                                         []Member // with Name, Desc, Signature and annotations
	// What is visible at run time, as the reflection of the library reads it: the content of the attributes.
	Annotations, TypeAnnotations []byte
}

// Member is a field, a method or a component of a record.
type Member struct {
	Access          uint16
	Name, Desc      string
	Signature       string
	Constant        uint16 // index of the ConstantValue, 0 when there is none
	Code            *Code
	Exceptions      []string
	Parameters      []Parameter
	Annotations     []byte
	ParamAnnots     []byte
	DefaultValue    []byte
	TypeAnnotations []byte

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
	Lines               []Line // in the order of the file
	locals              []byte // the LocalVariableTable, which only messages need
}

// Local returns the name of a local in the source at a place in the bytecode, or "" when the class does not say it.
func (c *Code) Local(p Pool, pc, slot int) string {
	r := &reader{b: c.locals}
	if len(c.locals) == 0 {
		return ""
	}
	for k := r.u2(); k > 0 && r.err == nil; k-- {
		start, length, name := int(r.u2()), int(r.u2()), r.u2()
		r.u2() // the type
		if n := int(r.u2()); n == slot && start <= pc && pc < start+length && r.err == nil {
			return p.Utf8(name)
		}
	}
	return ""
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

// Parse reads a class file. It accepts whatever keeps later stages safe and is not a verifier.
func Parse(data []byte) (*File, error) {
	r := &reader{b: data}
	f := &File{}
	if r.u4() != 0xcafebabe {
		r.fail("no class file")
	}
	f.Minor, f.Major = r.u2(), r.u2()
	if r.err == nil && (f.Major < 45 || f.Major > 400) {
		r.fail("version %d.%d", f.Major, f.Minor)
	}
	newer := f.Major > MaxMajor
	f.Pool = r.pool()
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
	f.Fields = r.members(f.Pool, false)
	f.Methods = r.members(f.Pool, true)
	r.attributes(f.Pool, func(name string, a *reader) {
		switch name {
		case "SourceFile":
			f.SourceFile = a.text(f.Pool)
		case "Signature":
			f.Signature = a.text(f.Pool)
		case "BootstrapMethods":
			for n := a.u2(); n > 0 && a.err == nil; n-- {
				b := Bootstrap{Method: a.u2()}
				if !f.Pool.has(b.Method, 1<<TagMethodHandle) {
					a.fail("bootstrap method %d", b.Method)
				}
				for k := a.u2(); k > 0 && a.err == nil; k-- {
					i := a.u2()
					if f.Pool.Tag(i) == 0 {
						a.fail("argument %d of a bootstrap method", i)
					}
					b.Args = append(b.Args, i)
				}
				f.Bootstraps = append(f.Bootstraps, b)
			}
		case "InnerClasses":
			for n := a.u2(); n > 0 && a.err == nil; n-- {
				f.InnerClasses = append(f.InnerClasses, Inner{a.class(f.Pool, false), a.class(f.Pool, true), a.text(f.Pool), a.u2()})
			}
		case "EnclosingMethod":
			f.EnclosingClass = a.class(f.Pool, false)
			f.EnclosingMethod, f.EnclosingDesc = f.Pool.NameAndType(a.u2())
		case "NestHost":
			f.NestHost = a.class(f.Pool, false)
		case "NestMembers":
			f.NestMembers = a.classes(f.Pool)
		case "PermittedSubclasses":
			f.PermittedSubclasses = a.classes(f.Pool)
		case "Record":
			f.IsRecord = true
			for n := a.u2(); n > 0 && a.err == nil; n-- {
				m := Member{Name: a.text(f.Pool), Desc: a.text(f.Pool)}
				a.member(f.Pool, &m)
				f.Record = append(f.Record, m)
			}
		case "RuntimeVisibleAnnotations":
			f.Annotations = a.b
		case "RuntimeVisibleTypeAnnotations":
			f.TypeAnnotations = a.b
		}
	})
	if r.err == nil {
		for i := range f.Pool {
			if e := &f.Pool[i]; (e.Tag == TagDynamic || e.Tag == TagInvokeDynamic) && int(e.A) >= len(f.Bootstraps) {
				r.fail("constant %d asks for bootstrap method %d of %d", i, e.A, len(f.Bootstraps))
			}
		}
	}
	if r.err == nil && len(r.b) > 0 {
		r.fail("%d bytes too many", len(r.b))
	}
	if r.err != nil {
		if f.Name != "" {
			return nil, fmt.Errorf("read class %s: %w", f.Name, r.err)
		}
		return nil, fmt.Errorf("read class: %w", r.err)
	}
	return f, nil
}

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

func (r *reader) members(p Pool, methods bool) []Member {
	n := int(r.u2())
	if n > len(r.b)/8 {
		r.fail("%d members do not fit", n)
		return nil
	}
	l := make([]Member, n)
	for i := range l {
		m := &l[i]
		m.Access, m.Name, m.Desc = r.u2(), r.text(p), r.text(p)
		r.member(p, m)
		if r.err != nil {
			return nil
		}
		if methods && ArgSlots(m.Desc) < 0 || !methods && TypeLen(m.Desc) != len(m.Desc) || m.Name == "" {
			r.fail("descriptor %q of %q", m.Desc, m.Name)
		}
		if methods && m.Access&0x0500 == 0 && m.Code == nil {
			r.fail("method %s%s has no code", m.Name, m.Desc)
		}
	}
	return l
}

func (r *reader) member(p Pool, m *Member) {
	r.attributes(p, func(name string, a *reader) {
		switch name {
		case "Code":
			m.Code = a.code(p)
		case "ConstantValue":
			m.Constant = a.u2()
			if !p.has(m.Constant, 1<<TagInteger|1<<TagFloat|1<<TagLong|1<<TagDouble|1<<TagString) {
				a.fail("constant value %d", m.Constant)
			}
		case "Signature":
			m.Signature = a.text(p)
		case "Exceptions":
			m.Exceptions = a.classes(p)
		case "MethodParameters":
			for n := a.u1(); n > 0 && a.err == nil; n-- {
				m.Parameters = append(m.Parameters, Parameter{a.text(p), a.u2()})
			}
		case "RuntimeVisibleAnnotations":
			m.Annotations = a.b
			m.marks(p, a)
		case "RuntimeVisibleParameterAnnotations":
			m.ParamAnnots = a.b
		case "RuntimeVisibleTypeAnnotations":
			m.TypeAnnotations = a.b
		case "AnnotationDefault":
			m.DefaultValue = a.b
		}
	})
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
	for k := r.u2(); k > 0 && r.err == nil; k-- {
		h := Handler{r.u2(), r.u2(), r.u2(), r.u2()}
		if h.Start >= h.End || uint32(h.End) > n || uint32(h.Target) >= n || h.Type != 0 && !p.has(h.Type, 1<<TagClass) {
			r.fail("exception handler from %d to %d at %d", h.Start, h.End, h.Target)
		}
		c.Handlers = append(c.Handlers, h)
	}
	r.attributes(p, func(name string, a *reader) {
		switch name {
		case "LineNumberTable":
			for k := a.u2(); k > 0 && a.err == nil; k-- {
				c.Lines = append(c.Lines, Line{a.u2(), a.u2()})
			}
		case "LocalVariableTable":
			c.locals = a.take(len(a.b))
		}
	})
	return c
}
