package proc

import (
	"bytes"
	"fmt"
	"os"
	"strconv"
	"time"
)

// clockTick is the unit of times in /proc on every architecture that Go runs on.
const clockTick = 10 * time.Millisecond

// UsageOf asks the system about a process of the same user.
func UsageOf(pid int) (u Usage, err error) {
	stat, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return u, err
	}
	// The name is in brackets and may hold anything. Behind it the state is the first field, user and system time the 12th and 13th.
	fields := bytes.Fields(stat[bytes.LastIndexByte(stat, ')')+1:])
	if len(fields) < 13 {
		return u, fmt.Errorf("proc: %q makes no sense", stat)
	}
	for _, field := range fields[11:13] {
		n, err := strconv.ParseInt(string(field), 10, 64)
		if err != nil {
			return u, fmt.Errorf("proc: %w", err)
		}
		u.CPU += time.Duration(n) * clockTick
	}
	statm, err := os.ReadFile(fmt.Sprintf("/proc/%d/statm", pid))
	if err != nil {
		return u, err
	}
	var size, resident, shared int64
	if _, err := fmt.Sscan(string(statm), &size, &resident, &shared); err != nil {
		return u, fmt.Errorf("proc: %w", err)
	}
	u.Memory = (resident - shared) * int64(os.Getpagesize())
	return u, nil
}
