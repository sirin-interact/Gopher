package pluginhost

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/pluginhost/ring"
	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/plugapi"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/clock"
)

func (j *jvm) healthy() {
	j.t.Helper()
	if got := j.ask("get 100"); got != "4950" || j.Err() != nil {
		j.t.Fatalf("the channel is damaged: %s %v", got, j.Err())
	}
}

func TestPluginThreadsAreServedWhileAHandlerRuns(t *testing.T) {
	j := startJVM(t, &core{})
	if got := j.ask("join"); got != "41" {
		t.Fatal("a handler that joins a thread which calls the core:", got)
	}
	if got := j.ask("monitor"); got != "1" {
		t.Fatal("a handler that waits for a monitor of such a thread:", got)
	}
	if got := j.ask("wrongthread"); got != "asynchronous call from plugin thread" {
		t.Fatal(got)
	}
	j.healthy()
}

func TestNestingIsLimited(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	c.host = j.Host
	j.ask("nest on")
	e := &event.BlockBreak{}
	j.Fire(e)
	if c.deepest != MaxDepth {
		t.Fatalf("events were nested %d deep", c.deepest)
	}
	if e.Cancelled || !j.log.contains("too many events inside each other") {
		t.Fatalf("only the innermost event and its handler may fail: %+v %s", e, j.log)
	}
	j.ask("nest off")
	j.healthy()
}

func TestStackOverflowLeavesTheChannelIntact(t *testing.T) {
	for _, c := range []struct {
		stack  string
		rounds int
		flags  []string
	}{{"1048576", 300, nil}, {"16777216", 5, nil}, {"1048576", 20, []string{"-XX:FreqInlineSize=2000"}}} {
		core := &core{}
		j, o := peerOptions(t, core)
		j.boot.Flags = append(append(j.boot.Flags, "-Dpeer.stack="+c.stack), c.flags...)
		j.Host = New(o)
		if err := j.Load(t.Context(), j.boot); err != nil {
			t.Fatal(err)
		}
		for i := range c.rounds {
			_, err := j.API().Complete(0, fmt.Sprint("fill ", i))
			var remote *HostError
			if !errors.As(err, &remote) || !strings.Contains(remote.Message, "StackOverflowError") {
				t.Fatalf("round %d with %s bytes: %v\n%s", i, c.stack, err, j.out)
			}
			j.healthy()
		}
		t.Logf("%d overflows of a stack of %s bytes, %d ops %s", c.rounds, c.stack, core.gets.Load()+core.sets.Load(), c.flags)
		j.stop()
	}
}

func TestInterruptedServerThread(t *testing.T) {
	j := startJVM(t, &core{})
	for range 50 {
		if got := j.ask("interrupted"); got != "true" {
			t.Fatal("the interrupt flag was lost:", got)
		}
		time.Sleep(time.Millisecond)
	}
	j.healthy()
}

func TestLargeMessages(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	for _, size := range []int{0, 1, ring.Fragment - 20, ring.Fragment, ring.Fragment + 1, 1 << 20, 9 << 20} {
		for _, channel := range []string{"main", "async"} {
			j.ask("payload %d %s", size, channel)
			var got []byte
			j.idle(10*time.Second, func() bool {
				got = c.takePayload()
				return got != nil
			})
			for i, b := range got {
				if b != byte(i*31>>3) {
					t.Fatalf("%s: byte %d of %d is wrong", channel, i, size)
				}
			}
			if len(got) != size {
				t.Fatalf("%s: %d bytes arrived, not %d", channel, len(got), size)
			}
		}
	}
	data := make([]byte, 5<<20)
	for i := range data {
		data[i] = byte(i >> 7)
	}
	if err := j.API().Boot(data, "x", "big"); err != nil {
		t.Fatal(err)
	}
	hash := int32(1)
	for _, b := range data {
		hash = 31*hash + int32(int8(b))
	}
	if want := fmt.Sprintf("booted big with %d bytes, %d", len(data), hash); !j.eventually(want) {
		t.Fatal(want)
	}
}

func (j *jvm) eventually(output string) bool {
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(time.Millisecond) {
		if j.out.contains(output) || j.log.contains(output) {
			return true
		}
	}
	return false
}

