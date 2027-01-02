package session

import (
	"context"
	"encoding/base64"
	"fmt"
	"hash/fnv"
	"math"
	"math/rand/v2"
	"net/netip"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/port/fake"
	"github.com/sirin-interact/gopher/internal/app/publish"
	"github.com/sirin-interact/gopher/internal/app/publish/publishtest"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/signed"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/buf"
	"github.com/sirin-interact/gopher/internal/platform/clock"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
	"github.com/sirin-interact/gopher/internal/platform/spin"
	"github.com/sirin-interact/gopher/internal/platform/work"
)

// strictTimes asserts wall-clock budgets. They only hold on a machine that does nothing else.
var strictTimes = os.Getenv("GOPHER_PERF") != ""

var wireEnums = map[string]string{
	"ServerboundPlayerActionPacket$Action":     "START_DESTROY_BLOCK CHANGE_DESTROY_DIRECTION ABORT_DESTROY_BLOCK STOP_DESTROY_BLOCK DROP_ALL_ITEMS DROP_ITEM RELEASE_USE_ITEM CANCEL_USE_ITEM SWAP_ITEM_WITH_OFFHAND STAB",
	"ServerboundPlayerCommandPacket$Action":    "STOP_SLEEPING START_SPRINTING STOP_SPRINTING START_RIDING_JUMP STOP_RIDING_JUMP OPEN_INVENTORY START_FALL_FLYING",
	"ServerboundClientCommandPacket$Action":    "PERFORM_RESPAWN REQUEST_STATS REQUEST_GAMERULE_VALUES",
	"ServerboundResourcePackPacket$Action":     "SUCCESSFULLY_LOADED DECLINED FAILED_DOWNLOAD ACCEPTED DOWNLOADED INVALID_URL FAILED_RELOAD DISCARDED",
	"ClientboundPlayerInfoUpdatePacket$Action": "ADD_PLAYER INITIALIZE_CHAT UPDATE_GAME_MODE UPDATE_LISTED UPDATE_LATENCY UPDATE_DISPLAY_NAME UPDATE_LIST_ORDER UPDATE_HAT",
	"ClientboundBossEventPacket$OperationType": "ADD REMOVE UPDATE_PROGRESS UPDATE_NAME UPDATE_STYLE UPDATE_PROPERTIES",
	"ClientboundAnimatePacket":                 "WAKE_UP CRITICAL_HIT MAGIC_CRITICAL_HIT",
	"SoundSource":                              "MASTER MUSIC RECORDS WEATHER BLOCKS HOSTILE NEUTRAL PLAYERS AMBIENT VOICE UI",
	"EquipmentSlot":                            "MAINHAND OFFHAND FEET LEGS CHEST HEAD BODY SADDLE",
	"BossEvent$BossBarColor":                   "PINK BLUE RED GREEN YELLOW PURPLE WHITE",
	"BossEvent$BossBarOverlay":                 "PROGRESS NOTCHED_6 NOTCHED_10 NOTCHED_12 NOTCHED_20",
	"ObjectiveCriteria$RenderType":             "INTEGER HEARTS",
}

// realCodec is the codec of 26.4.1 with enough data for movement and chunks.
func realCodec(tb testing.TB) (*codec.Codec, *registry.Data) {
	tb.Helper()
	d := testData()
	d.StateBits, d.BiomeBits = 16, 7
	d.Enums = map[string][]string{}
	for name, constants := range wireEnums {
		d.Enums[name] = strings.Fields(constants)
	}
	names := map[string][]string{}
	for layout := range codec.Layouts(779) {
		kind, name, _ := strings.Cut(layout, "/")
		if kind == "packet" {
			flow, packet, _ := strings.Cut(strings.TrimPrefix(name, "play/"), "/")
			names["play."+flow] = append(names["play."+flow], packet)
			continue
		}
		names[kind] = append(names[kind], name)
	}
	for _, list := range names {
		slices.Sort(list)
	}
	d.Enums["EntityDataSerializer"] = names["serializer"]
	d.Entities[playerType].Fields = []registry.MetaField{{Index: 1, Serializer: registry.ID(slices.Index(names["serializer"], "int")), Default: []byte{0}}}
	reg := func(name key.Key, entries []string) {
		r := &registry.Registry{Name: name, ByKey: map[key.Key]registry.ID{}}
		for i, e := range entries {
			r.Keys = append(r.Keys, key.MC(e))
			r.ByKey[key.MC(e)] = registry.ID(i)
		}
		d.Reg[name] = r
	}
	d.Reg = map[key.Key]*registry.Registry{}
	reg("minecraft:data_component_type", names["component"])
	reg("minecraft:particle_type", names["particle"])
	reg("minecraft:entity_type", []string{"player", "cow"})
	reg("minecraft:dimension_type", []string{"overworld"})
	reg("minecraft:chat_type", []string{"chat"})
	c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: d, Packets: names})
	if err != nil {
		tb.Fatal(err)
	}
	return c, d
}

