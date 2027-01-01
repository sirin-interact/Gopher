package publish

import (
	"math/bits"
	"slices"
	"sort"
	"sync"
)

// watchers is the inverse of Viewer.seen. Store only nonempty words so a
// remote entity with one viewer costs one word even on a crowded server.
// Different send workers update the same entity. Readers run between
// publishes, when both the words and Publisher.viewers are stable.
type watchers struct {
	mu    sync.Mutex
	words []watchWord
}

type watchWord struct {
	index int
	bits  uint64
}

func (s *watchers) set(viewer int, on bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	word, mask := viewer/64, uint64(1)<<(viewer%64)
	i := sort.Search(len(s.words), func(i int) bool { return s.words[i].index >= word })
	if i == len(s.words) || s.words[i].index != word {
		if on {
			s.words = slices.Insert(s.words, i, watchWord{word, mask})
		}
		return
	}
	if on {
		s.words[i].bits |= mask
	} else if s.words[i].bits &^= mask; s.words[i].bits == 0 {
		s.words = slices.Delete(s.words, i, i+1)
	}
}

// each preserves the publisher's order, also after a removal moves the last
// viewer into a vacant position.
func (s *watchers) each(p *Publisher, f func(*Viewer)) {
	for _, w := range s.words {
		for word := w.bits; word != 0; word &= word - 1 {
			f(p.viewers[w.index*64+bits.TrailingZeros64(word)])
		}
	}
}

func (v *Viewer) eachSeen(f func(*tracked)) {
	for i, word := range v.seen {
		for ; word != 0; word &= word - 1 {
			f(v.level.bySlot[i*64+bits.TrailingZeros64(word)])
		}
	}
}

func (v *Viewer) reindex(index int) {
	if v.index == index {
		return
	}
	v.eachSeen(func(t *tracked) {
		t.watchers.set(v.index, false)
		t.watchers.set(index, true)
	})
	v.index = index
}
