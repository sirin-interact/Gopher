package building

// A chunk keeps the starts of each kind of structure that reach into it in a hash table, and they are put down in the order of that table. Measured
// with src/measure/tem_port35.py of the oracle: 386 of 386 chunks with several portals, where the next best order, by place, is right for 237, and with
// mine_order2.py: 195 of 195 chunks in which mineshafts meet.

// Order brings the starts of each kind that reach into a chunk into the order in which they are put down. They have to come by x and then by z.
func Order(l []*Start) {
	for i := 0; i < len(l); i++ {
		n := 1
		for k := i + 1; k < len(l); k++ { // those of the same kind together, nothing else changes its place among them
			if l[k].ID == l[i].ID {
				s := l[k]
				copy(l[i+n+1:k+1], l[i+n:k])
				l[i+n] = s
				n++
			}
		}
		if n > 1 {
			keep(l[i : i+n])
		}
		i += n - 1
	}
}

// keep puts starts into a table with open places, which doubles when three quarters are full, and takes them out from its end. It is the one of
// fastutil, a public library, and the test compares both.
func keep(l []*Start) {
	var few [32]*Start
	table, none := few[:], (*Start)(nil)
	put := func(s *Start) {
		k := slot(s.X, s.Z, len(table))
		for table[k] != nil {
			k = (k + 1) & (len(table) - 1)
		}
		table[k] = s
	}
	held := 0
	for _, s := range l {
		if s.X == 0 && s.Z == 0 {
			none = s // it has a place of its own
		} else {
			put(s)
		}
		if held++; held > len(table)*3/4 {
			old := table
			table = make([]*Start, 2*len(old))
			for i := len(old) - 1; i >= 0; i-- {
				if old[i] != nil {
					put(old[i])
				}
			}
		}
	}
	n := 0
	if none != nil {
		l[0], n = none, 1
	}
	for i := len(table) - 1; i >= 0; i-- {
		if table[i] != nil {
			l[n] = table[i]
			n++
		}
	}
}

func slot(x, z int32, size int) int {
	h := (uint64(uint32(x)) | uint64(uint32(z))<<32) * 0x9E3779B97F4A7C15
	h ^= h >> 32
	h ^= h >> 16
	return int(h) & (size - 1)
}
