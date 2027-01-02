package helper

import (
	"archive/zip"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// archiveVariable says how the stand-in gets along with archives.
const archiveVariable = "GOPHER_TEST_ARCHIVE"

func argument(name string) string {
	for _, a := range os.Args[1:] {
		if value, ok := strings.CutPrefix(a, name+"="); ok {
			return value
		}
	}
	return ""
}

// pretendArchive does what a JVM does about archives before it runs anything, and reports whether that is all.
func pretendArchive() bool {
	how, mode, file := os.Getenv(archiveVariable), argument("-XX:AOTMode"), argument("-XX:AOTCache")
	if when, ok := strings.CutPrefix(how, "told to end "); ok && when == cmp.Or(mode, map[bool]string{true: "use"}[file != ""]) {
		os.Exit(143) // as after SIGTERM
	}
	switch {
	case mode == "create":
		notes, err := os.ReadFile(argument("-XX:AOTConfiguration"))
		if mark, ok := strings.CutPrefix(how, "slow "); ok {
			_ = os.WriteFile(mark, nil, 0o600)
			time.Sleep(time.Hour)
		}
		if how == "none" || err != nil {
			fmt.Println("no archives here")
			os.Exit(1)
		}
		if err := os.WriteFile(file, append(notes, strings.Repeat("archive", 1000)...), 0o644); err != nil {
			panic(err)
		}
		return true
	case file != "" && how == "crashes":
		fmt.Println("# " + reportSaved + "\n# hs_err.log\n#")
		os.Exit(134)
	case file != "" && how == "refused":
		fmt.Println("[0.013s][error  ][aot] shared class paths mismatch")
	case file != "":
		if _, err := os.Stat(file); err != nil {
			panic(err)
		}
	}
	return false
}

func noteClasses() error {
	if argument("-XX:AOTMode") != "record" {
		return nil
	}
	return os.WriteFile(argument("-XX:AOTConfiguration"), []byte("notes"), 0o600)
}

// writeTestJar makes a jar with a signature, or without.
func writeTestJar(t *testing.T, name string, signed bool) string {
	t.Helper()
	f, err := os.Create(filepath.Join(t.TempDir(), name))
	must(t, err)
	w := zip.NewWriter(f)
	put := func(name, content string) {
		to, err := w.Create(name)
		must(t, err)
		_, err = io.WriteString(to, content)
		must(t, err)
	}
	put(manifestFile, "Manifest-Version: 1.0\r\nMain-Class: a.B\r\n\r\nName: a/B.class\r\nSHA-256-Digest: abc\r\n\r\n")
	if signed {
		put("META-INF/OWNER.SF", "a")
		put("META-INF/OWNER.RSA", "b")
	}
	put("a/B.class", "class")
	put("a/META-INF/NOT.SF", "no signature")
	must(t, errors.Join(w.Close(), f.Close()))
	return f.Name()
}

// workshop is a folder for archives and the servers that use it.
type workshop struct {
	*testing.T
	cache   string
	servers int
	jars    []string
}

func newWorkshop(t *testing.T) *workshop {
	t.Chdir(t.TempDir()) // all paths of a server are relative
	return &workshop{t, filepath.Join("cache", "start"), 0, []string{writeTestJar(t, "server.jar", true), writeTestJar(t, "library.jar", false)}}
}

type workshopServer struct {
	*Helper
	preparing, running balance
	said               *marksOf
}

type marksOf struct {
	mu   sync.Mutex
	text bytes.Buffer
}

func (m *marksOf) Write(p []byte) (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.text.Write(p)
}

func (m *marksOf) count(text string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return strings.Count(m.text.String(), text)
}

// balance counts starts and ends.
type balance struct {
	mu          sync.Mutex
	starts, now int
}

func (b *balance) note(on bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if on {
		b.starts++
		b.now++
	} else {
		b.now--
	}
}

func (b *balance) is(t *testing.T, starts int) {
	t.Helper()
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.starts != starts || b.now != 0 {
		t.Errorf("%d starts instead of %d, and %d did not end", b.starts, starts, b.now)
	}
}

func (w *workshop) server() *workshopServer {
	w.Helper()
	s := &workshopServer{said: &marksOf{}}
	w.servers++
	s.Helper, _ = pretended(w.T, func(o *Options) {
		o.Cache, o.Dir, o.Running, o.Preparing = w.cache, filepath.Join("servers", strconv.Itoa(w.servers)), s.running.note, s.preparing.note
		o.Log = slog.New(slog.NewTextHandler(io.MultiWriter(s.said, logTo{w}), nil))
		usual := o.Runtime
		o.Runtime = func(ctx context.Context) (Runtime, error) {
			r, err := usual(ctx)
			r.ClassPath = w.jars
			return r, err
		}
	})
	dir, dimensions := w.TempDir(), nbt.NewCompound()
	for _, name := range []string{"minecraft:overworld", "minecraft:the_nether"} {
		dimensions.Put(name, nbt.NewCompound())
	}
	settings := nbt.NewCompound().Put("seed", int64(1)).Put("dimensions", dimensions)
	must(w, s.Open(World{Dir: dir, Folder: func(key.Key) string { return dir }, Settings: settings, Level: nbt.NewCompound()}))
	return s
}

// arguments asks the process how it was started.
func (w *workshop) arguments(s *workshopServer) string {
	w.Helper()
	all, err := order(w.T, s.Helper, "arguments")
	must(w, err)
	return all
}

func (w *workshop) archives() []string { return archivesIn(w.T, w.cache) }

func (w *workshop) left(pattern string) []string {
	w.Helper()
	all, err := filepath.Glob(filepath.Join(w.cache, "*", pattern))
	must(w, err)
	return all
}

func TestArchiveIsMadeWhenNobodyNeedsTheProcess(t *testing.T) {
	w := newWorkshop(t)
	s := w.server()
	if all := w.arguments(s); strings.Contains(all, "AOT") || !strings.Contains(all, "server.jar") {
		t.Errorf("the first process starts with %s", all)
	}
	s.rest()
	if made := w.archives(); len(made) != 1 {
		t.Fatalf("archives: %q", made)
	}
	s.preparing.is(t, 3) // one notes the classes, one makes the archive, and one tries it
	if left := append(w.left("*"+partSuffix), filepath.Join(s.o.Dir, rehearsalFolder)); len(left) > 1 || exists(left[0]) {
		t.Errorf("%q stays", left)
	}
	for _, s := range []*workshopServer{s, w.server()} {
		all := w.arguments(s)
		for _, want := range []string{"-XX:AOTCache=", "-" + archiveFile, "-" + helperFile, "-1.jar", "library.jar"} {
			if !strings.Contains(all, want) {
				t.Errorf("a later process starts without %s: %s", want, all)
			}
		}
		if strings.Contains(all, "server.jar") || strings.Contains(all, "record") {
			t.Errorf("a later process starts with %s", all)
		}
	}
	s.rest()
	s.preparing.is(t, 3)
	if s.said.count("is prepared") != 1 {
		t.Error("the owner does not read about it once")
	}
	jars := w.left("*-1.jar")
	if len(jars) != 1 {
		t.Fatalf("unsigned jars: %q", jars)
	}
	jar, err := zip.OpenReader(jars[0])
	must(t, err)
	defer jar.Close()
	names, manifest := "", ""
	for _, f := range jar.File {
		names += f.Name + " "
		if f.Name == manifestFile {
			r, err := f.Open()
			must(t, err)
			text, err := io.ReadAll(r)
			must(t, err)
			manifest = string(text)
		}
	}
	if names != manifestFile+" a/B.class a/META-INF/NOT.SF " || manifest != "Manifest-Version: 1.0\nMain-Class: a.B\n\n" {
		t.Errorf("the jar has %s and says %q", names, manifest)
	}
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// TestFinalFields has every Java change them, which Minecraft needs, and lets those that take it use an archive.
func TestFinalFields(t *testing.T) {
	h, _ := pretended(t, nil)
	for major, want := range map[int]string{25: "", 26: "--illegal-final-field-mutation=allow", 27: "--illegal-final-field-mutation=allow", 28: "--enable-final-field-mutation=ALL-UNNAMED"} {
		all, err := h.arguments(Runtime{Major: major}, h.o.Dir, "helper.jar")
		must(t, err)
		got := ""
		for _, a := range all {
			if strings.Contains(a, "final-field") {
				got += a
			}
		}
		if got != want {
			t.Errorf("Java %d starts with %q", major, got)
		}
	}
}

// TestArchiveDependsOnItsFiles has nobody use an archive of another jar.
func TestArchiveDependsOnItsFiles(t *testing.T) {
	w := newWorkshop(t)
	s := w.server()
	w.arguments(s)
	s.rest()
	must(t, os.Chtimes(w.jars[1], time.Time{}, time.Now().Add(-time.Hour)))
	s = w.server()
	if all := w.arguments(s); strings.Contains(all, "AOT") {
		t.Errorf("a server with other jars starts with %s", all)
	}
	if s.rest(); len(w.archives()) != 2 {
		t.Errorf("archives: %q", w.archives())
	}
}

// TestUselessArchives keeps everybody going, and tries again only after days.
func TestUselessArchives(t *testing.T) {
	for _, how := range []string{"none", "crashes", "refused"} {
		t.Run(how, func(t *testing.T) {
			w := newWorkshop(t)
			t.Setenv(archiveVariable, how)
			s := w.server()
			w.arguments(s)
			if s.rest(); len(w.archives()) != 0 || len(w.left(failureFile)) != 1 || len(w.left("*"+partSuffix)) != 0 {
				t.Errorf("there are %q", w.left("*"))
			}
			for _, s := range []*workshopServer{s, w.server()} {
				before := s.preparing.starts
				if all := w.arguments(s); strings.Contains(all, "AOT") {
					t.Errorf("a process starts with %s", all)
				}
				s.rest()
				s.preparing.is(t, before)
			}
			if s.said.count("nothing can be prepared") != 1 {
				t.Error("the owner does not read about it once")
			}
			t.Setenv(archiveVariable, "")
			long := time.Now().Add(-archiveRest - time.Hour)
			must(t, os.Chtimes(w.left(failureFile)[0], long, long))
			s = w.server()
			w.arguments(s)
			if s.rest(); len(w.archives()) != 1 {
				t.Errorf("no archive after days, only %q", w.left("*"))
			}
		})
	}
}

// TestArchiveThatStopsWorking answers whoever asks all the same.
func TestArchiveThatStopsWorking(t *testing.T) {
	for _, how := range []string{"crashes", "refused", "damaged"} {
		t.Run(how, func(t *testing.T) {
			w := newWorkshop(t)
			s := w.server()
			w.arguments(s)
			s.rest()
			file := w.archives()[0]
			if how == "damaged" {
				must(t, os.WriteFile(file, []byte("half"), 0o644))
			} else {
				t.Setenv(archiveVariable, how)
			}
			s = w.server()
			all := w.arguments(s)
			if used := strings.Contains(all, "AOT"); used != (how == "refused") {
				t.Errorf("the process that answers starts with %s", all)
			}
			if how != "damaged" {
				must(t, s.Close()) // what the process says may come after its answer
				for end := time.Now().Add(time.Minute); len(w.archives()) != 0 || s.said.count("does not work") != 1; time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Fatalf("archives: %q", w.archives())
					}
				}
				return
			}
			if s.rest(); len(w.archives()) != 1 || w.archives()[0] != file {
				t.Errorf("archives: %q", w.archives())
			}
			if all := w.arguments(s); !strings.Contains(all, "AOT") {
				t.Errorf("the next one starts with %s", all)
			}
		})
	}
}

