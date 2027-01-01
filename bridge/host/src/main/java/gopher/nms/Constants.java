package gopher.nms;

import static gopher.nms.Official.call;
import static gopher.nms.Official.constant;
import static gopher.nms.Official.create;
import static gopher.nms.Official.type;

import gopher.live.LiveUnsafe;
import gopher.live.world.Effects;
import gopher.value.Values;
import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import java.util.Arrays;
import java.util.Collection;
import java.util.Map;
import java.util.Optional;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;
import java.util.stream.Collectors;
import net.kyori.adventure.key.Key;
import org.bukkit.Bukkit;
import org.bukkit.FeatureFlag;
import org.bukkit.Keyed;
import org.bukkit.Material;
import org.bukkit.NamespacedKey;
import org.bukkit.Particle;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.World;
import org.bukkit.advancement.Advancement;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Biome;
import org.bukkit.block.data.BlockData;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.entity.SpawnCategory;
import org.bukkit.inventory.EquipmentSlotGroup;
import org.bukkit.inventory.Recipe;
import org.bukkit.inventory.meta.ItemMeta;
import org.bukkit.loot.LootTable;
import org.bukkit.map.MapCursor;
import org.bukkit.potion.PotionEffect;
import org.bukkit.potion.PotionEffectType;
import org.bukkit.potion.PotionType;

/** Finds the official counterparts of the constants of the API, and the other way round. Both sides know the same keys. */
public final class Constants {
    private static final Map<Object, Material> BLOCK_MATERIAL = new ConcurrentHashMap<>();
    private static final Map<Biome, Object> BIOMES = new ConcurrentHashMap<>();
    private static final Map<SpawnCategory, String> CATEGORIES = Map.of(
            SpawnCategory.MONSTER, "MONSTER",
            SpawnCategory.ANIMAL, "CREATURE",
            SpawnCategory.AMBIENT, "AMBIENT",
            SpawnCategory.AXOLOTL, "AXOLOTLS",
            SpawnCategory.WATER_UNDERGROUND_CREATURE, "UNDERGROUND_WATER_CREATURE",
            SpawnCategory.WATER_ANIMAL, "WATER_CREATURE",
            SpawnCategory.WATER_AMBIENT, "WATER_AMBIENT",
            SpawnCategory.MISC, "MISC");

    private Constants() {}

    public static LootTable lootTable(Object name) {
        return Bukkit.getLootTable(Bridges.fromOfficialNamespacedKey(name));
    }

    private static Object holder(String registry, Key key) {
        return key == null ? null : registry(registry).map(entries ->
                ((Optional<?>) call(entries, "get", Bridges.toOfficial(key))).orElse(null)).orElse(null);
    }

    private static Optional<Object> registry(String name) {
        Object key = constant(type("core.registries.Registries"), name);
        return Optional.of(call(Internals.hollow().data().access, "lookupOrThrow", key));
    }

    public static Object registryOf(Object key) {
        return call(Internals.hollow().data().access, "lookupOrThrow", key);
    }

    /** The key of an entry that somebody holds by reference. */
    private static NamespacedKey keyOf(Object holder) {
        Object key = ((Optional<?>) call(holder, "unwrapKey")).orElseThrow();
        return Bridges.fromOfficialNamespacedKey(call(key, "identifier"));
    }

    public static Set<FeatureFlag> features(Object official) {
        Collection<?> names = (Collection<?>) call(constant(type("world.flag.FeatureFlags"), "REGISTRY"), "toNames", official);
        return names.stream().map(name -> FeatureFlag.ALL_FLAGS.value(Bridges.fromOfficialNamespacedKey(name)))
                .collect(Collectors.toUnmodifiableSet());
    }

    public static Object holderOf(Attribute attribute) {
        return holder("ATTRIBUTE", attribute.key());
    }

    /** Plugins ask for the biome of every place on a map. */
    public static Object holderOf(Biome biome) {
        return BIOMES.computeIfAbsent(biome, ignored -> holder("BIOME", biome.key()));
    }

