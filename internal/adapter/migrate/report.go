package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const reportFile = "report.txt"

// report writes down what changed, how to go back and what will be different, and logs what matters most.
func (t *takeover) report(ctx context.Context, r record) error {
	files, err := jars(t.PluginFolders, t.Plugins)
	if err != nil {
		return err
	}
	found := inspectPlugins(ctx, files)
	if err := ctx.Err(); err != nil {
		return err
	}
	beside, inside, err := t.others()
	if err != nil {
		return err
	}
	p := page{}
	p.about(filepath.Base(t.Dir), r)
	p.backup(t, r, len(found) > 0)
	p.wayBack(r)
	if len(beside) > 0 {
		p.section("Other worlds", "These belong to plugins. Gopher has changed nothing in them. When a plugin opens one, Gopher first makes a backup of it.",
			"What it did is added at the end of this file then. An older world is converted, and since Minecraft 26.1 it moves into "+filepath.Base(t.Dir)+".")
		p.items(beside)
	}
	if len(inside) > 0 {
		p.section("Dimensions of plugins", "Only plugins can open these. What is said about "+filepath.Base(t.Dir)+" is true for them as well.")
		p.items(inside)
	}
	trouble := p.plugins(found)
	if names := t.spigotNames(); names != "" && len(trouble) > 0 {
		fmt.Fprintf(&p, "  Plugins that were built for Spigot need the names in %s. Leave that file where it is.\n", names)
	}
	if len(t.Settings) > 0 {
		p.section("Settings", "Gopher uses the files of the server as they are, with these exceptions.")
		p.items(t.Settings)
	}
	name := filepath.Join(t.Own, reportFile)
	if err := replaceFile(name, []byte(p.String())); err != nil {
		return err
	}
	if len(trouble) > 0 {
		t.Log.Warnf("These plugins use the inside of the original server, so some of them may work only in part: %s", strings.Join(trouble, ", "))
	}
	t.Log.Infof("Everything about the change to Gopher, and how to go back, is in %s", name)
	return nil
}

// spigotNames finds the server jar that Paper made. Up to Minecraft 1.21.11 it says what Spigot calls the inside of the server.
func (t *takeover) spigotNames() string {
	name := filepath.Join(filepath.Dir(t.Own), "versions", t.Version.Name, "paper-"+t.Version.Name+".jar")
	if !strings.HasPrefix(t.Version.Name, "1.") || !filesys.Exists(name) {
		return ""
	}
	return name
}

// page is a text in sections.
type page struct{ strings.Builder }

func (p *page) section(title string, lines ...string) {
	fmt.Fprintf(p, "\n%s\n", title)
	for _, line := range lines {
		fmt.Fprintf(p, "  %s\n", line)
	}
}

func (p *page) items(list []string) {
	for _, item := range list {
		fmt.Fprintf(p, "  - %s\n", item)
	}
}

func (p *page) about(world string, r record) {
	fmt.Fprintf(p, "Gopher runs this server since %s.\n", time.Now().Format("2006-01-02 15:04"))
	p.section("World")
	if r.Lost {
		fmt.Fprintf(p, "  %s had no level.dat, so nobody can tell which version saved it. The server made a new one.\n", world)
		return
	}
	if !r.Converted {
		fmt.Fprintf(p, "  %s was saved by Minecraft %s with %s. Its files stay as they are.\n", world, r.From, r.Software)
		return
	}
	fmt.Fprintf(p, "  %s was saved by Minecraft %s with %s and now belongs to Minecraft %s.\n", world, r.From, r.Software, r.To)
	fmt.Fprintf(p, "  Its chunks are converted when they are first needed.\n")
	p.formats(r)
	if len(r.Merged) > 0 {
		fmt.Fprintf(p, "  What was in %s is in the folder %s now, as on Paper.\n", strings.Join(r.Merged, " and "), world)
	}
}

func (p *page) formats(r record) {
	if r.Linear {
		fmt.Fprintf(p, "  Its files of the Linear format are .mca files now, which every server can read.\n")
	}
}

func (p *page) backup(t *takeover, r record, plugins bool) {
	p.section("Backup")
	if r.Backup == "" {
		fmt.Fprintf(p, "  There is none of the world, because Gopher was started with --no-backup.\n")
	} else {
		fmt.Fprintf(p, "  %s has the world as it was. Delete it when you do not want to go back.\n", r.Backup)
	}
	if kept := filepath.Join(t.Own, backups, settings); filesys.Exists(kept) {
		fmt.Fprintf(p, "  %s has the settings and the lists of players as they were.\n", kept)
	}
	if plugins {
		fmt.Fprintf(p, "  The folder of the plugins is in no backup. Gopher does not change it, but plugins write to their own files.\n")
	}
}

