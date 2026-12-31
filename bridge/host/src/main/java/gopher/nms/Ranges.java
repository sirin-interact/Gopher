package gopher.nms;

import static gopher.nms.Official.create;
import static gopher.nms.Official.get;
import static gopher.nms.Official.named;
import static gopher.nms.Official.set;

import gopher.relink.RemovedMembers;
import java.util.Map;
import org.bukkit.Bukkit;
import org.bukkit.World;
import org.bukkit.configuration.file.YamlConfiguration;
import org.bukkit.entity.Display;
import org.bukkit.entity.Enemy;
import org.bukkit.entity.Entity;
import org.bukkit.entity.ExperienceOrb;
import org.bukkit.entity.Hanging;
import org.bukkit.entity.Item;
import org.bukkit.entity.Mob;
import org.bukkit.entity.Player;

/** How far players see, which plugins read out of the settings that Spigot has for a world. */
public final class Ranges {
    private static final String SETTINGS = "world-settings.default.entity-tracking-range.";
    /** The fields, the settings and what they are when nobody has changed them. */
    private static final Map<String, Map.Entry<String, Integer>> TRACKING = Map.of(
            "playerTrackingRange", Map.entry("players", 128), "animalTrackingRange", Map.entry("animals", 96),
            "monsterTrackingRange", Map.entry("monsters", 96), "miscTrackingRange", Map.entry("misc", 96),
            "displayTrackingRange", Map.entry("display", 128), "otherTrackingRange", Map.entry("other", 64));

    private Ranges() {}

    static Object of(World world) {
        Object settings = create(named("org.spigotmc.SpigotWorldConfig"));
        YamlConfiguration file = RemovedMembers.spigotConfig(Bukkit.spigot());
        TRACKING.forEach((field, setting) -> set(settings, field, file.getInt(SETTINGS + setting.getKey(), setting.getValue())));
        set(settings, "mobSpawnRange", (byte) file.getInt("world-settings.default.mob-spawn-range", 8));
        set(settings, "itemDespawnRate", file.getInt("world-settings.default.item-despawn-rate", 6000));
        set(settings, "viewDistance", world.getViewDistance());
        set(settings, "simulationDistance", world.getSimulationDistance());
        return settings;
    }

    /** From how many blocks away players see it. Zero means never. */
    public static int tracking(Object official, int usual) {
        if (usual == 0) {
            return 0;
        }
        String field = switch ((Entity) Official.call(official, "getBukkitEntity")) {
            case Player player -> "playerTrackingRange";
            case Enemy monster -> "monsterTrackingRange";
            case Display display -> "displayTrackingRange";
            case Item item -> "miscTrackingRange";
            case ExperienceOrb orb -> "miscTrackingRange";
            case Hanging picture -> "miscTrackingRange";
            case Mob other -> "animalTrackingRange";
            default -> "otherTrackingRange";
        };
        return (int) get(get(Official.call(official, "level"), "spigotConfig"), field);
    }
}
