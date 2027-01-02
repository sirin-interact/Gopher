package helper

import (
	"bytes"
	"compress/zlib"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/anvil"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// TestMain lets this program stand in for the JVM.
func TestMain(m *testing.M) {
	if pretendArchive() {
		return
	}
	if port := os.Getenv(envDoor); port != "" {
		if err := pretend(port); err != nil {
			fmt.Fprintln(os.Stderr, "the stand-in failed:", err)
			os.Exit(1)
		}
		os.Exit(0)
	}
	code := m.Run()
	tidy()
	os.Exit(code)
}

const leavingFile = "leaving" // the stand-in writes it where it runs, before it takes long to end

// pretend answers like the JVM until the connection ends. What it does depends on the text in the request.
func pretend(port string) error {
	stranger, err := net.Dial("tcp4", "127.0.0.1:"+port)
	if err != nil {
		return err
	}
	if _, err := stranger.Write(make([]byte, tokenSize)); err != nil {
		return err
	}
	c, err := net.Dial("tcp4", "127.0.0.1:"+port)
	if err != nil {
		return err
	}
	token, err := hex.DecodeString(os.Getenv(envToken))
	if err != nil {
		return err
	}
	if _, err := c.Write(token); err != nil {
		return err
	}
	var writing sync.Mutex
	answer := func(id uint32, kind byte, text string) {
		writing.Lock()
		defer writing.Unlock()
		b := binary.BigEndian.AppendUint32(nil, uint32(answerHead+len(text)))
		b = append(binary.BigEndian.AppendUint32(b, id), kind)
		_, _ = c.Write(append(b, text...))
	}
	// The real one also locks its files.
	lock := "running"
	if err := os.Mkdir(lock, 0o755); err != nil && os.Getenv("GOPHER_TEST_LOCK") != "" {
		return err
	}
	worlds := map[string]bool{}
	var begun []string // the folders for the begun chunks of all worlds that were ever open
	var heavy atomic.Int32
	overwhelmed := false
	for {
		var size [4]byte
		if _, err := io.ReadFull(c, size[:]); errors.Is(err, io.EOF) {
			if kept := os.Getenv("GOPHER_TEST_BEGUN"); kept != "" {
				for _, folder := range begun {
					if err := os.CopyFS(folder, os.DirFS(kept)); err != nil {
						return err
					}
				}
			}
			writes, _ := time.ParseDuration(os.Getenv("GOPHER_TEST_FAREWELL"))
			if writes > 0 {
				if argument("-XX:AOTMode") == "record" { // what it notes comes after it has hung up
					_ = c.Close()
				}
				_ = os.WriteFile(leavingFile, nil, 0o600)
			}
			time.Sleep(max(writes, 50*time.Millisecond))
			return errors.Join(noteClasses(), os.Remove(lock))
		} else if err != nil {
			return err
		}
		request := make([]byte, binary.BigEndian.Uint32(size[:]))
		if _, err := io.ReadFull(c, request); err != nil {
			return err
		}
		if id := binary.BigEndian.Uint32(request); request[4] == openWorld || request[4] == closeWorld || request[4] == awaitClosed {
			if text := string(request[answerHead:]); request[4] == closeWorld {
				delete(worlds, text[4:])
			} else if request[4] == awaitClosed {
				answer(id, answered, "")
			} else {
				begun = append(begun, scratchOf(request[answerHead:]))
				kinds := map[string]string{"\x00\x00\x00\x05a:one": "a:one", "\x00\x00\x00\x05a:two": "a:two", "\x00\x00\x00\x07a:three": "a:three"}
				name := "level"
				for sign, known := range kinds {
					if strings.Contains(text, sign) {
						name = known
					}
				}
				worlds[name] = true
			}
			continue
		}
		id, order := binary.BigEndian.Uint32(request), string(request[answerHead+4:])
		word, rest, _ := strings.Cut(order, " ")
		switch word {
		case "crash":
			fmt.Println("everything is fine\njava.lang.Error: " + rest)
			os.Exit(3)
		case "once":
			if f, err := os.OpenFile(rest, os.O_CREATE|os.O_EXCL, 0o600); err == nil {
				_ = f.Close()
				os.Exit(3)
			}
			answer(id, answered, "at last")
		case "full":
			if f, err := os.OpenFile(rest, os.O_CREATE|os.O_EXCL, 0o600); err == nil {
				_ = f.Close()
				fmt.Println("Terminating due to java.lang.OutOfMemoryError: Java heap space")
				os.Exit(3)
			}
			answer(id, answered, strings.Join(os.Args[1:], " "))
		case "heavy":
			n := heavy.Add(1)
			if n == 1 && !overwhelmed { // the first process takes on all of them, however late some of them come
				f, err := os.OpenFile("overwhelmed", os.O_CREATE|os.O_EXCL, 0o600)
				if overwhelmed = err == nil; overwhelmed {
					_ = f.Close()
				}
			}
			if overwhelmed && n < crowd {
				continue
			}
			if n > 6 {
				fmt.Println("Terminating due to java.lang.OutOfMemoryError: Java heap space")
				os.Exit(3)
			}
			go func() {
				time.Sleep(50 * time.Millisecond)
				heavy.Add(-1)
				answer(id, answered, strconv.Itoa(int(n)))
			}()
		case "refuse":
			answer(id, refused, rest)
		case "arguments":
			answer(id, answered, strings.Join(os.Args[1:], "\n"))
		case "worlds":
			answer(id, answered, fmt.Sprint(len(worlds)))
		case "hang":
		case "deaf":
			_ = os.WriteFile(rest, nil, 0o600)
			time.Sleep(time.Hour)
		case "later":
			if f, err := os.OpenFile(rest, os.O_CREATE|os.O_EXCL, 0o600); err == nil {
				_ = f.Close()
				os.Exit(3)
			}
		case "garbage":
			_, _ = c.Write(bytes.Repeat([]byte{0xFF}, 64))
		default:
			go func() {
				time.Sleep(time.Millisecond * time.Duration(len(order)%7))
				answer(id, answered, fmt.Sprintf("%s from %d", order, os.Getpid()))
			}()
		}
	}
}

// scratchOf returns the folder for begun chunks that a request to open a world names, behind the settings, the level, the seeds and the datapacks.
func scratchOf(request []byte) string {
	for range 4 {
		request = request[4+binary.BigEndian.Uint32(request):]
	}
	return string(request[4 : 4+binary.BigEndian.Uint32(request)])
}

// pretended returns a helper that runs this program, and a count of its starts.
func pretended(t *testing.T, change func(*Options)) (*Helper, *atomic.Int32) {
	t.Helper()
	starts := new(atomic.Int32)
	o := Options{
		EULAAccepted: true,
		Dir:          t.TempDir(),
		Output:       logTo{t},
		Runtime: func(context.Context) (Runtime, error) {
			starts.Add(1)
			program, err := os.Executable()
			return Runtime{Java: program}, err
		},
	}
	if change != nil {
		change(&o)
	}
	h := New(o)
	t.Cleanup(func() { must(t, h.Close()) })
	return h, starts
}

func order(t *testing.T, h *Helper, text string) (string, error) {
	t.Helper()
	data, err := h.upgrade(t.Context(), upgradeChunk, append([]byte{0, 0, 0, 1}, text...))
	return string(data), err
}

func TestNothingRunsWithoutConsent(t *testing.T) {
	h, starts := pretended(t, func(o *Options) { o.EULAAccepted = false })
	if _, err := order(t, h, "hello"); !errors.Is(err, ErrEULA) || starts.Load() != 0 {
		t.Errorf("%v after %d starts", err, starts.Load())
	}
}

func TestEverybodyGetsHisOwnAnswer(t *testing.T) {
	h, starts := pretended(t, nil)
	var group sync.WaitGroup
	for i := range 200 {
		group.Go(func() {
			text := fmt.Sprintf("question %d", i)
			if answer, err := order(t, h, text); err != nil || !strings.HasPrefix(answer, text+" from ") {
				t.Errorf("%q: %q, %v", text, answer, err)
			}
		})
	}
	group.Wait()
	if starts.Load() != 1 {
		t.Errorf("%d processes", starts.Load())
	}
}

func TestRefusalIsNotACrash(t *testing.T) {
	h, starts := pretended(t, nil)
	for range 2 {
		if _, err := order(t, h, "refuse no such block"); err == nil || !strings.Contains(err.Error(), "no such block") {
			t.Error(err)
		}
	}
	if starts.Load() != 1 {
		t.Errorf("%d processes", starts.Load())
	}
}

func TestOwnersLearnAboutDatapacksThatDoNotFit(t *testing.T) {
	if err := explained("java.lang.IllegalStateException: Failed to load registries due to errors"); !strings.Contains(err.Error(), "--safeMode") {
		t.Errorf("got %v", err)
	}
	if err := explained("no such chunk"); err.Error() != "no such chunk" {
		t.Errorf("got %v", err)
	}
}

func TestCrashIsTriedAgainOnce(t *testing.T) {
	h, starts := pretended(t, nil)
	var group sync.WaitGroup
	for i := range 20 {
		group.Go(func() {
			if answer, err := order(t, h, fmt.Sprintf("bystander %d", i)); err != nil {
				t.Errorf("%q, %v", answer, err)
			}
		})
	}
	if answer, err := order(t, h, "once "+t.TempDir()+"/mark"); err != nil || answer != "at last" {
		t.Errorf("%q, %v", answer, err)
	}
	group.Wait()
	if starts.Load() < 2 {
		t.Error("nothing crashed")
	}
}

const crowd = 24

// TestLackOfMemoryHoldsUpNobodyForLong lets a crowd go on together after the JVM could not cope with all of it.
func TestLackOfMemoryHoldsUpNobodyForLong(t *testing.T) {
	h, starts := pretended(t, nil)
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	var most atomic.Int32
	var group sync.WaitGroup
	for i := range crowd {
		group.Go(func() {
			answer, err := order(t, h, fmt.Sprintf("heavy %d", i))
			n, _ := strconv.Atoi(answer)
			if err != nil || n == 0 {
				t.Errorf("%q, %v", answer, err)
			}
			for old := most.Load(); int32(n) > old && !most.CompareAndSwap(old, int32(n)); old = most.Load() {
			}
		})
	}
	group.Wait()
	if starts.Load() != 2 || most.Load() < 2 {
		t.Errorf("%d processes, and %d at once in the last one", starts.Load(), most.Load())
	}
}

// TestLackOfMemoryMakesTheNextStartCareful has less land made at once after each end for lack of memory, until nobody needed the JVM for a while
// or one has lasted long.
func TestLackOfMemoryMakesTheNextStartCareful(t *testing.T) {
	h, starts := pretended(t, nil)
	dir := t.TempDir()
	for i, want := range []string{"75", "50", "25", "25", "75", "50"} {
		if i == 4 {
			h.session.since = h.session.since.Add(-2 * calm)
		}
		arguments, err := order(t, h, fmt.Sprintf("full %s/%d", dir, i))
		if err != nil || !strings.Contains(arguments, "-Dgopher.land.percent="+want+" ") {
			t.Errorf("after %d ends it gets %q, %v, not %s percent", i+1, arguments, err, want)
		}
	}
	h.rest()
	if arguments, err := order(t, h, "full "+dir+"/0"); err != nil || strings.Contains(arguments, "percent") || starts.Load() != 8 {
		t.Errorf("after a rest it gets %q, %v, in process %d", arguments, err, starts.Load())
	}
}

func TestSecondCrashIsReported(t *testing.T) {
	h, starts := pretended(t, nil)
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		_, err := order(t, h, "crash a bad chunk")
		if err == nil || !strings.Contains(err.Error(), "java.lang.Error: a bad chunk") {
			t.Fatal(err)
		}
	}
	if starts.Load() != 2 {
		t.Errorf("%d processes for the same request", starts.Load())
	}
	if _, err := order(t, h, "hello"); err != nil {
		t.Error(err)
	}

	// Somebody else may have ended the processes, so it is not refused for ever.
	h.grudge = 0
	if _, err := order(t, h, "crash another chunk"); err == nil {
		t.Error("nothing crashed")
	}
	before := starts.Load()
	if _, err := order(t, h, "crash another chunk"); err == nil || starts.Load() == before {
		t.Errorf("the chunk is not tried again: %v", err)
	}
}

