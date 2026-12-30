package gopher.relink;

import static java.lang.constant.ConstantDescs.CD_Object;
import static java.lang.constant.ConstantDescs.CD_String;
import static java.lang.constant.ConstantDescs.CD_int;
import static java.lang.constant.ConstantDescs.CD_void;
import static org.junit.jupiter.api.Assertions.assertArrayEquals;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertSame;
import static org.junit.jupiter.api.Assertions.assertThrows;

import gopher.synth.ClassIndex;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.lang.classfile.ClassBuilder;
import java.lang.classfile.ClassFile;
import java.lang.classfile.CodeBuilder;
import java.lang.classfile.Opcode;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.DirectMethodHandleDesc;
import java.lang.constant.DynamicCallSiteDesc;
import java.lang.constant.MethodHandleDesc;
import java.lang.constant.MethodTypeDesc;
import java.lang.invoke.LambdaMetafactory;
import java.lang.invoke.MethodHandles;
import java.lang.invoke.MethodType;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.function.Consumer;
import java.util.jar.Attributes;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.JarOutputStream;
import java.util.jar.Manifest;
import java.util.logging.Logger;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

/** All names of the game are made up. A plugin is built against those of Spigot and runs with the others. */
class TranslationTest {
    private static final String PLACE = "org/bukkit/craftbukkit/v1_21_R7/";
    private static final String NAMES = """
            tiny\t2\t0\tmojang\tspigot
            c\tnet/minecraft/test/Animal\tnet/minecraft/test/Tier
            \tm\t(Lnet/minecraft/test/Food;)I\tfeed\ta
            \tm\t()I\tlegs\tb
            \tm\t(Ljava/lang/String;)I\tsecret\tc
            \tf\tI\tage\ta
            \tf\tLnet/minecraft/test/Food;\tlunch\tb
            c\tnet/minecraft/test/Dog\tnet/minecraft/test/Hund
            \tm\t()I\tbark\ta
            \tf\tI\tfleas\tb
            c\tnet/minecraft/test/Food\tnet/minecraft/test/Futter
            c\tnet/minecraft/test/Taste\tnet/minecraft/test/Geschmack
            \tm\t(Lnet/minecraft/test/Food;)I\trate\ta
            c\tnet/minecraft/test/Same\tnet/minecraft/test/Same
            c\tnet/minecraft/test/Kind\tnet/minecraft/test/Art
            c\tnet/minecraft/test/SimpleKind\tnet/minecraft/test/Kind
            c\torg/bukkit/craftbukkit/CraftThing\torg/bukkit/craftbukkit/v1_21_R7/CraftThing
            """;
    private static final ClassDesc MAIN = ClassDesc.of("plugin.Main");
    private static final ClassDesc PUPPY = ClassDesc.of("plugin.Puppy");
    private static final MethodTypeDesc TO_INT = MethodTypeDesc.of(CD_int);

    private final Map<String, byte[]> server = new LinkedHashMap<>();
    private final ClassIndex index = new ClassIndex(this::classFile);

    @TempDir
    private Path folder;

    private static ClassDesc game(String name) {
        return ClassDesc.of("net.minecraft.test." + name);
    }

    private byte[] classFile(String name) {
        byte[] own = server.get(name);
        try (InputStream in = TranslationTest.class.getResourceAsStream('/' + name.replace('.', '/') + ".class")) {
            return own != null || in == null ? own : in.readAllBytes();
        } catch (IOException e) {
            throw new IllegalStateException(e);
        }
    }

    private static byte[] type(ClassDesc self, ClassDesc parent, Consumer<ClassBuilder> body) {
        return ClassFile.of().build(self, type -> {
            type.withFlags(ClassFile.ACC_PUBLIC).withSuperclass(parent);
            type.withMethodBody("<init>", MethodTypeDesc.of(CD_void), ClassFile.ACC_PUBLIC, code ->
                    code.aload(0).invokespecial(parent, "<init>", MethodTypeDesc.of(CD_void)).return_());
            body.accept(type);
        });
    }

    private static void number(ClassBuilder type, String name, MethodTypeDesc form, int flags, int result) {
        type.withMethodBody(name, form, flags, code -> code.loadConstant(result).ireturn());
    }

