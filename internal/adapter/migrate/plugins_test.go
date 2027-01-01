package migrate

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/log"
	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// classFile returns the part of a class file that names what it refers to.
func classFile(classes, texts []string) []byte {
	b := binary.BigEndian.AppendUint32(nil, classMagic)
	b = append(b, 0, 0, 0, 69)
	b = binary.BigEndian.AppendUint16(b, uint16(1+2*(len(classes)+len(texts))+2))
	entry := 1
	add := func(kind byte, text string) {
		b = append(append(b, kind), byte((entry+1)>>8), byte(entry+1), utf8Entry)
		b = append(binary.BigEndian.AppendUint16(b, uint16(len(text))), text...)
		entry += 2
	}
	b = append(b, 5, 0, 0, 0, 0, 0, 0, 0, 1) // a long takes two places
	entry += 2
	for _, name := range classes {
		add(classEntry, name)
	}
	for _, text := range texts {
		add(stringEntry, text)
	}
	return b
}

func TestInspectClass(t *testing.T) {
	for _, c := range []struct {
		classes, texts []string
		want           use
	}{
		{[]string{"org/bukkit/Bukkit", "java/util/List"}, []string{"hello", "net.md_5.bungee"}, use{}},
		{[]string{"net/minecraft/server/level/ServerPlayer"}, nil, use{links: true}},
		{[]string{"[Lorg/bukkit/craftbukkit/entity/CraftPlayer;"}, nil, use{links: true}},
		{[]string{"me/net/minecraft/Own"}, []string{"org.bukkit.craftbukkit.entity.CraftPlayer"}, use{names: true}},
		{nil, []string{"net.minecraft.network.Connection", "see net.minecraft."}, use{names: true}},
		{[]string{"<init>", "net/minecraft/A"}, nil, use{links: true}}, // six letters take eight bytes, like a long
	} {
		if got, err := inspectClass(classFile(c.classes, c.texts)); err != nil || got != c.want {
			t.Errorf("%v %v: got %+v, %v", c.classes, c.texts, got, err)
		}
	}
	whole := classFile([]string{"net/minecraft/A"}, []string{"b"})
	for n := range whole {
		if _, err := inspectClass(whole[:n]); err == nil {
			t.Errorf("a class cut to %d bytes was read", n)
		}
	}
}

func FuzzInspectClass(f *testing.F) {
	f.Add(classFile([]string{"net/minecraft/A", "[B"}, []string{"b"}))
	f.Fuzz(func(_ *testing.T, class []byte) { _, _ = inspectClass(class) })
}

