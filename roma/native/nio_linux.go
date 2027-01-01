package native

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/unix"

	"github.com/sirin-interact/gopher/roma/vm"
)

// What a native method of NIO returns instead of a count.
const (
	ioEOF         = -1
	ioUnavailable = -2
	ioInterrupted = -3
	ioUnsupported = -4
)

// open directories and lists of mounts, which Java code knows by a number
type handles struct {
	sync.Mutex
	m    map[int64]any
	next int64
}

func (h *handles) add(v any) int64 {
	h.Lock()
	defer h.Unlock()
	if h.m == nil {
		h.m = map[int64]any{}
	}
	h.next++
	h.m[h.next] = v
	return h.next
}

func (h *handles) get(n int64) any {
	h.Lock()
	defer h.Unlock()
	return h.m[n]
}

func (h *handles) drop(n int64) any {
	h.Lock()
	defer h.Unlock()
	v := h.m[n]
	delete(h.m, n)
	return v
}

type directory struct {
	f     *os.File
	names []string
	dots  int
}

// cstring reads the text that ends with a zero at an address.
func cstring(t *vm.Thread, a int64) string {
	p := (*byte)(t.VM.Pointer(a))
	n := 0
	for *(*byte)(unsafe.Add(unsafe.Pointer(p), n)) != 0 {
		n++
	}
	return string(unsafe.Slice(p, n))
}

// unixError throws the exception that the file system classes translate.
func unixError(t *vm.Thread, err error) uint64 {
	n := unix.EIO
	errors.As(err, &n)
	c := t.LoadClass(t.VM.Boot, "sun/nio/fs/UnixException")
	if c == nil {
		return 0
	}
	if e := t.Construct(c, "(I)V", uint64(n)); e != 0 {
		t.ThrowRef(e)
	}
	return 0
}

// system runs a call that may wait, again when a signal has come between.
func system(t *vm.Thread, f func() error) error {
	var err error
	t.Block(func() {
		for {
			if err = f(); err != unix.EINTR {
				return
			}
		}
	})
	return err
}

