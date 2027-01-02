package main

import (
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"math/rand/v2"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/wire"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

const oldest = "1.21.11"

// villain is a client that sends well-formed packets without any sense and comes back whenever it is thrown out.
type villain struct {
	*running
	*rand.Rand
	name string
	self *client.Bot
}

func (r *running) villain(name string) *villain {
	v := &villain{running: r, Rand: rand.New(rand.NewPCG(1, uint64(len(name)))), name: name}
	v.enter()
	r.Cleanup(func() {
		if v.self != nil {
			v.self.Close()
		}
	})
	return v
}

func (v *villain) enter() {
	v.Helper()
	var err error
	for range 5 {
		if v.self, err = v.dial(client.Options{Name: v.name, Lenient: true}); err == nil {
			return
		}
	}
	v.Fatalf("%s cannot come back: %v", v.name, err)
}

// send comes back first when the server has ended the connection meanwhile.
func (v *villain) send(packet string, body func(*wire.Writer)) {
	v.Helper()
	var w wire.Writer
	body(&w)
	err := v.self.Raw(packet, func(to *wire.Writer) { to.Raw(w.B) })
	if err == nil && strings.HasPrefix(packet, "move_player_") {
		err = v.self.Raw("client_tick_end", nil) // newer versions want at most one move in a tick
	}
	if err == nil {
		return
	}
	if why := v.self.Err(); why != nil {
		err = why
	}
	if lost := errors.As(err, new(net.Error)) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF); !lost && !errors.As(err, new(*client.Kicked)) {
		v.Errorf("%s does not understand the server: %v", v.name, err)
	}
	v.enter()
}

func pick[T any](v *villain, list ...T) T { return list[v.IntN(len(list))] }

func (v *villain) number() int32 {
	return pick(v, 0, 1, 2, int32(v.IntN(300)), int32(v.IntN(50)), -1, math.MaxInt32, math.MinInt32, 1<<15)
}

func (v *villain) short() int16 {
	return pick(v, int16(v.IntN(50)), int16(v.IntN(50)), -1, -999, math.MaxInt16, math.MinInt16)
}

func (v *villain) float() float64 {
	if v.IntN(300) == 0 {
		return pick(v, math.NaN(), math.Inf(1), math.Inf(-1))
	}
	return pick(v, 0, -0.0, 0.5, 1e300, -1e300, 3e7, -3e7, 1e-300, math.MaxInt32, 1e19, float64(v.IntN(400)-200))
}

func (v *villain) float32() float32 { return float32(max(min(v.float(), 1e30), -1e30)) }

func (v *villain) at(w *wire.Writer) {
	at := v.self.Position()
	for _, near := range []float64{at.X, at.Y, at.Z} {
		if v.IntN(3) == 0 {
			w.F64(v.float())
		} else {
			w.F64(near + v.Float64()*pick(v, 0.2, 2, 20) - 0.1)
		}
	}
}

func (v *villain) rot(w *wire.Writer) {
	w.F32(v.float32())
	w.F32(v.float32())
}

func (v *villain) pos(w *wire.Writer) {
	at := v.self.Position()
	near := func(c float64) int32 {
		if v.IntN(12) == 0 {
			return pick(v, int32(1<<25-1), -1<<25, 1000, -1000)
		}
		return int32(math.Floor(c)) + int32(v.IntN(9)) - 4
	}
	x, y, z := near(at.X), near(at.Y), near(at.Z)
	if y > 2047 || y < -2048 {
		y = pick(v, int32(2047), -2048, 319, 320, -64, -65)
	}
	w.BlockPos(x, y, z)
}

func (v *villain) text(limit int) string {
	return pick(v, "", " ", "a", strings.Repeat("a", limit), strings.Repeat("\U0001F480", limit/2), "\u00a7k\u00a7c", "../../../x", "%s%n${jndi:ldap://127.0.0.1/a}",
		"\u202e\u200b", strings.Repeat("\u0000", min(limit, 5)), "minecraft:stone", "@e[limit=1]", strings.Repeat("{", limit), "-1")
}

