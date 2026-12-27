package paper;

import com.mojang.brigadier.arguments.StringArgumentType;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import java.util.List;
import java.util.concurrent.CompletableFuture;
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
        getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS, event ->
                event.registrar().register(Commands.literal("undecided")
                        .then(Commands.argument("what", StringArgumentType.word())
                                .suggests((context, builder) -> new CompletableFuture<>())
                                .executes(context -> 1))
                        .build()));
        try {
            getCommand("anything");
        } catch (UnsupportedOperationException e) {
            getLogger().info("CHECK getCommand=rejected");
        }
    }
}
