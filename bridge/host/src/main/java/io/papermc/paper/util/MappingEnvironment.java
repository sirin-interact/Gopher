package io.papermc.paper.util;

/** Tells plugins which names the server internals have here. */
public final class MappingEnvironment {
    private MappingEnvironment() {}

    /** Whether they are the names of Spigot. */
    public static boolean reobf() {
        return false;
    }
}
