package gopher.boot;

import io.papermc.paper.world.flag.FeatureDependant;
import java.util.Collection;
import java.util.Set;
import java.util.stream.Collectors;
import org.bukkit.FeatureFlag;

/** Which experiments something belongs to. All that plugins ask about belongs to the usual game. */
public class FeatureFlags {
    /** What is always switched on. */
    public static final Set<FeatureFlag> USUAL = Set.of(FeatureFlag.VANILLA);
    static final String SERVICE = "io.papermc.paper.world.flag.FeatureFlagProvider";

    /** The flags with these names, without those that the API does not know. */
    public static Set<FeatureFlag> named(Collection<?> names) {
        return FeatureFlag.ALL_FLAGS.values().stream()
                .filter(flag -> names.contains(flag.getKey().toString())).collect(Collectors.toUnmodifiableSet());
    }

    /** Those of a world, which has the usual ones at least. */
    public static Set<FeatureFlag> ofWorld(Collection<?> names) {
        Set<FeatureFlag> flags = named(names);
        return flags.isEmpty() ? USUAL : flags;
    }

    public Set<FeatureFlag> requiredFeatures(FeatureDependant thing) {
        return USUAL;
    }
}
