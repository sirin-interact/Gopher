package paper;

import com.mojang.brigadier.Command;
import com.mojang.brigadier.arguments.IntegerArgumentType;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.command.brigadier.argument.ArgumentTypes;
import io.papermc.paper.command.brigadier.argument.resolvers.BlockPositionResolver;
import io.papermc.paper.plugin.bootstrap.BootstrapContext;
import io.papermc.paper.plugin.bootstrap.PluginBootstrap;
import io.papermc.paper.plugin.bootstrap.PluginProviderContext;
import io.papermc.paper.plugin.lifecycle.event.types.LifecycleEvents;
import java.util.List;
import net.kyori.adventure.text.Component;
import org.bukkit.GameMode;
import org.bukkit.plugin.java.JavaPlugin;

public final class Bootstrap implements PluginBootstrap {
    @Override
    public void bootstrap(BootstrapContext context) {
        context.getLogger().info(Component.text("CHECK bootstrap=" + context.getConfiguration().getName()));
        context.getLifecycleManager().registerEventHandler(LifecycleEvents.COMMANDS.newHandler(event ->
                event.registrar().register(Commands.literal("tree")
                        .then(Commands.argument("mode", ArgumentTypes.gameMode())
                                .then(Commands.argument("at", ArgumentTypes.blockPosition())
                                        .then(Commands.argument("count", IntegerArgumentType.integer(1, 5))
                                                .executes(command -> {
                                                    command.getSource().getSender().sendMessage("CHECK arguments="
                                                            + command.getArgument("mode", GameMode.class) + " "
                                                            + command.getArgument("at", BlockPositionResolver.class)
                                                                    .resolve(command.getSource()).blockY() + " "
                                                            + command.getArgument("count", Integer.class));
                                                    return Command.SINGLE_SUCCESS;
                                                }))))
                        .build(), "From the bootstrapper", List.of("branch", "pl"))).priority(5));
    }

    @Override
    public JavaPlugin createPlugin(PluginProviderContext context) {
        return new PaperPlugin("made by the bootstrapper");
    }
}
