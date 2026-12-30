package gopher.value.meta;

import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.bukkit.inventory.meta.BlockStateMeta;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.inventory.meta.SkullMeta;

/** What the special kinds of meta add: their methods and the components that belong to them alone. */
final class MetaKinds {
    private record Kind(Class<?> traits, List<String> components) {}

    private static final Map<String, Kind> KINDS = Map.ofEntries(
            kind("ArmorMeta", DecorationMetas.Armor.class, "trim"),
            kind("LeatherArmorMeta", DecorationMetas.Leather.class, "dyed_color"),
            kind("BannerMeta", DecorationMetas.Banner.class, "banner_patterns"),
            kind("ShieldMeta", DecorationMetas.Shield.class, "base_color"),
            kind("FireworkMeta", DecorationMetas.Firework.class, "fireworks"),
            kind("FireworkEffectMeta", DecorationMetas.Charge.class, "firework_explosion"),
            kind("WritableBookMeta", BookMetas.Traits.class, "writable_book_content"),
            kind("BookMeta", BookMetas.Traits.class, "written_book_content"),
            kind("PotionMeta", PotionMetas.Potion.class, "potion_contents", "potion_duration_scale"),
            kind("SuspiciousStewMeta", PotionMetas.Stew.class, "suspicious_stew_effects"),
            kind("OminousBottleMeta", PotionMetas.OminousBottle.class, "ominous_bottle_amplifier"),
            kind("BundleMeta", ContentMetas.Bundle.class, "bundle_contents"),
            kind("CrossbowMeta", ContentMetas.Crossbow.class, "charged_projectiles"),
            kind("KnowledgeBookMeta", ContentMetas.KnowledgeBook.class, "recipes"),
            kind("EnchantmentStorageMeta", ContentMetas.EnchantedBook.class, "stored_enchantments"),
            kind("BlockStateMeta", ContentMetas.BlockStates.class, "block_entity_data", "container", "bees",
                    "container_loot", "lock", "pot_decorations", "sign_text_front", "sign_text_back", "waxed"),
            kind("MusicInstrumentMeta", ContentMetas.Instrument.class, "instrument"),
            kind("SkullMeta", SkullTraits.class, "profile", "note_block_sound"),
            kind("MapMeta", PlaceMetas.Map.class, "map_id", "map_decorations", "map_color", "map_post_processing"),
            kind("CompassMeta", PlaceMetas.Compass.class, "lodestone_tracker"),
            kind("AxolotlBucketMeta", CreatureMetas.Axolotl.class, "axolotl/variant", "bucket_entity_data"),
            kind("TropicalFishBucketMeta", CreatureMetas.TropicalFish.class, "tropical_fish/pattern",
                    "tropical_fish/base_color", "tropical_fish/pattern_color", "bucket_entity_data"),
            kind("SpawnEggMeta", CreatureMetas.SpawnEgg.class, "entity_data"),
            kind("ArmorStandMeta", CreatureMetas.ArmorStand.class, "entity_data"));

    /** What plugins from before a kind of its own existed still cast the meta to. */
    private static final Map<String, Class<? extends ItemMeta>> FORMER = Map.of("ShieldMeta", BlockStateMeta.class);

    private MetaKinds() {}

    private static Map.Entry<String, Kind> kind(String name, Class<?> traits, String... components) {
        List<String> names = new ArrayList<>();
        for (String component : components) {
            names.add("minecraft:" + component);
        }
        return Map.entry(name, new Kind(traits, names));
    }

    /** The kind itself comes before those it extends. */
    private static List<Kind> kindsOf(Class<?> type) {
        List<Kind> kinds = new ArrayList<>();
        if (KINDS.get(type.getSimpleName()) instanceof Kind own) {
            kinds.add(own);
        }
        for (Class<?> parent : type.getInterfaces()) {
            if (ItemMeta.class.isAssignableFrom(parent)) {
                kinds.addAll(kindsOf(parent));
            }
        }
        return kinds;
    }

    static String[] traitsOf(Class<? extends ItemMeta> type) {
        return interfacesOf(type).stream().flatMap(kind -> kindsOf(kind).stream())
                .map(kind -> kind.traits.getName()).toArray(String[]::new);
    }

    static List<Class<? extends ItemMeta>> interfacesOf(Class<? extends ItemMeta> type) {
        return FORMER.get(type.getSimpleName()) instanceof Class<? extends ItemMeta> former
                ? List.of(type, former) : List.of(type);
    }

    /** Builders of heads fail when this one is missing, although they set the profile through the API. */
    static String[] fieldsOf(Class<? extends ItemMeta> type) {
        return type == SkullMeta.class ? new String[] {"profile"} : new String[0];
    }

    static List<String> componentsOf(String kind) {
        return KINDS.get(kind).components;
    }

    static List<String> foreignTo(Class<? extends ItemMeta> wanted, Class<? extends ItemMeta> given) {
        List<String> components = new ArrayList<>();
        kindsOf(given).forEach(kind -> components.addAll(kind.components));
        kindsOf(wanted).forEach(kind -> components.removeAll(kind.components));
        return components;
    }
}
