package store

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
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

func TestOperatorsKeepTheirPlace(t *testing.T) {
	file := filepath.Join(t.TempDir(), "ops.json")
	l, err := OpenList(file, Ops)
	must(t, err)
	for _, bypasses := range []bool{true, false, true} { // the first time there is no entry to change
		must(t, l.Put(port.Access{ID: someone, Level: 4, Bypasses: bypasses}))
		l, err = OpenList(file, Ops)
		must(t, err)
		if a, _ := l.Get(someone); a.Bypasses != bypasses {
			t.Errorf("after the next start an operator gets into a full server: %t, want %t", a.Bypasses, bypasses)
		}
	}
}

// TestAddressesInEverySpelling reads bans as Java servers, owners and this server have written them.
func TestAddressesInEverySpelling(t *testing.T) {
	file := filepath.Join(t.TempDir(), "banned-ips.json")
	must(t, os.WriteFile(file, []byte(`[{"ip":"2001:db8:0:0:0:0:0:1"},{"ip":"2001:DB8::2"},{"ip":"192.0.2.1"},{"ip":"nowhere"}]`), 0o644))
	l, err := OpenList(file, BannedIPs)
	must(t, err)
	for _, id := range []string{"2001:db8:0:0:0:0:0:1", "2001:db8:0:0:0:0:0:2", "192.0.2.1", "nowhere"} {
		if _, ok := l.Get(id); !ok {
			t.Errorf("%s is not banned", id)
		}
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

func TestEmptySeesOnlyCurrentEntries(t *testing.T) {
	l, err := OpenList(filepath.Join(t.TempDir(), "banned-ips.json"), BannedIPs)
	must(t, err)
	now := date(t, "2026-01-02 03:04:05 +0000")
	l.now = func() time.Time { return now }
	check := func(want bool) {
		t.Helper()
		if got := l.Empty(); got != want || got != (len(l.All()) == 0) {
			t.Fatalf("Empty = %t for %v, want %t", got, l.All(), want)
		}
	}
	check(true)
	must(t, l.Put(port.Access{ID: "1.1.1.1", Expires: now.Add(time.Hour)}))
	must(t, l.Put(port.Access{ID: "2.2.2.2", Expires: now.Add(2 * time.Hour)}))
	check(false)
	now = now.Add(time.Hour)
	check(false)
	now = now.Add(time.Hour)
	check(true)
	must(t, l.Put(port.Access{ID: "3.3.3.3"}))
	check(false)
	must(t, l.Remove("3.3.3.3"))
	check(true)
}

func BenchmarkAnyOperator(b *testing.B) {
	l := &List{kind: Ops, entries: make([]listEntry, 128)}
	b.Run("All", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if len(l.All()) == 0 {
				b.Fatal("empty")
			}
		}
	})
	b.Run("Empty", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if l.Empty() {
				b.Fatal("empty")
			}
		}
	})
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

