package cmds

import (
	"regexp"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func TestOneNameIsNoList(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 5, 0)
	src := c.EntitySource(alice.body, g.levels[0])
	for written, want := range map[string]string{
		`{selector:"@s"}`:                                  `{text:"Alice"}`,
		`{selector:"@s",color:"red",extra:["!"]}`:          `{color:"red",text:"Alice",extra:[{text:"!"}]}`,
		`{selector:"@s",separator:"-",extra:[{text:"!"}]}`: `{text:"Alice",extra:[{text:"!"}]}`,
		`{selector:"@e[type=cow]"}`:                        `{text:""}`,
	} {
		v, err := nbt.Parse(written)
		if err != nil {
			t.Fatal(err)
		}
		got, _ := c.resolved(src, text.Text{Value: v}).Value.(*nbt.Compound)
		for _, k := range []string{"click_event", "hover_event", "insertion"} {
			got.Delete(k)
		}
		equal(t, written, nbt.Format(got), want)
	}
}

// What a name does under the mouse is said once and not again inside of it.
func TestNamesAreFlat(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	shown := nbt.Format(c.nameOf(alice.body).Value)
	for _, once := range []string{"click_event", "hover_event", "insertion"} {
		equal(t, once+" in "+shown, strings.Count(shown, once), 1)
	}
	name, _ := c.nameOf(alice.body).Value.(*nbt.Compound).String("text")
	equal(t, "text", name, "Alice")
}

// Scoreboards and teams show under the mouse how they call somebody, all other commands who it is.
func TestHoverOfNames(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	cow := g.spawn(g.kind("cow"), 0, 1, 0, 1)
	src := PlayerSource(alice, g.levels[0])
	src.Level = g.levels[0]
	c.Run(src, "scoreboard objectives add o dummy")
	c.Run(src, "team add t")
	score := func(name string) string { return `hover_event:{action:"show_text",value:"` + name + `"}` }
	for _, x := range [][2]string{
		{"scoreboard players set @s o 1", score("Alice")}, {"scoreboard players get @s o", score("Alice")}, {"scoreboard players list @s", ""},
		{"scoreboard players set @e[type=cow] o 1", score(cow.UUID.String())}, {"scoreboard players operation @e[type=cow] o += @s o", score(cow.UUID.String())},
		{"team join t @e[type=cow]", score(cow.UUID.String())}, {"team join t @s", score("Alice")}, {"team leave @s", score("Alice")}, {"tag @s add x", `hover_event:{action:"show_entity",id:"minecraft:player"`},
	} {
		if c.Run(src, x[0]); !strings.Contains(nbt.Format(alice.last.Value), x[1]) {
			t.Errorf("%s says %s, want %s", x[0], nbt.Format(alice.last.Value), x[1])
		}
	}
}

// Teams stand in the order of the table of the game. The commas of lists are gray, tags and members green.
func TestListsOfNames(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	src.Level = g.levels[0]
	for _, name := range strings.Fields("red blue green yellow a b team1 team2 team3 Zeta m_1 longer.name-x") { // asked on 26.4.1
		c.Run(src, "team add "+name)
	}
	c.Run(src, "team list")
	var order []string
	for _, m := range regexp.MustCompile(`with:\[\{text:"([^"]+)"`).FindAllStringSubmatch(nbt.Format(alice.last.Value), -1) {
		order = append(order, m[1])
	}
	equal(t, "teams", strings.Join(order[1:], " "), "yellow team3 a blue longer.name-x team1 green Zeta b team2 red m_1")
	for _, line := range []string{"team join a Alice", "team join a #x", "tag @s add n", "tag @s add m"} {
		c.Run(src, line)
	}
	for line, want := range map[string]string{
		"team list a": `{text:"",extra:[{text:"#x",color:"green"},{text:", ",color:"gray"},{text:"Alice",color:"green"}]}`,
		"tag @s list": `{text:"",extra:[{text:"m",color:"green"},{text:", ",color:"gray"},{text:"n",color:"green"}]}`,
		"list uuids":  `{translate:"commands.list.nameAndId",with:["Alice","` + alice.body.UUID.String() + `"]}`,
	} {
		if c.Run(src, line); !strings.Contains(nbt.Format(alice.last.Value), want) {
			t.Errorf("%s says %s, want %s", line, nbt.Format(alice.last.Value), want)
		}
	}
}

// The line is gray up to the mistake, and only commas are gray between functions.
func TestColoursOfAnswers(t *testing.T) {
	s, _ := withFunctions(map[string]string{"a": "", "b": "", "#all": "a b"})
	alice := s.online[0].(*player)
	src := PlayerSource(alice, s.levels[0])
	src.Level = s.levels[0]
	for line, want := range map[string]string{
		"gamerule nonsense":  `{text:"",extra:[{text:"",extra:[{text:"gamerule "},{text:"nonsense",color:"red",underlined:1b},{translate:"command.context.here",color:"red",italic:1b}],color:"gray",click_event:{action:"suggest_command",command:"/gamerule nonsense"}}],color:"red"}`,
		"function #test:all": `{translate:"commands.function.scheduled.multiple",with:[{text:"",extra:[{text:"test:a"},{text:", ",color:"gray"},{text:"test:b"}]}]}`,
	} {
		s.c.Run(src, line)
		equal(t, line, nbt.Format(alice.last.Value), want)
	}
}
