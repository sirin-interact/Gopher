package gopher.value;

import com.destroystokyo.paper.SkinParts;
import com.google.common.collect.Multimap;
import com.google.gson.JsonObject;
import gopher.boot.HostContext;
import gopher.relink.ApiNames;
import gopher.relink.LegacyMaterials;
import gopher.synth.HostObject;
import gopher.value.attribute.AttributeValues;
import gopher.value.block.BlockNumbers;
import gopher.value.damage.DamageSources;
import gopher.value.damage.HostCombatEntry;
import gopher.value.data.Potions;
import gopher.value.item.Enchanting;
import gopher.value.item.ItemUse;
import gopher.value.item.Stacks;
import gopher.value.storage.ComponentText;
import gopher.value.storage.OldNames;
import gopher.value.storage.StackStorage;
import gopher.value.text.English;
import gopher.value.text.Texts;
import io.papermc.paper.datacomponent.item.ResolvableProfile;
import io.papermc.paper.inventory.tooltip.TooltipContext;
import io.papermc.paper.persistence.PersistentDataKey;
import io.papermc.paper.world.damagesource.CombatEntry;
import io.papermc.paper.world.damagesource.FallLocationType;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.flattener.ComponentFlattener;
import org.bukkit.Color;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Statistic;
import org.bukkit.attribute.Attributable;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.data.BlockData;
import org.bukkit.damage.DamageSource;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.EnchantmentOffer;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.LivingEntity;
import org.bukkit.entity.Player;
import org.bukkit.entity.Pose;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.inventory.CreativeCategory;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemStack;
import org.bukkit.persistence.PersistentDataType;
import org.bukkit.potion.PotionType;

/** What the API asks its two back doors about values. Which of them has a method depends on the version. */
@SuppressWarnings({"deprecation", "removal"})
public final class UnsafeMethods {
    private UnsafeMethods() {}

    public static ComponentFlattener componentFlattener(Object self) {
        return English.FLATTENER;
    }

    public static CombatEntry createCombatEntry(Object self, LivingEntity entity, DamageSource source, float damage) {
        return new HostCombatEntry(source, damage, entity.getCombatTracker().calculateFallLocationType(), entity.getFallDistance());
    }

    public static CombatEntry createCombatEntry(
            Object self, DamageSource source, float damage, FallLocationType place, float fallen) {
        return new HostCombatEntry(source, damage, place, fallen);
    }

    public static int getDataVersion(Object self) {
        return Values.current().dataVersion();
    }

    public static int getProtocolVersion(Object self) {
        return Values.current().protocol();
    }

    /** The version is that of a stored item, or negative for names from before 1.13. */
    public static Material getMaterial(Object self, String name, int version) {
        if (version < 0) {
            return LegacyMaterials.modern(name, 0);
        }
        String present = OldNames.item(name.toLowerCase(Locale.ROOT), version);
        return Material.matchMaterial(present);
    }

    /** The present name of a constant of the API. */
    public static String get(Object self, Class<?> type, String name) {
        return ApiNames.presentName(name, type.getName().replace('.', '/'));
    }

    public static Set<Pose> validMannequinPoses(Object self) {
        return Set.of(Pose.STANDING, Pose.SNEAKING, Pose.SWIMMING, Pose.FALL_FLYING, Pose.SLEEPING);
    }

    public static BlockData fromLegacy(Object self, Material material, byte data) {
        return BlockNumbers.block(material, data);
    }

    /** Takes the components that the give command takes, with or without the name of the item. */
    public static ItemStack modifyItemStack(Object self, ItemStack stack, String arguments) {
        int bracket = arguments.indexOf('[');
        if (bracket >= 0) {
            Stacks.unwrap(stack).patch(ComponentText.parse(arguments, bracket));
        }
        return stack;
    }

    public static PotionType.InternalPotionData getInternalPotionData(Object self, NamespacedKey potion) {
        return Potions.internalData(potion);
    }

    public static JsonObject serializeItemAsJson(Object self, ItemStack stack) {
        return StackStorage.toJson(stack);
    }

    public static ItemStack deserializeItemFromJson(Object self, JsonObject json) {
        return StackStorage.fromJson(json);
    }

    public static byte[] serializeItem(Object self, ItemStack stack) {
        return StackStorage.toBytes(stack);
    }

    public static ItemStack deserializeItem(Object self, byte[] bytes) {
        return StackStorage.fromBytes(bytes);
    }

    public static Map<String, Object> serializeStack(Object self, ItemStack stack) {
        return StackStorage.toMap(Stacks.unwrap(stack));
    }

    public static ItemStack deserializeStack(Object self, Map<String, Object> map) {
        return StackStorage.fromMap(map);
    }

    public static ItemStack deserializeItemHover(Object self, HoverEvent.ShowItem item) {
        return Stacks.fromForeign(Texts.template(item));
    }

    public static ItemStack createEmptyStack(Object self) {
        return Stacks.empty();
    }

    public static boolean isValidRepairItemStack(Object self, ItemStack stack, ItemStack material) {
        return ItemUse.isRepairableBy(Stacks.unwrap(stack), material);
    }

    public static Multimap<Attribute, AttributeModifier> getDefaultAttributeModifiers(
            Object self, Material material, EquipmentSlot slot) {
        return material.getDefaultAttributeModifiers(slot);
    }

