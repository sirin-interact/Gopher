package gopher.nms;

import java.util.EnumSet;
import java.util.List;

/** Constructors that a real server adds to packets. They get the empty packet first. */
public final class Packets {
    private Packets() {}

    public static void playerInfo(Object packet, EnumSet<?> actions, List<?> entries) {
        Official.set(packet, "actions", actions);
        Official.set(packet, "entries", List.copyOf(entries));
    }

    public static void playerInfo(Object packet, EnumSet<?> actions, Object entry) {
        playerInfo(packet, actions, List.of(entry));
    }
}