func TestRawRecordsFromTheHost(t *testing.T) {
	for _, line := range []string{
		"raw 1 0 999 1 0",          // unknown op
		"raw 77 0 0 0 0",           // unknown kind
		"raw 1 0 110 1 4000000000", // length beyond the ring
		"raw 1 0 110 1 900000",     // length beyond half the ring
		"raw 4 0 0 0 64",           // padding in the middle
		"raw 2 0 0 4242 0",         // answer to another call
	} {
		j := startJVM(t, &core{})
		if strings.Contains(line, "4000000000") {
			line = strings.Replace(line, "4000000000", "-294967296", 1)
		}
		if list, err := j.API().Complete(0, line); !errors.Is(err, ErrLost) {
			t.Errorf("%s: %v %v", line, list, err)
		}
		select {
		case <-j.current.Load().child.Done():
		case <-time.After(10 * time.Second):
			t.Errorf("%s: the JVM still runs", line)
		}
		j.stop()
	}
}

func TestAsyncReadsAreAnsweredCorrectly(t *testing.T) {
	j := startJVM(t, &core{})
	for _, threads := range []int{1, 8, 32} {
		got := strings.Fields(j.ask("async %d 500", threads))
		if got[0] != "0" {
			t.Fatalf("%d threads got %s wrong answers", threads, got[0])
		}
		t.Logf("%2d threads: p50 %s ns, p99 %s ns", threads, got[1], got[2])
	}
}

func TestOneWayMessagesKeepTheirOrder(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	const threads, each = 8, 100_000
	start := time.Now()
	j.ask("flood %d %d", threads, each)
	j.idle(30*time.Second, func() bool { return c.received.Load() == threads*each })
	if n := c.disordered.Load(); n != 0 {
		t.Fatalf("%d messages out of order", n)
	}
	t.Logf("%.1f million messages per second", threads*each/time.Since(start).Seconds()/1e6)
	j.healthy()
}

func TestSectionCopiesAreNeverStale(t *testing.T) {
	c := &core{}
	states := map[[3]int32]*[4096]uint16{}
	section := func(x, y, z int32) *[4096]uint16 {
		k := [3]int32{x, y, z}
		if states[k] == nil {
			states[k] = new([4096]uint16)
		}
		return states[k]
	}
	c.onSection = func(x, y, z int32) []byte {
		b := make([]byte, 0, 8192)
		for _, s := range section(x, y, z) {
			b = append(b, byte(s), byte(s>>8))
		}
		return b
	}
	set := func(x, y, z int32, s uint16) uint32 {
		section(x>>4, y>>4, z>>4)[(y&15)<<8|(z&15)<<4|x&15] = s
		return c.host.Touch(0, x>>4, y>>4, z>>4)
	}
	c.onSet = func(p geom.BlockPos, s registry.State) uint32 { return set(p.X, p.Y, p.Z, uint16(s)) }
	next := uint16(0)
	c.locTouch = func(id int32) float64 {
		if next++; next%3 == 0 {
			return float64(section(0, 0, 0)[(id>>4)<<4|id&15])
		}
		set(id&15, 0, id>>4, next&0xfff)
		return float64(next & 0xfff)
	}
	j := startJVM(t, c)
	c.host = j.Host
	for _, mode := range []string{"write", "both", "write"} {
		got := j.ask("section %s 200000", mode)
		if !strings.HasPrefix(got, "ok ") {
			t.Fatal(mode, got)
		}
		t.Logf("%-5s ns per step, fetches: %s", mode, got)
	}
	for _, v := range [][4]int32{{0, 0, 0, 0}, {1, -5, 19, 1 << 20}, {-1, 7, -4, -9}} {
		if got := j.ask("slot %d %d %d %d", v[0], v[1], v[2], v[3]); got != fmt.Sprint(ring.SectionSlot(v[0], v[1], v[2], v[3])) {
			t.Fatalf("%v: slot %s in Java, %d in Go", v, got, ring.SectionSlot(v[0], v[1], v[2], v[3]))
		}
	}
}