func TestBrokenAnswerIsACrash(t *testing.T) {
	h, starts := pretended(t, nil)
	if _, err := order(t, h, "garbage"); !errors.Is(err, errLost) || starts.Load() != 2 {
		t.Errorf("%v after %d starts", err, starts.Load())
	}
}

func TestSilentProcessIsGivenUp(t *testing.T) {
	h, starts := pretended(t, func(o *Options) { o.Silence = 300 * time.Millisecond })
	if _, err := order(t, h, "hang"); err == nil || !strings.Contains(err.Error(), "no answer") || starts.Load() != 2 {
		t.Errorf("%v after %d starts", err, starts.Load())
	}
}

func TestNextProcessWaitsForTheLast(t *testing.T) {
	t.Setenv("GOPHER_TEST_LOCK", "1")
	h, starts := pretended(t, func(o *Options) { o.Idle = time.Millisecond })
	for range 10 {
		if _, err := order(t, h, "hello"); err != nil {
			t.Fatal(err)
		}
		time.Sleep(5 * time.Millisecond)
	}
	if starts.Load() < 2 {
		t.Error("the process was never stopped")
	}
}

func TestIdleProcessIsStopped(t *testing.T) {
	h, starts := pretended(t, func(o *Options) { o.Idle = 20 * time.Millisecond })
	for i := range 3 {
		if _, err := order(t, h, "hello"); err != nil {
			t.Fatal(err)
		}
		h.mu.Lock()
		s := h.session
		h.mu.Unlock()
		if s != nil {
			select {
			case <-s.ended:
			case <-time.After(time.Minute):
				t.Fatal("the process is still there")
			}
		}
		if int(starts.Load()) != i+1 {
			t.Errorf("%d processes after %d calls", starts.Load(), i+1)
		}
	}
}

