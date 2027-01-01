package gopher.nms;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.junit.jupiter.api.Assumptions.assumeTrue;

import java.io.IOException;
import java.io.UncheckedIOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.ClassModel;
import java.lang.classfile.constantpool.StringEntry;
import java.lang.classfile.instruction.InvokeInstruction;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.lang.constant.MethodTypeDesc;
import java.lang.reflect.AccessFlag;
import java.net.URISyntaxException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.jar.JarFile;
import java.util.stream.Stream;
import org.junit.jupiter.api.Test;

class GraftsTest {
    private static final String NEWEST = Differences.VERSIONS.getFirst();
    private static final String ROOT = "net.minecraft.";

    @Test
    void everyLineNamesAMethodThatExists() {
        Differences.VERSIONS.forEach(version -> new Grafts(Differences.of(version)).check());
    }

    @Test
    void onlyOneContainerCounterIsDeclared() {
        String player = ROOT + "server.level.ServerPlayer";
        byte[] original = ClassFile.of().build(ClassDesc.of(player), type ->
                type.withMethodBody("nextContainerCounter", ConstantDescs.MTD_void, ClassFile.ACC_PRIVATE,
                        code -> code.return_()));
        for (String version : Differences.VERSIONS) {
            Grafts grafts = new Grafts(Differences.of(version));
            ClassModel model = ClassFile.of().parse(grafts.graft(player, original));
            assertEquals(List.of("()I"), model.methods().stream()
                    .filter(m -> m.methodName().equalsString("nextContainerCounter"))
                    .map(m -> m.methodType().stringValue()).toList(), version);
            assertTrue(model.interfaces().stream().anyMatch(i -> i.asSymbol().equals(Menus.LegacyCounter.class.describeConstable().orElseThrow())));
        }
    }

    @Test
    void commandFeedbackKeepsTheServersStaticCalls() {
        String stack = ROOT + "commands.CommandSourceStack";
        String name = "broadcastToAdmins";
        ClassDesc self = ClassDesc.of(stack);
        ClassDesc text = ClassDesc.of(ROOT + "network.chat.Component");
        var signature = MethodTypeDesc.of(ConstantDescs.CD_void, ClassDesc.of(ROOT + "server.MinecraftServer"),
                ClassDesc.of(ROOT + "commands.CommandSource"), text, text);
        byte[] original = ClassFile.of().build(self, type -> {
            type.withMethodBody(name, signature, ClassFile.ACC_PRIVATE | ClassFile.ACC_STATIC, code -> code.return_());
            type.withMethodBody("notify", signature, ClassFile.ACC_STATIC, code ->
                    code.aload(0).aload(1).aload(2).aload(3).invokestatic(self, name, signature).return_());
        });
        ClassModel model = ClassFile.of().parse(new Grafts().graft(stack, original));
        assertTrue(model.methods().stream().anyMatch(method -> method.methodName().equalsString(name)
                && !method.flags().has(AccessFlag.STATIC) && method.methodTypeSymbol().equals(signature)));
        assertTrue(model.methods().stream().anyMatch(method -> method.methodName().equalsString(Grafts.REPLACED + name)
                && method.flags().has(AccessFlag.STATIC) && method.methodTypeSymbol().equals(signature)));
        var caller = model.methods().stream().filter(method -> method.methodName().equalsString("notify")).findFirst().orElseThrow();
        assertTrue(caller.code().orElseThrow().elementStream().filter(InvokeInstruction.class::isInstance)
                .map(InvokeInstruction.class::cast).anyMatch(call -> call.name().equalsString(Grafts.REPLACED + name)));
    }

    @Test
    void sectionUsesTheOriginalReadOnlyBiomeConstructor() {
        String section = ROOT + "world.level.chunk.LevelChunkSection";
        String palette = "Lnet/minecraft/world/level/chunk/PalettedContainer";
        String delegate = "(" + palette + ";" + palette + "RO;)V";
        byte[] empty = ClassFile.of().build(ClassDesc.of(section), type -> {});
        for (String version : Differences.VERSIONS) {
            Grafts grafts = new Grafts(Differences.of(version));
            ClassModel model = ClassFile.of().parse(grafts.graft(section, empty));
            var constructor = model.methods().stream()
                    .filter(method -> method.methodName().equalsString("<init>")).findFirst().orElseThrow();
            assertTrue(constructor.code().orElseThrow().elementStream()
                    .filter(InvokeInstruction.class::isInstance)
                    .map(InvokeInstruction.class::cast)
                    .anyMatch(call -> call.name().equalsString("<init>") && call.type().equalsString(delegate)), version);
        }
    }

