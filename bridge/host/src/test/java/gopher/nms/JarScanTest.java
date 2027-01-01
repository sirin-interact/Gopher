package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStream;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.Map;
import java.util.Set;
import java.util.jar.JarEntry;
import java.util.jar.JarOutputStream;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;

class JarScanTest {
    private static final ClassDesc PLAYER = ClassDesc.of("net.minecraft.server.level.ServerPlayer");

    @TempDir
    private Path folder;

    private JarScan scan(String descriptor, byte[] classFile) throws IOException {
        Path file = folder.resolve("plugin.jar");
        try (OutputStream out = Files.newOutputStream(file); JarOutputStream jar = new JarOutputStream(out)) {
            jar.putNextEntry(new JarEntry("plugin.yml"));
            jar.write(descriptor.getBytes(StandardCharsets.UTF_8));
            jar.putNextEntry(new JarEntry("Broken.class"));
            jar.write(new byte[] {1, 2, 3});
            jar.putNextEntry(new JarEntry("Main.class"));
            jar.write(classFile);
        }
        return JarScan.of(file, new InternalsList());
    }

    private static byte[] caller(ClassDesc owner) {
        return ClassFile.of().build(ClassDesc.of("Main"), type -> type.withMethodBody("run",
                MethodTypeDesc.of(ConstantDescs.CD_void, owner), ClassFile.ACC_STATIC, code ->
                        code.aload(0).invokevirtual(owner, "tick", MethodTypeDesc.of(ConstantDescs.CD_int)).pop().return_()));
    }

    @Test
    void findsWhoLinksToTheOfficialServer() throws IOException {
        JarScan scan = scan("name: 'New One' # for now\nmain: Main\n", caller(PLAYER));
        assertEquals("New_One", scan.plugin);
        assertEquals("New", scan("{\n  \"name\": \"New\",\n  \"main\": \"Main\"\n}", caller(PLAYER)).plugin);
        assertTrue(scan.isLinked());
        assertEquals(Set.of("tick()I"), scan.calls);
    }

    /** The library itself is in many plugins that never use this part of it. */
    @Test
    void findsWhoUsesTheLibraryOfNames() throws IOException {
        ClassDesc library = ClassDesc.of("com.cryptomorin.xseries.reflection.XReflection");
        assertTrue(scan("name: New", caller(library)).isCurious());
        byte[] own = ClassFile.of().build(ClassDesc.of("com.cryptomorin.xseries.XSound"), type -> type.withMethodBody("run",
                ConstantDescs.MTD_void, 0, code -> code.invokestatic(library, "supports", ConstantDescs.MTD_void).return_()));
        assertFalse(scan("name: New", own).isCurious());
    }

    @Test
    void findsHowPluginsAskForTheOfficialEntity() throws IOException {
        ClassDesc craft = ClassDesc.of("org.bukkit.craftbukkit.entity.CraftPig");
        ClassDesc official = ClassDesc.of("net.minecraft.world.entity.animal.Pig");
        byte[] caller = ClassFile.of().build(ClassDesc.of("Main"), type -> type.withMethodBody("run",
                MethodTypeDesc.of(official, craft), ClassFile.ACC_STATIC, code ->
                        code.aload(0).invokevirtual(craft, "getHandle", MethodTypeDesc.of(official)).areturn()));
        assertEquals(Map.of("org.bukkit.craftbukkit.entity.CraftPig", Set.of("()Lnet/minecraft/world/entity/animal/Pig;")),
                scan("name: New", caller).handles);
    }

    @Test
    void findsHowPluginsExtendTheClassesOfEntities() throws IOException {
        ClassDesc craft = ClassDesc.of("org.bukkit.craftbukkit.entity.CraftPig");
        MethodTypeDesc form = MethodTypeDesc.of(ConstantDescs.CD_void, ClassDesc.of("org.bukkit.craftbukkit.CraftServer"),
                ClassDesc.of("net.minecraft.world.entity.animal.Pig"));
        byte[] child = ClassFile.of().build(ClassDesc.of("Main"), type -> type.withSuperclass(craft).withMethodBody(
                ConstantDescs.INIT_NAME, form, 0, code -> code.aload(0).aload(1).aload(2)
                        .invokespecial(craft, ConstantDescs.INIT_NAME, form).return_()));
        assertEquals(Map.of("org.bukkit.craftbukkit.entity.CraftPig", Set.of(form.descriptorString())), scan("name: New", child).views);
    }

