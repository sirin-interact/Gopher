package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"sync"
	"time"
)

const nameLifetime = 30 * 24 * time.Hour

// NameCache is usercache.json: who joined lately under which name.
type NameCache struct {
	name  string
	limit int
	now   func() time.Time

	file    sync.Mutex   // held while the file is written, which can take long
	mu      sync.RWMutex // guards entries, which only a holder of file replaces
	entries []cachedName // the latest first
}

type cachedName struct {
	id      [16]byte
	name    string
	expires time.Time
}

// OpenNames reads the cache. One that cannot be read is replaced by the next Add, and the error says why.
func OpenNames(name string, limit int) (*NameCache, error) {
	c := &NameCache{name: name, limit: limit, now: time.Now}
	content, err := readFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return c, nil
	}
	if err != nil {
		return c, err
	}
	var rows []struct{ Name, UUID, ExpiresOn string }
	if err := json.Unmarshal(content, &rows); err != nil {
		return c, fmt.Errorf("%s: %w", name, err)
	}
	for _, row := range rows {
		id, ok := ParseUUID(row.UUID)
		expires, err := time.Parse(dateFormat, row.ExpiresOn)
		if ok && err == nil && expires.After(c.now()) && len(c.entries) < limit {
			c.entries = append(c.entries, cachedName{id, row.Name, expires})
		}
	}
	return c, nil
}

// Add remembers the name of a player and writes the file.
func (c *NameCache) Add(id [16]byte, name string) error {
	c.file.Lock()
	defer c.file.Unlock()
	next := []cachedName{{id, name, c.now().Add(nameLifetime)}}
	for _, e := range c.entries {
		if e.id != id && !strings.EqualFold(e.name, name) && e.expires.After(c.now()) {
			next = append(next, e)
		}
	}
	next = next[:min(len(next), max(c.limit, 0))]
	c.mu.Lock()
	c.entries = next
	c.mu.Unlock()
	rows := make([]object, len(next))
	for i, e := range next {
		rows[i] = object{{"name", e.name}, {"uuid", FormatUUID(e.id)}, {"expiresOn", e.expires.Format(dateFormat)}}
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

// Find returns the player with a name, in any case.
func (c *NameCache) Find(name string) (id [16]byte, exact string, ok bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	for _, e := range c.entries {
		if strings.EqualFold(e.name, name) {
			return e.id, e.name, true
		}
	}
	return id, "", false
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
		names[e.id] = e.name
	}
	return names
}
