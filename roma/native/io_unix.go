//go:build unix

package native

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/roma/vm"
)

// Bits of File that the library asks for.
const (
	fileExists    = 1
	fileRegular   = 2
	fileDirectory = 4
)

func registerIO(m *vm.VM) {
	registerNIO(m)
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	for n, f := range map[string]vm.Native{
		"java/io/Console.ttyStatus()I":            null,
		"jdk/internal/io/JdkConsoleImpl.echo(Z)Z": null,
		"java/io/FileDescriptor.getHandle(I)J":    func(*vm.Thread, vm.Args) uint64 { return vm.Long(-1) },
		"java/io/FileDescriptor.getAppend(I)Z": func(_ *vm.Thread, a vm.Args) uint64 {
			f, err := unix.FcntlInt(uintptr(a.Int(0)), unix.F_GETFL, 0)
			return vm.Bool(err == nil && f&unix.O_APPEND != 0)
		},
		"java/io/FileDescriptor.close0()V": func(t *vm.Thread, a vm.Args) uint64 {
			o := t.VM.ClassOf(a.Ref(0)).FindField("fd", "I").Offset
			fd := t.VM.Int(a.Ref(0), o)
			t.VM.SetInt(a.Ref(0), o, -1)
			return closeFD(t, int(fd))
		},
		"java/io/FileCleanable.cleanupClose0(IJ)V": func(t *vm.Thread, a vm.Args) uint64 { return closeFD(t, int(a.Int(0))) },
		"java/io/FileDescriptor.sync0()V": func(t *vm.Thread, a vm.Args) uint64 {
			fd := int(t.VM.Int(a.Ref(0), t.VM.ClassOf(a.Ref(0)).FindField("fd", "I").Offset))
			var err error
			t.Block(func() { err = unix.Fsync(fd) })
			if err != nil {
				t.Throw("java/io/SyncFailedException", "sync failed")
			}
			return 0
		},

		"java/io/FileInputStream.open0(Ljava/lang/String;)V": func(t *vm.Thread, a vm.Args) uint64 { return openFile(t, a, unix.O_RDONLY) },
		"java/io/FileInputStream.read0()I":                   readByte,
		"java/io/FileInputStream.readBytes([BII)I":           readBytes,
		"java/io/FileInputStream.length0()J":                 fileLength,
		"java/io/FileInputStream.position0()J":               func(t *vm.Thread, a vm.Args) uint64 { return seek(t, a, 0, io.SeekCurrent) },
		"java/io/FileInputStream.skip0(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			at := seek(t, a, 0, io.SeekCurrent)
			if t.Exception() != 0 {
				return 0
			}
			return seek(t, a, a.Long(1), io.SeekCurrent) - at
		},
		"java/io/FileInputStream.available0()I": func(t *vm.Thread, a vm.Args) uint64 {
			fd := fdOf(t, a.Ref(0))
			var s unix.Stat_t
			if err := unix.Fstat(fd, &s); err != nil {
				return failed(t, err)
			}
			if s.Mode&unix.S_IFMT == unix.S_IFREG {
				at, err := unix.Seek(fd, 0, io.SeekCurrent)
				if err != nil {
					return failed(t, err)
				}
				return vm.Int(int32(min(max(0, s.Size-at), 1<<31-1)))
			}
			n, err := unix.IoctlGetInt(fd, fionread)
			if err != nil {
				return 0
			}
			return vm.Int(int32(n))
		},
		"java/io/FileInputStream.isRegularFile0(Ljava/io/FileDescriptor;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			var s unix.Stat_t
			fd := t.VM.Int(a.Ref(1), t.VM.ClassOf(a.Ref(1)).FindField("fd", "I").Offset)
			return vm.Bool(unix.Fstat(int(fd), &s) == nil && s.Mode&unix.S_IFMT == unix.S_IFREG)
		},

		"java/io/FileOutputStream.open0(Ljava/lang/String;Z)V": func(t *vm.Thread, a vm.Args) uint64 {
			flags := unix.O_WRONLY | unix.O_CREAT
			if a.Bool(2) {
				flags |= unix.O_APPEND
			} else {
				flags |= unix.O_TRUNC
			}
			return openFile(t, a, flags)
		},
		"java/io/FileOutputStream.write(IZ)V":         func(t *vm.Thread, a vm.Args) uint64 { return writeAll(t, a.Ref(0), []byte{byte(a.Int(1))}) },
		"java/io/FileOutputStream.writeBytes([BIIZ)V": writeBytes,

		"java/io/RandomAccessFile.open0(Ljava/lang/String;I)V": func(t *vm.Thread, a vm.Args) uint64 {
			flags := unix.O_RDONLY
			if mode := a.Int(2); mode&2 != 0 {
				flags = unix.O_RDWR | unix.O_CREAT
				if mode&4 != 0 {
					flags |= unix.O_SYNC
				} else if mode&8 != 0 {
					flags |= unix.O_DSYNC
				}
			}
			return openFile(t, a, flags)
		},
		"java/io/RandomAccessFile.read0()I":           readByte,
		"java/io/RandomAccessFile.readBytes0([BII)I":  readBytes,
		"java/io/RandomAccessFile.write0(I)V":         func(t *vm.Thread, a vm.Args) uint64 { return writeAll(t, a.Ref(0), []byte{byte(a.Int(1))}) },
		"java/io/RandomAccessFile.writeBytes0([BII)V": writeBytes,
		"java/io/RandomAccessFile.getFilePointer()J":  func(t *vm.Thread, a vm.Args) uint64 { return seek(t, a, 0, io.SeekCurrent) },
		"java/io/RandomAccessFile.seek0(J)V":          func(t *vm.Thread, a vm.Args) uint64 { return seek(t, a, a.Long(1), io.SeekStart) },
		"java/io/RandomAccessFile.length0()J":         fileLength,
		"java/io/RandomAccessFile.setLength0(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			fd, n := fdOf(t, a.Ref(0)), a.Long(1)
			at, err := unix.Seek(fd, 0, io.SeekCurrent)
			if err == nil {
				if err = unix.Ftruncate(fd, n); err == nil && at > n {
					_, err = unix.Seek(fd, 0, io.SeekEnd)
				}
			}
			if err != nil {
				return failed(t, err)
			}
			return 0
		},

		"java/io/UnixFileSystem.canonicalize0(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			p := canonical(t.VM.Text(a.Ref(1)))
			return uint64(t.NewString(p))
		},
		"java/io/UnixFileSystem.getBooleanAttributes0(Ljava/io/File;)I": func(t *vm.Thread, a vm.Args) uint64 {
			var s unix.Stat_t
			if unix.Stat(pathOf(t, a.Ref(1)), &s) != nil {
				return 0
			}
			switch s.Mode & unix.S_IFMT {
			case unix.S_IFREG:
				return fileExists | fileRegular
			case unix.S_IFDIR:
				return fileExists | fileDirectory
			}
			return fileExists
		},
		"java/io/UnixFileSystem.checkAccess0(Ljava/io/File;I)Z": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Bool(unix.Access(pathOf(t, a.Ref(1)), uint32(a.Int(2))) == nil) // the library uses the bits of the system
		},
		"java/io/UnixFileSystem.getLastModifiedTime0(Ljava/io/File;)J": func(t *vm.Thread, a vm.Args) uint64 {
			s, err := os.Stat(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			return vm.Long(s.ModTime().UnixMilli())
		},
		"java/io/UnixFileSystem.getLength0(Ljava/io/File;)J": func(t *vm.Thread, a vm.Args) uint64 {
			s, err := os.Stat(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			return vm.Long(s.Size())
		},
		"java/io/UnixFileSystem.createFileExclusively0(Ljava/lang/String;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			fd, err := unix.Open(t.VM.Text(a.Ref(1)), unix.O_RDWR|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o666)
			if errors.Is(err, unix.EEXIST) {
				return 0
			}
			if err != nil {
				return failed(t, err)
			}
			unix.Close(fd)
			return 1
		},
		"java/io/UnixFileSystem.delete0(Ljava/io/File;)Z":          func(t *vm.Thread, a vm.Args) uint64 { return vm.Bool(os.Remove(pathOf(t, a.Ref(1))) == nil) },
		"java/io/UnixFileSystem.createDirectory0(Ljava/io/File;)Z": func(t *vm.Thread, a vm.Args) uint64 { return vm.Bool(unix.Mkdir(pathOf(t, a.Ref(1)), 0o777) == nil) },
		"java/io/UnixFileSystem.rename0(Ljava/io/File;Ljava/io/File;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Bool(unix.Rename(pathOf(t, a.Ref(1)), pathOf(t, a.Ref(2))) == nil)
		},
		"java/io/UnixFileSystem.list0(Ljava/io/File;)[Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			f, err := os.Open(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			defer f.Close()
			var l []string
			t.Block(func() { l, err = f.Readdirnames(-1) })
			if err != nil {
				return 0
			}
			return uint64(newStrings(t, l))
		},
		"java/io/UnixFileSystem.setLastModifiedTime0(Ljava/io/File;J)Z": func(t *vm.Thread, a vm.Args) uint64 {
			p := pathOf(t, a.Ref(1))
			var s unix.Stat_t
			if unix.Stat(p, &s) != nil {
				return 0
			}
			n := a.Long(2)
			return vm.Bool(unix.UtimesNanoAt(unix.AT_FDCWD, p, []unix.Timespec{s.Atim, unix.NsecToTimespec(n * 1e6)}, 0) == nil)
		},
		"java/io/UnixFileSystem.setReadOnly0(Ljava/io/File;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			p := pathOf(t, a.Ref(1))
			s, err := os.Stat(p)
			return vm.Bool(err == nil && os.Chmod(p, s.Mode().Perm()&^0o222) == nil)
		},
		"java/io/UnixFileSystem.setPermission0(Ljava/io/File;IZZ)Z": func(t *vm.Thread, a vm.Args) uint64 {
			p, bits := pathOf(t, a.Ref(1)), os.FileMode(a.Int(2))
			s, err := os.Stat(p)
			if err != nil {
				return 0
			}
			mask := bits << 6
			if !a.Bool(4) { // for everybody
				mask |= bits<<3 | bits
			}
			mode := s.Mode().Perm() &^ mask
			if a.Bool(3) {
				mode |= mask
			}
			return vm.Bool(os.Chmod(p, mode) == nil)
		},
		"java/io/UnixFileSystem.getSpace0(Ljava/io/File;I)J": func(t *vm.Thread, a vm.Args) uint64 {
			var s unix.Statfs_t
			if unix.Statfs(pathOf(t, a.Ref(1)), &s) != nil {
				return 0
			}
			n := []uint64{uint64(s.Blocks), uint64(s.Bfree), uint64(s.Bavail)}[a.Int(2)]
			return n * uint64(s.Bsize)
		},
		"java/io/UnixFileSystem.getNameMax0(Ljava/lang/String;)J": func(*vm.Thread, vm.Args) uint64 { return 255 },
	} {
		m.Register(n, f)
	}
}

