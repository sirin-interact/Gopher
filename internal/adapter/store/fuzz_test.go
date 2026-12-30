package store

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/sirin-interact/gopher/internal/app/port"
)

// FuzzFiles opens lists and records of players that somebody has edited, changes them and reads them again.
func FuzzFiles(f *testing.F) {
	const id = "069a79f4-44e9-4726-a5be-fca90e38aaf5"
	for i, doc := range []string{
		`[{"uuid":"` + id + `","name":"Notch","level":4,"bypassesPlayerLimit":true}]`, `[{"uuid":"` + id + `","name":"Notch"}]`,
		`[{"uuid":"` + id + `","name":"Notch","created":"2026-01-02 03:04:05 +0000","source":"(Unknown)","expires":"forever","reason":"Banned."}]`,
		`[{"ip":"192.0.2.1","created":"2026-01-02 03:04:05 +0000","source":"(Unknown)","expires":"2027-01-02 03:04:05 +0000","reason":null}]`,
		`[{"name":"Notch","uuid":"` + id + `","expiresOn":"2027-01-02 03:04:05 +0000"}]`,
		`{"stats":{"minecraft:custom":{"minecraft:jump":5}},"DataVersion":5141}`, `{"minecraft:story/root":{"criteria":{"a":"2026-01-02 03:04:05 +0000"},"done":true},"DataVersion":5141}`,
	} {
		f.Add(uint8(i), []byte(doc))
	}
	kinds := []ListKind{Ops, Whitelist, BannedPlayers, BannedIPs}
	f.Fuzz(func(t *testing.T, kind uint8, doc []byte) {
		dir := t.TempDir()
		name := filepath.Join(dir, "a.json")
		if err := os.WriteFile(name, doc, 0o644); err != nil {
			t.Fatal(err)
		}
		if i := int(kind); i < len(kinds) {
			l, err := OpenList(name, kinds[i])
			if err != nil {
				return
			}
			before := l.All()
			who := port.Access{ID: "192.0.2.77", Name: "Alice", Level: 2}
			if kinds[i] != BannedIPs {
				who.ID = "00000000-0000-0000-0000-000000000007"
			}
			if err := l.Put(who); err != nil {
				t.Fatal(err)
			}
			again, err := OpenList(name, kinds[i])
			if err != nil {
				t.Fatalf("not readable any more: %v", err)
			}
			if _, there := again.Get(who.ID); !there {
				t.Error("what was added is gone")
			}
			for _, a := range before {
				if _, there := again.Get(a.ID); !there {
					t.Errorf("%+v is gone", a)
				}
			}
			return
		}
		if names, err := OpenNames(name, 10); err == nil {
			if err := names.Add([16]byte{1}, "Alice"); err != nil {
				t.Fatal(err)
			}
			if _, _, ok := names.Find("alice"); !ok {
				t.Error("a new name is not found")
			}
		}
		p := &Players{dir: filepath.Join(dir, "data"), stats: dir}
		_, _ = p.parseStats(t.Context(), [16]byte{1}, doc)
		_, _ = parseAdvancements(doc, 5141)
	})
}