func TestHangingHandlerIsReportedAndEnded(t *testing.T) {
	j := startJVM(t, &core{}, func(o *Options) {
		o.HangWarn, o.HangRepeat, o.HangKill = 200*time.Millisecond, time.Second, 3*time.Second
	})
	j.Fire(&event.PlayerCommandPreprocess{Line: "loads the classes"})
	if err := j.Enable(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	e := &event.PlayerCommandPreprocess{Line: "hang sleep"}
	seen := make(chan string)
	go func() {
		where := ""
		for end := time.Now().Add(10 * time.Second); where == "" && time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
			if h := j.Health(); h.Baton && h.For > 100*time.Millisecond {
				where = h.Where
			}
		}
		seen <- where
	}()
	start := time.Now()
	j.Fire(e)
	took := time.Since(start)
	if where := <-seen; where != "Beta in PlayerCommandPreprocess" {
		t.Fatalf("%q", where)
	}
	if !e.Cancelled || took < 2900*time.Millisecond || took > 15*time.Second || !errors.Is(j.Err(), ErrLost) {
		t.Fatal(e.Cancelled, took, j.Err())
	}
	if !j.eventually("a plugin blocks the server") || !j.eventually("thread dump") || !j.eventually("gopher.peer.Peer.hang") || !j.eventually("no progress") {
		t.Fatal(j.log, j.out)
	}
}

func TestSlowCoreIsNotAHang(t *testing.T) {
	c := &core{locTouch: func(int32) float64 {
		time.Sleep(700 * time.Millisecond)
		return 1
	}}
	j := startJVM(t, c, func(o *Options) {
		o.HangWarn, o.HangRepeat, o.HangKill = 200*time.Millisecond, 200*time.Millisecond, 300*time.Millisecond
	})
	if err := j.Enable(t.Context(), true); err != nil {
		t.Fatal(err)
	}
	c.onSection = func(int32, int32, int32) []byte { return make([]byte, 8192) }
	if got := j.ask("section both 1"); !strings.HasPrefix(got, "stale") || j.Err() != nil || j.log.String() != "" {
		t.Fatal(got, j.Err(), j.log)
	}
}

func TestKilledJVM(t *testing.T) {
	for _, how := range []string{"sleep", "spin", "halt"} {
		t.Run(how, func(t *testing.T) {
			j := startJVM(t, &core{})
			j.want(uint16(event.KindPlayerCommandPreprocess))
			killed := time.Now()
			if how != "halt" {
				killed = killed.Add(150 * time.Millisecond)
				time.AfterFunc(time.Until(killed), func() { j.current.Load().child.Kill() })
			}
			e := &event.PlayerCommandPreprocess{Line: "hang " + how}
			if how == "halt" {
				if _, err := j.API().Command(0, "halt"); !errors.Is(err, ErrLost) {
					t.Fatal(err)
				}
				if !j.eventually("exit code 3") {
					t.Fatal(j.log)
				}
			}
			j.Fire(e)
			if took := time.Since(killed); !e.Cancelled || took > 5*time.Second {
				t.Fatal(e.Cancelled, took)
			} else {
				t.Log("noticed after", took.Round(100*time.Microsecond))
			}
			if !j.Wants(event.KindPlayerCommandPreprocess) || j.Health().Running {
				t.Fatal("a lost host must keep its subscriptions")
			}
			if err := j.FireAsync(t.Context(), &event.AsyncChat{}); !errors.Is(err, ErrLost) {
				t.Fatal(err)
			}
			if err := j.Load(t.Context(), j.boot); err != nil {
				t.Fatal("restart:", err)
			}
			j.healthy()
			if h := j.Health(); !h.Running || h.Restarts != 1 {
				t.Fatalf("%+v", h)
			}
		})
	}
}

// TestKillAtRandomMoments ends the JVM while both channels are busy. Nothing may hang, and a new host must work.
func TestKillAtRandomMoments(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	c.host = j.Host
	r := rand.New(rand.NewPCG(7, uint64(time.Now().UnixNano())))
	for round := range 6 {
		j.ask("ops 3")
		j.ask("torture 8")
		for range 100 {
			j.Fire(&event.BlockBreak{})
		}
		after := time.Duration(r.IntN(100_000)) * time.Microsecond
		time.AfterFunc(after, func() { j.current.Load().child.Kill() })
		async := make(chan struct{})
		go func() {
			defer close(async)
			for j.FireAsync(context.Background(), &event.AsyncTabComplete{Line: "x"}) == nil {
			}
		}()
		events := 0
		for start := time.Now(); ; events++ {
			e := &event.BlockBreak{}
			if j.Fire(e); e.Cancelled {
				break
			}
			if time.Since(start) > 10*time.Second {
				t.Fatal("the kill went unnoticed")
			}
		}
		<-async
		t.Logf("round %d: killed after %v and %d events: %v", round, after, events, j.Err())
		for i := range c.next {
			c.next[i] = 0
		}
		if err := j.Load(t.Context(), j.boot); err != nil {
			t.Fatal(err)
		}
		j.healthy()
	}
}