// wire counts what a connection would send.
type wire struct {
	id     uint32
	mu     sync.Mutex
	tick   []byte
	total  int64
	reason *text.Text
}

func (l *wire) ID() uint32 { return l.id }
func (l *wire) Remote() netip.AddrPort {
	return netip.AddrPortFrom(netip.AddrFrom4([4]byte{127, 0, 0, 1}), uint16(l.id))
}
func (l *wire) Queue(f *buf.Frame)                        { l.QueueOwn(f.B) }
func (l *wire) QueueChat(f *buf.Frame, _ *signed.Message) { l.QueueOwn(f.B) }
func (l *wire) Inject(b []byte)                           { l.QueueOwn(b) }
func (l *wire) Pending() int                              { return 0 }
func (l *wire) QueueOwn(b []byte) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.tick = append(l.tick, b...)
}
func (l *wire) Close(reason text.Text) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.reason = &reason
}

type wires struct{}

func (wires) Serve(context.Context, port.Door) error { return nil }
func (wires) Dispatch()                              {}

func (wires) Flush(_ int, links []port.Link) {
	for _, l := range links {
		l := l.(*wire)
		l.mu.Lock()
		l.total += int64(len(l.tick))
		l.tick = l.tick[:0]
		l.mu.Unlock()
	}
}

type stopwatch struct{ run func() }

func (stopwatch) Name() string     { return "stopwatch" }
func (s stopwatch) Run(*tick.Tick) { s.run() }

// walker is a client that walks around at walking speed.
type walker struct {
	player  *Player
	link    *wire
	pos     geom.Vec3
	heading float64
	rand    *rand.Rand
	ready   bool
}

const (
	side     = 96
	walkStep = 4.317 / ticksPerSecond
)

func (w *walker) tick() {
	if !w.ready {
		w.ready = true
		w.player.Push(in.TeleportDone{ID: 1, Pos: w.pos})
		w.player.Push(in.Loaded{})
	}
	if w.rand.IntN(20) == 0 {
		w.heading += w.rand.Float64()*2 - 1
	}
	to := geom.Vec3{X: w.pos.X + math.Cos(w.heading)*walkStep, Y: w.pos.Y, Z: w.pos.Z + math.Sin(w.heading)*walkStep}
	if to.X < 0 || to.Z < 0 || to.X >= side || to.Z >= side {
		w.heading += math.Pi / 2
	} else {
		w.pos = to
		w.player.Push(in.Move{Pos: to, Rot: geom.Rot{Yaw: float32(w.heading * 180 / math.Pi)}, HasPos: true, HasRot: true, OnGround: true})
	}
	w.player.Push(in.BatchDone{ChunksPerTick: 64})
	w.player.Push(in.TickEnd{})
}

// sink takes frames like a connection without encryption, but keeps nothing.
type sink struct {
	wire
	space []byte
	bytes int
}

func (l *sink) Queue(f *buf.Frame) { l.QueueOwn(f.B) }
func (l *sink) QueueOwn(b []byte) {
	l.space = append(l.space[:0], b...)
	l.bytes += len(b)
}

type sinks struct{ wires }

func (sinks) Flush(int, []port.Link) {}

type batches []tick.Batch

func (b *batches) AddPublish(x tick.Batch) { *b = append(*b, x) }

