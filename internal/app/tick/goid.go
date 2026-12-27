package tick

import (
	"runtime"
	"sync"
)

const goidPrefix = "goroutine "

var goidBuffers = sync.Pool{New: func() any { return new([48]byte) }}

func goid() uint64 {
	buf := goidBuffers.Get().(*[48]byte)
	defer goidBuffers.Put(buf)
	var id uint64
	for _, c := range buf[len(goidPrefix):runtime.Stack(buf[:], false)] {
		if c < '0' || c > '9' {
			break
		}
		id = id*10 + uint64(c-'0')
	}
	return id
}
