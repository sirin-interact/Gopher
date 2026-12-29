package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/adapter/cli"
	"github.com/sirin-interact/gopher/internal/adapter/provision"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

func TestChooseVersion(t *testing.T) {
	saved := func(version string, number int32) string {
		data := nbt.NewCompound().Put("DataVersion", number).Put("Version", nbt.NewCompound().Put("Name", version))
		return string(nbt.Encode(nil, "", nbt.NewCompound().Put("Data", data)))
	}
	world := func(version string) string { return saved(version, dataVersions[version]) }
	for _, c := range []struct {
		name  string
		files map[string]string
		line  cli.Line
		want  string
	}{
		{"empty folder", nil, cli.Line{}, "26.4.1"},
		{"option", map[string]string{"world/level.dat": world("26.2")}, cli.Line{Minecraft: "1.21.11"}, "1.21.11"},
		{"world", map[string]string{"world/level.dat": world("1.21.11"), "versions/26.3/x": ""}, cli.Line{}, "1.21.11"},
		{"world with another name", map[string]string{"server.properties": "level-name=lobby\n", "lobby/level.dat": world("26.1.2")}, cli.Line{}, "26.1.2"},
		{"world in another folder", map[string]string{"worlds/world/level.dat": world("26.3")}, cli.Line{WorldContainer: "worlds"}, "26.3"},
		{"folder of an older Paper", map[string]string{"bukkit.yml": "settings:\n  world-container: worlds\n", "worlds/world/level.dat": world("1.21.11")}, cli.Line{}, "1.21.11"},
		{"save before the last one", map[string]string{"world/level.dat": "torn", "world/level.dat_old": world("26.2")}, cli.Line{}, "26.2"},
		{"damaged world", map[string]string{"world/level.dat": "torn", "versions/26.2/x": ""}, cli.Line{}, "26.4.1"},
		{"world of an older version", map[string]string{"world/level.dat": saved("1.20.4", 3700), "versions/26.2/x": ""}, cli.Line{}, "1.21.11"},
		{"world of a version between two others", map[string]string{"world/level.dat": saved("26.1.1", 4788)}, cli.Line{}, "26.1.2"},
		{"world of a newer version", map[string]string{"world/level.dat": saved("27.1", 9000)}, cli.Line{}, "26.4.1"},
		{"earlier server", map[string]string{"versions/26.1.2/x": "", "versions/26.3/x": "", "versions/27.1/x": ""}, cli.Line{}, "26.3"},
		{"broken configuration", map[string]string{"spigot.yml": "a: b: c\n", "versions/26.2/x": ""}, cli.Line{}, "26.2"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Chdir(t.TempDir())
			for name, content := range c.files {
				if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got, _ := chooseVersion(c.line); got != c.want {
				t.Errorf("got %s, want %s", got, c.want)
			}
			if found, err := filepath.Glob("*"); err != nil || len(found) > len(c.files) {
				t.Errorf("looking left %q behind, %v", found, err)
			}
		})
	}
}

func TestVersionInTheLog(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "versions", "26.2"), 0o755); err != nil {
		t.Fatal(err)
	}
	for line, want := range map[string]string{
		"":                    " for Minecraft 26.2, because it ran in this folder before\n",
		"--minecraft 1.21.11": " for Minecraft 1.21.11\n",
	} {
		if r := gopher(t, dir, line); r.code != 0 || !strings.Contains(r.out, want) {
			t.Errorf("%s: got %+v", line, r)
		}
	}
}

// TestVersionWithPlugins makes sure that owners read the version of Gopher, not that of the API, which plugins get.
func TestVersionWithPlugins(t *testing.T) {
	for _, version := range []string{provision.Versions()[0], newest()} {
		t.Run(version, func(t *testing.T) {
			k := *endToEnd(t, version)
			k.args = hostOptions
			r := k.start(t, k.pluginFolder(t, "", testPlugin(t, "plain")))
			for _, line := range []string{"version", "ver"} {
				r.command(line)
				r.says("This server is running Gopher version dev")
			}
			r.command("plugins")
			r.says("Plugins (1): PlainPlugin")
			r.command("version PlainPlugin")
			r.says("PlainPlugin version 1.0")
			r.command("gopher plugins")
			r.says("Time in event handlers since the start, slowest plugin first:")
			r.says(" - PlainPlugin 1.0: ")
			r.stop()
		})
	}
}

func TestVersionOfAPanel(t *testing.T) {
	dir := t.TempDir()
	for _, c := range []struct{ value, line, want string }{
		{"1.21.11", "", " for Minecraft 1.21.11\n"},
		{"1.21.11", "--minecraft 26.2", " for Minecraft 26.2\n"},
		{"auto", "", " for Minecraft 26.4.1\n"},
		{"", "", " for Minecraft 26.4.1\n"},
		{"1.0", "", "gopher: GOPHER_MINECRAFT: Minecraft 1.0 is not supported"},
		{"1.0", "version", "gopher dev"},
	} {
		t.Setenv("GOPHER_MINECRAFT", c.value)
		if r := gopher(t, dir, c.line); !strings.Contains(r.out+r.problems, c.want) {
			t.Errorf("%s with %q: got %+v", c.value, c.line, r)
		}
	}
}

// TestDocumentsKnowEveryVersion looks at what somebody has to change by hand for a new version.
func TestDocumentsKnowEveryVersion(t *testing.T) {
	read := func(file string) string {
		content, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		return string(content)
	}
	sentence := strings.Replace(supported(), ", "+newest(), " and "+newest(), 1)
	for file, want := range map[string]string{
		"packaging/pterodactyl/egg-gopher.json": "in:auto," + strings.ReplaceAll(supported(), ", ", ","),
		"packaging/release-notes.md":            sentence, "docs/getting-started.md": sentence,
	} {
		if !strings.Contains(read(file), want) {
			t.Errorf("%s does not name the versions as %q", file, want)
		}
	}
	apis := regexp.MustCompile(`(?m)^ +"([\d.]+)" to "([^"]+)",$`).FindAllStringSubmatch(read("bridge/host/build.gradle.kts"), -1)
	if len(apis) != len(provision.Versions()) {
		t.Errorf("found the API of %d versions", len(apis))
	}
	for _, api := range apis {
		if row := "| " + api[1] + " | `" + api[2] + "` |"; !strings.Contains(read("docs/plugins.md"), row) {
			t.Errorf("docs/plugins.md has no row %s", row)
		}
	}
}
