package store

import (
	"encoding/binary"
	"encoding/hex"
)

// Ids have their bytes in the order in which they are written as text.

// ParseUUID reads the form with dashes.
func ParseUUID(s string) (id [16]byte, ok bool) {
	if len(s) != 36 || s[8] != '-' || s[13] != '-' || s[18] != '-' || s[23] != '-' {
		return id, false
	}
	_, err := hex.Decode(id[:], []byte(s[:8]+s[9:13]+s[14:18]+s[19:23]+s[24:]))
	return id, err == nil
}

// halves returns an id as the two numbers Java stores.
func halves(id [16]byte) (most, least int64) {
	return int64(binary.BigEndian.Uint64(id[:])), int64(binary.BigEndian.Uint64(id[8:]))
}

func whole(most, least int64) (id [16]byte) {
	binary.BigEndian.PutUint64(id[:], uint64(most))
	binary.BigEndian.PutUint64(id[8:], uint64(least))
	return id
}