func TestCloseEndsTheCallsUnderWay(t *testing.T) {
	h, starts := pretended(t, nil)
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	h.mu.Lock()
	s := h.session
	h.mu.Unlock()
	done := make(chan error)
	go func() {
		_, err := order(t, h, "hang")
		done <- err
	}()
	for waiting := false; !waiting; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		waiting = len(s.waiting) > 0
		s.mu.Unlock()
	}
	must(t, h.Close())
	if err := <-done; !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
	if _, err := order(t, h, "hello"); !errors.Is(err, ErrClosed) || starts.Load() != 1 {
		t.Errorf("%v after %d starts", err, starts.Load())
	}
}

// remarks counts lines of a log.
type remarks struct {
	slog.Handler
	lines atomic.Int32
}

func (*remarks) Enabled(context.Context, slog.Level) bool { return true }

func (r *remarks) Handle(context.Context, slog.Record) error {
	r.lines.Add(1)
	return nil
}

func TestStartingPausesWhenItIsNoUse(t *testing.T) {
	log := &remarks{}
	h, starts := pretended(t, func(o *Options) { o.Log = slog.New(log) })
	if _, err := order(t, h, "crash first"); !errors.Is(err, errLost) || errors.As(err, new(port.Unavailable)) {
		t.Fatal(err)
	}
	for i := range 20 {
		if _, err := order(t, h, fmt.Sprint("crash ", i)); !errors.As(err, new(port.Unavailable)) || !strings.Contains(err.Error(), "java.lang.Error: first") {
			t.Fatal(err)
		}
	}
	if n := log.lines.Load(); n != 1 {
		t.Errorf("%d remarks about the same trouble", n)
	}
	if starts.Load() != 2 {
		t.Errorf("%d processes", starts.Load())
	}
	h.session.mu.Lock()
	h.session.end = h.session.end.Add(-pause)
	h.session.mu.Unlock()
	if _, err := order(t, h, "hello"); err != nil {
		t.Error(err)
	}
}

