// Package sqlite is the native part of org.xerial:sqlite-jdbc, on SQLite in Go instead of C.
package sqlite

import (
	"math"
	"runtime"
	"sync"
	"unsafe"

	"modernc.org/libc"
	lib "modernc.org/sqlite/lib"

	"github.com/sirin-interact/gopher/roma/native"
	"github.com/sirin-interact/gopher/roma/vm"
)

func init() { native.AddLibrary("sqlitejdbc", register) }

const (
	class     = "org/sqlite/core/NativeDB"
	transient = ^uintptr(0) // SQLite makes a copy
)

// state is what the code that was C before keeps for a call, with the thread that calls.
type state struct {
	*libc.TLS
	t *vm.Thread
}

var states struct {
	sync.Mutex
	free []*state
	all  map[*libc.TLS]*state
}

// call runs f with a state. f must not touch objects when it runs in Block.
func call(t *vm.Thread, f func(c *libc.TLS)) {
	l := &states
	l.Lock()
	var s *state
	if n := len(l.free); n > 0 {
		s, l.free = l.free[n-1], l.free[:n-1]
	} else {
		if l.all == nil {
			l.all = map[*libc.TLS]*state{}
		}
		s = &state{TLS: libc.NewTLS()}
		l.all[s.TLS] = s
	}
	l.Unlock()
	s.t = t
	defer func() {
		s.t = nil
		l.Lock()
		l.free = append(l.free, s)
		l.Unlock()
	}()
	f(s.TLS)
}

// current is the thread that has called.
func current(c *libc.TLS) *vm.Thread {
	states.Lock()
	defer states.Unlock()
	return states.all[c].t
}

// db is the library in one VM.
type db struct {
	vm *vm.VM
}

// pointer is where the field of a NativeDB is, whichever version of the class it has.
func (d *db) pointer(this vm.Ref) uint32 { return d.vm.ClassOf(this).FindField("pointer", "J").Offset }

// handle returns the connection. Without one an exception is pending.
func (d *db) handle(t *vm.Thread, this vm.Ref) uintptr {
	h := uintptr(d.vm.Long(this, d.pointer(this)))
	if h == 0 {
		fail(t, this, "The database has been closed")
	}
	return h
}

// fail throws a SQLException.
func fail(t *vm.Thread, this vm.Ref, message string) {
	t.Call(t.VM.ClassOf(this), "throwex", "(Ljava/lang/String;)V", uint64(t.NewString(message)))
}

// failed throws what DB makes of an error code.
func failed(t *vm.Thread, this vm.Ref, code int32) {
	t.CallVirtual(this, "throwex", "(I)V", uint64(uint32(code)))
}

