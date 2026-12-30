package gopher.command;

import com.mojang.brigadier.arguments.ArgumentType;
import com.mojang.brigadier.arguments.BoolArgumentType;
import com.mojang.brigadier.arguments.DoubleArgumentType;
import com.mojang.brigadier.arguments.FloatArgumentType;
import com.mojang.brigadier.arguments.IntegerArgumentType;
import com.mojang.brigadier.arguments.LongArgumentType;
import com.mojang.brigadier.arguments.StringArgumentType;
import com.mojang.brigadier.tree.ArgumentCommandNode;
import com.mojang.brigadier.tree.CommandNode;
import com.mojang.brigadier.tree.LiteralCommandNode;
import com.mojang.brigadier.tree.RootCommandNode;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.argument.CustomArgumentType;
import java.util.ArrayDeque;
import java.util.ArrayList;
import java.util.Deque;
import java.util.IdentityHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.BiConsumer;
import org.bukkit.command.Command;
import org.bukkit.command.CommandSender;

/** Flattens all commands a sender may use into nodes that refer to each other by index. Node 0 is the root. */
final class TreeWriter {
    private final CommandSender sender;
    private final CommandSourceStack source;
    private final BiConsumer<String, Throwable> broken;
    private final List<TreeNode> nodes = new ArrayList<>();
    private final Map<CommandNode<CommandSourceStack>, Integer> indexes = new IdentityHashMap<>();
    private final Deque<CommandNode<CommandSourceStack>> pending = new ArrayDeque<>();
    private int plainArguments = -1;

    private TreeWriter(CommandSender sender, BiConsumer<String, Throwable> broken) {
        this.sender = sender;
        this.broken = broken;
        source = CommandSource.of(sender);
    }

    /** Commands that cannot say whether the sender may use them are left out and told to broken. */
    static List<TreeNode> write(CommandSender sender, Map<String, Command> commands, OfferedTrees offered,
            BiConsumer<String, Throwable> broken) {
        return new TreeWriter(sender, broken).write(commands, offered);
    }

    private List<TreeNode> write(Map<String, Command> commands, OfferedTrees offered) {
        nodes.add(null);
        List<Integer> top = new ArrayList<>();
        commands.forEach((label, command) -> {
            if (command instanceof ClickCallbacks.CallbackCommand || label.indexOf(' ') >= 0) {
                return;
            }
            if (command instanceof BrigadierCommand brigadier) {
                if (mayUse(brigadier.node())) {
                    top.add(brigadier.getName().equals(label) ? indexOf(brigadier.node()) : renamed(label, brigadier));
                }
            } else if (mayUse(label, command) && !offered.hides(label)) {
                LiteralCommandNode<CommandSourceStack> tree = offered.of(label);
                if (tree == null) {
                    top.add(plain(label));
                } else if (mayUse(tree)) {
                    top.add(indexOf(tree));
                }
            }
        });
        nodes.set(0, new TreeNode(TreeNode.ROOT, "", 0, top, TreeNode.NO_REDIRECT, "", null, null, "", List.of()));
        while (!pending.isEmpty()) {
            CommandNode<CommandSourceStack> node = pending.removeFirst();
            nodes.set(indexes.get(node), describe(node));
        }
        return nodes;
    }

    private boolean mayUse(CommandNode<CommandSourceStack> node) {
        try {
            return node.canUse(source);
        } catch (RuntimeException | LinkageError e) {
            broken.accept(node.getName(), e);
            return false;
        }
    }

    private boolean mayUse(String label, Command command) {
        try {
            return command.testPermissionSilent(sender);
        } catch (RuntimeException | LinkageError e) {
            broken.accept(label, e);
            return false;
        }
    }

    /** Commands without a tree take any text and complete it on the server. */
    private int plain(String label) {
        if (plainArguments < 0) {
            plainArguments = add(new TreeNode(TreeNode.ARGUMENT, "args", TreeNode.EXECUTABLE | TreeNode.ASKS_SERVER,
                    List.of(), TreeNode.NO_REDIRECT, "minecraft:greedy_string", null, null, "", List.of()));
        }
        return add(literal(label, TreeNode.EXECUTABLE, List.of(plainArguments), TreeNode.NO_REDIRECT));
    }

    /** A plugin entered the same command under one more label. */
    private int renamed(String label, BrigadierCommand command) {
        return add(literal(label, flags(command.node()), children(command.node()), redirect(command.node())));
    }

