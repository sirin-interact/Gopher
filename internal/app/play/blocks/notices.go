package blocks

// What Notices tells of a state.
const (
	Answers byte = 1 << iota // to a change next to it
	Acts                     // it does something itself, or others hear it, when it comes or goes together with its physics
)

// Notices lists for each state what it has to do with changes. Where nobody around answers and neither the old block nor the new one acts, a change with physics is no more than one
// without, so plugins that change many blocks need not wait for each of them. It comes from what the blocks of this version do and not from a list of names.
func (b *Blocks) Notices() []byte {
	list := make([]byte, len(b.reactions))
	for i, r := range b.reactions {
		k := &b.kinds[b.table.Block(state(i))]
		if r&answers != 0 {
			list[i] |= Answers
		}
		if r&(settles|measured) != 0 || k.removed != nil || k.diagonal != nil || k.entity != nil || k.emptied != nil || k.switches || k.is(rail|door|trapdoor|gate|burnable) {
			list[i] |= Acts
		}
	}
	return list
}
