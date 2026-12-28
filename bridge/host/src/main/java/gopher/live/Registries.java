package gopher.live;

import io.papermc.paper.registry.RegistryAccess;
import io.papermc.paper.registry.RegistryKey;
import org.bukkit.GameEvent;
import org.bukkit.Particle;
import org.bukkit.Registry;
import org.bukkit.attribute.Attribute;
import org.bukkit.block.Biome;
import org.bukkit.damage.DamageType;
import org.bukkit.enchantments.Enchantment;
import org.bukkit.entity.EntityType;
import org.bukkit.inventory.MenuType;
import org.bukkit.potion.PotionEffectType;

/** The registries whose numbers cross the bridge. */
public final class Registries {
    public static final Ids<EntityType> ENTITIES = new Ids<>("entity_type", Registry.ENTITY_TYPE);
    public static final Ids<Particle> PARTICLES = new Ids<>("particle_type", Registry.PARTICLE_TYPE);
    public static final Ids<PotionEffectType> EFFECTS = new Ids<>("mob_effect", registry(RegistryKey.MOB_EFFECT));
    public static final Ids<Enchantment> ENCHANTMENTS = new Ids<>("enchantment", registry(RegistryKey.ENCHANTMENT));
    public static final Ids<Attribute> ATTRIBUTES = new Ids<>("attribute", registry(RegistryKey.ATTRIBUTE));
    public static final Ids<Biome> BIOMES = new Ids<>("worldgen/biome", registry(RegistryKey.BIOME));
    public static final Ids<DamageType> DAMAGE = new Ids<>("damage_type", registry(RegistryKey.DAMAGE_TYPE));
    public static final Ids<MenuType> MENUS = new Ids<>("menu", registry(RegistryKey.MENU));
    public static final Ids<GameEvent> GAME_EVENTS = new Ids<>("game_event", registry(RegistryKey.GAME_EVENT));

    private Registries() {}

    /** Calling this fills the constants above. */
    static void initialise() {}

    private static <T extends org.bukkit.Keyed> Registry<T> registry(RegistryKey<T> key) {
        return RegistryAccess.registryAccess().getRegistry(key);
    }
}
