package sqlite

import (
	"math"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"modernc.org/libc"
	lib "modernc.org/sqlite/lib"

	"github.com/sirin-interact/gopher/roma/vm"
)

// SQLite calls Java back with a number that stands for the object. While it does, the thread is the one that has called SQLite.

type callback struct {
	db     *db
	h      uintptr // the connection
	object uint32  // pinned
	group  int     // of a function: scalar, aggregate, window
}

const (
	scalar = iota
	aggregate
	window
)

var callbacks struct {
	sync.Mutex
	next uintptr
	all  map[uintptr]*callback
}

func (d *db) remember(h uintptr, o vm.Ref, group int) uintptr {
	c := &callback{d, h, d.vm.Pin(o), group}
	l := &callbacks
	l.Lock()
	defer l.Unlock()
	if l.all == nil {
		l.all = map[uintptr]*callback{}
	}
	l.next++
	l.all[l.next] = c
	return l.next
}

func lookup(id uintptr) *callback {
	callbacks.Lock()
	defer callbacks.Unlock()
	return callbacks.all[id]
}

func release(id uintptr) {
	callbacks.Lock()
	c := callbacks.all[id]
	delete(callbacks.all, id)
	callbacks.Unlock()
	if c != nil {
		c.db.vm.Unpin(c.object)
	}
}

// forget releases what belongs to a connection that is closed.
func (d *db) forget(h uintptr) {
	var l []uintptr
	callbacks.Lock()
	for id, c := range callbacks.all {
		if c.h == h {
			l = append(l, id)
		}
	}
	callbacks.Unlock()
	for _, id := range l {
		release(id)
	}
}

// inside runs f in Java for a callback.
func (c *callback) inside(s *libc.TLS, f func(t *vm.Thread, o vm.Ref)) {
	t := current(s)
	t.Inside(func() {
		if !t.Failed() { // otherwise an earlier exception is on its way to who has called SQLite
			f(t, c.db.vm.Pinned(c.object))
		}
	})
}

func pointer[T any](f T) uintptr { return *(*uintptr)(unsafe.Pointer(&struct{ f T }{f})) }

func busy(s *libc.TLS, id uintptr, n int32) (r int32) {
	if c := lookup(id); c != nil {
		c.inside(s, func(t *vm.Thread, o vm.Ref) { r = int32(t.CallVirtual(o, "callback", "(I)I", vm.Int(n))) })
	}
	return r
}

func progress(s *libc.TLS, id uintptr) (r int32) {
	if c := lookup(id); c != nil {
		c.inside(s, func(t *vm.Thread, o vm.Ref) {
			if r = int32(t.CallVirtual(o, "progress", "()I")); t.Failed() {
				r = 1
			}
		})
	}
	return r
}

func compare(s *libc.TLS, id uintptr, n1 int32, p1 uintptr, n2 int32, p2 uintptr) (r int32) {
	a, b := string(unsafe.Slice((*byte)(address(p1)), n1)), string(unsafe.Slice((*byte)(address(p2)), n2))
	if c := lookup(id); c != nil {
		c.inside(s, func(t *vm.Thread, o vm.Ref) {
			x := t.VM.Pin(t.NewString(a))
			defer t.VM.Unpin(x)
			y := t.NewString(b)
			r = int32(t.CallVirtual(o, "xCompare", "(Ljava/lang/String;Ljava/lang/String;)I", uint64(t.VM.Pinned(x)), uint64(y)))
		})
	}
	return r
}

func committed(s *libc.TLS, id uintptr) int32 {
	if c := lookup(id); c != nil {
		c.inside(s, func(t *vm.Thread, o vm.Ref) { t.CallVirtual(o, "onCommit", "(Z)V", 1) })
	}
	return 0
}

func rolledBack(s *libc.TLS, id uintptr) {
	if c := lookup(id); c != nil {
		c.inside(s, func(t *vm.Thread, o vm.Ref) { t.CallVirtual(o, "onCommit", "(Z)V", 0) })
	}
}

