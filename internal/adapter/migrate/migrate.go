// Package migrate takes over the folder of an existing Paper, Spigot, CraftBukkit or vanilla server: it backs up the world, converts it to
// the version of this server and reports what else is different.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const progressEvery = 10 * time.Second

// Options describe the server that takes over. All but NoBackup, Links, Plugins and Settings are required.
type Options struct {
	Dir      string           // folder of the world
	Own      string           // folder for files of Gopher
	Version  registry.Version // that the server runs
	Upgrader port.Upgrader
	NoBackup bool
	Links    store.Links

	PluginFolders []string
	Plugins       []string // jars outside of these folders
	Settings      []string // remarks about the configuration, for the report

	Log log.Logger
	// Moving, when it is there, is called before a world from before 26.1 gets its new folders, and what it returns afterwards.
	Moving func() (end func(error))

	before func(stage string) error // each rename and each deletion, for tests
}

// stages of an exchange that a test can stop.
const (
	stageMove  = "move"
	stageClean = "clean"
)

func (o Options) stopped(stage string) error {
	if o.before == nil {
		return nil
	}
	return o.before(stage)
}

type takeover struct {
	Options
	locks locks

	world *World // of a plugin, nil for the level
	level string // the folder of the level, only for the world of a plugin
	late  bool   // the folder was not there when the server started
}

type locks map[string]io.Closer // by suffix of the folder

// Run gets a world ready for this server before anybody opens it. After an interruption at any moment it can be repeated.
// It does nothing when Gopher has had the world before and its version is right.
func Run(ctx context.Context, o Options) error {
	o.Dir = filepath.Clean(o.Dir)
	t := &takeover{Options: o, locks: locks{}}
	defer func() { t.unlockAll() }()
	if err := t.run(ctx); err != nil {
		return fmt.Errorf("take over the world %s: %w", o.Dir, err)
	}
	return nil
}

