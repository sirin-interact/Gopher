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

// BlockSound holds the sounds of a block. A missing sound is None.
type BlockSound struct {
	Volume, Pitch                 float32
	Break, Step, Place, Hit, Fall ID
}
