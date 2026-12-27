package remap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

const classMagic = 0xCAFEBABE

const (
	tagUTF8               = 1
	tagInteger            = 3
	tagFloat              = 4
	tagLong               = 5
	tagDouble             = 6
	tagClass              = 7
	tagString             = 8
	tagField              = 9
	tagMethod             = 10
	tagInterfaceMethod    = 11
	tagNameAndType        = 12
	tagMethodHandle       = 15
	tagMethodType         = 16
	tagDynamic            = 17
	tagInvokeDynamic      = 18
	tagModule             = 19
	tagPackage            = 20
	poolStart             = 10
	maxPoolSize           = 0xffff
	lambdaFactory         = "java/lang/invoke/LambdaMetafactory"
	recordMethodsFactory  = "java/lang/runtime/ObjectMethods"
	functionalMethodIndex = 0
	componentNamesIndex   = 1
)

var errTruncated = errors.New("class file ends early")

type constant struct {
	tag  byte
	a, b uint16
	text string
	pos  int // offset of the payload in the class file
}

type classFile struct {
	raw        []byte
	pool       []constant
	poolEnd    int
	name       string
	super      string
	interfaces []string
}

// parseClass recovers from the index errors that malformed input causes.
func parseClass(raw []byte) (c *classFile, err error) {
	defer func() {
		if recover() != nil {
			c, err = nil, errTruncated
		}
	}()
	be := binary.BigEndian
	if be.Uint32(raw) != classMagic {
		return nil, errors.New("not a class file")
	}
	c = &classFile{raw: raw, pool: make([]constant, be.Uint16(raw[8:]))}
	pos := poolStart
	for i := 1; i < len(c.pool); i++ {
		e := constant{tag: raw[pos], pos: pos + 1}
		payload := raw[e.pos:]
		size := 0
		switch e.tag {
		case tagUTF8:
			size = 2 + int(be.Uint16(payload))
			e.text = string(payload[2:size])
		case tagInteger, tagFloat:
			size = 4
		case tagLong, tagDouble:
			size = 8
		case tagClass, tagString, tagMethodType, tagModule, tagPackage:
			e.a, size = be.Uint16(payload), 2
		case tagField, tagMethod, tagInterfaceMethod, tagNameAndType, tagDynamic, tagInvokeDynamic:
			e.a, e.b, size = be.Uint16(payload), be.Uint16(payload[2:]), 4
		case tagMethodHandle:
			e.a, e.b, size = uint16(payload[0]), be.Uint16(payload[1:]), 3
		default:
			return nil, fmt.Errorf("unknown constant tag %d", e.tag)
		}
		c.pool[i] = e
		pos = e.pos + size
		if e.tag == tagLong || e.tag == tagDouble {
			i++
		}
	}
	c.poolEnd = pos
	c.name = c.className(be.Uint16(raw[pos+2:]))
	if super := be.Uint16(raw[pos+4:]); super != 0 {
		c.super = c.className(super)
	}
	for i := range int(be.Uint16(raw[pos+6:])) {
		c.interfaces = append(c.interfaces, c.className(be.Uint16(raw[pos+8+2*i:])))
	}
	return c, nil
}

func (c *classFile) text(index uint16) string      { return c.pool[index].text }
func (c *classFile) className(index uint16) string { return c.text(c.pool[index].a) }
func (c *classFile) nameAndType(index uint16) member {
	e := c.pool[index]
	return member{c.text(e.a), c.text(e.b)}
}

type hierarchy struct {
	names   mapping
	classes map[string]*classFile
}

func (h *hierarchy) find(owner string, m member, method bool) (string, bool) {
	if c := h.names[owner]; c != nil {
		if name, ok := c.members(method)[m]; ok {
			return name, true
		}
	}
	c := h.classes[owner]
	if c == nil {
		return "", false
	}
	if c.super != "" {
		if name, ok := h.find(c.super, m, method); ok {
			return name, true
		}
	}
	for _, i := range c.interfaces {
		if name, ok := h.find(i, m, method); ok {
			return name, true
		}
	}
	return "", false
}

func (h *hierarchy) memberName(owner string, m member, method bool) string {
	if name, ok := h.find(owner, m, method); ok {
		return name
	}
	return m.name
}

// classWriter appends new constants and patches two-byte indexes in place, so no code offset ever moves.
type classWriter struct {
	hierarchy *hierarchy
	class     *classFile
	pool      []byte
	added     []byte
	poolSize  int
	body      []byte // everything after the constant pool
	texts     map[string]uint16
	members   map[member]uint16
}

func (h *hierarchy) rewrite(c *classFile) (out []byte, err error) {
	defer func() {
		if r := recover(); r != nil {
			out = nil
			if cause, ok := r.(rewriteError); ok {
				err = cause.error
			} else {
				err = errTruncated
			}
		}
	}()
	w := &classWriter{
		hierarchy: h, class: c, poolSize: len(c.pool),
		pool: append([]byte(nil), c.raw[poolStart:c.poolEnd]...), body: append([]byte(nil), c.raw[c.poolEnd:]...),
		texts: map[string]uint16{}, members: map[member]uint16{},
	}
	for i, e := range c.pool {
		if e.tag == tagUTF8 {
			w.texts[e.text] = uint16(i)
		}
	}
	bootstraps := w.bootstraps()
	w.constants(bootstraps)
	w.fieldsMethodsAttributes()
	if w.poolSize > maxPoolSize {
		return nil, errors.New("constant pool overflow")
	}
	out = make([]byte, 0, poolStart+len(w.pool)+len(w.added)+len(w.body))
	out = append(out, c.raw[:8]...)
	out = binary.BigEndian.AppendUint16(out, uint16(w.poolSize))
	out = append(out, w.pool...)
	out = append(out, w.added...)
	return append(out, w.body...), nil
}

