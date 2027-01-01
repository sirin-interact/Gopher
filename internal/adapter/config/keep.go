package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

// Keeper writes changed settings into server.properties, so that they survive a restart. Everything else there stays as it is.
type Keeper struct {
	config *Config
	run    func(func())
	failed func(error)

	file    sync.Mutex // held while the file is written
	mu      sync.Mutex
	waiting map[string]string
	busy    bool
	changes uint64
}

// Keeper leaves the file to run, which has to call its argument on another goroutine. What cannot be written goes to failed and is
// tried again with the next change and by Settle.
func (c *Config) Keeper(run func(func()), failed func(error)) *Keeper {
	return &Keeper{config: c, run: run, failed: failed, waiting: map[string]string{}}
}

// Keep never waits for the disk.
func (k *Keeper) Keep(name, value string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.waiting[name] = value
	k.changes++
	if !k.busy {
		k.busy = true
		k.run(k.work)
	}
}

// Changes counts the calls of Keep.
func (k *Keeper) Changes() uint64 {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.changes
}

func (k *Keeper) work() {
	for more := true; more; {
		var err error
		if more, err = k.write(); err != nil {
			k.failed(err)
			return
		}
	}
}

// Settle writes what could not be written before. It waits for the disk.
func (k *Keeper) Settle() error {
	_, err := k.write()
	return err
}

func (k *Keeper) write() (found bool, err error) {
	k.file.Lock()
	defer k.file.Unlock()
	k.mu.Lock()
	changes := k.waiting
	k.waiting = map[string]string{}
	k.busy = k.busy && len(changes) > 0
	k.mu.Unlock()
	if len(changes) == 0 {
		return false, nil
	}
	if err = k.config.setProperties(changes); err != nil {
		k.mu.Lock()
		defer k.mu.Unlock()
		for name, value := range changes {
			if _, newer := k.waiting[name]; !newer {
				k.waiting[name] = value
			}
		}
		k.busy = false
	}
	return true, err
}

// Set writes a setting into server.properties, for the next time that somebody reads it.
func (c *Config) Set(name, value string) error {
	return c.setProperties(map[string]string{name: value})
}

var writing sync.Mutex // of server.properties

func (c *Config) setProperties(changes map[string]string) error {
	writing.Lock()
	defer writing.Unlock()
	path := c.path(c.opt.PropertiesFile)
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("config: keep a setting: %w", err)
	}
	content := string(old)
	for name, value := range changes {
		content = withProperty(content, name, value)
	}
	if content == string(old) {
		return nil
	}
	if err := change(path, content); err != nil {
		return fmt.Errorf("config: keep a setting: %w", err)
	}
	return nil
}

// change gives a file that is there another content, all of it or nothing. When the disk is full, the old content stays.
func change(path, content string) error {
	if target, err := filepath.EvalSymlinks(path); err == nil {
		path = target
	}
	if err := filesys.Locked(path); err != nil {
		return err
	}
	err := replaceFile(path, content)
	// A file that a container has mounted alone cannot be replaced.
	if in := new(os.LinkError); errors.As(err, &in) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		err = overwrite(path, content)
	}
	return err
}

func overwrite(path, content string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	if _, err = f.WriteAt([]byte(content), 0); err == nil {
		err = f.Truncate(int64(len(content)))
	}
	return errors.Join(err, f.Sync(), f.Close())
}

// withProperty changes the last line with this name, which is the one that counts, or adds one.
func withProperty(content, name, value string) string {
	line := string(appendProperty(nil, name, value))
	changed := withLine(content, name, line)
	// The encoding is guessed from all lines together, so the change may have the others read in another one than before.
	if text := strings.TrimPrefix(content, "\ufeff"); !utf8.ValidString(text) && (utf8.ValidString(changed) || strings.ContainsFunc(line, func(r rune) bool { return r >= utf8.RuneSelf })) {
		return withLine(fromLatin1(text), name, line)
	}
	return changed
}

func withLine(content, name, line string) string {
	end := "\n"
	if strings.Contains(content, "\r\n") {
		end = "\r\n"
	}
	from, to := -1, 0
	for rest := content; rest != ""; {
		at := len(content) - len(rest)
		var logical string
		logical, rest = logicalLine(rest)
		if key, _ := splitProperty(logical); logical != "" && logical[0] != '#' && logical[0] != '!' && unescape(key) == name {
			from, to = at, len(content)-len(rest)
		}
	}
	if from < 0 {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += end
		}
		if openEnded(strings.TrimRight(content, "\r\n")) {
			content += end
		}
		return content + line + end
	}
	if to < len(content) || strings.HasSuffix(content, "\n") {
		line += end
	}
	return content[:from] + line + content[to:]
}
