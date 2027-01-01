// Package jimage reads the file lib/modules of a Java runtime, which has the classes and resources of all its modules.
package jimage

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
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

// Image is an open file. All methods may be used by many goroutines at once.
type Image struct {
	f       io.ReaderAt
	close   func() error
	data    int64 // where contents begin
	modules []string
	entries map[key]place
	owner   map[string]string // module by package
}

type key struct{ module, name string }

type place struct {
	offset int64
	size   int
	packed bool
}

// Open reads the index of a file.
func Open(path string) (*Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, err
	}
	m, err := read(f, st.Size())
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("read %s: %w", path, err)
	}
	m.close = f.Close
	return m, nil
}

var errShort = errors.New("the file is damaged")

func read(f io.ReaderAt, size int64) (*Image, error) {
	var head [headerSize]byte
	if _, err := f.ReadAt(head[:], 0); err != nil {
		return nil, errShort
	}
	le := binary.LittleEndian
	if le.Uint32(head[0:]) != magic || le.Uint32(head[4:]) != 1<<16 {
		return nil, errors.New("no file with modules, or one of another version")
	}
	table, locations, text := int64(le.Uint32(head[16:])), int64(le.Uint32(head[20:])), int64(le.Uint32(head[24:]))
	data := headerSize + 8*table + locations + text
	if data > size {
		return nil, errShort
	}
	m := &Image{f: f, data: data, entries: make(map[key]place, table), owner: map[string]string{}}
	b := make([]byte, m.data-headerSize)
	if _, err := f.ReadAt(b, headerSize); err != nil {
		return nil, errShort
	}
	offsets, places, names := b[4*table:8*table], b[8*table:8*table+locations], b[8*table+locations:]
	seen := map[uint64]string{} // texts are shared by many entries
	str := func(o uint64) (string, bool) {
		if s, ok := seen[o]; ok {
			return s, true
		}
		if o >= uint64(len(names)) {
			return "", false
		}
		n := bytes.IndexByte(names[o:], 0)
		if n < 0 {
			return "", false
		}
		s := string(names[o : o+uint64(n)])
		seen[o] = s
		return s, true
	}
	for i := int64(0); i < table; i++ {
		var a [attrCount]uint64
		at := uint64(le.Uint32(offsets[4*i:]))
		for {
			if at >= uint64(len(places)) {
				return nil, errShort
			}
			kind, n := places[at]>>3, uint64(places[at]&7)+1
			if kind == attrEnd {
				break
			}
			if kind >= attrCount || at+n >= uint64(len(places)) {
				return nil, errShort
			}
			var v uint64
			for _, c := range places[at+1 : at+1+n] {
				v = v<<8 | uint64(c)
			}
			a[kind] = v
			at += n + 1
		}
		module, ok1 := str(a[attrModule])
		parent, ok2 := str(a[attrParent])
		base, ok3 := str(a[attrBase])
		ext, ok4 := str(a[attrExtension])
		if !ok1 || !ok2 || !ok3 || !ok4 {
			return nil, errShort
		}
		if module == "" || module == "modules" || module == "packages" {
			continue
		}
		n := a[attrSize]
		if a[attrCompressed] != 0 {
			n = a[attrCompressed]
		}
		if a[attrOffset] > uint64(size-m.data) || n > uint64(size-m.data)-a[attrOffset] {
			return nil, errShort
		}
		name := base
		if ext != "" {
			name += "." + ext
		}
		if parent != "" {
			name = parent + "/" + name
		}
		m.entries[key{module, name}] = place{m.data + int64(a[attrOffset]), int(a[attrSize]), a[attrCompressed] != 0}
		if ext == "class" && parent != "" {
			m.owner[parent] = module
		}
		if name == "module-info.class" {
			m.modules = append(m.modules, module)
		}
	}
	slices.Sort(m.modules)
	return m, nil
}

// Close ends the use of the file.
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

// Find returns a file of a module, for example java/lang/Object.class. It reports false when there is none.
func (m *Image) Find(module, name string) ([]byte, bool, error) {
	p, ok := m.entries[key{module, name}]
	if !ok {
		return nil, false, nil
	}
	if p.packed {
		return nil, true, fmt.Errorf("read %s of %s: packed entries are not supported", name, module)
	}
	b := make([]byte, p.size)
	if _, err := m.f.ReadAt(b, p.offset); err != nil {
		return nil, true, fmt.Errorf("read %s of %s: %w", name, module, err)
	}
	return b, true, nil
}

// Each calls f with the name of each file of a module, in no order, until it returns false.
func (m *Image) Each(module string, f func(name string) bool) {
	for k := range m.entries {
		if k.module == module && !f(k.name) {
			return
		}
	}
}
