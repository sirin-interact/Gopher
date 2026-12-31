package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const (
	dateFormat = "2006-01-02 15:04:05 -0700"
	forever    = "forever"
)

// ListKind says which of vanilla's files a List is.
type ListKind uint8

const (
	Ops ListKind = iota
	Whitelist
	BannedPlayers
	BannedIPs
)

// List implements port.AccessList. Every change is on disk when the method returns, unless WriteLater was called.
type List struct {
	name string
	kind ListKind
	now  func() time.Time
	later

	mu      sync.RWMutex // guards what follows
	entries []listEntry
	changes uint64 // that were not written at once
}

// listEntry keeps the fields as they were read, because port.Access has no place for all of them.
type listEntry struct {
	port.Access
	fields map[string]json.RawMessage
}

var _ port.AccessList = (*List)(nil)

// OpenList reads a file. A missing one is an empty list, and one with a mistake is an error, so that no ban gets lost.
func OpenList(name string, kind ListKind) (*List, error) {
	l := &List{name: name, kind: kind, now: time.Now}
	_ = os.Remove(name + ".tmp") // of a process that was killed
	return l, l.Reload()
}

// Create makes the file when there is none, for programs that look for it.
func (l *List) Create() error {
	if filesys.Exists(l.name) {
		return nil
	}
	return l.write(nil)
}

// WriteLater makes changes count at once and leaves the file to run, which has to call its argument on another goroutine.
// What cannot be written goes to failed and is tried again with the next change and by Settle. Call it before the list is shared.
func (l *List) WriteLater(run func(func()), failed func(error)) {
	l.run, l.failed = run, failed
	l.save = func() error {
		l.mu.RLock()
		entries := slices.Clone(l.entries)
		l.mu.RUnlock()
		return l.write(entries)
	}
}

// Reload reads the file again and keeps the list as it is when that fails.
func (l *List) Reload() error {
	l.file.Lock()
	defer l.file.Unlock()
	for {
		before := l.count()
		if filesys.Locked(l.name) != nil {
			l.forget() // only the owner may change this file
		} else if _, err := l.flush(); err != nil {
			return err
		}
		entries, err := l.read()
		if err != nil {
			return err
		}
		if l.setIf(before, entries) {
			return nil
		}
	}
}

func (l *List) read() ([]listEntry, error) {
	content, err := filesys.Read(l.name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var rows []map[string]json.RawMessage
	if len(bytes.TrimSpace(content)) > 0 {
		if err := json.Unmarshal(content, &rows); err != nil {
			return nil, fmt.Errorf("%s: %w", l.name, err)
		}
	}
	entries := make([]listEntry, 0, len(rows))
	for i, row := range rows {
		e, err := l.kind.parse(row, l.now())
		if err != nil {
			return nil, fmt.Errorf("%s, entry %d: %w", l.name, i+1, err)
		}
		entries = append(entries, e)
	}
	return entries, nil
}

func (l *List) count() uint64 {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.changes
}

// setIf leaves the list alone when somebody has changed it since the given count.
func (l *List) setIf(before uint64, entries []listEntry) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.changes != before {
		return false
	}
	l.entries = entries
	return true
}

func (k ListKind) id() string {
	if k == BannedIPs {
		return "ip"
	}
	return "uuid"
}