func (v *villain) stack(w *wire.Writer) {
	count := pick[int32](v, 1, 1, 64, 64, 99, 100, 0, -1, math.MaxInt32, math.MinInt32)
	w.VarInt(count)
	if count <= 0 {
		return
	}
	w.VarInt(int32(1 + v.IntN(len(v.kit.data.Items)-1)))
	if v.IntN(2) == 0 {
		w.VarInt(0)
		w.VarInt(0)
		return
	}
	names := slices.Sorted(maps.Keys(oddComponents))
	name := names[v.IntN(len(names))]
	var value wire.Writer
	oddComponents[name](v, &value)
	w.VarInt(1)
	w.VarInt(0)
	w.VarInt(int32(v.kit.data.ID("minecraft:data_component_type", key.MC(name))))
	w.VarInt(int32(len(value.B)))
	w.Raw(value.B)
}

// nested returns a compound with others inside, in the form of a packet.
func nested(depth int) []byte {
	b := []byte{10}
	for range depth - 1 {
		b = append(b, 10, 0, 1, 'a')
	}
	return append(b, make([]byte, depth)...)
}

// oddComponents write what no item has, in the form of a packet.
var oddComponents = map[string]func(*villain, *wire.Writer){
	"custom_data":           func(v *villain, w *wire.Writer) { w.Raw(nested(pick(v, 1, 100, nbt.MaxDepth))) },
	"custom_name":           func(v *villain, w *wire.Writer) { w.NBT(v.text(3000)) },
	"max_stack_size":        func(v *villain, w *wire.Writer) { w.VarInt(v.number()) },
	"max_damage":            func(v *villain, w *wire.Writer) { w.VarInt(v.number()) },
	"damage":                func(v *villain, w *wire.Writer) { w.VarInt(v.number()) },
	"repair_cost":           func(v *villain, w *wire.Writer) { w.VarInt(v.number()) },
	"map_id":                func(v *villain, w *wire.Writer) { w.VarInt(v.number()) },
	"unbreakable":           func(*villain, *wire.Writer) {},
	"potion_duration_scale": func(v *villain, w *wire.Writer) { w.F32(v.anyFloat()) },
	"food":                  func(v *villain, w *wire.Writer) { w.VarInt(v.number()); w.F32(v.anyFloat()); w.Bool(true) },
	"use_cooldown":          func(v *villain, w *wire.Writer) { w.F32(v.anyFloat()); w.Bool(false) },
	"lore": func(v *villain, w *wire.Writer) {
		w.VarInt(256)
		for range 256 {
			w.NBT(v.text(100))
		}
	},
	"enchantments": func(v *villain, w *wire.Writer) {
		w.VarInt(20)
		for i := range int32(20) {
			w.VarInt(i)
			w.VarInt(pick[int32](v, 0, 1, 255))
		}
	},
	"attribute_modifiers": func(v *villain, w *wire.Writer) {
		w.VarInt(20)
		for i := range int32(20) {
			w.VarInt(i)
			w.String("a:" + strconv.Itoa(int(i)))
			w.F64(float64(v.anyFloat()))
			w.VarInt(int32(v.IntN(3)))
			w.VarInt(0)
			w.VarInt(0)
		}
	},
	"potion_contents": func(v *villain, w *wire.Writer) {
		w.Bool(false)
		w.Bool(false)
		w.VarInt(30)
		for i := range int32(30) {
			w.VarInt(i)
			w.VarInt(v.number())
			w.VarInt(v.number())
			for range 4 {
				w.Bool(false)
			}
		}
		w.Bool(false)
	},
	"written_book_content": func(v *villain, w *wire.Writer) {
		w.String("a")
		w.Bool(false)
		w.String(v.text(1000))
		w.VarInt(int32(v.IntN(4)))
		w.VarInt(100)
		for range 100 {
			w.NBT(v.text(1000))
			w.Bool(false)
		}
		w.Bool(false)
	},
}

