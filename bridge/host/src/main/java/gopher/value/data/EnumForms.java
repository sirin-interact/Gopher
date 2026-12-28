package gopher.value.data;

import com.google.common.collect.BiMap;
import com.google.common.collect.HashBiMap;
import gopher.value.nbt.NbtException;
import java.util.Locale;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/** Enum constants of the API and what the game calls them. */
public final class EnumForms {
    /** Everything else has the name of its constant in lower case. */
    private static final Map<String, Map<String, String>> EXCEPTIONS = Map.of(
            "org.bukkit.inventory.EquipmentSlot", Map.of("HAND", "mainhand", "OFF_HAND", "offhand"),
            "org.bukkit.attribute.AttributeModifier$Operation", Map.of("ADD_NUMBER", "add_value",
                    "ADD_SCALAR", "add_multiplied_base", "MULTIPLY_SCALAR_1", "add_multiplied_total"),
            "org.bukkit.FireworkEffect$Type", Map.of("BALL", "small_ball", "BALL_LARGE", "large_ball"),
            "org.bukkit.entity.Rabbit$Type", Map.of("BLACK_AND_WHITE", "white_splotched",
                    "SALT_AND_PEPPER", "salt", "THE_KILLER_BUNNY", "evil"),
            "org.bukkit.Instrument", Map.of("PIANO", "harp", "BASS_DRUM", "basedrum", "SNARE_DRUM", "snare",
                    "STICKS", "hat", "BASS_GUITAR", "bass"),
            "org.bukkit.entity.Parrot$Variant", Map.of("RED", "red_blue", "CYAN", "yellow_blue"),
            "org.bukkit.profile.PlayerTextures$SkinModel", Map.of("CLASSIC", "wide"));
    private static final Map<Class<?>, BiMap<Enum<?>, String>> KNOWN = new ConcurrentHashMap<>();

    private EnumForms() {}

    private static BiMap<Enum<?>, String> names(Class<?> type) {
        return KNOWN.computeIfAbsent(type, ignored -> {
            Map<String, String> exceptions = EXCEPTIONS.getOrDefault(type.getName(), Map.of());
            BiMap<Enum<?>, String> names = HashBiMap.create();
            for (Object constant : type.getEnumConstants()) {
                Enum<?> value = (Enum<?>) constant;
                names.put(value, exceptions.getOrDefault(value.name(), value.name().toLowerCase(Locale.ROOT)));
            }
            return names;
        });
    }

    public static String stored(Enum<?> constant) {
        return names(constant.getDeclaringClass()).get(constant);
    }

    public static <E> E find(Class<E> type, Object stored) {
        Enum<?> constant = stored instanceof String name ? names(type).inverse().get(name) : null;
        if (constant == null) {
            throw new NbtException("there is no " + type.getSimpleName() + " " + stored);
        }
        return type.cast(constant);
    }
}