func (k ListKind) parse(row map[string]json.RawMessage, now time.Time) (listEntry, error) {
	e := listEntry{fields: row}
	text := map[string]*string{k.id(): &e.ID, "name": &e.Name}
	var created, expires string
	if k == BannedPlayers || k == BannedIPs {
		text["source"], text["reason"], text["created"], text["expires"] = &e.Source, &e.Reason, &created, &expires
	}
	for name, to := range text {
		if raw, ok := row[name]; ok {
			if err := json.Unmarshal(raw, to); err != nil {
				return e, fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	if raw, ok := row["level"]; ok && k == Ops {
		if err := json.Unmarshal(raw, &e.Level); err != nil {
			return e, fmt.Errorf("level: %w", err)
		}
	}
	if raw, ok := row["bypassesPlayerLimit"]; ok && k == Ops {
		if err := json.Unmarshal(raw, &e.Bypasses); err != nil {
			return e, fmt.Errorf("bypassesPlayerLimit: %w", err)
		}
	}
	if e.ID == "" {
		return e, fmt.Errorf("%s is missing", k.id())
	}
	if id, ok := ParseUUID(e.ID); ok {
		e.ID = entity.UUID(id).String()
	}
	// Like in vanilla, a date that cannot be read means now for the start and never for the end.
	var err error
	if e.Created, err = time.Parse(dateFormat, created); err != nil {
		e.Created = now
	}
	if expires != forever {
		e.Expires, _ = time.Parse(dateFormat, expires)
	}
	return e, nil
}

func (l *List) expired(e *listEntry) bool { return !e.Expires.IsZero() && !e.Expires.After(l.now()) }

func (l *List) Get(id string) (port.Access, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for i := range l.entries {
		if e := &l.entries[i]; e.ID == id && !l.expired(e) {
			return e.Access, true
		}
	}
	return port.Access{}, false
}

func (l *List) All() []port.Access {
	l.mu.RLock()
	defer l.mu.RUnlock()
	out := make([]port.Access, 0, len(l.entries))
	for i := range l.entries {
		if e := &l.entries[i]; !l.expired(e) {
			out = append(out, e.Access)
		}
	}
	return out
}

func (l *List) Put(a port.Access) error {
	if a.ID == "" {
		return fmt.Errorf("%s: an entry without %s", l.name, l.kind.id())
	}
	return l.change(func(entries []listEntry) []listEntry {
		i := slices.IndexFunc(entries, func(e listEntry) bool { return e.ID == a.ID })
		if i < 0 {
			i = len(entries)
			entries = append(entries, listEntry{})
		}
		entries[i].Access = a
		return entries
	})
}

func (l *List) Remove(id string) error {
	l.mu.RLock()
	known := slices.ContainsFunc(l.entries, func(e listEntry) bool { return e.ID == id })
	l.mu.RUnlock()
	if !known {
		return nil
	}
	return l.change(func(entries []listEntry) []listEntry {
		return slices.DeleteFunc(entries, func(e listEntry) bool { return e.ID == id })
	})
}

// change lets edit work on a copy of the entries.
func (l *List) change(edit func([]listEntry) []listEntry) error {
	if l.run != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		l.entries = edit(slices.Clone(l.entries))
		l.changes++
		l.touch()
		return nil
	}
	l.file.Lock()
	defer l.file.Unlock()
	next := edit(slices.Clone(l.entries))
	if err := l.write(next); err != nil {
		return err
	}
	l.setIf(0, next)
	return nil
}

func (l *List) write(entries []listEntry) error {
	entries = slices.DeleteFunc(entries, func(e listEntry) bool { return l.expired(&e) })
	rows := make([]object, len(entries))
	for i := range entries {
		rows[i] = l.kind.format(&entries[i])
	}
	content, err := json.MarshalIndent(rows, "", "  ")
	if err != nil {
		return fmt.Errorf("%s: %w", l.name, err)
	}
	if err = filesys.Locked(l.name); err == nil {
		err = replaceFile(l.name, "", content)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", l.name, err)
	}
	return nil
}

// object is JSON with the order of its keys.
type object []field

type field struct {
	name  string
	value any
}

func (o object) MarshalJSON() ([]byte, error) {
	b := []byte{'{'}
	for i, f := range o {
		name, err := json.Marshal(f.name)
		if err != nil {
			return nil, err
		}
		value, err := json.Marshal(f.value)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			b = append(b, ',')
		}
		b = append(append(append(b, name...), ':'), value...)
	}
	return append(b, '}'), nil
}

func (k ListKind) format(e *listEntry) object {
	o := object{{k.id(), e.ID}}
	if k != BannedIPs {
		o = append(o, field{"name", e.Name})
	}
	switch k {
	case Ops:
		o = append(o, field{"level", e.Level})
		if _, ok := e.fields["bypassesPlayerLimit"]; !ok {
			o = append(o, field{"bypassesPlayerLimit", false})
		}
	case BannedPlayers, BannedIPs:
		expires := forever
		if !e.Expires.IsZero() {
			expires = e.Expires.Format(dateFormat)
		}
		o = append(o, field{"created", e.Created.Format(dateFormat)}, field{"source", e.Source}, field{"expires", expires}, field{"reason", e.Reason})
	}
	known := len(o)
	for name, raw := range e.fields {
		if !slices.ContainsFunc(o[:known], func(f field) bool { return f.name == name }) {
			o = append(o, field{name, raw})
		}
	}
	slices.SortFunc(o[known:], func(a, b field) int { return bytes.Compare([]byte(a.name), []byte(b.name)) })
	return o
}
