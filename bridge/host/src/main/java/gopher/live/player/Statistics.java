package gopher.live.player;

import gopher.gen.OpException;
import gopher.live.Live;
import gopher.value.nbt.Compound;
import org.bukkit.NamespacedKey;
import org.bukkit.Statistic;

/** Names of statistics in the core. */
final class Statistics {
    private static final String STORED = "stats";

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

    static String untyped(Statistic statistic) {
        if (statistic.getType() != Statistic.Type.UNTYPED) {
            throw new IllegalArgumentException(statistic + " needs a material or an entity type");
        }
        return statistic.getKey().toString();
    }

    static int get(HostPlayer player, Statistic statistic, String key) {
        try {
            Integer number = player.ask(id -> Live.core().playerStat(id, kind(statistic), key));
            return number == null ? 0 : number;
        } catch (OpException e) {
            Live.requireRefusal(e);
            return 0;
        }
    }

    /** Of somebody who is not here. His numbers are a part of what the game has saved. */
    static int get(Compound saved, Statistic statistic, String key) {
        Compound kinds = saved.compound(STORED);
        Compound numbers = kinds == null ? null : kinds.compound(kind(statistic));
        return numbers == null ? 0 : numbers.integer(key, 0);
    }
}
