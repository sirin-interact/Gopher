package cmds

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/versionpack"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/tick"
	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/geom"
	"github.com/sirin-interact/gopher/internal/domain/item"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/structure"
)

func envDir(t testing.TB, name string) string {
	dir := os.Getenv(name)
	if dir == "" {
		t.Skip(name + " is not set")
	}
	return dir
}

// eachVersion runs f with the data and the messages of every version in GOPHER_PACK_DIR.
func eachVersion(t *testing.T, f func(*testing.T, *game, *Commands)) {
	paths, err := filepath.Glob(filepath.Join(envDir(t, "GOPHER_PACK_DIR"), "*.gvp"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("no packs found: %v", err)
	}
	for _, path := range paths {
		t.Run(strings.TrimSuffix(filepath.Base(path), ".gvp"), func(t *testing.T) {
			d, err := versionpack.Load(versionpack.Options{Pack: path, Bundle: path + "d"})
			if err != nil {
				t.Fatal(err)
			}
			g := gameOf(d)
			g.install(functionFiles)
			env := g.withLedger()
			messages, _ := g.data.Files("assets/minecraft/lang/en_us.json")
			renames, _ := g.data.Files("assets/minecraft/lang/deprecated.json")
			if env.Lang, err = command.ParseLang(messages, renames); err != nil {
				t.Fatal(err)
			}
			env.Marks, env.Interests, env.Painter, env.Templates = &badges{game: g}, nowhere{}, brush{}, drawer{}
			f(t, g, New(env))
		})
	}
}

// brush paints nothing.
type brush struct{}

func (brush) Paint(_ *tick.Level, _ port.Painting, done func(error)) { done(ErrNoRoom) }

// drawer has no structures.
type drawer struct{}

func (drawer) Names() []key.Key                                       { return nil }
func (drawer) Template(_ key.Key, done func(*structure.Structure))    { done(nil) }
func (drawer) Lay(*tick.Level, *structure.Structure, structure.Order) {}

// nowhere has no points of interest.
type nowhere struct{}

func (nowhere) Nearest(_ *tick.Level, _ geom.BlockPos, _ []registry.ID, done func(*geom.BlockPos, registry.ID)) {
	done(nil, 0)
}

// Every item has a name, also string and carrots, whose blocks are called something else, and air.
func TestItemNames(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		for id, it := range g.data.Items {
			if name := c.env.Lang.Plain(c.itemName(item.Stack{Item: registry.ID(id), Count: 1})); strings.Contains(name, ".minecraft.") {
				t.Errorf("%s is called %q", it.Key, name)
			}
		}
	})
}

// catalog also knows what items have without a patch.
type catalog struct {
	testComponents
	items *item.Catalog
}

func (c catalog) Get(s item.Stack, id registry.ID) (any, bool) { return c.items.Get(s, id) }

// The colours are those in the messages of the official 1.21.11 and 26.4.1.
func TestColoursOfItemNames(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		items, err := item.NewCatalog(g.data)
		if err != nil {
			t.Fatal(err)
		}
		c.env.Components = catalog{testComponents{g.data}, items}
		for name, want := range map[string]string{
			"stone": "white", "golden_apple": "white", "creeper_head": "yellow", "experience_bottle": "yellow", "nether_star": "aqua", "enchanted_golden_apple": "aqua", "dragon_egg": "light_purple", "mace": "light_purple",
		} {
			stack := item.Stack{Item: g.data.ID("minecraft:item", key.MC(name)), Count: 1}
			if color, _ := c.itemLabel(stack).Value.(*nbt.Compound).String("color"); color != want {
				t.Errorf("%s has the colour %q, want %q", name, color, want)
			}
		}
	})
}

// Some items are called after what is in them.
func TestNamesOfFilledItems(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		for words, want := range map[string]string{
			"potion":                                                  "Uncraftable Potion",
			"potion[potion_contents={potion:water}]":                  "Water Bottle",
			"potion[potion_contents=water]":                           "Water Bottle",
			"potion[potion_contents={potion:long_night_vision}]":      "Potion of Night Vision",
			"splash_potion[potion_contents={potion:strong_healing}]":  "Splash Potion of Healing",
			"tipped_arrow[potion_contents={potion:poison}]":           "Arrow of Poison",
			"potion[potion_contents={potion:water},custom_name=Milk]": "Milk",
			"compass":                               "Compass",
			"compass[lodestone_tracker={}]":         "Lodestone Compass",
			"shield":                                "Shield",
			"shield[base_color=light_blue]":         "Light Blue Shield",
			"player_head":                           "Player Head",
			"player_head[profile=Notch]":            "Notch's Head",
			"player_head[profile={id:[I;1,2,3,4]}]": "Player Head",
			"written_book[written_book_content={title:Diary,author:Anna}]": "Diary",
			"diamond_sword": "Diamond Sword",
		} {
			s, ok := command.ReadWhole[item.Stack](command.Items(g.data, c.env.Components), words, c.ConsoleSource(false))
			if name := c.env.Lang.Plain(c.itemName(s)); !ok || name != want {
				t.Errorf("%s is called %q, want %q", words, name, want)
			}
		}
	})
}