func register(m *vm.VM) {
	d := &db{m}
	n := func(name string, f vm.Native) { m.Register(class+"."+name, f) }

	n("_open_utf8([BI)V", d.open)
	n("_close()V", d.close)
	n("_exec_utf8([B)I", func(t *vm.Thread, a vm.Args) uint64 {
		h := d.handle(t, a.Ref(0))
		if h == 0 {
			return 0
		}
		sql := text(t, a.Ref(1))
		var rc int32
		t.Block(func() {
			call(t, func(c *libc.TLS) { rc = lib.Xsqlite3_exec(c, h, sql.p(), 0, 0, 0) })
		})
		if runtime.KeepAlive(sql); rc != lib.SQLITE_OK && !t.Failed() {
			failed(t, a.Ref(0), rc)
		}
		return vm.Int(rc)
	})
	// with is a method of a connection whose result is an int.
	with := func(name string, f func(c *libc.TLS, h uintptr, a vm.Args) int32) {
		n(name, func(t *vm.Thread, a vm.Args) uint64 {
			h := d.handle(t, a.Ref(0))
			if h == 0 {
				return 0
			}
			var rc int32
			call(t, func(c *libc.TLS) { rc = f(c, h, a) })
			return vm.Int(rc)
		})
	}
	n("shared_cache(Z)I", func(t *vm.Thread, a vm.Args) uint64 {
		var rc int32
		call(t, func(c *libc.TLS) { rc = lib.Xsqlite3_enable_shared_cache(c, a.Int(1)) })
		return vm.Int(rc)
	})
	with("enable_load_extension(Z)I", func(c *libc.TLS, h uintptr, a vm.Args) int32 {
		return lib.Xsqlite3_enable_load_extension(c, h, a.Int(1))
	})
	with("interrupt()V", func(c *libc.TLS, h uintptr, _ vm.Args) int32 { lib.Xsqlite3_interrupt(c, h); return 0 })
	with("busy_timeout(I)V", func(c *libc.TLS, h uintptr, a vm.Args) int32 { return lib.Xsqlite3_busy_timeout(c, h, a.Int(1)) })
	with("limit(II)I", func(c *libc.TLS, h uintptr, a vm.Args) int32 { return lib.Xsqlite3_limit(c, h, a.Int(1), a.Int(2)) })
	n("prepare_utf8([B)J", func(t *vm.Thread, a vm.Args) uint64 {
		h := d.handle(t, a.Ref(0))
		if h == 0 {
			return 0
		}
		sql := text(t, a.Ref(1))
		var rc int32
		var s uintptr
		t.Block(func() {
			call(t, func(c *libc.TLS) {
				at := c.Alloc(8)
				defer c.Free(8)
				rc = lib.Xsqlite3_prepare_v2(c, h, sql.p(), -1, at, 0)
				s = *(*uintptr)(address(at))
			})
		})
		if runtime.KeepAlive(sql); rc != lib.SQLITE_OK && !t.Failed() {
			failed(t, a.Ref(0), rc)
			return 0
		}
		return uint64(s)
	})
	n("errmsg_utf8()Ljava/nio/ByteBuffer;", func(t *vm.Thread, a vm.Args) uint64 {
		h := d.handle(t, a.Ref(0))
		if h == 0 {
			return 0
		}
		return buffer(t, func(c *libc.TLS) uintptr { return lib.Xsqlite3_errmsg(c, h) }, nil)
	})
	n("libversion_utf8()Ljava/nio/ByteBuffer;", func(t *vm.Thread, _ vm.Args) uint64 { return buffer(t, lib.Xsqlite3_libversion, nil) })
	for name, f := range map[string]func(*libc.TLS, uintptr) int64{"changes": lib.Xsqlite3_changes64, "total_changes": lib.Xsqlite3_total_changes64} {
		for _, ret := range []string{"I", "J"} { // it became a long at some time
			n(name+"()"+ret, func(t *vm.Thread, a vm.Args) uint64 {
				h := d.handle(t, a.Ref(0))
				if h == 0 {
					return 0
				}
				var v int64
				call(t, func(c *libc.TLS) { v = f(c, h) })
				if ret == "I" {
					return vm.Int(int32(v))
				}
				return uint64(v)
			})
		}
	}

	// Statements. s is never 0.
	statement := func(name string, f func(t *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64) {
		n(name, func(t *vm.Thread, a vm.Args) (r uint64) {
			s := uintptr(a.Long(1))
			if s == 0 {
				fail(t, a.Ref(0), "The prepared statement has been finalized")
				return 0
			}
			call(t, func(c *libc.TLS) { r = f(t, c, s, a) })
			return r
		})
	}
	waits := func(f func(*libc.TLS, uintptr) int32) func(t *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return func(t *vm.Thread, c *libc.TLS, s uintptr, _ vm.Args) uint64 {
			var rc int32
			t.Block(func() { rc = f(c, s) })
			return vm.Int(rc)
		}
	}
	simple := func(f func(*libc.TLS, uintptr) int32) func(t *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return func(_ *vm.Thread, c *libc.TLS, s uintptr, _ vm.Args) uint64 { return vm.Int(f(c, s)) }
	}
	statement("finalize(J)I", waits(lib.Xsqlite3_finalize))
	statement("step(J)I", waits(lib.Xsqlite3_step))
	statement("reset(J)I", waits(lib.Xsqlite3_reset))
	statement("clear_bindings(J)I", simple(lib.Xsqlite3_clear_bindings))
	statement("bind_parameter_count(J)I", simple(lib.Xsqlite3_bind_parameter_count))
	statement("column_count(J)I", simple(lib.Xsqlite3_column_count))
	statement("column_type(JI)I", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return vm.Int(lib.Xsqlite3_column_type(c, s, a.Int(3)))
	})
	statement("column_int(JI)I", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return vm.Int(lib.Xsqlite3_column_int(c, s, a.Int(3)))
	})
	statement("column_long(JI)J", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return uint64(lib.Xsqlite3_column_int64(c, s, a.Int(3)))
	})
	statement("column_double(JI)D", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return math.Float64bits(lib.Xsqlite3_column_double(c, s, a.Int(3)))
	})
	for name, f := range map[string]func(*libc.TLS, uintptr, int32) uintptr{"decltype": lib.Xsqlite3_column_decltype, "table_name": lib.Xsqlite3_column_table_name, "name": lib.Xsqlite3_column_name} {
		statement("column_"+name+"_utf8(JI)Ljava/nio/ByteBuffer;", func(t *vm.Thread, _ *libc.TLS, s uintptr, a vm.Args) uint64 {
			return buffer(t, func(c *libc.TLS) uintptr { return f(c, s, a.Int(3)) }, nil)
		})
	}
	statement("column_text_utf8(JI)Ljava/nio/ByteBuffer;", func(t *vm.Thread, _ *libc.TLS, s uintptr, a vm.Args) uint64 {
		return buffer(t, func(c *libc.TLS) uintptr { return lib.Xsqlite3_column_text(c, s, a.Int(3)) }, func(c *libc.TLS) int32 { return lib.Xsqlite3_column_bytes(c, s, a.Int(3)) })
	})
	statement("column_blob(JI)[B", func(t *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		if lib.Xsqlite3_column_type(c, s, a.Int(3)) == lib.SQLITE_NULL {
			return 0
		}
		p := lib.Xsqlite3_column_blob(c, s, a.Int(3))
		return uint64(array(t, p, int(lib.Xsqlite3_column_bytes(c, s, a.Int(3)))))
	})
	statement("bind_null(JI)I", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return vm.Int(lib.Xsqlite3_bind_null(c, s, a.Int(3)))
	})
	statement("bind_int(JII)I", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return vm.Int(lib.Xsqlite3_bind_int(c, s, a.Int(3), a.Int(4)))
	})
	statement("bind_long(JIJ)I", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return vm.Int(lib.Xsqlite3_bind_int64(c, s, a.Int(3), a.Long(4)))
	})
	statement("bind_double(JID)I", func(_ *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		return vm.Int(lib.Xsqlite3_bind_double(c, s, a.Int(3), a.Double(4)))
	})
	statement("bind_text_utf8(JI[B)I", func(t *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		if a.Ref(4) == 0 {
			return vm.Int(lib.SQLITE_ERROR)
		}
		b := text(t, a.Ref(4))
		defer runtime.KeepAlive(b)
		return vm.Int(lib.Xsqlite3_bind_text(c, s, a.Int(3), b.p(), int32(len(b)-1), transient))
	})
	statement("bind_blob(JI[B)I", func(t *vm.Thread, c *libc.TLS, s uintptr, a vm.Args) uint64 {
		if a.Ref(4) == 0 {
			return vm.Int(lib.SQLITE_ERROR)
		}
		b := text(t, a.Ref(4))
		defer runtime.KeepAlive(b)
		return vm.Int(lib.Xsqlite3_bind_blob(c, s, a.Int(3), b.p(), int32(len(b)-1), transient))
	})
	n("column_metadata(J)[[Z", d.metadata)
	d.functions(n, with)
	d.copies(n)
}

