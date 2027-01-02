package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/config"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/codec"
	"github.com/sirin-interact/gopher/internal/adapter/protocol/frame"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/cmds"
	"github.com/sirin-interact/gopher/internal/app/out"
	"github.com/sirin-interact/gopher/internal/app/play/encounters"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/app/server"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/domain/text"
	"github.com/sirin-interact/gopher/internal/domain/world"
	"github.com/sirin-interact/gopher/internal/platform/mem"
	"github.com/sirin-interact/gopher/internal/platform/offheap"
)

func TestAsyncFramesOwnTheirBytes(t *testing.T) {
	for _, version := range provision.Versions() {
		t.Run(version, func(t *testing.T) {
			data := endToEnd(t, version).data
			c, err := codec.New(codec.Config{Table: codec.NewTable(), Data: data, Packets: data.Packets})
			if err != nil {
				t.Fatal(err)
			}
			e, err := frame.NewEncoder(1)
			if err != nil {
				t.Fatal(err)
			}
			l := &links{codec: c, encoder: e, limit: 256}
			chat := &out.SystemChat{Text: text.Plain(strings.Repeat("a", 160))}
			first, err := l.encode(chat)
			if err != nil || len(first) < 160 {
				t.Fatalf("first frame: %d bytes, %v", len(first), err)
			}
			want := slices.Clone(first)
			chat.Text = text.Plain(strings.Repeat("b", 160))
			var next []byte
			if n := testing.AllocsPerRun(100, func() { next, err = l.encode(chat) }); n > 3 {
				t.Errorf("%v allocations for a short message", n)
			}
			if err != nil || len(next) != len(first) || slices.Equal(next, want) {
				t.Fatalf("second frame: %d bytes, %v", len(next), err)
			}
			chat.Text = text.Plain(strings.Repeat("c", 1024))
			if _, err := l.encode(chat); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(first, want) {
				t.Error("a later message changed the first frame")
			}
		})
	}
}

func TestCauses(t *testing.T) {
	for _, c := range []struct {
		sig    os.Signal
		system string
		want   server.Cause
	}{
		{os.Interrupt, "windows", server.Signal}, {syscall.SIGTERM, "windows", server.ConsoleClosed},
		{syscall.SIGTERM, "linux", server.Signal}, {syscall.SIGHUP, "linux", server.Signal},
	} {
		if got := causeOf(c.sig, c.system); got != c.want {
			t.Errorf("%v on %s: got %v", c.sig, c.system, got)
		}
	}
}

func TestTypedLines(t *testing.T) {
	lines := make(chan string, 4)
	for _, line := range []string{"list", "", "  ", " say hi "} {
		lines <- line
	}
	close(lines)
	var got []string
	readCommands(lines, func(line string) { got = append(got, line) })
	if !slices.Equal(got, []string{"list", "say hi"}) {
		t.Errorf("got %q", got)
	}
}

func TestReach(t *testing.T) {
	d := &registry.Data{Enums: map[string][]string{"MobCategory": {"monster", "creature", "misc"}}, Entities: []registry.EntityType{
		{Key: "minecraft:zombie", Category: 0, TrackRange: 8}, {Key: "minecraft:cow", Category: 1, TrackRange: 10}, {Key: "minecraft:item", Category: 2, TrackRange: 6},
		{Key: "minecraft:player", Category: 2, TrackRange: 32}, {Key: "minecraft:text_display", Category: 2, TrackRange: 10}, {Key: "minecraft:marker", Category: 2},
		{Key: "minecraft:ender_dragon", Category: 0, TrackRange: 10}, {Key: "minecraft:end_crystal", Category: 2, TrackRange: 16},
		{Key: "minecraft:wither", Category: 0, TrackRange: 10},
	}}
	tracking := config.Tracking{Monster: 96, Animal: 33, Misc: 16, Player: 128, Display: 100, Other: 1}
	if got := reachOf(d, &tracking, 100); !slices.Equal(got, []int32{6, 3, 1, 8, 7, 0, 10, 16, 10}) {
		t.Errorf("got %v", got)
	}
	if got := reachOf(d, &tracking, 50); !slices.Equal(got, []int32{3, 1, 1, 4, 4, 0, 5, 8, 5}) {
		t.Errorf("half as far: got %v", got)
	}
}