func (v *villain) anyFloat() float32 {
	return pick(v, 0, -1, 1, 1e30, -1e30, float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1)))
}

func (v *villain) claim(w *wire.Writer) {
	some := v.IntN(2) == 0
	w.Bool(some)
	if some {
		w.VarInt(int32(v.IntN(100)))
		w.VarInt(v.number())
		w.VarInt(0)
		w.VarInt(0)
	}
}

func (v *villain) seen(w *wire.Writer) {
	w.VarInt(v.number())
	w.Raw([]byte{0xFF, 0xFF, 0x0F})
	w.I8(0)
}

// body returns what a packet may hold, or nil for one that this server ignores.
func (v *villain) body(packet string) func(*wire.Writer) {
	protocol := v.kit.data.Version.Protocol
	some := func() int32 { return int32(v.IntN(400)) }
	hand := func(w *wire.Writer) { w.VarInt(int32(v.IntN(2))) }
	return map[string]func(*wire.Writer){
		"accept_teleportation": func(w *wire.Writer) {
			if w.VarInt(v.number()); protocol >= 777 {
				v.at(w)
				v.rot(w)
			}
		},
		"move_player_pos": func(w *wire.Writer) { v.at(w); w.U8(uint8(v.IntN(256))) },
		"move_player_pos_rot": func(w *wire.Writer) {
			v.at(w)
			v.rot(w)
			w.U8(uint8(v.IntN(256)))
		},
		"move_player_rot":         func(w *wire.Writer) { v.rot(w); w.U8(uint8(v.IntN(256))) },
		"move_player_status_only": func(w *wire.Writer) { w.U8(uint8(v.IntN(256))) },
		"client_tick_end":         func(*wire.Writer) {},
		"player_loaded":           func(*wire.Writer) {},
		"player_input":            func(w *wire.Writer) { w.U8(uint8(v.IntN(256))) },
		"move_vehicle":            func(w *wire.Writer) { v.at(w); v.rot(w); w.Bool(true) },
		"player_command":          func(w *wire.Writer) { w.VarInt(some()); w.VarInt(int32(v.IntN(7))); w.VarInt(v.number()) },
		"player_action": func(w *wire.Writer) {
			w.VarInt(int32(v.IntN(8)))
			v.pos(w)
			w.U8(uint8(v.IntN(8)))
			w.VarInt(some())
		},
		"use_item_on": func(w *wire.Writer) {
			hand(w)
			v.pos(w)
			w.VarInt(int32(v.IntN(8) - 1))
			for range 3 {
				w.F32(pick[float32](v, 0, 0.5, 1, 1.0000001, 1e30, -1))
			}
			w.Bool(v.IntN(2) == 0)
			w.Bool(v.IntN(2) == 0)
			w.VarInt(some())
		},
		"use_item": func(w *wire.Writer) { hand(w); w.VarInt(some()); v.rot(w) },
		"attack":   func(w *wire.Writer) { w.VarInt(pick(v, v.number(), some())) },
		"interact": func(w *wire.Writer) {
			w.VarInt(pick(v, v.number(), some()))
			if protocol < 775 {
				if kind := int32(v.IntN(3)); kind == 2 {
					w.VarInt(kind)
					v.rot(w)
					w.F32(v.float32())
					hand(w)
				} else if w.VarInt(kind); kind == 0 {
					hand(w)
				}
			} else {
				hand(w)
				w.U8(0)
			}
			w.Bool(v.IntN(2) == 0)
		},
		"swing":            hand,
		"punch":            func(*wire.Writer) {},
		"set_carried_item": func(w *wire.Writer) { w.I16(v.short()) },
		"container_click": func(w *wire.Writer) {
			w.VarInt(pick(v, 0, 0, 1, int32(v.IntN(101)), v.number()))
			w.VarInt(v.number())
			w.I16(v.short())
			w.I8(int8(v.IntN(256)))
			w.VarInt(int32(v.IntN(8)))
			n := v.IntN(5)
			w.VarInt(int32(n))
			for range n {
				w.I16(v.short())
				v.claim(w)
			}
			v.claim(w)
		},
		"container_close":        func(w *wire.Writer) { w.VarInt(v.number()) },
		"container_button_click": func(w *wire.Writer) { w.VarInt(int32(v.IntN(101))); w.VarInt(v.number()) },
		"set_creative_mode_slot": func(w *wire.Writer) { w.I16(v.short()); v.stack(w) },
		"rename_item":            func(w *wire.Writer) { w.String(v.text(wire.MaxString)) },
		"sign_update": func(w *wire.Writer) {
			if v.pos(w); protocol < 777 {
				w.Bool(true)
			}
			for range 4 {
				w.String(v.text(384))
			}
			if protocol >= 777 {
				w.VarInt(1)
			}
		},
		"chat": func(w *wire.Writer) {
			w.String(pick(v, "hello", v.text(256)))
			w.I64(v.Int64())
			w.I64(v.Int64())
			w.Bool(false)
			v.seen(w)
		},
		// a command without any name makes some plugins fail on every server
		"chat_command": func(w *wire.Writer) { w.String(pick(v, "tell "+v.name+" ", "me ", "x") + v.text(wire.MaxString-60)) },
		"chat_command_signed": func(w *wire.Writer) {
			w.String("msg " + v.text(wire.MaxString-60))
			w.I64(v.Int64())
			w.I64(v.Int64())
			w.VarInt(0)
			v.seen(w)
		},
		"command_suggestion": func(w *wire.Writer) { w.VarInt(v.number()); w.String(pick(v, "/", "/tell ", "") + v.text(200)) },
		"client_information": func(w *wire.Writer) {
			w.String(v.text(16))
			w.I8(int8(v.IntN(256)))
			w.VarInt(v.number())
			w.Bool(v.IntN(2) == 0)
			w.U8(uint8(v.IntN(256)))
			w.VarInt(v.number())
			w.Bool(v.IntN(2) == 0)
			w.Bool(v.IntN(2) == 0)
			w.VarInt(v.number())
		},
		"custom_payload": func(w *wire.Writer) {
			w.String(pick(v, "minecraft:register", "minecraft:brand", "minecraft:unregister", "a:"+strconv.Itoa(v.IntN(1<<20))))
			w.Raw([]byte(v.text(3000)))
		},
		"pong":                 func(w *wire.Writer) { w.I32(v.number()) },
		"ping_request":         func(w *wire.Writer) { w.I64(v.Int64()) },
		"chunk_batch_received": func(w *wire.Writer) { w.F32(pick[float32](v, 0, -1, 1e30, float32(math.NaN()), float32(math.Inf(1)))) },
		"player_abilities":     func(w *wire.Writer) { w.U8(uint8(v.IntN(256))) },
		"client_command":       func(w *wire.Writer) { w.VarInt(int32(v.IntN(2))) },
		"resource_pack":        func(w *wire.Writer) { w.UUID([16]byte{1}); w.VarInt(int32(v.IntN(8))) },
		"place_recipe":         func(w *wire.Writer) { w.VarInt(some()); w.VarInt(v.number()); w.Bool(true) },
		"select_trade":         func(w *wire.Writer) { w.VarInt(v.number()) },
		"set_beacon": func(w *wire.Writer) {
			w.Bool(true)
			w.VarInt(int32(v.IntN(30)))
			w.Bool(true)
			w.VarInt(int32(v.IntN(30)))
		},
		"pick_item_from_block":  func(w *wire.Writer) { v.pos(w); w.Bool(true) },
		"pick_item_from_entity": func(w *wire.Writer) { w.VarInt(some()); w.Bool(true) },
		"cookie_response":       func(w *wire.Writer) { w.String("a:b"); w.Bool(false) },
		"custom_click_action":   func(w *wire.Writer) { w.String("a:b"); w.VarInt(1); w.U8(0) },
		"edit_book": func(w *wire.Writer) {
			w.VarInt(int32(v.IntN(42)))
			n := v.IntN(101)
			w.VarInt(int32(n))
			for range n {
				w.String(v.text(1024))
			}
			w.Bool(false)
		},
	}[packet]
}