func registerNIO(m *vm.VM) {
	var dirs handles
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	const u = "sun/nio/fs/UnixNativeDispatcher."
	// do makes a native method of a call that only succeeds or fails.
	do := func(f func(t *vm.Thread, a vm.Args) func() error) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			if err := system(t, f(t, a)); err != nil {
				return unixError(t, err)
			}
			return 0
		}
	}
	stat := func(t *vm.Thread, to vm.Ref, f func(*unix.Stat_t) error) error {
		var s unix.Stat_t
		if err := system(t, func() error { return f(&s) }); err != nil {
			return err
		}
		c := t.VM.ClassOf(to)
		for n, v := range map[string]int64{"st_mode": int64(s.Mode), "st_nlink": int64(s.Nlink), "st_uid": int64(s.Uid), "st_gid": int64(s.Gid)} {
			t.VM.SetInt(to, c.FindField(n, "I").Offset, int32(v))
		}
		for n, v := range map[string]int64{"st_ino": int64(s.Ino), "st_dev": int64(s.Dev), "st_rdev": int64(s.Rdev), "st_size": s.Size,
			"st_atime_sec": s.Atim.Sec, "st_atime_nsec": s.Atim.Nsec, "st_mtime_sec": s.Mtim.Sec, "st_mtime_nsec": s.Mtim.Nsec, "st_ctime_sec": s.Ctim.Sec, "st_ctime_nsec": s.Ctim.Nsec} {
			t.VM.SetLong(to, c.FindField(n, "J").Offset, v)
		}
		return nil
	}
	number := func(f func(t *vm.Thread, a vm.Args) (int, error)) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			n, err := f(t, a)
			if err != nil {
				return unixError(t, err)
			}
			return vm.Int(int32(n))
		}
	}
	text := func(t *vm.Thread, s string) uint64 { return uint64(newBytes(t, append([]byte{}, s...))) }
	openat := func(t *vm.Thread, dir int, path string, flags, mode int32) (fd int, err error) {
		err = system(t, func() (e error) { fd, e = unix.Openat(dir, path, int(flags)|unix.O_CLOEXEC, uint32(mode)); return e })
		return fd, err
	}
	for n, f := range map[string]vm.Native{
		u + "init()I": func(*vm.Thread, vm.Args) uint64 { return 2 | 8 }, // openat and the like, extended attributes
		u + "getcwd()[B": func(t *vm.Thread, _ vm.Args) uint64 {
			d, err := os.Getwd()
			if err != nil {
				return unixError(t, err)
			}
			return text(t, d)
		},
		u + "strerror(I)[B": func(t *vm.Thread, a vm.Args) uint64 { return text(t, reason(unix.Errno(a.Int(0)))) },
		u + "dup(I)I": number(func(_ *vm.Thread, a vm.Args) (int, error) {
			return unix.FcntlInt(uintptr(a.Int(0)), unix.F_DUPFD_CLOEXEC, 0)
		}),
		u + "access0(JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			p := cstring(t, a.Long(0))
			err := system(t, func() error { return unix.Access(p, uint32(a.Int(2))) })
			var n unix.Errno
			if errors.As(err, &n) {
				return uint64(n)
			}
			return 0
		},
		u + "open0(JII)I": number(func(t *vm.Thread, a vm.Args) (int, error) {
			return openat(t, unix.AT_FDCWD, cstring(t, a.Long(0)), a.Int(2), a.Int(3))
		}),
		u + "openat0(IJII)I": number(func(t *vm.Thread, a vm.Args) (int, error) {
			return openat(t, int(a.Int(0)), cstring(t, a.Long(1)), a.Int(3), a.Int(4))
		}),
		u + "close0(I)V": do(func(_ *vm.Thread, a vm.Args) func() error {
			fd := int(a.Int(0))
			return func() error { return unix.Close(fd) }
		}),
		u + "read0(IJI)I": number(func(t *vm.Thread, a vm.Args) (n int, err error) {
			b := memory(t, 0, a.Long(1), int64(a.Int(3)))
			err = system(t, func() (e error) { n, e = unix.Read(int(a.Int(0)), b); return e })
			return n, err
		}),
		u + "write0(IJI)I": number(func(t *vm.Thread, a vm.Args) (n int, err error) {
			b := memory(t, 0, a.Long(1), int64(a.Int(3)))
			err = system(t, func() (e error) { n, e = unix.Write(int(a.Int(0)), b); return e })
			return n, err
		}),
		u + "stat0(JLsun/nio/fs/UnixFileAttributes;)I": func(t *vm.Thread, a vm.Args) uint64 {
			p := cstring(t, a.Long(0))
			var n unix.Errno
			if errors.As(stat(t, a.Ref(2), func(s *unix.Stat_t) error { return unix.Stat(p, s) }), &n) {
				return uint64(n)
			}
			return 0
		},
		u + "lstat0(JLsun/nio/fs/UnixFileAttributes;)V": func(t *vm.Thread, a vm.Args) uint64 {
			p := cstring(t, a.Long(0))
			if err := stat(t, a.Ref(2), func(s *unix.Stat_t) error { return unix.Lstat(p, s) }); err != nil {
				return unixError(t, err)
			}
			return 0
		},
		u + "fstat0(ILsun/nio/fs/UnixFileAttributes;)V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := stat(t, a.Ref(1), func(s *unix.Stat_t) error { return unix.Fstat(int(a.Int(0)), s) }); err != nil {
				return unixError(t, err)
			}
			return 0
		},
		u + "fstatat0(IJILsun/nio/fs/UnixFileAttributes;)V": func(t *vm.Thread, a vm.Args) uint64 {
			p := cstring(t, a.Long(1))
			if err := stat(t, a.Ref(4), func(s *unix.Stat_t) error { return unix.Fstatat(int(a.Int(0)), p, s, int(a.Int(3))) }); err != nil {
				return unixError(t, err)
			}
			return 0
		},
		u + "statvfs0(JLsun/nio/fs/UnixFileStoreAttributes;)V": func(t *vm.Thread, a vm.Args) uint64 {
			p := cstring(t, a.Long(0))
			var s unix.Statfs_t
			if err := system(t, func() error { return unix.Statfs(p, &s) }); err != nil {
				return unixError(t, err)
			}
			c := t.VM.ClassOf(a.Ref(2))
			for n, v := range map[string]int64{"f_frsize": int64(s.Frsize), "f_blocks": int64(s.Blocks), "f_bfree": int64(s.Bfree), "f_bavail": int64(s.Bavail)} {
				t.VM.SetLong(a.Ref(2), c.FindField(n, "J").Offset, v)
			}
			return 0
		},
		u + "chmod0(JI)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Chmod(p, uint32(a.Int(2))) }
		}),
		u + "fchmod0(II)V": do(func(_ *vm.Thread, a vm.Args) func() error {
			return func() error { return unix.Fchmod(int(a.Int(0)), uint32(a.Int(1))) }
		}),
		u + "fchmodat0(IJII)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(1))
			return func() error { return unix.Fchmodat(int(a.Int(0)), p, uint32(a.Int(3)), int(a.Int(4))) }
		}),
		u + "fchmodatNoFollowSupported0()Z": null,
		u + "chown0(JII)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Chown(p, int(a.Int(2)), int(a.Int(3))) }
		}),
		u + "lchown0(JII)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Lchown(p, int(a.Int(2)), int(a.Int(3))) }
		}),
		u + "fchown0(III)V": do(func(_ *vm.Thread, a vm.Args) func() error {
			return func() error { return unix.Fchown(int(a.Int(0)), int(a.Int(1)), int(a.Int(2))) }
		}),
		u + "link0(JJ)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p, q := cstring(t, a.Long(0)), cstring(t, a.Long(2))
			return func() error { return unix.Link(p, q) }
		}),
		u + "symlink0(JJ)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p, q := cstring(t, a.Long(0)), cstring(t, a.Long(2))
			return func() error { return unix.Symlink(p, q) }
		}),
		u + "rename0(JJ)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p, q := cstring(t, a.Long(0)), cstring(t, a.Long(2))
			return func() error { return unix.Rename(p, q) }
		}),
		u + "renameat0(IJIJ)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p, q := cstring(t, a.Long(1)), cstring(t, a.Long(4))
			return func() error { return unix.Renameat(int(a.Int(0)), p, int(a.Int(3)), q) }
		}),
		u + "mkdir0(JI)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Mkdir(p, uint32(a.Int(2))) }
		}),
		u + "rmdir0(J)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Rmdir(p) }
		}),
		u + "unlink0(J)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Unlink(p) }
		}),
		u + "unlinkat0(IJI)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(1))
			return func() error { return unix.Unlinkat(int(a.Int(0)), p, int(a.Int(3))) }
		}),
		u + "mknod0(JIJ)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(0))
			return func() error { return unix.Mknod(p, uint32(a.Int(2)), int(a.Long(3))) }
		}),
		u + "futimens0(IJJ)V": do(func(_ *vm.Thread, a vm.Args) func() error {
			ts := []unix.Timespec{unix.NsecToTimespec(a.Long(1)), unix.NsecToTimespec(a.Long(3))}
			return func() error {
				return unix.UtimesNanoAt(unix.AT_FDCWD, "/proc/self/fd/"+strconv.Itoa(int(a.Int(0))), ts, 0)
			}
		}),
		u + "utimensat0(IJJJI)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(1))
			ts := []unix.Timespec{unix.NsecToTimespec(a.Long(3)), unix.NsecToTimespec(a.Long(5))}
			return func() error { return unix.UtimesNanoAt(int(a.Int(0)), p, ts, int(a.Int(7))) }
		}),
		u + "readlink0(J)[B": func(t *vm.Thread, a vm.Args) uint64 {
			s, err := os.Readlink(cstring(t, a.Long(0)))
			if err != nil {
				return unixError(t, err)
			}
			return text(t, s)
		},
		u + "realpath0(J)[B": func(t *vm.Thread, a vm.Args) uint64 {
			s, err := filepath.EvalSymlinks(cstring(t, a.Long(0)))
			if err == nil {
				s, err = filepath.Abs(s)
			}
			if err != nil {
				return unixError(t, err)
			}
			return text(t, s)
		},
		u + "opendir0(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			fd, err := openat(t, unix.AT_FDCWD, cstring(t, a.Long(0)), unix.O_RDONLY|unix.O_DIRECTORY, 0)
			if err != nil {
				return unixError(t, err)
			}
			return uint64(dirs.add(&directory{f: os.NewFile(uintptr(fd), "")}))
		},
		u + "fdopendir(I)J": func(_ *vm.Thread, a vm.Args) uint64 {
			return uint64(dirs.add(&directory{f: os.NewFile(uintptr(a.Int(0)), "")}))
		},
		u + "readdir0(J)[B": func(t *vm.Thread, a vm.Args) uint64 {
			d, _ := dirs.get(a.Long(0)).(*directory)
			if d == nil {
				return unixError(t, unix.EBADF)
			}
			if len(d.names) == 0 {
				var err error
				t.Block(func() { d.names, err = d.f.Readdirnames(256) })
				if err == io.EOF || err == nil && len(d.names) == 0 {
					return 0
				}
				if err != nil {
					return unixError(t, err)
				}
			}
			s := d.names[0]
			d.names = d.names[1:]
			return text(t, s)
		},
		u + "rewind(J)V": func(_ *vm.Thread, a vm.Args) uint64 {
			if d, _ := dirs.get(a.Long(0)).(*directory); d != nil {
				d.f.Seek(0, io.SeekStart)
				d.names = nil
			}
			return 0
		},
		u + "closedir(J)V": func(_ *vm.Thread, a vm.Args) uint64 {
			if d, _ := dirs.drop(a.Long(0)).(*directory); d != nil {
				d.f.Close()
			}
			return 0
		},
		u + "getpwuid(I)[B": func(t *vm.Thread, a vm.Args) uint64 {
			x, err := user.LookupId(strconv.Itoa(int(a.Int(0))))
			if err != nil {
				return 0
			}
			return text(t, x.Username)
		},
		u + "getgrgid(I)[B": func(t *vm.Thread, a vm.Args) uint64 {
			x, err := user.LookupGroupId(strconv.Itoa(int(a.Int(0))))
			if err != nil {
				return 0
			}
			return text(t, x.Name)
		},
		u + "getpwnam0(J)I": func(t *vm.Thread, a vm.Args) uint64 {
			if x, err := user.Lookup(cstring(t, a.Long(0))); err == nil {
				n, _ := strconv.Atoi(x.Uid)
				return vm.Int(int32(n))
			}
			return vm.Int(-1)
		},
		u + "getgrnam0(J)I": func(t *vm.Thread, a vm.Args) uint64 {
			if x, err := user.LookupGroup(cstring(t, a.Long(0))); err == nil {
				n, _ := strconv.Atoi(x.Gid)
				return vm.Int(int32(n))
			}
			return vm.Int(-1)
		},
		u + "fgetxattr0(IJJI)I": number(func(t *vm.Thread, a vm.Args) (int, error) {
			return unix.Fgetxattr(int(a.Int(0)), cstring(t, a.Long(1)), memory(t, 0, a.Long(3), int64(a.Int(5))))
		}),
		u + "fsetxattr0(IJJI)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p, b := cstring(t, a.Long(1)), memory(t, 0, a.Long(3), int64(a.Int(5)))
			return func() error { return unix.Fsetxattr(int(a.Int(0)), p, b, 0) }
		}),
		u + "fremovexattr0(IJ)V": do(func(t *vm.Thread, a vm.Args) func() error {
			p := cstring(t, a.Long(1))
			return func() error { return unix.Fremovexattr(int(a.Int(0)), p) }
		}),
		u + "flistxattr(IJI)I": number(func(t *vm.Thread, a vm.Args) (int, error) {
			return unix.Flistxattr(int(a.Int(0)), memory(t, 0, a.Long(1), int64(a.Int(3))))
		}),

		"sun/nio/fs/LinuxNativeDispatcher.init()V": null,
		"sun/nio/fs/LinuxNativeDispatcher.posix_fadvise(IJJI)I": func(_ *vm.Thread, a vm.Args) uint64 {
			unix.Fadvise(int(a.Int(0)), a.Long(1), a.Long(3), int(a.Int(5)))
			return 0
		},
		"sun/nio/fs/LinuxNativeDispatcher.directCopy0(IIJ)I": func(*vm.Thread, vm.Args) uint64 { return vm.Int(ioUnsupported) }, // the library copies by itself then
		"sun/nio/fs/UnixFileSystem.bufferedCopy0(IIJIJ)V": func(t *vm.Thread, a vm.Args) uint64 {
			to, from, b := int(a.Int(0)), int(a.Int(1)), memory(t, 0, a.Long(2), int64(a.Int(4)))
			cancel := a.Long(5)
			err := system(t, func() error {
				for {
					if cancel != 0 && *(*int32)(t.VM.Pointer(cancel)) != 0 {
						return unix.ECANCELED
					}
					n, err := unix.Read(from, b)
					if err == unix.EINTR {
						continue
					}
					if err != nil || n == 0 {
						return err
					}
					if err := writeFD(to, b[:n]); err != nil {
						return err
					}
				}
			})
			if err != nil {
				return unixError(t, err)
			}
			return 0
		},
		"sun/nio/fs/LinuxNativeDispatcher.setmntent0(JJ)J": func(t *vm.Thread, a vm.Args) uint64 {
			b, err := os.ReadFile(cstring(t, a.Long(0)))
			if err != nil {
				return unixError(t, err)
			}
			l := strings.Split(strings.TrimSpace(string(b)), "\n")
			return uint64(dirs.add(&l))
		},
		"sun/nio/fs/LinuxNativeDispatcher.getmntent0(JLsun/nio/fs/UnixMountEntry;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			l, _ := dirs.get(a.Long(0)).(*[]string)
			for l != nil && len(*l) > 0 {
				f := strings.Fields((*l)[0])
				*l = (*l)[1:]
				if len(f) < 4 {
					continue
				}
				c := t.VM.ClassOf(a.Ref(2))
				for i, n := range []string{"name", "dir", "fstype", "opts"} {
					t.VM.SetRef(a.Ref(2), c.FindField(n, "[B").Offset, newBytes(t, []byte(unescape(f[i]))))
				}
				return 0
			}
			return vm.Int(-1)
		},
		"sun/nio/fs/LinuxNativeDispatcher.endmntent(J)V": func(_ *vm.Thread, a vm.Args) uint64 { dirs.drop(a.Long(0)); return 0 },
		u + "getlinelen(J)I":                             func(*vm.Thread, vm.Args) uint64 { return vm.Int(-1) },
	} {
		m.Register(n, f)
	}
	registerChannels(m)
}