func TestEveryProcessKnowsTheWorld(t *testing.T) {
	h, _ := pretended(t, nil)
	if n, err := order(t, h, "worlds"); err != nil || n != "0" {
		t.Fatalf("%s worlds, %v", n, err)
	}
	dir := t.TempDir()
	settings := nbt.NewCompound().Put("seed", int64(1)).Put("dimensions", nbt.NewCompound().Put("minecraft:overworld", nbt.NewCompound()))
	w := World{Dir: dir, Folder: func(key.Key) string { return dir }, Settings: settings, Level: nbt.NewCompound()}
	must(t, h.Open(w))
	if n, err := order(t, h, "worlds"); err != nil || n != "1" {
		t.Errorf("%s worlds in the running process, %v", n, err)
	}
	if _, err := order(t, h, "once "+t.TempDir()+"/mark"); err != nil {
		t.Fatal(err)
	}
	if n, err := order(t, h, "worlds"); err != nil || n != "1" {
		t.Errorf("%s worlds in the next process, %v", n, err)
	}
	if err := h.Open(w); err == nil {
		t.Error("a second world is accepted")
	}
	if err := New(Options{}).Open(World{Dir: dir, Folder: w.Folder, Level: w.Level}); err == nil {
		t.Error("a world without settings is accepted")
	}
}

// TestWorldsComeAndGo has a running process, and the next one, know exactly the worlds that are open.
func TestWorldsComeAndGo(t *testing.T) {
	h, _ := pretended(t, nil)
	server, dimensions := t.TempDir(), nbt.NewCompound()
	for _, name := range []string{"minecraft:overworld", "minecraft:the_nether"} {
		dimensions.Put(name, nbt.NewCompound())
	}
	settings := func(seed int64) *nbt.Compound {
		return nbt.NewCompound().Put("seed", seed).Put("dimensions", dimensions)
	}
	folder := func(name key.Key) string { return filepath.Join(server, strings.ReplaceAll(string(name), ":", "_")) }
	add := func(name key.Key, seed int64) *opened {
		t.Helper()
		must(t, h.Open(World{Dir: server, Folder: folder, Settings: settings(seed), Level: nbt.NewCompound(), Name: name, Kind: "minecraft:the_nether"}))
		must(t, h.await(t.Context(), name))
		return h.places[name]
	}
	count := func(want string) {
		t.Helper()
		if n, err := order(t, h, "worlds"); err != nil || n != want {
			t.Errorf("%s worlds instead of %s, %v", n, want, err)
		}
	}
	must(t, h.Open(World{Dir: server, Folder: folder, Settings: settings(1), Level: nbt.NewCompound()}))
	first := add("a:one", 2)
	count("2")
	must(t, os.MkdirAll(filepath.Join(folder("a:one"), "region"), 0o755))
	second := add("a:two", 3)
	count("3")
	late := make(chan struct{})
	h.ending[first.begun] = late // the wait for the end of the world begins after another one of its name is there
	h.Drop("a:one")
	if again := add("a:one", 2); again.begun != first.begun || !bytes.Equal(again.request, first.request) {
		t.Error("a world that is opened again loses its begun chunks")
	}
	close(late)
	h.ended(first.begun)
	count("3")
	if _, err := order(t, h, "once "+t.TempDir()+"/mark"); err != nil {
		t.Fatal(err)
	}
	count("3")
	for _, name := range []key.Key{"a:one", "a:two", "a:two"} {
		h.Drop(name)
	}
	count("1")
	h.ended(first.begun)
	h.ended(second.begun)
	must(t, os.RemoveAll(folder("a:one")))
	last := add("a:three", 4)
	left, err := filepath.Glob(filepath.Join(h.o.Dir, addedFolder, "*"))
	if must(t, err); len(left) != 1 || left[0] != last.begun {
		t.Errorf("begun chunks of worlds that are gone: %v", left)
	}
	if err := h.Open(World{Dir: server, Folder: folder, Settings: settings(5), Level: nbt.NewCompound(), Name: "a:three", Kind: "minecraft:the_nether"}); err == nil {
		t.Error("two worlds have the same name")
	}
}

// begunFile is a region file of the game with one chunk that it has only begun.
func begunFile(tb testing.TB, version int32, p geom.ChunkPos) []byte {
	tb.Helper()
	c := nbt.NewCompound().Put("DataVersion", version).Put("xPos", p.X).Put("zPos", p.Z).Put("Status", "minecraft:features")
	var packed bytes.Buffer
	w := zlib.NewWriter(&packed)
	_, _ = w.Write(nbt.Encode(nil, "", c))
	must(tb, w.Close())
	b, entry := make([]byte, 3*4096), 4*int(p.X&31+p.Z&31*32)
	binary.BigEndian.PutUint32(b[entry:], 2<<8|1)
	binary.BigEndian.PutUint32(b[4096+entry:], uint32(time.Now().Unix()))
	binary.BigEndian.PutUint32(b[2*4096:], uint32(packed.Len()+1))
	b[2*4096+4] = 2
	copy(b[2*4096+5:], packed.Bytes())
	return b
}

