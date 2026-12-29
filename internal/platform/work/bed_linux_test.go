package work

import (
	"testing"

	"golang.org/x/sys/unix"
)

func TestBedsWorkWithoutDescriptorsToo(t *testing.T) {
	var limit unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	none := limit
	none.Cur = 0
	var beds [2]bed
	beds[0].prepare()
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &none); err != nil {
		t.Fatal(err)
	}
	beds[1].prepare()
	if err := unix.Setrlimit(unix.RLIMIT_NOFILE, &limit); err != nil {
		t.Fatal(err)
	}
	if beds[0].door < 0 || beds[1].door >= 0 {
		t.Fatalf("descriptors %d and %d, want one", beds[0].door, beds[1].door)
	}
	for i := range beds {
		b := &beds[i]
		defer b.close()
		slept := make(chan struct{})
		go func() {
			for range 1000 {
				b.sleep()
				slept <- struct{}{}
			}
		}()
		for range 1000 {
			b.wake()
			<-slept
		}
	}
}
