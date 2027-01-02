package helper

import (
	"archive/zip"
	"cmp"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"hash/crc32"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"golang.org/x/sys/cpu"

	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/proc"
)

// An archive holds the classes of the game in the form that they have in the memory of a JVM, and which parts of them are worth compiling.
// A JVM that maps it makes its first land in half the time. Everything works without it.

const (
	archiveRevision = 1 // changes when archives have to be made anew
	archiveFlag     = "-XX:AOTCache="

	archiveFile = "start.aot"
	helperFile  = "helper.jar"
	partSuffix  = ".part"
	failureFile = "failed.txt"

	rehearsalFolder = "rehearsal"
	rehearsalLimit  = 10 * time.Minute
	afterStart      = 2 * time.Minute // of the server, until an archive is made that the last run did not get round to

	archiveRoom = 1 << 30            // bytes that have to be free
	notesRoom   = 64 << 20           // less for the heap of a JVM that notes what it does, which takes memory as well
	archiveRest = 7 * 24 * time.Hour // after which one that nobody uses goes, and one that has failed gets another chance
	partRest    = time.Hour          // after which nobody works on a part any more
)

// archive is the class path that it was made with, and the file. The JVM wants the same jars with the same times.
type archive struct {
	dir       string
	classPath []string // with the helper first
	file      string   // empty before it is made
}

// rehearsal is the work on an archive, which makes room as soon as somebody needs the JVM.
type rehearsal struct {
	stop context.CancelFunc
	done chan struct{}
}

