package native

import (
	"runtime"
	"unsafe"

	"golang.org/x/sys/windows"

	"github.com/sirin-interact/gopher/roma/vm"
)

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	advapi32 = windows.NewLazySystemDLL("advapi32.dll")
)

// windowsError throws the exception that the file system classes translate.
func windowsError(t *vm.Thread, err windows.Errno) uint64 {
	c := t.LoadClass(t.VM.Boot, "sun/nio/fs/WindowsException")
	if c == nil {
		return 0
	}
	if e := t.Construct(c, "(I)V", uint64(err)); e != 0 {
		t.ThrowRef(e)
	}
	return 0
}

// outOf is an address that Java code has, for a call of the system.
func outOf(t *vm.Thread, a int64) uintptr {
	if a == 0 {
		return 0
	}
	return uintptr(t.VM.Pointer(a))
}

// calls a function of the system beside which the collector may run. The arguments must not be in objects.
//
//go:uintptrescapes
func calls(t *vm.Thread, p *windows.LazyProc, args ...uintptr) (r uintptr, err windows.Errno) {
	t.Block(func() {
		var e error
		r, _, e = p.Call(args...)
		err, _ = e.(windows.Errno)
	})
	return r, err
}

func bit(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// wide reads the text that ends with a zero at an address of the process.
func wide(p unsafe.Pointer) string {
	if p == nil {
		return ""
	}
	return windows.UTF16PtrToString((*uint16)(p))
}

// fields sets the fields of an object that a method gives back more than one thing in.
func fields(t *vm.Thread, o vm.Ref, values map[string]any) {
	c := t.VM.ClassOf(o)
	for name, v := range values {
		switch v := v.(type) {
		case int32:
			t.VM.SetInt(o, c.FindField(name, "I").Offset, v)
		case int64:
			t.VM.SetLong(o, c.FindField(name, "J").Offset, v)
		case string:
			if s := t.NewString(v); s != 0 {
				t.VM.SetRef(o, c.FindField(name, "Ljava/lang/String;").Offset, s)
			}
		}
	}
}

func registerNIO(m *vm.VM) {
	const d = "sun/nio/fs/WindowsNativeDispatcher."
	k := func(name string) *windows.LazyProc { return kernel32.NewProc(name) }
	s := func(name string) *windows.LazyProc { return advapi32.NewProc(name) }
	// simple is a method that is one call, which has failed when it returns 0. The arguments come from the shape: a handle or another number of
	// 64 bits (h), an address (p), an int (i), a boolean (z).
	simple := func(shape string, p *windows.LazyProc, more func([]uintptr) []uintptr) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			args, at := make([]uintptr, 0, 8), 0
			for _, x := range shape {
				switch x {
				case 'h':
					args = append(args, uintptr(a.Long(at)))
					at += 2
				case 'p':
					args = append(args, outOf(t, a.Long(at)))
					at += 2
				case 'i':
					args = append(args, uintptr(uint32(a.Int(at))))
					at++
				case 'z':
					args = append(args, bit(a.Bool(at)))
					at++
				}
			}
			if more != nil {
				args = more(args)
			}
			r, err := calls(t, p, args...)
			if r == 0 {
				return windowsError(t, err)
			}
			return vm.Long(int64(r))
		}
	}
	// opened is the same for what returns a handle, which is -1 when it has failed.
	opened := func(t *vm.Thread, r uintptr, err windows.Errno) uint64 {
		if r == ^uintptr(0) {
			return windowsError(t, err)
		}
		return vm.Long(int64(r))
	}
	// text calls a function that fills a buffer with a text and returns its length, or what it would need.
	text := func(t *vm.Thread, p *windows.LazyProc, args func(buf uintptr, n uintptr) []uintptr) uint64 {
		for n := 300; ; {
			b := make([]uint16, n)
			r, err := calls(t, p, args(uintptr(unsafe.Pointer(&b[0])), uintptr(n))...)
			if r == 0 {
				return windowsError(t, err)
			}
			if int(r) < n {
				return uint64(t.NewString(windows.UTF16ToString(b[:r])))
			}
			n = int(r) + 1
		}
	}
	// sized calls a function that needs a buffer of some size, which it tells when the one that it gets is too small.
	sized := func(t *vm.Thread, needed *uint32, r uintptr, err windows.Errno) uint64 {
		if r == 0 && err != windows.ERROR_INSUFFICIENT_BUFFER {
			return windowsError(t, err)
		}
		return vm.Int(int32(*needed))
	}
	getAttributes, findFirst, findNext := k("GetFileAttributesW"), k("FindFirstFileW"), k("FindNextFileW")

	for n, f := range map[string]vm.Native{
		"initIDs()V": func(*vm.Thread, vm.Args) uint64 { return 0 },

		"CreateFile0(JIIJII)J": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := calls(t, k("CreateFileW"), outOf(t, a.Long(0)), uintptr(uint32(a.Int(2))), uintptr(uint32(a.Int(3))), outOf(t, a.Long(4)), uintptr(uint32(a.Int(6))), uintptr(uint32(a.Int(7))), 0)
			return opened(t, r, err)
		},
		"CloseHandle(J)V":         func(t *vm.Thread, a vm.Args) uint64 { calls(t, k("CloseHandle"), uintptr(a.Long(0))); return 0 },
		"DeleteFile0(J)V":         simple("p", k("DeleteFileW"), nil),
		"CreateDirectory0(JJ)V":   simple("pp", k("CreateDirectoryW"), nil),
		"RemoveDirectory0(J)V":    simple("p", k("RemoveDirectoryW"), nil),
		"MoveFileEx0(JJI)V":       simple("ppi", k("MoveFileExW"), nil),
		"CreateHardLink0(JJ)V":    simple("pp", k("CreateHardLinkW"), func(a []uintptr) []uintptr { return append(a, 0) }),
		"SetFileAttributes0(JI)V": simple("pi", k("SetFileAttributesW"), nil),
		"GetFileAttributesEx0(JJ)V": simple("pp", k("GetFileAttributesExW"), func(a []uintptr) []uintptr {
			return []uintptr{a[0], 0, a[1]}
		}),
		"GetFileInformationByHandle0(JJ)V": simple("hp", k("GetFileInformationByHandle"), nil),
		"SetEndOfFile(J)V":                 simple("h", k("SetEndOfFile"), nil),
		"CopyFileEx0(JJIJ)V": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := calls(t, k("CopyFileExW"), outOf(t, a.Long(0)), outOf(t, a.Long(2)), 0, 0, outOf(t, a.Long(5)), uintptr(uint32(a.Int(4))))
			if r == 0 {
				return windowsError(t, err)
			}
			return 0
		},
		"CreateSymbolicLink0(JJI)V": func(t *vm.Thread, a vm.Args) uint64 {
			if r, err := calls(t, k("CreateSymbolicLinkW"), outOf(t, a.Long(0)), outOf(t, a.Long(2)), uintptr(uint32(a.Int(4)))); r&0xff == 0 {
				return windowsError(t, err)
			}
			return 0
		},
		"GetFileAttributes0(J)I": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := calls(t, getAttributes, outOf(t, a.Long(0)))
			if uint32(r) == windows.INVALID_FILE_ATTRIBUTES {
				return windowsError(t, err)
			}
			return vm.Int(int32(r))
		},
		"SetFileTime0(JJJJ)V": func(t *vm.Thread, a vm.Args) uint64 {
			times := new([3]int64) // not on the stack, which may move
			args := []uintptr{uintptr(a.Long(0)), 0, 0, 0}
			for i := range times {
				if times[i] = a.Long(2 + 2*i); times[i] != 0 {
					args[1+i] = uintptr(unsafe.Pointer(&times[i]))
				}
			}
			r, err := calls(t, k("SetFileTime"), args...)
			runtime.KeepAlive(times)
			if r == 0 {
				return windowsError(t, err)
			}
			return 0
		},
		"GetFileSizeEx(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			var n int64
			if r, err := calls(t, k("GetFileSizeEx"), uintptr(a.Long(0)), uintptr(unsafe.Pointer(&n))); r == 0 {
				return windowsError(t, err)
			}
			return vm.Long(n)
		},
		"DeviceIoControlSetSparse(J)V": func(t *vm.Thread, a vm.Args) uint64 {
			var n uint32
			if r, err := calls(t, k("DeviceIoControl"), uintptr(a.Long(0)), windows.FSCTL_SET_SPARSE, 0, 0, 0, 0, uintptr(unsafe.Pointer(&n)), 0); r == 0 {
				return windowsError(t, err)
			}
			return 0
		},
		"DeviceIoControlGetReparsePoint(JJI)V": func(t *vm.Thread, a vm.Args) uint64 {
			var n uint32
			if r, err := calls(t, k("DeviceIoControl"), uintptr(a.Long(0)), windows.FSCTL_GET_REPARSE_POINT, 0, 0, outOf(t, a.Long(2)), uintptr(uint32(a.Int(4))), uintptr(unsafe.Pointer(&n)), 0); r == 0 {
				return windowsError(t, err)
			}
			return 0
		},

		"FindFirstFile0(JLsun/nio/fs/WindowsNativeDispatcher$FirstFile;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var x findData
			r, err := calls(t, findFirst, outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&x)))
			if r == ^uintptr(0) {
				return windowsError(t, err)
			}
			fields(t, a.Ref(2), map[string]any{"handle": int64(r), "name": windows.UTF16ToString(x.name[:]), "attributes": int32(x.attributes)})
			return 0
		},
		"FindFirstFile1(JJ)J": func(t *vm.Thread, a vm.Args) uint64 {
			r, err := calls(t, findFirst, outOf(t, a.Long(0)), outOf(t, a.Long(2)))
			return opened(t, r, err)
		},
		"FindNextFile0(JJ)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			if r, err := calls(t, findNext, uintptr(a.Long(0)), outOf(t, a.Long(2))); r == 0 {
				if err == windows.ERROR_NO_MORE_FILES {
					return 0
				}
				return windowsError(t, err)
			}
			x := (*findData)(t.VM.Pointer(a.Long(2)))
			return uint64(t.NewString(windows.UTF16ToString(x.name[:])))
		},
		"FindFirstStream0(JLsun/nio/fs/WindowsNativeDispatcher$FirstStream;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var x streamData
			r, err := calls(t, k("FindFirstStreamW"), outOf(t, a.Long(0)), 0, uintptr(unsafe.Pointer(&x)), 0)
			if r == ^uintptr(0) && err != windows.ERROR_HANDLE_EOF { // which says that there are none
				return windowsError(t, err)
			}
			fields(t, a.Ref(2), map[string]any{"handle": int64(r)})
			if r != ^uintptr(0) {
				fields(t, a.Ref(2), map[string]any{"name": windows.UTF16ToString(x.name[:])})
			}
			return 0
		},
		"FindNextStream0(J)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			var x streamData
			if r, err := calls(t, k("FindNextStreamW"), uintptr(a.Long(0)), uintptr(unsafe.Pointer(&x))); r == 0 {
				if err == windows.ERROR_HANDLE_EOF {
					return 0
				}
				return windowsError(t, err)
			}
			return uint64(t.NewString(windows.UTF16ToString(x.name[:])))
		},
		"FindClose(J)V": simple("h", k("FindClose"), nil),

		"GetLogicalDrives()I": func(t *vm.Thread, _ vm.Args) uint64 {
			r, err := calls(t, k("GetLogicalDrives"))
			if r == 0 {
				return windowsError(t, err)
			}
			return vm.Int(int32(r))
		},
		"GetDriveType0(J)I": func(t *vm.Thread, a vm.Args) uint64 {
			r, _ := calls(t, k("GetDriveTypeW"), outOf(t, a.Long(0)))
			return vm.Int(int32(r))
		},
		"GetVolumeInformation0(JLsun/nio/fs/WindowsNativeDispatcher$VolumeInformation;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var name, system [261]uint16
			var serial, longest, flags uint32
			if r, err := calls(t, k("GetVolumeInformationW"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&name)), 261, uintptr(unsafe.Pointer(&serial)), uintptr(unsafe.Pointer(&longest)),
				uintptr(unsafe.Pointer(&flags)), uintptr(unsafe.Pointer(&system)), 261); r == 0 {
				return windowsError(t, err)
			}
			fields(t, a.Ref(2), map[string]any{"fileSystemName": windows.UTF16ToString(system[:]), "volumeName": windows.UTF16ToString(name[:]), "volumeSerialNumber": int32(serial), "flags": int32(flags)})
			return 0
		},
		"GetDiskFreeSpaceEx0(JLsun/nio/fs/WindowsNativeDispatcher$DiskFreeSpace;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var mine, all, free int64
			if r, err := calls(t, k("GetDiskFreeSpaceExW"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&mine)), uintptr(unsafe.Pointer(&all)), uintptr(unsafe.Pointer(&free))); r == 0 {
				return windowsError(t, err)
			}
			fields(t, a.Ref(2), map[string]any{"freeBytesAvailable": mine, "totalNumberOfBytes": all, "totalNumberOfFreeBytes": free})
			return 0
		},
		"GetDiskFreeSpace0(JLsun/nio/fs/WindowsNativeDispatcher$DiskFreeSpace;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var sectors, bytes, free, all uint32
			if r, err := calls(t, k("GetDiskFreeSpaceW"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&sectors)), uintptr(unsafe.Pointer(&bytes)), uintptr(unsafe.Pointer(&free)), uintptr(unsafe.Pointer(&all))); r == 0 {
				return windowsError(t, err)
			}
			fields(t, a.Ref(2), map[string]any{"bytesPerSector": int64(bytes)})
			return 0
		},
		"GetVolumePathName0(J)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			b := make([]uint16, 1<<15)
			if r, err := calls(t, k("GetVolumePathNameW"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&b[0])), uintptr(len(b))); r == 0 {
				return windowsError(t, err)
			}
			return uint64(t.NewString(windows.UTF16ToString(b)))
		},
		"GetFullPathName0(J)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			return text(t, k("GetFullPathNameW"), func(b, n uintptr) []uintptr { return []uintptr{outOf(t, a.Long(0)), n, b, 0} })
		},
		"GetFinalPathNameByHandle(J)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			return text(t, k("GetFinalPathNameByHandleW"), func(b, n uintptr) []uintptr { return []uintptr{uintptr(a.Long(0)), b, n, 0} })
		},
		"FormatMessage(I)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 { return uint64(t.NewString(reason(windows.Errno(a.Int(0))))) },
		"LocalFree(J)V":                      func(t *vm.Thread, a vm.Args) uint64 { calls(t, k("LocalFree"), outOf(t, a.Long(0))); return 0 },

		// Owners and rights.
		"GetFileSecurity0(JIJI)I": func(t *vm.Thread, a vm.Args) uint64 {
			var n uint32
			r, err := calls(t, s("GetFileSecurityW"), outOf(t, a.Long(0)), uintptr(uint32(a.Int(2))), outOf(t, a.Long(3)), uintptr(uint32(a.Int(5))), uintptr(unsafe.Pointer(&n)))
			return sized(t, &n, r, err)
		},
		"SetFileSecurity0(JIJ)V":           simple("pip", s("SetFileSecurityW"), nil),
		"InitializeSecurityDescriptor(J)V": simple("p", s("InitializeSecurityDescriptor"), func(a []uintptr) []uintptr { return append(a, 1) }),
		"InitializeAcl(JI)V":               simple("pi", s("InitializeAcl"), func(a []uintptr) []uintptr { return append(a, aclRevision) }),
		"SetSecurityDescriptorOwner(JJ)V":  simple("pp", s("SetSecurityDescriptorOwner"), func(a []uintptr) []uintptr { return append(a, 0) }),
		"SetSecurityDescriptorDacl(JJ)V": simple("pp", s("SetSecurityDescriptorDacl"), func(a []uintptr) []uintptr {
			return []uintptr{a[0], 1, a[1], 0}
		}),
		"GetSecurityDescriptorOwner(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			var owner uintptr
			var given uint32
			if r, err := calls(t, s("GetSecurityDescriptorOwner"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&owner)), uintptr(unsafe.Pointer(&given))); r == 0 {
				return windowsError(t, err)
			}
			return vm.Long(int64(owner))
		},
		"GetSecurityDescriptorDacl(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			var acl uintptr
			var there, given uint32
			if r, _ := calls(t, s("GetSecurityDescriptorDacl"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&there)), uintptr(unsafe.Pointer(&acl)), uintptr(unsafe.Pointer(&given))); r == 0 || there == 0 {
				return 0
			}
			return vm.Long(int64(acl))
		},
		"GetAclInformation0(JLsun/nio/fs/WindowsNativeDispatcher$AclInformation;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var x [3]uint32 // the number of entries, and bytes that are in use and free
			calls(t, s("GetAclInformation"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&x)), 12, 2)
			fields(t, a.Ref(2), map[string]any{"aceCount": int32(x[0])})
			return 0
		},
		"GetAce(JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			var ace uintptr
			calls(t, s("GetAce"), outOf(t, a.Long(0)), uintptr(uint32(a.Int(2))), uintptr(unsafe.Pointer(&ace)))
			return vm.Long(int64(ace))
		},
		"AddAccessAllowedAceEx(JIIJ)V": simple("piip", s("AddAccessAllowedAceEx"), func(a []uintptr) []uintptr { return []uintptr{a[0], aclRevision, a[1], a[2], a[3]} }),
		"AddAccessDeniedAceEx(JIIJ)V":  simple("piip", s("AddAccessDeniedAceEx"), func(a []uintptr) []uintptr { return []uintptr{a[0], aclRevision, a[1], a[2], a[3]} }),
		"GetLengthSid(J)I": func(t *vm.Thread, a vm.Args) uint64 {
			r, _ := calls(t, s("GetLengthSid"), outOf(t, a.Long(0)))
			return vm.Int(int32(r))
		},
		"LookupAccountSid0(JLsun/nio/fs/WindowsNativeDispatcher$Account;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var name, domain [256]uint16
			n, m, use := uint32(256), uint32(256), uint32(0)
			if r, err := calls(t, s("LookupAccountSidW"), 0, outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&name)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&domain)), uintptr(unsafe.Pointer(&m)),
				uintptr(unsafe.Pointer(&use))); r == 0 {
				return windowsError(t, err)
			}
			fields(t, a.Ref(2), map[string]any{"domain": windows.UTF16ToString(domain[:]), "name": windows.UTF16ToString(name[:]), "use": int32(use)})
			return 0
		},
		"LookupAccountName0(JJI)I": func(t *vm.Thread, a vm.Args) uint64 {
			var domain [256]uint16
			n, m, use := uint32(a.Int(4)), uint32(256), uint32(0)
			r, err := calls(t, s("LookupAccountNameW"), 0, outOf(t, a.Long(0)), outOf(t, a.Long(2)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&domain)), uintptr(unsafe.Pointer(&m)), uintptr(unsafe.Pointer(&use)))
			return sized(t, &n, r, err)
		},
		"ConvertSidToStringSid(J)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			var p unsafe.Pointer
			if r, err := calls(t, s("ConvertSidToStringSidW"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&p))); r == 0 {
				return windowsError(t, err)
			}
			defer windows.LocalFree(windows.Handle(uintptr(p)))
			return uint64(t.NewString(wide(p)))
		},
		"ConvertStringSidToSid0(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			var sid uintptr
			if r, err := calls(t, s("ConvertStringSidToSidW"), outOf(t, a.Long(0)), uintptr(unsafe.Pointer(&sid))); r == 0 {
				return windowsError(t, err)
			}
			return vm.Long(int64(sid))
		},

		// Tokens. A thread of Java is no thread of the system, so it cannot take other rights for a while: it goes on with those of the process.
		"GetCurrentProcess()J": func(*vm.Thread, vm.Args) uint64 { return vm.Long(-1) },
		"GetCurrentThread()J":  func(*vm.Thread, vm.Args) uint64 { return vm.Long(-2) },
		"OpenProcessToken(JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			var h uintptr
			if r, err := calls(t, s("OpenProcessToken"), uintptr(a.Long(0)), uintptr(uint32(a.Int(2))), uintptr(unsafe.Pointer(&h))); r == 0 {
				return windowsError(t, err)
			}
			return vm.Long(int64(h))
		},
		"OpenThreadToken(JIZ)J": func(*vm.Thread, vm.Args) uint64 { return 0 },
		"SetThreadToken(JJ)V":   func(*vm.Thread, vm.Args) uint64 { return 0 },
		"DuplicateTokenEx(JI)J": func(t *vm.Thread, a vm.Args) uint64 {
			var h uintptr
			if r, err := calls(t, s("DuplicateTokenEx"), uintptr(a.Long(0)), uintptr(uint32(a.Int(2))), 0, 2, 2, uintptr(unsafe.Pointer(&h))); r == 0 {
				return windowsError(t, err)
			}
			return vm.Long(int64(h))
		},
		"GetTokenInformation(JIJI)I": func(t *vm.Thread, a vm.Args) uint64 {
			var n uint32
			r, err := calls(t, s("GetTokenInformation"), uintptr(a.Long(0)), uintptr(uint32(a.Int(2))), outOf(t, a.Long(3)), uintptr(uint32(a.Int(5))), uintptr(unsafe.Pointer(&n)))
			return sized(t, &n, r, err)
		},
		"AdjustTokenPrivileges(JJI)V": func(t *vm.Thread, a vm.Args) uint64 {
			x := windows.Tokenprivileges{PrivilegeCount: 1}
			x.Privileges[0] = windows.LUIDAndAttributes{Luid: *(*windows.LUID)(t.VM.Pointer(a.Long(2))), Attributes: uint32(a.Int(4))}
			if r, err := calls(t, s("AdjustTokenPrivileges"), uintptr(a.Long(0)), 0, uintptr(unsafe.Pointer(&x)), 0, 0, 0); r == 0 || err != 0 { // it may have done only a part
				return windowsError(t, err)
			}
			return 0
		},
		"AccessCheck(JJIIIII)Z": func(t *vm.Thread, a vm.Args) uint64 {
			generic := [4]uint32{uint32(a.Int(5)), uint32(a.Int(6)), uint32(a.Int(7)), uint32(a.Int(8))}
			wanted := uint32(a.Int(4))
			calls(t, s("MapGenericMask"), uintptr(unsafe.Pointer(&wanted)), uintptr(unsafe.Pointer(&generic)))
			var privileges [64]uint32
			size, granted, ok := uint32(unsafe.Sizeof(privileges)), uint32(0), uint32(0)
			if r, err := calls(t, s("AccessCheck"), outOf(t, a.Long(2)), uintptr(a.Long(0)), uintptr(wanted), uintptr(unsafe.Pointer(&generic)), uintptr(unsafe.Pointer(&privileges)), uintptr(unsafe.Pointer(&size)),
				uintptr(unsafe.Pointer(&granted)), uintptr(unsafe.Pointer(&ok))); r == 0 {
				return windowsError(t, err)
			}
			return vm.Bool(ok != 0)
		},
		"LookupPrivilegeValue0(J)J": func(t *vm.Thread, a vm.Args) uint64 {
			p, err := windows.LocalAlloc(windows.LPTR, 8)
			if err != nil {
				return windowsError(t, windows.ERROR_NOT_ENOUGH_MEMORY)
			}
			if r, err := calls(t, s("LookupPrivilegeValueW"), 0, outOf(t, a.Long(0)), p); r == 0 {
				windows.LocalFree(windows.Handle(p))
				return windowsError(t, err)
			}
			return vm.Long(int64(p))
		},

		// What watches folders.
		"CreateEvent(ZZ)J":                simple("zz", k("CreateEventW"), func(a []uintptr) []uintptr { return []uintptr{0, a[0], a[1], 0} }),
		"CreateIoCompletionPort(JJJ)J":    simple("hhh", k("CreateIoCompletionPort"), func(a []uintptr) []uintptr { return append(a, 0) }),
		"PostQueuedCompletionStatus(JJ)V": simple("hh", k("PostQueuedCompletionStatus"), func(a []uintptr) []uintptr { return []uintptr{a[0], 0, a[1], 0} }),
		"GetQueuedCompletionStatus0(JLsun/nio/fs/WindowsNativeDispatcher$CompletionStatus;)V": func(t *vm.Thread, a vm.Args) uint64 {
			var n uint32
			var key, overlapped uintptr
			r, err := calls(t, k("GetQueuedCompletionStatus"), uintptr(a.Long(0)), uintptr(unsafe.Pointer(&n)), uintptr(unsafe.Pointer(&key)), uintptr(unsafe.Pointer(&overlapped)), windows.INFINITE)
			if r == 0 && overlapped == 0 {
				return windowsError(t, err)
			}
			if r != 0 {
				err = 0
			}
			fields(t, a.Ref(2), map[string]any{"error": int32(err), "bytesTransferred": int32(n), "completionKey": int64(key)})
			return 0
		},
		"ReadDirectoryChangesW(JJIZIJJ)V": simple("hpizipp", k("ReadDirectoryChangesW"), func(a []uintptr) []uintptr { return append(a, 0) }),
		"CancelIo(J)V":                    simple("h", k("CancelIoEx"), func(a []uintptr) []uintptr { return append(a, 0) }), // another thread of the system may have begun it
		"GetOverlappedResult(JJ)I": func(t *vm.Thread, a vm.Args) uint64 {
			var n uint32
			if r, err := calls(t, k("GetOverlappedResult"), uintptr(a.Long(0)), outOf(t, a.Long(2)), uintptr(unsafe.Pointer(&n)), 1); r == 0 {
				return windowsError(t, err)
			}
			return vm.Int(int32(n))
		},
	} {
		m.Register(d+n, f)
	}

	m.Register("sun/nio/fs/RegistryFileTypeDetector.queryStringValue(JJ)Ljava/lang/String;", func(t *vm.Thread, a vm.Args) uint64 {
		var h windows.Handle
		if windows.RegOpenKeyEx(windows.HKEY_CLASSES_ROOT, (*uint16)(t.VM.Pointer(a.Long(0))), 0, windows.KEY_READ, &h) != nil {
			return 0
		}
		defer windows.RegCloseKey(h)
		var b [300]uint16
		kind, size := uint32(0), uint32(unsafe.Sizeof(b)-2)
		if windows.RegQueryValueEx(h, (*uint16)(t.VM.Pointer(a.Long(2))), nil, &kind, (*byte)(unsafe.Pointer(&b)), &size) != nil || kind != windows.REG_SZ {
			return 0
		}
		return uint64(t.NewString(windows.UTF16ToString(b[:])))
	})
}

const aclRevision = 2

// findData is WIN32_FIND_DATAW.
type findData struct {
	attributes uint32
	times      [6]uint32
	size       [2]uint32
	reserved   [2]uint32
	name       [260]uint16
	short      [14]uint16
}

// streamData is WIN32_FIND_STREAM_DATA.
type streamData struct {
	size int64
	name [296]uint16
}
