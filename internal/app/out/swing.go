package out

// ArmSwing moves an arm in a way and for a time of its own, which clients can show since 26.3. Older ones show the usual swing.
type ArmSwing struct {
	base
	ID    int32
	Off   bool
	Kind  uint8 // none, whack and stab
	Ticks int32
}
