package gopher.command;

import com.mojang.brigadier.CommandDispatcher;
import com.mojang.brigadier.context.StringRange;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.suggestion.Suggestion;
import com.mojang.brigadier.suggestion.Suggestions;
import com.mojang.brigadier.tree.CommandNode;
import gopher.nms.Internals;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.util.List;
import java.util.concurrent.TimeUnit;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.event.ClickEvent;
import net.kyori.adventure.text.format.NamedTextColor;
import net.kyori.adventure.text.format.TextDecoration;
import org.bukkit.Bukkit;
import org.bukkit.Location;
import org.bukkit.command.Command;
import org.bukkit.command.CommandException;
import org.bukkit.command.CommandSender;
import org.bukkit.command.PluginIdentifiableCommand;
import org.bukkit.plugin.Plugin;

/** Shows one root node of the Brigadier tree in the Bukkit command map. */
public class BrigadierCommand extends Command {
    private static final int SHOWN_CONTEXT = 10;
    private static final long LONGEST_WAIT_MILLIS = 100;
    private static final Suggestions NO_SUGGESTIONS = new Suggestions(StringRange.at(0), List.of());

    private final CommandDispatcher<CommandSourceStack> dispatcher;
    private final CommandNode<CommandSourceStack> node;

    /** One that a plugin has registered. Plugins ask all others of this kind whom they belong to, and expect an answer. */
    private static final class Owned extends BrigadierCommand implements PluginIdentifiableCommand {
        private final PluginMeta owner;

        Owned(CommandDispatcher<CommandSourceStack> dispatcher, CommandNode<CommandSourceStack> node, PluginMeta owner,
                String description) {
            super(dispatcher, node, description);
            this.owner = owner;
        }

        @Override
        public Plugin getPlugin() {
            return Bukkit.getPluginManager().getPlugin(owner.getName());
        }
    }

    static BrigadierCommand of(CommandDispatcher<CommandSourceStack> dispatcher, CommandNode<CommandSourceStack> node,
            PluginMeta owner, String description) {
        return owner == null ? new BrigadierCommand(dispatcher, node, description) : new Owned(dispatcher, node, owner, description);
    }

    private BrigadierCommand(CommandDispatcher<CommandSourceStack> dispatcher, CommandNode<CommandSourceStack> node, String description) {
        super(node.getName());
        this.dispatcher = dispatcher;
        this.node = node;
        setDescription(description == null ? "" : description);
        setUsage("/" + node.getName());
    }

    CommandNode<CommandSourceStack> node() {
        return node;
    }

    @Override
    public boolean testPermissionSilent(CommandSender sender) {
        return node.canUse(CommandSource.of(sender));
    }

    @Override
    public boolean execute(CommandSender sender, String label, String[] arguments) {
        return execute(sender, arguments.length == 0 ? label : label + ' ' + String.join(" ", arguments));
    }

    /** Runs the line as it was typed: argument arrays have lost trailing spaces. */
    boolean execute(CommandSender sender, String line) {
        String input = getName() + line.substring(endOfLabel(line));
        try {
            dispatcher.execute(Internals.whileParsing(sender, () -> dispatcher.parse(input, CommandSource.of(sender))));
        } catch (CommandSyntaxException e) {
            Component problem = TextMessage.toComponent(e.getRawMessage()).colorIfAbsent(NamedTextColor.RED);
            sender.sendMessage(e.getInput() == null || e.getCursor() < 0 ? problem
                    : Component.textOfChildren(problem, Component.newline(), position(e.getInput(), e.getCursor())));
        } catch (RuntimeException | Error e) {
            throw new CommandException("Unhandled exception executing command '" + getName() + "'", e);
        }
        return true;
    }

    private static int endOfLabel(String line) {
        int space = line.indexOf(' ');
        return space < 0 ? line.length() : space;
    }

    static Component position(String input, int cursor) {
        int end = Math.min(cursor, input.length());
        int start = Math.max(0, end - SHOWN_CONTEXT);
        Component text = Component.text((start > 0 ? "..." : "") + input.substring(start, end));
        if (end < input.length()) {
            text = text.append(Component.text(input.substring(end), NamedTextColor.RED, TextDecoration.UNDERLINED));
        }
        return Component.empty().color(NamedTextColor.GRAY).clickEvent(ClickEvent.suggestCommand("/" + input))
                .append(text)
                .append(Component.translatable("command.context.here", NamedTextColor.RED, TextDecoration.ITALIC));
    }

    @Override
    public List<String> tabComplete(CommandSender sender, String label, String[] arguments) {
        return suggestions(sender, label + ' ' + String.join(" ", arguments));
    }

    @Override
    public List<String> tabComplete(CommandSender sender, String label, String[] arguments, Location target) {
        return tabComplete(sender, label, arguments);
    }

    /**
     * The wait must have an end: plugins may complete suggestions in a task for this very thread, and Brigadier never
     * answers when they fail.
     */
    private List<String> suggestions(CommandSender sender, String line) {
        String input = getName() + line.substring(endOfLabel(line));
        return Internals.whileParsing(sender, () ->
                dispatcher.getCompletionSuggestions(dispatcher.parse(input, CommandSource.of(sender))))
                .completeOnTimeout(NO_SUGGESTIONS, LONGEST_WAIT_MILLIS, TimeUnit.MILLISECONDS).join()
                .getList().stream().map(Suggestion::getText).toList();
    }
}
