package gopher.value.item;

import gopher.value.data.EnumForms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Nbt;
import gopher.value.text.Texts;
import java.util.ArrayList;
import java.util.List;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.HoverEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.Style;
import net.kyori.adventure.text.format.TextDecoration;
import org.bukkit.inventory.ItemRarity;

/** Names of stacks as the game shows them. */
public final class StackTexts {
    private static final String CUSTOM_NAME = "minecraft:custom_name";
    /** How the game shows lore that does not say otherwise. */
    public static final Style LORE = Style.style(NamedTextColor.DARK_PURPLE, TextDecoration.ITALIC);

    private StackTexts() {}

    static String translationKey(HostStack stack) {
        boolean named = stack.component("minecraft:item_name") instanceof Compound name && name.has("translate");
        return named ? ((Compound) stack.component("minecraft:item_name")).string("translate")
                : stack.kind().translationKey();
    }

    /** The name somebody gave the stack, the title of a book or the name of the item. */
    public static Component name(HostStack stack) {
        if (stack.component(CUSTOM_NAME) instanceof Object custom) {
            return Texts.fromNbt(custom);
        }
        if (stack.component("minecraft:written_book_content") instanceof Compound book) {
            String title = book.compound("title").string("raw");
            if (!title.isBlank()) {
                return Component.text(title);
            }
        }
        return stack.component("minecraft:item_name") instanceof Object name
                ? Texts.fromNbt(name) : Component.translatable(stack.kind().translationKey());
    }

    /** Enchanted items look one step rarer. */
    public static ItemRarity rarity(HostStack stack) {
        ItemRarity rarity = stack.component("minecraft:rarity") instanceof String name
                ? EnumForms.find(ItemRarity.class, name) : ItemRarity.COMMON;
        if (stack.getEnchantments().isEmpty()) {
            return rarity;
        }
        return switch (rarity) {
            case COMMON, UNCOMMON -> ItemRarity.RARE;
            case RARE, EPIC -> ItemRarity.EPIC;
        };
    }

    private static Component styledName(HostStack stack) {
        Component name = Component.text().append(name(stack)).asComponent();
        return stack.component(CUSTOM_NAME) == null ? name : name.decorate(TextDecoration.ITALIC);
    }

    static Component effectiveName(HostStack stack) {
        return styledName(stack).color(rarity(stack).color());
    }

    /** The name in brackets that shows the stack when somebody points at it. */
    public static Component displayName(HostStack stack) {
        Component name = Component.translatable("chat.square_brackets", styledName(stack));
        return stack.isEmpty() ? name : name.color(rarity(stack).color()).hoverEvent(shown(stack));
    }

    public static HoverEvent<HoverEvent.ShowItem> shown(HostStack stack) {
        return HoverEvent.showItem(Key.key(stack.kind().name()), stack.getAmount(),
                Texts.shownComponents(stack.storedPatch()));
    }

    /** Name, enchantments and lore. The client adds more, which only it knows how to describe. */
    static List<Component> tooltip(HostStack stack) {
        List<Component> lines = new ArrayList<>();
        lines.add(effectiveName(stack));
        stack.getEnchantments().forEach((enchantment, level) -> lines.add(enchantment.displayName(level)));
        List<Object> lore = Nbt.elements(stack.component("minecraft:lore"));
        if (lore != null) {
            Texts.all(lore).forEach(line -> lines.add(line.applyFallbackStyle(LORE)));
        }
        return lines;
    }
}
