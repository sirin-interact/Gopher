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
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const movedFile = "moved.json"

// World is one that a plugin opens beside the level.
type World struct {
	Name string // that plugins give it
	Kind string // the dimension that it is like
	Dir  string // its folder up to 1.21.11
	To   string // the folder of its dimension since 26.1, or "" when it stays in Dir
}

// Worlds takes over the worlds of plugins, each when a plugin opens it, because nobody else knows which folders are in use.
type Worlds struct {
	o Options

	mu    sync.Mutex
	early map[string]bool // folders that were there when the server started
	begun []string        // those of them with something of an interrupted takeover
}

// NewWorlds is for the worlds beside the one in o.Dir.
func NewWorlds(o Options) *Worlds {
	o.Dir = filepath.Clean(o.Dir)
	w := &Worlds{o: o, early: map[string]bool{}}
	found, err := worldsIn(filepath.Dir(o.Dir))
	if err != nil {
		o.Log.Warnf("Not every world of the plugins can be found: %v", err)
	}
	for _, dir := range found {
		w.early[sameName(dir)] = true
		if filesys.Exists(filepath.Join(dir, workDir)) {
			w.begun = append(w.begun, dir)
		}
	}
	return w
}

// Finish ends what was interrupted while files were on the way. It comes before the plugins, because many of them look into the folder of a
// world and forget one that seems to be empty.
func (w *Worlds) Finish(ctx context.Context) {
	w.mu.Lock()
	defer w.mu.Unlock()
	for _, dir := range w.begun {
		t := &takeover{Options: w.o, locks: locks{}, world: &World{Name: filepath.Base(dir), Dir: dir}, level: w.o.Dir}
		t.Dir = dir
		err := t.finish(ctx)
		t.unlockAll()
		if err != nil {
			w.o.Log.Errorf("The world in %s was not finished: %v", dir, err)
		}
	}
	w.begun = nil
}

func (t *takeover) finish(ctx context.Context) error {
	var m moved
	if err := readJSON(filepath.Join(t.Dir, workDir, movedFile), &m); err == nil && filesys.Exists(m.To) {
		return t.dropMoved()
	}
	if !filesys.Exists(journalFile(t.Dir)) {
		return nil // nothing of the world itself has changed
	}
	if err := t.lock([]string{""}); err != nil {
		return err
	}
	return t.resume(ctx)
}

// dropMoved deletes the former folder of a world that is in the level now.
func (t *takeover) dropMoved() error {
	if err := t.lock([]string{""}); err != nil {
		return err
	}
	t.unlockAll()
	return removeMerged(t.Dir)
}

// sameName is the same for names that some systems do not tell apart.
func sameName(dir string) string { return strings.ToLower(filepath.Clean(dir)) }

const worldsDeep = 3 // folders below that of the server in which plugins keep worlds, such as maps/arena

func worldsIn(top string) (found []string, err error) {
	return found, filepath.WalkDir(top, func(path string, d fs.DirEntry, err error) error {
		switch name, _ := filepath.Rel(top, path); {
		case errors.Is(err, fs.ErrPermission), errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil || !d.IsDir() && d.Type()&fs.ModeSymlink == 0 || path == top:
			return err
		case hasLevel(path) || filesys.Exists(filepath.Join(path, workDir)):
			found = append(found, path)
		case d.IsDir() && !strings.HasPrefix(name, ".") && !slices.Contains([]string{"plugins", "libraries", "versions", "cache", "logs"}, name) &&
			strings.Count(name, string(filepath.Separator)) < worldsDeep-1:
			return nil
		}
		if d.IsDir() {
			return filepath.SkipDir
		}
		return nil
	})
}

func hasLevel(dir string) bool {
	return filesys.Exists(filepath.Join(dir, "level.dat")) || filesys.Exists(filepath.Join(dir, "level.dat_old"))
}

