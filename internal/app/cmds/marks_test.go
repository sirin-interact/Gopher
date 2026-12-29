package cmds

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// badges notes how beings are marked.
type badges struct {
	*game
	color int32
	style key.Key
	drawn []key.Key
}

func (b *badges) Waypoints(*tick.Level) (list []*entity.Entity) {
	for _, p := range b.online {
		list = append(list, p.Body())
	}
	return list
}

func (b *badges) SetIcon(e *entity.Entity, change func(*int32, *key.Key)) bool {
	change(&b.color, &b.style)
	b.note("%d %06x %s", e.ID, b.color, b.style)
	return !b.refuse
}

func (*badges) Tint(color uint8) int32 { return int32(color) << 16 }

func (b *badges) PostEffects(Player) []key.Key { return b.drawn }
func (b *badges) SetPostEffects(p Player, list []key.Key) {
	b.drawn = list
	b.note("%s draws %s", p.Login(), fmt.Sprint(list))
}

func TestMarks(t *testing.T) {
	g := newGame()
	g.data.Reg["minecraft:command_argument_type"] = &registry.Registry{ByKey: map[key.Key]registry.ID{"minecraft:team_color": 0}}
	env := g.env()
	env.Display, env.Marks = screen{g}, &badges{game: g, color: -1}
	c := New(env)
	alice := g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	for _, x := range []struct {
		line, answer string
		done         []string
	}{
		{"transfer next.example", "commands.transfer.success.single(Alice, next.example, 25565)", []string{"Alice: to next.example:25565"}},
		{"transfer 'next.example' 25566 @a", "commands.transfer.success.single(Alice, next.example, 25566)", []string{"Alice: to next.example:25566"}},
		{"transfer next.example 0", "argument.integer.low", nil},
		{"waypoint list", "commands.waypoint.list.success(1, minecraft:overworld, Alice)", nil},
		{"waypoint modify Alice color red", "commands.waypoint.modify.color(red)", []string{"1 0c0000 "}},
		{"waypoint modify Alice color hex a1B", "commands.waypoint.modify.color(AA11BB)", []string{"1 aa11bb "}},
		{"waypoint modify Alice color hex 12", "argument.hexcolor.invalid(12)", nil},
		{"waypoint modify Alice style set a:b", "commands.waypoint.modify.style", []string{"1 aa11bb a:b"}},
		{"waypoint modify Alice color reset", "commands.waypoint.modify.color.reset", []string{"1 -00001 a:b"}},
		{"waypoint modify Alice style reset", "commands.waypoint.modify.style", []string{"1 -00001 "}},
		{"posteffect list Alice", "commands.posteffect.list.empty(Alice)", nil},
		{"posteffect add Alice invert", "commands.posteffect.add.success.single(minecraft:invert, Alice)", []string{"Alice draws [minecraft:invert]"}},
		{"posteffect add Alice invert", "commands.posteffect.add.failed", nil},
		{"posteffect list Alice", "commands.posteffect.list.success(Alice, 1, minecraft:invert)", nil},
		{"posteffect remove Alice spider", "commands.posteffect.remove.failed", nil},
		{"posteffect clear Alice", "commands.posteffect.clear.success.single(Alice)", []string{"Alice draws []"}},
	} {
		c.Run(src, x.line)
		if said := alice.said(); len(said) == 0 || said[0] != x.answer {
			t.Errorf("%s says %q, want %q", x.line, said, x.answer)
		}
		if !slices.Equal(g.done, x.done) {
			t.Errorf("%s does %q, want %q", x.line, g.done, x.done)
		}
		g.done = nil
	}
	g.refuse = true
	c.Run(src, "waypoint modify Alice color reset")
	same(t, "something without a waypoint", alice.said(), "argument.waypoint.invalid")
}
