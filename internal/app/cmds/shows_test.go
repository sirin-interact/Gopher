package cmds

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// screen notes what players are shown.
type screen struct{ *game }

func (s screen) ShowAll(to []Player, m out.Message) {
	for _, p := range to {
		s.Show(p, m)
	}
}

func (s screen) Show(p Player, m out.Message) {
	said := ""
	switch m := m.(type) {
	case *out.Title:
		for name, t := range map[string]*text.Text{"title": m.Title, "subtitle": m.Subtitle} {
			if t != nil {
				said = name + " " + lang.Plain(*t)
			}
		}
		if said == "" {
			said = fmt.Sprintf("times %v %d %d %d clear %v reset %v", m.Times, m.In, m.Stay, m.Out, m.Clear, m.Reset)
		}
	case *out.ActionBar:
		said = "bar " + lang.Plain(m.Text)
	case *out.Sound:
		said = fmt.Sprintf("sound %s %d at %v volume %v pitch %v", m.Name, m.Source, m.At, m.Volume, m.Pitch)
	case *out.StopSound:
		said = fmt.Sprintf("silence %d %s", m.Source, m.Name)
	case *out.Particles:
		said = fmt.Sprintf("particles %d x%d at %v spread %v speed %v force %v", m.Type, m.Count, m.At, m.Spread, m.Speed, m.Force)
	case *out.Transfer:
		said = fmt.Sprintf("to %s:%d", m.Host, m.Port)
	case *out.BossBar:
		said = fmt.Sprintf("boss %d %s %v %d %d", m.Op, lang.Plain(m.Title), m.Value, m.Color, m.Style)
	}
	s.note("%s: %s", p.Login(), said)
}

// fitness notes what happens to beings.
type fitness struct {
	*game
	values map[registry.ID]float64
	mods   []out.Modifier
}

func (f *fitness) Hurt(e *entity.Entity, damage registry.ID, amount float32, at *geom.Vec3, direct, by *entity.Entity) bool {
	f.note("hurt %d by %d with %d for %v", e.ID, by.ID, damage, amount)
	return !f.refuse
}

func (f *fitness) Attributes(e *entity.Entity) Attributes {
	if e.Type > 3 {
		return nil
	}
	return f
}

func (f *fitness) Ride(rider, vehicle *entity.Entity) bool {
	rider.Vehicle, vehicle.Riders = vehicle.ID, append(vehicle.Riders, rider.ID)
	return !f.refuse
}

func (f *fitness) Dismount(rider *entity.Entity) bool { rider.Vehicle = 0; return true }

func (f *fitness) Value(id registry.ID) float64 { return f.values[id] + 1 }
func (f *fitness) Base(id registry.ID) float64  { return f.values[id] }

func (f *fitness) SetBase(id registry.ID, v float64)    { f.values[id] = v }
func (f *fitness) Modifiers(registry.ID) []out.Modifier { return f.mods }
func (f *fitness) Unmodify(_ registry.ID, name key.Key) {
	f.mods = slices.DeleteFunc(f.mods, func(m out.Modifier) bool { return m.Key == name })
}
func (f *fitness) Modify(_ registry.ID, m out.Modifier, _ bool) { f.mods = append(f.mods, m) }

// stageGame is a game whose commands reach the screens and the bodies of players.
func stageGame() (*game, *Commands) {
	g := newGame()
	for _, r := range []*registry.Registry{reg("attribute", "max_health", "armor"), reg("particle_type", "flame", "dust"), reg("sound_event", "entity.pig.ambient"), reg("damage_type", "generic", "magic")} {
		g.data.Reg[r.Name] = r
	}
	for i := range 4 {
		g.data.Entities[i].Attributes = map[registry.ID]float64{0: 20}
	}
	env := g.env()
	env.Bars = nil
	env.Display, env.Beings = screen{g}, &fitness{game: g, values: map[registry.ID]float64{0: 20}}
	env.Check = func(m out.Message) error {
		if p, ok := m.(*out.Particles); ok && p.Type == 1 && !p.Options.(*nbt.Compound).Has("scale") {
			return fmt.Errorf("encode: %w", errors.New("field scale is missing"))
		}
		return nil
	}
	env.DefaultMode = func(mode uint8) { g.note("default mode %d", mode) }
	return g, New(env)
}