// failed throws an IOException for an error of the system.
func failed(t *vm.Thread, err error) uint64 {
	t.Throw("java/io/IOException", reason(err))
	return 0
}

// reason words an error as the C library does, which Java programs show and compare.
func reason(err error) string {
	var n unix.Errno
	if errors.As(err, &n) {
		s := n.Error()
		if s != "" && s[0] >= 'a' && s[0] <= 'z' {
			s = string(s[0]-32) + s[1:]
		}
		return s
	}
	return err.Error()
}

func closeFD(t *vm.Thread, fd int) uint64 {
	if fd < 0 || fd < 3 && t.VM.Options.Inside {
		return 0
	}
	if fd <= 2 { // nobody else may get these numbers
		null, err := unix.Open("/dev/null", unix.O_WRONLY|unix.O_CLOEXEC, 0)
		if err == nil {
			unix.Dup2(null, fd)
			unix.Close(null)
		}
		return 0
	}
	var err error
	t.Block(func() { err = closeFile(t, fd) })
	if err != nil && !errors.Is(err, unix.EINTR) {
		return failed(t, err)
	}
	return 0
}

// fdOf reads the descriptor of a stream or a RandomAccessFile.
func fdOf(t *vm.Thread, r vm.Ref) int {
	m := t.VM
	d := m.Ref(r, m.ClassOf(r).FindField("fd", "Ljava/io/FileDescriptor;").Offset)
	if d == 0 {
		return -1
	}
	return int(m.Int(d, m.ClassOf(d).FindField("fd", "I").Offset))
}