func updated(s *libc.TLS, id uintptr, kind int32, database, table uintptr, row int64) {
	a, b := libc.GoString(database), libc.GoString(table)
	if c := lookup(id); c != nil {
		c.inside(s, func(t *vm.Thread, o vm.Ref) {
			x := t.VM.Pin(t.NewString(a))
			defer t.VM.Unpin(x)
			y := t.NewString(b)
			t.CallVirtual(o, "onUpdate", "(ILjava/lang/String;Ljava/lang/String;J)V", vm.Int(kind), uint64(t.VM.Pinned(x)), uint64(y), uint64(row), 0)
		})
	}
}

func destroy(_ *libc.TLS, id uintptr) { release(id) }

// run calls a method of a function object, or of its copy for the group of rows.
func run(s *libc.TLS, ctx uintptr, n int32, args uintptr, method string) {
	c := lookup(lib.Xsqlite3_user_data(s, ctx))
	if c == nil {
		return
	}
	message := ""
	c.inside(s, func(t *vm.Thread, o vm.Ref) {
		m := t.VM
		var slot *uint32
		if c.group != scalar { // the copy that counts for this group
			if slot = (*uint32)(address(lib.Xsqlite3_aggregate_context(s, ctx, 8))); slot == nil {
				message = "out of memory"
				return
			}
			if *slot == 0 {
				k := vm.Ref(t.CallVirtual(o, "clone", "()Ljava/lang/Object;"))
				if k == 0 {
					t.Catch()
					message = "the function cannot be copied"
					return
				}
				*slot = m.Pin(k) + 1
			}
			o = m.Pinned(*slot - 1)
		}
		k := m.ClassOf(o)
		context, value, count := k.FindField("context", "J").Offset, k.FindField("value", "J").Offset, k.FindField("args", "I").Offset
		m.SetLong(o, context, int64(ctx))
		m.SetLong(o, value, int64(args))
		m.SetInt(o, count, n)
		id := m.Pin(o)
		t.CallVirtual(o, method, "()V")
		o = m.Pinned(id)
		m.Unpin(id)
		m.SetLong(o, context, 0)
		m.SetLong(o, value, 0)
		if e := t.Catch(); e != 0 {
			if message = m.Text(vm.Ref(t.CallVirtual(e, "toString", "()Ljava/lang/String;"))); t.Failed() {
				t.Catch()
				message = "the function has failed"
			}
		}
		if slot != nil && method == "xFinal" {
			m.Unpin(*slot - 1)
			*slot = 0
		}
	})
	if message != "" {
		b := terminated(message)
		lib.Xsqlite3_result_error(s, ctx, b.p(), int32(len(message)))
		runtime.KeepAlive(b)
	}
}

func callScalar(s *libc.TLS, ctx uintptr, n int32, args uintptr)  { run(s, ctx, n, args, "xFunc") }
func callStep(s *libc.TLS, ctx uintptr, n int32, args uintptr)    { run(s, ctx, n, args, "xStep") }
func callInverse(s *libc.TLS, ctx uintptr, n int32, args uintptr) { run(s, ctx, n, args, "xInverse") }
func callValue(s *libc.TLS, ctx uintptr)                          { run(s, ctx, 0, 0, "xValue") }
func callFinal(s *libc.TLS, ctx uintptr)                          { run(s, ctx, 0, 0, "xFinal") }

