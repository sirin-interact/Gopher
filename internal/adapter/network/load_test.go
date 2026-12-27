package network

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// clientsVariable makes the test binary a process full of clients.
const clientsVariable = "GOPHER_TEST_CLIENTS"

type crowd struct {
	Addr          string
	Clients       int
	Online        bool
	Ticks, Frames int
}

type report struct {
	Errors   []string
	P50, P99 float64 // milliseconds from the start of the tick to the last frame
}

func TestMain(m *testing.M) {
	order := os.Getenv(clientsVariable)
	if order == "" {
		flag.Parse()
		flag.Set("test.v", "true")
		m.Run()
		os.Exit(1)
	}
	var c crowd
	if err := json.Unmarshal([]byte(order), &c); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	json.NewEncoder(os.Stdout).Encode(c.run())
}

func (c crowd) run() report {
	var wg sync.WaitGroup
	var r report
	var mu sync.Mutex
	var all []float64
	dialing := make(chan struct{}, 32)
	for range c.Clients {
		wg.Go(func() {
			delays, err := c.follow(dialing)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && len(r.Errors) < 5 {
				r.Errors = append(r.Errors, err.Error())
			}
			all = append(all, delays...)
		})
	}
	wg.Wait()
	r.P50, r.P99 = percentile(all, 50), percentile(all, 99)
	return r
}

func percentile(v []float64, p int) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[min(len(v)-1, len(v)*p/100)]
}

// follow joins and checks every frame of every tick.
func (c crowd) follow(dialing chan struct{}) ([]float64, error) {
	dialing <- struct{}{}
	p, err := dial(c.Addr)
	if err == nil {
		defer p.conn.Close()
		err = p.join("Steve", c.Online)
	}
	<-dialing
	if err != nil {
		return nil, fmt.Errorf("join: %w", err)
	}
	delays := make([]float64, 0, c.Ticks)
	for tick := range c.Ticks {
		var begin int64
		for number := range c.Frames {
			r, err := p.expect(gotPayload)
			if err != nil {
				return nil, fmt.Errorf("tick %d: %w", tick, err)
			}
			if gotTick, gotNumber := int(r.I32()), int(r.I32()); gotTick != tick || gotNumber != number {
				return nil, fmt.Errorf("got frame %d of tick %d, want %d of %d", gotNumber, gotTick, number, tick)
			}
			begin = r.I64()
			if padding := r.Rest(); bytes.Count(padding, []byte{0}) != len(padding) {
				return nil, fmt.Errorf("frame %d of tick %d is damaged", number, tick)
			}
		}
		delays = append(delays, float64(time.Now().UnixNano()-begin)/1e6)
	}
	if _, err := p.expect(gotDisconnect); err != nil {
		return nil, err
	}
	return delays, nil
}

// TestThousandPlayers sends 49 frames of 240 bytes to each of 1,000 players in every tick, from as many workers as the server uses.
func TestManyTicksEncrypted(t *testing.T) {
	for range 4 {
		testCrowd(t, crowd{Clients: 1000, Ticks: 400, Frames: 49, Online: true})
	}
}

func TestThousandPlayers(t *testing.T) {
	c := crowd{Clients: 1000, Ticks: 40, Frames: 49}
	if long {
		c.Ticks = 400
	}
	if raceEnabled {
		c.Clients, c.Ticks, c.Frames = 200, 10, 5
	}
	for name, online := range map[string]bool{"plain": false, "encrypted": true} {
		t.Run(name, func(t *testing.T) {
			c.Online = online
			testCrowd(t, c)
		})
	}
}