    static DamageType damageType(Object holder) {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.DAMAGE_TYPE).get(keyOf(holder));
    }

    public static Object holderOf(Enchantment enchantment) {
        return holder("ENCHANTMENT", enchantment.key());
    }

    public static Object holderOf(PotionType potion) {
        return holder("POTION", potion.key());
    }

    public static Object holderOf(PotionEffectType effect) {
        return holder("MOB_EFFECT", effect.key());
    }

    public static Object holderOf(Sound sound) {
        return holder("SOUND_EVENT", Registry.SOUNDS.getKeyOrThrow(sound));
    }

    public static Object holderOf(MapCursor.Type mark) {
        return holder("MAP_DECORATION_TYPE", mark.key());
    }

    public static MapCursor.Type mark(Object holder) {
        return Registry.MAP_DECORATION_TYPE.get(keyOf(holder));
    }

    public static Attribute attribute(Object holder) {
        return Registry.ATTRIBUTE.get(keyOf(holder));
    }

    public static Enchantment enchantment(Object holder) {
        return Registry.ENCHANTMENT.get(keyOf(holder));
    }

    public static PotionType potion(Object holder) {
        return Registry.POTION.get(keyOf(holder));
    }

    public static PotionEffectType effectType(Object holder) {
        return Registry.MOB_EFFECT.get(keyOf(holder));
    }

    public static Object effectOf(PotionEffectType effect) {
        return call(holderOf(effect), "value");
    }

    public static PotionEffectType ofEffect(Object effect) {
        return Registry.MOB_EFFECT.get(keyIn("MOB_EFFECT", effect));
    }

    public static Object effect(PotionEffect effect) {
        return create(type("world.effect.MobEffectInstance"), holderOf(effect.getType()), effect.getDuration(),
                effect.getAmplifier(), effect.isAmbient(), effect.hasParticles(), effect.hasIcon());
    }

    public static PotionEffect effect(Object effect) {
        PotionEffectType kind = Registry.MOB_EFFECT.get(keyOf(call(effect, "getEffect")));
        return new PotionEffect(kind, (int) call(effect, "getDuration"), (int) call(effect, "getAmplifier"),
                (boolean) call(effect, "isAmbient"), (boolean) call(effect, "isVisible"), (boolean) call(effect, "showIcon"));
    }

    static Object builtIn(String registry, Keyed constant) {
        return call(constant(type("core.registries.BuiltInRegistries"), registry), "getValue", Bridges.toOfficial(constant.key()));
    }

    static NamespacedKey keyIn(String registry, Object value) {
        return Bridges.fromOfficialNamespacedKey(call(constant(type("core.registries.BuiltInRegistries"), registry), "getKey", value));
    }

    private static Material material(String registry, Object value) {
        return Material.matchMaterial(keyIn(registry, value).toString());
    }

    public static Object sound(Sound sound) {
        return call(holderOf(sound), "value");
    }

    /** Null for sounds that only a resource pack knows. */
    public static Sound ofSound(Object sound) {
        return Registry.SOUNDS.get(Bridges.fromOfficialNamespacedKey(call(sound, "location")));
    }

    public static Sound ofSoundHolder(Object holder) {
        return ofSound(call(holder, "value"));
    }

    public static EntityType ofEntityType(Object kind) {
        return Registry.ENTITY_TYPE.get(keyIn("ENTITY_TYPE", kind));
    }

    public static Object entityType(EntityType kind) {
        return builtIn("ENTITY_TYPE", kind);
    }

    /** With the data that this kind of particle needs, or null. */
    public static Object particle(Particle kind, Object data) {
        return Bridges.parse(constant(type("core.particles.ParticleTypes"), "CODEC"), Bridges.toTag(Effects.stored(kind, data)));
    }

    public static Particle ofParticle(Object kind) {
        return Registry.PARTICLE_TYPE.get(keyIn("PARTICLE_TYPE", kind));
    }

    public static Object holderOf(EntityType kind) {
        return holder("ENTITY_TYPE", kind.key());
    }

    public static SpawnCategory spawnCategory(Object category) {
        String name = ((Enum<?>) category).name();
        return CATEGORIES.entrySet().stream().filter(entry -> entry.getValue().equals(name)).map(Map.Entry::getKey).findFirst()
                .orElseThrow(() -> new IllegalArgumentException("the API has no category " + name));
    }

    public static Object mobCategory(SpawnCategory category) {
        return constant(type("world.entity.MobCategory"), CATEGORIES.get(category));
    }

    /** Only things of the category for all others do not appear by themselves. */
    public static boolean isLimited(SpawnCategory category) {
        return category != SpawnCategory.MISC;
    }

    public static Object item(Material material) {
        return builtIn("ITEM", material);
    }

    public static Object block(Material material) {
        return builtIn("BLOCK", material);
    }

    public static Material ofItem(Object item) {
        return material("ITEM", item);
    }

    /** Engines also use this map to tell Bukkit which material should stand for an added block. */
    static void blockMaterials() {
        Official.write(Official.field(Official.named("org.bukkit.craftbukkit.util.CraftMagicNumbers"), "BLOCK_MATERIAL"),
                null, BLOCK_MATERIAL);
    }

    public static Material ofBlock(Object block) {
        return BLOCK_MATERIAL.computeIfAbsent(block, value -> material("BLOCK", value));
    }

    public static Object state(Object data) {
        return Bridges.toOfficial((BlockData) data);
    }

    public static Object data(Object state) {
        return Bridges.fromOfficialState(state);
    }

    public static boolean setMeta(Object stack, ItemMeta meta) {
        return Bridges.mirror(stack).setItemMeta(meta);
    }

    public static Object slots(EquipmentSlotGroup group) {
        return Arrays.stream(type("world.entity.EquipmentSlotGroup").getEnumConstants())
                .filter(official -> call(official, "getSerializedName").equals(group.toString())).findFirst().orElseThrow();
    }

    public static EquipmentSlotGroup ofSlots(Object official) {
        return EquipmentSlotGroup.getByName((String) call(official, "getSerializedName"));
    }

    /** Null for those that a plugin has made for itself. */
    public static Biome biome(Object holder) {
        return RegistryAccess.registryAccess().getRegistry(RegistryKey.BIOME).get(keyOf(holder));
    }

    public static int nextEntity(Object self) {
        return LiveUnsafe.nextEntityId(self);
    }

    public static int nextEntity(Object self, World world) {
        return LiveUnsafe.nextEntityId(self, world);
    }

    public static int dataVersion(Object self) {
        return Values.current().dataVersion();
    }

    public static Recipe recipe(Object holder) {
        return Bukkit.getRecipe(keyOfRecipe(holder));
    }

    static NamespacedKey keyOfRecipe(Object holder) {
        return Bridges.fromOfficialNamespacedKey(call(call(holder, "id"), "identifier"));
    }

    public static Advancement advancement(Object holder) {
        return Bukkit.getAdvancement(Bridges.fromOfficialNamespacedKey(call(holder, "id")));
    }
}
