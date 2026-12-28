package gopher.boot;

import io.papermc.paper.world.flag.FeatureDependant;
import java.util.Set;
import org.bukkit.FeatureFlag;

/** Which experiments something belongs to. The core has none, so everything it knows belongs to the usual game. */
public class FeatureFlags {
    /** What is switched on in every world. */
    public static final Set<FeatureFlag> USUAL = Set.of(FeatureFlag.VANILLA);
    static final String SERVICE = "io.papermc.paper.world.flag.FeatureFlagProvider";

    public Set<FeatureFlag> requiredFeatures(FeatureDependant thing) {
        return USUAL;
    }
}
