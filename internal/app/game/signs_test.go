package game

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/block"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func TestSignsRunCommandsInEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, h *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		sign := geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 2}
		put := func(waxed bool, line string) {
			t.Helper()
			r.must(fmt.Sprintf(`setblock %d %d %d minecraft:oak_sign[rotation=8]{allow_op_features:1b,is_waxed:%v,front_text:{messages:[%s,"","",""]}}`, sign.X, sign.Y, sign.Z, waxed, line))
		}
		click := func() { a.push(in.UseOn{Pos: sign, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0.5}}); a.settle() }
		h.own = "warp shop"
		warped := 0
		h.run = func(int32) { warped++ }

		r.must("gamemode adventure Alice")
		put(true, `{text:"Diamond",click_event:{action:"run_command",command:"/give @s minecraft:diamond"}}`)
		if click(); a.count("diamond") != 1 {
			t.Errorf("a sign has given %d diamonds", a.count("diamond"))
		}
		put(true, `{text:"Stop",click_event:{action:"run_command",command:"op Alice"}}`)
		if click(); strings.Contains(strings.Join(r.log.lines, "\n"), "server operator") {
			t.Error("a sign makes operators")
		}
		put(true, `{text:"Shop",click_event:{action:"run_command",command:"warp shop"}}`)
		if click(); warped != 1 || !slices.Contains(h.lines, "sign: warp shop") {
			t.Errorf("the plugins got %q", h.lines)
		}
		put(true, `{text:"Wrong",click_event:{action:"run_command",command:"nonsense"}}`)
		complains := func() bool {
			return has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "command.unknown") })
		}
		if click(); complains() {
			t.Error("a sign says what is wrong with it although nobody wants that")
		}
		r.do(func() { r.main().settings.ToldSigns = true })
		if click(); !complains() || has(a, func(m *out.SystemChat) bool { return strings.Contains(plain(m.Text), "commands.give") }) {
			t.Error("a sign does not say what is wrong with it, or more than that")
		}
		put(false, `{text:"Read",click_event:{action:"show_dialog",dialog:{type:"minecraft:notice",title:"Hello"}}}`)
		if click(); !has(a, func(m *out.Dialog) bool { return m.Body != nil }) {
			t.Error("a sign shows no dialog")
		}
		if has(a, func(*out.OpenSign) bool { return true }) {
			t.Error("a sign with commands opens its editor")
		}
		r.must("gamemode survival Alice")
		put(false, `"plain"`)
		if click(); !has(a, func(*out.OpenSign) bool { return true }) {
			t.Error("a plain sign does not open")
		}
	})
}

// Texts on signs and in books on lecterns are filled in from where they are.
func TestTextsOfBlocksInEveryVersion(t *testing.T) {
	eachRealVersion(t, func(t *testing.T, r *rig, _ *host) {
		a := r.join("Alice")
		at := block.At(a.at())
		sign, lectern := geom.BlockPos{X: at.X, Y: at.Y, Z: at.Z + 2}, geom.BlockPos{X: at.X + 1, Y: at.Y, Z: at.Z + 2}
		r.must(`data merge storage a:b {x:"stored"}`)
		r.must(fmt.Sprintf(`setblock %d %d %d minecraft:oak_sign{allow_op_features:1b,front_text:{messages:[{nbt:"x",storage:"a:b"},{selector:"@p"},"",""]}}`, sign.X, sign.Y, sign.Z))
		said := r.run(fmt.Sprintf("data get block %d %d %d front_text", sign.X, sign.Y, sign.Z))
		if !strings.Contains(said, "stored") || !strings.Contains(said, "Alice") || strings.Contains(said, "selector:") {
			t.Errorf("the sign says %s", said)
		}
		r.must(fmt.Sprintf("setblock %d %d %d minecraft:lectern", lectern.X, lectern.Y, lectern.Z))
		r.must(`item replace entity Alice weapon.mainhand with minecraft:written_book[written_book_content={title:"T",author:"A",pages:[{nbt:"x",storage:"a:b"}]}] 1`)
		a.push(in.UseOn{Pos: lectern, Face: geom.North, Cursor: [3]float32{0.5, 0.5, 0.5}})
		a.settle()
		if said = r.run(fmt.Sprintf("data get block %d %d %d Book", lectern.X, lectern.Y, lectern.Z)); !strings.Contains(said, "stored") || !strings.Contains(said, "resolved: 1b") {
			t.Errorf("the book on the lectern is %s", said)
		}
	})
}