    @Test
    void itemCopiesAcceptSingleStacksAndLists() {
        String craft = "org.bukkit.craftbukkit.inventory.CraftItemStack";
        byte[] empty = ClassFile.of().build(ClassDesc.of(craft), type -> {});
        for (String version : Differences.VERSIONS) {
            Grafts grafts = new Grafts(Differences.of(version));
            ClassModel model = ClassFile.of().parse(grafts.graft(craft, empty));
            Set<String> copies = new TreeSet<>();
            for (var method : model.methods()) {
                if (method.methodName().equalsString("asNMSCopy")) {
                    assertTrue(method.flags().has(AccessFlag.STATIC));
                    assertTrue(method.flags().has(AccessFlag.PUBLIC));
                    copies.add(method.methodType().stringValue());
                }
            }
            assertEquals(Set.of("(Lorg/bukkit/inventory/ItemStack;)Lnet/minecraft/world/item/ItemStack;",
                    "(Ljava/util/List;)Ljava/util/List;"), copies, version);
        }
    }

    @Test
    void entitiesPromiseTheirOfficialClass() {
        ClassDesc pig = ClassDesc.of(ROOT + "world.entity.animal.Pig");
        String craft = "org.bukkit.craftbukkit.entity.CraftPig";
        byte[] empty = ClassFile.of().build(ClassDesc.of(craft), type -> {});
        Grafts grafts = new Grafts();
        assertFalse(grafts.concerns(craft));
        grafts.handles(craft, Set.of("()" + pig.descriptorString()));
        grafts.handles(craft, Set.of("()" + pig.descriptorString()));
        assertTrue(grafts.concerns(craft));
        assertEquals(List.of("getHandle()" + pig.descriptorString()), ClassFile.of().parse(grafts.graft(craft, empty)).methods().stream()
                .map(method -> method.methodName().stringValue() + method.methodType().stringValue()).toList());
    }

    @Test
    void unwrappingAnItemUsesTheLiveHandle() {
        String craft = "org.bukkit.craftbukkit.inventory.CraftItemStack";
        byte[] empty = ClassFile.of().build(ClassDesc.of(craft), type -> {});
        for (String version : Differences.VERSIONS) {
            Grafts grafts = new Grafts(Differences.of(version));
            ClassModel model = ClassFile.of().parse(grafts.graft(craft, empty));
            var unwrap = model.methods().stream()
                    .filter(method -> method.methodName().equalsString("unwrap")).findFirst().orElseThrow();
            assertTrue(unwrap.code().orElseThrow().elementStream()
                    .filter(InvokeInstruction.class::isInstance)
                    .map(InvokeInstruction.class::cast)
                    .anyMatch(call -> call.owner().asInternalName().equals("gopher/nms/Bridges")
                            && call.name().equalsString("liveHandle")), version);
        }
    }

