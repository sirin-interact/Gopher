package store

import "sync"

// later writes a file after it has changed, once for all changes that came in the meantime.
type later struct {
	file   sync.Mutex // held while the file is read or written, which can take long
	run    func(func())
	failed func(error)
	save   func() error

	mu      sync.Mutex
	changed bool
	busy    bool // a call of work is on its way
}

func (l *later) touch() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.changed = true
	if !l.busy {
		l.busy = true
		l.run(l.work)
	}
}

func (l *later) work() {
	for more := true; more; {
		var err error
		l.file.Lock()
		more, err = l.flush()
		l.file.Unlock()
		if err != nil {
			l.failed(err)
		}
	}
}

// flush writes the changes that are not in the file yet and reports whether there were any. The caller holds file.
func (l *later) flush() (found bool, err error) {
	l.mu.Lock()
	found = l.changed
	l.changed, l.busy = false, found
	l.mu.Unlock()
	if found {
		err = l.save()
	}
	return found, err
}
