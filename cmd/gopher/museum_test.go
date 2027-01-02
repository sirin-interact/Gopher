package main

import (
	_ "embed"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/tools/bots/client"
)

//go:embed testdata/museum.txt
var museumText string

// museum is a world with everything that a world can have, made by commands, and what to ask a server about it.
type museum struct {
	k         *kit
	chests    []string // commands that fill the chests with items
	inventory []string // the same for Alice
	build     []string
	questions []string
	about     map[string]string // what is behind a question
}

const (
	museumHeight = 180
	perRow       = 15
)

// lines returns the lines of a part that count for a version.
func (m *museum) lines(part string) (all []string) {
	_, text, _ := strings.Cut(museumText, "\n["+part+"]\n")
	text, _, _ = strings.Cut(text, "\n[")
	here := dataVersions[m.k.version]
	for line := range strings.Lines(text) {
		line = strings.TrimSpace(line)
		if condition, rest, ok := strings.Cut(line, " "); ok && strings.ContainsRune("<>", rune(line[0])) {
			older := here < dataVersions[strings.TrimLeft(condition, "<>=")]
			if older != (condition[0] == '<') {
				continue
			}
			line = rest
		}
		if line != "" {
			all = append(all, line)
		}
	}
	return all
}

// oldState puts the state of a block into the form of older versions.
func (m *museum) state(line string) string {
	if strings.Contains(line, "@{") && dataVersions[m.k.version] < dataVersions["26.3"] {
		line = strings.NewReplacer("@{id:", "{Name:", "properties:", "Properties:").Replace(line)
	}
	return strings.ReplaceAll(line, "@{", "{")
}

func (m *museum) names(registry key.Key) (all []string) {
	for _, name := range m.k.data.Reg[registry].Keys {
		all = append(all, strings.TrimPrefix(string(name), "minecraft:"))
	}
	return all
}

var (
	// unsuited are entities that go at once, need a world of their own, or belong to somebody.
	unsuited = []string{
		"player", "fishing_bobber", "lightning_bolt", "evoker_fangs", "ender_dragon", "wither", "firework_rocket", "eye_of_ender", "potion", "splash_potion", "lingering_potion", "snowball", "egg", "ender_pearl",
		"experience_bottle", "wind_charge", "breeze_wind_charge", "small_fireball", "fireball", "dragon_fireball", "wither_skull", "llama_spit", "shulker_bullet", "leash_knot",
	}
	hanging  = []string{"item_frame", "glow_item_frame", "painting", "cushion"}
	lifeless = []string{"item", "experience_orb", "marker", "area_effect_cloud", "falling_block"}
	itemLine = regexp.MustCompile(`^(.*\S) (\d+)$`)
)