// archiveName changes with everything that an archive depends on.
func (h *Helper) archiveName(r Runtime, helper []byte) (string, error) {
	sum := sha256.New()
	fmt.Fprintln(sum, archiveRevision, runtime.GOOS, runtime.GOARCH, h.o.Small, r.Major)
	fmt.Fprintf(sum, "%v %v\n%x\n", cpu.X86, cpu.ARM64, sha256.Sum256(helper))
	home := filepath.Dir(filepath.Dir(r.Java))
	release, err := os.ReadFile(filepath.Join(home, "release"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	sum.Write(release)
	files := slices.Clone(r.ClassPath)
	for _, name := range [...]string{"bin/java", "bin/java.exe", "lib/modules", "lib/server/libjvm.so", "lib/server/libjvm.dylib", "bin/server/jvm.dll"} {
		if path := filepath.Join(home, filepath.FromSlash(name)); filesys.Exists(path) {
			files = append(files, path)
		}
	}
	for _, path := range files {
		about, err := os.Stat(path)
		if err != nil {
			return "", err
		}
		fmt.Fprintln(sum, filepath.Base(path), about.Size(), about.ModTime().Unix())
	}
	return fmt.Sprintf("%x", sum.Sum(nil)[:8]), nil
}

// findArchive returns nil when there is none that is whole.
func (h *Helper) findArchive(r Runtime) *archive {
	h.mu.Lock()
	no := h.o.Cache == "" || h.spurned
	h.mu.Unlock()
	if no {
		return nil
	}
	helper, err := helperJar()
	if err != nil {
		return nil
	}
	name, err := h.archiveName(r, helper)
	if err != nil {
		return nil
	}
	a := openArchive(filepath.Join(h.o.Cache, name), r)
	if a != nil {
		_ = os.Chtimes(a.dir, time.Time{}, time.Now()) // a folder that is read-only has no unused ones either
	}
	return a
}

func openArchive(dir string, r Runtime) *archive {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	a := &archive{dir: dir, classPath: append([]string{""}, r.ClassPath...)}
	for _, entry := range entries {
		sum, name, ok := strings.Cut(entry.Name(), "-")
		if !ok || strings.HasSuffix(name, partSuffix) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if got, err := checksum(path); err != nil || got != sum {
			if name == archiveFile {
				continue // another server may have made one as well
			}
			return nil
		}
		switch i, err := strconv.Atoi(strings.TrimSuffix(name, ".jar")); {
		case name == archiveFile:
			a.file = path
		case name == helperFile:
			a.classPath[0] = path
		case err == nil && i > 0 && i < len(a.classPath):
			a.classPath[i] = path
		}
	}
	if a.file == "" || a.classPath[0] == "" {
		return nil
	}
	return a
}

// checksum reads the whole file. The JVM does not check it and would crash.
func checksum(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	sum := crc32.New(crc32.MakeTable(crc32.Castagnoli))
	if _, err := io.CopyBuffer(struct{ io.Writer }{sum}, struct{ io.Reader }{f}, make([]byte, 1<<20)); err != nil {
		return "", err
	}
	return fmt.Sprintf("%08x", sum.Sum32()), nil
}

// partName says since when somebody works on a file, because that of a jar looks as old as the one that it is made of.
func partName(since time.Time) string { return strconv.FormatInt(since.Unix(), 10) + "-*" + partSuffix }

// publish gives a finished file the name that the others look for.
func publish(part, name string) (string, error) {
	sum, err := checksum(part)
	if err != nil {
		return "", err
	}
	to := filepath.Join(filepath.Dir(part), sum+"-"+name)
	if err := filesys.Rename(part, to); err != nil {
		if got, otherErr := checksum(to); otherErr == nil && got == sum { // another server was faster
			return to, os.Remove(part)
		}
		return "", err
	}
	return to, nil
}

// spurn leaves out an archive that the JVM does not get along with.
func (h *Helper) spurn(a *archive, why string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.spurnLocked(a, why)
}

func (h *Helper) spurnLocked(a *archive, why string) {
	if h.spurned {
		return
	}
	h.spurned = true
	_ = os.Remove(a.file)
	_ = os.WriteFile(filepath.Join(a.dir, failureFile), []byte(why+"\n"), 0o644) // without it, the next run of the server finds out again
	h.o.Log.Warn("Minecraft's own code starts as slowly as before, because what was prepared for it does not work", "error", why)
}

// blame leaves out the archive of a JVM that did not get far with it, unless memory was short or somebody else has ended it. Nobody else may
// hold what guards the session.
func (h *Helper) blame(s *session, err error) bool {
	if s.archive == nil || s.child == nil || s.dismissed || s.speaks && !s.tail.crashed() {
		return false
	}
	if exit := s.child.Exit(); exit.Asked() || exit.OutOfMemory() || strings.Contains(s.tail.last(), noMemory) {
		return false
	}
	h.spurnLocked(s.archive, err.Error())
	return true
}

func (h *Helper) blameStart(s *session, err error) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	s.mu.Lock()
	defer s.mu.Unlock()
	return h.blame(s, err)
}

// hearRefusal leaves out an archive that the JVM does not take.
func (h *Helper) hearRefusal(s *session) {
	if why := s.tail.refusal(); why != "" && s.archive != nil {
		h.spurn(s.archive, why)
	}
}

// refusedArchive is what a JVM says that goes on without the archive.
var refusedArchive = regexp.MustCompile(`\[error *\]\[(aot|cds)\b.*`)

// errAsked says nothing about the archive, so the next run of the server tries again.
var errAsked = errors.New("somebody has ended Java")

// prepare makes an archive while nobody needs the JVM, because that takes as much memory.
func (h *Helper) prepare() {
	h.mu.Lock()
	var level *opened
	for _, w := range h.places {
		if w.world.Name == "" {
			level = w
		}
	}
	if h.closed || h.o.Cache == "" || !h.o.EULAAccepted || h.session != nil || h.rehearsal != nil || h.prepared || h.spurned || level == nil || !level.isReady() {
		h.mu.Unlock()
		return
	}
	ctx, stop := context.WithTimeout(context.Background(), rehearsalLimit)
	defer stop()
	work := &rehearsal{stop, make(chan struct{})}
	defer close(work.done)
	h.rehearsal = work
	last := h.leaving
	h.mu.Unlock()
	if last != nil {
		<-last.ended
	}
	err := h.rehearse(ctx, level)
	interrupted := errors.Is(ctx.Err(), context.Canceled)
	if err != nil && !interrupted {
		h.o.Log.Info("Minecraft's own code starts as slowly as before, because nothing can be prepared for it", "error", err)
	}
	h.mu.Lock()
	h.prepared = !interrupted
	h.rehearsal = nil
	h.mu.Unlock()
}

func (h *Helper) rehearse(ctx context.Context, level *opened) error {
	r, err := h.o.Runtime(ctx)
	if err != nil {
		return err
	}
	helper, err := helperJar()
	if err != nil {
		return err
	}
	name, err := h.archiveName(r, helper)
	if err != nil {
		return err
	}
	stage, err := filepath.Abs(filepath.Join(h.o.Dir, rehearsalFolder))
	if err != nil {
		return err
	}
	dir := filepath.Join(h.o.Cache, name)
	defer os.RemoveAll(stage)
	if err := os.RemoveAll(stage); err != nil {
		return err
	}
	h.tidyArchives(name)
	if about, err := os.Stat(filepath.Join(dir, failureFile)); err == nil && time.Since(about.ModTime()) < archiveRest {
		return nil // the owner knows
	}
	if openArchive(dir, r) != nil {
		return nil
	}
	damaged, _ := filepath.Glob(filepath.Join(dir, "*-"+archiveFile))
	for _, file := range damaged {
		_ = os.Remove(file)
	}
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.MkdirAll(stage, 0o755)); err != nil {
		return err
	}
	for _, at := range [...]string{dir, stage} {
		if free, err := filesys.Free(at); err == nil && free < archiveRoom {
			return fmt.Errorf("only %d MiB are free in %s", free>>20, at)
		}
	}
	h.o.Log.Info("Preparing Minecraft's own code in the background, so that it starts faster from now on. This happens once after an update")
	began := time.Now()
	if err := h.makeArchive(ctx, r, level, dir, stage, helper); err != nil {
		if !errors.Is(err, errAsked) && !errors.Is(ctx.Err(), context.Canceled) {
			_ = os.WriteFile(filepath.Join(dir, failureFile), []byte(err.Error()+"\n"), 0o644)
		}
		return err
	}
	h.o.Log.Info(fmt.Sprintf("Minecraft's own code is prepared, after %v", time.Since(began).Round(time.Second)))
	return nil
}

