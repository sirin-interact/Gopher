package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/platform/filesys"
)

const nameLifetime = 30 * 24 * time.Hour

// NameCache is usercache.json: who joined lately under which name.
type NameCache struct {
	name  string
	limit int
	now   func() time.Time
	later

	mu      sync.RWMutex // guards entries
	entries []cachedName // the latest first, never changed in place. Expired ones only count for Last
	index   atomic.Pointer[nameIndex]
	asked   atomic.Int32 // since there was no index for the entries
}

// askedOften is how many questions after a change make an index cheaper than going through all entries.
const askedOften = 32

// nameIndex finds entries without going through all of them.
type nameIndex struct {
	entries []cachedName
	byID    map[[16]byte]int32 // the first place
	byName  map[string]int32   // by folded name
	// The next places with the same id and the same name, or -1. Names are given away, and a file can have a player twice.
	nextID, nextName []int32
}

type cachedName struct {
	id      [16]byte
	name    string
	expires time.Time
}

type nameRow struct {
	Name      string `json:"name"`
	UUID      string `json:"uuid"`
	ExpiresOn string `json:"expiresOn"`
}

// OpenNames reads the cache. One that cannot be read is replaced by the next Add, and the error says why.
func OpenNames(name string, limit int) (*NameCache, error) {
	c := &NameCache{name: name, limit: limit, now: time.Now}
	content, err := filesys.Read(name)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	var rows []nameRow
	if err := json.Unmarshal(content, &rows); err != nil {
		return c, fmt.Errorf("%s: %w", name, err)
	}
	for _, row := range rows {
		id, ok := ParseUUID(row.UUID)
		expires, err := time.Parse(dateFormat, row.ExpiresOn)
		if ok && err == nil && len(c.entries) < limit {
			c.entries = append(c.entries, cachedName{id, row.Name, expires})
		}
	}
	return c, nil
}

// WriteLater works like that of List.
func (c *NameCache) WriteLater(run func(func()), failed func(error)) {
	c.run, c.failed, c.save = run, failed, c.write
}

// Add remembers the name of a player and writes the file.
func (c *NameCache) Add(id [16]byte, name string) error {
	if c.run != nil {
		c.remember(id, name)
		c.touch()
		return nil
	}
	c.file.Lock()
	defer c.file.Unlock()
	c.remember(id, name)
	return c.write()
}

func (c *NameCache) remember(id [16]byte, name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	next := append(make([]cachedName, 0, len(c.entries)+1), cachedName{id, name, c.now().Add(nameLifetime)})
	for _, e := range c.entries {
		if e.id != id {
			next = append(next, e)
		}
	}
	c.entries = next[:min(len(next), max(c.limit, 0))]
}

func (c *NameCache) write() error {
	c.mu.RLock()
	entries := c.entries
	c.mu.RUnlock()
	rows := make([]nameRow, len(entries))
	for i, e := range entries {
		rows[i] = nameRow{e.name, entity.UUID(e.id).String(), e.expires.Format(dateFormat)}
	}
	content, err := json.Marshal(rows)
	if err == nil {
		err = replaceFile(c.name, "", content)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", c.name, err)
	}
	return nil
}

// look returns the entries as they are now, and their index unless hardly anybody has asked yet.
func (c *NameCache) look() ([]cachedName, *nameIndex) {
	c.mu.RLock()
	entries := c.entries
	c.mu.RUnlock()
	if x := c.index.Load(); x != nil && len(x.entries) == len(entries) && (len(entries) == 0 || &x.entries[0] == &entries[0]) {
		return entries, x
	}
	if c.asked.Add(1) < askedOften {
		return entries, nil
	}
	n := len(entries)
	x := &nameIndex{entries: entries, byID: make(map[[16]byte]int32, n), byName: make(map[string]int32, n), nextID: make([]int32, n), nextName: make([]int32, n)}
	for i := int32(n) - 1; i >= 0; i-- {
		e, name := &entries[i], folded(entries[i].name)
		x.nextID[i], x.nextName[i] = -1, -1
		if next, ok := x.byID[e.id]; ok {
			x.nextID[i] = next
		}
		if next, ok := x.byName[name]; ok {
			x.nextName[i] = next
		}
		x.byID[e.id], x.byName[name] = i, i
	}
	c.index.Store(x)
	c.asked.Store(0)
	return entries, x
}

// folded returns the same for two names exactly if strings.EqualFold takes them for the same.
func folded(name string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case 'a' <= r && r <= 'z':
			return r - 'a' + 'A'
		case r < utf8.RuneSelf:
			return r
		}
		least := r
		for f := unicode.SimpleFold(r); f != r; f = unicode.SimpleFold(f) {
			least = min(least, f)
		}
		return least
	}, name)
}

// Find returns the player with a name, in any case.
func (c *NameCache) Find(name string) (id [16]byte, exact string, ok bool) {
	entries, x := c.look()
	if x == nil {
		for _, e := range entries {
			if strings.EqualFold(e.name, name) && e.expires.After(c.now()) {
				return e.id, e.name, true
			}
		}
		return id, "", false
	}
	i, ok := x.byName[folded(name)]
	for ok && i >= 0 {
		if e := &x.entries[i]; e.expires.After(c.now()) {
			return e.id, e.name, true
		}
		i = x.nextName[i]
	}
	return id, "", false
}

// Name returns the name of a player like All, without going through the names of everybody else.
func (c *NameCache) Name(id [16]byte) (name string, ok bool) {
	if c == nil {
		return "", false
	}
	entries, x := c.look()
	if x == nil {
		for _, e := range slices.Backward(entries) { // a file can have a player twice
			if e.id == id && e.expires.After(c.now()) {
				return e.name, true
			}
		}
		return "", false
	}
	i, known := x.byID[id]
	for known && i >= 0 {
		if e := &x.entries[i]; e.expires.After(c.now()) {
			name, ok = e.name, true // the last one counts
		}
		i = x.nextID[i]
	}
	return name, ok
}

// All returns the names by player. A nil cache is empty.
func (c *NameCache) All() map[[16]byte]string {
	names := map[[16]byte]string{}
	if c == nil {
		return names
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, e := range c.entries {
		if e.expires.After(c.now()) {
			names[e.id] = e.name
		}
	}
	return names
}

// Last returns the name under which a player came last, however long ago, or nothing when that is forgotten.
func (c *NameCache) Last(id [16]byte) string {
	if c == nil {
		return ""
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	if i := slices.IndexFunc(c.entries, func(e cachedName) bool { return e.id == id }); i >= 0 { // asked once by everybody who joins
		return c.entries[i].name
	}
	return ""
}
