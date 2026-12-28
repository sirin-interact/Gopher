package client

// habits are what clients do differently from version to version.
type habits struct {
	listsMods                    bool  // names its mods in the configuration
	countsSwings                 bool  // tells every swing with its hand, also those of its own use of items, instead of clicks alone
	movesAfterwards              bool  // answers a teleport without the position, which follows as a movement
	sideFirst                    bool  // names the side of a sign before its lines
	hitsByInteracting            bool  // tells hits and uses of entities with the same packet
	abortDig, endDig, releaseUse int32 // numbers of the actions
}

func habitsOf(protocol int32) habits {
	const mc26_1, mc26_3, mc26_4 = 775, 777, 779
	h := habits{listsMods: protocol >= mc26_4, hitsByInteracting: protocol < mc26_1, abortDig: 2, endDig: 3, releaseUse: 6}
	if protocol < mc26_3 {
		h.countsSwings, h.movesAfterwards, h.sideFirst = true, true, true
		h.abortDig, h.endDig, h.releaseUse = 1, 2, 5
	}
	return h
}
