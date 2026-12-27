package gopher.value.item;

import com.google.common.collect.ImmutableMap;
import gopher.value.data.Elements;
import gopher.value.nbt.Compound;
import java.util.Map;
import java.util.TreeMap;
import org.bukkit.enchantments.Enchantment;

/** Levels of enchantments in the form of the two components that hold them. */
public final class Enchantments {
    private static final int LARGEST_LEVEL = 255;

    private Enchantments() {}

    public static int level(Compound levels, Enchantment enchantment) {
        return levels.integer(enchantment.getKey().toString(), 0);
    }

    /** A level of 0 removes the enchantment. */
    public static Compound with(Compound levels, Enchantment enchantment, int level) {
        String name = enchantment.getKey().toString();
        return level <= 0 ? levels.without(name) : levels.with(name, Math.min(level, LARGEST_LEVEL));
    }

    /** Ordered by name. */
    public static Map<Enchantment, Integer> toJava(Compound levels) {
        ImmutableMap.Builder<Enchantment, Integer> result = ImmutableMap.builder();
        new TreeMap<>(levels.entries()).forEach((name, level) ->
                result.put(Elements.require(Enchantment.class, name), ((Number) level).intValue()));
        return result.build();
    }

    /** Whether a player could get this level without commands. */
    public static boolean allows(Enchantment enchantment, int level) {
        return level >= enchantment.getStartLevel() && level <= enchantment.getMaxLevel();
    }
}
