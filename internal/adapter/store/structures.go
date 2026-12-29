package store

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/key"
)

const (
	structureEnding = ".nbt"
	// oneFolder is the data version of 26.1.2. Since 26.1 saved structures have the same folder name as those of datapacks.
	oneFolder = 4790
)

// structureFolders are the names of the folder for saved structures. New ones go into the first.
func (l *Level) structureFolders() []string {
	if l.version >= oneFolder {
		return []string{"structure", "structures"}
	}
	return []string{"structures"}
}

func (l *Level) structureFile(name key.Key, folder string) (string, error) {
	space, path, ok := strings.Cut(string(name), ":")
	file := filepath.FromSlash(path + structureEnding)
	if !ok || path == "" || strings.ContainsAny(path, `\:`) || !filepath.IsLocal(space) || strings.ContainsAny(space, `/\`) || !filepath.IsLocal(file) || strings.HasSuffix(path, "/") {
		return "", fmt.Errorf("%q cannot be the name of a structure", name)
	}
	return filepath.Join(l.o.Dir, "generated", space, folder, file), nil
}

// ReadStructure returns the file of a structure that was saved in the world, or nil when there is none.
func (l *Level) ReadStructure(name key.Key) ([]byte, error) {
	for _, folder := range l.structureFolders() {
		path, err := l.structureFile(name, folder)
		if err != nil {
			return nil, err
		}
		info, err := os.Stat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Size() > largest {
			return nil, fmt.Errorf("the structure %s is too large", name)
		}
		return os.ReadFile(path)
	}
	return nil, nil
}

// WriteStructure returns when the file is on the device.
func (l *Level) WriteStructure(name key.Key, file []byte) error {
	path, err := l.structureFile(name, l.structureFolders()[0])
	if err != nil {
		return err
	}
	return replaceFile(path, "", file)
}

// Structures lists the names of the structures that were saved in the world.
func (l *Level) Structures() (names []key.Key) {
	root := filepath.Join(l.o.Dir, "generated")
	spaces, _ := os.ReadDir(root)
	for _, space := range spaces {
		for _, folder := range l.structureFolders() {
			dir := filepath.Join(root, space.Name(), folder)
			_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
				if err != nil || entry.IsDir() {
					return nil
				}
				if rest, err := filepath.Rel(dir, path); err == nil {
					if name, ok := strings.CutSuffix(filepath.ToSlash(rest), structureEnding); ok {
						names = append(names, key.Key(space.Name()+":"+name))
					}
				}
				return nil
			})
		}
	}
	return names
}
