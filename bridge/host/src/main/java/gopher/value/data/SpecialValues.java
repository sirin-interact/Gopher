package gopher.value.data;

import gopher.value.block.BlockForms;
import gopher.value.item.StackTexts;
import gopher.value.item.Stacks;
import gopher.value.meta.Modifiers;
import gopher.value.nbt.Compound;
import gopher.value.text.Texts;
import io.papermc.paper.datacomponent.item.MapDecorations;
import io.papermc.paper.datacomponent.item.attribute.AttributeModifierDisplay;
import io.papermc.paper.datacomponent.item.consumable.ConsumeEffect;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.List;
import java.util.Map;
import java.util.stream.Stream;
import net.kyori.adventure.inventory.Book;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.ComponentLike;
import org.bukkit.Color;
import org.bukkit.Location;
import org.bukkit.attribute.Attribute;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.BlockType;
import org.bukkit.block.data.BlockData;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionType;

/** Component values that do more than hand out their fields. */
public final class SpecialValues {
    private static final Map<String, Class<?>> TRAITS = Map.ofEntries(
            traits("ItemLore", Lore.class),
            traits("PotionContents", Potion.class),
            traits("ItemDamageFunction", ItemDamage.class),
            traits("LodestoneTracker", Lodestone.class),
            traits("LodestoneTracker.Builder", LodestoneBuilder.class),
            traits("PotDecorations", Pot.class),
            traits("ItemContainerContents", Container.class),
            traits("ItemContainerContents.Builder", ContainerBuilder.class),
            traits("ItemEnchantments.Builder", EnchantmentsBuilder.class),
            traits("MapDecorations", Decorations.class),
            traits("MapDecorations.Builder", DecorationsBuilder.class),
            traits("Entry", ModifierEntry.class),
            traits("ItemAttributeModifiers.Builder", ModifiersBuilder.class),
            traits("BlockItemDataProperties", BlockProperties.class),
            traits("SignText.Builder", SignBuilder.class),
            traits("WritableBookContent", WritableBook.class),
            traits("WrittenBookContent", WrittenBook.class),
            traits("ResolvableProfile", ProfileValues.Profile.class),
            traits("ResolvableProfile.Builder", ProfileValues.ProfileBuilder.class),
            traits("SkinPatch", ProfileValues.Skin.class),
            traits("SkinPatchBuilder", ProfileValues.SkinBuilder.class),
            traits("StaticAction", DialogValues.StaticAction.class),
            traits("CustomClickAction", DialogValues.CustomClick.class),
            traits("DialogRegistryEntry.Builder", DialogValues.EntryBuilder.class),
            traits("InstrumentRegistryEntry.Builder", RegistryValues.InstrumentBuilder.class),
            traits("JukeboxSongRegistryEntry.Builder", RegistryValues.InstrumentBuilder.class),
            traits("TimelineRegistryEntry.Builder", NewerEntries.TimelineBuilder.class),
            traits("AttributeEntry", NewerEntries.SulfurAttribute.class));

    private static final Map<String, Class<?>> EFFECTS = Map.of(
            "minecraft:apply_effects", ConsumeEffect.ApplyStatusEffects.class,
            "minecraft:remove_effects", ConsumeEffect.RemoveStatusEffects.class,
            "minecraft:clear_all_effects", ConsumeEffect.ClearAllStatusEffects.class,
            "minecraft:play_sound", ConsumeEffect.PlaySound.class,
            "minecraft:teleport_randomly", ConsumeEffect.TeleportRandomly.class);
    private static final Map<String, Class<?>> DISPLAYS = Map.of(
            "default", AttributeModifierDisplay.Default.class,
            "hidden", AttributeModifierDisplay.Hidden.class,
            "override", AttributeModifierDisplay.OverrideText.class);

    private SpecialValues() {}

    /** Spares the compiler the search for a type that all classes have in common. */
    private static Map.Entry<String, Class<?>> traits(String type, Class<?> traits) {
        return Map.entry(type, traits);
    }

    static String[] traitsOf(Class<?> type, Class<?>... common) {
        String name = type.getSimpleName();
        Class<?> own = TRAITS.get(name.equals("Builder") ? type.getEnclosingClass().getSimpleName() + '.' + name : name);
        return Stream.concat(Stream.ofNullable(own), Arrays.stream(common)).map(Class::getName).toArray(String[]::new);
    }