// Messages call an item that lies around by what it is, after a change too, but not by the name that a player gave the item.
func TestNamesOfDrops(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		drop := g.spawn(g.data.ID("minecraft:entity_type", "minecraft:item"), 0, 0, 0, 0)
		for with, name := range map[string]string{
			"saddle": "Saddle", "air": "Air", `diamond_sword[custom_name="Bob"]`: "Diamond Sword", `diamond_sword[item_name="Tom"]`: "Tom",
		} {
			g.console = nil
			c.Run(c.ConsoleSource(false), "item replace entity @e contents with "+with)
			if len(g.console) != 1 || !strings.Contains(g.console[0], " on "+name+" with [") {
				t.Errorf("%s: %q", with, g.console)
			}
		}
		drop.Extra = nbt.NewCompound().Put("CustomName", "Eve")
		equal(t, "with a name of its own", c.env.Lang.Plain(c.nameOf(drop)), "Eve")
	})
}

// What the official servers put into this chest with the seed 1.
func TestLootOfDungeons(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		c.env.Seed = func(*tick.Level) int64 { return 1 }
		c.Run(c.ConsoleSource(true), "setblock 4 4 4 chest")
		chest := g.chest(0, geom.BlockPos{X: 4, Y: 4, Z: 4})
		c.Run(c.ConsoleSource(true), "random reset minecraft:chests/simple_dungeon 11 true false")
		c.Run(c.ConsoleSource(true), "loot replace block 4 4 4 container.0 loot minecraft:chests/simple_dungeon")
		same(t, "loot", g.content(chest), "0: 1 music_disc_cat", "1: 1 copper_horse_armor", "2: 1 copper_horse_armor", "3: 1 redstone", "4: 1 bread", "5: 1 wheat", "6: 8 bone", "7: 2 rotten_flesh", "8: 6 string")
	})
}

