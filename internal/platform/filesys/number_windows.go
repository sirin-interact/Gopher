package filesys

import (
	"errors"
	"io/fs"
	"os"
	"syscall"
)

// Number returns what a file system calls a file or a folder for as long as that exists, whatever its name and its content, and 0 when there
// is none or the file system does not tell. A copy has another number.
func Number(name string) (uint64, error) {
	f, err := os.Open(name)
	if errors.Is(err, fs.ErrNotExist) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer f.Close()
	var about syscall.ByHandleFileInformation
	if syscall.GetFileInformationByHandle(syscall.Handle(f.Fd()), &about) != nil {
		return 0, nil
	}
	return uint64(about.FileIndexHigh)<<32 | uint64(about.FileIndexLow), nil
}