// lag measures how long the tick goroutine leaves a player waiting.
func (r *running) lag(b bot) time.Duration {
	r.Helper()
	start := time.Now()
	_, err := b.Complete(soon(r.T), "/hel")
	b.must("complete a command", err)
	return time.Since(start)
}

// stalls returns the ticks above a limit since the last call.
func (r *running) stalls(limit time.Duration) (found []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, m := range lateTick.FindAllStringSubmatch(string(r.said.Bytes()[r.read:]), -1) {
		if took, _ := time.ParseDuration(m[1]); took > limit {
			found = append(found, m[0])
		}
	}
	r.read = r.said.Len()
	return found
}

// TestHostileClients lets clients do what no honest one does while somebody else plays.
func TestHostileClients(t *testing.T) {
	for _, version := range []string{oldest, newest()} {
		t.Run(version, func(t *testing.T) {
			k := endToEnd(t, version)
			for _, mode := range []string{"survival", "creative"} {
				t.Run(mode, func(t *testing.T) {
					slowEveryTime(t, func() map[int]string {
						return testHostilePackets(t, k, k.folder(t, "gamemode="+mode+"\nmax-players=200\ndifficulty=peaceful\n"))
					})
				})
			}
			t.Run("connections", func(t *testing.T) {
				slowEveryTime(t, func() map[int]string { return testHostileConnections(t, k) })
			})
			t.Run("thieves", func(t *testing.T) { testThieves(t, k) })
			t.Run("files", func(t *testing.T) { testSpoiltFiles(t, k) })
			jars, insiders := os.Getenv("GOPHER_PLUGINS"), os.Getenv("GOPHER_INSIDERS")
			if jars == "" || hostProgram() == "" {
				return
			}
			with := *k
			with.args = hostOptions
			var others []string // these look closely at items and at what players do
			for _, name := range []string{"coreprotect", "worldedit", "essentialsx", "worldguard"} {
				if name != "worldguard" || version != oldest { // for which there is another file
					others = append(others, filepath.Join(jars, name+".jar"))
				}
			}
			// One has the game read each packet again, the other one looks at items with the classes of the game.
			for name, jar := range map[string]string{"plugins": filepath.Join(jars, "protocollib.jar"), "insiders": filepath.Join(insiders, "nbtapi.jar")} {
				if name == "insiders" && insiders == "" {
					continue
				}
				t.Run(name, func(t *testing.T) {
					slowEveryTime(t, func() map[int]string {
						dir := with.pluginFolder(t, "gamemode=creative\nmax-players=200\ndifficulty=peaceful\n", append(slices.Clip(others), jar)...)
						stats := filepath.Join(dir, "plugins", "bStats")
						if err := errors.Join(os.MkdirAll(stats, 0o755), os.WriteFile(filepath.Join(stats, "config.yml"), []byte("enabled: false\n"), 0o644)); err != nil {
							t.Fatal(err)
						}
						return testHostilePackets(t, &with, dir)
					})
				})
			}
		})
	}
}

