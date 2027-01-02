import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.MethodHandle;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.lang.ref.WeakReference;
import java.lang.reflect.Field;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.jar.JarEntry;
import java.util.jar.JarOutputStream;

/** Class loaders that define classes from bytes built with the class file API. */
public class MoreClassLoaders {
    static final String GEN = "Gen";

    static int sink;

    static final MethodHandles.Lookup LOOKUP = MethodHandles.lookup();

    static {
        // A primitive ClassDesc fails with a NullPointerException while the invoke machinery has
        // not been initialised yet, so one method handle is resolved before anything else runs.
        try {
            MethodHandles.lookup().findStatic(Integer.class, "parseInt",
                MethodType.methodType(int.class, String.class));
        } catch (ReflectiveOperationException e) {
            throw new ExceptionInInitializerError(e);
        }
    }

    static void p(String label, boolean value) {
        System.out.println(label + ": " + value);
    }

    static void i(String label, int value) {
        System.out.println(label + ": " + value);
    }

    static void s(String label, String value) {
        System.out.println(label + ": " + value);
    }

    static void o(String label, Object value) {
        if (value == null) {
            System.out.println(label + ": null");
        } else {
            System.out.println(label + ": " + value.getClass().getName() + " " + value);
        }
    }

    // Messages of LinkageError and ClassCastException name classes and loaders, so only the
    // part before the first parenthesised group is printed.
    static void err(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName() + " " + head(t.getMessage()).replaceAll("@?\\b[0-9a-f]{6,8}\\b", "#"));
    }

    static String head(String message) {
        if (message == null) {
            return "null";
        }
        int cut = message.indexOf('(');
        String out = cut < 0 ? message : message.substring(0, cut);
        return out.trim().replaceAll("[ @]+", " ");
    }

    static byte[] generate(String name, int delta) {
        ClassDesc self = ClassDesc.of(name);
        ClassDesc ints = ClassDesc.ofDescriptor("I");
        ClassDesc objects = ClassDesc.ofDescriptor("Ljava/lang/Object;");
        int flags = ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC;
        return ClassFile.of().build(self, cb -> cb
            .withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER)
            .withSuperclass(ClassDesc.of(Object.class.getName()))
            .withField("counter", ints, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC)
            .withMethod("value", MethodTypeDesc.of(ints), flags,
                mb -> mb.withCode(code -> code.bipush(delta).ireturn()))
            .withMethod("add", MethodTypeDesc.of(ints, ints, ints), flags,
                mb -> mb.withCode(code -> code.iload(0).iload(1).iadd().ireturn()))
            .withMethod("delta", MethodTypeDesc.of(ints), flags,
                mb -> mb.withCode(code -> code.bipush(delta).ireturn()))
            .withMethod("<init>", MethodTypeDesc.ofDescriptor("()V"), ClassFile.ACC_PUBLIC,
                mb -> mb.withCode(code -> code
                    .aload(0)
                    .invokespecial(ClassDesc.of(Object.class.getName()), "<init>",
                        MethodTypeDesc.ofDescriptor("()V")).return_()))
            .withMethod("create", MethodTypeDesc.of(objects), flags,
                mb -> mb.withCode(code -> code
                    .new_(self).dup()
                    .invokespecial(self, "<init>", MethodTypeDesc.ofDescriptor("()V")).areturn()))
            .withMethod("same", MethodTypeDesc.of(objects, objects), flags,
                mb -> mb.withCode(code -> code.aload(0).checkcast(self).areturn()))
            .withMethod("<clinit>", MethodTypeDesc.ofDescriptor("()V"), ClassFile.ACC_STATIC,
                mb -> mb.withCode(code -> code
                    .bipush(delta).putstatic(self, "counter", ints).return_())));
    }

    /** A loader that finds the classes it was given bytes for and serves resources from a map. */
    static class MoreClassLoadersLoader extends ClassLoader {
        final String tag;
        final Map<String, byte[]> resources = new LinkedHashMap<>();
        int findClassCalls;
        int loadClassCalls;
        int findResourceCalls;

        MoreClassLoadersLoader(String tag) {
            this(MoreClassLoadersLoader.class.getClassLoader(), tag);
        }

        MoreClassLoadersLoader(ClassLoader parent, String tag) {
            super(parent);
            this.tag = tag;
        }

        Class<?> loaded(String name) {
            return findLoadedClass(name);
        }

        Class<?> redefine(String name, byte[] bytes) {
            return defineClass(name, bytes, 0, bytes.length);
        }

        @Override
        protected Class<?> findClass(String name) throws ClassNotFoundException {
            findClassCalls++;
            byte[] bytes = MoreClassLoaders.bytes(name);
            if (bytes == null) {
                throw new ClassNotFoundException(tag + " has no bytes for " + name);
            }
            return defineClass(name, bytes, 0, bytes.length);
        }

        @Override
        public Class<?> loadClass(String name) throws ClassNotFoundException {
            loadClassCalls++;
            return super.loadClass(name);
        }

        @Override
        public InputStream getResourceAsStream(String name) {
            findResourceCalls++;
            byte[] data = resources.get(name);
            if (data != null) {
                return new ByteArrayInputStream(data);
            }
            return getParent().getResourceAsStream(name);
        }

        String read(String name) throws IOException {
            try (InputStream in = getResourceAsStream(name)) {
                if (in == null) {
                    return null;
                }
                return new String(in.readAllBytes(), StandardCharsets.UTF_8);
            }
        }
    }

    static byte[] bytes(String name) {
        if (GEN.equals(name)) {
            return generate(GEN, 11);
        }
        if ("Other".equals(name)) {
            return generate("Other", 31);
        }
        return null;
    }

    static int call(Class<?> c, String name) throws Throwable {
        if ("add".equals(name)) {
            MethodHandle add = LOOKUP.unreflect(c.getMethod("add", int.class, int.class));
            return (Integer) add.invokeWithArguments(4, 5);
        }
        return (Integer) LOOKUP.unreflect(c.getMethod(name)).invoke();
    }

    static Object create(Class<?> c) throws Throwable {
        return LOOKUP.unreflect(c.getMethod("create")).invoke();
    }

    static Object same(Class<?> c, Object arg) throws Throwable {
        MethodHandle same = LOOKUP.unreflect(c.getMethod("same", Object.class));
        return same.invokeWithArguments(arg);
    }

    static void fromBytes() throws Throwable {
        MoreClassLoadersLoader loader = new MoreClassLoadersLoader("a");
        Class<?> gen = loader.loadClass(GEN);
        s("define.name", gen.getName());
        s("define.loader", gen.getClassLoader().getClass().getName());
        s("define.parent", gen.getClassLoader().getParent().getName());
        s("define.grandparent", gen.getClassLoader().getParent().getParent().getName());
        p("define.grandparentNull", gen.getClassLoader().getParent().getParent().getParent() == null);
        p("define.isInterface", gen.isInterface());
        p("define.isAnnotation", gen.isAnnotation());
        p("define.isEnum", gen.isEnum());
        p("define.isRecord", gen.isRecord());
        p("define.isSealed", gen.isSealed());
        p("define.superIsObject", gen.getSuperclass() == Object.class);
        i("define.findClass", loader.findClassCalls);
        i("define.loadClass", loader.loadClassCalls);
        i("define.value", call(gen, "value"));
        i("define.add", call(gen, "add"));
        i("define.delta", call(gen, "delta"));
        Field counter = gen.getField("counter");
        i("define.counter", counter.getInt(null));
        counter.setInt(null, 40);
        i("define.counterAfter", counter.getInt(null));
        i("define.fields", gen.getFields().length);
        i("define.ctors", gen.getDeclaredConstructors().length);
        i("define.methods", gen.getDeclaredMethods().length);
        List<String> names = new ArrayList<>();
        for (java.lang.reflect.Method m : gen.getDeclaredMethods()) {
            names.add(m.getName() + "/" + m.getModifiers());
        }
        Collections.sort(names);
        s("define.methodNames", String.join(" ", names));
        Object instance = create(gen);
        p("define.instance", instance.getClass() == gen);
        s("define.instanceName", instance.getClass().getName());
        p("define.instanceOfObject", instance instanceof Object);
        i("define.sameOwn", same(gen, instance) == instance ? 1 : 0);
    }

    static void twoLoaders() throws Throwable {
        MoreClassLoadersLoader a = new MoreClassLoadersLoader("a");
        MoreClassLoadersLoader b = new MoreClassLoadersLoader("b");
        Class<?> ca = a.loadClass(GEN);
        Class<?> cb = b.loadClass(GEN);
        p("same.namesEqual", ca.getName().equals(cb.getName()));
        p("same.classesEqual", ca == cb);
        p("same.loadersEqual", ca.getClassLoader() == cb.getClassLoader());
        i("same.aValue", call(ca, "value"));
        i("same.bValue", call(cb, "value"));
        i("same.aAdd", call(ca, "add"));
        i("same.aIsB", ca.isInstance(create(cb)) ? 1 : 0);
        p("same.aAssignableFromB", ca.isAssignableFrom(cb));
        p("same.bAssignableFromA", cb.isAssignableFrom(ca));
        Object ia = create(ca);
        Object ib = create(cb);
        p("same.instanceClasses", ia.getClass() != ib.getClass());
        try {
            java.lang.reflect.Method m = ca.getMethod("same", Object.class);
            Object bad = m.invoke(null, ib);
            s("same.invoke", String.valueOf(bad));
        } catch (java.lang.reflect.InvocationTargetException e) {
            err("same.invoke", e.getCause());
        }
        try {
            Class<?> bad = ca.asSubclass(cb);
            s("same.asSubclass", bad.getName());
        } catch (ClassCastException e) {
            err("same.asSubclass", e);
        }
        try {
            Object bad = same(ca, ib);
            s("same.checkcast", String.valueOf(bad));
        } catch (ClassCastException e) {
            err("same.checkcast", e);
        }
        try {
            Object bad = same(cb, ia);
            s("same.checkcastBack", String.valueOf(bad));
        } catch (ClassCastException e) {
            err("same.checkcastBack", e);
        }
        Field fa = ca.getField("counter");
        Field fb = cb.getField("counter");
        p("same.fieldsEqual", fa.equals(fb));
        i("same.fieldValues", fa.getInt(null) + fb.getInt(null));
        fa.setInt(null, 3);
        i("same.aAfterWrite", fa.getInt(null));
        i("same.bAfterWrite", fb.getInt(null));
    }

    static void delegation() throws Throwable {
        MoreClassLoadersLoader parent = new MoreClassLoadersLoader("p");
        parent.resources.put("parent.txt", "from parent".getBytes(StandardCharsets.UTF_8));
        Class<?> top = parent.loadClass(GEN);
        MoreClassLoadersLoader child = new MoreClassLoadersLoader(parent, "c");
        child.resources.put("child.txt", "from child".getBytes(StandardCharsets.UTF_8));
        Class<?> viaChild = child.loadClass(GEN);
        p("delegate.sameClass", viaChild == top);
        p("delegate.sameLoader", viaChild.getClassLoader() == parent);
        i("delegate.childFinds", child.findClassCalls);
        i("delegate.childLoads", child.loadClassCalls);
        i("delegate.parentFinds", parent.findClassCalls);
        Class<?> other = child.loadClass("Other");
        p("delegate.otherLocal", other.getClassLoader() == child);
        i("delegate.otherFinds", child.findClassCalls);
        child.loadClass("Other");
        i("delegate.cachedFinds", child.findClassCalls);
        i("delegate.childLoads2", child.loadClassCalls);
        p("delegate.isInstance", child.loadClass("Other").isInstance(top));
        try {
            Class<?> bad = parent.loadClass("Other");
            s("delegate.parentOnly", bad.getName());
        } catch (ClassNotFoundException e) {
            err("delegate.parentOnly", e);
        }
        s("delegate.childResource", child.read("child.txt"));
        s("delegate.parentResource", child.read("parent.txt"));
        i("delegate.childResourceLookups", child.findResourceCalls);
        p("delegate.missing", child.read("nothing.txt") == null);
        try {
            Class<?> bad = child.loadClass("Missing");
            s("delegate.missingClass", bad.getName());
        } catch (ClassNotFoundException e) {
            err("delegate.missingClass", e);
        }
        i("delegate.findClassForMissing", child.findClassCalls);
    }

    static void resources() throws Exception {
        MoreClassLoadersLoader loader = new MoreClassLoadersLoader("res");
        loader.resources.put("data.txt", "hello resources".getBytes(StandardCharsets.UTF_8));
        loader.resources.put("empty.txt", new byte[0]);
        loader.resources.put("nested/deep.txt", "deep".getBytes(StandardCharsets.UTF_8));
        loader.resources.put("binary.bin", new byte[] { 0, 1, (byte) 255, (byte) 128 });
        s("res.data", loader.read("data.txt"));
        i("res.dataLength", loader.read("data.txt").length());
        i("res.emptyLength", loader.read("empty.txt").length());
        s("res.deep", loader.read("nested/deep.txt"));
        i("res.binaryLength", loader.read("binary.bin").length());
        i("res.binaryFirst", loader.read("binary.bin").charAt(0));
        p("res.missing", loader.read("missing.txt") == null);
        p("res.urlForStream", loader.getResource("data.txt") == null);
        i("res.lookups", loader.findResourceCalls);
        p("res.parentHasIt", loader.getResourceAsStream("java/lang/Object.class") != null);
        i("res.afterParent", loader.findResourceCalls);
        InputStream in = loader.getResourceAsStream("data.txt");
        in.close();
        p("res.closedReadsNull", in.read() == -1);
    }

    static String read(InputStream in) throws IOException {
        if (in == null) {
            return "null";
        }
        try (InputStream stream = in) {
            return new String(stream.readAllBytes(), StandardCharsets.UTF_8);
        }
    }

    static void fromJar() throws Throwable {
        Path dir = Files.createTempDirectory("moreclassloaders");
        Path jar = dir.resolve("gens.jar");
        try (JarOutputStream out = new JarOutputStream(Files.newOutputStream(jar))) {
            out.putNextEntry(new JarEntry(GEN + ".class"));
            out.write(generate(GEN, 22));
            out.closeEntry();
            out.putNextEntry(new JarEntry("data.txt"));
            out.write("jartext".getBytes(StandardCharsets.UTF_8));
            out.closeEntry();
            out.putNextEntry(new JarEntry("nested/"));
            out.putNextEntry(new JarEntry("nested/more.txt"));
            out.write("more".getBytes(StandardCharsets.UTF_8));
            out.closeEntry();
            out.closeEntry();
        }
        s("jar.scheme", jar.toUri().getScheme());
        URLClassLoader urls = new URLClassLoader(new URL[] { jar.toUri().toURL() });
        try {
            Class<?> gen = urls.loadClass(GEN);
            s("jar.name", gen.getName());
            p("jar.ownLoader", gen.getClassLoader() == urls);
            s("jar.parentName", urls.getParent().getName());
            i("jar.value", call(gen, "value"));
            i("jar.add", call(gen, "add"));
            i("jar.counter", gen.getField("counter").getInt(null));
            s("jar.resource", read(urls.getResourceAsStream("data.txt")));
            s("jar.nested", read(urls.getResourceAsStream("nested/more.txt")));
            p("jar.missing", urls.getResourceAsStream("nope.txt") == null);
            i("jar.urlCount", urls.getURLs().length);
            i("jar.resourceCount", Collections.list(urls.getResources("data.txt")).size());
            URL url = urls.getResource("data.txt");
            p("jar.urlFound", url != null);
            s("jar.urlProtocol", url == null ? "none" : url.getProtocol());
            s("jar.urlPort", url == null ? "none" : String.valueOf(url.getPort()));
        } finally {
            urls.close();
        }
        try {
            InputStream after = urls.getResourceAsStream("data.txt");
            s("jar.afterClose", after == null ? "null" : "stream");
        } catch (Exception e) {
            errName("jar.afterClose", e);
        }
        try {
            Class<?> late = urls.loadClass(GEN);
            s("jar.afterCloseClass", late.getName());
        } catch (ClassNotFoundException e) {
            err("jar.afterCloseClass", e);
        }
        p("jar.deleted", Files.deleteIfExists(jar));
    }

    static void forName() throws Throwable {
        MoreClassLoadersLoader lazy = new MoreClassLoadersLoader("u");
        Class<?> cold = Class.forName(GEN, false, lazy);
        Field counter = cold.getField("counter");
        i("forName.counterBefore", counter.getInt(null));
        i("forName.value", call(cold, "value"));
        i("forName.counterAfter", counter.getInt(null));
        MoreClassLoadersLoader eager = new MoreClassLoadersLoader("i");
        Class<?> warm = Class.forName(GEN, true, eager);
        i("forName.warmCounter", warm.getField("counter").getInt(null));
        p("forName.cached", Class.forName(GEN, true, eager) == warm);
        p("forName.byLoader", Class.forName(GEN, false, eager) == warm);
        p("forName.callerLoader", Class.forName("MoreClassLoaders", false, eager).getClassLoader()
            == MoreClassLoaders.class.getClassLoader());
        s("forName.jdkClass", Class.forName("java.lang.String", true, eager).getName());
        try {
            Class<?> bad = Class.forName(GEN);
            s("forName.callerName", bad.getName());
        } catch (ClassNotFoundException e) {
            err("forName.callerName", e);
        }
        try {
            Class<?> bad = Class.forName("Missing", true, eager);
            s("forName.missing", bad.getName());
        } catch (ClassNotFoundException e) {
            err("forName.missing", e);
        }
        try {
            Class<?> bad = Class.forName("Gen", true, null);
            s("forName.bootstrap", bad.getName());
        } catch (ClassNotFoundException e) {
            err("forName.bootstrap", e);
        }
    }

    static void errName(String label, Throwable t) {
        System.out.println(label + ": " + t.getClass().getName());
    }

    static void linkage() throws Throwable {
        MoreClassLoadersLoader loader = new MoreClassLoadersLoader("dup");
        Class<?> first = loader.loadClass(GEN);
        i("linkage.first", call(first, "value"));
        try {
            Class<?> second = loader.redefine(GEN, generate(GEN, 99));
            s("linkage.second", second.getName());
        } catch (LinkageError e) {
            err("linkage.duplicate", e);
        }
        p("linkage.firstStillThere", loader.loaded(GEN) == first);
        try {
            Class<?> bad = loader.redefine("Other", generate(GEN, 7));
            s("linkage.mismatch", bad.getName());
        } catch (LinkageError e) {
            err("linkage.mismatch", e);
        }
        try {
            Class<?> bad = loader.redefine("Broken", new byte[] { 1, 2, 3, 4, 5 });
            s("linkage.broken", bad.getName());
        } catch (LinkageError e) {
            err("linkage.broken", e);
        }
        p("linkage.otherDefined", loader.loaded("Other") != null);
        MoreClassLoadersLoader other = new MoreClassLoadersLoader("dup2");
        p("linkage.secondLoader", other.redefine(GEN, generate(GEN, 99)) != first);
        i("linkage.secondValue", call(other.loaded(GEN), "value"));
    }

    static WeakReference<Class<?>> defineWeak() throws ClassNotFoundException {
        MoreClassLoadersLoader loader = new MoreClassLoadersLoader("weak");
        Class<?> gen = loader.loadClass(GEN);
        return new WeakReference<>(gen);
    }

    static void unloading() {
        WeakReference<Class<?>> ref = null;
        try {
            ref = defineWeak();
        } catch (ClassNotFoundException e) {
            errName("unload.define", e);
        }
        boolean gone = false;
        for (int round = 0; round < 10 && !gone; round++) {
            byte[] junk = new byte[1 << 18];
            junk[round % junk.length] = (byte) round;
            MoreClassLoaders.sink = junk[0];
            System.gc();
            gone = ref != null && ref.get() == null;
        }
    }

    public static void main(String[] args) throws Throwable {
        fromBytes();
        twoLoaders();
        delegation();
        resources();
        fromJar();
        forName();
        linkage();
        unloading();
    }
}