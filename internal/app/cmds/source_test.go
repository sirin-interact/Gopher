package cmds

import (
	"fmt"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

// ears remembers the lines of chat as clients get them.
type ears struct{ lines []Line }

func (e *ears) Everyone(l Line)       { e.lines = append(e.lines, l) }
func (e *ears) Only(_ Player, l Line) { e.lines = append(e.lines, l) }

// acting adds the command as, behind which the rest of a line runs as the first entity a selector finds.
func acting(c *Commands) {
	as := builtin("as", command.Everyone)
	as.Then(command.Arg("who", command.Name()).Via(c.root, c.turn(func(src *Source, line *command.Context) error {
		for _, e := range src.Level.Ents.(*store).all {
			if lang.Plain(c.nameOf(e)) == command.Value[string](line, "who") {
				c.become(src, e)
			}
		}
		return nil
	})))
	c.add(as)
}

func TestBecome(t *testing.T) {
	g := newGame()
	c := New(g.env())
	seen := spyOn(c)
	acting(c)
	alice, bob := g.join("Alice", 1, 2, 3, 0), g.join("Bob", 4, 5, 6, 4)
	cow := g.spawn(0, 0, 7, 8, 9)
	cow.Extra = compound(`{CustomName:"Bessie"}`)
	src := PlayerSource(alice, g.levels[0])
	src.Rot, src.eyes = geom.Rot{Yaw: 90}, true

	c.Run(src, "as Bessie spy 1")
	s := seen.ran[0]
	if s.Player != nil || s.Body != cow || s.Sender != Sender(alice) || s.typist != Player(alice) {
		t.Errorf("as a cow: %+v", s)
	}
	equal(t, "name", lang.Plain(s.Name()), "Bessie")
	equal(t, "eye", s.eye, float64(g.data.Entities[0].Eye))
	equal(t, "place", s.Pos, geom.Vec3{X: 1, Y: 2, Z: 3})
	equal(t, "rotation", s.Rot, geom.Rot{Yaw: 90})
	equal(t, "level", s.Level, g.levels[0])

	c.Run(src, "as Bessie as Bob spy 1")
	s = seen.ran[1]
	if s.Player != Player(bob) || s.Body != bob.body || s.typist != Player(alice) {
		t.Errorf("as a player: %+v", s)
	}
	equal(t, "name", lang.Plain(s.Name()), "Bob")
	equal(t, "the source that was given", lang.Plain(src.Name()), "Alice")
	c.Run(c.ConsoleSource(false), "as Bob spy 1")
	if s = seen.ran[2]; s.Player != Player(bob) || s.typist != nil {
		t.Errorf("the console as a player: %+v", s)
	}
}

// Whoever runs a line, rights, answers and what can be seen are those of who typed it.
func TestTypist(t *testing.T) {
	g := newGame()
	env, heard := g.env(), &ears{}
	env.Chat = heard
	c := New(env)
	acting(c)
	if err := c.AddAliases(Aliases{"whoami": {"me is $sender"}}); err != nil {
		t.Fatal(err)
	}
	alice, bob, carl := g.join("Alice", 0, 0, 0, 0), g.join("Bob", 0, 0, 0, 4), g.join("Carl", 0, 0, 0, 0)
	g.spawn(0, 0, 0, 0, 0).Extra = compound(`{CustomName:"Bessie"}`)
	run := func(p *player, line string) {
		c.Run(PlayerSource(p, g.levels[0]), line)
	}

	run(alice, "as Bob difficulty hard")
	equal(t, "answers to a player without rights", len(alice.said()), 2)
	equal(t, "difficulty", g.level, 1)
	run(bob, "as Alice difficulty hard")
	same(t, "answer", bob.said(), "commands.difficulty.success(options.difficulty.hard)")
	same(t, "no answer", alice.said())
	same(t, "log", g.console, "chat.type.admin(Alice, commands.difficulty.success(options.difficulty.hard))")

	carl.hidden = true
	for _, who := range []string{"Carl", "Bessie"} {
		run(alice, "as "+who+" list")
		same(t, "a hidden player as "+who, alice.said(), "commands.list.players(2, 20, Alice, Bob)")
	}
	run(carl, "as Alice list")
	same(t, "what a hidden player sees", carl.said(), "commands.list.players(3, 20, Alice, Bob, Carl)")

	for rule, answers := range []int{0, 1} {
		g.rules[feedbackRule] = int32(rule)
		run(bob, "as Bessie seed")
		equal(t, fmt.Sprintf("answers with the rule at %d", rule), len(bob.said()), answers)
	}

	for _, x := range []struct {
		line, from, text string
		signed           bool
	}{
		{"me hi", "Alice", "hi", true}, {"as Alice me hi", "Alice", "hi", true}, {"as Bob me hi", "Bob", "hi", false}, {"as Bob whoami", "Bob", "is Alice", false},
	} {
		heard.lines = nil
		run(alice, x.line)
		if len(heard.lines) != 1 {
			t.Fatalf("%s: %d lines", x.line, len(heard.lines))
		}
		l := heard.lines[0]
		equal(t, x.line+" from", lang.Plain(l.From.Name()), x.from)
		equal(t, x.line, l.Content, x.text)
		equal(t, x.line+" is signed", l.From.Player != nil, x.signed)
	}
	c.Run(c.ConsoleSource(false), "as Bob me hi")
	if l := heard.lines[len(heard.lines)-1]; l.From.Player != nil {
		t.Error("the console signs for a player")
	}

	env.Chat = g
	c = New(env)
	acting(c)
	run(alice, "as Bob tell Carl psst")
	same(t, "the copy of a whisper", alice.said(), "msg_command_outgoing Bob: psst")
	same(t, "whom it names", bob.said())
	same(t, "the whisper", carl.said(), "msg_command_incoming Bob: psst")
}

func TestMute(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, bob := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	src.mute = true
	for _, line := range []string{"seed", "difficulty hard", "nonsense", "gamemode nonsense"} {
		c.Run(src, line)
	}
	equal(t, "difficulty", g.level, 3)
	src.Send(text.Plain("hello"))
	same(t, "a mute source", append(alice.said(), g.console...))
	if n := testing.AllocsPerRun(100, func() { c.answer(src, "command.failed") }); n > 0 {
		t.Errorf("an answer that nobody hears takes %v allocations", n)
	}
	same(t, "operators", bob.said())
	c.Run(src, "tell Bob psst")
	same(t, "the copy of a whisper", alice.said())
	same(t, "a whisper", bob.said(), "msg_command_incoming Alice: psst")
	c.Run(src, "say hi")
	same(t, "chat", g.console, "minecraft:say_command Alice: hi")
}

func TestOrigin(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 1, 2, 3, 0)
	alice.body.Body.Rot = geom.Rot{Pitch: 90}
	src := PlayerSource(alice, g.levels[0])
	src.eye = c.eye(alice.body)
	equal(t, "at the feet", src.origin(), command.Origin{Pos: src.Pos, Rot: src.Rot})
	src.eyes = true
	equal(t, "at the eyes", src.origin(), command.Origin{Pos: src.Pos, Rot: src.Rot, Eye: float64(float32(1.62))})
	equal(t, "the console", c.eye(nil), 0)
}

