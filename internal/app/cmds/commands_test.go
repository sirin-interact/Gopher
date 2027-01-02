package cmds

import (
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
)

func equal[T comparable](t *testing.T, what string, got, want T) {
	t.Helper()
	if got != want {
		t.Errorf("%s: got %v, want %v", what, got, want)
	}
}

func same(t *testing.T, what string, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("%s\n got %q\nwant %q", what, got, want)
	}
}

// Panels read the answer to list, so its text is compared too. The other texts are only like the ones of the game.
func TestConsoleOutput(t *testing.T) {
	g := newGame()
	env := g.env()
	english, err := command.ParseLang([]byte(`{
		"commands.list.players":"There are %s of a max of %s players online: %s",
		"commands.list.nameAndId":"%s (%s)",
		"commands.save.saving":"saving",
		"commands.save.success":"saved",
		"commands.stop.stopping":"stopping",
		"commands.op.success":"%s is an operator",
		"commands.gamemode.success.self":"my mode is %s",
		"gameMode.creative":"creative",
		"chat.type.admin":"<%s> %s",
		"command.unknown.command":"unknown",
		"command.context.here":" <- here"}`), nil)
	if err != nil {
		t.Fatal(err)
	}
	news := ""
	env.Lang, env.Newer = english, func() string { return news }
	c := New(env)
	g.says(t, c, "list", "There are 0 of a max of 20 players online: ")
	alice := g.join("Alice", 1, 2, 3, 4)
	g.join("Bob", 4, 5, 6, 0)
	g.says(t, c, "/list", "There are 2 of a max of 20 players online: Alice, Bob")
	g.says(t, c, "list uuids", "There are 2 of a max of 20 players online: Alice (00000000-0000-0000-0000-000000000001), Bob (00000000-0000-0000-0000-000000000002)")
	g.says(t, c, "save-all", "saving")
	g.console = nil
	g.save(nil)
	same(t, "save", g.console, "saved")
	g.says(t, c, "stop", "stopping")
	g.did(t, "stop")
	g.says(t, c, "op Bob", "Bob is an operator")
	g.says(t, c, "nonsense here", "unknown", "nonsense here <- here")
	g.says(t, c, "version", "This server is running Gopher version 1.2.3 (Implementing API version 26.4.1)")
	news = "Gopher 1.2.4 is out"
	g.says(t, c, "version", "This server is running Gopher version 1.2.3 (Implementing API version 26.4.1)", news)
	g.console = nil
	c.Run(PlayerSource(alice, g.levels[0]), "gamemode creative")
	same(t, "command of a player", g.console, "<Alice> my mode is creative")
}

func TestFeedback(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, bob, carl := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 0, 0, 0, 1), g.join("Carl", 0, 0, 0, 0)
	src := PlayerSource(alice, g.levels[0])

	c.Run(src, "gamemode creative")
	same(t, "source", alice.said(), "commands.gamemode.success.self(gameMode.creative)")
	same(t, "operator", bob.said(), "chat.type.admin(Alice, commands.gamemode.success.self(gameMode.creative))")
	same(t, "others", carl.said())
	same(t, "log", g.console, "chat.type.admin(Alice, commands.gamemode.success.self(gameMode.creative))")

	g.rules[feedbackRule], g.rules[logRule], g.console = 0, 0, nil
	c.Run(src, "gamemode survival Carl")
	same(t, "silent source", append(alice.said(), bob.said()...))
	same(t, "silent target", carl.said())
	same(t, "silent log", g.console)
	c.Run(src, "gamemode nonsense")
	same(t, "failures are always shown", alice.said(), "argument.gamemode.invalid", "...e nonsensecommand.context.here")

	g.refuse = true
	c.Run(src, "gamemode creative Carl")
	same(t, "refused without a word", append(alice.said(), carl.said()...))
	g.excuse = text.Plain("not in this world")
	c.Run(src, "gamemode creative Carl")
	same(t, "refused with a reason", alice.said(), "not in this world")
	same(t, "who keeps the mode", carl.said())
	g.refuse, g.excuse = false, text.Text{}

	g.rules[feedbackRule] = 1
	c.Run(c.ConsoleSource(true), "kill Carl")
	same(t, "quiet console", bob.said())
	c.Run(c.ConsoleSource(false), "difficulty hard")
	same(t, "console", bob.said(), "chat.type.admin(Server, commands.difficulty.success(options.difficulty.hard))")
}

func TestPermissions(t *testing.T) {
	g := newGame()
	c := New(g.env())
	carl := g.join("Carl", 0, 0, 0, 0)
	src := PlayerSource(carl, g.levels[0])
	if _, ok := c.Run(src, "gamemode creative"); ok {
		t.Error("a player without a level changed the game mode")
	}
	perms, err := ParsePermissions(map[string]any{
		"team.builder": map[string]any{"default": true, "children": map[string]any{"minecraft.command.gamemode": true, "minecraft.command.me": false}},
	})
	if err != nil {
		t.Fatal(err)
	}
	carl.perms = perms
	if _, ok := c.Run(src, "gamemode creative"); !ok {
		t.Error("the permission was not enough")
	}
	if !perms.May(command.Moderator, command.Everyone, "minecraft.command.list") {
		t.Error("an operator cannot list the players")
	}
	names := c.Names(carl)
	for name, want := range map[string]bool{"minecraft:gamemode": true, "minecraft:me": false, "minecraft:stop": false, "minecraft:list": false, "minecraft:random": false, "minecraft:help": true, "gopher:version": true} {
		equal(t, name, slices.Contains(names, name), want)
	}
}

