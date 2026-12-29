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
	if !k.busy {
		k.busy = true
		k.run(k.work)
	}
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
	if err := locked(path); err != nil {
		return err
	}
	err := replaceFile(path, content)
	// A file that a container has mounted alone cannot be replaced.
	if in := new(os.LinkError); errors.As(err, &in) || errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		err = overwrite(path, content)
	}
	return err
}

// locked returns an error for a file that its owner has made read-only. Another one could take its place all the same.
func locked(path string) error {
	about, err := os.Stat(path)
	if err != nil || about.Mode().Perm()&0o222 != 0 {
		return nil
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return f.Close()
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
	end := "\n"
	if strings.Contains(content, "\r\n") {
		end = "\r\n"
	}
	line := string(appendProperty(nil, name, value))
	from, to := -1, 0
	for rest := content; rest != ""; {
		at := len(content) - len(rest)
		var logical string
		logical, rest = rawLine(rest)
		if key, _ := splitProperty(logical); logical != "" && logical[0] != '#' && logical[0] != '!' && unescape(key) == name {
			from, to = at, len(content)-len(rest)
		}
	}
	if from < 0 {
		if content != "" && !strings.HasSuffix(content, "\n") {
			content += end
		}
		return content + line + end
	}
	if to < len(content) || strings.HasSuffix(content, "\n") {
		line += end
	}
	return content[:from] + line + content[to:]
}

// rawLine is logicalLine for a text in which carriage returns are still there.
func rawLine(text string) (line, rest string) {
	for more := true; more; {
		part, after := text, ""
		if i := strings.IndexByte(text, '\n'); i >= 0 {
			part, after = text[:i], text[i+1:]
		}
		part = strings.TrimLeft(strings.TrimSuffix(part, "\r"), " \t\f")
		comment := line == "" && part != "" && (part[0] == '#' || part[0] == '!')
		if more = !comment && openEnded(part) && after != ""; more {
			part = part[:len(part)-1]
		}
		line, text = line+part, after
	}
	return line, text
}
