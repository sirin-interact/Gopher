package plugapi

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/event"
	"github.com/sirin-interact/gopher/internal/app/in"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func literal(name string, children ...int32) Node {
	return Node{Kind: 1, Name: name, Flags: nodeRuns, Children: children, Redirect: -1}
}

// tree is what the plugin host makes of "home" of a plugin, "gamemode" of the core, and "time" that a plugin has taken over.
func pluginTree(int32) []Node {
	return []Node{
		{Kind: 0, Children: []int32{1, 2, 3, 4, 5, 6, 7}, Redirect: -1},
		literal("home", 8), literal("essentials:home", 8), literal("gamemode", 8), literal("minecraft:gamemode", 8), literal("time", 8),
		literal("essentials:time", 8), literal("minecraft:time", 8),
		{Kind: 2, Name: "args", Flags: nodeRuns | nodeAsksServer, Redirect: -1, Parser: "minecraft:greedy_string"},
	}
}

func child(t *out.Commands, of int32, name string) (out.CommandNode, bool) {
	for _, i := range t.Nodes[of].Children {
		if t.Nodes[i].Name == name {
			return t.Nodes[i], true
		}
	}
	return out.CommandNode{}, false
}

func TestCommandTree(t *testing.T) {
	r := newRig(t)
	r.host.tree = pluginTree
	c := r.join("Steve")
	tree := last[*out.Commands](c)
	for name, typed := range map[string]bool{"home": false, "gamemode": true, "minecraft:gamemode": true, "time": false, "minecraft:time": true} {
		n, ok := child(tree, 0, name)
		if !ok || len(n.Children) == 0 {
			t.Errorf("%s: %+v, %v", name, n, ok)
			continue
		}
		if plain := tree.Nodes[n.Children[0]].Name == "args"; plain == typed {
			t.Errorf("%s has the arguments %+v", name, tree.Nodes[n.Children[0]])
		}
	}
	for i, n := range tree.Nodes {
		if i > 0 && n.Kind == 0 {
			t.Errorf("a second root at %d", i)
		}
		for _, k := range append(slices.Clone(n.Children), n.Redirect) {
			if k < -1 || int(k) >= len(tree.Nodes) {
				t.Errorf("node %d leads to %d of %d", i, k, len(tree.Nodes))
			}
		}
	}

	r.host.On(event.KindPlayerCommandSend, func(e event.Event) {
		x := e.(*event.PlayerCommandSend)
		x.Names = slices.DeleteFunc(x.Names, func(name string) bool { return strings.Contains(name, "home") })
	})
	r.do(func() {
		c.forget()
		for range 3 {
			if err := r.api.Core().PlayerSendCommands(c.id); err != nil {
				t.Error(err)
			}
		}
		r.wantErr("commands for nobody", r.api.Core().PlayerSendCommands(77), ErrGone)
	})
	r.until("new commands", func() bool { return count[*out.Commands](c) > 0 })
	r.ticks(2)
	if n := count[*out.Commands](c); n != 1 {
		t.Errorf("the commands came %d times", n)
	}
	if _, ok := child(last[*out.Commands](c), 0, "home"); ok {
		t.Error("a hidden command is there")
	}
	for _, n := range last[*out.Commands](c).Nodes {
		if strings.Contains(n.Name, "home") {
			t.Errorf("a client can still read of %s", n.Name)
		}
	}
}

