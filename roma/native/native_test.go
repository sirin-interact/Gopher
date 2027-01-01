package native

import (
	"os"
	"testing"
	"time"

	"github.com/sirin-interact/gopher/roma/vm"
)

// newVM makes a VM whose library has not run any code yet.
func newVM(t testing.TB) *vm.VM {
	home := os.Getenv("ROMA_JDK")
	if home == "" {
		t.Skip("ROMA_JDK names no Java runtime")
	}
	m, err := vm.New(vm.Options{Modules: home + "/lib/modules", JavaHome: home, MaxHeap: 256 << 20, Stdout: os.Stdout, Stderr: os.Stderr})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { m.Close() })
	Register(m)
	return m
}

// fails reports a pending exception.
func fails(t testing.TB, th *vm.Thread, what string) bool {
	t.Helper()
	e := th.Catch()
	if e == 0 {
		return false
	}
	text := th.VM.ClassOf(e).External()
	if s := th.VM.Ref(e, th.VM.Well.ThrowableMessage); s != 0 {
		text += ": " + th.VM.Text(s)
	}
	t.Errorf("%s throws %s", what, text)
	return true
}

func TestArithmetic(t *testing.T) {
	start := time.Now()
	m := newVM(t)
	t.Log("a VM after", time.Since(start))
	th := m.Main()
	for _, c := range []struct {
		class, name, desc string
		args              []uint64
		want              uint64
	}{
		{"java/lang/Math", "floorMod", "(II)I", []uint64{vm.Int(-7), 3}, 2},
		{"java/lang/Math", "abs", "(J)J", []uint64{vm.Long(-5), 0}, 5},
		{"java/lang/Integer", "bitCount", "(I)I", []uint64{0xff00ff}, 16},
		{"java/lang/Integer", "reverse", "(I)I", []uint64{1}, 1 << 31},
		{"java/lang/Long", "numberOfTrailingZeros", "(J)I", []uint64{1 << 40, 0}, 40},
		{"java/lang/Long", "compareUnsigned", "(JJ)I", []uint64{vm.Long(-1), 0, 1, 0}, 1},
		{"java/lang/StrictMath", "floorDiv", "(JJ)J", []uint64{vm.Long(-7), 0, 2, 0}, vm.Long(-4)},
	} {
		k := th.LoadClass(m.Boot, c.class)
		got := th.Call(k, c.name, c.desc, c.args...)
		if fails(t, th, c.class+"."+c.name) {
			continue
		}
		if c.desc[len(c.desc)-1] == 'I' {
			got = uint64(uint32(got))
		}
		if got != c.want {
			t.Errorf("%s.%s%v = %#x, want %#x", c.class, c.name, c.args, got, c.want)
		}
	}
}