func TestPluginThreadsSeeTheKill(t *testing.T) {
	j := startJVM(t, &core{})
	done := make(chan error)
	for range 4 {
		go func() { done <- j.FireAsync(t.Context(), &event.AsyncTabComplete{Line: "wait"}) }()
	}
	time.Sleep(50 * time.Millisecond)
	j.current.Load().child.Kill()
	for range 4 {
		if err := <-done; !errors.Is(err, ErrLost) {
			t.Fatal(err)
		}
	}
}

func TestDisableWithDeadline(t *testing.T) {
	j := startJVM(t, &core{})
	j.ask("stop")
	ctx, cancel := context.WithTimeout(t.Context(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if err := j.Disable(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal(err)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatal(d)
	}
	if j.Health().Running || j.Wants(1) {
		t.Fatal("still running")
	}
}

// TestKillWhileAHandlerRuns ends the host from another goroutine, as a watchdog or a second Ctrl+C does.
func TestKillWhileAHandlerRuns(t *testing.T) {
	j := startJVM(t, &core{})
	time.AfterFunc(100*time.Millisecond, j.Kill)
	e := &event.PlayerCommandPreprocess{Line: "hang spin"}
	j.Fire(e)
	if !e.Cancelled || j.Alive() || !strings.Contains(j.Err().Error(), "killed on request") {
		t.Fatal(e.Cancelled, j.Alive(), j.Err())
	}
	child := j.current.Load().child
	select {
	case <-child.Done():
	case <-time.After(10 * time.Second):
		t.Fatal("the JVM still runs")
	}
	if err := j.Close(t.Context()); err != nil || !j.Alive() || j.Wants(1) {
		t.Fatal(err)
	}
}

func TestCloseWithoutDisabling(t *testing.T) {
	j := startJVM(t, &core{})
	child := j.current.Load().child
	for range 2 {
		if err := j.Close(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if e := child.Exit(); e.Killed || e.Code != 0 || j.out.contains("disabled") || j.log.String() != "" {
		t.Fatal(e, j.out, j.log)
	}
}

func TestStartFailures(t *testing.T) {
	for _, c := range []struct {
		name, want string
		change     func(*Options)
	}{
		{"no java", "no-such-java", func(o *Options) { o.Java = "no-such-java" }},
		{"no class", "ended early: exit code 1", func(o *Options) { o.Main = "gopher.peer.Missing" }},
		{"no answer", "no answer within", func(o *Options) {
			o.StartTimeout = 1500 * time.Millisecond
			o.Main = "gopher.peer.Silent"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			j, o := peerOptions(t, &core{})
			c.change(&o)
			j.Host = New(o)
			start := time.Now()
			if err := j.Load(t.Context(), j.boot); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatal(err)
			}
			if d := time.Since(start); d > 15*time.Second {
				t.Fatal(d)
			}
			if j.Health().Running {
				t.Fatal("running")
			}
		})
	}
}

func TestRunDirectories(t *testing.T) {
	for _, dir := range []string{"한글 폴더 🐹", "عربي", strings.Repeat("deeply nested/", 8)} {
		j, o := peerOptions(t, &core{})
		o.RunDir = filepath.Join(j.boot.Dir, dir)
		stale := filepath.Join(o.RunDir, "123")
		if err := os.MkdirAll(stale, 0o700); err != nil {
			t.Fatal(err)
		}
		j.Host = New(o)
		if err := j.Load(t.Context(), j.boot); err != nil {
			t.Fatal(dir, err)
		}
		if _, err := os.Stat(stale); !os.IsNotExist(err) {
			t.Error("a stale directory was left:", err)
		}
		j.healthy()
		j.stop()
	}
}

func TestTCPDoorbell(t *testing.T) {
	t.Setenv("TMP", filepath.Join(t.TempDir(), strings.Repeat("x", 100)))
	t.Setenv("TMPDIR", os.Getenv("TMP"))
	if err := os.MkdirAll(os.Getenv("TMP"), 0o700); err != nil {
		t.Fatal(err)
	}
	l, address, err := listenDoor(filepath.Join(os.Getenv("TMP"), "run"))
	if err != nil {
		t.Fatal(err)
	}
	l.Close()
	if !strings.HasPrefix(address, "tcp:") {
		t.Fatal(address)
	}
	j, o := peerOptions(t, &core{})
	o.RunDir = filepath.Join(j.boot.Dir, strings.Repeat("y", 100))
	j.Host = New(o)
	if err := j.Load(t.Context(), j.boot); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(j.stop)
	j.healthy()
	time.Sleep(5 * time.Millisecond)
	j.healthy()
}

func TestFireDoesNotAllocate(t *testing.T) {
	c := &core{}
	j := startJVM(t, c)
	j.ask("ops 5")
	with := &event.BlockBreak{}
	without := &event.PlayerMove{}
	for range 2000 {
		j.Fire(with)
	}
	if n := testing.AllocsPerRun(2000, func() {
		j.Prewake()
		j.Fire(with)
		j.Fire(without)
		j.Heartbeat(1)
		j.Touch(0, 1, 2, 3)
		j.Wants(5)
	}); n != 0 {
		t.Fatalf("%v allocations", n)
	}
}

// TestTorture mixes everything both sides can do. GOPHER_TORTURE sets how long, a few seconds by default.
func TestTorture(t *testing.T) {
	limit := 3 * time.Second
	if v := os.Getenv("GOPHER_TORTURE"); v != "" {
		d, err := time.ParseDuration(v)
		if err != nil {
			t.Fatal(err)
		}
		limit = d
	}
	c := &core{}
	j := startJVM(t, c)
	c.host = j.Host
	j.ask("ops 3")
	j.ask("torture 32")
	stop := make(chan struct{})
	asyncErrors := make(chan error, 4)
	for range 4 {
		go func() {
			for {
				select {
				case <-stop:
					asyncErrors <- nil
					return
				default:
				}
				e := &event.AsyncTabComplete{Line: "x", List: []string{"a", "b"}}
				if err := j.FireAsync(context.Background(), e); err != nil || !e.Cancelled || len(e.List) != 2 {
					asyncErrors <- fmt.Errorf("%v %+v", err, e)
					return
				}
			}
		}()
	}
	r := rand.New(rand.NewPCG(5, 6))
	events, start := 0, time.Now()
	for time.Since(start) < limit {
		j.Prewake()
		j.Heartbeat(uint64(events))
		for range r.IntN(40) {
			switch r.IntN(4) {
			case 0:
				for t := clock.Now(); clock.Now()-t < time.Duration(r.IntN(300))*time.Microsecond; {
				}
			default:
				e := &event.BlockBreak{XP: int32(events)}
				if j.Fire(e); e.Cancelled || e.XP != int32(events) {
					t.Fatalf("%+v %v", e, j.Err())
				}
				events++
			}
		}
		if r.IntN(500) == 0 {
			j.ask("notes")
		}
		j.loop.Serve()
		if r.IntN(3) == 0 {
			time.Sleep(time.Duration(r.IntN(2000)) * time.Microsecond)
		}
	}
	close(stop)
	for range 4 {
		var err error
		j.idle(10*time.Second, func() bool {
			select {
			case err = <-asyncErrors:
				return true
			default:
				return false
			}
		})
		if err != nil {
			t.Error(err)
		}
	}
	if n := c.disordered.Load(); n != 0 || j.Err() != nil {
		t.Fatalf("%d messages out of order, %v", n, j.Err())
	}
	t.Logf("%v: %d events, %d reads, %d messages", time.Since(start).Round(time.Second), events, c.gets.Load(), c.received.Load())
}

// TestGoroutinesEnd restarts a host several times and compares goroutines and open sessions.
func TestGoroutinesEnd(t *testing.T) {
	before := runtime.NumGoroutine()
	c := &core{}
	j, o := peerOptions(t, c)
	j.Host = New(o)
	for range 3 {
		if err := j.Load(t.Context(), j.boot); err != nil {
			t.Fatal(err)
		}
		j.healthy()
		if err := j.Disable(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	j.stop()
	for end := time.Now().Add(5 * time.Second); runtime.NumGoroutine() > before; time.Sleep(time.Millisecond) {
		if time.Now().After(end) {
			buf := make([]byte, 1<<16)
			t.Fatalf("%d goroutines, %d before\n%s", runtime.NumGoroutine(), before, buf[:runtime.Stack(buf, true)])
		}
	}
}

var _ plugapi.Core = (*core)(nil)