func TestForcedModes(t *testing.T) {
	g, _ := stageGame()
	alice := g.join("Alice", 0, 0, 0, 4)
	env, forced := g.env(), -1
	env.DefaultMode = func(uint8) { forced = 0 }
	run := func(want int) {
		t.Helper()
		if n, ok := New(env).Run(PlayerSource(alice, g.levels[0]), "defaultgamemode creative"); n != want || !ok {
			t.Errorf("returned %d, %v instead of %d", n, ok, want)
		}
	}
	run(0)
	env.ForceMode = func(mode uint8) int {
		if forced++; mode != 1 || forced != 1 {
			t.Errorf("mode %d, call %d after the default mode", mode, forced)
		}
		return 7
	}
	run(7)
}

func TestShows(t *testing.T) {
	g, c := stageGame()
	alice, bob := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 20, 0, 0, 0)
	bob.body.Extra = compound("{kills:7}")
	src := PlayerSource(alice, g.levels[0])
	for _, x := range []struct {
		line, answer string
		shown        []string
	}{
		{`title @a title {"text":"big"}`, "commands.title.show.title.multiple(2)", []string{"Alice: title big", "Bob: title big"}},
		{`title Bob subtitle ["a","b"]`, "commands.title.show.subtitle.single(Bob)", []string{"Bob: subtitle ab"}},
		{`title Bob actionbar {"score":{"name":"Bob","objective":"kills"}}`, "commands.title.show.actionbar.single(Bob)", []string{"Bob: bar 7"}},
		{"title Bob times 1s 5 10t", "commands.title.times.single(Bob)", []string{"Bob: times true 20 5 10 clear false reset false"}},
		{"title Bob clear", "commands.title.cleared.single(Bob)", []string{"Bob: times false 0 0 0 clear true reset false"}},
		{"title Bob reset", "commands.title.reset.single(Bob)", []string{"Bob: times false 0 0 0 clear true reset true"}},
		{"playsound entity.pig.ambient", "commands.playsound.success.single(minecraft:entity.pig.ambient, Alice)", []string{"Alice: sound minecraft:entity.pig.ambient 0 at {0 0 0} volume 1 pitch 1"}},
		{"playsound my:sound block Bob ~ ~ ~", "commands.playsound.failed", nil},
		{"playsound my:sound block Bob ~ ~ ~ 2 0.5", "commands.playsound.success.single(my:sound, Bob)", []string{"Bob: sound my:sound 4 at {0 0 0} volume 2 pitch 0.5"}},
		{"playsound my:sound block Bob ~ ~ ~ 1 1 0.3", "commands.playsound.success.single(my:sound, Bob)", []string{"Bob: sound my:sound 4 at {18 0 0} volume 0.3 pitch 1"}},
		{"stopsound Bob", "commands.stopsound.success.sourceless.any", []string{"Bob: silence -1 "}},
		{"stopsound Bob * my:sound", "commands.stopsound.success.sourceless.sound(my:sound)", []string{"Bob: silence -1 my:sound"}},
		{"stopsound Bob music my:sound", "commands.stopsound.success.source.sound(my:sound, music)", []string{"Bob: silence 1 my:sound"}},
		{"particle flame", "commands.particle.success(minecraft:flame)", []string{"Alice: particles 0 x0 at {0 0 0} spread [0 0 0] speed 0 force false", "Bob: particles 0 x0 at {0 0 0} spread [0 0 0] speed 0 force false"}},
		{"particle dust{scale:1f} 60 0 0 1 2 3 0.5 9 force Bob", "commands.particle.success(minecraft:dust)", []string{"Bob: particles 1 x9 at {60.5 0 0.5} spread [1 2 3] speed 0.5 force true"}},
		{"particle flame 60 0 0", "commands.particle.failed", nil},
		{"particle nothing", "particle.notFound(minecraft:nothing)", nil},
		{"particle dust{color:1}", "particle.invalidOptions(field scale is missing)", nil},
		{"particle dust", "particle.invalidOptions(field scale is missing)", nil},
		{"defaultgamemode creative", "commands.defaultgamemode.success(gameMode.creative)", []string{"default mode 1"}},
	} {
		c.Run(src, x.line)
		if said := alice.said(); len(said) == 0 || said[0] != x.answer {
			t.Errorf("%s says %q, want %q", x.line, said, x.answer)
		}
		if !slices.Equal(g.done, x.shown) {
			t.Errorf("%s shows\n%q, want\n%q", x.line, g.done, x.shown)
		}
		g.done = nil
	}
	c.Run(src, `tellraw @a ["a",{"text":"b","bold":true},[{"selector":"Bob"}]]`)
	same(t, "tellraw with a list", bob.said(), "abBob")
	alice.said()
	c.Run(src, `tellraw @a ["a",{"bold":true}]`)
	if said := alice.said(); len(said) == 0 || !strings.HasPrefix(said[0], "argument.component.invalid") {
		t.Errorf("a text without content: %q", said)
	}
	c.Run(src, `tellraw @a {"text":"hi ","extra":[{"selector":"@a"}]}`)
	same(t, "tellraw", bob.said(), "hi Alice, Bob")
	same(t, "tellraw", alice.said(), "hi Alice, Bob")
}