const longStall = 250 * time.Millisecond

// slowEveryTime repeats a test in a new server while something took long. A busy machine stalls a server as well, but not at the same step
// every time. Ticks are reported when the next one ends, which may be a step or two later.
func slowEveryTime(t *testing.T, test func() (slow map[int]string)) {
	t.Helper()
	slow := test()
	for range 3 {
		if len(slow) == 0 {
			return
		}
		t.Logf("once more, for %v", slow)
		again := test()
		maps.DeleteFunc(slow, func(step int, _ string) bool {
			for near := step - 2; near <= step+2; near++ {
				if again[near] != "" {
					return false
				}
			}
			return true
		})
	}
	for _, how := range slow {
		t.Errorf("every time: %s", how)
	}
}

func testHostilePackets(t *testing.T, k *kit, dir string) (slow map[int]string) {
	r := k.start(t, dir)
	witness := r.join(client.Options{Name: "Witness"})
	v := r.villain("Mallory")
	r.command("give Mallory minecraft:stone 64")
	packets := k.data.Packets["play.serverbound"]
	slow = map[int]string{}
	step := 0
	check := func(what string) {
		step++
		if d := r.lag(witness); d > time.Second {
			slow[step] = fmt.Sprintf("Witness waits %v after %s", d, what)
		}
		for _, line := range r.stalls(longStall) {
			slow[step] = what + ": " + line
		}
	}
	check("the start")
	for _, name := range packets {
		body := v.body(name)
		for range 40 {
			if body == nil {
				noise := make([]byte, v.IntN(40))
				for i := range noise {
					noise[i] = byte(v.IntN(256))
				}
				v.send(name, func(w *wire.Writer) { w.Raw(noise) })
				continue
			}
			v.send(name, body)
		}
		check(name)
	}
	var known []string
	for _, name := range packets {
		if v.body(name) != nil {
			known = append(known, name)
		}
	}
	for range 20 {
		for range 200 {
			name := known[v.IntN(len(known))]
			v.send(name, v.body(name))
		}
		check("a mixture")
	}
	for _, name := range known {
		for range 1200 {
			v.send(name, v.body(name))
		}
		check("many of " + name)
	}
	r.command("stop")
	r.wantEnd(exitOK)
	if n := len(r.output()); n > 1<<20 {
		t.Errorf("one client has filled the log with %d bytes", n)
	}
	for line := range strings.Lines(r.output()) {
		// the classes of the game say the second one while ProtocolLib starts
		known := slices.ContainsFunc(knownComplaints, func(known string) bool { return strings.Contains(line, known) })
		if strings.Contains(line, " ERROR]: ") && !known && !strings.Contains(line, "No data fixer registered for ") {
			t.Errorf("the server said %s", line)
		}
	}
	return slow
}