// BenchmarkPlayerList is what the list of a full server costs the tick goroutine. In every tick some players answer a keep-alive.
// The codec and the compression are the real ones, and everybody has a skin.
func BenchmarkPlayerList(b *testing.B) {
	for _, players := range []int{20, 1000, 10_000} {
		c, data := realCodec(b)
		framer, err := frame.NewFramer(1, 1, 256, buf.Get)
		if err != nil {
			b.Fatal(err)
		}
		log, space := &testLog{}, make([]byte, 1<<20)
		pub := publish.New(publish.Options{Data: data, Codec: c, Framer: framer, Network: sinks{}, Log: log})
		var publishing batches
		pub.Attach(&publishing)
		var now time.Duration
		s := New(Options{Publisher: pub, Data: data, Now: func() time.Duration { return now }, Log: log})
		random := rand.New(rand.NewPCG(1, 2))
		skin := make([]byte, 850)
		for i := range players {
			p := &Player{s: s, profile: profile(fmt.Sprint("Bot", i))}
			for i := range skin {
				skin[i] = byte(random.Uint32())
			}
			p.profile.ID = [16]byte(skin)
			p.profile.Properties = []out.Property{{Name: "textures", Value: base64.StdEncoding.EncodeToString(skin)}}
			p.tab.ready = true
			p.body = &entity.Entity{ID: entity.ID(i + 1)}
			p.viewer = pub.Add(&sink{wire: wire{id: uint32(i)}, space: space}, p.body, 10)
			p.viewer.SetListed()
			s.players, s.byID[p.profile.ID] = append(s.players, p), p
			s.enlist(p)
		}
		step := func() {
			s.now++
			now += tick.Period
			for range (players + 299) / 300 {
				s.players[random.IntN(players)].measure(now.Milliseconds() - random.Int64N(100))
			}
		}
		// again lets somebody come back, who gets the whole list then
		again := func(i int) {
			p := s.players[i]
			s.players = append(slices.Delete(s.players, i, i+1), p)
			s.delist(p)
			s.enlist(p)
			p.sendList(0)
		}
		b.Run(fmt.Sprintf("join/%d", players), func(b *testing.B) {
			again(players - 1)
			b.ReportAllocs()
			for b.Loop() {
				step()
				again(players - 1)
			}
		})
		b.Run(fmt.Sprintf("leave-and-join/%d", players), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				step()
				again(random.IntN(players))
			}
		})
		pings := func(b *testing.B) {
			var longest, all time.Duration
			b.ReportAllocs()
			for b.Loop() {
				worst := time.Duration(0)
				for range latencyEvery {
					step()
					begun := time.Now()
					s.sendPings()
					took := time.Since(begun)
					worst, all = max(worst, took), all+took
					for _, x := range publishing { // on the workers
						for i := range x.Items(&tick.Tick{Number: s.now}) {
							x.Run(nil, 0, i)
						}
					}
				}
				longest += worst
			}
			b.ReportMetric(float64(longest.Microseconds())/float64(b.N), "us/longest-tick")
			b.ReportMetric(float64(all.Microseconds())/float64(b.N), "us/round")
		}
		b.Run(fmt.Sprintf("pings/%d", players), pings)
		for _, p := range s.players[1:] {
			p.viewer.Hide(s.players[0].profile.ID)
		}
		b.Run(fmt.Sprintf("pings-one-hidden/%d", players), pings)
		if len(log.lines) != 0 {
			b.Fatalf("%v", log.lines)
		}
	}
}

