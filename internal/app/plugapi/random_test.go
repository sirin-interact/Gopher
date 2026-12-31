package plugapi

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/session"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// monkey calls ops with whatever comes to its mind.
type monkey struct {
	r     *rig
	rand  *rand.Rand
	ids   []int32
	depth int
	ops   []reflect.Method
	last  string
}

func pick[T any](m *monkey, list ...T) T { return list[m.rand.IntN(len(list))] }

func (m *monkey) number() float64 {
	return pick(m, 0, 0.5, 1, -1, 3, 8.5, 20, 100, 1e6, -1e300, math.NaN(), math.Inf(1), math.MaxInt32, -5e9)
}

func (m *monkey) word() string {
	names := []string{"", "CUSTOM", "PLUGIN", "DISCONNECT", "minecraft:pvp", "true", "77", "data", "spawn", "rain", "viewDistance", "forcedChunks", "loadedChunks",
		"generated:3,4", "generated:x", "ops", "players", "addresses", "whitelist", "Steve", "Alex", "DATA_HEAD", "DATA_VARIANT_ID", "DATA_POSE", "Tags", "Item",
		"Pos", "Motion", "UUID", "id", "Age", "help", "/time set 3", "gamemode creative", "a b c", "minecraft:stone", "Health", "CustomName", "Rotation",
		"effect", "swing", "explode", "respawn", "dimension", "minecraft:overworld", "pos", "BlockState", "anvilText", "cooldown:x", "healthScale", "motd",
		"maxPlayers", "idleTimeout", "type", "smelting", "crafting_shaped", "crafting_shapeless", "ingredient", "ingredients", "pattern", "key", "result"}
	for i := range names {
		if m.rand.IntN(40) == 0 {
			return names[i] + strconv.Itoa(i)
		}
	}
	return pick(m, names...)
}

func (m *monkey) tag(deep int) any {
	if deep > 2 {
		return int32(m.rand.IntN(5))
	}
	switch m.rand.IntN(12) {
	case 0:
		return nil
	case 1:
		return int8(m.rand.IntN(3))
	case 2:
		return m.rand.Int32()
	case 3:
		return float32(m.number())
	case 4:
		return m.word()
	case 5:
		return []int32{1, 2, 3}
	case 6:
		return []int32{m.rand.Int32(), 2, 3, 4}
	case 7:
		return []int64{m.rand.Int64(), 5}
	case 8:
		return nbt.NewList(nbt.Float, float32(m.number()), float32(1), float32(2))
	case 9:
		return nbt.NewList(nbt.String, m.word())
	}
	c := nbt.NewCompound()
	for range m.rand.IntN(4) {
		if v := m.tag(deep + 1); v != nil {
			c.Put(m.word(), v)
		}
	}
	return c
}

func (m *monkey) stack() item.Stack {
	if m.rand.IntN(4) == 0 {
		return item.Stack{}
	}
	return item.Stack{Item: registry.ID(1 + m.rand.IntN(len(m.r.data.Items)-1)), Count: pick[int32](m, 1, 2, 64, 99, math.MaxInt32)}
}

func (m *monkey) loc() Loc {
	l := Loc{X: float64(m.rand.IntN(30)), Y: float64(m.rand.IntN(5)), Z: float64(m.rand.IntN(30)), Yaw: 10}
	if m.rand.IntN(5) == 0 {
		l = Loc{W: pick[int32](m, -1, 0, 1, 2), X: m.number(), Y: m.number(), Z: m.number(), Yaw: float32(m.number()), Pitch: float32(m.number())}
	}
	return l
}

func (m *monkey) value(t reflect.Type) reflect.Value {
	var v any
	switch reflect.Zero(t).Interface().(type) {
	case Loc:
		v = m.loc()
	case Border:
		v = Border{X: m.number(), Size: m.number(), Target: m.number(), Millis: m.rand.Int64()}
	case Box:
		v = Box{Min: geom.Vec3{X: m.number()}, Max: geom.Vec3{X: m.number(), Y: m.number(), Z: 50}}
	case geom.Vec3:
		v = geom.Vec3{X: m.number(), Y: m.number(), Z: m.number()}
	case geom.BlockPos:
		v = geom.BlockPos{X: pick[int32](m, 0, 5, 31, 200, math.MinInt32), Y: pick[int32](m, -1, 0, 3, 5000, math.MaxInt32), Z: int32(m.rand.IntN(32))}
	case item.Stack:
		v = m.stack()
	case text.Text:
		v = text.Text{Value: pick[any](m, "hi", nil, nbt.NewCompound().Put("translate", "multiplayer.disconnect.idling"))}
	case [16]byte:
		v = pick(m, idFor("Steve"), idFor("Alex"), [16]byte{9})
	case BlockSet:
		v = BlockSet{X: int32(m.rand.IntN(32)), Y: int32(m.rand.IntN(40) - 20), Z: int32(m.rand.IntN(32)), S: registry.State(m.rand.IntN(len(m.r.data.States) + 1))}
	case AttrMod:
		v = AttrMod{Key: m.word(), Amount: m.number(), Op: uint8(m.rand.IntN(4))}
	default:
		return m.plain(t)
	}
	return reflect.ValueOf(v)
}