func (d *db) open(t *vm.Thread, a vm.Args) uint64 {
	this := a.Ref(0)
	if d.vm.Long(this, d.pointer(this)) != 0 {
		fail(t, this, "DB already open")
		return 0
	}
	name := text(t, a.Ref(1))
	flags := a.Int(2)
	var h uintptr
	var rc int32
	t.Block(func() {
		call(t, func(c *libc.TLS) {
			at := c.Alloc(8)
			defer c.Free(8)
			rc = lib.Xsqlite3_open_v2(c, name.p(), at, flags, 0)
			if h = *(*uintptr)(address(at)); rc == lib.SQLITE_OK {
				lib.Xsqlite3_extended_result_codes(c, h, 1)
			} else if h != 0 {
				rc = lib.Xsqlite3_extended_errcode(c, h)
			}
		})
	})
	runtime.KeepAlive(name)
	d.vm.SetLong(this, d.pointer(this), int64(h))
	if rc != lib.SQLITE_OK {
		failed(t, this, rc) // it asks the connection for the message
		d.vm.SetLong(this, d.pointer(this), 0)
		call(t, func(c *libc.TLS) { lib.Xsqlite3_close(c, h) })
	}
	return 0
}

func (d *db) close(t *vm.Thread, a vm.Args) uint64 {
	this := a.Ref(0)
	h := uintptr(d.vm.Long(this, d.pointer(this)))
	if h == 0 {
		return 0
	}
	var rc int32
	t.Block(func() {
		call(t, func(c *libc.TLS) {
			lib.Xsqlite3_progress_handler(c, h, 0, 0, 0)
			lib.Xsqlite3_busy_handler(c, h, 0, 0)
			lib.Xsqlite3_commit_hook(c, h, 0, 0)
			lib.Xsqlite3_rollback_hook(c, h, 0, 0)
			lib.Xsqlite3_update_hook(c, h, 0, 0)
			rc = lib.Xsqlite3_close(c, h)
		})
	})
	if rc != lib.SQLITE_OK {
		failed(t, this, rc)
		return 0
	}
	d.forget(h)
	d.vm.SetLong(this, d.pointer(this), 0)
	return 0
}

