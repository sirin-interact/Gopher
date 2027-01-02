package native

import (
	"strings"

	"github.com/sirin-interact/gopher/roma/classfile"
	"github.com/sirin-interact/gopher/roma/vm"
)

func registerClass(m *vm.VM) {
	const c = "java/lang/Class."
	self := func(f func(t *vm.Thread, k *vm.Class) uint64) vm.Native {
		return func(t *vm.Thread, a vm.Args) uint64 { return f(t, t.VM.OfMirror(a.Ref(0))) }
	}
	null := func(*vm.Thread, vm.Args) uint64 { return 0 }
	for n, f := range map[string]vm.Native{
		c + "desiredAssertionStatus0(Ljava/lang/Class;)Z": null,
		c + "getPrimitiveClass(Ljava/lang/String;)Ljava/lang/Class;": func(t *vm.Thread, a vm.Args) uint64 {
			n := t.VM.Text(a.Ref(0))
			for _, k := range t.VM.Well.Prims {
				if k != nil && k.Name == n {
					return uint64(k.Mirror)
				}
			}
			t.Throw("java/lang/ClassNotFoundException", n)
			return 0
		},
		c + "forName0(Ljava/lang/String;ZLjava/lang/ClassLoader;Ljava/lang/Class;)Ljava/lang/Class;": forName,
		c + "initClassName()Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			s := t.Intern(t.VM.OfMirror(a.Ref(0)).External())
			if s != 0 {
				t.VM.SetRef(a.Ref(0), t.VM.Well.Class.FindField("name", "Ljava/lang/String;").Offset, s)
			}
			return uint64(s)
		},
		c + "getSuperclass()Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if k.Super == nil || k.IsInterface() {
				return 0
			}
			return uint64(k.Super.Mirror)
		}),
		c + "getInterfaces0()[Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 { return uint64(mirrors(t, k.Interfaces)) }),
		c + "isInstance(Ljava/lang/Object;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			return vm.Bool(a.Ref(1) != 0 && t.VM.ClassOf(a.Ref(1)).Is(t.VM.OfMirror(a.Ref(0))))
		},
		c + "isAssignableFrom(Ljava/lang/Class;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			k := t.Class(a.Ref(1))
			return vm.Bool(k != nil && k.Is(t.VM.OfMirror(a.Ref(0))))
		},
		c + "isHidden()Z":                self(func(_ *vm.Thread, k *vm.Class) uint64 { return vm.Bool(k.Hidden) }),
		c + "isRecord0()Z":               self(func(_ *vm.Thread, k *vm.Class) uint64 { return vm.Bool(k.File != nil && k.File.IsRecord) }),
		c + "getClassAccessFlagsRaw0()I": self(func(_ *vm.Thread, k *vm.Class) uint64 { return uint64(k.Access) }),
		c + "getClassFileVersion0()I": self(func(_ *vm.Thread, k *vm.Class) uint64 {
			if k.File == nil {
				return classfile.MaxMajor
			}
			return uint64(k.File.Minor)<<16 | uint64(k.File.Major)
		}),
		c + "getConstantPool()Ljdk/internal/reflect/ConstantPool;": func(t *vm.Thread, a vm.Args) uint64 {
			k := t.LoadClass(t.VM.Boot, "jdk/internal/reflect/ConstantPool")
			if k == nil {
				return 0
			}
			r := t.Construct(k, "()V")
			if r != 0 {
				t.VM.SetRef(r, k.FindField("constantPoolOop", "Ljava/lang/Object;").Offset, a.Ref(0))
			}
			return uint64(r)
		},
		c + "getGenericSignature0()Ljava/lang/String;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if k.File == nil || k.File.Signature() == "" {
				return 0
			}
			return uint64(t.NewString(k.File.Signature()))
		}),
		c + "getRawAnnotations()[B": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if k.File == nil {
				return 0
			}
			return uint64(newBytes(t, k.File.Annotations()))
		}),
		c + "getRawTypeAnnotations()[B": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if k.File == nil {
				return 0
			}
			return uint64(newBytes(t, k.File.TypeAnnotations()))
		}),
		c + "getDeclaredFields0(Z)[Ljava/lang/reflect/Field;": func(t *vm.Thread, a vm.Args) uint64 {
			return declared(t, t.VM.OfMirror(a.Ref(0)), "java/lang/reflect/Field", func(k *vm.Class) (l []vm.Ref) {
				for _, f := range k.Fields {
					if !a.Bool(1) || f.Access&vm.AccPublic != 0 {
						l = append(l, newField(t, f))
					}
				}
				return l
			})
		},
		c + "getDeclaredMethods0(Z)[Ljava/lang/reflect/Method;": func(t *vm.Thread, a vm.Args) uint64 {
			return declared(t, t.VM.OfMirror(a.Ref(0)), "java/lang/reflect/Method", func(k *vm.Class) (l []vm.Ref) {
				for _, x := range k.Methods {
					if x.Name[0] != '<' && (!a.Bool(1) || x.Access&vm.AccPublic != 0) {
						l = append(l, newMethod(t, x))
					}
				}
				return l
			})
		},
		c + "getDeclaredConstructors0(Z)[Ljava/lang/reflect/Constructor;": func(t *vm.Thread, a vm.Args) uint64 {
			return declared(t, t.VM.OfMirror(a.Ref(0)), "java/lang/reflect/Constructor", func(k *vm.Class) (l []vm.Ref) {
				for _, x := range k.Methods {
					if x.Name == "<init>" && (!a.Bool(1) || x.Access&vm.AccPublic != 0) {
						l = append(l, newMethod(t, x))
					}
				}
				return l
			})
		},
		c + "getRecordComponents0()[Ljava/lang/reflect/RecordComponent;": self(recordComponents),
		c + "getDeclaredClasses0()[Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			var l []*vm.Class
			if k.File != nil {
				for _, i := range k.File.InnerClasses() {
					if i.Outer == k.File.Name && i.Class != k.File.Name {
						d := t.LoadClass(k.Loader, i.Class)
						if d == nil {
							return 0
						}
						l = append(l, d)
					}
				}
			}
			return uint64(mirrors(t, l))
		}),
		c + "getDeclaringClass0()Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if i := inner(k); i != nil && i.Outer != "" {
				if d := t.LoadClass(k.Loader, i.Outer); d != nil {
					return uint64(d.Mirror)
				}
			}
			return 0
		}),
		c + "getSimpleBinaryName0()Ljava/lang/String;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if i := inner(k); i != nil && i.Name != "" {
				return uint64(t.NewString(i.Name))
			}
			return 0
		}),
		c + "getEnclosingMethod0()[Ljava/lang/Object;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if k.File == nil {
				return 0
			}
			class, method, desc := k.File.Enclosing()
			if class == "" {
				return 0
			}
			d := t.LoadClass(k.Loader, class)
			r := t.NewArray(t.VM.ArrayOf(t.VM.Well.Object), 3)
			if d == nil || r == 0 {
				return 0
			}
			t.VM.SetElem(r, 0, d.Mirror)
			if method != "" {
				t.VM.SetElem(r, 1, t.NewString(method))
				t.VM.SetElem(r, 2, t.NewString(desc))
			}
			return uint64(r)
		}),
		c + "getNestHost0()Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 { return uint64(k.Nest(t).Mirror) }),
		c + "getNestMembers0()[Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			h := k.Nest(t)
			l := []*vm.Class{h}
			if h.File != nil {
				for _, n := range h.File.NestMembers() {
					d := t.LoadClass(h.Loader, n)
					if d == nil {
						t.Catch()
						continue
					}
					if d.Nest(t) == h {
						l = append(l, d)
					}
				}
			}
			if k != h && k.Hidden {
				l = append(l, k)
			}
			return uint64(mirrors(t, l))
		}),
		c + "getPermittedSubclasses0()[Ljava/lang/Class;": self(func(t *vm.Thread, k *vm.Class) uint64 {
			if k.File == nil || k.File.PermittedSubclasses() == nil {
				return 0
			}
			var l []*vm.Class
			for _, n := range k.File.PermittedSubclasses() {
				if d := t.LoadClass(k.Loader, n); d != nil {
					l = append(l, d)
				} else {
					t.Catch()
				}
			}
			return uint64(mirrors(t, l))
		}),

		"java/lang/ClassLoader.defineClass0(Ljava/lang/ClassLoader;Ljava/lang/Class;Ljava/lang/String;[BIILjava/security/ProtectionDomain;ZILjava/lang/Object;)Ljava/lang/Class;": defineHidden,
		"java/lang/ClassLoader.defineClass1(Ljava/lang/ClassLoader;Ljava/lang/String;[BIILjava/security/ProtectionDomain;Ljava/lang/String;)Ljava/lang/Class;": func(t *vm.Thread, a vm.Args) uint64 {
			return define(t, t.VM.LoaderOf(a.Ref(0)), a.Ref(1), a.Ref(2), a.Int(3), a.Int(4), vm.DefineOptions{Domain: a.Ref(5)})
		},
		"java/lang/ClassLoader.defineClass2(Ljava/lang/ClassLoader;Ljava/lang/String;Ljava/nio/ByteBuffer;IILjava/security/ProtectionDomain;Ljava/lang/String;)Ljava/lang/Class;": func(t *vm.Thread, a vm.Args) uint64 {
			b := a.Ref(2)
			p := t.VM.Long(b, t.VM.ClassOf(b).FindField("address", "J").Offset)
			return defineBytes(t, t.VM.LoaderOf(a.Ref(0)), a.Ref(1), memory(t, 0, p+int64(a.Int(3)), int64(a.Int(4))), vm.DefineOptions{Domain: a.Ref(5)})
		},
		"java/lang/ClassLoader.findBootstrapClass(Ljava/lang/String;)Ljava/lang/Class;": func(t *vm.Thread, a vm.Args) uint64 {
			n := vm.Internal(t.VM.Text(a.Ref(0)))
			if strings.HasPrefix(n, "[") {
				return 0
			}
			if k := t.TryLoad(t.VM.Boot, n); k != nil {
				return uint64(k.Mirror)
			}
			return 0
		},
		"java/lang/ClassLoader.findLoadedClass0(Ljava/lang/String;)Ljava/lang/Class;": func(t *vm.Thread, a vm.Args) uint64 {
			if a.Ref(1) == 0 {
				return 0
			}
			if k := t.VM.LoaderOf(a.Ref(0)).Loaded(vm.Internal(t.VM.Text(a.Ref(1)))); k != nil {
				return uint64(k.Mirror)
			}
			return 0
		},
		"java/lang/ClassLoader.retrieveDirectives()Ljava/lang/AssertionStatusDirectives;": func(t *vm.Thread, _ vm.Args) uint64 {
			k := t.LoadClass(t.VM.Boot, "java/lang/AssertionStatusDirectives")
			if k == nil {
				return 0
			}
			r := t.Construct(k, "()V")
			for f, e := range map[string]vm.Ref{"classes": newStrings(t, nil), "packages": newStrings(t, nil), "classEnabled": t.NewArray(t.VM.Well.Arrays['Z'], 0), "packageEnabled": t.NewArray(t.VM.Well.Arrays['Z'], 0)} {
				for _, x := range k.Fields {
					if x.Name == f && r != 0 {
						t.VM.SetRef(r, x.Offset, e)
					}
				}
			}
			return uint64(r)
		},

		"java/lang/Module.defineModule0(Ljava/lang/Module;ZLjava/lang/String;Ljava/lang/String;[Ljava/lang/Object;)V": defineModule,
		"java/lang/Module.addReads0(Ljava/lang/Module;Ljava/lang/Module;)V":                                           null, // the library checks access itself
		"java/lang/Module.addExports0(Ljava/lang/Module;Ljava/lang/String;Ljava/lang/Module;)V":                       null,
		"java/lang/Module.addExportsToAll0(Ljava/lang/Module;Ljava/lang/String;)V":                                    null,
		"java/lang/Module.addExportsToAllUnnamed0(Ljava/lang/Module;Ljava/lang/String;)V":                             null,
		"jdk/internal/loader/BootLoader.setBootLoaderUnnamedModule0(Ljava/lang/Module;)V": func(t *vm.Thread, a vm.Args) uint64 {
			t.VM.Boot.SetUnnamed(a.Ref(0))
			return 0
		},
		"jdk/internal/loader/BootLoader.getSystemPackageLocation(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			if n := t.VM.Image.Module(vm.Internal(t.VM.Text(a.Ref(0)))); n != "" && t.VM.Boot.HasPackage(vm.Internal(t.VM.Text(a.Ref(0)))) {
				return uint64(t.NewString("jrt:/" + n))
			}
			return 0
		},
		"jdk/internal/loader/BootLoader.getSystemPackageNames()[Ljava/lang/String;": func(t *vm.Thread, _ vm.Args) uint64 {
			return uint64(newStrings(t, t.VM.Boot.Packages()))
		},

		"jdk/internal/loader/NativeLibraries.findBuiltinLib(Ljava/lang/String;)Ljava/lang/String;": func(t *vm.Thread, a vm.Args) uint64 {
			n := t.VM.Text(a.Ref(0))
			if builtin[strings.TrimSuffix(strings.TrimPrefix(n, "lib"), ".so")] {
				return uint64(a.Ref(0))
			}
			return 0
		},
		"jdk/internal/loader/NativeLibraries.load(Ljdk/internal/loader/NativeLibraries$NativeLibraryImpl;Ljava/lang/String;ZZ)Z": func(t *vm.Thread, a vm.Args) uint64 {
			n := t.VM.Text(a.Ref(1))
			n = n[strings.LastIndexByte(n, '/')+1:]
			if !builtin[strings.TrimSuffix(strings.TrimPrefix(n, "lib"), ".so")] && !useLibrary(t.VM, n) {
				if a.Bool(3) {
					t.Throw("java/lang/UnsatisfiedLinkError", t.VM.Text(a.Ref(1))+": this virtual machine cannot load native libraries")
				}
				return 0
			}
			k := t.VM.ClassOf(a.Ref(0))
			t.VM.SetLong(a.Ref(0), k.FindField("handle", "J").Offset, 1)
			if f := k.FindField("jniVersion", "I"); f != nil {
				t.VM.SetInt(a.Ref(0), f.Offset, 0x180000)
			}
			return 1
		},
		"jdk/internal/loader/NativeLibraries.unload(Ljava/lang/String;ZJ)V":                                                              null,
		"jdk/internal/loader/NativeLibrary.findEntry0(JLjava/lang/String;)J":                                                             null,
		"jdk/internal/loader/RawNativeLibraries.load0(Ljdk/internal/loader/RawNativeLibraries$RawNativeLibraryImpl;Ljava/lang/String;)Z": null,
		"jdk/internal/loader/RawNativeLibraries.unload0(Ljava/lang/String;J)V":                                                           null,
		"java/io/ObjectStreamClass.hasStaticInitializer(Ljava/lang/Class;)Z": func(t *vm.Thread, a vm.Args) uint64 {
			k := t.Class(a.Ref(0))
			return vm.Bool(k != nil && k.Declared("<clinit>", "()V") != nil)
		},
		"java/io/ObjectStreamClass.initNative()V": null,
		"java/lang/invoke/LambdaProxyClassArchive.addToArchive(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MemberName;Ljava/lang/invoke/MethodType;Ljava/lang/Class;)V":   null,
		"java/lang/invoke/LambdaProxyClassArchive.findFromArchive(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MethodType;Ljava/lang/invoke/MemberName;Ljava/lang/invoke/MethodType;)Ljava/lang/Class;": null,
		"jdk/internal/vm/VMSupport.getVMTemporaryDirectory()Ljava/lang/String;":                       func(t *vm.Thread, _ vm.Args) uint64 { return uint64(t.NewString("/tmp")) },
		"jdk/internal/vm/VMSupport.initAgentProperties(Ljava/util/Properties;)Ljava/util/Properties;": func(_ *vm.Thread, a vm.Args) uint64 { return uint64(a.Ref(0)) },
		"jdk/internal/misc/Unsafe.writeback0(J)V":                                                     null,
	} {
		m.Register(n, f)
	}
}