// testHostileConnections leaves connections in every state in which a client can stop talking.
func testHostileConnections(t *testing.T, k *kit) map[int]string {
	slow := map[int]string{}
	r := k.start(t, k.folder(t, "max-players=200\ndifficulty=peaceful\n"))
	witness := r.join(client.Options{Name: "Witness"})
	frames, err := frame.NewEncoder(1)
	if err != nil {
		t.Fatal(err)
	}
	hello := func(next int32) []byte {
		var w wire.Writer
		w.VarInt(0)
		w.VarInt(k.data.Version.Protocol)
		w.String("localhost")
		w.U16(25565)
		w.VarInt(next)
		b, _ := frames.Append(nil, w.B, -1)
		return b
	}
	name := func(name string) []byte {
		var w wire.Writer
		w.VarInt(0)
		w.String(name)
		w.UUID([16]byte{})
		b, _ := frames.Append(nil, w.B, -1)
		return b
	}
	var open []net.Conn
	defer func() {
		for _, c := range open {
			c.Close()
		}
	}()
	for i := range 600 {
		c, err := net.Dial("tcp", r.addr)
		if err != nil {
			t.Fatal(err)
		}
		open = append(open, c)
		switch i % 8 {
		case 0:
		case 1:
			c.Write(hello(2)[:3])
		case 2:
			c.Write(hello(2))
		case 3:
			c.Write(append(hello(2), name(fmt.Sprintf("Half%d", i))...))
		case 4:
			c.Write(append(hello(2), name("Twice")...))
		case 5:
			c.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF, 0xFF})
		case 6:
			c.Write(append(hello(2), name([]string{"", "a b", "\u00e9", "\u0000", "../x", strings.Repeat("a", 17), "a\nb"}[i/8%7])...))
		case 7:
			c.Write(append(hello(1), 1, 0))
			if i%16 == 7 {
				c.Close()
			}
		}
	}
	if d := r.lag(witness); d > time.Second {
		slow[0] = fmt.Sprintf("Witness waits %v while others only begin to log in", d)
	}
	for range 30 {
		a, err := r.dial(client.Options{Name: "Twin"})
		if err != nil {
			t.Fatal(err)
		}
		b, err := r.dial(client.Options{Name: "Twin"})
		if err != nil {
			t.Fatal(err)
		}
		if <-a.Done(); !errors.As(a.Err(), new(*client.Kicked)) {
			t.Errorf("the first twin left with %v", a.Err())
		}
		b.Close()
	}
	if d := r.lag(witness); d > time.Second {
		slow[10] = fmt.Sprintf("Witness waits %v while twins come and go", d)
	}
	for _, line := range r.stalls(longStall) {
		slow[20] = "connections: " + line
	}
	r.stop()
	return slow
}

