package paper;

import java.util.List;
import org.bukkit.plugin.java.JavaPlugin;
import plain.PlainPlugin;

/** A plugin with a paper-plugin.yml. */
public final class PaperPlugin extends JavaPlugin {
    private final String origin;

    public PaperPlugin(String origin) {
        this.origin = origin;
    }

    @Override
    public void onEnable() {
        getLogger().info("CHECK origin=" + origin);
        getLogger().info("CHECK joined=" + PlainPlugin.shared());
        getLogger().info("CHECK loader=" + getClass().getClassLoader());
        registerCommand("basic", "A basic command", List.of("simple"),
                (source, arguments) -> source.getSender().sendRichMessage("<green>CHECK basic=" + List.of(arguments)));
        try {
            getCommand("anything");
        } catch (UnsupportedOperationException e) {
            getLogger().info("CHECK getCommand=rejected");
        }
    }
}