// Each level adds commands to those of the one before.
func TestLevels(t *testing.T) {
	_, c := stageGame()
	before := []string{}
	for level, want := range []string{
		"help list me msg random teammsg tell tm trigger w gopher:about gopher:pl gopher:plugins gopher:ver gopher:version", "",
		"attribute bossbar clear clone damage data defaultgamemode difficulty effect enchant execute experience fill forceload function gamemode gamerule give item kill locate loot particle playsound return ride rotate say schedule scoreboard seed setblock setworldspawn spawnpoint spreadplayers stopsound stopwatch summon tag team teleport tellraw time title tp version weather worldborder xp",
		"ban ban-ip banlist deop kick op pardon pardon-ip setidletimeout tick transfer whitelist", "save-all save-off save-on stop gopher:reload",
	} {
		names := c.Names(anyone(level))
		added := slices.DeleteFunc(slices.Clone(names), func(name string) bool { return slices.Contains(before, name) })
		for i := range added {
			added[i] = strings.TrimPrefix(added[i], vanillaSpace)
		}
		expected := strings.Fields(want)
		slices.Sort(added)
		slices.Sort(expected)
		same(t, "level "+strconv.Itoa(level), added, expected...)
		before = names
	}
}

// Paper names the permission of a shortcut after the command behind it.
func TestShortcutPermissions(t *testing.T) {
	g := newGame()
	c := New(g.env())
	carl := g.join("Carl", 0, 0, 0, 0)
	perms, err := ParsePermissions(map[string]any{"x": map[string]any{"default": true, "children": map[string]any{
		"minecraft.command.teleport": true, "minecraft.command.experience": true, "minecraft.command.msg": false}}})
	if err != nil {
		t.Fatal(err)
	}
	carl.perms = perms
	names := c.Names(carl)
	for name, want := range map[string]bool{"tp": true, "xp": true, "msg": false, "tell": false, "w": false} {
		equal(t, name, slices.Contains(names, vanillaSpace+name), want)
	}
}

func TestHiddenPlayers(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, bob, carl := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 0, 0, 0, 0), g.join("Carl", 0, 0, 0, 0)
	alice.hidden = true
	for _, p := range []*player{alice, bob} {
		src := PlayerSource(p, g.levels[0])
		c.Run(src, "list")
		_, found := c.Suggest(src, "/msg a")
		if p == alice {
			same(t, "alice", p.said(), "commands.list.players(3, 20, Alice, Bob, Carl)")
			equal(t, "suggestions of Alice", len(found), 1)
		} else {
			same(t, "bob", p.said(), "commands.list.players(2, 20, Bob, Carl)")
			equal(t, "suggestions of Bob", len(found), 0)
		}
	}
	g.says(t, c, "list", "commands.list.players(3, 20, Alice, Bob, Carl)")
	carl.level, alice.level = 4, 0
	_, found := c.Suggest(PlayerSource(carl, g.levels[0]), "/op ")
	equal(t, "suggestions for op", len(found), 2)
}

func TestChat(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, bob := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 1, 0, 0, 0)
	g.says(t, c, "say hello there", "minecraft:say_command Server: hello there")
	g.says(t, c, "say hi @a!", "minecraft:say_command Server: hi Alice, Bob!")
	g.says(t, c, "me waves", "minecraft:emote_command Server: waves")
	c.Run(PlayerSource(alice, g.levels[0]), "tell Bob psst")
	same(t, "sender", alice.said(), "msg_command_outgoing Alice: psst")
	same(t, "receiver", bob.said(), "msg_command_incoming Alice: psst")
	g.says(t, c, "w Bob psst", "commands.message.display.outgoing(Bob, psst)")
	same(t, "receiver", bob.said(), "msg_command_incoming Server: psst")
	g.says(t, c, "msg Nobody psst", "argument.entity.notfound.player")
}

func TestLongMessages(t *testing.T) {
	c, src, _ := crowd(2 * mostNames)
	g := src.Player.(*player).g
	c.Run(src, "say @a, "+strings.Repeat("@e", 100))
	if n := strings.Count(g.console[0], "entity.minecraft"); n != mostNames-2 {
		t.Errorf("%d names", n)
	}
}

func TestHelp(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.says(t, c, "help gamemode", "/gamemode <gamemode> [<target>]")
	g.says(t, c, "help time query day", "/time query day [repetition]")
	g.says(t, c, "help tell", "/tell <targets> <message>")
	g.says(t, c, "help minecraft:list", "/minecraft:list [uuids]")
	g.says(t, c, "help nonsense", "commands.help.failed")
	g.console = nil
	c.Run(c.ConsoleSource(false), "help")
	for _, want := range []string{"/msg <targets> <message>", "/w -> msg", "/time (set|add|pause|resume|rate|query|of)", "/teleport (<location>|<destination>|<targets>)",
		"/fill <from> <to> <block> [outline|hollow|destroy|strict|replace|keep]", "/effect (clear|give)", "/kill [<targets>]", "/setworldspawn [<pos>]"} {
		if !slices.Contains(g.console, want) {
			t.Errorf("help does not list %q", want)
		}
	}
}

