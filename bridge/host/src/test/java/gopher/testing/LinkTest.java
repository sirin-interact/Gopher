package gopher.testing;

import static org.junit.jupiter.api.Assertions.assertEquals;

import gopher.boot.launch.ApiLoader;
import gopher.synth.ClassIndex;
import gopher.synth.ClassInfo;
import java.io.File;
import java.io.IOException;
import java.lang.classfile.ClassFile;
import java.lang.classfile.constantpool.FieldRefEntry;
import java.lang.classfile.constantpool.InterfaceMethodRefEntry;
import java.lang.classfile.constantpool.MemberRefEntry;
import java.lang.classfile.constantpool.PoolEntry;
import java.net.URL;
import java.nio.file.Files;
import java.nio.file.Path;
import java.util.ArrayList;
import java.util.HashSet;
import java.util.List;
import java.util.Set;
import java.util.TreeSet;
import java.util.stream.Stream;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.MethodSource;

/** The host is compiled once, against the newest API. It has to link against all the others as well. */
class LinkTest {
    /** Only reached through a method or an object that this version of the API does not have either. */
    private static final Set<String> UNREACHABLE = Set.of(
            "Effects$GeyserOptions.class: org/bukkit/Particle$Geyser.getWaterBlocks()I",
            "Effects$GeyserOptions.class: org/bukkit/Particle$GeyserBase.getBurstImpulse()F",
            "Effects$GeyserOptions.class: org/bukkit/Particle$GeyserBase.getWaterBlocks()I",
            "LegacyGameRule$Traits.class: org/bukkit/GameRule.getDefaultValue()Ljava/lang/Object;");

    /** Classes with bodies for methods that older versions of the API do not have. */
    private static final String NEWER = "Newer";

    private static final Path CLASSES = HostRun.BUILD.resolve("classes/java/main");

    static List<String> versions() {
        return HostRun.versions();
    }

    @ParameterizedTest
    @MethodSource("versions")
    void hostLinksAgainstEveryApi(String version) throws IOException {
        List<URL> classpath = new ArrayList<>();
        for (String entry : System.getProperty("gopher.test.host").split(File.pathSeparator)) {
            classpath.add(new File(entry).toURI().toURL());
        }
        for (String entry : Files.readAllLines(HostRun.BUILD.resolve("classpaths").resolve(version + ".txt"))) {
            classpath.add(new File(entry).toURI().toURL());
        }
        Set<String> broken = new TreeSet<>();
        try (ApiLoader loader = new ApiLoader(classpath.toArray(URL[]::new), ClassLoader.getPlatformClassLoader())) {
            ClassIndex index = new ClassIndex(loader::classFile);
            Set<String> own = new HashSet<>(); // the compiler has checked how these use each other
            for (Path file : hostClasses()) {
                own.add(CLASSES.relativize(file).toString().replace(File.separatorChar, '/').replaceFirst("\\.class$", ""));
            }
            for (Path file : hostClasses()) {
                for (PoolEntry entry : ClassFile.of().parse(Files.readAllBytes(file)).constantPool()) {
                    if (entry instanceof MemberRefEntry member && !own.contains(member.owner().asInternalName())
                            && !links(index, member)) {
                        broken.add(file.getFileName() + ": " + member.owner().asInternalName() + "."
                                + member.name().stringValue() + member.type().stringValue());
                    }
                }
            }
        }
        broken.removeAll(UNREACHABLE);
        assertEquals(Set.of(), broken);
    }

    private static List<Path> hostClasses() throws IOException {
        try (Stream<Path> files = Files.walk(CLASSES)) {
            return files.filter(file -> file.toString().endsWith(".class"))
                    .filter(file -> !file.getFileName().toString().startsWith(NEWER)).toList();
        }
    }

    private static boolean links(ClassIndex index, MemberRefEntry member) {
        String owner = member.owner().asInternalName();
        if (owner.startsWith("[") || owner.startsWith("java/")) {
            return true;
        }
        ClassInfo info = index.find(owner);
        String name = member.name().stringValue();
        String type = member.type().stringValue();
        if (info == null) {
            return false;
        }
        if (member instanceof FieldRefEntry) {
            return index.hasField(owner, name, type);
        }
        if (name.equals("<init>")) {
            return info.constructors().contains(type);
        }
        return index.method(owner, name, type) != null
                && member instanceof InterfaceMethodRefEntry == info.isInterface();
    }
}
