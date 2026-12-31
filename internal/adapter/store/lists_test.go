package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/internal/app/port"
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const someone = "11111111-2222-4333-8444-555555555555"

func date(tb testing.TB, s string) time.Time {
	tb.Helper()
	d, err := time.Parse(dateFormat, s)
	must(tb, err)
	return d
}

func TestListsLookLikeThoseOfVanilla(t *testing.T) {
	created := date(t, "2026-01-02 03:04:05 +0900")
	for name, c := range map[string]struct {
		kind  ListKind
		entry port.Access
		want  string
	}{
		"ops.json": {Ops, port.Access{ID: someone, Name: "Someone", Level: 4}, `[
  {
    "uuid": "11111111-2222-4333-8444-555555555555",
    "name": "Someone",
    "level": 4,
    "bypassesPlayerLimit": false
  }
]`},
		"whitelist.json": {Whitelist, port.Access{ID: someone, Name: "Someone"}, `[
  {
    "uuid": "11111111-2222-4333-8444-555555555555",
    "name": "Someone"
  }
]`},
		"banned-players.json": {BannedPlayers, port.Access{ID: someone, Name: "Someone", Source: "Server", Reason: "\"why\"", Created: created}, `[
  {
    "uuid": "11111111-2222-4333-8444-555555555555",
    "name": "Someone",
    "created": "2026-01-02 03:04:05 +0900",
    "source": "Server",
    "expires": "forever",
    "reason": "\"why\""
  }
]`},
		"banned-ips.json": {BannedIPs, port.Access{ID: "1.2.3.4", Source: "Server", Reason: "bot", Created: created, Expires: created.AddDate(90, 0, 0)}, `[
  {
    "ip": "1.2.3.4",
    "created": "2026-01-02 03:04:05 +0900",
    "source": "Server",
    "expires": "2116-01-02 03:04:05 +0900",
    "reason": "bot"
  }
]`},
	} {
		file := filepath.Join(t.TempDir(), name)
		l, err := OpenList(file, c.kind)
		must(t, err)
		must(t, l.Put(c.entry))
		if got, _ := os.ReadFile(file); string(got) != c.want {
			t.Errorf("%s is\n%s", name, got)
		}
		l, err = OpenList(file, c.kind)
		must(t, err)
		got, ok := l.Get(c.entry.ID)
		if !ok || !got.Created.Equal(c.entry.Created) && !c.entry.Created.IsZero() || !got.Expires.Equal(c.entry.Expires) || got.Name != c.entry.Name || got.Level != c.entry.Level || got.Reason != c.entry.Reason {
			t.Errorf("%s: read as %+v, %v", name, got, ok)
		}
		must(t, l.Remove(c.entry.ID))
		must(t, l.Remove("unknown"))
		if got, _ := os.ReadFile(file); string(got) != "[]" || len(l.All()) != 0 {
			t.Errorf("%s after removing the entry: %s", name, got)
		}
		if err := l.Put(port.Access{}); err == nil {
			t.Errorf("%s: an entry without an id was accepted", name)
		}
	}
}

func TestListsKeepWhatTheyDoNotKnow(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ops.json")
	must(t, os.WriteFile(file, []byte(`[{"uuid":"AAAAAAAA-2222-4333-8444-555555555555","name":"A","level":2,"bypassesPlayerLimit":true,"note":{"x":1}}]`), 0o644))
	l, err := OpenList(file, Ops)
	must(t, err)
	a, ok := l.Get("aaaaaaaa-2222-4333-8444-555555555555")
	if !ok || a.Level != 2 {
		t.Fatalf("entry is %+v, %v", a, ok)
	}
	a.Level = 3
	must(t, l.Put(a))
	const want = `[
  {
    "uuid": "aaaaaaaa-2222-4333-8444-555555555555",
    "name": "A",
    "level": 3,
    "bypassesPlayerLimit": true,
    "note": {
      "x": 1
    }
  }
]`
	if got, _ := os.ReadFile(file); string(got) != want {
		t.Errorf("file is\n%s", got)
	}
}