func (t *takeover) run(ctx context.Context) error {
	if filesys.Exists(t.Dir) {
		if err := t.lock([]string{""}); err != nil {
			return err
		}
	}
	if err := t.resume(ctx); err != nil {
		return err
	}
	known, isKnown := t.known()[t.key()]
	w, err := t.look()
	lost := errors.Is(err, fs.ErrNotExist)
	if err != nil && !lost {
		return err
	}
	if lost {
		w.version, w.oldest, w.name = t.Version.Data, t.Version.Data, t.Version.Name
		if t.world != nil && (t.late || !hasChunks(t.Dir)) {
			return nil // many plugins copy only the land of a map
		}
		if files, err := list(t.Dir); err != nil && !errors.Is(err, fs.ErrNotExist) || len(files) == 0 {
			return errors.Join(ignoreMissing(err), t.remember(record{To: t.Version.Name, Version: t.Version.Data}))
		}
		for _, s := range []side{nether, theEnd} {
			if t.world == nil && filesys.Exists(t.Dir+s.suffix) {
				w.sides = append(w.sides, s) // for the backup
			}
		}
		isKnown = false // whatever happened to it, these files need a backup
		t.Log.Warnf("The world %q has no level.dat, so the server makes a new one. Put back that of a backup if you have one", filepath.Base(t.Dir))
	}
	isKnown = isKnown && known.isOf(w)
	if w.newest > t.Version.Data {
		return &store.VersionError{Name: w.newestName, Have: w.newest, Want: t.Version.Data}
	}
	convert := w.oldest < t.Version.Data || w.linear || !lost && !w.old && len(w.sides) > 0
	switch {
	case !convert && t.world != nil && t.late:
		return nil // a plugin has just made this copy
	case convert || !isKnown && !w.ours():
		return t.takeOver(ctx, w, convert, isKnown)
	case !isKnown:
		return t.remember(record{To: w.name, Version: w.version, Seed: w.seed()})
	}
	return nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// look finds out what the world is that is taken over.
func (t *takeover) look() (origin, error) {
	if t.world != nil {
		return lookAlone(t.Dir)
	}
	return look(t.Dir)
}

// begin says what is found and makes the backup. It returns the files of the world.
func (t *takeover) begin(ctx context.Context, w origin, r *record, convert bool) (roots, error) {
	if !r.Lost {
		t.Log.Infof("The world %q comes from Minecraft %s and %s", filepath.Base(t.Dir), r.From, r.Software)
	}
	if w.modded() {
		t.Log.Warnf("The world comes from a server with mods. Blocks, items and creatures of mods do not exist here")
	}
	files, err := w.list()
	if err != nil {
		return nil, err
	}
	if t.hasBackup(w) {
		return files, nil
	}
	if t.NoBackup {
		if unused := w.unused(files, t.merges(w)); convert && unused != "" {
			return nil, fmt.Errorf("the server before did not use %s, because the folder %s has these files too. Without a backup they would be lost, "+
				"so put them somewhere else, or start without --no-backup", filepath.Join(t.Dir, unused), filepath.Base(t.Dir)+"_...")
		}
		t.Log.Warnf("There will be no backup of the world, as you asked for")
	} else if r.Backup, err = t.backUp(ctx, w, files); err != nil {
		var space *SpaceError
		if errors.As(err, &space) {
			return nil, fmt.Errorf("%w. Make room, or start with --no-backup if you have a backup of your own", err)
		}
		return nil, err
	}
	return files, nil
}

func (t *takeover) takeOver(ctx context.Context, w origin, convert, isKnown bool) (err error) {
	if err := t.lock(w.suffixes()); err != nil {
		return err
	}
	r := record{Software: w.software(), From: w.name, To: t.Version.Name, Version: t.Version.Data, Seed: w.seed(), Linear: w.linear, Lost: w.level == nil}
	if isKnown {
		r.Software = brand
	}
	files, err := t.begin(ctx, w, &r, convert)
	if err != nil {
		return err
	}
	if !convert {
		return t.conclude(ctx, r)
	}
	if w.old && t.Version.Data >= store.NewFolders && t.Moving != nil {
		end := t.Moving()
		defer func() { end(err) }()
	}
	if w.oldest < t.Version.Data {
		t.Log.Infof("Converting the world to Minecraft %s. Older versions cannot open it afterwards, only the backup", t.Version.Name)
	}
	if w.linear {
		t.Log.Infof("Turning the files of the Linear format into .mca files, which every server can read")
	}
	if t.merges(w) {
		t.Log.Infof("Putting the dimensions of the world into one folder, as Paper does")
	}
	roots, gone, err := t.convert(ctx, w, files)
	if err != nil {
		return errors.Join(err, t.discard(w.suffixes()))
	}
	r.Converted = true
	for _, suffix := range w.suffixes() {
		name := filepath.Base(t.Dir) + suffix
		r.Folders = append(r.Folders, name)
		if slices.Contains(gone, suffix) {
			r.Merged = append(r.Merged, name)
		}
	}
	for _, suffix := range gone {
		if err := os.MkdirAll(filepath.Join(t.Dir+suffix, workDir), 0o755); err != nil {
			return errors.Join(err, t.discard(w.suffixes()))
		}
	}
	j := journal{record: r, Roots: roots, Gone: gone}
	if err := j.enter(t.Dir, stepOut); err != nil {
		return err
	}
	return t.exchange(ctx, j)
}

// merges reports whether the dimensions of a world move into the folder of the level.
func (t *takeover) merges(w origin) bool {
	return t.Version.Data >= store.NewFolders && len(w.sides) > 0
}

func (t *takeover) lock(suffixes []string) error {
	for _, suffix := range suffixes {
		if t.locks[suffix] != nil {
			continue
		}
		l, err := store.Lock(t.Dir+suffix, t.Links)
		if err != nil {
			return err
		}
		t.locks[suffix] = l
	}
	return nil
}

func (t *takeover) unlock(suffixes []string) {
	for _, suffix := range suffixes {
		if l := t.locks[suffix]; l != nil {
			_ = l.Close()
			delete(t.locks, suffix)
		}
	}
}

func (t *takeover) unlockAll() { t.unlock(slices.Collect(maps.Keys(t.locks))) }

func (t *takeover) discard(suffixes []string) error {
	var errs []error
	for _, suffix := range suffixes {
		errs = append(errs, os.RemoveAll(filepath.Join(t.Dir+suffix, workDir)))
	}
	return errors.Join(errs...)
}

// resume finishes an exchange of files that was interrupted.
func (t *takeover) resume(ctx context.Context) error {
	j, err := readJournal(t.Dir)
	if errors.Is(err, fs.ErrNotExist) {
		return t.dropUnfinished()
	}
	if err != nil {
		return err
	}
	if err := j.check(t.Dir); err != nil {
		return err
	}
	if err := t.lock(slices.DeleteFunc(slices.Concat(j.Roots, j.Gone), func(suffix string) bool { return !filesys.Exists(t.Dir + suffix) })); err != nil {
		return err
	}
	t.Log.Infof("Finishing the conversion of the world %q to Minecraft %s, which was interrupted", filepath.Base(t.Dir), j.To)
	return t.exchange(ctx, j)
}

// dropUnfinished deletes what is left of a conversion that did not get far enough to be of use.
func (t *takeover) dropUnfinished() error {
	suffixes := []string{"", nether.suffix, theEnd.suffix}
	if t.world != nil {
		suffixes = suffixes[:1]
	}
	for _, suffix := range suffixes {
		work := filepath.Join(t.Dir+suffix, workDir)
		if !filesys.Exists(work) {
			continue
		}
		if moved := filepath.Join(work, former); filesys.Exists(moved) {
			return fmt.Errorf("%s has files of the world, but %s is missing, which tells what to do with them. Put them back into %s and delete %s",
				moved, journalFile(t.Dir), t.Dir+suffix, work)
		}
		if err := t.lock([]string{suffix}); err != nil { // it may belong to a server that is at work
			return err
		}
		if err := t.discard([]string{suffix}); err != nil {
			return err
		}
	}
	return nil
}

// exchange puts the converted files in the place of the old ones and deletes what is not needed any more. The journal says how far it got.
func (t *takeover) exchange(ctx context.Context, j journal) error {
	if j.Step != stepClean {
		if err := t.swap(&j); err != nil {
			return err
		}
		if err := j.enter(t.Dir, stepClean); err != nil {
			return err
		}
	}
	if err := t.stopped(stageClean); err != nil {
		return err
	}
	t.unlock(j.Gone)
	for _, suffix := range j.Gone {
		if err := removeMerged(t.Dir + suffix); err != nil { // the server does not read it any more
			t.Log.Warnf("Delete the folder %s yourself, its files are in the world now: %v", t.Dir+suffix, err)
		} else if parent, _ := filepath.Split(filepath.FromSlash(suffix)); parent != "" {
			_ = os.Remove(t.Dir + parent) // when nothing else is in it
		}
	}
	clean := true
	for _, suffix := range j.Roots {
		old := filepath.Join(t.Dir+suffix, workDir, former)
		if err := os.RemoveAll(old); err != nil {
			clean = false
			t.Log.Warnf("The files from before the conversion in %s cannot be deleted. The next start tries it again: %v", old, err)
		}
	}
	if err := t.stopped(stageClean); err != nil {
		return err
	}
	if err := t.conclude(ctx, j.record); err != nil || !clean {
		return err
	}
	if err := t.stopped(stageClean); err != nil {
		return err
	}
	return t.discard(j.Roots)
}

// removeMerged deletes a folder whose files are in the level now. Its mark goes last, because a folder without one was put there since.
func removeMerged(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !filesys.Exists(filepath.Join(dir, workDir)) {
		return errors.New("somebody put it there after the conversion")
	}
	var errs []error
	for _, e := range entries {
		if e.Name() != workDir {
			errs = append(errs, os.RemoveAll(filepath.Join(dir, e.Name())))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return err
	}
	return os.RemoveAll(dir)
}

var errUsed = errors.New("something else has used the world since its conversion was interrupted")

// swap only renames, and nobody can cancel it, because another server would make a new world in a folder that is half empty.
// When something is in the way, it puts everything back.
func (t *takeover) swap(j *journal) error {
	err := t.forwards(j)
	if err == nil {
		return nil
	}
	if errors.Is(err, errUsed) {
		if j.Backup != "" {
			return fmt.Errorf("%w. Delete the folder of the world and put its backup in that place: %s", err, j.Backup)
		}
		return fmt.Errorf("%w. There is no backup, so delete nothing. The files of the world from before are in %s", err, t.places(j, former))
	}
	if back := t.backwards(j); back != nil {
		return fmt.Errorf("%w. A part of the world is in %s now. Start Gopher again to finish this, and no other server before that",
			errors.Join(err, back), t.places(j, ""))
	}
	return fmt.Errorf("the converted files cannot take the place of the old ones, so the world stays as it was: %w", err)
}

// places names folders for messages.
func (t *takeover) places(j *journal, name string) string {
	var all []string
	for _, suffix := range j.Roots {
		all = append(all, filepath.Join(t.Dir+suffix, workDir, name))
	}
	return strings.Join(all, " and ")
}

func (t *takeover) forwards(j *journal) error {
	if j.Step == stepOut {
		if err := t.moveRoots(j, "", former); err != nil {
			return err
		}
		if err := j.enter(t.Dir, stepIn); err != nil {
			return err
		}
	}
	return t.moveRoots(j, fresh, "")
}

func (t *takeover) backwards(j *journal) error {
	if j.Step == stepIn {
		if err := t.moveRoots(j, "", fresh); err != nil {
			return err
		}
		if err := j.enter(t.Dir, stepOut); err != nil {
			return err
		}
	}
	if err := t.moveRoots(j, former, ""); err != nil {
		return err
	}
	if err := t.stopped(stageMove); err != nil {
		return err
	}
	// Without the journal nobody goes on with what is deleted next.
	if err := errors.Join(os.Remove(journalFile(t.Dir)), filesys.SyncDir(filepath.Join(t.Dir, workDir))); err != nil {
		return err
	}
	if err := t.discard(slices.Concat(j.Roots, j.Gone)); err != nil {
		t.Log.Warnf("The next start deletes what is left of the conversion: %v", err)
	}
	return nil
}

// moveRoots moves files between the folders of a world and one in their working folders. "" is the folder of the world itself.
func (t *takeover) moveRoots(j *journal, from, to string) error {
	for _, suffix := range j.Roots {
		root := t.Dir + suffix
		place := func(name string) string {
			if name == "" {
				return root
			}
			return filepath.Join(root, workDir, name)
		}
		if err := t.moveAll(place(from), place(to)); err != nil {
			return err
		}
	}
	return nil
}

func (t *takeover) moveAll(from, to string) error {
	if err := errors.Join(os.MkdirAll(from, 0o755), os.MkdirAll(to, 0o755)); err != nil {
		return err
	}
	entries, err := os.ReadDir(from)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.Name() == lockFile || e.Name() == workDir {
			continue
		}
		if err := t.stopped(stageMove); err != nil {
			return err
		}
		if target := filepath.Join(to, e.Name()); filesys.Exists(target) {
			return fmt.Errorf("%s exists already, so %w", target, errUsed)
		} else if err := filesys.Rename(filepath.Join(from, e.Name()), target); err != nil {
			return err
		}
	}
	return errors.Join(filesys.SyncDir(from), filesys.SyncDir(to))
}

// conclude reports first, so that the report comes again when the record is missing.
func (t *takeover) conclude(ctx context.Context, r record) error {
	if t.world != nil && r.Backup == "" && !t.NoBackup {
		return nil // one of many copies that plugins make
	}
	report := t.report
	if t.world != nil {
		report = func(context.Context, record) error { return t.addToReport(r) }
	}
	if err := report(ctx, r); err != nil {
		if ctx.Err() != nil {
			return err
		}
		t.Log.Warnf("The report about the change to Gopher is missing: %v", err)
	}
	return t.remember(r)
}

func (t *takeover) key() string { return filepath.ToSlash(t.Dir) }

func (t *takeover) known() map[string]record {
	known := map[string]record{}
	if err := readJSON(filepath.Join(t.Own, records), &known); err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Log.Warnf("Gopher does not know which worlds it has had before: %v", err)
		return map[string]record{}
	}
	return known
}

func (t *takeover) remember(r record) error {
	known := t.known()
	known[t.key()] = r
	return writeJSON(filepath.Join(t.Own, records), known)
}

// progress tells the operator every few seconds how far something is.
type progress struct {
	done atomic.Int64
	stop func()
}

func (t *takeover) progress(what string, all int64) *progress {
	p := &progress{}
	p.stop = every(progressEvery, func() { t.Log.Infof("%s: %d %%", what, p.done.Load()*100/max(all, 1)) })
	return p
}

func (p *progress) add(n int64) { p.done.Add(n) }

// waiting repeats a text until the returned function is called.
func (t *takeover) waiting(text string) (done func()) {
	return every(3*progressEvery, func() { t.Log.Infof("%s", text) })
}

func every(d time.Duration, do func()) (stop func()) {
	quit := make(chan struct{})
	go func() {
		ticker := time.NewTicker(d)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				do()
			case <-quit:
				return
			}
		}
	}()
	return func() { close(quit) }
}