// testThieves lets players do everything to the items in a chest that might double or delete them: click both at once, leave, die,
// be sent away and lose the chest in the middle of it.
func testThieves(t *testing.T, k *kit) {
	r := k.start(t, k.folder(t, "max-players=200\ndifficulty=peaceful\n"))
	r.command("gamerule fall_damage false") // or a fall from far away could still kill them at the end
	thieves := []*villain{r.villain("Mallory"), r.villain("Trudy")}
	at := bot{thieves[0].self, t, k}.feet()
	chest := geom.BlockPos{X: at.X + 1, Y: at.Y, Z: at.Z + 1}
	here := fmt.Sprintf("%d %d %d", at.X, at.Y, at.Z)
	place := func(how string) { r.command(fmt.Sprintf("setblock %d %d %d %s", chest.X, chest.Y, chest.Z, how)) }
	place("chest")
	owned := map[string]int{"diamond": 5 * 64, "ender_pearl": 5 * 16, "diamond_sword": 7}
	for name, n := range owned {
		r.command(fmt.Sprintf("give Mallory minecraft:%s %d", name, n))
	}
	for round := range 500 {
		v := thieves[round%len(thieves)]
		id := int32(0)
		if v.IntN(3) > 0 {
			v.send("use_item_on", func(w *wire.Writer) {
				w.VarInt(0)
				w.BlockPos(chest.X, chest.Y, chest.Z)
				w.VarInt(1)
				w.F32(0.5)
				w.F32(0.5)
				w.F32(0.5)
				w.Bool(false)
				w.Bool(false)
				w.VarInt(int32(round))
			})
		}
		if v.IntN(2) == 0 {
			time.Sleep(time.Duration(v.IntN(120)) * time.Millisecond)
		}
		for range v.IntN(40) {
			if v.IntN(6) == 0 {
				id = pick(v, 0, 1, 2, int32(v.IntN(101)))
			} else if open := v.self.Window(); open != 0 {
				id = open
			}
			v.send("container_click", func(w *wire.Writer) {
				w.VarInt(id)
				w.VarInt(v.number())
				w.I16(pick(v, int16(v.IntN(63)), int16(v.IntN(63)), int16(v.IntN(63)), -999))
				w.I8(pick(v, 0, 0, 1, int8(v.IntN(9)), 40, 4, 5, 6, 2))
				w.VarInt(int32(v.IntN(7)))
				w.VarInt(0)
				w.Bool(false)
			})
			if v.IntN(10) == 0 {
				v.send("player_action", func(w *wire.Writer) {
					w.VarInt(pick[int32](v, 3, 4, 5, 6, 7))
					w.BlockPos(chest.X, chest.Y, chest.Z)
					w.U8(1)
					w.VarInt(0)
				})
			}
		}
		switch v.IntN(12) {
		case 0:
			v.self.Close()
			v.enter()
		case 1:
			r.command("kill " + v.name)
		case 2:
			r.command("tp " + v.name + " 5000 100 5000")
		case 3:
			place("air destroy")
			place("chest")
		case 4:
			v.send("container_close", func(w *wire.Writer) { w.VarInt(id) })
		case 5:
			r.command("tp " + v.name + " " + here)
		case 6:
			v.enter() // while the other connection is still there
		}
		if round%10 == 0 {
			r.command("tp @a " + here)
		}
	}
	place("air destroy")
	for i := 0; ; i++ {
		who := thieves[i%len(thieves)]
		who.send("container_close", func(w *wire.Writer) { w.VarInt(0) })
		r.command("tp " + who.name + " " + here)
		r.command("tp @e[type=item] " + who.name)
		r.command("execute unless entity @e[type=item] run say The ground is empty")
		r.command("execute if entity @e[type=item] run say The ground is full")
		if r.expect(regexp.MustCompile(`The ground is (empty|full)`), patience) == "The ground is empty" {
			break
		}
		if i > 100 {
			t.Fatal("something stays on the ground")
		}
		time.Sleep(300 * time.Millisecond)
	}
	found := regexp.MustCompile(`Found (\d+) matching|No items were found on`)
	for name, want := range owned {
		got := 0
		for _, v := range thieves {
			r.command(fmt.Sprintf("clear %s minecraft:%s 0", v.name, name))
			n, _ := strconv.Atoi(found.FindStringSubmatch(r.expect(found, patience))[1])
			got += n
		}
		if got != want {
			t.Errorf("%d of %s, want %d", got, name, want)
		}
	}
	r.stop()
}

