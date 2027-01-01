package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/netip"
	"os"
	"slices"
	"strconv"
	"sync"
	"time"
	"unicode/utf8"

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
	places  map[string]int // of the first entry with an id
	changes uint64         // that were not written at once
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
	places := make(map[string]int, len(entries))
	for i := range entries {
		if _, twice := places[entries[i].ID]; !twice {
			places[entries[i].ID] = i
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.changes != before {
		return false
	}
	l.entries, l.places = entries, places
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
	var created, expires string
	texts := [...]struct {
		name string
		to   *string
	}{{k.id(), &e.ID}, {"name", &e.Name}, {"source", &e.Source}, {"reason", &e.Reason}, {"created", &created}, {"expires", &expires}}
	known := texts[:2]
	if k == BannedPlayers || k == BannedIPs {
		known = texts[:]
	}
	for _, t := range known {
		if raw, ok := row[t.name]; ok {
			if err := readText(raw, t.to); err != nil {
				return e, fmt.Errorf("%s: %w", t.name, err)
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
	} else if a, err := netip.ParseAddr(e.ID); err == nil && k == BannedIPs {
		e.ID = port.AddressID(a)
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

// readText is json.Unmarshal for a string, which most often says what it means as it is.
func readText(raw json.RawMessage, to *string) error {
	if n := len(raw); n >= 2 && raw[0] == '"' && bytes.IndexByte(raw, '\\') < 0 && utf8.Valid(raw) {
		*to = string(raw[1 : n-1])
		return nil
	}
	return json.Unmarshal(raw, to)
}

func (l *List) expired(e *listEntry) bool { return !e.Expires.IsZero() && !e.Expires.After(l.now()) }

func (l *List) Get(id string) (port.Access, bool) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	i, ok := l.places[id]
	for ; ok && i < len(l.entries); i++ {
		if e := &l.entries[i]; e.ID == id && !l.expired(e) {
			return e.Access, true
		}
		if len(l.places) == len(l.entries) { // or the file has somebody twice
			break
		}
	}
	return port.Access{}, false
}

// Empty stops at the first entry that All would include.
func (l *List) Empty() bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	for i := range l.entries {
		if !l.expired(&l.entries[i]) {
			return false
		}
	}
	return true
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
	if l.run != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		i, ok := l.places[a.ID]
		if !ok {
			i = len(l.entries)
			l.entries, l.places[a.ID] = append(l.entries, listEntry{}), i
		}
		l.entries[i].Access = a
		l.changes++
		l.touch()
		return nil
	}
	return l.replace(func(entries []listEntry) []listEntry {
		i, ok := l.places[a.ID]
		if !ok {
			i = len(entries)
			entries = append(entries, listEntry{})
		}
		entries[i].Access = a
		return entries
	})
}

func (l *List) Remove(id string) error {
	if !l.has(id) {
		return nil
	}
	without := func(entries []listEntry) []listEntry {
		return slices.DeleteFunc(entries, func(e listEntry) bool { return e.ID == id })
	}
	if l.run != nil {
		l.mu.Lock()
		defer l.mu.Unlock()
		from, ok := l.places[id]
		if !ok {
			return nil // somebody else was faster
		}
		twins := len(l.places) != len(l.entries)
		l.entries = without(l.entries)
		delete(l.places, id)
		for i := from; i < len(l.entries); i++ {
			if at, ok := l.places[l.entries[i].ID]; !twins || ok && at > i {
				l.places[l.entries[i].ID] = i
			}
		}
		l.changes++
		l.touch()
		return nil
	}
	return l.replace(without)
}

func (l *List) has(id string) bool {
	l.mu.RLock()
	defer l.mu.RUnlock()
	_, ok := l.places[id]
	return ok
}

// replace writes what edit makes of a copy of the entries. They count once they are on the disk.
func (l *List) replace(edit func([]listEntry) []listEntry) error {
	l.file.Lock()
	defer l.file.Unlock()
	next := edit(slices.Clone(l.entries))
	if err := l.write(slices.Clone(next)); err != nil {
		return err
	}
	l.setIf(0, next)
	return nil
}

// write may change the entries.
func (l *List) write(entries []listEntry) error {
	entries = slices.DeleteFunc(entries, func(e listEntry) bool { return l.expired(&e) })
	content, err := l.kind.encode(entries)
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

// encode writes a file like json.MarshalIndent with two spaces, without writing it three times on the way.
func (k ListKind) encode(entries []listEntry) ([]byte, error) {
	if len(entries) == 0 {
		return []byte("[]"), nil
	}
	b := append(make([]byte, 0, 256*len(entries)), '[')
	for i := range entries {
		if i > 0 {
			b = append(b, ',')
		}
		var err error
		if b, err = k.append(append(b, "\n  {"...), &entries[i]); err != nil {
			return nil, err
		}
		b = append(b, "\n  }"...)
	}
	return append(b, "\n]"...), nil
}

func (k ListKind) append(b []byte, e *listEntry) ([]byte, error) {
	known := make([]string, 0, 8)
	key := func(name string) {
		if len(known) > 0 {
			b = append(b, ',')
		}
		known = append(known, name)
		b = append(appendText(append(b, "\n    "...), name), ": "...)
	}
	text := func(name, value string) {
		key(name)
		b = appendText(b, value)
	}
	text(k.id(), e.ID)
	if k != BannedIPs {
		text("name", e.Name)
	}
	switch k {
	case Ops:
		key("level")
		b = strconv.AppendInt(b, int64(e.Level), 10)
		key("bypassesPlayerLimit")
		b = strconv.AppendBool(b, e.Bypasses)
	case BannedPlayers, BannedIPs:
		expires := forever
		if !e.Expires.IsZero() {
			expires = e.Expires.Format(dateFormat)
		}
		text("created", e.Created.Format(dateFormat))
		text("source", e.Source)
		text("expires", expires)
		text("reason", e.Reason)
	}
	if len(e.fields) == 0 {
		return b, nil
	}
	var others []string
	for name := range e.fields {
		if !slices.Contains(known, name) {
			others = append(others, name)
		}
	}
	slices.Sort(others)
	for _, name := range others {
		key(name)
		value, err := json.Marshal(e.fields[name])
		if err != nil {
			return nil, err
		}
		out := bytes.NewBuffer(b)
		if err := json.Indent(out, value, "    ", "  "); err != nil {
			return nil, err
		}
		b = out.Bytes()
	}
	return b, nil
}

// appendText writes a string like json.Marshal.
func appendText(b []byte, s string) []byte {
	for i := range len(s) {
		if c := s[i]; c < ' ' || c >= utf8.RuneSelf || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			quoted, _ := json.Marshal(s) // which cannot fail for a string
			return append(b, quoted...)
		}
	}
	return append(append(append(b, '"'), s...), '"')
}
