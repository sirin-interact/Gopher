package gopher.live.loot;

import gopher.live.Live;
import gopher.value.nbt.NbtReader;
import io.papermc.paper.loot.LootContextKey;
import io.papermc.paper.loot.LootContextKeys;
import java.util.ArrayList;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.Objects;
import java.util.Set;
import java.util.stream.Collectors;
import java.util.stream.Stream;
import org.bukkit.inventory.Inventory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.loot.LootContext;

/** Methods of loot tables that older versions of the API do not have. */
public final class NewerLoot {
    private static final String FIELD = "lootValues:";
    private static final String REQUIRED = "!";
    private static final List<String> ANYTHING = new ArrayList<>();
    private static final Map<String, LootContextKey> KEYS = Map.ofEntries(
            Map.entry("this_entity", LootContextKeys.THIS_ENTITY), Map.entry("interacting_entity", LootContextKeys.INTERACTING_ENTITY),
            Map.entry("target_entity", LootContextKeys.TARGET_ENTITY), Map.entry("last_damage_player", LootContextKeys.LAST_DAMAGE_PLAYER),
            Map.entry("damage_source", LootContextKeys.DAMAGE_SOURCE), Map.entry("attacking_entity", LootContextKeys.ATTACKING_ENTITY),
            Map.entry("direct_attacking_entity", LootContextKeys.DIRECT_ATTACKING_ENTITY), Map.entry("origin", LootContextKeys.ORIGIN),
            Map.entry("block_state", LootContextKeys.BLOCK_DATA), Map.entry("block_entity", LootContextKeys.BLOCK_ENTITY),
            Map.entry("tool", LootContextKeys.TOOL), Map.entry("explosion_radius", LootContextKeys.EXPLOSION_RADIUS),
            Map.entry("enchantment_level", LootContextKeys.ENCHANTMENT_LEVEL), Map.entry("enchantment_active", LootContextKeys.ENCHANTMENT_ACTIVE),
            Map.entry("additional_cost_component_allowed", LootContextKeys.ADDITIONAL_COST_COMPONENT_ALLOWED));

    private NewerLoot() {}

    public static Collection<ItemStack> populateLoot(Object self, LootContext context) {
        return LootTraits.populateLoot(self, context.getRandom(), context);
    }

    public static void fillInventory(Object self, Inventory inventory, LootContext context) {
        LootTraits.fillInventory(self, inventory, context.getRandom(), context);
    }

    /** Some tables ask for what no plugin can give. Nobody fits them. */
    public static boolean isValidContext(Object self, LootContext context) {
        return values(self).stream().filter(NewerLoot::required).map(name -> KEYS.get(bare(name)))
                .allMatch(key -> key != null && context.has(key));
    }

    public static Set<LootContextKey> requiredContextKeys(Object self) {
        return keys(values(self).stream().filter(NewerLoot::required));
    }

    /** A table that says nothing of its kind may ask for anything. */
    public static Set<LootContextKey> allowedContextKeys(Object self) {
        List<String> values = values(self);
        return values == ANYTHING ? Set.copyOf(KEYS.values()) : keys(values.stream());
    }

    private static Set<LootContextKey> keys(Stream<String> names) {
        return names.map(name -> KEYS.get(bare(name))).filter(Objects::nonNull).collect(Collectors.toUnmodifiableSet());
    }

    private static List<String> values(Object self) {
        return NbtReader.network(Live.core().serverGet(FIELD + LootTraits.getKey(self))) instanceof List<?> names
                ? names.stream().map(String::valueOf).toList() : ANYTHING;
    }

    private static boolean required(String name) {
        return name.startsWith(REQUIRED);
    }

    private static String bare(String name) {
        return required(name) ? name.substring(REQUIRED.length()) : name;
    }
}
