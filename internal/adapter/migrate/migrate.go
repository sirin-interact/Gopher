// Package migrate takes over the folder of an existing Paper, Spigot, CraftBukkit or vanilla server: it backs up the world, converts it to
// the version of this server and reports what else is different.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
	"github.com/sirin-interact/gopher/internal/platform/log"
)

const progressEvery = 10 * time.Second

// Options describe the server that takes over. All but NoBackup, Plugins and Settings are required.
type Options struct {
	Dir      string           // folder of the world
	Own      string           // folder for files of Gopher
	Version  registry.Version // that the server runs
	Upgrader port.Upgrader
	NoBackup bool

	PluginFolders []string
	Plugins       []string // jars outside of these folders
	Settings      []string // remarks about the configuration, for the report

	Log log.Logger
}

type takeover struct {
	Options
	locks map[string]io.Closer // by suffix of the folder
}

// Run gets a world ready for this server before anybody opens it. After an interruption at any moment it can be repeated.
// It does nothing when Gopher has had the world before and its version is right.
func Run(ctx context.Context, o Options) error {
	o.Dir = filepath.Clean(o.Dir)
	t := &takeover{Options: o, locks: map[string]io.Closer{}}
	defer t.unlock()
	if err := t.run(ctx); err != nil {
		return fmt.Errorf("take over the world %s: %w", o.Dir, err)
	}
	return nil
}

func (t *takeover) run(ctx context.Context) error {
	if exists(t.Dir) {
		if err := t.lock([]string{""}); err != nil {
			return err
		}
	}
	if err := t.resume(ctx); err != nil {
		return err
	}
	_, isKnown := t.known()[t.key()]
	w, err := look(t.Dir)
	lost := errors.Is(err, fs.ErrNotExist)
	if err != nil && !lost {
		return err
	}
	if lost {
		w.version, w.name = t.Version.Data, t.Version.Name
		if files, err := list(t.Dir); err != nil && !errors.Is(err, fs.ErrNotExist) || len(files) == 0 {
			return errors.Join(ignoreMissing(err), t.remember(record{To: t.Version.Name, Version: t.Version.Data}))
		}
	}
	if w.version > t.Version.Data {
		return &store.VersionError{Name: w.name, Have: w.version, Want: t.Version.Data}
	}
	convert := w.version < t.Version.Data || !w.old && len(w.sides) > 0
	switch {
	case convert || !isKnown && !w.ours():
		return t.takeOver(ctx, w, convert, isKnown)
	case !isKnown:
		return t.remember(record{To: w.name, Version: w.version})
	}
	return nil
}