// format is what encode has to agree with.
func (k ListKind) format(e *listEntry) object {
	o := object{{k.id(), e.ID}}
	if k != BannedIPs {
		o = append(o, field{"name", e.Name})
	}
	switch k {
	case Ops:
		o = append(o, field{"level", e.Level}, field{"bypassesPlayerLimit", e.Bypasses})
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

// odd returns a text that JSON has to treat with care now and then.
func odd(r *rand.Rand) string {
	parts := []string{"Steve", " ", "\"", "\\", "<b>", "&", "\n", "\x00", "\u2028", "\u00e9", "\uac00", "\U0001f600", "\xff", "/", "'", "\x7f"}
	var b strings.Builder
	for range r.IntN(5) {
		b.WriteString(parts[r.IntN(len(parts))])
	}
	return b.String()
}

func TestListsAreWrittenLikeMarshalIndent(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	raws := []string{`1`, `null`, `"<a>\u00e9"`, `{}`, `[]`, `{"a":{"b":[1,2,{"c":"&"}]},"d":[]}`, `[ 1 , [ ] ]`, `true`}
	for range 3000 {
		kind := ListKind(r.IntN(4))
		entries := make([]listEntry, r.IntN(4))
		for i := range entries {
			e := &entries[i]
			e.ID, e.Name, e.Source, e.Reason, e.Level = "x"+odd(r), odd(r), odd(r), odd(r), r.IntN(9)-4
			e.Bypasses = r.IntN(2) == 0
			e.Created = time.Unix(r.Int64N(1<<32), 0).In(time.FixedZone("", r.IntN(25)*1800-36000))
			if r.IntN(2) == 0 {
				e.Expires = time.Unix(r.Int64N(1<<32), 0)
			}
			if r.IntN(2) == 0 {
				e.fields = map[string]json.RawMessage{}
				for _, name := range []string{"uuid", "ip", "name", "level", "bypassesPlayerLimit", "note", "<odd>", "reason", "zz"} {
					if r.IntN(3) == 0 {
						e.fields[name] = json.RawMessage(raws[r.IntN(len(raws))])
					}
				}
			}
		}
		rows := make([]object, len(entries))
		for i := range entries {
			rows[i] = kind.format(&entries[i])
		}
		want, err := json.MarshalIndent(rows, "", "  ")
		must(t, err)
		if got, err := kind.encode(entries); err != nil || !bytes.Equal(got, want) {
			t.Fatalf("got %v\n%s\nwant\n%s", err, got, want)
		}
	}
}

func TestTextsAreReadLikeUnmarshal(t *testing.T) {
	for _, raw := range []string{`"Steve"`, `""`, `"a\"b"`, `"\u00e9"`, `"\ud83d\ude00"`, "\"\xff\"", "\"\uac00\"", `null`, `1`, `{}`, `"a\\"`} {
		want, got := "before", "before"
		failure := json.Unmarshal([]byte(raw), &want)
		if err := readText([]byte(raw), &got); got != want || (err == nil) != (failure == nil) {
			t.Errorf("%s is read as %q, %v, want %q, %v", raw, got, err, want, failure)
		}
	}
}

// TestListsFindWhatIsInThem compares a list with a plain copy of it, also when the file has somebody twice or a ban is over.
func TestListsFindWhatIsInThem(t *testing.T) {
	for _, later := range []bool{false, true} {
		r := rand.New(rand.NewPCG(3, 4))
		l, err := OpenList(filepath.Join(t.TempDir(), "banned-players.json"), BannedPlayers)
		must(t, err)
		id := func() string { return entity.UUID{byte(r.IntN(30))}.String() }
		var plain []port.Access
		for range 25 { // some of them twice
			plain = append(plain, port.Access{ID: id(), Name: fmt.Sprint(r.IntN(1000)), Created: time.Unix(1, 0)})
		}
		entries := make([]listEntry, len(plain))
		for i := range plain {
			entries[i].Access = plain[i]
		}
		must(t, l.write(entries))
		must(t, l.Reload())
		if later {
			l.WriteLater(func(work func()) { go work() }, func(err error) { t.Error(err) })
		}
		over := func(a port.Access) bool { return !a.Expires.IsZero() && a.Expires.Before(time.Now()) }
		for step := range 400 {
			switch who := id(); r.IntN(3) {
			case 0:
				a := port.Access{ID: who, Name: fmt.Sprint(step), Created: time.Unix(1, 0)}
				if r.IntN(3) == 0 && later { // what is written at once comes back without those
					a.Expires = time.Unix(int64(1+r.IntN(2)*(1<<33)), 0)
				}
				must(t, l.Put(a))
				if i := slices.IndexFunc(plain, func(o port.Access) bool { return o.ID == who }); i >= 0 {
					plain[i] = a
				} else {
					plain = append(plain, a)
				}
			case 1:
				must(t, l.Remove(who))
				plain = slices.DeleteFunc(plain, func(o port.Access) bool { return o.ID == who })
			}
			for n := range 32 {
				who := entity.UUID{byte(n)}.String()
				var want string
				i := slices.IndexFunc(plain, func(o port.Access) bool { return o.ID == who && !over(o) })
				if i >= 0 {
					want = plain[i].Name
				}
				if got, ok := l.Get(who); got.Name != want || ok != (i >= 0) {
					t.Fatalf("later %t, step %d: %s is %q, %t, want %q", later, step, who, got.Name, ok, want)
				}
			}
			if all := l.All(); !slices.EqualFunc(all, slices.DeleteFunc(slices.Clone(plain), over), func(a, b port.Access) bool { return a.ID == b.ID && a.Name == b.Name }) {
				t.Fatalf("later %t, step %d: the list has other entries or another order", later, step)
			}
		}
		must(t, l.Settle())
	}
}

func TestNamesAreFoundLikeInALoop(t *testing.T) {
	r := rand.New(rand.NewPCG(5, 6))
	now := time.Now()
	names := []string{"Steve", "STEVE", "alex", "Alex", "\u00c9ric", "\u00e9ric", "\u212aim", "kim", "KIM", "stra\u00dfe", "STRASSE", "\u017fam", "Sam", ".bedrock one"}
	c := &NameCache{name: filepath.Join(t.TempDir(), "usercache.json"), limit: 40, now: func() time.Time { return now }}
	c.WriteLater(func(func()) {}, func(error) {})
	for range 30 { // as from a file, with somebody twice and names that are too old
		c.entries = append(c.entries, cachedName{[16]byte{byte(r.IntN(20))}, names[r.IntN(len(names))], now.Add(time.Duration(r.IntN(3)-1) * time.Hour)})
	}
	indexed := 0
	for step := range 600 {
		if r.IntN(3) == 0 {
			must(t, c.Add([16]byte{byte(r.IntN(60))}, names[r.IntN(len(names))]))
		}
		if r.IntN(20) == 0 {
			now = now.Add(10 * 24 * time.Hour)
		}
		for _, name := range append(names, "nobody", "") {
			var want cachedName
			i := slices.IndexFunc(c.entries, func(e cachedName) bool { return strings.EqualFold(e.name, name) && e.expires.After(now) })
			if i >= 0 {
				want = c.entries[i]
			}
			if id, exact, ok := c.Find(name); id != want.id || exact != want.name || ok != (i >= 0) {
				t.Fatalf("step %d: %q is %v %q, %t, want %v %q", step, name, id, exact, ok, want.id, want.name)
			}
		}
		if c.index.Load() != nil {
			indexed++
		}
		all := c.All()
		for n := range 61 {
			want, known := all[[16]byte{byte(n)}]
			if got, ok := c.Name([16]byte{byte(n)}); got != want || ok != known {
				t.Fatalf("step %d: the name of %d is %q, %t, want %q, %t", step, n, got, ok, want, known)
			}
		}
	}
	if indexed < 100 {
		t.Errorf("there was an index in %d steps only", indexed)
	}
	for range 20000 {
		a, b := odd(r), odd(r)
		if r.IntN(2) == 0 {
			a, b = names[r.IntN(len(names))], names[r.IntN(len(names))]
		}
		if (folded(a) == folded(b)) != strings.EqualFold(a, b) {
			t.Fatalf("%q and %q are folded to %q and %q", a, b, folded(a), folded(b))
		}
	}
}