// TakeOver gets a world ready for this server before it is opened. It does nothing for one that is new or was ready before.
func (w *Worlds) TakeOver(ctx context.Context, world World) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	t := &takeover{Options: w.o, locks: locks{}, world: &world, level: w.o.Dir}
	t.Dir = filepath.Clean(world.Dir)
	t.late = !w.early[sameName(t.Dir)]
	defer func() { t.unlockAll() }()
	run := t.run
	if world.To != "" {
		run = t.bring
	}
	if err := run(ctx); err != nil {
		return fmt.Errorf("take over the world %s: %w", t.Dir, err)
	}
	delete(w.early, sameName(t.Dir)) // whatever comes there now was put there by a plugin
	return nil
}

// hasBackup reports whether there is one of the same world already. Plugins copy worlds for every game that is played in them, and a backup of
// each copy would fill the disk.
func (t *takeover) hasBackup(w origin) bool {
	seed := w.seed()
	if t.world == nil || !t.late || seed == "" {
		return false
	}
	for _, r := range t.known() {
		if r.Seed == seed && r.Backup != "" && filesys.Exists(r.Backup) {
			return true
		}
	}
	return false
}

var errNoLevel = errors.New("its level.dat is missing, so nobody can tell which version has saved the chunks. Put it back, " +
	"or give the folder another name if you want a new world")

// moved says in the former folder of a world where it is now.
type moved struct {
	To string `json:"to"`
}

// bring moves the world of a plugin into the level, where servers have such worlds since 26.1.
func (t *takeover) bring(ctx context.Context) error {
	if !filesys.Exists(t.Dir) {
		return nil
	}
	if info, err := os.Lstat(t.world.To); err == nil && info.IsDir() {
		_ = os.Remove(t.world.To) // works only for an empty folder
	}
	if filesys.Exists(t.world.To) {
		return t.leave()
	}
	if filesys.Exists(journalFile(t.level)) {
		return fmt.Errorf("the conversion of %s is not finished", t.level)
	}
	if filesys.Exists(filepath.Join(t.Dir, workDir)) { // left by a server for an older version
		if err := errors.Join(t.lock([]string{""}), t.resume(ctx)); err != nil {
			return err
		}
	}
	if !hasLevel(t.Dir) {
		if hasChunks(t.Dir) {
			return errNoLevel
		}
		return nil
	}
	if err := t.lock([]string{""}); err != nil {
		return err
	}
	w, err := lookAlone(t.Dir)
	if err != nil {
		return err
	}
	if w.version > t.Version.Data {
		return &store.VersionError{Name: w.name, Have: w.version, Want: t.Version.Data}
	}
	r := record{Software: w.software(), From: w.name, To: t.Version.Name, Version: t.Version.Data, Seed: w.seed(), Linear: w.linear, Converted: true, Place: t.world.To}
	files, err := t.begin(ctx, w, &r, true)
	if err != nil {
		return err
	}
	t.Log.Infof("Moving the world %q from %s to %s, as Paper does", t.world.Name, t.Dir, t.world.To)
	work := filepath.Join(t.level, workDir)
	if err := t.settle(ctx, w, files[""], work, r.Backup == ""); err != nil {
		return errors.Join(err, os.RemoveAll(work))
	}
	t.unlockAll()
	if err := removeMerged(t.Dir); err != nil {
		t.Log.Warnf("Delete the folder %s yourself, its files are in %s now: %v", t.Dir, t.world.To, err)
	}
	if err := os.RemoveAll(work); err != nil {
		t.Log.Warnf("The next start deletes what is left of the conversion: %v", err)
	}
	return t.conclude(ctx, r)
}

