package gopher.relink;

import static org.junit.jupiter.api.Assertions.assertDoesNotThrow;
import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertInstanceOf;
import static org.junit.jupiter.api.Assertions.assertNotNull;
import static org.junit.jupiter.api.Assertions.assertNull;
import static org.junit.jupiter.api.Assertions.assertThrows;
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
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Method;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.Map;
import java.util.Random;
import java.util.jar.JarEntry;
import java.util.jar.JarFile;
import java.util.jar.JarOutputStream;
import java.util.logging.Logger;
import java.util.zip.ZipEntry;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.junit.jupiter.api.Test;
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
        String path = name.replace('.', '/') + ".class";
        Path file = folder.resolve("cloud.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new ZipEntry(path));
            jar.write(original);
        }
        byte[] adapted = new Relinker(INDEX, file, false, true, QUIET).process(path, original);
        Class<?> types = new ClassLoader(RelinkerTest.class.getClassLoader()) {
            Class<?> define() {
                return defineClass(name, adapted, 0, adapted.length);
            }
        }.define();
        Method find = types.getMethod("getClassByKey", NamespacedKey.class);
        Class<?> entity = (Class<?>) find.invoke(null, NamespacedKey.minecraft("entity"));
        assertInstanceOf(ArgumentType.class, entity.getConstructor(boolean.class, boolean.class).newInstance(true, false));
        assertInstanceOf(IllegalArgumentException.class, assertThrows(InvocationTargetException.class,
                () -> find.invoke(null, NamespacedKey.minecraft("nothing"))).getCause());
    }

    /** Loads the classes of a plugin as they are after the change, which verifies them. */
    private ClassLoader adapted(byte[]... originals) throws IOException {
        Map<String, byte[]> classes = new LinkedHashMap<>();
        Path file = folder.resolve("plugin.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            for (byte[] original : originals) {
                String name = ClassFile.of().parse(original).thisClass().asInternalName();
                classes.put(name, original);
                jar.putNextEntry(new ZipEntry(name + ".class"));
                jar.write(original);
            }
        }
        Relinker relinker = new Relinker(INDEX, file, false, true, QUIET);
        return new ClassLoader(RelinkerTest.class.getClassLoader()) {
            @Override
            protected Class<?> findClass(String name) throws ClassNotFoundException {
                String path = name.replace('.', '/');
                byte[] original = classes.get(path);
                if (original == null) {
                    throw new ClassNotFoundException(name);
                }
                byte[] changed = relinker.process(path + ".class", original);
                return defineClass(name, changed, 0, changed.length);
            }
        };
    }

    private static final int STATIC = ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC;
    private static final ClassDesc ENUM_SET = ClassDesc.of("java.util.EnumSet");
    private static final ClassDesc ENUM = ClassDesc.of("java.lang.Enum");
    private static final ClassDesc PROFESSION = ClassDesc.of("org.bukkit.entity.Villager$Profession");

    /** Libraries of today still contain classes from Java 1.2, which cannot name classes as constants. */
    @Test
    void veryOldClassesCanBeAdapted() throws IOException, ReflectiveOperationException {
        ClassDesc players = ClassDesc.of("org.bukkit.entity.Player").arrayType();
        byte[] original = ClassFile.of().build(ClassDesc.of("Ancient"), type -> type.withVersion(ClassFile.JAVA_2_VERSION, 0)
                .withFlags(ClassFile.ACC_PUBLIC).withMethodBody("players", MethodTypeDesc.of(players), STATIC, code ->
                        code.invokestatic(ClassDesc.of("org.bukkit.Bukkit"), "getOnlinePlayers", MethodTypeDesc.of(players)).areturn()));
        assertEquals("players", Class.forName("Ancient", true, adapted(original)).getMethod("players").getName());
    }

    @Test
    void enumsThatAreFoundByNameStayEnums() throws IOException, ReflectiveOperationException {
        MethodTypeDesc valueOf = MethodTypeDesc.of(ENUM, ConstantDescs.CD_Class, ConstantDescs.CD_String);
        byte[] original = ClassFile.of().build(ClassDesc.of("Finder"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("find", valueOf, STATIC, code -> code.aload(0).aload(1).invokestatic(ENUM, "valueOf", valueOf).areturn())
                .withMethodBody("job", MethodTypeDesc.of(PROFESSION, ConstantDescs.CD_Class, ConstantDescs.CD_String), STATIC, code ->
                        code.aload(0).aload(1).invokestatic(ENUM, "valueOf", valueOf).checkcast(PROFESSION).areturn()));
        Class<?> finder = Class.forName("Finder", true, adapted(original));
        assertEquals(Material.STONE, finder.getMethod("find", Class.class, String.class).invoke(null, Material.class, "STONE"));
        assertNotNull(finder.getMethod("job", Class.class, String.class));
    }

    /** A class that only hands a set on names its type nowhere but in the descriptor of the method. */
    @Test
    void classesAgreeAboutSetsOfFormerEnums() throws IOException, ReflectiveOperationException {
        ClassDesc taker = ClassDesc.of("Taker");
        MethodTypeDesc take = MethodTypeDesc.of(ConstantDescs.CD_int, ENUM_SET);
        byte[] user = ClassFile.of().build(taker, type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("take", take, STATIC, code -> code.aload(0)
                        .invokevirtual(ENUM_SET, "size", MethodTypeDesc.of(ConstantDescs.CD_int)).ireturn())
                .withMethodBody("job", MethodTypeDesc.of(PROFESSION, ConstantDescs.CD_Object), STATIC, code ->
                        code.aload(0).checkcast(PROFESSION).areturn()));
        byte[] giver = ClassFile.of().build(ClassDesc.of("Giver"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("give", MethodTypeDesc.of(ConstantDescs.CD_int), STATIC, code ->
                        code.aconst_null().invokestatic(taker, "take", take).ireturn()));
        Method give = Class.forName("Giver", true, adapted(user, giver)).getMethod("give");
        assertInstanceOf(NullPointerException.class, assertThrows(InvocationTargetException.class, () -> give.invoke(null)).getCause());
    }

    @Test
    void pluginsOfTodaySeeNoOldMaterials() throws IOException, ReflectiveOperationException {
        ClassDesc materials = ClassDesc.of("org.bukkit.Material");
        MethodTypeDesc values = MethodTypeDesc.of(materials.arrayType());
        byte[] original = ClassFile.of().build(ClassDesc.of("Lister"), type -> type.withFlags(ClassFile.ACC_PUBLIC)
                .withMethodBody("all", values, STATIC, code -> code.invokestatic(materials, "values", values).areturn()));
        Object[] all = (Object[]) Class.forName("Lister", true, adapted(original)).getMethod("all").invoke(null);
        assertEquals(0, Arrays.stream(all).filter(material -> ((Material) material).isLegacy()).count());
        assertTrue(Arrays.asList(all).contains(Material.STONE));
    }

    private static byte[] damage(byte[] classFile, Random random) {
        byte[] damaged = classFile.clone();
        for (int i = random.nextInt(4); i >= 0; i--) {
            damaged[random.nextInt(damaged.length)] = (byte) random.nextInt(256);
        }
        return random.nextInt(8) == 0 ? Arrays.copyOf(damaged, random.nextInt(damaged.length)) : damaged;
    }
}
