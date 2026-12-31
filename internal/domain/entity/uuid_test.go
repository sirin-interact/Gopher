package entity

import (
	"slices"
	"testing"
)

func TestUUID(t *testing.T) {
	u := UUID{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0, 0xff, 0xff, 0xff, 0xfe, 0, 0, 0, 1}
	if got, want := u.String(), "12345678-9abc-def0-ffff-fffe00000001"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
	if got, want := u.Ints(), []int32{0x12345678, -0x65432110, -2, 1}; !slices.Equal(got, want) {
		t.Errorf("Ints() = %x, want %x", got, want)
	}
	if got, ok := ReadUUID(u.Ints()); !ok || got != u {
		t.Errorf("ReadUUID(Ints()) = %v, %v", got, ok)
	}
	for _, v := range []any{nil, "12345678-9abc-def0-ffff-fffe00000001", []int32{}, []int32{1, 2, 3}, []int32{1, 2, 3, 4, 5}, []int64{1, 2, 3, 4}} {
		if got, ok := ReadUUID(v); ok || got != (UUID{}) {
			t.Errorf("ReadUUID(%v) = %v, %v", v, got, ok)
		}
	}
}
