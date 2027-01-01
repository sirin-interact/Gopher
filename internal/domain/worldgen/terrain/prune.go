package terrain

// trees are the rules on one side of the preliminary surface, with all cut away that does not matter there, for each biome. Most of the rules
// of the game ask for a biome that is not there, so what is left is much smaller.
type trees struct {
	asks bool   // the biome matters
	of   []rule // of each biome, or only one if the biome does not matter
}

// grow makes the trees for the ground below and above the preliminary surface.
func (r *Rules) grow() {
	for side := range r.sides {
		t := &r.sides[side]
		sure := func(c condition) (holds, sure bool) {
			switch c.(type) {
			case aboveSurface:
				return side == 1, true
			case *inBiome:
				t.asks = true
			}
			return false, false
		}
		one := prune(r.first, sure)
		if t.of = []rule{one}; !t.asks {
			continue
		}
		t.of = make([]rule, len(r.biomes))
		for b := range t.of {
			t.of[b] = prune(one, func(c condition) (holds, sure bool) {
				if in, ok := c.(*inBiome); ok {
					return in.of[b], true
				}
				return false, false
			})
		}
	}
}

// prune returns a rule that gives the same answers where the sure conditions are as sure says, or nil if it never gives one.
func prune(r rule, sure func(condition) (holds, sure bool)) rule {
	switch r := r.(type) {
	case sequence:
		var l sequence
	parts:
		for _, one := range r {
			switch one := prune(one, sure).(type) {
			case nil:
				continue
			case sequence:
				l = append(l, one...)
			default:
				l = append(l, one)
			}
			if last := l[len(l)-1]; answers(last) { // nobody asks what comes after it
				break parts
			}
		}
		switch len(l) {
		case 0:
			return nil
		case 1:
			return l[0]
		}
		return l
	case *when:
		c, turned := r.c, false
		for n, ok := c.(*not); ok; n, ok = c.(*not) {
			c, turned = n.c, !turned
		}
		holds, known := sure(c)
		if known && holds == turned {
			return nil
		}
		then := prune(r.then, sure)
		if known || then == nil {
			return then
		}
		return &when{r.c, then}
	}
	return r
}

// answers reports whether a rule has an answer for every block.
func answers(r rule) bool {
	switch r.(type) {
	case block, *bands:
		return true
	}
	return false
}

// answer returns what the rules make of the block that the painter is at.
func (p *painter) answer() (uint16, bool) {
	t := &p.sides[0]
	if p.over(p.y, p.level) {
		t = &p.sides[1]
	}
	b := uint16(0)
	if t.asks {
		b = p.biome()
	}
	if r := t.of[b]; r != nil {
		return r.at(p)
	}
	return 0, false
}
