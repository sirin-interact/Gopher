package versionpack

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const bundleVersion = 1

// fileSet is the merged view of the bundled data files and the added datapacks.
type fileSet struct {
	files map[string][]byte
	tags  map[string][]tagFile // every layer of a tag file, lowest priority first
	paths []string             // keys in bundle order, sorted by seal

	altered []string // paths that datapacks have brought, sorted
}

func parseBundle(b []byte) (*fileSet, error) {
	h := cursor{b: b}
	if string(h.take(4)) != "GVPD" {
		return nil, errors.New("not a data bundle")
	}
	if v := h.u32(); v != bundleVersion {
		return nil, fmt.Errorf("format version %d, want %d", v, bundleVersion)
	}
	n := uint64(h.u32())
	index := cursor{b: h.take(8 * (n + 1))}
	if h.short {
		return nil, errors.New("truncated index")
	}
	names, bodies := make([]uint32, n+1), make([]uint32, n+1)
	for i := range names {
		names[i], bodies[i] = index.u32(), index.u32()
	}
	if names[0] != 0 || bodies[0] != 0 || !slices.IsSorted(names) || !slices.IsSorted(bodies) || uint64(names[n])+uint64(bodies[n]) != uint64(len(h.b)) {
		return nil, errors.New("truncated or broken index")
	}
	text, body := string(h.b[:names[n]]), h.b[names[n]:]
	set := &fileSet{files: make(map[string][]byte, n), tags: map[string][]tagFile{}}
	paths := make([]string, n)
	for i := range n {
		name := text[names[i]:names[i+1]]
		paths[i] = name
		doc := body[bodies[i]:bodies[i+1]:bodies[i+1]]
		if err := set.addVanilla(name, doc); err != nil {
			return nil, err
		}
	}
	// The usual bundle already lists each file once in sorted order.
	if len(paths) == len(set.files) {
		set.paths = paths
	}
	return set, nil
}

func (s *fileSet) addVanilla(path string, doc []byte) error {
	s.files[path] = doc
	if !isTag(path) {
		return nil
	}
	tag, err := parseTag(doc)
	if err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	s.tags[path] = []tagFile{tag}
	return nil
}

// addDocuments adds files the extractor wrote for versions whose jar does not have them yet.
func (s *fileSet) addDocuments(docs map[string][]byte) error {
	for path, doc := range docs {
		if _, ok := s.files[path]; ok {
			continue
		}
		if err := s.addVanilla(path, doc); err != nil {
			return err
		}
	}
	return nil
}

func (s *fileSet) remove(path string) {
	s.paths = nil // an overlay can replace a path without changing the file count
	delete(s.files, path)
	delete(s.tags, path)
}

// seal ends all changes. Tags are resolved by then.
func (s *fileSet) seal() {
	s.tags = nil
	if len(s.paths) != len(s.files) {
		s.paths = make([]string, 0, len(s.files))
		for path := range s.files {
			s.paths = append(s.paths, path)
		}
	}
	slices.Sort(s.paths)
}

func (s *fileSet) read(path string) ([]byte, bool) {
	doc, ok := s.files[path]
	return doc, ok
}

// list returns a view of the sorted paths, so callers must not change it.
func (s *fileSet) list(prefix string) []string {
	from, _ := slices.BinarySearch(s.paths, prefix)
	n, _ := slices.BinarySearchFunc(s.paths[from:], prefix, func(path, prefix string) int {
		if strings.HasPrefix(path, prefix) {
			return -1
		}
		return 1
	})
	return s.paths[from : from+n : from+n]
}

// Bundle writes the files that datapacks have brought in the form of the vanilla ones. Its tags replace those of the same name.
func Bundle(d *registry.Data) []byte {
	names := slices.DeleteFunc(slices.Clone(d.Changed()), func(name string) bool {
		doc, ok := d.File(name)
		return !ok || strings.HasSuffix(name, ".json") && (!bytes.HasPrefix(bytes.TrimLeft(doc, " \t\r\n"), []byte("{")) || !json.Valid(doc))
	})
	index := binary.LittleEndian.AppendUint32([]byte("GVPD"), bundleVersion)
	index = binary.LittleEndian.AppendUint32(index, uint32(len(names)))
	var text, bodies []byte
	for _, name := range names {
		index = binary.LittleEndian.AppendUint32(index, uint32(len(text)))
		index = binary.LittleEndian.AppendUint32(index, uint32(len(bodies)))
		doc, _ := d.File(name)
		if text = append(text, name...); isTag(name) && len(doc) > 1 {
			bodies = append(bodies, `{"replace":true,`...)
			doc = doc[1:]
		}
		bodies = append(bodies, doc...)
	}
	index = binary.LittleEndian.AppendUint32(index, uint32(len(text)))
	index = binary.LittleEndian.AppendUint32(index, uint32(len(bodies)))
	return slices.Concat(index, text, bodies)
}
