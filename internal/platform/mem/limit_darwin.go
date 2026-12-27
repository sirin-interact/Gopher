package mem

import (
	"fmt"

	"golang.org/x/sys/unix"
)

func detect() (Limit, error) {
	total, err := unix.SysctlUint64("hw.memsize")
	if err != nil {
		return Limit{}, fmt.Errorf("mem: hw.memsize: %w", err)
	}
	return Limit{int64(total), physical}, nil
}