func (d *db) functions(n func(string, vm.Native), with func(string, func(*libc.TLS, uintptr, vm.Args) int32)) {
	with("busy_handler(Lorg/sqlite/BusyHandler;)V", func(c *libc.TLS, h uintptr, a vm.Args) int32 {
		if a.Ref(1) == 0 {
			return lib.Xsqlite3_busy_handler(c, h, 0, 0)
		}
		return lib.Xsqlite3_busy_handler(c, h, pointer(busy), d.remember(h, a.Ref(1), 0))
	})
	with("register_progress_handler(ILorg/sqlite/ProgressHandler;)V", func(c *libc.TLS, h uintptr, a vm.Args) int32 {
		lib.Xsqlite3_progress_handler(c, h, a.Int(1), pointer(progress), d.remember(h, a.Ref(2), 0))
		return 0
	})
	with("clear_progress_handler()V", func(c *libc.TLS, h uintptr, _ vm.Args) int32 { lib.Xsqlite3_progress_handler(c, h, 0, 0, 0); return 0 })
	with("set_commit_listener(Z)V", func(c *libc.TLS, h uintptr, a vm.Args) int32 {
		if !a.Bool(1) {
			lib.Xsqlite3_commit_hook(c, h, 0, 0)
			lib.Xsqlite3_rollback_hook(c, h, 0, 0)
			return 0
		}
		id := d.remember(h, a.Ref(0), 0)
		lib.Xsqlite3_commit_hook(c, h, pointer(committed), id)
		lib.Xsqlite3_rollback_hook(c, h, pointer(rolledBack), id)
		return 0
	})
	with("set_update_listener(Z)V", func(c *libc.TLS, h uintptr, a vm.Args) int32 {
		if !a.Bool(1) {
			lib.Xsqlite3_update_hook(c, h, 0, 0)
			return 0
		}
		lib.Xsqlite3_update_hook(c, h, pointer(updated), d.remember(h, a.Ref(0), 0))
		return 0
	})
	n("create_collation_utf8([BLorg/sqlite/Collation;)I", d.named(func(c *libc.TLS, h, name uintptr, a vm.Args) int32 {
		return lib.Xsqlite3_create_collation_v2(c, h, name, lib.SQLITE_UTF8, d.remember(h, a.Ref(2), 0), pointer(compare), pointer(destroy))
	}))
	n("destroy_collation_utf8([B)I", d.named(func(c *libc.TLS, h, name uintptr, _ vm.Args) int32 {
		return lib.Xsqlite3_create_collation_v2(c, h, name, lib.SQLITE_UTF8, 0, 0, 0)
	}))
	n("create_function_utf8([BLorg/sqlite/Function;II)I", d.named(func(c *libc.TLS, h, name uintptr, a vm.Args) int32 {
		group := scalar
		for k := d.vm.ClassOf(a.Ref(2)); k != nil && group != window; k = k.Super {
			switch k.Name {
			case "org/sqlite/Function$Aggregate":
				group = aggregate
			case "org/sqlite/Function$Window":
				group = window
			}
			if group == aggregate {
				break
			}
		}
		id, flags := d.remember(h, a.Ref(2), group), lib.SQLITE_UTF8|a.Int(4)
		switch group {
		case window:
			return lib.Xsqlite3_create_window_function(c, h, name, a.Int(3), flags, id, pointer(callStep), pointer(callFinal), pointer(callValue), pointer(callInverse), pointer(destroy))
		case aggregate:
			return lib.Xsqlite3_create_function_v2(c, h, name, a.Int(3), flags, id, 0, pointer(callStep), pointer(callFinal), pointer(destroy))
		}
		return lib.Xsqlite3_create_function_v2(c, h, name, a.Int(3), flags, id, pointer(callScalar), 0, 0, pointer(destroy))
	}))
	n("destroy_function_utf8([B)I", d.named(func(c *libc.TLS, h, name uintptr, _ vm.Args) int32 {
		return lib.Xsqlite3_create_function_v2(c, h, name, -1, lib.SQLITE_UTF8, 0, 0, 0, 0, 0)
	}))

	result := func(name string, f func(c *libc.TLS, ctx uintptr, a vm.Args)) {
		n(name, func(t *vm.Thread, a vm.Args) uint64 {
			if ctx := uintptr(a.Long(1)); ctx != 0 {
				call(t, func(c *libc.TLS) { f(c, ctx, a) })
			}
			return 0
		})
	}
	bytes := func(f func(c *libc.TLS, ctx, p uintptr, n int32)) func(c *libc.TLS, ctx uintptr, a vm.Args) {
		return func(c *libc.TLS, ctx uintptr, a vm.Args) {
			if a.Ref(3) == 0 {
				lib.Xsqlite3_result_null(c, ctx)
				return
			}
			b := terminated(d.vm.Bytes(a.Ref(3)))
			f(c, ctx, b.p(), int32(len(b)-1))
			runtime.KeepAlive(b)
		}
	}
	result("result_null(J)V", func(c *libc.TLS, ctx uintptr, _ vm.Args) { lib.Xsqlite3_result_null(c, ctx) })
	result("result_int(JI)V", func(c *libc.TLS, ctx uintptr, a vm.Args) { lib.Xsqlite3_result_int(c, ctx, a.Int(3)) })
	result("result_long(JJ)V", func(c *libc.TLS, ctx uintptr, a vm.Args) { lib.Xsqlite3_result_int64(c, ctx, a.Long(3)) })
	result("result_double(JD)V", func(c *libc.TLS, ctx uintptr, a vm.Args) { lib.Xsqlite3_result_double(c, ctx, a.Double(3)) })
	result("result_text_utf8(J[B)V", bytes(func(c *libc.TLS, ctx, p uintptr, n int32) { lib.Xsqlite3_result_text(c, ctx, p, n, transient) }))
	result("result_blob(J[B)V", bytes(func(c *libc.TLS, ctx, p uintptr, n int32) { lib.Xsqlite3_result_blob(c, ctx, p, n, transient) }))
	result("result_error_utf8(J[B)V", bytes(func(c *libc.TLS, ctx, p uintptr, n int32) { lib.Xsqlite3_result_error(c, ctx, p, n) }))

	// The arguments of a function that runs.
	value := func(name string, f func(t *vm.Thread, c *libc.TLS, v uintptr) uint64) {
		n("value_"+name, func(t *vm.Thread, a vm.Args) (r uint64) {
			o := a.Ref(1)
			p := uintptr(d.vm.Long(o, d.vm.ClassOf(o).FindField("value", "J").Offset))
			if p == 0 {
				return 0
			}
			v := *(*uintptr)(address(p + uintptr(a.Int(2))*8))
			call(t, func(c *libc.TLS) { r = f(t, c, v) })
			return r
		})
	}
	value("int(Lorg/sqlite/Function;I)I", func(_ *vm.Thread, c *libc.TLS, v uintptr) uint64 { return vm.Int(lib.Xsqlite3_value_int(c, v)) })
	value("type(Lorg/sqlite/Function;I)I", func(_ *vm.Thread, c *libc.TLS, v uintptr) uint64 { return vm.Int(lib.Xsqlite3_value_type(c, v)) })
	value("long(Lorg/sqlite/Function;I)J", func(_ *vm.Thread, c *libc.TLS, v uintptr) uint64 { return uint64(lib.Xsqlite3_value_int64(c, v)) })
	value("double(Lorg/sqlite/Function;I)D", func(_ *vm.Thread, c *libc.TLS, v uintptr) uint64 {
		return math.Float64bits(lib.Xsqlite3_value_double(c, v))
	})
	value("blob(Lorg/sqlite/Function;I)[B", func(t *vm.Thread, c *libc.TLS, v uintptr) uint64 {
		p := lib.Xsqlite3_value_blob(c, v)
		if p == 0 {
			return 0
		}
		return uint64(array(t, p, int(lib.Xsqlite3_value_bytes(c, v))))
	})
	value("text_utf8(Lorg/sqlite/Function;I)Ljava/nio/ByteBuffer;", func(t *vm.Thread, _ *libc.TLS, v uintptr) uint64 {
		return buffer(t, func(c *libc.TLS) uintptr { return lib.Xsqlite3_value_text(c, v) }, func(c *libc.TLS) int32 { return lib.Xsqlite3_value_bytes(c, v) })
	})
}

