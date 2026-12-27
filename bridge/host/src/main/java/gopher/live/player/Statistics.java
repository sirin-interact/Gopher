package gopher.live.player;

import gopher.live.Live;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Statistic;
import org.bukkit.entity.EntityType;

/** Names of statistics in the core. */
final class Statistics {
    private Statistics() {}

    private static String kind(Statistic statistic) {
        return NamespacedKey.minecraft(switch (statistic) {
            case MINE_BLOCK -> "mined";
            case CRAFT_ITEM -> "crafted";
            case USE_ITEM -> "used";
            case BREAK_ITEM -> "broken";
            case PICKUP -> "picked_up";
            case DROP -> "dropped";
            case KILL_ENTITY -> "killed";
            case ENTITY_KILLED_BY -> "killed_by";
            default -> "custom";
        }).toString();
    }

    static int get(int player, Statistic statistic) {
        if (statistic.getType() != Statistic.Type.UNTYPED) {
            throw new IllegalArgumentException(statistic + " needs a material or an entity type");
        }
        return Live.core().playerStat(player, kind(statistic), statistic.getKey().toString());
    }

    static int get(int player, Statistic statistic, Material material) {
        return Live.core().playerStat(player, kind(statistic), material.getKey().toString());
    }

    static int get(int player, Statistic statistic, EntityType type) {
        return Live.core().playerStat(player, kind(statistic), type.getKey().toString());
    }
}
