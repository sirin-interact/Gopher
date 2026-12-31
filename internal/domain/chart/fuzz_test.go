package chart

import (
	"testing"

	"github.com/sirin-interact/gopher/internal/domain/nbt"
)

// FuzzRead reads maps whose files have anything next to the pixels.
func FuzzRead(f *testing.F) {
	f.Add(nbt.Format(saved().Put("colors", "")))
	f.Add(`{dimension:"a:b",xCenter:1,zCenter:2.5d,scale:-7,banners:[{pos:[I;1,2,3]},{pos:[1,2,3]}],frames:[1,2],"gopher:quest":{from:[I;1,2],goal:{pos:3}}}`)
	f.Fuzz(func(t *testing.T, text string) {
		v, _ := nbt.Parse(text)
		c, ok := v.(*nbt.Compound)
		if !ok {
			return
		}
		m, err := Read(1, c.Clone().Put("colors", make([]byte, Side*Side)))
		if err != nil {
			return
		}
		written := m.Save()
		again, err := Read(1, written.Clone())
		if err != nil {
			t.Fatalf("not readable any more: %v", err)
		}
		if a, b := nbt.Sorted(again.Save()), nbt.Sorted(written); a != b {
			t.Errorf("%s became %s", b, a)
		}
		m.DropBanners(func(b Banner) bool { return m.Marks(b.At) })
	})
}