// rewriteError carries an error through the recursive attribute walk.
type rewriteError struct{ error }

func fail(err error) { panic(rewriteError{err}) }

func (w *classWriter) addText(text string) uint16 {
	if i, ok := w.texts[text]; ok {
		return i
	}
	w.added = append(w.added, tagUTF8)
	w.added = binary.BigEndian.AppendUint16(w.added, uint16(len(text)))
	w.added = append(w.added, text...)
	w.texts[text] = uint16(w.poolSize)
	w.poolSize++
	return w.texts[text]
}

func (w *classWriter) addNameAndType(m member) uint16 {
	if i, ok := w.members[m]; ok {
		return i
	}
	name, desc := w.addText(m.name), w.addText(m.desc)
	w.added = append(w.added, tagNameAndType)
	w.added = binary.BigEndian.AppendUint16(w.added, name)
	w.added = binary.BigEndian.AppendUint16(w.added, desc)
	w.members[m] = uint16(w.poolSize)
	w.poolSize++
	return w.members[m]
}

func (w *classWriter) descriptor(desc string) string {
	out, err := mapDescriptor(desc, w.hierarchy.names.class)
	if err != nil {
		fail(err)
	}
	return out
}

func (w *classWriter) signature(text string) string {
	out, err := w.hierarchy.names.signature(text)
	if err != nil {
		fail(err)
	}
	return out
}

func (w *classWriter) constants(bootstraps []bootstrap) {
	set := func(pos int, value uint16) { binary.BigEndian.PutUint16(w.pool[pos-poolStart:], value) }
	for _, e := range w.class.pool {
		switch e.tag {
		case tagClass:
			name := w.class.text(e.a)
			if strings.HasPrefix(name, "[") {
				name = w.descriptor(name)
			} else {
				name = w.hierarchy.names.class(name)
			}
			set(e.pos, w.addText(name))
		case tagMethodType:
			set(e.pos, w.addText(w.descriptor(w.class.text(e.a))))
		case tagField, tagMethod, tagInterfaceMethod:
			m := w.class.nameAndType(e.b)
			name := m.name
			if owner := w.class.className(e.a); !strings.HasPrefix(owner, "[") {
				name = w.hierarchy.memberName(owner, m, e.tag != tagField)
			}
			set(e.pos+2, w.addNameAndType(member{name, w.descriptor(m.desc)}))
		case tagDynamic, tagInvokeDynamic:
			m := w.class.nameAndType(e.b)
			set(e.pos+2, w.addNameAndType(member{w.callSiteName(m, bootstraps[e.a]), w.descriptor(m.desc)}))
		}
	}
	for _, b := range bootstraps {
		if b.componentNames != "" {
			set(w.class.pool[b.componentNamesAt].pos, w.addText(b.componentNames))
		}
	}
}

// callSiteName maps the name of a lambda call site, which is the method of the functional interface it returns.
func (w *classWriter) callSiteName(m member, b bootstrap) string {
	_, result, _ := strings.Cut(m.desc, ")")
	if b.functionalMethod == "" || !strings.HasPrefix(result, "L") {
		return m.name
	}
	return w.hierarchy.memberName(result[1:len(result)-1], member{m.name, b.functionalMethod}, true)
}

type bootstrap struct {
	functionalMethod string // erased descriptor of the interface method, for lambdas
	componentNames   string // official component names, for generated record methods
	componentNamesAt uint16
}

func (w *classWriter) bootstraps() []bootstrap {
	be := binary.BigEndian
	pos := 6
	pos += 2 + 2*int(be.Uint16(w.body[pos:]))
	skipAttributes := func() {
		count := int(be.Uint16(w.body[pos:]))
		pos += 2
		for range count {
			pos += 6 + int(be.Uint32(w.body[pos+2:]))
		}
	}
	for range 2 {
		count := int(be.Uint16(w.body[pos:]))
		pos += 2
		for range count {
			pos += 6
			skipAttributes()
		}
	}
	count := int(be.Uint16(w.body[pos:]))
	pos += 2
	for range count {
		name, length := w.class.text(be.Uint16(w.body[pos:])), int(be.Uint32(w.body[pos+2:]))
		pos += 6
		if name == "BootstrapMethods" {
			return w.readBootstraps(w.body[pos : pos+length])
		}
		pos += length
	}
	return nil
}

func (w *classWriter) readBootstraps(attribute []byte) []bootstrap {
	be := binary.BigEndian
	out := make([]bootstrap, be.Uint16(attribute))
	pos := 2
	for i := range out {
		factory := w.class.pool[w.class.pool[be.Uint16(attribute[pos:])].b]
		arguments := make([]uint16, be.Uint16(attribute[pos+2:]))
		pos += 4
		for k := range arguments {
			arguments[k] = be.Uint16(attribute[pos:])
			pos += 2
		}
		switch w.class.className(factory.a) {
		case lambdaFactory:
			out[i].functionalMethod = w.class.text(w.class.pool[arguments[functionalMethodIndex]].a)
		case recordMethodsFactory:
			out[i].componentNamesAt = arguments[componentNamesIndex]
			out[i].componentNames = w.componentNames(arguments[componentNamesIndex+1:])
		}
	}
	return out
}

func (w *classWriter) componentNames(getters []uint16) string {
	names := make([]string, len(getters))
	for i, handle := range getters {
		field := w.class.pool[w.class.pool[handle].b]
		names[i] = w.hierarchy.memberName(w.class.className(field.a), w.class.nameAndType(field.b), false)
	}
	return strings.Join(names, ";")
}
