package random

// Hidden is the hash of a name that is not known. Streams belong to names, and a generator needs no more of a name than its hash: the MD5 sum
// in two halves, and the hash code of Java for the oldest generator.
type Hidden struct {
	High, Low uint64
	Code      int32
}

// Place returns the stream that a place has in a world under the name, without allocating anything. oldest says that the world uses the
// oldest generator.
func (h Hidden) Place(seed int64, oldest bool, x, y, z int32) (p Place) {
	if oldest {
		var r Legacy
		r.seed(seed)
		r.seed(int64(h.Code) ^ r.Long())
		p.legacy.seed(BlockSeed(x, y, z) ^ r.Long())
		p.oldest = true
		return p
	}
	var r Xoroshiro
	r.SetSeed(seed)
	first, second := r.nextUint64(), r.nextUint64()
	r.seed(h.High^first, h.Low^second)
	first, second = r.nextUint64(), r.nextUint64()
	p.xoro.seed(uint64(BlockSeed(x, y, z))^first, second)
	return p
}