func pathOf(t *vm.Thread, file vm.Ref) string {
	m := t.VM
	s := m.Ref(file, m.ClassOf(file).FindField("path", "Ljava/lang/String;").Offset)
	if s == 0 {
		return ""
	}
	return m.Text(s)
}

// openFile opens the path in slot 1 for the stream in slot 0.
func openFile(t *vm.Thread, a vm.Args, flags int) uint64 {
	if a.Ref(1) == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	p := t.VM.Text(a.Ref(1))
	var fd int
	var err error
	t.Block(func() {
		for {
			if fd, err = unix.Open(p, flags|unix.O_CLOEXEC, 0o666); err != unix.EINTR {
				break
			}
		}
		if err == nil {
			var s unix.Stat_t
			if unix.Fstat(fd, &s) == nil && s.Mode&unix.S_IFMT == unix.S_IFDIR {
				unix.Close(fd)
				err = unix.EISDIR
			}
		}
	})
	if err != nil {
		t.Throw("java/io/FileNotFoundException", p+" ("+reason(err)+")")
		return 0
	}
	opened(t, fd)
	m := t.VM
	d := m.Ref(a.Ref(0), m.ClassOf(a.Ref(0)).FindField("fd", "Ljava/io/FileDescriptor;").Offset)
	m.SetInt(d, m.ClassOf(d).FindField("fd", "I").Offset, int32(fd))
	if f := m.ClassOf(d).FindField("append", "Z"); f != nil {
		m.SetByte(d, f.Offset, int8(vm.Bool(flags&unix.O_APPEND != 0)))
	}
	return 0
}

