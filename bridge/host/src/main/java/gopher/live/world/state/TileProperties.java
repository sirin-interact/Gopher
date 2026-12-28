package gopher.live.world.state;

import gopher.live.FieldTable;
import gopher.synth.MethodRef;
import java.lang.invoke.MethodHandle;

/** The properties of block entities that are one key each. */
public final class TileProperties {
    private static final FieldTable TABLE = new FieldTable("/gopher/live/tile-properties.txt");

    private TileProperties() {}

    public static boolean covers(MethodRef method) {
        return TABLE.covers(method);
    }

    /** Used by the class generator for every method that no other class implements. */
    public static MethodHandle bind(MethodRef method) {
        return TABLE.bind(method);
    }
}