func (h *Helper) makeArchive(ctx context.Context, r Runtime, level *opened, dir, stage string, helper []byte) error {
	a := &archive{dir: dir}
	var err error
	if a.classPath, err = layOut(dir, r, helper); err != nil {
		return err
	}
	part, err := os.CreateTemp(dir, partName(time.Now()))
	if err != nil {
		return err
	}
	defer os.Remove(part.Name())
	if err := errors.Join(part.Close(), os.Remove(part.Name())); err != nil { // the JVM makes it
		return err
	}
	notes := filepath.Join(stage, "classes.notes")
	record := func(dir string) []string {
		return []string{"-XX:AOTMode=record", "-XX:AOTConfiguration=" + shortest(dir, notes)}
	}
	if err := h.play(ctx, filepath.Join(stage, "first"), level, a, record, 1); err != nil {
		return err
	}
	if _, err := os.Stat(notes); err != nil {
		return fmt.Errorf("this Java does not say which classes it has used: %w", err)
	}
	if err := h.assemble(ctx, r, a, stage, notes, part.Name()); err != nil {
		return err
	}
	a.file = part.Name()
	if err := h.play(ctx, filepath.Join(stage, "second"), level, a, nil, 0); err != nil {
		return fmt.Errorf("with what was prepared: %w", err)
	}
	if openArchive(dir, r) != nil {
		return nil // another server was faster
	}
	_, err = publish(part.Name(), archiveFile)
	return err
}

