package cmds

import (
	"fmt"
	"slices"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

// badges notes how beings are marked.
type badges struct {
	*game
	color int32
	style key.Key
	drawn []key.Key
	pigs  []*entity.Entity
}

func (b *badges) Waypoints(*tick.Level) (list []*entity.Entity) {
	for _, p := range b.online {
		list = append(list, p.Body())
	}
	return append(list, b.pigs...)
}

func (b *badges) SetIcon(e *entity.Entity, change func(*int32, *key.Key)) bool {
	color, style := b.color, b.style
	if change(&b.color, &b.style); color == b.color && style == b.style && !b.refuse {
		return true
	}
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

func TestListOfWaypoints(t *testing.T) {
	g := newGame()
	g.data.Reg["minecraft:command_argument_type"] = &registry.Registry{ByKey: map[key.Key]registry.ID{"minecraft:team_color": 0}}
	env, b := g.env(), &badges{game: g, color: -1}
	b.pigs = append(b.pigs, g.spawn(g.data.Reg["minecraft:entity_type"].ByKey["minecraft:pig"], 0, -0.5, 64, 7.5))
	env.Marks = b
	c := New(env)
	alice := g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	for _, line := range []string{"team add blues", "team modify blues color blue", "team join blues @e[type=pig]"} {
		c.Run(src, line)
	}
	for _, x := range []struct {
		color int32
		want  string
	}{{-1, "#FFFFFF"}, {0x00FF10, "#00FF10"}} {
		b.color, g.done = x.color, nil
		c.Run(src, "waypoint list")
		with, _ := alice.last.Value.(*nbt.Compound).List("with")
		parts, _ := with.Items[2].(*nbt.Compound).List("extra")
		var colors, ways []string
		for _, part := range parts.Items {
			color, _ := part.(*nbt.Compound).String("color")
			colors = append(colors, color)
			if click, ok := part.(*nbt.Compound).Compound("click_event"); ok {
				way, _ := click.String("command")
				ways = append(ways, way)
			}
		}
		same(t, "colors of Alice, the comma and a blue pig", colors, x.want, "gray", x.want)
		same(t, "ways", ways, "/execute in minecraft:overworld run tp @s 0 0 0", "/execute in minecraft:overworld run tp @s -1 64 7")
		same(t, "a list changes nothing", g.done)
	}
}
