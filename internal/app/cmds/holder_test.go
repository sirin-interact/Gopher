package cmds

import (
	"errors"
	"strconv"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func merge(data string) func(*nbt.Compound) error {
	return func(d *nbt.Compound) error { command.Merge(d, compound(data)); return nil }
}

func without(k string) func(*nbt.Compound) error {
	return func(d *nbt.Compound) error { d.Delete(k); return nil }
}

// has compares some of the data of a holder.
func has(t *testing.T, h *holder, want string) {
	t.Helper()
	d, err := h.read()
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range compound(want).All() {
		if got, _ := d.Get(k); !nbt.Equal(got, v) {
			t.Errorf("%s is %s, want %s", k, nbt.Format(got), nbt.Format(v))
		}
	}
}

func fails(t *testing.T, what string, err error, key string) {
	t.Helper()
	var failure *command.Error
	if !errors.As(err, &failure) || failure.Key != key {
		t.Errorf("%s: got %v, want %s", what, err, key)
	}
}

func TestEntityData(t *testing.T) {
	g := newGame()
	c := New(g.env())
	defer c.begin(c.ConsoleSource(true))()
	cow := g.spawn(0, 0, 1, 2, 3)
	cow.Extra = compound(`{Passengers:[{id:"pig"}],Fire:1}`)
	h := c.entityHolder(c.ConsoleSource(false), cow)
	const same = `{UUID:[I;0,0,0,1],Passengers:[{id:"pig"}]}`

	if err := h.edit(merge(`{id:"pig",UUID:[I;1,2,3,4],Passengers:[],Motion:[0d,5d,0d],Fire:2,Tags:["wild"]}`)); err != nil {
		t.Fatal(err)
	}
	has(t, h, same)
	has(t, h, `{Pos:[1d,2d,3d],Motion:[0d,5d,0d],Fire:2,Tags:["wild"]}`)
	equal(t, "speed", cow.Body.Vel, geom.Vec3{Y: 5})
	g.did(t)
	for motion, want := range map[string]geom.Vec3{`[10d,-10d,10.1d]`: {X: 10, Y: -10}, `[20d,1d,-1e300d]`: {Y: 1}} {
		if err := h.edit(merge(`{Motion:` + motion + `}`)); err != nil {
			t.Error(err)
		}
		equal(t, "speed of "+motion, cow.Body.Vel, want)
	}
	cow.Body.Vel = geom.Vec3{X: -10.5, Y: 2, Z: 10} // pushes can make somebody without a will of its own so fast
	if err := h.edit(merge(`{NoAI:0b}`)); err != nil {
		t.Error(err)
	}
	equal(t, "speed after other changes", cow.Body.Vel, geom.Vec3{Y: 2, Z: 10})

	if err := h.edit(merge(`{Pos:[4,5.5f,6d],Rotation:[90f,10f]}`)); err != nil {
		t.Fatal(err)
	}
	equal(t, "place", cow.Body.Pos, geom.Vec3{X: 4, Y: 5.5, Z: 6})
	equal(t, "rotation", cow.Body.Rot, geom.Rot{Yaw: 90, Pitch: 10})
	g.did(t, "teleport 1 relative 0")
	for _, change := range []func(*nbt.Compound) error{without("id"), merge(`{Pos:[1e9d,0d,0d]}`), merge(`{Motion:["up",1,2]}`)} {
		if err := h.edit(change); err != nil {
			t.Error(err)
		}
		has(t, h, same)
		has(t, h, `{Pos:[4d,5.5d,6d],Fire:2}`)
	}
	g.did(t)

	for _, x := range []struct {
		change func(*nbt.Compound) error
		pos    geom.Vec3
		rot    geom.Rot
	}{
		{merge(`{Rotation:[72f]}`), geom.Vec3{X: 4, Y: 5.5, Z: 6}, geom.Rot{}},
		{merge(`{Pos:[1d]}`), geom.Vec3{}, geom.Rot{}},
		{merge(`{Pos:[1d,4e7d,2d]}`), geom.Vec3{X: 1, Y: 2e7, Z: 2}, geom.Rot{}},
		{without("Pos"), geom.Vec3{}, geom.Rot{}},
	} {
		if err := h.edit(x.change); err != nil {
			t.Error(err)
		}
		equal(t, "place", cow.Body.Pos, x.pos)
		equal(t, "rotation", cow.Body.Rot, x.rot)
	}
	cow.Body.Vel = geom.Vec3{X: 1, Y: 2, Z: 3}
	if err := h.edit(merge(`{Motion:[1d,2d]}`)); err != nil {
		t.Error(err)
	}
	equal(t, "speed of two numbers", cow.Body.Vel, geom.Vec3{})
	g.did(t, "teleport 1 relative 0", "teleport 1 relative 0", "teleport 1 relative 0", "teleport 1 relative 0")

	cow.Tags = []string{"cow", "zeta", "alpha", "m1"}
	has(t, h, `{Tags:["zeta","m1","alpha","cow"]}`)

	before := nbt.Format(g.Save(cow))
	fails(t, "too large", h.edit(put("x", make([]int64, nbt.MaxSize/8))), tooLarge)
	fails(t, "the change itself", h.edit(func(d *nbt.Compound) error { d.Put("x", int32(1)); return command.Fail("command.failed") }), "command.failed")
	g.failure = errors.New("no such item")
	fails(t, "data that cannot be read", h.edit(merge(`{Item:{}}`)), "argument.resource_or_id.failed_to_parse")
	g.failure = nil
	equal(t, "after failures", nbt.Format(g.Save(cow)), before)
	cow.Extra.Put("Dead", int8(1))
	fails(t, "a dying cow", h.edit(without("Dead")), "commands.data.entity.invalid")
	cow.Extra.Delete("Dead")
	g.Kill(cow)
	if err := h.edit(put("a", int8(1))); err != nil || !cow.Extra.Has("a") { // a line goes on with who is gone, as in the game
		t.Error("a cow that is gone:", err)
	}

	alice := g.join("Alice", 0, 0, 0, 4)
	fails(t, "a player", c.entityHolder(c.ConsoleSource(false), alice.body).edit(put("a", int8(1))), "commands.data.entity.invalid")
	has(t, c.entityHolder(c.ConsoleSource(false), alice.body), `{Pos:[0d,0d,0d]}`)
}

// Commands find what players hold in its own place, which is in no file.
func TestSelectedItem(t *testing.T) {
	s, said := withFunctions(map[string]string{"held": "$echo $(id) $(count)"})
	alice := s.online[0].(*player)
	s.run("give Alice dirt 64")
	s.run("give Alice stone 5")
	const nothing = "arguments.nbtpath.nothing_found(SelectedItem)"
	for held, want := range []string{"minecraft:dirt 64", "minecraft:stone 5"} {
		alice.held, *said = held, nil
		id, count, _ := strings.Cut(want, " ")
		s.run("function test:held with entity Alice SelectedItem")
		same(t, "a macro says", *said, want)
		s.says(t, s.c, "data get entity Alice SelectedItem", `commands.data.entity.query(Alice, {count: `+count+`, id: "`+id+`"})`)
		s.says(t, s.c, `execute if entity @a[nbt={SelectedItem:{id:"`+id+`"}}]`, "commands.execute.conditional.pass_count(1)")
		s.says(t, s.c, "execute unless data entity Alice SelectedItem.Slot", "commands.execute.conditional.pass")
		s.says(t, s.c, "execute if entity @a[nbt={Inventory:[{Slot:"+strconv.Itoa(held)+"b}]}]", "commands.execute.conditional.pass_count(1)")
	}
	alice.held = 2
	s.says(t, s.c, "data get entity Alice SelectedItem", nothing)
	s.says(t, s.c, "data get entity Bob SelectedItem", nothing)
	s.says(t, s.c, "execute if entity @a[nbt={SelectedItem:{}}]", "commands.execute.conditional.fail")
	alice.held = 0
	equal(t, "in the file", s.Save(alice.body).Has("SelectedItem"), false)
}

func TestBlockData(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src, at := c.ConsoleSource(true), geom.BlockPos{X: 3, Y: 4, Z: 5}
	defer c.begin(src)()
	_, err := c.blockHolder(src, at)
	fails(t, "air", err, "commands.data.block.invalid")
	c.Run(src, `setblock 3 4 5 chest{Lock:"x",x:9,Items:[{Slot:2b,id:"stone",count:3}]}`)
	h, err := c.blockHolder(src, at)
	if err != nil {
		t.Fatal(err)
	}
	has(t, h, `{id:"minecraft:chest",x:3,y:4,z:5,Lock:"x"}`)
	equal(t, "stones", g.chest(0, at).Get(2).Count, 3)

	if err := h.edit(merge(`{id:"furnace",x:1,y:1,z:1,Lock:"y",Items:[{Slot:0b,id:"dirt",count:1}]}`)); err != nil {
		t.Fatal(err)
	}
	has(t, h, `{id:"minecraft:chest",x:3,y:4,z:5,Lock:"y"}`)
	saved := blockEntity(src.Level, at).Extra
	for _, k := range blockKeys {
		if saved.Has(k) {
			t.Errorf("%s was handed over in %s", k, nbt.Format(saved))
		}
	}
	equal(t, "dirt", g.chest(0, at).Get(0).Item, 2)
	equal(t, "the stones are gone", g.chest(0, at).Get(2).Empty(), true)

	d, _ := h.read()
	d.Put("Lock", "z")
	has(t, h, `{Lock:"y"}`)
	fails(t, "too large", h.edit(put("x2", make([]int64, nbt.MaxSize/8))), tooLarge)
	fails(t, "the change itself", h.edit(func(d *nbt.Compound) error { d.Put("Lock", "z"); return command.Fail("command.failed") }), "command.failed")
	has(t, h, `{Lock:"y"}`)
	c.Run(src, "setblock 3 4 5 stone")
	fails(t, "a stone", h.edit(put("a", int8(1))), "commands.data.block.invalid")
	key, args := h.says("get", []any{"path"}, 1, 2)
	equal(t, "message", key, "commands.data.block.get")
	equal(t, "its arguments", len(args), 6)
}

// Large data of blocks and entities is work, so that a line cannot read it too often.
func TestWorkOfHolders(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src, at := c.ConsoleSource(true), geom.BlockPos{X: 1, Y: 2, Z: 3}
	c.Run(src, "setblock 1 2 3 chest")
	cow := g.spawn(0, 0, 1, 2, 3)
	big := nbt.NewCompound().Put("big", make([]byte, 1<<20))
	cow.Extra, blockEntity(src.Level, at).Extra = big, big.Clone()
	defer c.begin(src)()
	h, err := c.blockHolder(src, at)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range []*holder{h, c.entityHolder(c.ConsoleSource(false), cow)} {
		for what, use := range map[string]func() error{
			"read": func() error { _, err := h.read(); return err }, "edit": func() error { return h.edit(put("n", int8(1))) },
		} {
			c.left, c.effort = usualLimit, usualEffort
			n := 0
			for ; err == nil && n < 2000; n++ {
				err = use()
			}
			if err != errVoid || n < 500 || n > 1025 {
				t.Errorf("%s %s: %d times, %v", what, h.kind, n, err)
			}
			err = nil
		}
	}
}

// The words of holders find what they name, and those without their part are not there.
func TestHolders(t *testing.T) {
	g := newGame()
	g.disk["a:command_storage"] = compound(`{contents:{b:{n:1}}}`)
	g.spawn(0, 0, 1, 2, 3).Extra = compound(`{CustomName:"Bessie"}`)
	look := func(env Env, change bool) (*Commands, *command.Node) {
		c := New(env)
		x := builtin("x", command.Gamemaster).Then(c.holders("target", "targetPos", change, func(at *command.Node, find finder) {
			at.Do(c.do(func(src *Source, line *command.Context) (int, error) {
				h, err := find(src, line)
				if err != nil {
					return 0, err
				}
				d, err := h.read()
				if err != nil {
					return 0, err
				}
				key, args := h.says("query", nil, d.Len())
				c.answer(src, key, args...)
				return 1, nil
			}))
		})...)
		c.add(x)
		return c, x
	}
	c, _ := look(g.env(), true)
	c.Run(c.ConsoleSource(true), "setblock 1 2 3 chest")
	for line, want := range map[string]string{
		"x block 1 2 3": "commands.data.block.query(1, 2, 3, 6)", "x block 1 2 4": "commands.data.block.invalid", "x block 100 2 3": "argument.pos.unloaded",
		"x block 1 -1 3": "argument.pos.outofworld", "x block 1 256 3": "argument.pos.outofworld", "x storage a:b": "commands.data.storage.query(a:b, 1)", "x storage a:c": "commands.data.storage.query(a:c, 0)",
		"x entity @n[type=cow]": "commands.data.entity.query(Bessie, 6)", "x entity @n[type=pig]": "argument.entity.notfound.entity",
	} {
		g.says(t, c, line, want)
	}
	for _, x := range []struct {
		without       func(*Env)
		read, written string
	}{
		{func(*Env) {}, "block entity storage", "block entity storage"},
		{func(e *Env) { e.Blocks = nil }, "entity storage", "entity storage"},
		{func(e *Env) { e.BlockData = nil }, "block entity storage", "entity storage"},
		{func(e *Env) { e.Rewriter = nil }, "block entity storage", "block storage"},
		{func(e *Env) { e.Saved = nil }, "block entity", "block entity"},
	} {
		for change, want := range map[bool]string{false: x.read, true: x.written} {
			env := g.env()
			x.without(&env)
			_, node := look(env, change)
			var names []string
			for _, kind := range []string{"block", "entity", "storage"} {
				if node.Child(kind) != nil {
					names = append(names, kind)
				}
			}
			equal(t, "words", strings.Join(names, " "), want)
		}
	}
}
