package client

// habits are what clients do differently from version to version.
type habits struct {
	listsMods        bool  // names its mods in the configuration
	countsSwings     bool  // tells every swing with its hand, also those of its own use of items, instead of clicks alone
	movesAfterwards  bool  // answers a teleport without the position, which follows as a movement
	sideFirst        bool  // names the side of a sign before its lines
	abortDig, endDig int32 // numbers of the actions
}

func habitsOf(protocol int32) habits {
	const mc26_3, mc26_4 = 777, 779
	h := habits{listsMods: protocol >= mc26_4, abortDig: 2, endDig: 3}
	if protocol < mc26_3 {
		h.countsSwings, h.movesAfterwards, h.sideFirst = true, true, true
		h.abortDig, h.endDig = 1, 2
	}
	return h
}