// TestBegunChunksEndInTheirWorlds has a process write begun chunks where the game does, and moves them after its end.
func TestBegunChunksEndInTheirWorlds(t *testing.T) {
	const overworld, nether = key.Key("minecraft:overworld"), key.Key("minecraft:the_nether")
	for version, folders := range map[int32][]string{4671: {"", "DIM-1"}, 4903: {"dimensions/minecraft/overworld", "dimensions/minecraft/the_nether"}} {
		t.Run(fmt.Sprint(version), func(t *testing.T) {
			p, kept, server := geom.ChunkPos{X: 3, Z: 2}, t.TempDir(), t.TempDir()
			for _, folder := range folders {
				region := filepath.Join(kept, "terrain", filepath.FromSlash(folder), "region")
				must(t, os.MkdirAll(region, 0o755))
				must(t, os.WriteFile(filepath.Join(region, "r.0.0.mca"), begunFile(t, version, p), 0o644))
			}
			t.Setenv("GOPHER_TEST_BEGUN", kept)
			data := smallData()
			data.Version.Data = version
			h, _ := pretended(t, func(o *Options) { o.Data, o.Dir = data, filepath.Join(server, "helper") })
			folder := func(name key.Key) string { return filepath.Join(server, strings.ReplaceAll(string(name), ":", "_")) }
			saved, err := anvil.New(anvil.Options{Data: data, Folder: folder})
			must(t, err)
			w := World{Dir: server, Folder: folder, Level: nbt.NewCompound()}
			w.Settings = nbt.NewCompound().Put("seed", int64(2)).Put("dimensions", nbt.NewCompound().Put(string(overworld), nbt.NewCompound()).Put(string(nether), nbt.NewCompound()))
			must(t, h.Open(w))
			for _, name := range []key.Key{"a:one", "a:two"} {
				w.Name, w.Kind = name, nether
				must(t, h.Open(w))
				must(t, h.await(t.Context(), name))
			}
			w.Name, w.Changed = "a:three", func(name key.Key) bool { return name == "a:three" }
			must(t, h.Open(w))
			must(t, h.await(t.Context(), "a:three"))
			twin, _, err := h.twin(overworld, nil)
			must(t, err)
			must(t, h.await(t.Context(), twin))
			if n, err := order(t, h, "worlds"); err != nil || n == "0" {
				t.Fatalf("%s worlds, %v", n, err)
			}
			gone := h.places["a:two"].begun
			h.Drop("a:two") // whose folder a plugin may be deleting
			h.ended(gone)
			for _, name := range []key.Key{overworld, nether, "a:one", "a:two", "a:three"} {
				must(t, os.MkdirAll(filepath.Join(folder(name), "region"), 0o755))
			}
			must(t, h.Close())
			must(t, saved.Close())

			begun := h.Begun()
			if len(begun) != 3 {
				t.Errorf("there are begun chunks of %v", begun)
			}
			for name, from := range begun {
				if n, err := saved.Adopt(t.Context(), name, from); err != nil || n != 1 {
					t.Errorf("%d chunks of %s have moved, %v", n, name, err)
				}
				if left := keptIn(t, from); len(left) > 0 {
					t.Errorf("%v of %s are kept twice", left, name)
				}
			}
			again, err := anvil.New(anvil.Options{Data: data, Folder: folder})
			must(t, err)
			defer again.Close()
			for _, name := range []key.Key{overworld, nether, "a:one"} {
				d := smallDimension(t, data)
				d.Key = name
				if c := load(t, again, d, p); c.Status != world.Partial || !c.Extra.Has("status") {
					t.Errorf("the chunk of %s is not one that is begun", name)
				}
			}
		})
	}
}

