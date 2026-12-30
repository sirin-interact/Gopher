package gopher.boot;

import gopher.boot.launch.ApiLoader;
import java.lang.classfile.ClassFile;
import java.lang.constant.ClassDesc;
import java.lang.constant.ConstantDescs;
import java.util.List;
import java.util.Map;

/**
 * Empty classes that plugins look for to recognise Paper. A Folia class must never be among them, and neither may
 * net.minecraft.server.MinecraftServer: whoever finds it goes on to call it.
 */
final class Markers {
    private static final Map<String, List<String>> CLASSES = Map.of(
            "com.destroystokyo.paper.PaperConfig", List.of(),
            "com.destroystokyo.paper.VersionHistoryManager$VersionData", List.of(),
            "io.papermc.paper.configuration.Configuration", List.of(),
            "io.papermc.paper.configuration.PaperConfigurations", List.of(),
            "org.spigotmc.SpigotConfig", List.of("bungee"));

    private Markers() {}

    static void install(ApiLoader loader) {
        CLASSES.forEach((name, flags) -> loader.generate(name, () -> marker(name, flags)));
    }

    private static byte[] marker(String name, List<String> flags) {
        return ClassFile.of().build(ClassDesc.of(name), type -> {
            type.withFlags(ClassFile.ACC_PUBLIC | ClassFile.ACC_SUPER);
            flags.forEach(flag ->
                    type.withField(flag, ConstantDescs.CD_boolean, ClassFile.ACC_PUBLIC | ClassFile.ACC_STATIC));
        });
    }
}