// testSpoiltFiles stores items whose data is nested as deep as a packet may have it, which is too deep once a file is around them.
func testSpoiltFiles(t *testing.T, k *kit) {
	dir := k.folder(t, "gamemode=creative\n")
	r := k.start(t, dir)
	v := r.villain("Mallory")
	const depth = 512
	var deep wire.Writer
	for range depth {
		deep.Raw([]byte{10, 0, 1, 'a'}) // an unnamed compound at first, whose only entry is the next one
	}
	data := append([]byte{10}, deep.B[:len(deep.B)-4]...)
	data = append(data, make([]byte, depth)...)
	stone, custom := k.data.ID("minecraft:item", "minecraft:stone"), k.data.ID("minecraft:data_component_type", "minecraft:custom_data")
	for _, slot := range []int16{36, -1} {
		v.send("set_creative_mode_slot", func(w *wire.Writer) {
			w.I16(slot)
			w.VarInt(1)
			w.VarInt(int32(stone))
			w.VarInt(1)
			w.VarInt(0)
			w.VarInt(int32(custom))
			w.VarInt(int32(len(data)))
			w.Raw(data)
		})
	}
	r.lag(bot{v.self, t, k}) // until the server has seen the items
	r.command("give Mallory minecraft:diamond 7")
	r.command("summon minecraft:armor_stand 0.5 -60 0.5")
	has := func(what string) {
		t.Helper()
		for item, want := range map[string]int{"stone": 1, "diamond": 7} {
			r.command("clear Mallory minecraft:" + item + " 0")
			if got := r.expect(regexp.MustCompile(`(Found \d+ matching|No items were found on)`), patience); got != fmt.Sprintf("Found %d matching", want) {
				t.Errorf("%s: %s of %s, want %d", what, got, item, want)
			}
		}
	}
	has("before the restart")
	r.stop()
	r = k.start(t, dir)
	v = r.villain("Mallory")
	has("after the restart")
	r.command("kill @e[type=armor_stand]")
	r.says("Killed Armor Stand")
	r.command("kill @e[type=item]")
	r.says("Killed ") // the answer has the name of the stack
	r.stop()
}
