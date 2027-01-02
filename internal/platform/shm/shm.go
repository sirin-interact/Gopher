// Package shm creates memory that a child process can map.
package shm

import (
	"errors"
	"fmt"
	"os"
)

// Region is zeroed shared memory. Touching its bytes after Close kills the process.
type Region struct {
	mem    []byte
	name   string
	files  []*os.File
	claim  func(offset, size int) error // nil where memory cannot be reserved
	unlink func() error
	free   func() error
}

// Create makes a region of size bytes. dir is only used on systems that need a file.
func Create(dir string, size int) (*Region, error) {
	if size <= 0 {
		return nil, fmt.Errorf("shared memory: invalid size %d", size)
	}
	r, err := create(dir, size)
	if err != nil {
		return nil, fmt.Errorf("shared memory of %d bytes: %w", size, err)
	}
	return r, nil
}

// Reserve takes the memory for a part now, so that a lack of it is an error instead of a bus error later. The rest takes none until it is touched.
func (r *Region) Reserve(offset, size int) error {
	if r.claim == nil {
		return nil
	}
	if err := r.claim(offset, size); err != nil {
		return fmt.Errorf("reserve %d bytes of shared memory: %w", size, err)
	}
	return nil
}

func (r *Region) Bytes() []byte { return r.mem }

// Name is the path the child opens. It is valid when the child inherits Files as its first extra files.
func (r *Region) Name() string      { return r.name }
func (r *Region) Files() []*os.File { return r.files }

// Unlink removes the name. Call it once the child has mapped the region.
func (r *Region) Unlink() error {
	if r.unlink == nil {
		return nil
	}
	f := r.unlink
	r.unlink = nil
	return f()
}

// Close unmaps the region. Nobody may use its bytes any more.
func (r *Region) Close() error {
	if r.free == nil {
		return nil
	}
	f := r.free
	r.free, r.mem = nil, nil
	return errors.Join(r.Unlink(), f())
}
