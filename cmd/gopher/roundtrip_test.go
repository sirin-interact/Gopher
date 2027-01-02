package main

import (
	"cmp"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/domain/geom"
)

var paperReady = regexp.MustCompile(`(?m)^.*Done \(\d+\.\d{3}s\)! For help, type "help".*$`)

// papers returns the folder below GOPHER_PAPERS with Paper for a version: its jar, the eula.txt in which whoever runs the test has
// agreed to the licence of Minecraft, and what the jar has downloaded at its first start.
func papers(t *testing.T, version string) (dir, jar string) {
	t.Helper()
	root := os.Getenv("GOPHER_PAPERS")
	if root == "" {
		t.Skip("GOPHER_PAPERS is not set")
	}
	dir = filepath.Join(root, version)
	jars, _ := filepath.Glob(filepath.Join(dir, "paper-*.jar"))
	if len(jars) == 0 {
		t.Skipf("there is no Paper in %s", dir)
	}
	if agreed, _ := os.ReadFile(filepath.Join(dir, "eula.txt")); !regexp.MustCompile(`(?m)^eula=true\s*$`).Match(agreed) {
		t.Skipf("nobody has agreed to the licence of Minecraft in %s", dir)
	}
	return dir, jars[0]
}

// startPaper runs Paper in a server folder.
func (k *kit) startPaper(t *testing.T, dir string) *running {
	t.Helper()
	home, jar := papers(t, k.version)
	agreed, err := os.ReadFile(filepath.Join(home, "eula.txt"))
	if err != nil {
		t.Fatal(err)
	}
	port := freePort(t)
	settings := filepath.Join(dir, "server.properties")
	content, err := os.ReadFile(settings)
	if err != nil {
		t.Fatal(err)
	}
	content = regexp.MustCompile(`(?m)^server-port=.*$`).ReplaceAll(content, fmt.Appendf(nil, "server-port=%d", port))
	if err := errors.Join(os.WriteFile(settings, content, 0o644), os.WriteFile(filepath.Join(dir, "eula.txt"), agreed, 0o644)); err != nil {
		t.Fatal(err)
	}
	java := "java"
	if home := os.Getenv("JAVA_HOME"); home != "" {
		java = filepath.Join(home, "bin", "java")
	}
	server := exec.Command(java, "-Xms1G", "-Xmx3G", "-DbundlerRepoDir="+home, "-jar", jar, "--nogui")
	server.Dir = dir
	r := k.run(t, server)
	r.expect(paperReady, startLimit)
	r.addr = net.JoinHostPort("127.0.0.1", fmt.Sprint(port))
	return r
}

// complaints lists what a server says about the world with a warning or an error.
func (r *running) complaints() (lines []string) {
	about := regexp.MustCompile(`^\[\d\d:\d\d:\d\d (WARN|ERROR|FATAL)\]: (.*)`)
	for line := range strings.Lines(r.output()) {
		if m := about.FindStringSubmatch(strings.TrimSpace(line)); m != nil {
			lines = append(lines, m[2])
		} else if strings.Contains(line, "Exception") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}
	return lines
}

// harmless is what Paper says about the machine, and about players that have no account.
var harmless = regexp.MustCompile(`OFFLINE/INSECURE|will make no attempt to authenticate|While this makes the game possible|To change this, set "online-mode"|Can't keep up|outdated|behind|` +
	`You can not run|is recommended that you update|running the latest build|^https://papermc|didn't have a version set|\*{10}|moved (too quickly|wrongly)|sun.misc.Unsafe|terminally deprecated|A restricted method|Use --enable-native-access|Restricted methods|This is experimental|A terminally|Please consider reporting|will be removed|java.lang.System::load`)

