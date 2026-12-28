package gopher.value.meta;

import gopher.value.Values;
import gopher.value.item.ItemKind;
import gopher.value.nbt.Compound;
import gopher.value.nbt.Snbt;
import gopher.value.persistent.DataContainer;
import gopher.value.text.Texts;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import net.kyori.adventure.text.serializer.gson.GsonComponentSerializer;
import org.bukkit.configuration.serialization.ConfigurationSerializable;
import org.bukkit.configuration.serialization.ConfigurationSerialization;
import org.bukkit.configuration.serialization.SerializableAs;

/** Item meta in configuration files. */
public final class MetaStorage {
    private static final String ALIAS = "ItemMeta";
    private static final String TYPE = "meta-type";
    private static final String GENERAL = "UNSPECIFIC";
    private static final String BOOK = "BOOK";
    private static final String WRITTEN_BOOK = "BOOK_SIGNED";

    /** The names that files use for the kinds of meta. */
    private static final Map<String, String> TYPES = Map.ofEntries(
            Map.entry("SkullMeta", "SKULL"), Map.entry("LeatherArmorMeta", "LEATHER_ARMOR"),
            Map.entry("ColorableArmorMeta", "COLORABLE_ARMOR"), Map.entry("ArmorMeta", "ARMOR"),
            Map.entry("MapMeta", "MAP"), Map.entry("PotionMeta", "POTION"), Map.entry("SpawnEggMeta", "SPAWN_EGG"),
            Map.entry("EnchantmentStorageMeta", "ENCHANTED"), Map.entry("FireworkMeta", "FIREWORK"),
            Map.entry("FireworkEffectMeta", "FIREWORK_EFFECT"), Map.entry("BookMeta", BOOK),
            Map.entry("KnowledgeBookMeta", "KNOWLEDGE_BOOK"),
            Map.entry("BannerMeta", "BANNER"), Map.entry("ShieldMeta", "SHIELD"),
            Map.entry("BlockStateMeta", "TILE_ENTITY"), Map.entry("TropicalFishBucketMeta", "TROPICAL_FISH_BUCKET"),
            Map.entry("CrossbowMeta", "CROSSBOW"), Map.entry("SuspiciousStewMeta", "SUSPICIOUS_STEW"),
            Map.entry("CompassMeta", "COMPASS"), Map.entry("BundleMeta", "BUNDLE"),
            Map.entry("AxolotlBucketMeta", "AXOLOTL_BUCKET"), Map.entry("MusicInstrumentMeta", "MUSIC_INSTRUMENT"),
            Map.entry("OminousBottleMeta", "OMINOUS_BOTTLE"), Map.entry("ArmorStandMeta", "ARMOR_STAND"));

    private MetaStorage() {}

    static void registerSerialization() {
        ConfigurationSerialization.registerClass(Stored.class, ALIAS);
    }

    static String typeOf(HostMeta meta) {
        if (meta.kind().name().equals(BookMetas.WRITTEN_BOOK)) {
            return WRITTEN_BOOK;
        }
        return TYPES.getOrDefault(meta.kind().metaType().getSimpleName(), GENERAL);
    }

    /** Names and enchantments stay readable, everything else is listed as components. */
    static Map<String, Object> toMap(HostMeta meta) {
        Map<String, Object> map = new LinkedHashMap<>();
        Compound rest = meta.patch();
        map.put(TYPE, typeOf(meta));
        if (rest.get("minecraft:custom_name") instanceof Object name) {
            map.put("display-name", json(name));
        }
        if (rest.has("minecraft:lore")) {
            map.put("lore", rest.list("minecraft:lore").stream().map(MetaStorage::json).toList());
        }
        if (rest.compound("minecraft:enchantments") instanceof Compound levels) {
            map.put("enchants", new LinkedHashMap<>(levels.entries()));
        }
        Compound pluginData = Metas.pluginData(rest);
        if (!pluginData.isEmpty()) {
            map.put(DataContainer.STORED, Snbt.print(pluginData));
        }
        rest = Metas.withPluginData(rest, Compound.EMPTY)
                .without("minecraft:custom_name").without("minecraft:lore").without("minecraft:enchantments");
        if (!rest.isEmpty()) {
            Map<String, Object> components = new LinkedHashMap<>();
            rest.forEach((name, value) -> components.put(name, Snbt.print(value)));
            map.put(StoredKeys.COMPONENTS, components);
            map.put(StoredKeys.VERSION, Values.current().dataVersion());
        }
        return map;
    }

    private static String json(Object text) {
        return GsonComponentSerializer.gson().serialize(Texts.fromNbt(text));
    }

    /** Any item with this kind of meta will do, because a stack takes over only what fits. */
    private static ItemKind kindFor(Object type) {
        if (WRITTEN_BOOK.equals(type)) {
            return Values.current().items().byName(BookMetas.WRITTEN_BOOK);
        }
        for (Map.Entry<String, String> entry : TYPES.entrySet()) {
            if (entry.getValue().equals(type)) {
                return Values.current().items().withMeta(entry.getKey());
            }
        }
        return Values.current().items().withMeta("ItemMeta");
    }

    /** Reads what this class or any version of Paper wrote. */
    @SerializableAs(ALIAS)
    public abstract static class Stored implements ConfigurationSerializable {
        public static ConfigurationSerializable deserialize(Map<String, Object> map) {
            HostMeta meta = Metas.of(kindFor(map.get(TYPE)), Compound.EMPTY).forAnyItem();
            StoredKeys keys = new StoredKeys(meta, map);
            List.copyOf(map.keySet()).stream().sorted(StoredKeys.ORDER).forEach(key -> {
                try {
                    keys.read(key, map.get(key));
                } catch (RuntimeException e) {
                    Values.current().host().logger().warning(
                            "A stored item loses its property " + key + ": " + e.getMessage());
                }
            });
            return meta;
        }
    }
}