func TestAccess(t *testing.T) {
	g := newGame()
	env := g.env()
	c := New(env)
	g.join("Alice", 0, 0, 0, 0)
	g.join("Bob", 0, 0, 0, 0)
	g.known["Carl"] = [16]byte{15: 9}

	g.says(t, c, "kick Alice", "commands.kick.success(Alice, multiplayer.disconnect.kicked)")
	g.did(t, "kick Alice: multiplayer.disconnect.kicked")
	g.says(t, c, "ban Bob be nice", "commands.ban.success(Bob, be nice)")
	g.did(t, "kick Bob: multiplayer.disconnect.banned")
	g.says(t, c, "ban Carl", "commands.ban.success(Carl, multiplayer.disconnect.banned.reason.default)")
	g.says(t, c, "ban Carl", "commands.ban.failed")
	g.says(t, c, "ban Nobody", "argument.player.unknown")
	carl, _ := env.Access.Bans.Get("00000000-0000-0000-0000-000000000009")
	equal(t, "source", carl.Source, "Server")
	g.says(t, c, "ban-ip nowhere", "commands.banip.invalid")
	g.says(t, c, "banlist ips", "commands.banlist.none")

	dora := g.join("Dora", 0, 0, 0, 0)
	dora.addr = "::ffff:10.1.1.1"
	g.says(t, c, "ban-ip dora", "commands.banip.success(10.1.1.1, multiplayer.disconnect.banned.reason.default)", "commands.banip.info(1, Dora)")
	g.did(t, "kick Dora: multiplayer.disconnect.ip_banned")
	g.says(t, c, "ban-ip 10.1.1.1", "commands.banip.failed")
	g.says(t, c, "banlist", "commands.banlist.list(3)", "commands.banlist.entry(Bob, Server, be nice)",
		"commands.banlist.entry(Carl, Server, multiplayer.disconnect.banned.reason.default)", "commands.banlist.entry(10.1.1.1, Server, multiplayer.disconnect.banned.reason.default)")
	same(t, "completion", c.Complete("pardon B"), "pardon Bob")
	same(t, "completion", c.Complete("/pardon-ip "), "/pardon-ip 10.1.1.1")
	g.says(t, c, "pardon Carl", "commands.pardon.success(Carl)")
	g.says(t, c, "pardon Carl", "commands.pardon.failed")
	g.says(t, c, "pardon-ip x", "commands.pardonip.invalid")
	g.says(t, c, "pardon-ip 10.1.1.1", "commands.pardonip.success(10.1.1.1)")
	g.says(t, c, "pardon-ip 10.1.1.1", "commands.pardonip.failed")
	g.join("Finn", 0, 0, 0, 0).addr = "2001:db8::1"
	g.says(t, c, "ban-ip finn", "commands.banip.success(2001:db8:0:0:0:0:0:1, multiplayer.disconnect.banned.reason.default)", "commands.banip.info(1, Finn)")
	g.did(t, "kick Finn: multiplayer.disconnect.ip_banned")

	eve := g.join("Eve", 0, 0, 0, 0)
	g.says(t, c, "op Eve", "commands.op.success(Eve)")
	g.did(t, "new level for Eve")
	id := entity.UUID(eve.body.UUID).String()
	entry, _ := env.Access.Ops.Get(id)
	equal(t, "level", entry, port.Access{ID: id, Name: "Eve", Level: 4})
	g.says(t, c, "op Eve", "commands.op.failed")
	g.says(t, c, "deop Eve", "commands.deop.success(Eve)")
	g.says(t, c, "deop Eve", "commands.deop.failed")
}

func TestExpiredBans(t *testing.T) {
	g := newGame()
	env := g.env()
	c := New(env)
	g.known["Carl"] = [16]byte{15: 9}
	id, past := entity.UUID(g.known["Carl"]).String(), time.Now().Add(-time.Hour)
	for _, a := range []port.Access{{ID: id, Name: "Carl", Expires: past}, {ID: "10.0.0.9", Expires: past}} {
		list := env.Access.Bans
		if a.Name == "" {
			list = env.Access.AddressBans
		}
		if err := list.Put(a); err != nil {
			t.Fatal(err)
		}
	}
	g.says(t, c, "banlist", "commands.banlist.none")
	g.says(t, c, "ban Carl", "commands.ban.success(Carl, multiplayer.disconnect.banned.reason.default)")
	g.says(t, c, "ban-ip 10.0.0.9", "commands.banip.success(10.0.0.9, multiplayer.disconnect.banned.reason.default)")
	g.says(t, c, "ban Carl", "commands.ban.failed")
	if a, _ := env.Access.Bans.Get(id); !a.Expires.IsZero() {
		t.Error("the new ban ends")
	}
}

func TestSlowProfiles(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.known["slowjoe"] = [16]byte{15: 7}
	g.says(t, c, "ban slowjoe")
	g.later[0]()
	same(t, "answer", g.console, "commands.ban.success(slowjoe, multiplayer.disconnect.banned.reason.default)")
	g.says(t, c, "ban slownobody")
	g.later[1]()
	same(t, "failure", g.console, "argument.player.unknown")
}

func TestWhitelist(t *testing.T) {
	g := newGame()
	g.enforced = true
	c := New(g.env())
	g.join("Alice", 0, 0, 0, 0)
	g.join("Bob", 0, 0, 0, 0)
	g.join("Carl", 0, 0, 0, 0)
	g.says(t, c, "whitelist list", "commands.whitelist.none")
	g.says(t, c, "whitelist add Alice", "commands.whitelist.add.success(Alice)")
	g.says(t, c, "whitelist add Alice", "commands.whitelist.add.failed")
	c.Run(c.ConsoleSource(false), "op Bob")
	g.done = nil
	g.says(t, c, "whitelist on", "commands.whitelist.enabled")
	g.did(t, "kick Carl: multiplayer.disconnect.not_whitelisted")
	g.says(t, c, "whitelist on", "commands.whitelist.alreadyOn")
	g.says(t, c, "whitelist list", "commands.whitelist.list(1, Alice)")
	g.says(t, c, "whitelist remove Alice", "commands.whitelist.remove.success(Alice)")
	g.did(t, "kick Alice: multiplayer.disconnect.not_whitelisted")
	g.says(t, c, "whitelist reload", "commands.whitelist.reloaded")
	g.says(t, c, "whitelist off", "commands.whitelist.disabled")
	g.says(t, c, "whitelist off", "commands.whitelist.alreadyOff")
	g.says(t, c, "setidletimeout 5", "commands.setidletimeout.success(5)")
	g.says(t, c, "setidletimeout 0", "commands.setidletimeout.success.disabled")
	g.did(t, "idle for 5 minutes", "idle for 0 minutes")
}

