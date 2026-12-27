package provision

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestExtractorStartsAnywhere has no game on the class path, so a missing game class shows that Java found our classes.
func TestExtractorStartsAnywhere(t *testing.T) {
	java, err := FindJava(t.Context(), "")
	if err != nil {
		t.Skip(err)
	}
	classes, err := extractorClasses()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LC_ALL", "C")
	dir := filepath.Join(t.TempDir(), "größe; [서버] + #1 50%")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	err = extract(t.Context(), java, classes, "id", nil, filepath.Join(dir, "out"), dir, filepath.Join(dir, "log"))
	if err == nil || !strings.Contains(err.Error(), "missing class net.minecraft.SharedConstants") {
		t.Error(err)
	}
}

func TestFoldersJavaCannotRead(t *testing.T) {
	runs := countRuns(t)
	bundle, rel := fakeBundle(t)
	for _, name := range []string{"server!", "server 😀"} {
		dir := filepath.Join(t.TempDir(), name)
		if err := writeFile(filepath.Join(dir, "cache", "mojang_9.9.jar"), bytes.NewReader(bundle)); err != nil {
			t.Fatal(err)
		}
		p := newFake(t, Options{ServerDir: dir, Offline: true}, rel)
		_, packErr := p.Pack(t.Context(), fakeVersion)
		_, jarErr := p.ServerJars(t.Context(), fakeVersion)
		for _, err := range []error{packErr, jarErr} {
			if err == nil || !strings.Contains(err.Error(), "rename") {
				t.Errorf("%s: %v", name, err)
			}
		}
	}
	if runs() != 0 {
		t.Error("the extractor ran")
	}
	dir := filepath.Join(t.TempDir(), "server")
	if err := writeFile(filepath.Join(dir, "cache", "mojang_9.9.jar"), bytes.NewReader(bundle)); err != nil {
		t.Fatal(err)
	}
	if _, err := newFake(t, Options{ServerDir: dir, Offline: true}, rel).ServerJars(t.Context(), fakeVersion); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dir, dir+"!"); err != nil {
		t.Fatal(err)
	}
	if jars, err := newFake(t, Options{ServerDir: dir + "!", Offline: true}, rel).ServerJars(t.Context(), fakeVersion); err == nil || !strings.Contains(err.Error(), "rename") {
		t.Errorf("a folder renamed after the preparation: %v, %v", jars, err)
	}
	if err := errors.Join(checkFolder(filepath.Join("a", "b!c", "d")), checkFolder("größe 서버")); err != nil {
		t.Error(err)
	}
}