// Plugins may hide commands, give them other arguments and add some to those of the core.
func TestChangedCommands(t *testing.T) {
	r := newRig(t)
	marked := func(mark uint8, n Node) Node { n.Flags |= mark; return n }
	r.host.tree = func(int32) []Node {
		return []Node{
			{Kind: 0, Children: []int32{1, 2, 3, 4, 5, 6, 7}, Redirect: -1},
			marked(nodeAsItIs, literal("time", 8)), marked(nodeHidden, literal("minecraft:time")),
			marked(nodeOnTop, literal("random", 8)), marked(nodeHidden, literal("minecraft:random")),
			marked(nodeOnTop, literal("gamemode", 9)), literal("minecraft:gamemode", 8), marked(nodeAsItIs, literal("map", 8)),
			literal("tea"), {Kind: 2, Name: "gamemode", Redirect: -1, Parser: "minecraft:word"},
		}
	}
	tree := last[*out.Commands](r.join("Steve"))
	below := func(name string) (list []string) {
		n, ok := child(tree, 0, name)
		if !ok {
			return []string{"is not there"}
		}
		for _, i := range n.Children {
			list = append(list, tree.Nodes[i].Name+" "+string(tree.Nodes[i].Parser.Type))
		}
		return list
	}
	for name, want := range map[string][]string{
		"time": {"tea "}, "minecraft:time": {"is not there"}, "minecraft:random": {"is not there"}, "map": {"tea "},
		"gamemode": {"gamemode minecraft:word"}, "minecraft:gamemode": {"gamemode minecraft:gamemode"},
		"random": {"reset ", "roll ", "tea ", "value "},
	} {
		got := below(name)
		if slices.Sort(got); !slices.Equal(got, want) {
			t.Errorf("below %s are %q, want %q", name, got, want)
		}
	}
}

func TestWidenAlias(t *testing.T) {
	tree := &out.Commands{Nodes: []out.CommandNode{{Children: []int32{1, 2}, Redirect: -1}, {Name: "msg", Children: []int32{3}, Redirect: -1},
		{Name: "tell", Redirect: 1}, {Name: "targets", Redirect: -1}, {Name: "nobody", Redirect: -1}}}
	widen(tree, 2, []int32{4})
	if n := tree.Nodes[2]; n.Redirect != -1 || !slices.Equal(n.Children, []int32{3, 4}) || !slices.Equal(tree.Nodes[1].Children, []int32{3}) {
		t.Errorf("the alias is %+v and its command %+v", n, tree.Nodes[1])
	}
}

// TestCommandsTakeTheirTime: plugins change the commands beside the ticks, and what happens meanwhile takes another round.
func TestCommandsTakeTheirTime(t *testing.T) {
	r := newRig(t)
	busy, asked := true, 0
	r.host.tree = func(p int32) []Node {
		if asked++; busy {
			return []Node{{Flags: nodeHidden, Redirect: -1}}
		}
		return pluginTree(p)
	}
	c := r.join("Steve")
	r.ticks(3)
	if n := count[*out.Commands](c); n != 0 || asked < 4 {
		t.Fatalf("the commands came %d times and were asked for %d times", n, asked)
	}
	again := func() {
		if err := r.api.Core().PlayerSendCommands(c.id); err != nil {
			t.Error(err)
		}
	}
	r.do(func() { busy = false })
	r.until("the commands", func() bool { return count[*out.Commands](c) == 1 })
	r.ticks(2)
	for i, change := range []func(){again, func() { r.sessions.ByName("Steve").Promoted() }} {
		r.do(func() { busy = true; again() })
		r.ticks(2)
		r.do(func() { change(); busy, asked = false, 0 })
		r.until("the commands twice", func() bool { return count[*out.Commands](c) == 3+2*i })
		r.ticks(3)
		r.do(func() {
			if n := count[*out.Commands](c); asked != 2 || n != 3+2*i {
				t.Errorf("change %d: asked %d times, and the commands came %d times", i, asked, n)
			}
		})
	}
}

