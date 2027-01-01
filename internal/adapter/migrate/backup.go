package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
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
	folder := filepath.Join(own, backups)
	to := filepath.Join(folder, settings)
	if !filesys.Exists(to) {
		// Another start may do the same at the same time. Neither writes to a file before one of them is done.
		if err := keepSettings(server, to, append(more, settingFiles...)); err != nil && !filesys.Exists(to) {
			return fmt.Errorf("keep a copy of the settings: %w", err)
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), settings+"-") && strings.HasSuffix(e.Name(), partial) {
			_ = os.RemoveAll(filepath.Join(folder, e.Name())) // of a start that was interrupted, the next one tries again
		}
	}
	return nil
}

func keepSettings(server, to string, names []string) error {
	if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
		return err
	}
	unfinished, err := os.MkdirTemp(filepath.Dir(to), settings+"-*"+partial)
	if err != nil {
		return err
	}
	defer os.RemoveAll(unfinished)
	if err := os.Chmod(unfinished, 0o755); err != nil {
		return err
	}
	places, err := placesOf(server, names)
	if err != nil {
		return err
	}
	for _, name := range slices.Sorted(maps.Keys(places)) { // folders come before what is in them
		target := filepath.Join(unfinished, name)
		if filesys.Exists(target) {
			continue
		}
		if err := copyAny(places[name], target); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return finishFolder(unfinished, to)
}

// placesOf returns where the files come from, by their names in the copy. Those of the server folder keep theirs.
func placesOf(server string, names []string) (map[string]string, error) {
	server, err := filepath.Abs(server)
	if err != nil {
		return nil, err
	}
	places, outside := map[string]string{}, []string{}
	for _, name := range names {
		if name == "" {
			continue
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(server, name)
		}
		name = filepath.Clean(name)
		if inside, err := filepath.Rel(server, name); err == nil && filepath.IsLocal(inside) && inside != "." {
			places[inside] = name
		} else if !slices.Contains(outside, name) {
			outside = append(outside, name)
		}
	}
	for _, name := range outside {
		base := filepath.Base(name)
		place := base
		for i := 2; places[place] != ""; i++ {
			place = fmt.Sprintf("%d_%s", i, base)
		}
		places[place] = name
	}
	return places, nil
}

// copyAny copies a file or a folder.
func copyAny(from, to string) error {
	info, err := os.Stat(from)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		return file{path: from, size: info.Size(), modified: info.ModTime()}.copy(to, forBackup)
	}
	t, err := listWith(from, func(string) error { return nil })
	if err != nil {
		return err
	}
	return t.copyTo(context.Background(), to, forBackup, func(int64) {})
}

// finishFolder gives a folder its name once everything in it is on the device.
func finishFolder(unfinished, name string) error {
	if !syncEach { // otherwise copy already flushed every file, including its date
		if err := syncFolder(unfinished); err != nil {
			return err
		}
	}
	if err := filesys.Rename(unfinished, name); err != nil {
		return err
	}
	return filesys.SyncDir(filepath.Dir(name))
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

func (r roots) space() (bytes int64) {
	for _, t := range r {
		for _, f := range t {
			bytes += f.space()
		}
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
	if err := needSpace(folder, files.space(), "a backup"); err != nil {
		return "", err
	}
	to := filepath.Join(folder, name+"_"+time.Now().Format(dateForm))
	t.Log.Infof("Copying the world %q to %s before anything is changed: %s in %d files", name, to, megabytes(size), files.files())
	progress := t.progress("Backup", size)
	defer progress.stop()
	for suffix, tree := range files {
		if err := tree.copyTo(ctx, filepath.Join(to+partial, name+suffix), forBackup, progress.add); err != nil {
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
