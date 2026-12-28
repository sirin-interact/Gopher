package gopher.value.meta;

import com.destroystokyo.paper.profile.PlayerProfile;
import gopher.relink.ApiNames;
import gopher.value.data.Elements;
import gopher.value.data.EnumForms;
import gopher.value.data.Forms;
import gopher.value.nbt.Compound;
import gopher.value.nbt.NbtException;
import gopher.value.nbt.NbtReader;
import gopher.value.profile.StoredProfiles;
import gopher.value.storage.ConfigForms;
import gopher.value.storage.OldComponents;
import gopher.value.storage.StackStorage;
import java.util.ArrayList;
import java.util.Base64;
import java.util.Collection;
import java.util.Comparator;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.Color;
import org.bukkit.DyeColor;
import org.bukkit.FireworkEffect;
import org.bukkit.Location;
import org.bukkit.attribute.AttributeModifier;
import org.bukkit.block.banner.Pattern;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.Axolotl;
import org.bukkit.inventory.ItemFlag;
import org.bukkit.inventory.ItemRarity;
import org.bukkit.inventory.ItemStack;
import org.bukkit.inventory.meta.BookMeta;
import org.bukkit.potion.PotionEffect;

/** The keys under which Paper has stored item meta since 1.13, and what they mean today. */
final class StoredKeys {
    static final String COMPONENTS = "components";
    static final String VERSION = "DataVersion";
    private static final String OLD_TAG = "internal";

    /** Whole tags first, so that the keys next to them win. */
    static final Comparator<String> ORDER = Comparator.comparing(key -> !key.equals(OLD_TAG));

    private static final int LARGEST_LEVEL = 255;

    private final HostMeta meta;
    private final Map<String, Object> all;

    StoredKeys(HostMeta meta, Map<String, Object> all) {
        this.meta = meta;
        this.all = all;
    }

    void read(String key, Object value) {
        switch (key) {
            case "display-name" -> meta.set("custom_name", OldComponents.text(value));
            case "item-name" -> meta.set("item_name", OldComponents.text(value));
            case "loc-name" -> meta.set("item_name", Compound.of("translate", value));
            case "lore" -> meta.set("lore", list(value).stream().map(OldComponents::text).toList());
            case "custom-model-data" -> meta.set("custom_model_data", value instanceof Number number
                    ? Compound.of("floats", List.of(number.floatValue())) : ConfigForms.fromConfig(value));
            case "enchants" -> meta.set("enchantments", levels(value));
            case "stored-enchants" -> meta.set("stored_enchantments", levels(value));
            case "attribute-modifiers" -> meta.set("attribute_modifiers", modifiers((Map<?, ?>) value));
            case "ItemFlags" -> list(value).forEach(flag -> hide(flag.toString()));
            case "Unbreakable" -> meta.setUnbreakable((Boolean) value);
            case "glider" -> meta.setGlider((Boolean) value);
            case "hide-tool-tip" -> meta.setHideTooltip((Boolean) value);
            case "fire-resistant" -> meta.setFireResistant((Boolean) value);
            case "damage-resistant" -> meta.set("damage_resistant", Compound.of("types", hashed((String) value)));
            case "enchantment-glint-override" -> meta.setEnchantmentGlintOverride((Boolean) value);
            case "enchantable" -> meta.setEnchantable(((Number) value).intValue());
            case "rarity" -> meta.setRarity(ItemRarity.valueOf((String) value));
            case "Damage", "max-damage", "max-stack-size", "repair-cost", "map-id", "tool-tip-style", "item-model",
                    "food", "tool", "equippable", "jukebox-playable", "use-cooldown", "use-remainder", "instrument",
                    "ominous-bottle-amplifier", "note_block_sound", "potion-duration-scale" ->
                    meta.set(component(key), ConfigForms.fromConfig(value));
            case "BlockStateTag" -> meta.set("block_state", ConfigForms.fromConfig(value));
            case "PublicBukkitValues" -> meta.set("custom_data",
                    meta.base("custom_data").with(key, ConfigForms.compound(value)));
            case "custom" -> meta.set("custom_data", mergedCustomData(tag((String) value)));
            case "canDestroy" -> meta.set("can_break", blocks(value));
            case "canPlaceOn" -> meta.set("can_place_on", blocks(value));
            case OLD_TAG -> readTag(tag((String) value));
            case "unhandled" -> setAll(OldComponents.upgrade(tag((String) value)));
            case COMPONENTS -> setAll(all.get(VERSION) instanceof Number version
                    ? OldComponents.upgrade(StackStorage.componentsOf(value), version.intValue())
                    : OldComponents.upgrade(StackStorage.componentsOf(value)));
            default -> readSpecial(key, value);
        }
    }