// builtin are the libraries of the JDK itself. Their native methods are in this package.
var builtin = map[string]bool{"java": true, "nio": true, "net": true, "zip": true, "verify": true, "jimage": true, "management": true, "management_ext": true,
	"extnet": true, "prefs": true, "instrument": true, "jaas": true, "syslookup": true, "rmi": true, "awt": true, "awt_headless": true, "java2d": true, "javajpeg": true, "lcms": true, "mlib_image": true}

func inner(k *vm.Class) *classfile.Inner {
	if k.File != nil {
		l := k.File.InnerClasses()
		for i := range l {
			if e := &l[i]; e.Class == k.File.Name {
				return e
			}
		}
	}
	return nil
}

func mirrors(t *vm.Thread, l []*vm.Class) vm.Ref {
	r := t.NewArray(t.VM.ArrayOf(t.VM.Well.Class), len(l))
	if r == 0 {
		return 0
	}
	for i, c := range l {
		t.VM.SetElem(r, i, c.Mirror)
	}
	return r
}

// newBytes copies b into a byte[], null when there is none.
func newBytes(t *vm.Thread, b []byte) vm.Ref {
	if b == nil {
		return 0
	}
	r := t.NewArray(t.VM.Well.Arrays['B'], len(b))
	if r != 0 {
		copy(t.VM.Bytes(r), b)
	}
	return r
}