    public static CreativeCategory getCreativeCategory(Object self, Material material) {
        return material.getCreativeCategory();
    }

    public static String getBlockTranslationKey(Object self, Material material) {
        return material.getBlockTranslationKey();
    }

    public static String getItemTranslationKey(Object self, Material material) {
        return material.getItemTranslationKey();
    }

    public static String getTranslationKey(Object self, ItemStack stack) {
        return Stacks.unwrap(stack).translationKey();
    }

    public static String getTranslationKey(Object self, Attribute attribute) {
        return attribute.translationKey();
    }

    public static String getTranslationKey(Object self, EntityType type) {
        return Entities.translation(type);
    }

    public static List<Component> computeTooltipLines(
            Object self, ItemStack stack, TooltipContext context, Player player) {
        return Stacks.unwrap(stack).computeTooltipLines(context, player);
    }

    /** Eggs have a picture of their own since 1.21.5. */
    public static Color getSpawnEggLayerColor(Object self, EntityType type, int layer) {
        return null;
    }

    public static SpawnCategory getSpawnCategory(Object self, EntityType type) {
        return Entities.category(type);
    }

    public static boolean hasDefaultEntityAttributes(Object self, NamespacedKey entity) {
        return AttributeValues.hasDefaults(entity);
    }

    public static Attributable getDefaultEntityAttributes(Object self, NamespacedKey entity) {
        if (!AttributeValues.hasDefaults(entity)) {
            throw new IllegalArgumentException(entity + " has no attributes");
        }
        return AttributeValues.defaults(entity);
    }

    public static DamageSource.Builder createDamageSourceBuilder(Object self, DamageType type) {
        return DamageSources.builder(type);
    }

    public static EnchantmentOffer[] rollEnchantmentOffers(
            Object self, ItemStack stack, int shelves, int seed, int slots) {
        return Enchanting.offers(stack, shelves, seed, slots);
    }

    /** The key of the criteria that follow a statistic. */
    public static String getStatisticCriteriaKey(Object self, Statistic statistic) {
        return "minecraft.custom:minecraft." + statistic.getKey().getKey();
    }

    public static ResolvableProfile defaultMannequinProfile(Object self) {
        return ResolvableProfile.resolvableProfile().build();
    }

    public static Component defaultMannequinDescription(Object self) {
        return Component.translatable("entity.minecraft.mannequin.label");
    }

    public static SkinParts.Mutable allSkinParts(Object self) {
        return HostSkinParts.of(HostSkinParts.ALL);
    }

    public static <C> PersistentDataKey<C> createPersistentDataKey(
            Object self, Key key, PersistentDataType<?, C> type) {
        return HostContext.current().synthesizer().create(PersistentDataKey.class.getName(),
                new DataKey(NamespacedKey.fromString(key.asString()), type), DataKeyTraits.class.getName());
    }

    private record DataKey(NamespacedKey key, PersistentDataType<?, ?> type) {}

    public static final class DataKeyTraits {
        private DataKeyTraits() {}

        private static DataKey data(Object self) {
            return HostObject.stateOf(self);
        }

        public static NamespacedKey key(Object self) {
            return data(self).key;
        }

        public static PersistentDataType<?, ?> dataType(Object self) {
            return data(self).type;
        }

        public static boolean equals(Object self, Object other) {
            return other instanceof HostObject object && data(self).equals(object.gopher$state());
        }

        public static int hashCode(Object self) {
            return data(self).hashCode();
        }

        public static String toString(Object self) {
            return data(self).key.toString();
        }
    }

    /** What the version pack knows about types of entities. */
    private static final class Entities {
        private static final Columns TABLE = new Columns(Values.current().host().pack().tables().table("entity_type"));
        private static final String[] TRANSLATIONS = TABLE.strings("translation", null);
        private static final int[] CATEGORIES = TABLE.ints("category");
        private static final String[] CATEGORY_NAMES =
                new Columns(Values.current().host().pack().tables().table("mob_category")).strings("name", null);

        private Entities() {}

        private static int row(EntityType type) {
            return Values.current().shapes().vocabulary().id("entity_type", type.getKey().toString());
        }

        static String translation(EntityType type) {
            return TABLE.rows() == 0 ? "entity.minecraft." + type.getKey().getKey() : TRANSLATIONS[row(type)];
        }

        static SpawnCategory category(EntityType type) {
            if (TABLE.rows() == 0 || CATEGORY_NAMES.length == 0) {
                return SpawnCategory.MISC;
            }
            return switch (CATEGORY_NAMES[CATEGORIES[row(type)]]) {
                case "monster" -> SpawnCategory.MONSTER;
                case "creature" -> SpawnCategory.ANIMAL;
                case "ambient" -> SpawnCategory.AMBIENT;
                case "axolotls" -> SpawnCategory.AXOLOTL;
                case "underground_water_creature" -> SpawnCategory.WATER_UNDERGROUND_CREATURE;
                case "water_creature" -> SpawnCategory.WATER_ANIMAL;
                case "water_ambient" -> SpawnCategory.WATER_AMBIENT;
                default -> SpawnCategory.MISC;
            };
        }
    }
}