func TestTeleport(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice, bob := g.join("Alice", 1, 2, 3, 4), g.join("Bob", 10, 20, 30, 0)
	bob.body.Body.Rot = geom.Rot{Yaw: 90, Pitch: 10}
	src := PlayerSource(alice, g.levels[0])

	c.Run(src, "tp 5 6 7.5")
	equal(t, "centred", alice.body.Body.Pos, geom.Vec3{X: 5.5, Y: 6, Z: 7.5})
	same(t, "answer", alice.said(), "commands.teleport.success.location.single(Alice, 5.500000, 6.000000, 7.500000)")
	g.did(t, "teleport 1 relative 24")

	c.Run(src, "tp Bob")
	equal(t, "to player", alice.body.Body.Pos, geom.Vec3{X: 10, Y: 20, Z: 30})
	equal(t, "rotation", alice.body.Body.Rot, geom.Rot{Yaw: 90, Pitch: 10})
	alice.said()
	g.did(t, "teleport 1 relative 0")

	c.Run(PlayerSource(alice, g.levels[0]), "tp Bob ~ ~5 ~ ~10 -5")
	equal(t, "relative", bob.body.Body.Pos, geom.Vec3{X: 10, Y: 25, Z: 30})
	equal(t, "turned", bob.body.Body.Rot, geom.Rot{Yaw: 100, Pitch: -5})
	g.did(t, "teleport 2 relative 239")

	c.Run(c.ConsoleSource(false), "execute as Alice at @s in the_nether run tp @s ~ ~ ~")
	c.Run(c.ConsoleSource(false), "execute as Alice at @s in overworld run tp @s ~ 20 ~ 90 10")
	g.did(t, "teleport 1 relative 248", "teleport 1 relative 160")

	g.says(t, c, "tp Bob 0 0 0 facing 0.5 0 10", "commands.teleport.success.location.single(Bob, 0.500000, 0.000000, 0.500000)")
	equal(t, "facing south", bob.body.Body.Rot, geom.Rot{})
	g.says(t, c, "tp Bob 0 0 0 facing entity Alice eyes", "commands.teleport.success.location.single(Bob, 0.500000, 0.000000, 0.500000)")
	g.says(t, c, "tp @a Bob", "commands.teleport.success.entity.multiple(2, Bob)")
	g.says(t, c, "tp Bob 30000000 0 0", "commands.teleport.invalidPosition")
	g.says(t, c, "tp Bob 0 0 30000000", "commands.teleport.invalidPosition")
	g.says(t, c, "tp Bob -30000000.0 -20000000 -30000000.0", "commands.teleport.success.location.single(Bob, -30000000.000000, -20000000.000000, -30000000.000000)")
	huge := strings.Repeat("9", 40)
	c.Run(c.ConsoleSource(false), "tp Bob 0 0 0 "+huge+" -"+huge)
	equal(t, "no such angle", bob.body.Body.Rot, geom.Rot{})
	for _, line := range []string{"tp Bob " + huge + " 0 0", "tp Bob 0 " + huge + " 0", "tp Bob ^" + huge + " ^ ^"} {
		g.says(t, c, line, "commands.teleport.invalidPosition")
	}
	g.says(t, c, "tp 1 2 3", "permissions.requires.entity")
	g.says(t, c, "tp Nobody 1 2 3", "argument.entity.notfound.entity")

	cow := g.spawn(0, 0, 0, 0, 0)
	c.Run(c.ConsoleSource(false), "tp @e[type=cow] 1 2 3")
	if !cow.Body.OnGround || bob.body.Body.OnGround {
		t.Errorf("after the command a cow is on the ground %v, a player %v", cow.Body.OnGround, bob.body.Body.OnGround)
	}
	// Into another world a being also keeps how fast it rises, and it is in the air there.
	for line, want := range map[string]geom.Vec3{"tp @s ~ ~3 ~": {X: .1, Y: .5, Z: .2}, "tp @s 4 ~3 4": {Y: .5}, "tp @s ~ 7 ~": {X: .1, Z: .2}, "tp @s 4 7 4": {}} {
		pig := g.spawn(1, 0, 0, 0, 0)
		pig.Body.Vel, pig.Body.OnGround = geom.Vec3{X: .1, Y: .5, Z: .2}, false
		c.Run(c.ConsoleSource(false), "execute as @e[type=pig] in the_nether run "+line)
		there := g.levels[1].Ents.(*store).all
		if it := there[len(there)-1]; it.Type != 1 || it.Body.Vel != want || it.Body.OnGround {
			t.Errorf("%s: %+v", line, it.Body)
		}
	}
}

// Stacks that are given count as work, because those that do not fit end up on the ground.
func TestGiveEffort(t *testing.T) {
	for line, stacks := range map[string]int{"give Alice stone 64": 1, "give Alice stone 65": 2, "give Alice stone 6400": 100, "give @a diamond_sword 3": 6} {
		for _, enough := range []bool{true, false} {
			g := newGame()
			c := New(g.env())
			alice := g.join("Alice", 0, 0, 0, 4)
			g.join("Bob", 0, 0, 0, 0)
			src := c.ConsoleSource(true)
			end := c.begin(src)
			if c.effort = stacks * giveEffort; !enough {
				c.effort--
			}
			c.Run(src, line)
			end()
			equal(t, line+" gave something", !alice.bag.Get(0).Empty(), enough)
		}
	}
}