// everyLine makes every command answer and fail in most of its ways.
const everyLine = executeLines + conditionLines + dataLines + lootLines + functionLines + advancementLines + recipeLines + `list; list uuids; help; help tp; help nonsense; nonsense; msg Alice hi; msg Nobody hi; say @a; me waves
gamemode creative Alice; gamemode nonsense; tp Alice 1 2 3; tp @a Bob; tp Alice 30000000 0 0; tp Alice ^ 1 2; tp Alice 1; tp Alice 1 2; tp
give Alice stone 65; give @a diamond_sword[damage=3]; give Alice stone 9999; give Alice nonsense; give Alice stone[nonsense=1]; clear Alice stone; clear Alice stone; clear @a
clear @a dirt; clear Alice *[damage~{damage:3}] 0; enchant Alice sharpness; enchant Bob mending; enchant Alice sharpness 5; enchant Alice sharpness 6; enchant @a sharpness
item replace entity Alice hotbar.3 with stone; item replace entity @a hotbar.3 with air; item replace entity Alice saddle with stone; item replace entity Alice hotbar.3 from entity Alice saddle
setblock 1 2 3 oak_log[axis=z]; setblock 1 2 3 oak_log[axis=z]; setblock 1 2 3 oak_log[nonsense=z]; setblock 1 2 3 oak_log[axis=w]; setblock 100 2 3 stone; setblock 1 999 3 stone
fill 0 0 0 1 1 1 stone; fill 0 0 0 1 1 1 stone; fill 0 0 0 9 9 9 stone; fill 0 0 0 1 1 1 dirt replace #nonsense; fill 0 0 0 1 1 1 dirt replace #logs[axis=x]
summon cow; summon pig 1 2 3 {CustomName:"Babe"}; summon player; summon cow 30000001 0 0; summon cow ~ ~ ~ {a:
effect give Alice speed; effect give @a speed 3 1 true; effect give Alice instant_health infinite; effect give Alice nonsense; effect clear Alice speed; effect clear @a; effect clear @a speed
xp add Alice 5 levels; xp set @a 6; xp set Alice 7 points; xp query Alice levels; experience add Alice 1.5
gamerule keep_inventory; gamerule keep_inventory true; gamerule keep_inventory true; gamerule random_tick_speed x; difficulty; difficulty hard; difficulty hard; weather rain 10s; weather clear; weather thunder 5x
seed; setworldspawn 1 2 3; spawnpoint Alice; spawnpoint @a 1 2 3 190 95; spawnpoint Alice 30000000 0 0; minecraft:version
time set day; time set noon; time set noon; time set 6000; time set 6000; time set -1; time add 1d; time query day; time query gametime; time query daytime; time query time
time pause; time pause; time resume; time resume; time rate 2; time rate 2; time query minecraft:day repetition; time of the_end query time; time of the_end query day; time set nonsense
worldborder get; worldborder set 100; worldborder set 0.5; worldborder add 59999900; worldborder set 50 5s; worldborder add 10 1; worldborder set 20; worldborder center 1 2; worldborder center 1.5 2.5
worldborder center 30000000 0; worldborder damage amount 0.2; worldborder damage amount 0.2; worldborder damage buffer 5; worldborder damage buffer 5; worldborder damage amount -1
worldborder warning distance 5; worldborder warning distance 5; worldborder warning time 15s; worldborder warning time 15s
kick Nobody; ban Carl; ban Carl; ban Nobody; ban-ip 1.2.3.4; ban-ip 10.0.0.2; ban-ip x; banlist; banlist ips; pardon Carl; pardon Carl; pardon-ip x; pardon-ip 1.2.3.4; pardon-ip 1.2.3.4
op Alice; op Alice; deop Alice; deop Alice; whitelist list; whitelist add Alice; whitelist add Alice; whitelist list; whitelist on; whitelist on; whitelist remove Alice; whitelist remove Alice
whitelist reload; whitelist off; whitelist off; save-off; save-off; save-on; save-on; save-all; stop; version; plugins; kick Alice be nice
kill @e[type=pig]; kill @e[type=pig]; kill; kill @x; kill @; kill @e[nonsense=1]; kill @e[limit=0]; kill @e[limit=1,limit=2]; kill @e[distance=5..1]; kill @e[level=-1]; kill @e[type=nonsense]
kill @e[distance=..]; kill @e[sort=nonsense]; kill @e[gamemode=nonsense]; kill @e[distance=-1]; kill @e[name; kill @e[name=a; kill "a; kill "\x"; kill 1234567890abcdefg; gamemode creative @e; tp @e @e; kill a:b c
fill 1 2 3 4 5 6 #logs; clear Alice #nonsense; enchant Alice nonsense; tp Alice 1 2 3 4; tp Alice 1 2 3 facing entity Bob nose; clear Alice; clear; kill @e
scoreboard objectives list; scoreboard players list; scoreboard objectives add a dummy A; scoreboard objectives add a dummy; scoreboard objectives add hp health; scoreboard objectives add t trigger
scoreboard objectives list; scoreboard objectives add b nonsense; scoreboard objectives setdisplay sidebar a; scoreboard objectives setdisplay sidebar a; scoreboard objectives setdisplay sidebar; scoreboard objectives setdisplay sidebar
scoreboard objectives setdisplay nonsense; scoreboard objectives modify a displayname x; scoreboard objectives modify a rendertype hearts; scoreboard objectives modify a displayautoupdate true; scoreboard objectives modify a displayautoupdate false
scoreboard objectives modify a numberformat blank; scoreboard objectives modify a numberformat; scoreboard players set Alice a 1; scoreboard players set @a a 1; scoreboard players set Alice hp 1; scoreboard players set Alice c 1
scoreboard players add Alice a 1; scoreboard players add @a a 1; scoreboard players remove Alice a 1; scoreboard players remove @a a 1; scoreboard players get Alice a; scoreboard players get Nobody a; scoreboard players get * a
scoreboard players list; scoreboard players list Alice; scoreboard players list Nobody; scoreboard players enable Alice a; scoreboard players enable Alice t; scoreboard players enable Alice t; scoreboard players enable @a t
scoreboard players display name Alice a x; scoreboard players display name Alice a; scoreboard players display name @a a x; scoreboard players display name @a a; scoreboard players display numberformat Alice a blank
scoreboard players display numberformat Alice a; scoreboard players display numberformat @a a blank; scoreboard players display numberformat @a a; scoreboard players operation Alice a += Bob a; scoreboard players operation @a a = Bob a
scoreboard players operation Alice a /= Nobody a; scoreboard players operation Alice a ? Bob a; scoreboard players reset Alice a; scoreboard players reset @a a; scoreboard players reset Alice; scoreboard players reset @a; scoreboard objectives remove a
trigger a; trigger t; trigger t add 1; trigger t set 1; trigger hp; team list; team add r; team add r; team list; team list r; team join r Alice; team join r @a; team list r; team join none; team leave Alice; team leave @a; team empty r; team join r; team empty r
team modify r displayName x; team modify r displayName x; team modify r color red; team modify r color red; team modify r color reset; team modify r color pink; team modify r friendlyFire true; team modify r friendlyFire false; team modify r friendlyFire false
team modify r friendlyFire true; team modify r seeFriendlyInvisibles true; team modify r seeFriendlyInvisibles false; team modify r seeFriendlyInvisibles false; team modify r seeFriendlyInvisibles true; team modify r nametagVisibility never
team modify r nametagVisibility never; team modify r deathMessageVisibility hideForOwnTeam; team modify r deathMessageVisibility hideForOwnTeam; team modify r collisionRule pushOwnTeam; team modify r collisionRule pushOwnTeam; team modify r prefix x
team modify r suffix x; team remove r`