func newText(t *vm.Thread, s string) vm.Ref {
	if s == "" {
		return 0
	}
	return t.NewString(s)
}

func forName(t *vm.Thread, a vm.Args) uint64 {
	if a.Ref(0) == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	name := t.VM.Text(a.Ref(0))
	l := t.VM.LoaderOf(a.Ref(2))
	var k *vm.Class
	if !strings.Contains(name, "/") {
		if k = t.TryLoad(l, vm.Internal(name)); k == nil && t.Exception() != 0 {
			return 0
		}
	}
	if k == nil {
		t.Throw("java/lang/ClassNotFoundException", name)
		return 0
	}
	if a.Bool(1) && k.Elem == nil && !t.Init(k) {
		return 0
	}
	return uint64(k.Mirror)
}

// declared makes an array of the members that list finds. What a list returns is held by the native method.
func declared(t *vm.Thread, k *vm.Class, kind string, list func(*vm.Class) []vm.Ref) uint64 {
	c := t.LoadClass(t.VM.Boot, kind)
	if c == nil || k.Elem == nil && k.Prim == 0 && !t.Link(k) {
		return 0
	}
	l := list(k)
	if t.Exception() != 0 {
		return 0
	}
	r := t.NewArray(t.VM.ArrayOf(c), len(l))
	if r == 0 {
		return 0
	}
	for i, e := range l {
		t.VM.SetElem(r, i, e)
	}
	return uint64(r)
}

