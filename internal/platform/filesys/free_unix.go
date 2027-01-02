//go:build unix

package filesys

import "golang.org/x/sys/unix"

// Free returns how many bytes this user can still write to the device of dir.
func Free(dir string) (int64, error) {
	var s unix.Statfs_t
	if err := unix.Statfs(dir, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil
}