func readFD(t *vm.Thread, fd int, b []byte) (n int, err error) {
	if fd < 0 {
		t.Throw("java/io/IOException", "Stream Closed")
		return 0, unix.EBADF
	}
	if in := t.VM.Options.Stdin; fd == 0 && in != nil {
		t.Block(func() { n, err = in.Read(b) })
		if n > 0 || err == io.EOF {
			err = nil
		}
		return n, err
	}
	untilReadable(t, fd)
	t.Block(func() {
		for {
			if n, err = unix.Read(fd, b); err != unix.EINTR {
				return
			}
		}
	})
	if err != nil {
		failed(t, err)
	}
	return n, err
}

func readByte(t *vm.Thread, a vm.Args) uint64 {
	var b [1]byte
	n, err := readFD(t, fdOf(t, a.Ref(0)), b[:])
	if err != nil {
		return 0
	}
	if n == 0 {
		return vm.Int(-1)
	}
	return uint64(b[0])
}

// span checks the offset and length of an access to a byte[].
func span(t *vm.Thread, r vm.Ref, off, n int32) bool {
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return false
	}
	if off < 0 || n < 0 || int(off)+int(n) > t.VM.Length(r) {
		t.Throw("java/lang/IndexOutOfBoundsException", "")
		return false
	}
	return true
}

func readBytes(t *vm.Thread, a vm.Args) uint64 {
	r, off, want := a.Ref(1), a.Int(2), a.Int(3)
	if !span(t, r, off, want) || want == 0 {
		return 0
	}
	b := make([]byte, min(want, 1<<20))
	n, err := readFD(t, fdOf(t, a.Ref(0)), b)
	if err != nil {
		return 0
	}
	if n == 0 {
		return vm.Int(-1)
	}
	copy(t.VM.Bytes(r)[off:], b[:n])
	return uint64(n)
}

func writeBytes(t *vm.Thread, a vm.Args) uint64 {
	r, off, n := a.Ref(1), a.Int(2), a.Int(3)
	if !span(t, r, off, n) || n == 0 {
		return 0
	}
	return writeAll(t, a.Ref(0), append([]byte(nil), t.VM.Bytes(r)[off:off+n]...))
}

func writeAll(t *vm.Thread, stream vm.Ref, b []byte) uint64 {
	fd := fdOf(t, stream)
	if fd < 0 {
		t.Throw("java/io/IOException", "Stream Closed")
		return 0
	}
	var err error
	out := output(t, fd)
	t.Block(func() {
		if out != nil {
			_, err = out.Write(b)
			return
		}
		err = writeFD(fd, b)
	})
	if err != nil {
		return failed(t, err)
	}
	return 0
}

// output is where the VM was told to write the standard streams to, nil for real files.
func output(t *vm.Thread, fd int) io.Writer {
	switch fd {
	case 1:
		return t.VM.Options.Stdout
	case 2:
		return t.VM.Options.Stderr
	}
	return nil
}

func writeFD(fd int, b []byte) error {
	for len(b) > 0 {
		n, err := unix.Write(fd, b)
		if err == unix.EINTR {
			continue
		}
		if err != nil {
			return err
		}
		b = b[n:]
	}
	return nil
}

func seek(t *vm.Thread, a vm.Args, to int64, whence int) uint64 {
	fd := fdOf(t, a.Ref(0))
	if fd < 0 {
		t.Throw("java/io/IOException", "Stream Closed")
		return 0
	}
	n, err := unix.Seek(fd, to, whence)
	if err != nil {
		return failed(t, err)
	}
	return vm.Long(n)
}

func fileLength(t *vm.Thread, a vm.Args) uint64 {
	fd := fdOf(t, a.Ref(0))
	var s unix.Stat_t
	if fd < 0 {
		t.Throw("java/io/IOException", "Stream Closed")
		return 0
	}
	if err := unix.Fstat(fd, &s); err != nil {
		return failed(t, err)
	}
	return vm.Long(s.Size)
}

// canonical follows links as far as the path exists.
func canonical(p string) string {
	p = filepath.Clean(p)
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	dir, name := filepath.Split(p)
	if dir = filepath.Clean(dir); dir == p || name == "" {
		return p
	}
	return filepath.Join(canonical(dir), name)
}