// layOut returns the class path of an archive, for which it copies some jars.
func layOut(dir string, r Runtime, helper []byte) ([]string, error) {
	put := func(name string, write func(io.Writer) error, like time.Time) (string, error) {
		f, err := os.CreateTemp(dir, partName(time.Now()))
		if err != nil {
			return "", err
		}
		defer os.Remove(f.Name())
		if err := errors.Join(write(f), f.Chmod(0o644), f.Sync(), f.Close(), os.Chtimes(f.Name(), like, like)); err != nil {
			return "", err
		}
		return publish(f.Name(), name)
	}
	first, err := put(helperFile, func(w io.Writer) error { _, err := w.Write(helper); return err }, time.Unix(1<<30, 0))
	if err != nil {
		return nil, err
	}
	all := append([]string{first}, r.ClassPath...)
	for i, path := range all[1:] {
		jar, err := zip.OpenReader(path)
		if err != nil {
			return nil, err
		}
		if slices.ContainsFunc(jar.File, isSignature) {
			about, statErr := os.Stat(path)
			if err = statErr; err == nil {
				all[i+1], err = put(strconv.Itoa(i+1)+".jar", func(w io.Writer) error { return copyUnsigned(w, jar) }, about.ModTime())
			}
		}
		if err := errors.Join(err, jar.Close()); err != nil {
			return nil, err
		}
	}
	return all, nil
}

const manifestFile = "META-INF/MANIFEST.MF"

func isSignature(f *zip.File) bool {
	name := strings.ToUpper(f.Name)
	return path.Dir(name) == "META-INF" && slices.ContainsFunc([]string{".SF", ".RSA", ".DSA", ".EC"}, func(end string) bool { return strings.HasSuffix(name, end) })
}

// copyUnsigned copies a jar without its signature. No archive takes classes from a signed one. Whoever calls this has checked the jar.
func copyUnsigned(to io.Writer, jar *zip.ReadCloser) error {
	w := zip.NewWriter(to)
	for _, f := range jar.File {
		switch {
		case isSignature(f):
			continue
		case strings.HasSuffix(f.Name, "/"): // some have content, which makes no sense
			if _, err := w.Create(f.Name); err != nil {
				return err
			}
			continue
		case f.Name != manifestFile:
			if err := w.Copy(f); err != nil {
				return err
			}
			continue
		}
		r, err := f.Open()
		if err != nil {
			return err
		}
		text, err := io.ReadAll(r)
		if err := errors.Join(err, r.Close()); err != nil {
			return err
		}
		head, _, _ := strings.Cut(strings.ReplaceAll(string(text), "\r\n", "\n"), "\n\n") // behind it are the checksums of all files
		out, err := w.Create(manifestFile)
		if err != nil {
			return err
		}
		if _, err := io.WriteString(out, strings.TrimRight(head, "\n")+"\n\n"); err != nil {
			return err
		}
	}
	return w.Close()
}

// play makes land that nobody gets, in a JVM of its own. The world is like the level, but its files are below dir.
func (h *Helper) play(ctx context.Context, dir string, level *opened, a *archive, flags func(dir string) []string, around int32) error {
	var starts atomic.Int32
	o := h.o
	o.Dir, o.Cache, o.Idle, o.Running = dir, "", 2*rehearsalLimit, func(on bool) {
		if on {
			starts.Add(1)
		}
		h.o.Preparing(on)
	}
	if flags != nil {
		o.Heap = func() int64 { return h.o.Heap() - notesRoom }
	}
	p := New(o)
	p.packs, p.fixed, p.flags, p.farewell = h.packs, a, flags, rehearsalLimit
	defer context.AfterFunc(ctx, p.kill)()
	w := level.world
	w.Folder = func(dim key.Key) string {
		return filepath.Join(dir, "world", strings.ReplaceAll(string(dim), ":", "/"))
	}
	w.Seeds, w.Shallow, w.Changed = nil, nil, nil
	if err := p.Open(w); err != nil {
		return err
	}
	err := p.playIn(ctx, level, around)
	p.mu.Lock()
	s := p.session
	p.mu.Unlock()
	err = errors.Join(err, p.Close(), ctx.Err())
	if p.asked || s != nil && s.child != nil && s.child.Exit().Asked() {
		return errAsked
	}
	if err != nil {
		return err
	}
	if why := s.tail.refusal(); why != "" {
		return errors.New(why)
	}
	if starts.Load() != 1 {
		return errors.New("Java crashed")
	}
	return nil
}

