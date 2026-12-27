package offheap

import "math/bits"

// bitmap finds its lowest set bit quickly.
type bitmap struct {
	words []uint64
	low   int // all words before it are zero
}

func newBitmap(size int) bitmap { return bitmap{words: make([]uint64, (size+63)/64)} }

func (b *bitmap) first() int {
	for ; b.low < len(b.words); b.low++ {
		if w := b.words[b.low]; w != 0 {
			return b.low*64 + bits.TrailingZeros64(w)
		}
	}
	return -1
}

func (b *bitmap) set(i int) { b.setWord(i/64, 1<<(i%64)) }

func (b *bitmap) setWord(word int, mask uint64) {
	b.words[word] |= mask
	b.low = min(b.low, word)
}

func (b *bitmap) unset(i int) { b.words[i/64] &^= 1 << (i % 64) }
