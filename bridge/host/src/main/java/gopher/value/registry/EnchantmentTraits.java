package gopher.value.registry;

import com.google.gson.JsonObject;
import gopher.boot.registry.Element;
import gopher.boot.registry.ElementTraits;
import gopher.value.Values;
import gopher.value.item.Stacks;
import io.papermc.paper.enchantments.EnchantmentRarity;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.set.RegistryKeySet;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.enchantments.EnchantmentTarget;
import org.bukkit.entity.EntityCategory;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;

/** Enchantments, which are defined by the datapacks. */
@SuppressWarnings({"deprecation", "removal"})
public final class EnchantmentTraits {
    /** What the older API called the items of these tags. */
    private static final Map<String, EnchantmentTarget> TARGETS = Map.ofEntries(
            Map.entry("armor", EnchantmentTarget.ARMOR), Map.entry("equippable", EnchantmentTarget.WEARABLE),
            Map.entry("foot_armor", EnchantmentTarget.ARMOR_FEET), Map.entry("leg_armor", EnchantmentTarget.ARMOR_LEGS),
            Map.entry("chest_armor", EnchantmentTarget.ARMOR_TORSO),
            Map.entry("head_armor", EnchantmentTarget.ARMOR_HEAD), Map.entry("weapon", EnchantmentTarget.WEAPON),
            Map.entry("sharp_weapon", EnchantmentTarget.WEAPON), Map.entry("sword", EnchantmentTarget.WEAPON),
            Map.entry("fire_aspect", EnchantmentTarget.WEAPON), Map.entry("mining", EnchantmentTarget.TOOL),
            Map.entry("mining_loot", EnchantmentTarget.TOOL), Map.entry("fishing", EnchantmentTarget.FISHING_ROD),
            Map.entry("trident", EnchantmentTarget.TRIDENT), Map.entry("bow", EnchantmentTarget.BOW),
            Map.entry("crossbow", EnchantmentTarget.CROSSBOW), Map.entry("durability", EnchantmentTarget.BREAKABLE),
            Map.entry("vanishing", EnchantmentTarget.VANISHABLE));
    private static final String TARGET_TAG = "#minecraft:enchantable/";
    private static final int COMMON_WEIGHT = 10;
    private static final int UNCOMMON_WEIGHT = 5;
    private static final int RARE_WEIGHT = 2;

    private EnchantmentTraits() {}

    public static String getName(Object self) {
        return OldConstants.name("Enchantment", ElementTraits.name(self));
    }

    public static int getMaxLevel(Object self) {
        return Definitions.integer(self, "max_level", 1);
    }

    public static int getStartLevel(Object self) {
        return 1;
    }

    public static EnchantmentTarget getItemTarget(Object self) {
        String items = Definitions.string(self, "supported_items", "");
        String tag = items.startsWith(TARGET_TAG) ? items.substring(TARGET_TAG.length()) : items;
        return TARGETS.getOrDefault(tag, EnchantmentTarget.BREAKABLE);
    }

    public static boolean isTreasure(Object self) {
        return Definitions.isTagged(self, "treasure");
    }

    public static boolean isCursed(Object self) {
        return Definitions.isTagged(self, "curse");
    }

    public static boolean isTradeable(Object self) {
        return Definitions.isTagged(self, "tradeable");
    }

    public static boolean isDiscoverable(Object self) {
        return Definitions.isTagged(self, "in_enchanting_table", "on_random_loot", "on_mob_spawn_equipment",
                "tradeable", "on_traded_equipment");
    }

    /** An enchantment also conflicts with itself. */
    public static boolean conflictsWith(Object self, Enchantment other) {
        return self.equals(other) || excludes(self, other) || excludes(other, self);
    }

    private static boolean excludes(Object one, Object other) {
        return Definitions.contains(one, "exclusive_set", RegistryKey.ENCHANTMENT, Element.of(other).key().toString());
    }

    public static boolean canEnchantItem(Object self, ItemStack stack) {
        return Definitions.contains(self, "supported_items", RegistryKey.ITEM, Stacks.unwrap(stack).kind().name());
    }