func TestDispatch(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.do(func() {
		core := r.api.Core()
		list, err := core.ServerCommands()
		if err != nil || !slices.Contains(list, CoreCommand{Name: "gamemode", About: "A command of the server", Permission: "minecraft.command.gamemode"}) {
			t.Errorf("commands %+v, %v", list, err)
		}
		if i := slices.IndexFunc(list, func(c CoreCommand) bool { return c.Name == "help" }); i < 0 || list[i].Permission != "" {
			t.Errorf("help is not for everybody: %+v", list)
		}
		// Steve is no operator, but the plugins have checked its permission for this one command.
		if ok, err := core.ServerDispatch(c.id, "gamemode creative"); !ok || err != nil {
			t.Errorf("gamemode: %v, %v", ok, err)
		}
		if v, _ := core.EntityGetNumber(c.id, uint16(NumMode)); v != 1 {
			t.Errorf("mode %v", v)
		}
		if ok, _ := core.ServerDispatch(c.id, "nonsense"); ok {
			t.Error("an unknown command works")
		}
		if ok, err := core.ServerDispatch(console, "time set 5"); !ok || err != nil || r.ether.clocks[0].Ticks != 5 {
			t.Errorf("console: %v, %v, %+v", ok, err, r.ether.clocks)
		}
		_, err = core.ServerDispatch(4711, "help")
		r.wantErr("a command of nobody", err, ErrGone)
	})
}

func TestSuggestions(t *testing.T) {
	r := newRig(t)
	r.host.tree = pluginTree
	var asked []string
	r.host.complete = func(_ int32, line string) []string {
		asked = append(asked, line)
		return []string{"cave", "castle"}
	}
	r.host.On(event.KindAsyncTabComplete, func(e event.Event) {
		if x := e.(*event.AsyncTabComplete); strings.HasPrefix(strings.TrimPrefix(x.Line, "/"), "warp") {
			x.Done, x.List, x.Tips = true, []string{"spawn"}, []text.Text{text.Plain("where it all began")}
		}
	})
	r.host.On(event.KindWordsSend, func(e event.Event) {
		switch x := e.(*event.WordsSend); x.Line {
		case "/home c":
			x.Start, x.Length, x.List, x.Tips = 0, 7, []string{"/home no", x.List[1]}, []text.Text{text.Plain("never"), text.Plain("")}
		case "/home s":
			x.Cancelled = true
		}
	})
	c := r.join("Steve")
	for i, x := range []struct {
		line   string
		start  int32
		length int32
		want   string
		tip    string // beside the first
	}{{"/home ca", 6, 2, "castle cave", ""}, {"/gamemode cr", 10, 2, "creative", ""}, {"/warp ", 6, 0, "spawn", "where it all began"}, {"/ho", 1, 2, "castle cave", ""},
		{"/home c", 0, 7, "/home no cave", "never"}} {
		c.push(in.Suggest{ID: int32(i), Line: x.line})
		r.until("suggestions", func() bool { return count[*out.Suggestions](c) == i+1 })
		m := last[*out.Suggestions](c)
		var got []string
		for _, s := range m.List {
			got = append(got, s.Text)
		}
		if m.Start != x.start || m.Length != x.length || strings.Join(got, " ") != x.want {
			t.Errorf("%q: %+v, want %+v", x.line, m, x)
		}
		if tip := m.List[0].Tip; (x.tip == "") != (tip == nil) || tip != nil && *tip != text.Plain(x.tip) {
			t.Errorf("%q: the tip is %v", x.line, tip)
		}
	}
	n := count[*out.Suggestions](c)
	c.push(in.Suggest{ID: 9, Line: "/home s"})
	r.ticks(5)
	if count[*out.Suggestions](c) != n {
		t.Error("a plugin keeps the words, and yet they are sent")
	}
	r.do(func() {
		if !slices.Equal(asked, []string{"home ca", "ho", "home c", "home s"}) {
			t.Errorf("the plugins completed %q", asked)
		}
		if list := r.api.ConsoleComplete("/home ca"); !slices.Equal(list, []string{"/home cave", "/home castle"}) {
			t.Errorf("console: %q", list)
		}
		var ran string
		r.host.command = func(sender int32, line string) bool { ran = line; return sender == console }
		r.api.ConsoleRun("stop")
		if ran != "stop" {
			t.Errorf("the console ran %q", ran)
		}
	})
}