    @BeforeEach
    void makeServer() throws IOException {
        ClassDesc food = game("Food");
        MethodTypeDesc eats = MethodTypeDesc.of(CD_int, food);
        server.put("net.minecraft.test.Food", type(food, CD_Object, type -> { }));
        for (String name : new String[] {"Same", "Kind", "SimpleKind"}) {
            server.put("net.minecraft.test." + name, type(game(name), CD_Object, type -> { }));
        }
        server.put("net.minecraft.test.Animal", type(game("Animal"), CD_Object, type -> {
            type.withField("age", CD_int, ClassFile.ACC_PUBLIC);
            type.withField("lunch", food, ClassFile.ACC_PUBLIC);
            number(type, "feed", eats, ClassFile.ACC_PUBLIC, 1);
            number(type, "legs", TO_INT, ClassFile.ACC_PUBLIC, 4);
            number(type, "secret", MethodTypeDesc.of(CD_int, CD_String), ClassFile.ACC_PRIVATE, 7);
        }));
        server.put("net.minecraft.test.Dog", type(game("Dog"), game("Animal"), type ->
                number(type.withField("fleas", CD_int, ClassFile.ACC_PUBLIC), "bark", TO_INT, ClassFile.ACC_PUBLIC, 2)));
        server.put("net.minecraft.test.Taste", ClassFile.of().build(game("Taste"), type -> type
                .withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_INTERFACE | ClassFile.ACC_ABSTRACT)
                .withMethod("rate", eats, ClassFile.ACC_PUBLIC | ClassFile.ACC_ABSTRACT, method -> { })));
        server.put("org.bukkit.craftbukkit.CraftThing", type(ClassDesc.of("org.bukkit.craftbukkit.CraftThing"), game("Dog"), type -> { }));
        server.put("net.minecraft.server.MinecraftServer", type(ClassDesc.of("net.minecraft.server.MinecraftServer"), CD_Object, type -> { }));
        SpigotNames.use(SpigotNames.of(NAMES, PLACE));
    }

    @AfterEach
    void forget() {
        SpigotNames.use(null);
    }

    private final class Loader extends ClassLoader {
        private final Map<String, byte[]> plugin;

        Loader(Map<String, byte[]> plugin) {
            super(TranslationTest.class.getClassLoader());
            this.plugin = plugin;
        }

        @Override
        protected Class<?> findClass(String name) throws ClassNotFoundException {
            byte[] bytes = plugin.getOrDefault(name, server.get(name));
            if (bytes == null) {
                throw new ClassNotFoundException(name);
            }
            return defineClass(name, bytes, 0, bytes.length);
        }
    }

    private Path jar(Map<String, byte[]> classes, String descriptor, String namespace) throws IOException {
        Path file = Files.createTempFile(folder, "plugin", ".jar");
        Manifest manifest = new Manifest();
        manifest.getMainAttributes().put(Attributes.Name.MANIFEST_VERSION, "1.0");
        if (namespace != null) {
            manifest.getMainAttributes().putValue("paperweight-mappings-namespace", namespace);
        }
        try (OutputStream out = Files.newOutputStream(file); JarOutputStream jar = new JarOutputStream(out, manifest)) {
            jar.putNextEntry(new JarEntry(descriptor));
            for (Map.Entry<String, byte[]> type : classes.entrySet()) {
                jar.putNextEntry(new JarEntry(type.getKey().replace('.', '/') + ".class"));
                jar.write(type.getValue());
            }
        }
        return file;
    }

    /** Loads the plugin like the server does and calls a method of its main class. */
    private Object run(Map<String, byte[]> classes, String method) throws Exception {
        return run(classes, method, "plugin.yml");
    }

    private Object run(Map<String, byte[]> classes, String method, String descriptor) throws Exception {
        Path file = jar(classes, descriptor, null);
        Logger quiet = Logger.getAnonymousLogger();
        Relinker relinker = new Relinker(index, file, false, true, quiet);
        Map<String, byte[]> linked = new LinkedHashMap<>();
        classes.forEach((name, bytes) -> linked.put(name, relinker.process(name.replace('.', '/') + ".class", bytes)));
        Class<?> main = new Loader(linked).loadClass(MAIN.packageName() + "." + MAIN.displayName());
        return main.getMethod(method).invoke(null);
    }

    private static byte[] main(Consumer<CodeBuilder> body) {
        return type(MAIN, CD_Object, type ->
                type.withMethodBody("run", TO_INT, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, body::accept));
    }

    /** What a class has from above is found there, and a method with the same name in the class itself is another one. */
    @Test
    void membersKeepTheirMeaning() throws Exception {
        ClassDesc dog = game("Hund");
        byte[] main = main(code -> code.new_(dog).dup().invokespecial(dog, "<init>", MethodTypeDesc.of(CD_void)).astore(0)
                .aload(0).bipush(10).putfield(dog, "a", CD_int)
                .aload(0).invokevirtual(dog, "a", TO_INT)
                .aload(0).invokevirtual(dog, "b", TO_INT).iadd()
                .aload(0).aconst_null().invokevirtual(dog, "a", MethodTypeDesc.of(CD_int, game("Futter"))).iadd()
                .aload(0).getfield(dog, "a", CD_int).iadd()
                .aload(0).getfield(dog, "b", CD_int).iadd()
                .aload(0).getfield(dog, "b", game("Futter")).ifThen(Opcode.IFNONNULL, some -> some.iconst_0().ireturn())
                .ireturn());
        assertEquals(2 + 4 + 1 + 10, run(Map.of("plugin.Main", main), "run"));
    }

    @Test
    void classesOfCraftBukkitLoseTheirVersion() throws Exception {
        ClassDesc thing = ClassDesc.ofInternalName(PLACE + "CraftThing");
        byte[] main = main(code -> code.new_(thing).dup().invokespecial(thing, "<init>", MethodTypeDesc.of(CD_void))
                .invokevirtual(thing, "a", TO_INT).ireturn());
        assertEquals(2, run(Map.of("plugin.Main", main), "run"));
        assertEquals("org/bukkit/craftbukkit/util/Unlisted", SpigotNames.here().type(PLACE + "util/Unlisted"));
    }

    /** The game calls the methods that a plugin overrides, others of the plugin keep their names. */
    @Test
    void overridesStayOverrides() throws Exception {
        ClassDesc dog = game("Hund");
        MethodTypeDesc eats = MethodTypeDesc.of(CD_int, game("Futter"));
        MethodTypeDesc hidden = MethodTypeDesc.of(CD_int, CD_String);
        byte[] puppy = type(PUPPY, dog, type -> {
            number(type, "a", eats, ClassFile.ACC_PUBLIC, 100);
            number(type, "c", hidden, ClassFile.ACC_PUBLIC, 1000);
            type.withField("b", CD_int, ClassFile.ACC_PUBLIC);
        });
        ClassDesc child = ClassDesc.of("plugin.Child");
        byte[] main = main(code -> code.new_(child).dup().invokespecial(child, "<init>", MethodTypeDesc.of(CD_void)).astore(0)
                .aload(0).bipush(50).putfield(child, "b", CD_int)
                .aload(0).aconst_null().invokevirtual(game("Tier"), "a", eats)
                .aload(0).aconst_null().invokevirtual(child, "a", eats).iadd()
                .aload(0).aconst_null().invokevirtual(child, "c", hidden).iadd()
                .aload(0).getfield(child, "b", CD_int).iadd().ireturn());
        Map<String, byte[]> plugin = Map.of("plugin.Main", main, "plugin.Puppy", puppy, "plugin.Child", type(child, PUPPY, type -> { }));
        assertEquals(100 + 100 + 1000 + 50, run(plugin, "run"));
    }

    @Test
    void lambdasImplementTheInterfaceOfToday() throws Exception {
        ClassDesc taste = game("Geschmack");
        MethodTypeDesc rate = MethodTypeDesc.of(CD_int, game("Futter"));
        DirectMethodHandleDesc factory = ConstantDescs.ofCallsiteBootstrap(LambdaMetafactory.class.describeConstable().orElseThrow(),
                "metafactory", ConstantDescs.CD_CallSite, ConstantDescs.CD_MethodType, ConstantDescs.CD_MethodHandle, ConstantDescs.CD_MethodType);
        byte[] main = type(MAIN, CD_Object, type -> {
            number(type, "taste", rate, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, 9);
            type.withMethodBody("run", TO_INT, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code
                    .invokedynamic(DynamicCallSiteDesc.of(factory, "a", MethodTypeDesc.of(taste),
                            rate, MethodHandleDesc.ofMethod(DirectMethodHandleDesc.Kind.STATIC, MAIN, "taste", rate), rate))
                    .aconst_null().invokeinterface(taste, "a", rate).ireturn());
        });
        assertEquals(9, run(Map.of("plugin.Main", main), "run"));
    }

    /** Code that looks for names at run time gets what those names mean here. */
    @Test
    void reflectionFindsTheNamesOfSpigot() throws Exception {
        ClassDesc field = ClassDesc.of("java.lang.reflect.Field");
        ClassDesc method = ClassDesc.of("java.lang.reflect.Method");
        ClassDesc object = CD_Object;
        byte[] main = main(code -> code
                .loadConstant("net.minecraft.test.Hund").invokestatic(ConstantDescs.CD_Class, "forName",
                        MethodTypeDesc.of(ConstantDescs.CD_Class, CD_String)).astore(0)
                .aload(0).invokevirtual(ConstantDescs.CD_Class, "newInstance", MethodTypeDesc.of(object)).astore(1)
                .aload(0).loadConstant("a").invokevirtual(ConstantDescs.CD_Class, "getField", MethodTypeDesc.of(field, CD_String))
                .aload(1).bipush(30).invokevirtual(field, "setInt", MethodTypeDesc.of(CD_void, object, CD_int))
                .aload(0).loadConstant("b").iconst_0().anewarray(ConstantDescs.CD_Class)
                .invokevirtual(ConstantDescs.CD_Class, "getMethod", MethodTypeDesc.of(method, CD_String, ConstantDescs.CD_Class.arrayType()))
                .aload(1).iconst_0().anewarray(object).invokevirtual(method, "invoke", MethodTypeDesc.of(object, object, object.arrayType()))
                .checkcast(ConstantDescs.CD_Integer).invokevirtual(ConstantDescs.CD_Integer, "intValue", TO_INT)
                .aload(1).checkcast(game("Hund")).getfield(game("Hund"), "a", CD_int).iadd().ireturn());
        assertEquals(34, run(Map.of("plugin.Main", main), "run"));
    }

    /** Kind is what Spigot calls SimpleKind. */
    @Test
    void pluginsOfPaperMeanTheNamesOfToday() throws Exception {
        MethodTypeDesc toString = MethodTypeDesc.of(CD_String);
        for (Map.Entry<String, String> entry : Map.of("Kind", "Kind", "Art", "Kind", "SimpleKind", "SimpleKind").entrySet()) {
            byte[] main = type(MAIN, CD_Object, type -> type.withMethodBody("run", toString, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                    code -> code.loadConstant("net.minecraft.test." + entry.getKey())
                            .invokestatic(ConstantDescs.CD_Class, "forName", MethodTypeDesc.of(ConstantDescs.CD_Class, CD_String))
                            .invokevirtual(ConstantDescs.CD_Class, "getSimpleName", toString).areturn()));
            assertEquals(entry.getValue(), run(Map.of("plugin.Main", main), "run", "paper-plugin.yml"));
        }
        assertEquals("SimpleKind", Reflections.forName("net.minecraft.test.Kind", false, new Loader(Map.of())).getSimpleName());
    }

    @Test
    void namesOfTodayAreFoundAsWell() throws Throwable {
        assertEquals("[Lnet.minecraft.test.Dog;", Reflections.forName("[Lnet.minecraft.test.Hund;", false, new Loader(Map.of())).getName());
        Class<?> dog = Reflections.forName("net.minecraft.test.Dog", false, new Loader(Map.of()));
        assertEquals("bark", Reflections.getMethod(dog, "bark").getName());
        assertEquals("age", Reflections.getField(dog, "age").getName());
        assertEquals("secret", Reflections.getDeclaredMethod(dog.getSuperclass(), "c", String.class).getName());
        assertThrows(NoSuchFieldException.class, () -> Reflections.getDeclaredField(dog, "a"));
        assertEquals("length", Reflections.getMethod(String.class, "length").getName());
        assertThrows(NoSuchMethodException.class, () -> Reflections.getMethod(dog, "a", (Class<?>) null));
        assertEquals("Hi", Reflections.findVirtual(MethodHandles.lookup(), String.class, "trim", MethodType.methodType(String.class))
                .invoke(" Hi "));
        assertEquals(int.class, Reflections.findGetter(MethodHandles.lookup(), dog, "b", int.class).type().returnType());
    }

    /** Many jars have classes for Paper beside those for Spigot. */
    @Test
    void classesWithNamesOfTodayStayAsTheyAre() {
        Translation translation = new Translation(SpigotNames.here(), index);
        ClassDesc dog = game("Dog");
        byte[] modern = main(code -> code.aconst_null().checkcast(dog).invokevirtual(dog, "a", TO_INT).ireturn());
        assertSame(modern, translation.translate(modern));
        byte[] unconcerned = main(code -> code.aconst_null().checkcast(CD_String).invokevirtual(CD_String, "length", TO_INT).ireturn());
        assertSame(unconcerned, translation.translate(unconcerned));
    }

    @Test
    void damagedClassesAreLeftAlone() {
        Translation translation = new Translation(SpigotNames.here(), index);
        byte[] whole = main(code -> code.aconst_null().checkcast(game("Hund")).invokevirtual(game("Hund"), "a", TO_INT).ireturn());
        byte[] half = Arrays.copyOf(whole, whole.length / 2);
        assertThrows(RuntimeException.class, () -> translation.translate(half));
        assertArrayEquals(half, Arrays.copyOf(whole, whole.length / 2));
    }

    /** Nothing here is ever loaded, but the scan sees it. */
    @Test
    void circlesEnd() throws Exception {
        ClassDesc one = ClassDesc.of("plugin.One");
        ClassDesc other = ClassDesc.of("plugin.Other");
        byte[] circle = ClassFile.of().build(one, type -> type.withSuperclass(other).withInterfaceSymbols(game("Geschmack")));
        byte[] back = ClassFile.of().build(other, type -> type.withSuperclass(one).withInterfaceSymbols(game("Geschmack")));
        byte[] main = main(code -> code.iconst_1().ifThen(some -> some.iconst_5().ireturn())
                .aconst_null().checkcast(one).invokevirtual(one, "z", TO_INT).ireturn());
        assertEquals(5, run(Map.of("plugin.Main", main, "plugin.One", circle, "plugin.Other", back), "run"));
    }

    @Test
    void onlyKnownNamesAreRead() {
        assertThrows(IOException.class, () -> SpigotNames.of("tiny\t2\t0\tofficial\tnamed\n", PLACE));
        assertThrows(IOException.class, () -> SpigotNames.of("", PLACE));
        assertThrows(IOException.class, () -> SpigotNames.of(NAMES, "org/bukkit/craftbukkit/v1_21_R6/"));
    }

    /** The names come from the jar of a Paper server, and stay when somebody deletes that jar or the copy is damaged. */
    @Test
    void namesAreFoundAndKept() throws IOException {
        Logger quiet = Logger.getAnonymousLogger();
        quiet.setUseParentHandlers(false);
        Path paper = Files.createDirectories(folder.resolve("versions/1.21.11")).resolve("paper-1.21.11.jar");
        Path kept = folder.resolve(".gopher/names/1.21.11.tiny");
        assertNull(SpigotNames.find(folder, "1.21.11", PLACE, quiet));
        writeNames(folder.resolve("paper.jar"), "META-INF/versions/1.21.11/server-1.21.11.jar.patch");
        assertNull(SpigotNames.find(folder, "1.21.11", PLACE, quiet));
        writeNames(paper, "META-INF/mappings/reobf.tiny");
        assertEquals("net/minecraft/test/Dog", SpigotNames.find(folder, "1.21.11", PLACE, quiet).type("net/minecraft/test/Hund"));
        assertEquals(NAMES, Files.readString(kept));
        Files.writeString(kept, NAMES.substring(0, NAMES.length() - 20));
        assertEquals("net/minecraft/test/Dog", SpigotNames.find(folder, "1.21.11", PLACE, quiet).type("net/minecraft/test/Hund"));
        assertEquals(NAMES, Files.readString(kept));
        Files.delete(paper);
        assertEquals("net/minecraft/test/Dog", SpigotNames.find(folder, "1.21.11", PLACE, quiet).type("net/minecraft/test/Hund"));
        Files.delete(kept);
        writeNames(kept.resolveSibling("brought.jar"), "META-INF/mappings/reobf.tiny");
        assertEquals("net/minecraft/test/Dog", SpigotNames.find(folder, "1.21.11", PLACE, quiet).type("net/minecraft/test/Hund"));
    }

    private static void writeNames(Path file, String entry) throws IOException {
        try (OutputStream out = Files.newOutputStream(file); JarOutputStream jar = new JarOutputStream(out)) {
            jar.putNextEntry(new JarEntry(entry));
            jar.write(NAMES.getBytes(StandardCharsets.UTF_8));
        }
    }

    @Test
    void aJarSaysWhichNamesItHas() throws IOException {
        for (Object[] kind : new Object[][] {
            {"plugin.yml", null, true}, {"plugin.yml", "spigot", true}, {"plugin.yml", "mojang", false}, {"plugin.yml", "mojang+yarn", false},
            {"paper-plugin.yml", null, false}, {"paper-plugin.yml", "spigot", true},
        }) {
            try (JarFile jar = new JarFile(jar(Map.of(), (String) kind[0], (String) kind[1]).toFile())) {
                assertEquals(kind[2], SpigotNames.isForeign(jar), kind[0] + " " + kind[1]);
            }
        }
    }
}
