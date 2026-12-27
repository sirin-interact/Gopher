package shm

import (
	"errors"
	"fmt"
	"path/filepath"
	"unsafe"

	"golang.org/x/sys/windows"
)

func create(dir string, size int) (*Region, error) {
	name, err := filepath.Abs(filepath.Join(dir, "ring"))
	if err != nil {
		return nil, err
	}
	path, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}
	file, err := windows.CreateFile(path, windows.GENERIC_READ|windows.GENERIC_WRITE|windows.DELETE,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.CREATE_NEW,
		windows.FILE_ATTRIBUTE_TEMPORARY|windows.FILE_FLAG_DELETE_ON_CLOSE, 0)
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", name, err)
	}
	mapping, err := windows.CreateFileMapping(file, nil, windows.PAGE_READWRITE, uint32(uint64(size)>>32), uint32(size), nil)
	if err != nil {
		return nil, errors.Join(err, windows.CloseHandle(file))
	}
	addr, err := windows.MapViewOfFile(mapping, windows.FILE_MAP_READ|windows.FILE_MAP_WRITE, 0, 0, uintptr(size))
	if err != nil {
		return nil, errors.Join(err, windows.CloseHandle(mapping), windows.CloseHandle(file))
	}
	base := *(*unsafe.Pointer)(unsafe.Pointer(&addr))
	return &Region{
		mem:  unsafe.Slice((*byte)(base), size),
		name: name,
		free: func() error {
			return errors.Join(windows.UnmapViewOfFile(addr), windows.CloseHandle(mapping), windows.CloseHandle(file))
		},
	}, nil
}
