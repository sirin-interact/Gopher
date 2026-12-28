package gopher.value.registry;

import com.google.common.collect.ImmutableMultimap;
import com.google.common.collect.LinkedHashMultimap;
import com.google.common.collect.Multimap;
import gopher.boot.registry.Element;
import gopher.value.Values;
import gopher.value.data.DataComponents;
import gopher.value.data.Elements;
import gopher.value.data.EnumForms;
import gopher.value.item.ItemKind;
import gopher.value.item.Stacks;
import gopher.value.meta.Modifiers;
import gopher.value.nbt.Compound;
import io.papermc.paper.datacomponent.DataComponentType;
import java.util.Set;
import java.util.function.Consumer;
import org.bukkit.Material;
import org.bukkit.World;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.BlockType;
import org.bukkit.inventory.CreativeCategory;
import org.bukkit.inventory.EquipmentSlot;
import org.bukkit.inventory.ItemRarity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;
import org.bukkit.inventory.meta.ItemMeta;

/** Item types, whose answers Material hands on. */
@SuppressWarnings({"deprecation", "removal"})
public final class ItemTypeTraits {
    private ItemTypeTraits() {}

    private static ItemKind kind(Object self) {
        return Values.current().items().byId(Element.of(self).id());
    }

    public static ItemType.Typed<?> typed(Object self) {
        return (ItemType.Typed<?>) self;
    }

    public static ItemType.Typed<?> typed(Object self, Class<? extends ItemMeta> type) {
        if (!type.isAssignableFrom(getItemMetaClass(self))) {
            throw new IllegalArgumentException(kind(self) + " has " + getItemMetaClass(self).getSimpleName()
                    + " and not " + type.getSimpleName());
        }
        return (ItemType.Typed<?>) self;
    }

    public static ItemStack createItemStack(Object self) {
        return createItemStack(self, 1);
    }

    public static ItemStack createItemStack(Object self, int amount) {
        return Stacks.of(kind(self), amount);
    }

    public static ItemStack createItemStack(Object self, Consumer<ItemMeta> change) {
        return createItemStack(self, 1, change);
    }

    public static ItemStack createItemStack(Object self, int amount, Consumer<ItemMeta> change) {
        ItemStack stack = createItemStack(self, amount);
        if (change != null) {
            stack.editMeta(change);
        }
        return stack;
    }

    public static boolean hasBlockType(Object self) {
        return kind(self).block() != null || kind(self).isAir();
    }

    public static BlockType getBlockType(Object self) {
        String block = kind(self).isAir() ? kind(self).name() : kind(self).block();
        if (block == null) {
            throw new IllegalStateException(kind(self) + " places no block");
        }
        return Elements.require(BlockType.class, block);
    }

    public static Class<? extends ItemMeta> getItemMetaClass(Object self) {
        return kind(self).metaType();
    }

    public static int getMaxStackSize(Object self) {
        return kind(self).isAir() ? 0 : kind(self).maxStackSize();
    }

    public static short getMaxDurability(Object self) {
        return (short) kind(self).maxDurability();
    }

    public static boolean isEdible(Object self) {
        return kind(self).defaults().has("minecraft:food");
    }

    public static boolean isRecord(Object self) {
        return kind(self).defaults().has("minecraft:jukebox_playable");
    }

    public static boolean isFuel(Object self) {
        return kind(self).burnTime() > 0;
    }

    public static int getBurnDuration(Object self) {
        return kind(self).burnTime();
    }

    public static boolean isCompostable(Object self) {
        return kind(self).compostChance() > 0;
    }

    public static float getCompostChance(Object self) {
        if (!isCompostable(self)) {
            throw new IllegalArgumentException(kind(self) + " is not compostable");
        }
        return kind(self).compostChance();
    }

    public static ItemType getCraftingRemainingItem(Object self) {
        ItemKind remainder = kind(self).remainder();
        return remainder == null ? null : Elements.require(ItemType.class, remainder.name());
    }

    public static Multimap<Attribute, AttributeModifier> getDefaultAttributeModifiers(Object self) {
        return ImmutableMultimap.copyOf(Modifiers.toJava(kind(self).defaults().list("minecraft:attribute_modifiers")));
    }

    public static Multimap<Attribute, AttributeModifier> getDefaultAttributeModifiers(Object self, EquipmentSlot slot) {
        Multimap<Attribute, AttributeModifier> modifiers = LinkedHashMultimap.create();
        getDefaultAttributeModifiers(self).forEach((attribute, modifier) -> {
            if (modifier.getSlotGroup().test(slot)) {
                modifiers.put(attribute, modifier);
            }
        });
        return ImmutableMultimap.copyOf(modifiers);
    }

    /** The client decides about the tabs of its inventory, so no server knows them. */
    public static CreativeCategory getCreativeCategory(Object self) {
        return CreativeCategory.BUILDING_BLOCKS;
    }

    public static boolean isEnabledByFeature(Object self, World world) {
        return true;
    }

    public static Material asMaterial(Object self) {
        return kind(self).material();
    }

    public static String getTranslationKey(Object self) {
        return kind(self).translationKey();
    }

    public static String translationKey(Object self) {
        return kind(self).translationKey();
    }

    public static ItemRarity getItemRarity(Object self) {
        return kind(self).defaults().get("minecraft:rarity") instanceof String rarity
                ? EnumForms.find(ItemRarity.class, rarity) : null;
    }

    public static Object getDefaultData(Object self, DataComponentType.Valued<?> type) {
        String name = DataComponents.name(type);
        Object stored = kind(self).defaults().get(name);
        return stored == null ? null : DataComponents.toJava(name, stored);
    }

    public static boolean hasDefaultData(Object self, DataComponentType type) {
        return kind(self).defaults().has(DataComponents.name(type));
    }

    public static Set<DataComponentType> getDefaultDataTypes(Object self) {
        return DataComponents.types(kind(self).defaults(), Compound.EMPTY);
    }
}
