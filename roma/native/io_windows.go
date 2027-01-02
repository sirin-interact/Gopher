package native

import (
	"crypto/rand"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/roma/vm"
)

// Bits of File that the library asks for.
const (
	fileExists    = 1
	fileRegular   = 2
	fileDirectory = 4
)

// What a native method of NIO returns instead of a count.
const (
	ioEOF         = -1
	ioUnavailable = -2
	ioInterrupted = -3
)

var (
	pathCanonicalize = windows.NewLazySystemDLL("shlwapi.dll").NewProc("PathCanonicalizeW")
	peekNamedPipe    = windows.NewLazySystemDLL("kernel32.dll").NewProc("PeekNamedPipe")
)

// The files and sockets of Windows come with its own class library.
func registerIO(m *vm.VM) {
	registerStreams(m)
	registerFileSystem(m)
	registerDispatch(m)
	registerMisc(m)
	registerNIO(m)
	registerProcess(m)
	registerScreens(m)
}

// winCall runs a call of the system that may wait while the collector does not wait for the thread.
func winCall(t *vm.Thread, f func() error) error {
	var err error
	t.Block(func() { err = f() })
	return err
}

// reason words an error of the system as the library shows it: in the language of the system and without the full stop.
func reason(err error) string {
	var n windows.Errno
	if !errors.As(err, &n) {
		return err.Error()
	}
	if s := winsockReason[n]; s != "" {
		return s
	}
	var b [600]uint16
	k, e := windows.FormatMessage(windows.FORMAT_MESSAGE_FROM_SYSTEM|windows.FORMAT_MESSAGE_IGNORE_INSERTS|windows.FORMAT_MESSAGE_ARGUMENT_ARRAY, 0, uint32(n), 0, b[:], nil)
	if e != nil {
		return n.Error()
	}
	return strings.TrimRight(windows.UTF16ToString(b[:k]), ".\r\n ")
}

// failed throws an IOException for an error of the system.
func failed(t *vm.Thread, err error) uint64 {
	t.Throw("java/io/IOException", reason(err))
	return 0
}