func (h *Helper) playIn(ctx context.Context, level *opened, around int32) error {
	nothing := func(context.Context, *session, []byte) error { return nil }
	for _, dim := range [...]key.Key{overworld, "minecraft:the_nether", "minecraft:the_end"} {
		if _, ok := level.names[dim]; !ok {
			continue
		}
		if err := h.await(ctx, dim); err != nil {
			return err
		}
		side := 2*around + 1
		results := make(chan error, side*side)
		for i := range side * side {
			go func() {
				results <- h.ask(ctx, makeChunk, chunkRequest(dim, geom.ChunkPos{X: i % side, Z: i / side}), nothing)
			}()
		}
		var err error
		for range side * side {
			err = cmp.Or(err, <-results)
		}
		if err != nil {
			return err
		}
	}
	return h.ask(ctx, listRegistries, appendText(nil, string(overworld)), nothing)
}

// kill ends everything without a farewell.
func (h *Helper) kill() {
	h.mu.Lock()
	h.closed = true
	s := cmp.Or(h.session, h.leaving) // which may take its time to end
	h.mu.Unlock()
	if s == nil {
		return
	}
	s.abort(ErrClosed)
	<-s.ready
	if s.conn != nil {
		s.close(ErrClosed)
		_ = s.child.Kill() // it may have hung up by itself and still write down what it has used
	}
}

// tidyArchives removes what nobody uses any more.
func (h *Helper) tidyArchives(own string) {
	entries, _ := os.ReadDir(h.o.Cache)
	for _, entry := range entries {
		about, err := entry.Info()
		if err == nil && entry.IsDir() && entry.Name() != own && time.Since(about.ModTime()) > archiveRest {
			_ = os.RemoveAll(filepath.Join(h.o.Cache, entry.Name()))
		}
	}
	parts, _ := filepath.Glob(filepath.Join(h.o.Cache, own, "*"+partSuffix))
	for _, part := range parts {
		text, _, _ := strings.Cut(filepath.Base(part), "-")
		if since, err := strconv.ParseInt(text, 10, 64); err == nil && time.Since(time.Unix(since, 0)) > partRest {
			_ = os.Remove(part)
		}
	}
}

// assemble makes an archive of what the JVM has noted in an earlier run.
func (h *Helper) assemble(ctx context.Context, r Runtime, a *archive, dir, notes, to string) error {
	r.ClassPath = a.classPath[1:]
	arguments, err := h.arguments(r, dir, a.classPath[0], "-XX:AOTMode=create", "-XX:AOTConfiguration="+shortest(dir, notes), archiveFlag+shortest(dir, to))
	if err != nil {
		return err
	}
	environment, native := mem.Native(proc.JavaEnvironment(os.Environ()))
	said := &tail{to: h.o.Output}
	child, err := proc.Start(proc.Command{Path: r.Java, Args: append(native, arguments...), Env: environment, Dir: dir, Stdout: said, Stderr: said, OOMScore: oomScore})
	if err != nil {
		return err
	}
	h.o.Preparing(true)
	defer h.o.Preparing(false)
	_ = yield(child.PID())
	select {
	case <-child.Done():
	case <-ctx.Done():
		_ = child.Kill()
	}
	exit := child.Exit()
	if ctx.Err() != nil {
		return context.Cause(ctx)
	}
	if exit.Asked() {
		return errAsked
	}
	if _, err := os.Stat(to); err != nil || exit.Code != 0 {
		return fmt.Errorf("Java makes no archive, %s: %s", exit, said.last())
	}
	return nil
}
