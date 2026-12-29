package gopher.boot;

import gopher.plugin.LifecycleManager;
import io.papermc.paper.plugin.lifecycle.event.LifecycleEventManager;
import java.util.function.BiFunction;
import java.util.function.BooleanSupplier;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.flattener.ComponentFlattener;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import net.kyori.adventure.text.serializer.legacy.LegacyComponentSerializer;
import net.kyori.adventure.text.serializer.plain.PlainTextComponentSerializer;
import org.bukkit.command.CommandSender;
import org.bukkit.entity.Entity;
import org.bukkit.plugin.Plugin;
import org.bukkit.plugin.java.JavaPlugin;

/** Methods of UnsafeValues that 26.2 removed or moved to InternalAPIBridge. As traits they serve both. */
public final class MovedMethods {
    private MovedMethods() {}

    public static LifecycleEventManager<Plugin> createPluginLifecycleEventManager(
            Object self, JavaPlugin plugin, BooleanSupplier open) {
        return new LifecycleManager<>(plugin, open);
    }

    public static ComponentFlattener componentFlattener(Object self) {
        return ComponentFlattener.basic();
    }

    public static Component resolveWithContext(
            Object self, Component component, CommandSender sender, Entity subject, boolean elevated) {
        return resolver.apply(component, subject != null ? subject : sender instanceof Entity entity ? entity : null);
    }

    /** Asks the core for names, scores and data. Without one, texts stay as they are. */
    private static volatile BiFunction<Component, Entity, Component> resolver = (text, entity) -> text;

    public static void resolveWith(BiFunction<Component, Entity, Component> core) {
        resolver = core;
    }

    public static LegacyComponentSerializer legacyComponentSerializer(Object self) {
        return LegacyComponentSerializer.legacySection();
    }

    public static PlainTextComponentSerializer plainTextSerializer(Object self) {
        return PlainTextComponentSerializer.plainText();
    }

    /** The API that asks for this comes with Adventure 4. Adventure 5 has no such class. */
    public static Object plainComponentSerializer(Object self) throws ReflectiveOperationException {
        return Class.forName("net.kyori.adventure.text.serializer.plain.PlainComponentSerializer")
                .getMethod("plain").invoke(null);
    }

    public static GsonComponentSerializer gsonComponentSerializer(Object self) {
        return GsonComponentSerializer.gson();
    }

    public static GsonComponentSerializer colorDownsamplingGsonComponentSerializer(Object self) {
        return GsonComponentSerializer.colorDownsamplingGson();
    }
}