// named is a method with a connection and the name of a function or collation.
func (d *db) named(f func(c *libc.TLS, h, name uintptr, a vm.Args) int32) vm.Native {
	return func(t *vm.Thread, a vm.Args) uint64 {
		h := d.handle(t, a.Ref(0))
		if h == 0 {
			return 0
		}
		name := text(t, a.Ref(1))
		defer runtime.KeepAlive(name)
		var rc int32
		call(t, func(c *libc.TLS) { rc = f(c, h, name.p(), a) })
		return vm.Int(rc)
	}
}

// copies are whole databases that go to a file or come from one, or from bytes.
func (d *db) copies(n func(string, vm.Native)) {
	move := func(back bool) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 {
			h := d.handle(t, a.Ref(0))
			if h == 0 {
				return 0
			}
			name, file := text(t, a.Ref(1)), text(t, a.Ref(2))
			pages, wait, most := a.Int(4), a.Int(5), a.Int(6)
			observer := a.Ref(3)
			var id uint32
			if observer != 0 {
				id = d.vm.Pin(observer)
				defer d.vm.Unpin(id)
			}
			var rc int32
			t.Block(func() {
				call(t, func(c *libc.TLS) {
					at := c.Alloc(8)
					defer c.Free(8)
					flags := int32(lib.SQLITE_OPEN_READWRITE | lib.SQLITE_OPEN_CREATE | lib.SQLITE_OPEN_URI)
					if back {
						flags = lib.SQLITE_OPEN_READONLY | lib.SQLITE_OPEN_URI
					}
					rc = lib.Xsqlite3_open_v2(c, file.p(), at, flags, 0)
					o := *(*uintptr)(address(at))
					defer lib.Xsqlite3_close(c, o)
					if rc != lib.SQLITE_OK {
						return
					}
					main := terminated("main")
					defer runtime.KeepAlive(main)
					to, toName, from, fromName := o, main.p(), h, name.p()
					if back {
						to, toName, from, fromName = h, name.p(), o, main.p()
					}
					b := lib.Xsqlite3_backup_init(c, to, toName, from, fromName)
					if b == 0 {
						rc = lib.Xsqlite3_extended_errcode(c, to)
						return
					}
					for tries := int32(0); ; {
						rc = lib.Xsqlite3_backup_step(c, b, pages)
						if observer != 0 {
							left, all := lib.Xsqlite3_backup_remaining(c, b), lib.Xsqlite3_backup_pagecount(c, b)
							failed := false
							t.Inside(func() {
								t.CallVirtual(d.vm.Pinned(id), "progress", "(II)V", vm.Int(left), vm.Int(all))
								failed = t.Failed()
							})
							if failed {
								break
							}
						}
						if rc&0xff == lib.SQLITE_BUSY || rc&0xff == lib.SQLITE_LOCKED {
							if tries++; tries > most {
								break
							}
							time.Sleep(time.Duration(wait) * time.Millisecond)
							continue
						}
						if rc != lib.SQLITE_OK {
							break
						}
					}
					if e := lib.Xsqlite3_backup_finish(c, b); rc == lib.SQLITE_DONE || rc == lib.SQLITE_OK {
						rc = e
					}
				})
			})
			runtime.KeepAlive(name)
			runtime.KeepAlive(file)
			return vm.Int(rc)
		}
	}
	n("backup([B[BLorg/sqlite/core/DB$ProgressObserver;III)I", move(false))
	n("restore([B[BLorg/sqlite/core/DB$ProgressObserver;III)I", move(true))
	n("serialize(Ljava/lang/String;)[B", func(t *vm.Thread, a vm.Args) (r uint64) {
		h := d.handle(t, a.Ref(0))
		if h == 0 {
			return 0
		}
		schema := terminated(d.vm.Text(a.Ref(1)))
		defer runtime.KeepAlive(schema)
		call(t, func(c *libc.TLS) {
			at := c.Alloc(8)
			defer c.Free(8)
			p := lib.Xsqlite3_serialize(c, h, schema.p(), at, 0)
			if p == 0 {
				fail(t, a.Ref(0), "Serialization failed, allocation failed")
				return
			}
			r = uint64(array(t, p, int(*(*int64)(address(at)))))
			lib.Xsqlite3_free(c, p)
		})
		return r
	})
	n("deserialize(Ljava/lang/String;[B)V", func(t *vm.Thread, a vm.Args) uint64 {
		h := d.handle(t, a.Ref(0))
		if h == 0 {
			return 0
		}
		schema := terminated(d.vm.Text(a.Ref(1)))
		defer runtime.KeepAlive(schema)
		b := d.vm.Bytes(a.Ref(2))
		var rc int32
		call(t, func(c *libc.TLS) {
			p := lib.Xsqlite3_malloc64(c, uint64(len(b)))
			if p == 0 {
				rc = lib.SQLITE_NOMEM
				return
			}
			copy(unsafe.Slice((*byte)(address(p)), len(b)), b)
			rc = lib.Xsqlite3_deserialize(c, h, schema.p(), p, int64(len(b)), int64(len(b)), lib.SQLITE_DESERIALIZE_FREEONCLOSE|lib.SQLITE_DESERIALIZE_RESIZEABLE)
		})
		if rc != lib.SQLITE_OK {
			failed(t, a.Ref(0), rc)
		}
		return 0
	})
}
