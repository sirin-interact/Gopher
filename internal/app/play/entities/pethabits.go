package entities

import (
	"github.com/sirin-interact/gopher/internal/domain/entity"
	"github.com/sirin-interact/gopher/internal/domain/geom"
)

func never(*thought) bool { return false }

// --- cats on blocks -----------------------------------------------------------------------------------------------------

// perching is what a cat remembers from tick to tick about the blocks that it sits on.
type perching struct{}

// begins reports whether a cat wants a seat now.
func (x *perching) begins(*thought) bool { return false }

// goesOn reports whether a cat that wanted a seat still does.
func (x *perching) goesOn(*thought) bool { return false }

// sits takes a cat to its seat, and reports whether it sits there now.
func (x *perching) sits(*thought) bool { return false }

// --- foxes by day -------------------------------------------------------------------------------------------------------

// foxDay is what a fox remembers from tick to tick about the sun and its sleep.
type foxDay struct{}

// seeksShade returns where a fox runs to that wants to be out of the sun now.
func (x *foxDay) seeksShade(*thought) (to geom.Vec3, pace float64, ok bool) { return to, 0, false }

// fallsAsleep reports whether a fox sleeps from now on.
func (x *foxDay) fallsAsleep(*thought) bool { return false }

// sleepsOn reports whether a fox that sleeps still does.
func (x *foxDay) sleepsOn(*thought) bool { return false }

// --- foxes and their prey -----------------------------------------------------------------------------------------------

// ambush is what a fox remembers from tick to tick about whom it jumps at.
type ambush struct{}

// foxFights reports whether a fox runs at its target and bites it, as others do.
func foxFights(*thought) bool { return true }

// foxStalks brings a fox to a prey that it wants to jump at.
func foxStalks(rank int8) goal {
	return goal{name: "fox_stalk_prey", rank: rank, uses: walks | looks, each: true, begin: never, stay: never}
}

// foxPounces makes a fox jump at its prey.
func foxPounces(rank int8) goal {
	return goal{name: "fox_pounce", rank: rank, uses: walks | looks | jumps, each: true, begin: never, stay: never}
}

// --- everybody ----------------------------------------------------------------------------------------------------------

// posture is what a being remembers from tick to tick about how it stands. It is empty again when somebody else puts it somewhere or turns it.
type posture struct{}

// ahead returns the yaw to which the head of a being turns when there is nothing to look at. went is how many blocks the being has got on over the
// ground since it was asked last.
func (x *posture) ahead(b *entity.Body, went float64) float32 { return b.Rot.Yaw }

// mostFall returns how many blocks a being jumps down on its way, at most.
func (t *thought) mostFall() int32 { return mostDrop }