func TestTextsAboutData(t *testing.T) {
	g, c := stageGame()
	alice, bob := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 20, 0, 0, 0)
	g.addObjectives()
	alice.body.Extra, bob.body.Extra = compound("{kills:3}"), compound("{kills:9}")
	g.setScore("#timer", "kills", 42)
	src := PlayerSource(alice, g.levels[0])
	c.Run(src, `data merge storage a:b {n:5,name:"Zoe",list:["x","y"],said:{text:"deep ",extra:[{score:{name:"#timer",objective:"kills"}}]}}`)
	alice.said()
	for text, want := range map[string]string{
		`{"score":{"name":"#timer","objective":"kills"}}`:                             "42",
		`{"score":{"name":"nobody","objective":"kills"}}`:                             "",
		`{"score":{"name":"@s","objective":"kills"}}`:                                 "3",
		`{"score":{"name":"*","objective":"kills"}}`:                                  "9",
		`{"nbt":"n","storage":"a:b"}`:                                                 "5",
		`{"nbt":"name","storage":"a:b"}`:                                              `"Zoe"`,
		`{"nbt":"list[]","storage":"a:b"}`:                                            `"x", "y"`,
		`{"nbt":"list[]","storage":"a:b","separator":" and "}`:                        `"x" and "y"`,
		`{"nbt":"said","storage":"a:b","interpret":true}`:                             "deep 42",
		`{"nbt":"none","storage":"a:b"}`:                                              "",
		`{"nbt":"Pos[0]","entity":"Bob"}`:                                             "20.0d",
		`{"nbt":"Items[0].id","block":"0 0 0"}`:                                       "",
		`{"selector":"@a","separator":"/"}`:                                           "Alice/Bob",
		`{"selector":"@a","extra":["!"]}`:                                             "Alice, Bob!",
		`{"text":"","hover_event":{"action":"show_text","value":{"selector":"Bob"}}}`: "",
	} {
		bob.said()
		c.Run(src, "tellraw Bob "+text)
		same(t, text, bob.said(), want)
	}
	c.Run(src, `tellraw @a {"score":{"name":"*","objective":"kills"}}`)
	same(t, "everybody reads his own", append(alice.said(), bob.said()...), "3", "9")
}

