package gopher.command;

import com.destroystokyo.paper.event.brigadier.AsyncPlayerSendCommandsEvent;
import com.mojang.brigadier.builder.ArgumentBuilder;
import com.mojang.brigadier.builder.LiteralArgumentBuilder;
import com.mojang.brigadier.tree.CommandNode;
import com.mojang.brigadier.tree.RootCommandNode;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.util.ArrayDeque;
import java.util.Deque;
import java.util.IdentityHashMap;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import org.bukkit.Bukkit;
import org.bukkit.command.Command;
import org.bukkit.entity.Player;

/**
 * The commands of a player while plugins may change what his client sees of them, first beside the server thread and then on it.
 * All nodes are copies, so the commands themselves stay as they are.
 */
final class TreeDraft {
    /** How often the core asks, once in each tick, before the player gets his commands without the plugins. */
    private static final int PATIENCE = 600;

    /** A command as the plugins get it. One without a tree has arguments that take any text, but for those of the core, whose arguments only the core knows. */
    private record Entry(CommandNode<CommandSourceStack> node, boolean plain, CommandNode<CommandSourceStack> arguments) {
        boolean isOfCore() {
            return plain && arguments == null;
        }

        boolean isUntouched() {
            return isOfCore() ? node.getChildren().isEmpty() : plain && OfferedTrees.isUsual(node, arguments);
        }
    }

    private final Player player;
    private final TreeWriter writer;
    private final RootCommandNode<CommandSourceStack> root = new RootCommandNode<>();
    private final Map<String, Entry> entries = new LinkedHashMap<>();
    private final Map<CommandNode<CommandSourceStack>, CommandNode<CommandSourceStack>> copies = new IdentityHashMap<>();
    private final Deque<CommandNode<CommandSourceStack>> pending = new ArrayDeque<>();
    private volatile boolean ready;
    private int asked;

    static boolean wanted() {
        return AsyncPlayerSendCommandsEvent.getHandlerList().getRegisteredListeners().length > 0;
    }

    TreeDraft(Player player, TreeWriter writer, Map<String, Command> commands, OfferedTrees offered) {
        this.player = player;
        this.writer = writer;
        writer.each(commands, offered, this::add);
        while (!pending.isEmpty()) {
            CommandNode<CommandSourceStack> node = pending.removeFirst();
            addChildren(copies.get(node), node);
        }
        Thread.ofVirtual().name("Commands of " + player.getName()).start(() -> {
            try {
                fire(false);
            } finally {
                ready = true;
            }
        });
    }

    boolean isReady() {
        return ready;
    }

    boolean takesTooLong() {
        return ++asked >= PATIENCE;
    }

    /** Asks the plugins once more, now on the server thread, and returns what is left for the client. */
    List<TreeNode> finish() {
        if (!ready) {
            throw new IllegalStateException("they were not done after " + PATIENCE + " ticks");
        }
        fire(true);
        return writer.write(this);
    }

    private void fire(boolean firedBeside) {
        Bukkit.getPluginManager().callEvent(new AsyncPlayerSendCommandsEvent<>(player, root, firedBeside));
    }

    private void add(String label, Command command, CommandNode<CommandSourceStack> tree) {
        CommandNode<CommandSourceStack> node;
        CommandNode<CommandSourceStack> arguments = null;
        if (tree == null) {
            OfferedTrees.Delegate delegate = new OfferedTrees.Delegate(command, label);
            node = delegate.literal();
            if (!(command instanceof CommandHub.DelegatedCommand)) {
                arguments = delegate.arguments();
                node.addChild(arguments);
                writer.grant(arguments);
            }
            writer.grant(node);
        } else if (tree.getName().equals(label)) {
            node = copy(tree);
        } else {
            node = shell(LiteralArgumentBuilder.<CommandSourceStack>literal(label)
                    .requires(tree.getRequirement()).executes(tree.getCommand()), tree);
            addChildren(node, tree);
        }
        entries.put(label, new Entry(node, tree == null, arguments));
        root.addChild(node);
    }

    private CommandNode<CommandSourceStack> copy(CommandNode<CommandSourceStack> node) {
        CommandNode<CommandSourceStack> copy = copies.get(node);
        if (copy == null) {
            copy = shell(node.createBuilder(), node);
            copies.put(node, copy);
            pending.add(node);
        }
        return copy;
    }

    private CommandNode<CommandSourceStack> shell(ArgumentBuilder<CommandSourceStack, ?> builder, CommandNode<CommandSourceStack> node) {
        CommandNode<CommandSourceStack> target = node.getRedirect();
        if (target != null) {
            target = target instanceof RootCommandNode<?> ? root : copy(target);
        }
        CommandNode<CommandSourceStack> shell = builder.forward(target, node.getRedirectModifier(), node.isFork()).build();
        writer.grant(shell);
        return shell;
    }

    private void addChildren(CommandNode<CommandSourceStack> copy, CommandNode<CommandSourceStack> node) {
        for (CommandNode<CommandSourceStack> child : node.getChildren()) {
            if (writer.mayUse(child)) {
                copy.addChild(copy(child));
            }
        }
    }

    RootCommandNode<CommandSourceStack> root() {
        return root;
    }

    /** The labels that the player had before the plugins were asked. */
    Set<String> labels() {
        return entries.keySet();
    }

    /** What the core has to know about a command, as at {@link TreeNode}. */
    int mark(CommandNode<CommandSourceStack> node) {
        Entry entry = entries.get(node.getName());
        if (entry == null || entry.node != node) {
            return TreeNode.AS_IT_IS;
        }
        return entry.isUntouched() ? 0 : entry.isOfCore() ? TreeNode.ON_TOP : TreeNode.AS_IT_IS;
    }
}