func newField(t *vm.Thread, f *vm.Field) vm.Ref {
	if t.Exception() != 0 {
		return 0
	}
	typ := t.TypeClass(f.Class.Loader, f.Desc)
	if typ == nil {
		return 0
	}
	trusted := f.Access&vm.AccFinal != 0 && (f.Static() || f.Class.Hidden || f.Class.File.IsRecord)
	return t.Construct(t.LoadClass(t.VM.Boot, "java/lang/reflect/Field"), "(Ljava/lang/Class;Ljava/lang/String;Ljava/lang/Class;IZILjava/lang/String;[B)V",
		uint64(f.Class.Mirror), uint64(t.Intern(f.Name)), uint64(typ.Mirror), uint64(f.Access), vm.Bool(trusted), uint64(f.Slot),
		uint64(newText(t, f.Info.Signature())), uint64(newBytes(t, f.Info.Annotations())))
}

func newMethod(t *vm.Thread, x *vm.Method) vm.Ref {
	if t.Exception() != 0 {
		return 0
	}
	l, i := x.Class.Loader, x.Info
	params, ret := classfile.Params(x.Desc)
	var types, throws []*vm.Class
	for _, p := range params {
		c := t.TypeClass(l, p)
		if c == nil {
			return 0
		}
		types = append(types, c)
	}
	for _, e := range i.Exceptions() {
		c := t.LoadClass(l, e)
		if c == nil {
			return 0
		}
		throws = append(throws, c)
	}
	if x.Name == "<init>" {
		return t.Construct(t.LoadClass(t.VM.Boot, "java/lang/reflect/Constructor"), "(Ljava/lang/Class;[Ljava/lang/Class;[Ljava/lang/Class;IILjava/lang/String;[B[B)V",
			uint64(x.Class.Mirror), uint64(mirrors(t, types)), uint64(mirrors(t, throws)), uint64(x.Access), uint64(x.Slot), uint64(newText(t, i.Signature())),
			uint64(newBytes(t, i.Annotations())), uint64(newBytes(t, i.ParamAnnots())))
	}
	r := t.TypeClass(l, ret)
	if r == nil {
		return 0
	}
	return t.Construct(t.LoadClass(t.VM.Boot, "java/lang/reflect/Method"), "(Ljava/lang/Class;Ljava/lang/String;[Ljava/lang/Class;Ljava/lang/Class;[Ljava/lang/Class;IILjava/lang/String;[B[B[B)V",
		uint64(x.Class.Mirror), uint64(t.Intern(x.Name)), uint64(mirrors(t, types)), uint64(r.Mirror), uint64(mirrors(t, throws)), uint64(x.Access), uint64(x.Slot),
		uint64(newText(t, i.Signature())), uint64(newBytes(t, i.Annotations())), uint64(newBytes(t, i.ParamAnnots())), uint64(newBytes(t, i.DefaultValue())))
}