// TestDataInTexts compares whole texts with those of the official servers.
func TestDataInTexts(t *testing.T) {
	const gold, red = `color:"gold"`, `color:"red"`
	for _, x := range []struct{ part, old, now string }{
		{`nbt:"s"`, `{text:"Zoe"}`, `{text:"",extra:[{text:'"'},{text:"Zoe",color:"green"},{text:'"'}]}`},
		{`nbt:"s",plain:true`, `{text:"Zoe"}`, `{text:"",extra:[{text:'"Zoe"'}]}`},
		{`nbt:"s",interpret:true`, `{text:"Zoe"}`, `{text:"Zoe"}`},
		{`nbt:"b"`, `{text:"3b"}`, `{text:"",extra:[{text:"3",` + gold + `},{text:"b",` + red + `}]}`},
		{`nbt:"c"`, `{text:'{a:"z",b:1b}'}`, `{text:"",extra:[{text:"{"},{text:"a",color:"aqua"},{text:': "'},{text:"z",color:"green"},{text:'", '},{text:"b",color:"aqua"},{text:": "},{text:"1",` + gold + `},{text:"b",` + red + `},{text:"}"}]}`},
		{`nbt:"c",plain:true`, `{text:'{a:"z",b:1b}'}`, `{text:"",extra:[{text:'{a: "z", b: 1b}'}]}`},
		{`nbt:"bytes"`, `{text:"[B;1B]"}`, `{text:"",extra:[{text:"["},{text:"B",` + red + `},{text:"; "},{text:"1",` + gold + `},{text:"b",` + red + `},{text:"]"}]}`},
		{`nbt:"b",color:"blue"`, `{color:"blue",text:"3b"}`, `{color:"blue",text:"",extra:[{text:"3",` + gold + `},{text:"b",` + red + `}]}`},
		{`nbt:"list[]",plain:true`, `{text:"",extra:[{text:"1"},{text:", "},{text:"2"}]}`, `{text:"",extra:[{text:"",extra:[{text:"1"}]},{text:", "},{text:"",extra:[{text:"2"}]}]}`},
		{`nbt:"many[]",interpret:true`, `{text:"",extra:[{text:"a"},{text:", "},{text:"b",bold:1b}]}`, `{text:"",extra:[{text:"a"},{text:", "},{text:"b",bold:1b}]}`},
		{`nbt:"said",interpret:true`, `{text:'{"text":"deep"}'}`, `{text:'{"text":"deep"}'}`}, // it is no JSON any more
		{`nbt:"b",interpret:true`, `{text:""}`, `{text:""}`},                                  // no text, which clients would not take
		{`nbt:"c",interpret:true`, `{text:""}`, `{text:""}`},
	} {
		for protocol, want := range map[int32]string{protocol26_1 - 1: x.old, protocol26_1: x.now} {
			g, c := stageGame()
			g.data.Version.Protocol = protocol
			alice := g.join("Alice", 0, 0, 0, 4)
			c.Run(PlayerSource(alice, g.levels[0]), `data merge storage a:b {s:"Zoe",b:3b,c:{b:1b,a:"z"},bytes:[B;1b],list:[1,2],many:[{text:"a"},{text:"b",bold:true}],said:'{"text":"deep"}'}`)
			part, err := nbt.Parse(`{storage:"a:b",` + x.part + `}`)
			if err != nil {
				t.Fatal(err)
			}
			if got := nbt.Format(c.Resolve(part, alice.body, g.levels[0])); got != want {
				t.Errorf("%s in protocol %d: %s, want %s", x.part, protocol, got, want)
			}
		}
	}
}

func TestTextsThatNameThemselves(t *testing.T) {
	g, c := stageGame()
	alice := g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	c.Run(src, `data merge storage a:b {x:[{text:"a"},{nbt:"x[]",storage:"a:b",interpret:1b},{nbt:"x[]",storage:"a:b",interpret:1b}]}`)
	alice.said()
	done := make(chan struct{})
	go func() {
		c.Run(src, `tellraw @a [{"nbt":"x[]","storage":"a:b","interpret":true},{"selector":"@s"}]`)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the text never ends")
	}
	if said := alice.said(); len(said) != 1 || len(said[0]) > 1<<20 {
		t.Errorf("%d texts", len(said))
	}
}

