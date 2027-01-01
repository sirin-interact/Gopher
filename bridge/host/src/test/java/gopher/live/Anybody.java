package gopher.live;

import java.lang.reflect.Proxy;
import java.util.function.BooleanSupplier;
import java.util.logging.Logger;
import org.bukkit.plugin.Plugin;

/** A plugin that does nothing itself, for methods that want one. */
final class Anybody {
    static final Plugin PLUGIN = enabledWhile(() -> true);

    private Anybody() {}

    static Plugin enabledWhile(BooleanSupplier enabled) {
        return (Plugin) Proxy.newProxyInstance(Anybody.class.getClassLoader(),
                new Class<?>[] {Plugin.class}, (self, method, arguments) -> switch (method.getName()) {
                    case "getName", "toString", "namespace" -> "Anybody";
                    case "isEnabled" -> enabled.getAsBoolean();
                    case "getLogger" -> Logger.getLogger("Anybody");
                    case "hashCode" -> 1;
                    case "equals" -> self == arguments[0];
                    default -> null;
                });
    }
}
