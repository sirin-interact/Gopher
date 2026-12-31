package entity

import (
	"encoding/binary"
	"encoding/hex"
)

// String returns the usual form with dashes.
func (u UUID) String() string {
	s := hex.EncodeToString(u[:])
	return s[:8] + "-" + s[8:12] + "-" + s[12:16] + "-" + s[16:20] + "-" + s[20:]
}

// Ints returns the form in which NBT holds an id.
func (u UUID) Ints() []int32 {
	ints := make([]int32, 4)
	for i := range ints {
		ints[i] = int32(binary.BigEndian.Uint32(u[4*i:]))
	}
	return ints
}

// ReadUUID reads what Ints returns.
func ReadUUID(v any) (u UUID, ok bool) {
	ints, ok := v.([]int32)
	if !ok || len(ints) != 4 {
		return u, false
	}
	for i, n := range ints {
		binary.BigEndian.PutUint32(u[4*i:], uint32(n))
	}
	return u, true
}
