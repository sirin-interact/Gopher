package cmds

import "unicode/utf16"

// javaHash is the hash of a text in Java.
func javaHash(s string) (h uint32) {
	for _, u := range utf16.Encode([]rune(s)) {
		h = 31*h + uint32(u)
	}
	return h
}

// bucket is where a hash map or a hash set of Java with so many entries keeps a text.
func bucket(s string, entries int) uint32 {
	buckets := 16
	for entries > buckets/4*3 {
		buckets *= 2
	}
	h := javaHash(s)
	return (h ^ h>>16) & uint32(buckets-1)
}

// golden spreads hashes over a table with open addressing.
const golden = 0x9E3779B9

// scattered returns the list in the order of such a table, in which the game keeps scores, objectives and teams. A taken place moves an
// entry on to the next free one.
func scattered[T any](list []T, name func(T) string) []T {
	places := 32
	for len(list) > places/4*3 {
		places *= 2
	}
	taken := make([]*T, places)
	for i := range list {
		h := javaHash(name(list[i])) * golden
		at := int(h^h>>16) & (places - 1)
		for taken[at] != nil {
			at = (at + 1) & (places - 1)
		}
		taken[at] = &list[i]
	}
	sorted := make([]T, 0, len(list))
	for _, x := range taken {
		if x != nil {
			sorted = append(sorted, *x)
		}
	}
	return sorted
}