    /** Whether an enchanting table offers it for this item. */
    public static boolean isOfferedFor(Object self, String item) {
        String field = Definitions.of(self).has("primary_items") ? "primary_items" : "supported_items";
        return Definitions.contains(self, field, RegistryKey.ITEM, item);
    }

    public static Component displayName(Object self, int level) {
        Component name = description(self);
        Component full = level == 1 && getMaxLevel(self) == 1 ? name
                : name.append(Component.space()).append(Component.translatable("enchantment.level." + level));
        return full.colorIfAbsent(isCursed(self) ? NamedTextColor.RED : NamedTextColor.GRAY);
    }

    public static Component description(Object self) {
        Component description = Definitions.text(self, "description");
        return description == null ? Component.translatable(ElementTraits.translationKey(self)) : description;
    }

    private static int cost(Object self, String field, int level) {
        return Definitions.of(self).get(field) instanceof JsonObject cost
                ? cost.get("base").getAsInt() + cost.get("per_level_above_first").getAsInt() * (level - 1) : 0;
    }

    public static int getMinModifiedCost(Object self, int level) {
        return cost(self, "min_cost", level);
    }

    public static int getMaxModifiedCost(Object self, int level) {
        return cost(self, "max_cost", level);
    }

    public static int getAnvilCost(Object self) {
        return Definitions.integer(self, "anvil_cost", 0);
    }

    public static int getWeight(Object self) {
        return Definitions.integer(self, "weight", 1);
    }

    public static EnchantmentRarity getRarity(Object self) {
        int weight = getWeight(self);
        if (weight >= COMMON_WEIGHT) {
            return EnchantmentRarity.COMMON;
        }
        return weight >= UNCOMMON_WEIGHT ? EnchantmentRarity.UNCOMMON
                : weight >= RARE_WEIGHT ? EnchantmentRarity.RARE : EnchantmentRarity.VERY_RARE;
    }

    public static float getDamageIncrease(Object self, int level, EntityCategory category) {
        return switch (Element.of(self).key().getKey()) {
            case "sharpness" -> 0.5f * level + 0.5f;
            case "smite" -> category == EntityCategory.UNDEAD ? 2.5f * level : 0;
            case "bane_of_arthropods" -> category == EntityCategory.ARTHROPOD ? 2.5f * level : 0;
            case "impaling" -> category == EntityCategory.WATER ? 2.5f * level : 0;
            default -> 0;
        };
    }

    public static float getDamageIncrease(Object self, int level, EntityType type) {
        EntityCategory category = isSensitive(type, "smite") ? EntityCategory.UNDEAD
                : isSensitive(type, "bane_of_arthropods") ? EntityCategory.ARTHROPOD
                : isSensitive(type, "impaling") ? EntityCategory.WATER : EntityCategory.NONE;
        return getDamageIncrease(self, level, category);
    }

    private static boolean isSensitive(EntityType type, String enchantment) {
        return Values.current().host().pack().tags("entity_type")
                .getOrDefault("minecraft:sensitive_to_" + enchantment, Set.of()).contains(type.getKey().toString());
    }

    public static Set<EquipmentSlotGroup> getActiveSlotGroups(Object self) {
        Set<EquipmentSlotGroup> groups = new LinkedHashSet<>();
        Definitions.strings(self, "slots").forEach(slot -> groups.add(EquipmentSlotGroup.getByName(slot)));
        return groups;
    }

    public static RegistryKeySet<ItemType> getSupportedItems(Object self) {
        return Definitions.set(self, "supported_items", RegistryKey.ITEM);
    }

    public static RegistryKeySet<ItemType> getPrimaryItems(Object self) {
        return Definitions.of(self).has("primary_items")
                ? Definitions.set(self, "primary_items", RegistryKey.ITEM) : null;
    }

    public static RegistryKeySet<Enchantment> getExclusiveWith(Object self) {
        return Definitions.set(self, "exclusive_set", RegistryKey.ENCHANTMENT);
    }
}