func everyLines() []string {
	list := strings.FieldsFunc(everyLine, func(r rune) bool { return r == ';' || r == '\n' })
	for i := range list {
		list[i] = strings.TrimSpace(list[i])
	}
	return list
}

// The console has a text for whatever a command says, in every version.
func TestMessagesOfEveryVersion(t *testing.T) {
	key := regexp.MustCompile(`\b(argument|arguments|bossbar|clear|command|commands|effect|enchantment|entity|gameMode|multiplayer|options|parsing|permissions|slot|snbt)\.[a-z]\w*(\.|\b)`)
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		g.known["Carl"] = [16]byte{15: 9}
		g.says(t, c, "list", "There are 0 of a max of 20 players online: ")
		alice, _ := g.join("Alice", 0, 0, 0, 4), g.join("Bob", 0, 0, 0, 0)
		sword := g.data.Reg["minecraft:item"].ByKey["minecraft:diamond_sword"]
		alice.bag.Set(0, item.Stack{Item: sword, Count: 1})
		for _, line := range everyLines() {
			g.console = nil
			c.Run(c.ConsoleSource(false), line)
			for _, l := range g.console {
				if k := key.FindString(l); k != "" || strings.Contains(l, " failed: ") {
					t.Errorf("%s: %q", line, l)
				}
			}
			if len(g.console) == 0 {
				t.Errorf("%s says nothing", line)
			}
		}
	})
}

func TestFetchProfileOfMannequins(t *testing.T) {
	eachVersion(t, func(t *testing.T, g *game, c *Commands) {
		if !c.env.Lang.Has("commands.fetchprofile.entity.success") {
			t.Skip("no /fetchprofile entity")
		}
		doll, pig := g.spawn(g.data.ID("minecraft:entity_type", "minecraft:mannequin"), 0, 1, 2, 3), g.spawn(g.data.ID("minecraft:entity_type", "minecraft:pig"), 0, 1, 2, 3)
		doll.Tags, pig.Tags = []string{"doll"}, []string{"pig"}
		const links = "Resolved profile for entity Mannequin: [Copy Component] [Give Item] [Summon Mannequin] [Copy [%s head]]"
		g.says(t, c, "fetchprofile entity @e[tag=doll,limit=1]", fmt.Sprintf(links, "unknown player"))
		doll.Extra = nbt.NewCompound().Put("profile", nbt.NewCompound().Put("name", "Alex"))
		g.says(t, c, "fetchprofile entity @e[tag=doll,limit=1]", fmt.Sprintf(links, "Alex"))
		g.says(t, c, "fetchprofile entity @e[tag=pig,limit=1]", "Entity Pig has no profile")

		profile, _ := c.mannequin(doll)
		var does []string
		parts, _ := linksOf(profile).Value.(*nbt.Compound).List("extra")
		for _, l := range parts.Items {
			tree, _ := l.(*nbt.Compound)
			inner, _ := tree.List("with") // the brackets are not part of the link
			if inner.Len() == 0 {
				continue
			}
			tree, _ = inner.Items[0].(*nbt.Compound)
			if click, ok := tree.Compound("click_event"); ok {
				does = append(does, nbt.Format(click))
			}
		}
		want := []string{
			`{action:"copy_to_clipboard",value:'{name:"Alex"}'}`,
			`{action:"run_command",command:'give @s minecraft:player_head[profile={name:"Alex"}]'}`,
			`{action:"run_command",command:'summon minecraft:mannequin ~ ~ ~ {profile:{name:"Alex"}}'}`,
			`{action:"copy_to_clipboard",value:'{player:{name:"Alex"}}'}`,
		}
		if !slices.Equal(does, want) {
			t.Errorf("the links do %q", does)
		}
	})
}
