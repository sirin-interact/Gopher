package registry

// Flags beyond those of the contract, in the same StateInfo.Flags word.
const (
	PassesSkyLight StateFlag = ShapesLight << (iota + 1)
	SolidRender
	IgnitedByLava
	Liquid
	SignalSource
	AnalogOutput
	LargeCollision
	FullCollision
	PathLand
	PathWater
	PathAir
	RespawnInside
	ContextOutline
	FluidTicksRandomly
)

// Values of StateInfo.Push, the same for every version.
const (
	PushPull uint8 = iota
	PushOnly
	PushBreaks
	PushBlocked
	PushIgnored
)

// BlockSound holds the sounds of a block. A missing sound is None.
type BlockSound struct {
	Volume, Pitch                 float32
	Break, Step, Place, Hit, Fall ID
}