func TestUnknownCommand(t *testing.T) {
	r := newRig(t)
	c := r.join("Steve")
	r.host.command = func(_ int32, line string) bool { return line == "known" }
	said := func(line string) (list []text.Text) {
		r.do(c.forget)
		c.push(in.RunCommand{Line: line})
		r.ticks(2)
		r.do(func() {
			for _, m := range c.read() {
				if m, ok := m.(*out.SystemChat); ok {
					list = append(list, m.Text)
				}
			}
		})
		return list
	}
	if list := said("known"); len(list) != 0 {
		t.Errorf("a known command is answered with %v", list)
	}
	if list := said("unknown to all"); len(list) != 1 {
		t.Errorf("an unknown command is answered with %v", list)
	} else if s := nbt.Format(list[0].Value); !strings.Contains(s, "command.unknown.command") || !strings.Contains(s, `"unknown to all"`) {
		t.Errorf("an unknown command is answered with %s", s)
	}
	r.host.On(event.KindUnknownCommand, func(e event.Event) {
		x := e.(*event.UnknownCommand)
		if x.Message = nil; x.Line == "polite" {
			x.Message = &text.Text{Value: "Pardon?"}
		}
	})
	if list := said("polite"); len(list) != 1 || list[0] != text.Plain("Pardon?") {
		t.Errorf("the plugins answer with %v", list)
	}
	if list := said("silent"); len(list) != 0 {
		t.Errorf("the plugins say nothing, but the player hears %v", list)
	}
	r.do(func() {
		r.host.On(event.KindUnknownCommand, func(e event.Event) { e.(*event.UnknownCommand).Message = &text.Text{Value: "What?"} })
		r.api.ConsoleRun("unknown")
	})
	r.log.mu.Lock()
	defer r.log.mu.Unlock()
	if !slices.Contains(r.log.lines, "What?") {
		t.Errorf("the console hears %q", r.log.lines)
	}
}

// TestManyCommandTrees: plugins may ask for the commands of everybody at once, and working them out takes them a while.
func TestManyCommandTrees(t *testing.T) {
	r := newRig(t)
	r.host.tree = pluginTree
	var all []*client
	for i := range 8 {
		all = append(all, r.join(fmt.Sprint("P", i)))
	}
	asked := map[uint64]int{}
	r.do(func() {
		r.host.tree = func(p int32) []Node {
			asked[r.engine.Stats().Ticks]++
			time.Sleep(treeTime * 2 / 3)
			return pluginTree(p)
		}
		for _, c := range all {
			c.forget()
			if err := r.api.Core().PlayerSendCommands(c.id); err != nil {
				t.Error(err)
			}
		}
	})
	r.until("commands for everybody", func() bool {
		return !slices.ContainsFunc(all, func(c *client) bool { return count[*out.Commands](c) == 0 })
	})
	r.ticks(2)
	r.do(func() {
		sum := 0
		for tick, n := range asked {
			if sum += n; n > 2 {
				t.Errorf("%d trees in tick %d", n, tick)
			}
		}
		if sum != len(all) {
			t.Errorf("%d trees for %d players", sum, len(all))
		}
	})
}

// Those whose commands have to wait come in the same order as if each of them had asked again.
func TestPostponed(t *testing.T) {
	random := rand.New(rand.NewPCG(3, 4))
	for range 2000 {
		one, all := &peers{list: map[int32]*peer{}}, &peers{list: map[int32]*peer{}}
		for id := range int32(20) {
			if random.IntN(5) > 0 {
				one.list[id], all.list[id] = &peer{}, &peer{}
			}
		}
		for range random.IntN(5) { // who has asked meanwhile
			id := random.Int32N(20)
			one.outdate(id)
			all.outdate(id)
		}
		var waiting []int32
		for _, id := range random.Perm(20)[:random.IntN(20)] {
			waiting = append(waiting, int32(id))
		}
		for _, id := range waiting {
			one.outdate(id)
		}
		all.postpone(waiting)
		if !slices.Equal(one.stale, all.stale) {
			t.Fatalf("%v are next, want %v", all.stale, one.stale)
		}
	}
}