    /** The interface for one kind of a general type. */
    static Class<?> concrete(Class<?> type, String kind) {
        if (type == ConsumeEffect.class) {
            return EFFECTS.get(kind);
        }
        if (type.getName().startsWith(DialogValues.PACKAGE)) {
            return DialogValues.concrete(type, kind);
        }
        return type == AttributeModifierDisplay.class ? DISPLAYS.get(kind) : type;
    }

    private static ValueObjects.Stored stored(Object self) {
        return ValueObjects.of(self);
    }

    private static Compound compound(Object self) {
        return (Compound) stored(self).value();
    }

    private static Builders.Draft draft(Object self) {
        return Builders.draft(self);
    }

    private static Compound known(Object builder) {
        return draft(builder).value() instanceof Compound compound ? compound : Compound.EMPTY;
    }

    public static final class Lore {
        private Lore() {}

        public static List<Component> styledLines(Object self) {
            return ((List<?>) stored(self).value()).stream()
                    .map(line -> Texts.fromNbt(line).applyFallbackStyle(StackTexts.LORE)).toList();
        }
    }

    public static final class Potion {
        private Potion() {}

        public static List<PotionEffect> allEffects(Object self) {
            Object base = compound(self).get("potion");
            List<PotionEffect> custom = compound(self).list("custom_effects").stream()
                    .map(effect -> Forms.effect((Compound) effect)).toList();
            return Potions.allEffects(base == null ? null : Elements.require(PotionType.class, base), custom);
        }

        public static Color computeEffectiveColor(Object self) {
            return compound(self).get("custom_color") instanceof Number color
                    ? Forms.color(color) : Potions.mixedColor(allEffects(self));
        }
    }

    public static final class ItemDamage {
        private ItemDamage() {}

        public static int damageToApply(Object self, float damage) {
            Compound function = compound(self);
            return damage < function.decimal("threshold", 1) ? 0
                    : (int) Math.floor(function.decimal("base", 0) + function.decimal("factor", 1) * damage);
        }
    }

    public static final class Lodestone {
        private Lodestone() {}

        public static Location location(Object self) {
            return compound(self).compound("target") instanceof Compound target ? Locations.toJava(target) : null;
        }
    }

    public static final class LodestoneBuilder {
        private LodestoneBuilder() {}

        public static Object location(Object self, Location location) {
            draft(self).set("target", location == null ? null : Locations.stored(location));
            return self;
        }
    }

    /** Up to 26.2 the sides are a list, later they have names. */
    public static final class Pot {
        private Pot() {}

        private static ItemType side(Object self, int index, String name) {
            Object side = stored(self).value() instanceof Compound sides ? sides.get(name)
                    : ((List<?>) stored(self).value()).get(index);
            return (ItemType) Forms.toJava(ItemType.class, side, null);
        }

        public static ItemType back(Object self) {
            return side(self, 0, "back");
        }

        public static ItemType left(Object self) {
            return side(self, 1, "left");
        }

        public static ItemType right(Object self) {
            return side(self, 2, "right");
        }

        public static ItemType front(Object self) {
            return side(self, 3, "front");
        }
    }

    public static final class Container {
        private Container() {}

        /** Empty slots between the items are part of the list. */
        public static List<ItemStack> contents(Object self) {
            List<ItemStack> contents = new ArrayList<>();
            for (Object element : (List<?>) stored(self).value()) {
                Compound slot = (Compound) element;
                while (contents.size() < slot.integer("slot", 0)) {
                    contents.add(Stacks.empty());
                }
                contents.add(Stacks.fromTemplate(slot.compound("item")));
            }
            return List.copyOf(contents);
        }
    }

    public static final class ContainerBuilder {
        private ContainerBuilder() {}

        /** An empty stack leaves a slot empty, so the builder counts slots in a list of its own. */
        public static Object add(Object self, ItemStack stack) {
            List<Object> slots = new ArrayList<>(slots(self));
            slots.add(stack == null || stack.isEmpty() ? Compound.EMPTY : Stacks.toTemplate(stack));
            draft(self).set(FieldNames.WHOLE, List.copyOf(slots));
            return self;
        }

        public static Object addAll(Object self, List<ItemStack> stacks) {
            stacks.forEach(stack -> add(self, stack));
            return self;
        }