// TestLackOfMemoryIsNotTheFaultOfTheArchive keeps one whose process the system or Java has ended for that reason.
func TestLackOfMemoryIsNotTheFaultOfTheArchive(t *testing.T) {
	w := newWorkshop(t)
	s := w.server()
	w.arguments(s)
	s.rest()
	if _, err := order(t, s.Helper, "full "+t.TempDir()+"/mark"); err != nil {
		t.Fatal(err)
	}
	if all := w.arguments(s); !strings.Contains(all, "AOT") || len(w.archives()) != 1 {
		t.Errorf("the next process starts with %s", all)
	}
}

// TestNobodyWaitsForAnArchive ends the work on one when somebody needs the process, and when the server stops.
func TestNobodyWaitsForAnArchive(t *testing.T) {
	w := newWorkshop(t)
	s := w.server()
	w.arguments(s)
	mark := filepath.Join(t.TempDir(), "mark")
	begin := func() (done chan struct{}) {
		t.Helper()
		t.Setenv(archiveVariable, "slow "+mark)
		done = make(chan struct{})
		go func() {
			defer close(done)
			s.rest()
		}()
		for end := time.Now().Add(time.Minute); os.Remove(mark) != nil; time.Sleep(time.Millisecond) { // Windows keeps what is still open
			if time.Now().After(end) {
				t.Fatal("nobody makes an archive")
			}
		}
		return done
	}
	done := begin()
	soon(t, "asking", func() { w.arguments(s) })
	<-done
	if left := w.left("*"); len(w.archives()) != 0 || len(w.left(failureFile)) != 0 || len(w.left("*"+partSuffix)) != 0 {
		t.Errorf("there are %q", left)
	}
	done = begin()
	soon(t, "closing", func() { must(t, s.Close()) })
	<-done
	s.preparing.is(t, 4)
	t.Setenv(archiveVariable, "")
	s = w.server()
	w.arguments(s)
	if s.rest(); len(w.archives()) != 1 {
		t.Errorf("there is no archive, only %q", w.left("*"))
	}
}