// TestNobodyWaitsForTheWorldBefore makes a world whose name an earlier one had, for which the process still writes chunks.
func TestNobodyWaitsForTheWorldBefore(t *testing.T) {
	h, _ := pretended(t, nil)
	server := t.TempDir()
	folder := func(name key.Key) string { return filepath.Join(server, strings.ReplaceAll(string(name), ":", "_")) }
	settings := nbt.NewCompound().Put("seed", int64(2)).Put("dimensions", nbt.NewCompound().Put("minecraft:overworld", nbt.NewCompound()))
	open := func(name key.Key) *opened {
		t.Helper()
		w := World{Dir: server, Folder: folder, Settings: settings, Level: nbt.NewCompound()}
		if name != "" {
			w.Name, w.Kind = name, "minecraft:overworld"
		}
		must(t, h.Open(w))
		return h.places[name]
	}
	open("")
	first := open("a:one")
	must(t, h.await(t.Context(), "a:one"))
	if n, err := order(t, h, "worlds"); err != nil || n != "2" {
		t.Fatalf("%s worlds, %v", n, err)
	}
	mark := filepath.Join(first.begun, "written by the process")
	must(t, os.WriteFile(mark, nil, 0o644))
	late := make(chan struct{})
	h.ending[first.begun] = late
	h.Drop("a:one")

	again := open("a:one")                                                // returns, although the process has not finished
	must(t, os.MkdirAll(filepath.Join(folder("a:one"), "region"), 0o755)) // the server is faster than the helper
	other := open("a:two")
	impatient, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	for _, name := range []key.Key{"a:one", "a:two"} {
		if err := h.await(impatient, name); !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("%s is ready too early: %v", name, err)
		}
	}
	if n, err := order(t, h, "worlds"); err != nil || n != "1" {
		t.Errorf("the process knows %s worlds before they are ready, %v", n, err)
	}
	if _, err := os.Stat(mark); err != nil {
		t.Error("the chunks went while the process still wrote some:", err)
	}
	close(late)
	must(t, h.await(t.Context(), "a:two"))
	if _, err := os.Stat(mark); err == nil {
		t.Error("the new world gets chunks of the one before")
	}
	for _, w := range []*opened{again, other} {
		if _, err := os.Stat(filepath.Join(w.begun, placeFile)); err != nil {
			t.Error(err)
		}
	}
	if n, err := order(t, h, "worlds"); err != nil || n != "3" {
		t.Errorf("the process knows %s worlds, %v", n, err)
	}
}

// TestWorldsWithoutAFolderForTheHelper cannot make one.
func TestWorldsWithoutAFolderForTheHelper(t *testing.T) {
	h, _ := pretended(t, nil)
	must(t, os.MkdirAll(h.o.Dir, 0o755))
	must(t, os.WriteFile(filepath.Join(h.o.Dir, addedFolder), nil, 0o644))
	w := World{Dir: t.TempDir(), Folder: func(key.Key) string { return t.TempDir() }, Level: nbt.NewCompound(), Name: "a:one", Kind: "minecraft:overworld"}
	w.Settings = nbt.NewCompound().Put("seed", int64(2)).Put("dimensions", nbt.NewCompound().Put("minecraft:overworld", nbt.NewCompound()))
	must(t, h.Open(w))
	if _, _, err := h.Generate(t.Context(), &world.Dimension{Key: "a:one"}, geom.ChunkPos{}); err == nil || errors.Is(err, ErrNoWorld) {
		t.Errorf("nobody says why there is no land: %v", err)
	}
	if _, _, err := h.Generate(t.Context(), &world.Dimension{Key: "a:two"}, geom.ChunkPos{}); !errors.Is(err, ErrNoWorld) {
		t.Errorf("a world that nobody has opened: %v", err)
	}
}

func TestBegunChunksOfAnotherWorldAreRemoved(t *testing.T) {
	dir := t.TempDir()
	h := New(Options{Dir: dir})
	begin := func(seed int64) string {
		folder := begunChunks(dir, "world", nbt.NewCompound().Put("seed", seed))
		must(t, h.dropOthers(dir, folder))
		return folder
	}
	first := begin(1)
	must(t, os.MkdirAll(first, 0o755))
	if again := begin(1); again != first {
		t.Errorf("%s and %s", first, again)
	}
	if _, err := os.Stat(first); err != nil {
		t.Error(err)
	}
	if other := begin(2); other == first {
		t.Errorf("%s twice", other)
	}
	if _, err := os.Stat(first); err == nil {
		t.Error("the chunks of the other world are still there")
	}
}

func TestBegunChunksStayWithTheirWorld(t *testing.T) {
	generator := func(first, second string) *nbt.Compound {
		return nbt.NewCompound().Put(first, "x").Put(second, "x")
	}
	list := func(first, second string) *nbt.List { return nbt.NewList(nbt.CompoundKind, generator(first, second)) }
	settings := nbt.NewCompound().Put("seed", int64(1)).Put("generator", generator("type", "settings")).Put("layers", list("block", "height"))
	reordered := nbt.NewCompound().Put("layers", list("height", "block")).Put("generator", generator("settings", "type")).Put("seed", int64(1))
	here, there := t.TempDir(), t.TempDir()
	name := func(server string, settings *nbt.Compound) string {
		return filepath.Base(begunChunks(filepath.Join(server, "helper"), filepath.Join(server, "world"), settings))
	}
	first := name(here, settings)
	if other := name(here, reordered); other != first {
		t.Error("another order of the settings makes another world")
	}
	if other := name(there, settings); other != first {
		t.Error("a server that has moved has lost its begun chunks")
	}
}

func TestNobodyWaitsLongerThanHeWants(t *testing.T) {
	h, _ := pretended(t, nil)
	ctx, cancel := context.WithTimeoutCause(t.Context(), 100*time.Millisecond, errors.New("lost patience"))
	defer cancel()
	if _, err := h.Player(ctx, 1, []byte("hang")); err == nil || !strings.Contains(err.Error(), "lost patience") {
		t.Error(err)
	}
	if _, err := order(t, h, "hello"); err != nil {
		t.Error(err)
	}
}

func TestMissingJavaIsReported(t *testing.T) {
	starts := 0
	h, _ := pretended(t, func(o *Options) {
		o.Runtime = func(context.Context) (Runtime, error) {
			starts++
			return Runtime{}, errors.New("Java 25 is missing")
		}
	})
	if _, err := order(t, h, "hello"); !errors.As(err, new(port.Unavailable)) || !strings.Contains(err.Error(), "Java 25 is missing") || starts != 1 {
		t.Errorf("%v after %d tries", err, starts)
	}
}

