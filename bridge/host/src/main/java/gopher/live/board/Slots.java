package gopher.live.board;

import org.bukkit.ChatColor;
import org.bukkit.scoreboard.DisplaySlot;

/** Numbers of display slots in the game: three places, then the sidebar of each colour. */
final class Slots {
    private static final int FIRST_COLOR = 3;
    private static final String OF_TEAMS = "SIDEBAR_TEAM_";

    private Slots() {}

    static int number(DisplaySlot slot) {
        return switch (slot) {
            case PLAYER_LIST -> 0;
            case SIDEBAR -> 1;
            case BELOW_NAME -> 2;
            default -> FIRST_COLOR + ChatColor.valueOf(slot.name().substring(OF_TEAMS.length())).ordinal();
        };
    }

    static DisplaySlot slot(int number) {
        for (DisplaySlot slot : DisplaySlot.values()) {
            if (number(slot) == number) {
                return slot;
            }
        }
        throw new IllegalArgumentException("no display slot has the number " + number);
    }
}
