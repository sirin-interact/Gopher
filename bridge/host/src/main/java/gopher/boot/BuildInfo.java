package gopher.boot;

import io.papermc.paper.ServerBuildInfo;
import java.time.Instant;
import java.util.Optional;
import java.util.OptionalInt;
import net.kyori.adventure.key.Key;

/** Tells plugins which server this is. Paper compatibility is claimed, the brand is ours. */
public abstract class BuildInfo implements ServerBuildInfo {
    static final String NAME = "Gopher";
    private static final Key BRAND = Key.key("gopher", "gopher");

    private static ApiVersion version() {
        return HostContext.current().version();
    }

    @Override
    public Key brandId() {
        return BRAND;
    }

    @Override
    public boolean isBrandCompatible(Key brand) {
        return brand.equals(BRAND) || brand.equals(BRAND_PAPER_ID);
    }

    @Override
    public String brandName() {
        return NAME;
    }

    @Override
    public String minecraftVersionId() {
        return version().minecraft();
    }

    @Override
    public String minecraftVersionName() {
        return version().minecraft();
    }

    @Override
    public OptionalInt buildNumber() {
        return version().build();
    }

    @Override
    public Instant buildTime() {
        return Instant.EPOCH;
    }

    @Override
    public Optional<String> gitBranch() {
        return Optional.empty();
    }

    @Override
    public Optional<String> gitCommit() {
        return Optional.empty();
    }

    @Override
    public String asString(StringRepresentation representation) {
        String shortForm = minecraftVersionId() + "-" + buildNumber().orElse(0);
        return representation == StringRepresentation.VERSION_FULL
                ? shortForm + " (MC: " + minecraftVersionId() + ")"
                : shortForm;
    }
}