// TestJavaThatDoesNotStart blames no request, because the next Java may do.
func TestJavaThatDoesNotStart(t *testing.T) {
	var runs atomic.Int32
	var said bytes.Buffer
	h, _ := pretended(t, func(o *Options) {
		o.Log = slog.New(slog.NewTextHandler(&said, nil))
		o.Running = func(on bool) {
			if on {
				runs.Add(1)
			} else {
				runs.Add(-1)
			}
		}
		o.Runtime = func(context.Context) (Runtime, error) {
			java, err := exec.LookPath("go")
			return Runtime{Java: java}, err
		}
	})
	for range 3 {
		_, err := order(t, h, "hello")
		if !errors.As(err, new(port.Unavailable)) || !strings.Contains(err.Error(), "ended at once with exit code") {
			t.Fatal(err)
		}
	}
	if len(h.refused) != 0 || runs.Load() != 0 {
		t.Errorf("%d requests are refused, %d runs did not end", len(h.refused), runs.Load())
	}
	if strings.Contains(said.String(), "less care") {
		t.Errorf("the operator reads about a process that is gone: %s", &said)
	}
}

func TestLastWordsAreNotAPlaceInTheCode(t *testing.T) {
	for said, want := range map[string]string{
		"":             "",
		"one\ntwo\r\n": "two",
		"Exception in thread \"main\" java.net.SocketException: Network is unreachable\n\tat a.B.c(B.java:1)\n\t... 3 more\n":                                                 "Exception in thread \"main\" java.net.SocketException: Network is unreachable",
		"#\n# A fatal error has been detected by the Java Runtime Environment:\n#\n# An error report file with more information is saved as:\n# /srv/hs_err_pid1.log\n#\n#\n": "Java crashed, and its report is in /srv/hs_err_pid1.log",
		"out of luck\n#\n":                           "out of luck",
		"\tat a.B.c(B.java:1)\n\tat a.B.d(B.java:2)": "at a.B.c(B.java:1)",
	} {
		var last tail
		if _, err := last.Write([]byte(said)); err != nil {
			t.Fatal(err)
		}
		if got := last.last(); got != want {
			t.Errorf("after %q it quotes %q, want %q", said, got, want)
		}
	}
}

func TestOwnerKnowsWhatRuns(t *testing.T) {
	var log []bool
	var mu sync.Mutex
	h, _ := pretended(t, func(o *Options) {
		o.Idle = 20 * time.Millisecond
		o.Running = func(on bool) {
			mu.Lock()
			defer mu.Unlock()
			log = append(log, on)
		}
	})
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	for end := time.Now().Add(time.Minute); ; time.Sleep(time.Millisecond) {
		mu.Lock()
		got := slices.Clone(log)
		mu.Unlock()
		if slices.Equal(got, []bool{true, false}) {
			return
		}
		if len(got) > 2 || time.Now().After(end) {
			t.Fatalf("got %v", got)
		}
	}
}

func TestTerrainNeedsAWorld(t *testing.T) {
	h, starts := pretended(t, nil)
	if _, _, err := h.Generate(t.Context(), &world.Dimension{Key: "minecraft:overworld"}, someChunk); !errors.Is(err, ErrNoWorld) || starts.Load() != 0 {
		t.Errorf("%v after %d starts", err, starts.Load())
	}
}

// soon fails the test when f takes longer than anything here should.
func soon(t *testing.T, what string, f func()) {
	t.Helper()
	done := make(chan struct{})
	go func() {
		defer close(done)
		f()
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal(what, "takes forever")
	}
}

func TestProcessThatDoesNotEndIsKilled(t *testing.T) {
	t.Setenv("GOPHER_TEST_FAREWELL", "1h")
	h, _ := pretended(t, nil)
	h.farewell = 100 * time.Millisecond
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	child := h.session.child
	soon(t, "closing", func() { must(t, h.Close()) })
	select {
	case <-child.Done():
	default:
		t.Error("the process is still there")
	}
}

// TestProcessWithoutLandEndsAtOnce: right after a start it needs half a minute until it hears that nobody needs it any more.
func TestProcessWithoutLandEndsAtOnce(t *testing.T) {
	t.Setenv("GOPHER_TEST_FAREWELL", "1h")
	h, _ := pretended(t, nil)
	if _, err := h.Player(t.Context(), 1, []byte("hello")); err != nil {
		t.Fatal(err)
	}
	child, failed := h.session.child, make(chan error)
	go func() {
		_, err := order(t, h, "hang")
		failed <- err
	}()
	for waits := false; !waits; time.Sleep(time.Millisecond) {
		h.session.mu.Lock()
		waits = len(h.session.waiting) > 0
		h.session.mu.Unlock()
	}
	soon(t, "closing", func() { must(t, h.Close()) })
	if err := <-failed; !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
	select {
	case <-child.Done():
	default:
		t.Error("the process is still there")
	}
}