// unescape undoes \040 and the like in a list of mounts.
func unescape(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+3 < len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// rawFD reads the number of a java.io.FileDescriptor.
func rawFD(t *vm.Thread, d vm.Ref) int {
	return int(t.VM.Int(d, t.VM.ClassOf(d).FindField("fd", "I").Offset))
}

// count turns the result of a read or write into what the channels expect.
func count(t *vm.Thread, n int, err error, reading bool) uint64 {
	switch {
	case err == unix.EAGAIN:
		return vm.Long(ioUnavailable)
	case err == unix.EINTR:
		return vm.Long(ioInterrupted)
	case err != nil:
		if err == unix.ECONNRESET {
			t.Throw("sun/net/ConnectionResetException", "Connection reset")
			return 0
		}
		return failed(t, err)
	case n == 0 && reading:
		return vm.Long(ioEOF)
	}
	return vm.Long(int64(n))
}

// pieces reads an array of iovec: address and length, 8 bytes each.
func pieces(t *vm.Thread, a int64, n int32) [][]byte {
	l := make([][]byte, n)
	for i := range l {
		p := t.VM.Pointer(a + int64(i)*16)
		l[i] = memory(t, 0, *(*int64)(p), *(*int64)(unsafe.Add(p, 8)))
	}
	return l
}

func readInto(t *vm.Thread, fd int, b []byte) uint64 {
	var n int
	var err error
	t.Block(func() { n, err = unix.Read(fd, b) })
	return count(t, n, err, len(b) > 0)
}

func writeFrom(t *vm.Thread, fd int, b []byte) uint64 {
	if out := output(t, fd); out != nil {
		t.Block(func() { out.Write(b) })
		return uint64(len(b))
	}
	var n int
	var err error
	t.Block(func() { n, err = unix.Write(fd, b) })
	return count(t, n, err, false)
}

func registerChannels(m *vm.VM) {
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	check := func(f func(t *vm.Thread, a vm.Args) error) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			if err := f(t, a); err != nil {
				return failed(t, err)
			}
			return 0
		}
	}
	const d = "sun/nio/ch/UnixFileDispatcherImpl."
	const i = "sun/nio/ch/IOUtil."
	for n, f := range map[string]vm.Native{
		d + "read0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			return readInto(t, rawFD(t, a.Ref(0)), memory(t, 0, a.Long(1), int64(a.Int(3))))
		},
		d + "write0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			return writeFrom(t, rawFD(t, a.Ref(0)), memory(t, 0, a.Long(1), int64(a.Int(3))))
		},
		d + "pread0(Ljava/io/FileDescriptor;JIJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			fd, b, n := rawFD(t, a.Ref(0)), memory(t, 0, a.Long(1), int64(a.Int(3))), 0
			err := system(t, func() (e error) { n, e = unix.Pread(fd, b, a.Long(4)); return e })
			return count(t, n, err, len(b) > 0)
		},
		d + "pwrite0(Ljava/io/FileDescriptor;JIJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			fd, b, n := rawFD(t, a.Ref(0)), memory(t, 0, a.Long(1), int64(a.Int(3))), 0
			err := system(t, func() (e error) { n, e = unix.Pwrite(fd, b, a.Long(4)); return e })
			return count(t, n, err, false)
		},
		d + "readv0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			fd, l, n := rawFD(t, a.Ref(0)), pieces(t, a.Long(1), a.Int(3)), 0
			err := system(t, func() (e error) { n, e = unix.Readv(fd, l); return e })
			return count(t, n, err, true)
		},
		d + "writev0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			fd, l, n := rawFD(t, a.Ref(0)), pieces(t, a.Long(1), a.Int(3)), 0
			err := system(t, func() (e error) { n, e = unix.Writev(fd, l); return e })
			return count(t, n, err, false)
		},
		d + "seek0(Ljava/io/FileDescriptor;J)J": func(t *vm.Thread, a vm.Args) uint64 {
			whence := io.SeekStart
			to := a.Long(1)
			if to < 0 { // where are we
				to, whence = 0, io.SeekCurrent
			}
			n, err := unix.Seek(rawFD(t, a.Ref(0)), to, whence)
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		d + "size0(Ljava/io/FileDescriptor;)J": func(t *vm.Thread, a vm.Args) uint64 {
			var s unix.Stat_t
			if err := unix.Fstat(rawFD(t, a.Ref(0)), &s); err != nil {
				return failed(t, err)
			}
			return vm.Long(s.Size)
		},
		d + "truncate0(Ljava/io/FileDescriptor;J)I": check(func(t *vm.Thread, a vm.Args) error { return unix.Ftruncate(rawFD(t, a.Ref(0)), a.Long(1)) }),
		d + "force0(Ljava/io/FileDescriptor;Z)I": check(func(t *vm.Thread, a vm.Args) error {
			fd := rawFD(t, a.Ref(0))
			return system(t, func() error {
				if a.Bool(1) {
					return unix.Fsync(fd)
				}
				return unix.Fdatasync(fd)
			})
		}),
		d + "lock0(Ljava/io/FileDescriptor;ZJJZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			l := unix.Flock_t{Type: unix.F_WRLCK, Whence: io.SeekStart, Start: a.Long(2), Len: a.Long(4)}
			if a.Bool(6) {
				l.Type = unix.F_RDLCK
			}
			if l.Len == 1<<63-1 {
				l.Len = 0
			}
			cmd := unix.F_SETLK
			if a.Bool(1) {
				cmd = unix.F_SETLKW
			}
			fd := rawFD(t, a.Ref(0))
			var err error
			t.Block(func() { err = unix.FcntlFlock(uintptr(fd), cmd, &l) })
			switch err {
			case nil:
				return 0
			case unix.EAGAIN, unix.EACCES:
				return vm.Int(-1)
			case unix.EINTR:
				return 2
			}
			return failed(t, err)
		},
		d + "release0(Ljava/io/FileDescriptor;JJ)V": check(func(t *vm.Thread, a vm.Args) error {
			l := unix.Flock_t{Type: unix.F_UNLCK, Whence: io.SeekStart, Start: a.Long(1), Len: a.Long(3)}
			if l.Len == 1<<63-1 {
				l.Len = 0
			}
			return unix.FcntlFlock(uintptr(rawFD(t, a.Ref(0))), unix.F_SETLK, &l)
		}),
		d + "closeIntFD(I)V": check(func(t *vm.Thread, a vm.Args) error {
			return system(t, func() error { return unix.Close(int(a.Int(0))) })
		}),
		d + "allocationGranularity0()J":             func(*vm.Thread, vm.Args) uint64 { return uint64(os.Getpagesize()) },
		d + "setDirect0(Ljava/io/FileDescriptor;)I": func(*vm.Thread, vm.Args) uint64 { return 4096 },
		d + "available0(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, _ := unix.IoctlGetInt(rawFD(t, a.Ref(0)), fionread)
			return vm.Int(int32(n))
		},
		d + "isOther0(Ljava/io/FileDescriptor;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			var s unix.Stat_t
			if unix.Fstat(rawFD(t, a.Ref(0)), &s) != nil {
				return 0
			}
			k := s.Mode & unix.S_IFMT
			return vm.Bool(k != unix.S_IFREG && k != unix.S_IFDIR && k != unix.S_IFLNK)
		},
		d + "map0(Ljava/io/FileDescriptor;IJJZ)J": func(t *vm.Thread, a vm.Args) uint64 {
			prot, flags := unix.PROT_READ, unix.MAP_SHARED
			switch a.Int(1) { // read, read and write, private
			case 1:
				prot |= unix.PROT_WRITE
			case 2:
				prot |= unix.PROT_WRITE
				flags = unix.MAP_PRIVATE
			}
			p, err := unix.MmapPtr(rawFD(t, a.Ref(0)), a.Long(2), nil, uintptr(a.Long(4)), prot, flags)
			if err != nil {
				if err == unix.ENOMEM {
					t.Throw("java/lang/OutOfMemoryError", "Map failed")
					return 0
				}
				return failed(t, err)
			}
			return uint64(uintptr(p))
		},
		d + "unmap0(JJ)I": check(func(t *vm.Thread, a vm.Args) error {
			return unix.MunmapPtr(t.VM.Pointer(a.Long(0)), uintptr(a.Long(2)))
		}),
		"sun/nio/ch/FileDispatcherImpl.init0()V":                                                            null,
		"sun/nio/ch/FileDispatcherImpl.transferTo0(Ljava/io/FileDescriptor;JJLjava/io/FileDescriptor;Z)J":   func(*vm.Thread, vm.Args) uint64 { return vm.Long(ioUnsupported) },
		"sun/nio/ch/FileDispatcherImpl.transferFrom0(Ljava/io/FileDescriptor;Ljava/io/FileDescriptor;JJZ)J": func(*vm.Thread, vm.Args) uint64 { return vm.Long(ioUnsupported) },
		"sun/nio/ch/FileKey.init(Ljava/io/FileDescriptor;[J)V": check(func(t *vm.Thread, a vm.Args) error {
			var s unix.Stat_t
			if err := unix.Fstat(rawFD(t, a.Ref(0)), &s); err != nil {
				return err
			}
			l := t.VM.Longs(a.Ref(1))
			l[0], l[1] = int64(s.Dev), int64(s.Ino)
			return nil
		}),

		"sun/nio/ch/UnixDispatcher.init()V": null,
		"sun/nio/ch/UnixDispatcher.close0(Ljava/io/FileDescriptor;)V": func(t *vm.Thread, a vm.Args) uint64 {
			o := t.VM.ClassOf(a.Ref(0)).FindField("fd", "I").Offset
			fd := t.VM.Int(a.Ref(0), o)
			t.VM.SetInt(a.Ref(0), o, -1)
			return closeFD(t, int(fd))
		},
		// Before a descriptor that others may still read from is closed, it becomes one that is at its end.
		"sun/nio/ch/UnixDispatcher.preClose0(Ljava/io/FileDescriptor;)V": check(func(t *vm.Thread, a vm.Args) error {
			p, err := unix.Socketpair(unix.AF_UNIX, unix.SOCK_STREAM|unix.SOCK_CLOEXEC, 0)
			if err != nil {
				return err
			}
			unix.Close(p[1])
			defer unix.Close(p[0])
			fd := rawFD(t, a.Ref(0))
			unix.Shutdown(fd, unix.SHUT_RDWR) // wakes who waits for a socket
			return unix.Dup3(p[0], fd, unix.O_CLOEXEC)
		}),
		"sun/nio/ch/NativeThread.init()V":                   null,
		"sun/nio/ch/NativeThread.current0()J":               func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.Number) },
		"sun/nio/ch/NativeThread.signal0(J)V":               null,
		"sun/nio/ch/NativeThread.supportPendingSignals0()Z": null,

		i + "iovMax()I":    func(*vm.Thread, vm.Args) uint64 { return 1024 },
		i + "writevMax()J": func(*vm.Thread, vm.Args) uint64 { return 1<<31 - 1 },
		i + "fdLimit()I": func(*vm.Thread, vm.Args) uint64 {
			var l unix.Rlimit
			if unix.Getrlimit(unix.RLIMIT_NOFILE, &l) != nil || l.Cur > 1<<31-1 {
				return 1<<31 - 1
			}
			return l.Cur
		},
		i + "fdVal(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 { return vm.Int(int32(rawFD(t, a.Ref(0)))) },
		i + "setfdVal(Ljava/io/FileDescriptor;I)V": func(t *vm.Thread, a vm.Args) uint64 {
			t.VM.SetInt(a.Ref(0), t.VM.ClassOf(a.Ref(0)).FindField("fd", "I").Offset, a.Int(1))
			return 0
		},
		i + "configureBlocking(Ljava/io/FileDescriptor;Z)V": check(func(t *vm.Thread, a vm.Args) error { return unix.SetNonblock(rawFD(t, a.Ref(0)), !a.Bool(1)) }),
		i + "makePipe(Z)J": func(t *vm.Thread, a vm.Args) uint64 {
			flags := unix.O_CLOEXEC
			if !a.Bool(0) {
				flags |= unix.O_NONBLOCK
			}
			var p [2]int
			if err := unix.Pipe2(p[:], flags); err != nil {
				return failed(t, err)
			}
			return uint64(p[0])<<32 | uint64(p[1])
		},
		i + "write1(IB)I": func(t *vm.Thread, a vm.Args) uint64 { return writeFrom(t, int(a.Int(0)), []byte{byte(a.Int(1))}) },
		i + "drain(I)Z": func(_ *vm.Thread, a vm.Args) uint64 {
			var b [128]byte
			some := false
			for {
				n, err := unix.Read(int(a.Int(0)), b[:])
				if err == unix.EINTR {
					continue
				}
				some = some || n > 0
				if err != nil || n < len(b) {
					return vm.Bool(some)
				}
			}
		},
		i + "drain1(I)I": func(t *vm.Thread, a vm.Args) uint64 {
			var b [1]byte
			n, err := unix.Read(int(a.Int(0)), b[:])
			if err == unix.EAGAIN {
				return 0
			}
			if err == unix.EINTR {
				return vm.Int(ioInterrupted)
			}
			if err != nil {
				return failed(t, err)
			}
			return uint64(n)
		},
		i + "randomBytes([B)Z": func(t *vm.Thread, a vm.Args) uint64 { rand.Read(t.VM.Bytes(a.Ref(0))); return 1 },
	} {
		m.Register(n, f)
	}
}