func recordComponents(t *vm.Thread, k *vm.Class) uint64 {
	c := t.LoadClass(t.VM.Boot, "java/lang/reflect/RecordComponent")
	if c == nil || k.File == nil {
		return 0
	}
	r := t.NewArray(t.VM.ArrayOf(c), len(k.File.Record()))
	if r == 0 {
		return 0
	}
	for i := range k.File.Record() {
		x := &k.File.Record()[i]
		e := t.New(c)
		typ := t.TypeClass(k.Loader, x.Desc())
		if e == 0 || typ == nil {
			return 0
		}
		set := func(name, desc string, v vm.Ref) { t.VM.SetRef(e, c.FindField(name, desc).Offset, v) }
		set("clazz", "Ljava/lang/Class;", k.Mirror)
		set("name", "Ljava/lang/String;", t.Intern(x.Name()))
		set("type", "Ljava/lang/Class;", typ.Mirror)
		if a := k.Declared(x.Name(), "()"+x.Desc()); a != nil && !a.Static() {
			set("accessor", "Ljava/lang/reflect/Method;", newMethod(t, a))
		}
		set("signature", "Ljava/lang/String;", newText(t, x.Signature()))
		set("annotations", "[B", newBytes(t, x.Annotations()))
		set("typeAnnotations", "[B", newBytes(t, x.TypeAnnotations()))
		if t.Exception() != 0 {
			return 0
		}
		t.VM.SetElem(r, i, e)
	}
	return uint64(r)
}

