package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/adapter/store"
)

const (
	backups  = "backups"
	settings = "settings"
	partial  = ".part"
	dateForm = "2006-01-02_15-04-05"

	spare = 10 // part of the size that is needed on top of it
)

var settingFiles = []string{
	"server.properties", "bukkit.yml", "spigot.yml", "paper.yml", "commands.yml", "permissions.yml", "help.yml",
	"ops.json", "whitelist.json", "banned-players.json", "banned-ips.json", "usercache.json", "config",
}

// KeepSettings copies the settings and lists in the folder server before Gopher first writes to one. own is the folder for files of Gopher.
func KeepSettings(server, own string, more ...string) error {
	to := filepath.Join(own, backups, settings)
	if exists(to) {
		return nil
	}
	if err := keepSettings(server, to, append(more, settingFiles...)); err != nil {
		return fmt.Errorf("keep a copy of the settings: %w", err)
	}
	return nil
}

func keepSettings(server, to string, names []string) error {
	unfinished := to + partial
	if err := os.RemoveAll(unfinished); err != nil {
		return err
	}
	if err := os.MkdirAll(unfinished, 0o755); err != nil {
		return err
	}
	kept := map[string]bool{"": true}
	for _, name := range names {
		if kept[name] {
			continue
		}
		kept[name] = true
		path := name
		if !filepath.IsAbs(name) {
			path = filepath.Join(server, name)
		}
		if err := copyAny(path, filepath.Join(unfinished, filepath.Base(name))); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return finishFolder(unfinished, to)
}

// copyAny copies a file or a folder.
func copyAny(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return file{path: from, size: info.Size(), modified: info.ModTime()}.copy(to)
	}
	t, err := list(from)
	if err != nil {
		return err
	}
	return t.copyTo(context.Background(), to, nil, func(int64) {})
}

// finishFolder gives a folder its name once everything in it is on the device.
func finishFolder(unfinished, name string) error {
	if err := syncFolder(unfinished); err != nil {
		return err
	}
	if err := store.Rename(unfinished, name); err != nil {
		return err
	}
	return store.SyncDir(filepath.Dir(name))
}

// roots are the folders of a world, with the files in them.
type roots map[string]tree // by suffix

func (w origin) list() (roots, error) {
	r := roots{}
	for _, suffix := range w.suffixes() {
		t, err := list(w.dir + suffix)
		if err != nil {
			return nil, err
		}
		r[suffix] = t
	}
	return r, nil
}

func (w origin) suffixes() []string {
	all := []string{""}
	for _, s := range w.sides {
		all = append(all, s.suffix)
	}
	return all
}

func (r roots) size() (bytes int64) {
	for _, t := range r {
		bytes += t.size()
	}
	return bytes
}

func (r roots) files() (n int) {
	for _, t := range r {
		n += len(t)
	}
	return n
}

// backUp copies all bytes of a world and returns where they are. A copy that is still up to date is used again.
func (t *takeover) backUp(ctx context.Context, w origin, files roots) (string, error) {
	name := filepath.Base(w.dir)
	folder := filepath.Join(t.Own, backups)
	if last, err := latest(folder, name); err != nil {
		return "", err
	} else if last != "" && isCopy(last, name, files) {
		t.Log.Infof("The backup of an earlier attempt in %s is still up to date", last)
		return last, nil
	}
	size := files.size()
	if err := needSpace(folder, size, "a backup"); err != nil {
		return "", err
	}
	to := filepath.Join(folder, name+"_"+time.Now().Format(dateForm))
	t.Log.Infof("Copying the world %q to %s before anything is changed: %s in %d files", name, to, megabytes(size), files.files())
	progress := t.progress("Backup", size)
	defer progress.stop()
	for suffix, tree := range files {
		if err := tree.copyTo(ctx, filepath.Join(to+partial, name+suffix), nil, progress.add); err != nil {
			return "", errors.Join(err, os.RemoveAll(to+partial))
		}
	}
	if !isCopy(to+partial, name, files) {
		return "", errors.Join(fmt.Errorf("%s is not like the original", to), os.RemoveAll(to+partial))
	}
	if again, err := w.list(); err != nil || !again.same(files) {
		return "", errors.Join(errors.New("the world changed while it was copied, so another program writes to it"), err, os.RemoveAll(to+partial))
	}
	return to, finishFolder(to+partial, to)
}

func (r roots) same(o roots) bool {
	for suffix, t := range r {
		if !t.same(o[suffix]) {
			return false
		}
	}
	return len(r) == len(o)
}

func isCopy(folder, name string, files roots) bool {
	copied := roots{}
	for suffix := range files {
		t, err := list(filepath.Join(folder, name+suffix))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return false
		}
		copied[suffix] = t
	}
	return copied.same(files)
}

// latest returns the last finished backup of a world, and deletes what is left of unfinished ones.
func latest(folder, world string) (string, error) {
	entries, err := os.ReadDir(folder)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	last := ""
	for _, e := range entries {
		date, ok := strings.CutPrefix(e.Name(), world+"_")
		date, unfinished := strings.CutSuffix(date, partial)
		if _, err := time.Parse(dateForm, date); !ok || err != nil {
			continue
		}
		path := filepath.Join(folder, e.Name())
		if unfinished {
			if err := os.RemoveAll(path); err != nil {
				return "", err
			}
			continue
		}
		last = path // the names are in order
	}
	return last, nil
}

func needSpace(dir string, bytes int64, what string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	free, err := freeSpace(dir)
	if err != nil {
		return fmt.Errorf("find out how much space is left in %s: %w", dir, err)
	}
	if need := bytes + bytes/spare; free < need {
		return &SpaceError{What: what, Dir: dir, Need: need, Free: free}
	}
	return nil
}

// SpaceError means that nothing was changed because the device is too full.
type SpaceError struct {
	What, Dir  string
	Need, Free int64
}

func (e *SpaceError) Error() string {
	return fmt.Sprintf("%s needs %s in %s, but only %s are free", e.What, megabytes(e.Need), e.Dir, megabytes(e.Free))
}

func megabytes(bytes int64) string { return fmt.Sprintf("%d MB", (bytes+1<<20-1)>>20) }
