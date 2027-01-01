package block

import "testing"

func TestDigitsAreExact(t *testing.T) {
	for size := uint32(1); size <= mostValues; size++ {
		for stride := uint32(1); stride*size <= 1<<16; stride += 1 + stride/7 {
			f := newField(stride, size, nil)
			for n := uint32(0); n < 1<<16; n += 1 + n/997 {
				if got, want := f.digit(n), n/stride%size; got != want {
					t.Fatalf("%d / %d %% %d is %d, want %d", n, stride, size, got, want)
				}
			}
			for k := uint32(1); k*stride < 1<<16; k += 1 + k/499 { // where the digit changes
				if f.digit(k*stride) != k%size || f.digit(k*stride-1) != (k-1)%size {
					t.Fatalf("the digit of size %d changes too early or late at %d * %d", size, k, stride)
				}
			}
		}
	}
}