func TestBossBars(t *testing.T) {
	g, c := stageGame()
	alice := g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	for _, x := range []struct {
		line, answer string
		shown        []string
	}{
		{`bossbar add x:y "Boss"`, "commands.bossbar.create.success(chat.square_brackets(Boss))", nil},
		{`bossbar add x:y "Boss"`, "commands.bossbar.create.failed(x:y)", nil},
		{"bossbar set x:y max 50", "commands.bossbar.set.max.success(chat.square_brackets(Boss), 50)", nil},
		{"bossbar set x:y players @a", "commands.bossbar.set.players.success.some(chat.square_brackets(Boss), 1, Alice)", []string{"Alice: boss 0 Boss 0 6 0"}},
		{"bossbar set x:y players @a", "commands.bossbar.set.players.unchanged", nil},
		{"bossbar set x:y value 25", "commands.bossbar.set.value.success(chat.square_brackets(Boss), 25)", []string{"Alice: boss 2 Boss 0.5 6 0"}},
		{"bossbar set x:y value 25", "commands.bossbar.set.value.unchanged", nil},
		{"bossbar set x:y color red", "commands.bossbar.set.color.success(chat.square_brackets(Boss))", []string{"Alice: boss 4 Boss 0.5 2 0"}},
		{"bossbar set x:y style notched_10", "commands.bossbar.set.style.success(chat.square_brackets(Boss))", []string{"Alice: boss 4 Boss 0.5 2 2"}},
		{"bossbar set x:y visible false", "commands.bossbar.set.visible.success.hidden(chat.square_brackets(Boss))", []string{"Alice: boss 1 Boss 0.5 2 2"}},
		{"bossbar set x:y name \"New\"", "commands.bossbar.set.name.success(chat.square_brackets(New))", nil},
		{"bossbar set x:y visible true", "commands.bossbar.set.visible.success.visible(chat.square_brackets(New))", []string{"Alice: boss 0 New 0.5 2 2"}},
		{"bossbar get x:y value", "commands.bossbar.get.value(chat.square_brackets(New), 25)", nil},
		{"bossbar get x:y players", "commands.bossbar.get.players.some(chat.square_brackets(New), 1, Alice)", nil},
		{"bossbar list", "commands.bossbar.list.bars.some(1, chat.square_brackets(New))", nil},
		{"bossbar get x:z value", "commands.bossbar.unknown(x:z)", nil},
	} {
		c.Run(src, x.line)
		same(t, x.line, alice.said(), x.answer)
		if !slices.Equal(g.done, x.shown) {
			t.Errorf("%s shows %q, want %q", x.line, g.done, x.shown)
		}
		g.done = nil
	}
	c.Run(src, "execute store result bossbar x:y value run xp query Alice levels")
	g.did(t, "Alice: boss 2 New 0 2 2")
	c.Welcome(alice)
	g.did(t, "Alice: boss 0 New 0 2 2")
	alice.said()
	c.Run(src, "bossbar remove x:y")
	g.did(t, "Alice: boss 1 New 0 2 2")
	alice.said()
	c.Run(src, "bossbar list")
	same(t, "nothing left", alice.said(), "commands.bossbar.list.bars.none")

	change := func(what string, want ...string) {
		t.Helper()
		if !c.ChangeBar("x:p", compound(what)) {
			t.Errorf("%s has failed", what)
		}
		g.did(t, want...)
	}
	me := nbt.Format(entity.UUID(alice.body.UUID).Ints())
	if c.ChangeBar("x:p", compound(`{Name:"none"}`)) || c.Bar("x:p") != nil || c.RemoveBar("x:p") {
		t.Error("there is a bar that nobody has made")
	}
	change(`{Fresh:1b,Name:"Mine",Color:"red",Overlay:"notched_6",Progress:0.3d}`)
	change("{Come:["+me+"]}", "Alice: boss 0 Mine 0.3 2 1")
	change("{Progress:0.35d}", "Alice: boss 2 Mine 0.35 2 1")
	change("{Visible:0b}", "Alice: boss 1 Mine 0.35 2 1")
	change(`{Name:"Hidden"}`)
	change("{Visible:1b}", "Alice: boss 0 Hidden 0.35 2 1")
	c.Run(src, "bossbar get x:p value")
	c.Run(src, "bossbar set x:p value 70")
	same(t, "a bar of a plugin", alice.said(), "commands.bossbar.get.value(chat.square_brackets(Hidden), 35)", "commands.bossbar.set.value.success(chat.square_brackets(Hidden), 70)")
	g.did(t, "Alice: boss 2 Hidden 0.7 2 1")
	if full, _ := c.Bar("x:p").Float64("Progress"); float32(full) != 0.7 || !slices.Equal(c.Bars(), []key.Key{"x:p"}) {
		t.Errorf("the bar is %s", nbt.Format(c.Bar("x:p")))
	}
	change("{Go:["+me+"]}", "Alice: boss 1 Hidden 0.7 2 1")
	change("{Players:["+me+"]}", "Alice: boss 0 Hidden 0.7 2 1")
	change(`{Fresh:1b,Name:"New"}`, "Alice: boss 1 Hidden 0.7 2 1")
	if !c.RemoveBar("x:p") || len(c.Bars()) != 0 {
		t.Error("the bar is still there")
	}
}