func define(t *vm.Thread, l *vm.Loader, name, data vm.Ref, off, n int32, o vm.DefineOptions) uint64 {
	if data == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	b := t.VM.Bytes(data)
	if off < 0 || n < 0 || int(off)+int(n) > len(b) {
		t.Throw("java/lang/ArrayIndexOutOfBoundsException", "")
		return 0
	}
	return defineBytes(t, l, name, b[off:off+n], o)
}

func defineBytes(t *vm.Thread, l *vm.Loader, name vm.Ref, b []byte, o vm.DefineOptions) uint64 {
	s := ""
	if name != 0 {
		s = vm.Internal(t.VM.Text(name))
	}
	k := t.Define(l, s, t.VM.Lasting.Copy(classfile.Strip(b)), o)
	if k == nil {
		return 0
	}
	return uint64(k.Mirror)
}

// Flags of defineClass0.
const (
	defineNestmate = 1
	defineIsHidden = 2
)

func defineHidden(t *vm.Thread, a vm.Args) uint64 {
	flags := a.Int(8)
	o := vm.DefineOptions{Hidden: flags&defineIsHidden != 0, Domain: a.Ref(6), Data: a.Ref(9)}
	host := t.Class(a.Ref(1))
	if host == nil {
		return 0
	}
	if flags&defineNestmate != 0 {
		o.Host = host.Nest(t)
	}
	name := a.Ref(2)
	if o.Hidden {
		name = 0 // the name has a suffix that is not in the file
	}
	r := define(t, t.VM.LoaderOf(a.Ref(0)), name, a.Ref(3), a.Int(4), a.Int(5), o)
	if r == 0 {
		return 0
	}
	k := t.VM.OfMirror(vm.Ref(r))
	if !t.Link(k) || a.Bool(7) && !t.Init(k) {
		return 0
	}
	return r
}

func defineModule(t *vm.Thread, a vm.Args) uint64 {
	m := t.VM
	r := a.Ref(0)
	if r == 0 {
		t.Throw("java/lang/NullPointerException", "")
		return 0
	}
	l := m.LoaderOf(m.Ref(r, m.Well.Module.FindField("loader", "Ljava/lang/ClassLoader;").Offset))
	var packages []string
	if p := a.Ref(4); p != 0 {
		for i := range m.Length(p) {
			packages = append(packages, vm.Internal(m.Text(m.Elem(p, i))))
		}
	}
	l.DefineModule(r, packages)
	return 0
}