// sysPath prepares a path of a Java program for a call of the system. Paths longer than MAX_PATH
// characters need the prefix that takes the checks of the system away.
func sysPath(p string) (*uint16, error) {
	if len(p) >= 248 {
		if !filepath.IsAbs(p) {
			if a, err := filepath.Abs(p); err == nil {
				p = a
			}
		}
		p = strings.ReplaceAll(p, "/", `\`)
		if strings.HasPrefix(p, `\\`) {
			p = `\\?\UNC\` + p[2:]
		} else {
			p = `\\?\` + p
		}
	}
	return windows.UTF16PtrFromString(p)
}

// create opens a path with the given access, sharing and creation and returns its handle.
func create(t *vm.Thread, p string, access, share, creation, flags uint32) (windows.Handle, error) {
	var h windows.Handle
	err := winCall(t, func() error {
		w, e := sysPath(p)
		if e != nil {
			return e
		}
		h, e = windows.CreateFile(w, access, share, nil, creation, flags, 0)
		return e
	})
	return h, err
}

// stdHandle is the handle of one of the three standard streams.
func stdHandle(which int) windows.Handle {
	n := uint32(windows.STD_OUTPUT_HANDLE)
	switch which {
	case 0:
		n = windows.STD_INPUT_HANDLE
	case 2:
		n = windows.STD_ERROR_HANDLE
	}
	h, _ := windows.GetStdHandle(n)
	return h
}

// fdOf reads the descriptor of a stream.
func fdOf(t *vm.Thread, stream vm.Ref) vm.Ref {
	m := t.VM
	return m.Ref(stream, m.ClassOf(stream).FindField("fd", "Ljava/io/FileDescriptor;").Offset)
}

// pathOf reads the path field of a File.
func pathOf(t *vm.Thread, file vm.Ref) string {
	m := t.VM
	s := m.Ref(file, m.ClassOf(file).FindField("path", "Ljava/lang/String;").Offset)
	if s == 0 {
		return ""
	}
	return m.Text(s)
}

// handleOf reads the handle field of a FileDescriptor.
func handleOf(t *vm.Thread, d vm.Ref) windows.Handle {
	m := t.VM
	return windows.Handle(uint64(m.Long(d, m.ClassOf(d).FindField("handle", "J").Offset)))
}

// valid reports whether a handle can be used. The library takes -1 and 0 for none.
func valid(h windows.Handle) bool { return h != 0 && h != ^windows.Handle(0) }

// isStd reports whether a handle is one of the three that belong to the process.
func isStd(h windows.Handle) bool {
	for i := 0; i < 3; i++ {
		if h == stdHandle(i) {
			return true
		}
	}
	return false
}

// closeHandle closes a handle that a descriptor owns. The standard handles stay with the process.
func closeHandle(t *vm.Thread, h windows.Handle) uint64 {
	if !valid(h) || isStd(h) {
		return 0
	}
	if err := winCall(t, func() error { return windows.CloseHandle(h) }); err != nil {
		return failed(t, err)
	}
	return 0
}

// closeDesc closes the handle and the number of a descriptor and takes both away from it.
func closeDesc(t *vm.Thread, d vm.Ref) uint64 {
	m := t.VM
	o, h := m.ClassOf(d), handleOf(t, d)
	m.SetLong(d, o.FindField("handle", "J").Offset, -1)
	m.SetInt(d, o.FindField("fd", "I").Offset, -1)
	return closeHandle(t, h)
}

// setFD gives the descriptor of a stream a handle and says whether it writes at its end.
func setFD(t *vm.Thread, stream vm.Ref, h windows.Handle, app bool) {
	m := t.VM
	d := fdOf(t, stream)
	o := m.ClassOf(d)
	m.SetLong(d, o.FindField("handle", "J").Offset, int64(h))
	if f := o.FindField("append", "Z"); f != nil {
		m.SetByte(d, f.Offset, int8(vm.Bool(app)))
	}
}

// isDirectory reports whether a path names a directory.
func isDirectory(p string) bool {
	w, err := sysPath(p)
	if err != nil {
		return false
	}
	a, err := windows.GetFileAttributes(w)
	return err == nil && a&windows.FILE_ATTRIBUTE_DIRECTORY != 0
}

// notFound throws the exception the streams throw for a path they cannot open.
func notFound(t *vm.Thread, p, msg string) {
	t.Throw("java/io/FileNotFoundException", p+" ("+msg+")")
}

// readFD reads from a handle into b and returns the count.
func readFD(t *vm.Thread, h windows.Handle, b []byte) (int, error) {
	if !valid(h) {
		t.Throw("java/io/IOException", "Stream Closed")
		return 0, nil
	}
	n, err := 0, error(nil)
	t.Block(func() {
		var done uint32
		err = windows.ReadFile(h, b, &done, nil)
		n = int(done)
	})
	if errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_HANDLE_EOF) { // the other side has closed
		err = nil
	}
	if err != nil {
		failed(t, err)
	}
	return n, err
}

// writeFD writes all of b to a handle.
func writeFD(t *vm.Thread, h windows.Handle, b []byte) error {
	for len(b) > 0 {
		var done uint32
		err := winCall(t, func() error { return windows.WriteFile(h, b, &done, nil) })
		if err != nil {
			return err
		}
		if done == 0 {
			return io.ErrShortWrite
		}
		b = b[done:]
	}
	return nil
}

// writeAll writes bytes to the stream a native method was called on.
func writeAll(t *vm.Thread, stream vm.Ref, b []byte) uint64 {
	d := fdOf(t, stream)
	if d == 0 {
		t.Throw("java/io/IOException", "Stream Closed")
		return 0
	}
	h := handleOf(t, d)
	var err error
	if out := output(t, h); out != nil {
		t.Block(func() { _, err = out.Write(b) })
	} else {
		err = writeFD(t, h, b)
	}
	if err != nil {
		return failed(t, err)
	}
	return 0
}

// output is where the VM was told to write a standard stream to, nil for other handles.
func output(t *vm.Thread, h windows.Handle) io.Writer {
	switch h {
	case stdHandle(1):
		return t.VM.Options.Stdout
	case stdHandle(2):
		return t.VM.Options.Stderr
	}
	return nil
}

// seekFile moves the position of a handle and returns the new one.
func seekFile(t *vm.Thread, h windows.Handle, to int64, whence uint32) (int64, error) {
	var pos int64
	err := winCall(t, func() error {
		hi := int32(to >> 32)
		lo, e := windows.SetFilePointer(h, int32(to), &hi, whence)
		pos = int64(hi)<<32 | int64(lo)
		return e
	})
	return pos, err
}

// fileLen is the size of the file behind a handle.
func fileLen(t *vm.Thread, h windows.Handle) (int64, error) {
	var size int64
	err := winCall(t, func() error {
		var i windows.ByHandleFileInformation
		e := windows.GetFileInformationByHandle(h, &i)
		size = int64(i.FileSizeHigh)<<32 | int64(i.FileSizeLow)
		return e
	})
	return size, err
}

// openFile opens the path in slot 1 for the stream in slot 0.
func openFile(t *vm.Thread, a vm.Args, access, share, creation, flags uint32, app bool) uint64 {
	if a.Ref(1) == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	p := t.VM.Text(a.Ref(1))
	h, err := create(t, p, access, share, creation, flags)
	if err != nil {
		notFound(t, p, reason(err))
		return 0
	}
	setFD(t, a.Ref(0), h, app)
	return 0
}

// readByte reads one byte of the stream a native method was called on.
func readByte(t *vm.Thread, a vm.Args) uint64 {
	var b [1]byte
	n, err := readFD(t, handleOf(t, fdOf(t, a.Ref(0))), b[:])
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
	n, err := readFD(t, handleOf(t, fdOf(t, a.Ref(0))), b)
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

func registerStreams(m *vm.VM) {
	for n, f := range map[string]vm.Native{
		"java/io/FileDescriptor.getHandle(I)J": func(_ *vm.Thread, a vm.Args) uint64 {
			return vm.Long(int64(stdHandle(int(a.Int(0)))))
		},
		"java/io/FileDescriptor.getAppend(I)Z": func(*vm.Thread, vm.Args) uint64 { return 0 },
		"java/io/FileDescriptor.close0()V":     func(t *vm.Thread, a vm.Args) uint64 { return closeDesc(t, a.Ref(0)) },
		"java/io/FileDescriptor.initIDs()V":    func(*vm.Thread, vm.Args) uint64 { return 0 },
		"java/io/FileCleanable.cleanupClose0(IJ)V": func(t *vm.Thread, a vm.Args) uint64 {
			return closeHandle(t, windows.Handle(uint64(a.Long(1))))
		},
		"java/io/FileDescriptor.sync0()V": func(t *vm.Thread, a vm.Args) uint64 {
			if err := winCall(t, func() error { return windows.FlushFileBuffers(handleOf(t, a.Ref(0))) }); err != nil {
				t.Throw("java/io/SyncFailedException", "sync failed")
			}
			return 0
		},

		"java/io/FileInputStream.open0(Ljava/lang/String;)V": func(t *vm.Thread, a vm.Args) uint64 {
			return openFile(t, a, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, windows.OPEN_EXISTING, 0, false)
		},
		"java/io/FileInputStream.read0()I":         readByte,
		"java/io/FileInputStream.readBytes([BII)I": readBytes,
		"java/io/FileInputStream.length0()J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := fileLen(t, handleOf(t, fdOf(t, a.Ref(0))))
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		"java/io/FileInputStream.position0()J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := seekFile(t, handleOf(t, fdOf(t, a.Ref(0))), 0, windows.FILE_CURRENT)
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		"java/io/FileInputStream.skip0(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			h := handleOf(t, fdOf(t, a.Ref(0)))
			at, err := seekFile(t, h, 0, windows.FILE_CURRENT)
			if err != nil {
				return failed(t, err)
			}
			n, err := seekFile(t, h, a.Long(1), windows.FILE_CURRENT)
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n - at)
		},
		"java/io/FileInputStream.available0()I": func(t *vm.Thread, a vm.Args) uint64 {
			h := handleOf(t, fdOf(t, a.Ref(0)))
			kind, err := windows.GetFileType(h)
			if err != nil {
				return 0
			}
			switch kind {
			case windows.FILE_TYPE_DISK:
				size, err := fileLen(t, h)
				if err != nil {
					return 0
				}
				at, err := seekFile(t, h, 0, windows.FILE_CURRENT)
				if err != nil {
					return 0
				}
				return vm.Int(int32(min(max(0, size-at), 1<<31-1)))
			case windows.FILE_TYPE_PIPE:
				var avail, total, left uint32
				ok := winCall(t, func() error {
					r, _, _ := peekNamedPipe.Call(uintptr(h), 0, 0, uintptr(unsafe.Pointer(&avail)), uintptr(unsafe.Pointer(&total)), uintptr(unsafe.Pointer(&left)))
					if r == 0 {
						return windows.GetLastError()
					}
					return nil
				})
				if ok != nil {
					return 0
				}
				return vm.Int(int32(avail))
			}
			return 0
		},
		"java/io/FileInputStream.isRegularFile0(Ljava/io/FileDescriptor;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			kind, err := windows.GetFileType(handleOf(t, a.Ref(1)))
			return vm.Bool(err == nil && kind == windows.FILE_TYPE_DISK)
		},

		"java/io/FileOutputStream.open0(Ljava/lang/String;Z)V": func(t *vm.Thread, a vm.Args) uint64 {
			creation := uint32(windows.CREATE_ALWAYS)
			if a.Bool(2) {
				creation = windows.OPEN_ALWAYS
			}
			return openFile(t, a, windows.GENERIC_WRITE, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, creation, 0, a.Bool(2))
		},
		"java/io/FileOutputStream.write(IZ)V":         func(t *vm.Thread, a vm.Args) uint64 { return writeAll(t, a.Ref(0), []byte{byte(a.Int(1))}) },
		"java/io/FileOutputStream.writeBytes([BIIZ)V": writeBytes,

		"java/io/RandomAccessFile.open0(Ljava/lang/String;I)V": func(t *vm.Thread, a vm.Args) uint64 {
			access, creation, flags := uint32(windows.GENERIC_READ), uint32(windows.OPEN_EXISTING), uint32(0)
			if mode := a.Int(2); mode&2 != 0 {
				access |= windows.GENERIC_WRITE
				creation = windows.OPEN_ALWAYS
				if mode&4 != 0 || mode&8 != 0 {
					flags |= windows.FILE_FLAG_WRITE_THROUGH
				}
			}
			return openFile(t, a, access, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE, creation, flags, false)
		},
		"java/io/RandomAccessFile.read0()I":           readByte,
		"java/io/RandomAccessFile.readBytes0([BII)I":  readBytes,
		"java/io/RandomAccessFile.write0(I)V":         func(t *vm.Thread, a vm.Args) uint64 { return writeAll(t, a.Ref(0), []byte{byte(a.Int(1))}) },
		"java/io/RandomAccessFile.writeBytes0([BII)V": writeBytes,
		"java/io/RandomAccessFile.getFilePointer()J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := seekFile(t, handleOf(t, fdOf(t, a.Ref(0))), 0, windows.FILE_CURRENT)
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		"java/io/RandomAccessFile.seek0(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			_, err := seekFile(t, handleOf(t, fdOf(t, a.Ref(0))), a.Long(1), windows.FILE_BEGIN)
			if err != nil {
				return failed(t, err)
			}
			return 0
		},
		"java/io/RandomAccessFile.length0()J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := fileLen(t, handleOf(t, fdOf(t, a.Ref(0))))
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		"java/io/RandomAccessFile.setLength0(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			h := handleOf(t, fdOf(t, a.Ref(0)))
			at, err := seekFile(t, h, 0, windows.FILE_CURRENT)
			if err != nil {
				return failed(t, err)
			}
			if _, err = seekFile(t, h, a.Long(1), windows.FILE_BEGIN); err == nil {
				err = winCall(t, func() error { return windows.SetEndOfFile(h) })
			}
			if err == nil && at > a.Long(1) {
				_, err = seekFile(t, h, a.Long(1), windows.FILE_BEGIN)
			}
			if err != nil {
				return failed(t, err)
			}
			return 0
		},
	} {
		m.Register(n, f)
	}
}

// openQuery opens a path to look at it without reading or writing.
func openQuery(t *vm.Thread, p string) (windows.Handle, error) {
	return create(t, p, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
}

// filetimeToMillis turns a FILETIME into milliseconds since the epoch.
func filetimeToMillis(f windows.Filetime) int64 {
	return (int64(f.HighDateTime)<<32 | int64(f.LowDateTime) - 116444736000000000) / 10000
}

// millisToFiletime turns milliseconds since the epoch into a FILETIME.
func millisToFiletime(n int64) windows.Filetime {
	v := uint64(n)*10000 + 116444736000000000
	return windows.Filetime{LowDateTime: uint32(v), HighDateTime: uint32(v >> 32)}
}

// findName is the name of one entry of a directory listing. A long path comes back whole, so the
// name is what is behind the last separator.
func findName(d *windows.Win32finddata) string {
	s := windows.UTF16ToString(d.FileName[:])
	if s == "." || s == ".." {
		return ""
	}
	if i := strings.LastIndexByte(s, '\\'); i >= 0 {
		return s[i+1:]
	}
	return s
}

// canonical makes a path absolute, without dots, and with the names as the file system has them, as far as there are such files.
func canonical(p string) (string, error) {
	full, err := windows.FullPath(strings.ReplaceAll(p, "/", `\`))
	if err != nil {
		return "", err
	}
	root := filepath.VolumeName(full)
	if len(root) == 2 {
		root = strings.ToUpper(root)
	}
	out, rest, found := root+`\`, strings.Trim(full[len(root):], `\`), true
	for _, name := range strings.Split(rest, `\`) {
		if name == "" {
			continue
		}
		next := strings.TrimSuffix(out, `\`) + `\` + name
		if found {
			var d windows.Win32finddata
			w, err := sysPath(next)
			if err != nil {
				return "", err
			}
			h, err := windows.FindFirstFile(w, &d)
			if found = err == nil; found {
				windows.FindClose(h)
				next = strings.TrimSuffix(out, `\`) + `\` + windows.UTF16ToString(d.FileName[:])
			}
		}
		out = next
	}
	return out, nil
}

func registerFileSystem(m *vm.VM) {
	for n, f := range map[string]vm.Native{
		"java/io/WinNTFileSystem.canonicalize0(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			p, c := t.VM.Text(a.Ref(1)), ""
			if err := winCall(t, func() (e error) { c, e = canonical(p); return e }); err != nil {
				return failed(t, err)
			}
			return uint64(t.NewString(c))
		},

		"java/io/WinNTFileSystem.checkAccess0(Ljava/io/File;I)Z": func(t *vm.Thread, a vm.Args) uint64 {
			// The bits of java.io.File: 4 to read, 2 to write, 1 to run or to enter.
			p, mode := pathOf(t, a.Ref(1)), a.Int(2)
			w, err := sysPath(p)
			if err != nil {
				return 0
			}
			attrs, err := windows.GetFileAttributes(w)
			if err != nil {
				return 0
			}
			if mode == 0 {
				return 1
			}
			dir := attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0
			share := uint32(windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE)
			if mode&4 != 0 {
				flags := uint32(0)
				if dir {
					flags |= windows.FILE_FLAG_BACKUP_SEMANTICS
				}
				if _, e := create(t, p, windows.GENERIC_READ, share, windows.OPEN_EXISTING, flags); e != nil {
					return 0
				}
			}
			if mode&2 != 0 && !dir {
				if _, e := create(t, p, windows.GENERIC_WRITE, share, windows.OPEN_EXISTING, 0); e != nil {
					return 0
				}
			}
			if mode&1 != 0 && dir {
				if h, e := create(t, p, windows.FILE_LIST_DIRECTORY, share, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS); e == nil {
					windows.CloseHandle(h)
				} else {
					return 0
				}
			}
			return 1
		},
		"java/io/WinNTFileSystem.createDirectory0(Ljava/io/File;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			w, err := sysPath(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			return vm.Bool(winCall(t, func() error { return windows.CreateDirectory(w, nil) }) == nil)
		},
		"java/io/WinNTFileSystem.createFileExclusively0(Ljava/lang/String;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			h, err := create(t, t.VM.Text(a.Ref(1)), windows.GENERIC_WRITE, 0, windows.CREATE_NEW, 0)
			if err == windows.ERROR_FILE_EXISTS || err == windows.ERROR_ALREADY_EXISTS {
				return 0
			}
			if err != nil {
				return failed(t, err)
			}
			return closeHandle(t, h) | 1
		},
		"java/io/WinNTFileSystem.delete0(Ljava/io/File;Z)Z": func(t *vm.Thread, a vm.Args) uint64 {
			w, err := sysPath(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			if winCall(t, func() error { return windows.DeleteFile(w) }) == nil {
				return 1
			}
			return vm.Bool(winCall(t, func() error { return windows.RemoveDirectory(w) }) == nil)
		},
		"java/io/WinNTFileSystem.getBooleanAttributes0(Ljava/io/File;)I": func(t *vm.Thread, a vm.Args) uint64 {
			w, err := sysPath(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			attrs, err := windows.GetFileAttributes(w)
			if err != nil {
				return 0
			}
			if attrs&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
				return fileExists | fileDirectory
			}
			return fileExists | fileRegular
		},
		"java/io/WinNTFileSystem.getDriveDirectory(I)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			// Each drive has a current folder. 1 is A:.
			p, err := windows.FullPath(string(rune('A'+a.Int(1)-1)) + ":.")
			if err != nil || len(p) < 2 {
				return 0
			}
			return uint64(t.NewString(p[2:]))
		},

		"java/io/WinNTFileSystem.getFinalPath0(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			h, err := openQuery(t, t.VM.Text(a.Ref(1)))
			if err != nil {
				return failed(t, err)
			}
			buf := make([]uint16, 1<<14)
			var count uint32
			err = winCall(t, func() error {
				n, e := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
				count = n
				return e
			})
			winCall(t, func() error { return windows.CloseHandle(h) })
			if err != nil || count == 0 {
				return 0
			}
			s := windows.UTF16ToString(buf[:count])
			if u, ok := strings.CutPrefix(s, `\\?\UNC\`); ok {
				s = `\\` + u
			}
			s = strings.TrimPrefix(s, `\\?\`)
			return uint64(t.NewString(s))
		},
		"java/io/WinNTFileSystem.getLastModifiedTime0(Ljava/io/File;)J": func(t *vm.Thread, a vm.Args) uint64 {
			h, err := openQuery(t, pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			var wt windows.Filetime
			err = winCall(t, func() error {
				e := windows.GetFileTime(h, nil, nil, &wt)
				windows.CloseHandle(h)
				return e
			})
			if err != nil {
				return 0
			}
			return vm.Long(filetimeToMillis(wt))
		},
		"java/io/WinNTFileSystem.getLength0(Ljava/io/File;)J": func(t *vm.Thread, a vm.Args) uint64 {
			h, err := openQuery(t, pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			size, err := fileLen(t, h)
			winCall(t, func() error { return windows.CloseHandle(h) })
			if err != nil {
				return 0
			}
			return vm.Long(size)
		},
		"java/io/WinNTFileSystem.getNameMax0(Ljava/lang/String;)I": func(*vm.Thread, vm.Args) uint64 { return 255 },
		"java/io/WinNTFileSystem.getSpace0(Ljava/io/File;I)J": func(t *vm.Thread, a vm.Args) uint64 {
			w, err := sysPath(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			var avail, total, free uint64
			if err = winCall(t, func() error { return windows.GetDiskFreeSpaceEx(w, &avail, &total, &free) }); err != nil {
				return 0
			}
			if d := int(a.Int(2)); d < 0 || d > 2 {
				return 0
			}
			return []uint64{total, free, avail}[int(a.Int(2))]
		},
		"java/io/WinNTFileSystem.list0(Ljava/io/File;)[Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			p := strings.TrimRight(pathOf(t, a.Ref(1)), `\`) + `\*`
			w, err := sysPath(p)
			if err != nil {
				return 0
			}
			var names []string
			err = winCall(t, func() error {
				var data windows.Win32finddata
				h, e := windows.FindFirstFile(w, &data)
				if e != nil || h == windows.InvalidHandle {
					var n windows.Errno
					if errors.As(e, &n) && (n == windows.ERROR_FILE_NOT_FOUND || n == windows.ERROR_PATH_NOT_FOUND) {
						return nil
					}
					if e == nil {
						return windows.ERROR_FILE_NOT_FOUND
					}
					return e
				}
				defer windows.FindClose(h)
				for {
					if name := findName(&data); name != "" {
						names = append(names, name)
					}
					e := windows.FindNextFile(h, &data)
					var noMore windows.Errno
					if errors.As(e, &noMore) && noMore == windows.ERROR_NO_MORE_FILES {
						return nil
					}
					if e != nil {
						return e
					}
				}
			})
			if err != nil {
				return 0
			}
			return uint64(newStrings(t, names))
		},
		"java/io/WinNTFileSystem.listRoots0()I": func(*vm.Thread, vm.Args) uint64 {
			m, err := windows.GetLogicalDrives()
			if err != nil {
				return 0
			}
			n := 0
			for ; m != 0; m >>= 1 {
				n += int(m & 1)
			}
			return vm.Int(int32(n))
		},
		"java/io/WinNTFileSystem.rename0(Ljava/io/File;Ljava/io/File;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			from, err := sysPath(pathOf(t, a.Ref(1)))
			if err != nil {
				return 0
			}
			to, err := sysPath(pathOf(t, a.Ref(2)))
			if err != nil {
				return 0
			}
			return vm.Bool(winCall(t, func() error { return windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING) }) == nil)
		},
		"java/io/WinNTFileSystem.setLastModifiedTime0(Ljava/io/File;J)Z": func(t *vm.Thread, a vm.Args) uint64 {
			h, err := create(t, pathOf(t, a.Ref(1)), windows.FILE_WRITE_ATTRIBUTES, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS)
			if err != nil {
				return 0
			}
			defer windows.CloseHandle(h)
			ft := millisToFiletime(a.Long(2))
			return vm.Bool(winCall(t, func() error { return windows.SetFileTime(h, nil, nil, &ft) }) == nil)
		},

		// The system knows only files that nobody may write to. Everybody may read and run them, which cannot be taken away.
		"java/io/WinNTFileSystem.setPermission0(Ljava/io/File;IZZ)Z": func(t *vm.Thread, a vm.Args) uint64 {
			const write = 2
			if a.Int(2)&write == 0 {
				return vm.Bool(a.Bool(3))
			}
			return vm.Bool(readOnly(t, pathOf(t, a.Ref(1)), !a.Bool(3)))
		},
		"java/io/WinNTFileSystem.setReadOnly0(Ljava/io/File;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Bool(readOnly(t, pathOf(t, a.Ref(1)), true))
		},
	} {
		m.Register(n, f)
	}
}

// readOnly sets or clears the attribute of a file. Folders have another meaning for it.
func readOnly(t *vm.Thread, path string, on bool) bool {
	w, err := sysPath(path)
	if err != nil {
		return false
	}
	return winCall(t, func() error {
		x, err := windows.GetFileAttributes(w)
		if err != nil {
			return err
		}
		if x&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
			return windows.ERROR_ACCESS_DENIED
		}
		if x &^= windows.FILE_ATTRIBUTE_READONLY; on {
			x |= windows.FILE_ATTRIBUTE_READONLY
		}
		return windows.SetFileAttributes(w, x)
	}) == nil
}

func registerMisc(m *vm.VM) {
	for n, f := range map[string]vm.Native{
		"java/io/Console.istty()Z": func(*vm.Thread, vm.Args) uint64 {
			var mode uint32
			return vm.Bool(windows.GetConsoleMode(stdHandle(0), &mode) == nil)
		},
		"jdk/internal/io/JdkConsoleImpl.echo(Z)Z": func(t *vm.Thread, a vm.Args) uint64 {
			h, mode := stdHandle(0), uint32(0)
			if windows.GetConsoleMode(h, &mode) == nil { // the console reads characters, not bytes
				var c uint16
				var n uint32
				ok := winCall(t, func() error { return windows.ReadConsole(h, &c, 1, &n, nil) }) == nil && n == 1
				if ok && a.Bool(0) {
					var w uint32
					winCall(t, func() error { return windows.WriteConsole(stdHandle(1), &c, 1, &w, nil) })
				}
				return vm.Bool(ok)
			}
			var b [1]byte
			n, err := readFD(t, h, b[:])
			if err != nil {
				return 0
			}
			if a.Bool(0) && n > 0 {
				writeFD(t, stdHandle(1), b[:n])
			}
			return vm.Bool(n > 0)
		},
		"java/lang/ProcessEnvironment.environmentBlock()Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 {
			var s strings.Builder
			err := winCall(t, func() error {
				p, e := windows.GetEnvironmentStrings()
				if e != nil {
					return e
				}
				for q := unsafe.Pointer(p); ; {
					u := unsafe.Slice((*uint16)(q), 1<<16)
					n := 0
					for u[n] != 0 {
						n++
					}
					if n == 0 {
						break
					}
					s.WriteString(windows.UTF16ToString(u[:n]))
					s.WriteByte(0)
					q = unsafe.Add(q, 2*(n+1))
				}
				return nil
			})
			if err != nil {
				return 0
			}
			s.WriteByte(0)
			return uint64(t.NewString(s.String()))
		},
		"java/lang/ProcessHandleImpl.getCurrentPid0()J": func(*vm.Thread, vm.Args) uint64 {
			return vm.Long(int64(windows.GetCurrentProcessId()))
		},
		"jdk/internal/util/EnvUtils.getEnvVar(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			if v, ok := os.LookupEnv(t.VM.Text(a.Ref(0))); ok {
				return uint64(t.NewString(v))
			}
			return 0
		},
		"jdk/internal/vm/ForeignLinkerSupport.isSupported0()Z": func(*vm.Thread, vm.Args) uint64 { return 0 },
		"sun/io/Win32ErrorMode.setErrorMode(J)J": func(_ *vm.Thread, a vm.Args) uint64 {
			return vm.Long(int64(windows.SetErrorMode(uint32(a.Long(0)))))
		},
		"sun/security/provider/NativeSeedGenerator.nativeGenerateSeed([B)Z": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Ref(0) != 0 {
				rand.Read(t.VM.Bytes(a.Ref(0)))
			}
			return 1
		},
	} {
		m.Register(n, f)
	}
}

// rawHandle is the handle of a descriptor of the channels: files keep it in the handle field,
// pipes and sockets in the number of the fd field.
func rawHandle(t *vm.Thread, d vm.Ref) windows.Handle {
	m := t.VM
	o := m.ClassOf(d)
	if h := windows.Handle(uint64(m.Long(d, o.FindField("handle", "J").Offset))); valid(h) {
		return h
	}
	fd := m.Int(d, o.FindField("fd", "I").Offset)
	if fd < 0 {
		return 0
	}
	return windows.Handle(uintptr(uint32(fd)))
}

// count turns the result of a read or a write into what the channels expect.
func count(t *vm.Thread, n int, err error, reading bool) uint64 {
	switch {
	case err == nil:
		if n == 0 && reading {
			return vm.Long(ioEOF)
		}
		return vm.Long(int64(n))
	case err == windows.ERROR_BROKEN_PIPE, err == windows.ERROR_NO_DATA:
		if reading {
			return vm.Long(ioEOF)
		}
		return failed(t, err)
	}
	return failed(t, err)
}

// at runs f with the position of a handle somewhere else, and puts it back. The channel lets only one thread do that at a time.
func at(t *vm.Thread, h windows.Handle, pos int64, f func() (int, error)) (int, error) {
	if pos < 0 {
		return f()
	}
	old, err := seekFile(t, h, 0, windows.FILE_CURRENT)
	if err == nil {
		_, err = seekFile(t, h, pos, windows.FILE_BEGIN)
	}
	if err != nil {
		return 0, err
	}
	n, err := f()
	if _, e := seekFile(t, h, old, windows.FILE_BEGIN); err == nil {
		err = e
	}
	return n, err
}

// readAt reads at a position, or at that of the handle when pos is -1.
func readAt(t *vm.Thread, h windows.Handle, pos int64, b []byte) (int, error) {
	if len(b) == 0 {
		return 0, nil
	}
	return at(t, h, pos, func() (int, error) {
		var done uint32
		err := winCall(t, func() error { return windows.ReadFile(h, b, &done, nil) })
		return int(done), err
	})
}

// writeAt writes all of b at a position, or at that of the handle when pos is -1.
func writeAt(t *vm.Thread, h windows.Handle, pos int64, b []byte) (int, error) {
	return at(t, h, pos, func() (int, error) {
		if err := writeFD(t, h, b); err != nil {
			return 0, err
		}
		return len(b), nil
	})
}

// pieces reads an array of pairs of an address and a length, 16 bytes each.
func pieces(t *vm.Thread, a int64, n int32) [][]byte {
	l := make([][]byte, n)
	for i := range l {
		p := t.VM.Pointer(a + int64(i)*16)
		l[i] = memory(t, 0, *(*int64)(p), *(*int64)(unsafe.Add(p, 8)))
	}
	return l
}

// mappings keeps the handle of a file mapping until unmap0 closes it.
var mappings sync.Map // by address

// getSystemInfoProc reads the SYSTEM_INFO of the machine, which starts with the fields
// wProcessorArchitecture, wReserved, dwPageSize and then the two addresses.
var getSystemInfoProc = windows.NewLazySystemDLL("kernel32.dll").NewProc("GetSystemInfo")

// allocationGranularity is how far the addresses of a mapping have to be apart.
func allocationGranularity() uint32 {
	var si [64]byte
	getSystemInfoProc.Call(uintptr(unsafe.Pointer(&si[0])))
	return *(*uint32)(unsafe.Add(unsafe.Pointer(&si[0]), 40)) // dwAllocationGranularity
}

func registerDispatch(m *vm.VM) {
	const d = "sun/nio/ch/FileDispatcherImpl."
	const i = "sun/nio/ch/IOUtil."
	for n, f := range map[string]vm.Native{
		d + "available0(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			h := rawHandle(t, a.Ref(0))
			kind, err := windows.GetFileType(h)
			if err != nil {
				return 0
			}
			switch kind {
			case windows.FILE_TYPE_DISK:
				size, err := fileLen(t, h)
				if err != nil {
					return 0
				}
				at, err := seekFile(t, h, 0, windows.FILE_CURRENT)
				if err != nil {
					return 0
				}
				return vm.Int(int32(min(max(0, size-at), 1<<31-1)))
			case windows.FILE_TYPE_PIPE:
				var avail uint32
				ok := winCall(t, func() error {
					r, _, _ := peekNamedPipe.Call(uintptr(h), 0, 0, uintptr(unsafe.Pointer(&avail)), 0, 0)
					if r == 0 {
						return windows.GetLastError()
					}
					return nil
				})
				if ok != nil {
					return 0
				}
				return vm.Int(int32(avail))
			}
			return 0
		},
		d + "close0(Ljava/io/FileDescriptor;)V": func(t *vm.Thread, a vm.Args) uint64 {
			return closeDesc(t, a.Ref(0))
		},
		d + "duplicateHandle(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			var dst windows.Handle
			err := winCall(t, func() error {
				return windows.DuplicateHandle(windows.CurrentProcess(), windows.Handle(uint64(a.Long(0))), windows.CurrentProcess(), &dst, 0, true, windows.DUPLICATE_SAME_ACCESS)
			})
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(int64(dst))
		},
		d + "force0(Ljava/io/FileDescriptor;Z)I": func(t *vm.Thread, a vm.Args) uint64 {
			if err := winCall(t, func() error { return windows.FlushFileBuffers(rawHandle(t, a.Ref(0))) }); err != nil {
				return failed(t, err)
			}
			return 0
		},
		d + "isOther0(Ljava/io/FileDescriptor;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			kind, err := windows.GetFileType(rawHandle(t, a.Ref(0)))
			return vm.Bool(err == nil && kind != windows.FILE_TYPE_DISK)
		},
		d + "lock0(Ljava/io/FileDescriptor;ZJJZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			var flags uint32
			if !a.Bool(6) { // not shared
				flags |= windows.LOCKFILE_EXCLUSIVE_LOCK
			}
			if !a.Bool(1) {
				flags |= windows.LOCKFILE_FAIL_IMMEDIATELY
			}
			h, at, size := rawHandle(t, a.Ref(0)), a.Long(2), a.Long(4)
			ov := windows.Overlapped{Offset: uint32(at), OffsetHigh: uint32(at >> 32)}
			err := winCall(t, func() error { return windows.LockFileEx(h, flags, 0, uint32(size), uint32(size>>32), &ov) })
			if err == windows.ERROR_LOCK_VIOLATION {
				return vm.Int(-1) // the lock would block
			}
			if err != nil {
				return failed(t, err)
			}
			return 0
		},

		d + "map0(Ljava/io/FileDescriptor;IJJZ)J": func(t *vm.Thread, a vm.Args) uint64 {
			prot, access := uint32(windows.PAGE_READONLY), uint32(windows.FILE_MAP_READ)
			switch a.Int(1) { // read only, read and write, private copy
			case 1:
				prot, access = windows.PAGE_READWRITE, windows.FILE_MAP_READ|windows.FILE_MAP_WRITE
			case 2:
				prot, access = windows.PAGE_WRITECOPY, windows.FILE_MAP_READ|windows.FILE_MAP_COPY
			}
			h, off, size := rawHandle(t, a.Ref(0)), a.Long(2), a.Long(4)
			var mh windows.Handle
			var mapped uintptr
			err := winCall(t, func() error {
				var e error
				mh, e = windows.CreateFileMapping(h, nil, prot, 0, 0, nil) // as large as the file
				if e != nil {
					return e
				}
				mapped, e = windows.MapViewOfFile(mh, access, uint32(off>>32), uint32(off), uintptr(size))
				if e != nil {
					windows.CloseHandle(mh)
					return e
				}
				return nil
			})
			if err != nil {
				if err == windows.ERROR_NOT_ENOUGH_MEMORY {
					t.Throw("java/lang/OutOfMemoryError", "Map failed")
					return 0
				}
				return failed(t, err)
			}
			mappings.Store(mapped, mh) // unmap0 closes it
			return vm.Long(int64(mapped))
		},
		d + "allocationGranularity0()J": func(*vm.Thread, vm.Args) uint64 { return vm.Long(int64(allocationGranularity())) },
		"sun/nio/ch/FileKey.init(Ljava/io/FileDescriptor;[I)V": func(t *vm.Thread, a vm.Args) uint64 {
			h := rawHandle(t, a.Ref(0))
			var i windows.ByHandleFileInformation
			if err := winCall(t, func() error { return windows.GetFileInformationByHandle(h, &i) }); err != nil {
				return failed(t, err)
			}
			copy(t.VM.Ints(a.Ref(1)), []int32{int32(i.VolumeSerialNumber), int32(i.FileIndexHigh), int32(i.FileIndexLow)})
			return 0
		},
		d + "maxDirectTransferSize0()I": func(*vm.Thread, vm.Args) uint64 { return vm.Int(1<<31 - 1) },
		d + "pread0(Ljava/io/FileDescriptor;JIJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			b := memory(t, 0, a.Long(1), int64(a.Int(3)))
			n, err := readAt(t, rawHandle(t, a.Ref(0)), a.Long(4), b)
			return count(t, n, err, len(b) > 0)
		},

		d + "pwrite0(Ljava/io/FileDescriptor;JIJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := writeAt(t, rawHandle(t, a.Ref(0)), a.Long(4), memory(t, 0, a.Long(1), int64(a.Int(3))))
			return count(t, n, err, false)
		},

		d + "read0(Ljava/io/FileDescriptor;JI)I": func(t *vm.Thread, a vm.Args) uint64 {
			b := memory(t, 0, a.Long(1), int64(a.Int(3)))
			n, err := readAt(t, rawHandle(t, a.Ref(0)), -1, b)
			return count(t, n, err, len(b) > 0)
		},

		d + "readv0(Ljava/io/FileDescriptor;JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			h, total := rawHandle(t, a.Ref(0)), 0
			for _, b := range pieces(t, a.Long(1), a.Int(3)) {
				n, err := readAt(t, h, -1, b)
				if total += n; n < len(b) {
					if total > 0 {
						break
					}
					return count(t, 0, err, true)
				}
			}
			return vm.Long(int64(total))
		},

		d + "release0(Ljava/io/FileDescriptor;JJ)V": func(t *vm.Thread, a vm.Args) uint64 {
			h, at, size := rawHandle(t, a.Ref(0)), a.Long(1), a.Long(3)
			ov := windows.Overlapped{Offset: uint32(at), OffsetHigh: uint32(at >> 32)}
			err := winCall(t, func() error { return windows.UnlockFileEx(h, 0, uint32(size), uint32(size>>32), &ov) })
			if err != nil && err != windows.ERROR_NOT_LOCKED {
				return failed(t, err)
			}
			return 0
		},

		d + "seek0(Ljava/io/FileDescriptor;J)J": func(t *vm.Thread, a vm.Args) uint64 {
			to, whence := a.Long(1), uint32(windows.FILE_BEGIN)
			if to < 0 { // where are we
				to, whence = 0, windows.FILE_CURRENT
			}
			n, err := seekFile(t, rawHandle(t, a.Ref(0)), to, whence)
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		d + "setDirect0(Ljava/io/FileDescriptor;Ljava/nio/CharBuffer;)I": func(*vm.Thread, vm.Args) uint64 { return 1 },
		d + "size0(Ljava/io/FileDescriptor;)J": func(t *vm.Thread, a vm.Args) uint64 {
			n, err := fileLen(t, rawHandle(t, a.Ref(0)))
			if err != nil {
				return failed(t, err)
			}
			return vm.Long(n)
		},
		d + "transferTo0(Ljava/io/FileDescriptor;JJLjava/io/FileDescriptor;Z)J": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Long(-4) // not supported for these files: the library copies them itself
		},

		d + "truncate0(Ljava/io/FileDescriptor;J)I": func(t *vm.Thread, a vm.Args) uint64 {
			h, size := rawHandle(t, a.Ref(0)), a.Long(1)
			err := winCall(t, func() error { // the position stays
				return windows.SetFileInformationByHandle(h, windows.FileEndOfFileInfo, (*byte)(unsafe.Pointer(&size)), 8)
			})
			if err != nil {
				return failed(t, err)
			}
			return 0
		},

		d + "unmap0(JJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			addr := a.Long(0)
			mh, _ := mappings.Load(uintptr(addr))
			mappings.Delete(uintptr(addr))
			var err error
			if e := winCall(t, func() error { return windows.UnmapViewOfFile(uintptr(addr)) }); e != nil {
				err = e
			} else if mh != nil {
				err = winCall(t, func() error { return windows.CloseHandle(mh.(windows.Handle)) })
			}
			if err != nil {
				return failed(t, err)
			}
			return 0
		},
		d + "write0(Ljava/io/FileDescriptor;JIZ)I": func(t *vm.Thread, a vm.Args) uint64 {
			h := rawHandle(t, a.Ref(0))
			if a.Bool(4) { // append, so at the end of the file
				if _, err := seekFile(t, h, 0, windows.FILE_END); err != nil {
					return failed(t, err)
				}
			}
			n, err := writeAt(t, h, -1, memory(t, 0, a.Long(1), int64(a.Int(3))))
			return count(t, n, err, false)
		},

		d + "writev0(Ljava/io/FileDescriptor;JIZ)J": func(t *vm.Thread, a vm.Args) uint64 {
			h, total := rawHandle(t, a.Ref(0)), 0
			if a.Bool(4) {
				if _, err := seekFile(t, h, 0, windows.FILE_END); err != nil {
					return failed(t, err)
				}
			}
			for _, b := range pieces(t, a.Long(1), a.Int(3)) {
				n, err := writeAt(t, h, -1, b)
				if total += n; err != nil {
					return count(t, total, err, false)
				}
			}
			return vm.Long(int64(total))
		},

		i + "configureBlocking(Ljava/io/FileDescriptor;Z)V": func(t *vm.Thread, a vm.Args) uint64 {
			if valid(handleOf(t, a.Ref(0))) {
				return 0 // a file
			}
			if err := setBlocking(rawHandle(t, a.Ref(0)), a.Bool(1)); err != nil {
				return failed(t, err)
			}
			return 0
		},
		i + "drain(I)Z": func(t *vm.Thread, a vm.Args) uint64 {
			h := windows.Handle(uintptr(uint32(a.Int(0))))
			var avail uint32
			ok := winCall(t, func() error {
				r, _, _ := peekNamedPipe.Call(uintptr(h), 0, 0, uintptr(unsafe.Pointer(&avail)), 0, 0)
				if r == 0 {
					return windows.GetLastError()
				}
				return nil
			})
			if ok != nil || avail == 0 {
				return vm.Bool(ok == nil)
			}
			var b [128]byte
			n, err := readAt(t, h, -1, b[:])
			return vm.Bool(err == nil && n > 0)
		},
		i + "drain1(I)I": func(t *vm.Thread, a vm.Args) uint64 {
			h := windows.Handle(uintptr(uint32(a.Int(0))))
			var avail uint32
			ok := winCall(t, func() error {
				r, _, _ := peekNamedPipe.Call(uintptr(h), 0, 0, uintptr(unsafe.Pointer(&avail)), 0, 0)
				if r == 0 {
					return windows.GetLastError()
				}
				return nil
			})
			if ok != nil {
				return vm.Int(ioInterrupted)
			}
			if avail == 0 {
				return 0
			}
			var b [1]byte
			n, err := readAt(t, h, -1, b[:])
			return count(t, n, err, true)
		},
		i + "fdLimit()I": func(*vm.Thread, vm.Args) uint64 { return vm.Int(2048) }, // the number the C library of the system allows
		i + "fdVal(Ljava/io/FileDescriptor;)I": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Int(t.VM.Int(a.Ref(0), t.VM.ClassOf(a.Ref(0)).FindField("fd", "I").Offset))
		},
		i + "setfdVal(Ljava/io/FileDescriptor;I)V": func(t *vm.Thread, a vm.Args) uint64 {
			t.VM.SetInt(a.Ref(0), t.VM.ClassOf(a.Ref(0)).FindField("fd", "I").Offset, a.Int(1))
			return 0
		},
		i + "iovMax()I":    func(*vm.Thread, vm.Args) uint64 { return 16 },
		i + "writevMax()J": func(*vm.Thread, vm.Args) uint64 { return vm.Long(1<<31 - 1) },
		i + "makePipe(Z)J": func(t *vm.Thread, a vm.Args) uint64 {
			var r, w windows.Handle
			if err := winCall(t, func() error { return windows.CreatePipe(&r, &w, nil, 0) }); err != nil {
				return failed(t, err)
			}
			return uint64(uintptr(r))<<32 | uint64(uintptr(w))
		},
		i + "randomBytes([B)Z": func(t *vm.Thread, a vm.Args) uint64 { rand.Read(t.VM.Bytes(a.Ref(0))); return 1 },
		i + "write1(IB)I": func(t *vm.Thread, a vm.Args) uint64 {
			if err := writeFD(t, windows.Handle(uintptr(uint32(a.Int(0)))), []byte{byte(a.Int(1))}); err != nil {
				return failed(t, err)
			}
			return vm.Int(1)
		},
	} {
		m.Register(n, f)
	}
}
