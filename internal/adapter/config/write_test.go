package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func folder(t *testing.T, content files) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range content {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func contents(t *testing.T, dir string) files {
	t.Helper()
	found := files{}
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		name, err := filepath.Rel(dir, path)
		found[filepath.ToSlash(name)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return found
}

func complete(t *testing.T, dir, version string) (*Config, *messages) {
	t.Helper()
	log := &messages{}
	c, err := Load(Options{Dir: dir, Version: version, Log: log})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteMissing(); err != nil {
		t.Fatal(err)
	}
	return c, log
}

func TestNewFolderGetsCompleteFiles(t *testing.T) {
	dir := t.TempDir()
	before, _ := complete(t, dir, newest)
	created := contents(t, dir)
	if len(created) != 4 || created["commands.yml"] == "" || created["server.properties"] == "" || created[globalPath] == "" || created[worldPath] == "" {
		t.Fatalf("got %d files: %v", len(created), created)
	}
	for file, line := range map[string]string{
		"server.properties": "level-type=minecraft\\:normal\n", globalPath: "_version: 32\n", worldPath: "    monster-spawn-max-light-level: default\n",
	} {
		if !strings.Contains(created[file], line) {
			t.Errorf("%s lacks %q:\n%s", file, line, created[file])
		}
	}
	names := map[string]bool{}
	for line := range strings.Lines(created["server.properties"]) {
		name, _, _ := strings.Cut(line, "=")
		if names[name] {
			t.Errorf("server.properties has %s twice", name)
		}
		names[name] = true
	}
	for _, name := range []string{"enable-jmx-monitoring", "enforce-secure-profile", "text-filtering-config", "text-filtering-version", "use-native-transport"} {
		if !names[name] {
			t.Errorf("server.properties lacks %s", name)
		}
	}
	if !strings.Contains(created["server.properties"], "white-list=true\n") {
		t.Error("the whitelist default is not written down")
	}
	after, log := complete(t, dir, newest)
	if len(log.warn) > 0 || !reflect.DeepEqual(seen(t, after), seen(t, before)) {
		t.Errorf("the created files mean something else: %q\n%+v\n%+v", log.warn, seen(t, after), seen(t, before))
	}
	if again := contents(t, dir); !reflect.DeepEqual(again, created) {
		t.Error("the second start changed the files")
	}
}

func TestExistingFilesOnlyGrow(t *testing.T) {
	for name, properties := range map[string]string{
		"unix":        "#My server\n# keep  me\nzz-unknown=\\u00e9\n\nmotd = Hi \\\n  there\nonline-mode=false\nmax-players=\n",
		"windows":     "#My server\r\nmotd=Hi\r\nzz=1\r\n",
		"no line end": "motd=Hi",
	} {
		t.Run(name, func(t *testing.T) {
			old := files{
				"server.properties": properties, "bukkit.yml": "settings: {allow-end: false} # mine\n", "spigot.yml": "a: [1,  2]\n",
				globalPath: "# mine\n_version: 30\n", worldPath: "_version: 30\n", "commands.yml": "aliases: {}\n",
			}
			dir := folder(t, old)
			before, _ := complete(t, dir, newest)
			got := contents(t, dir)
			for file, text := range old {
				if file != "server.properties" && got[file] != text {
					t.Errorf("%s changed to %q", file, got[file])
				}
			}
			grown := got["server.properties"]
			if !strings.HasPrefix(grown, properties) || !strings.Contains(grown, "server-port=25565") || strings.Count(grown, "motd") != 1 || strings.Count(grown, "max-players") != 1 {
				t.Errorf("got %q", grown)
			}
			if strings.Contains(properties, "\r\n") && strings.Count(grown, "\n") != strings.Count(grown, "\r\n") {
				t.Errorf("mixed line ends in %q", grown)
			}
			if len(got) != len(old) {
				t.Errorf("new files appeared: %v", got)
			}
			after, _ := complete(t, dir, newest)
			if !reflect.DeepEqual(seen(t, after), seen(t, before)) {
				t.Error("the added lines changed the settings")
			}
			if again := contents(t, dir); !reflect.DeepEqual(again, got) {
				t.Error("the second start changed the files")
			}
		})
	}
}

func TestOldFoldersKeepTheirOldFiles(t *testing.T) {
	for _, file := range []string{"bukkit.yml", "spigot.yml"} {
		dir := folder(t, files{file: "a: 1\n"})
		complete(t, dir, newest)
		if got := contents(t, dir); got[globalPath] != "" || got[worldPath] != "" {
			t.Errorf("with %s the new files %v would hide it from Paper", file, got)
		}
	}
}

// The files that have replaced paper.yml would hide it.
func TestPaperFileOfOldServersGoesOnCounting(t *testing.T) {
	for _, version := range []string{"1.21.11", newest} {
		dir := folder(t, files{"paper.yml": "settings: {max-joins-per-tick: 7}\n"})
		complete(t, dir, version)
		if c, _ := complete(t, dir, version); c.JoinsPerTick != 7 {
			t.Errorf("%s: the second start has forgotten it: %v", version, contents(t, dir))
		}
	}
}

func TestNewFoldersOfOlderVersions(t *testing.T) {
	for version, count := range map[string]int{"1.21.11": 8, "26.3": 6} {
		dir := t.TempDir()
		before, _ := complete(t, dir, version)
		created := contents(t, dir)
		if len(created) != count {
			t.Errorf("%s: %d files", version, len(created))
		}
		for file, lines := range map[string][]string{
			"bukkit.yml":   {"\n  monsters: 70\n", "\n  minimum-api: none\n", "\n  autosave: 6000\n", "\naliases: now-in-commands.yml\n"},
			"spigot.yml":   {"\n  restart-script: ./start.sh\n", "\n    item-despawn-rate: 6000\n", "\n  bungeecord: false\n", "\n      max: 1024\n", "\n  tab-complete: 0\n", "\n    seed-slime: 987234911\n", "config-version: 12\n"},
			globalPath:     {"_version: 31\n", "\n  strict-advancement-dimension-check: false\n", "\n  allow-piston-duplication: false\n", "\n  enable-nether: true\n"},
			worldPath:      {"_version: 31\n", "\n  item-frame-cursor-update-interval: 10\n", "\n  redstone-implementation: VANILLA\n"},
			"commands.yml": {"icanhasbukkit"},
		} {
			for _, line := range lines {
				if !strings.Contains(created[file], line) {
					t.Errorf("%s: %s lacks %q:\n%s", version, file, line, created[file])
				}
			}
		}
		for _, file := range []string{globalPath, worldPath} {
			if strings.Contains(created[file], "spawn-limits") || strings.Contains(created[file], "restart-script") {
				t.Errorf("%s: %s has settings that belong to the other files", version, file)
			}
		}
		after, log := complete(t, dir, version)
		if len(log.warn) > 0 || !reflect.DeepEqual(seen(t, after), seen(t, before)) {
			t.Errorf("%s: the created files mean something else: %q\n%+v\n%+v", version, log.warn, seen(t, after), seen(t, before))
		}
		if again := contents(t, dir); !reflect.DeepEqual(again, created) {
			t.Error("the second start changed the files")
		}
	}
}

func TestReadOnlyProperties(t *testing.T) {
	dir := folder(t, files{"server.properties": "motd=x\n", "bukkit.yml": ""})
	path := filepath.Join(dir, "server.properties")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	c, err := Load(Options{Dir: dir, Version: newest, Log: &messages{}})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WriteMissing(); err == nil && os.Getuid() != 0 {
		t.Error("no error for a file that cannot be written")
	}
}

func TestEULA(t *testing.T) {
	dir := t.TempDir()
	for range 2 {
		if ok, err := EULA(dir); ok || err != nil {
			t.Fatalf("got %v, %v", ok, err)
		}
	}
	lines := strings.Split(contents(t, dir)["eula.txt"], "\n")
	if len(lines) != 4 || lines[0] != "#By changing the setting below to TRUE you are indicating your agreement to our EULA (https://aka.ms/MinecraftEULA)." ||
		lines[2] != "eula=false" || lines[3] != "" {
		t.Errorf("got %q", lines)
	}
	if _, err := time.Parse("#"+javaDate, lines[1]); err != nil {
		t.Error(err)
	}
	for text, want := range map[string]bool{"": false, "eula=": false, "eula=yes": false, "#eula=true": false, "Eula=true": false, "eula = TRUE \n": true} {
		if agreed([]byte(text)) != want {
			t.Errorf("%q: want %v", text, want)
		}
	}
}

func TestCreatedFilesKeepAllowNether(t *testing.T) {
	dir := folder(t, files{"server.properties": "allow-nether=false\n"})
	if first, _ := complete(t, dir, newest); first.Nether {
		t.Error("allow-nether is ignored")
	}
	if second, _ := complete(t, dir, newest); second.Nether {
		t.Error("the created file turned the nether on")
	}
}

func TestAddedSettingsDoNotJoinTheLastLine(t *testing.T) {
	for _, last := range []string{"motd=Hi\\", "motd=Hi\\\n", "motd=Hi\\\r\n", "motd=Hi", "motd=Hi\n#\\", "motd=Hi\\\\"} {
		dir := folder(t, files{"server.properties": last})
		before, _ := complete(t, dir, newest)
		after, _ := complete(t, dir, newest)
		if before.MOTD != after.MOTD || !reflect.DeepEqual(seen(t, after), seen(t, before)) {
			t.Errorf("%q: the message was %q and is %q", last, before.MOTD.Value, after.MOTD.Value)
		}
	}
}

func TestCompleteReadOnlyPropertiesAreFine(t *testing.T) {
	dir := t.TempDir()
	c, _ := complete(t, dir, newest)
	path := filepath.Join(dir, "server.properties")
	if err := os.Chmod(path, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(path, 0o644) })
	if err := c.WriteMissing(); err != nil {
		t.Errorf("nothing is missing, but: %v", err)
	}
}