// TestNobodyWaitsForTheDisk because the lists are asked on the tick goroutine.
func TestNobodyWaitsForTheDisk(t *testing.T) {
	l, err := OpenList(filepath.Join(t.TempDir(), "ops.json"), Ops)
	must(t, err)
	must(t, l.Put(port.Access{ID: someone}))
	names, err := OpenNames(filepath.Join(t.TempDir(), "usercache.json"), 2)
	must(t, err)
	must(t, names.Add([16]byte{1}, "Someone"))
	l.file.Lock()
	defer l.file.Unlock()
	names.file.Lock()
	defer names.file.Unlock()
	found := make(chan bool, 1)
	go func() {
		_, op := l.Get(someone)
		_, _, known := names.Find("someone")
		found <- op && known
	}()
	select {
	case ok := <-found:
		if !ok {
			t.Error("the entry is missing")
		}
	case <-time.After(10 * time.Second):
		t.Fatal("reading waits for a write")
	}
}

func TestListsBehindALink(t *testing.T) {
	dir := t.TempDir()
	shared, link := filepath.Join(dir, "shared.json"), filepath.Join(dir, "ops.json")
	must(t, os.WriteFile(shared, []byte("[]"), 0o644))
	if err := os.Symlink("shared.json", link); err != nil {
		t.Skip(err)
	}
	l, err := OpenList(link, Ops)
	must(t, err)
	must(t, l.Put(port.Access{ID: someone}))
	if l, err = OpenList(shared, Ops); err != nil || len(l.All()) != 1 {
		t.Errorf("the file behind the link has %v, %v", l.All(), err)
	}
}

func TestBansEnd(t *testing.T) {
	l, err := OpenList(filepath.Join(t.TempDir(), "banned-ips.json"), BannedIPs)
	must(t, err)
	now := date(t, "2026-01-02 03:04:05 +0000")
	l.now = func() time.Time { return now }
	must(t, l.Put(port.Access{ID: "1.1.1.1", Expires: now.Add(time.Hour)}))
	must(t, l.Put(port.Access{ID: "2.2.2.2"}))
	now = now.Add(2 * time.Hour)
	if _, ok := l.Get("1.1.1.1"); ok || len(l.All()) != 1 {
		t.Errorf("bans are %+v", l.All())
	}
	must(t, l.Put(port.Access{ID: "3.3.3.3"}))
	must(t, l.Reload())
	if len(l.entries) != 2 {
		t.Errorf("the file has %d entries", len(l.entries))
	}
}

func TestListsWithMistakesAreRefused(t *testing.T) {
	file := filepath.Join(t.TempDir(), "whitelist.json")
	l, err := OpenList(file, Whitelist)
	must(t, err)
	must(t, l.Put(port.Access{ID: someone, Name: "Someone"}))
	for _, text := range []string{`[{"uuid":"a"`, `[{"name":"a"}]`, `[{"uuid":1}]`, `{}`} {
		must(t, os.WriteFile(file, []byte(text), 0o644))
		if err := l.Reload(); err == nil {
			t.Errorf("%s was accepted", text)
		}
		if _, ok := l.Get(someone); !ok {
			t.Errorf("%s emptied the list", text)
		}
	}
	must(t, os.WriteFile(file, []byte(" \n"), 0o644))
	must(t, l.Reload())
	must(t, os.Remove(file))
	must(t, l.Reload())
	if len(l.All()) != 0 {
		t.Error("an empty file is not an empty list")
	}
}