func (p *page) wayBack(r record) {
	p.section("Going back")
	server := "Paper"
	if r.Software == vanilla {
		server = "The official server"
	}
	if !r.Converted {
		fmt.Fprintf(p, "  Stop Gopher and start the old server again. It has to be for Minecraft %s or newer. No file has to be copied.\n", r.To)
		return
	}
	fmt.Fprintf(p, "  %s for Minecraft %s or newer opens the world as it is now.\n", server, r.To)
	if r.Linear {
		fmt.Fprintf(p, "  One that is set to the Linear format does not see .mca files and makes new land in their place, so change that setting first.\n")
	}
	if r.Backup == "" {
		fmt.Fprintf(p, "  Everything older needs a backup from before the change to Gopher.\n")
		return
	}
	now := slices.DeleteFunc(slices.Clone(r.Folders), func(name string) bool { return slices.Contains(r.Merged, name) })
	fmt.Fprintf(p, "  To go back to Minecraft %s with %s, stop Gopher and delete %s. Then copy from the backup: %s.\n",
		r.From, r.Software, strings.Join(now, ", "), strings.Join(r.Folders, ", "))
	fmt.Fprintf(p, "  Everything that happened in the world since then is lost by that.\n")
}

// plugins returns the names of those that are likely to fail.
func (p *page) plugins(all []plugin) (trouble []string) {
	if len(all) == 0 {
		return nil
	}
	p.section("Plugins", fmt.Sprintf("There are %d.", len(all)))
	names := map[string]bool{}
	for _, one := range all {
		for _, name := range append(one.provides, one.name) {
			names[name] = true
		}
	}
	var links, looks, lonely, broken []string
	for _, one := range all {
		title := strings.TrimSpace(one.name + " " + one.version)
		if missing := slices.DeleteFunc(slices.Clone(one.needs), func(name string) bool { return names[name] }); len(missing) > 0 {
			lonely = append(lonely, title+" needs "+strings.Join(missing, ", "))
		}
		switch {
		case one.problem != nil:
			broken = append(broken, fmt.Sprintf("%s: %v", one.file, one.problem))
		case one.use.links:
			links, trouble = append(links, title), append(trouble, one.name)
		case one.use.names:
			looks = append(looks, title)
		}
	}
	for _, group := range []struct {
		title string
		list  []string
	}{
		{"These use the inside of the original server. Gopher has the parts that most plugins need, but some may work only in part:", links},
		{"These look for the inside of the original server when they start. Some can do without it:", looks},
		{"These need other plugins that are not here:", lonely},
		{"These cannot be loaded:", broken},
	} {
		if len(group.list) > 0 {
			fmt.Fprintf(p, "  %s\n", group.title)
			p.items(group.list)
		}
	}
	return trouble
}

// others lists worlds that a server opens only for plugins: folders next to the level, and dimensions in it that the level does not know.
func (t *takeover) others() (beside, inside []string, err error) {
	level, parent := t.Dir, filepath.Dir(t.Dir)
	w, err := look(level)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, nil, err
	}
	own := w.suffixes()
	entries, err := os.ReadDir(parent)
	if err != nil {
		return nil, nil, err
	}
	for _, e := range entries {
		dir := filepath.Join(parent, e.Name())
		suffix, related := strings.CutPrefix(dir, level)
		if !(related && slices.Contains(own, suffix)) && filesys.Exists(filepath.Join(dir, "level.dat")) {
			beside = append(beside, dir)
		}
	}
	root, err := store.ReadNBT(filepath.Join(level, filepath.FromSlash(overworld), savedFile("world_gen_settings")))
	if err != nil {
		return beside, nil, nil // only Paper keeps dimensions of plugins inside of the level
	}
	settings, _ := root.Compound("data")
	known, _ := settings.Compound("dimensions")
	folders := map[string]bool{}
	for name := range known.All() {
		folders[dimensionFolder(name)] = true
	}
	dimensions := filepath.Join(level, "dimensions")
	err = filepath.WalkDir(dimensions, func(path string, d fs.DirEntry, err error) error {
		if err != nil || !d.IsDir() || d.Name() != "region" {
			return err
		}
		if name, err := filepath.Rel(level, filepath.Dir(path)); err == nil && !folders[filepath.ToSlash(name)] {
			inside = append(inside, filepath.Dir(path))
		}
		return filepath.SkipDir
	})
	return beside, inside, err
}