        private static List<?> slots(Object self) {
            return draft(self).value() instanceof List<?> slots ? slots : List.of();
        }

        public static Object build(Object self) {
            List<Object> filled = new ArrayList<>();
            List<?> slots = slots(self);
            for (int i = 0; i < slots.size(); i++) {
                if (!((Compound) slots.get(i)).isEmpty()) {
                    filled.add(Compound.builder().put("slot", i).put("item", slots.get(i)).build());
                }
            }
            return draft(self).build(filled);
        }
    }

    public static final class EnchantmentsBuilder {
        private EnchantmentsBuilder() {}

        public static Object add(Object self, Enchantment enchantment, int level) {
            draft(self).set(enchantment.getKey().toString(), level);
            return self;
        }

        public static Object addAll(Object self, Map<Enchantment, Integer> levels) {
            levels.forEach((enchantment, level) -> add(self, enchantment, level));
            return self;
        }
    }

    public static final class Decorations {
        private Decorations() {}

        public static Object decoration(Object self, String name) {
            Object entry = compound(self).get(name);
            return entry == null ? null : Forms.toJava(
                    MapDecorations.DecorationEntry.class, entry,
                    stored(self).shape().element());
        }
    }

    public static final class DecorationsBuilder {
        private DecorationsBuilder() {}

        public static Object put(Object self, String name,
                MapDecorations.DecorationEntry entry) {
            draft(self).set(name, Forms.toStored(entry));
            return self;
        }

        public static Object putAll(
                Object self, Map<String, MapDecorations.DecorationEntry> entries) {
            entries.forEach((name, entry) -> put(self, name, entry));
            return self;
        }
    }

    public static final class ModifierEntry {
        private ModifierEntry() {}

        public static Attribute attribute(Object self) {
            return Elements.require(Attribute.class, compound(self).get("type"));
        }

        public static AttributeModifier modifier(Object self) {
            return Modifiers.toJava(compound(self));
        }
    }

    public static final class ModifiersBuilder {
        private ModifiersBuilder() {}

        public static Object addModifier(Object self, Attribute attribute, AttributeModifier modifier,
                EquipmentSlotGroup slots, AttributeModifierDisplay display) {
            draft(self).add(FieldNames.WHOLE, Modifiers.stored(attribute, modifier)
                    .with("slot", slots.toString()).with("display", Forms.toStored(display)));
            return self;
        }
    }

    public static final class BlockProperties {
        private BlockProperties() {}

        public static BlockData createBlockData(Object self, BlockType block) {
            return applyTo(self, block.createBlockData());
        }

        public static BlockData applyTo(Object self, BlockData data) {
            return BlockForms.with(data, compound(self).entries());
        }
    }

    public static final class SignBuilder {
        private static final int LINES = 4;

        private SignBuilder() {}

        private static List<Object> messages(Object self) {
            List<Object> lines = new ArrayList<>(known(self).list("messages"));
            while (lines.size() < LINES) {
                lines.add("");
            }
            return lines;
        }

        public static Object line(Object self, int index, ComponentLike line) {
            List<Object> lines = messages(self);
            lines.set(index, Texts.toNbt(line.asComponent()));
            draft(self).set("messages", List.copyOf(lines));
            return self;
        }

        public static Object lines(Object self, List<? extends ComponentLike> lines) {
            draft(self).set("messages", null);
            for (int i = 0; i < lines.size(); i++) {
                line(self, i, lines.get(i));
            }
            return self;
        }

        public static Object build(Object self) {
            draft(self).set("messages", List.copyOf(messages(self)));
            return draft(self).build();
        }
    }

    private static List<Component> pages(Object self) {
        return compound(self).list("pages").stream().map(page -> Texts.fromNbt(((Compound) page).get("raw"))).toList();
    }

    public static final class WritableBook {
        private WritableBook() {}

        public static Book asBook(Object self) {
            return Book.book(Component.empty(), Component.empty(), SpecialValues.pages(self));
        }
    }

    public static final class WrittenBook {
        private WrittenBook() {}

        public static Book asBook(Object self) {
            Compound book = compound(self);
            return Book.book(Component.text(book.compound("title").string("raw")),
                    Component.text(book.string("author")), SpecialValues.pages(self));
        }
    }
}