// Eyes are lower in some poses, and those of the young are, too. Slimes have them higher the larger they are, and stands without a size at their feet.
func TestEyes(t *testing.T) {
	const crouching = 5
	g := newGame()
	g.data.Entities[0].Fields = []registry.MetaField{{Class: "Entity", Name: "DATA_POSE", Index: 0}, {Class: "AgeableMob", Name: "DATA_BABY_ID", Index: 1}}
	g.data.Entities[0].Poses = []registry.Pose{{Baby: true, Eye: 0.5}}
	g.data.Entities[3].Poses = []registry.Pose{{ID: crouching, Eye: 1.25}}
	c := New(g.env())
	seen := spyOn(c)
	alice, cow, calf, giant, flat := g.join("Alice", 0, 10, 0, 4), g.spawn(0, 0, 0, 20, 0), g.spawn(0, 0, 0, 30, 0), g.spawn(1, 0, 0, 40, 0), g.spawn(1, 0, 0, 50, 0)
	alice.body.Body.Pose = crouching
	cow.Meta, calf.Meta = []any{int32(0), false}, []any{int32(0), true}
	giant.Body.Size.Height, flat.Body.Size = 4*g.data.Entities[1].Height, entity.Size{}
	for _, x := range []struct {
		who  string
		want float64
	}{{"@s", 11.25}, {"@n[type=cow]", 20 + float64(g.data.Entities[0].Eye)}, {"@e[type=cow,sort=furthest,limit=1]", 30.5}, {"@n[type=pig]", 40 + 4*float64(g.data.Entities[1].Eye)}, {"@e[type=pig,sort=furthest,limit=1]", 50}} {
		c.Run(PlayerSource(alice, g.levels[0]), "execute as "+x.who+" at @s anchored eyes positioned ^ ^ ^ run spy 1")
		equal(t, x.who, seen.stands()[0].pos.Y, x.want)
	}
}
