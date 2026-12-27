package gopher.value.item;

import gopher.value.Values;
import gopher.value.meta.Metas;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import gopher.value.storage.StackStorage;
import gopher.value.text.Texts;
import io.papermc.paper.registry.set.RegistryKeySet;
import java.util.Collection;
import java.util.Locale;
import java.util.Random;
import java.util.function.UnaryOperator;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.HoverEvent;
import net.md_5.bungee.api.chat.BaseComponent;
import net.md_5.bungee.api.chat.ItemTag;
import net.md_5.bungee.api.chat.TextComponent;
import net.md_5.bungee.api.chat.hover.content.Content;
import net.md_5.bungee.api.chat.hover.content.Item;
import org.bukkit.Color;
import org.bukkit.Material;
import org.bukkit.Registry;
import org.bukkit.World;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Entity;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.ItemFactory;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.ItemMeta;

/** What plugins ask about items in general. */
@SuppressWarnings({"deprecation", "removal"})
public abstract class HostItemFactory implements ItemFactory {
    private static final Color LEATHER = Color.fromRGB(0xA06540);

    private static ItemKind kind(Material material) {
        ItemKind kind = Values.current().items().of(material);
        return kind == null || kind.isAir() ? null : kind;
    }

    @Override
    public ItemMeta getItemMeta(Material type) {
        ItemKind kind = kind(type);
        return kind == null ? null : Metas.of(kind, Compound.EMPTY);
    }

    @Override
    public boolean isApplicable(ItemMeta meta, ItemStack item) {
        return item != null && isApplicable(meta, item.getType());
    }

    @Override
    public boolean isApplicable(ItemMeta meta, Material type) {
        ItemKind kind = meta == null || type == null ? null : kind(type);
        return kind != null && Metas.typeOf(meta).isAssignableFrom(kind.metaType());
    }

    /** No meta is the same as one without content. */
    @Override
    public boolean equals(ItemMeta one, ItemMeta other) {
        Compound first = one == null ? Compound.EMPTY : Metas.patchOf(one);
        return first.equals(other == null ? Compound.EMPTY : Metas.patchOf(other));
    }

    @Override
    public ItemMeta asMetaFor(ItemMeta meta, ItemStack item) {
        return asMetaFor(meta, item.getType());
    }

    @Override
    public ItemMeta asMetaFor(ItemMeta meta, Material type) {
        ItemKind kind = kind(type);
        return kind == null ? null : Metas.of(kind, Metas.patchFor(kind, meta));
    }

    @Override
    public Color getDefaultLeatherColor() {
        return LEATHER;
    }

    @Override
    public ItemStack createItemStack(String text) {
        return StackStorage.parse(text);
    }

    @Override
    public Material getSpawnEgg(EntityType type) {
        String entity = type.getKey().toString();
        for (Material material : Material.values()) {
            ItemKind kind = material.isLegacy() ? null : Values.current().items().of(material);
            if (kind != null && entity.equals(kind.entity()) && kind.classes().contains("SpawnEggItem")) {
                return material;
            }
        }
        return null;
    }

    @Override
    public ItemStack enchantItem(Entity entity, ItemStack item, int level, boolean treasure) {
        return enchantItem(item, level, treasure);
    }

    @Override
    public ItemStack enchantItem(World world, ItemStack item, int level, boolean treasure) {
        return enchantItem(item, level, treasure);
    }

    @Override
    public ItemStack enchantItem(ItemStack item, int level, boolean treasure) {
        return enchantWithLevels(item, level, treasure, new Random());
    }

    @Override
    public ItemStack enchantWithLevels(ItemStack item, int level, boolean treasure, Random random) {
        return Enchanting.enchant(item, level, Enchanting.usual(treasure), random);
    }

    @Override
    public ItemStack enchantWithLevels(ItemStack item, int level, RegistryKeySet<Enchantment> allowed, Random random) {
        Collection<Enchantment> enchantments = allowed.resolve(Registry.ENCHANTMENT);
        return Enchanting.enchant(item, level, enchantments, random);
    }

    @Override
    public HoverEvent<HoverEvent.ShowItem> asHoverEvent(ItemStack item, UnaryOperator<HoverEvent.ShowItem> change) {
        return HoverEvent.showItem(change.apply(StackTexts.shown(Stacks.unwrap(item)).value()));
    }

    @Override
    public Component displayName(ItemStack item) {
        return StackTexts.displayName(Stacks.unwrap(item));
    }

    /** The server has no translations, so this is the name in the code of the game. */
    @Override
    public String getI18NDisplayName(ItemStack item) {
        String name = Stacks.unwrap(item).kind().name();
        StringBuilder words = new StringBuilder();
        for (String word : name.substring(name.indexOf(':') + 1).split("_")) {
            words.append(words.isEmpty() ? "" : " ").append(word.substring(0, 1).toUpperCase(Locale.ROOT))
                    .append(word.substring(1));
        }
        return words.toString();
    }

    @Override
    public ItemStack ensureServerConversions(ItemStack item) {
        return item;
    }

    @Override
    public Content hoverContentOf(ItemStack item) {
        HostStack stack = Stacks.unwrap(item);
        return new Item(stack.kind().name(), stack.getAmount(), ItemTag.ofNbt(Snbt.print(stack.storedPatch())));
    }

    @Override
    public Content hoverContentOf(Entity entity) {
        Component name = entity.customName();
        return hoverContentOf(entity, name == null ? null : Texts.toLegacy(name));
    }

    @Override
    public Content hoverContentOf(Entity entity, String name) {
        return hoverContentOf(entity, name == null ? null : new TextComponent(TextComponent.fromLegacyText(name)));
    }

    @Override
    public Content hoverContentOf(Entity entity, BaseComponent name) {
        return new net.md_5.bungee.api.chat.hover.content.Entity(
                entity.getType().getKey().toString(), entity.getUniqueId().toString(), name);
    }

    @Override
    public Content hoverContentOf(Entity entity, BaseComponent[] name) {
        return hoverContentOf(entity, new TextComponent(name));
    }
}
