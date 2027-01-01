package cmds

import (
	"maps"
	"slices"
	"strings"

	"github.com/sirin-interact/gopher/internal/domain/command"
	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

const storageFile = ":command_storage"

// storages keeps the data that belongs to no block and no entity, by namespace. Each is read when it is first used.
type storages map[string]*shelf

// shelf is the storage file of one namespace.
type shelf struct {
	err     error                    // why the file could not be read
	data    map[string]*nbt.Compound // by the path of the name
	lent    map[string]bool          // which of them somebody else may be reading
	changed bool                     // since the start
}

func (c *Commands) shelf(space string) (*shelf, error) {
	if s := c.storages[space]; s != nil {
		return s, s.err
	}
	if strings.HasPrefix(space, ".") || strings.HasSuffix(space, ".") { // no folder can have that name
		return nil, command.Fail("argument.id.invalid")
	}
	file, err := c.env.Saved(key.Key(space + storageFile))
	if err != nil {
		c.storages[space] = &shelf{err: err}
		return nil, err
	}
	s := &shelf{data: map[string]*nbt.Compound{}, lent: map[string]bool{}}
	if file != nil {
		contents, _ := file.Compound("contents")
		if contents == nil {
			contents = nbt.NewCompound()
		}
		for path, v := range contents.All() {
			if data, ok := v.(*nbt.Compound); ok {
				s.data[path], s.lent[path] = data, true
			}
		}
	}
	c.storages[space] = s
	return s, nil
}

func (c *Commands) storageHolder(name key.Key) *holder {
	space, path, _ := strings.Cut(string(name), ":")
	h := &holder{kind: "storage", name: []any{name}}
	h.read = func() (*nbt.Compound, error) {
		s, err := c.shelf(space)
		if err != nil {
			return nil, err
		}
		if data := s.data[path]; data != nil {
			return data, nil
		}
		return nbt.NewCompound(), nil
	}
	h.edit = func(change func(*nbt.Compound) error) error {
		s, err := c.shelf(space)
		if err != nil {
			return err
		}
		data := s.data[path]
		empty := data.Len() == 0
		switch {
		case empty:
			data = nbt.NewCompound()
		case s.lent[path]:
			data = data.Clone()
		}
		if err = change(data); err == nil || !empty { // what a change did before it failed stays where something was before
			s.data[path], s.changed = data, true
			delete(s.lent, path)
		}
		return err
	}
	return h
}

// Storages returns the files that commands changed since the start. They stay as they are while commands go on.
func (c *Commands) Storages() map[key.Key]*nbt.Compound {
	files := map[key.Key]*nbt.Compound{}
	for space, s := range c.storages {
		if !s.changed {
			continue
		}
		contents := nbt.NewCompound()
		for _, path := range slices.Sorted(maps.Keys(s.data)) {
			if s.data[path].Len() > 0 {
				contents.Put(path, s.data[path])
			}
			s.lent[path] = true
		}
		files[key.Key(space+storageFile)] = nbt.NewCompound().Put("contents", contents)
	}
	return files
}

func (c *Commands) suggestStorages(q *command.Completion) {
	var names []key.Key
	for _, space := range slices.Sorted(maps.Keys(c.storages)) {
		for _, path := range slices.Sorted(maps.Keys(c.storages[space].data)) {
			names = append(names, key.Key(space+":"+path))
		}
	}
	q.Keys(names)
}
