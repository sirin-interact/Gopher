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
			r.must(fmt.Sprintf(`setblock %d %d %d minecraft:oak_sign[rotation=8]{is_waxed:%v,front_text:{messages:[%s,"","",""]}}`, sign.X, sign.Y, sign.Z, waxed, line))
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