    @Test
    void takesLookupsOfEntitiesForNoConstructors() throws IOException {
        ClassDesc craft = ClassDesc.of("org.bukkit.craftbukkit.entity.CraftEntity");
        MethodTypeDesc form = MethodTypeDesc.of(craft, ClassDesc.of("org.bukkit.craftbukkit.CraftServer"),
                ClassDesc.of("net.minecraft.world.entity.Entity"));
        byte[] caller = ClassFile.of().build(ClassDesc.of("Main"), type -> type.withMethodBody("run", form, ClassFile.ACC_STATIC, code ->
                code.aload(0).aload(1).invokestatic(craft, "getEntity", form).areturn()));
        assertEquals(Map.of(), scan("name: New", caller).views);
    }

    /** The library itself is not in the jar yet. */
    @Test
    void findsWhoDownloadsALibraryThatLooksForInternals() throws IOException {
        JarScan scan = scan("name: New", caller(ClassDesc.of("shaded.revxrsal.commands.bukkit.BukkitLamp")));
        assertTrue(scan.isCurious());
        assertFalse(scan.isLinked());
        assertFalse(scan("name: New", caller(ClassDesc.of("shaded.commands.Other"))).isCurious());
    }

    /** A subclass names itself when it calls what it has from above. */
    @Test
    void findsCallsOfWhatAClassInherits() throws IOException {
        ClassDesc self = ClassDesc.of("Main");
        byte[] child = ClassFile.of().build(self, type -> {
            type.withSuperclass(PLAYER);
            type.withField("mine", ConstantDescs.CD_int, 0);
            type.withMethodBody("own", ConstantDescs.MTD_void, 0, code -> code.return_());
            type.withMethodBody("run", ConstantDescs.MTD_void, 0, code -> code.aload(0)
                    .invokevirtual(self, "own", ConstantDescs.MTD_void).aload(0)
                    .invokevirtual(self, "hidden", ConstantDescs.MTD_void)
                    .aload(0).aload(0).getfield(self, "mine", ConstantDescs.CD_int)
                    .putfield(self, "count", ConstantDescs.CD_int).return_());
        });
        assertEquals(Set.of("hidden()V", "countI"), scan("name: New", child).calls);
    }

    /** So does another class of the plugin that calls it. */
    @Test
    void findsCallsThroughClassesOfThePlugin() throws IOException {
        ClassDesc box = ClassDesc.of("Box");
        ClassDesc small = ClassDesc.of("SmallBox");
        ClassDesc other = ClassDesc.of("Other");
        Path file = folder.resolve("boxes.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new JarEntry("plugin.yml"));
            jar.write("name: Boxes".getBytes(StandardCharsets.UTF_8));
            jar.putNextEntry(new JarEntry("Main.class"));
            jar.write(ClassFile.of().build(ClassDesc.of("Main"), type -> type.withMethodBody("run",
                    MethodTypeDesc.of(ConstantDescs.CD_void, small, other), ClassFile.ACC_STATIC, code -> code
                            .aload(0).invokevirtual(small, "hidden", ConstantDescs.MTD_void)
                            .aload(0).invokevirtual(small, "mine", ConstantDescs.MTD_void)
                            .aload(1).invokevirtual(other, "foreign", ConstantDescs.MTD_void).return_())));
            jar.putNextEntry(new JarEntry("SmallBox.class"));
            jar.write(ClassFile.of().build(small, type -> type.withSuperclass(box)));
            jar.putNextEntry(new JarEntry("Box.class"));
            jar.write(ClassFile.of().build(box, type -> type.withSuperclass(PLAYER)
                    .withMethodBody("mine", ConstantDescs.MTD_void, 0, code -> code.return_())));
            jar.putNextEntry(new JarEntry("Other.class"));
            jar.write(ClassFile.of().build(other, type -> type.withSuperclass(ClassDesc.of("org.elsewhere.Base"))));
        }
        assertEquals(Set.of("hidden()V"), JarScan.of(file, new InternalsList()).calls);
    }

