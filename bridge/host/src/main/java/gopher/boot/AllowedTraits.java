package gopher.boot;

import org.bukkit.permissions.Permission;

/** For consoles that may do everything, whatever permission plugins say. */
public final class AllowedTraits {
    private AllowedTraits() {}

    public static boolean hasPermission(Object self, String name) {
        return true;
    }

    public static boolean hasPermission(Object self, Permission permission) {
        return true;
    }
}