// TestNobodyWaitsForTheNotes is the same for a process that has done its work and writes down which classes it has used.
func TestNobodyWaitsForTheNotes(t *testing.T) {
	w := newWorkshop(t)
	for _, what := range []string{"asking", "closing"} {
		s := w.server()
		w.arguments(s)
		t.Setenv("GOPHER_TEST_FAREWELL", "1h")
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.rest()
		}()
		for end := time.Now().Add(time.Minute); !exists(filepath.Join(s.o.Dir, rehearsalFolder, "first", leavingFile)); time.Sleep(time.Millisecond) {
			if time.Now().After(end) {
				t.Fatal("nobody notes anything")
			}
		}
		t.Setenv("GOPHER_TEST_FAREWELL", "")
		soon(t, what, func() {
			if what == "asking" {
				w.arguments(s)
			} else {
				must(t, s.Close())
			}
		})
		<-done
		if len(w.left(failureFile)) != 0 {
			t.Errorf("there are %q", w.left("*"))
		}
	}
}

// TestShutdownIsNotTheFaultOfTheArchive has somebody end all processes, such as a machine that shuts down, before the server knows about it.
func TestShutdownIsNotTheFaultOfTheArchive(t *testing.T) {
	w := newWorkshop(t)
	for _, mode := range []string{"record", "create", "use"} {
		t.Setenv(archiveVariable, "told to end "+mode)
		s := w.server()
		w.arguments(s)
		if s.rest(); len(w.archives()) != 0 || len(w.left(failureFile)) != 0 {
			t.Errorf("%s: there are %q", mode, w.left("*"))
		}
		must(t, s.Close())
	}
	t.Setenv(archiveVariable, "")
	s := w.server()
	w.arguments(s)
	if s.rest(); len(w.archives()) != 1 {
		t.Fatalf("there is no archive, only %q", w.left("*"))
	}
	t.Setenv(archiveVariable, "told to end use")
	if _, err := order(t, s.Helper, "arguments"); err == nil {
		t.Error("a process that was told to end has answered")
	}
	t.Setenv(archiveVariable, "")
	if all := w.arguments(w.server()); !strings.Contains(all, "AOT") || len(w.archives()) != 1 {
		t.Errorf("the next process starts with %s", all)
	}
}