    /** Some plugins only have a loader outside, and everything else in a jar inside. */
    @Test
    void looksIntoJarsInside() throws IOException {
        ByteArrayOutputStream inner = new ByteArrayOutputStream();
        try (JarOutputStream jar = new JarOutputStream(inner)) {
            jar.putNextEntry(new JarEntry("Main.class"));
            jar.write(caller(PLAYER));
        }
        Path file = folder.resolve("outer.jar");
        try (JarOutputStream jar = new JarOutputStream(Files.newOutputStream(file))) {
            jar.putNextEntry(new JarEntry("plugin.yml"));
            jar.write("name: Outer".getBytes(StandardCharsets.UTF_8));
            jar.putNextEntry(new JarEntry("inner.jarinjar"));
            jar.write(inner.toByteArray());
        }
        JarScan scan = JarScan.of(file, new InternalsList());
        assertTrue(scan.isLinked());
        assertEquals(Set.of("tick()I"), scan.calls);
    }

    private static byte[] reader(String self, String text) {
        return ClassFile.of().build(ClassDesc.of(self), type -> type.withMethodBody("run", ConstantDescs.MTD_void, ClassFile.ACC_STATIC,
                code -> code.ldc(text).pop().return_()));
    }

    /** Libraries for scoreboards and holograms do it like this, so that they fit many versions. */
    @Test
    void findsWhoLooksForClassesByName() throws IOException {
        for (String text : new String[] {"net.minecraft", "net.minecraft.network.protocol.Packet",
            "org.bukkit.craftbukkit.inventory.CraftItemStack", "com{}github{}retrooper",
            "org{}postgresql:postgresql:42{}7{}15|fr{}skytasul:glowingentities:2{}1{}0"}) {
            JarScan scan = scan("name: New", reader("some.board.Reflection", text));
            assertTrue(scan.isCurious() && !scan.isLinked(), text);
        }
        assertFalse(scan("name: New", reader("some.Main", "net.minecraftforge")).isCurious());
        assertFalse(scan("name: New", reader("some.Main", "org.bukkit.craftbukkit.")).isCurious());
        assertFalse(scan("name: New", reader("some.Main", "org.bukkit.inventory.ItemStack")).isCurious());
        assertFalse(scan("name: New", reader("shaded.kyori.adventure.platform.bukkit.Craft", "net.minecraft.network")).isCurious());
        assertFalse(scan("name: Essentials", reader("some.Main", "net.minecraft.network")).isCurious());
    }

    @Test
    void leavesTheOthersAlone() throws IOException {
        assertFalse(scan("name: New", caller(ClassDesc.of("org.bukkit.entity.Player"))).isLinked());
    }

    private static byte[] speaker(String text) {
        return ClassFile.of().build(ClassDesc.of("Main"), type -> type.withMethodBody("run",
                ConstantDescs.MTD_void, ClassFile.ACC_STATIC, code -> code.ldc(text).pop().return_()));
    }

    @Test
    void findsWhoLooksUpTheMetaOfItems() throws IOException {
        assertTrue(scan("name: New", speaker("inventory.CraftMetaItem")).isLinked());
        assertFalse(scan("name: New", speaker("inventory.Crafting")).isLinked());
    }

    @Test
    void doesNotSearchKnownPlugins() throws IOException {
        assertFalse(scan("main: Main\nname: WorldEdit\n", caller(PLAYER)).isLinked());
    }

    @Test
    void knowsWhatPluginsNeed() {
        InternalsList list = new InternalsList();
        assertTrue(list.needsInternals("ProtocolLib"));
        assertFalse(list.needsInternals("WorldEdit"));
        assertFalse(list.needsInternals("New"));
        assertEquals(null, list.refusal("New"));
    }

    @Test
    void showsWhatIsThereToPluginsThatAreGladOfIt() throws IOException {
        InternalsList list = new InternalsList();
        assertFalse(list.goesWithout("Multiverse-Core"));
        assertFalse(list.wantsInternals("Multiverse-Core"));
        assertFalse(scan("name: Multiverse-Core", caller(PLAYER)).isCurious());
    }

    @Test
    void refusesPluginsWhereNothingIsThereForThem() {
        String version = System.getProperty("gopher.version");
        InternalsList list = new InternalsList();
        try {
            System.setProperty("gopher.version", "27.1");
            assertEquals("needs server internals, but Gopher only has them for Minecraft 26.4.1, 26.3, 26.2, 26.1.2, 1.21.11",
                    list.refusal("ProtocolLib"));
            assertEquals(null, list.refusal("WorldEdit"));
            System.setProperty("gopher.version", "26.4.1");
            assertEquals("needs server internals, but the official server is missing", list.refusal("ProtocolLib"));
        } finally {
            if (version == null) {
                System.clearProperty("gopher.version");
            } else {
                System.setProperty("gopher.version", version);
            }
        }
    }
}