func TestReport(t *testing.T) {
	dir := t.TempDir()
	o := options(dir, v2641)
	oldBukkit(t, o.Dir, v1211)
	levelOf(t, filepath.Join(dir, "lobby"), v1211, 9, oldSettings)
	write(t, filepath.Join(dir, "server.properties"), "motd=mine\n")
	must(t, KeepSettings(dir, o.Own))
	plugins := filepath.Join(dir, "plugins")
	inside := classFile([]string{"net/minecraft/server/MinecraftServer"}, nil)
	jar(t, filepath.Join(plugins, "a.jar"), "name: Alpha\nversion: 1.0\nmain: me.A\n", classFile([]string{"org/bukkit/Bukkit"}, nil))
	jar(t, filepath.Join(plugins, "b.jar"), "name: Beta\nversion: 2.5.1\nmain: me.B\ndepend: [Alpha, Gamma, Old]\n", inside)
	jar(t, filepath.Join(plugins, "c.jar"), "name: Charlie\nversion: 3\nmain: me.C\nprovides: [Old]\n", classFile(nil, []string{"net.minecraft.server.MinecraftServer"}))
	jar(t, filepath.Join(plugins, "d.jar"), "", inside)
	jar(t, filepath.Join(plugins, ".paper-remapped", "b.jar"), "name: Remapped\n", inside)
	jar(t, filepath.Join(plugins, "update", "e.jar"), "name: Echo\nversion: 1\n", inside)
	write(t, filepath.Join(plugins, "f.jar"), "no jar")
	jar(t, filepath.Join(dir, "more", "g.jar"), "name: Golf\nversion: 7\n", inside)
	o.PluginFolders, o.Plugins = []string{plugins, filepath.Join(dir, "missing")}, []string{filepath.Join(dir, "more", "g.jar")}
	o.Settings = []string{"these changed settings have no effect yet: merge-radius.exp=3"}
	var lines strings.Builder
	out, err := log.Open("", &lines, false)
	must(t, err)
	o.Log = out.Logger()
	must(t, Run(t.Context(), o))
	out.Close()
	if !strings.Contains(lines.String(), "may work only in part: Beta, Golf\n") {
		t.Errorf("the log says\n%s", lines.String())
	}
	content, err := os.ReadFile(filepath.Join(o.Own, reportFile))
	must(t, err)
	text := string(content)
	section := func(from, to string) string {
		_, rest, _ := strings.Cut(text, from)
		part, _, _ := strings.Cut(rest, to)
		return part
	}
	for _, c := range []struct{ part, want string }{
		{section("\nWorld\n", "\nBackup\n"), "world was saved by Minecraft 1.21.11 with Paper and now belongs to Minecraft 26.4.1."},
		{section("\nWorld\n", "\nBackup\n"), "What was in world_nether and world_the_end is in the folder world now"},
		{section("\nBackup\n", "\nGoing back\n"), "has the settings and the lists of players as they were"},
		{section("\nGoing back\n", "\nOther worlds\n"), "delete world. Then copy from the backup: world, world_nether, world_the_end."},
		{section("\nOther worlds\n", "\nPlugins\n"), "lobby\n"},
		{section("\nPlugins\n", "These use"), "There are 6."},
		{section("These use", "These look"), "- Beta 2.5.1\n  - Golf 7\n"},
		{section("These look", "These need"), "- Charlie 3\n"},
		{section("These need", "These cannot"), "- Beta 2.5.1 needs Gamma\n"},
		{section("These cannot", "\nSettings\n"), "d.jar: it is not a plugin"},
		{section("These cannot", "\nSettings\n"), "f.jar: it is not a usable jar"},
		{section("\nSettings\n", "\nNothing"), "merge-radius.exp=3"},
	} {
		if !strings.Contains(c.part, c.want) {
			t.Errorf("%q is missing in\n%s", c.want, c.part)
		}
	}
	for _, name := range []string{"Remapped", "Echo", "world_nether\n", "server.properties"} {
		if strings.Contains(section("\nOther worlds\n", "\nSettings\n"), name) {
			t.Errorf("the report lists %s", name)
		}
	}
}

func TestReportOfThreeFolders(t *testing.T) {
	o := options(t.TempDir(), v1211)
	oldBukkit(t, o.Dir, registry.Version{Name: "1.20.4", Data: 3700})
	must(t, Run(t.Context(), o))
	content, err := os.ReadFile(filepath.Join(o.Own, reportFile))
	must(t, err)
	const want = "To go back to Minecraft 1.20.4 with Paper, stop Gopher and delete world, world_nether, world_the_end. Then copy from the backup: world, world_nether, world_the_end.\n"
	if text := string(content); !strings.Contains(text, want) || strings.Contains(text, "Other worlds") {
		t.Errorf("the report is\n%s", text)
	}
}

func TestReportOfNamesOfSpigot(t *testing.T) {
	for _, version := range []registry.Version{v1211, v2641} {
		dir := t.TempDir()
		o := options(dir, version)
		oldBukkit(t, o.Dir, v1211)
		o.PluginFolders = []string{filepath.Join(dir, "plugins")}
		jar(t, filepath.Join(dir, "plugins", "a.jar"), "name: Alpha\n", classFile([]string{"net/minecraft/A"}, nil))
		names := filepath.Join(dir, "versions", version.Name, "paper-"+version.Name+".jar")
		write(t, names, "names")
		must(t, Run(t.Context(), o))
		content, err := os.ReadFile(filepath.Join(o.Own, reportFile))
		must(t, err)
		if told := strings.Contains(string(content), "need the names in "+names); told != (version == v1211) {
			t.Errorf("on %s the report is\n%s", version.Name, content)
		}
	}
}