// TestServersShareArchives lets several make the same one at once.
func TestServersShareArchives(t *testing.T) {
	w := newWorkshop(t)
	var group sync.WaitGroup
	for range 4 {
		s := w.server()
		w.arguments(s)
		group.Go(s.rest)
	}
	group.Wait()
	if len(w.archives()) == 0 || len(w.left("*"+partSuffix)) != 0 || len(w.left(failureFile)) != 0 {
		t.Errorf("there are %q", w.left("*"))
	}
	if all := w.arguments(w.server()); !strings.Contains(all, "AOT") {
		t.Errorf("the next process starts with %s", all)
	}
}

func TestReadOnlyCache(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("folders cannot be made read-only here")
	}
	w := newWorkshop(t)
	must(t, os.MkdirAll(w.cache, 0o755))
	lock := func(mode os.FileMode) {
		must(t, filepath.WalkDir(w.cache, func(path string, entry os.DirEntry, err error) error {
			if err == nil && entry.IsDir() {
				err = os.Chmod(path, mode)
			}
			return err
		}))
	}
	t.Cleanup(func() { lock(0o755) })
	lock(0o555)
	s := w.server()
	for range 2 {
		w.arguments(s)
		s.rest()
	}
	if s.said.count("nothing can be prepared") != 1 {
		t.Error("the owner does not read about it once")
	}
	lock(0o755)
	s = w.server()
	w.arguments(s)
	s.rest()
	lock(0o555)
	if all := w.arguments(w.server()); !strings.Contains(all, "AOT") {
		t.Errorf("with an archive in a folder that is read-only, the process starts with %s", all)
	}
}