func (m *monkey) plain(t reflect.Type) reflect.Value {
	v := reflect.New(t).Elem()
	switch t.Kind() {
	case reflect.Bool:
		v.SetBool(m.rand.IntN(2) == 0)
	case reflect.Int8:
		v.SetInt(int64(m.rand.IntN(5) - 2))
	case reflect.Int16:
		v.SetInt(int64(m.rand.IntN(50) - 3))
	case reflect.Int32, reflect.Int64:
		v.SetInt(int64(pick(m, append(m.ids, -2, -1, 0, 0, 1, 2, 3, 9, 27, 200, math.MaxInt32, math.MinInt32)...)))
	case reflect.Uint8, reflect.Uint16:
		v.SetUint(uint64(m.rand.IntN(70)))
	case reflect.Uint32:
		v.SetUint(uint64(m.rand.Uint32()))
	case reflect.Float32, reflect.Float64:
		v.SetFloat(m.number())
	case reflect.String:
		v.SetString(m.word())
	case reflect.Pointer:
		if m.rand.IntN(3) > 0 {
			v.Set(reflect.New(t.Elem()))
			v.Elem().Set(m.value(t.Elem()))
		}
	case reflect.Slice:
		for range m.rand.IntN(4) {
			v = reflect.Append(v, m.value(t.Elem()))
		}
	case reflect.Interface:
		if x := m.tag(0); x != nil {
			v.Set(reflect.ValueOf(x))
		}
	case reflect.Struct:
		for i := range v.NumField() {
			v.Field(i).Set(m.value(v.Field(i).Type()))
		}
	default:
		panic("no idea for " + t.String())
	}
	return v
}

// choose makes up an op with its arguments.
func (m *monkey) choose() (name string, args []reflect.Value) {
	op := m.ops[m.rand.IntN(len(m.ops))]
	args = make([]reflect.Value, op.Type.NumIn())
	for i := range args {
		args[i] = m.value(op.Type.In(i))
	}
	return op.Name, args
}

// play runs one op. Every event may start more of them.
func (m *monkey) play(core Core) {
	name, args := m.choose()
	f := reflect.ValueOf(core).MethodByName(name)
	outer := m.last
	m.last = fmt.Sprintf("%s%v", name, args)
	results := f.Call(args)
	if v := results[0]; v.Type() == reflect.TypeFor[any]() && !v.IsNil() {
		nbt.EncodeNetwork(nil, v.Interface()) // as the bridge does
	}
	m.last = outer
	if id := results[0]; id.Kind() == reflect.Int32 {
		m.learn(int32(id.Int()))
	}
}

const mostIDs = 60

func (m *monkey) learn(id int32) {
	switch {
	case id <= 0:
	case len(m.ids) < mostIDs:
		m.ids = append(m.ids, id)
	default:
		m.ids[m.rand.IntN(mostIDs)] = id
	}
}

// overhear remembers whom an event is about, so that handlers call ops on that.
func (m *monkey) overhear(e event.Event) {
	v := reflect.ValueOf(e).Elem()
	for i := range v.NumField() {
		switch f := v.Field(i); f.Kind() {
		case reflect.Int32:
			m.learn(int32(f.Int()))
		case reflect.Struct:
			if info, ok := f.Interface().(EntityInfo); ok {
				m.learn(info.ID)
			}
		}
	}
}

