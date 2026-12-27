package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

const nameLifetime = 30 * 24 * time.Hour

// NameCache is usercache.json: who joined lately under which name.
type NameCache struct {
	name  string
	limit int

	mu      sync.Mutex
	entries []cachedName // the latest first
	now     func() time.Time
}

type cachedName struct {
	id      [16]byte
	name    string
	expires time.Time
}

// OpenNames reads the cache. One that cannot be read is replaced by the next Add, and the error says why.
func OpenNames(name string, limit int) (*NameCache, error) {
	c := &NameCache{name: name, limit: limit, now: time.Now}
	content, err := os.ReadFile(name)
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
	c.mu.Lock()
	defer c.mu.Unlock()
	c.entries = slices.DeleteFunc(c.entries, func(e cachedName) bool {
		return e.id == id || strings.EqualFold(e.name, name) || !e.expires.After(c.now())
	})
	c.entries = slices.Insert(c.entries, 0, cachedName{id, name, c.now().Add(nameLifetime)})
	if len(c.entries) > c.limit {
		c.entries = c.entries[:c.limit]
	}
	rows := make([]object, len(c.entries))
	for i, e := range c.entries {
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
	c.mu.Lock()
	defer c.mu.Unlock()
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
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		names[e.id] = e.name
	}
	return names
}