// settle changes nothing in the folder of the world before its last step, which gives the converted one its place at once.
func (t *takeover) settle(ctx context.Context, w origin, files tree, work string, whole bool) error {
	if err := os.RemoveAll(work); err != nil {
		return err
	}
	made, placed := filepath.Join(work, fresh), paperWorld{filepath.Join(work, "placed"), t.Version.Data}
	if err := t.prepare(ctx, files.without(w.leftOut("", false)), made); err != nil {
		return err
	}
	if err := w.giveLevel("", made); err != nil {
		return err
	}
	if err := t.setAside(made, files); err != nil {
		return err
	}
	if err := t.upgrade(ctx, made); err != nil {
		return err
	}
	const folder = "world"
	if err := placed.gather(made, folder, t.placesOf(files), false); err != nil {
		return err
	}
	if err := placed.describe(folder, made, t.Dir); err != nil {
		return err
	}
	if whole { // nothing else has what is left over
		if err := placed.gather(made, folder, []place{{"", ""}}, true); err != nil {
			return err
		}
	}
	if err := syncFolder(placed.path(folder)); err != nil {
		return err
	}
	if err := errors.Join(writeJSON(filepath.Join(t.Dir, workDir, movedFile), moved{t.world.To}), os.MkdirAll(filepath.Dir(t.world.To), 0o755)); err != nil {
		return err
	}
	if err := t.stopped(stageMove); err != nil {
		return err
	}
	if err := store.Rename(placed.path(folder), t.world.To); err != nil {
		return err
	}
	return errors.Join(store.SyncDir(filepath.Dir(t.world.To)), t.stopped(stageClean))
}

// placesOf returns where the files of the dimension are after Minecraft's own upgrade.
func (t *takeover) placesOf(files tree) []place {
	for _, s := range []side{nether, theEnd} {
		if s.dim == t.world.Kind {
			return placesIn(s, hasBorder(files, s))
		}
	}
	return []place{{overworld + "/", ""}, {"", ""}}
}

// leave tells the owner about a folder that is not used, because the world has another one already.
func (t *takeover) leave() error {
	var m moved
	if err := readJSON(filepath.Join(t.Dir, workDir, movedFile), &m); err == nil && m.To == t.world.To {
		return t.dropMoved() // the server was interrupted here
	}
	switch {
	case !hasLevel(t.Dir) && !hasChunks(t.Dir):
		return nil
	case !filesys.Exists(filepath.Join(t.world.To, "data")) && !hasChunks(t.world.To):
		return fmt.Errorf("%s is in the way, although no world is in it. Put its files somewhere else", t.world.To)
	}
	t.Log.Warnf("The world %q is in %s, so the one in %s is not used. To have that instead, stop the server, put %s somewhere else and start again",
		t.world.Name, t.world.To, t.Dir, t.world.To)
	return nil
}

func hasChunks(dir string) bool {
	return slices.ContainsFunc(regionFolders(dir), func(folder string) bool {
		files, err := os.ReadDir(folder)
		return err != nil || len(files) > 0
	})
}

// addToReport tells about one more world at the end of the report.
func (t *takeover) addToReport(r record) error {
	p := page{}
	p.section(fmt.Sprintf("World %s, %s", t.world.Name, time.Now().Format("2006-01-02 15:04")))
	switch {
	case r.Lost:
		fmt.Fprintf(&p, "  %s had no level.dat, so nobody can tell which version saved it. The server made a new one.\n", t.Dir)
	case r.Place != "":
		fmt.Fprintf(&p, "  %s was saved by Minecraft %s with %s. Its files are in %s now, as on Paper.\n", t.Dir, r.From, r.Software, r.Place)
	case r.Converted:
		fmt.Fprintf(&p, "  %s was saved by Minecraft %s with %s and now belongs to Minecraft %s.\n", t.Dir, r.From, r.Software, r.To)
	default:
		fmt.Fprintf(&p, "  %s was saved by Minecraft %s with %s. Its files stay as they are.\n", t.Dir, r.From, r.Software)
	}
	p.formats(r)
	switch {
	case r.Backup == "":
		fmt.Fprintf(&p, "  There is no backup of it.\n")
	case r.Converted:
		fmt.Fprintf(&p, "  %s has it as it was. To go back to an older version, copy the folder from there to %s.\n", r.Backup, t.Dir)
	default:
		fmt.Fprintf(&p, "  %s has it as it was.\n", r.Backup)
	}
	name := filepath.Join(t.Own, reportFile)
	before, err := os.ReadFile(name)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return replaceFile(name, append(before, p.String()...))
}
