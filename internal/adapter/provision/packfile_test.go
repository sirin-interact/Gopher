package provision

import (
	"encoding/binary"
	"errors"
	"hash/crc32"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDamagedPacksAreRefused(t *testing.T) {
	good := encodeTestPack(testTables{"meta": {"key": {"id", "name"}, "value": {"1", "one"}}})
	pack, err := parsePack(good)
	if err != nil {
		t.Fatal(err)
	}
	if meta := pack.pairs("meta", "key", "value"); meta["id"] != "1" || meta["name"] != "one" || len(pack.column("none", "none")) != 0 {
		t.Errorf("read %v", meta)
	}
	for cut := range good {
		if _, err := parsePack(good[:cut]); err == nil {
			t.Fatalf("accepted %d of %d bytes", cut, len(good))
		}
	}
	for i := range good[packHeader:] {
		bad := append([]byte(nil), good...)
		bad[packHeader+i] ^= 0x40
		if _, err := parsePack(bad); !errors.Is(err, errPackDamaged) {
			t.Fatalf("byte %d changed: %v", packHeader+i, err)
		}
	}
}

func FuzzParsePack(f *testing.F) {
	f.Add(encodeTestPack(testTables{"warning": {"text": {"a"}}, "meta": {"key": {"id"}, "value": {"1"}}})[packHeader:], uint32(40), uint32(60))
	f.Fuzz(func(_ *testing.T, body []byte, stringsAt, directoryAt uint32) {
		raw := append(make([]byte, packHeader), body...)
		le := binary.LittleEndian
		copy(raw, packMagic)
		le.PutUint32(raw[4:], packFormat)
		le.PutUint32(raw[8:], stringsAt)
		le.PutUint32(raw[12:], directoryAt)
		le.PutUint32(raw[16:], uint32(len(raw)))
		le.PutUint32(raw[20:], crc32.ChecksumIEEE(body))
		_, _ = parsePack(raw)
	})
}

// TestEmbeddedClasses compiles a small program against the embedded class files and reads what their encoder writes.
func TestEmbeddedClasses(t *testing.T) {
	java, err := FindJava(t.Context(), "")
	if err != nil {
		t.Skip(err)
	}
	javac := filepath.Join(filepath.Dir(java.Path), strings.Replace(javaExecutable, "java", "javac", 1))
	if _, err := os.Stat(javac); err != nil {
		t.Skip("this Java has no compiler")
	}
	classes, err := extractorClasses()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.CopyFS(dir, classes); err != nil {
		t.Fatal(err)
	}
	run := func(program string, arguments ...string) string {
		t.Helper()
		output, err := exec.Command(program, arguments...).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", filepath.Base(program), err, output)
		}
		return string(output)
	}
	run(javac, "-cp", dir, "-d", dir, filepath.Join("testdata", "PackSample.java"))
	out := filepath.Join(dir, "sample.gvp")
	run(java.Path, "-cp", dir, "gopher.extractor.PackSample", out)
	pack, err := openPack(out)
	if err != nil {
		t.Fatal(err)
	}
	if got := pack.pairs("sample", "name", "text"); got["first"] != "Größe 한국어" || got["second"] != "" || len(got) != 2 {
		t.Errorf("read %v", got)
	}
}