    private static String component(String key) {
        String name = key.toLowerCase(Locale.ROOT).replace('-', '_');
        return name.equals("tool_tip_style") ? "tooltip_style" : name;
    }

    private void readSpecial(String key, Object value) {
        switch (key) {
            case "skull-owner" -> {
                if (value instanceof PlayerProfile profile) {
                    meta.set("profile", StoredProfiles.stored(profile));
                } else if (!meta.has("profile")) {
                    meta.set("profile", Compound.of("name", value));
                }
            }
            case "color" -> meta.set("dyed_color", ((Color) value).asRGB());
            case "display-map-color" -> PlaceMetas.Map.setColor(meta, (Color) value);
            case "trim" -> meta.set("trim", ConfigForms.fromConfig(value));
            case "scaling" -> meta.set("map_post_processing", (Boolean) value ? "scale" : null);
            case "potion-type" -> {
                if (!((String) value).endsWith("empty")) {
                    meta.setField("potion_contents", "potion", ((String) value).toLowerCase(Locale.ROOT));
                }
            }
            case "custom-color" -> meta.setField("potion_contents", "custom_color", Forms.stored((Color) value));
            case "custom-name" -> meta.setField("potion_contents", "custom_name", value);
            case "custom-effects" -> meta.setField("potion_contents", "custom_effects",
                    list(value).stream().map(effect -> (Object) Forms.stored((PotionEffect) effect)).toList());
            case "effects" -> meta.set("suspicious_stew_effects", list(value).stream().map(StoredKeys::stew).toList());
            case "firework-effects" -> meta.setField("fireworks", "explosions",
                    list(value).stream().map(effect -> (Object) Forms.stored((FireworkEffect) effect)).toList());
            case "power" -> meta.setField("fireworks", "flight_duration", value);
            case "firework-effect" -> meta.set("firework_explosion", Forms.stored((FireworkEffect) value));
            case "patterns" -> meta.set("banner_patterns",
                    list(value).stream().map(pattern -> Forms.toStored((Pattern) pattern)).toList());
            case "base-color" -> meta.set("base_color", EnumForms.stored(DyeColor.valueOf((String) value)));
            case "charged-projectiles" -> meta.set("charged_projectiles", stacks(value));
            case "items" -> meta.set("bundle_contents", stacks(value));
            case "Recipes" -> meta.set("recipes", list(value));
            case "axolotl-variant" -> meta.set("axolotl/variant",
                    EnumForms.stored(Axolotl.Variant.values()[((Number) value).intValue()]));
            case "fish-variant" -> setAll(OldComponents.fish(((Number) value).intValue()));
            case "invisible" -> CreatureMetas.ArmorStand.setInvisible(meta, (Boolean) value);
            case "no-base-plate" -> CreatureMetas.ArmorStand.setNoBasePlate(meta, (Boolean) value);
            case "show-arms" -> CreatureMetas.ArmorStand.setShowArms(meta, (Boolean) value);
            case "small" -> CreatureMetas.ArmorStand.setSmall(meta, (Boolean) value);
            case "marker" -> CreatureMetas.ArmorStand.setMarker(meta, (Boolean) value);
            case "entity-tag", "entity_snapshot" -> meta.set("entity_data", tag((String) value));
            case "LodestonePosTracked" -> meta.setField("lodestone_tracker", "tracked", ConfigForms.fromConfig(value));
            case "LodestonePosWorld" -> lodestone((String) value);
            case "title", "author", "generation", "pages", "resolved" -> book(key, value);
            default -> { }
        }
    }

    private static List<?> list(Object value) {
        return value instanceof Collection<?> elements ? List.copyOf(elements) : List.of(value);
    }

    private static String hashed(String tag) {
        return tag.startsWith("#") ? tag : "#" + tag;
    }