// TestEverythingAtRandom lets plugins do anything at any time, also inside of events. Nothing of it may end the server.
func TestEverythingAtRandom(t *testing.T) {
	r := newRig(t)
	seed, rounds := uint64(1), 150
	if s := os.Getenv("GOPHER_SEED"); s != "" {
		seed, _ = strconv.ParseUint(s, 10, 64)
		rounds = 1500
	}
	m := &monkey{r: r, rand: rand.New(rand.NewPCG(seed, 0))}
	face := reflect.TypeFor[Core]()
	for i := range face.NumMethod() {
		m.ops = append(m.ops, face.Method(i))
	}
	for k := event.Kind(1); k <= event.KindWorldSave; k++ {
		switch k {
		case event.KindAsyncChat, event.KindAsyncPlayerPreLogin, event.KindAsyncTabComplete, event.KindServerListPing:
			continue // these come on goroutines of the connections
		}
		r.host.On(k, func(e event.Event) {
			m.overhear(e)
			if m.depth < 5 && m.rand.IntN(3) == 0 {
				m.depth++
				m.play(r.api.Core())
				m.depth--
			}
		})
	}
	defer func() {
		if t.Failed() {
			t.Logf("the last op was %s", m.last)
		}
	}()
	for round := range rounds {
		if round%25 == 0 {
			r.do(func() { r.sessions.Change(func(s *session.Settings) { s.Max, s.Whitelist = 20, false }) })
			for _, name := range []string{"Steve", "Alex"} {
				var there bool
				r.do(func() { there = r.sessions.ByName(name) != nil })
				if !there {
					if who, link, a := r.admit(name); a.OK {
						_, _ = r.sessions.Join(r.Context(), link, who)
					}
				}
			}
		}
		r.do(func() {
			for range 40 {
				func() {
					defer func() {
						if p := recover(); p != nil {
							t.Errorf("round %d of seed %d: %v", round, seed, p)
							panic(p)
						}
					}()
					m.play(r.api.Core())
				}()
			}
		})
	}
	r.do(func() {
		for _, x := range r.api.shelves.byID {
			if x.shown < 0 || r.api.shelves.byContent[x.key] != x {
				t.Errorf("inventory %+v is not listed right", x)
			}
			if x.holder != nobody && !slices.Contains(r.api.shelves.byHolder[x.holder], x) {
				t.Errorf("inventory %+v outlives its holder", x)
			}
		}
	})
}

// classOf reads from the schema which threads may use an op.
func classOf(t *testing.T) map[string]string {
	idl, err := os.ReadFile("../../../bridge/idl/bridge.idl")
	if err != nil {
		t.Fatal(err)
	}
	classes := map[string]string{}
	for _, op := range regexp.MustCompile(`(?m)^op \d+ (\w+)\.(\w+)\(.*\).* (main|sync|free)\b`).FindAllStringSubmatch(string(idl), -1) {
		classes[strings.ToLower(op[1]+op[2])] = op[3]
	}
	return classes
}

// TestPluginThreadsAtRandom lets plugins use every op that is meant for their own threads, while the server runs.
func TestPluginThreadsAtRandom(t *testing.T) {
	r := newRig(t)
	classes, all := classOf(t), map[string][]reflect.Method{}
	face := reflect.TypeFor[Core]()
	for i := range face.NumMethod() {
		m := face.Method(i)
		class := classes[strings.ToLower(m.Name)]
		if class == "" {
			t.Fatalf("%s is not in the schema", m.Name)
		}
		all[class] = append(all[class], m)
	}
	a, b := r.join("Steve"), r.join("Alex")
	core := r.api.Async()
	var threads sync.WaitGroup
	for i, class := range []string{"sync", "sync", "free", "free"} {
		m := &monkey{r: r, rand: rand.New(rand.NewPCG(uint64(i), 7)), ids: []int32{a.id, b.id}, ops: all[class]}
		threads.Go(func() {
			for range 400 {
				name, args := m.choose()
				call := func(core Core) error {
					results := reflect.ValueOf(core).MethodByName(name).Call(args)
					err, _ := results[len(results)-1].Interface().(error)
					return err
				}
				if class == "free" {
					_ = call(core)
					continue
				}
				answer := make(chan error, 1)
				r.engine.Reenter(func() { answer <- call(core) })
				var retry *Retry
				if err := <-answer; errors.As(err, &retry) {
					_ = call(retry.With)
				}
			}
		})
	}
	m := &monkey{r: r, rand: rand.New(rand.NewPCG(9, 9)), ops: append(slices.Clone(all["main"]), all["sync"]...)}
	for range 100 {
		r.do(func() {
			for range 10 {
				m.play(r.api.Core())
			}
		})
	}
	threads.Wait()
}
