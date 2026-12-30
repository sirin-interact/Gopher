package gopher.command;

import com.mojang.brigadier.StringReader;
import com.mojang.brigadier.arguments.ArgumentType;
import com.mojang.brigadier.context.CommandContext;
import com.mojang.brigadier.exceptions.CommandSyntaxException;
import com.mojang.brigadier.exceptions.SimpleCommandExceptionType;
import com.mojang.brigadier.suggestion.Suggestions;
import com.mojang.brigadier.suggestion.SuggestionsBuilder;
import io.papermc.paper.command.brigadier.CommandSourceStack;
import java.util.Collection;
import java.util.List;
import java.util.Locale;
import java.util.concurrent.CompletableFuture;
import java.util.function.Function;
import java.util.function.Supplier;
import net.kyori.adventure.text.Component;
import net.kyori.adventure.text.ComponentLike;
import org.bukkit.command.CommandSender;

/** An argument type that the client has as well. The option is explained at TreeNode. */
record HostArgument<T>(
        String parser, String option, Double minimum, Parse<T> parse, Function<CommandSender, Collection<String>> suggestions)
        implements ArgumentType<T> {

    @FunctionalInterface
    interface Parse<T> {
        T from(StringReader reader) throws CommandSyntaxException;
    }

    static <T> HostArgument<T> of(String parser, Parse<T> parse) {
        return new HostArgument<>(parser, "", null, parse, sender -> List.of());
    }

    HostArgument<T> option(String option) {
        return new HostArgument<>(parser, option, minimum, parse, suggestions);
    }

    HostArgument<T> atLeast(int minimum) {
        return new HostArgument<>(parser, option, (double) minimum, parse, suggestions);
    }

    HostArgument<T> suggesting(Supplier<Collection<String>> suggestions) {
        return suggestingTo(sender -> suggestions.get());
    }

    /** What is suggested depends on who asks. That may be null, when a plugin uses the argument on its own. */
    HostArgument<T> suggestingTo(Function<CommandSender, Collection<String>> suggestions) {
        return new HostArgument<>(parser, option, minimum, parse, suggestions);
    }

    @Override
    public T parse(StringReader reader) throws CommandSyntaxException {
        int start = reader.getCursor();
        try {
            return parse.from(reader);
        } catch (RuntimeException e) {
            reader.setCursor(start);
            throw error(reader, Component.text(String.valueOf(e.getMessage())));
        }
    }

    @Override
    public <S> CompletableFuture<Suggestions> listSuggestions(CommandContext<S> context, SuggestionsBuilder builder) {
        String typed = builder.getRemaining().toLowerCase(Locale.ROOT);
        CommandSender sender = context.getSource() instanceof CommandSourceStack source ? source.getSender() : null;
        for (String option : suggestions.apply(sender)) {
            if (option.toLowerCase(Locale.ROOT).startsWith(typed)) {
                builder.suggest(option);
            }
        }
        return builder.buildFuture();
    }

    static CommandSyntaxException error(StringReader reader, String key, ComponentLike... arguments) {
        return error(reader, Component.translatable(key, arguments));
    }

    static CommandSyntaxException error(StringReader reader, Component message) {
        return new SimpleCommandExceptionType(new TextMessage(message)).createWithContext(reader);
    }

    static CommandSyntaxException error(String key, ComponentLike... arguments) {
        return new SimpleCommandExceptionType(new TextMessage(Component.translatable(key, arguments))).create();
    }

    /** Everything up to the next space. */
    static String word(StringReader reader) {
        int start = reader.getCursor();
        while (reader.canRead() && reader.peek() != ' ') {
            reader.skip();
        }
        return reader.getString().substring(start, reader.getCursor());
    }

    /** Everything up to the next space that is not inside quotes or brackets. */
    static String structure(StringReader reader) {
        int start = reader.getCursor();
        int depth = 0;
        char quote = 0;
        while (reader.canRead() && (depth > 0 || quote != 0 || reader.peek() != ' ')) {
            char c = reader.read();
            if (quote != 0) {
                if (c == '\\' && reader.canRead()) {
                    reader.skip();
                } else if (c == quote) {
                    quote = 0;
                }
            } else if (c == '"' || c == '\'') {
                quote = c;
            } else if (c == '[' || c == '{') {
                depth++;
            } else if (c == ']' || c == '}') {
                depth--;
            }
        }
        return reader.getString().substring(start, reader.getCursor());
    }
}