func newMuseum(k *kit) *museum {
	m := &museum{k: k, about: map[string]string{}}
	build := func(format string, args ...any) { m.build = append(m.build, fmt.Sprintf(format, args...)) }
	ask := func(format string, args ...any) { m.questions = append(m.questions, fmt.Sprintf(format, args...)) }
	orders := m.lines("orders")
	m.build = append(m.build, orders...)
	for _, order := range orders {
		if strings.HasPrefix(order, "gamerule ") { // on Paper each world has its own
			for _, dimension := range []string{"the_nether", "the_end"} {
				build("execute in minecraft:%s run %s", dimension, order)
			}
		}
	}
	blocks := m.names("minecraft:block")
	for i, block := range m.lines("blocks") {
		if name := block[:strings.IndexAny(block+"[", "[{")]; slices.Contains(blocks, name) {
			x, z := 2+i%20*3, 2+i/20*3
			build("setblock %d %d %d %s strict", x, museumHeight, z, block)
			if k.data.Reg["minecraft:block_entity_type"] != nil {
				ask("data get block %d %d %d", x, museumHeight, z)
			}
		}
	}
	const inChest = 27
	for i, line := range m.lines("items") {
		parts := itemLine.FindStringSubmatch(line)
		x := 2 + i/inChest*3
		if i%inChest == 0 {
			build("setblock %d %d 40 chest", x, museumHeight)
			ask("data get block %d %d 40", x, museumHeight)
		}
		m.chests = append(m.chests, fmt.Sprintf("item replace block %d %d 40 container.%d with %s %s", x, museumHeight, i%inChest, parts[1], parts[2]))
		switch {
		case i < 27:
			m.inventory = append(m.inventory, fmt.Sprintf("item replace entity Alice inventory.%d with %s %s", i, parts[1], parts[2]), fmt.Sprintf("item replace entity Alice enderchest.%d with %s %s", i, parts[1], parts[2]))
		case i < 36:
			m.inventory = append(m.inventory, fmt.Sprintf("item replace entity Alice hotbar.%d with %s %s", i-27, parts[1], parts[2]))
		}
	}
	more := map[string]string{}
	for _, line := range m.lines("things") {
		name, data, _ := strings.Cut(line, " ")
		more[name] = m.state(data)
	}
	for i, name := range m.names("minecraft:entity_type") {
		if slices.Contains(unsuited, name) {
			continue
		}
		x, z := 66+i%perRow*4, 2+i/perRow*4
		data := fmt.Sprintf(`Tags:["museum","t%d"]`, i)
		switch {
		case name == "painting":
			build("setblock %d %d %d stone", x, museumHeight, z+1)
		case slices.Contains(hanging, name):
			build("setblock %d %d %d stone", x, museumHeight-1, z)
		}
		if name != "marker" {
			data += fmt.Sprintf(`,Rotation:[%df,0f],NoGravity:1b,CustomName:{text:"%s %d",color:"aqua"},data:{plugin:{x:%d}}`, i%4*90, name, i, i)
		}
		if !slices.Contains(lifeless, name) {
			data += ",Silent:1b,Invulnerable:1b"
		}
		if slices.Contains(k.data.Entities[i].Classes, "Mob") {
			data += ",NoAI:1b,PersistenceRequired:1b"
		}
		if slices.Contains(hanging, name) {
			data += fmt.Sprintf(",Pos:[%d.5d,%dd,%d.5d]", x, museumHeight, z) // or it takes the place for one far away
		}
		if own := more[name]; own != "" {
			data += "," + strings.ReplaceAll(own, "HERE", fmt.Sprintf("%d,%d,%d", x, museumHeight, z))
		}
		build("summon %s %d.5 %d %d.5 {%s}", name, x, museumHeight, z, data)
		ask("data get entity @e[tag=t%d,limit=1]", i)
		m.about[m.questions[len(m.questions)-1]] = name
	}
	for i, name := range blocks {
		if name != "air" && name != "moving_piston" {
			build("setblock %d %d %d %s strict", 161+i%47*2, museumHeight, 1+i/47*2, name)
		}
	}
	for _, tag := range []string{"mount", "boat", "kept"} {
		ask("data get entity @e[tag=%s,limit=1]", tag)
	}
	for _, name := range []string{"Alice", "Bob", "Carl", "Dora", "Eve", "Finn"} {
		ask("data get entity %s", name)
	}
	m.questions = append(m.questions, "data get storage a:store", "data get storage a:other", "scoreboard objectives list", "scoreboard players list", "scoreboard players list Alice", "scoreboard players list #fake",
		"team list", "team list reds", "bossbar list", "bossbar get a:bar value", "bossbar get a:bar max", "worldborder get", "time query day", "time query daytime", "forceload query", "execute in minecraft:the_nether run forceload query",
		"seed", "difficulty", "banlist", "whitelist list", "data get block 20 180 20", "execute in minecraft:the_nether run data get block 5 100 5", "execute in minecraft:the_end run data get block 5 100 5",
		"execute in kept:hall run data get block 1 5 1", "function kept:look")
	return m
}

// asks runs commands one after the other and returns what the server says to each.
func (r *running) asks(lines ...string) (answers []string) {
	r.Helper()
	const most = 40
	for len(lines) > most {
		answers = append(answers, r.asks(lines[:most]...)...)
		lines = lines[most:]
	}
	r.mu.Lock()
	from := r.said.Len()
	r.mu.Unlock()
	asked := time.Now().UnixNano()
	for i, line := range lines {
		r.command("minecraft:" + line)
		r.command(fmt.Sprintf("minecraft:data get storage asked:%d-%d-", asked, i))
	}
	r.expect(regexp.MustCompile(fmt.Sprintf(`asked:%d-%d-.*\n`, asked, len(lines)-1)), 2*time.Minute)
	said := busy.ReplaceAllString(r.output()[from:], "")
	for i := range lines {
		answer, rest, _ := strings.Cut(said, fmt.Sprintf("asked:%d-%d-", asked, i))
		_, said, _ = strings.Cut(rest, "\n")
		answers = append(answers, answer[:strings.LastIndexByte(answer, '\n')+1])
	}
	return answers
}

// busy is what the server says by itself on a slow machine.
var busy = regexp.MustCompile(`(?m)^.*A tick took .*\n`)

var refused = regexp.MustCompile(`<--\[HERE]|(?i)unable to|could not|invalid|failed|unknown|not loaded|not a valid|expected|malformed|unhandled|error|no entity was found`)

// orders runs commands that have to work.
func (r *running) orders(lines ...string) {
	r.Helper()
	for i, answer := range r.asks(lines...) {
		if refused.MatchString(answer) {
			r.Errorf("%s: %s", lines[i], answer)
		}
	}
}