func TestHeights(t *testing.T) {
	d := &registry.Data{Enums: map[string][]string{"MobCategory": {"monster", "creature", "misc"}}, Entities: []registry.EntityType{
		{Key: "minecraft:zombie", Category: 0}, {Key: "minecraft:cow", Category: 1}, {Key: "minecraft:item", Category: 2},
		{Key: "minecraft:player", Category: 2}, {Key: "minecraft:text_display", Category: 2},
	}}
	limits := config.TrackingHeights{Monster: config.Int{Value: 40, Set: true}, Misc: config.Int{Set: true}, Player: config.Int{Value: 9, Set: true}}
	if got := heightsOf(d, &limits); !slices.Equal(got, make([]int32, 5)) {
		t.Errorf("switched off: got %v", got)
	}
	limits.Enabled = true
	if got := heightsOf(d, &limits); !slices.Equal(got, []int32{40, 0, 1, 9, 0}) {
		t.Errorf("got %v", got)
	}
}

func TestBosses(t *testing.T) {
	if got := bossesOf(&config.World{}); got != (encounters.Settings{PodiumOnly: true}) {
		t.Errorf("usually: got %+v", got)
	}
	if got := bossesOf(&config.World{DragonHeard: 5, WitherHeard: 6, RemoteRespawn: true, NoStrayDragons: true}); got != (encounters.Settings{DragonHeard: 5, WitherHeard: 6, NoStrays: true}) {
		t.Errorf("got %+v", got)
	}
}

