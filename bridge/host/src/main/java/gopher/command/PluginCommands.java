package gopher.command;

import com.mojang.brigadier.Command;
import com.mojang.brigadier.CommandDispatcher;
import com.mojang.brigadier.arguments.StringArgumentType;
import com.mojang.brigadier.context.CommandContext;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.suggestion.SuggestionProvider;
import com.mojang.brigadier.tree.CommandNode;
import com.mojang.brigadier.tree.LiteralCommandNode;
import io.papermc.paper.command.brigadier.ApiMirrorRootNode;
import io.papermc.paper.command.brigadier.BasicCommand;
import io.papermc.paper.command.brigadier.CommandRegistrationFlag;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import io.papermc.paper.command.brigadier.Commands;
import io.papermc.paper.plugin.configuration.PluginMeta;
import java.util.Collection;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.Locale;
import java.util.Map;
import java.util.Set;
import java.util.function.Predicate;

/** The registrar that handlers of LifecycleEvents.COMMANDS receive. A new one is made whenever the event fires. */
public abstract class PluginCommands implements Commands {
    static final String CLASS_NAME = "gopher.impl.PluginCommands";
    /** Command libraries clear it for a moment, because Paper takes commands after the event only then. */
    static final String CLOSED_FIELD = "invalid";
    private static final String ARGUMENTS = "args";
    private static final String[] NO_ARGUMENTS = {};

    private record Registration(
            LiteralCommandNode<CommandSourceStack> node, PluginMeta owner, String description) {}

    private final CommandDispatcher<CommandSourceStack> dispatcher = new CommandDispatcher<>(new ApiMirrorRootNode() {
        @Override
        public CommandDispatcher<CommandSourceStack> getDispatcher() {
            return dispatcher;
        }
    });
    private final Map<String, Registration> registrations = new LinkedHashMap<>();
    private Predicate<String> taken = label -> false;
    private PluginMeta current;
    private boolean late;
    private int labels;

    /** Labels for which the predicate holds belong to other commands, aliases do not replace them. */
    void open(Predicate<String> takenLabels) {
        taken = takenLabels;
    }

    void handleAs(PluginMeta owner) {
        current = owner;
    }

    /** Whether plugins have added or removed commands since the last build. */
    boolean changed() {
        return late || labels != dispatcher.getRoot().getChildren().size();
    }

    /** The commands. Nodes that plugins put into the dispatcher themselves belong to nobody. */
    Map<String, BrigadierCommand> build() {
        registrations.keySet().removeIf(label -> dispatcher.getRoot().getChild(label) == null);
        labels = dispatcher.getRoot().getChildren().size();
        late = false;
        CommandDispatcher<CommandSourceStack> complete = new CommandDispatcher<>();
        Map<String, BrigadierCommand> commands = new LinkedHashMap<>();
        for (CommandNode<CommandSourceStack> direct : dispatcher.getRoot().getChildren()) {
            if (direct instanceof LiteralCommandNode<CommandSourceStack> node) {
                registrations.putIfAbsent(node.getLiteral(), new Registration(node, null, null));
            }
        }
        registrations.forEach((label, registration) -> {
            complete.getRoot().addChild(registration.node);
            commands.put(label, new BrigadierCommand(
                    complete, registration.node, registration.owner, registration.description));
        });
        return commands;
    }

    @Override
    public CommandDispatcher<CommandSourceStack> getDispatcher() {
        return dispatcher;
    }

    @Override
    public Set<String> register(
            LiteralCommandNode<CommandSourceStack> node, String description, Collection<String> aliases) {
        return register(current, node, description, aliases);
    }

    @Override
    public Set<String> register(PluginMeta owner, LiteralCommandNode<CommandSourceStack> node, String description,
            Collection<String> aliases) {
        return registerWithFlags(owner, node, description, aliases, Set.of());
    }

    @Override
    public Set<String> registerWithFlags(PluginMeta owner, LiteralCommandNode<CommandSourceStack> node,
            String description, Collection<String> aliases, Set<CommandRegistrationFlag> flags) {
        String namespace = owner.getName().toLowerCase(Locale.ROOT) + ':';
        Set<String> labels = new LinkedHashSet<>();
        add(node.getLiteral(), node, owner, description, labels);
        add(namespace + node.getLiteral(), node, owner, description, labels);
        for (String alias : aliases) {
            if (!registrations.containsKey(alias) && !taken.test(alias)) {
                add(alias, node, owner, description, labels);
            }
            add(namespace + alias, node, owner, description, labels);
        }
        return labels;
    }

    private void add(String label, LiteralCommandNode<CommandSourceStack> node, PluginMeta owner, String description,
            Set<String> labels) {
        LiteralCommandNode<CommandSourceStack> copy = new LiteralCommandNode<>(label, node.getCommand(),
                node.getRequirement(), node.getRedirect(), node.getRedirectModifier(), node.isFork());
        for (CommandNode<CommandSourceStack> child : node.getChildren()) {
            copy.addChild(child);
        }
        if (dispatcher.getRoot().getChild(label) == null) {
            dispatcher.getRoot().addChild(copy);
        }
        registrations.put(label, new Registration(copy, owner, description));
        late = true;
        labels.add(label);
    }

    @Override
    public Set<String> register(String label, String description, Collection<String> aliases, BasicCommand command) {
        return register(current, label, description, aliases, command);
    }

    @Override
    public Set<String> register(PluginMeta owner, String label, String description, Collection<String> aliases,
            BasicCommand command) {
        SuggestionProvider<CommandSourceStack> suggestions = (context, builder) -> {
            command.suggest(context.getSource(), split(builder.getRemaining())).forEach(builder::suggest);
            return builder.buildFuture();
        };
        LiteralCommandNode<CommandSourceStack> node = Commands.literal(label)
                .requires(source -> command.canUse(source.getSender()))
                .executes(context -> run(command, context, NO_ARGUMENTS))
                .then(Commands.argument(ARGUMENTS, StringArgumentType.greedyString())
                        .suggests(lastWordOnly(suggestions))
                        .executes(context -> run(command, context,
                                split(StringArgumentType.getString(context, ARGUMENTS)))))
                .build();
        return register(owner, node, description, aliases);
    }

    private static int run(BasicCommand command, CommandContext<CommandSourceStack> context, String[] arguments)
            throws CommandSyntaxException {
        command.execute(context.getSource(), arguments);
        return Command.SINGLE_SUCCESS;
    }

    private static String[] split(String arguments) {
        return arguments.split(" ", -1);
    }

    /** A greedy argument spans all words, but suggestions replace only the last one. */
    private static SuggestionProvider<CommandSourceStack> lastWordOnly(
            SuggestionProvider<CommandSourceStack> provider) {
        return (context, builder) -> {
            int lastWord = builder.getInput().lastIndexOf(' ') + 1;
            var suggested = provider.getSuggestions(context, builder);
            return lastWord <= builder.getStart() ? suggested : suggested.thenApply(all -> {
                var moved = builder.createOffset(lastWord);
                all.getList().forEach(suggestion -> moved.suggest(suggestion.getText(), suggestion.getTooltip()));
                return moved.build();
            });
        };
    }
}
