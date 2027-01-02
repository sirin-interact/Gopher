package native

import (
	"os"

	"golang.org/x/sys/unix"
)

// adjust changes the properties that are not as on Linux.
func adjust(l map[int]string) {
	l[propOS], l[propTmpdir] = "Mac OS X", os.TempDir()
	if v, err := unix.Sysctl("kern.osproductversion"); err == nil {
		l[propOSVersion] = v
	}
}