// metadata says for each column of a statement whether it may not be null, belongs to the primary key, and counts by itself.
func (d *db) metadata(t *vm.Thread, a vm.Args) uint64 {
	h := d.handle(t, a.Ref(0))
	s := uintptr(a.Long(1))
	if h == 0 {
		return 0
	}
	if s == 0 {
		fail(t, a.Ref(0), "The prepared statement has been finalized")
		return 0
	}
	var rows [][3]bool
	call(t, func(c *libc.TLS) {
		at := c.Alloc(16)
		defer c.Free(16)
		for i := range lib.Xsqlite3_column_count(c, s) {
			var r [3]bool
			name, table := lib.Xsqlite3_column_name(c, s, i), lib.Xsqlite3_column_table_name(c, s, i)
			if name != 0 && table != 0 {
				lib.Xsqlite3_table_column_metadata(c, h, 0, table, name, 0, 0, at, at+4, at+8)
				for k := range r {
					r[k] = *(*int32)(address(at + uintptr(k)*4)) != 0
				}
			}
			rows = append(rows, r)
		}
	})
	flags := d.vm.ArrayOf(d.vm.Well.Arrays['Z'])
	l := t.NewArray(flags, len(rows))
	for i, r := range rows {
		b := t.NewArray(d.vm.Well.Arrays['Z'], 3)
		if b == 0 {
			return 0
		}
		for k, v := range r {
			d.vm.Bytes(b)[k] = byte(vm.Bool(v))
		}
		d.vm.SetRef(l, 12+uint32(i)*4, b)
	}
	return uint64(l)
}

// cstring is text with a zero at its end, in the memory of Go. Its owner keeps it alive while C has it.
type cstring []byte

func (s cstring) p() uintptr {
	if s == nil {
		return 0
	}
	return uintptr(unsafe.Pointer(&s[0]))
}

func text(t *vm.Thread, r vm.Ref) cstring {
	if r == 0 {
		return nil
	}
	return terminated(t.VM.Bytes(r))
}

// address is a pointer into the memory of C.
func address(p uintptr) unsafe.Pointer { return *(*unsafe.Pointer)(unsafe.Pointer(&p)) }

// terminated makes a copy that surely is not on the stack of a goroutine, which may move.
//
//go:noinline
func terminated[T []byte | string](s T) cstring {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}

func array(t *vm.Thread, p uintptr, n int) vm.Ref {
	r := t.NewArray(t.VM.Well.Arrays['B'], n)
	if r != 0 && n > 0 && p != 0 {
		copy(t.VM.Bytes(r), unsafe.Slice((*byte)(address(p)), n))
	}
	return r
}

// buffer makes a ByteBuffer of a text, or null. size is nil for texts that end with a zero.
func buffer(t *vm.Thread, f func(c *libc.TLS) uintptr, size func(c *libc.TLS) int32) uint64 {
	var b []byte
	found := false
	call(t, func(c *libc.TLS) {
		p := f(c)
		if p == 0 {
			return
		}
		found = true
		if size != nil {
			b = append(b, unsafe.Slice((*byte)(address(p)), size(c))...)
		} else {
			b = []byte(libc.GoString(p))
		}
	})
	if !found {
		return 0
	}
	r := t.NewArray(t.VM.Well.Arrays['B'], len(b))
	if r == 0 {
		return 0
	}
	copy(t.VM.Bytes(r), b)
	c := t.LoadClass(t.VM.Boot, "java/nio/ByteBuffer")
	if c == nil {
		return 0
	}
	return t.Call(c, "wrap", "([B)Ljava/nio/ByteBuffer;", uint64(r))
}
