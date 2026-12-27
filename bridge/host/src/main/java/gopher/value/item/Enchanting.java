package gopher.value.item;

import gopher.value.nbt.Compound;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Random;
import org.bukkit.Material;
import org.bukkit.Registry;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.enchantments.EnchantmentOffer;
import org.bukkit.inventory.ItemStack;

/** Chooses enchantments the way the enchanting table does. */
public final class Enchanting {
    private static final float SPREAD = 0.15f;
    private static final int MAX_SHELVES = 15;

    private Enchanting() {}

    private record Choice(Enchantment enchantment, int level) {}

    /** The chances of the table: higher levels give more and stronger enchantments. */
    private static List<Choice> choose(HostStack stack, int level, Collection<Enchantment> allowed, Random random) {
        List<Choice> chosen = new ArrayList<>();
        int enchantability = stack.component("minecraft:enchantable") instanceof Compound value
                ? value.integer("value", 0) : 0;
        if (enchantability <= 0) {
            return chosen;
        }
        int power = level + 1 + random.nextInt(enchantability / 4 + 1) + random.nextInt(enchantability / 4 + 1);
        float bonus = (random.nextFloat() + random.nextFloat() - 1) * SPREAD;
        power = Math.max(1, Math.round(power + power * bonus));
        List<Choice> possible = possible(stack, power, allowed);
        if (!possible.isEmpty()) {
            chosen.add(pick(possible, random));
            while (random.nextInt(50) <= power) {
                Enchantment last = chosen.getLast().enchantment;
                possible.removeIf(choice -> choice.enchantment.conflictsWith(last));
                if (possible.isEmpty()) {
                    break;
                }
                chosen.add(pick(possible, random));
                power /= 2;
            }
        }
        return chosen;
    }

    private static List<Choice> possible(HostStack stack, int power, Collection<Enchantment> allowed) {
        boolean book = stack.getType() == Material.BOOK;
        List<Choice> possible = new ArrayList<>();
        for (Enchantment enchantment : allowed) {
            if (!book && !isPrimary(enchantment, stack)) {
                continue;
            }
            for (int level = enchantment.getMaxLevel(); level >= enchantment.getStartLevel(); level--) {
                if (power >= enchantment.getMinModifiedCost(level) && power <= enchantment.getMaxModifiedCost(level)) {
                    possible.add(new Choice(enchantment, level));
                    break;
                }
            }
        }
        return possible;
    }

    private static boolean isPrimary(Enchantment enchantment, HostStack stack) {
        var items = enchantment.getPrimaryItems() == null
                ? enchantment.getSupportedItems() : enchantment.getPrimaryItems();
        return items.values().stream().anyMatch(key -> key.key().asString().equals(stack.kind().name()));
    }

    private static Choice pick(List<Choice> choices, Random random) {
        int total = choices.stream().mapToInt(choice -> choice.enchantment.getWeight()).sum();
        int ticket = random.nextInt(total);
        for (Choice choice : choices) {
            ticket -= choice.enchantment.getWeight();
            if (ticket < 0) {
                return choice;
            }
        }
        return choices.getLast();
    }

    /** A copy with new enchantments. A book becomes an enchanted book. */
    static HostStack enchant(ItemStack stack, int level, Collection<Enchantment> allowed, Random random) {
        HostStack source = Stacks.unwrap(stack);
        if (source.isEmpty()) {
            throw new IllegalArgumentException("an empty stack cannot be enchanted");
        }
        HostStack result = source.clone();
        List<Choice> choices = choose(source, level, allowed, random);
        boolean book = source.getType() == Material.BOOK;
        if (book) {
            result.setType(Material.ENCHANTED_BOOK);
        }
        String component = book ? "minecraft:stored_enchantments" : "minecraft:enchantments";
        Compound levels = result.component(component) instanceof Compound known ? known : Compound.EMPTY;
        for (Choice choice : choices) {
            levels = Enchantments.with(levels, choice.enchantment, choice.level);
        }
        result.component(component, levels);
        return result;
    }

    /** All enchantments of the table, or also those that are only found as treasure. */
    static List<Enchantment> usual(boolean treasure) {
        List<Enchantment> all = new ArrayList<>();
        for (Enchantment enchantment : Registry.ENCHANTMENT) {
            if (!enchantment.isTreasure() || treasure) {
                all.add(enchantment);
            }
        }
        return all;
    }

    /** What a table with this many bookshelves offers. Slots without an offer are null. */
    public static EnchantmentOffer[] offers(ItemStack stack, int shelves, int seed, int slots) {
        EnchantmentOffer[] offers = new EnchantmentOffer[slots];
        HostStack host = Stacks.unwrap(stack);
        Random random = new Random(seed);
        int counted = Math.min(shelves, MAX_SHELVES);
        for (int slot = 0; slot < slots; slot++) {
            int base = random.nextInt(8) + 1 + (counted >> 1) + random.nextInt(counted + 1);
            int cost = switch (slot) {
                case 0 -> Math.max(base / 3, 1);
                case 1 -> base * 2 / 3 + 1;
                default -> Math.max(base, counted * 2);
            };
            List<Choice> choices = cost < slot + 1 ? List.of()
                    : choose(host, cost, usual(false), new Random(seed + slot));
            if (!choices.isEmpty()) {
                Choice shown = choices.get(random.nextInt(choices.size()));
                offers[slot] = new EnchantmentOffer(shown.enchantment, shown.level, cost);
            }
        }
        return offers;
    }
}