func ignoreMissing(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func (t *takeover) takeOver(ctx context.Context, w origin, convert, isKnown bool) error {
	if err := t.lock(w.suffixes()); err != nil {
		return err
	}
	r := record{Software: w.software(), From: w.name, To: t.Version.Name, Version: t.Version.Data}
	if isKnown {
		r.Software = brand
	}
	t.Log.Infof("The world %q comes from Minecraft %s and %s", filepath.Base(t.Dir), r.From, r.Software)
	if w.modded() {
		t.Log.Warnf("The world comes from a server with mods. Blocks, items and creatures of mods do not exist here")
	}
	files, err := w.list()
	if err != nil {
		return err
	}
	if t.NoBackup {
		t.Log.Warnf("There will be no backup of the world, as you asked for")
	} else if r.Backup, err = t.backUp(ctx, w, files); err != nil {
		var space *SpaceError
		if errors.As(err, &space) {
			return fmt.Errorf("%w. Make room, or start with --no-backup if you have a backup of your own", err)
		}
		return err
	}
	if !convert {
		return t.conclude(ctx, r)
	}
	if w.version < t.Version.Data {
		t.Log.Infof("Converting the world to Minecraft %s. Older versions cannot open it afterwards, only the backup", t.Version.Name)
	} else {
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
	j := journal{record: r, Roots: roots, Gone: gone}
	if err := j.enter(t.Dir, stepOut); err != nil {
		return err
	}
	return t.exchange(ctx, j)
}

func (t *takeover) lock(suffixes []string) error {
	for _, suffix := range suffixes {
		if t.locks[suffix] != nil {
			continue
		}
		l, err := store.Lock(t.Dir + suffix)
		if err != nil {
			return err
		}
		t.locks[suffix] = l
	}
	return nil
}

func (t *takeover) unlock(suffixes ...string) {
	for suffix, l := range t.locks {
		if len(suffixes) == 0 || slices.Contains(suffixes, suffix) {
			_ = l.Close()
			delete(t.locks, suffix)
		}
	}
}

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
	if err := t.lock(slices.DeleteFunc(slices.Concat(j.Roots, j.Gone), func(suffix string) bool { return !exists(t.Dir + suffix) })); err != nil {
		return err
	}
	t.Log.Infof("Finishing the conversion of the world to Minecraft %s, which was interrupted", j.To)
	return t.exchange(ctx, j)
}

// dropUnfinished deletes what is left of a conversion that did not get far enough to be of use.
func (t *takeover) dropUnfinished() error {
	for _, suffix := range []string{"", nether.suffix, theEnd.suffix} {
		if !exists(filepath.Join(t.Dir+suffix, workDir)) {
			continue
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

// exchange puts the converted files in the place of the old ones. All it does are renames, and the journal says how far it got.
func (t *takeover) exchange(ctx context.Context, j journal) error {
	for _, next := range []struct{ step, after, from, to string }{{stepOut, stepIn, "", former}, {stepIn, stepClean, fresh, ""}} {
		if j.Step != next.step {
			continue
		}
		for _, suffix := range j.Roots {
			root := t.Dir + suffix
			work := filepath.Join(root, workDir)
			from, to := filepath.Join(work, next.from), root
			if next.to != "" {
				from, to = root, filepath.Join(work, next.to)
			}
			if err := moveAll(ctx, from, to); errors.Is(err, errUsed) {
				return fmt.Errorf("%w. Delete the folder of the world and put its backup in that place: %s", err, j.Backup)
			} else if err != nil {
				return err
			}
		}
		if err := j.enter(t.Dir, next.after); err != nil {
			return err
		}
	}
	t.unlock(j.Gone...)
	for _, suffix := range j.Gone {
		if err := os.RemoveAll(t.Dir + suffix); err != nil { // the server does not read it any more
			t.Log.Warnf("Delete the folder %s yourself, its files are in the world now: %v", t.Dir+suffix, err)
		}
	}
	for _, suffix := range j.Roots {
		if err := os.RemoveAll(filepath.Join(t.Dir+suffix, workDir, former)); err != nil {
			return err
		}
	}
	if err := t.conclude(ctx, j.record); err != nil {
		return err
	}
	return t.discard(j.Roots)
}

var errUsed = errors.New("something else has used the world since its conversion was interrupted")

func moveAll(ctx context.Context, from, to string) error {
	if err := os.MkdirAll(to, 0o755); err != nil {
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
		if err := ctx.Err(); err != nil {
			return err
		}
		if target := filepath.Join(to, e.Name()); exists(target) {
			return fmt.Errorf("%s exists already, so %w", target, errUsed)
		} else if err := store.Rename(filepath.Join(from, e.Name()), target); err != nil {
			return err
		}
	}
	return errors.Join(ctx.Err(), store.SyncDir(from), store.SyncDir(to))
}

// conclude reports first, so that the report comes again when the record is missing.
func (t *takeover) conclude(ctx context.Context, r record) error {
	if err := t.report(ctx, r); err != nil {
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
	quit chan struct{}
}

func (t *takeover) progress(what string, all int64) *progress {
	p := &progress{quit: make(chan struct{})}
	go func() {
		ticker := time.NewTicker(progressEvery)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				t.Log.Infof("%s: %d %%", what, p.done.Load()*100/max(all, 1))
			case <-p.quit:
				return
			}
		}
	}()
	return p
}

func (p *progress) add(n int64) { p.done.Add(n) }

func (p *progress) stop() { close(p.quit) }