func TestItems(t *testing.T) {
	g := newGame()
	g.data.Items[4].Block = 1 // the sword has a name of its own, as string has, which places tripwire
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	g.says(t, c, "give Alice stone 130", "commands.give.success.single(130, chat.square_brackets(block.minecraft.stone), Alice)")
	equal(t, "last stack", alice.bag.Get(2).Count, 2)
	c.Run(c.ConsoleSource(false), "give Alice air 5")
	equal(t, "behind the last stack", alice.bag.Get(3), item.Stack{})
	g.says(t, c, "give Alice diamond_sword[custom_name=Sting]", "commands.give.success.single(1, chat.square_brackets(Sting), Alice)")
	g.says(t, c, "give Alice diamond_sword 101", "commands.give.failed.toomanyitems(100, chat.square_brackets(item.minecraft.diamond_sword))")
	g.says(t, c, "clear Alice stone 0", "commands.clear.test.single(130, Alice)")
	g.says(t, c, "clear Alice stone 100", "commands.clear.success.single(100, Alice)")
	g.says(t, c, "clear Alice dirt", "clear.failed.single(Alice)")
	g.says(t, c, "clear @a *[custom_name=Sting]", "commands.clear.success.single(1, Alice)")
	g.says(t, c, "clear", "permissions.requires.player")
	g.join("Bob", 0, 0, 0, 4)
	c.Run(c.ConsoleSource(false), "clear Alice")
	for protocol, want := range map[int32]string{namesCleared - 1: "commands.clear.success.multiple(2, 2)", namesCleared: "commands.clear.success.single(2, Alice)"} {
		g.data.Version.Protocol = protocol
		alice.bag.Set(0, item.Stack{Item: 1, Count: 2})
		g.says(t, c, "clear @a", want)
	}

	g.says(t, c, "enchant Alice sharpness", "commands.enchant.failed.itemless(Alice)")
	alice.bag.Set(0, item.Stack{Item: 1, Count: 1})
	g.says(t, c, "enchant Alice sharpness", "commands.enchant.failed.incompatible(block.minecraft.stone)")
	alice.bag.Set(0, item.Stack{Item: 4, Count: 1})
	g.says(t, c, "enchant Alice sharpness 6", "commands.enchant.failed.level(6, 5)")
	g.says(t, c, "enchant Alice sharpness 5", "commands.enchant.success.single(enchantment.minecraft.sharpness enchantment.level.5, Alice)")
	g.says(t, c, "enchant Alice smite", "commands.enchant.failed.incompatible(item.minecraft.diamond_sword)")
	g.says(t, c, "enchant Alice binding_curse", "commands.enchant.success.single(enchantment.minecraft.binding_curse, Alice)")
	levels, _ := c.component(alice.bag.Get(0), "enchantments")
	equal(t, "enchantments", levels.(interface{ Len() int }).Len(), 2)
	for args, want := range map[string]string{
		"stone": "white", "stone[rarity=uncommon]": "yellow", "stone[rarity=rare]": "aqua", "stone[rarity=epic]": "light_purple",
		"stone[enchantments={sharpness:1}]": "aqua", "stone[rarity=uncommon,enchantments={sharpness:1}]": "aqua",
		"stone[rarity=rare,enchantments={sharpness:1}]": "light_purple", "stone[rarity=epic,enchantments={sharpness:1}]": "light_purple",
		"stone[enchantments={}]": "white",
	} {
		stack, ok := command.ReadWhole[item.Stack](command.Items(g.data, c.env.Components), args, c.ConsoleSource(false))
		color, _ := c.itemLabel(stack).Value.(*nbt.Compound).String("color")
		if !ok || color != want {
			t.Errorf("%s has the colour %q, want %q", args, color, want)
		}
	}
	named, _ := command.ReadWhole[item.Stack](command.Items(g.data, c.env.Components), "stone[custom_name=Sting]", c.ConsoleSource(false))
	if s := nbt.Format(c.itemLabel(named).Value); !strings.Contains(s, "italic:1b") {
		t.Errorf("a name of its own is %s", s)
	}
	g.says(t, c, "clear Alice *[enchantments~[{enchantments:sharpness,levels:{min:3}}]] 0", "commands.clear.test.single(1, Alice)")
	g.says(t, c, "clear Alice *[enchantments~[{enchantments:smite}]] 0", "clear.failed.single(Alice)")
}

func TestBlocks(t *testing.T) {
	g := newGame()
	c := New(g.env())
	at := geom.BlockPos{X: 1, Y: 2, Z: 3}
	world := g.levels[0].Blocks
	g.says(t, c, "setblock 1 2 3 oak_log[axis=z]", "commands.setblock.success(1, 2, 3)")
	s, _ := world.Get(at)
	equal(t, "state", s, 5)
	g.did(t, "notify 1 2 3")
	g.says(t, c, "setblock 1 2 3 stone keep", "commands.setblock.failed")
	g.says(t, c, "setblock 1 2 3 stone strict", "commands.setblock.success(1, 2, 3)")
	g.did(t, "strict")
	g.says(t, c, "setblock 1 2 3 stone", "commands.setblock.failed")
	g.says(t, c, "setblock 1 2 3 air destroy", "commands.setblock.success(1, 2, 3)")
	g.did(t, "break 1", "notify 1 2 3")
	g.says(t, c, "setblock 100 2 3 stone", "argument.pos.unloaded")
	g.says(t, c, "setblock 1 256 3 stone", "argument.pos.outofworld")

	g.says(t, c, "fill 0 0 0 2 2 2 stone", "commands.fill.success(27)")
	g.says(t, c, "fill 0 0 0 2 2 2 stone", "commands.fill.failed")
	g.says(t, c, "fill 2 2 2 0 0 0 oak_log hollow", "commands.fill.success(27)")
	s, _ = world.Get(geom.BlockPos{X: 1, Y: 1, Z: 1})
	equal(t, "inside", s, 0)
	g.says(t, c, "fill 0 0 0 2 2 2 stone outline", "commands.fill.success(26)")
	g.says(t, c, "fill 0 0 0 2 2 2 dirt replace #logs", "commands.fill.failed")
	g.says(t, c, "fill 0 0 0 2 2 2 dirt replace stone", "commands.fill.success(26)")
	g.says(t, c, `fill 0 0 0 2 2 2 chest{Lock:"x"} keep`, "commands.fill.success(1)")
	g.says(t, c, `fill 0 0 0 2 2 2 stone replace chest{Lock:"y"}`, "commands.fill.failed")
	g.says(t, c, `fill 0 0 0 2 2 2 stone replace chest[facing=north]{Lock:"x"}`, "commands.fill.success(1)")
	g.says(t, c, "fill 0 0 0 9 9 9 stone", "commands.fill.toobig(100, 1000)")
}

