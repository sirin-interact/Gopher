//go:build unix

package filesys

import (
	"io/fs"
	"os"
	"syscall"
)

func handOver(name string, about fs.FileInfo) {
	s, ok := about.Sys().(*syscall.Stat_t)
	if !ok {
		return
	}
	if os.Chown(name, int(s.Uid), int(s.Gid)) != nil { // only root can give something away
		_ = os.Chown(name, -1, int(s.Gid))
	}
}
