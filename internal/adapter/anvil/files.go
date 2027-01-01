package anvil

import (
	"errors"
	"io/fs"
	"slices"
	"sync"
)

const mostOpen = 384 // three for each region with players

var ErrClosed = errors.New("the chunk store is closed")

type regionKey struct {
	dir  string
	x, z int32
}

func (k regionKey) name() string { return (&region{dir: k.dir, x: k.x, z: k.z}).name() }

type files struct {
	disk    disk
	durable bool
	limit   int

	mu     sync.Mutex
	open   map[regionKey]*openFile
	clock  uint64
	closed bool
	failed error // of files closed meanwhile, for the next sync
}

// openFile has no region while the file does not exist, so that nobody looks for it again.
type openFile struct {
	*region
	users int
	last  uint64
}

// use returns a region file and a function to call afterwards, or nil when the file does not exist and create is false.
func (f *files) use(k regionKey, create bool) (*region, func(), error) {
	o, r, err := f.take(k, create)
	if err != nil {
		return nil, nil, err
	}
	if r == nil {
		f.done(o)
		return nil, nil, nil
	}
	return r, func() { f.done(o) }, nil
}

func (f *files) take(k regionKey, create bool) (*openFile, *region, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.closed {
		return nil, nil, ErrClosed
	}
	o := f.open[k]
	if o == nil || o.region == nil && create {
		r, err := openRegion(f.disk, k.dir, k.x, k.z, f.durable, create)
		if err != nil && (create || !errors.Is(err, fs.ErrNotExist)) {
			return nil, nil, err
		}
		if o == nil {
			o = &openFile{}
			f.open[k] = o
		}
		o.region = r
	}
	f.clock++
	o.users++
	o.last = f.clock
	return o, o.region, nil
}

func (f *files) done(o *openFile) {
	f.mu.Lock()
	o.users--
	var idle *openFile
	switch {
	case f.closed && o.users == 0:
		idle = o
	case !f.closed && len(f.open) > f.limit:
		var key regionKey
		for k, c := range f.open {
			if c.users == 0 && (idle == nil || c.last < idle.last) {
				key, idle = k, c
			}
		}
		delete(f.open, key)
	}
	f.mu.Unlock()
	if idle != nil && idle.region != nil {
		if err := idle.close(); err != nil {
			f.mu.Lock()
			f.failed = errors.Join(f.failed, err)
			f.mu.Unlock()
		}
	}
}

// drop closes a file that nobody uses and that nobody needs any more.
func (f *files) drop(k regionKey) {
	f.mu.Lock()
	o := f.open[k]
	delete(f.open, k)
	f.mu.Unlock()
	if o != nil && o.region != nil {
		_ = o.file.Close()
	}
}

// sync makes the files of the given directories survive a power loss. It closes them, so that the directories can be deleted.
func (f *files) sync(dirs ...string) error {
	f.mu.Lock()
	if f.closed {
		f.mu.Unlock()
		return ErrClosed
	}
	err := f.failed
	f.failed = nil
	var used, idle []*openFile
	for k, o := range f.open {
		if !slices.Contains(dirs, k.dir) {
			continue
		}
		if o.users == 0 {
			idle = append(idle, o)
			delete(f.open, k)
		} else if o.region != nil {
			o.users++
			used = append(used, o)
		}
	}
	f.mu.Unlock()
	for _, o := range used {
		err = errors.Join(err, o.sync())
		f.done(o)
	}
	return errors.Join(err, closeAll(idle))
}

// close ends all use. Files that are still read or written are closed right after that.
func (f *files) close() error {
	f.mu.Lock()
	var idle []*openFile
	for _, o := range f.open {
		if o.users == 0 {
			idle = append(idle, o)
		}
	}
	err := f.failed
	f.open, f.closed, f.failed = nil, true, nil
	f.mu.Unlock()
	return errors.Join(err, closeAll(idle))
}

func closeAll(files []*openFile) (err error) {
	for _, o := range files {
		if o.region != nil {
			err = errors.Join(err, o.close())
		}
	}
	return err
}