func TestOldArchivesGo(t *testing.T) {
	w := newWorkshop(t)
	old, other, more := filepath.Join(w.cache, "old"), filepath.Join(w.cache, "other"), filepath.Join(w.cache, "note.txt")
	must(t, cmp.Or(os.MkdirAll(old, 0o755), os.MkdirAll(other, 0o755), os.WriteFile(more, nil, 0o644)))
	long := time.Now().Add(-archiveRest - time.Hour)
	must(t, cmp.Or(os.Chtimes(old, long, long), os.Chtimes(more, long, long)))
	s := w.server()
	w.arguments(s)
	s.rest()
	if exists(old) || !exists(other) || !exists(more) {
		t.Errorf("there are %q", w.left("../*"))
	}
	dir := filepath.Dir(w.archives()[0])
	must(t, os.Chtimes(dir, long, long))
	part := func(since time.Time) string { // a jar that looks old, as others have it while they work
		name := filepath.Join(dir, strings.ReplaceAll(partName(since), "*", "1"))
		must(t, cmp.Or(os.WriteFile(name, nil, 0o644), os.Chtimes(name, long, long)))
		return name
	}
	abandoned, fresh := part(long), part(time.Now())
	s = w.server()
	w.arguments(s)
	if about, err := os.Stat(dir); err != nil || time.Since(about.ModTime()) > time.Hour {
		t.Errorf("one that is in use looks old: %v", err)
	}
	if s.rest(); exists(abandoned) || !exists(fresh) || len(w.archives()) != 1 {
		t.Errorf("there are %q", w.left("*"))
	}
}

// TestArchiveIsMadeAfterAStart is for servers that stop before their process has rested.
func TestArchiveIsMadeAfterAStart(t *testing.T) {
	w := newWorkshop(t)
	s := w.server()
	if s.first != nil {
		t.Error("a server that has never needed the process makes an archive")
	}
	w.arguments(s)
	must(t, s.Close())
	dir := s.o.Dir
	again, _ := pretended(t, func(o *Options) { o.Cache, o.Dir = w.cache, dir })
	settings := nbt.NewCompound().Put("seed", int64(1)).Put("dimensions", nbt.NewCompound().Put("minecraft:overworld", nbt.NewCompound()))
	must(t, again.Open(World{Dir: dir, Folder: func(key.Key) string { return dir }, Settings: settings, Level: nbt.NewCompound()}))
	if again.first == nil {
		t.Fatal("a server that has needed the process makes none")
	}
	if again.prepare(); len(w.archives()) != 1 {
		t.Errorf("archives: %q", w.archives())
	}
}

// TestProcessStartsAheadOfLand does so only for a server whose last run has made land, and not where memory is short.
func TestProcessStartsAheadOfLand(t *testing.T) {
	dir := t.TempDir()
	run := func(small, land bool) (starts int32) {
		t.Helper()
		h, count := pretended(t, func(o *Options) { o.Dir, o.Small, o.Data = dir, small, smallData() })
		settings := nbt.NewCompound().Put("seed", int64(1)).Put("dimensions", nbt.NewCompound().Put("minecraft:overworld", nbt.NewCompound()))
		h.Expect() // nobody knows the world yet
		must(t, h.Open(World{Dir: dir, Folder: func(key.Key) string { return dir }, Settings: settings, Level: nbt.NewCompound()}))
		for range 2 {
			h.Expect()
		}
		if h.hungry && !small {
			for end := time.Now().Add(time.Minute); count.Load() == 0 && time.Now().Before(end); {
				time.Sleep(time.Millisecond)
			}
		}
		starts = count.Load()
		if land {
			h.made.Do(h.noteLand)
		}
		must(t, h.Close())
		return starts
	}
	for i, c := range []struct {
		small, land bool
		starts      int32
	}{{false, false, 0}, {false, true, 0}, {false, true, 1}, {true, true, 0}, {false, false, 1}, {false, false, 0}} {
		if got := run(c.small, c.land); got != c.starts {
			t.Errorf("run %d starts it %d times instead of %d", i, got, c.starts)
		}
	}
}
