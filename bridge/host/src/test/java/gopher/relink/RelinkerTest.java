package gopher.relink;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertInstanceOf;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTimeoutPreemptively;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.mojang.brigadier.arguments.ArgumentType;
import gopher.synth.ClassIndex;
import gopher.testing.HostRun;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.lang.reflect.Field;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.net.URL;
import java.net.URLClassLoader;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.time.Duration;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Random;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.JarOutputStream;
import java.util.logging.Logger;
import java.util.zip.ZipEntry;
import org.bukkit.GameMode;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.DisabledOnOs;
import org.junit.jupiter.api.condition.OS;
import org.junit.jupiter.api.io.TempDir;

class RelinkerTest {
    private static final Path OLD_PLUGIN = HostRun.BUILD.resolve("testPlugins/old.jar");
    private static final ClassIndex INDEX = new ClassIndex(RelinkerTest::classFile);
    private static final Logger QUIET = Logger.getAnonymousLogger();

    static {
        QUIET.setUseParentHandlers(false);
    }

    @TempDir
    Path folder;

    private static byte[] classFile(String name) {
        try (var in = RelinkerTest.class.getResourceAsStream('/' + name.replace('.', '/') + ".class")) {
            return in == null ? null : in.readAllBytes();
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    private static Map<String, byte[]> classesOf(Path plugin) throws IOException {
        Map<String, byte[]> classes = new LinkedHashMap<>();
        try (JarFile jar = new JarFile(plugin.toFile())) {
            for (JarEntry entry : jar.stream().filter(entry -> entry.getName().endsWith(".class")).toList()) {
                classes.put(entry.getName(), jar.getInputStream(entry).readAllBytes());
            }
        }
        return classes;
    }

    /** Obfuscators leave broken classes behind. They are no reason to fail before anybody loads them. */
    @Test
    void damagedClassesDoNotStopTheScan() throws IOException {
        Map<String, byte[]> classes = classesOf(OLD_PLUGIN);
        Random random = new Random(1);
        for (int round = 0; round < 20; round++) {
            Path file = folder.resolve(round + ".jar");
            try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
                for (Map.Entry<String, byte[]> entry : classes.entrySet()) {
                    jar.putNextEntry(new ZipEntry(entry.getKey()));
                    jar.write(damage(entry.getValue(), random));
                }
            }
            assertDoesNotThrow(() -> new Relinker(INDEX, file, true, true, QUIET));
        }
    }

    @Test
    void damagedClassesAreLeftForTheVirtualMachineToRefuse() throws IOException {
        Map<String, byte[]> classes = classesOf(OLD_PLUGIN);
        Relinker relinker = new Relinker(INDEX, OLD_PLUGIN, true, true, QUIET);
        Random random = new Random(1);
        for (int round = 0; round < 2000; round++) {
            classes.forEach((name, bytes) -> {
                byte[] damaged = damage(bytes, random);
                assertNotNull(assertDoesNotThrow(() -> relinker.process(name, damaged)));
            });
        }
    }

    /** Libraries of today still contain classes from Java 1.2, which cannot name classes as constants. */
    @Test
    void veryOldClassesCanBeAdapted() throws IOException, ReflectiveOperationException {
        ClassDesc players = ClassDesc.of("org.bukkit.entity.Player").arrayType();
        byte[] original = ClassFile.of().build(ClassDesc.of("Ancient"), type -> type.withVersion(ClassFile.JAVA_2_VERSION, 0)
                .withFlags(ClassFile.ACC_PUBLIC).withMethodBody("players", MethodTypeDesc.of(players), ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code ->
                        code.invokestatic(ClassDesc.of("org.bukkit.Bukkit"), "getOnlinePlayers", MethodTypeDesc.of(players)).areturn()));
        assertEquals("players", adapted(Map.of("Ancient", original)).get("Ancient").getMethod("players").getName());
    }

    @Test
    void pluginsOfTodaySeeNoOldMaterials() throws IOException, ReflectiveOperationException {
        ClassDesc materials = ClassDesc.of("org.bukkit.Material");
        MethodTypeDesc values = MethodTypeDesc.of(materials.arrayType());
        byte[] original = ClassFile.of().build(ClassDesc.of("Lister"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("all", values, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code.invokestatic(materials, "values", values).areturn()));
        Object[] all = (Object[]) adapted(Map.of("Lister", original)).get("Lister").getMethod("all").invoke(null);
        assertEquals(0, Arrays.stream(all).filter(material -> ((Material) material).isLegacy()).count());
        assertTrue(Arrays.asList(all).contains(Material.STONE));
    }

    @Test
    void parametersMayHaveBecomeMoreGeneral() {
        assertEquals("(I)Lorg/bukkit/map/MapView;",
                INDEX.methodAccepting("org/bukkit/Server", "getMap", "(S)").descriptor());
        assertNull(INDEX.methodAccepting("org/bukkit/Server", "getMap", "(Ljava/lang/String;)"));
    }

    /** Cloud looks for argument types in classes that are not there, wherever a plugin has put it. */
    @Test
    void commandLibrariesFindArgumentTypes() throws IOException, ReflectiveOperationException {
        String name = "shaded.cloud.bukkit.internal.MinecraftArgumentTypes";
        ClassDesc failure = ClassDesc.of("java.lang.IllegalStateException");
        byte[] original = ClassFile.of().build(ClassDesc.of(name), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody(ConstantDescs.CLASS_INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_STATIC, code -> code
                        .new_(failure).dup().invokespecial(failure, ConstantDescs.INIT_NAME, ConstantDescs.MTD_void).athrow())
                .withMethodBody("getClassByKey", MethodTypeDesc.of(ConstantDescs.CD_Class, ClassDesc.of(NamespacedKey.class.getName())),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code.aconst_null().areturn()));
        Path place = Files.createDirectories(folder.resolve("libraries"));
        Path file = place.resolve(pathOf(name));
        Files.createDirectories(file.getParent());
        Files.write(file, original);
        try (URLClassLoader library = LibraryClasses.of(new URL[] {place.toUri().toURL()}, RelinkerTest.class.getClassLoader())) {
            for (Class<?> types : List.of(adapted(Map.of(name, original)).get(name), library.loadClass(name))) {
                Method find = types.getMethod("getClassByKey", NamespacedKey.class);
                Class<?> entity = (Class<?>) find.invoke(null, NamespacedKey.minecraft("entity"));
                assertInstanceOf(ArgumentType.class, entity.getConstructor(boolean.class, boolean.class).newInstance(true, false));
                assertInstanceOf(IllegalArgumentException.class, assertThrows(InvocationTargetException.class,
                        () -> find.invoke(null, NamespacedKey.minecraft("nothing"))).getCause());
            }
        }
    }

    /** A helper for enums of any kind returns them without a cast, also in a class that knows types that are none any more. */
    @Test
    void helpersMayLookForConstantsOfAnyEnum() throws IOException, ReflectiveOperationException {
        String name = "old.Settings";
        ClassDesc anyEnum = ClassDesc.of("java.lang.Enum");
        byte[] original = ClassFile.of().build(ClassDesc.of(name), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("parse", MethodTypeDesc.of(anyEnum, ConstantDescs.CD_Class, ConstantDescs.CD_String),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code.aload(0).aload(1)
                                .invokestatic(anyEnum, "valueOf", MethodTypeDesc.of(anyEnum, ConstantDescs.CD_Class, ConstantDescs.CD_String))
                                .areturn())
                .withMethodBody("known", MethodTypeDesc.of(ConstantDescs.CD_Class), ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                        code -> code.loadConstant(ClassDesc.of("org.bukkit.block.Biome")).areturn()));
        Class<?> settings = adapted(Map.of(name, original)).get(name);
        Method parse = settings.getMethod("parse", Class.class, String.class);
        assertEquals(GameMode.CREATIVE, parse.invoke(null, GameMode.class, "CREATIVE"));
        assertInstanceOf(IllegalArgumentException.class, assertThrows(InvocationTargetException.class,
                () -> parse.invoke(null, GameMode.class, "NOTHING")).getCause());
    }

    /** Sets of former enums have another type here, and everybody who only passes one on has to know that. */
    @Test
    void fieldsWithSetsAreFoundByClassesThatOnlyReadThem() throws IOException, ReflectiveOperationException {
        ClassDesc sets = ClassDesc.of("java.util.EnumSet");
        ClassDesc owner = ClassDesc.of("old.Kinds");
        byte[] kinds = ClassFile.of().build(owner, type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withField("ALL", sets, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC)
                .withMethodBody(ConstantDescs.CLASS_INIT_NAME, ConstantDescs.MTD_void, ClassFile.ACC_STATIC, code -> code
                        .loadConstant(ClassDesc.of("org.bukkit.block.Biome"))
                        .invokestatic(sets, "noneOf", MethodTypeDesc.of(sets, ConstantDescs.CD_Class))
                        .putstatic(owner, "ALL", sets).return_()));
        byte[] reader = ClassFile.of().build(ClassDesc.of("old.Reader"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("read", MethodTypeDesc.of(ConstantDescs.CD_Object), ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                        code -> code.getstatic(owner, "ALL", sets).areturn()));
        Class<?> adapted = adapted(Map.of("old.Kinds", kinds, "old.Reader", reader)).get("old.Reader");
        assertInstanceOf(FormerEnumSet.class, adapted.getMethod("read").invoke(null));
    }

    /** Plugins that load a part of themselves in their own way read there what an item stack holds. */
    @Test
    void partsThatPluginsLoadThemselvesFindWhatAStackHolds() throws IOException, ReflectiveOperationException {
        ClassDesc loader = ClassDesc.of("java.net.URLClassLoader");
        ClassDesc files = ClassDesc.of("java.net.URL").arrayType();
        MethodTypeDesc form = MethodTypeDesc.of(ConstantDescs.CD_void, files);
        byte[] maker = ClassFile.of().build(ClassDesc.of("old.Maker"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("make", MethodTypeDesc.of(loader, files), ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                        code -> code.new_(loader).dup().aload(0).invokespecial(loader, ConstantDescs.INIT_NAME, form).areturn()));
        byte[] own = ClassFile.of().build(ClassDesc.of("old.Own"), type -> type.withFlags(ClassFile.ACC_PUBLIC).withSuperclass(loader)
                .withMethodBody(ConstantDescs.INIT_NAME, form, ClassFile.ACC_PUBLIC,
                        code -> code.aload(0).aload(1).invokespecial(loader, ConstantDescs.INIT_NAME, form).return_()));
        ClassDesc stack = ClassDesc.of("org.bukkit.craftbukkit.inventory.CraftItemStack");
        byte[] part = ClassFile.of().build(ClassDesc.of("part.Reader"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("read", MethodTypeDesc.of(ConstantDescs.CD_Object, ConstantDescs.CD_Object),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                        code -> code.aload(0).checkcast(stack).getfield(stack, "handle", ConstantDescs.CD_Object).areturn()));
        Path place = Files.createDirectories(folder.resolve("parts/part")).getParent();
        Files.write(place.resolve("part/Reader.class"), part);
        ClassIndex withServer = new ClassIndex(name -> name.equals("net.minecraft.server.MinecraftServer")
                ? ClassFile.of().build(ClassDesc.of(name), type -> { }) : classFile(name));
        Map<String, Class<?>> adapted = adapted(Map.of("old.Maker", maker, "old.Own", own), withServer);
        URL[] urls = {place.toUri().toURL()};
        for (Object made : List.of(adapted.get("old.Maker").getMethod("make", URL[].class).invoke(null, (Object) urls),
                adapted.get("old.Own").getConstructor(URL[].class).newInstance((Object) urls))) {
            try (URLClassLoader parts = assertInstanceOf(ModuleLoader.class, made)) {
                Method read = parts.loadClass("part.Reader").getMethod("read", Object.class);
                Throwable noServer = assertThrows(InvocationTargetException.class, () -> read.invoke(null, (Object) null)).getCause();
                assertTrue(Arrays.stream(noServer.getStackTrace()).anyMatch(at -> at.getMethodName().equals("handleOf")), noServer::toString);
            }
        }
    }

    /** The same for libraries that a plugin fetches, once the classes of the server are there. */
    @Test
    void librariesFindWhatAStackHolds() throws IOException, ReflectiveOperationException {
        ClassDesc field = ClassDesc.of("java.lang.reflect.Field");
        ClassDesc stack = ClassDesc.of("org.bukkit.craftbukkit.inventory.CraftItemStack");
        Path place = Files.createDirectories(folder.resolve("library/part")).getParent();
        Files.write(place.resolve("part/Reader.class"), ClassFile.of().build(ClassDesc.of("part.Reader"), type -> type
                .withFlags(ClassFile.ACC_PUBLIC).withMethodBody("read", MethodTypeDesc.of(ConstantDescs.CD_Object, ConstantDescs.CD_Object),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC,
                        code -> code.aload(0).checkcast(stack).getfield(stack, "handle", ConstantDescs.CD_Object).areturn())
                .withMethodBody("reflect", MethodTypeDesc.of(ConstantDescs.CD_Object, field, ConstantDescs.CD_Object),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code.aload(0).aload(1)
                                .invokevirtual(field, "get", MethodTypeDesc.of(ConstantDescs.CD_Object, ConstantDescs.CD_Object)).areturn())));
        ClassLoader withServer = new ClassLoader(RelinkerTest.class.getClassLoader()) {
            @Override
            public URL getResource(String name) {
                return name.equals("net/minecraft/server/MinecraftServer.class") ? super.getResource("java/lang/Object.class") : super.getResource(name);
            }
        };
        try (URLClassLoader library = LibraryClasses.of(new URL[] {place.toUri().toURL()}, withServer)) {
            Method read = library.loadClass("part.Reader").getMethod("read", Object.class);
            Throwable noServer = assertThrows(InvocationTargetException.class, () -> read.invoke(null, (Object) null)).getCause();
            assertTrue(Arrays.stream(noServer.getStackTrace()).anyMatch(at -> at.getMethodName().equals("handleOf")), noServer::toString);
            Method reflect = library.loadClass("part.Reader").getMethod("reflect", Field.class, Object.class);
            noServer = assertThrows(InvocationTargetException.class, () -> reflect.invoke(null, null, null)).getCause();
            assertTrue(Arrays.stream(noServer.getStackTrace()).anyMatch(at -> at.getClassName().equals("gopher.nms.Handles")), noServer::toString);
        }
    }

    /** Drivers for databases often are in a loader of their own that only knows Java. */
    @Test
    void librariesThatAreKeptApartStayAsTheyAre() throws IOException, ReflectiveOperationException {
        ClassDesc field = ClassDesc.of("java.lang.reflect.Field");
        Path place = Files.createDirectories(folder.resolve("apart/part")).getParent();
        Files.write(place.resolve("part/Driver.class"), ClassFile.of().build(ClassDesc.of("part.Driver"), type -> type
                .withFlags(ClassFile.ACC_PUBLIC).withMethodBody("reflect", MethodTypeDesc.of(ConstantDescs.CD_Object, field, ConstantDescs.CD_Object),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code.aload(0).aload(1)
                                .invokevirtual(field, "get", MethodTypeDesc.of(ConstantDescs.CD_Object, ConstantDescs.CD_Object)).areturn())));
        try (URLClassLoader apart = new ModuleLoader(new URL[] {place.toUri().toURL()}, ClassLoader.getPlatformClassLoader())) {
            Method reflect = apart.loadClass("part.Driver").getMethod("reflect", Field.class, Object.class);
            assertEquals(Integer.MAX_VALUE, reflect.invoke(null, Integer.class.getField("MAX_VALUE"), null));
        }
    }

    /** Some plugins delete the jars of their libraries while they still use them. */
    @Test
    @DisabledOnOs(value = OS.WINDOWS, disabledReason = "Windows does not delete open files")
    void partsLoadFromADeletedJar() throws IOException, ClassNotFoundException {
        Path file = folder.resolve("parts.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            for (String name : List.of("part.First", "part.Second")) {
                jar.putNextEntry(new ZipEntry(pathOf(name)));
                jar.write(ClassFile.of().build(ClassDesc.of(name), type -> { }));
            }
        }
        try (URLClassLoader parts = new ModuleLoader(new URL[] {file.toUri().toURL()})) {
            parts.loadClass("part.First");
            Files.delete(file);
            assertEquals("part.Second", parts.loadClass("part.Second").getName());
        }
    }

    /** The class loader of a Paper plugin says nothing about files that are not its own, not even those of Java. */
    @Test
    void partsKnowTheClassesOfJava() throws Exception {
        ClassDesc stack = ClassDesc.of("org.bukkit.craftbukkit.inventory.CraftItemStack");
        byte[] part = ClassFile.of().build(ClassDesc.of("part.Chooser"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("choose", MethodTypeDesc.of(ConstantDescs.CD_Object, ConstantDescs.CD_Object, ConstantDescs.CD_boolean),
                        ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC, code -> code.iload(1)
                                .ifThen(handle -> handle.aload(0).checkcast(stack).getfield(stack, "handle", ConstantDescs.CD_Object).pop())
                                .iload(1).ifThenElse(yes -> yes.loadConstant(5).invokestatic(ConstantDescs.CD_Integer, "valueOf",
                                        MethodTypeDesc.of(ConstantDescs.CD_Integer, ConstantDescs.CD_int)), no -> no.loadConstant("no")).areturn()));
        Path place = Files.createDirectories(folder.resolve("parts/part")).getParent();
        Files.write(place.resolve("part/Chooser.class"), part);
        ClassLoader silent = new ClassLoader(RelinkerTest.class.getClassLoader()) {
            @Override
            public URL getResource(String name) {
                return null;
            }
        };
        try (URLClassLoader parts = new ModuleLoader(new URL[] {place.toUri().toURL()}, silent)) {
            Object chosen = assertTimeoutPreemptively(Duration.ofSeconds(30), () ->
                    parts.loadClass("part.Chooser").getMethod("choose", Object.class, boolean.class).invoke(null, null, false));
            assertEquals("no", chosen);
        }
    }

    /** Whoever extends a class of the game hands its sets on by a method that seems to be its own. */
    @Test
    void childrenOfTheGameKeepTheSetsOfJava() throws IOException {
        ClassDesc self = ClassDesc.of("old.Walk");
        byte[] original = ClassFile.of().build(self, type -> type.withSuperclass(ClassDesc.of("net.minecraft.world.entity.ai.goal.Goal"))
                .withMethodBody("start", ConstantDescs.MTD_void, ClassFile.ACC_PUBLIC, code -> code
                        .loadConstant(ClassDesc.of("org.bukkit.block.Biome")).pop().aload(0).aconst_null()
                        .invokevirtual(self, "setFlags", MethodTypeDesc.of(ConstantDescs.CD_void, ClassDesc.of("java.util.EnumSet"))).return_()));
        Path file = folder.resolve("plugin.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new ZipEntry(pathOf("old.Walk")));
            jar.write(original);
        }
        byte[] adapted = new Relinker(INDEX, file, false, true, QUIET).process(pathOf("old.Walk"), original);
        assertTrue(new String(adapted, StandardCharsets.ISO_8859_1).contains("(Ljava/util/EnumSet;)V"));
    }

    /** Plugins that serve many versions name the classes of all of them. That is no reason to worry the owner. */
    @Test
    void classesOfOtherVersionsAreNotMissed() throws IOException {
        List<String> foreign = List.of("net.minecraft.server.v1_8_R1.EntityPlayer", "org.bukkit.craftbukkit.v1_20_R3.CraftServer",
                "net.minecraft.core.BlockPosition");
        String missed = "org.bukkit.craftbukkit.block.CraftNothing";
        byte[] plugin = ClassFile.of().build(ClassDesc.of("any.Hook"), type -> type.withMethodBody("hook", ConstantDescs.MTD_void,
                ClassFile.ACC_PUBLIC, code -> {
                    foreign.forEach(name -> code.loadConstant(ClassDesc.of(name)).pop());
                    code.loadConstant(ClassDesc.of(missed)).pop().return_();
                }));
        Path file = folder.resolve("plugin.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new ZipEntry(pathOf("any.Hook")));
            jar.write(plugin);
        }
        String server = "net.minecraft.server.MinecraftServer";
        byte[] official = ClassFile.of().build(ClassDesc.of(server), type -> {});
        ClassIndex withInternals = new ClassIndex(name -> name.replace('/', '.').equals(server) ? official : classFile(name));
        assertEquals(Set.of(missed), new Relinker(withInternals, file, false, true, QUIET).report().internals());
        // Without the official classes nobody can tell to which version a name belongs.
        assertEquals(Set.of(missed, "net.minecraft.core.BlockPosition"), new Relinker(INDEX, file, false, true, QUIET).report().internals());
    }

    private Map<String, Class<?>> adapted(Map<String, byte[]> originals) throws IOException {
        return adapted(originals, INDEX);
    }

    private Map<String, Class<?>> adapted(Map<String, byte[]> originals, ClassIndex index) throws IOException {
        Path file = folder.resolve("plugin.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            for (Map.Entry<String, byte[]> original : originals.entrySet()) {
                jar.putNextEntry(new ZipEntry(pathOf(original.getKey())));
                jar.write(original.getValue());
            }
        }
        Relinker relinker = new Relinker(index, file, false, true, QUIET);
        ClassLoader loader = new ClassLoader(RelinkerTest.class.getClassLoader()) {
            @Override
            protected Class<?> findClass(String name) throws ClassNotFoundException {
                byte[] original = originals.get(name);
                if (original == null) {
                    throw new ClassNotFoundException(name);
                }
                byte[] adapted = relinker.process(pathOf(name), original);
                return defineClass(name, adapted, 0, adapted.length);
            }
        };
        Map<String, Class<?>> classes = new LinkedHashMap<>();
        for (String name : originals.keySet()) {
            try {
                classes.put(name, loader.loadClass(name));
            } catch (ClassNotFoundException e) {
                throw new IllegalStateException(e);
            }
        }
        return classes;
    }

    private static String pathOf(String className) {
        return className.replace('.', '/') + ".class";
    }

    private static byte[] damage(byte[] classFile, Random random) {
        byte[] damaged = classFile.clone();
        for (int i = random.nextInt(4); i >= 0; i--) {
            damaged[random.nextInt(damaged.length)] = (byte) random.nextInt(256);
        }
        return random.nextInt(8) == 0 ? Arrays.copyOf(damaged, random.nextInt(damaged.length)) : damaged;
    }
}
