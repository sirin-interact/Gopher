package gopher.live;

import gopher.boot.FeatureFlags;
import gopher.gen.PackInfo;
import gopher.plugin.DatapackShelf;
import gopher.value.text.Texts;
import io.papermc.paper.datapack.Datapack;
import io.papermc.paper.datapack.DatapackSource;
import java.util.Set;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.format.NamedTextColor;
import org.bukkit.FeatureFlag;

/** A datapack as it was when somebody asked for it. */
public record HostDatapack(PackInfo info) implements Datapack {
    @Override
    public String getName() {
        return info.name();
    }

    @Override
    public Component getTitle() {
        return DatapackShelf.title(info.name());
    }

    @Override
    public Component getDescription() {
        return Texts.fromBytes(info.about());
    }

    @Override
    public boolean isRequired() {
        return info.own();
    }

    @Override
    public Compatibility getCompatibility() {
        return Compatibility.COMPATIBLE;
    }

    @Override
    public Set<FeatureFlag> getRequiredFeatures() {
        return FeatureFlags.named(info.features());
    }

    @Override
    public DatapackSource getSource() {
        return DatapackShelf.source(info.source());
    }

    @Override
    public boolean isEnabled() {
        return info.enabled();
    }

    @Override
    public void setEnabled(boolean enabled) {
        Live.core().dataEnable(info.name(), enabled);
    }

    @Override
    public Component computeDisplayName() {
        return Component.text("[" + info.name() + "]", info.enabled() ? NamedTextColor.GREEN : NamedTextColor.RED).hoverEvent(getDescription());
    }

    @Override
    public boolean equals(Object other) {
        return other instanceof HostDatapack pack && pack.info.name().equals(info.name());
    }

    @Override
    public int hashCode() {
        return info.name().hashCode();
    }
}