func TestPlayersCarryOthersWhenTheOwnerWantsIt(t *testing.T) {
	g, c := stageGame()
	c.Reconfigure(false, nil, Ways{RidePlayers: true})
	alice := g.join("Alice", 0, 0, 0, 4)
	g.spawn(0, 0, 5, 0, 0)
	c.Run(PlayerSource(alice, g.levels[0]), "ride @e[type=cow,limit=1] mount Alice")
	same(t, "answer", alice.said(), "commands.ride.mount.success(entity.minecraft.cow, Alice)")
}

// Only players are put where they are, as somebody has to tell them.
func TestRotatedBeingsStay(t *testing.T) {
	g, c := stageGame()
	alice, cow := g.join("Alice", 0, 0, 0, 4), g.spawn(0, 0, 5, 0, 0)
	src := PlayerSource(alice, g.levels[0])
	for line, did := range map[string]string{
		"rotate @e[type=cow,limit=1] 90 10": "look %d 90 10", "rotate @e[type=cow,limit=1] facing 5.0 0 5.0": "look %d 0 0", "data merge entity @e[type=cow,limit=1] {Rotation:[30f,20f]}": "look %d 30 20",
		"data merge entity @e[type=cow,limit=1] {Rotation:[30f,20f],Pos:[6d,0d,0d]}": "teleport %d relative 0", "tp @e[type=cow,limit=1] 5 0 0 90 10": "teleport %d relative 0",
	} {
		cow.Body.Pos, cow.Body.Rot, g.done = geom.Vec3{X: 5}, geom.Rot{}, nil
		c.Run(src, line)
		g.did(t, fmt.Sprintf(did, cow.ID))
	}
	c.Run(src, "rotate Alice 90 10")
	g.did(t, fmt.Sprintf("teleport %d relative 231", alice.body.ID))

	g.data.Entities[cow.Type].Classes = []string{"HangingEntity"} // its data says where it looks
	g.done = nil
	c.Run(src, "data merge entity @e[type=cow,limit=1] {Rotation:[40f,20f]}")
	g.did(t)
	c.Run(src, "rotate @e[type=cow,limit=1] 50 10")
	g.did(t, fmt.Sprintf("look %d 50 10", cow.ID))
}

