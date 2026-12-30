package gopher.nms;

import java.util.Arrays;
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

    /** What a client has to know before it sees a player. Those who are not listed do not appear in the list of players. */
    public static Object newPlayer(Object player, boolean listed) {
        Object packet = Official.callStatic(Official.type("network.protocol.game.ClientboundPlayerInfoUpdatePacket"),
                "createPlayerInitializing", List.of(player));
        if (!listed) {
            Official.set(packet, "entries", ((List<?>) Official.get(packet, "entries")).stream().map(Packets::unlisted).toList());
        }
        return packet;
    }

    private static Object unlisted(Object entry) {
        Object[] parts = Arrays.stream(entry.getClass().getRecordComponents())
                .map(part -> part.getName().equals("listed") ? false : Official.get(entry, part.getName())).toArray();
        return Official.create(entry.getClass(), parts);
    }

    /** Changes of some blocks of one section, whose places come as numbers of the section. */
    public static void blocks(Object packet, Object section, Object places, Object states) {
        Official.set(packet, "sectionPos", section);
        Official.set(packet, "positions", Official.call(places, "toShortArray"));
        Official.set(packet, "states", states);
    }
}
