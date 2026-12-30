package proc

import (
	"errors"
	"os"
	"runtime/debug"
	"testing"
	"time"
)

func TestUsageOfThisProcess(t *testing.T) {
	debug.FreeOSMemory() // or the block takes the place of one that was there
	before, err := UsageOf(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	const mib, busy = 1 << 20, 20 * time.Millisecond
	block := make([]byte, 64*mib)
	after := before
	for start := time.Now(); after.CPU-before.CPU < busy && time.Since(start) < time.Minute; { // others may need the processor as well
		for i := 0; i < len(block); i += 512 {
			block[i]++
		}
		if after, err = UsageOf(os.Getpid()); err != nil {
			t.Fatal(err)
		}
	}
	if spent := after.CPU - before.CPU; spent < busy || spent > time.Hour {
		t.Errorf("%v of processor time in a minute", spent)
	}
	if grown := after.Memory - before.Memory; grown < 32*mib || grown > 1024*mib {
		t.Errorf("%d bytes more, from %d to %d", grown, before.Memory, after.Memory)
	}
	block[0]++
}

func TestUsageOfAChild(t *testing.T) {
	p, err := Start(self("sleeper"))
	if err != nil {
		t.Fatal(err)
	}
	defer wait(t, p)
	defer p.Kill()
	if u, err := p.Usage(); errors.Is(err, errors.ErrUnsupported) {
		t.Skip("this system does not tell")
	} else if err != nil || u.Memory <= 0 || u.CPU < 0 {
		t.Errorf("%+v, %v", u, err)
	}
	if _, err := UsageOf(1 << 30); err == nil {
		t.Error("a process that does not exist uses something")
	}
}
