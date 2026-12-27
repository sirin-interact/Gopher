package gopher.value;

import static gopher.value.Check.holds;
import static gopher.value.Check.needsPack;
import static gopher.value.Check.same;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import io.papermc.paper.registry.tag.TagKey;
import java.util.List;
import java.util.Set;
import net.kyori.adventure.key.Key;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.TranslatableComponent;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.Art;
import org.bukkit.GameEvent;
import org.bukkit.JukeboxSong;
import org.bukkit.Material;
import org.bukkit.MusicInstrument;
import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.Tag;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.banner.PatternType;
import org.bukkit.damage.DamageScaling;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.ItemType;
import org.bukkit.inventory.meta.trim.TrimMaterial;
import org.bukkit.potion.PotionEffectType;

/** Entries of registries know what the datapacks say about them. */
@SuppressWarnings({"deprecation", "removal"})
final class RegistryChecks {
    private RegistryChecks() {}

    public static void enchantments() {
        needsPack();
        same(5, Enchantment.SHARPNESS.getMaxLevel());
        same("DAMAGE_ALL", Enchantment.SHARPNESS.getName());
        same(Enchantment.SHARPNESS, Enchantment.getByName("SHARPNESS"));
        same(Enchantment.SHARPNESS, Registry.ENCHANTMENT.get(NamespacedKey.minecraft("sharpness")));
        holds(Enchantment.SHARPNESS.conflictsWith(Enchantment.SMITE), "smite");
        holds(!Enchantment.SHARPNESS.conflictsWith(Enchantment.UNBREAKING), "unbreaking");
        holds(Enchantment.SHARPNESS.canEnchantItem(new ItemStack(Material.DIAMOND_SWORD)), "swords can be sharp");
        holds(!Enchantment.SHARPNESS.canEnchantItem(new ItemStack(Material.STONE)), "stone cannot");
        holds(Enchantment.MENDING.isTreasure() && Enchantment.VANISHING_CURSE.isCursed(), "tags");
        same(1, Enchantment.SHARPNESS.getMinModifiedCost(1));
        same(12, Enchantment.SHARPNESS.getMinModifiedCost(2));
        same(Set.of(EquipmentSlotGroup.MAINHAND), Enchantment.SHARPNESS.getActiveSlotGroups());
        same(Component.translatable("enchantment.minecraft.sharpness", NamedTextColor.GRAY)
                .append(Component.space()).append(Component.translatable("enchantment.level.3")),
                Enchantment.SHARPNESS.displayName(3));
        same(10, Enchantment.SHARPNESS.getWeight());
        holds(!Enchantment.SHARPNESS.getSupportedItems().isEmpty(), "supported items");
    }

    public static void effectsAndAttributes() {
        needsPack();
        same(1, PotionEffectType.SPEED.getId());
        same(PotionEffectType.SPEED, PotionEffectType.getById(1));
        same("INCREASE_DAMAGE", PotionEffectType.STRENGTH.getName());
        same(PotionEffectType.STRENGTH, PotionEffectType.getByName("STRENGTH"));
        same(PotionEffectType.Category.HARMFUL, PotionEffectType.POISON.getEffectCategory());
        holds(PotionEffectType.INSTANT_HEALTH.isInstant() && !PotionEffectType.SPEED.isInstant(), "instant");
        holds(PotionEffectType.SPEED.getAttributeModifierAmount(Attribute.MOVEMENT_SPEED, 1) > 0.39, "speed");
        same("effect.minecraft.speed", PotionEffectType.SPEED.translationKey());
        same("attribute.name.armor", Attribute.ARMOR.translationKey());
        same(20.0, EntityType.ZOMBIE.getDefaultAttributes().getAttribute(Attribute.MAX_HEALTH).getBaseValue());
    }

    public static void definitionsOfDatapacks() {
        needsPack();
        same(7f, MusicInstrument.PONDER_GOAT_HORN.getDuration());
        same(256f, MusicInstrument.PONDER_GOAT_HORN.getRange());
        same("item.goat_horn.sound.0", MusicInstrument.PONDER_GOAT_HORN.getSound().getKey().getKey());
        same(185f, JukeboxSong.CAT.getLengthInSeconds());
        same("jukebox_song.minecraft.cat", JukeboxSong.CAT.getTranslationKey());
        same(1, Art.ALBAN.getBlockWidth());
        same("painting.minecraft.alban.title",
                ((TranslatableComponent) Art.ALBAN.title()).key());
        same(DamageScaling.WHEN_CAUSED_BY_LIVING_NON_PLAYER, DamageType.ARROW.getDamageScaling());
        same(0.1f, DamageType.ARROW.getExhaustion());
        same("cre", PatternType.CREEPER.getIdentifier());
        same("trim_material.minecraft.gold", TrimMaterial.GOLD.getTranslationKey());
        same(16, GameEvent.BLOCK_ACTIVATE.getRange());
    }

    public static void tagsAreResolved() {
        needsPack();
        Registry<ItemType> items = RegistryAccess.registryAccess().getRegistry(RegistryKey.ITEM);
        TagKey<ItemType> swords = TagKey.create(RegistryKey.ITEM, Key.key("swords"));
        holds(items.hasTag(swords) && items.getTag(swords).values().size() >= 6, "swords");
        holds(Tag.WOOL.isTagged(Material.RED_WOOL), "wool");
    }

    public static void soundsCanBeLookedUp() {
        same(Sound.BLOCK_STONE_BREAK, Registry.SOUNDS.get(NamespacedKey.minecraft("block.stone.break")));
        same(List.of(), Registry.SOUNDS.stream().filter(sound -> sound.getKey() == null).toList());
    }

    public static void entityTypesHaveNames() {
        needsPack();
        same("entity.minecraft.pig", EntityType.PIG.translationKey());
        holds(EntityType.PIG.hasDefaultAttributes(), "a pig has attributes");
    }
}
