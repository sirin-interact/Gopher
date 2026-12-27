package gopher.live.entity;

import gopher.live.FieldTable;
import gopher.synth.MethodRef;
import java.lang.invoke.MethodHandle;

/** The properties of entities that are one field each. */
public final class Properties {
    private static final FieldTable TABLE = new FieldTable("/gopher/live/entity-properties.txt");

    private Properties() {}

    public static boolean covers(MethodRef method) {
        return TABLE.covers(method);
    }

    /** Used by the class generator for every method that no other class implements. */
    public static MethodHandle bind(MethodRef method) {
        return TABLE.bind(method);
    }
}