// Every block of the box counts as work, because a function may fill it again and again.
func TestFillEffort(t *testing.T) {
	for _, enough := range []bool{true, false} {
		g := newGame()
		c := New(g.env())
		src := c.ConsoleSource(true)
		end := c.begin(src)
		if c.effort = 27/filledPerWork + 1; !enough {
			c.effort--
		}
		_, ok := c.Run(src, "fill 0 0 0 2 2 2 stone outline")
		end()
		equal(t, "it is no failure", ok, true)
		s, _ := g.levels[0].Blocks.Get(geom.BlockPos{})
		equal(t, "a corner was filled", s != 0, enough)
	}
}

// A block that is destroyed may drop something, which is as much work as loot on the ground. The box is still finished.
func TestDestroyEffort(t *testing.T) {
	g := newGame()
	c := New(g.env())
	src := c.ConsoleSource(true)
	defer c.begin(src)()
	for _, x := range []struct {
		line           string
		blocks, broken int
	}{
		{"fill 0 0 0 2 2 2 stone destroy", 27, 0}, {"fill 0 0 0 2 2 2 dirt destroy", 27, 27}, {"fill 0 0 0 2 2 2 stone", 27, 0}, {"setblock 0 0 0 dirt destroy", 1, 1},
	} {
		before := c.effort
		n, _ := c.Run(src, x.line)
		equal(t, x.line, n, x.blocks)
		if took := before - c.effort; took < x.broken*dropEffort || took > x.broken*dropEffort+27 {
			t.Errorf("%s is %d work", x.line, took)
		}
	}
	c.effort = 100
	n, _ := c.Run(src, "fill 0 0 0 2 2 2 stone destroy")
	equal(t, "blocks of the last box", n, 27)
	equal(t, "the line is over", c.left < 0, true)
}

func TestEntityCommands(t *testing.T) {
	g := newGame()
	c := New(g.env())
	alice := g.join("Alice", 0, 0, 0, 4)
	g.says(t, c, "summon cow", "commands.summon.success(entity.minecraft.cow)")
	cow := g.levels[0].Ents.(*store).all[1]
	equal(t, "place", cow.Body.Pos, geom.Vec3{X: 8, Y: 64, Z: 8})
	g.says(t, c, `summon pig 1 2 3 {CustomName:"Babe"}`, "commands.summon.success(Babe)")
	g.says(t, c, "summon player", "entity.not_summonable(minecraft:player)")
	g.says(t, c, "summon cow 30000001 0 0", "commands.summon.invalidPosition")
	for failure, want := range map[error]string{ErrPeaceful: "commands.summon.failed.peaceful", ErrDuplicate: "commands.summon.failed.uuid", ErrSummon: "commands.summon.failed"} {
		g.failure = failure
		g.says(t, c, "summon cow", want)
	}
	g.failure = errors.New("disk on fire")
	g.says(t, c, "summon cow", "Command /summon cow failed: disk on fire", "command.failed")

	g.says(t, c, "effect give Alice speed 10 2 true", "commands.effect.give.success.single(1, Alice)")
	g.says(t, c, "effect give Alice speed infinite", "commands.effect.give.success.single(1, Alice)")
	g.says(t, c, "effect give Alice instant_health", "commands.effect.give.success.single(1, Alice)")
	g.says(t, c, "effect give @e speed", "commands.effect.give.success.multiple(3, 3)")
	g.did(t, "effect 0 on 1: 200 ticks, amplifier 2, particles false", "effect 0 on 1: -1 ticks, amplifier 0, particles true",
		"effect 2 on 1: 1 ticks, amplifier 0, particles true", "effect 0 on 1: 600 ticks, amplifier 0, particles true",
		"effect 0 on 2: 600 ticks, amplifier 0, particles true", "effect 0 on 3: 600 ticks, amplifier 0, particles true")
	g.says(t, c, "effect clear Alice", "commands.effect.clear.everything.success.single(Alice)")
	g.says(t, c, "effect clear @e speed", "commands.effect.clear.specific.success.multiple(3, 3)")
	g.says(t, c, "effect clear", "permissions.requires.entity")
	g.refuse = true
	g.says(t, c, "effect give Alice speed", "commands.effect.give.failed.single(1, Alice)")
	g.says(t, c, "effect clear Alice", "commands.effect.clear.everything.failed")
	g.says(t, c, "effect clear @e speed", "commands.effect.clear.specific.failed.multiple(3)")

	g.says(t, c, "xp add Alice 5 levels", "commands.experience.add.levels.success.single(5, Alice)")
	g.says(t, c, "xp set Alice 6", "commands.experience.set.points.success.single(6, Alice)")
	g.says(t, c, "xp set Alice 7 points", "commands.experience.set.points.invalid")
	g.says(t, c, "xp query Alice levels", "commands.experience.query.levels(Alice, 5)")
	equal(t, "experience", alice.xp, [2]int32{5, 6})

	g.says(t, c, "kill @e[type=!player]", "commands.kill.success.multiple(2)")
	g.says(t, c, "kill @e[type=!player]", "argument.entity.notfound.entity")
	g.says(t, c, "kill", "permissions.requires.entity")
}

