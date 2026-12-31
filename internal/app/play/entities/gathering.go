package entities

const (
	bellPace  = 0.5
	bellNear  = 6  // blocks from its bell, counted along the axes, up to which a villager is there
	bellCrowd = 3  // blocks farther away at which one may rest after a while, as those who rest already stand in its way
	bellWait  = 20 // ticks between two looks for a way to a bell
	bellVain  = 2  // looks without a way after which it gives its bell up

	minglePace  = 0.4
	mingleEvery = 181 // ticks between two strolls at a bell, also for those who are still on their way there
	mingleLate  = 20  // ticks after which they wait for the next one
	mingleSide  = 7   // blocks
	mingleRise  = 3
)

// bellVisit is where a villager is at the bell.
type bellVisit struct {
	looks, mingles int32 // its age at the next look for a way, and at the next stroll
	vain           int8  // looks without a way in a row
}

// gathering lets villagers meet at their bell in the afternoon.
func gathering() villagerPart {
	return villagerPart{
		goals: []goal{villagerMeets(4), villagerMingles(5)}, renews: func(x, was *Villager) { x.meets = was.meets },
		turns: func(t *thought, x *Villager, _, to Duty) {
			if to == Meet {
				x.meets = bellVisit{looks: t.e.Age, mingles: t.e.Age}
			}
		},
	}
}

// meetsNow reports whether it is time for a villager to be at its bell.
func (t *thought) meetsNow(x *Villager) bool {
	return x.day.now == Meet && x.Mind.Bell.Dim == t.w.room.Dim.Key
}

// gathered reports whether a villager is close to its bell.
func (t *thought) gathered(x *Villager) bool {
	return steps(blockAt(t.b.Pos), x.Mind.Bell.Pos) <= bellNear
}

// villagerMeets lets a villager walk to its bell. It gives up one to which no way leads.
func villagerMeets(rank int8) goal {
	away := func(t *thought) bool { x := t.villager(); return t.meetsNow(x) && !t.gathered(x) }
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		if t.walking() || t.e.Vehicle != 0 || t.e.Age < x.meets.looks || !away(t) || !t.mayLook() {
			return false
		}
		found := t.nears(x.Mind.Bell.Pos, bellPace, bellNear-1) // one that stops short of the end of its way is still there
		if !t.looked {
			return false
		}
		x.meets.looks = t.e.Age + bellWait // also with a way, as others may refuse it
		if found {
			x.meets.vain = 0
			return true
		}
		if x.meets.vain++; x.meets.vain >= bellVain {
			x.meets.vain = 0
			t.plan(deed{do: losesClaim, n: float32(bellClaim)})
		}
		return false
	}, stay: func(t *thought) bool { return t.walking() && away(t) }, end: halts}
}

// villagerMingles lets those at a bell walk about there now and then.
func villagerMingles(rank int8) goal {
	return goal{rank: rank, uses: walks, begin: func(t *thought) bool {
		x := t.villager()
		late := t.e.Age - x.meets.mingles
		if !t.meetsNow(x) || late < 0 || !t.mayLook() {
			return false
		}
		if x.meets.mingles = t.e.Age + mingleEvery - late%mingleEvery; late%mingleEvery > mingleLate || !t.gathered(x) {
			return false
		}
		to, ok := t.place(mingleSide, mingleRise, nil)
		return ok && t.strolls(to, minglePace)
	}, stay: walking, end: halts}
}