// TestCrowd has everybody walk in 96x96 blocks, from the inbox to the bytes of the connection.
func TestCrowd(t *testing.T) {
	players, length := 1000, 3*time.Second
	switch {
	case raceEnabled:
		players, length = 60, 2*time.Second
	case strictTimes:
		length = 20 * time.Second
	}
	const workers = 6
	c, data := realCodec(t)
	framer, err := frame.NewFramer(workers, 1, 256, buf.Get)
	if err != nil {
		t.Fatal(err)
	}
	side0, err := frame.NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	pool := work.NewPool(workers)
	defer pool.Close()
	arena, err := offheap.New[world.Class, world.Ref](512<<20, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer arena.Close()
	log := &testLog{}
	var service *Service
	engine := tick.New(tick.Options{Clock: tick.Clock{Now: clock.Now, Pause: func() { spin.Pause(4) }}, Pool: pool, Plugins: &fake.Plugins{}, Slots: arena,
		Online: func() int { return service.Online() }, Log: log})
	pub := publish.New(publish.Options{Data: data, Codec: c, Framer: framer, Network: wires{}, Looks: looks{}, Chunks: &tickets{open: map[uint32]bool{}}, Workers: workers, Log: log})
	g := &game{level: crowdLevel(t, data, arena), spot: crowdSpot}
	engine.AddLevel(g.level)
	service = New(Options{Loop: engine, Now: clock.Now, Data: data, Publisher: pub, Store: &fake.Players{}, Game: g, Worlds: worlds{}, Commands: &commands{},
		Encode: func(m out.Message) ([]byte, error) {
			packet, err := c.Append(nil, m)
			if err != nil {
				return nil, err
			}
			return side0.Append(nil, packet, 256)
		},
		Plain: plainText, Log: log, Settings: Settings{Max: players, View: 10, Simulation: 10}})
	var begin time.Duration
	var times []time.Duration
	engine.AddInput(stopwatch{func() { begin = clock.Now() }})
	service.Attach(engine)
	pub.Attach(engine)
	engine.AddEnd(stopwatch{func() { times = append(times, clock.Now()-begin) }})
	service.Accept(true)
	ctx, stop := context.WithCancel(context.Background())
	ended := make(chan struct{})
	go func() { defer close(ended); engine.Run(ctx) }()

	walkers := make([]*walker, players)
	started := clock.Now()
	var joining sync.WaitGroup
	for i := range walkers {
		joining.Go(func() {
			w := &walker{link: &wire{id: uint32(i + 1)}, pos: crowdSpot(profile(fmt.Sprint("Bot", i))), rand: rand.New(rand.NewPCG(1, uint64(i)))}
			w.heading = w.rand.Float64() * 2 * math.Pi
			a := port.LoginAttempt{Profile: profile(fmt.Sprint("Bot", i)), Remote: w.link.Remote()}
			if v, err := service.Admit(ctx, a); err != nil || !v.OK {
				t.Errorf("bot %d was not admitted: %v %v", i, plainText(v.Reason), err)
				return
			}
			inbox, err := service.Join(ctx, w.link, port.Player{Profile: a.Profile, Settings: in.Settings{ViewDistance: 10}})
			if err != nil {
				t.Errorf("bot %d could not join: %v", i, err)
				return
			}
			w.player = inbox.(*Player)
			walkers[i] = w
		})
	}
	joining.Wait()
	if t.Failed() {
		stop()
		<-ended
		return
	}
	t.Logf("%d players joined within %v", players, clock.Now()-started)

	const drivers = 4
	var walking sync.WaitGroup
	var over atomic.Bool
	for d := range drivers {
		walking.Go(func() {
			for next := time.Now(); !over.Load(); {
				for i := d; i < len(walkers); i += drivers {
					walkers[i].tick()
				}
				next = next.Add(tick.Period)
				time.Sleep(time.Until(next))
			}
		})
	}
	time.Sleep(time.Second)
	ask := func(f func()) {
		t.Helper()
		if err := engine.Ask(ctx, f); err != nil {
			t.Fatal(err)
		}
	}
	sum := func() (total int64) {
		for _, w := range walkers {
			total += w.link.total
		}
		return total
	}
	var before, after int64
	ask(func() { times = times[:0]; before = sum() })
	time.Sleep(length)
	var measured []time.Duration
	var moves int
	ask(func() {
		after, measured, moves = sum(), slices.Clone(times), int(g.moved.Load())
		everybody := walkers[0].player.Viewer()
		for _, w := range walkers[1:] {
			if w.player.Gone() || !everybody.Sees(w.player.Body()) {
				t.Errorf("%s is not there: %q", w.player.Login(), log.lines[len(log.lines)-1])
				break
			}
		}
	})
	perSecond := float64(after-before) / float64(players*len(measured)) * ticksPerSecond
	slices.Sort(measured)
	p50, p99 := measured[len(measured)/2], measured[len(measured)*99/100]
	t.Logf("%d ticks: p50 %v, p99 %v, most %v; %.1f KB/s per player, %d moves; %d goroutines", len(measured), p50, p99, measured[len(measured)-1], perSecond/1000, moves, runtime.NumGoroutine())
	if perSecond > 200*float64(players) {
		t.Errorf("%.0f bytes per second and player", perSecond)
	}
	if strictTimes && p99 > 40*time.Millisecond {
		t.Errorf("p99 of a tick is %v", p99)
	}
	over.Store(true)
	walking.Wait()
	for i, w := range walkers {
		if i%2 == 0 {
			w.player.Closed(nil)
		}
	}
	ask(func() {})
	ask(func() { service.Disconnect(text.Plain("bye")) })
	ask(func() {
		if n := len(g.level.Ents.(*publishtest.Store).Entities) + service.Online(); n != 0 {
			t.Errorf("%d players are left", n)
		}
	})
	stop()
	<-ended
	if line := log.find("could not be sent"); line != "" {
		t.Error(line)
	}
}

// crowdSpot spreads the crowd over the area.
func crowdSpot(p port.Profile) geom.Vec3 {
	h := fnv.New64()
	h.Write(p.ID[:])
	n := h.Sum64()
	return geom.Vec3{X: float64(n%(side*16)) / 16, Y: 64, Z: float64(n>>32%(side*16)) / 16}
}

func crowdLevel(t testing.TB, data *registry.Data, slots world.Slots) *tick.Level {
	t.Helper()
	states, err := world.NewStates(data)
	if err != nil {
		t.Fatal(err)
	}
	d := &world.Dimension{Key: "minecraft:overworld", Sections: 24}
	if err := d.Bind(slots, states); err != nil {
		t.Fatal(err)
	}
	w := world.New(d)
	for x := int32(-11); x <= 17; x++ {
		for z := int32(-11); z <= 17; z++ {
			col := d.NewColumn(geom.ChunkPos{X: x, Z: z})
			if err := w.Add(col); err != nil {
				t.Fatal(err)
			}
			col.Relit()
		}
	}
	return &tick.Level{Dim: d, Blocks: w, Ents: publishtest.NewStore()}
}
