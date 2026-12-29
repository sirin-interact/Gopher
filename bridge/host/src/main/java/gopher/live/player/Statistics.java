package gopher.live.player;

import gopher.live.Live;
import gopher.value.nbt.Compound;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;
import java.util.UUID;
import org.bukkit.NamespacedKey;
import org.bukkit.Statistic;

/** Names of statistics in the core. */
public final class Statistics {
    private static final String STORED = "stats";
    private static final String CUSTOM = "minecraft:custom";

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

    /** What the API calls a statistic of the core, or null. */
    public static Statistic find(String kind, String name) {
        return Names.ALL.get(kind.equals(CUSTOM) ? name : kind);
    }

    private static final class Names {
        private static final Map<String, Statistic> ALL = new HashMap<>();

        static {
            for (Statistic statistic : Statistic.values()) {
                ALL.put(statistic.getType() == Statistic.Type.UNTYPED ? untyped(statistic) : kind(statistic), statistic);
            }
        }
    }

    static String untyped(Statistic statistic) {
        if (statistic.getType() != Statistic.Type.UNTYPED) {
            throw new IllegalArgumentException(statistic + " needs a material or an entity type");
        }
        return NamespacedKey.minecraft(renamed(statistic)).toString();
    }

    /** The API kept the names of older versions. */
    private static String renamed(Statistic statistic) {
        return switch (statistic) {
            case ARMOR_CLEANED -> "clean_armor";
            case BANNER_CLEANED -> "clean_banner";
            case BEACON_INTERACTION -> "interact_with_beacon";
            case BREWINGSTAND_INTERACTION -> "interact_with_brewingstand";
            case CAKE_SLICES_EATEN -> "eat_cake_slice";
            case CAULDRON_FILLED -> "fill_cauldron";
            case CAULDRON_USED -> "use_cauldron";
            case CHEST_OPENED -> "open_chest";
            case CRAFTING_TABLE_INTERACTION -> "interact_with_crafting_table";
            case DISPENSER_INSPECTED -> "inspect_dispenser";
            case DROP_COUNT -> "drop";
            case DROPPER_INSPECTED -> "inspect_dropper";
            case ENDERCHEST_OPENED -> "open_enderchest";
            case FLOWER_POTTED -> "pot_flower";
            case FURNACE_INTERACTION -> "interact_with_furnace";
            case HOPPER_INSPECTED -> "inspect_hopper";
            case ITEM_ENCHANTED -> "enchant_item";
            case NOTEBLOCK_PLAYED -> "play_noteblock";
            case NOTEBLOCK_TUNED -> "tune_noteblock";
            case PLAY_ONE_MINUTE -> "play_time";
            case RECORD_PLAYED -> "play_record";
            case SHULKER_BOX_OPENED -> "open_shulker_box";
            case TRAPPED_CHEST_TRIGGERED -> "trigger_trapped_chest";
            default -> statistic.name().toLowerCase(Locale.ROOT);
        };
    }

    static int get(HostPlayer player, Statistic statistic, String key) {
        Integer number = player.ask(id -> Live.core().playerStat(id, kind(statistic), key));
        return number == null ? 0 : number;
    }

    static void set(HostPlayer player, Statistic statistic, String key, int value) {
        if (value < 0) {
            throw new IllegalArgumentException("a statistic cannot be " + value);
        }
        player.ask(id -> {
            Live.core().playerSetStat(id, kind(statistic), key, value);
            return null;
        });
    }

    /** Of somebody who may be away. */
    static void set(UUID player, Statistic statistic, String key, int value) {
        if (value < 0) {
            throw new IllegalArgumentException("a statistic cannot be " + value);
        }
        Live.core().serverSetStat(player, kind(statistic), key, value);
    }

    static void add(HostPlayer player, Statistic statistic, String key, int amount) {
        set(player, statistic, key, Math.addExact(get(player, statistic, key), positive(amount)));
    }

    static void take(HostPlayer player, Statistic statistic, String key, int amount) {
        set(player, statistic, key, get(player, statistic, key) - positive(amount));
    }

    private static int positive(int amount) {
        if (amount <= 0) {
            throw new IllegalArgumentException("a statistic cannot change by " + amount);
        }
        return amount;
    }

    /** Of somebody who is not here. His numbers are a part of what the game has saved. */
    static int get(Compound saved, Statistic statistic, String key) {
        Compound kinds = saved.compound(STORED);
        Compound numbers = kinds == null ? null : kinds.compound(kind(statistic));
        return numbers == null ? 0 : numbers.integer(key, 0);
    }
}
