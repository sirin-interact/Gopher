package blocks

import "math/bits"

// register finds numbers by place. Unlike a map it forgets everything at once and at no cost.
type register struct {
	entries []registered
	round   uint32 // entries of other rounds do not count
	len     int
}

type registered struct {
	at     pos
	round  uint32
	number int32
}

const fewestEntries = 1 << 6

func (r *register) entry(p pos) *registered {
	h := (uint64(uint32(p.X)) | uint64(uint32(p.Z))<<32 ^ uint64(uint32(p.Y))<<20) * 0x9E3779B97F4A7C15
	mask := uint64(len(r.entries) - 1)
	for i := h >> 32; ; i++ {
		if e := &r.entries[i&mask]; e.round != r.round || e.at == p {
			return e
		}
	}
}

// find returns the number of a place, or -1.
func (r *register) find(p pos) int32 {
	if r.len == 0 {
		return -1
	}
	if e := r.entry(p); e.round == r.round {
		return e.number
	}
	return -1
}

// add takes down the number of a place that has none yet. It is false when it has one already, which stays.
func (r *register) add(p pos, number int32) bool {
	if 2*r.len >= len(r.entries) {
		r.grow()
	}
	e := r.entry(p)
	if e.round == r.round {
		return false
	}
	*e = registered{p, r.round, number}
	r.len++
	return true
}

func (r *register) grow() {
	old := *r
	*r = register{entries: make([]registered, max(1<<bits.Len(uint(len(old.entries))), fewestEntries)), round: 1, len: old.len}
	for _, e := range old.entries {
		if e.round == old.round && old.len > 0 {
			*r.entry(e.at) = registered{e.at, 1, e.number}
		}
	}
}

func (r *register) clear() {
	r.len = 0
	if r.round++; r.round == 0 { // after so many rounds that old entries would count again
		clear(r.entries)
		r.round = 1
	}
}
