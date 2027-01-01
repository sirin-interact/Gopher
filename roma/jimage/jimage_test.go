package jimage

import (
	"bytes"
	"encoding/binary"
	"os"
	"slices"
	"sync"
	"testing"
	"time"
)

func TestRuntime(t *testing.T) {
	home := os.Getenv("ROMA_JDK")
	if home == "" {
		t.Skip("ROMA_JDK names no Java runtime")
	}
	start := time.Now()
	m, err := Open(home + "/lib/modules")
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	t.Log("opened in", time.Since(start))
	b, ok, err := m.Find("java.base", "java/lang/Object.class")
	if err != nil || !ok || len(b) != 2412 || !bytes.HasPrefix(b, []byte("\xca\xfe\xba\xbe")) {
		t.Errorf("Object has %d bytes, %v %v", len(b), ok, err)
	}
	if a, b := m.Module("java/util/concurrent"), m.Module("java/sql"); a != "java.base" || b != "java.sql" {
		t.Error(a, b)
	}
	if _, ok, err := m.Find("java.base", "java/lang/Objekt.class"); ok || err != nil {
		t.Error(ok, err)
	}
	if !slices.Contains(m.Modules(), "java.desktop") || !slices.IsSorted(m.Modules()) {
		t.Error(m.Modules())
	}
	var names []string
	m.Each("java.base", func(n string) bool { names = append(names, n); return len(names) < 1000 })
	var g sync.WaitGroup
	for range 8 {
		g.Go(func() {
			for _, n := range names {
				if b, ok, err := m.Find("java.base", n); !ok || err != nil || bytes.HasSuffix([]byte(n), []byte(".class")) && !bytes.HasPrefix(b, []byte("\xca\xfe\xba\xbe")) {
					t.Error(n, ok, err)
				}
			}
		})
	}
	g.Wait()
}

func TestDamaged(t *testing.T) {
	names := "\x00java.base\x00java/lang\x00Object\x00class\x00"
	place := []byte{attrModule<<3 | 0, 1, attrParent << 3, 11, attrBase << 3, 21, attrExtension << 3, 28, attrOffset<<3 | 1, 0, 2, attrSize << 3, 4, 0}
	var b []byte
	for _, v := range []uint32{magic, 1 << 16, 0, 1, 1, uint32(len(place)), uint32(len(names)), 0, 0} {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	b = append(append(append(b, place...), names...), "..body"...)
	m, err := read(bytes.NewReader(b), int64(len(b)))
	if err != nil {
		t.Fatal(err)
	}
	if got, ok, err := m.Find("java.base", "java/lang/Object.class"); string(got) != "body" || !ok || err != nil {
		t.Errorf("%q %v %v", got, ok, err)
	}
	for i := range b {
		if _, err := read(bytes.NewReader(b[:i]), int64(i)); err == nil {
			t.Errorf("%d bytes are accepted", i)
		}
		c := bytes.Clone(b)
		c[i] = 0xff
		read(bytes.NewReader(c), int64(len(c)))
	}
}