func TestWorldState(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.join("Alice", 1.5, 2, -3.5, 4)
	g.says(t, c, "gamerule keep_inventory", "commands.gamerule.query(keep_inventory, false)")
	g.says(t, c, "gamerule minecraft:keep_inventory true", "commands.gamerule.set(keep_inventory, true)")
	g.says(t, c, "gamerule keep_inventory true", "commands.gamerule.not_set(keep_inventory, true)")
	g.says(t, c, "gamerule random_tick_speed 0", "commands.gamerule.set(random_tick_speed, 0)")
	g.says(t, c, "difficulty", "commands.difficulty.query(options.difficulty.easy)")
	g.says(t, c, "difficulty easy", "commands.difficulty.failure(options.difficulty.easy)")
	g.data.Version.Protocol = namesDifficulties - 1
	g.says(t, c, "difficulty easy", "commands.difficulty.failure(easy)")
	g.data.Version.Protocol = 779
	g.says(t, c, "difficulty hard", "commands.difficulty.success(options.difficulty.hard)")
	equal(t, "difficulty", g.level, 3)
	g.says(t, c, "weather rain 10s", "commands.weather.set.rain")
	g.did(t, "weather 1 for 200")
	g.says(t, c, "weather thunder", "commands.weather.set.thunder")
	if !strings.HasPrefix(g.done[0], "weather 2 for ") {
		t.Error(g.done)
	}
	g.done = nil
	g.says(t, c, "seed", "commands.seed.success(chat.square_brackets(-42))")
	g.says(t, c, "setworldspawn 1 2 3", "commands.setworldspawn.success(1, 2, 3, 0.0, 0.0, minecraft:overworld)")
	g.says(t, c, "spawnpoint Alice", "commands.spawnpoint.success.single(8, 64, 8, 0.0, 0.0, minecraft:overworld, Alice)")
	g.says(t, c, "spawnpoint Alice 1 2 3 190 95", "commands.spawnpoint.success.single(1, 2, 3, -170.0, 90.0, minecraft:overworld, Alice)")
	g.did(t, "world spawn {1 2 3} {0 0}", "spawn of Alice {8 64 8} {0 0}", "spawn of Alice {1 2 3} {-170 90}")
	g.says(t, c, "spawnpoint Alice 30000000 0 0", "argument.pos.outofbounds")
	for _, line := range []string{"setworldspawn", "setworldspawn ~ ~ ~", "spawnpoint Alice", "spawnpoint Alice ~ ~ ~"} {
		g.says(t, c, "execute positioned 40000000 5 5 run "+line, "argument.pos.outofbounds")
		g.says(t, c, "execute positioned 3000000000 5 5 run "+line, "argument.pos.outofbounds")
	}
	g.did(t)
	g.says(t, c, "minecraft:version", "commands.version.header", "commands.version.id(26.4.1)", "commands.version.name(26.4.1)",
		"commands.version.data(5141)", "commands.version.protocol(779, 0x30b)")
}

func TestTime(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.says(t, c, "time query gametime", "commands.time.query.gametime(5000)")
	g.says(t, c, "time query time", "commands.time.query.absolute(minecraft:overworld, 30000)")
	g.says(t, c, "time query day", "commands.time.query.timeline(minecraft:day, 6000)")
	g.says(t, c, "time query day repetition", "commands.time.query.timeline.repetitions(minecraft:day, 1)")
	g.says(t, c, "time of the_end query day", "commands.time.wrong_timeline_for_clock(minecraft:day, minecraft:the_end)")
	g.says(t, c, "time set noon", "commands.time.set.already_at_time_marker(minecraft:overworld, minecraft:noon)")
	g.says(t, c, "time set day", "commands.time.set.time_marker(minecraft:overworld, minecraft:day)")
	equal(t, "the next morning", g.clocks[0].Ticks, 49000)
	g.says(t, c, "time set nonsense", "commands.time.no_time_marker_found(minecraft:nonsense, minecraft:overworld)")
	g.says(t, c, "time set 1d", "commands.time.set.absolute(minecraft:overworld, 24000)")
	g.says(t, c, "time set 24000", "commands.time.set.already_at_time(minecraft:overworld, 24000)")
	g.says(t, c, "time add 10s", "commands.time.set.absolute(minecraft:overworld, 24200)")
	g.says(t, c, "time add -2d", "commands.time.set.absolute(minecraft:overworld, 0)")
	g.says(t, c, "time of the_end pause", "commands.time.pause(minecraft:the_end)")
	g.says(t, c, "time of the_end pause", "commands.time.pause.already_paused(minecraft:the_end)")
	g.says(t, c, "time of the_end resume", "commands.time.resume(minecraft:the_end)")
	g.says(t, c, "time resume", "commands.time.pause.already_running(minecraft:overworld)")
	g.says(t, c, "time rate 2.5", "commands.time.rate(minecraft:overworld, 2.5)")
	g.says(t, c, "time rate 2.5", "commands.time.rate.already_same(minecraft:overworld, 2.5)")
	same(t, "markers", c.Complete("time set "), "time set minecraft:day", "time set minecraft:midnight", "time set minecraft:night", "time set minecraft:noon")
	same(t, "timelines", c.Complete("time query m"), "time query minecraft:day", "time query minecraft:moon")
	same(t, "other clock", c.Complete("time of the_end set d"))
	alice := g.join("Alice", 0, 0, 0, 4)
	c.Run(PlayerSource(alice, g.levels[1]), "time set 5")
	same(t, "no clock", alice.said(), "commands.time.no_default_clock(minecraft:the_nether)")
}