func testCrowd(t *testing.T, c crowd) {
	const frameSize, perItem = 240, 8
	workers, _ := work.Split(runtime.GOMAXPROCS(0))
	pool := work.NewPool(workers)
	defer pool.Close()
	o := options(t, c.Online)
	o.Workers = workers
	n, d := newNetwork(t, o), newDoor()
	n.beatInterval = time.Hour
	var sends atomic.Int64
	d.join = func(_ context.Context, i *inbox) error {
		l := i.link.(*link)
		l.raw = countedSends{l.raw, &sends}
		return nil
	}
	stop := start(t, n, d)
	c.Addr = n.Addr().String()
	order, _ := json.Marshal(c)
	clients := exec.Command(os.Args[0])
	clients.Env = append(os.Environ(), clientsVariable+"="+string(order))
	var output strings.Builder
	clients.Stdout, clients.Stderr = &output, &output
	if err := clients.Start(); err != nil {
		t.Fatal(err)
	}
	defer clients.Process.Kill()
	links := make([]port.Link, c.Clients)
	for i := range links {
		links[i] = receive(t, d.joined, "player").link
	}

	frames := make([]*buf.Frame, c.Frames)
	var walls []float64
	late := 0
	sends.Store(0)
	cpu := cpuTime()
	for tick := range c.Ticks {
		next := time.Now().Add(50 * time.Millisecond)
		for _, l := range links {
			if l.Pending() > 0 {
				late++
			}
		}
		now := time.Now().UnixNano()
		begin := clock.Now()
		for number := range frames {
			var w wire.Writer
			w.VarInt(gotPayload)
			w.I32(int32(tick))
			w.I32(int32(number))
			w.I64(now)
			w.Raw(make([]byte, frameSize-len(w.B)-3))
			frames[number] = buf.Get(frameSize)
			frames[number].B, _ = n.frames.Append(frames[number].B, w.B, threshold)
		}
		pool.Do((len(links)+perItem-1)/perItem, func(worker, item int) {
			group := links[item*perItem : min(len(links), (item+1)*perItem)]
			for _, l := range group {
				for _, f := range frames {
					l.Queue(f)
				}
			}
			n.Flush(worker, group)
		})
		for _, f := range frames {
			f.Release()
		}
		walls = append(walls, float64(clock.Now()-begin)/1e6)
		time.Sleep(time.Until(next))
	}
	cpu = cpuTime() - cpu
	sent := sends.Load()
	for _, l := range links {
		l.Close(text.Plain("Bye"))
	}
	if err := clients.Wait(); err != nil {
		t.Fatalf("%v\n%s", err, output.String())
	}
	stop()
	var r report
	if err := json.Unmarshal([]byte(output.String()), &r); err != nil {
		t.Fatalf("%v\n%s", err, output.String())
	}
	if len(r.Errors) > 0 {
		t.Errorf("clients report %q", r.Errors)
	}
	t.Logf("%d players, %d workers: phase p50 %.2f p99 %.2f ms, server CPU %.1f ms per tick, delay p50 %.1f p99 %.1f ms, %d of %d sends had to wait",
		c.Clients, workers, percentile(walls, 50), percentile(walls, 99), cpu.Seconds()*1000/float64(c.Ticks), r.P50, r.P99, late, c.Clients*c.Ticks)
	if want := int64(c.Clients * c.Ticks); sent > want || late == 0 && sent != want {
		t.Errorf("%d sends for %d ticks of %d players", sent, c.Ticks, c.Clients)
	}
}

// TestConnectionsLeaveNothing opens connections that end at every point of their life.
func TestConnectionsLeaveNothing(t *testing.T) {
	const warmUp = 1000
	connects := 4000
	if long {
		connects = 100_000
	}
	n, d := newNetwork(t, options(t, false)), newDoor()
	stop := start(t, n, d)
	shared := buf.Get(0)
	shared.B = append(shared.B, payload(n, 0, 1000)...)
	go func() {
		for i := range d.joined {
			i.link.Queue(shared)
			i.link.Inject(shared.B)
			switch i.player.Profile.Name {
			case "Reader":
				n.Flush(0, []port.Link{i.link})
			case "Kicked":
				i.link.Close(text.Plain("Bye"))
			}
		}
	}()
	defer func() {
		stop()
		close(d.joined)
	}()
	addr := n.Addr().String()
	visit := func(number int) error {
		c, err := dial(addr)
		if err != nil {
			return err
		}
		defer c.conn.Close()
		c.conn.(*net.TCPConn).SetLinger(0) // no port stays reserved
		switch number / 4 % 8 {
		case 0:
		case 1:
			c.conn.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF})
			c.read()
		case 2:
			c.handshake(1)
			c.send(0, nil)
			c.read()
		case 3:
			c.handshake(2)
			c.flush()
		default:
			name := [...]string{"Steve", "Alex", "Reader", "Kicked"}[number%4]
			if err := c.join(name, false); err != nil {
				return err
			}
			if number%4 > 1 {
				c.read()
			}
		}
		return nil
	}
	run := func(count int) {
		var next atomic.Int64
		var wg sync.WaitGroup
		for range 16 {
			wg.Go(func() {
				for {
					number := int(next.Add(1)) - 1
					if number >= count {
						return
					}
					if err := visit(number); err != nil && !errors.Is(err, io.EOF) {
						t.Errorf("connection %d: %v", number, err)
						return
					}
				}
			})
		}
		wg.Wait()
	}
	state := func() (goroutines int, heap uint64) {
		quiet := runtime.NumGoroutine()
		for since := time.Now(); time.Since(since) < 100*time.Millisecond; time.Sleep(time.Millisecond) {
			if now := runtime.NumGoroutine(); now < quiet {
				quiet, since = now, time.Now()
			}
		}
		runtime.GC()
		runtime.GC()
		var m runtime.MemStats
		runtime.ReadMemStats(&m)
		return quiet, m.HeapAlloc
	}
	run(warmUp)
	goroutines, heap := state()
	run(connects)
	after, heapAfter := state()
	t.Logf("%d connections: goroutines %d to %d, heap %d to %d KiB", connects, goroutines, after, heap>>10, heapAfter>>10)
	if after > goroutines {
		t.Errorf("%d goroutines are left over", after-goroutines)
	}
	if heapAfter > heap+4<<20 {
		t.Errorf("the heap grew by %d KiB", (heapAfter-heap)>>10)
	}
	if n.logins.Load() != 0 || shared.Refs.Load() != 1 {
		t.Errorf("%d logins and %d references are left over", n.logins.Load(), shared.Refs.Load())
	}
}