func TestPermissionsAndAliases(t *testing.T) {
	dir := t.TempDir()
	for name, content := range map[string]string{
		"permissions.yml": "helper:\n  default: false\n  children: {minecraft.command.kick: true}\nstaff:\n  default: op\n  children: {helper: true}\n",
		"commands.yml":    "aliases:\n  hi: say hello\n  two: [list, seed]\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	logger, _ := collect(t)
	c, err := config.Load(config.Options{Dir: dir, Version: newest(), Log: logger})
	if err != nil {
		t.Fatal(err)
	}
	p, err := permissionsOf(c, &cmds.Permissions{})
	if err != nil {
		t.Fatal(err)
	}
	if p.May(0, 2, "minecraft.command.kick") || !p.May(1, 3, "minecraft.command.kick") || !p.May(2, 2, "minecraft.command.time") {
		t.Error("the permissions say something else")
	}
	aliases := plainLists(c.Aliases)
	if two, _ := aliases["two"].([]any); len(aliases) != 2 || len(two) != 2 || two[1] != "seed" {
		t.Errorf("got %v", aliases)
	}
}

// TestPermissionsWithAMistake: the server starts without them, and one that runs keeps those that it has.
func TestPermissionsWithAMistake(t *testing.T) {
	before, err := permissionsOf(load(t, map[string]string{"permissions.yml": "minecraft.command.kick:\n  default: true\n"}), &cmds.Permissions{})
	if err != nil || !before.May(0, 3, "minecraft.command.kick") {
		t.Fatalf("got %+v, %v", before, err)
	}
	for _, text := range []string{"staff:\n\tdefault: op\n", "staff: 'op\n", "- staff\n"} {
		c := load(t, map[string]string{"permissions.yml": text})
		if p, err := permissionsOf(c, &cmds.Permissions{}); err == nil || p == nil || p.May(0, 3, "minecraft.command.kick") {
			t.Errorf("%q at the start: got %+v, %v", text, p, err)
		}
		if p, err := permissionsOf(c, before); err == nil || p == nil || p == before || !p.May(0, 3, "minecraft.command.kick") {
			t.Errorf("%q later: got %+v, %v", text, p, err)
		}
	}
}

func TestAccounts(t *testing.T) {
	names, err := store.OpenNames(filepath.Join(t.TempDir(), "usercache.json"), 10)
	if err != nil {
		t.Fatal(err)
	}
	a := &accounts{names: names, online: true}
	steve := port.Profile{ID: [16]byte{1, 2, 3}, Name: "Steve"}
	a.joined(steve)
	for _, name := range []string{"steve", entity.UUID(steve.ID).String()} {
		if p, ok := a.known(name); !ok || p.ID != steve.ID || p.Name != "Steve" {
			t.Errorf("%s: got %+v, %v", name, p, ok)
		}
	}
	if p, ok := a.known("Alex"); ok {
		t.Errorf("online mode knows %+v", p)
	}
	a.online = false
	if p, ok := a.known("Alex"); !ok || p.Name != "Alex" || p.ID[6]>>4 != 3 {
		t.Errorf("offline mode knows %+v", p)
	}
	if _, ok := a.known(entity.UUID([16]byte{9}).String()); ok {
		t.Error("an unknown id has a player")
	}
}

func TestSeldom(t *testing.T) {
	n := 0
	warn := seldom(func(string, ...any) { n++ })
	for range 100 {
		warn(errors.New("bad item"))
	}
	if n != 1 {
		t.Errorf("%d of 100 errors in a moment were logged", n)
	}
}

func TestIcon(t *testing.T) {
	t.Chdir(t.TempDir())
	logger, lines := collect(t)
	s := &site{log: logger}
	if s.icon() != nil {
		t.Error("an icon out of nowhere")
	}
	if err := os.WriteFile(iconFile, []byte("no picture"), 0o644); err != nil {
		t.Fatal(err)
	}
	if s.icon() != nil {
		t.Error("a text is no icon")
	}
	if out := lines(); strings.Count(out, "server-icon.png is not shown") != 1 {
		t.Errorf("got %s", out)
	}
}

func TestWarnings(t *testing.T) {
	logger, lines := collect(t)
	warnAbout(&config.Config{Properties: config.Properties{OnlineMode: true}}, logger)
	warnAbout(&config.Config{}, logger)
	warnAbout(&config.Config{Global: config.Global{BungeeCord: config.Forwarding{Enabled: true}}}, logger)
	warnAbout(&config.Config{Global: config.Global{Velocity: config.Forwarding{Enabled: true}}}, logger)
	warnAbout(&config.Config{Properties: config.Properties{OnlineMode: true, Port: 25565}, Global: config.Global{ProxyProtocol: true}}, logger)
	if out := lines(); strings.Count(out, "\n") != 3 || !strings.Contains(out, "everybody who reaches :25565 without the proxy") || !strings.Contains(out, "online-mode is false") || !strings.Contains(out, "BungeeCord forwarding can be forged") {
		t.Errorf("got %s", out)
	}
}

// TestFreedMemoryDoesNotCount fills the arena and empties it again. What counts is the arena or the whole process, whichever is closer to its limit: an empty arena never is, and a full one is although the
// process has room.
func TestFreedMemoryDoesNotCount(t *testing.T) {
	defer debug.SetMemoryLimit(debug.SetMemoryLimit(-1))
	shares := mem.WithoutPlugins(1 << 30).Share(1 << 30)
	arena, err := offheap.New[world.Class, world.Ref](512<<20, shares.ArenaResized)
	if err != nil {
		t.Fatal(err)
	}
	defer arena.Close()
	s := &site{arena: arena, shares: shares}
	if used, limit := s.memory(); used == 0 || limit != shares.Core() {
		t.Errorf("%d of %d bytes with an empty arena, want the whole process with %d", used, limit, shares.Core())
	}
	shares.HelperRuns(true)
	if _, limit := s.memory(); limit != shares.Core()-shares.HelperSize() {
		t.Errorf("%d bytes beside a helper with an empty arena, want what it leaves the process", limit)
	}
	const room = 64 << 20 // for worlds beside a helper
	var slots []world.Ref
	for arena.Stats().Used < room*7/8 {
		slots = append(slots, arena.Alloc(3))
	}
	full, limit := s.memory()
	if full < room*7/8 || limit != room {
		t.Errorf("%d of %d bytes with a full arena beside a helper, want %d of %d", full, limit, room*7/8, room)
	}
	for _, slot := range slots {
		arena.Free(slot)
	}
	arena.Reclaim()
	if used, limit := s.memory(); used*100/limit > full*100/room/2+10 || arena.Stats().Committed == 0 {
		t.Errorf("%d of %d bytes without a slot, and %d from the system", used, limit, arena.Stats().Committed)
	}
	shares.HelperRuns(false)
	if _, limit := s.memory(); limit != shares.Core() {
		t.Errorf("%d bytes when the helper has ended", limit)
	}
}