func TestBeings(t *testing.T) {
	g, c := stageGame()
	alice, cow := g.join("Alice", 0, 0, 0, 4), g.spawn(0, 0, 5, 0, 0)
	src := PlayerSource(alice, g.levels[0])
	for _, x := range [][2]string{
		{"tag @e add a", "commands.tag.add.success.multiple(a, 2)"}, {"tag Alice add a", "commands.tag.add.failed"},
		{"tag Alice list", "commands.tag.list.single.success(Alice, 1, a)"}, {"tag @e list", "commands.tag.list.multiple.success(2, 1, a)"},
		{"tag Alice remove a", "commands.tag.remove.success.single(a, Alice)"}, {"tag Alice list", "commands.tag.list.multiple.empty(0)"},
		{"tag Alice remove a", "commands.tag.remove.failed"}, {"random value 5..4", "argument.range.swapped"}, {"random value 5", "commands.random.error.range_too_small"},
		{"random value 0..", "commands.random.error.range_too_large"}, {"rotate Alice 90 10", "commands.rotate.success(Alice)"},
		{"damage Alice 3 magic by @e[type=cow,limit=1]", "commands.damage.success(3.0, Alice)"},
		{"ride Alice mount @e[type=cow,limit=1]", "commands.ride.mount.success(Alice, entity.minecraft.cow)"},
		{"ride @e[type=cow,limit=1] mount Alice", "commands.ride.mount.failure.cant_ride_players"},
		{"ride Alice dismount", "commands.ride.dismount.success(Alice, entity.minecraft.cow)"}, {"ride Alice dismount", "commands.ride.not_riding(Alice)"},
		{"ride @e[type=cow,limit=1] mount @e[type=cow,limit=1]", "commands.ride.mount.failure.loop"},
		{"attribute Alice max_health get 2", "commands.attribute.value.get.success(attribute.name.max_health, Alice, 21.0)"},
		{"attribute Alice max_health base set 30.5", "commands.attribute.base_value.set.success(attribute.name.max_health, Alice, 30.5)"},
		{"attribute Alice max_health base get", "commands.attribute.base_value.get.success(attribute.name.max_health, Alice, 30.5)"},
		{"attribute Alice max_health base reset", "commands.attribute.base_value.reset.success(attribute.name.max_health, Alice, 20.0)"},
		{"attribute Alice armor get", "commands.attribute.failed.no_attribute(Alice, attribute.name.armor)"},
		{"attribute Alice max_health modifier add a:b 1 add_value", "commands.attribute.modifier.add.success(a:b, attribute.name.max_health, Alice)"},
		{"attribute Alice max_health modifier add a:b 1 add_value", "commands.attribute.failed.modifier_already_present(a:b, attribute.name.max_health, Alice)"},
		{"attribute Alice max_health modifier value get a:b", "commands.attribute.modifier.value.get.success(a:b, attribute.name.max_health, Alice, 1.0)"},
		{"attribute Alice max_health modifier remove a:b", "commands.attribute.modifier.remove.success(a:b, attribute.name.max_health, Alice)"},
		{"attribute Alice max_health modifier remove a:b", "commands.attribute.failed.no_modifier(attribute.name.max_health, Alice, a:b)"},
		{"clone 1 1 1 2 1 2 1 1 1", "commands.clone.overlap"}, {"clone 1 1 1 2 1 2 5 1 5", "commands.clone.success(4)"}, {"clone 1 1 1 2 1 2 5 1 5 masked", "commands.clone.failed"},
		{"setblock 1 1 1 stone", "commands.setblock.success(1, 1, 1)"}, {"clone 1 1 1 2 1 2 5 1 5", "commands.clone.success(4)"}, {"clone 1 1 1 2 1 2 5 1 5 masked", "commands.clone.success(1)"},
		{"clone 5 1 5 5 1 5 5 2 5 filtered dirt", "commands.clone.failed"}, {"clone 5 1 5 5 1 5 6 1 5 masked move", "commands.clone.success(1)"},
		{"clone 0 0 0 9 9 9 0 11 0", "commands.clone.toobig(100, 1000)"},
		{"clone 6 1 5 6 1 5 to the_nether 6 1 5 strict", "commands.clone.success(1)"}, {"clone from the_nether 6 1 5 6 1 5 to overworld 7 1 5 strict masked move", "commands.clone.success(1)"},
		{"clone from the_nether 6 1 5 6 1 5 8 1 5", "commands.clone.success(1)"}, {"clone 6 1 5 6 1 5 to a:b 6 1 5", "argument.dimension.invalid(a:b)"},
	} {
		c.Run(src, x[0])
		said := alice.said()
		if len(said) == 0 || said[0] != x[1] {
			t.Errorf("%s says %q, want %q", x[0], said, x[1])
		}
	}
	alice.body.Tags = []string{"red", "blue"}
	same(t, "completion", c.Complete("tag Alice remove b"), "tag Alice remove blue")
	equal(t, "yaw", alice.body.Body.Rot.Yaw, 90)
	same(t, "tags of the cow", cow.Tags, "a")
	for at, want := range map[geom.BlockPos]registry.State{{X: 1, Y: 1, Z: 1}: 1, {X: 5, Y: 1, Z: 5}: 0, {X: 6, Y: 1, Z: 5}: 1, {X: 7, Y: 1, Z: 5}: 1} {
		s, _ := g.levels[0].Blocks.Get(at)
		equal(t, fmt.Sprint("block at ", at), s, want)
	}
	if !slices.ContainsFunc(g.done, func(s string) bool {
		return strings.HasPrefix(s, fmt.Sprintf("hurt %d by %d with 1 for 3", alice.body.ID, cow.ID))
	}) {
		t.Errorf("no damage in %q", g.done)
	}
}

