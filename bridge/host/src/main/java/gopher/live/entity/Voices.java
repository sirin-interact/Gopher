package gopher.live.entity;

import org.bukkit.NamespacedKey;
import org.bukkit.Registry;
import org.bukkit.Sound;
import org.bukkit.entity.EntityType;

/** The sounds of beings. The game names them after their type. */
final class Voices {
    private Voices() {}

    /** Null when the type is silent there. */
    static Sound of(EntityType type, String occasion) {
        return Registry.SOUND_EVENT.get(NamespacedKey.minecraft("entity." + type.getKey().getKey() + "." + occasion));
    }
}