func TestOwnerKnowsWhatTheEndWaitsFor(t *testing.T) {
	t.Setenv("GOPHER_TEST_FAREWELL", "500ms")
	h, _ := pretended(t, nil)
	if _, err := order(t, h, "hello"); err != nil || h.Writes() {
		t.Fatalf("%v, it writes %v", err, h.Writes())
	}
	done := make(chan error)
	go func() { done <- h.Close() }()
	for !h.Writes() {
		select {
		case err := <-done:
			t.Fatalf("closed without a word, %v", err)
		case <-time.After(time.Millisecond):
		}
	}
	if must(t, <-done); h.Writes() {
		t.Error("it still writes")
	}
}

func TestCloseWaitsForAProcessThatIsLeaving(t *testing.T) {
	t.Setenv("GOPHER_TEST_FAREWELL", "500ms")
	h, _ := pretended(t, func(o *Options) { o.Idle = time.Millisecond })
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	for resting := false; !resting; time.Sleep(time.Millisecond) {
		h.mu.Lock()
		resting = h.session == nil
		h.mu.Unlock()
	}
	must(t, h.Close())
	if _, err := os.Stat(h.o.Dir + "/running"); err == nil {
		t.Error("the process is still writing")
	}
}

func TestEverybodyWhoClosesWaits(t *testing.T) {
	t.Setenv("GOPHER_TEST_FAREWELL", "300ms")
	h, _ := pretended(t, nil)
	if _, err := order(t, h, "hello"); err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	for range 3 {
		group.Go(func() {
			must(t, h.Close())
			if _, err := os.Stat(h.o.Dir + "/running"); err == nil {
				t.Error("the process is still writing")
			}
		})
	}
	group.Wait()
}

func TestCloseInterruptsAStart(t *testing.T) {
	starting := make(chan struct{})
	h, _ := pretended(t, func(o *Options) {
		o.Runtime = func(ctx context.Context) (Runtime, error) {
			close(starting)
			<-ctx.Done()
			return Runtime{}, ctx.Err()
		}
	})
	failed := make(chan error)
	go func() {
		_, err := order(t, h, "hello")
		failed <- err
	}()
	<-starting
	soon(t, "closing", func() { must(t, h.Close()) })
	if err := <-failed; !errors.Is(err, ErrClosed) {
		t.Error(err)
	}
}

func TestNobodyWaitsForAProcessThatDoesNotRead(t *testing.T) {
	h, _ := pretended(t, nil)
	h.farewell = 100 * time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	mark := t.TempDir() + "/mark"
	go func() { _, _ = h.Player(ctx, 1, []byte("deaf "+mark)) }()
	for _, err := os.Stat(mark); err != nil; _, err = os.Stat(mark) {
		time.Sleep(time.Millisecond)
	}
	time.AfterFunc(300*time.Millisecond, cancel)
	soon(t, "calling", func() {
		var group sync.WaitGroup
		for _, text := range []string{strings.Repeat("large", 4<<20), "small"} {
			group.Go(func() {
				if _, err := h.Player(ctx, 1, []byte(text)); err == nil {
					t.Error("answered")
				}
			})
		}
		group.Wait()
	})
}

func TestNobodyWaitsForTheTurnOfAnother(t *testing.T) {
	h, starts := pretended(t, nil)
	h.farewell = 100 * time.Millisecond
	alone, end := context.WithCancel(t.Context())
	done := make(chan error)
	mark := t.TempDir() + "/mark"
	go func() {
		_, err := h.Player(alone, 1, []byte("later "+mark))
		done <- err
	}()
	for starts.Load() < 2 {
		time.Sleep(time.Millisecond)
	}
	ctx, cancel := context.WithTimeoutCause(t.Context(), 100*time.Millisecond, errors.New("lost patience"))
	defer cancel()
	soon(t, "calling", func() {
		if _, err := h.Player(ctx, 1, []byte("hello")); err == nil || !strings.Contains(err.Error(), "lost patience") {
			t.Error(err)
		}
	})
	end()
	<-done
	if _, err := order(t, h, "hello"); err != nil {
		t.Error(err)
	}
}

func TestWorldIsKnownBeforeItIsUsed(t *testing.T) {
	dir := t.TempDir()
	settings := nbt.NewCompound().Put("seed", int64(1)).Put("dimensions", nbt.NewCompound().Put("minecraft:overworld", nbt.NewCompound()))
	for range 5 {
		begin := make(chan struct{})
		h, _ := pretended(t, func(o *Options) {
			run := o.Runtime
			o.Runtime = func(ctx context.Context) (Runtime, error) {
				<-begin
				return run(ctx)
			}
		})
		var group sync.WaitGroup
		group.Go(func() { _, _ = order(t, h, "hello") })
		for started := false; !started; {
			h.mu.Lock()
			started = h.session != nil
			h.mu.Unlock()
		}
		group.Go(func() {
			must(t, h.Open(World{Dir: dir, Folder: func(key.Key) string { return dir }, Settings: settings, Level: nbt.NewCompound()}))
		})
		for known := false; !known; {
			h.mu.Lock()
			known = len(h.places) > 0
			h.mu.Unlock()
		}
		for range 8 {
			group.Go(func() {
				if n, err := order(t, h, "worlds"); err != nil || n != "1" {
					t.Errorf("%s worlds, %v", n, err)
				}
			})
		}
		close(begin)
		group.Wait()
		must(t, h.Close())
	}
}
