package gopher.boot;

import com.destroystokyo.paper.util.VersionFetcher;
import net.kyori.adventure.text.Component;

/** Where newer versions are. The core looks for them. */
final class Releases implements VersionFetcher {
    @Override
    public long getCacheTime() {
        return Long.MAX_VALUE;
    }

    @Override
    public Component getVersionMessage() {
        return Component.text("Newer versions are at https://github.com/sirin-interact/Gopher/releases");
    }
}