func TestReplaceItems(t *testing.T) {
	g, c := stageGame()
	alice, cow := g.join("Alice", 0, 0, 0, 4), g.spawn(0, 0, 5, 0, 0)
	src := PlayerSource(alice, g.levels[0])
	c.Run(src, "setblock 1 1 1 chest")
	alice.said()
	for _, x := range [][2]string{
		{"item replace entity Alice hotbar.3 with stone 5", "commands.item.entity.replace.success.single.known_item(1, Alice, chat.square_brackets(block.minecraft.stone))"},
		{"item replace entity @e weapon.mainhand from entity Alice hotbar.3", "commands.item.entity.replace.success.multiple(2)"},
		{"item replace block 1 1 1 container.4 from entity Alice hotbar.3", "commands.item.block.replace.success(1, 1, 1, 1)"},
		{"item replace block 1 1 1 container.30 with dirt", "commands.item.target.no_such_slot(container.30)"},
		{"item replace block 1 1 2 container.0 with dirt", "commands.item.target.not_a_container(1, 1, 2)"},
		{"item replace entity Alice armor.head from block 1 1 1 container.50", "commands.item.source.no_such_slot(container.50)"},
		{"item replace entity Alice hotbar.3 with stone 65", "arguments.item.overstacked(minecraft:stone, 64)"}, {"item fill entity Alice hotbar.3 with diamond_sword 2", "arguments.item.overstacked(minecraft:diamond_sword, 1)"},
		{"item replace block 1 1 2 container.0 with air 2", "arguments.item.overstacked(minecraft:air, 1)"}, {"item replace entity Alice hotbar.4 with stone[max_stack_size=5] 5", "commands.item.entity.replace.success.single.known_item(1, Alice, chat.square_brackets(block.minecraft.stone))"},
		{"item replace entity Alice hotbar.3 with air", "commands.item.entity.replace.success.single.known_item(1, Alice, chat.square_brackets(block.minecraft.air))"},
		{"item fill entity Alice hotbar.* with stone", "commands.item.entity.replace.success.single.known_item(9, Alice, chat.square_brackets(block.minecraft.stone))"},
		{"item override entity Alice hotbar.* with air", "commands.item.entity.replace.success.single.known_item(9, Alice, chat.square_brackets(block.minecraft.air))"},
	} {
		c.Run(src, x[0])
		said := alice.said()
		if len(said) == 0 || said[0] != x[1] {
			t.Errorf("%s says %q, want %q", x[0], said, x[1])
		}
	}
	stone := item.Stack{Item: 1, Count: 5}
	held, _ := g.Slot(cow, 98)
	equal(t, "hand of the cow", held, stone)
	equal(t, "chest", g.chest(0, geom.BlockPos{X: 1, Y: 1, Z: 1}).Get(4), stone)
	equal(t, "slot of Alice", alice.bag.Get(3), item.Stack{})
}
