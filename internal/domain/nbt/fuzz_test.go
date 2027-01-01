package nbt

import (
	"bytes"
	"testing"

	"github.com/sirin-interact/gopher/internal/platform/mem/memtest"
)

// FuzzNetwork reads what a client sends. It takes no more memory than its size allows, and is the same after it was sent back.
func FuzzNetwork(f *testing.F) {
	for _, v := range []any{sample(), "text", int8(1), NewList(Int, int32(1)), NewList(CompoundKind, NewCompound())} {
		f.Add(EncodeNetwork(nil, v))
	}
	f.Add(append([]byte{byte(ListKind), byte(CompoundKind), 0, 0, 0, 200}, make([]byte, 200)...))
	f.Add([]byte{byte(ListKind), byte(Byte), 0, 7, 0xFF, 0xFF})
	f.Add([]byte{byte(IntArray), 0x7F, 0xFF, 0xFF, 0xFF})
	f.Fuzz(func(t *testing.T, b []byte) {
		var v any
		var n int
		var err error
		if taken := memtest.Taken(func() { v, n, _, err = DecodeUntrusted(b, MaxSize) }); taken > 1<<16+200*uint64(len(b)) {
			t.Errorf("%d bytes for %d", taken, len(b))
		}
		whole, m, wholeErr := DecodeNetwork(b)
		if err != nil {
			return
		}
		sent := EncodeNetwork(nil, v)
		if wholeErr != nil || m != n || !bytes.Equal(EncodeNetwork(nil, whole), sent) {
			t.Fatalf("without a limit: %d bytes, not %d, %v", m, n, wholeErr)
		}
		again, m, err := DecodeNetwork(sent)
		if err != nil || m != len(sent) || !bytes.Equal(EncodeNetwork(nil, again), sent) {
			t.Fatalf("%x became %x, %v", b, sent, err)
		}
	})
}

// FuzzSkip passes over data without building anything, as whoever looks for a single entry does. Both ways end at the same place.
func FuzzSkip(f *testing.F) {
	f.Add(Encode(nil, "root", sample()))
	f.Add([]byte{byte(ListKind), 0, 0, byte(End), 0, 0, 0, 3})
	f.Fuzz(func(t *testing.T, b []byte) {
		read, passed := NewReader(b), NewReader(b)
		kind, _ := read.NextKey()
		passed.NextKey()
		read.Value(kind)
		raw := passed.Raw(kind)
		if read.Err() == nil && (passed.Err() != nil || passed.Pos() != read.Pos() || kind != End && len(raw.Data) == 0) {
			t.Errorf("read to %d, passed over to %d, %v", read.Pos(), passed.Pos(), passed.Err())
		}
		if passed.Err() == nil && read.Err() != nil && read.Err() != ErrString {
			t.Errorf("passed over, but not read: %v", read.Err())
		}
	})
}
