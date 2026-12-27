package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"sync"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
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

// List implements port.AccessList. Every change is on disk when the method returns.
type List struct {
	name string
	kind ListKind
	now  func() time.Time

	file    sync.Mutex   // held while the file is read or written, which can take long
	mu      sync.RWMutex // guards entries, which only a holder of file replaces
	entries []listEntry
}

// listEntry keeps the fields that port.Access has no place for, such as bypassesPlayerLimit.
type listEntry struct {
	port.Access
	fields map[string]json.RawMessage
}

var _ port.AccessList = (*List)(nil)

// OpenList reads a file. A missing one is an empty list, and one with a mistake is an error, so that no ban gets lost.
func OpenList(name string, kind ListKind) (*List, error) {
	l := &List{name: name, kind: kind, now: time.Now}
	return l, l.Reload()
}

// Reload reads the file again and keeps the list as it is when that fails.
func (l *List) Reload() error {
	l.file.Lock()
	defer l.file.Unlock()
	content, err := readFile(l.name)
	if errors.Is(err, fs.ErrNotExist) {
		l.set(nil)
		return nil
	}
	if err != nil {
		return err
	}
	var rows []map[string]json.RawMessage
	if len(bytes.TrimSpace(content)) > 0 {
		if err := json.Unmarshal(content, &rows); err != nil {
			return fmt.Errorf("%s: %w", l.name, err)
		}
	}
	entries := make([]listEntry, 0, len(rows))
	for i, row := range rows {
		e, err := l.kind.parse(row, l.now())
		if err != nil {
			return fmt.Errorf("%s, entry %d: %w", l.name, i+1, err)
		}
		entries = append(entries, e)
	}
	l.set(entries)
	return nil
}

func (l *List) set(entries []listEntry) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.entries = entries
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
	if e.ID == "" {
		return e, fmt.Errorf("%s is missing", k.id())
	}
	if id, ok := ParseUUID(e.ID); ok {
		e.ID = FormatUUID(id)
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
	l.file.Lock()
	defer l.file.Unlock()
	next := slices.Clone(l.entries)
	i := slices.IndexFunc(next, func(e listEntry) bool { return e.ID == a.ID })
	if i < 0 {
		i = len(next)
		next = append(next, listEntry{})
	}
	next[i].Access = a
	return l.write(next)
}

func (l *List) Remove(id string) error {
	l.file.Lock()
	defer l.file.Unlock()
	next := slices.DeleteFunc(slices.Clone(l.entries), func(e listEntry) bool { return e.ID == id })
	if len(next) == len(l.entries) {
		return nil
	}
	return l.write(next)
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
	if err := replaceFile(l.name, "", content); err != nil {
		return fmt.Errorf("%s: %w", l.name, err)
	}
	l.set(entries)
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