func TestNameCache(t *testing.T) {
	file := filepath.Join(t.TempDir(), "usercache.json")
	must(t, os.WriteFile(file, []byte(`[{"name":"New","uuid":"11111111-2222-4333-8444-555555555555","expiresOn":"2126-01-02 03:04:05 +0900"},{"name":"Old","uuid":"21111111-2222-4333-8444-555555555555","expiresOn":"2020-01-02 03:04:05 +0900"},{"name":"Bad","uuid":"x"}]`), 0o644))
	c, err := OpenNames(file, 3)
	must(t, err)
	now := date(t, "2126-01-01 00:00:00 +0000")
	c.now = func() time.Time { return now }
	if len(c.All()) != 1 {
		t.Errorf("names are %v", c.All())
	}
	expired, _ := ParseUUID("21111111-2222-4333-8444-555555555555")
	if _, _, ok := c.Find("Old"); ok || c.Last(expired) != "Old" || c.Last([16]byte{9}) != "" {
		t.Errorf("found %v, last names are %q and %q", ok, c.Last(expired), c.Last([16]byte{9}))
	}
	for i, name := range []string{"A", "B", "C", "a"} {
		must(t, c.Add([16]byte{byte(i)}, name))
	}
	if id, name, ok := c.Find("A"); id != [16]byte{3} || name != "a" || !ok {
		t.Errorf("A is %x %s, %v", id, name, ok)
	}
	if _, _, ok := c.Find("New"); ok {
		t.Error("more names than the limit")
	}
	const want = `[{"name":"a","uuid":"03000000-0000-0000-0000-000000000000","expiresOn":"2126-01-31 00:00:00 +0000"},{"name":"C",`
	if got, _ := os.ReadFile(file); len(got) < len(want) || string(got[:len(want)]) != want {
		t.Errorf("file is %s", got)
	}
	again, err := OpenNames(file, 3)
	if err != nil || len(again.All()) != 3 {
		t.Errorf("names are %v, %v", again.All(), err)
	}
	must(t, os.WriteFile(file, []byte("{"), 0o644))
	if c, err := OpenNames(file, 3); err == nil || c == nil || c.Add([16]byte{1}, "X") != nil {
		t.Errorf("a damaged cache: %v, %v", c, err)
	}
}

func TestNamesThatOthersTook(t *testing.T) {
	c, err := OpenNames(filepath.Join(t.TempDir(), "usercache.json"), 10)
	must(t, err)
	must(t, c.Add([16]byte{1}, "Zed"))
	must(t, c.Add([16]byte{2}, "zed"))
	if id, _, _ := c.Find("Zed"); id != [16]byte{2} || c.Last([16]byte{1}) != "Zed" {
		t.Errorf("Zed is %x now, and the first one was %q", id, c.Last([16]byte{1}))
	}
	must(t, c.Add([16]byte{1}, "Yan"))
	if got := c.Last([16]byte{1}); got != "Yan" || len(c.All()) != 2 {
		t.Errorf("the last name is %q, all are %v", got, c.All())
	}
}

func TestUUIDs(t *testing.T) {
	id, ok := ParseUUID("00112233-4455-6677-8899-aAbBcCdDeEfF")
	if !ok || id != [16]byte{0, 0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88, 0x99, 0xAA, 0xBB, 0xCC, 0xDD, 0xEE, 0xFF} {
		t.Errorf("id is %x, %v", id, ok)
	}
	if got := entity.UUID(id).String(); got != "00112233-4455-6677-8899-aabbccddeeff" {
		t.Errorf("text is %s", got)
	}
	if back, ok := entity.ReadUUID(entity.UUID(id).Ints()); !ok || back != id {
		t.Error("words do not give the id back")
	}
	for _, s := range []string{"", "00112233445566778899aabbccddeeff", "00112233-4455-6677-8899-aabbccddeefg", "00112233-4455-6677-88990aabbccddeeff"} {
		if _, ok := ParseUUID(s); ok {
			t.Errorf("%q was accepted", s)
		}
	}
}

// Owners make lists read-only, so that no plugin changes who is an operator.
func TestReadOnlyListsStayAsTheyAre(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ops.json")
	must(t, os.WriteFile(file, []byte("[]"), 0o444))
	t.Cleanup(func() { _ = os.Chmod(file, 0o644) })
	l, err := OpenList(file, Ops)
	must(t, err)
	if err := l.Put(port.Access{ID: someone}); err == nil && os.Getuid() != 0 {
		t.Error("no error for a file that cannot be written")
	}
	if got, err := os.ReadFile(file); err != nil || string(got) != "[]" && os.Getuid() != 0 {
		t.Errorf("the file has %s, %v", got, err)
	}
}
