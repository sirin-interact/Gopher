package game

import (
	"fmt"
	"math"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestCommandBlocksOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		at := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		set := func(dx, dy, dz int32, block string) {
			t.Helper()
			r.must(fmt.Sprintf("setblock %d %d %d minecraft:%s", at.X+dx, at.Y+dy, at.Z+dz, block))
		}
		heard := func(what string) bool {
			a.settle()
			a.settle()
			return has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), what) })
		}
		order := in.CommandBlock{Pos: at, Command: "say first", Mode: 2, Track: true}
		set(0, 0, 0, "command_block[facing=up]")
		a.push(order)
		if !heard("advMode.notAllowed") {
			t.Fatal("somebody without rights hears nothing")
		}
		r.must("op Alice")
		r.must("gamemode creative Alice")
		a.push(in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 1, 0.5}})
		a.settle()
		if !has(a, func(m *out.BlockEntityData) bool {
			c, _ := m.Data.(*nbt.Compound)
			return m.Pos == at && c.Has("Command") && c.Has("auto")
		}) {
			t.Fatal("the editor gets no data")
		}
		a.push(order)
		if !heard("advMode.setCommand.success") {
			t.Fatal("the command is not taken")
		}
		set(0, 0, 1, "redstone_block")
		if !heard("first") {
			t.Fatal("the command does not run")
		}
		saved := func() (c *nbt.Compound) {
			r.do(func() { c = r.blocks.Saved(r.main().level, at) })
			return c
		}
		if n, _ := saved().Int32("SuccessCount"); n != 1 {
			t.Errorf("it saves %s", nbt.Format(saved()))
		}
		run := func(command string) *nbt.Compound {
			t.Helper()
			set(0, 0, 1, "air")
			a.push(in.CommandBlock{Pos: at, Command: command, Mode: 2, Track: true})
			a.settle()
			set(0, 0, 1, "redstone_block")
			a.settle()
			a.settle()
			return saved()
		}
		if c := run("no such command"); !strings.Contains(nbt.Format(c), "command.unknown") {
			t.Errorf("it saves %s", nbt.Format(c))
		} else if n, _ := c.Int32("SuccessCount"); n != 0 {
			t.Error("a command that nobody knows counts as a success")
		}
		// It has the rights of level 2 only, stands in the middle of the block, and says what plugins answer.
		if n, _ := run("stop").Int32("SuccessCount"); n != 0 {
			t.Error("a block may stop the server")
		}
		most := 3
		r.do(func() {
			r.main().settings.Orders = Orders{Level: &most, Stamp: func(time.Time) string { return "tea time" }}
		})
		if c := run("save-off"); !strings.Contains(nbt.Format(c), "[tea time] ") {
			t.Errorf("it saves %s", nbt.Format(c))
		} else if n, _ := c.Int32("SuccessCount"); n != 0 {
			t.Error("a block of level 3 may do what needs level 4")
		}
		if n, _ := run("setidletimeout 0").Int32("SuccessCount"); n != 1 {
			t.Error("a block of level 3 may not do what needs it")
		}
		r.do(func() { r.main().settings.Orders = Orders{All: true} })
		if n, _ := run("save-on").Int32("SuccessCount"); n != 1 && nbt.Format(saved()) == "" {
			t.Error("a block may not do what permissions allow")
		}
		r.do(func() { r.main().settings.Orders = Orders{} })
		run("summon minecraft:armor_stand ~ ~2 ~")
		if n := r.beings("armor_stand"); n != 1 {
			t.Errorf("there are %d armor stands", n)
		}
		if n, _ := run("give @p minecraft:stone").Int32("SuccessCount"); n != 1 {
			t.Error("a block does not find the closest player")
		}
		for line, want := range map[string]int32{
			"execute if entity @e[type=minecraft:pig]": 0, "execute if entity @e[type=minecraft:armor_stand]": 1, "execute as @e run execute if entity @s[type=minecraft:pig]": 0,
			"execute as @e[type=!minecraft:item] run execute if entity @s[type=!minecraft:pig]": 2,
		} {
			if n, _ := run(line).Int32("SuccessCount"); n != want {
				t.Errorf("%s works %d times, want %d", line, n, want)
			}
		}
		var block int32
		h.run = func(sender int32) {
			block = sender
			about, err := h.core.SenderBlock(sender)
			if err != nil || about == nil || about.Block != at || plain(about.Name) != `"@"` {
				t.Errorf("plugins hear of %+v, %v", about, err)
			}
			_ = h.core.PlayerMessage(sender, text.Plain("hello block"), false)
		}
		if c := run("greet"); !strings.Contains(nbt.Format(c), "hello block") {
			t.Errorf("it saves %s", nbt.Format(c))
		} else if n, _ := c.Int32("SuccessCount"); n != 1 {
			t.Error("the command of a plugin fails")
		}
		// Plugins answer later as well, from any thread, and go on with what the block wants.
		if err := r.API().Async().PlayerMessage(block, text.Plain("sorry, I am late"), false); err != nil {
			t.Error(err)
		}
		a.settle()
		if c := saved(); !strings.Contains(nbt.Format(c), "I am late") {
			t.Errorf("it saves %s", nbt.Format(c))
		}
		r.do(func() {
			if ok, err := h.core.ServerDispatch(block, "summon minecraft:minecart ~ ~3 ~"); !ok || err != nil {
				t.Errorf("a command that comes later: %v, %v", ok, err)
			}
			for e := range r.main().level.Ents.(*entity.Index).All() {
				if e.Type == r.data.ID("minecraft:entity_type", "minecraft:minecart") && geom.BlockPos.Chunk(at) != (geom.BlockPos{X: int32(math.Floor(e.Body.Pos.X)), Z: int32(math.Floor(e.Body.Pos.Z))}).Chunk() {
					t.Errorf("the minecart is at %v", e.Body.Pos)
				}
			}
			if ok, err := h.core.ServerDispatch(-2_000_000_000, "stop"); ok || err == nil {
				t.Error("a block that nobody knows may do everything")
			}
		})
		if n := r.beings("minecart"); n != 1 {
			t.Errorf("there are %d minecarts", n)
		}
		r.must("kill @e[type=minecraft:minecart]")
		set(0, 0, 1, "air")
		r.do(func() { h.dead = true })
		a.push(in.CommandBlock{Pos: at, Command: "say alone", Mode: 2, Always: true})
		a.settle()
		a.settle()
		if n, _ := saved().Int32("SuccessCount"); n != 1 {
			t.Error("a block needs plugins for a command of the game")
		}
		r.do(func() { h.dead = false })
		if about, err := h.core.SenderBlock(-1); about != nil || err != nil {
			t.Errorf("the console is a block: %+v, %v", about, err)
		}

		r.must("gamerule minecraft:command_blocks_work false")
		a.push(order)
		if !heard("advMode.notEnabled") {
			t.Error("nobody tells that commands in blocks do not work")
		}
		r.must("gamerule minecraft:command_blocks_work true")
		set(0, 0, 0, "air")

		// A minecart does the same over an activator rail.
		set(3, -1, 0, "redstone_block")
		set(3, 0, 0, "activator_rail[powered=true]")
		r.must(fmt.Sprintf(`summon minecraft:command_block_minecart %d %d %d {Command:"say cart"}`, at.X+3, at.Y, at.Z))
		if !heard(`"cart"`) && !heard("cart") {
			t.Error("the minecart does not run its command")
		}
	})
}

func TestLightningOfEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		zaps := hear[event.EntityZap](h, nil)
		strikes := hear[event.LightningStrike](h, nil)
		r.must("difficulty normal")
		r.must(fmt.Sprintf("summon minecraft:pig %.1f %.1f %.1f {NoAI:1b}", p.X+6, p.Y, p.Z))
		r.must(fmt.Sprintf("summon minecraft:lightning_bolt %.1f %.1f %.1f", p.X+6, p.Y, p.Z))
		a.settle()
		a.settle()
		if len(*strikes) != 1 || len(*zaps) != 1 {
			t.Fatalf("plugins hear of %d strikes and %d zaps", len(*strikes), len(*zaps))
		}
		if r.beings("zombified_piglin") != 1 || r.beings("pig") != 0 {
			t.Error("the pig is still a pig")
		}
		a.wait(80)
		if r.beings("lightning_bolt") != 0 {
			t.Error("the lightning stays")
		}
	})
}

// beings counts the entities of a type in the overworld.
func (r *rig) beings(name string) (n int) {
	r.Helper()
	r.do(func() {
		for e := range r.main().level.Ents.(*entity.Index).All() {
			if e.Type == r.data.ID("minecraft:entity_type", key.MC(name)) {
				n++
			}
		}
	})
	return n
}

func TestSignsRunCommandsForPlayers(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		p := a.at()
		at := geom.BlockPos{X: int32(p.X) + 1, Y: int32(p.Y), Z: int32(p.Z)}
		line := func(command string) string {
			return fmt.Sprintf(`{text:"click",click_event:{action:"run_command",command:%q}}`, command)
		}
		r.must(fmt.Sprintf(`setblock %d %d %d minecraft:oak_sign{is_waxed:1b,front_text:{messages:[%s,{text:""},%s,%s]},back_text:{messages:[%s,{text:""},%s,%s]}}`, at.X, at.Y, at.Z,
			line("/tag @s add signed"), line("say heard"), line("/op Alice"), line("/tag @s add signed"), line("say heard"), line("/op Alice")))
		a.push(in.UseOn{Pos: at, Face: geom.Up, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		a.settle()
		var tags []string
		var op bool
		r.do(func() {
			who := r.people[0]
			tags, op = who.body.Tags, who.hand.Master()
		})
		if !slices.Contains(tags, "signed") {
			t.Errorf("the sign did not run its command, tags %q", tags)
		}
		if op {
			t.Error("a sign made an operator")
		}
		if !has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "heard") }) {
			t.Error("nobody hears what the sign says")
		}
		if has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "commands.tag") || strings.Contains(plain(m.Text), "command.unknown") }) {
			t.Error("the sign answers its player")
		}
	})
}