// Versions without world clocks and without some of the messages behave in the older way.
func TestOlderVersions(t *testing.T) {
	g := newGame()
	delete(g.data.Reg, clocks)
	g.clocks[registry.None] = Clock{Ticks: 30000}
	env := g.env()
	var err error
	if env.Lang, err = command.ParseLang([]byte(`{"commands.time.set":"time := %s","commands.time.query":"time = %s","commands.gamerule.set":"%s := %s",
		"commands.effect.give.success.single":"gave %s to %s","commands.effect.clear.specific.success.multiple":"took %s from %s"}`), nil); err != nil {
		t.Fatal(err)
	}
	c := New(env)
	g.join("Alice", 0, 0, 0, 4)
	g.join("Bob", 0, 0, 0, 0)
	g.says(t, c, "time query daytime", "time = 6000")
	g.says(t, c, "time query day", "time = 1")
	g.says(t, c, "time query gametime", "time = 5000")
	g.says(t, c, "time add 2d", "time := 6000")
	equal(t, "added", g.clocks[registry.None].Ticks, 78000)
	g.says(t, c, "time set night", "time := 13000")
	g.says(t, c, "time set 1.5d", "time := 36000")
	equal(t, "set", g.clocks[registry.None].Ticks, 36000)
	g.says(t, c, "time add -1", "argument.time.tick_count_too_low", "...ime add -1command.context.here")

	g.says(t, c, "gamerule keep_inventory true", "keep_inventory := true")
	g.says(t, c, "gamerule keep_inventory true", "keep_inventory := true")
	g.says(t, c, "effect give Alice speed", "gave effect.minecraft.speed to Alice")
	g.says(t, c, "effect clear @a speed", "took effect.minecraft.speed from 2")
	g.refuse = true
	g.says(t, c, "effect give Alice speed", "commands.effect.give.failed")
	g.says(t, c, "effect clear @a speed", "commands.effect.clear.specific.failed")

	env = newGame().env()
	env.Lang = new(command.Lang)
	c = New(env)
	for _, line := range []string{"time pause", "time resume", "time rate 2", "time set 5", "time set noon"} {
		for range 2 {
			if _, ok := c.Run(c.ConsoleSource(true), line); !ok {
				t.Errorf("%s fails when it changes nothing", line)
			}
		}
	}
}

func TestBorder(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.says(t, c, "worldborder get", "commands.worldborder.get(100)")
	g.says(t, c, "worldborder set 100", "commands.worldborder.set.failed.nochange")
	g.says(t, c, "worldborder set 0.5", "commands.worldborder.set.failed.small")
	g.says(t, c, "worldborder add 59999900", "commands.worldborder.set.failed.big(5.9999968E7)")
	g.says(t, c, "worldborder set 50 5s", "commands.worldborder.set.shrink(50.0, 5.00)")
	equal(t, "shrinking", g.border, Border{Size: 100, Target: 50, Ticks: 100})
	g.says(t, c, "worldborder add 10 1", "commands.worldborder.set.grow(110.0, 5.05)")
	g.says(t, c, "worldborder set 20.25", "commands.worldborder.set.immediate(20.3)")
	equal(t, "size", g.border, Border{Size: 20.25, Target: 20.25})
	g.says(t, c, "worldborder center 1 2.5", "commands.worldborder.center.success(1.50, 2.50)")
	g.says(t, c, "worldborder center 1.5 2.5", "commands.worldborder.center.failed")
	huge := "1" + strings.Repeat("0", 400)
	for _, line := range []string{"worldborder center 30000000 0", "worldborder center ^" + huge + " ^" + huge, "execute rotated " + huge[:41] + " 0 positioned ^ ^ ^1 run worldborder center ~ ~"} {
		g.says(t, c, line, "commands.worldborder.set.failed.far(2.9999984E7)")
	}
	equal(t, "center", g.border.X, 1.5)
	g.says(t, c, "worldborder damage amount 0.2", "commands.worldborder.damage.amount.success(0.20)")
	g.says(t, c, "worldborder damage amount 0.2", "commands.worldborder.damage.amount.failed")
	g.says(t, c, "worldborder damage buffer 5", "commands.worldborder.damage.buffer.success(5.00)")
	g.says(t, c, "worldborder warning distance 5", "commands.worldborder.warning.distance.success(5)")
	g.says(t, c, "worldborder warning time 15s", "commands.worldborder.warning.time.success(15.00)")
	g.says(t, c, "worldborder warning time 15s", "commands.worldborder.warning.time.failed")
}

func TestServerCommands(t *testing.T) {
	g := newGame()
	c := New(g.env())
	g.says(t, c, "save-off", "commands.save.disabled")
	g.says(t, c, "save-off", "commands.save.alreadyOff")
	g.says(t, c, "save-on", "commands.save.enabled")
	g.says(t, c, "save-on", "commands.save.alreadyOn")
	g.says(t, c, "save-all flush", "commands.save.saving")
	g.save(errors.New("disk full"))
	same(t, "failed save", g.console[1:], "The world could not be saved: disk full", "commands.save.failed")
	g.says(t, c, "plugins", "Server Plugins (0):")
	g.says(t, c, "reload", "Gopher does not reload plugins or data while it runs. Restart the server instead.")
}

func TestMistakesStayUnexplained(t *testing.T) {
	g := newGame()
	env := g.env()
	env.QuietErrors = true
	c, alice := New(env), g.join("Alice", 0, 0, 0, 4)
	src := PlayerSource(alice, g.levels[0])
	c.Run(src, "gamemode nonsense")
	same(t, "a mistake", alice.said())
	c.Run(src, "nonsense")
	same(t, "a command that nobody knows", alice.said()[:1], "command.unknown.command")
	c.Run(src, "kick Bob")
	same(t, "a command that does not work", alice.said(), "argument.entity.notfound.player")
}

func TestAnswerToUnknownCommands(t *testing.T) {
	g := newGame()
	env, own := g.env(), text.Plain("What?")
	env.Unknown = &own
	g.says(t, New(env), "nonsense", "What?")
	own = text.Plain("")
	g.says(t, New(env), "nonsense")
}

func TestMissingParts(t *testing.T) {
	g := newGame()
	full := g.env()
	c := New(Env{Data: full.Data, Lang: full.Lang, Print: full.Print, Players: g, Entities: g, Components: full.Components, Levels: full.Levels})
	g.says(t, c, "list", "commands.list.players(0, 20, )")
	g.says(t, c, "stop", "command.unknown.command", "stopcommand.context.here")
}
