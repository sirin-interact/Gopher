package angle

import (
	"math"
	"testing"
)

func TestNextToTheRealOnes(t *testing.T) {
	for v := -20.0; v < 20; v += 0.00317 {
		if d := math.Abs(float64(Sin(v)) - math.Sin(v)); d > 5e-5 {
			t.Fatalf("the sine of %v is %v off", v, d)
		}
		if d := math.Abs(float64(Cos(v)) - math.Cos(v)); d > 5e-5 {
			t.Fatalf("the cosine of %v is %v off", v, d)
		}
	}
	if Sin(0) != 0 || Cos(0) != 1 || Sin(math.Pi/2) != 1 {
		t.Fatal("the corners are off")
	}
}
