package gopher.live.terrain;

import java.util.Set;
import java.util.UUID;
import org.bukkit.Bukkit;
import org.bukkit.FeatureFlag;
import org.bukkit.NamespacedKey;
import org.bukkit.World.Environment;
import org.bukkit.WorldCreator;
import org.bukkit.generator.BiomeProvider;
import org.bukkit.generator.WorldInfo;

/** A world that is not there yet, for plugins that have a say in whether it may be. */
public record PlannedWorld(NamespacedKey getKey, String getName, UUID getUID, Environment getEnvironment, long getSeed) implements WorldInfo {
    private static final int LOWEST = -64;
    private static final int HIGHEST = 320;
    private static final int OTHERS = 256;

    PlannedWorld(WorldCreator creator) {
        this(creator.key(), creator.name(), UUID.randomUUID(), creator.environment(), creator.seed());
    }

    private boolean isDeep() {
        return getEnvironment == Environment.NORMAL;
    }

    @Override
    public int getMinHeight() {
        return isDeep() ? LOWEST : 0;
    }

    @Override
    public int getMaxHeight() {
        return isDeep() ? HIGHEST : OTHERS;
    }

    @Override
    public BiomeProvider vanillaBiomeProvider() {
        return Bukkit.getWorlds().getFirst().vanillaBiomeProvider();
    }

    @Override
    public Set<FeatureFlag> getFeatureFlags() {
        return Bukkit.getWorlds().getFirst().getFeatureFlags();
    }
}