func snapshot(t *testing.T, dir, to string) {
	t.Helper()
	for name := range partsOf(t, dir) {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(to, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		content, err := os.ReadFile(filepath.Join(dir, name))
		if err == nil {
			err = os.WriteFile(filepath.Join(to, name), content, 0o644)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	// Chunks of more than a megabyte have files of their own.
	err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || filepath.Ext(path) != ".mcc" {
			return err
		}
		name, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		return errors.Join(err, os.WriteFile(filepath.Join(to, name), content, 0o644))
	})
	if err != nil {
		t.Fatal(err)
	}
}

// TestWorldsGoThereAndBack has Paper fill a world with all that the game knows, plays there with Gopher, and has Paper open it again.
// It needs GOPHER_PAPERS, see the function papers. GOPHER_ROUNDS names a folder in which the copies stay for a closer look.
func TestWorldsGoThereAndBack(t *testing.T) { oneByOne(t, testWorldsGoThereAndBack) }

// TestWorldsOfGopherGoToPaper is the same for a world that Gopher has made.
func TestWorldsOfGopherGoToPaper(t *testing.T) { oneByOne(t, testWorldsOfGopherGoToPaper) }

// trip is a server folder on its way, with copies of what each server has left.
type trip struct {
	*testing.T
	k     *kit
	m     *museum
	dir   string
	kept  string
	usual []string // complaints of Paper about a world that nobody else has touched
}

func (k *kit) trip(t *testing.T, name string) *trip {
	t.Helper()
	papers(t, k.version)
	own := *k
	own.args = hostOptions
	x := &trip{T: t, k: &own, kept: filepath.Join(cmp.Or(os.Getenv("GOPHER_ROUNDS"), t.TempDir()), name, k.version)}
	x.dir = own.landFolder(t, "level-seed=20261229\ndifficulty=easy\nenable-command-block=true\nmax-tick-time=-1\nallow-flight=true\n", testPlugin(t, "keeper"))
	// The bots come at once, and land may take long on a busy machine.
	if err := errors.Join(os.WriteFile(filepath.Join(x.dir, "bukkit.yml"), []byte("settings:\n  connection-throttle: -1\n"), 0o644),
		os.WriteFile(filepath.Join(x.dir, "spigot.yml"), []byte("settings:\n  timeout-time: 3600\n"), 0o644), os.MkdirAll(filepath.Join(x.dir, "config"), 0o755),
		os.WriteFile(filepath.Join(x.dir, "config", "paper-global.yml"), []byte("watchdog:\n  early-warning-delay: 3600000\n  early-warning-every: 3600000\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	writeHall(t, &own, filepath.Join(x.dir, "world", "datapacks", "hall"))
	x.m = newMuseum(&own)
	return x
}

// stop is one state of the folder, with what the server has said about it.
type stop struct {
	dir     string
	answers map[string]string
}

func (x *trip) ends(r *running, name string, answers map[string]string) stop {
	x.Helper()
	r.command("stop")
	r.wantEnd(exitOK)
	s := stop{filepath.Join(x.kept, name), answers}
	snapshot(x.T, x.dir, s.dir)
	return s
}

// fills makes a world with everything.
func (x *trip) fills(r *running, name string) stop {
	x.Helper()
	v := x.m.opens(r)
	x.m.settles(r, v)
	r.command("keeper make")
	r.expect(regexp.MustCompile(`KEEPS done with make`), time.Minute)
	v.stay(x.T)
	answers := x.m.leaves(r)
	for _, name := range []string{"world: raid", "world: villager", "world_the_end: dragon", "annex: stand", "world: item", "Alice: data"} {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(answers)), func(key string) bool { return strings.HasPrefix(key, "KEEPS "+name) }) {
			x.Errorf("the museum has no %s", name)
		}
	}
	return x.ends(r, name, answers)
}

// visits opens the world again with Paper.
func (x *trip) visits(name string) stop {
	x.Helper()
	r := x.k.startPaper(x.T, x.dir)
	r.greets()
	s := x.ends(r, name, x.m.answers(r))
	for _, line := range r.complaints() {
		if !harmless.MatchString(line) && !slices.Contains(x.usual, line) {
			x.Errorf("Paper complains: %s", line)
		}
	}
	return s
}

// compare reports what has changed on the way.
func (x *trip) compare(who string, before, after stop, expected func(gap) bool) {
	x.Helper()
	c := &comparison{T: x.T, found: map[gap][]string{}}
	for question, answer := range before.answers {
		c.answer(question, x.m.about[question], answer, after.answers[question])
	}
	for _, line := range c.report(expected) {
		x.Errorf("%s answers: %s", who, line)
	}
	for _, line := range compareFolders(x.T, before.dir, after.dir).report(expected) {
		x.Errorf("%s saves: %s", who, line)
	}
}

func testWorldsGoThereAndBack(t *testing.T, k *kit) {
	x := k.trip(t, "there")
	r := x.k.startPaper(t, x.dir)
	made := x.fills(r, "1-paper")
	x.usual = r.complaints()
	r = x.k.start(t, x.dir)
	r.greets()
	answers := x.m.answers(r)
	x.m.plays(r)
	played := x.ends(r, "2-gopher", answers)
	r.clean()
	back := x.visits("3-paper")
	x.compare("Gopher", made, played, counts)
	x.compare("Paper afterwards", made, back, moves)
}

func testWorldsOfGopherGoToPaper(t *testing.T, k *kit) {
	x := k.trip(t, "from")
	r := x.k.start(t, x.dir)
	made := x.fills(r, "1-gopher")
	r.clean()
	x.compare("Paper", made, x.visits("2-paper"), settling)
}

func (v guestbook) stay(t *testing.T) {
	t.Helper()
	for _, b := range []bot{v.alice, v.bob, v.carl, v.dora, v.eve, v.finn} {
		if err := b.Err(); err != nil {
			t.Errorf("%s is gone: %v", b.Name(), err)
		}
	}
}

// Ends of the names of what may differ: what goes on by itself while a server runs, and what a server writes down or not.
var (
	moving = ends(
		`Spigot\.ticksLived`, `LastUpdate`, `InhabitedTime`, `isLightOn`, `Heightmaps\.\w+`, `(block|fluid)_ticks\[]\.\w`, `ticks_since_\w+`, `Paper\.Last(Seen|Login)`, `bukkit\.lastPlayed`, `XpSeed`,
		`active_effects\[]\.duration`, `Motion\[]`, `Rotation\[]`, `Pos\[]`, `OnGround`, `wasOnGround`, `HasBeenShot`, `HasTicked`, `fall_distance`, `Air`, `Moistness`, `life`, `life_ticks`, `fuse`, `Age`, `Time`,
		`DespawnDelay`, `DuplicationCooldown`, `EggLayTime`, `Fuel`, `DragonPhase`, `VillagerDataFinalized`, `ticks_in_hive`, `lit_time_remaining`, `cooking_\w+`, `ticks_since_song_started`, `state_updating_resumes_at`, `potent_sulfur\.countdown`,
		`(rain|thunder|clear_weather|game)_time`, `total_ticks`, `raids(_end)?\.dat\.data\.tick`, `raids\[]\.ticks_active`, `LastPlayed`, `DayTime`, `(rain|thunder|clearWeather)Time`, `minecraft:custom\.minecraft:\w+`, `expiresOn`, `stopwatches\.a:watch`, `frames\[]\.entity_id`,
		`CanPickUpLoot`, `raids\[]\.active`, `(cooldown|post_raid)_ticks`, `last_vibration_frequency`, `HurtByTimestamp`, `\.ttl`, `poi\.Sections\.-?\d+\.Valid`, `block_states minecraft:(\w+_mushroom|\w+_vines(_plant)?|\w+_nylium) outside of the museum`, `LastGossipDecay`, `WanderingTraderSpawn(Chance|Delay)`, `block_states minecraft:furnace`, `block_states minecraft:(\w+_)?lightning_rod`, `block_states minecraft:(calibrated_)?sculk_sensor`, `anger_end_time`, `Sitting`, `trident\.damage`, `chunk\.[sS]tatus`, `sequences\..+`, `\.dat_old`, `SuccessCount`, `data\.(tick|Tick)`,
	)
	spare = ends(
		`chunk\.(block|fluid)_ticks\[]`, `chunk\.PostProcessing(\[])*`, `chunk\.Heightmaps\.\w+`, `starlight(\.\w+)?`, `section\.(Y|BlockLight|SkyLight)`, `ticks_left`, `Paper\.Range`, `last_hurt_by_mob`, `ticks_since_last_hurt_by_mob`, `hive_pos`,
		`rewardExp`, `priceMultiplier`, `\.xp`, `show_particles`, `minecraft:glider`, `connected_particles_range`, `vault\.config\.loot_table`, `decay_delay`, `world_clocks\.dat\.data\.\S+`, `random_sequences\.dat\.data\.include_\w+`,
		`scoreboard\.dat\.data\.\w+\[]\.\w+`, `trackingPosition`, `nautilus\.Tame`, `in the wild\.active_effects`, `poi\.Gopher`, `ticks_since_song_started`, `sculk_catalyst\.cursors\[]`, `\.Gopher\.\w+`, `\.dat_old`,
	)
)

func ends(names ...string) *regexp.Regexp {
	return regexp.MustCompile(`(` + strings.Join(names, "|") + `)$`)
}

// moves tells what may change while a server runs.
func moves(d gap) bool {
	what, _, inside := strings.Cut(d.path, ".")
	switch d.kind {
	case added: // more than there was is only wrong when a whole thing comes
		return inside || !strings.Contains(what, "entity ") || what == "entity minecraft:item"
	case changed:
		return moving.MatchString(d.path) || strings.Contains(what, "in the wild")
	case lost:
		return spare.MatchString(d.path)
	}
	return false
}

// settling also lets Paper choose the spawns that nobody has chosen.
func settling(d gap) bool {
	return moves(d) || d.kind == changed && ends(`KEEPS world_\w+: spawn`, `level\.dat\.Data\.(LevelName|initialized|spawn\.pos)`, `level_overrides\.dat\.data\.(initialized|spawn\.pos)`).MatchString(d.path)
}

// counts also lets go of the places that villagers look for, which Gopher leaves for the next server to find.
func counts(d gap) bool { return moves(d) || strings.HasPrefix(d.path, "poi") }

// sprints lets ticks follow each other as fast as the server can.
func (r *running) sprints(ticks int) {
	r.Helper()
	r.command(fmt.Sprintf("minecraft:tick sprint %d", ticks))
	r.expect(regexp.MustCompile(`(?i)sprint completed`), 5*time.Minute)
}

// landLives waits until all chunks run that are near enough to players in these ones. Time that is made to run fast does not wait for land.
// What comes late still has its water to spread and its plants to lose when everything is saved.
func (r *running) landLives(around ...geom.ChunkPos) {
	r.Helper()
	const far = 5 // as the settings of all tests have it
	var missing []string
	for _, p := range around {
		for x := p.X - far; x <= p.X+far; x++ {
			for z := p.Z - far; z <= p.Z+far; z++ {
				missing = append(missing, fmt.Sprintf("execute if loaded %d %d %d", x*16, museumHeight, z*16))
			}
		}
	}
	for end := time.Now().Add(landLimit); ; time.Sleep(200 * time.Millisecond) {
		still := missing[:0]
		for i, answer := range r.asks(missing...) {
			if !strings.Contains(answer, "Test passed") {
				still = append(still, missing[i])
			}
		}
		if missing = still; len(missing) == 0 {
			return
		}
		if time.Now().After(end) {
			r.Fatalf("%d chunks do not run: %s", len(missing), missing[0])
		}
	}
}

// settles gives villagers homes and work, begins a raid and meets the dragon.
func (m *museum) settles(r *running, v guestbook) {
	r.Helper()
	const camp = `fill 400 %[1]d 0 440 %[1]d 40 smooth_stone|setblock 420 %[2]d 20 bell|setblock 410 %[2]d 10 red_bed[part=foot,facing=south]|setblock 410 %[2]d 11 red_bed[part=head,facing=south]|` +
		`setblock 414 %[2]d 10 red_bed[part=foot,facing=south]|setblock 414 %[2]d 11 red_bed[part=head,facing=south]|setblock 430 %[2]d 30 lectern|setblock 432 %[2]d 30 composter|` +
		`summon villager 412 %[2]d 14 {Tags:["settled"],Invulnerable:1b}|summon villager 428 %[2]d 28 {Tags:["settled"],Invulnerable:1b}`
	r.orders("forceload add 400 0 440 40", "gamerule spawn_mobs false")
	r.orders(strings.Split(fmt.Sprintf(camp, museumHeight-1, museumHeight), "|")...)
	r.orders("tp Eve 420 180 18", "gamemode creative Eve")
	r.landLives(geom.ChunkPos{X: 0, Z: 3}, geom.ChunkPos{X: 5, Z: 3}, geom.ChunkPos{X: 26, Z: 1}) // around Alice, Dora and Eve
	r.sprints(1500)
	r.orders("effect give Eve bad_omen 6000 1")
	r.sprints(1000)
	r.orders("execute as @e[type=#raiders] run data merge entity @s {NoAI:1b}", "execute as @e[type=villager,tag=settled] run data merge entity @s {NoAI:1b}",
		"execute in the_end run tp Carl 0 100 0")
	v.carl.until("the end", func() bool { return v.carl.World() == "minecraft:the_end" })
	v.carl.must("arrive", v.carl.Ready(soon(r.T)))
	r.waitFor("the dragon", func() bool {
		return !refused.MatchString(r.asks("execute in the_end run data get entity @e[type=ender_dragon,limit=1] Health")[0])
	})
	r.orders("tp Carl 14.5 185 50.5", "execute in the_nether run tp Eve 5.5 101 7.5")
	must := func(b bot, what string, err error) { b.t.Helper(); b.must(what, err) }
	must(v.bob, "hold the map", v.bob.Hold(0))
	must(v.bob, "use the map", v.bob.Use())
	v.bob.until("a map", func() bool { return v.bob.carries("minecraft:filled_map") == 1 })
	must(v.bob, "hold planks", v.bob.Hold(1))
	_, err := v.bob.Place(soon(r.T), geom.BlockPos{X: 12, Y: museumHeight - 1, Z: 52}, geom.Up)
	must(v.bob, "place planks", err)
}

// answers asks everything about the museum.
func (m *museum) answers(r *running) map[string]string {
	r.Helper()
	all := map[string]string{}
	for i, answer := range r.asks(m.questions...) {
		all[m.questions[i]] = answer
	}
	from := len(r.output())
	r.command("keeper show")
	r.expect(regexp.MustCompile(`KEEPS done with show`), time.Minute)
	for i, line := range regexp.MustCompile(`KEEPS .*`).FindAllString(r.output()[from:], -1) {
		if name, rest, ok := strings.Cut(line, ": "); ok {
			word, more, _ := strings.Cut(rest, " ")
			if line = name + ": " + word; word == "villager" { // there are several
				id, _, _ := strings.Cut(more, " ")
				line += " " + id
			}
			if all[line] != "" {
				line += fmt.Sprint(" ", i)
			}
			all[line] = rest
		}
	}
	return all
}

// leaves stops the time, puts things into motion that go on when the server runs again, and saves.
func (m *museum) leaves(r *running) map[string]string {
	r.Helper()
	r.orders("tick freeze")
	answers := m.answers(r)
	r.orders("fill 20 180 100 28 183 108 glass hollow", "setblock 24 181 104 water", "setblock 40 186 104 sand", "setblock 52 183 104 scaffolding")
	r.orders("save-all flush")
	return answers
}

// plays is an evening on Gopher.
func (m *museum) plays(r *running) {
	r.Helper()
	time.Sleep(20 * time.Second)
	r.sprints(2400)
	for _, question := range []string{"if block 21 181 104 water", "if block 40 180 104 sand", "unless block 52 183 104 scaffolding"} {
		if answer := r.asks("execute " + question)[0]; !strings.Contains(answer, "Test passed") {
			r.Errorf("%s: %s", question, answer)
		}
	}
	r.orders("save-all")
}
