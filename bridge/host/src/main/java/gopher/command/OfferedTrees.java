package gopher.command;

import com.destroystokyo.paper.brigadier.BukkitBrigadierCommand;
import com.destroystokyo.paper.brigadier.BukkitBrigadierCommandSource;
import com.destroystokyo.paper.event.brigadier.CommandRegisteredEvent;
import com.mojang.brigadier.arguments.StringArgumentType;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import com.mojang.brigadier.builder.RequiredArgumentBuilder;
import com.mojang.brigadier.context.CommandContext;
import com.mojang.brigadier.suggestion.Suggestions;
import com.mojang.brigadier.suggestion.SuggestionsBuilder;
import com.mojang.brigadier.tree.ArgumentCommandNode;
import com.mojang.brigadier.tree.CommandNode;
import com.mojang.brigadier.tree.LiteralCommandNode;
import com.mojang.brigadier.tree.RootCommandNode;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.function.Predicate;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;

/**
 * Trees that plugins offer for their old commands, so that clients can colour and complete them. They are only shown:
 * the command itself still runs and completes the line.
 */
final class OfferedTrees {
    private final Map<String, LiteralCommandNode<CommandSourceStack>> trees = new HashMap<>();

    /** Runs a command of the command map from a node. */
    public record Delegate(Command command, String label) implements BukkitBrigadierCommand<BukkitBrigadierCommandSource> {
        /** The command without its arguments. */
        @SuppressWarnings({"unchecked", "rawtypes"})
        LiteralCommandNode<CommandSourceStack> literal() {
            return (LiteralCommandNode) LiteralArgumentBuilder.<BukkitBrigadierCommandSource>literal(label).requires(this).executes(this).build();
        }

        /** Takes any text. */
        @SuppressWarnings({"unchecked", "rawtypes"})
        ArgumentCommandNode<CommandSourceStack, String> arguments() {
            return (ArgumentCommandNode) RequiredArgumentBuilder.<BukkitBrigadierCommandSource, String>argument(
                    "args", StringArgumentType.greedyString()).suggests(this).executes(this).build();
        }

        @Override
        public int run(CommandContext<BukkitBrigadierCommandSource> context) {
            return Bukkit.dispatchCommand(context.getSource().getBukkitSender(), context.getRange().get(context.getInput())) ? 1 : 0;
        }

        @Override
        public boolean test(BukkitBrigadierCommandSource source) {
            return command.testPermissionSilent(source.getBukkitSender());
        }

        @Override
        public CompletableFuture<Suggestions> getSuggestions(
                CommandContext<BukkitBrigadierCommandSource> context, SuggestionsBuilder builder) {
            CommandSender sender = context.getSource().getBukkitSender();
            Location place = context.getSource().getBukkitLocation();
            String[] arguments = builder.getInput().substring(Math.min(builder.getInput().length(), label.length() + 1)).split(" ", -1);
            List<String> answers = command.tabComplete(sender, label, arguments, place);
            SuggestionsBuilder word = builder.createOffset(builder.getInput().lastIndexOf(' ') + 1);
            answers.forEach(word::suggest);
            return word.buildFuture();
        }
    }

    static boolean wanted() {
        return CommandRegisteredEvent.getHandlerList().getRegisteredListeners().length > 0;
    }

    /** Asks the plugins about all commands that have no tree of their own. */
    static OfferedTrees collect(Map<String, Command> commands, Predicate<Command> own) {
        OfferedTrees offered = new OfferedTrees();
        new LinkedHashMap<>(commands).forEach((label, command) -> {
            if (!own.test(command) && label.indexOf(' ') < 0) {
                offered.ask(label, command);
            }
        });
        return offered;
    }

    @SuppressWarnings({"unchecked", "rawtypes"})
    private void ask(String label, Command command) {
        Delegate delegate = new Delegate(command, label);
        ArgumentCommandNode<BukkitBrigadierCommandSource, String> arguments = (ArgumentCommandNode) delegate.arguments();
        LiteralCommandNode<BukkitBrigadierCommandSource> usual = (LiteralCommandNode) delegate.literal();
        usual.addChild(arguments);
        CommandRegisteredEvent<BukkitBrigadierCommandSource> event = new CommandRegisteredEvent<>(
                label, delegate, command, new RootCommandNode<>(), usual, arguments);
        Bukkit.getPluginManager().callEvent(event);
        LiteralCommandNode<BukkitBrigadierCommandSource> node = event.getLiteral();
        if (event.isCancelled()) {
            trees.put(label, null);
        } else if (node != null && (node != usual || !isUsual(node, arguments))) {
            trees.put(label, (LiteralCommandNode) node);
        }
    }

    static boolean isUsual(CommandNode<?> node, CommandNode<?> arguments) {
        return node.getChildren().size() == 1 && node.getChildren().iterator().next() == arguments && arguments.getChildren().isEmpty();
    }

    boolean hides(String label) {
        return trees.containsKey(label) && trees.get(label) == null;
    }

    /** What plugins want clients to see of a command, or null. */
    LiteralCommandNode<CommandSourceStack> of(String label) {
        return trees.get(label);
    }
}