    @Test
    void pluginsMayExtendTheClassesOfEntities() {
        String craft = "org.bukkit.craftbukkit.entity.CraftPig";
        byte[] closed = ClassFile.of().build(ClassDesc.of(craft), type -> type.withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_FINAL));
        Grafts grafts = new Grafts();
        String form = "(Lorg/bukkit/craftbukkit/CraftServer;Lnet/minecraft/world/entity/animal/Pig;)V";
        grafts.views(craft, Set.of(form));
        ClassModel open = ClassFile.of().parse(grafts.graft(craft, closed));
        assertEquals(ClassFile.ACC_PUBLIC, open.flags().flagsMask());
        assertEquals(List.of("<init>" + form), open.methods().stream()
                .map(method -> method.methodName().stringValue() + method.methodType().stringValue()).toList());
    }

    @Test
    void olderVersionsKeepTheirOwnNames() {
        Differences older = Differences.of("26.1.2");
        assertEquals(ROOT + "ChatFormatting", older.type(ROOT + "world.scores.TeamColor"));
        assertEquals("int", older.type(ROOT + "world.entity.UpdateInterval"));
        assertTrue(older.lacks(ROOT + "commands.ParseContext"));
        assertFalse(older.lacks(ROOT + "network.protocol.game.ServerboundAttackPacket"));
        Differences newest = Differences.of(NEWEST);
        assertEquals(ROOT + "world.scores.TeamColor", newest.type(ROOT + "world.scores.TeamColor"));
        assertFalse(newest.lacks(ROOT + "commands.ParseContext"));
        assertFalse(Differences.of("27.1").lacks(ROOT + "commands.ParseContext"));
    }

    /**
     * Compares each version with the newest one. It needs GOPHER_SERVERS, the folder .gopher/cache/server with all versions, and is
     * what tells the most about a new version.
     */
    @Test
    void fitsTheOfficialClasses() throws IOException {
        String servers = System.getenv("GOPHER_SERVERS");
        assumeTrue(servers != null, "needs GOPHER_SERVERS");
        Set<String> wanted;
        Set<String> types;
        try (OfficialServer newest = new OfficialServer(servers, NEWEST)) {
            wanted = newest.replaced();
            types = namedByCode();
            types.removeIf(type -> !newest.has(type));
        }
        List<String> complaints = new ArrayList<>();
        for (String name : Differences.VERSIONS) {
            try (OfficialServer official = new OfficialServer(servers, name)) {
                wanted.removeIf(official.version::lacks);
                Set<String> missing = new TreeSet<>(wanted);
                Set<String> replaced = official.replaced();
                missing.removeIf(member -> {
                    int end = member.lastIndexOf('.');
                    return replaced.contains(official.version.type(member.substring(0, end)) + member.substring(end));
                });
                missing.forEach(member -> complaints.add(name + " has no " + member + ", which grafts.txt replaces"));
                official.missingTypes(types).forEach(type -> complaints.add(name + " has no " + type));
            }
        }
        assertEquals(List.of(), complaints);
    }

    /** What looks like an official type in the texts of this package. */
    private static Set<String> namedByCode() throws IOException {
        Set<String> types = new TreeSet<>();
        try (Stream<Path> classes = Files.list(Path.of(Grafts.class.getResource("Grafts.class").toURI()).getParent())) {
            for (Path file : classes.filter(file -> file.toString().endsWith(".class")).toList()) {
                ClassModel code = ClassFile.of().parse(file);
                code.constantPool().forEach(entry -> {
                    if (entry instanceof StringEntry text && text.stringValue().matches("([a-z]+\\.)+[A-Z][\\w$]*")
                            && !text.stringValue().matches("(com|java|org|io)\\..*")) {
                        types.add(ROOT + text.stringValue());
                    }
                });
            }
        } catch (URISyntaxException e) {
            throw new IOException(e);
        }
        return types;
    }

    /** The server of one version as Mojang made it. */
    private static final class OfficialServer implements AutoCloseable {
        final Differences version;
        private final Grafts grafts;
        private final JarFile jar;

        OfficialServer(String servers, String name) throws IOException {
            version = Differences.of(name);
            grafts = new Grafts(version);
            try (Stream<Path> folders = Files.list(Path.of(servers))) {
                Path folder = folders.filter(file -> file.getFileName().toString().split("-")[0].equals(name)).findFirst().orElseThrow();
                jar = new JarFile(folder.resolve("server.jar").toFile());
            }
        }

        private boolean has(String type) {
            return jar.getEntry(type.replace('.', '/') + ".class") != null;
        }

        /** The members that made room for others. */
        Set<String> replaced() {
            Set<String> found = new TreeSet<>();
            grafts.changedClasses().filter(this::has).forEach(type -> ClassFile.of().parse(grafts.graft(type, read(type))).methods().stream()
                    .map(method -> method.methodName().stringValue()).filter(method -> method.startsWith(Grafts.REPLACED))
                    .forEach(method -> found.add(type + '.' + method.substring(Grafts.REPLACED.length()))));
            return found;
        }

        private byte[] read(String type) {
            try {
                return jar.getInputStream(jar.getEntry(type.replace('.', '/') + ".class")).readAllBytes();
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }

        /** Types that grafts.txt names, and those in the code by what this version calls them. */
        Set<String> missingTypes(Set<String> inCode) {
            Set<String> missing = new TreeSet<>();
            Stream.concat(grafts.namedTypes(), inCode.stream().map(version::type).filter(type -> !version.lacks(type)))
                    .filter(type -> type.startsWith(ROOT) && !has(type)).forEach(missing::add);
            // The bridge also supplies classes in the official namespace, such as Projectile$Delayed.
            missing.removeAll(grafts.newClasses());
            return missing;
        }

        @Override
        public void close() throws IOException {
            jar.close();
        }
    }
}
