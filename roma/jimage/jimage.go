// Package jimage reads the file lib/modules of a Java runtime, which has the classes and resources of all its modules.
package jimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unsafe"

	"github.com/sirin-interact/gopher/roma/mem"
)

const (
	magic      = 0xcafedada
	headerSize = 28
)

// Kinds of the attributes of a location.
const (
	attrEnd = iota
	attrModule
	attrParent
	attrBase
	attrExtension
	attrOffset
	attrCompressed
	attrSize
	attrCount
)

// Image is an open file, which stays where it is: what Find returns are parts of it. All methods may be used by many goroutines at once.
type Image struct {
	file      []byte
	close     func() error
	table     uint32 // number of entries
	redirect  []byte // for a hash the entry, or another seed
	offsets   []byte // for an entry its place in locations
	locations []byte
	names     []byte
	contents  []byte
	modules   []string
	owner     map[string]string // module by package
}

// Open reads the index of a file.
func Open(path string) (*Image, error) {
	b, end, err := mem.MapFile(path)
	if err != nil {
		return nil, err
	}
	m, err := read(b)
	if err != nil {
		end()
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	m.close = end
	return m, nil
}

var errShort = errors.New("the file is damaged")

func read(b []byte) (*Image, error) {
	if len(b) < headerSize {
		return nil, errShort
	}
	le := binary.LittleEndian
	if le.Uint32(b) != magic || le.Uint32(b[4:]) != 1<<16 {
		return nil, errors.New("no file with modules, or one of another version")
	}
	table, locations, text := uint64(le.Uint32(b[16:])), uint64(le.Uint32(b[20:])), uint64(le.Uint32(b[24:]))
	if headerSize+8*table+locations+text > uint64(len(b)) {
		return nil, errShort
	}
	m := &Image{file: b, table: uint32(table), owner: map[string]string{}}
	part := func(n uint64) (p []byte) {
		p, b = b[:n:n], b[n:]
		return p
	}
	part(headerSize)
	m.redirect, m.offsets, m.locations, m.names, m.contents = part(4*table), part(4*table), part(locations), part(text), b
	for i := range m.table {
		e, err := m.entry(i)
		if err != nil {
			return nil, err
		}
		if e.module == "" || e.module == "modules" || e.module == "packages" {
			continue
		}
		if e.extension == "class" && e.parent != "" {
			m.owner[e.parent] = e.module
		} else if e.parent == "" && e.base == "module-info" {
			m.modules = append(m.modules, e.module)
		}
	}
	slices.Sort(m.modules)
	return m, nil
}

// entry of the index. The texts are parts of the file.
type entry struct {
	module, parent, base, extension string
	offset, size                    uint64
	packed                          bool
}

func (e *entry) name() string {
	n := e.base
	if e.extension != "" {
		n += "." + e.extension
	}
	if e.parent != "" {
		n = e.parent + "/" + n
	}
	return n
}

// is compares without putting the name together.
func (e *entry) is(module, name string) bool {
	if e.module != module {
		return false
	}
	if e.parent != "" {
		rest, ok := strings.CutPrefix(name, e.parent)
		if !ok || !strings.HasPrefix(rest, "/") {
			return false
		}
		name = rest[1:]
	}
	rest, ok := strings.CutPrefix(name, e.base)
	if !ok {
		return false
	}
	if e.extension == "" {
		return rest == ""
	}
	return strings.HasPrefix(rest, ".") && rest[1:] == e.extension
}

func (m *Image) text(at uint64) (string, bool) {
	if at >= uint64(len(m.names)) {
		return "", false
	}
	b := m.names[at:]
	n := bytes.IndexByte(b, 0)
	if n < 0 {
		return "", false
	}
	return unsafe.String(unsafe.SliceData(b), n), true
}

func (m *Image) entry(i uint32) (e entry, err error) {
	var a [attrCount]uint64
	for at := uint64(binary.LittleEndian.Uint32(m.offsets[4*i:])); ; {
		if at >= uint64(len(m.locations)) {
			return e, errShort
		}
		kind, n := m.locations[at]>>3, uint64(m.locations[at]&7)+1
		if kind == attrEnd {
			break
		}
		if kind >= attrCount || at+n >= uint64(len(m.locations)) {
			return e, errShort
		}
		var v uint64
		for _, c := range m.locations[at+1 : at+1+n] {
			v = v<<8 | uint64(c)
		}
		a[kind] = v
		at += n + 1
	}
	for _, t := range []struct {
		to   *string
		kind int
	}{{&e.module, attrModule}, {&e.parent, attrParent}, {&e.base, attrBase}, {&e.extension, attrExtension}} {
		s, ok := m.text(a[t.kind])
		if !ok {
			return e, errShort
		}
		*t.to = s
	}
	e.offset, e.size, e.packed = a[attrOffset], a[attrSize], a[attrCompressed] != 0
	if n := max(a[attrCompressed], e.size*b2u(!e.packed)); e.offset > uint64(len(m.contents)) || n > uint64(len(m.contents))-e.offset {
		return e, errShort
	}
	return e, nil
}

func b2u(b bool) uint64 {
	if b {
		return 1
	}
	return 0
}

// Close ends the use of the file, and of everything that Find has returned.
func (m *Image) Close() error { return m.close() }

// Modules has the names of all modules in order.
func (m *Image) Modules() []string { return m.modules }

// Module that has a package with classes, such as java/lang. It is "" for others.
func (m *Image) Module(pkg string) string { return m.owner[pkg] }

// Packages calls f for each package with its module.
func (m *Image) Packages(f func(pkg, module string)) {
	for p, o := range m.owner {
		f(p, o)
	}
}

// hash is that of jdk.internal.jimage.ImageStringsReader for /module/name.
func hash(module, name string, seed uint32) uint32 {
	const factor = 16777619
	for _, s := range [2]string{module, name} {
		seed = seed*factor ^ '/'
		for i := range len(s) {
			seed = seed*factor ^ uint32(s[i])
		}
	}
	return seed & 0x7fffffff
}

// Find returns a file of a module, for example java/lang/Object.class. It reports false when there is none.
func (m *Image) Find(module, name string) ([]byte, bool, error) {
	if m.table == 0 {
		return nil, false, nil
	}
	i := int32(binary.LittleEndian.Uint32(m.redirect[4*(hash(module, name, 16777619)%m.table):]))
	switch {
	case i < 0:
		i = -1 - i
	case i > 0:
		i = int32(hash(module, name, uint32(i)) % m.table)
	default:
		return nil, false, nil
	}
	if uint32(i) >= m.table {
		return nil, false, nil
	}
	e, err := m.entry(uint32(i))
	if err != nil || !e.is(module, name) {
		return nil, false, err
	}
	if e.packed {
		return nil, true, fmt.Errorf("read %s of %s: packed entries are not supported", name, module)
	}
	return m.contents[e.offset:][:e.size:e.size], true, nil
}

// Each calls f with the name of each file of a module, in no order, until it returns false.
func (m *Image) Each(module string, f func(name string) bool) {
	for i := range m.table {
		if e, err := m.entry(i); err == nil && e.module == module && !f(e.name()) {
			return
		}
	}
}
