package tick

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
)

const kinds = int(Custom) + 1

// outdated reports whether the world has moved on since the intent was made.
func (l *Level) outdated(in *Intent) bool {
	switch in.Kind {
	case SetBlock:
		now, ok := l.Blocks.Get(in.Pos)
		return !ok || now != in.Expect
	case MoveEntity, Damage, RemoveEntity:
		ent := l.Ents.ByID(in.Entity)
		return ent == nil || ent.Removed != entity.Alive
	}
	return false
}

func (e *Engine) commitOne(t *Tick, l *Level, in *Intent) {
	if int(in.Kind) >= kinds || e.rules[in.Kind].Commit == nil {
		if !e.unruled[in.Kind] {
			e.unruled[in.Kind] = true
			e.log.Errorf("Dropping intents of kind %d from %s, no rule says what they do", in.Kind, e.Where())
		}
		return
	}
	if !l.outdated(in) {
		e.rules[in.Kind].Commit(t, l, in)
	}
}

func applyBlock(_ *Tick, l *Level, in *Intent) bool {
	l.Blocks.Set(in.Pos, in.State)
	return true
}

// applyCustom runs Local functions on a worker, so those must not fire events.
func applyCustom(t *Tick, _ *Level, in *Intent) bool {
	do := in.Do
	in.Do = nil
	do(t)
	return true
}

// applyMove leaves moves between chunks to the commit phase, because they change the index of the store.
// Whoever changes Body after the compute phase has to change Next as well, or the move undoes it.
func applyMove(_ *Tick, l *Level, in *Intent) bool {
	ent := l.Ents.ByID(in.Entity)
	if ent.Body.Pos.Chunk() != ent.Next.Pos.Chunk() {
		return false
	}
	ent.Body = ent.Next
	return true
}

func commitMove(_ *Tick, l *Level, in *Intent) {
	ent := l.Ents.ByID(in.Entity)
	ent.Body = ent.Next
	l.Ents.Moved(ent)
}
