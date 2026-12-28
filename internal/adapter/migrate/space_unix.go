//go:build linux || darwin

package migrate

import "golang.org/x/sys/unix"

// freeSpace returns how many bytes this user can still write to the device of dir.
func freeSpace(dir string) (int64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}
