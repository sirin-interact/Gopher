package entity

import (
	"crypto/md5"
	"encoding/binary"
	"encoding/hex"
	"strings"
)

// ParseUUID reads an id with or without dashes.
func ParseUUID(s string) (u UUID, ok bool) {
	b, err := hex.DecodeString(strings.ReplaceAll(s, "-", ""))
	if err != nil || len(b) != len(u) {
		return u, false
	}
	return UUID(b), true
}

// NameUUID is the version 3 UUID that Java derives from a name without a namespace.
func NameUUID(name string) UUID {
	u := UUID(md5.Sum([]byte(name)))
	u[6], u[8] = u[6]&0x0F|0x30, u[8]&0x3F|0x80
	return u
}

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