// writeHall makes a datapack with a dimension, functions, an advancement and a biome of its own.
func writeHall(t *testing.T, k *kit, pack string) {
	t.Helper()
	format := strings.ReplaceAll(k.data.Version.Packs, ".", ",")
	biome, _ := k.data.File("data/minecraft/worldgen/biome/plains.json")
	for name, content := range map[string]string{
		"pack.mcmeta":                         `{"pack":{"description":"a hall","min_format":[` + format + `],"max_format":[` + format + `]}}`,
		"data/kept/worldgen/biome/moss.json":  string(biome),
		"data/kept/dimension/hall.json":       `{"type":"minecraft:overworld","generator":{"type":"minecraft:flat","settings":{"biome":"kept:moss","layers":[{"block":"minecraft:bedrock","height":1},{"block":"minecraft:glass","height":3}],"structure_overrides":[]}}}`,
		"data/kept/function/later.mcfunction": "say later\n",
		"data/kept/function/never.mcfunction": "say never\n",
		"data/kept/function/look.mcfunction":  "scoreboard players get #fake pts\n",
		"data/kept/advancement/seen.json":     `{"criteria":{"one":{"trigger":"minecraft:impossible"},"two":{"trigger":"minecraft:impossible"}}}`,
	} {
		name = filepath.Join(pack, filepath.FromSlash(name))
		if err := errors.Join(os.MkdirAll(filepath.Dir(name), 0o755), os.WriteFile(name, []byte(content), 0o644)); err != nil {
			t.Fatal(err)
		}
	}
}

// guestbook are the players of the museum.
type guestbook struct{ alice, bob, carl, dora, eve, finn bot }

func (r *running) greets() (v guestbook) {
	r.Helper()
	for name, b := range map[string]*bot{"Alice": &v.alice, "Bob": &v.bob, "Carl": &v.carl, "Dora": &v.dora, "Eve": &v.eve, "Finn": &v.finn} {
		*b = r.join(client.Options{Name: name, Lenient: true})
	}
	return v
}

// opens fills the museum. The players stay where they are.
func (m *museum) opens(r *running) guestbook {
	r.Helper()
	r.orders(m.build...)
	r.orders(m.chests...)
	v := r.greets()
	at := func(who string, x, y, z float64) string {
		return fmt.Sprintf("tp %s %.1f %.1f %.1f 90 10", who, x, y, z)
	}
	r.orders("gamemode creative Bob", "gamemode spectator Carl", "gamemode survival Alice", "gamemode adventure Eve", "gamemode creative Finn", "gamemode survival Dora",
		at("Alice", 10.5, museumHeight, 60.5), at("Bob", 12.5, museumHeight, 50.5), at("Carl", 14.5, museumHeight+5, 50.5), at("Dora", 84.5, museumHeight, 58.5), at("Eve", 16.5, museumHeight, 50.5), at("Finn", 88.5, museumHeight, 58.5))
	r.orders(m.inventory...)
	r.orders("item replace entity Alice armor.head with golden_helmet[enchantments={protection:2}]", "item replace entity Alice armor.chest with elytra", "item replace entity Alice armor.legs with diamond_leggings",
		"item replace entity Alice armor.feet with diamond_boots", "item replace entity Alice weapon.offhand with shield", "xp set Alice 27 levels", "xp set Alice 11 points", "effect give Alice regeneration 9999 1 true",
		"effect give Alice health_boost infinite 2", "effect give Bob speed infinite 0", "effect give Bob speed 30 3", "attribute Alice max_health base set 30", "attribute Alice scale modifier add x:y 0.5 add_multiplied_base",
		"advancement grant Alice only story/mine_stone", "advancement grant Alice through nether/root", "advancement grant Alice only kept:seen one", "recipe give Alice diamond_sword", "spawnpoint Alice 10 180 58 45 0",
		"tag Alice add hero", "give Bob map 1", "give Bob oak_planks 64", "execute in the_nether run spawnpoint Bob 5 100 5", "ride Dora mount @e[tag=mount,limit=1]", "ride Finn mount @e[tag=boat,limit=1]", "damage Alice 3",
		`summon parrot 10.5 180 59.5 {Tags:["friend"]}`, "data modify entity @e[tag=friend,limit=1] Owner set from entity Alice UUID", "ban-ip 10.1.2.3 spam", "whitelist add Alice", "op Bob")
	r.orders("ban Mallory griefing")
	return v
}

var (
	saysWhen = regexp.MustCompile(`(?m)^\[\d\d:\d\d:\d\d INFO\]: (System chat: )?`)
	changing = regexp.MustCompile(`@e\[[^]]*]|-?\d+`)
	leadsTo  = regexp.MustCompile(`(data|contents): `)
)

// answer compares what two servers say to a question.
func (c *comparison) answer(question, about, before, after string) {
	path := "answer to " + changing.ReplaceAllString(question, "N")
	if about != "" {
		path = "data of " + about
	}
	parse := func(answer string) (string, any) {
		answer = strings.TrimSpace(saysWhen.ReplaceAllString(answer, ""))
		if at := leadsTo.FindStringIndex(answer); at != nil {
			if v, _, err := nbt.ParsePrefix(answer[at[1]:]); err == nil {
				return answer[:at[0]], v
			}
		}
		return answer, nil
	}
	was, a := parse(before)
	is, b := parse(after)
	if a == nil || b == nil {
		if !slices.Equal(slices.Sorted(strings.SplitSeq(was, "\n")), slices.Sorted(strings.SplitSeq(is, "\n"))) { // scores have no order
			c.note(changed, path, "%s: %s to %s", question, was, is)
		}
		return
	}
	if d, ok := a.(*nbt.Compound); ok && about == "" {
		if id, ok := d.String("id"); ok {
			path = "data of " + id
		}
	}
	c.values(a, b, path, question)
}
