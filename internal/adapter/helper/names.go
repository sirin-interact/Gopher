package helper

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/registry"
)

const (
	namesFile = "names.txt"
	mostNames = 1 << 16
)

type oldName struct {
	kind port.OldKind
	from int32
	name string
}

// names are the blocks, items and biomes of older versions that somebody has asked for. Editors ask for hundreds of them at every
// start, which would not work without the JVM otherwise.
type names struct {
	file string
	data *registry.Data

	mu    sync.Mutex
	known map[oldName]string // nil until the file is read
}

func newNames(dir string, d *registry.Data) *names {
	return &names{file: filepath.Join(dir, namesFile), data: d}
}

// head is the first line of the file, because a newer version may have other names.
func (n *names) head() string { return fmt.Sprint("version ", n.data.Version.Data) }

func (n *names) find(kind port.OldKind, from int32, name string) (now string, ok bool) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.read()
	now, ok = n.known[oldName{kind, from, name}]
	return now, ok
}

func (n *names) read() {
	if n.known != nil {
		return
	}
	n.known = map[oldName]string{}
	f, err := os.Open(n.file)
	if err != nil {
		return
	}
	defer f.Close()
	lines := bufio.NewScanner(f)
	if !lines.Scan() || lines.Text() != n.head() {
		return
	}
	for lines.Scan() {
		parts := strings.Split(lines.Text(), "\t")
		var old oldName
		if len(parts) != 3 {
			continue
		}
		if _, err := fmt.Sscan(parts[0], &old.kind, &old.from); err == nil {
			old.name = parts[1]
			n.known[old] = parts[2]
		}
	}
	if lines.Err() != nil {
		n.known = map[oldName]string{}
	}
}

// add also writes the name down.
func (n *names) add(kind port.OldKind, from int32, name, now string) error {
	if strings.ContainsAny(name+now, "\t\r\n") || now == "" {
		return nil
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	n.read()
	if len(n.known) >= mostNames {
		return nil
	}
	begin := len(n.known) == 0
	n.known[oldName{kind, from, name}] = now
	line := fmt.Sprintf("%d %d\t%s\t%s\n", kind, from, name, now)
	how := os.O_APPEND | os.O_WRONLY
	if begin {
		line = n.head() + "\n" + line
		how = os.O_CREATE | os.O_TRUNC | os.O_WRONLY
		if err := os.MkdirAll(filepath.Dir(n.file), 0o755); err != nil {
			return err
		}
	}
	f, err := os.OpenFile(n.file, how, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil // somebody has removed it
		}
		return err
	}
	_, err = f.WriteString(line)
	return errors.Join(err, f.Close())
}