    /** Levels by name, which can be the name of the constant or one from before 1.20.5. */
    private static Object levels(Object value) {
        Compound.Builder levels = Compound.builder();
        ((Map<?, ?>) value).forEach((name, level) -> {
            String enchantment = enchantment(name.toString());
            if (((Number) level).intValue() > 0 && Elements.find(Enchantment.class, enchantment) != null) {
                levels.put(enchantment, Math.min(((Number) level).intValue(), LARGEST_LEVEL));
            }
        });
        return levels.build();
    }

    private static String enchantment(String name) {
        if (name.indexOf(':') >= 0) {
            return name;
        }
        return "minecraft:" + ApiNames.presentName(name.toUpperCase(Locale.ROOT),
                Enchantment.class.getName().replace('.', '/')).toLowerCase(Locale.ROOT);
    }

    private static Object modifiers(Map<?, ?> byAttribute) {
        List<Object> modifiers = new ArrayList<>();
        byAttribute.forEach((name, list) -> {
            String attribute = OldComponents.attribute(name.toString());
            for (Object modifier : list(list)) {
                modifiers.add(Modifiers.stored(attribute, (AttributeModifier) modifier));
            }
        });
        return modifiers;
    }

    private void hide(String name) {
        String present = name.equals("HIDE_POTION_EFFECTS") || name.equals("HIDE_ITEM_SPECIFICS")
                ? "HIDE_ADDITIONAL_TOOLTIP" : name;
        for (ItemFlag flag : ItemFlag.values()) {
            if (flag.name().equals(present)) {
                meta.addItemFlags(flag);
            }
        }
    }

    private Compound mergedCustomData(Compound data) {
        return Compound.builder().putAll(data).putAll(meta.base("custom_data")).build();
    }

    private static Object blocks(Object names) {
        List<Object> predicates = new ArrayList<>();
        list(names).forEach(name -> predicates.add(Compound.of("blocks", name)));
        return predicates;
    }

    /** NBT that was packed and written as Base64, or as text. */
    private static Compound tag(String value) {
        if (value.startsWith("{")) {
            return ConfigForms.compound(value);
        }
        try {
            return NbtReader.file(StackStorage.decompress(Base64.getDecoder().decode(value)));
        } catch (NbtException e) {
            throw e;
        } catch (IllegalArgumentException e) {
            throw new NbtException("not a packed tag");
        }
    }

    private void readTag(Compound tag) {
        setAll(OldComponents.upgrade(StackStorage.fromOldTag(tag, meta.kind().name()), OldComponents.FIRST));
    }

    private void setAll(Compound components) {
        components.forEach((name, value) -> {
            if (name.startsWith("minecraft:")) {
                meta.set(name.substring("minecraft:".length()), value);
            }
        });
    }

    private static Object stew(Object effect) {
        return effect instanceof PotionEffect potion
                ? Compound.builder().put("id", potion.getType().getKey().toString())
                        .put("duration", potion.getDuration()).build()
                : ConfigForms.fromConfig(effect);
    }

    private static Object stacks(Object value) {
        List<Object> templates = new ArrayList<>();
        for (Object element : list(value)) {
            if (element instanceof ItemStack stack && !stack.isEmpty()) {
                templates.add(Forms.toStored(stack));
            }
        }
        return templates;
    }

    private void lodestone(String world) {
        Location location = new Location(Bukkit.getWorld(world),
                coordinate("LodestonePosX"), coordinate("LodestonePosY"), coordinate("LodestonePosZ"));
        if (location.getWorld() != null) {
            PlaceMetas.Compass.setLodestone(meta, location);
        }
    }

    private int coordinate(String key) {
        return all.get(key) instanceof Number number ? number.intValue() : 0;
    }

    private void book(String key, Object value) {
        switch (key) {
            case "title" -> BookMetas.Traits.setTitle(meta, (String) value);
            case "author" -> BookMetas.Traits.setAuthor(meta, (String) value);
            case "generation" -> BookMetas.Traits.setGeneration(meta,
                    BookMeta.Generation.values()[((Number) value).intValue()]);
            case "resolved" -> { }
            default -> {
                boolean written = meta.kind().name().equals(BookMetas.WRITTEN_BOOK);
                BookMetas.write(meta, list(value).stream()
                        .map(page -> written ? OldComponents.text(page) : (Object) page).toList());
            }
        }
    }
}
