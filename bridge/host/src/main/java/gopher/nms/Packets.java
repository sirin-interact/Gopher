package gopher.nms;

import java.util.Collection;
import java.util.EnumSet;
import java.util.List;
import java.util.Optional;

/** Constructors that a real server adds to packets. They get the empty packet first. */
public final class Packets {
    private static final int TEAM_ADD = 3;
    private static final int TEAM_REMOVE = 4;

    private Packets() {}

    public static void playerInfo(Object packet, EnumSet<?> actions, List<?> entries) {
        Official.set(packet, "actions", actions);
        Official.set(packet, "entries", List.copyOf(entries));
    }

    public static void playerInfo(Object packet, EnumSet<?> actions, Object entry) {
        playerInfo(packet, actions, List.of(entry));
    }

    /** Players who come into a team or leave it, several at once. */
    public static Object teamMembers(Object team, Collection<?> players, Object action) {
        int method = action.toString().equals("ADD") ? TEAM_ADD : TEAM_REMOVE;
        return Official.create(Official.type("network.protocol.game.ClientboundSetPlayerTeamPacket"),
                Official.call(team, "getName"), method, Optional.empty(), players);
    }
}