func TestDimensionsOfPluginsAreReported(t *testing.T) {
	o := options(t.TempDir(), v2641)
	newPaper(t, o.Dir, v2641)
	region(t, filepath.Join(o.Dir, "dimensions", "minecraft", "skyblock"), "islands")
	must(t, Run(t.Context(), o))
	content, err := os.ReadFile(filepath.Join(o.Own, reportFile))
	must(t, err)
	want := "  - " + filepath.Join(o.Dir, "dimensions", "minecraft", "skyblock") + "\n"
	if text := string(content); strings.Count(text, "\n  - ") != 1 || !strings.Contains(text, want) || !strings.Contains(text, "No file has to be copied") {
		t.Errorf("the report is\n%s", text)
	}
}

func TestKeepSettings(t *testing.T) {
	dir, own := t.TempDir(), ""
	own = filepath.Join(dir, ".gopher")
	write(t, filepath.Join(dir, "server.properties"), "motd=before\n")
	write(t, filepath.Join(dir, "ops.json"), "[]")
	write(t, filepath.Join(dir, "config", "paper-global.yml"), "_version: 31\n")
	elsewhere := filepath.Join(t.TempDir(), "other.properties")
	write(t, elsewhere, "motd=elsewhere\n")
	must(t, KeepSettings(dir, own, "", elsewhere))
	write(t, filepath.Join(dir, "server.properties"), "motd=after\n")
	must(t, KeepSettings(dir, own))
	kept := contentOf(t, filepath.Join(own, backups, settings))
	if len(kept) != 4 || kept["server.properties"] != "motd=before\n" || kept["other.properties"] != "motd=elsewhere\n" || kept["config/paper-global.yml"] == "" {
		t.Errorf("got %v", kept)
	}
}

// TestCopiesKeepTheirRights: other users of the machine must not read passwords in a copy, and a group still writes where it could before.
func TestCopiesKeepTheirRights(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no such rights")
	}
	dir := t.TempDir()
	rights := map[string]fs.FileMode{"server.properties": 0o600, "ops.json": 0o664, "config": 0o700, "config/paper-global.yml": 0o640, "config/more": 0o750, "config/more/a.yml": 0o444}
	for name := range rights {
		if filepath.Ext(name) != "" {
			write(t, filepath.Join(dir, name), "x\n")
		}
	}
	for name, mode := range rights {
		must(t, os.Chmod(filepath.Join(dir, name), mode))
	}
	own := filepath.Join(dir, ".gopher")
	must(t, KeepSettings(dir, own))
	rights["config/more/a.yml"] = 0o644 // what is copied for a conversion is written to
	for name, want := range rights {
		about, err := os.Stat(filepath.Join(own, backups, settings, name))
		must(t, err)
		if about.Mode().Perm() != want {
			t.Errorf("the copy of %s has %v instead of %v", name, about.Mode(), want)
		}
	}
}

// FuzzInspectPlugin reads files that are called plugins. What they claim about their size costs no memory.
func FuzzInspectPlugin(f *testing.F) {
	pack := func(files map[string][]byte) []byte {
		var b bytes.Buffer
		z := zip.NewWriter(&b)
		for _, name := range slices.Sorted(maps.Keys(files)) {
			w, err := z.Create(name)
			must(f, err)
			_, err = w.Write(files[name])
			must(f, err)
		}
		must(f, z.Close())
		return b.Bytes()
	}
	class := classFile([]string{"net/minecraft/A"}, []string{"b"})
	library := pack(map[string][]byte{"a.class": class})
	f.Add(pack(map[string][]byte{"plugin.yml": []byte("name: A\nversion: 1.0\ndepend: [B, C]\n"), "me/A.class": class, "lib/b.jar": library}))
	f.Add(pack(map[string][]byte{"paper-plugin.yml": []byte("{name: &a A, version: *a, dependencies: {server: {B: {required: false}, C: }}}")}))
	f.Add(library)
	f.Fuzz(func(t *testing.T, file []byte) {
		name := filepath.Join(t.TempDir(), "a.jar")
		must(t, os.WriteFile(name, file, 0o644))
		taken := memtest.Taken(func() { inspectPlugin(t.Context(), name) })
		if z, err := zip.NewReader(bytes.NewReader(file), int64(len(file))); err == nil && taken > uint64(len(z.File)+1)*8<<20+2000*uint64(len(file)) {
			t.Errorf("%d bytes for a file of %d with %d entries", taken, len(file), len(z.File))
		}
	})
}
