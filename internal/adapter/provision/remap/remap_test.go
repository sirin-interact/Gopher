package remap

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const javaVersion = "25"

// jdkTool finds a program of a JDK that knows the class file version of the extractor.
func jdkTool(t *testing.T, name string) string {
	t.Helper()
	for _, candidate := range []string{filepath.Join(os.Getenv("JAVA_HOME"), "bin", name), name} {
		output, err := exec.Command(candidate, "-version").CombinedOutput()
		if err == nil && strings.Contains(string(output), javaVersion+".") {
			return candidate
		}
	}
	t.Skipf("no %s of Java %s", name, javaVersion)
	return ""
}

func run(t *testing.T, program string, arguments ...string) string {
	t.Helper()
	output, err := exec.Command(program, arguments...).CombinedOutput()
	if err != nil {
		t.Fatalf("%s: %v\n%s", program, err, output)
	}
	return string(output)
}

func jarOf(t testing.TB, dir string, more map[string]string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "in.jar")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer out.Close()
	z := zip.NewWriter(out)
	if err := z.AddFS(os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	for name, text := range more {
		w, err := z.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(text)); err != nil {
			t.Fatal(err)
		}
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestJarRunsWithOfficialNames renames classes with short names and runs a program that uses the official ones.
func TestJarRunsWithOfficialNames(t *testing.T) {
	javac, java := jdkTool(t, "javac"), jdkTool(t, "java")
	dir := t.TempDir()
	short := filepath.Join(dir, "short")
	run(t, javac, "--release", javaVersion, "-g", "-nowarn", "-d", short, filepath.Join("testdata", "obfuscated", "a.java"))
	in := jarOf(t, short, map[string]string{
		"data/minecraft/a.json": "{}", "META-INF/MANIFEST.MF": "Name: a.class\r\nSHA-256-Digest: x\r\n", "META-INF/MOJANG.SF": "x", "META-INF/MOJANG.RSA": "x",
	})
	out, again := filepath.Join(dir, "out.jar"), filepath.Join(dir, "again.jar")
	for _, path := range []string{out, again} {
		if err := Jar(t.Context(), in, filepath.Join("testdata", "mapping.txt"), path); err != nil {
			t.Fatal(err)
		}
	}
	first, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if second, err := os.ReadFile(again); err != nil || !bytes.Equal(first, second) {
		t.Errorf("two runs differ (%v)", err)
	}
	program := filepath.Join(dir, "program")
	classPath := out + string(os.PathListSeparator) + program
	run(t, javac, "-Xlint:all", "-Werror", "-cp", out, "-d", program, filepath.Join("testdata", "official", "Check.java"))
	if got := run(t, java, "-Xverify:all", "-cp", classPath, "game.Check"); !strings.HasSuffix(got, "all names are right") {
		t.Errorf("the program printed %q", got)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	for _, f := range z.File {
		if strings.HasSuffix(f.Name, ".SF") || strings.HasSuffix(f.Name, ".RSA") || f.Name == "a.class" {
			t.Errorf("%s should be gone", f.Name)
		}
	}
	if _, err := z.Open("data/minecraft/a.json"); err != nil {
		t.Error(err)
	}
}

func TestBrokenMappings(t *testing.T) {
	for name, text := range map[string]string{
		"no arrow":       "game.A\n",
		"early member":   "    int a -> b\n",
		"class twice":    "game.A -> a:\ngame.B -> a:\n",
		"member twice":   "game.A -> a:\n    int x -> b\n    int y -> b\n",
		"no member name": "game.A -> a:\n    int -> b\n",
		"line numbers":   "game.A -> a:\n    12:int x -> b\n",
	} {
		if _, err := parseMapping([]byte(text)); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestSignatures(t *testing.T) {
	m := mapping{"a": {official: "game/A"}, "a$b": {official: "game/A$Inner"}}
	for in, want := range map[string]string{
		"La;":                          "Lgame/A;",
		"Ljava/util/Map<TK;+[La<*>;>;": "Ljava/util/Map<TK;+[Lgame/A<*>;>;",
		"La<TT;>.b<-La;>;":             "Lgame/A<TT;>.Inner<-Lgame/A;>;",
		"<T:Ljava/lang/Object;:La;U::La;>(TT;I[La;)V^La;": "<T:Ljava/lang/Object;:Lgame/A;U::Lgame/A;>(TT;I[Lgame/A;)V^Lgame/A;",
	} {
		if got, err := m.signature(in); err != nil || got != want {
			t.Errorf("%s: got %s, %v; want %s", in, got, err, want)
		}
		for cut := 1; cut < len(in); cut++ {
			_, _ = m.signature(in[:cut])
		}
	}
	for _, broken := range []string{"La", "La<", "Ljava/util/List<La;", "[", "TT", "<T:"} {
		if got, err := m.signature(broken); err == nil {
			t.Errorf("%s: accepted as %s", broken, got)
		}
	}
}

func TestBrokenClassFiles(t *testing.T) {
	path := filepath.Join("..", "gen", "classes", "gopher", "extractor", "Reflect.class")
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := &hierarchy{names: mapping{"gopher/extractor/Pack": {official: "x/Pack"}}, classes: map[string]*classFile{}}
	rewrite := func(raw []byte) error {
		c, err := parseClass(raw)
		if err == nil {
			_, err = h.rewrite(c)
		}
		return err
	}
	if err := rewrite(raw); err != nil {
		t.Fatal(err)
	}
	for cut := 0; cut < len(raw); cut += 7 {
		if rewrite(raw[:cut]) == nil {
			t.Fatalf("accepted %d of %d bytes", cut, len(raw))
		}
	}
	for i := 0; i < len(raw); i += 5 {
		bad := bytes.Clone(raw)
		bad[i] ^= 0xff
		_ = rewrite(bad)
	}
}

func TestJarRejectsDuplicateNamesBeforeWriting(t *testing.T) {
	dir := filepath.Join("..", "gen", "classes")
	raw, err := os.ReadFile(filepath.Join(dir, "gopher", "extractor", "Reflect.class"))
	if err != nil {
		t.Fatal(err)
	}
	in := jarOf(t, dir, map[string]string{"other.class": string(raw)})
	out := filepath.Join(t.TempDir(), "out.jar")
	if err := os.WriteFile(out, []byte("previous"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := Jar(t.Context(), in, filepath.Join("testdata", "mapping.txt"), out); err == nil || !strings.Contains(err.Error(), "Reflect.class") {
		t.Fatalf("expected a duplicate name, got %v", err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "previous" {
		t.Errorf("replaced the previous output after a name collision, %v", err)
	}
}

func BenchmarkJar(b *testing.B) {
	in := jarOf(b, filepath.Join("..", "gen", "classes"), nil)
	mappings := filepath.Join("testdata", "mapping.txt")
	out := filepath.Join(b.TempDir(), "out.jar")
	b.ReportAllocs()
	for b.Loop() {
		if err := Jar(b.Context(), in, mappings, out); err != nil {
			b.Fatal(err)
		}
	}
}

func TestJarStopsWhenCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	in := jarOf(t, filepath.Join("..", "gen", "classes"), nil)
	if err := Jar(ctx, in, filepath.Join("testdata", "mapping.txt"), filepath.Join(t.TempDir(), "out.jar")); err == nil {
		t.Error("a cancelled run succeeded")
	}
}

// TestRealServer renames the real 1.21.11 server and checks that every reference between its classes has a target.
func TestRealServer(t *testing.T) {
	dir := os.Getenv("GOPHER_MOJANG")
	if dir == "" {
		t.Skip("GOPHER_MOJANG is not set")
	}
	bundle, err := zip.OpenReader(filepath.Join(dir, "1.21.11", "server.jar"))
	if err != nil {
		t.Fatal(err)
	}
	defer bundle.Close()
	in, out := filepath.Join(t.TempDir(), "in.jar"), filepath.Join(t.TempDir(), "out.jar")
	for _, f := range bundle.File {
		if f.Name == "META-INF/versions/1.21.11/server-1.21.11.jar" {
			raw, err := readEntry(f)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(in, raw, 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := Jar(t.Context(), in, filepath.Join(dir, "1.21.11", "server_mappings.txt"), out); err != nil {
		t.Fatal(err)
	}
	z, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	defer z.Close()
	classes := map[string]*linkedClass{}
	for _, f := range z.File {
		if !strings.HasSuffix(f.Name, ".class") {
			continue
		}
		raw, err := readEntry(f)
		if err != nil {
			t.Fatal(err)
		}
		c, err := parseClass(raw)
		if err != nil {
			t.Fatalf("%s: %v", f.Name, err)
		}
		if c.name+".class" != f.Name {
			t.Fatalf("%s holds %s", f.Name, c.name)
		}
		classes[c.name] = link(c)
	}
	references, broken := 0, 0
	for _, c := range classes {
		for _, e := range c.pool {
			if e.tag != tagField && e.tag != tagMethod && e.tag != tagInterfaceMethod {
				continue
			}
			owner := c.className(e.a)
			if classes[owner] == nil {
				continue
			}
			references++
			if !resolves(classes, owner, c.nameAndType(e.b)) {
				if broken++; broken < 10 {
					t.Errorf("%s refers to %s.%v, which does not exist", c.name, owner, c.nameAndType(e.b))
				}
			}
		}
	}
	t.Logf("%d classes, %d references", len(classes), references)
	if len(classes) < 7000 || references < 100_000 {
		t.Error("too few classes or references")
	}
}

type linkedClass struct {
	*classFile
	declared map[member]bool
}

func link(c *classFile) *linkedClass {
	w := &classWriter{class: c, body: c.raw[c.poolEnd:]}
	out := &linkedClass{c, map[member]bool{}}
	pos := 6
	pos += 2 + 2*int(w.u16(pos))
	for range 2 {
		count := int(w.u16(pos))
		pos += 2
		for range count {
			out.declared[member{w.textAt(pos + 2), w.textAt(pos + 4)}] = true
			attributes := int(w.u16(pos + 6))
			pos += 8
			for range attributes {
				pos += 6 + w.u32(pos+2)
			}
		}
	}
	return out
}

// resolves assumes that classes from outside the jar have every member.
func resolves(classes map[string]*linkedClass, owner string, m member) bool {
	c := classes[owner]
	if c == nil {
		return owner != "" && owner != "java/lang/Object" || isObjectMethod(m.name)
	}
	if c.declared[m] || resolves(classes, c.super, m) {
		return true
	}
	for _, i := range c.interfaces {
		if resolves(classes, i, m) {
			return true
		}
	}
	return false
}

func isObjectMethod(name string) bool {
	return strings.Contains(" <init> hashCode equals toString getClass clone finalize notify notifyAll wait ", " "+name+" ")
}
