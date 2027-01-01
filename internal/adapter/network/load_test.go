package network

import (
	"bytes"
	"context"
	"crypto/aes"
	"encoding/json"
	"errors"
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

	"github.com/sirin-interact/gopher/internal/adapter/protocol/crypt"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// clientsVariable makes the test binary a process full of clients.
const clientsVariable = "GOPHER_TEST_CLIENTS"

const frameSize = 240

type crowd struct {
	Addr          string
	Clients       int
	Online        bool
	Ticks, Frames int
	Sampled       bool // clients check one frame per tick, because decrypting all of them needs more CPU than the server
}

type report struct {
	Errors     []string
	P50, P99   float64 // milliseconds from the start of the tick to its last byte
	PlannedP99 float64 // includes the time lost when the sender falls behind
	Completed  int
	CPU        float64 // milliseconds per tick
}

func TestMain(m *testing.M) {
	order := os.Getenv(clientsVariable)
	if order == "" {
		os.Exit(m.Run())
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
	var all, planned []float64
	dialing := make(chan struct{}, 32)
	for number := range c.Clients {
		wg.Go(func() {
			delays, err := c.follow(number, dialing)
			mu.Lock()
			defer mu.Unlock()
			if err != nil && len(r.Errors) < 5 {
				r.Errors = append(r.Errors, fmt.Sprintf("client %d: %v", number, err))
			}
			for _, d := range delays {
				all = append(all, d.actual)
				if c.Sampled {
					planned = append(planned, d.planned)
				}
			}
		})
	}
	wg.Wait()
	r.P50, r.P99 = percentile(all, 50), percentile(all, 99)
	r.PlannedP99, r.Completed = percentile(planned, 99), len(all)
	r.CPU = milliseconds(cpuTime()) / float64(c.Ticks)
	return r
}

func milliseconds(d time.Duration) float64 { return d.Seconds() * 1000 }

func percentile(v []float64, p int) float64 {
	if len(v) == 0 {
		return 0
	}
	slices.Sort(v)
	return v[min(len(v)-1, len(v)*p/100)]
}

const loadPeriod = 50 * time.Millisecond

type tickDelay struct{ actual, planned float64 }

// follow joins, checks what arrives and returns the delay of every tick.
func (c crowd) follow(number int, dialing chan struct{}) ([]tickDelay, error) {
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
	next := func(tick int) (int64, error) { return c.readTick(p, tick) }
	if c.Sampled {
		next = c.sampler(p, number)
	}
	delays := make([]tickDelay, c.Ticks)
	var first int64
	for tick := range delays {
		begin, err := next(tick)
		if err != nil {
			return nil, fmt.Errorf("tick %d: %w", tick, err)
		}
		if tick == 0 {
			first = begin
		}
		end := time.Now().UnixNano()
		delays[tick].actual = float64(end-begin) / 1e6
		if c.Sampled {
			delays[tick].planned = float64(end-first-int64(tick)*int64(loadPeriod)) / 1e6
		}
	}
	if c.Sampled {
		_, err = io.Copy(io.Discard, p.conn)
	} else {
		_, err = p.expect(gotDisconnect)
	}
	return delays, err
}

func (c crowd) readTick(p *client, tick int) (begin int64, err error) {
	for number := range c.Frames {
		r, err := p.expect(gotPayload)
		if err != nil {
			return 0, err
		}
		if begin, err = checkFrame(r, tick, number); err != nil {
			return 0, err
		}
	}
	return begin, nil
}

// sampler reads whole ticks and decrypts one frame of each. For that the cipher needs only the 16 bytes in front of it.
func (c crowd) sampler(p *client, client int) func(tick int) (int64, error) {
	const before = aes.BlockSize
	b := make([]byte, before+c.Frames*frameSize)
	return func(tick int) (int64, error) {
		if _, err := io.ReadFull(p.conn, b[before:]); err != nil {
			return 0, err
		}
		number := 1 + (client+tick)%(c.Frames-1)
		piece := b[number*frameSize:][:before+frameSize]
		framed := piece[before:]
		if p.secret != nil {
			decrypt, err := crypt.NewDecrypter(p.secret, piece[:before])
			if err != nil {
				return 0, err
			}
			decrypt.XORKeyStream(framed, framed)
		}
		r := wire.NewReader(framed)
		if size, plain := int(r.VarInt()), r.VarInt(); size != r.Remaining()+1 || plain != 0 || r.VarInt() != gotPayload {
			return 0, fmt.Errorf("frame %d is damaged: %x", number, framed)
		}
		return checkFrame(r, tick, number)
	}
}

func appendFrame(n *Network, dst []byte, tick, number int, begin int64) []byte {
	var w wire.Writer
	w.VarInt(gotPayload)
	w.I32(int32(tick))
	w.I32(int32(number))
	w.I64(begin)
	w.Raw(make([]byte, frameSize-len(w.B)-3))
	framed, err := n.frames.Append(dst, w.B, threshold)
	if err != nil || len(framed) != len(dst)+frameSize {
		panic(fmt.Sprintf("frame of %d bytes, %v", len(framed)-len(dst), err))
	}
	return framed
}

func checkFrame(r *wire.Reader, tick, number int) (begin int64, err error) {
	if gotTick, gotNumber := int(r.I32()), int(r.I32()); gotTick != tick || gotNumber != number {
		return 0, fmt.Errorf("got frame %d of tick %d, want %d of %d", gotNumber, gotTick, number, tick)
	}
	begin = r.I64()
	if padding := r.Rest(); bytes.Count(padding, []byte{0}) != len(padding) {
		return 0, fmt.Errorf("frame %d is damaged: %x", number, padding)
	}
	return begin, nil
}

// TestThousandPlayers sends 49 frames of 240 bytes to each of 1,000 players in every tick, from as many workers as the server uses.
func TestThousandPlayers(t *testing.T) {
	c := crowd{Clients: 1000, Ticks: 10, Frames: 49}
	if perf {
		c.Ticks, c.Sampled = 400, true
	}
	if raceEnabled {
		c.Clients, c.Frames = 200, 5
	}
	for name, online := range map[string]bool{"plain": false, "encrypted": true} {
		t.Run(name, func(t *testing.T) {
			c.Online = online
			testCrowd(t, c)
		})
	}
}

func testCrowd(t *testing.T, c crowd) {
	const perItem = 8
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
	// A timeout can return before the normal Wait. Reap the client process
	// and its output goroutine before the next case starts.
	defer func() {
		if clients.ProcessState == nil {
			_ = clients.Process.Kill()
			_ = clients.Wait()
		}
	}()
	links := make([]port.Link, c.Clients)
	for i := range links {
		links[i] = receive(t, d.joined, "player").link
	}
	behind := func() (count int) {
		for _, l := range links {
			if l.Pending() > 0 {
				count++
			}
		}
		return count
	}

	frames := make([]*buf.Frame, c.Frames)
	var phases []float64
	late := 0
	cpu, next := cpuTime(), time.Now()
	for tick := range c.Ticks {
		if perf {
			late += behind()
		} else {
			eventually(t, "end of the tick before", func() bool { return behind() == 0 })
		}
		begin, now := clock.Now(), time.Now().UnixNano()
		for number := range frames {
			frames[number] = buf.Get(frameSize)
			frames[number].B = appendFrame(n, frames[number].B, tick, number, now)
		}
		pool.Do((len(links)+perItem-1)/perItem, pool.Workers(), func(worker, item int) {
			group := links[item*perItem : min(len(links), (item+1)*perItem)]
			for _, l := range group {
				for _, f := range frames {
					port.QueueShared(l, f)
				}
			}
			n.Flush(worker, group)
		})
		n.Dispatch()
		for _, f := range frames {
			f.Release()
		}
		phases = append(phases, milliseconds(clock.Now()-begin))
		if perf {
			next = next.Add(loadPeriod)
			time.Sleep(time.Until(next))
		}
	}
	eventually(t, "end of the last tick", func() bool { return behind() == 0 })
	cpu = cpuTime() - cpu
	if sent, want := sends.Load(), int64(c.Clients*c.Ticks); sent > want || late == 0 && sent != want {
		t.Errorf("%d sends for %d ticks of %d players", sent, c.Ticks, c.Clients)
	}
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
	if !perf {
		return
	}
	phase := percentile(phases, 99)
	t.Logf("packetcheck p50ms=%.3f p99ms=%.3f plannedP99ms=%.3f phaseP99ms=%.3f late=%d completed=%d", r.P50, r.P99, r.PlannedP99, phase, late, r.Completed)
	if r.Completed != c.Clients*c.Ticks {
		t.Errorf("received %d of %d player ticks", r.Completed, c.Clients*c.Ticks)
	}
	t.Logf("%d workers: phase p50 %.1f p99 %.1f ms, delay p50 %.1f p99 %.1f ms, CPU per tick %.1f ms and %.1f ms for the clients, %d of %d sends had to wait",
		workers, percentile(phases, 50), phase, r.P50, r.P99, milliseconds(cpu)/float64(c.Ticks), r.CPU, late, c.Clients*c.Ticks)
	if phase > 40 || r.P99 > 100 {
		t.Error("over the budget of 40 ms for a phase and 100 ms for the delay")
	}
}

// TestConnectionsLeaveNothing opens connections that end at every point of their life.
func TestConnectionsLeaveNothing(t *testing.T) {
	const warmUp = 1000
	connects := 4000
	if perf {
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
				n.flushNow([]port.Link{i.link})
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
	// A disconnect can be the first timestamp the logger formats. Load the
	// local time zone before measuring. On Windows this can outlast the quiet period.
	time.Now().Zone()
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
	if n.logins.count() != 0 || shared.Refs.Load() != 1 {
		t.Errorf("%d logins and %d references are left over", n.logins.count(), shared.Refs.Load())
	}
}
