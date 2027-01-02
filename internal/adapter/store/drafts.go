package store

import (
	"errors"
	"fmt"
	"slices"
	"sync/atomic"

	"github.com/sirin-interact/gopher/internal/domain/key"
	"github.com/sirin-interact/gopher/internal/domain/nbt"
	"github.com/sirin-interact/gopher/internal/domain/world"
)

// drafts are the files of worlds that were just opened, in the order in which the disk has to get them. Whoever opens a world does not wait
// for them. Everybody who writes to a world writes its drafts first, chunks included, so none of its files is ever there without its seed.
type drafts struct {
	of    key.Key // the world that is being opened, whose files become drafts
	list  []draft
	count atomic.Int32 // of list, for those who do not hold the lock of the level
}

type draft struct {
	dim       key.Key
	path, old string
	content   []byte
}

func (d *drafts) set(list []draft) {
	d.list = list
	d.count.Store(int32(len(list)))
}

func (d *drafts) find(path string) *draft {
	if i := slices.IndexFunc(d.list, func(x draft) bool { return x.path == path }); i >= 0 {
		return &d.list[i]
	}
	return nil
}

func (d *drafts) forget(gone func(draft) bool) { d.set(slices.DeleteFunc(d.list, gone)) }

// replace is replaceFile without mu, so that others can read meanwhile. Who asks for this file gets what is on its way. The caller holds
// saving and mu.
func (l *Level) replace(path, old string, content []byte) error {
	l.onWay = &draft{path: path, content: content}
	l.mu.Unlock()
	defer func() {
		l.mu.Lock()
		l.onWay = nil
	}()
	return l.write(path, old, content)
}

// put replaces a file, or keeps its content while a world is being opened. The caller holds saving and mu.
func (l *Level) put(path, old string, content []byte) error {
	d := &l.drafts
	if d.of == "" {
		err := l.replace(path, old, content)
		if err == nil && len(d.list) > 0 {
			d.forget(func(x draft) bool { return x.path == path })
		}
		return err
	}
	if known := d.find(path); known != nil {
		known.content = content
		return nil
	}
	d.set(append(d.list, draft{d.of, path, old, content}))
	return nil
}

func (l *Level) putNBT(path, old string, root *nbt.Compound) error {
	content, err := PackNBT(root)
	if err != nil {
		return err
	}
	return l.put(path, old, content)
}

// readNBT also finds what is on its way to the disk, and drafts. The caller holds mu.
func (l *Level) readNBT(path, need string) (*nbt.Compound, error) {
	if d := l.onWay; d != nil && d.path == path {
		return parseNBT(d.content)
	}
	if d := l.drafts.find(path); d != nil {
		return parseNBT(d.content)
	}
	return readNBT(path, need)
}

// settle writes the drafts of a world. Those that cannot be written stay, and so do all after them. The caller holds saving and mu.
func (l *Level) settle(dim key.Key) error {
	for {
		i := slices.IndexFunc(l.drafts.list, func(x draft) bool { return x.dim == dim })
		if i < 0 {
			return nil
		}
		d := l.drafts.list[i]
		if err := l.replace(d.path, d.old, d.content); err != nil {
			return fmt.Errorf("new world %s: %w", dim, err)
		}
		l.drafts.set(slices.Delete(l.drafts.list, i, i+1))
	}
}

// settleAll lets others in between two worlds.
func (l *Level) settleAll() error {
	l.mu.Lock()
	var dims []key.Key
	for _, d := range l.drafts.list {
		if !slices.Contains(dims, d.dim) {
			dims = append(dims, d.dim)
		}
	}
	l.mu.Unlock()
	var errs []error
	for _, dim := range dims {
		errs = append(errs, l.Settle(dim))
	}
	return errors.Join(errs...)
}

// Settle returns when the disk has the files that make a folder a world. Any goroutine may call it before it writes to the folder.
func (l *Level) Settle(dim key.Key) error {
	if l.drafts.count.Load() == 0 {
		return nil
	}
	defer l.change()()
	return l.settle(dim)
}

func (l *Level) FinishWorld(d *world.Dimension) error { return l.Settle(d.Key) }