    private int add(TreeNode node) {
        nodes.add(node);
        return nodes.size() - 1;
    }

    private int indexOf(CommandNode<CommandSourceStack> node) {
        Integer known = indexes.get(node);
        if (known == null) {
            known = add(null);
            indexes.put(node, known);
            pending.add(node);
        }
        return known;
    }

    private static TreeNode literal(String name, int flags, List<Integer> children, int redirect) {
        return new TreeNode(TreeNode.LITERAL, name, flags, children, redirect, "", null, null, "", List.of());
    }

    private TreeNode describe(CommandNode<CommandSourceStack> node) {
        return switch (node) {
            case LiteralCommandNode<CommandSourceStack> literal ->
                    literal(literal.getLiteral(), flags(node), children(node), redirect(node));
            case ArgumentCommandNode<CommandSourceStack, ?> argument -> argument(argument);
            default -> new TreeNode(TreeNode.ROOT, "", flags(node), children(node), redirect(node),
                    "", null, null, "", List.of());
        };
    }

    private TreeNode argument(ArgumentCommandNode<CommandSourceStack, ?> node) {
        ArgumentType<?> type = node.getType();
        boolean custom = type instanceof CustomArgumentType<?, ?>;
        Parser parser = Parser.of(type);
        boolean asksServer = custom || node.getCustomSuggestions() != null || parser.asksServer;
        return new TreeNode(TreeNode.ARGUMENT, node.getName(), flags(node) | (asksServer ? TreeNode.ASKS_SERVER : 0),
                children(node), redirect(node), parser.name, parser.minimum, parser.maximum, parser.option, List.of());
    }

    private static int flags(CommandNode<CommandSourceStack> node) {
        int flags = node.getCommand() == null ? 0 : TreeNode.EXECUTABLE;
        boolean restricted = node.getRequirement() instanceof CommandSource.Requirement requirement
                && requirement.restricted();
        return restricted ? flags | TreeNode.RESTRICTED : flags;
    }

    private List<Integer> children(CommandNode<CommandSourceStack> node) {
        List<Integer> children = new ArrayList<>(node.getChildren().size());
        for (CommandNode<CommandSourceStack> child : node.getChildren()) {
            if (mayUse(child)) {
                children.add(indexOf(child));
            }
        }
        return children;
    }

    /** A redirect to the root stays a redirect to node 0. */
    private int redirect(CommandNode<CommandSourceStack> node) {
        CommandNode<CommandSourceStack> target = node.getRedirect();
        if (target == null) {
            return TreeNode.NO_REDIRECT;
        }
        return target instanceof RootCommandNode<?> ? 0 : indexOf(target);
    }

    /** The argument type as the client knows it. */
    private record Parser(String name, Double minimum, Double maximum, String option, boolean asksServer) {
        private static final String NAMESPACE = "minecraft:";

        static Parser of(ArgumentType<?> type) {
            return switch (type) {
                case CustomArgumentType<?, ?> custom -> of(custom.getNativeType());
                case HostArgument<?> host ->
                        new Parser(NAMESPACE + host.parser(), host.minimum(), null, host.option(), false);
                case BoolArgumentType ignored -> plain("bool");
                case IntegerArgumentType range -> range("integer", range.getMinimum(), Integer.MIN_VALUE,
                        range.getMaximum(), Integer.MAX_VALUE);
                case LongArgumentType range -> range("long", range.getMinimum(), Long.MIN_VALUE,
                        range.getMaximum(), Long.MAX_VALUE);
                case FloatArgumentType range -> range("float", range.getMinimum(), -Float.MAX_VALUE,
                        range.getMaximum(), Float.MAX_VALUE);
                case DoubleArgumentType range -> range("double", range.getMinimum(), -Double.MAX_VALUE,
                        range.getMaximum(), Double.MAX_VALUE);
                case StringArgumentType text -> plain(switch (text.getType()) {
                    case SINGLE_WORD -> "word";
                    case QUOTABLE_PHRASE -> "quoted_string";
                    case GREEDY_PHRASE -> "greedy_string";
                });
                default -> new Parser(NAMESPACE + "greedy_string", null, null, "", true);
            };
        }

        private static Parser plain(String name) {
            return new Parser(NAMESPACE + name, null, null, "", false);
        }

        private static Parser range(String name, double minimum, double lowest, double maximum, double highest) {
            return new Parser(NAMESPACE + name, minimum == lowest ? null : minimum,
                    maximum == highest ? null : maximum, "", false);
        }
    }
}
